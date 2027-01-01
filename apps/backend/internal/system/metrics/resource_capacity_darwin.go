//go:build darwin

package metrics

import "golang.org/x/sys/unix"

// installedMemoryBytes is separate from memoryCapacity, which the collector
// treats as a source of usage too. Usage needs cgo on macOS.
func installedMemoryBytes() uint64 {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	return total
}
