package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

const inboxUpdateTestWindow = 14 * 24 * time.Hour

func TestListInboxUpdateCandidatesFiltersAndOrdersTasks(t *testing.T) {
	repo, db := newTaskStatusSummaryTestRepo(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	seedInboxUpdateTask(t, db, "new", "workspace", "session-new", now.Add(-time.Minute), false, false, false)
	seedInboxUpdateTask(t, db, "old", "workspace", "session-old", now.Add(-15*24*time.Hour), false, false, false)
	seedInboxUpdateTask(t, db, "archived", "workspace", "session-archived", now, true, false, false)
	seedInboxUpdateTask(t, db, "quick", "workspace", "session-quick", now, false, true, false)
	seedInboxUpdateTask(t, db, "running", "workspace", "session-running", now, false, false, true)
	seedInboxUpdateTask(t, db, "other-workspace", "other", "session-other", now, false, false, false)

	_, err := db.Exec(db.Rebind(`UPDATE task_sessions SET agent_profile_snapshot = ? WHERE id = ?`), `{"name":"Claude"}`, "session-new")
	require.NoError(t, err)
	seedInboxUpdateTask(t, db, "unnamed", "workspace", "session-unnamed", now.Add(-2*time.Minute), false, false, false)
	_, err = db.Exec(db.Rebind(`UPDATE task_sessions SET agent_profile_snapshot = '' WHERE id = ?`), "session-unnamed")
	require.NoError(t, err)

	got, more, err := repo.ListInboxUpdateCandidates(context.Background(), models.ListInboxUpdateCandidatesOptions{
		WorkspaceID: "workspace", Since: now.Add(-inboxUpdateTestWindow), Limit: 10,
	})
	require.NoError(t, err)
	require.False(t, more)
	require.Equal(t, []string{"new", "unnamed"}, inboxUpdateTaskIDs(got))
	require.Equal(t, "Claude", got[0].AgentName)
	require.Empty(t, got[1].AgentName)
	require.Equal(t, "session-new", got[0].SessionID)
	require.True(t, got[0].CompletedAt.Equal(now.Add(-time.Minute)))
}

func TestListInboxUpdateCandidatesCapsAtTenThousandAndUsesTurnIndex(t *testing.T) {
	repo, db := newTaskStatusSummaryTestRepo(t)
	seedInboxUpdateCandidates(t, db, "workspace-plan", 10_001, time.Now().UTC().Truncate(time.Microsecond))
	got, more, err := repo.ListInboxUpdateCandidates(context.Background(), models.ListInboxUpdateCandidatesOptions{
		WorkspaceID: "workspace-plan", Since: time.Now().Add(-inboxUpdateTestWindow), Limit: 10_000,
	})
	require.NoError(t, err)
	require.Len(t, got, 10_000)
	require.True(t, more)

	rows, err := db.QueryContext(context.Background(), db.Rebind("EXPLAIN QUERY PLAN "+inboxUpdateCandidateQuery(db.DriverName())),
		time.Now().Add(-inboxUpdateTestWindow), "workspace-plan", 10_001)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var details []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		details = append(details, detail)
	}
	require.NoError(t, rows.Err())
	require.True(t, strings.Contains(strings.Join(details, " "), "idx_turns_session_completed"), "plan = %v", details)
}

func seedInboxUpdateTask(t *testing.T, db *sqlx.DB, taskID, workspaceID, sessionID string, completedAt time.Time, archived, ephemeral, running bool) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := db.Exec(db.Rebind(`INSERT INTO tasks (id, workspace_id, title, created_at, updated_at, is_ephemeral) VALUES (?, ?, ?, ?, ?, ?)`),
		taskID, workspaceID, taskID, now, now, ephemeral)
	require.NoError(t, err)
	_, err = db.Exec(db.Rebind(`INSERT INTO task_sessions (id, task_id, state, is_primary, started_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`),
		sessionID, taskID, "WAITING_FOR_INPUT", true, now, now)
	require.NoError(t, err)
	_, err = db.Exec(db.Rebind(`INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, completed_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`),
		"turn-"+taskID, sessionID, taskID, now.Add(-time.Minute), completedAt, now, now)
	require.NoError(t, err)
	if archived {
		_, err = db.Exec(db.Rebind(`UPDATE tasks SET archived_at = ? WHERE id = ?`), now, taskID)
		require.NoError(t, err)
	}
	if running {
		_, err = db.Exec(db.Rebind(`INSERT INTO task_sessions (id, task_id, state, is_primary, started_at, updated_at) VALUES (?, ?, 'RUNNING', 0, ?, ?)`),
			"active-"+sessionID, taskID, now, now)
		require.NoError(t, err)
	}
}

func seedInboxUpdateCandidates(t *testing.T, db *sqlx.DB, workspaceID string, count int, completedAt time.Time) {
	t.Helper()
	tx, err := db.BeginTxx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	taskStmt, err := tx.Preparex(db.Rebind(`INSERT INTO tasks (id, workspace_id, title, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`))
	require.NoError(t, err)
	sessionStmt, err := tx.Preparex(db.Rebind(`INSERT INTO task_sessions (id, task_id, state, is_primary, started_at, updated_at) VALUES (?, ?, 'WAITING_FOR_INPUT', 1, ?, ?)`))
	require.NoError(t, err)
	turnStmt, err := tx.Preparex(db.Rebind(`INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, completed_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`))
	require.NoError(t, err)
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("candidate-%05d", i)
		sessionID := "session-" + id
		_, err = taskStmt.Exec(id, workspaceID, id, completedAt, completedAt)
		require.NoError(t, err)
		_, err = sessionStmt.Exec(sessionID, id, completedAt, completedAt)
		require.NoError(t, err)
		_, err = turnStmt.Exec("turn-"+id, sessionID, id, completedAt.Add(-time.Minute), completedAt, completedAt, completedAt)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())
}

func inboxUpdateTaskIDs(candidates []models.InboxUpdateCandidate) []string {
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.TaskID)
	}
	return ids
}
