package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestDismissTaskInterruption(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	seedMetadataCASTask(t, repo, nil)
	runDismissTaskInterruptionContract(t, repo)
}

func TestPostgresDismissTaskInterruption(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo := newPostgresMetadataCASRepo(t, db)
	seedMetadataCASTask(t, repo, nil)
	runDismissTaskInterruptionContract(t, repo)
}

func TestDismissedInterruptionDoesNotReturnDuringRecoverySettlementRetry(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	ctx := context.Background()
	seedMetadataCASTask(t, repo, nil)
	recoveredAt := time.Now().UTC()
	settlement := models.InterruptedRecoverySettlement{
		Token:              "dismissed-recovery-settlement",
		ExpectedState:      models.TaskSessionStateRunning,
		RecoveredUpdatedAt: recoveredAt,
	}
	session := &models.TaskSession{
		ID:                 "dismissed-recovery-session",
		TaskID:             casTaskID,
		QueueIncarnationID: "dismissed-recovery-incarnation",
		State:              models.TaskSessionStateWaitingForInput,
		UpdatedAt:          recoveredAt,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRecoverySettlementPending: settlement,
		},
	}
	require.NoError(t, repo.CreateTaskSession(ctx, session))

	marker := models.InterruptedSessionMarker{
		IncarnationID: session.QueueIncarnationID,
		InterruptedAt: recoveredAt.Format(time.RFC3339Nano),
		Token:         settlement.Token,
	}
	changed, err := repo.SetTaskInterruptedSessionIfRecoveryCurrent(
		ctx, casTaskID, session.ID, recoveredAt, settlement.Token, marker,
	)
	require.NoError(t, err)
	require.True(t, changed)
	task, err := repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	stamp := models.TaskInterruptionStamp(casTaskID, task.Metadata)
	require.NotEmpty(t, stamp)
	result, err := repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, stamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissed, result)

	changed, err = repo.SetTaskInterruptedSessionIfRecoveryCurrent(
		ctx, casTaskID, session.ID, recoveredAt, settlement.Token, marker,
	)
	require.NoError(t, err)
	require.False(t, changed, "retrying the same settlement must keep the user's acknowledgement")
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	require.Empty(t, task.Metadata[models.MetaKeyInterruptedAt])
	require.Empty(t, models.TaskInterruptionStamp(casTaskID, task.Metadata))

	marker.Token = "later-interruption-token"
	marker.InterruptedAt = recoveredAt.Add(time.Minute).Format(time.RFC3339Nano)
	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, session.ID, marker)
	require.NoError(t, err)
	require.True(t, changed, "a different interruption token must become visible after dismissal")
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	require.NotEmpty(t, models.TaskInterruptionStamp(casTaskID, task.Metadata))
}

func TestFullTaskWriteDoesNotRestoreDismissedInterruption(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	ctx := context.Background()
	seedMetadataCASTask(t, repo, nil)
	session := &models.TaskSession{
		ID: "stale-task-write-session", TaskID: casTaskID,
		QueueIncarnationID: "stale-task-write-incarnation",
	}
	require.NoError(t, repo.CreateTaskSession(ctx, session))
	marker := models.InterruptedSessionMarker{
		IncarnationID: session.QueueIncarnationID,
		InterruptedAt: "2026-12-20T10:00:00Z",
		Token:         "stale-task-write-token",
	}
	changed, err := repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, session.ID, marker)
	require.NoError(t, err)
	require.True(t, changed)
	staleTask, err := repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	stamp := models.TaskInterruptionStamp(casTaskID, staleTask.Metadata)
	require.NotEmpty(t, stamp)

	result, err := repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, stamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissed, result)
	staleTask.Title = "Moved after dismissal"
	require.NoError(t, repo.UpdateTaskPreservingDeferredLaunch(ctx, staleTask))

	current, err := repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	require.Empty(t, current.Metadata[models.MetaKeyInterruptedAt])
	require.Empty(t, models.TaskInterruptionStamp(casTaskID, current.Metadata))
}

func runDismissTaskInterruptionContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	const interruptedAt = "2026-12-20T10:00:00Z"
	const legacyAt = "2026-12-19T10:00:00Z"
	for _, session := range []models.TaskSession{
		{ID: "dismiss-session-a", TaskID: casTaskID, QueueIncarnationID: "inc-a"},
		{ID: "dismiss-session-b", TaskID: casTaskID, QueueIncarnationID: "inc-b"},
	} {
		require.NoError(t, repo.CreateTaskSession(ctx, &session))
	}
	initialMetadata := `{"large":9007199254740993,"nested":{"precise":9007199254740995,"text":"leave exactly"},"unrelated":[1,2,3],"last_turn_error":{"stamp":"error-stamp","session_id":"session-error","turn_id":"turn","occurred_at":"2026-12-20T09:00:00Z","message":"failed"},"interrupted_at":"2026-12-20T10:00:00Z","interrupted_legacy_at":"2026-12-19T10:00:00Z","interrupted_sessions":{"dismiss-session-a":{"incarnation_id":"inc-a","interrupted_at":"2026-12-20T10:00:00Z","token":"token-a"},"dismiss-session-b":{"incarnation_id":"inc-b","interrupted_at":"2026-12-20T10:00:00Z","token":"token-b"}}}`
	_, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`UPDATE tasks SET metadata=? WHERE id=?`), initialMetadata, casTaskID)
	require.NoError(t, err)

	task, err := repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	observedStamp := models.TaskInterruptionStamp(casTaskID, task.Metadata)
	require.NotEmpty(t, observedStamp)
	observedUpdatedAt := task.UpdatedAt

	changed, err := repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "dismiss-session-a", models.InterruptedSessionMarker{
		IncarnationID: "inc-a",
		InterruptedAt: interruptedAt,
		Token:         "token-a-replaced",
	})
	require.NoError(t, err)
	require.True(t, changed)
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	replacementUpdatedAt := task.UpdatedAt
	result, err := repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, observedStamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissStale, result, "an equal-time token replacement must reject the delayed dismissal")
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	require.Equal(t, "token-a-replaced", task.Metadata[models.MetaKeyInterruptedSessions].(map[string]interface{})["dismiss-session-a"].(map[string]interface{})["token"])
	require.NotEmpty(t, models.TaskInterruptionStamp(casTaskID, task.Metadata))
	require.NotEqual(t, observedUpdatedAt, task.UpdatedAt, "the warning replacement itself should own the new task timestamp")
	require.Equal(t, replacementUpdatedAt, task.UpdatedAt, "a stale dismissal must not write the task")
	requireRawInterruptionValues(t, repo, casTaskID)

	freshStamp := models.TaskInterruptionStamp(casTaskID, task.Metadata)
	result, err = repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, freshStamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissed, result)
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	for _, key := range []string{models.MetaKeyInterruptedAt, models.MetaKeyLegacyInterruptedAt} {
		_, present := task.Metadata[key]
		require.False(t, present, "%s should be removed with the warning", key)
	}
	markers, markersPresent, err := models.LoadInterruptedSessionMarkers(task.Metadata)
	require.NoError(t, err)
	require.True(t, markersPresent, "scoped entries retain acknowledgements for settlement retries")
	require.Len(t, markers, 2)
	require.True(t, markers["dismiss-session-a"].Dismissed)
	require.True(t, markers["dismiss-session-b"].Dismissed)
	require.Empty(t, models.TaskInterruptionStamp(casTaskID, task.Metadata))
	turnError, ok := models.LoadTaskTurnError(task.Metadata)
	require.True(t, ok)
	require.Equal(t, "error-stamp", turnError.StampValue)
	requireRawInterruptionValues(t, repo, casTaskID)
	result, err = repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, freshStamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissNotFound, result)

	legacyTaskID := "task-interruption-legacy"
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: legacyTaskID, WorkspaceID: "ws-cas", WorkflowID: "wf-cas", Title: "Legacy",
	}))
	require.NoError(t, repo.SetTaskMetadataKey(ctx, legacyTaskID, models.MetaKeyInterruptedAt, legacyAt))
	task, err = repo.GetTask(ctx, legacyTaskID)
	require.NoError(t, err)
	legacyStamp := models.TaskInterruptionStamp(legacyTaskID, task.Metadata)
	require.NotEmpty(t, legacyStamp, "timestamp-only warnings remain dismissible")
	result, err = repo.DismissTaskInterruptionIfStamp(ctx, legacyTaskID, legacyStamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissed, result)

	malformedMetadata := `{"interrupted_at":"2026-12-20T11:00:00Z","interrupted_legacy_at":"2026-12-19T11:00:00Z","interrupted_sessions":"malformed","keep":true}`
	_, err = repo.DB().ExecContext(ctx, repo.db.Rebind(`UPDATE tasks SET metadata=? WHERE id=?`), malformedMetadata, casTaskID)
	require.NoError(t, err)
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	malformedStamp := models.TaskInterruptionStamp(casTaskID, task.Metadata)
	require.NotEmpty(t, malformedStamp, "malformed scoped markers still get a stable exact dismissal identity")
	result, err = repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, malformedStamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissed, result)
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	require.Equal(t, true, task.Metadata["keep"])
	for _, key := range []string{models.MetaKeyInterruptedAt, models.MetaKeyInterruptedSessions, models.MetaKeyLegacyInterruptedAt} {
		_, present := task.Metadata[key]
		require.False(t, present, "%s should be removed with malformed warning metadata", key)
	}
}

func TestTaskInterruptionWritesPreserveUnrelatedRawJSON(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	ctx := context.Background()
	seedMetadataCASTask(t, repo, nil)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-raw-interruption", TaskID: casTaskID,
		QueueIncarnationID: "incarnation-raw-interruption",
	}))
	original := `{"large":9007199254740993,"nested":{"precise":9007199254740995,"text":"leave exactly"},"unrelated":[1,2,3]}`
	_, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`UPDATE tasks SET metadata=? WHERE id=?`), original, casTaskID)
	require.NoError(t, err)
	marker := models.InterruptedSessionMarker{
		IncarnationID: "incarnation-raw-interruption",
		InterruptedAt: "2026-11-25T10:00:00Z",
		Token:         "token-raw-interruption",
	}

	changed, err := repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "session-raw-interruption", marker)
	require.NoError(t, err)
	require.True(t, changed)
	requireRawInterruptionValues(t, repo, casTaskID)

	changed, err = repo.ResolveTaskInterruptedSession(ctx, casTaskID, "session-raw-interruption", marker.IncarnationID, marker.Token, "")
	require.NoError(t, err)
	require.True(t, changed)
	requireRawInterruptionValues(t, repo, casTaskID)

	marker.Token = "token-delete-interruption"
	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "session-raw-interruption", marker)
	require.NoError(t, err)
	require.True(t, changed)
	deleted, err := repo.DeleteTaskSessionWithAttachments(ctx, &models.TaskSession{
		ID: "session-raw-interruption", TaskID: casTaskID,
		QueueIncarnationID: "incarnation-raw-interruption",
	})
	require.NoError(t, err)
	require.Empty(t, deleted)
	requireRawInterruptionValues(t, repo, casTaskID)
}

func requireRawInterruptionValues(t *testing.T, repo *Repository, taskID string) {
	t.Helper()
	var raw string
	require.NoError(t, repo.DB().QueryRowContext(context.Background(), repo.db.Rebind(
		`SELECT metadata FROM tasks WHERE id=?`,
	), taskID).Scan(&raw))
	var values map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(raw), &values))
	require.Equal(t, json.RawMessage(`9007199254740993`), values["large"])
	require.Equal(t, json.RawMessage(`{"precise":9007199254740995,"text":"leave exactly"}`), values["nested"])
	require.Equal(t, json.RawMessage(`[1,2,3]`), values["unrelated"])
}

func TestDeleteTaskSessionWithMalformedInterruptedMetadata(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	ctx := context.Background()
	seedMetadataCASTask(t, repo, nil)
	session := &models.TaskSession{
		ID: "session-malformed-interruption", TaskID: casTaskID,
		QueueIncarnationID: "incarnation-malformed-interruption",
	}
	require.NoError(t, repo.CreateTaskSession(ctx, session))
	malformed := `{"interrupted_sessions":"legacy-malformed-value","interrupted_at":"2026-11-25T10:00:00Z","keep":true}`
	_, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`UPDATE tasks SET metadata=? WHERE id=?`), malformed, casTaskID)
	require.NoError(t, err)

	_, err = repo.DeleteTaskSessionWithAttachments(ctx, session)
	require.NoError(t, err)
	_, err = repo.GetTaskSession(ctx, session.ID)
	require.Error(t, err)
	var stored string
	require.NoError(t, repo.DB().QueryRowContext(ctx, repo.db.Rebind(`SELECT metadata FROM tasks WHERE id=?`), casTaskID).Scan(&stored))
	require.JSONEq(t, malformed, stored)
}

func TestRemoveTaskInterruptedSessionReportsMalformedEntries(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	ctx := context.Background()
	seedMetadataCASTask(t, repo, nil)
	malformed := `{"interrupted_sessions":"legacy-malformed-value","interrupted_at":"2026-11-25T10:00:00Z","keep":true}`
	_, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`UPDATE tasks SET metadata=? WHERE id=?`), malformed, casTaskID)
	require.NoError(t, err)

	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = repo.removeTaskInterruptedSessionTx(ctx, tx, casTaskID, "session", "incarnation")
	require.ErrorIs(t, err, errMalformedTaskInterruptionEntries)
	require.ErrorContains(t, err, "decode task interruption entries")
}
