package sqlite

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-REPO-ORDER-001.1 AC-TASKS-REPO-ORDER-001.2
func TestRepositoryUsageSavedTasks(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { checkRepositoryUsage(t, newRepoForEntityTests(t)) })
	t.Run("postgres", func(t *testing.T) {
		db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		checkRepositoryUsage(t, newPostgresMetadataCASRepo(t, db))
	})
}

func checkRepositoryUsage(t *testing.T, r *Repository) {
	t.Helper()
	ctx := t.Context()
	const ws = "usage"
	require.NoError(t, r.CreateWorkspace(ctx, &models.Workspace{ID: ws, Name: ws}))
	for _, id := range []string{"a", "alias", "b"} {
		path := "/app"
		if id == "b" {
			path = "/other"
		}
		require.NoError(t, r.CreateRepository(ctx, &models.Repository{ID: id, WorkspaceID: ws, LocalPath: path, Name: id}))
	}
	for _, id := range []string{"one", "two", "chat"} {
		require.NoError(t, r.CreateTask(ctx, &models.Task{ID: id, Title: id, WorkspaceID: ws, WorkflowID: "flow-" + id, IsEphemeral: id == "chat"}))
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	add := func(id, task, repo string, day int) {
		t.Helper()
		require.NoError(t, r.CreateTaskRepository(ctx, &models.TaskRepository{ID: id, TaskID: task, RepositoryID: repo, BaseBranch: id}))
		_, err := r.db.ExecContext(ctx, r.db.Rebind("UPDATE task_repositories SET created_at=? WHERE id=?"), base.AddDate(0, 0, day), id)
		require.NoError(t, err)
	}
	check := func(expected ...models.RepositoryUsage) {
		t.Helper()
		actual, err := r.ListRepositoryUsage(ctx, ws, "")
		require.NoError(t, err)
		require.ElementsMatch(t, expected, actual)
	}
	add("main", "one", "alias", 1)
	add("feature", "one", "a", 5)
	add("other", "one", "a", 6)
	add("hidden", "chat", "a", 7)
	_, err := r.db.ExecContext(ctx, "UPDATE tasks SET archived_at=CURRENT_TIMESTAMP WHERE id='one'")
	require.NoError(t, err)
	a := models.RepositoryUsage{RepositoryID: "a", TaskCount: 1, LastUsedAt: base.AddDate(0, 0, 1)}
	check(a)
	add("later", "two", "a", 2)
	add("more", "two", "b", 3)
	b := models.RepositoryUsage{RepositoryID: "b", TaskCount: 1, LastUsedAt: base.AddDate(0, 0, 3)}
	both := models.RepositoryUsage{RepositoryID: "a", TaskCount: 2, LastUsedAt: base.AddDate(0, 0, 2)}
	check(both, b)
	tx, err := r.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, "DELETE FROM task_repositories WHERE id='later'")
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	_, err = r.db.ExecContext(ctx, "UPDATE tasks SET title='edited', updated_at=CURRENT_TIMESTAMP WHERE id='two'")
	require.NoError(t, err)
	check(both, b)
	require.NoError(t, r.DeleteTaskRepository(ctx, "later"))
	check(a, b)
	require.NoError(t, r.DeleteTask(ctx, "two"))
	check(a)
}
