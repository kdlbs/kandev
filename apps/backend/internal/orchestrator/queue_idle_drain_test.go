package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

// A message left on an idle session, with no turn end or enqueue to drain it,
// is delivered by the sweep backstop.
func TestIdleQueueDrainDispatchesMessageLeftOnIdleSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptDone:             make(chan struct{}),
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{})
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, "session1", "task1", "exec-1")
	_, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "left behind", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	svc.drainIdleQueues(ctx)

	select {
	case <-agentMgr.promptDone:
	case <-time.After(2 * time.Second):
		t.Fatal("sweep did not dispatch to the live execution")
	}
	require.Eventually(t, func() bool {
		return svc.messageQueue.GetStatus(ctx, "session1").Count == 0
	}, 2*time.Second, 10*time.Millisecond)
	require.Empty(t, svc.messageQueue.GetStatus(ctx, "session1").Entries)
}

func TestIdleQueueDrainKeepsRestoredSessionWithoutExecutionQueued(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	agentMgr := &mockAgentManager{}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{})
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	_, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "restored", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	svc.drainIdleQueues(ctx)

	status := svc.messageQueue.GetStatus(ctx, "session1")
	require.True(t, status.AutoRun)
	require.Len(t, status.Entries, 1)
	require.Equal(t, "restored", status.Entries[0].Content)
}

func TestIdleQueueDrainRestoresPromptWhenExecutionIsLostBeforeDispatch(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	var livenessChecks atomic.Int32
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunningFn: func(context.Context, string) bool {
			return livenessChecks.Add(1) <= 2
		},
		startAgentProcessFunc: func(context.Context, string) error {
			t.Error("idle sweep attempted to start a replacement execution")
			return nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{})
	dispatchCompleted := make(chan struct{})
	var completionSignaled atomic.Bool
	svc.onQueuedMessageExecutionComplete = func() {
		if completionSignaled.CompareAndSwap(false, true) {
			close(dispatchCompleted)
		}
	}
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, "session1", "task1", "exec-1")
	queued, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "lost runtime", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	svc.drainIdleQueues(ctx)

	require.Eventually(t, func() bool {
		status := svc.messageQueue.GetStatus(ctx, "session1")
		return len(status.Entries) == 1 && status.Entries[0].ID == queued.ID
	}, 2*time.Second, 10*time.Millisecond)
	select {
	case <-dispatchCompleted:
	case <-time.After(2 * time.Second):
		t.Fatal("queued dispatch did not finish after losing its execution")
	}
	require.Equal(t, int32(3), livenessChecks.Load(), "dispatch must revalidate the execution before attempting a resume")
	require.Nil(t, svc.pendingQueuedDispatch("session1"), "lost execution must not trigger an unfenced follow-up drain")
	require.Nil(t, svc.acceptedQueuedDispatchForSession("session1"))
}

// The backstop never overrides a paused Auto-run policy.
func TestIdleQueueDrainKeepsPausedQueue(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	agentMgr := &mockAgentManager{isAgentRunning: true}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{})
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, "session1", "task1", "exec-1")
	_, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "paused", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	require.NoError(t, svc.messageQueue.SetAutoRun(ctx, "session1", false))

	svc.drainIdleQueues(ctx)

	status := svc.messageQueue.GetStatus(ctx, "session1")
	require.False(t, status.AutoRun)
	require.Len(t, status.Entries, 1)
}

// A busy session keeps its queue for the turn-end drain.
func TestIdleQueueDrainSkipsRunningSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateRunning)
	_, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "wait", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	svc.drainIdleQueues(ctx)

	require.Len(t, svc.messageQueue.GetStatus(ctx, "session1").Entries, 1)
}

func TestIdleQueueDrainBackoffSpacesAttemptsAndForgetsEmptiedQueues(t *testing.T) {
	var backoff idleQueueDrainBackoff
	now := time.Now()
	require.True(t, backoff.due("s1", now))
	backoff.attempted("s1", now)
	require.False(t, backoff.due("s1", now.Add(30*time.Second)))
	require.True(t, backoff.due("s1", now.Add(idleQueueDrainInitialBackoff)))
	backoff.attempted("s1", now.Add(idleQueueDrainInitialBackoff))
	require.False(t, backoff.due("s1", now.Add(2*idleQueueDrainInitialBackoff)))

	backoff.retain(nil, nil)
	require.True(t, backoff.due("s1", now))
}

// A dispatch that is still in flight keeps its session's backoff, so a
// message the dispatch returns to the queue waits out the delay instead of
// being relaunched on the next sweep.
func TestIdleQueueDrainKeepsBackoffWhileDispatchInFlight(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	svc.idleQueueDrain.attempted("session1", time.Now())
	svc.markQueuedDispatchInFlight("session1", "in-flight-entry")

	svc.drainIdleQueues(ctx)

	svc.dispatchingQueued.Delete("session1")
	_, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "requeued after timeout", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	svc.drainIdleQueues(ctx)

	require.Len(t, svc.messageQueue.GetStatus(ctx, "session1").Entries, 1)
}

// The sweep skips a session whose cancel-in-flight guard is held instead of
// waiting on it, and retries it on a later pass.
func TestIdleQueueDrainSkipsSessionWithBusyGuard(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	_, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "behind a busy guard", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	lock, release := svc.acquireCancelInFlightGuard("session1")
	lock.Lock()

	done := make(chan struct{})
	go func() {
		svc.drainIdleQueues(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		lock.Unlock()
		release()
		<-done
		t.Fatal("sweep waited on a busy session guard")
	}
	lock.Unlock()
	release()

	require.Len(t, svc.messageQueue.GetStatus(ctx, "session1").Entries, 1)
	require.True(t, svc.idleQueueDrain.due("session1", time.Now()))
}

func TestOpenCodeWakeupPauseHoldsAutonomousQueue(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	agentMgr := &mockAgentManager{isAgentRunning: true}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{ID: "turn", TaskID: "task1", TaskSessionID: "session1", StartedAt: time.Now()}))
	require.NoError(t, repo.CompleteTurn(ctx, "turn"))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{ID: "stop", TaskID: "task1", TaskSessionID: "session1", TurnID: "turn", AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeStatus, Content: "cancelled", Metadata: map[string]interface{}{"cancelled": true}}))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.OpenCodeWakeupMetadataKey, map[string]any{"stop": "stop", "mode": "paused"}))
	_, err := svc.messageQueue.QueueMessage(ctx, "session1", "task1", "queued", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	require.NoError(t, svc.messageQueue.SetAutoRun(ctx, "session1", true))
	require.Equal(t, queueDrainPaused, svc.drainQueuedMessageForPromptableSessionLockedOutcome(ctx, "session1"))
	require.Len(t, svc.messageQueue.GetStatus(ctx, "session1").Entries, 1)
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{ID: "next", TaskID: "task1", TaskSessionID: "session1", StartedAt: time.Now().Add(time.Second)}))
	blocked, err := svc.wakeupHoldBlocksAutomaticContinuation(ctx, "session1")
	require.NoError(t, err)
	require.False(t, blocked)
}
