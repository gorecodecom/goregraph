package scipauto

import (
	"fmt"
	"syscall"
)

// ownershipIgnored reports a volume mounted without ownership. Every file there
// seems to belong to the caller, so the owner check proves nothing.
func ownershipIgnored(path string) bool {
	const ignoreOwnership = 0x200000 // MNT_IGNORE_OWNERSHIP
	var stat syscall.Statfs_t
	return syscall.Statfs(path, &stat) != nil || stat.Flags&ignoreOwnership != 0
}

func birthTime(_ string, stat *syscall.Stat_t) string {
	return fmt.Sprintf("%d.%d", stat.Birthtimespec.Sec, stat.Birthtimespec.Nsec)
}
