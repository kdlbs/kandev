package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func publishedTurnFailures(b *mockEventBus) []any {
	var failures []any
	for _, e := range b.published() {
		if e.Subject == "task_session.turn_failed" {
			failures = append(failures, e.Event.Data)
		}
	}
	return failures
}

func TestResumableFailureSettlement(t *testing.T) {
	ctx := context.Background()
	for _, disposition := range []string{"", recoveryDispositionExhausted, stopReasonCancelled} {
		t.Run("direct/"+disposition, func(t *testing.T) {
			svc, _ := newTransientTestService(t)
			b := &mockEventBus{}
			svc.eventBus = b
			data := watcher.AgentEventData{TaskID: "t1", SessionID: "s1", TurnID: "turn-1", ErrorMessage: "usage limit reached", RecoveryDisposition: disposition}
			dispatch, settled := svc.handleRecoverableFailureLockedState(ctx, data, "test")
			require.True(t, settled)
			require.Empty(t, publishedTurnFailures(b), "do not deliver under the settlement guard")
			dispatch(ctx)
			session, err := svc.repo.GetTaskSession(ctx, "s1")
			require.NoError(t, err)
			require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
			if disposition == stopReasonCancelled {
				require.Empty(t, publishedTurnFailures(b))
				return
			}
			require.Equal(t, []any{map[string]any{"task_id": "t1", "session_id": "s1", "turn_id": "turn-1"}}, publishedTurnFailures(b))
		})
	}
	t.Run("already waiting", func(t *testing.T) {
		svc, _ := newTransientTestService(t)
		b := &mockEventBus{}
		svc.eventBus = b
		session, err := svc.repo.GetTaskSession(ctx, "s1")
		require.NoError(t, err)
		session.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, svc.repo.UpdateTaskSession(ctx, session))

		dispatch, settled := svc.handleRecoverableFailureLockedState(ctx, watcher.AgentEventData{
			TaskID: "t1", SessionID: "s1", TurnID: "turn-1", ErrorMessage: "unclassified failure",
		}, "test")
		require.True(t, settled)
		dispatch(ctx)
		require.Equal(t, []any{map[string]any{"task_id": "t1", "session_id": "s1", "turn_id": "turn-1"}}, publishedTurnFailures(b))
	})
	t.Run("successful recovery before dispatch", func(t *testing.T) {
		svc, _ := newTransientTestService(t)
		b := &mockEventBus{}
		svc.eventBus = b
		dispatch, settled := svc.handleRecoverableFailureLockedState(ctx, watcher.AgentEventData{
			TaskID: "t1", SessionID: "s1", TurnID: "turn-1", ErrorMessage: "unclassified failure",
		}, "test")
		require.True(t, settled)
		session, err := svc.repo.GetTaskSession(ctx, "s1")
		require.NoError(t, err)
		session.State = models.TaskSessionStateRunning
		require.NoError(t, svc.repo.UpdateTaskSession(ctx, session))
		dispatch(ctx)
		require.Empty(t, publishedTurnFailures(b))
	})
	t.Run("continuation failure", func(t *testing.T) {
		svc, _, entry := dispatchContinuationFixture(t)
		b := &mockEventBus{}
		svc.eventBus = b
		dispatch, settled := svc.settleContinuationFailureLocked(ctx, watcher.AgentEventData{
			TaskID: "t1", SessionID: "s1", TurnID: "turn-1", AgentExecutionID: "replacement-1", ErrorMessage: "interrupted",
		}, entry)
		require.True(t, settled)
		dispatch(ctx)
		require.Equal(t, []any{map[string]any{"task_id": "t1", "session_id": "s1", "turn_id": "turn-1"}}, publishedTurnFailures(b))
	})
	t.Run("continuation cancellation", func(t *testing.T) {
		svc, _, entry := dispatchContinuationFixture(t)
		b := &mockEventBus{}
		svc.eventBus = b
		dispatch, settled := svc.settleContinuationFailureLocked(ctx, watcher.AgentEventData{
			TaskID: "t1", SessionID: "s1", TurnID: "turn-1", AgentExecutionID: "replacement-1",
			ErrorMessage: "interrupted", RecoveryDisposition: stopReasonCancelled,
		}, entry)
		require.True(t, settled)
		dispatch(ctx)
		require.Empty(t, publishedTurnFailures(b))
	})
	t.Run("automatic failover", func(t *testing.T) {
		f := newMidTurnFixture(t, "notify-failover", true)
		b := &mockEventBus{}
		f.svc.eventBus = b
		f.launch = true
		session, err := f.repo.GetTaskSession(ctx, f.session)
		require.NoError(t, err)
		session.State = models.TaskSessionStateRunning
		require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
		installInterruptionTurnService(t, f.svc)
		f.observeOutput()
		data := watcher.AgentEventData{TaskID: f.taskID, SessionID: f.session, AgentExecutionID: f.execution, PromptGeneration: 1, ErrorMessage: "rate limited"}
		guard, release := f.svc.acquireCancelInFlightGuard(f.session)
		guard.Lock()
		route := f.svc.routeDynamicAgentFailureWithEvidence(ctx, data, rateLimited(), nil, true)
		dispatch, settled := f.svc.recoverableFailureAfterRoute(ctx, data, "test", route.midTurnHandoff)
		guard.Unlock()
		release()
		require.NotNil(t, route.midTurnHandoff)
		require.True(t, settled)
		dispatch(ctx)
		f.svc.dynamicSuccessorWorkers.Wait()
		require.Equal(t, 1, f.requestCount())
		require.Empty(t, publishedTurnFailures(b))
	})
	t.Run("scheduled retry", func(t *testing.T) {
		f := newFailedRouteFixture(t, "notify-retry", failedRouteSettings{autoRetry: true, max: 1})
		f.exhaustWithRateLimit()
		b := &mockEventBus{}
		f.svc.eventBus = b
		session, err := f.repo.GetTaskSession(ctx, f.session)
		require.NoError(t, err)
		session.State = models.TaskSessionStateRunning
		require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
		dispatch, settled := f.svc.handleRecoverableFailureLockedState(ctx, watcher.AgentEventData{TaskID: f.taskID, SessionID: f.session, ErrorMessage: "rate limited"}, "test")
		require.True(t, settled)
		dispatch(ctx)
		require.Empty(t, publishedTurnFailures(b))
	})
}
