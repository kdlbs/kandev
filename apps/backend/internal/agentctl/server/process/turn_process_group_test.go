//go:build !windows

package process

import (
	"context"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/processidentity"
)

func startTurnGroupProcess(t *testing.T, command string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sh", "-c", command)
	setProcGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start process-group fixture: %v", err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = killProcessGroup(cmd.Process.Pid)
			_ = cmd.Wait()
		}
	})
	return cmd
}

func newTurnGroupTestManager(t *testing.T) *Manager {
	t.Helper()
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatalf("find test process: %v", err)
	}
	identity, err := processidentity.Capture(os.Getpid())
	if err != nil {
		t.Fatalf("capture test process identity: %v", err)
	}
	manager := &Manager{
		cmd:              &exec.Cmd{Process: self},
		cfg:              &config.InstanceConfig{SessionID: "turn-process-group-test"},
		processManagerID: "turn-process-group-test-manager",
	}
	generation := manager.beginManagedStartupGeneration()
	manager.agentProcessIdentity.Store(&identity)
	manager.resetTurnProcessGroupTracking(generation, manager.ProcessManagerID(), os.Getpid(), identity.GroupID)
	return manager
}

func withEnvironmentValue(environment []string, name, value string) []string {
	prefix := name + "="
	filtered := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if !strings.HasPrefix(entry, prefix) {
			filtered = append(filtered, entry)
		}
	}
	return append(filtered, prefix+value)
}

func TestTurnProcessGroupAgentHelper(t *testing.T) {
	pidFile := os.Getenv("KANDEV_TEST_PROCESS_GROUP_AGENT_PID_FILE")
	if pidFile == "" {
		return
	}
	child := exec.Command("sleep", "15")
	setWorkloadProcessGroup(child)
	if err := child.Start(); err != nil {
		t.Fatalf("start detached workload: %v", err)
	}
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
		t.Fatalf("write detached workload pid: %v", err)
	}
	if err := child.Process.Release(); err != nil {
		t.Fatalf("release detached workload process: %v", err)
	}
}

func TestTurnProcessGroupSnapshotAgentHelper(t *testing.T) {
	pidFile := os.Getenv("KANDEV_TEST_PROCESS_GROUP_SNAPSHOT_PID_FILE")
	if pidFile == "" {
		return
	}
	child := exec.Command("sleep", "30")
	setWorkloadProcessGroup(child)
	if err := child.Start(); err != nil {
		t.Fatalf("start detached workload: %v", err)
	}
	sibling := exec.Command("sleep", "31")
	setWorkloadProcessGroup(sibling)
	if err := sibling.Start(); err != nil {
		_ = killProcessGroup(child.Process.Pid)
		t.Fatalf("start sibling detached workload: %v", err)
	}
	pids := strconv.Itoa(child.Process.Pid) + " " + strconv.Itoa(sibling.Process.Pid)
	if err := os.WriteFile(pidFile, []byte(pids), 0o600); err != nil {
		_ = killProcessGroup(child.Process.Pid)
		_ = killProcessGroup(sibling.Process.Pid)
		t.Fatalf("write detached workload pid: %v", err)
	}
	if err := child.Process.Release(); err != nil {
		_ = killProcessGroup(child.Process.Pid)
		_ = killProcessGroup(sibling.Process.Pid)
		t.Fatalf("release detached workload process: %v", err)
	}
	if err := sibling.Process.Release(); err != nil {
		_ = killProcessGroup(child.Process.Pid)
		_ = killProcessGroup(sibling.Process.Pid)
		t.Fatalf("release detached sibling process: %v", err)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func TestTurnProcessGroupSnapshotAgentSharedGroupHelper(t *testing.T) {
	pidFile := os.Getenv("KANDEV_TEST_PROCESS_GROUP_SHARED_PID_FILE")
	if pidFile == "" {
		return
	}
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatalf("start agent-group workload: %v", err)
	}
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
		_ = killProcessGroup(child.Process.Pid)
		t.Fatalf("write agent-group workload pid: %v", err)
	}
	if err := child.Process.Release(); err != nil {
		_ = killProcessGroup(child.Process.Pid)
		t.Fatalf("release agent-group workload process: %v", err)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func TestTurnProcessGroupTerminalHelper(t *testing.T) {
	if os.Getenv("KANDEV_TEST_PROCESS_GROUP_TERMINAL") == "" {
		return
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func listTurnGroups(t *testing.T, manager *Manager, startedAt time.Time) streams.TurnProcessGroupListResponse {
	t.Helper()
	response := manager.ListTurnProcessGroups(context.Background(), streams.TurnProcessGroupListRequest{
		TurnStartedAt: startedAt,
	})
	if response.Status != streams.TurnProcessGroupListKnown &&
		response.Status != streams.TurnProcessGroupListUnknown {
		t.Fatalf("process-group inventory status = %q, want known or unknown", response.Status)
	}
	return response
}

func TestStopTurnProcessGroup_AfterAgentStopCapturesAndStopsOnUnix(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("process-group ownership inspection requires a supported Unix host")
	}
	const (
		sessionID        = "turn-process-group-shared-session"
		processManagerID = "turn-process-group-snapshot-owner"
	)
	startedAt := time.Now().Add(-time.Second)
	pidFile, err := os.CreateTemp(t.TempDir(), "workload-pid-")
	if err != nil {
		t.Fatalf("create workload pid file: %v", err)
	}
	if err := pidFile.Close(); err != nil {
		t.Fatalf("close workload pid file: %v", err)
	}

	agent := exec.Command(os.Args[0], "-test.run=^TestTurnProcessGroupSnapshotAgentHelper$")
	agent.Env = withEnvironmentValue(os.Environ(), "KANDEV_SESSION_ID", sessionID)
	agent.Env = withEnvironmentValue(agent.Env, probe.ProviderWorkloadEnvKey, processManagerID)
	agent.Env = append(agent.Env, "KANDEV_TEST_PROCESS_GROUP_SNAPSHOT_PID_FILE="+pidFile.Name())
	setAgentProcGroup(agent)
	agentStdin, err := agent.StdinPipe()
	if err != nil {
		t.Fatalf("open snapshot agent stdin: %v", err)
	}
	agent.Stdout = io.Discard
	agent.Stderr = io.Discard
	if err := agent.Start(); err != nil {
		t.Fatalf("start snapshot agent: %v", err)
	}

	terminal := exec.Command(os.Args[0], "-test.run=^TestTurnProcessGroupTerminalHelper$")
	terminal.Env = withEnvironmentValue(os.Environ(), "KANDEV_SESSION_ID", sessionID)
	terminal.Env = withEnvironmentValue(terminal.Env, probe.ProviderWorkloadEnvKey, "")
	terminal.Env = append(terminal.Env, "KANDEV_TEST_PROCESS_GROUP_TERMINAL=1")
	setProcGroup(terminal)
	terminalStdin, err := terminal.StdinPipe()
	if err != nil {
		t.Fatalf("open terminal helper stdin: %v", err)
	}
	terminal.Stdout = io.Discard
	terminal.Stderr = io.Discard
	if err := terminal.Start(); err != nil {
		t.Fatalf("start unmarked terminal helper: %v", err)
	}
	t.Cleanup(func() {
		_ = terminalStdin.Close()
		if terminal.ProcessState == nil {
			_ = killProcessGroup(terminal.Process.Pid)
			_ = terminal.Wait()
		}
	})

	deadline := time.Now().Add(10 * time.Second)
	var workloadPID, siblingPID int
	for time.Now().Before(deadline) {
		data, readErr := os.ReadFile(pidFile.Name())
		if readErr == nil {
			pids := strings.Fields(string(data))
			if len(pids) == 2 {
				workloadPID, _ = strconv.Atoi(pids[0])
				siblingPID, _ = strconv.Atoi(pids[1])
			}
			if workloadPID > 0 && siblingPID > 0 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if workloadPID <= 0 || siblingPID <= 0 {
		t.Fatal("snapshot agent did not publish both child PIDs")
	}
	t.Cleanup(func() {
		_ = killProcessGroup(workloadPID)
		_ = killProcessGroup(siblingPID)
	})

	manager := NewManager(&config.InstanceConfig{SessionID: sessionID}, newTestLogger(t))
	manager.cmd = agent
	manager.stdin = agentStdin
	manager.processManagerID = processManagerID
	generation := manager.beginManagedStartupGeneration()
	manager.recordAgentProcessIdentity(agent.Process.Pid)
	agentIdentity := manager.AgentProcessIdentity()
	agentPGID := 0
	if agentIdentity != nil {
		agentPGID = agentIdentity.GroupID
	}
	manager.resetTurnProcessGroupTracking(generation, processManagerID, agent.Process.Pid, agentPGID)
	manager.status.Store(StatusRunning)
	manager.wg.Add(1)
	go func() {
		defer manager.wg.Done()
		_ = agent.Wait()
		manager.clearAgentProcessIdentity(agent.Process.Pid)
		manager.status.Store(StatusStopped)
	}()
	t.Cleanup(func() {
		if manager.Status() != StatusStopped {
			_ = manager.StopAgentProcess(context.Background())
		}
	})

	liveResponse := manager.ListTurnProcessGroups(context.Background(), streams.TurnProcessGroupListRequest{
		TurnStartedAt: startedAt,
	})
	if len(liveResponse.Groups) != 2 || !hasTurnProcessGroupCommand(liveResponse.Groups, "sleep 30") ||
		!hasTurnProcessGroupCommand(liveResponse.Groups, "sleep 31") {
		t.Fatalf("live inventory = %+v, want only the two agent-descendant sleep commands; terminal PID %d",
			liveResponse, terminal.Process.Pid)
	}
	if err := manager.StopAgentProcess(context.Background()); err != nil {
		t.Fatalf("stop agent: %v", err)
	}
	response := manager.ListTurnProcessGroups(context.Background(), streams.TurnProcessGroupListRequest{
		TurnStartedAt: startedAt,
	})
	if response.Status != streams.TurnProcessGroupListUnknown {
		t.Fatalf("post-stop inventory status = %q, want unknown", response.Status)
	}
	if len(response.Groups) != 2 || !hasTurnProcessGroupCommand(response.Groups, "sleep 30") ||
		!hasTurnProcessGroupCommand(response.Groups, "sleep 31") {
		t.Fatalf("post-stop groups = %+v, want both captured sleep commands (terminal PID %d, workload PID %d, sibling PID %d)",
			response.Groups, terminal.Process.Pid, workloadPID, siblingPID)
	}
	var selectedHandle string
	for _, group := range response.Groups {
		if group.Command == "sleep 30" {
			selectedHandle = group.Handle
			break
		}
	}
	if selectedHandle == "" {
		t.Fatalf("captured command to stop is missing: %+v", response.Groups)
	}
	if err := manager.StopTurnProcessGroup(context.Background(), selectedHandle); err != nil {
		t.Fatalf("stop captured process group after agent exit: %v", err)
	}
	members, err := probe.ProcessGroupMembers(workloadPID)
	if err != nil {
		t.Fatalf("inspect stopped workload group: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("stopped workload group still has members: %+v", members)
	}
	siblingMembers, err := probe.ProcessGroupMembers(siblingPID)
	if err != nil {
		t.Fatalf("inspect surviving sibling group: %v", err)
	}
	if len(siblingMembers) == 0 {
		t.Fatal("stopping one captured group after agent exit stopped its sibling")
	}
	if !processAlive(terminal.Process.Pid) {
		t.Fatal("unmarked terminal helper was stopped")
	}
}

func TestStopTurnProcessGroup_AgentGroupShellEndsWithAgent(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("process-group ownership inspection requires a supported Unix host")
	}
	const (
		sessionID        = "turn-process-group-shared-agent-session"
		processManagerID = "turn-process-group-shared-agent-owner"
	)
	pidFile, err := os.CreateTemp(t.TempDir(), "shared-workload-pid-")
	if err != nil {
		t.Fatalf("create workload pid file: %v", err)
	}
	if err := pidFile.Close(); err != nil {
		t.Fatalf("close workload pid file: %v", err)
	}

	agent := exec.Command(os.Args[0], "-test.run=^TestTurnProcessGroupSnapshotAgentSharedGroupHelper$")
	agent.Env = withEnvironmentValue(os.Environ(), "KANDEV_SESSION_ID", sessionID)
	agent.Env = withEnvironmentValue(agent.Env, probe.ProviderWorkloadEnvKey, processManagerID)
	agent.Env = append(agent.Env, "KANDEV_TEST_PROCESS_GROUP_SHARED_PID_FILE="+pidFile.Name())
	setAgentProcGroup(agent)
	agentStdin, err := agent.StdinPipe()
	if err != nil {
		t.Fatalf("open shared-group agent stdin: %v", err)
	}
	agent.Stdout = io.Discard
	agent.Stderr = io.Discard
	if err := agent.Start(); err != nil {
		t.Fatalf("start shared-group agent: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	var workloadPID int
	for time.Now().Before(deadline) {
		data, readErr := os.ReadFile(pidFile.Name())
		if readErr == nil {
			workloadPID, _ = strconv.Atoi(strings.TrimSpace(string(data)))
			if workloadPID > 0 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if workloadPID <= 0 {
		_ = agentStdin.Close()
		_ = killProcessGroup(agent.Process.Pid)
		_ = agent.Wait()
		t.Fatal("shared-group agent did not publish its child PID")
	}
	t.Cleanup(func() { _ = killProcessGroup(workloadPID) })
	t.Cleanup(func() {
		_ = agentStdin.Close()
		if agent.ProcessState == nil {
			_ = killProcessGroup(agent.Process.Pid)
			_ = agent.Wait()
		}
	})

	manager := NewManager(&config.InstanceConfig{SessionID: sessionID}, newTestLogger(t))
	manager.cmd = agent
	manager.stdin = agentStdin
	manager.processManagerID = processManagerID
	generation := manager.beginManagedStartupGeneration()
	manager.recordAgentProcessIdentity(agent.Process.Pid)
	agentIdentity := manager.AgentProcessIdentity()
	if agentIdentity == nil {
		t.Fatal("shared-group agent identity was not recorded")
	}
	manager.resetTurnProcessGroupTracking(
		generation, processManagerID, agent.Process.Pid, agentIdentity.GroupID,
	)
	manager.status.Store(StatusRunning)
	manager.wg.Add(1)
	go func() {
		defer manager.wg.Done()
		_ = agent.Wait()
		manager.clearAgentProcessIdentity(agent.Process.Pid)
		manager.status.Store(StatusStopped)
	}()
	t.Cleanup(func() {
		if manager.Status() != StatusStopped {
			_ = manager.StopAgentProcess(context.Background())
		}
	})

	if err := manager.StopAgentProcess(context.Background()); err != nil {
		t.Fatalf("stop shared-group agent: %v", err)
	}
	response := manager.ListTurnProcessGroups(context.Background(), streams.TurnProcessGroupListRequest{
		TurnStartedAt: time.Now().Add(-time.Minute),
	})
	if response.Status != streams.TurnProcessGroupListUnknown || len(response.Groups) != 0 {
		t.Fatalf("post-stop groups = %+v, want unknown with no rows", response)
	}
	members, err := probe.ProcessGroupMembers(agent.Process.Pid)
	if err != nil {
		t.Fatalf("inspect stopped agent process group: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("shell that shared the agent group survived Stop: %+v", members)
	}
}

func hasTurnProcessGroupCommand(groups []streams.TurnProcessGroup, command string) bool {
	for _, group := range groups {
		if group.Command == command {
			return true
		}
	}
	return false
}

func TestMatchTurnProcessGroupsRequiresExactUniqueCommand(t *testing.T) {
	startedAt := time.Now().Add(-time.Minute)
	unique := matchTurnProcessGroups(
		[]probe.TurnProcessGroup{{
			StartedAt: startedAt,
			Commands:  [][]string{{"sleep", "30"}},
		}},
		[]streams.TurnProcessGroupMatchCandidate{{
			WorkID: "reported-30", Command: "sleep 30", StartedAt: startedAt,
		}},
	)
	if unique[0].workID != "reported-30" || !unique[0].stopAvailable {
		t.Fatalf("unique exact command match = %+v, want reported workload with control", unique[0])
	}

	groups := []probe.TurnProcessGroup{
		{
			StartedAt: startedAt,
			Commands:  [][]string{{"sleep", "30"}},
		},
		{
			StartedAt: startedAt,
			Commands:  [][]string{{"sleep", "30"}},
		},
		{
			StartedAt: startedAt,
			Commands:  [][]string{{"sleep", "31"}},
		},
	}
	matches := matchTurnProcessGroups(groups, []streams.TurnProcessGroupMatchCandidate{
		{WorkID: "reported-30", Command: "sleep 30", StartedAt: startedAt},
		{WorkID: "reported-bare", Command: "sleep", StartedAt: startedAt},
	})
	if matches[0].workID != "" || matches[0].stopAvailable {
		t.Fatalf("ambiguous command match = %+v, want no control", matches[0])
	}
	if matches[1].workID != "" || matches[1].stopAvailable {
		t.Fatalf("second ambiguous command match = %+v, want no control", matches[1])
	}
	if matches[2].workID != "" || !matches[2].stopAvailable {
		t.Fatalf("partial argv match = %+v, want unreported command with control", matches[2])
	}
}

func TestMatchTurnProcessGroupsExtractsShellScriptsForDisplayAndMatching(t *testing.T) {
	startedAt := time.Now().Add(-time.Minute)
	for _, testCase := range []struct {
		name string
		flag string
	}{
		{name: "command", flag: "-c"},
		{name: "login command", flag: "-lc"},
		{name: "interactive command", flag: "-ic"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			script := "sleep 30; echo done"
			group := probe.TurnProcessGroup{
				StartedAt: startedAt,
				Commands:  [][]string{{"/bin/zsh", testCase.flag, script}},
			}
			matches := matchTurnProcessGroups([]probe.TurnProcessGroup{group},
				[]streams.TurnProcessGroupMatchCandidate{{
					WorkID: "reported-shell", Command: script, StartedAt: startedAt,
				}})
			if matches[0].workID != "reported-shell" || !matches[0].stopAvailable {
				t.Fatalf("shell script match = %+v, want the reported workload", matches[0])
			}
			if got := sanitizedTurnProcessGroupCommand(group.Commands); got != script {
				t.Fatalf("display command = %q, want %q", got, script)
			}
		})
	}
}

func TestListTurnProcessGroupsKeepsHandleStableAcrossRefreshes(t *testing.T) {
	startedAt := time.Now().Add(-time.Second)
	_ = startTurnGroupProcess(t, "sleep 36")
	manager := newTurnGroupTestManager(t)

	first := listTurnGroups(t, manager, startedAt)
	second := listTurnGroups(t, manager, startedAt)
	findHandle := func(response streams.TurnProcessGroupListResponse) string {
		for _, group := range response.Groups {
			if group.Command == "sleep 36" {
				return group.Handle
			}
		}
		return ""
	}
	firstHandle, secondHandle := findHandle(first), findHandle(second)
	if firstHandle == "" || secondHandle == "" || firstHandle != secondHandle {
		t.Fatalf("refreshed handles = %q and %q, want the same stable process-group handle", firstHandle, secondHandle)
	}
}

func TestNewAgentProcessGenerationRejectsOldTurnProcessGroupHandles(t *testing.T) {
	startedAt := time.Now().Add(-time.Second)
	target := startTurnGroupProcess(t, "sleep 37")
	manager := newTurnGroupTestManager(t)

	response := listTurnGroups(t, manager, startedAt)
	var oldHandle string
	for _, group := range response.Groups {
		if group.Command == "sleep 37" {
			oldHandle = group.Handle
			break
		}
	}
	if oldHandle == "" {
		t.Fatalf("target process group was not inventoried: %+v", response.Groups)
	}

	newGeneration := manager.beginManagedStartupGeneration()
	agentIdentity := manager.AgentProcessIdentity()
	if agentIdentity == nil {
		t.Fatal("test agent identity disappeared")
	}
	manager.resetTurnProcessGroupTracking(
		newGeneration, manager.ProcessManagerID(), os.Getpid(), agentIdentity.GroupID,
	)
	if err := manager.StopTurnProcessGroup(context.Background(), oldHandle); err != errTurnProcessGroupStale {
		t.Fatalf("old handle after replacement agent startup = %v, want stale", err)
	}
	if !processGroupAlive(target.Process.Pid) {
		t.Fatal("replacement agent startup allowed an old handle to signal its target")
	}
}

func TestStopTurnProcessGroup_StopsOnlySelectedGroup(t *testing.T) {
	startedAt := time.Now().Add(-time.Second)
	selected := startTurnGroupProcess(t, "sleep 30")
	sibling := startTurnGroupProcess(t, "sleep 31")
	manager := newTurnGroupTestManager(t)

	groups := listTurnGroups(t, manager, startedAt)
	var selectedHandle string
	for _, group := range groups.Groups {
		if group.Command == "sleep 30" {
			selectedHandle = group.Handle
		}
	}
	if selectedHandle == "" {
		t.Fatalf("selected command was not inventoried: %+v", groups.Groups)
	}

	if err := manager.StopTurnProcessGroup(context.Background(), selectedHandle); err != nil {
		t.Fatalf("stop selected process group: %v", err)
	}
	if err := selected.Wait(); err == nil {
		t.Fatal("selected process-group leader exited without a signal")
	}
	manager.turnProcessGroupMu.Lock()
	selectedIdentity := manager.turnProcessGroups[selectedHandle]
	manager.turnProcessGroupMu.Unlock()
	if !manager.turnProcessGroupExited(selectedIdentity) {
		t.Fatal("selected process group still has live members after confirmed stop")
	}
	if !processGroupAlive(sibling.Process.Pid) {
		t.Fatal("sibling process group was stopped")
	}
	if !processAlive(os.Getpid()) {
		t.Fatal("agentctl test process was stopped")
	}
	if err := manager.StopTurnProcessGroup(context.Background(), "stale-handle"); err == nil {
		t.Fatal("stale handle was accepted")
	}
	if !processGroupAlive(sibling.Process.Pid) {
		t.Fatal("invalid handle signalled the sibling group")
	}

	var siblingHandle string
	for _, group := range groups.Groups {
		if group.Command == "sleep 31" {
			siblingHandle = group.Handle
		}
	}
	if siblingHandle == "" {
		t.Fatalf("sibling command was not inventoried: %+v", groups.Groups)
	}
	manager.turnProcessGroupMu.Lock()
	identity := manager.turnProcessGroups[siblingHandle]
	identity.startTimeDatum++
	manager.turnProcessGroups[siblingHandle] = identity
	manager.turnProcessGroupMu.Unlock()
	if err := manager.StopTurnProcessGroup(context.Background(), siblingHandle); err == nil {
		t.Fatal("process identity with a reused PID was accepted")
	}
	if !processGroupAlive(sibling.Process.Pid) {
		t.Fatal("reused-PID identity mismatch signalled the sibling group")
	}
}

func TestStopTurnProcessGroup_EscalatesWhenShellIgnoresSIGTERM(t *testing.T) {
	startedAt := time.Now().Add(-time.Second)
	shell := startTurnGroupProcess(t, "trap '' TERM; while :; do sleep 1; done")
	manager := newTurnGroupTestManager(t)

	groups := listTurnGroups(t, manager, startedAt)
	var handle string
	for _, group := range groups.Groups {
		if group.Command == "trap '' TERM; while :; do sleep 1; done" {
			handle = group.Handle
		}
	}
	if handle == "" {
		t.Fatalf("signal-ignoring shell was not inventoried: %+v", groups.Groups)
	}
	if err := manager.StopTurnProcessGroup(context.Background(), handle); err != nil {
		t.Fatalf("stop process group after SIGTERM grace: %v", err)
	}
	if err := shell.Wait(); err == nil {
		t.Fatal("SIGKILL-ignoring process-group leader exited without a signal")
	}
	manager.turnProcessGroupMu.Lock()
	identity := manager.turnProcessGroups[handle]
	manager.turnProcessGroupMu.Unlock()
	if !manager.turnProcessGroupExited(identity) {
		t.Fatal("SIGKILL escalation did not empty the process group")
	}
}

func TestTurnProcessGroupListAfterAgentCrashReturnsUnknownWithoutRows(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("process-group inspection requires a supported Unix host")
	}
	sessionID := "turn-process-group-retired-agent"
	processManagerID := "retired-agent-test-manager"
	pidFile, err := os.CreateTemp(t.TempDir(), "workload-pid-")
	if err != nil {
		t.Fatalf("create workload pid file: %v", err)
	}
	if err := pidFile.Close(); err != nil {
		t.Fatalf("close workload pid file: %v", err)
	}
	agent := exec.Command(os.Args[0], "-test.run=^TestTurnProcessGroupAgentHelper$")
	agent.Env = withEnvironmentValue(os.Environ(), "KANDEV_SESSION_ID", sessionID)
	agent.Env = withEnvironmentValue(agent.Env, probe.ProviderWorkloadEnvKey, processManagerID)
	agent.Env = append(agent.Env,
		"KANDEV_TEST_PROCESS_GROUP_AGENT_PID_FILE="+pidFile.Name(),
	)
	turnStartedAt := time.Now()
	if err := agent.Run(); err != nil {
		t.Fatalf("run short-lived agent: %v", err)
	}
	workloadPIDBytes, err := os.ReadFile(pidFile.Name())
	if err != nil {
		t.Fatalf("read workload pid: %v", err)
	}
	workloadPID, err := strconv.Atoi(strings.TrimSpace(string(workloadPIDBytes)))
	if err != nil || workloadPID <= 0 {
		t.Fatalf("workload pid %q is invalid: %v", workloadPIDBytes, err)
	}
	t.Cleanup(func() {
		_ = killProcessGroup(workloadPID)
	})

	manager := NewManager(&config.InstanceConfig{SessionID: sessionID}, newTestLogger(t))
	manager.cmd = agent
	manager.processManagerID = processManagerID
	generation := manager.beginManagedStartupGeneration()
	manager.resetTurnProcessGroupTracking(generation, processManagerID, agent.Process.Pid, agent.Process.Pid)
	response := manager.ListTurnProcessGroups(context.Background(), streams.TurnProcessGroupListRequest{
		TurnStartedAt: turnStartedAt,
	})
	if response.Status != streams.TurnProcessGroupListUnknown || len(response.Groups) != 0 {
		t.Fatalf("post-crash inventory = %+v, want unknown with no groups (orphan pid %d)", response, workloadPID)
	}
}

func TestStopTurnProcessGroup_RejectsSessionOnlyProcess(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("process-group ownership inspection requires a supported Unix host")
	}
	child := exec.Command("sleep", "30")
	child.Env = withEnvironmentValue(os.Environ(), probe.ProviderWorkloadEnvKey, "")
	setProcGroup(child)
	if err := child.Start(); err != nil {
		t.Fatalf("start session-only process: %v", err)
	}
	t.Cleanup(func() {
		if child.ProcessState == nil {
			_ = killProcessGroup(child.Process.Pid)
			_ = child.Wait()
		}
	})

	members, err := probe.ProcessGroupMembers(child.Process.Pid)
	if err != nil || len(members) == 0 {
		t.Fatalf("inspect session-only process group: members=%+v err=%v", members, err)
	}
	agentctlPGID, err := probe.CurrentProcessGroupID()
	if err != nil {
		t.Fatalf("get agentctl process group: %v", err)
	}
	const processManagerID = "agent-manager-owner"
	manager := &Manager{
		processManagerID: processManagerID,
		turnProcessGroups: map[string]turnProcessGroupIdentity{
			"session-only": {
				agentctlPGID:      agentctlPGID,
				leaderPID:         child.Process.Pid,
				processGroupID:    child.Process.Pid,
				startTimeDatum:    members[0].StartTimeDatum,
				processGeneration: 1,
				processManagerID:  processManagerID,
				members:           members,
				stopAvailable:     true,
			},
		},
	}
	manager.beginManagedStartupGeneration()

	if err := manager.StopTurnProcessGroup(context.Background(), "session-only"); err != errTurnProcessGroupStale {
		t.Fatalf("stop session-only process error = %v, want stale ownership", err)
	}
	if !processGroupAlive(child.Process.Pid) {
		t.Fatal("session-only process group was signalled")
	}
}
