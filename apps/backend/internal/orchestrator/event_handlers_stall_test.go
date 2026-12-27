package orchestrator

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestHandleAgentStalled_PersistsNeutralRunningNotice(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	before, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session before handling stall: %v", err)
	}
	agentMgr := &mockAgentManager{
		repoForExecutionLookup:   repo,
		currentPromptExecutionID: "execution-1",
	}
	agentMgr.currentPromptGeneration.Store(7)
	agentMgr.currentPromptActivityEpoch.Store(1)
	svc := createTestServiceWithScheduler(
		repo,
		newMockStepGetter(),
		newMockTaskRepo(),
		agentMgr,
	)
	svc.turnService = &repoTurnService{repo: repo}
	activeTurn, err := svc.turnService.StartTurn(ctx, "session-1")
	if err != nil {
		t.Fatalf("start active turn: %v", err)
	}
	messages := &mockMessageCreator{}
	svc.messageCreator = messages

	svc.handleAgentStalled(ctx, lifecycle.AgentStalledPayload{
		AgentExecutionID: "execution-1",
		TaskID:           "task-1",
		SessionID:        "session-1",
		PromptGeneration: 7,
		ActivityEpoch:    1,
		ToolName:         "shell",
		ToolTitle:        "Start dev server",
		ToolStatus:       "in_progress",
	})

	if len(messages.sessionMessages) != 1 {
		t.Fatalf("session messages = %d, want 1", len(messages.sessionMessages))
	}
	message := messages.sessionMessages[0]
	if message.messageType != string(v1.MessageTypeStatus) {
		t.Fatalf("message type = %q, want status", message.messageType)
	}
	if !strings.Contains(message.content, "Still waiting on Start dev server") {
		t.Fatalf("notice content = %q, want sanitized tool title", message.content)
	}
	if message.metadata["action_visibility"] != statusRunning {
		t.Fatalf("action visibility = %v, want running", message.metadata["action_visibility"])
	}
	if message.turnID != activeTurn.ID {
		t.Fatalf("notice turn ID = %q, want active turn %q", message.turnID, activeTurn.ID)
	}
	if _, hasVariant := message.metadata["variant"]; hasVariant {
		t.Fatalf("notice metadata unexpectedly set a warning/error variant: %#v", message.metadata)
	}
	actions, ok := message.metadata["actions"].([]map[string]interface{})
	if !ok || len(actions) != 1 {
		t.Fatalf("actions = %#v, want one cancel action", message.metadata["actions"])
	}
	action := actions[0]
	if action["label"] != "Cancel turn" || action["test_id"] != "stall-cancel-turn-button" {
		t.Fatalf("cancel action = %#v", action)
	}
	params, ok := action["params"].(map[string]interface{})
	if !ok || params["method"] != "agent.cancel" {
		t.Fatalf("cancel params = %#v, want agent.cancel", action["params"])
	}

	after, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session after handling stall: %v", err)
	}
	if after.State != before.State {
		t.Fatalf("session state changed from %q to %q", before.State, after.State)
	}
}

// @covers AC-AGENTS-AGENT-STALL-RECOVERY-001.12
func TestHandleAgentStalled_NoOutputPreservesSessionAndTask(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	agentMgr := &mockAgentManager{
		repoForExecutionLookup:   repo,
		currentPromptExecutionID: "execution-1",
	}
	agentMgr.currentPromptGeneration.Store(7)
	agentMgr.currentPromptActivityEpoch.Store(1)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "task-1", v1.TaskStateInProgress)
	svc := createTestServiceWithScheduler(
		repo,
		newMockStepGetter(),
		taskRepo,
		agentMgr,
	)
	svc.turnService = &repoTurnService{repo: repo}
	activeTurn, err := svc.turnService.StartTurn(ctx, "session-1")
	if err != nil {
		t.Fatalf("start active turn: %v", err)
	}
	messages := &mockMessageCreator{}
	svc.messageCreator = messages

	svc.handleAgentStalled(ctx, lifecycle.AgentStalledPayload{
		AgentExecutionID: "execution-1",
		TaskID:           "task-1",
		SessionID:        "session-1",
		PromptGeneration: 7,
		ActivityEpoch:    1,
		NeverStarted:     true,
	})

	if len(messages.sessionMessages) != 1 {
		t.Fatalf("session messages = %d, want 1", len(messages.sessionMessages))
	}
	message := messages.sessionMessages[0]
	if message.messageType != string(v1.MessageTypeStatus) {
		t.Fatalf("message type = %q, want status", message.messageType)
	}
	if message.content != "Still waiting for the agent." {
		t.Fatalf("notice content = %q, want the waiting notice", message.content)
	}
	if message.turnID != activeTurn.ID {
		t.Fatalf("notice turn ID = %q, want active turn %q", message.turnID, activeTurn.ID)
	}
	if message.metadata["action_visibility"] != statusRunning {
		t.Fatalf("notice must remain running-only: %#v", message.metadata)
	}
	if actions, ok := message.metadata["actions"].([]map[string]interface{}); !ok || len(actions) != 1 {
		t.Fatalf("notice must retain Cancel turn: %#v", message.metadata)
	}

	after, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session after handling stall: %v", err)
	}
	if after.State != models.TaskSessionStateRunning {
		t.Fatalf("session state = %q, want RUNNING", after.State)
	}
	agentMgr.mu.Lock()
	stopCalls := len(agentMgr.stopAgentWithReasonArgs)
	agentMgr.mu.Unlock()
	if stopCalls != 0 {
		t.Fatalf("silent turn triggered %d process stops", stopCalls)
	}

	taskRepo.mu.Lock()
	taskState := taskRepo.tasks["task-1"].State
	taskRepo.mu.Unlock()
	if taskState != v1.TaskStateInProgress {
		t.Fatalf("task state = %q, want IN_PROGRESS", taskState)
	}
}

func TestHandleAgentStalled_RejectsActivityEpochChangedAfterSnapshot(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	agentMgr := &mockAgentManager{currentPromptExecutionID: "execution-1"}
	agentMgr.currentPromptGeneration.Store(7)
	agentMgr.currentPromptActivityEpoch.Store(2)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.turnService = &repoTurnService{repo: repo}
	svc.messageCreator = &mockMessageCreator{}

	svc.handleAgentStalled(ctx, lifecycle.AgentStalledPayload{
		AgentExecutionID: "execution-1",
		TaskID:           "task-1",
		SessionID:        "session-1",
		PromptGeneration: 7,
		ActivityEpoch:    1,
		NeverStarted:     true,
	})

	if got := len(svc.messageCreator.(*mockMessageCreator).sessionMessages); got != 0 {
		t.Fatalf("stale activity snapshot created %d messages, want 0", got)
	}
}

func TestHandleAgentStalled_RejectsSettledOrStalePrompt(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	agentMgr := &mockAgentManager{currentPromptExecutionID: "execution-1"}
	agentMgr.currentPromptGeneration.Store(7)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	payload := lifecycle.AgentStalledPayload{
		AgentExecutionID: "execution-1",
		TaskID:           "task-1",
		SessionID:        "session-1",
		PromptGeneration: 7,
	}

	if err := repo.UpdateTaskSessionState(ctx, "session-1", models.TaskSessionStateWaitingForInput, ""); err != nil {
		t.Fatalf("settle session: %v", err)
	}
	svc.handleAgentStalled(ctx, payload)
	if len(messages.sessionMessages) != 0 {
		t.Fatalf("settled session messages = %d, want 0", len(messages.sessionMessages))
	}
	if err := repo.UpdateTaskSessionState(ctx, "session-1", models.TaskSessionStateRunning, ""); err != nil {
		t.Fatalf("resume session: %v", err)
	}
	agentMgr.currentPromptGeneration.Store(8)
	svc.handleAgentStalled(ctx, payload)
	if len(messages.sessionMessages) != 0 {
		t.Fatalf("stale generation messages = %d, want 0", len(messages.sessionMessages))
	}
}

// TestHandleAgentStalled_AdvisoryStallStopsNothing covers
// @covers AC-AGENTS-AGENT-STALL-RECOVERY-001.7: an advisory stall (agent
// produced output before stalling) must not tear down the execution.
func TestHandleAgentStalled_AdvisoryStallStopsNothing(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	agentMgr := &mockAgentManager{
		repoForExecutionLookup:   repo,
		currentPromptExecutionID: "execution-1",
	}
	agentMgr.currentPromptGeneration.Store(7)
	agentMgr.currentPromptActivityEpoch.Store(1)
	svc := createTestServiceWithScheduler(
		repo,
		newMockStepGetter(),
		newMockTaskRepo(),
		agentMgr,
	)
	svc.turnService = &repoTurnService{repo: repo}
	if _, err := svc.turnService.StartTurn(ctx, "session-1"); err != nil {
		t.Fatalf("start active turn: %v", err)
	}
	svc.messageCreator = &mockMessageCreator{}

	svc.handleAgentStalled(ctx, lifecycle.AgentStalledPayload{
		AgentExecutionID: "execution-1",
		TaskID:           "task-1",
		SessionID:        "session-1",
		PromptGeneration: 7,
		ActivityEpoch:    1,
		ToolName:         "shell",
		ToolTitle:        "Start dev server",
	})

	agentMgr.mu.Lock()
	stopCalls := len(agentMgr.stopAgentWithReasonArgs)
	agentMgr.mu.Unlock()
	if stopCalls != 0 {
		t.Fatalf("StopAgentWithReason calls = %d, want 0 for an advisory stall", stopCalls)
	}
}

func TestStallNoticeContentFallsBackWithoutTool(t *testing.T) {
	if got := stallNoticeContent(lifecycle.AgentStalledPayload{}); got != "Still waiting for the agent." {
		t.Fatalf("stallNoticeContent() = %q, want generic fallback", got)
	}
}

func TestStallNoticeContentIgnoresHistoricalTerminalClassification(t *testing.T) {
	payload := lifecycle.AgentStalledPayload{NeverStarted: true, ToolName: "shell", ToolTitle: "Start dev server"}
	if got := stallNoticeContent(payload); got != "Still waiting on Start dev server." {
		t.Fatalf("stallNoticeContent() = %q, want the advisory tool message", got)
	}
}

func TestHandleAgentStalledStopsWaitingWhenManagerContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	svc := &Service{
		repo:           setupTestRepo(t),
		messageCreator: &mockMessageCreator{},
		logger:         testLogger(),
	}
	const sessionID = "stall-session"
	guard, releaseGuard := svc.acquireCancelInFlightGuard(sessionID)
	require.NoError(t, guard.LockContext(context.Background()))
	var held sync.Once
	releaseHeldGuard := func() {
		held.Do(func() {
			guard.Unlock()
			releaseGuard()
		})
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.handleAgentStalled(ctx, lifecycle.AgentStalledPayload{
			TaskID: "stall-task", SessionID: sessionID,
		})
	}()
	t.Cleanup(func() {
		cancel()
		releaseHeldGuard()
		<-done
	})

	require.Eventually(t, func() bool {
		guard.stateMu.Lock()
		defer guard.stateMu.Unlock()
		return len(guard.waiters) == 1
	}, time.Second, time.Millisecond, "stall handler should wait on the held session guard")
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stall handler did not stop waiting after the manager context was cancelled")
	}
	releaseHeldGuard()
}

// @covers AC-AGENTS-AGENT-STALL-RECOVERY-001.3
func TestHandleAgentStalled_NamesBackgroundCommand(t *testing.T) {
	for _, tc := range []struct {
		name, workExecution, toolTitle, want string
	}{
		{"running shell", "execution-1", "", "Still waiting on a background command."},
		{"active tool wins", "execution-1", "Start dev server", "Still waiting on Start dev server."},
		{"shell from a replaced execution", "execution-0", "", "Still waiting for the agent."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedSession(t, repo, "task-1", "session-1", "step-1")
			agentMgr := &mockAgentManager{repoForExecutionLookup: repo, currentPromptExecutionID: "execution-1"}
			agentMgr.currentPromptGeneration.Store(7)
			agentMgr.currentPromptActivityEpoch.Store(1)
			svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
			messages := &mockMessageCreator{}
			svc.messageCreator = messages
			svc.registerBackgroundWorkKind("session-1", "launch", tc.workExecution, "launch", streams.BackgroundWorkKindShell)

			svc.handleAgentStalled(ctx, lifecycle.AgentStalledPayload{
				AgentExecutionID: "execution-1", TaskID: "task-1", SessionID: "session-1",
				PromptGeneration: 7, ActivityEpoch: 1, ToolTitle: tc.toolTitle,
			})

			require.Len(t, messages.sessionMessages, 1)
			require.Equal(t, tc.want, messages.sessionMessages[0].content)
		})
	}
}
