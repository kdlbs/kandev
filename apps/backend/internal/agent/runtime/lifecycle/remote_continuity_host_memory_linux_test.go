//go:build linux && (sprites_e2e || remote_continuity_e2e)

package lifecycle

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func readRemoteContinuityControllerMemory(pid int) (uint64, uint64, error) {
	if pid <= 0 {
		return 0, 0, fmt.Errorf("controller process identity is unavailable")
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, 0, err
	}
	var rss, highWater uint64
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || (key != "VmRSS" && key != "VmHWM") {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) < 2 {
			continue
		}
		kib, parseErr := strconv.ParseUint(fields[0], 10, 64)
		if parseErr != nil {
			return 0, 0, parseErr
		}
		if key == "VmRSS" {
			rss = kib * 1024
		} else {
			highWater = kib * 1024
		}
	}
	if rss == 0 || highWater == 0 {
		return 0, 0, fmt.Errorf("controller RSS sample is incomplete")
	}
	return rss, highWater, nil
}
