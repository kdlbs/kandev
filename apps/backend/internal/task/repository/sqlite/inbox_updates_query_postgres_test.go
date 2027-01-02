package sqlite

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestPostgresListInboxUpdateCandidatesUsesBoundedTenThousandSessionPlan(t *testing.T) {
	dsn := os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("KANDEV_TEST_POSTGRES_DSN is not configured")
	}
	db := testutil.OpenIsolatedPostgres(t, dsn)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Microsecond)
	seedPostgresInboxUpdateCandidates(t, db, "workspace-updates-pg", 10_001, now)

	got, more, err := repo.ListInboxUpdateCandidates(context.Background(), models.ListInboxUpdateCandidatesOptions{
		WorkspaceID: "workspace-updates-pg", Since: now.Add(-inboxUpdateTestWindow), Limit: 10_000,
	})
	require.NoError(t, err)
	require.Len(t, got, 10_000)
	require.True(t, more)

	var plan []byte
	err = db.QueryRowContext(context.Background(), db.Rebind("EXPLAIN (FORMAT JSON) "+inboxUpdateCandidateQuery(db.DriverName())),
		now.Add(-inboxUpdateTestWindow), "workspace-updates-pg", 10_001).Scan(&plan)
	require.NoError(t, err)
	require.True(t, strings.Contains(string(plan), "idx_turns_session_completed"), "plan = %s", plan)
}

func seedPostgresInboxUpdateCandidates(t *testing.T, db *sqlx.DB, workspaceID string, count int, completedAt time.Time) {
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
		id := fmt.Sprintf("pg-candidate-%05d", i)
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
