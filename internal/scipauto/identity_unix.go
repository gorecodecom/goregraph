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
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino), nil
}
