package outputstore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLockCreationDoesNotFollowDanglingSymlink(t *testing.T) {
	for _, shared := range []bool{false, true} {
		dir := t.TempDir()
		lock, target := filepath.Join(dir, "lock"), filepath.Join(dir, "elsewhere")
		if err := os.Symlink(target, lock); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if file, err := openLockFile(lock, shared, true); err == nil {
			file.Close()
			t.Errorf("shared %t: opened a lock through a dangling symlink", shared)
		}
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			t.Errorf("shared %t: created the symlink target: %v", shared, err)
		}
	}
}
