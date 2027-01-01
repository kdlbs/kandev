//go:build !windows

package scriptengine

import "syscall"

func providerTestProcessExists(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
