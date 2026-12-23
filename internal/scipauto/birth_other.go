//go:build !windows && !darwin && !(linux && (amd64 || arm64))

package scipauto

import "syscall"

func birthTime(string, *syscall.Stat_t) string { return "" }
