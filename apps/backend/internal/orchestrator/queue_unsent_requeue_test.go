package orchestrator

import (
	"context"
	"errors"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func newUnsentRequeueSQLiteFixture(t *testing.T) (*Service, *sqliterepo.Repository, messagequeue.Repository, *messagequeue.Service) {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-unsent", "session-unsent", "step-unsent")
	queueRepo, err := messagequeue.NewSQLiteRepository(repo.DBX(), repo.DBX())
	require.NoError(t, err)
	queue := messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
	svc := createTestService(repo, newQueueTestStepGetter("step-unsent"), newMockTaskRepo())
	svc.messageQueue = queue
	return svc, repo, queueRepo, queue
}

func countDispatchClaims(t *testing.T, repo *sqliterepo.Repository, sessionID string) int {
	t.Helper()
	var count int
	require.NoError(t, repo.DBX().Get(&count, `SELECT COUNT(*) FROM queue_dispatch_claims WHERE session_id = ?`, sessionID))
	return count
}

// @covers AC-TASKS-IDLE-QUEUE-DRAIN-001.5
func TestQueueUnsent_FenceRejectionRequeues(t *testing.T) {
	ctx := context.Background()
	svc, repo, queueRepo, queue := newUnsentRequeueSQLiteFixture(t)

	msgA, err := queue.QueueMessageWithMetadata(ctx, "session-unsent", "task-unsent", "message A", "", messagequeue.QueuedByAgent, false, nil, map[string]interface{}{"sender_task_id": "task-a"})
	require.NoError(t, err)
	msgB, err := queue.QueueMessageWithMetadata(ctx, "session-unsent", "task-unsent", "message B", "", messagequeue.QueuedByAgent, false, nil, map[string]interface{}{"sender_task_id": "task-b"})
	require.NoError(t, err)

	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "task-unsent", "session-unsent")
	require.NoError(t, err)
	reserved, dispatched, autoRun, err := queue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, autoRun && dispatched && reserved != nil)
	require.Equal(t, msgA.ID, reserved.ID)
	require.Equal(t, 1, countDispatchClaims(t, repo, "session-unsent"))

	var immediateDrains int
	svc.onQueuedMessageExecutionComplete = func() { immediateDrains++ }

	reservation := &queuedDispatchReservation{identity: identity, entryID: reserved.ID}
	fenceErr := &agentruntime.RequestNotSentError{Err: lifecycle.ErrPromptSettlementPending}
	svc.handleQueuedMessageExecutionError(ctx, "session-unsent", reserved, reservation, false, false, fenceErr)

	entries, err := queueRepo.ListBySession(ctx, "session-unsent")
	require.NoError(t, err)
	require.Len(t, entries, 2, "both A and B must remain pending")
	require.Equal(t, msgA.ID, entries[0].ID, "A must stay at the head of the queue")
	require.Equal(t, "message A", entries[0].Content)
	require.Equal(t, msgB.ID, entries[1].ID)
	require.False(t, entries[0].IsReservedInFlight())
	require.Zero(t, countDispatchClaims(t, repo, "session-unsent"), "requeue must delete the dispatch claim row")
	require.Zero(t, immediateDrains, "fence rejection must not schedule an immediate retry drain")
}

// @covers AC-TASKS-IDLE-QUEUE-DRAIN-001.5
func TestQueueUnsent_RetryDeliversOnce(t *testing.T) {
	ctx := context.Background()
	svc, repo, queueRepo, queue := newUnsentRequeueSQLiteFixture(t)

	msgA, err := queue.QueueMessage(ctx, "session-unsent", "task-unsent", "message A", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "task-unsent", "session-unsent")
	require.NoError(t, err)
	reserved, dispatched, autoRun, err := queue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, autoRun && dispatched && reserved != nil)

	reservation := &queuedDispatchReservation{identity: identity, entryID: reserved.ID}
	fenceErr := &agentruntime.RequestNotSentError{Err: lifecycle.ErrPromptSettlementPending}
	svc.handleQueuedMessageExecutionError(ctx, "session-unsent", reserved, reservation, false, false, fenceErr)

	entries, err := queueRepo.ListBySession(ctx, "session-unsent")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, msgA.ID, entries[0].ID)

	// Second drain succeeds and removes the ordinary entry with no duplicate delivery.
	reserved2, dispatched2, autoRun2, err := queue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, autoRun2 && dispatched2 && reserved2 != nil)
	require.Equal(t, msgA.ID, reserved2.ID)
	require.NoError(t, queue.DeletePendingQueueDispatch(ctx, reserved2))
	remaining, err := queueRepo.ListBySession(ctx, "session-unsent")
	require.NoError(t, err)
	require.Empty(t, remaining)
	require.Zero(t, countDispatchClaims(t, repo, "session-unsent"))
}

// @covers AC-TASKS-IDLE-QUEUE-DRAIN-001.5
func TestQueueUnsent_UncertainAndMissingExecutionNotRequeued(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "uncertain delivery", err: lifecycle.ErrUncertainPromptDelivery},
		{name: "missing execution wrapped in RequestNotSentError", err: &agentruntime.RequestNotSentError{Err: executor.ErrExecutionNotFound}},
		{name: "missing execution bare", err: errors.New("other failure")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, _, queueRepo, queue := newUnsentRequeueSQLiteFixture(t)
			_, err := queue.QueueMessage(ctx, "session-unsent", "task-unsent", "keep?", "", messagequeue.QueuedByAgent, false, nil)
			require.NoError(t, err)
			identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "task-unsent", "session-unsent")
			require.NoError(t, err)
			reserved, dispatched, autoRun, err := queue.ReserveQueuedWithAutoRunForSession(ctx, identity)
			require.NoError(t, err)
			require.True(t, autoRun && dispatched && reserved != nil)
			reservation := &queuedDispatchReservation{identity: identity, entryID: reserved.ID}

			svc.handleQueuedMessageExecutionError(ctx, "session-unsent", reserved, reservation, false, false, tc.err)

			entries, err := queueRepo.ListBySession(ctx, "session-unsent")
			require.NoError(t, err)
			require.Empty(t, entries, "error %v must not be requeued", tc.err)
		})
	}
}
