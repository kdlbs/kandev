package orchestrator

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func acpv2ShellLaunchPayload() *streams.NormalizedPayload {
	payload := streams.NewShellExec("sleep 30", "", "Wait for dependency", 0, true)
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "", true, false)
	payload.SetBackgroundWorkCapabilities(streams.InspectionOnlyWorkloadCapabilities())
	return payload
}

func acpv2ToolCallID(nativeSession, callID string) string {
	return strconv.Quote(nativeSession) + ":" + callID
}

func feedACPv2ToolUpdate(
	svc *Service,
	taskID, sessionID, executionID, toolCallID, status string,
	payload *streams.NormalizedPayload,
) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, ExecutionID: executionID, AgentType: "claude-acp",
		Data: &lifecycle.AgentStreamEventData{
			Type:       streams.EventTypeToolUpdate,
			ToolCallID: toolCallID, ToolName: "Bash", ToolStatus: status,
			Normalized: payload,
		},
	})
}

func feedACPv2BackgroundObservation(
	svc *Service,
	taskID, sessionID, executionID, nativeSession string,
	obs *streams.WorkloadRunObservation,
) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, ExecutionID: executionID, AgentType: "claude-acp",
		Data: &lifecycle.AgentStreamEventData{
			Type:           streams.EventTypeBackgroundWorkUpdated,
			ACPSessionID:   nativeSession,
			BackgroundWork: obs,
		},
	})
}

func acpv2TerminalShellObservation(
	sessionID, nativeSession, shellID, sourceCallID string,
	state streams.RunState,
) *streams.WorkloadRunObservation {
	finishedAt := time.Now().UTC()
	return &streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       strconv.Quote(nativeSession) + ":shell:" + shellID,
		Kind:         streams.WorkloadKindShell,
		Title:        "Wait for dependency",
		State:        state,
		SourceCallID: sourceCallID,
		FinishedAt:   &finishedAt,
		Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
	}
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.2
// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalShellObservationAllowsIdleSuspension(t *testing.T) {
	svc, agent, _ := newIdleParkingFixture(t, true, 1, "claude-acp")
	const (
		taskID      = "task-idle-parking"
		sessionID   = "session-idle-parking"
		executionID = "execution-idle-parking"
		native      = "native-idle-suspension"
	)
	callID := acpv2ToolCallID(native, "call-1")
	feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, callID, "in_progress", acpv2ShellLaunchPayload())
	require.True(t, svc.hasBackgroundTask(sessionID, callID))
	require.True(t, svc.hasKnownBackgroundWork(sessionID))

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, executionID, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateEnded),
	)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	require.False(t, svc.hasKnownBackgroundWork(sessionID))

	svc.suspendWorkspaceIdleSessionsOnce(context.Background())
	calls := agent.suspensionCalls()
	require.Len(t, calls, 1)
	require.Equal(t, executionID, calls[0].ExecutionID)
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.2
// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationRetiresOnlyMatchingWork(t *testing.T) {
	svc, agent, _ := newIdleParkingFixture(t, true, 1, "claude-acp")
	const (
		taskID      = "task-idle-parking"
		sessionID   = "session-idle-parking"
		executionID = "execution-idle-parking"
		native      = "native-two-jobs"
	)
	firstCall := acpv2ToolCallID(native, "call-1")
	secondCall := acpv2ToolCallID(native, "call-2")
	feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, firstCall, "in_progress", acpv2ShellLaunchPayload())
	feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, secondCall, "in_progress", acpv2ShellLaunchPayload())

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, executionID, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-1", firstCall, streams.RunStateCompleted),
	)
	require.False(t, svc.hasBackgroundTask(sessionID, firstCall))
	require.True(t, svc.hasBackgroundTask(sessionID, secondCall))
	require.True(t, svc.hasKnownBackgroundWork(sessionID))
	svc.suspendWorkspaceIdleSessionsOnce(context.Background())
	require.Empty(t, agent.suspensionCalls())

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, executionID, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-2", secondCall, streams.RunStateCompleted),
	)
	require.False(t, svc.hasBackgroundTask(sessionID, secondCall))
	require.False(t, svc.hasKnownBackgroundWork(sessionID))
	svc.suspendWorkspaceIdleSessionsOnce(context.Background())
	require.Len(t, agent.suspensionCalls(), 1)
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationClearsAccountingWhenRecordUnchanged(t *testing.T) {
	repo := setupTestRepo(t)
	const taskID, sessionID, executionID, native = "task-unchanged", "session-unchanged", "execution-unchanged", "native-unchanged"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	observer := &committingBackgroundWorkObserver{changed: false}
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.backgroundWorkObserver = observer
	callID := acpv2ToolCallID(native, "call-1")
	feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, callID, "in_progress", acpv2ShellLaunchPayload())
	require.True(t, svc.hasBackgroundTask(sessionID, callID))

	terminal := acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateEnded)
	observer.mu.Lock()
	observer.commit = *terminal
	observer.mu.Unlock()
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, terminal)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	require.False(t, svc.hasKnownBackgroundWork(sessionID))

	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, terminal)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	observer.mu.Lock()
	observed := len(observer.observed)
	observer.mu.Unlock()
	require.Equal(t, 3, observed, "tool update plus both terminal deliveries reach the observer")
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationRespectsExecutionScope(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	const (
		taskID      = "task-late-exec"
		sessionID   = "session-late-exec"
		currentExec = "execution-current"
		predecessor = "execution-predecessor"
		native      = "native-late-exec"
	)
	callID := acpv2ToolCallID(native, "call-1")
	feedACPv2ToolUpdate(svc, taskID, sessionID, currentExec, callID, "in_progress", acpv2ShellLaunchPayload())
	require.True(t, svc.hasBackgroundTask(sessionID, callID))

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, predecessor, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateEnded),
	)
	require.True(t, svc.hasBackgroundTask(sessionID, callID), "a late event from another execution must not retire successor work")
	require.True(t, svc.hasKnownBackgroundWork(sessionID))

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, "", native,
		acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateEnded),
	)
	require.True(t, svc.hasBackgroundTask(sessionID, callID), "an observation without an execution ID must not retire scoped work")

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, currentExec, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateEnded),
	)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationBeforeLaunchRegistrationBlocksWorkID(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	const (
		taskID      = "task-work-identity"
		sessionID   = "session-work-identity"
		executionID = "execution-work-identity"
		native      = "native-work-identity"
		workID      = "provider-work-1"
	)
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, &streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: workID, Kind: streams.WorkloadKindShell,
		State: streams.RunStateCompleted,
	})
	callID := acpv2ToolCallID(native, "call-1")
	launch := acpv2ShellLaunchPayload()
	launch.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, workID, true, false)
	feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, callID, "in_progress", launch)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	require.False(t, svc.hasKnownBackgroundWork(sessionID))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2MatchedCompletionAllowsNewRunWithReusedWorkID(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	const (
		taskID      = "task-reused-work"
		sessionID   = "session-reused-work"
		executionID = "execution-reused-work"
		native      = "native-reused-work"
		workID      = "provider-work-1"
	)
	firstCall := acpv2ToolCallID(native, "call-1")
	svc.registerBackgroundWorkKind(sessionID, firstCall, executionID, workID, streams.BackgroundWorkKindSubagent)
	terminal := &streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: workID, Kind: streams.WorkloadKindSubagent,
		State: streams.RunStateCompleted, SourceCallID: firstCall,
	}
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, terminal)
	require.False(t, svc.hasBackgroundTask(sessionID, firstCall))
	// A duplicate of the matched report finds no registration. It must not
	// tombstone the reusable work ID.
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, terminal)
	require.False(t, svc.hasBackgroundTask(sessionID, firstCall))

	secondCall := acpv2ToolCallID(native, "call-2")
	svc.registerBackgroundWorkKind(sessionID, secondCall, executionID, workID, streams.BackgroundWorkKindSubagent)
	require.True(t, svc.hasBackgroundTask(sessionID, secondCall))
	require.True(t, svc.hasKnownBackgroundWork(sessionID))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.2
// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationWithoutIdentityDoesNotRetireOldest(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	const (
		taskID      = "task-no-identity"
		sessionID   = "session-no-identity"
		executionID = "execution-no-identity"
		native      = "native-no-identity"
	)
	firstCall := acpv2ToolCallID(native, "call-1")
	secondCall := acpv2ToolCallID(native, "call-2")
	feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, firstCall, "in_progress", acpv2ShellLaunchPayload())
	feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, secondCall, "in_progress", acpv2ShellLaunchPayload())

	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, &streams.WorkloadRunObservation{
		SessionID: sessionID, Kind: streams.WorkloadKindShell, State: streams.RunStateEnded,
	})
	require.True(t, svc.hasBackgroundTask(sessionID, firstCall))
	require.True(t, svc.hasBackgroundTask(sessionID, secondCall))
	require.True(t, svc.hasKnownBackgroundWork(sessionID))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationMatchesSourceCallWhenWorkIDDiffers(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	const (
		taskID      = "task-alias"
		sessionID   = "session-alias"
		executionID = "execution-alias"
		native      = "native-alias"
	)
	callID := acpv2ToolCallID(native, "call-1")
	svc.registerBackgroundWorkKind(sessionID, callID, executionID, "provider-work-1", streams.BackgroundWorkKindShell)
	require.True(t, svc.hasBackgroundTask(sessionID, callID))

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, executionID, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateCompleted),
	)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	require.False(t, svc.hasKnownBackgroundWork(sessionID))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2CompletionIdentityDoesNotBlockSuccessorExecution(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	const (
		taskID       = "task-execution-rotation"
		sessionID    = "session-execution-rotation"
		oldExecution = "execution-old"
		newExecution = "execution-new"
		native       = "native-execution-rotation"
	)
	callID := acpv2ToolCallID(native, "call-1")
	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, oldExecution, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateEnded),
	)

	feedACPv2ToolUpdate(svc, taskID, sessionID, newExecution, callID, "in_progress", acpv2ShellLaunchPayload())
	require.True(t, svc.hasBackgroundTask(sessionID, callID), "a predecessor completion must not block a successor execution")
	require.True(t, svc.hasKnownBackgroundWork(sessionID))

	feedACPv2BackgroundObservation(
		svc, taskID, sessionID, newExecution, native,
		acpv2TerminalShellObservation(sessionID, native, "shell-2", callID, streams.RunStateCompleted),
	)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	require.False(t, svc.hasKnownBackgroundWork(sessionID))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationBeforeLaunchCompletionDoesNotStick(t *testing.T) {
	for _, registeredFirst := range []bool{true, false} {
		name := "exit before launch completion"
		if registeredFirst {
			name = "exit after registration before launch completion"
		}
		t.Run(name, func(t *testing.T) {
			svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
			const (
				taskID      = "task-early-exit"
				sessionID   = "session-early-exit"
				executionID = "execution-early-exit"
				native      = "native-early-exit"
			)
			callID := acpv2ToolCallID(native, "call-1")
			if registeredFirst {
				feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, callID, "in_progress", acpv2ShellLaunchPayload())
			}
			feedACPv2BackgroundObservation(
				svc, taskID, sessionID, executionID, native,
				acpv2TerminalShellObservation(sessionID, native, "shell-1", callID, streams.RunStateEnded),
			)
			feedACPv2ToolUpdate(svc, taskID, sessionID, executionID, callID, "completed", acpv2ShellLaunchPayload())
			require.False(t, svc.hasBackgroundTask(sessionID, callID))
			require.False(t, svc.hasKnownBackgroundWork(sessionID))
		})
	}
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2TerminalObservationPublishesActivityAndSubagentCount(t *testing.T) {
	repo := setupTestRepo(t)
	const taskID, sessionID, executionID, native = "task-activity", "session-activity", "execution-activity", "native-activity"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	recorded := &recordingEventBus{}
	svc.eventBus = recorded
	firstCall := acpv2ToolCallID(native, "tool-1")
	secondCall := acpv2ToolCallID(native, "tool-2")
	svc.registerBackgroundWorkKind(sessionID, firstCall, executionID, "child-1", streams.BackgroundWorkKindSubagent)
	svc.registerBackgroundWorkKind(sessionID, secondCall, executionID, "child-2", streams.BackgroundWorkKindSubagent)
	svc.markForegroundIdle(sessionID)

	completed := &streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: "child-1", Kind: streams.WorkloadKindSubagent,
		State: streams.RunStateCompleted, SourceCallID: firstCall,
	}
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, completed)
	require.Equal(t, 1, svc.ActiveSubagentCount(sessionID))
	require.Equal(t, []int{1}, activitySubagentCounts(recorded))
	require.Equal(t, []string{"generating"}, activityValues(recorded))

	last := completed
	last.WorkID = "child-2"
	last.SourceCallID = secondCall
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, last)
	require.Equal(t, 0, svc.ActiveSubagentCount(sessionID))
	require.Equal(t, []int{1, 0}, activitySubagentCounts(recorded))
	require.Equal(t, []string{"generating", "generating"}, activityValues(recorded))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestACPv2UnknownSubagentObservationKeepsAccounting(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	const taskID, sessionID, executionID, native = "task-subagent-unknown", "session-subagent-unknown", "execution-subagent-unknown", "native-subagent-unknown"
	callID := acpv2ToolCallID(native, "tool-1")
	svc.registerBackgroundWorkKind(sessionID, callID, executionID, "child-1", streams.BackgroundWorkKindSubagent)
	unknown := &streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: "child-1", Kind: streams.WorkloadKindSubagent,
		State: streams.RunStateUnknown, SourceCallID: callID,
	}
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, unknown)
	require.True(t, svc.hasBackgroundTask(sessionID, callID))
	require.Equal(t, 1, svc.ActiveSubagentCount(sessionID))

	completed := *unknown
	completed.State = streams.RunStateCompleted
	feedACPv2BackgroundObservation(svc, taskID, sessionID, executionID, native, &completed)
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	require.Equal(t, 0, svc.ActiveSubagentCount(sessionID))
}

// @covers AC-EXECUTORS-IDLE-PARKING-001.12
func TestCodexACPv2ReplayShellExitClearsBackgroundAccounting(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	const taskID, sessionID, executionID, native = "task-replay-accounting", "session-replay-accounting", "execution-replay-accounting", "native-replay"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.backgroundWorkObserver = taskService
	callID := acpv2ToolCallID(native, "call-1")
	workID := strconv.Quote(native) + ":shell:exec-1"
	require.NoError(t, taskService.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
		WorkID: workID, Kind: streams.WorkloadKindShell, State: streams.RunStateRunning,
		SourceCallID: callID, Output: "kept",
	}, taskID, sessionID))
	svc.registerBackgroundWorkKind(sessionID, callID, executionID, workID, streams.BackgroundWorkKindShell)
	require.True(t, svc.hasKnownBackgroundWork(sessionID))

	exitCode := -1
	svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, ExecutionID: executionID, AgentType: codexACPAgentType,
		Data: &lifecycle.AgentStreamEventData{
			Type:         streams.EventTypeBackgroundWorkUpdated,
			ACPSessionID: native,
			ReplayShellExits: map[string]streams.ReplayShellExit{
				workID: {State: streams.RunStateFailed, ExitCode: &exitCode},
			},
		},
	})
	require.False(t, svc.hasBackgroundTask(sessionID, callID))
	require.False(t, svc.hasKnownBackgroundWork(sessionID))
}
