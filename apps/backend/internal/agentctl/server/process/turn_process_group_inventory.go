package process

import (
	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/common/processidentity"
	"go.uber.org/zap"
)

func (m *Manager) resetTurnProcessGroupTracking(generation uint64, managerID string, agentPID, agentPGID int) {
	m.turnProcessGroupInventoryMu.Lock()
	m.turnProcessGroupInventory = turnProcessGroupInventoryState{
		processGeneration: generation,
		processManagerID:  managerID,
		agentPID:          agentPID,
		agentPGID:         agentPGID,
		groups:            make(map[turnProcessGroupKey]probe.TurnProcessGroup),
	}
	m.turnProcessGroupInventoryMu.Unlock()

	m.turnProcessGroupMu.Lock()
	m.turnProcessGroups = make(map[string]turnProcessGroupIdentity)
	m.turnProcessGroupHandles = make(map[turnProcessGroupKey]string)
	m.turnProcessGroupMu.Unlock()
}

func (m *Manager) turnProcessGroupInventorySnapshot(
	generation uint64,
	managerID string,
) (turnProcessGroupInventoryState, bool) {
	m.turnProcessGroupInventoryMu.Lock()
	defer m.turnProcessGroupInventoryMu.Unlock()
	current := m.turnProcessGroupInventory
	if current.processGeneration != generation || current.processManagerID != managerID || current.groups == nil {
		return turnProcessGroupInventoryState{}, false
	}
	snapshot := current
	snapshot.groups = make(map[turnProcessGroupKey]probe.TurnProcessGroup, len(current.groups))
	for key, group := range current.groups {
		snapshot.groups[key] = group
	}
	return snapshot, true
}

func (m *Manager) storeLiveTurnProcessGroups(
	generation uint64,
	managerID string,
	agentPID, agentPGID int,
	inventory probe.TurnProcessGroupInventory,
) bool {
	m.turnProcessGroupInventoryMu.Lock()
	defer m.turnProcessGroupInventoryMu.Unlock()
	current := &m.turnProcessGroupInventory
	if current.processGeneration != generation || current.processManagerID != managerID ||
		current.groups == nil || current.captured {
		return false
	}
	current.agentPID = agentPID
	current.agentPGID = agentPGID
	current.complete = inventory.Complete
	current.groups = processGroupMap(inventory.Groups)
	return true
}

func (m *Manager) storeRetainedTurnProcessGroups(
	generation uint64,
	managerID string,
	inventory probe.TurnProcessGroupInventory,
) bool {
	m.turnProcessGroupInventoryMu.Lock()
	defer m.turnProcessGroupInventoryMu.Unlock()
	current := &m.turnProcessGroupInventory
	if current.processGeneration != generation || current.processManagerID != managerID ||
		current.groups == nil || !current.captured {
		return false
	}
	current.complete = false
	current.groups = processGroupMap(inventory.Groups)
	return true
}

func processGroupMap(groups []probe.TurnProcessGroup) map[turnProcessGroupKey]probe.TurnProcessGroup {
	result := make(map[turnProcessGroupKey]probe.TurnProcessGroup, len(groups))
	for _, group := range groups {
		key := turnProcessGroupKey{
			leaderPID: group.LeaderPID, processGroupID: group.ProcessGroupID,
			startTimeDatum: group.StartTimeDatum,
		}
		result[key] = group
	}
	return result
}

func groupsFromInventory(groups map[turnProcessGroupKey]probe.TurnProcessGroup) []probe.TurnProcessGroup {
	result := make([]probe.TurnProcessGroup, 0, len(groups))
	for _, group := range groups {
		result = append(result, group)
	}
	return result
}

func (m *Manager) turnProcessGroupHandle(key turnProcessGroupKey) string {
	m.turnProcessGroupMu.Lock()
	defer m.turnProcessGroupMu.Unlock()
	if m.turnProcessGroupHandles == nil {
		m.turnProcessGroupHandles = make(map[turnProcessGroupKey]string)
	}
	handle, ok := m.turnProcessGroupHandles[key]
	if !ok {
		handle = uuid.NewString()
		m.turnProcessGroupHandles[key] = handle
	}
	return handle
}

func (m *Manager) invalidateTurnProcessGroupHandles(generation uint64, managerID string) {
	m.turnProcessGroupMu.Lock()
	defer m.turnProcessGroupMu.Unlock()
	for handle, identity := range m.turnProcessGroups {
		if identity.processGeneration == generation && identity.processManagerID == managerID {
			delete(m.turnProcessGroups, handle)
		}
	}
	for key, handle := range m.turnProcessGroupHandles {
		if identity, exists := m.turnProcessGroups[handle]; !exists ||
			identity.processGeneration == generation && identity.processManagerID == managerID {
			delete(m.turnProcessGroupHandles, key)
		}
	}
}

func (m *Manager) discardTurnProcessGroupTrackingAfterUnexpectedExit(generation uint64) {
	m.turnProcessGroupInventoryMu.Lock()
	current := &m.turnProcessGroupInventory
	discard := current.processGeneration == generation && !current.captured
	if discard {
		current.groups = make(map[turnProcessGroupKey]probe.TurnProcessGroup)
		current.complete = false
	}
	managerID := current.processManagerID
	m.turnProcessGroupInventoryMu.Unlock()
	if discard {
		m.invalidateTurnProcessGroupHandles(generation, managerID)
	}
}

func (m *Manager) captureTurnProcessGroupsBeforeStopLocked() {
	generation := m.ProcessGeneration()
	managerID := m.ProcessManagerID()
	agent := m.liveAgentProcessIdentity()
	if agent == nil {
		m.clearTurnProcessGroupSnapshot(generation, managerID)
		return
	}
	agentctlPGID, err := probe.CurrentProcessGroupID()
	if err != nil || agentctlPGID <= 0 {
		m.logger.Debug("turn process group snapshot unavailable before agent stop",
			zap.Error(err), zap.Int("agent_pid", agent.PID))
		m.setTurnProcessGroupSnapshot(generation, managerID, agent, nil, false)
		return
	}

	previous, found := m.turnProcessGroupInventorySnapshot(generation, managerID)
	if !found {
		m.setTurnProcessGroupSnapshot(generation, managerID, agent, nil, false)
		return
	}
	var mcpCommands []probe.MCPCommand
	if m.cfg != nil {
		mcpCommands = append(mcpCommands, configuredMCPCommands(m.cfg.McpServers)...)
	}
	if m.adapterCfg != nil {
		mcpCommands = append(mcpCommands, adapterMCPCommands(m.adapterCfg.McpServers)...)
	}
	snapshot, err := probe.SnapshotTurnProcessGroups(
		agent.PID, agent.GroupID, agentctlPGID, managerID, mcpCommands,
		groupsFromInventory(previous.groups),
	)
	if err != nil {
		m.logger.Debug("turn process group snapshot failed before agent stop",
			zap.Error(err), zap.Int("agent_pid", agent.PID))
		m.setTurnProcessGroupSnapshot(generation, managerID, agent, nil, false)
		return
	}
	m.setTurnProcessGroupSnapshot(generation, managerID, agent, snapshot.Groups, snapshot.Complete)
}

func (m *Manager) clearTurnProcessGroupSnapshot(generation uint64, managerID string) {
	m.turnProcessGroupInventoryMu.Lock()
	current := &m.turnProcessGroupInventory
	if current.processGeneration == generation && current.processManagerID == managerID {
		current.captured = false
		current.complete = false
		current.groups = make(map[turnProcessGroupKey]probe.TurnProcessGroup)
	}
	m.turnProcessGroupInventoryMu.Unlock()
	m.invalidateTurnProcessGroupHandles(generation, managerID)
}

func (m *Manager) setTurnProcessGroupSnapshot(
	generation uint64,
	managerID string,
	agent *processidentity.Identity,
	groups []probe.TurnProcessGroup,
	complete bool,
) {
	m.turnProcessGroupInventoryMu.Lock()
	current := &m.turnProcessGroupInventory
	if current.processGeneration == generation && current.processManagerID == managerID {
		current.agentPID = agent.PID
		current.agentPGID = agent.GroupID
		current.captured = true
		current.complete = complete
		current.groups = processGroupMap(groups)
	}
	m.turnProcessGroupInventoryMu.Unlock()
}

func (m *Manager) hasVerifiedTurnProcessGroup(identity turnProcessGroupIdentity) bool {
	m.turnProcessGroupInventoryMu.Lock()
	defer m.turnProcessGroupInventoryMu.Unlock()
	current := m.turnProcessGroupInventory
	if current.processGeneration != identity.processGeneration ||
		current.processManagerID != identity.processManagerID || current.agentPID != identity.agentPID ||
		current.agentPGID != identity.agentPGID {
		return false
	}
	if identity.allowAgentAbsent && !current.captured {
		return false
	}
	key := turnProcessGroupKey{
		leaderPID: identity.leaderPID, processGroupID: identity.processGroupID,
		startTimeDatum: identity.startTimeDatum,
	}
	_, exists := current.groups[key]
	return exists
}

func (m *Manager) liveAgentProcessIdentity() *processidentity.Identity {
	return liveIdentity(m.AgentProcessIdentity())
}

func liveIdentity(identity *processidentity.Identity) *processidentity.Identity {
	if identity == nil || identity.Validate() != nil {
		return nil
	}
	state, err := processidentity.Inspect(*identity)
	if err != nil || state != processidentity.StateAlive {
		return nil
	}
	return identity
}

func sameAgentProcessIdentity(left, right *processidentity.Identity) bool {
	return left != nil && right != nil && left.PID == right.PID &&
		left.GroupID == right.GroupID && left.BirthToken == right.BirthToken
}
