package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestNewerLiveSelectionAndNavigation(t *testing.T) {
	exerciseNewerLiveSelectionAndNavigation(t, newRepoForSessionTests(t))
}

func TestPostgresNewerLiveSelectionAndNavigation(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	exerciseNewerLiveSelectionAndNavigation(t, repo)
}

func exerciseNewerLiveSelectionAndNavigation(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	const taskID = "task-newer-live"
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, Title: "Selection"}))
	now := time.Now().UTC()
	for i, id := range []string{"old", "live", "parked", "blocked"} {
		session := &models.TaskSession{ID: id, TaskID: taskID, QueueIncarnationID: id, State: models.TaskSessionStateRunning, StartedAt: now.Add(time.Duration(i) * time.Minute)}
		if id == "old" {
			session.State = models.TaskSessionStateFailed
		}
		if id == "parked" {
			session.Metadata = map[string]interface{}{models.SessionMetaKeyWorkflowParking: models.WorkflowParking{Stamp: "park", ParkedAt: now, SourceSessionID: id}}
		}
		require.NoError(t, repo.CreateTaskSession(ctx, session))
	}
	require.NoError(t, repo.SetSessionPrimary(ctx, "old"))
	require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, &models.SessionRecoveryBlock{ID: "block", SessionID: "blocked", IncarnationID: "blocked", State: models.RecoveryBlockOpen, Reason: "unknown_prompt_outcome"}))
	rows, err := repo.ListTaskSessionSummaryObservations(ctx, taskID)
	require.NoError(t, err)
	require.Len(t, rows, 4)
	for _, row := range rows {
		if row.ID == "old" {
			require.Equal(t, "live", row.DefaultSessionID)
		}
	}
	require.NoError(t, repo.SetSessionPrimary(ctx, "parked"))
	promoted, err := repo.PromoteNewerLiveSession(ctx, taskID, "old", "live")
	require.NoError(t, err)
	require.False(t, promoted)
	assertPrimarySession(t, repo.db, taskID, "parked")
	require.NoError(t, repo.SetSessionPrimary(ctx, "old"))
	require.NoError(t, repo.UpdateTaskSessionState(ctx, "old", models.TaskSessionStateRunning, ""))
	promoted, err = repo.PromoteNewerLiveSession(ctx, taskID, "old", "live")
	require.NoError(t, err)
	require.False(t, promoted)
	// Simulate recovery data becoming unreadable between observation and promotion.
	_, err = repo.db.ExecContext(ctx, "ALTER TABLE session_recovery_blocks RENAME TO unavailable_recovery_blocks")
	require.NoError(t, err)
	promoted, err = repo.PromoteNewerLiveSession(ctx, taskID, "old", "live")
	require.Error(t, err)
	require.False(t, promoted)
	assertPrimarySession(t, repo.db, taskID, "old")
}
