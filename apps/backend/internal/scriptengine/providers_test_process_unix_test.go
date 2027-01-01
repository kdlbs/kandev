//go:build !windows

package scriptengine

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func providerTestProcessExists(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	if runtime.GOOS != "linux" {
		return true
	}
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	endCommand := strings.LastIndexByte(string(stat), ')')
	if endCommand < 0 {
		return true
	}
	fields := strings.Fields(string(stat)[endCommand+1:])
	return len(fields) == 0 || (fields[0] != "Z" && fields[0] != "X")
}
