package plugins

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

type cloneActionTasks struct {
	*fakeTaskDataSource
	repo *sqlite.Repository
}

func (d *cloneActionTasks) ListTaskSessions(ctx context.Context, id string) ([]*models.TaskSession, error) {
	return d.repo.ListTaskSessions(ctx, id)
}

func newCloneActionTasks(t *testing.T) *cloneActionTasks {
	t.Helper()
	ctx := t.Context()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "action.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	repo, err := sqlite.NewWithDB(database, database, nil)
	require.NoError(t, err)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "Workspace"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", WorkspaceID: "ws", Title: "Task"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{ID: "repo", WorkspaceID: "ws", Name: "repo"}))
	require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: "task", RepositoryID: "repo", BaseBranch: "main"}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID:           "env",
		TaskID:       "task",
		ExecutorType: "ssh",
		Status:       models.TaskEnvironmentStatusReady,
		Repos: []*models.TaskEnvironmentRepo{{ID: "slot",
			RepositoryID: "repo",
			BranchSlug:   "main"}},
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "session",
		TaskID:            "task",
		TaskEnvironmentID: "env",
		State:             models.TaskSessionStateRunning,
	}))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		SessionID:        "session",
		TaskID:           "task",
		AgentExecutionID: "exec",
		Runtime:          "ssh",
		Status:           "ready",
		WorktreeBranch:   "intent",
	}))
	return &cloneActionTasks{repo: repo, fakeTaskDataSource: &fakeTaskDataSource{
		tasksByID: map[string]*models.Task{"task": {ID: "task", WorkspaceID: "ws", Repositories: []*models.TaskRepository{{RepositoryID: "repo"}}}},
	}}
}

// @covers AC-EXECUTORS-REPOSITORY-BRANCH-003.1 AC-EXECUTORS-REPOSITORY-BRANCH-003.3
func TestSSHCloneAction(t *testing.T) {
	invoker := &recordingActionInvoker{response: &pluginsdk.PluginActionResponse{Body: []byte(`{}`)}}
	router, svc := newActionTestRouter(t, invoker)
	tasks := newCloneActionTasks(t)
	svc.taskData = tasks
	_, err := svc.Install(t.Context(), actionPackage(t, "kandev-plugin-actions", "change_requests.create", "task", 128))
	require.NoError(t, err)
	reads := 0
	svc.SetSSHCloneRecovery(func(ctx context.Context, session *models.TaskSession) *models.TaskSession {
		reads++
		if reads == 1 {
			return nil
		}
		written, err := tasks.repo.SeedSSHCloneBranch(ctx, session, "feature/observed")
		require.NoError(t, err)
		require.True(t, written)
		current, err := tasks.repo.GetTaskSession(ctx, session.ID)
		require.NoError(t, err)
		return current
	})
	const path = "/api/plugins/kandev-plugin-actions/actions/change_requests.create"
	const body = `{"workspaceId":"ws","taskId":"task","sessionId":"session","repositoryId":"repo","body":{}}`
	wrong := doAuthenticatedActionRequest(router, path, `{"workspaceId":"ws","taskId":"task","sessionId":"other","repositoryId":"repo","body":{}}`)
	require.Equal(t, 404, wrong.Code)
	require.Zero(t, reads)
	require.Equal(t, 404, doAuthenticatedActionRequest(router, path, body).Code)
	require.Zero(t, invoker.calls)
	res := doAuthenticatedActionRequest(router, path, body)
	require.Equal(t, 200, res.Code, "body=%s calls=%d", res.Body.String(), invoker.calls)
	require.Equal(t, 1, invoker.calls)
	require.Equal(t, "feature/observed", invoker.request.Context.HeadBranch)
	require.NoError(t, tasks.repo.DeleteExecutorRunningBySessionID(t.Context(), "session"))
	invoker.response = &pluginsdk.PluginActionResponse{Status: 429, Body: []byte(`{"error":"rate_limited"}`)}
	res = doAuthenticatedActionRequest(router, path, body)
	require.Equal(t, 429, res.Code)
	require.Contains(t, res.Body.String(), "rate_limited")
	require.Equal(t, 2, invoker.calls)
	require.Equal(t, 2, reads)
	require.Equal(t, "feature/observed", invoker.request.Context.HeadBranch)
}
