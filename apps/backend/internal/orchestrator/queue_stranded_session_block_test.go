package orchestrator

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

// A queued message for a WAITING_FOR_INPUT session with no executor record
// and no launch owner used to be reserved, fail in ensureSessionRunning with
// "no executor record", classify as ErrSessionRuntimeUnavailable, and
// requeue at the head on every drain. The stranded-session guard must leave
// the entry queued and visible without reserving it.
//
// Covers the non-dynamic remainder of AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.15:
// a session without a dynamic route keeps the existing delivery behavior only
// when a launch owner exists; without one the drain stops.
func TestQueueDrainSkipsSessionWithNoLaunchOwner(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "t1", "s1", models.TaskSessionStateWaitingForInput)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	workerDone := make(chan struct{}, 4)
	svc.onQueuedMessageExecutionComplete = func() { workerDone <- struct{}{} }

	_, err := svc.messageQueue.QueueMessage(ctx, "s1", "t1", "hello", "", "user", false, nil)
	require.NoError(t, err)

	for attempt := 0; attempt < 2; attempt++ {
		if svc.drainQueuedMessageForPromptableSession(ctx, "s1") {
			select {
			case <-workerDone:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for the dispatched queued message to settle")
			}
			t.Fatalf("drain %d dispatched a queued message to a session with no launch owner", attempt+1)
		}
	}
	require.Equal(t, []string{"hello"}, queueSnapshotContents(t, svc, "s1"))
}

// A dispatch that reaches ensureSessionRunning with no executor record and
// no launch owner must restore the entry at its original position instead
// of requeueing it into the retry loop, and must not change session state.
func TestQueuedDispatchToStrandedSessionRetainsEntry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		durable bool
	}{
		{name: "ordinary"},
		{name: "durable", durable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			const taskID, sessionID = "task-stranded-plain", "session-stranded-plain"
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
			svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
			identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
			require.NoError(t, err)
			_, err = svc.messageQueue.QueueMessageWithMetadata(
				ctx, sessionID, taskID, "hello", "", "user", false, nil,
				map[string]interface{}{messagequeue.MetadataLifecycleDurable: tc.durable},
			)
			require.NoError(t, err)
			queued, ok, _, err := svc.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
			require.NoError(t, err)
			require.True(t, ok)
			require.NotNil(t, queued)
			guard := svc.lockCancelInFlightGuard(sessionID)
			reservation := svc.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, queued.ID, queued)
			guard.release()
			require.NotNil(t, reservation)
			t.Cleanup(func() { svc.clearQueuedDispatchInFlightIfCurrent(sessionID, reservation) })

			dispatchErr := fmt.Errorf("%w: %w (state: %s)", ErrSessionRuntimeUnavailable, errSessionAwaitingRuntimeLaunch, models.TaskSessionStateWaitingForInput)
			svc.finishQueuedMessageExecution(
				ctx, sessionID, sessionID, queued, reservation, false, false, false, dispatchErr,
			)

			session, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			require.Equal(t, models.TaskSessionStateWaitingForInput, session.State,
				"retaining the entry must not change the session state")
			require.Equal(t, []string{"hello"}, queueSnapshotContents(t, svc, sessionID),
				"the entry must stay visible exactly once for the session recovery surfaces")
			require.False(t, svc.drainQueuedMessageForPromptableSession(ctx, sessionID),
				"later drains must keep waiting for a launch owner")
		})
	}
}

// The guard fails open on a live launch owner: a session with an executor
// row, or a CREATED session whose launch is still pending, keeps the
// existing delivery behavior.
func TestStrandedSessionGuardKeepsLaunchOwners(t *testing.T) {
	ctx := context.Background()

	t.Run("executor row present", func(t *testing.T) {
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, "t1", "s1", models.TaskSessionStateWaitingForInput)
		seedExecutorRunning(t, repo, "s1", "t1", "exec-live")
		svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
		session, err := repo.GetTaskSession(ctx, "s1")
		require.NoError(t, err)
		require.Equal(t, strandedWaitingNotStranded, svc.strandedWaitingSession(ctx, session))
		require.False(t, svc.queueDrainBlockedByStrandedSession(ctx, "s1"))
	})

	t.Run("created state is not stranded", func(t *testing.T) {
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, "t1", "s1", models.TaskSessionStateCreated)
		svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
		session, err := repo.GetTaskSession(ctx, "s1")
		require.NoError(t, err)
		require.Equal(t, strandedWaitingNotStranded, svc.strandedWaitingSession(ctx, session))
	})
}

// A ceiling deferral targeting this session is launch-owner evidence: the
// sweep will replay the launch, so the queued entry keeps retrying through
// the existing runtime-unavailable path instead of parking.
func TestStrandedSessionGuardKeepsDeferredLaunchOwner(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "t1", "s1", models.TaskSessionStateWaitingForInput)
	task, err := repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	task.Metadata = map[string]interface{}{
		models.MetaKeyDeferredLaunch: models.CeilingRecordKeys(models.CeilingDeferral{
			Kind:   models.CeilingLaunchResume,
			Origin: "test",
			Payload: map[string]interface{}{
				"session_id": "s1",
			},
			QueuedAt: time.Now().UTC(),
		}),
	}
	require.NoError(t, repo.UpdateTask(ctx, task))

	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	require.Equal(t, strandedWaitingNotStranded, svc.strandedWaitingSession(ctx, session),
		"a deferral targeting this session is a launch owner")
}

// Replacement fencing: a dispatch reserved for a superseded incarnation
// must not be restored onto the replacement session.
func TestStrandedRetainDoesNotRestoreReplacedIncarnation(t *testing.T) {
	ctx := context.Background()
	const taskID, sessionID = "task-stranded-replaced", "session-stranded-replaced"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())

	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
	require.NoError(t, err)
	_, err = svc.messageQueue.QueueMessage(ctx, sessionID, taskID, "old queued prompt", "", "user", false, nil)
	require.NoError(t, err)
	queued, ok, _, err := svc.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, queued)
	guard := svc.lockCancelInFlightGuard(sessionID)
	reservation := svc.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, queued.ID, queued)
	guard.release()
	require.NotNil(t, reservation)
	t.Cleanup(func() { svc.clearQueuedDispatchInFlightIfCurrent(sessionID, reservation) })

	_, err = repo.DB().ExecContext(ctx,
		`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`,
		"replacement-incarnation", sessionID,
	)
	require.NoError(t, err)
	dispatchErr := fmt.Errorf("%w: %w", ErrSessionRuntimeUnavailable, errSessionAwaitingRuntimeLaunch)
	svc.finishQueuedMessageExecution(
		ctx, sessionID, sessionID, queued, reservation, false, false, false, dispatchErr,
	)

	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, "replacement-incarnation", session.QueueIncarnationID)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	replacement := identity
	replacement.SessionIncarnationID = session.QueueIncarnationID
	entries, _, err := svc.messageQueue.SnapshotSessionForIdentity(ctx, replacement)
	require.NoError(t, err)
	require.Empty(t, entries, "a replaced incarnation must not receive the stale entry")
}

// The fast-path enqueue drain shares the same guard: QueueUserPrompt must
// leave the entry queued visibly instead of dispatching into the retry loop.
func TestQueueUserPromptStrandedSessionKeepsEntryQueued(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "t1", "s1", models.TaskSessionStateWaitingForInput)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	workerDone := make(chan struct{}, 4)
	svc.onQueuedMessageExecutionComplete = func() { workerDone <- struct{}{} }

	require.NoError(t, svc.QueueUserPrompt(ctx, "t1", "s1", "hello", "", false, nil,
		map[string]interface{}{}, true))

	select {
	case <-workerDone:
		t.Fatal("fast-path drain dispatched to a session with no launch owner")
	case <-time.After(300 * time.Millisecond):
	}
	require.Equal(t, []string{"hello"}, queueSnapshotContents(t, svc, "s1"))
}
