package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

func newWorkflowSyncBlockerTestRepo(t *testing.T) *Repository {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "workflow-sync-blockers.db")
	dbConn, err := dbutil.OpenSQLite(dbPath)
	require.NoError(t, err)
	db := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	return repo
}

func seedBlockerTask(
	t *testing.T,
	repo *Repository,
	workspaceID, workflowID, title string,
	createdAt time.Time,
	mutate func(*models.Task),
) {
	t.Helper()
	task := &models.Task{
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		Title:       title,
		CreatedAt:   createdAt,
	}
	if mutate != nil {
		mutate(task)
	}
	require.NoError(t, repo.CreateTask(context.Background(), task))
}

func TestWorkflowSyncBlockers(t *testing.T) {
	repo := newWorkflowSyncBlockerTestRepo(t)
	ctx := context.Background()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "One"}))
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-2", Name: "Two"}))

	// Two repositories synced to different paths may define the same workflow
	// name. Blockers must stay attached to the workflow ID, never the name.
	now := time.Now().UTC()
	seedBlockerTask(t, repo, "ws-1", "wf-a", "Alpha", now.Add(-2*time.Minute), nil)
	seedBlockerTask(t, repo, "ws-1", "wf-a", "Archived", now.Add(-time.Minute), nil)
	seedBlockerTask(t, repo, "ws-1", "wf-a", "Ephemeral", now.Add(-time.Minute), nil)
	seedBlockerTask(t, repo, "ws-1", "wf-a", "Automation", now.Add(-time.Minute), nil)
	seedBlockerTask(t, repo, "ws-2", "wf-foreign", "Foreign", now.Add(-time.Minute), nil)
	seedBlockerTask(t, repo, "ws-1", "wf-b", "Beta", now.Add(-time.Minute), nil)
	_, err := repo.db.ExecContext(ctx, `UPDATE tasks SET archived_at = ?, is_ephemeral = 0 WHERE title = 'Archived'`, now)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, `UPDATE tasks SET is_ephemeral = 1 WHERE title = 'Ephemeral'`)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, `UPDATE tasks SET origin = ? WHERE title = 'Automation'`, models.TaskOriginAutomationRun)
	require.NoError(t, err)

	for workflowID, want := range map[string]int{"wf-a": 1, "wf-b": 1} {
		count, err := repo.CountTasksByWorkflow(ctx, workflowID)
		require.NoError(t, err)
		assert.Equal(t, want, count, "count for %s", workflowID)
	}

	tasks, err := repo.ListWorkflowBlockerTasks(ctx, "ws-1", []string{"wf-a", "wf-b"})
	require.NoError(t, err)
	require.Len(t, tasks, 2)
	assert.Equal(t, models.WorkflowSyncBlockerTask{ID: tasks[0].ID, WorkflowID: "wf-a", Title: "Alpha"}, tasks[0])
	assert.Equal(t, "wf-b", tasks[1].WorkflowID)
	assert.Equal(t, "Beta", tasks[1].Title)

	foreign, err := repo.ListWorkflowBlockerTasks(ctx, "ws-2", []string{"wf-foreign"})
	require.NoError(t, err)
	require.Len(t, foreign, 1)
	assert.Equal(t, "Foreign", foreign[0].Title)

	notVisible, err := repo.ListWorkflowBlockerTasks(ctx, "ws-1", []string{"wf-foreign"})
	require.NoError(t, err)
	assert.Empty(t, notVisible)

	missing, err := repo.ListWorkflowBlockerTasks(ctx, "ws-1", []string{"wf-missing"})
	require.NoError(t, err)
	assert.Empty(t, missing)
}
