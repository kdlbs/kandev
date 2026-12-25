package probe

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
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
	if reader == nil || (agentPID <= 0 && !allowAgentAbsent) || expectedAgentPGID <= 0 ||
		agentctlPGID <= 0 || leaderPID <= 0 || pgid <= 0 || leaderPID != pgid || startTimeDatum == 0 {
		return TurnProcessGroupState{}, errTurnProcessGroupInventoryUnavailable
	}
	table, err := reader.ReadProcessTable()
	if err != nil {
		return TurnProcessGroupState{}, fmt.Errorf("%w: %v", errTurnProcessGroupInventoryUnavailable, err)
	}
	agentPGID := expectedAgentPGID
	if agentPID > 0 {
		agent, found := processByPID(table, agentPID)
		if !found || agent.PGID != expectedAgentPGID {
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

	agentPGID := 0
	agentFound := false
	if agentPID > 0 {
		agent, found := processByPID(table, agentPID)
		if found && agent.PGID > 0 && (expectedAgentPGID == 0 || agent.PGID == expectedAgentPGID) {
			agentPGID = agent.PGID
			agentFound = true
		}
	}
	if !agentFound {
		agentPID = 0
		agentPGID = expectedAgentPGID
	}
	if agentPGID <= 0 {
		for _, group := range recorded {
			if group.AgentPGID <= 0 {
				continue
			}
			if agentPGID != 0 && agentPGID != group.AgentPGID {
				return TurnProcessGroupInventory{}, errTurnProcessGroupInventoryUnavailable
			}
			agentPGID = group.AgentPGID
		}
	}
	if agentPGID <= 0 || (!agentFound && len(recorded) == 0) {
		return TurnProcessGroupInventory{}, errTurnProcessGroupInventoryUnavailable
	}
	envReader, canReadEnvironment := reader.(providerEnvironmentReader)
	turnStart := time.Time{}
	if !turnStartedAt.IsZero() {
		turnStart = turnStartedAt.Truncate(reader.Resolution())
	}
	complete := agentFound
	descendants := make(map[int]struct{})
	mcpInspectionPIDs := make(map[int]struct{})
	if agentFound {
		for _, process := range transitiveDescendants(table, agentPID) {
			descendants[process.PID] = struct{}{}
		}
	}

	groupsByIdentity := make(map[turnProcessGroupKey]TurnProcessGroup, len(recorded))
	for _, previous := range recorded {
		leader, found := processByPID(table, previous.LeaderPID)
		if !found || leader.PID != leader.PGID || leader.PGID != previous.ProcessGroupID ||
			leader.StartTimeDatum != previous.StartTimeDatum || !startedAtOrAfter(leader, turnStart) {
			continue
		}
		group, include, groupComplete := readTurnProcessGroup(
			commandReader, table, leader, agentPGID,
		)
		complete = complete && groupComplete
		if include {
			groupsByIdentity[turnProcessGroupKeyFor(group)] = group
		}
	}

	if agentFound {
		for _, leader := range table {
			if !isTurnProcessGroupLeader(leader, turnStart, agentPGID, agentctlPGID) {
				continue
			}
			if _, isDescendant := descendants[leader.PID]; !isDescendant {
				if !canReadEnvironment || providerWorkloadID == "" {
					complete = false
					continue
				}
				matchesOwner, err := envReader.HasProviderWorkloadID(leader.PID, providerWorkloadID)
				if err != nil {
					complete = false
					continue
				}
				if !matchesOwner || !candidateStillMatches(envReader, leader) {
					continue
				}
			}

			group, include, groupComplete := readTurnProcessGroup(
				commandReader, table, leader, agentPGID,
			)
			complete = complete && groupComplete
			if include {
				groupsByIdentity[turnProcessGroupKeyFor(group)] = group
			}
		}
	}

	for _, group := range groupsByIdentity {
		addMCPInspectionPIDs(mcpInspectionPIDs, table, group, descendants, agentPID)
	}
	mcpRoots, uncertainMCPProcesses, hasAmbiguousMCP, mcpComplete := matchingMCPProcessIDs(
		commandReader, table, mcpInspectionPIDs, agentPID, agentctlPGID, mcpCommands,
	)
	complete = complete && mcpComplete && !hasAmbiguousMCP
	excludedMCPProcesses := processAndDescendantIDs(table, mcpRoots)
	for pid := range processAndDescendantIDs(table, uncertainMCPProcesses) {
		excludedMCPProcesses[pid] = struct{}{}
	}
	for key, group := range groupsByIdentity {
		if processGroupContainsAny(group.Members, excludedMCPProcesses) {
			delete(groupsByIdentity, key)
		}
	}

	groups := make([]TurnProcessGroup, 0, len(groupsByIdentity))
	for _, group := range groupsByIdentity {
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].LeaderPID < groups[j].LeaderPID
	})
	return TurnProcessGroupInventory{Groups: groups, Complete: complete}, nil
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
		if !found || pid == agentPID || process.PGID == agentctlPGID {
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

func matchConfiguredMCPProcess(args []string, mcpCommands []MCPCommand) (exact, programOnly bool) {
	if len(args) == 0 {
		return false, false
	}
	args = expandNpmProcessTitle(args)
	processName := filepath.Base(args[0])
	for _, command := range mcpCommands {
		if isExactMCPCommand(args, command) {
			return true, false
		}
		if npxLauncherMatches(args, command) {
			return true, false
		}
		if npxLauncherMayMatch(args, command) {
			programOnly = true
		}
		if npxLauncherProgramMatches(args, command) {
			programOnly = true
		}
		if matchesNpxCacheExecutable(args, command) ||
			(isNpxCacheProcess(args) && hasConfiguredNpxMCPCommand(mcpCommands)) {
			programOnly = true
		}
		if mayBeInterpreterLaunchedCommand(args, command) {
			programOnly = true
		}
	}
	for _, command := range mcpCommands {
		commandName := filepath.Base(strings.TrimSpace(command.Command))
		if commandName == "" || processName != commandName || isNpxCommand(command.Command) {
			continue
		}
		if len(args)-1 != len(command.Args) {
			programOnly = true
			continue
		}
		matchesArgs := true
		for index, argument := range command.Args {
			if args[index+1] != argument {
				matchesArgs = false
				break
			}
		}
		if matchesArgs {
			return true, false
		}
		programOnly = true
	}
	return false, programOnly
}

func isExactMCPCommand(args []string, command MCPCommand) bool {
	commandName := filepath.Base(strings.TrimSpace(command.Command))
	if commandName == "" {
		return false
	}
	if filepath.Base(args[0]) == commandName {
		return equalCommandArguments(args[1:], command.Args)
	}
	if len(args) > 1 && strings.TrimSpace(args[1]) == strings.TrimSpace(command.Command) {
		return equalCommandArguments(args[2:], command.Args)
	}
	return false
}

func mayBeInterpreterLaunchedCommand(args []string, command MCPCommand) bool {
	if len(args) < 2 {
		return false
	}
	commandName := filepath.Base(strings.TrimSpace(command.Command))
	return commandName != "" &&
		filepath.Base(args[1]) == commandName &&
		strings.TrimSpace(args[1]) != strings.TrimSpace(command.Command)
}

func equalCommandArguments(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	for index := range expected {
		if actual[index] != expected[index] {
			return false
		}
	}
	return true
}

func expandNpmProcessTitle(args []string) []string {
	if len(args) == 0 ||
		args[0] != "npm exec" && args[0] != "npm x" &&
			!strings.HasPrefix(args[0], "npm exec ") && !strings.HasPrefix(args[0], "npm x ") {
		return args
	}
	tokens := strings.Fields(args[0])
	for _, arg := range args[1:] {
		if arg != "" {
			tokens = append(tokens, arg)
		}
	}
	return tokens
}

func isNpxCommand(command string) bool {
	base := filepath.Base(strings.TrimSpace(command))
	return base == "npx" || base == "npx.cmd"
}

func npxLauncherMatches(args []string, command MCPCommand) bool {
	configuredPackage, configuredArgs, configured := configuredNpxInvocation(command)
	if !configured || len(args) == 0 {
		return false
	}
	processPackage, processArgs, process := processNpxInvocation(args)
	if !process || processPackage != configuredPackage {
		return false
	}
	return equalCommandArguments(processArgs, configuredArgs)
}

func npxLauncherMayMatch(args []string, command MCPCommand) bool {
	configuredPackage, _, configured := configuredNpxInvocation(command)
	if !configured || len(args) == 0 {
		return false
	}
	processPackage, _, process := processNpxInvocation(args)
	return process && processPackage == configuredPackage
}

func npxLauncherProgramMatches(args []string, command MCPCommand) bool {
	if _, _, configured := configuredNpxInvocation(command); !configured || len(args) == 0 {
		return false
	}
	switch filepath.Base(args[0]) {
	case "npx", "npx.cmd":
		return true
	case "npm", "npm.cmd":
		return len(args) == 1 || len(args) > 1 && (args[1] == "exec" || args[1] == "x")
	default:
		return len(args) > 1 && isNpxLauncherScript(args[1])
	}
}

func configuredNpxInvocation(command MCPCommand) (string, []string, bool) {
	commandName := filepath.Base(strings.TrimSpace(command.Command))
	switch commandName {
	case "npx", "npx.cmd":
		return parseNpxArguments(command.Args)
	case "npm", "npm.cmd":
		if len(command.Args) < 2 || command.Args[0] != "exec" && command.Args[0] != "x" {
			return "", nil, false
		}
		return parseNpxArguments(command.Args[1:])
	default:
		return "", nil, false
	}
}

func processNpxInvocation(args []string) (string, []string, bool) {
	if len(args) == 0 {
		return "", nil, false
	}
	switch filepath.Base(args[0]) {
	case "npx", "npx.cmd":
		return parseNpxArguments(args[1:])
	case "npm", "npm.cmd":
		if len(args) < 3 || args[1] != "exec" && args[1] != "x" {
			return "", nil, false
		}
		return parseNpxArguments(args[2:])
	default:
		if len(args) < 2 || !isNpxLauncherScript(args[1]) {
			return "", nil, false
		}
		return parseNpxArguments(args[2:])
	}
}

func isNpxLauncherScript(script string) bool {
	name := filepath.Base(script)
	return name == "npx" || name == "npx-cli.js" || name == "npx-cli"
}

func parseNpxArguments(args []string) (string, []string, bool) {
	packageIndex := 0
	for packageIndex < len(args) {
		if args[packageIndex] != "-y" && args[packageIndex] != "--yes" && args[packageIndex] != "--" {
			break
		}
		packageIndex++
	}
	if packageIndex >= len(args) || args[packageIndex] == "" {
		return "", nil, false
	}
	packageArgs := args[packageIndex+1:]
	if len(packageArgs) > 0 && packageArgs[0] == "--" {
		packageArgs = packageArgs[1:]
	}
	return args[packageIndex], packageArgs, true
}

func matchesNpxCacheExecutable(args []string, command MCPCommand) bool {
	packageName, _, configured := configuredNpxInvocation(command)
	if !configured || !isNpxCacheProcess(args) {
		return false
	}
	script := strings.ReplaceAll(args[1], "\\", "/")
	executableName := filepath.Base(script)
	expectedName := npxPackageBinaryName(packageName)
	return executableName == expectedName
}

func isNpxCacheProcess(args []string) bool {
	if len(args) < 2 || filepath.Base(args[0]) != "node" {
		return false
	}
	script := strings.ReplaceAll(args[1], "\\", "/")
	return strings.Contains(script, "/node_modules/.bin/") &&
		(strings.Contains(script, "/_npx/") || strings.Contains(script, "/.npm/_npx/"))
}

func hasConfiguredNpxMCPCommand(commands []MCPCommand) bool {
	for _, command := range commands {
		if _, _, configured := configuredNpxInvocation(command); configured {
			return true
		}
	}
	return false
}

func npxPackageBinaryName(packageName string) string {
	packageName = strings.TrimSpace(packageName)
	if versionAt := strings.LastIndex(packageName, "@"); versionAt > strings.LastIndex(packageName, "/") {
		packageName = packageName[:versionAt]
	}
	return filepath.Base(packageName)
}
