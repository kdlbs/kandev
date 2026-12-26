//go:build !windows

package launcher

import (
	"os"
	"syscall"
)

func stableFileIdentity(path string) (uint64, uint64, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, 0, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Ino == 0 {
		return 0, 0, false
	}
	return uint64(stat.Dev), uint64(stat.Ino), true //nolint:unconvert // Darwin uses a signed 32-bit device ID.
}
