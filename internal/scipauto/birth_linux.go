//go:build amd64 || arm64

package scipauto

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// birthTime reads the creation time through statx, which the syscall package
// does not wrap. It returns "" on kernels or filesystems without that support.
func birthTime(root string, _ *syscall.Stat_t) string {
	const (
		atCurrentDirectory = -100  // AT_FDCWD
		maskBirthTime      = 0x800 // STATX_BTIME
		birthTimeOffset    = 80    // stx_btime in struct statx
	)
	number := uintptr(332)
	if runtime.GOARCH == "arm64" {
		number = 291
	}
	path, err := syscall.BytePtrFromString(root)
	if err != nil {
		return ""
	}
	var buffer [256]byte // sizeof(struct statx)
	directory := atCurrentDirectory
	_, _, errno := syscall.Syscall6(number, uintptr(directory), uintptr(unsafe.Pointer(path)), 0, maskBirthTime, uintptr(unsafe.Pointer(&buffer)), 0)
	if errno != 0 || binary.NativeEndian.Uint32(buffer[:])&maskBirthTime == 0 {
		return ""
	}
	return fmt.Sprintf("%d.%d", int64(binary.NativeEndian.Uint64(buffer[birthTimeOffset:])), binary.NativeEndian.Uint32(buffer[birthTimeOffset+8:]))
}
