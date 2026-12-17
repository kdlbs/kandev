package sqlite_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceActivityWindowAndPagination(t *testing.T) {
	repo := newTestRepo(t)
	db := repo.ReaderDB()
	createControlMetricsTables(t, db)
	for _, statement := range []string{
		`ALTER TABLE tasks ADD COLUMN created_at TIMESTAMP`,
		`ALTER TABLE task_sessions ADD COLUMN completed_at TIMESTAMP`,
		`ALTER TABLE task_step_transitions ADD COLUMN id INTEGER`,
		`ALTER TABLE task_step_transitions ADD COLUMN session_id TEXT`,
		`CREATE TABLE IF NOT EXISTS office_activity_log (id TEXT PRIMARY KEY, workspace_id TEXT, target_type TEXT, target_id TEXT, session_id TEXT, created_at TIMESTAMP)`,
		`CREATE TABLE automations (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE automation_runs (id TEXT PRIMARY KEY, automation_id TEXT, task_id TEXT, session_id TEXT, display_title TEXT, created_at TIMESTAMP, protected_creator_user_id TEXT NOT NULL DEFAULT '')`,
	} {
		_, err := db.Exec(statement)
		require.NoError(t, err)
	}
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	insertControlStep(t, db, "work", "Work", "work", false)
	insertControlStep(t, db, "done", "Done", "work", true)
	insertControlTask(t, db, "own", "workspace-a", "IN_PROGRESS", "work", false, "manual", "")
	insertControlTask(t, db, "foreign", "workspace-b", "IN_PROGRESS", "work", false, "manual", "")
	insertControlTask(t, db, "old", "workspace-a", "IN_PROGRESS", "work", false, "manual", "")
	insertControlSession(t, db, "s-own", "own", "COMPLETED", true, now.Add(-time.Hour))
	insertControlSession(t, db, "s-foreign", "foreign", "RUNNING", true, now)
	run := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}
	run(`UPDATE tasks SET created_at=? WHERE id IN ('own','foreign')`, now)
	run(`UPDATE tasks SET created_at=? WHERE id='old'`, now.Add(-25*time.Hour))
	run(`UPDATE task_sessions SET completed_at=? WHERE id='s-own'`, now)
	run(`INSERT INTO task_step_transitions (id,task_id,to_workflow_step_id,occurred_at,session_id) VALUES (1,'own','work',?,'s-foreign'),(2,'own','done',?,'s-own')`, now, now)
	run(`INSERT INTO automations VALUES ('auto-a','workspace-a'),('auto-b','workspace-b')`)
	run(`INSERT INTO automation_runs VALUES ('run-a','auto-a','own','s-own','Title A',?,'creator'),('run-b','auto-b','foreign','s-foreign','Title B',?,'')`, now, now)
	for i := 0; i < 22; i++ {
		run(`INSERT INTO office_activity_log (id,workspace_id,actor_type,actor_id,action,target_type,target_id,session_id,created_at) VALUES (?,'workspace-a','system','office','test','task','foreign','s-foreign',?)`, fmt.Sprintf("entry-%02d", i), now)
	}

	ctx := context.Background()
	first, err := repo.ReadWorkspaceActivity(ctx, "workspace-a", "another-user", sqlite.WorkspaceActivityCursor{AsOf: now}, now)
	require.NoError(t, err)
	require.Len(t, first.Events, 20)
	require.NotNil(t, first.NextCursor)
	second, err := repo.ReadWorkspaceActivity(ctx, "workspace-a", "another-user", *first.NextCursor, now)
	require.NoError(t, err)
	require.Len(t, second.Events, 8)
	require.Nil(t, second.NextCursor)

	events := make(map[string]sqlite.WorkspaceActivityEvent)
	for _, event := range append(first.Events, second.Events...) {
		require.NotContains(t, events, event.ID)
		require.NotEqual(t, "foreign", event.TaskID)
		require.NotEqual(t, "s-foreign", event.SessionID)
		events[event.ID] = event
	}
	for _, id := range []string{"task:own", "move:1", "move:2", "start:s-own", "finish:s-own", "office:entry-00", "automation:run-a"} {
		require.Contains(t, events, id)
	}
	require.NotContains(t, events, "task:old")
	require.NotContains(t, events, "automation:run-b")
	require.Equal(t, "task_moved", events["move:2"].Kind)
	require.Equal(t, "s-own", events["move:2"].SessionID)
	require.Empty(t, events["automation:run-a"].TaskID)
	require.Empty(t, events["automation:run-a"].SessionID)

	creatorPage, err := repo.ReadWorkspaceActivity(ctx, "workspace-a", "creator", sqlite.WorkspaceActivityCursor{AsOf: now}, now)
	require.NoError(t, err)
	require.NotEmpty(t, creatorPage.Events)
	require.Equal(t, "automation:run-a", creatorPage.Events[0].ID)
	require.Equal(t, "own", creatorPage.Events[0].TaskID)
	require.Equal(t, "s-own", creatorPage.Events[0].SessionID)

	// A continuation may only show records inside the current retention window.
	later, err := repo.ReadWorkspaceActivity(ctx, "workspace-a", "another-user", *first.NextCursor, now.Add(24*time.Hour-30*time.Minute))
	require.NoError(t, err)
	for _, event := range later.Events {
		require.False(t, event.OccurredAt.Before(now.Add(-30*time.Minute)))
	}
}
