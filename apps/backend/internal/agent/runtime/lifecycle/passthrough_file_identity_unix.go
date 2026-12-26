//go:build !windows

package lifecycle

import (
	"os"
	"strconv"
	"syscall"
)

// passthroughFileIdentity distinguishes a file from a replacement with the same
// content.
func passthroughFileIdentity(info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return strconv.FormatUint(uint64(stat.Dev), 10) + ":" + strconv.FormatUint(uint64(stat.Ino), 10)
}
