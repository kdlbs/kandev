//go:build !linux && (sprites_e2e || remote_continuity_e2e)

package lifecycle

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func readRemoteContinuityControllerMemory(pid int) (uint64, uint64, error) {
	if pid <= 0 {
		return 0, 0, fmt.Errorf("controller process identity is unavailable")
	}
	output, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, 0, fmt.Errorf("read controller RSS with ps: %w", err)
	}
	kib, err := strconv.ParseUint(strings.TrimSpace(string(output)), 10, 64)
	if err != nil || kib == 0 {
		return 0, 0, fmt.Errorf("controller RSS sample is incomplete")
	}
	// The report samples the maximum RSS observed during the build on hosts
	// without a per-process high-water interface.
	rss := kib * 1024
	return rss, rss, nil
}
