//go:build !windows

package scipauto

import (
	"fmt"
	"syscall"
)

func directoryIdentity(root string) (string, error) {
	var stat syscall.Stat_t
	if err := syscall.Stat(root, &stat); err != nil {
		return "", err
	}
	// Filesystems reuse inode numbers, so the creation time tells a new directory
	// at the same path from the approved one where the platform reports it.
	return fmt.Sprintf("%d:%d:%s", stat.Dev, stat.Ino, birthTime(root, &stat)), nil
}
