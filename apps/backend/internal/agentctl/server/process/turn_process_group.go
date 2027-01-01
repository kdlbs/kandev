package process

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/kandev/kandev/internal/common/securityutil"
)

const maxTurnProcessGroupCommandBytes = 512
const maxTurnProcessGroupCandidates = 512

var (
	errTurnProcessGroupStale       = errors.New("process group is no longer available")
	errTurnProcessGroupUnconfirmed = errors.New("process group exit could not be confirmed")
)

type turnProcessGroupIdentity struct {
	agentPID          int
	agentPGID         int
	agentctlPGID      int
	leaderPID         int
	processGroupID    int
	startTimeDatum    int64
	processGeneration uint64
	processManagerID  string
	members           []probe.ProcessIdentity
	stopAvailable     bool
	allowAgentAbsent  bool
	turnStartedAt     time.Time
}

type turnProcessGroupKey struct {
	leaderPID      int
	processGroupID int
	startTimeDatum int64
}

type turnProcessGroupInventoryState struct {
	processGeneration uint64
	processManagerID  string
	agentPID          int
	agentPGID         int
	captured          bool
	complete          bool
	groups            map[turnProcessGroupKey]probe.TurnProcessGroup
}

type turnProcessGroupListSnapshot struct {
	processGeneration uint64
	processManagerID  string
	agentIdentity     *processidentity.Identity
	agentPID          int
	agentPGID         int
	agentLive         bool
	agentctlPGID      int
	mcpCommands       []probe.MCPCommand
	inventory         turnProcessGroupInventoryState
}

func (m *Manager) ListTurnProcessGroups(
	ctx context.Context,
	req streams.TurnProcessGroupListRequest,
) streams.TurnProcessGroupListResponse {
	unknown := streams.TurnProcessGroupListResponse{Status: streams.TurnProcessGroupListUnknown}
	if m == nil || ctx.Err() != nil || req.TurnStartedAt.IsZero() ||
		len(req.Candidates) > maxTurnProcessGroupCandidates {
		return unknown
	}
	if m.validateTurnProcessGroupListRequest(req) != nil {
		return unknown
	}

	snapshot, ok := m.captureTurnProcessGroupListSnapshot(req)
	if !ok {
		return unknown
	}
	groupInventory, err := probe.ListTurnProcessGroupInventory(
		snapshot.agentPID, snapshot.agentPGID, snapshot.agentctlPGID, req.TurnStartedAt,
		snapshot.processManagerID, snapshot.mcpCommands, groupsFromInventory(snapshot.inventory.groups),
	)
	if err != nil || ctx.Err() != nil || !m.turnProcessGroupListSnapshotCurrent(snapshot) {
		return unknown
	}
	if !m.storeTurnProcessGroupInventory(snapshot, groupInventory) {
		return unknown
	}
	response := m.buildTurnProcessGroupListResponse(req, snapshot, groupInventory)
	if ctx.Err() != nil || !m.turnProcessGroupListSnapshotCurrent(snapshot) {
		m.invalidateTurnProcessGroupHandles(snapshot.processGeneration, snapshot.processManagerID)
		return unknown
	}
	return response
}

func (m *Manager) captureTurnProcessGroupListSnapshot(
	req streams.TurnProcessGroupListRequest,
) (turnProcessGroupListSnapshot, bool) {
	snapshot := turnProcessGroupListSnapshot{
		processGeneration: m.ProcessGeneration(),
		processManagerID:  m.ProcessManagerID(),
	}
	snapshot.agentIdentity = m.liveAgentProcessIdentity()
	snapshot.agentLive = snapshot.agentIdentity != nil
	if snapshot.agentLive {
		snapshot.agentPID = snapshot.agentIdentity.PID
		snapshot.agentPGID = snapshot.agentIdentity.GroupID
	}
	m.mu.RLock()
	if m.cfg != nil {
		snapshot.mcpCommands = append(snapshot.mcpCommands, configuredMCPCommands(m.cfg.McpServers)...)
	}
	if m.adapterCfg != nil {
		snapshot.mcpCommands = append(snapshot.mcpCommands, adapterMCPCommands(m.adapterCfg.McpServers)...)
	}
	m.mu.RUnlock()
	var found bool
	snapshot.inventory, found = m.turnProcessGroupInventorySnapshot(
		snapshot.processGeneration, snapshot.processManagerID,
	)
	if !found {
		return turnProcessGroupListSnapshot{}, false
	}
	if !snapshot.agentLive {
		if !snapshot.inventory.captured {
			return turnProcessGroupListSnapshot{}, false
		}
		snapshot.agentPGID = snapshot.inventory.agentPGID
	}
	var err error
	snapshot.agentctlPGID, err = probe.CurrentProcessGroupID()
	if err != nil || snapshot.agentctlPGID <= 0 {
		return turnProcessGroupListSnapshot{}, false
	}
	return snapshot, true
}

func (m *Manager) turnProcessGroupListSnapshotCurrent(snapshot turnProcessGroupListSnapshot) bool {
	if m.ProcessGeneration() != snapshot.processGeneration ||
		m.ProcessManagerID() != snapshot.processManagerID {
		return false
	}
	return !snapshot.agentLive ||
		sameAgentProcessIdentity(snapshot.agentIdentity, m.liveAgentProcessIdentity())
}

func (m *Manager) storeTurnProcessGroupInventory(
	snapshot turnProcessGroupListSnapshot,
	inventory probe.TurnProcessGroupInventory,
) bool {
	if snapshot.agentLive {
		return m.storeLiveTurnProcessGroups(
			snapshot.processGeneration, snapshot.processManagerID,
			snapshot.agentPID, snapshot.agentPGID, inventory,
		)
	}
	return m.storeRetainedTurnProcessGroups(
		snapshot.processGeneration, snapshot.processManagerID, inventory,
	)
}

func (m *Manager) buildTurnProcessGroupListResponse(
	req streams.TurnProcessGroupListRequest,
	snapshot turnProcessGroupListSnapshot,
	inventory probe.TurnProcessGroupInventory,
) streams.TurnProcessGroupListResponse {
	status := streams.TurnProcessGroupListUnknown
	if snapshot.agentLive && inventory.Complete {
		status = streams.TurnProcessGroupListKnown
	}
	response := streams.TurnProcessGroupListResponse{
		Status: status,
		Groups: make([]streams.TurnProcessGroup, 0, len(inventory.Groups)),
	}
	matches := matchTurnProcessGroups(inventory.Groups, req.Candidates)
	for index, group := range inventory.Groups {
		key := turnProcessGroupKey{
			leaderPID: group.LeaderPID, processGroupID: group.ProcessGroupID,
			startTimeDatum: group.StartTimeDatum,
		}
		handle := m.turnProcessGroupHandle(key)
		match := matches[index]
		identity := turnProcessGroupIdentity{
			agentPID:          snapshot.inventory.agentPID,
			agentPGID:         group.AgentPGID,
			agentctlPGID:      snapshot.agentctlPGID,
			leaderPID:         group.LeaderPID,
			processGroupID:    group.ProcessGroupID,
			startTimeDatum:    group.StartTimeDatum,
			processGeneration: snapshot.processGeneration,
			processManagerID:  snapshot.processManagerID,
			members:           append([]probe.ProcessIdentity(nil), group.Members...),
			stopAvailable:     match.stopAvailable,
			allowAgentAbsent:  snapshot.inventory.captured || !snapshot.agentLive,
			turnStartedAt:     req.TurnStartedAt,
		}
		if snapshot.agentLive {
			identity.agentPID = snapshot.agentPID
			identity.allowAgentAbsent = false
		}
		m.turnProcessGroupMu.Lock()
		if m.turnProcessGroups == nil {
			m.turnProcessGroups = make(map[string]turnProcessGroupIdentity)
		}
		m.turnProcessGroups[handle] = identity
		m.turnProcessGroupMu.Unlock()
		response.Groups = append(response.Groups, streams.TurnProcessGroup{
			Handle:        handle,
			Command:       sanitizedTurnProcessGroupCommand(group.Commands),
			StartedAt:     group.StartedAt,
			MatchedWorkID: match.workID,
			StopAvailable: match.stopAvailable,
		})
	}
	return response
}

type turnProcessGroupMatch struct {
	workID        string
	stopAvailable bool
}

func matchTurnProcessGroups(
	groups []probe.TurnProcessGroup,
	candidates []streams.TurnProcessGroupMatchCandidate,
) []turnProcessGroupMatch {
	candidateGroups := make([][]int, len(candidates))
	groupCandidates := make([][]int, len(groups))
	for groupIndex, group := range groups {
		for candidateIndex, candidate := range candidates {
			if candidate.WorkID == "" || candidate.Command == "" || candidate.StartedAt.IsZero() ||
				group.StartedAt.Before(candidate.StartedAt) ||
				!turnProcessGroupContainsCommand(group.Commands, candidate.Command) {
				continue
			}
			candidateGroups[candidateIndex] = append(candidateGroups[candidateIndex], groupIndex)
			groupCandidates[groupIndex] = append(groupCandidates[groupIndex], candidateIndex)
		}
	}

	matches := make([]turnProcessGroupMatch, len(groups))
	for groupIndex, candidateIndexes := range groupCandidates {
		switch len(candidateIndexes) {
		case 0:
			matches[groupIndex].stopAvailable = true
		case 1:
			candidateIndex := candidateIndexes[0]
			if len(candidateGroups[candidateIndex]) == 1 {
				matches[groupIndex] = turnProcessGroupMatch{
					workID:        candidates[candidateIndex].WorkID,
					stopAvailable: true,
				}
			}
		}
	}
	return matches
}

func turnProcessGroupContainsCommand(commands [][]string, command string) bool {
	for _, args := range commands {
		if processCommandText(args) == command {
			return true
		}
	}
	return false
}

func sanitizedTurnProcessGroupCommand(commands [][]string) string {
	if len(commands) == 0 || len(commands[0]) == 0 {
		return ""
	}
	command := processCommandText(commands[0])
	return truncateCommand(securityutil.Sanitize(command))
}

func truncateCommand(command string) string {
	if len(command) <= maxTurnProcessGroupCommandBytes {
		return command
	}
	cut := maxTurnProcessGroupCommandBytes
	for cut > 0 && !utf8.RuneStart(command[cut]) {
		cut--
	}
	return command[:cut]
}

func processCommandText(args []string) string {
	if script, ok := shellCommandScript(args); ok {
		return script
	}
	return strings.Join(args, " ")
}

func shellCommandScript(args []string) (string, bool) {
	if len(args) < 3 {
		return "", false
	}
	shellName := strings.ToLower(filepath.Base(args[0]))
	switch shellName {
	case "sh", "bash", "zsh", "dash", "fish", "ksh":
	default:
		return "", false
	}
	for index := 1; index+1 < len(args); index++ {
		switch args[index] {
		case "-c", "-lc", "-ic":
			return args[index+1], true
		}
	}
	return "", false
}

func configuredMCPCommands(servers []config.McpServerConfig) []probe.MCPCommand {
	commands := make([]probe.MCPCommand, 0, len(servers))
	for _, server := range servers {
		if command := strings.TrimSpace(server.Command); command != "" {
			commands = append(commands, probe.MCPCommand{Command: command, Args: append([]string(nil), server.Args...)})
		}
	}
	return commands
}

func adapterMCPCommands(servers []adapter.McpServerConfig) []probe.MCPCommand {
	commands := make([]probe.MCPCommand, 0, len(servers))
	for _, server := range servers {
		if command := strings.TrimSpace(server.Command); command != "" {
			commands = append(commands, probe.MCPCommand{Command: command, Args: append([]string(nil), server.Args...)})
		}
	}
	return commands
}

func (m *Manager) StopTurnProcessGroup(ctx context.Context, handle string) error {
	if m == nil || ctx == nil || ctx.Err() != nil || strings.TrimSpace(handle) == "" {
		return errTurnProcessGroupStale
	}
	m.turnProcessGroupMu.Lock()
	identity, ok := m.turnProcessGroups[handle]
	m.turnProcessGroupMu.Unlock()
	if !ok || !identity.stopAvailable || identity.leaderPID != identity.processGroupID {
		return errTurnProcessGroupStale
	}

	hasMembers, agentctlPGID, err := m.inspectTurnProcessGroupForStop(identity, 0)
	if err != nil {
		return err
	}
	if !hasMembers {
		return nil
	}
	if err := m.terminateProcessGroup(identity.processGroupID); err != nil {
		if m.turnProcessGroupExited(identity) {
			return nil
		}
		return errTurnProcessGroupUnconfirmed
	}
	return m.waitAndEscalateTurnProcessGroupStop(identity, agentctlPGID)
}

func (m *Manager) waitAndEscalateTurnProcessGroupStop(
	identity turnProcessGroupIdentity,
	agentctlPGID int,
) error {
	termCtx, cancelTerm := context.WithTimeout(context.Background(), processGroupTerminateGrace)
	exited, waitErr := m.waitTurnProcessGroupExit(termCtx, identity)
	cancelTerm()
	if waitErr != nil {
		return waitErr
	}
	if exited {
		return nil
	}

	hasMembers, _, err := m.inspectTurnProcessGroupForStop(identity, agentctlPGID)
	if err != nil {
		return err
	}
	if !hasMembers {
		return nil
	}
	return m.killTurnProcessGroup(identity)
}

func (m *Manager) inspectTurnProcessGroupForStop(
	identity turnProcessGroupIdentity,
	agentctlPGID int,
) (bool, int, error) {
	agentPID, agentctlPGID, err := m.turnProcessGroupStopBoundary(identity, agentctlPGID)
	if err != nil {
		return false, agentctlPGID, err
	}
	state, err := probe.InspectTurnProcessGroup(
		agentPID, identity.agentPGID, agentctlPGID, identity.leaderPID, identity.processGroupID,
		identity.startTimeDatum, agentPID == 0 && identity.allowAgentAbsent,
	)
	if err != nil {
		return false, agentctlPGID, errTurnProcessGroupUnconfirmed
	}
	if len(state.Members) == 0 {
		return false, agentctlPGID, nil
	}
	if !verifiedTurnProcessGroupMembers(state, identity) || !m.turnProcessGroupStopStillCurrent(identity) {
		return false, agentctlPGID, errTurnProcessGroupStale
	}
	return true, agentctlPGID, nil
}

func (m *Manager) turnProcessGroupStopBoundary(
	identity turnProcessGroupIdentity,
	agentctlPGID int,
) (int, int, error) {
	agentPID, current := m.turnProcessGroupAgentPID(identity)
	if !current {
		return 0, agentctlPGID, errTurnProcessGroupStale
	}
	if agentctlPGID == 0 {
		var err error
		agentctlPGID, err = probe.CurrentProcessGroupID()
		if err != nil || agentctlPGID <= 0 {
			return 0, agentctlPGID, errTurnProcessGroupStale
		}
	}
	if agentctlPGID != identity.agentctlPGID ||
		(identity.agentPGID > 0 && identity.processGroupID == identity.agentPGID) ||
		identity.processGroupID == identity.agentctlPGID {
		return 0, agentctlPGID, errTurnProcessGroupStale
	}
	return agentPID, agentctlPGID, nil
}

func verifiedTurnProcessGroupMembers(
	state probe.TurnProcessGroupState,
	identity turnProcessGroupIdentity,
) bool {
	return matchesAgentProcessGroup(state.AgentPGID, identity.agentPGID) &&
		state.LeaderMatches &&
		hasOriginalProcessGroupMember(state.Members, identity.members)
}

func (m *Manager) turnProcessGroupStopStillCurrent(identity turnProcessGroupIdentity) bool {
	_, current := m.turnProcessGroupAgentPID(identity)
	return current && m.hasVerifiedTurnProcessGroup(identity)
}

func (m *Manager) killTurnProcessGroup(identity turnProcessGroupIdentity) error {
	if err := m.killProcessGroup(identity.processGroupID); err != nil {
		if m.turnProcessGroupExited(identity) {
			return nil
		}
		return errTurnProcessGroupUnconfirmed
	}
	killCtx, cancelKill := context.WithTimeout(context.Background(), processDefaultExitGrace)
	defer cancelKill()
	exited, waitErr := m.waitTurnProcessGroupExit(killCtx, identity)
	if waitErr != nil {
		return waitErr
	}
	if !exited {
		return errTurnProcessGroupUnconfirmed
	}
	return nil
}

func (m *Manager) turnProcessGroupExited(identity turnProcessGroupIdentity) bool {
	agentPID, current := m.turnProcessGroupAgentPID(identity)
	if !current {
		return false
	}
	state, err := probe.InspectTurnProcessGroup(
		agentPID, identity.agentPGID, identity.agentctlPGID, identity.leaderPID,
		identity.processGroupID, identity.startTimeDatum, agentPID == 0 && identity.allowAgentAbsent,
	)
	return err == nil && len(state.Members) == 0
}

func (m *Manager) waitTurnProcessGroupExit(
	ctx context.Context,
	identity turnProcessGroupIdentity,
) (bool, error) {
	ticker := time.NewTicker(processGroupPollInterval)
	defer ticker.Stop()
	for {
		agentPID, current := m.turnProcessGroupAgentPID(identity)
		if !current {
			return false, errTurnProcessGroupStale
		}
		state, err := probe.InspectTurnProcessGroup(
			agentPID, identity.agentPGID, identity.agentctlPGID, identity.leaderPID,
			identity.processGroupID, identity.startTimeDatum, agentPID == 0 && identity.allowAgentAbsent,
		)
		if err != nil {
			return false, errTurnProcessGroupUnconfirmed
		}
		if len(state.Members) == 0 {
			return true, nil
		}
		if !matchesAgentProcessGroup(state.AgentPGID, identity.agentPGID) || !state.LeaderMatches ||
			!hasOriginalProcessGroupMember(state.Members, identity.members) {
			return false, errTurnProcessGroupStale
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-ticker.C:
		}
	}
}

func (m *Manager) turnProcessGroupAgentPID(identity turnProcessGroupIdentity) (int, bool) {
	if m == nil || m.ProcessManagerID() != identity.processManagerID ||
		m.ProcessGeneration() != identity.processGeneration {
		return 0, false
	}
	if agent := m.liveAgentProcessIdentity(); agent != nil {
		if agent.PID != identity.agentPID || agent.GroupID != identity.agentPGID {
			return 0, false
		}
		return agent.PID, true
	}
	if identity.allowAgentAbsent {
		return 0, true
	}
	return 0, false
}

func matchesAgentProcessGroup(current, original int) bool {
	return current == 0 || current == original
}

func hasOriginalProcessGroupMember(current, original []probe.ProcessIdentity) bool {
	for _, member := range current {
		for _, known := range original {
			if member.PID == known.PID && member.StartTimeDatum == known.StartTimeDatum {
				return true
			}
		}
	}
	return false
}

func (m *Manager) validateTurnProcessGroupListRequest(req streams.TurnProcessGroupListRequest) error {
	if req.TurnStartedAt.IsZero() || req.TurnStartedAt.After(time.Now().Add(time.Minute)) {
		return fmt.Errorf("invalid turn start")
	}
	for _, candidate := range req.Candidates {
		if len(candidate.Command) > 16*1024 || len(candidate.WorkID) > 512 {
			return fmt.Errorf("invalid workload match candidate")
		}
	}
	return nil
}
