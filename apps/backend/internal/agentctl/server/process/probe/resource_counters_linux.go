//go:build linux

package probe

import (
	"github.com/kandev/kandev/internal/system/metrics"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type linuxResourceReader struct{ linuxProcessTableReader }

func platformResourceReader() resourceReader { return linuxResourceReader{} }

func (linuxResourceReader) readCounters(
	entries map[int]processInfo,
	now time.Time,
) ([]metrics.ResourceProcessCounters, error) {
	result := make([]metrics.ResourceProcessCounters, 0, len(entries))
	for _, entry := range entries {
		if counters, ok := readResourceCounters(entry, now); ok {
			result = append(result, counters)
		}
	}
	return result, nil
}

func readResourceCounters(entry processInfo, now time.Time) (metrics.ResourceProcessCounters, bool) {
	name, fields, ok, err := readLinuxStatFields(entry.PID)
	if err != nil || !ok || len(fields) <= 24-3 {
		return metrics.ResourceProcessCounters{}, false
	}
	start, err := strconv.ParseInt(fields[starttimeFieldIndex], 10, 64)
	if err != nil || start != entry.StartTimeDatum || fields[0] == linuxZombieState {
		return metrics.ResourceProcessCounters{}, false
	}
	result := baseResourceCounters(entry, filepath.Base(name), now)
	user, userErr := strconv.ParseUint(fields[14-3], 10, 64)
	system, systemErr := strconv.ParseUint(fields[15-3], 10, 64)
	if userErr == nil && systemErr == nil {
		value := (float64(user) + float64(system)) / clockTicksPerSecond
		result.CPUSeconds = &value
	}
	if pages, err := strconv.ParseUint(fields[24-3], 10, 64); err == nil {
		value := pages * uint64(os.Getpagesize())
		result.ResidentBytes = &value
	}
	result.ReadBytes, result.WriteBytes = readResourceIO(entry.PID)
	current, err := readLinuxStartTicks(entry.PID)
	return result, err == nil && current == start
}

func readResourceIO(pid int) (read *uint64, write *uint64) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/io")
	if err != nil {
		return nil, nil
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || (key != "read_bytes" && key != "write_bytes") {
			continue
		}
		number, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err != nil {
			continue
		}
		if key == "read_bytes" {
			read = &number
		} else {
			write = &number
		}
	}
	return read, write
}
