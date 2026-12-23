//go:build !windows

package scipauto

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

type fakeDirectory struct {
	os.FileInfo
	mode os.FileMode
	stat syscall.Stat_t
}

func (d fakeDirectory) Mode() os.FileMode { return os.ModeDir | d.mode }
func (d fakeDirectory) Sys() any          { return &d.stat }

func ownedDirectory(info os.FileInfo, mode os.FileMode, uid int) os.FileInfo {
	return fakeDirectory{FileInfo: info, mode: mode, stat: syscall.Stat_t{Uid: uint32(uid)}}
}

func TestToolPathNeedsTrustedOwner(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("needs an unprivileged Unix user")
	}
	info, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for uid, want := range map[int]bool{0: true, os.Geteuid(): true, os.Geteuid() + 1: false} {
		for _, mode := range []os.FileMode{0755, 0775} {
			if got := trustedDirectoryInfo(ownedDirectory(info, mode, uid), false); got != want {
				t.Errorf("uid %d, mode %o: trusted directory = %t, want %t", uid, mode, got, want)
			}
		}
		if got := trustedToolFile(ownedDirectory(info, 0755, uid)); got != want {
			t.Errorf("uid %d: trusted file = %t, want %t", uid, got, want)
		}
	}
	// A shared temporary directory is safe as a parent, but not for tools.
	shared := ownedDirectory(info, 0777|os.ModeSticky, 0)
	if !trustedDirectoryInfo(shared, true) || trustedDirectoryInfo(shared, false) {
		t.Error("sticky directory: want trusted only as a parent")
	}
}

func TestToolParentWritableByEveryoneIsRejected(t *testing.T) {
	parent := t.TempDir()
	directory := filepath.Join(parent, "bin")
	if err := os.Mkdir(directory, 0755); err != nil {
		t.Fatal(err)
	}
	if !trustedToolDirectory(directory) {
		t.Fatal("private directory rejected")
	}
	if err := os.Chmod(parent, 0777); err != nil {
		t.Fatal(err)
	}
	if trustedToolDirectory(directory) {
		t.Fatal("accepted a directory that everyone can replace")
	}
}

func TestDirectoryIdentityIncludesCreationTime(t *testing.T) {
	root := t.TempDir()
	before, err := directoryIdentity(root)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" && strings.HasSuffix(before, ":") {
		t.Fatalf("no creation time in %q", before)
	}
	if runtime.GOOS == "linux" {
		// GNU stat prints 0 or - when the filesystem has no creation time.
		out, err := exec.Command("stat", "-c", "%W", root).Output()
		seconds := strings.TrimSpace(string(out))
		if err == nil && seconds != "0" && seconds != "-" && !strings.Contains(before, ":"+seconds+".") {
			t.Fatalf("identity %q lacks creation time %s", before, seconds)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "new"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if after, err := directoryIdentity(root); err != nil || after != before {
		t.Fatalf("identity changed with the contents: %q, %q, %v", before, after, err)
	}
}
