package probe

import (
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
)

// The `ps` parsing used on macOS. It is not build-tagged so its tests run on
// every platform.

type psUsage struct {
	residentBytes uint64
	cpuSeconds    float64
}

func parsePSUsage(output string) map[int]psUsage {
	usage := make(map[int]psUsage)
	for line := range strings.SplitSeq(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		kib, rssErr := strconv.ParseUint(fields[1], 10, 64)
		cpu, ok := parsePSTime(fields[2])
		if pidErr != nil || rssErr != nil || !ok {
			continue
		}
		usage[pid] = psUsage{residentBytes: kib * 1024, cpuSeconds: cpu}
	}
	return usage
}

// parsePSTime reads the TIME column: "MM:SS.CC", widening to "HH:MM:SS.CC" or
// "D-HH:MM:SS.CC" for long-lived processes.
func parsePSTime(field string) (float64, bool) {
	var days float64
	if before, after, found := strings.Cut(field, "-"); found {
		value, err := strconv.ParseFloat(before, 64)
		if err != nil {
			return 0, false
		}
		days, field = value, after
	}
	var seconds float64
	for part := range strings.SplitSeq(field, ":") {
		value, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, false
		}
		seconds = seconds*60 + value
	}
	return days*86400 + seconds, true
}

// missesUsage reports a process that started after the cached `ps` run.
func missesUsage(entries map[int]processInfo, usage map[int]psUsage) bool {
	for pid := range entries {
		if _, ok := usage[pid]; !ok {
			return true
		}
	}
	return false
}

// psResourceCounters joins the process table with `ps` usage. Disk counters
// stay unset because macOS exposes them only through cgo. stillSame rejects a
// pid that was reused while `ps` ran.
func psResourceCounters(
	entries map[int]processInfo,
	usage map[int]psUsage,
	now time.Time,
	stillSame func(processInfo) bool,
) []metrics.ResourceProcessCounters {
	result := make([]metrics.ResourceProcessCounters, 0, len(entries))
	for pid, entry := range entries {
		measured, ok := usage[pid]
		if !ok || !stillSame(entry) {
			continue
		}
		counters := baseResourceCounters(entry, entry.Name, now)
		counters.CPUSeconds = &measured.cpuSeconds
		counters.ResidentBytes = &measured.residentBytes
		result = append(result, counters)
	}
	return result
}
