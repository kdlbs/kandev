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

func (d *cloneActionTasks) GetExecutorRunningBySessionID(ctx context.Context, id string) (*models.ExecutorRunning, error) {
	return d.repo.GetExecutorRunningBySessionID(ctx, id)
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
	svc.SetSSHCloneRecovery(func(ctx context.Context, session *models.TaskSession) (*models.TaskSession, string) {
		reads++
		if reads == 1 {
			return nil, models.SSHCloneRecoveryCodeUnavailable
		}
		written, err := tasks.repo.SeedSSHCloneBranch(ctx, session, "feature/observed")
		require.NoError(t, err)
		require.True(t, written)
		current, err := tasks.repo.GetTaskSession(ctx, session.ID)
		require.NoError(t, err)
		return current, ""
	})
	const path = "/api/plugins/kandev-plugin-actions/actions/change_requests.create"
	const body = `{"workspaceId":"ws","taskId":"task","sessionId":"session","repositoryId":"repo","body":{}}`
	wrong := doAuthenticatedActionRequest(router, path, `{"workspaceId":"ws","taskId":"task","sessionId":"other","repositoryId":"repo","body":{}}`)
	require.Equal(t, 404, wrong.Code)
	require.Zero(t, reads)
	failed := doAuthenticatedActionRequest(router, path, body)
	require.Equal(t, 503, failed.Code)
	require.Contains(t, failed.Body.String(), models.SSHCloneRecoveryCodeUnavailable)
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

func TestSSHCloneActionUsesSingleRepositoryLiveBranchFallback(t *testing.T) {
	cases := []struct {
		name      string
		status    string
		suspended bool
		resumable bool
	}{
		{name: "ready", status: models.ExecutorRunningStatusReady},
		{name: "prepared", status: models.ExecutorRunningStatusPrepared},
		{name: "suspended", status: models.ExecutorRunningStatusStopped, suspended: true, resumable: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invoker := &recordingActionInvoker{response: &pluginsdk.PluginActionResponse{Body: []byte(`{}`)}}
			router, svc := newActionTestRouter(t, invoker)
			tasks := newCloneActionTasks(t)
			svc.taskData = tasks
			_, err := svc.Install(t.Context(), actionPackage(t, "kandev-plugin-actions", "change_requests.create", "task", 128))
			require.NoError(t, err)
			require.NoError(t, tasks.repo.UpsertExecutorRunning(t.Context(), &models.ExecutorRunning{
				SessionID: "session", TaskID: "task", AgentExecutionID: "exec", Runtime: "ssh",
				Status: tc.status, WorktreeBranch: "feature/live-branch", Resumable: tc.resumable,
			}))
			svc.SetSSHCloneRecovery(func(context.Context, *models.TaskSession) (*models.TaskSession, string) {
				return nil, models.SSHCloneRecoveryCodeUnavailable
			})
			if tc.suspended {
				running, err := tasks.repo.GetExecutorRunningBySessionID(t.Context(), "session")
				require.NoError(t, err)
				require.NoError(t, tasks.repo.CompareAndSetExecutorRunningIdleSuspension(
					t.Context(), "session", "exec", running.UpdatedAt,
					models.ExecutorIdleSuspensionNone, models.ExecutorIdleSuspensionInProgress,
				))
				running, err = tasks.repo.GetExecutorRunningBySessionID(t.Context(), "session")
				require.NoError(t, err)
				require.NoError(t, tasks.repo.CompareAndSetExecutorRunningIdleSuspension(
					t.Context(), "session", "exec", running.UpdatedAt,
					models.ExecutorIdleSuspensionInProgress, models.ExecutorIdleSuspensionSuspended,
				))
			}
			const path = "/api/plugins/kandev-plugin-actions/actions/change_requests.create"
			const body = `{"workspaceId":"ws","taskId":"task","sessionId":"session","repositoryId":"repo","body":{}}`
			res := doAuthenticatedActionRequest(router, path, body)
			require.Equal(t, 200, res.Code, "body=%s", res.Body.String())
			require.Equal(t, 1, invoker.calls)
			require.Equal(t, "feature/live-branch", invoker.request.Context.HeadBranch)
		})
	}
}

func TestSSHCloneActionDoesNotUseLiveBranchForMultiRepositoryTask(t *testing.T) {
	invoker := &recordingActionInvoker{response: &pluginsdk.PluginActionResponse{Body: []byte(`{}`)}}
	router, svc := newActionTestRouter(t, invoker)
	tasks := newCloneActionTasks(t)
	tasks.tasksByID["task"].Repositories = append(tasks.tasksByID["task"].Repositories, &models.TaskRepository{RepositoryID: "other-repo"})
	svc.taskData = tasks
	_, err := svc.Install(t.Context(), actionPackage(t, "kandev-plugin-actions", "change_requests.create", "task", 128))
	require.NoError(t, err)
	require.NoError(t, tasks.repo.UpsertExecutorRunning(t.Context(), &models.ExecutorRunning{
		SessionID: "session", TaskID: "task", AgentExecutionID: "exec", Runtime: "ssh",
		Status: models.ExecutorRunningStatusReady, WorktreeBranch: "feature/live-branch",
	}))
	const path = "/api/plugins/kandev-plugin-actions/actions/change_requests.create"
	const body = `{"workspaceId":"ws","taskId":"task","sessionId":"session","repositoryId":"repo","body":{}}`
	res := doAuthenticatedActionRequest(router, path, body)
	require.Equal(t, 404, res.Code)
	require.Zero(t, invoker.calls)
}

func TestSSHCloneActionReturnsActionableRecoveryCode(t *testing.T) {
	cases := []struct {
		name       string
		code       string
		statusCode int
		message    string
	}{
		{name: "detached", code: models.SSHCloneRecoveryCodeDetached, statusCode: 409, message: "Check out a branch and retry"},
		{name: "unavailable", code: models.SSHCloneRecoveryCodeUnavailable, statusCode: 503, message: "Reconnect the SSH executor and retry"},
		{name: "unready", code: models.SSHCloneRecoveryCodeUnready, statusCode: 409, message: "Wait for setup to finish and retry"},
		{name: "changed", code: models.SSHCloneRecoveryCodeChanged, statusCode: 409, message: "changed while its branch was being verified"},
		{name: "unverified", code: models.SSHCloneRecoveryCodeUnverified, statusCode: 409, message: "Check out a named branch and retry"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invoker := &recordingActionInvoker{response: &pluginsdk.PluginActionResponse{Body: []byte(`{}`)}}
			router, svc := newActionTestRouter(t, invoker)
			tasks := newCloneActionTasks(t)
			svc.taskData = tasks
			_, err := svc.Install(t.Context(), actionPackage(t, "kandev-plugin-actions", "change_requests.create", "task", 128))
			require.NoError(t, err)
			svc.SetSSHCloneRecovery(func(context.Context, *models.TaskSession) (*models.TaskSession, string) {
				return nil, tc.code
			})
			const path = "/api/plugins/kandev-plugin-actions/actions/change_requests.create"
			const body = `{"workspaceId":"ws","taskId":"task","sessionId":"session","repositoryId":"repo","body":{}}`
			res := doAuthenticatedActionRequest(router, path, body)
			require.Equal(t, tc.statusCode, res.Code)
			require.Contains(t, res.Body.String(), `"code":"`+tc.code+`"`)
			require.Contains(t, res.Body.String(), tc.message)
			require.Zero(t, invoker.calls)
		})
	}
}

func TestSSHCloneActionDoesNotUseStoredBranchAfterContradictoryGitObservation(t *testing.T) {
	codes := []string{
		models.SSHCloneRecoveryCodeDetached,
		models.SSHCloneRecoveryCodeUnready,
		models.SSHCloneRecoveryCodeChanged,
		models.SSHCloneRecoveryCodeUnverified,
	}
	for _, code := range codes {
		t.Run(code, func(t *testing.T) {
			invoker := &recordingActionInvoker{response: &pluginsdk.PluginActionResponse{Body: []byte(`{}`)}}
			router, svc := newActionTestRouter(t, invoker)
			tasks := newCloneActionTasks(t)
			svc.taskData = tasks
			_, err := svc.Install(t.Context(), actionPackage(t, "kandev-plugin-actions", "change_requests.create", "task", 128))
			require.NoError(t, err)
			require.NoError(t, tasks.repo.UpsertExecutorRunning(t.Context(), &models.ExecutorRunning{
				SessionID: "session", TaskID: "task", AgentExecutionID: "exec", Runtime: "ssh",
				Status: models.ExecutorRunningStatusReady, WorktreeBranch: "feature/stale",
			}))
			svc.SetSSHCloneRecovery(func(context.Context, *models.TaskSession) (*models.TaskSession, string) {
				return nil, code
			})
			const path = "/api/plugins/kandev-plugin-actions/actions/change_requests.create"
			const body = `{"workspaceId":"ws","taskId":"task","sessionId":"session","repositoryId":"repo","body":{}}`
			res := doAuthenticatedActionRequest(router, path, body)
			require.NotEqual(t, 200, res.Code)
			require.Contains(t, res.Body.String(), `"code":"`+code+`"`)
			require.Zero(t, invoker.calls)
		})
	}
}
