package orchestrator

import (
	"context"
	"database/sql"
	"strconv"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestDeliveryStartupReplay(t *testing.T) {
	t.Run("crash/queue", func(t *testing.T) { testStartupClaim(t, false) })
	t.Run("crash/send-now", func(t *testing.T) { testStartupClaim(t, true) })
	t.Run("crash/session", testStartupSession)
	t.Run("crash/replaced", testStartupReplacement)
	for _, n := range []int{0, 13248} {
		t.Run("history/"+strconv.Itoa(n), func(t *testing.T) { testStartupHistory(t, n) })
	}
}

func seedStartupHistory(t *testing.T, db *sql.DB, n int) {
	t.Helper()
	_, err := db.Exec(`
		CREATE TABLE replay_writes (id TEXT);
		CREATE TRIGGER count_replay AFTER UPDATE ON agent_delivery_effects
		WHEN NEW.stream_id = 'history' BEGIN INSERT INTO replay_writes VALUES(NEW.effect_key); END;`)
	require.NoError(t, err)
	if n == 0 {
		return
	}
	_, err = db.Exec(`
		WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i < ?)
		INSERT INTO agent_delivery_submissions(id, session_id, incarnation_id, harness_generation,
			owner_generation, payload_hash, payload, state, outcome, created_at, updated_at)
		SELECT 'sub-' || i, 'idle', 'idle', 1, i, 'hash', X'00', 'completed', 'completed',
			CURRENT_TIMESTAMP, CURRENT_TIMESTAMP FROM seq`, n)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO agent_delivery_effects(effect_key, stream_id, sequence, effect_type, state,
			created_at, session_id, incarnation_id, harness_generation, submission_id, turn_id, outcome)
		SELECT 'agent_delivery.terminal:history:' || owner_generation, 'history', owner_generation, ?,
			'block_resolved', created_at, session_id, incarnation_id, 1, id, 'turn-' || id, outcome
		FROM agent_delivery_submissions WHERE session_id = 'idle'`, models.DeliveryTerminalEffectType)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO agent_delivery_cursors(stream_id, session_id, incarnation_id, harness_generation,
			received_sequence, projected_sequence, updated_at)
		VALUES('history', 'idle', 'idle', 1, ?, ?, CURRENT_TIMESTAMP)`, n, n)
	require.NoError(t, err)
}

func testStartupHistory(t *testing.T, n int) {
	ctx := context.Background()
	_, repo := newServiceWithRealRepo(t)
	seedSession(t, repo, "idle-task", "idle", "", "idle")
	seedStartupHistory(t, repo.DB(), n)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "control", TaskID: "idle-task", QueueIncarnationID: "control"}))
	_, err := repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: "late", SessionID: "control", IncarnationID: "control", HarnessGeneration: 1, OwnerGeneration: 1,
		PayloadHash: "hash", Payload: []byte("prompt"), State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	event := persistedTerminalEvent("control", "control", 1, "late", "late-stream", "complete")
	projectOrchestratorDeliveryEvent(t, repo, ctx, event)
	for boot := 1; boot <= 3; boot++ {
		if boot == 3 {
			recordSettlementWorkflowOutcome(t, repo, ctx, event)
		}
		service := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
		b := bus.NewMemoryEventBus(testLogger())
		t.Cleanup(b.Close)
		service.eventBus = b
		updates := 0
		_, err = b.Subscribe(events.TaskSessionStateChanged, func(context.Context, *bus.Event) error { updates++; return nil })
		require.NoError(t, err)
		spy := &peerStartAccessCountingRepository{Repository: repo}
		service.repo = newRepoDouble(spy)
		start := time.Now()
		require.NoError(t, service.reconcileDurableQueueStateOnStartup(ctx))
		elapsed := time.Since(start)
		var writes int
		require.NoError(t, repo.DB().QueryRow("SELECT COUNT(*) FROM replay_writes").Scan(&writes))
		t.Logf("boot=%d history=%d duration=%s history writes=%d session reads=%d events=%d", boot, n, elapsed, writes, spy.getTaskSessionCalls.Load(), updates)
		require.Zero(t, writes)
		require.Zero(t, updates)
		if boot == 2 {
			require.Zero(t, spy.getTaskSessionCalls.Load())
		}
		sub, err := repo.GetAgentDeliverySubmission(ctx, "late")
		require.NoError(t, err)
		require.Equal(t, models.DeliverySubmissionCompleted, sub.State)
		require.Equal(t, boot == 3, sub.FullySettledAt != nil)
	}
}

func testStartupSession(t *testing.T) {
	f := seedOrchestratorSettledSessionState(t, "startup-deferred", false)
	ctx := context.Background()
	_, err := f.repo.DB().Exec("DELETE FROM agent_delivery_effects WHERE effect_key=?", workflowEffectKey(f.turnID))
	require.NoError(t, err)
	require.NoError(t, f.service.reconcileDurableQueueStateOnStartup(ctx))
	requireDeliverySessionState(t, f.repo, f.sessionID, models.TaskSessionStateWaitingForInput)
	sub, err := f.repo.GetAgentDeliverySubmission(ctx, f.submission)
	require.NoError(t, err)
	require.Nil(t, sub.FullySettledAt)
}

func testStartupClaim(t *testing.T, sendNow bool) {
	ctx := context.Background()
	service, repo := newServiceWithRealRepo(t)
	path := t.TempDir() + "/claims.db"
	q, db, id, _ := newIdentityWorkflowTransferQueue(t, path, true)
	t.Cleanup(func() { _ = db.Close() })
	seedSession(t, repo, id.TaskID, id.SessionID, "step-1", id.SessionIncarnationID)
	msg, err := q.QueueMessageWithMetadataForSession(ctx, id, "prompt", "", messagequeue.QueuedByUser, false, nil, nil)
	require.NoError(t, err)
	var attempt string
	if sendNow {
		claim, err := q.ClaimSendNowForSession(ctx, id, []messagequeue.QueuedMessage{*msg})
		require.NoError(t, err)
		_, attempt, _ = claim.DeliverySubmission()
		require.NoError(t, q.SetPendingSendNowClaimDelivery(ctx, claim, messagequeue.DeliveryProtocolV1, attempt, "hash"))
	} else {
		claim, ok := q.ReserveQueued(ctx, id.SessionID)
		require.True(t, ok)
		_, attempt, _ = claim.DeliverySubmission()
		require.NoError(t, q.SetPendingQueueDispatchDelivery(ctx, claim, messagequeue.DeliveryProtocolV1, attempt, "hash"))
	}
	sub := normalizeDeliverySubmissionID(attempt)
	_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: sub, SessionID: id.SessionID, IncarnationID: id.SessionIncarnationID, HarnessGeneration: 1, OwnerGeneration: 1,
		DispatchAttemptID: attempt, PayloadHash: "hash", Payload: []byte("prompt"), State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	event := persistedTerminalEvent(id.SessionID, id.SessionIncarnationID, 1, sub, attempt, "complete")
	projectOrchestratorDeliveryEvent(t, repo, ctx, event)
	ok, err := repo.SettleAgentDeliveryTerminal(ctx, attempt, 1, models.DeliverySubmissionCompleted, time.Now())
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, db.Close())
	service.messageQueue = q
	require.Error(t, service.reconcileAgentDeliverySettlements(ctx, ""))
	reopened, db2, _, _ := newIdentityWorkflowTransferQueue(t, path, false)
	t.Cleanup(func() { _ = db2.Close() })
	service.messageQueue = reopened
	require.NoError(t, service.reconcileAgentDeliverySettlements(ctx, ""))
	dispatches, err := reopened.ListPendingQueueDispatches(ctx)
	require.NoError(t, err)
	require.Empty(t, dispatches)
	claims, err := reopened.ListPendingSendNowClaims(ctx)
	require.NoError(t, err)
	require.Empty(t, claims)
	require.Zero(t, reopened.GetStatus(ctx, id.SessionID).Count)
	stored, err := repo.GetAgentDeliverySubmission(ctx, sub)
	require.NoError(t, err)
	require.Nil(t, stored.FullySettledAt)
}

func testStartupReplacement(t *testing.T) {
	f := seedOrchestratorSettledSessionState(t, "startup-replaced", false)
	ctx := context.Background()
	f.service.deliverySessionStateTestHook = func() {
		f.service.deliverySessionStateTestHook = nil
		require.NoError(t, f.repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: f.sessionID, IncarnationID: f.incarnation, Generation: 2,
			NativeSessionID: "replacement", CreationReason: "test",
		}))
	}
	require.NoError(t, f.service.reconcileDurableQueueStateOnStartup(ctx))
	require.Nil(t, f.service.deliverySessionStateTestHook)
	requireDeliverySessionState(t, f.repo, f.sessionID, models.TaskSessionStateRunning)
}
