package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	dynamicruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestPostgresSetSessionPrimaryIfAutomaticCandidateChecksCurrentEligibility(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	ctx := context.Background()
	taskID := "task-primary-promotion-" + uuid.NewString()
	now := time.Now().UTC()
	_, err = db.ExecContext(ctx, db.Rebind(`
		INSERT INTO tasks (id, workspace_id, title, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
	`), taskID, "workspace-"+taskID, "Primary promotion", now, now)
	require.NoError(t, err)

	incarnationID := "incarnation-" + uuid.NewString()
	candidate := &models.TaskSession{
		ID: "candidate-" + uuid.NewString(), TaskID: taskID, QueueIncarnationID: incarnationID,
		State: models.TaskSessionStateRunning, AgentProfileID: "profile-primary",
		RouteGeneration: 1, RouteState: "retry_wait",
	}
	routeCandidate := &models.TaskSession{
		ID: "route-candidate-" + uuid.NewString(), TaskID: taskID,
		State: models.TaskSessionStateRunning, AgentProfileID: "profile-route",
		RouteGeneration: 1, RouteState: "retry_wait",
	}
	idleCandidate := &models.TaskSession{
		ID: "idle-candidate-" + uuid.NewString(), TaskID: taskID, State: models.TaskSessionStateIdle,
	}
	oldPrimary := &models.TaskSession{ID: "old-primary-" + uuid.NewString(), TaskID: taskID, State: models.TaskSessionStateWaitingForInput, IsPrimary: true}
	for _, session := range []*models.TaskSession{candidate, routeCandidate, idleCandidate, oldPrimary} {
		require.NoError(t, repo.CreateTaskSession(ctx, session))
	}
	assertPrimarySession(t, db, taskID, oldPrimary.ID)

	promoted, err := repo.SetSessionPrimaryIfAutomaticCandidate(ctx, taskID, candidate.ID, true, false, false)
	require.NoError(t, err)
	require.True(t, promoted)
	assertPrimarySession(t, db, taskID, candidate.ID)

	require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, &models.SessionRecoveryBlock{
		ID: "block-" + uuid.NewString(), SessionID: candidate.ID, IncarnationID: candidate.QueueIncarnationID,
		Reason: "unknown_prompt_outcome", State: models.RecoveryBlockOpen,
	}))
	assertPrimarySession(t, db, taskID, candidate.ID)
	require.NoError(t, repo.SetSessionPrimary(ctx, oldPrimary.ID))
	promoted, err = repo.SetSessionPrimaryIfAutomaticCandidate(ctx, taskID, candidate.ID, true, false, false)
	require.NoError(t, err)
	require.False(t, promoted, "a newly opened recovery block must reject a stop promotion")
	assertPrimarySession(t, db, taskID, oldPrimary.ID)
	promoted, err = repo.SetSessionPrimaryIfAutomaticCandidate(ctx, taskID, candidate.ID, false, true, true)
	require.NoError(t, err)
	require.True(t, promoted, "removal can retain a recovery-blocked session as its final fallback")

	require.NoError(t, repo.SaveRouteState(ctx, dynamicruntime.RouteState{
		SessionID: routeCandidate.ID, LogicalProfileID: routeCandidate.AgentProfileID,
		Generation: 2, Status: "action_required", UpdatedAt: now,
	}))
	require.NoError(t, repo.SetSessionPrimary(ctx, oldPrimary.ID))
	promoted, err = repo.SetSessionPrimaryIfAutomaticCandidate(ctx, taskID, routeCandidate.ID, true, false, false)
	require.NoError(t, err)
	require.False(t, promoted, "the durable route must reject a stale projection at the write boundary")
	assertPrimarySession(t, db, taskID, oldPrimary.ID)

	promoted, err = repo.SetSessionPrimaryIfAutomaticCandidate(ctx, taskID, idleCandidate.ID, true, false, false)
	require.NoError(t, err)
	require.False(t, promoted, "stop promotion must reject an idle session")
	promoted, err = repo.SetSessionPrimaryIfAutomaticCandidate(ctx, taskID, idleCandidate.ID, false, true, false)
	require.NoError(t, err)
	require.True(t, promoted, "removal may promote an idle session")
}

func assertPrimarySession(t *testing.T, db *sqlx.DB, taskID, expectedID string) {
	t.Helper()
	var actualID string
	require.NoError(t, db.Get(&actualID,
		db.Rebind(`SELECT id FROM task_sessions WHERE task_id = ? AND is_primary = 1`), taskID,
	))
	require.Equal(t, expectedID, actualID)
}
