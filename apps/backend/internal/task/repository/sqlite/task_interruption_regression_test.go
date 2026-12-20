package sqlite

import (
	"context"
	"encoding/json"
	"testing"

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
	for _, key := range []string{models.MetaKeyInterruptedAt, models.MetaKeyInterruptedSessions, models.MetaKeyLegacyInterruptedAt} {
		_, present := task.Metadata[key]
		require.False(t, present, "%s should be removed with the warning", key)
	}
	turnError, ok := models.LoadTaskTurnError(task.Metadata)
	require.True(t, ok)
	require.Equal(t, "error-stamp", turnError.StampValue)
	requireRawInterruptionValues(t, repo, casTaskID)
	result, err = repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, freshStamp)
	require.NoError(t, err)
	require.Equal(t, models.TaskInterruptionDismissNotFound, result)

	legacyOnly := map[string]interface{}{models.MetaKeyInterruptedAt: legacyAt}
	require.NoError(t, repo.SetTaskMetadataKey(ctx, casTaskID, models.MetaKeyInterruptedAt, legacyOnly[models.MetaKeyInterruptedAt]))
	task, err = repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	legacyStamp := models.TaskInterruptionStamp(casTaskID, task.Metadata)
	require.NotEmpty(t, legacyStamp, "timestamp-only warnings remain dismissible")
	result, err = repo.DismissTaskInterruptionIfStamp(ctx, casTaskID, legacyStamp)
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
