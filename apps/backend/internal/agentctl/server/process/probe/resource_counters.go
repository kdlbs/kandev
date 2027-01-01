package probe

import (
	"errors"
	"os"
	"runtime"
	"sort"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
)

var ErrResourceCountersUnavailable = errors.New("process resource counters unavailable")

// ErrResourceAgentNotRunning means the instance has no live agent to measure.
var ErrResourceAgentNotRunning = errors.New("agent process is not running")

// ResourceTreeRequest selects the processes owned by one execution.
type ResourceTreeRequest struct {
	RootPID int
	// OwnerID is the marker given only to the agent's command. The session ID
	// is not proof: the user's own terminals carry it too.
	OwnerID     string
	MCPCommands []MCPCommand
	// Verified holds pid to start-time proofs from the previous read, so a
	// reparented descendant stays owned.
	Verified map[int]int64
	// Foreign caches pid to start time for processes proven not to belong.
	Foreign map[int]int64
}

// resourceReader is what a platform provides to measure an owned tree.
type resourceReader interface {
	providerEnvironmentReader
	processCommandReader
	// readCounters measures the entries that are still the same live process.
	readCounters(entries map[int]processInfo, now time.Time) ([]metrics.ResourceProcessCounters, error)
}

// ReadResourceTree reads counters for the processes one execution owns.
func ReadResourceTree(req ResourceTreeRequest) (metrics.ResourceTreeCounters, error) {
	reader := platformResourceReader()
	if reader == nil {
		return metrics.ResourceTreeCounters{}, ErrResourceCountersUnavailable
	}
	return readResourceTree(reader, req)
}

func readResourceTree(reader resourceReader, req ResourceTreeRequest) (metrics.ResourceTreeCounters, error) {
	var none metrics.ResourceTreeCounters
	start, err := reader.StartTimeDatum(req.RootPID)
	if err != nil {
		return none, err
	}
	inventory, owned, err := ownedResourceTree(req, start)
	if err != nil {
		return none, err
	}
	if len(owned) == 0 {
		return none, ErrResourceCountersUnavailable
	}
	inventory.addDetached(reader, owned, start, req.OwnerID, req.Foreign, os.Getpid())
	overhead := agentOverhead(reader, owned, req)
	now := time.Now()
	processes, err := reader.readCounters(owned, now)
	if err != nil {
		return none, err
	}
	partial := false
	for index := range processes {
		counters := &processes[index]
		entry := owned[counters.PID]
		if _, ok := owned[entry.PPID]; ok {
			counters.ParentPID = entry.PPID
		}
		partial = partial || counters.CPUSeconds == nil || counters.ResidentBytes == nil
		_, counters.Overhead = overhead[entry.PID]
		counters.Args, _ = reader.ReadCommandLine(entry.PID)
	}
	if current, err := reader.StartTimeDatum(req.RootPID); err != nil || current != start {
		return none, ErrResourceCountersUnavailable
	}
	sort.Slice(processes, func(i, j int) bool { return processes[i].PID < processes[j].PID })
	basis := "rss"
	if runtime.GOOS == goosWindows {
		basis = "working_set"
	}
	return metrics.ResourceTreeCounters{
		ObservedAt:  now,
		MemoryBasis: basis,
		Partial:     partial,
		Processes:   processes,
	}, nil
}

// ownedResourceTree rescans when the cached table predates the agent.
func ownedResourceTree(
	req ResourceTreeRequest,
	start int64,
) (resourceInventory, map[int]processInfo, error) {
	inventory, err := resourceProcessInventory(resourceInventoryMaxAge)
	if err != nil {
		return inventory, nil, err
	}
	if owned := inventory.owned(req.RootPID, start, req.Verified); len(owned) > 0 {
		return inventory, owned, nil
	}
	inventory, err = resourceProcessInventory(0)
	if err != nil {
		return inventory, nil, err
	}
	return inventory, inventory.owned(req.RootPID, start, req.Verified), nil
}

// agentOverhead excludes the launch chain and configured MCP trees from
// workload memory. Windows has no queryable process group.
func agentOverhead(
	reader processCommandReader,
	owned map[int]processInfo,
	req ResourceTreeRequest,
) map[int]struct{} {
	table := make([]processInfo, 0, len(owned))
	pids := make(map[int]struct{}, len(owned))
	for pid, entry := range owned {
		table = append(table, entry)
		pids[pid] = struct{}{}
	}
	group, _ := currentProcessGroupID()
	roots, uncertain, _, _ := matchingMCPProcessIDs(reader, table, pids, req.RootPID, group, req.MCPCommands)
	for pid := range uncertain {
		roots[pid] = struct{}{}
	}
	overhead := processAndDescendantIDs(table, roots)
	rootGroup := owned[req.RootPID].PGID
	for pid, entry := range owned {
		if pid == req.RootPID || (rootGroup > 0 && entry.PGID == rootGroup) {
			overhead[pid] = struct{}{}
		}
	}
	if runtime.GOOS == goosWindows {
		markWindowsAgentChain(owned, req.RootPID, overhead)
	}
	return overhead
}

func baseResourceCounters(entry processInfo, name string, now time.Time) metrics.ResourceProcessCounters {
	return metrics.ResourceProcessCounters{
		PID: entry.PID, GroupID: entry.PGID, Birth: entry.StartTimeDatum, Name: name,
		StartedAt:  entry.StartTime,
		AgeSeconds: max(0, now.Sub(entry.StartTime).Seconds()),
	}
}
