//go:build linux

package api

import (
	"os"
	"path/filepath"
	"strings"
)

// durableStateHasNestedMount reports whether a mount point exists at or below
// target. It includes same-device bind mounts, which st_dev alone cannot
// distinguish from ordinary directories.
func durableStateHasNestedMount(root, target string) (bool, error) {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return false, err
	}
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		mountPoint := fields[4]
		if mountPoint == target || strings.HasPrefix(mountPoint, target+string(filepath.Separator)) {
			return true, nil
		}
		_ = root
	}
	return false, nil
}
