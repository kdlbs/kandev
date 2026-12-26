//go:build !windows

package lifecycle

import (
	"fmt"
	"os"
	"syscall"
)

const exclusivePassthroughSupported = true

// passthroughFileIdentity distinguishes a file from a replacement with the same
// content.
func passthroughFileIdentity(info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
}
