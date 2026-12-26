package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func TestWorkflowWaitStore(t *testing.T) {
	t.Run("discovery reuses a live source handle within one session incarnation", func(t *testing.T) {
		repo := newTurnStepStampTestRepo(t)
		seedTurnStepStampSession(t, repo, "task", "step-a", "session")
		task, err := repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(t.Context(), "session")
		require.NoError(t, err)
		now := time.Now().UTC()
		request := &models.WorkflowWaitSource{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
			SessionIncarnationID: session.QueueIncarnationID, Kind: "ci", CandidateRef: "candidate-one",
			SourceGeneration: "head-one", Label: "CI candidate", Cursor: "head-one", ExpiresAt: now.Add(time.Hour),
		}
		first, err := repo.UpsertWorkflowWaitSource(t.Context(), request, now)
		require.NoError(t, err)
		replayed, err := repo.UpsertWorkflowWaitSource(t.Context(), request, now.Add(time.Minute))
		require.NoError(t, err)
		require.Equal(t, first.SourceRef, replayed.SourceRef)
		require.Equal(t, first.SourceRef, mustWorkflowWaitSource(t, repo, task.ID, session.ID,
			session.QueueIncarnationID, first.SourceRef, now.Add(2*time.Minute)).SourceRef)
		_, err = repo.GetWorkflowWaitSource(t.Context(), task.ID, session.ID, "other-incarnation", first.SourceRef, now)
		require.ErrorIs(t, err, ErrWorkflowWaitSourceStale)
		_, err = repo.GetWorkflowWaitSource(t.Context(), task.ID, session.ID, session.QueueIncarnationID,
			first.SourceRef, now.Add(2*time.Hour))
		require.ErrorIs(t, err, ErrWorkflowWaitSourceStale)
		rediscovery := *request
		rediscovery.Cursor = "next-state-cursor"
		rediscovery.ExpiresAt = now.Add(4 * time.Hour)
		updated, err := repo.UpsertWorkflowWaitSource(t.Context(), &rediscovery, now.Add(2*time.Hour))
		require.NoError(t, err)
		require.NotEqual(t, first.SourceRef, updated.SourceRef, "expired handles must not become valid again")
		require.Equal(t, "next-state-cursor", updated.Cursor)
		_, err = repo.GetWorkflowWaitSource(t.Context(), task.ID, session.ID, session.QueueIncarnationID, first.SourceRef, now.Add(2*time.Hour))
		require.ErrorIs(t, err, ErrWorkflowWaitSourceStale)
	})

	t.Run("wait registration is mutually exclusive with completion", func(t *testing.T) {
		repo := newTurnStepStampTestRepo(t)
		seedTurnStepStampSession(t, repo, "task", "step-a", "session")
		_, _, entry, err := repo.GetTaskWorkflowStepEntry(t.Context(), "task")
		require.NoError(t, err)
		task, err := repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(t.Context(), "session")
		require.NoError(t, err)
		turn := &models.Turn{ID: "turn-wait", TaskID: "task", TaskSessionID: "session", StartedAt: time.Now().UTC()}
		_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
		require.NoError(t, err)
		wait := workflowWaitForTurn(task, session, turn.ID, entry, "wait-before-signal")
		storeWorkflowWaitSource(t, repo, wait)
		_, inserted, err := repo.RegisterWorkflowWait(t.Context(), wait)
		require.NoError(t, err)
		require.True(t, inserted)
		_, claimed, err := repo.ClaimStepCompletionSignal(t.Context(), "task", "session", models.PendingStepCompletionSignal{
			StepID: "step-a", WorkflowStepTransitionID: &entry, SourceTurnID: turn.ID, Summary: "done",
		})
		require.ErrorIs(t, err, ErrStepCompletionWaitConflict)
		require.False(t, claimed)
	})

	t.Run("wait registration rejects a turn that already closed", func(t *testing.T) {
		repo := newTurnStepStampTestRepo(t)
		seedTurnStepStampSession(t, repo, "task", "step-a", "session")
		_, _, entry, err := repo.GetTaskWorkflowStepEntry(t.Context(), "task")
		require.NoError(t, err)
		task, err := repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(t.Context(), "session")
		require.NoError(t, err)
		turn := &models.Turn{ID: "turn-closed", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: time.Now().UTC()}
		_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
		require.NoError(t, err)
		wait := workflowWaitForTurn(task, session, turn.ID, entry, "wait-after-close")
		storeWorkflowWaitSource(t, repo, wait)
		require.NoError(t, repo.CompleteTurn(t.Context(), turn.ID))
		_, inserted, err := repo.RegisterWorkflowWait(t.Context(), wait)
		require.ErrorIs(t, err, ErrWorkflowWaitTurnClosed)
		require.False(t, inserted)
	})

	t.Run("completion claim is mutually exclusive with wait registration", func(t *testing.T) {
		repo := newTurnStepStampTestRepo(t)
		seedTurnStepStampSession(t, repo, "task", "step-a", "session")
		_, _, entry, err := repo.GetTaskWorkflowStepEntry(t.Context(), "task")
		require.NoError(t, err)
		task, err := repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(t.Context(), "session")
		require.NoError(t, err)
		turn := &models.Turn{ID: "turn-complete", TaskID: "task", TaskSessionID: "session", StartedAt: time.Now().UTC()}
		_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
		require.NoError(t, err)
		_, claimed, err := repo.ClaimStepCompletionSignal(t.Context(), "task", "session", models.PendingStepCompletionSignal{
			StepID: "step-a", WorkflowStepTransitionID: &entry, SourceTurnID: turn.ID, Summary: "done",
		})
		require.NoError(t, err)
		require.True(t, claimed)
		wait := workflowWaitForTurn(task, session, turn.ID, entry, "wait-after-signal")
		storeWorkflowWaitSource(t, repo, wait)
		_, inserted, err := repo.RegisterWorkflowWait(t.Context(), wait)
		require.ErrorIs(t, err, ErrWorkflowWaitCompletionConflict)
		require.False(t, inserted)
	})

	t.Run("wait-1", func(t *testing.T) {
		repo, _ := seedTaskTransferFixture(t)
		var count int
		err := repo.DBX().GetContext(context.Background(), &count, `SELECT COUNT(*) FROM workflow_waits`)
		require.NoError(t, err)
		require.Zero(t, count)
	})
	t.Run("register replay is scoped to the session incarnation", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := context.Background()
		session, err := repo.GetTaskSession(ctx, "session-running")
		require.NoError(t, err)
		entryID := workflowOwnerSQLiteEntry(t, repo, task.ID)
		require.NoError(t, repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
			workflowOwnerSQLiteRoute(task.ID, task.WorkflowStepID, session.ID, entryID, 1)))
		now := time.Now().UTC().Truncate(time.Microsecond)
		request := &models.WorkflowWait{
			WaitID: "wait-one", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
			SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
			WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entryID, OwnerEpoch: 1,
			CandidateRef: "candidate-test", Kind: "ci", SourceRef: "waitsrc_opaque", SourceCursor: "head-test",
			SourceGeneration: "head-test",
			OperationID:      "register-one", PayloadDigest: "payload-one",
			YieldTurnID: "turn-active", State: models.WorkflowWaitStateRegistered, Deadline: now.Add(2 * time.Hour),
			NextAttemptAt: now.Add(5 * time.Minute), CreatedAt: now, UpdatedAt: now,
		}
		storeWorkflowWaitSource(t, repo, request)
		created, inserted, err := repo.RegisterWorkflowWait(ctx, request)
		require.NoError(t, err)
		require.True(t, inserted)
		require.Equal(t, request.WaitID, created.WaitID)

		restarted, err := NewWithDB(repo.DBX(), repo.DBX(), nil)
		require.NoError(t, err)
		replayed, inserted, err := restarted.RegisterWorkflowWait(ctx, request)
		require.NoError(t, err)
		require.False(t, inserted)
		require.Equal(t, created.WaitID, replayed.WaitID)

		conflict := *request
		conflict.PayloadDigest = "changed-payload"
		_, _, err = restarted.RegisterWorkflowWait(ctx, &conflict)
		require.True(t, errors.Is(err, repoerrors.ErrTaskOperationConflict))
		found, err := restarted.HasWorkflowWaitForTurn(ctx, task.ID, session.ID, session.QueueIncarnationID, "turn-active")
		require.NoError(t, err)
		require.True(t, found)

		cancelled, changed, err := restarted.CancelWorkflowWait(ctx, task.ID, session.ID, session.QueueIncarnationID,
			request.WaitID, "cancel-one", "cancel-payload", now.Add(time.Second))
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, models.WorkflowWaitStateCancelled, cancelled.State)
		replayedCancel, changed, err := restarted.CancelWorkflowWait(ctx, task.ID, session.ID, session.QueueIncarnationID,
			request.WaitID, "cancel-one", "cancel-payload", now.Add(2*time.Second))
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, cancelled.Version, replayedCancel.Version)
	})

	t.Run("cancelling one subscription keeps its shared source reader active", func(t *testing.T) {
		repo := newTurnStepStampTestRepo(t)
		seedTurnStepStampSession(t, repo, "task", "step-a", "session")
		task, err := repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(t.Context(), "session")
		require.NoError(t, err)
		entry := workflowOwnerSQLiteEntry(t, repo, task.ID)
		turn := &models.Turn{ID: "turn-shared-wait", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: time.Now().UTC()}
		_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
		require.NoError(t, err)
		first := workflowWaitForTurn(task, session, turn.ID, entry, "shared-reader-one")
		second := workflowWaitForTurn(task, session, turn.ID, entry, "shared-reader-two")
		storeWorkflowWaitSource(t, repo, first)
		storeWorkflowWaitSource(t, repo, second)
		_, inserted, err := repo.RegisterWorkflowWait(t.Context(), first)
		require.NoError(t, err)
		require.True(t, inserted)
		_, inserted, err = repo.RegisterWorkflowWait(t.Context(), second)
		require.NoError(t, err)
		require.True(t, inserted)

		_, changed, err := repo.CancelWorkflowWait(t.Context(), task.ID, session.ID, session.QueueIncarnationID,
			first.WaitID, "cancel-shared-one", "payload-cancel-one", time.Now().UTC())
		require.NoError(t, err)
		require.True(t, changed)
		active, err := repo.ListWorkflowWaitsForTaskCandidate(t.Context(), task.ID, first.CandidateRef)
		require.NoError(t, err)
		require.Len(t, active, 1)
		require.Equal(t, second.WaitID, active[0].WaitID)
		stillYielded, err := repo.HasWorkflowWaitForTurn(t.Context(), task.ID, session.ID, session.QueueIncarnationID, turn.ID)
		require.NoError(t, err)
		require.True(t, stillYielded)
	})

	t.Run("evaluation budget and event de-duplication survive repository restart", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := t.Context()
		session, err := repo.GetTaskSession(ctx, "session-running")
		require.NoError(t, err)
		entry := workflowOwnerSQLiteEntry(t, repo, task.ID)
		require.NoError(t, repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
			workflowOwnerSQLiteRoute(task.ID, task.WorkflowStepID, session.ID, entry, 1)))
		start := time.Now().UTC().Truncate(time.Microsecond)
		turn := &models.Turn{ID: "turn-budget", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: start}
		_, err = repo.CreateTurnWithStepStamp(ctx, turn)
		require.NoError(t, err)
		source, err := repo.UpsertWorkflowWaitSource(ctx, &models.WorkflowWaitSource{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
			SessionIncarnationID: session.QueueIncarnationID, Kind: "ci", CandidateRef: "candidate-budget",
			SourceGeneration: "head-budget", Label: "CI for pull request #42", Cursor: "cursor-before",
			ExpiresAt: start.Add(24 * time.Hour),
		}, start)
		require.NoError(t, err)
		wait := &models.WorkflowWait{
			WaitID: "wait-budget", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
			SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
			WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entry, OwnerEpoch: 1,
			CandidateRef: "candidate-budget", Kind: "ci", SourceRef: source.SourceRef,
			SourceLabel: source.Label, SourceGeneration: source.SourceGeneration, SourceCursor: source.Cursor,
			OperationID: "register-budget", PayloadDigest: "payload-budget", YieldTurnID: turn.ID,
			State: models.WorkflowWaitStateRegistered, Deadline: start.Add(2 * time.Hour),
			NextAttemptAt: start.Add(models.WorkflowWaitObservationInterval), CreatedAt: start, UpdatedAt: start,
		}
		require.Equal(t, 49, wait.EvaluationBudget())
		_, inserted, err := repo.RegisterWorkflowWait(ctx, wait)
		require.NoError(t, err)
		require.True(t, inserted)

		registration, claimed, _, err := repo.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, start, true)
		require.NoError(t, err)
		require.True(t, claimed)
		require.NoError(t, repo.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, registration.Version))
		if _, claimed, _, err := repo.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, start.Add(time.Second), true); err != nil {
			t.Fatal(err)
		} else {
			require.False(t, claimed, "duplicate event must not buy another evaluation")
		}

		for minutes := 5; minutes <= 75; minutes += 5 {
			at := start.Add(time.Duration(minutes) * time.Minute)
			current, err := repo.GetWorkflowWait(ctx, task.ID, wait.WaitID)
			require.NoError(t, err)
			if !current.NextAttemptAt.After(at) {
				fallback, acquired, _, claimErr := repo.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, at, false)
				require.NoError(t, claimErr)
				if acquired {
					require.NoError(t, repo.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, fallback.Version))
				}
			}
			event, acquired, _, claimErr := repo.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, at, true)
			require.NoError(t, claimErr)
			require.True(t, acquired)
			require.NoError(t, repo.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, event.Version))
			_, duplicate, _, claimErr := repo.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, at.Add(time.Second), true)
			require.NoError(t, claimErr)
			require.False(t, duplicate)
			if minutes == 25 || minutes == 50 {
				repo, err = NewWithDB(repo.DBX(), repo.DBX(), nil)
				require.NoError(t, err)
			}
		}
		current, err := repo.GetWorkflowWait(ctx, task.ID, wait.WaitID)
		require.NoError(t, err)
		require.LessOrEqual(t, current.Evaluations, 32)
		require.Equal(t, models.WorkflowWaitStateRegistered, current.State, "unchanged waits must not produce interim wakes")
		settled, changed, err := repo.SettleWorkflowWait(ctx, wait.WaitID, current.Version,
			models.WorkflowWaitStateReady, "ci:updated:success", start.Add(75*time.Minute))
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, start.Add(75*time.Minute), settled.NextAttemptAt)
		dispatch, acquired, err := repo.ClaimWorkflowWaitDispatch(ctx, wait.WaitID, start.Add(75*time.Minute))
		require.NoError(t, err)
		require.True(t, acquired)
		require.Equal(t, "wfwait_wake_"+wait.WaitID, dispatch.QueueMessageID)
		retryAt := start.Add(75*time.Minute + 10*time.Second)
		require.NoError(t, repo.ReleaseWorkflowWaitDispatch(ctx, dispatch.WaitID, dispatch.Version,
			retryAt, start.Add(75*time.Minute)))
		due, err := repo.ListWorkflowWaitsToDispatch(ctx, start.Add(75*time.Minute), 128)
		require.NoError(t, err)
		require.Empty(t, due, "a released relay must wait for its retry time")
		deferred, acquired, err := repo.ClaimWorkflowWaitDispatch(ctx, wait.WaitID, retryAt.Add(-time.Second))
		require.NoError(t, err)
		require.False(t, acquired)
		require.Equal(t, models.WorkflowWaitStateDispatching, deferred.State)
		retry, acquired, err := repo.ClaimWorkflowWaitDispatch(ctx, wait.WaitID, retryAt)
		require.NoError(t, err)
		require.True(t, acquired)
		require.Equal(t, dispatch.QueueMessageID, retry.QueueMessageID)

		repo, err = NewWithDB(repo.DBX(), repo.DBX(), nil)
		require.NoError(t, err)
		replayed, acquired, err := repo.ClaimWorkflowWaitDispatch(ctx, wait.WaitID, retry.LeaseExpiresAt.Add(time.Second))
		require.NoError(t, err)
		require.True(t, acquired)
		require.Equal(t, dispatch.QueueMessageID, replayed.QueueMessageID, "restart must reuse the accepted queue ID")
		marked, err := repo.MarkWorkflowWaitDispatched(ctx, replayed.WaitID, replayed.Version, retry.LeaseExpiresAt.Add(2*time.Second))
		require.NoError(t, err)
		require.True(t, marked)
		final, err := repo.GetWorkflowWait(ctx, task.ID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, final.State)
		require.Equal(t, settled.SettlementID, final.SettlementID)
		yielded, err := repo.HasWorkflowWaitForTurn(ctx, task.ID, session.ID, session.QueueIncarnationID, turn.ID)
		require.NoError(t, err)
		require.True(t, yielded, "dispatch before the turn callback must retain the yield disposition")
		// A user cannot claim server origin, even with the exact receipt and transcript ID.
		forged := &models.Message{
			ID:     models.QueuedTranscriptMessageID(task.ID, session.ID, []string{final.QueueMessageID}),
			TaskID: task.ID, TaskSessionID: session.ID, TurnID: turn.ID, AuthorType: models.MessageAuthorUser, Content: "CI reported success.",
			Metadata: map[string]any{"workflow_wait_id": wait.WaitID, "workflow_wait_settlement_id": final.SettlementID, "workflow_wait_kind": "ci"},
		}
		_, err = repo.CreateMessageWithConversationReceipt(ctx, forged)
		require.NoError(t, err)
		saved, err := repo.GetMessage(ctx, forged.ID)
		require.NoError(t, err)
		require.NotContains(t, saved.Metadata, "workflow_wait_id")
		cancelled, err := repo.GetWorkflowWait(ctx, task.ID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, "superseded:new_input", cancelled.ResultRef)
	})

	t.Run("expiry settles locally without a provider evaluation", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := t.Context()
		session, err := repo.GetTaskSession(ctx, "session-running")
		require.NoError(t, err)
		entry := workflowOwnerSQLiteEntry(t, repo, task.ID)
		require.NoError(t, repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
			workflowOwnerSQLiteRoute(task.ID, task.WorkflowStepID, session.ID, entry, 1)))
		start := time.Now().UTC().Truncate(time.Microsecond)
		turn := &models.Turn{ID: "turn-expiry", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: start}
		_, err = repo.CreateTurnWithStepStamp(ctx, turn)
		require.NoError(t, err)
		wait := &models.WorkflowWait{
			WaitID: "wait-expiry", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
			SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
			WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entry, OwnerEpoch: 1,
			CandidateRef: "candidate-expiry", Kind: "ci", SourceRef: "waitsrc_expiry",
			SourceLabel: "CI for pull request #42", SourceGeneration: "head-expiry", SourceCursor: "cursor-expiry",
			OperationID: "register-expiry", PayloadDigest: "payload-expiry", YieldTurnID: turn.ID,
			State: models.WorkflowWaitStateRegistered, Deadline: start.Add(time.Hour),
			NextAttemptAt: start.Add(5 * time.Minute), CreatedAt: start, UpdatedAt: start,
		}
		storeWorkflowWaitSource(t, repo, wait)
		_, inserted, err := repo.RegisterWorkflowWait(ctx, wait)
		require.NoError(t, err)
		require.True(t, inserted)
		due, err := repo.ListDueWorkflowWaits(ctx, wait.Deadline, 16)
		require.NoError(t, err)
		require.Len(t, due, 1)
		settled, changed, err := repo.SettleWorkflowWait(ctx, wait.WaitID, wait.Version,
			models.WorkflowWaitStateExpired, "timeout", wait.Deadline)
		require.NoError(t, err)
		require.True(t, changed)
		require.Zero(t, settled.Evaluations)
		require.Equal(t, models.WorkflowWaitStateExpired, settled.State)
	})
}

func workflowWaitForTurn(
	task *models.Task,
	session *models.TaskSession,
	turnID string,
	entryID int64,
	operationID string,
) *models.WorkflowWait {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &models.WorkflowWait{
		WaitID: "wait-" + operationID, TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID, WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID,
		EntryID: entryID, OwnerEpoch: 0, CandidateRef: "candidate-test", Kind: "ci", SourceRef: "waitsrc_opaque",
		SourceGeneration: "head-test", SourceCursor: "head-test", OperationID: operationID,
		PayloadDigest: "payload-" + operationID, YieldTurnID: turnID, State: models.WorkflowWaitStateRegistered,
		Deadline: now.Add(time.Hour), NextAttemptAt: now.Add(time.Minute), CreatedAt: now, UpdatedAt: now,
	}
}

func storeWorkflowWaitSource(t *testing.T, repo *Repository, wait *models.WorkflowWait) {
	t.Helper()
	created, err := repo.UpsertWorkflowWaitSource(t.Context(), &models.WorkflowWaitSource{
		TaskID: wait.TaskID, WorkspaceID: wait.WorkspaceID, SessionID: wait.SessionID,
		SessionIncarnationID: wait.SessionIncarnationID, Kind: wait.Kind, CandidateRef: wait.CandidateRef,
		SourceGeneration: wait.SourceGeneration, Label: "CI candidate", Cursor: wait.SourceCursor,
		ExpiresAt: wait.Deadline,
	}, time.Now().UTC())
	require.NoError(t, err)
	wait.SourceRef = created.SourceRef
}

func mustWorkflowWaitSource(
	t *testing.T,
	repo *Repository,
	taskID, sessionID, incarnationID, sourceRef string,
	now time.Time,
) *models.WorkflowWaitSource {
	t.Helper()
	source, err := repo.GetWorkflowWaitSource(t.Context(), taskID, sessionID, incarnationID, sourceRef, now)
	require.NoError(t, err)
	return source
}
