//go:build darwin

package probe

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/kandev/kandev/internal/system/metrics"
)

const (
	resourcePSTimeout = 2 * time.Second
	// Resident KiB and cumulative CPU time. Start time and parentage come from
	// the sysctl process table.
	resourcePSFormat = "pid=,rss=,time="
)

// darwinResourceReader adds session-environment matching and counters. It is a
// separate type so the liveness probe keeps its own macOS behavior.
type darwinResourceReader struct{ darwinProcessTableReader }

func platformResourceReader() resourceReader { return darwinResourceReader{} }

func (darwinResourceReader) HasSessionID(pid int, sessionID string) (bool, error) {
	data, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return false, err
	}
	matches, available := processEnvironmentEntryMatches(data, kandevSessionIDEnvVar, sessionID)
	if !available {
		return false, errProcessEnvironmentUnavailable
	}
	return matches, nil
}

func (r darwinResourceReader) readCounters(
	entries map[int]processInfo,
	now time.Time,
) ([]metrics.ResourceProcessCounters, error) {
	usage, err := sharedPSUsage(resourceInventoryMaxAge)
	if err == nil && missesUsage(entries, usage) {
		usage, err = sharedPSUsage(0)
	}
	if err != nil {
		return nil, err
	}
	return psResourceCounters(entries, usage, now, func(entry processInfo) bool {
		current, err := r.StartTimeDatum(entry.PID)
		return err == nil && current == entry.StartTimeDatum
	}), nil
}

// One `ps` run serves every instance in this agentctl process.
var psCache struct {
	sync.Mutex
	sampledAt time.Time
	usage     map[int]psUsage
}

// sharedPSUsage returns a `ps` run no older than maxAge.
func sharedPSUsage(maxAge time.Duration) (map[int]psUsage, error) {
	psCache.Lock()
	defer psCache.Unlock()
	if time.Since(psCache.sampledAt) < maxAge {
		return psCache.usage, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), resourcePSTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "/bin/ps", "-axo", resourcePSFormat)
	command.Env = append(os.Environ(), "LC_ALL=C")
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("probe: ps: %w", err)
	}
	psCache.usage, psCache.sampledAt = parsePSUsage(string(output)), time.Now()
	return psCache.usage, nil
}
