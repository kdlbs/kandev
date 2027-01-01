package orchestrator

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type fencedSilentCancelAgentManager struct {
	*mockAgentManager
	service *Service

	mu                sync.Mutex
	fencePending      bool
	fencedExecutionID string
	fencedGeneration  uint64
	guardAvailable    bool
	acknowledged      []retainedPromptAck
	prompts           []string
	onCancel          func()
}

func (m *fencedSilentCancelAgentManager) CancelAgent(ctx context.Context, sessionID string) error {
	m.cancelAgentCalls.Add(1)
	if m.onCancel != nil {
		m.onCancel()
	}
	return m.cancelAgentErr
}

func (m *fencedSilentCancelAgentManager) CancelAgentForPrompt(
	ctx context.Context,
	sessionID, executionID string,
	generation, activityEpoch uint64,
) error {
	m.cancelAgentForPromptCalls.Add(1)
	return m.CancelAgent(ctx, sessionID)
}

func (m *fencedSilentCancelAgentManager) AcknowledgeRetainedPromptFailure(executionID string, generation uint64) bool {
	mutex, release := m.service.acquireCancelInFlightGuard("s1")
	defer release()
	avail := mutex.TryLock()
	if avail {
		mutex.Unlock()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.guardAvailable = avail
	if executionID != m.currentPromptExecutionID || generation != m.currentPromptGeneration.Load() {
		return false
	}
	m.acknowledged = append(m.acknowledged, retainedPromptAck{executionID: executionID, generation: generation})
	if m.fencePending && executionID == m.fencedExecutionID && generation == m.fencedGeneration {
		m.fencePending = false
	}
	return true
}

func (m *fencedSilentCancelAgentManager) recordPrompt(prompt string) (*executor.PromptResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fencePending {
		return nil, lifecycle.ErrPromptSettlementPending
	}
	m.prompts = append(m.prompts, prompt)
	m.currentPromptGeneration.Add(1)
	return &executor.PromptResult{}, nil
}

func (m *fencedSilentCancelAgentManager) PromptAgentWithAttachments(
	_ context.Context, _ string, prompt string, _ []v1.MessageAttachment, _ bool,
) (*executor.PromptResult, error) {
	return m.recordPrompt(prompt)
}

func (m *fencedSilentCancelAgentManager) armFence(executionID string, generation uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fencePending = true
	m.fencedExecutionID = executionID
	m.fencedGeneration = generation
}

func (m *fencedSilentCancelAgentManager) snapshot() (guardAvail bool, acks []retainedPromptAck, prompts []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.guardAvailable, append([]retainedPromptAck(nil), m.acknowledged...), append([]string(nil), m.prompts...)
}

func newFencedSilentCancelFixture(t *testing.T) (*Service, *fencedSilentCancelAgentManager, *sqliterepo.Repository, *mockMessageCreator) {
	t.Helper()
	svc, messages := newTransientTestService(t)
	// A restored Send Now claim follows the normal queue drain through on_turn_start.
	svc.workflowStepGetter.(*mockStepGetter).steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1"}
	t.Cleanup(svc.cancelAllTransientRetries)
	t.Cleanup(svc.stopSendNowWorkers)
	repo := svc.repo.(*sqliterepo.Repository)
	base := svc.agentManager.(*mockAgentManager)
	base.isAgentRunning = true
	base.currentPromptExecutionID = "execution-1"
	base.currentPromptGeneration.Store(7)
	base.repoForExecutionLookup = repo
	manager := &fencedSilentCancelAgentManager{mockAgentManager: base, service: svc}
	base.promptAgentFunc = func(
		_ context.Context, _ string, prompt string, _ []v1.MessageAttachment, _ bool,
	) (*executor.PromptResult, error) {
		return manager.recordPrompt(prompt)
	}
	svc.agentManager = manager
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	svc.taskRepo = newTaskServiceStateRepository(repo, svc.eventBus)
	svc.messageQueue = messagequeue.NewService(newAuthoritativeMemoryRepository(repo), messagequeue.DefaultMaxPerSession, testLogger())
	svc.turnService = &repoTurnService{repo: repo}
	seedExecutorRunning(t, repo, "s1", "t1", "execution-1")
	armTransientPromptEvidence(svc)
	return svc, manager, repo, messages
}

func requireReplacementSettled(t *testing.T, svc *Service, manager *fencedSilentCancelAgentManager) {
	t.Helper()
	svc.sendNowWorkers.Wait()
	// A restored claim can continue on a separate queue worker after the Send Now worker exits.
	require.Eventually(t, func() bool { return !svc.isQueuedDispatchInFlight("s1") }, 5*time.Second, 10*time.Millisecond)
	_, _, prompts := manager.snapshot()
	require.Equal(t, []string{"replacement prompt"}, prompts)
	queued, err := svc.messageQueue.ListEntries(context.Background(), "s1")
	require.NoError(t, err)
	require.Empty(t, queued)
	requireNoCancelGuardReferences(t, svc, "s1")
}

// @covers AC-PLATFORM-TURN-CONTINUITY-001.3
func TestSilentCancellation_SendNowReplacesFailingTurn(t *testing.T) {
	ctx := context.Background()
	svc, manager, _, _ := newFencedSilentCancelFixture(t)
	entry, err := svc.messageQueue.QueueMessage(ctx, "s1", "t1", "replacement prompt", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	var launchCalls, resumeCalls atomic.Int32
	manager.onCancel = func() {
		manager.armFence("execution-1", 7)
		svc.handleAgentTurnFailed(ctx, retainedTurnFailureData())
	}
	manager.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launchCalls.Add(1)
		return nil, errors.New("unexpected launch")
	}
	manager.startAgentProcessFunc = func(context.Context, string) error {
		resumeCalls.Add(1)
		return errors.New("unexpected resume")
	}

	sent, err := svc.SendQueuedNow(ctx, "s1", QueueSendNowScopeEntry, entry.ID)
	require.NoError(t, err)
	require.Equal(t, 1, sent)

	requireReplacementSettled(t, svc, manager)
	guardAvail, acks, _ := manager.snapshot()
	require.True(t, guardAvail, "silent cancellation must release the session guard before acknowledging retained failure")
	require.Equal(t, []retainedPromptAck{{executionID: "execution-1", generation: 7}}, acks)
	require.Zero(t, launchCalls.Load())
	require.Zero(t, resumeCalls.Load())
}

type failingTurnReconciler struct {
	TurnService
	calls atomic.Int32
}

func (f *failingTurnReconciler) GetActiveTurn(ctx context.Context, sessionID string) (*models.Turn, error) {
	// Let captureCancellationIdentity read the active turn, then fail inside
	// reconcileCancelledTurnOwned so we test failed reconciliation specifically.
	if f.calls.Add(1) > 1 {
		return nil, errors.New("turn reconciliation failed")
	}
	return f.TurnService.GetActiveTurn(ctx, sessionID)
}

func (f *failingTurnReconciler) CompleteTurn(ctx context.Context, turnID string) error {
	return errors.New("turn reconciliation failed")
}

// @covers AC-PLATFORM-TURN-CONTINUITY-001.7
func TestSilentCancellation_FailedReconcileStaysFenced(t *testing.T) {
	ctx := context.Background()
	svc, manager, _, _ := newFencedSilentCancelFixture(t)
	manager.armFence("execution-1", 7)
	svc.turnService = &failingTurnReconciler{TurnService: svc.turnService}

	operation, owner, _ := svc.claimCancellationWithAction("s1", cancellationKindSilent, nil)
	require.True(t, owner)
	err := svc.runSilentCancellationOwned(ctx, "t1", "s1", operation)
	svc.finishCancellationWithActions(ctx, "s1", operation, err)
	require.Error(t, err)

	_, acks, _ := manager.snapshot()
	require.Empty(t, acks, "failed reconciliation must not acknowledge retained failure")
	_, promptErr := manager.PromptAgentWithAttachments(ctx, "s1", "successor", nil, false)
	require.ErrorIs(t, promptErr, lifecycle.ErrPromptSettlementPending)
	requireNoCancelGuardReferences(t, svc, "s1")
}

// @covers AC-PLATFORM-TURN-CONTINUITY-001.7
func TestSilentCancellation_StaleFailureAfterSuccessor(t *testing.T) {
	ctx := context.Background()
	svc, manager, repo, messages := newFencedSilentCancelFixture(t)
	entry, err := svc.messageQueue.QueueMessage(ctx, "s1", "t1", "replacement prompt", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	manager.onCancel = func() {
		manager.armFence("execution-1", 7)
		svc.handleAgentTurnFailed(ctx, retainedTurnFailureData())
	}
	sent, err := svc.SendQueuedNow(ctx, "s1", QueueSendNowScopeEntry, entry.ID)
	require.NoError(t, err)
	require.Equal(t, 1, sent)
	requireReplacementSettled(t, svc, manager)

	// Confirm the successor turn is open and running at generation 8.
	require.NoError(t, repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateRunning, ""))
	successorTurn, err := svc.turnService.StartTurn(ctx, "s1")
	require.NoError(t, err)
	svc.beginPromptAttempt("s1", "execution-1", 8, false)
	require.Equal(t, uint64(8), manager.currentPromptGeneration.Load())

	msgCountBefore := len(messages.sessionMessages)
	acksBefore := len(manager.acknowledged)
	stalePayload := watcher.AgentEventData{
		TaskID: "t1", SessionID: "s1", AgentExecutionID: "execution-1",
		OwnerKind: string(lifecycle.ExecutionOwnerTask), AgentProfileID: "profile-codex",
		AgentID: "codex-acp", TurnID: "turn-1", PromptGeneration: 7,
		ErrorMessage:             "cancelled",
		PromptFailureDisposition: streams.PromptFailureDispositionRetainRuntime,
	}
	svc.handleAgentTurnFailed(ctx, stalePayload)
	svc.handleAgentTurnFailed(ctx, stalePayload)

	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, session.State)
	activeTurn, err := svc.turnService.GetActiveTurn(ctx, "s1")
	require.NoError(t, err)
	require.NotNil(t, activeTurn)
	require.Equal(t, successorTurn.ID, activeTurn.ID)
	_, acksAfter, promptsAfter := manager.snapshot()
	require.Len(t, acksAfter, acksBefore, "stale failure must not acknowledge successor generation")
	require.Len(t, messages.sessionMessages, msgCountBefore, "stale failure must not add duplicate message")
	require.Len(t, promptsAfter, 1, "stale failure must not dispatch another prompt")
}
