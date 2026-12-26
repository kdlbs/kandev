package sqlite

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestListTasksByWorkspaceScopedMultiValue(t *testing.T) {
	repo := newLiteralSearchSQLite(t)
	seedWorkspace(t, repo, "ws")
	for _, id := range []string{"f1", "f2", "f3"} {
		require.NoError(t, repo.CreateWorkflow(t.Context(), &models.Workflow{ID: id, WorkspaceID: "ws", Name: id}))
	}
	for _, id := range []string{"r1", "r2", "r3"} {
		require.NoError(t, repo.CreateRepository(t.Context(), &models.Repository{ID: id, WorkspaceID: "ws", Name: "repo " + id, LocalPath: "/" + id}))
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seed := []struct {
		id, flow string
		repos    []string
	}{
		{"a", "f1", []string{"r1"}}, {"b", "f2", []string{"r2", "r3"}}, {"c", "f3", []string{"r1", "r2"}}, {"d", "f1", nil},
	}
	for i, s := range seed {
		createLiteralSearchTask(t, repo, &models.Task{ID: s.id, WorkspaceID: "ws", WorkflowID: s.flow, WorkflowStepID: "s", Title: "task " + s.id}, base.Add(time.Duration(i)*time.Minute))
		for _, r := range s.repos {
			linkLiteralSearchRepository(t, repo, s.id, r)
		}
	}
	list := func(p models.TaskListParams) ([]string, int) {
		t.Helper()
		p.WorkspaceID, p.Page, p.PageSize = "ws", 1, 50
		rows, total, err := repo.ListTasksByWorkspaceScoped(t.Context(), p)
		require.NoError(t, err)
		return literalSearchIDs(rows), total
	}
	ids, total := list(models.TaskListParams{WorkflowIDs: []string{"f1", "f2"}})
	require.ElementsMatch(t, []string{"a", "b", "d"}, ids)
	require.Equal(t, 3, total)
	ids, total = list(models.TaskListParams{RepositoryIDs: []string{"r1", "r2"}})
	require.ElementsMatch(t, []string{"a", "b", "c"}, ids, "any-link repository match, each task once")
	require.Equal(t, 3, total)
	ids, _ = list(models.TaskListParams{WorkflowIDs: []string{"f1", "f3"}, RepositoryIDs: []string{"r1"}})
	require.ElementsMatch(t, []string{"a", "c"}, ids, "AND across dimensions")
	ids, total = list(models.TaskListParams{RepositoryIDs: []string{"r2", "r3"}, Query: "task"})
	require.ElementsMatch(t, []string{"b", "c"}, ids, "search keeps one row per task")
	require.Equal(t, 2, total)
	ids, total = list(models.TaskListParams{})
	require.Len(t, ids, 4)
	require.Equal(t, 4, total)
	ids, _ = list(models.TaskListParams{RepositoryIDs: []string{"r1"}, Query: "repo r1"})
	require.ElementsMatch(t, []string{"a", "c"}, ids, "a selected repository's name matches")
	ids, _ = list(models.TaskListParams{RepositoryIDs: []string{"r1"}, Query: "repo r2"})
	require.Empty(t, ids, "a linked but unselected repository's name does not match")
}
