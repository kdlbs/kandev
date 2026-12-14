package orchestrator

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// overloaded529 is the exact transient 529 Overloaded envelope the
// claude-agent-acp adapter surfaces over ACP as a prompt-time error event.
const overloaded529 = `{"code":-32603,"message":"Internal error: API Error: 529 Overloaded. ` +
	`This is a server-side issue, usually temporary — try again in a moment.","data":{"errorKind":"server_error"}}`

func newTransientTestService(t *testing.T) (*Service, *mockMessageCreator) {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	mc := &mockMessageCreator{}
	svc.messageCreator = mc
	return svc, mc
}

func armTransientPromptEvidence(svc *Service) {
	svc.beginPromptAttempt("s1", "execution-1", 7, false)
}

func TestHandleTransientFailure_SchedulesRetryAndEmitsWarning(t *testing.T) {
	svc, mc := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	armTransientPromptEvidence(svc)

	took := svc.handleTransientFailure(context.Background(), watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        "s1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 7,
		ErrorMessage:     overloaded529,
	})
	if !took {
		t.Fatal("handleTransientFailure = false, want true (should own the transient failure)")
	}

	// A retry entry must be armed for the session.
	if _, ok := svc.transientRetries.Load("s1"); !ok {
		t.Fatal("expected a transient retry entry for s1")
	}

	if len(mc.sessionMessages) != 1 {
		t.Fatalf("expected 1 status message, got %d", len(mc.sessionMessages))
	}
	msg := mc.sessionMessages[0]
	if msg.metadata["variant"] != "warning" {
		t.Errorf("variant = %v, want warning", msg.metadata["variant"])
	}
	if msg.metadata["retrying"] != true {
		t.Errorf("retrying = %v, want true", msg.metadata["retrying"])
	}
	if msg.metadata["attempt"] != 1 {
		t.Errorf("attempt = %v, want 1", msg.metadata["attempt"])
	}
	if msg.metadata["max_attempts"] != transientMaxAttempts {
		t.Errorf("max_attempts = %v, want %d", msg.metadata["max_attempts"], transientMaxAttempts)
	}
	if msg.metadata["retry_in_seconds"] != 5 {
		t.Errorf("retry_in_seconds = %v, want 5", msg.metadata["retry_in_seconds"])
	}
	if !strings.Contains(strings.ToLower(msg.content), "retrying") {
		t.Errorf("content = %q, want a 'retrying' message", msg.content)
	}
	// Must NOT be the red recovery banner.
	if msg.metadata["recovery_actions"] == true {
		t.Errorf("transient retry must not set recovery_actions=true (that is the red banner)")
	}
	// Must carry a Cancel action.
	actions, ok := msg.metadata["actions"].([]map[string]interface{})
	if !ok || actionByTestID(actions, recoveryCancelRetryButtonTestID) == nil {
		t.Errorf("expected a cancel action with test_id %q, got %v", recoveryCancelRetryButtonTestID, msg.metadata["actions"])
	}
}

func TestHandleTransientFailure_ModelCapacityUsesProviderNeutralPolicy(t *testing.T) {
	svc, mc := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	armTransientPromptEvidence(svc)

	took := svc.handleTransientFailure(context.Background(), watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        "s1",
		AgentExecutionID: "execution-1",
		AgentID:          "codex-acp",
		PromptGeneration: 7,
		ErrorMessage:     "Selected model is at capacity. Please try a different model.",
	})
	if !took {
		t.Fatal("model-capacity failure was not owned by the Kanban short-retry policy")
	}
	if len(mc.sessionMessages) != 1 {
		t.Fatalf("status messages = %d, want 1", len(mc.sessionMessages))
	}
	meta := mc.sessionMessages[0].metadata
	if meta["failure_code"] != "model_capacity" {
		t.Fatalf("failure_code = %v, want model_capacity", meta["failure_code"])
	}
	retryAt, ok := meta["retry_at"].(string)
	if !ok || retryAt == "" {
		t.Fatalf("retry_at = %v, want absolute retry deadline", meta["retry_at"])
	}
	if _, err := time.Parse(time.RFC3339Nano, retryAt); err != nil {
		t.Fatalf("retry_at = %q is not RFC3339Nano: %v", retryAt, err)
	}
	if strings.Contains(mc.sessionMessages[0].content, "Selected model") {
		t.Fatal("status content must not copy raw provider evidence")
	}
}

func TestTransientFailedExecutionToolUpdateDoesNotCreateMessage(t *testing.T) {
	svc, mc := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)

	svc.handleAgentFailed(context.Background(), watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        "s1",
		AgentExecutionID: "exec-1",
		ErrorMessage:     overloaded529,
	})

	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID:      "t1",
		SessionID:   "s1",
		ExecutionID: "exec-1",
		Data: &lifecycle.AgentStreamEventData{
			Type:       "tool_update",
			ToolCallID: "tc1",
			ToolStatus: agentEventComplete,
		},
	})

	if mc.toolUpdateWrites != 0 {
		t.Fatalf("expected stale transient-failure tool update to be dropped, got %d writes", mc.toolUpdateWrites)
	}
}

func TestHandleAgentFailed_CancelledSessionDisarmsRetryWithoutRecovery(t *testing.T) {
	ctx := context.Background()
	svc, mc := newTransientTestService(t)
	if err := svc.repo.UpdateTaskSessionState(
		ctx,
		"s1",
		models.TaskSessionStateCancelled,
		"stopped by parent task via MCP",
	); err != nil {
		t.Fatalf("cancel session: %v", err)
	}
	cancelled := make(chan struct{}, 1)
	svc.transientRetries.Store("s1", &transientRetryEntry{
		attempt: 1,
		cancel: func() {
			cancelled <- struct{}{}
		},
	})
	svc.rememberTurnPrompt("s1", "retry me", "", false, nil)

	svc.handleAgentFailed(ctx, watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        "s1",
		AgentExecutionID: "stale-execution",
		ErrorMessage:     overloaded529,
	})

	select {
	case <-cancelled:
	default:
		t.Fatal("cancelled session did not disarm transient retry")
	}
	_, retryArmed := svc.transientRetries.Load("s1")
	if retryArmed {
		t.Fatal("cancelled session retained transient retry")
	}
	_, promptCached := svc.lastTurnPrompt.Load("s1")
	if promptCached {
		t.Fatal("cancelled session retained cached prompt")
	}
	session, err := svc.repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("get cancelled session: %v", err)
	}
	if session.State != models.TaskSessionStateCancelled {
		t.Fatalf("session state = %q, want %q", session.State, models.TaskSessionStateCancelled)
	}
	if len(mc.sessionMessages) != 0 {
		t.Fatalf("stale failure emitted %d retry or recovery messages", len(mc.sessionMessages))
	}
}

func TestHandleTransientFailure_NonTransientReturnsFalse(t *testing.T) {
	svc, mc := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)

	took := svc.handleTransientFailure(context.Background(), watcher.AgentEventData{
		TaskID:       "t1",
		SessionID:    "s1",
		ErrorMessage: "agent crashed with exit code 1",
	})
	if took {
		t.Fatal("handleTransientFailure = true for a non-transient error, want false")
	}
	if len(mc.sessionMessages) != 0 {
		t.Errorf("expected no status message for non-transient error, got %d", len(mc.sessionMessages))
	}
	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Error("expected no retry entry for a non-transient error")
	}
}

func TestHandleTransientFailure_ExhaustedFallsThrough(t *testing.T) {
	svc, mc := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	armTransientPromptEvidence(svc)

	// Pre-seed an entry that has already used the full budget.
	svc.transientRetries.Store("s1", &transientRetryEntry{attempt: transientMaxAttempts, cancel: func() {}})

	took := svc.handleTransientFailure(context.Background(), watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        "s1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 7,
		ErrorMessage:     overloaded529,
	})
	if took {
		t.Fatal("handleTransientFailure = true after budget exhausted, want false (fall through to recovery)")
	}
	if len(mc.sessionMessages) != 0 {
		t.Errorf("expected no new retry status message on exhaustion, got %d", len(mc.sessionMessages))
	}
	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Error("expected retry entry cleared on exhaustion")
	}
}

func TestCancelTransientRetry_StopsLoopAndShowsRecovery(t *testing.T) {
	svc, mc := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)

	svc.scheduleTransientRetry("t1", "s1", "", 1, 5*time.Second)
	if _, ok := svc.transientRetries.Load("s1"); !ok {
		t.Fatal("expected an armed retry entry before cancel")
	}

	cancelled := svc.CancelTransientRetry(context.Background(), "t1", "s1")
	if !cancelled {
		t.Fatal("CancelTransientRetry = false, want true (a loop was active)")
	}
	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Error("expected retry entry cleared after cancel")
	}

	// Cancel surfaces the red recovery banner so the user can recover manually.
	if len(mc.sessionMessages) != 1 {
		t.Fatalf("expected 1 recovery status message after cancel, got %d", len(mc.sessionMessages))
	}
	if mc.sessionMessages[0].metadata["recovery_actions"] != true {
		t.Errorf("expected recovery_actions=true after cancel, got %v", mc.sessionMessages[0].metadata["recovery_actions"])
	}
	if mc.sessionMessages[0].metadata["recovery_disposition"] != "cancelled" {
		t.Errorf("legacy cancellation must retain its disposition: %v", mc.sessionMessages[0].metadata)
	}
}

func TestCancelTransientRetry_NoActiveLoop(t *testing.T) {
	svc, _ := newTransientTestService(t)
	if svc.CancelTransientRetry(context.Background(), "t1", "s1") {
		t.Error("CancelTransientRetry = true with no active loop, want false")
	}
}

func TestResetTransientRetry_ClearsEntry(t *testing.T) {
	svc, _ := newTransientTestService(t)
	svc.scheduleTransientRetry("t1", "s1", "", 1, 5*time.Second)
	svc.resetTransientRetry("s1")
	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Error("expected entry cleared after resetTransientRetry")
	}
}

func TestResetTransientRetry_DropsCachedPrompt(t *testing.T) {
	svc, _ := newTransientTestService(t)
	// The cached prompt can hold large/sensitive attachment data — it must be
	// released when the retry loop ends, not retained for the backend's life.
	svc.rememberTurnPrompt("s1", "hello", "", false, nil)
	if _, ok := svc.lastTurnPrompt.Load("s1"); !ok {
		t.Fatal("expected a cached prompt")
	}
	svc.resetTransientRetry("s1")
	if _, ok := svc.lastTurnPrompt.Load("s1"); ok {
		t.Error("expected cached prompt cleared after resetTransientRetry")
	}
}

func TestRetryTransientPrompt_NoCachedPromptSurfacesRecovery(t *testing.T) {
	svc, mc := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)

	// Arm a retry entry but never cache a prompt (an uncached launch path).
	svc.scheduleTransientRetry("t1", "s1", "", 1, time.Hour)

	// The timer firing with no cached prompt must NOT leave the loop parked —
	// it clears the entry and surfaces the manual recovery banner.
	svc.retryTransientPrompt(context.Background(), "t1", "s1", "")

	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Error("expected retry entry cleared when no prompt is cached")
	}
	hasRecovery := false
	for _, m := range mc.sessionMessages {
		if m.metadata["recovery_actions"] == true {
			hasRecovery = true
		}
	}
	if !hasRecovery {
		t.Error("expected a recovery_actions banner after an uncached retry")
	}
}

func TestRetryTransientPrompt_SynchronousPromptErrorSurfacesRecovery(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	session, err := repo.GetTaskSession(context.Background(), "s1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(context.Background(), session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		promptErr:              errors.New("session rejected prompt synchronously"),
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	mc := &mockMessageCreator{}
	svc.messageCreator = mc
	t.Cleanup(svc.cancelAllTransientRetries)

	svc.rememberTurnPrompt("s1", "hello", "", false, nil)
	svc.transientRetries.Store("s1", &transientRetryEntry{attempt: 1, cancel: func() {}})

	svc.retryTransientPrompt(context.Background(), "t1", "s1", "exec-1")

	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Error("expected retry entry cleared after synchronous PromptTask failure")
	}
	if _, ok := svc.lastTurnPrompt.Load("s1"); ok {
		t.Error("expected cached prompt cleared after synchronous PromptTask failure")
	}
	hasRecovery := false
	for _, m := range mc.sessionMessages {
		if m.metadata["recovery_actions"] == true {
			hasRecovery = true
		}
	}
	if !hasRecovery {
		t.Error("expected recovery banner after synchronous PromptTask failure")
	}
}

func TestRetryTransientPrompt_DoesNotStopOrRelaunchCoordinatorOwnedExecution(t *testing.T) {
	svc, _ := newTransientTestService(t)
	svc.rememberTurnPrompt("s1", "retry me", "", false, nil)
	svc.transientRetries.Store("s1", &transientRetryEntry{attempt: 1, cancel: func() {}})
	svc.RegisterExecutionStopOwner("s1", "exec-owned", true)

	svc.retryTransientPrompt(context.Background(), "t1", "s1", "exec-owned")

	agentManager := svc.agentManager.(*mockAgentManager)
	agentManager.mu.Lock()
	stopCalls := append([]stopAgentCall(nil), agentManager.stopAgentWithReasonArgs...)
	promptCalls := append([]promptCall(nil), agentManager.capturedPromptCalls...)
	agentManager.mu.Unlock()
	if len(stopCalls) != 0 {
		t.Fatalf("transient recovery duplicated coordinator stop: %#v", stopCalls)
	}
	if len(promptCalls) != 0 {
		t.Fatalf("transient recovery relaunched after coordinator stop: %#v", promptCalls)
	}
	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Fatal("coordinator-owned teardown left transient retry armed")
	}
}

func TestRetryTransientPrompt_OwningStopSurvivesCoordinatorCancellation(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-retry-race", "session-retry-race", models.TaskSessionStateWaitingForInput)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "task-retry-race", v1.TaskStateInProgress)

	stopEntered := make(chan struct{})
	releaseStop := make(chan struct{})
	stopContextCancelled := make(chan error, 1)
	var stopCalls atomic.Int32
	agentManager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-retry-race", nil
		},
		stopAgentWithReasonFunc: func(stopCtx context.Context, _ string, _ string, _ bool) error {
			stopCalls.Add(1)
			close(stopEntered)
			select {
			case <-releaseStop:
				return nil
			case <-stopCtx.Done():
				stopContextCancelled <- stopCtx.Err()
				return stopCtx.Err()
			}
		},
	}
	svc := newCoordinatorStopTestService(repo, taskRepo, agentManager)
	retryCtx, cancelRetry := context.WithCancel(ctx)
	svc.rememberTurnPrompt("session-retry-race", "retry me", "", false, nil)
	svc.registerBackgroundWork(
		"session-retry-race",
		"orphaned-work",
		"execution-retry-race",
		"work",
	)
	svc.markForegroundIdle("session-retry-race")
	svc.transientRetries.Store("session-retry-race", &transientRetryEntry{
		attempt: 1,
		cancel:  cancelRetry,
	})
	retryDone := make(chan struct{})
	go func() {
		svc.retryTransientPrompt(
			retryCtx,
			"task-retry-race",
			"session-retry-race",
			"execution-retry-race",
		)
		close(retryDone)
	}()

	coordinatorStopAwaitSignal(t, stopEntered, "transient retry teardown")
	result, err := svc.StopTaskForCoordinator(ctx, "task-retry-race")
	require.NoError(t, err)
	require.Equal(t, CoordinatorTaskStopStatusStopped, result.Status)
	select {
	case err := <-stopContextCancelled:
		t.Fatalf("owning force-stop inherited retry cancellation: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(releaseStop)
	coordinatorStopAwaitSignal(t, retryDone, "transient retry completion")
	require.Equal(t, int32(1), stopCalls.Load())
	require.Empty(t, agentManager.capturedPromptCalls, "cancelled retry must not relaunch")
	_, activityPresent := turnActivityRecord(t, svc, "session-retry-race")
	require.False(t, activityPresent, "forced retry teardown retained predecessor activity")
}

func TestRetryTransientPrompt_StopFailureStillRetiresTerminalActivity(t *testing.T) {
	repo := setupTestRepo(t)
	const (
		taskID      = "task-retry-stop-failure"
		sessionID   = "session-retry-stop-failure"
		executionID = "execution-retry-stop-failure"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	retryCtx, cancelRetry := context.WithCancel(t.Context())
	agentManager := &mockAgentManager{
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			cancelRetry()
			return errors.New("runtime did not acknowledge stop")
		},
	}
	svc := newCoordinatorStopTestService(repo, taskRepo, agentManager)
	svc.rememberTurnPrompt(sessionID, "retry me", "", false, nil)
	svc.registerBackgroundWork(sessionID, "orphaned-work", executionID, "work")
	svc.markForegroundIdle(sessionID)
	svc.markExecutionFailed(sessionID, executionID)

	svc.retryTransientPrompt(retryCtx, taskID, sessionID, executionID)

	if _, ok := turnActivityRecord(t, svc, sessionID); ok {
		t.Fatal("failed transient stop retained terminal execution activity")
	}
	require.Empty(t, agentManager.capturedPromptCalls, "cancelled retry must not relaunch")
}

func TestTransientRetryEntryClaimPreventsDoubleFire(t *testing.T) {
	entry := &transientRetryEntry{}
	if !entry.claim() {
		t.Fatal("first claim = false, want true")
	}
	if entry.claim() {
		t.Fatal("second claim = true, want false")
	}
}

func TestCancelAllTransientRetries_DropsCachedPrompt(t *testing.T) {
	svc, _ := newTransientTestService(t)
	svc.rememberTurnPrompt("s1", "hello", "", false, nil)
	svc.scheduleTransientRetry("t1", "s1", "", 1, time.Hour)

	svc.cancelAllTransientRetries()

	if _, ok := svc.transientRetries.Load("s1"); ok {
		t.Error("expected retry entry cleared after cancelAllTransientRetries")
	}
	if _, ok := svc.lastTurnPrompt.Load("s1"); ok {
		t.Error("expected cached prompt cleared after cancelAllTransientRetries")
	}
}

func TestTransientRetryDelay(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 5 * time.Second}, // clamps up
		{1, 5 * time.Second},
		{2, 10 * time.Second},
		{3, 20 * time.Second},
		{4, 40 * time.Second},
		{5, 60 * time.Second},
		{6, 60 * time.Second}, // clamps to last
	}
	for _, tc := range cases {
		if got := transientRetryDelay(tc.attempt); got != tc.want {
			t.Errorf("transientRetryDelay(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestTransientRetryDelayHonorsShortProviderReset(t *testing.T) {
	now := time.Date(2026, 8, 8, 12, 0, 0, 0, time.UTC)
	resetAt := now.Add(17 * time.Second)
	classified := &routingerr.Error{
		Code:      routingerr.CodeRateLimited,
		ResetHint: &resetAt,
	}
	if got := transientRetryDelayFor(classified, 1, now); got != 17*time.Second {
		t.Fatalf("delay = %v, want provider reset delay", got)
	}
	longReset := now.Add(2 * time.Minute)
	classified.ResetHint = &longReset
	if got := transientRetryDelayFor(classified, 2, now); got != 10*time.Second {
		t.Fatalf("delay with long reset = %v, want local ladder", got)
	}
}

func TestHandleTransientFailure_AttemptCounterIncrements(t *testing.T) {
	svc, _ := newTransientTestService(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	armTransientPromptEvidence(svc)

	data := watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        "s1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 7,
		ErrorMessage:     overloaded529,
	}

	svc.handleTransientFailure(context.Background(), data)
	svc.handleTransientFailure(context.Background(), data)

	v, ok := svc.transientRetries.Load("s1")
	if !ok {
		t.Fatal("expected retry entry")
	}
	entry, _ := v.(*transientRetryEntry)
	if entry.attempt != 2 {
		t.Errorf("attempt = %d, want 2 after two transient failures", entry.attempt)
	}
}

func TestHandleTransientFailure_NativeRetryExhaustedBypassesLegacyLadder(t *testing.T) {
	for _, tc := range []struct {
		status  int
		message string
		code    routingerr.Code
	}{
		{429, "Rate limit exceeded.", routingerr.CodeRateLimited},
		{503, "Provider temporarily unavailable.", routingerr.CodeProviderUnavailable},
	} {
		svc, messages := newTransientTestService(t)
		t.Cleanup(svc.cancelAllTransientRetries)
		armTransientPromptEvidence(svc)
		diagnostic := &streams.ProviderError{
			Source: streams.ProviderErrorSourceNativeRetryExhausted, HTTPStatus: tc.status,
			Message: tc.message, OccurredAt: time.Now().UTC(),
		}
		data := watcher.AgentEventData{
			TaskID: "t1", SessionID: "s1", AgentExecutionID: "execution-1", AgentID: "opencode-acp",
			PromptGeneration: 7, ErrorMessage: diagnostic.Message, ProviderError: diagnostic,
		}
		classified := classifyKanbanFailure(data)
		require.Equal(t, tc.code, classified.Code)
		require.Equal(t, routingerr.ConfHigh, classified.Confidence)
		require.Equal(t, routingerr.DecisionShortRetry,
			routingerr.Decide(routingerr.ContextKanban, classified, time.Now().UTC()),
			"this provider error would otherwise enter the short retry ladder")

		svc.handleAgentFailed(context.Background(), data)
		session, err := svc.repo.GetTaskSession(context.Background(), "s1")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State,
			"native retry exhaustion must fall through to recoverable failure")
		_, retryArmed := svc.transientRetries.Load("s1")
		require.False(t, retryArmed)
		require.NotEmpty(t, messages.sessionMessages)
	}
}
