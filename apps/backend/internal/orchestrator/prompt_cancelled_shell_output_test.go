package orchestrator

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestPromptTask_AfterCancelledShellOutput(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1", "incarnation")
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentProfileID = "profile1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, "session1", "task1", "exec-1")

	completedAt := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "cancelled-turn", TaskID: "task1", TaskSessionID: "session1", CompletedAt: &completedAt,
	}))
	for _, id := range []string{"shell-a", "shell-b"} {
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: id, TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
				"status":       "in_progress",
			},
		}))
	}

	client := connectedAgentctlClient(t)
	manager := lifecycle.NewManager(nil, nil, nil, nil, nil, nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), testLogger())
	t.Cleanup(func() { _ = manager.Stop() })
	manager.SetAgentDeliveryRepository(repo)
	execution := &lifecycle.AgentExecution{
		ID: "exec-1", TaskID: "task1", SessionID: "session1",
		Status: v1.AgentStatusReady, StartedAt: time.Now().UTC(),
		DeliveryMode: lifecycle.DurableDeliveryV1, DeliveryStreamID: "stream",
		DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 1,
	}
	execution.MarkSessionInitializedForTesting()
	execution.SetACPSessionIDForTesting("acp-session")
	execution.SetAgentCtlClientForTesting(client)
	require.NoError(t, manager.ExecutionStoreForTesting().Add(execution))

	// Replay late cancelled command output before the healthy follow-up.
	late := []streams.AgentEvent{
		{
			Type: streams.EventTypeToolUpdate, ToolCallID: "shell-a", ToolStatus: "in_progress",
			CanonicalProjection: true, CanonicalMessageID: "shell-a", CanonicalMessageAppend: true,
			NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
			DeliveryStreamID:  "stream", DeliverySequence: 1,
		},
		{
			Type: streams.EventTypeToolUpdate, ToolCallID: "shell-a", ToolStatus: "complete",
			CanonicalProjection: true, CanonicalMessageID: "shell-a", CanonicalMessageAppend: true,
			NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
			DeliveryStreamID:  "stream", DeliverySequence: 2,
		},
		{
			Type: streams.EventTypeToolUpdate, ToolCallID: "shell-b", ToolStatus: "in_progress",
			NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
			DeliveryStreamID:  "stream", DeliverySequence: 3,
		},
	}
	for range 2 {
		for _, event := range late {
			manager.HandleAgentEventForTesting(execution, event)
		}
	}

	var dispatches, launches, teardowns atomic.Int32
	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		isAgentReadyFn: func(ctx context.Context, sessionID string) bool {
			return manager.IsAgentReadyForPrompt(ctx, sessionID)
		},
		promptAgentFunc: func(_ context.Context, executionID, _ string, _ []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
			if executionID != "exec-1" {
				return nil, lifecycle.ErrExecutionNotFound
			}
			dispatches.Add(1)
			return &executor.PromptResult{StopReason: "end_turn"}, nil
		},
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launches.Add(1)
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-replacement"}, nil
		},
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			teardowns.Add(1)
			return nil
		},
		stopAgentFunc: func(context.Context, string, bool) error {
			teardowns.Add(1)
			return nil
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", Title: "Test Task", State: v1.TaskStateInProgress}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestExecutorActor(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = newServiceBackedMessageCreator(repo)

	promptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result, promptErr := svc.PromptTask(promptCtx, "task1", "session1", "follow-up", "", false, nil, false)
	status := execution.Status
	streamConnected := client.HasAgentStream()
	initialized := manager.WasSessionInitialized("exec-1")
	ready := manager.IsAgentReadyForPrompt(ctx, "session1")
	if promptErr != nil {
		t.Fatalf("healthy follow-up failed: err=%v status=%s stream=%t initialized=%t ready=%t launches=%d teardowns=%d dispatches=%d",
			promptErr, status, streamConnected, initialized, ready, launches.Load(), teardowns.Load(), dispatches.Load())
	}
	require.NotNil(t, result)
	require.Equal(t, int32(1), dispatches.Load(), "follow-up must dispatch exactly once")
	require.Zero(t, launches.Load(), "healthy admission must not cold-resume")
	require.Zero(t, teardowns.Load(), "healthy admission must not reap or restart the execution")
	require.Len(t, agentMgr.capturedPromptCalls, 1)
	require.Equal(t, "exec-1", agentMgr.capturedPromptCalls[0].ExecutionID)
}

type interruptedPromptRecoveryManager struct {
	*mockAgentManager
	ready                 atomic.Bool
	recoverCalls          atomic.Int32
	firstRecoveryEntered  chan struct{}
	firstRecoveryReturned chan struct{}
}

func (m *interruptedPromptRecoveryManager) RecoverAgentPromptStream(
	ctx context.Context,
	_ string,
) error {
	call := m.recoverCalls.Add(1)
	if call == 1 {
		close(m.firstRecoveryEntered)
		<-ctx.Done()
		close(m.firstRecoveryReturned)
		return ctx.Err()
	}
	m.ready.Store(true)
	return nil
}

func TestPromptTask_InterruptedUncertainRecoveryDoesNotDuplicateOrReplace(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	session.AgentProfileID = "profile1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, "session1", "task1", "exec-live")

	baseMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	recoveryMgr := &interruptedPromptRecoveryManager{
		mockAgentManager:      baseMgr,
		firstRecoveryEntered:  make(chan struct{}),
		firstRecoveryReturned: make(chan struct{}),
	}
	baseMgr.isAgentReadyFn = func(context.Context, string) bool {
		return recoveryMgr.ready.Load()
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID: "task1", Title: "Test Task", State: v1.TaskStateInProgress,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, recoveryMgr)
	svc.executor = withTestExecutorActor(executor.NewExecutor(recoveryMgr, repo, testLogger(), executor.ExecutorConfig{}))

	// An earlier durable submission has an unresolved outcome. The disconnect
	// recovery for a new send must be interrupted before it settles or replaces
	// the execution.
	incarnationID, generation, err := svc.recoverySessionIdentity(ctx, "session1")
	require.NoError(t, err)
	_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: "prompt:prior-uncertain", SessionID: "session1", IncarnationID: incarnationID,
		HarnessGeneration: generation, OwnerGeneration: generation,
		PayloadHash: "prior-uncertain-hash", Payload: []byte(`{"text":"prior"}`),
		State: models.DeliverySubmissionInterruptedUnknown,
	})
	require.NoError(t, err)

	var dispatches, launches, teardowns atomic.Int32
	baseMgr.promptAgentFunc = func(
		_ context.Context, executionID, _ string, _ []v1.MessageAttachment, _ bool,
	) (*executor.PromptResult, error) {
		if executionID != "exec-live" {
			return nil, context.Canceled
		}
		dispatches.Add(1)
		return &executor.PromptResult{StopReason: "end_turn"}, nil
	}
	baseMgr.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launches.Add(1)
		return &executor.LaunchAgentResponse{AgentExecutionID: "exec-replacement"}, nil
	}
	baseMgr.stopAgentWithReasonFunc = func(context.Context, string, string, bool) error {
		teardowns.Add(1)
		return nil
	}
	baseMgr.stopAgentFunc = func(context.Context, string, bool) error {
		teardowns.Add(1)
		return nil
	}

	firstCtx, cancelFirst := context.WithTimeout(ctx, 5*time.Second)
	defer cancelFirst()
	firstDone := make(chan error, 1)
	go func() {
		_, promptErr := svc.PromptTask(
			firstCtx, "task1", "session1", "send during uncertain disconnect", "", false, nil, false,
		)
		firstDone <- promptErr
	}()
	select {
	case <-recoveryMgr.firstRecoveryEntered:
	case <-time.After(2 * time.Second):
		cancelFirst()
		t.Fatal("send did not enter bounded prompt-stream recovery")
	}
	require.NotNil(t, svc.invalidateResumeAttempt("session1"),
		"interrupt must target the active recovery attempt")
	select {
	case <-recoveryMgr.firstRecoveryReturned:
	case <-time.After(2 * time.Second):
		cancelFirst()
		t.Fatal("interrupted recovery did not settle")
	}
	select {
	case promptErr := <-firstDone:
		require.ErrorIs(t, promptErr, ErrResumeAttemptCancelled)
	case <-time.After(2 * time.Second):
		cancelFirst()
		t.Fatal("interrupted send did not return")
	}
	require.Equal(t, int32(1), recoveryMgr.recoverCalls.Load())
	require.Zero(t, dispatches.Load(), "interrupted recovery must not dispatch")
	require.Zero(t, launches.Load(), "interrupted recovery must not replace the execution")
	require.Zero(t, teardowns.Load(), "interrupted recovery must not stop the live execution")
	prior, err := repo.GetAgentDeliverySubmission(ctx, "prompt:prior-uncertain")
	require.NoError(t, err)
	require.Equal(t, models.DeliverySubmissionInterruptedUnknown, prior.State,
		"interrupted send must not settle the prior uncertain submission")

	// Readiness can still be restored through the bounded recovery path, and
	// the follow-up then dispatches exactly once on the original execution.
	secondCtx, cancelSecond := context.WithTimeout(ctx, 5*time.Second)
	defer cancelSecond()
	result, err := svc.PromptTask(
		secondCtx, "task1", "session1", "follow-up after confirmed recovery", "", false, nil, false,
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, int32(2), recoveryMgr.recoverCalls.Load(),
		"restored send must use the bounded recovery path again")
	require.Equal(t, int32(1), dispatches.Load(), "follow-up must dispatch exactly once")
	require.Zero(t, launches.Load(), "recovery must not replace the live execution")
	require.Zero(t, teardowns.Load(), "recovery must not stop the live execution")
	require.Len(t, baseMgr.capturedPromptCalls, 1)
	require.Equal(t, "exec-live", baseMgr.capturedPromptCalls[0].ExecutionID)
	prior, err = repo.GetAgentDeliverySubmission(ctx, "prompt:prior-uncertain")
	require.NoError(t, err)
	require.Equal(t, models.DeliverySubmissionInterruptedUnknown, prior.State,
		"follow-up dispatch must leave the prior uncertain submission untouched")
}

func connectedAgentctlClient(t *testing.T) *agentctl.Client {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	endpoint, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(endpoint.Port())
	require.NoError(t, err)
	client := agentctl.NewClient(endpoint.Hostname(), port, testLogger())
	t.Cleanup(client.Close)
	streamCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		_ = client.StreamUpdates(streamCtx, func(streams.AgentEvent) {}, nil, nil)
	}()
	require.Eventually(t, client.HasAgentStream, 5*time.Second, 10*time.Millisecond)
	return client
}
