//go:build !windows

package journal

import (
	"os"
	"syscall"
)

// allocatedBytes returns the space that info's file occupies on disk. The
// second result is false when the filesystem does not report it.
func allocatedBytes(info os.FileInfo) (int64, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return stat.Blocks * 512, true
}

// syncDirectory makes a completed rename in dir durable.
func syncDirectory(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = handle.Close() }()
	return handle.Sync()
}
