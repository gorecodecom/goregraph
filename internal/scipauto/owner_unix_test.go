//go:build !windows

package scipauto

import (
	"os"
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

func TestGroupWritableDirectoryNeedsTrustedOwner(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("needs an unprivileged Unix user")
	}
	info, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for uid, want := range map[int]bool{0: true, os.Geteuid(): true, os.Geteuid() + 1: false} {
		if got := trustedToolDirectory(ownedDirectory(info, 0775, uid)); got != want {
			t.Errorf("uid %d: trusted = %t, want %t", uid, got, want)
		}
	}
}
