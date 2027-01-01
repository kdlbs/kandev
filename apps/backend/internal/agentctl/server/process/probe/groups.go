package probe

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

var errTurnProcessGroupInventoryUnavailable = errors.New("turn process group inventory unavailable")

const maxTurnProcessGroupMembers = 512

type TurnProcessGroup struct {
	LeaderPID      int
	ProcessGroupID int
	AgentPGID      int
	StartedAt      time.Time
	StartTimeDatum int64
	Commands       [][]string
	Members        []ProcessIdentity
}

type ProcessIdentity struct {
	PID            int
	StartTimeDatum int64
}

type TurnProcessGroupState struct {
	AgentPGID     int
	LeaderMatches bool
	Members       []ProcessIdentity
}

type TurnProcessGroupInventory struct {
	Groups   []TurnProcessGroup
	Complete bool
}

type MCPCommand struct {
	Command string
	Args    []string
}

type processCommandReader interface {
	ReadCommandLine(pid int) ([]string, error)
}

func ListTurnProcessGroups(
	agentPID, agentctlPGID int,
	turnStartedAt time.Time,
	providerWorkloadID string,
	mcpCommands []MCPCommand,
) ([]TurnProcessGroup, error) {
	inventory, err := ListTurnProcessGroupInventory(
		agentPID, 0, agentctlPGID, turnStartedAt, providerWorkloadID, mcpCommands, nil,
	)
	return inventory.Groups, err
}

func ListTurnProcessGroupInventory(
	agentPID, agentPGID, agentctlPGID int,
	turnStartedAt time.Time,
	providerWorkloadID string,
	mcpCommands []MCPCommand,
	recorded []TurnProcessGroup,
) (TurnProcessGroupInventory, error) {
	return readTurnProcessGroupInventory(
		agentPID, agentPGID, agentctlPGID, turnStartedAt, providerWorkloadID, mcpCommands, recorded,
	)
}

func SnapshotTurnProcessGroups(
	agentPID, agentPGID, agentctlPGID int,
	providerWorkloadID string,
	mcpCommands []MCPCommand,
	recorded []TurnProcessGroup,
) (TurnProcessGroupInventory, error) {
	return readTurnProcessGroupInventory(
		agentPID, agentPGID, agentctlPGID, time.Time{}, providerWorkloadID, mcpCommands, recorded,
	)
}

func readTurnProcessGroupInventory(
	agentPID, expectedAgentPGID, agentctlPGID int,
	turnStartedAt time.Time,
	providerWorkloadID string,
	mcpCommands []MCPCommand,
	recorded []TurnProcessGroup,
) (TurnProcessGroupInventory, error) {
	reader := platformProcessTableReader()
	if reader == nil || agentctlPGID <= 0 {
		return TurnProcessGroupInventory{}, errTurnProcessGroupInventoryUnavailable
	}
	commandReader, ok := reader.(processCommandReader)
	if !ok {
		return TurnProcessGroupInventory{}, errTurnProcessGroupInventoryUnavailable
	}
	table, err := reader.ReadProcessTable()
	if err != nil {
		return TurnProcessGroupInventory{}, fmt.Errorf("%w: %v", errTurnProcessGroupInventoryUnavailable, err)
	}
	return collectTurnProcessGroupInventory(
		reader, commandReader, table, agentPID, expectedAgentPGID, agentctlPGID,
		turnStartedAt, providerWorkloadID, mcpCommands, recorded,
	)
}

func CurrentProcessGroupID() (int, error) {
	if platformProcessTableReader() == nil {
		return 0, errTurnProcessGroupInventoryUnavailable
	}
	return currentProcessGroupID()
}

func ProcessGroupMembers(pgid int) ([]ProcessIdentity, error) {
	reader := platformProcessTableReader()
	if reader == nil || pgid <= 0 {
		return nil, errTurnProcessGroupInventoryUnavailable
	}
	table, err := reader.ReadProcessTable()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errTurnProcessGroupInventoryUnavailable, err)
	}
	members := processGroupMembers(table, pgid)
	identities := make([]ProcessIdentity, 0, len(members))
	for _, member := range members {
		identities = append(identities, ProcessIdentity{
			PID:            member.PID,
			StartTimeDatum: member.StartTimeDatum,
		})
	}
	return identities, nil
}

func InspectTurnProcessGroup(
	agentPID, expectedAgentPGID, agentctlPGID, leaderPID, pgid int,
	startTimeDatum int64,
	allowAgentAbsent bool,
) (TurnProcessGroupState, error) {
	reader := platformProcessTableReader()
	if reader == nil || invalidTurnProcessGroupInspection(
		agentPID, expectedAgentPGID, agentctlPGID, leaderPID, pgid, startTimeDatum, allowAgentAbsent,
	) {
		return TurnProcessGroupState{}, errTurnProcessGroupInventoryUnavailable
	}
	table, err := reader.ReadProcessTable()
	if err != nil {
		return TurnProcessGroupState{}, fmt.Errorf("%w: %v", errTurnProcessGroupInventoryUnavailable, err)
	}
	return inspectTurnProcessGroup(table, agentPID, expectedAgentPGID, leaderPID, pgid, startTimeDatum)
}

func invalidTurnProcessGroupInspection(
	agentPID, expectedAgentPGID, agentctlPGID, leaderPID, pgid int,
	startTimeDatum int64,
	allowAgentAbsent bool,
) bool {
	return (agentPID <= 0 && !allowAgentAbsent) || expectedAgentPGID <= 0 ||
		agentctlPGID <= 0 || leaderPID <= 0 || pgid <= 0 ||
		leaderPID != pgid || startTimeDatum == 0
}

func inspectTurnProcessGroup(
	table []processInfo,
	agentPID, agentPGID, leaderPID, pgid int,
	startTimeDatum int64,
) (TurnProcessGroupState, error) {
	if agentPID > 0 {
		agent, found := processByPID(table, agentPID)
		if !found || agent.PGID != agentPGID {
			return TurnProcessGroupState{}, errTurnProcessGroupInventoryUnavailable
		}
	}
	members := processGroupMembers(table, pgid)
	state := TurnProcessGroupState{
		AgentPGID: agentPGID,
		Members:   make([]ProcessIdentity, 0, len(members)),
	}
	for _, member := range members {
		state.Members = append(state.Members, ProcessIdentity{
			PID:            member.PID,
			StartTimeDatum: member.StartTimeDatum,
		})
		if member.PID == leaderPID && member.PGID == pgid && member.StartTimeDatum == startTimeDatum {
			state.LeaderMatches = true
		}
	}
	return state, nil
}

func collectTurnProcessGroupInventory(
	reader processTableReader,
	commandReader processCommandReader,
	table []processInfo,
	agentPID, expectedAgentPGID, agentctlPGID int,
	turnStartedAt time.Time,
	providerWorkloadID string,
	mcpCommands []MCPCommand,
	recorded []TurnProcessGroup,
) (TurnProcessGroupInventory, error) {
	if reader == nil || commandReader == nil || agentctlPGID <= 0 {
		return TurnProcessGroupInventory{}, errTurnProcessGroupInventoryUnavailable
	}

	agentPID, agentPGID, agentFound, err := resolveTurnProcessGroupAgent(
		table, agentPID, expectedAgentPGID, recorded,
	)
	if err != nil {
		return TurnProcessGroupInventory{}, errTurnProcessGroupInventoryUnavailable
	}
	envReader, canReadEnvironment := reader.(providerEnvironmentReader)
	turnStart := truncatedTurnStart(reader, turnStartedAt)
	complete := agentFound
	descendants := turnProcessGroupDescendants(table, agentPID, agentFound)
	groupsByIdentity, recordedComplete := collectRecordedTurnProcessGroups(
		commandReader, table, agentPGID, turnStart, recorded,
	)
	complete = complete && recordedComplete
	if agentFound {
		liveGroups, liveComplete := collectLiveTurnProcessGroups(
			envReader, canReadEnvironment, commandReader, table,
			agentPGID, agentctlPGID, turnStart, providerWorkloadID, descendants,
		)
		complete = complete && liveComplete
		mergeTurnProcessGroups(groupsByIdentity, liveGroups)
	}
	mcpInspectionPIDs := turnProcessGroupMCPInspectionPIDs(table, groupsByIdentity, descendants, agentPID)
	mcpRoots, uncertainMCPProcesses, hasAmbiguousMCP, mcpComplete := matchingMCPProcessIDs(
		commandReader, table, mcpInspectionPIDs, agentPID, agentctlPGID, mcpCommands,
	)
	complete = complete && mcpComplete && !hasAmbiguousMCP
	groups := filteredTurnProcessGroups(table, groupsByIdentity, mcpRoots, uncertainMCPProcesses)
	return TurnProcessGroupInventory{Groups: groups, Complete: complete}, nil
}

func resolveTurnProcessGroupAgent(
	table []processInfo,
	agentPID, expectedAgentPGID int,
	recorded []TurnProcessGroup,
) (int, int, bool, error) {
	agentPGID := 0
	agentFound := false
	if agentPID > 0 {
		agent, found := processByPID(table, agentPID)
		agentFound = found && agent.PGID > 0 &&
			(expectedAgentPGID == 0 || agent.PGID == expectedAgentPGID)
		if agentFound {
			agentPGID = agent.PGID
		}
	}
	if !agentFound {
		agentPID = 0
		agentPGID = expectedAgentPGID
	}
	if agentPGID <= 0 {
		var valid bool
		agentPGID, valid = recordedAgentProcessGroup(recorded)
		if !valid {
			return 0, 0, false, errTurnProcessGroupInventoryUnavailable
		}
	}
	if agentPGID <= 0 || (!agentFound && len(recorded) == 0) {
		return 0, 0, false, errTurnProcessGroupInventoryUnavailable
	}
	return agentPID, agentPGID, agentFound, nil
}

func recordedAgentProcessGroup(recorded []TurnProcessGroup) (int, bool) {
	agentPGID := 0
	for _, group := range recorded {
		if group.AgentPGID <= 0 {
			continue
		}
		if agentPGID != 0 && agentPGID != group.AgentPGID {
			return 0, false
		}
		agentPGID = group.AgentPGID
	}
	return agentPGID, true
}

func truncatedTurnStart(reader processTableReader, startedAt time.Time) time.Time {
	if startedAt.IsZero() {
		return time.Time{}
	}
	return startedAt.Truncate(reader.Resolution())
}

func turnProcessGroupDescendants(table []processInfo, agentPID int, agentFound bool) map[int]struct{} {
	descendants := make(map[int]struct{})
	if !agentFound {
		return descendants
	}
	for _, process := range transitiveDescendants(table, agentPID) {
		descendants[process.PID] = struct{}{}
	}
	return descendants
}

func collectRecordedTurnProcessGroups(
	commandReader processCommandReader,
	table []processInfo,
	agentPGID int,
	turnStart time.Time,
	recorded []TurnProcessGroup,
) (map[turnProcessGroupKey]TurnProcessGroup, bool) {
	groups := make(map[turnProcessGroupKey]TurnProcessGroup, len(recorded))
	complete := true
	for _, previous := range recorded {
		leader, found := processByPID(table, previous.LeaderPID)
		if !recordedGroupLeaderMatches(leader, found, previous, turnStart) {
			continue
		}
		group, include, groupComplete := readTurnProcessGroup(commandReader, table, leader, agentPGID)
		complete = complete && groupComplete
		if include {
			groups[turnProcessGroupKeyFor(group)] = group
		}
	}
	return groups, complete
}

func recordedGroupLeaderMatches(
	leader processInfo,
	found bool,
	previous TurnProcessGroup,
	turnStart time.Time,
) bool {
	return found && leader.PID == leader.PGID && leader.PGID == previous.ProcessGroupID &&
		leader.StartTimeDatum == previous.StartTimeDatum && startedAtOrAfter(leader, turnStart)
}

func collectLiveTurnProcessGroups(
	envReader providerEnvironmentReader,
	canReadEnvironment bool,
	commandReader processCommandReader,
	table []processInfo,
	agentPGID, agentctlPGID int,
	turnStart time.Time,
	providerWorkloadID string,
	descendants map[int]struct{},
) (map[turnProcessGroupKey]TurnProcessGroup, bool) {
	groups := make(map[turnProcessGroupKey]TurnProcessGroup)
	complete := true
	for _, leader := range table {
		if !isTurnProcessGroupLeader(leader, turnStart, agentPGID, agentctlPGID) {
			continue
		}
		owned, ownershipComplete := turnProcessGroupCandidateOwned(
			envReader, canReadEnvironment, leader, providerWorkloadID, descendants,
		)
		complete = complete && ownershipComplete
		if !owned {
			continue
		}
		group, include, groupComplete := readTurnProcessGroup(commandReader, table, leader, agentPGID)
		complete = complete && groupComplete
		if include {
			groups[turnProcessGroupKeyFor(group)] = group
		}
	}
	return groups, complete
}

func turnProcessGroupCandidateOwned(
	envReader providerEnvironmentReader,
	canReadEnvironment bool,
	leader processInfo,
	providerWorkloadID string,
	descendants map[int]struct{},
) (bool, bool) {
	if _, isDescendant := descendants[leader.PID]; isDescendant {
		return true, true
	}
	if !canReadEnvironment || providerWorkloadID == "" {
		return false, false
	}
	matchesOwner, err := envReader.HasProviderWorkloadID(leader.PID, providerWorkloadID)
	if err != nil {
		return false, false
	}
	return matchesOwner && candidateStillMatches(envReader, leader), true
}

func mergeTurnProcessGroups(
	target, source map[turnProcessGroupKey]TurnProcessGroup,
) {
	for key, group := range source {
		target[key] = group
	}
}

func turnProcessGroupMCPInspectionPIDs(
	table []processInfo,
	groups map[turnProcessGroupKey]TurnProcessGroup,
	descendants map[int]struct{},
	agentPID int,
) map[int]struct{} {
	processIDs := make(map[int]struct{})
	for _, group := range groups {
		addMCPInspectionPIDs(processIDs, table, group, descendants, agentPID)
	}
	return processIDs
}

func filteredTurnProcessGroups(
	table []processInfo,
	groupsByIdentity map[turnProcessGroupKey]TurnProcessGroup,
	mcpRoots, uncertainMCPProcesses map[int]struct{},
) []TurnProcessGroup {
	excluded := processAndDescendantIDs(table, mcpRoots)
	for pid := range processAndDescendantIDs(table, uncertainMCPProcesses) {
		excluded[pid] = struct{}{}
	}
	groups := make([]TurnProcessGroup, 0, len(groupsByIdentity))
	for key, group := range groupsByIdentity {
		if !processGroupContainsAny(group.Members, excluded) {
			groups = append(groups, group)
			continue
		}
		delete(groupsByIdentity, key)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].LeaderPID < groups[j].LeaderPID
	})
	return groups
}

type turnProcessGroupKey struct {
	leaderPID      int
	processGroupID int
	startTimeDatum int64
}

func turnProcessGroupKeyFor(group TurnProcessGroup) turnProcessGroupKey {
	return turnProcessGroupKey{
		leaderPID:      group.LeaderPID,
		processGroupID: group.ProcessGroupID,
		startTimeDatum: group.StartTimeDatum,
	}
}

func readTurnProcessGroup(
	commandReader processCommandReader,
	table []processInfo,
	leader processInfo,
	agentPGID int,
) (TurnProcessGroup, bool, bool) {
	members := processGroupMembers(table, leader.PGID)
	if len(members) == 0 || len(members) > maxTurnProcessGroupMembers {
		return TurnProcessGroup{}, false, false
	}
	sort.Slice(members, func(i, j int) bool {
		iIsLeader := members[i].PID == leader.PID
		jIsLeader := members[j].PID == leader.PID
		if iIsLeader != jIsLeader {
			return iIsLeader
		}
		return members[i].PID < members[j].PID
	})
	commands := make([][]string, 0, len(members))
	for _, member := range members {
		args, err := commandReader.ReadCommandLine(member.PID)
		if err != nil || len(args) == 0 {
			return TurnProcessGroup{}, false, false
		}
		commands = append(commands, args)
	}
	identities := make([]ProcessIdentity, 0, len(members))
	for _, member := range members {
		identities = append(identities, ProcessIdentity{
			PID:            member.PID,
			StartTimeDatum: member.StartTimeDatum,
		})
	}
	return TurnProcessGroup{
		LeaderPID:      leader.PID,
		ProcessGroupID: leader.PGID,
		AgentPGID:      agentPGID,
		StartedAt:      leader.StartTime,
		StartTimeDatum: leader.StartTimeDatum,
		Commands:       commands,
		Members:        identities,
	}, true, true
}

func startedAtOrAfter(process processInfo, truncatedTurnStart time.Time) bool {
	return truncatedTurnStart.IsZero() || !process.StartTime.Before(truncatedTurnStart)
}

func processByPID(table []processInfo, pid int) (processInfo, bool) {
	for _, process := range table {
		if process.PID == pid {
			return process, true
		}
	}
	return processInfo{}, false
}

func isTurnProcessGroupLeader(process processInfo, turnStart time.Time, agentPGID, agentctlPGID int) bool {
	return !process.Zombie &&
		process.PID > 0 &&
		process.PID == process.PGID &&
		process.PGID != agentPGID &&
		process.PGID != agentctlPGID &&
		!process.StartTime.Before(turnStart)
}

func processGroupMembers(table []processInfo, pgid int) []processInfo {
	members := make([]processInfo, 0)
	for _, process := range table {
		if process.PGID == pgid && !process.Zombie {
			members = append(members, process)
		}
	}
	return members
}

func addMCPInspectionPIDs(
	processIDs map[int]struct{},
	table []processInfo,
	group TurnProcessGroup,
	descendants map[int]struct{},
	agentPID int,
) {
	for _, member := range group.Members {
		processIDs[member.PID] = struct{}{}
		current, found := processByPID(table, member.PID)
		for found && current.PID != agentPID {
			if _, isAgentDescendant := descendants[current.PID]; !isAgentDescendant {
				break
			}
			parent, foundParent := processByPID(table, current.PPID)
			if !foundParent || parent.PID == agentPID {
				break
			}
			processIDs[parent.PID] = struct{}{}
			current = parent
			found = true
		}
	}
}

func matchingMCPProcessIDs(
	commandReader processCommandReader,
	table []processInfo,
	candidatePIDs map[int]struct{},
	agentPID, agentctlPGID int,
	mcpCommands []MCPCommand,
) (map[int]struct{}, map[int]struct{}, bool, bool) {
	roots := make(map[int]struct{})
	uncertainRoots := make(map[int]struct{})
	if len(mcpCommands) == 0 {
		return roots, uncertainRoots, false, true
	}
	ambiguousPIDs := make(map[int]struct{})
	complete := true
	for pid := range candidatePIDs {
		process, found := processByPID(table, pid)
		if !found || pid == agentPID || (agentctlPGID > 0 && process.PGID == agentctlPGID) {
			continue
		}
		args, err := commandReader.ReadCommandLine(pid)
		if err != nil || len(args) == 0 {
			complete = false
			uncertainRoots[pid] = struct{}{}
			continue
		}
		exact, programOnly := matchConfiguredMCPProcess(args, mcpCommands)
		if exact || programOnly {
			roots[pid] = struct{}{}
			if programOnly {
				ambiguousPIDs[pid] = struct{}{}
			}
		}
	}
	ambiguous := false
	for pid := range ambiguousPIDs {
		if hasExactMCPAncestor(table, pid, roots, ambiguousPIDs) {
			delete(ambiguousPIDs, pid)
			continue
		}
		ambiguous = true
	}
	for pid := range ambiguousPIDs {
		if hasExactMCPAncestor(table, pid, roots, ambiguousPIDs) {
			delete(roots, pid)
		}
	}
	return roots, uncertainRoots, ambiguous, complete
}

func hasExactMCPAncestor(table []processInfo, pid int, roots, ambiguousPIDs map[int]struct{}) bool {
	current, found := processByPID(table, pid)
	seen := make(map[int]struct{})
	for found && current.PPID > 0 {
		parentPID := current.PPID
		if _, alreadySeen := seen[parentPID]; alreadySeen {
			return false
		}
		seen[parentPID] = struct{}{}
		if _, ambiguous := ambiguousPIDs[parentPID]; !ambiguous {
			if _, exact := roots[parentPID]; exact {
				return true
			}
		}
		current, found = processByPID(table, parentPID)
	}
	return false
}

func processAndDescendantIDs(table []processInfo, roots map[int]struct{}) map[int]struct{} {
	excluded := make(map[int]struct{}, len(roots))
	for pid := range roots {
		excluded[pid] = struct{}{}
		if _, found := processByPID(table, pid); !found {
			continue
		}
		for _, descendant := range transitiveDescendants(table, pid) {
			excluded[descendant.PID] = struct{}{}
		}
	}
	return excluded
}

func processGroupContainsAny(members []ProcessIdentity, processIDs map[int]struct{}) bool {
	for _, member := range members {
		if _, excluded := processIDs[member.PID]; excluded {
			return true
		}
	}
	return false
}
