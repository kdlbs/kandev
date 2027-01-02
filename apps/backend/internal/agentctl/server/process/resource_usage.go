package process

import (
	"sync"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/system/metrics"
)

type resourceProofs struct {
	sync.Mutex
	generation uint64
	members    map[int]int64
	foreign    map[int]int64
}

// ReadResourceTree collects counters only for the current agent generation.
func (m *Manager) ReadResourceTree(
	req streams.ResourceCountersRequest,
) (metrics.ResourceTreeCounters, error) {
	m.resourceProofs.Lock()
	defer m.resourceProofs.Unlock()
	before := liveIdentity(m.agentProcessIdentity.Load())
	if before == nil {
		// A running agent without a verified identity cannot be measured.
		if status, _ := m.status.Load().(Status); status == StatusRunning {
			return metrics.ResourceTreeCounters{}, probe.ErrResourceCountersUnavailable
		}
		return metrics.ResourceTreeCounters{}, probe.ErrResourceAgentNotRunning
	}
	generation := m.ProcessGeneration()
	if m.resourceProofs.generation != generation || m.resourceProofs.foreign == nil {
		m.resourceProofs.members = nil
		m.resourceProofs.foreign = make(map[int]int64)
		m.resourceProofs.generation = generation
	}
	request := probe.ResourceTreeRequest{
		RootPID:  before.PID,
		OwnerID:  m.ProcessManagerID(),
		Verified: m.resourceProofs.members,
		Foreign:  m.resourceProofs.foreign,
	}
	m.mu.RLock()
	if m.cfg != nil {
		request.MCPCommands = append(request.MCPCommands, configuredMCPCommands(m.cfg.McpServers)...)
	}
	if m.adapterCfg != nil {
		request.MCPCommands = append(request.MCPCommands, adapterMCPCommands(m.adapterCfg.McpServers)...)
	}
	m.mu.RUnlock()

	result, err := probe.ReadResourceTree(request)
	if err != nil {
		return metrics.ResourceTreeCounters{}, err
	}
	if generation != m.ProcessGeneration() || !sameAgentProcessIdentity(before, liveIdentity(m.agentProcessIdentity.Load())) {
		return metrics.ResourceTreeCounters{}, probe.ErrResourceCountersUnavailable
	}
	members := make(map[int]int64, len(result.Processes))
	for _, entry := range result.Processes {
		members[entry.PID] = entry.Birth
	}
	m.resourceProofs.members = members
	labelResourceWorkloads(result.Processes, req.Candidates)
	if req.Commands {
		for i := range result.Processes {
			args := result.Processes[i].Args
			result.Processes[i].Command = resourceCommand(args)
			result.Processes[i].Program = resourceProgram(args)
			result.Processes[i].Arguments = resourceArguments(args)
		}
	}
	return result, nil
}

// labelResourceWorkloads marks the process groups that uniquely match one
// background workload by command and start time. A label grants no control.
func labelResourceWorkloads(
	processes []metrics.ResourceProcessCounters,
	candidates []streams.TurnProcessGroupMatchCandidate,
) {
	index := make(map[int]int)
	var groups []probe.TurnProcessGroup
	for _, entry := range processes {
		if entry.Overhead || len(entry.Args) == 0 {
			continue
		}
		// Windows has no POSIX groups. Match each command independently.
		groupID := resourceMatchGroup(entry)
		at, ok := index[groupID]
		if !ok {
			at = len(groups)
			index[groupID] = at
			groups = append(groups, probe.TurnProcessGroup{ProcessGroupID: groupID, StartedAt: entry.StartedAt})
		}
		groups[at].Commands = append(groups[at].Commands, entry.Args)
		if entry.StartedAt.Before(groups[at].StartedAt) {
			groups[at].StartedAt = entry.StartedAt
		}
	}
	matches := matchTurnProcessGroups(groups, candidates)
	for i := range processes {
		if at, ok := index[resourceMatchGroup(processes[i])]; ok && !processes[i].Overhead {
			processes[i].WorkID = matches[at].workID
		}
	}
}

func resourceMatchGroup(entry metrics.ResourceProcessCounters) int {
	if entry.GroupID == 0 {
		return entry.PID
	}
	return entry.GroupID
}
