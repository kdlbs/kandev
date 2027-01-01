package executor

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestResumeSessionUsesRecordedNativeWorkspace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "task-1")
	first := filepath.Join(root, "first")
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	env := seedSelectedWorktreeResumeEnvironment(repo, models.ExecutorIDWorktree, string(models.ExecutorTypeWorktree))
	env.TaskDirName = filepath.Base(root)
	env.WorkspacePath, env.WorkspaceLayout = first, "repository"
	env.Repos[0].WorktreePath = first
	session := repo.sessions["sess-1"]
	session.ExecutorID = models.ExecutorIDWorktree
	session.TaskEnvironmentID = env.ID
	session.WorkspacePath = first
	session.AgentWorkspacePath = root
	agentManager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			path := first
			if req.NativeWorkspacePath != "" {
				require.Equal(t, "task_root", req.NativeWorkspaceLayout)
				path = req.NativeWorkspacePath
			}
			return &LaunchAgentResponse{
				AgentExecutionID: "exec-resume", WorkspacePath: path, WorktreePath: first,
				Status: v1.AgentStatusStarting,
			}, nil
		},
	}
	e := newTestExecutor(t, agentManager, repo)
	_, err := e.ResumeSession(t.Context(), cloneMockTaskSession(session), true)
	require.NoError(t, err)
	persisted, err := repo.GetTaskEnvironmentByTaskID(t.Context(), session.TaskID)
	require.NoError(t, err)
	require.Equal(t, root, persisted.WorkspacePath)
	require.Equal(t, "repository", persisted.WorkspaceLayout)
}

func TestResumeSiblingsKeepNativeWorkspaces(t *testing.T) {
	root := filepath.Join(t.TempDir(), "task-1")
	first := filepath.Join(root, "first")
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	env := seedSelectedWorktreeResumeEnvironment(repo, models.ExecutorIDWorktree, string(models.ExecutorTypeWorktree))
	env.TaskDirName = filepath.Base(root)
	env.WorkspacePath, env.WorkspaceLayout = first, "repository"
	env.Repos[0].WorktreePath = first
	agentManager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			path := first
			if req.NativeWorkspacePath != "" {
				require.Equal(t, req.NativeWorkspacePath, req.OriginalWorkspacePath)
				path = req.NativeWorkspacePath
			}
			return &LaunchAgentResponse{AgentExecutionID: "resume-" + req.SessionID,
				WorkspacePath: path, WorktreePath: first, Status: v1.AgentStatusStarting}, nil
		},
	}
	e := newTestExecutor(t, agentManager, repo)
	for range 2 {
		for _, tc := range []struct{ id, recorded, want string }{
			{"root-session", root, root}, {"first-session", first, first}, {"unrecorded-session", "", first},
		} {
			session := cloneMockTaskSession(repo.sessions["sess-1"])
			session.ID, session.ExecutorID, session.TaskEnvironmentID = tc.id, models.ExecutorIDWorktree, env.ID
			session.AgentWorkspacePath = tc.recorded
			session.Metadata = map[string]interface{}{"acp": map[string]string{"session_id": "native-" + tc.id}}
			repo.sessions[session.ID] = session
			_, err := e.ResumeSessionWithOptions(t.Context(), cloneMockTaskSession(session), true, ResumeOptions{StartAgentSynchronously: true})
			require.NoError(t, err)
			persisted, err := repo.GetTaskEnvironmentByTaskID(t.Context(), session.TaskID)
			require.NoError(t, err)
			require.Equal(t, tc.want, persisted.WorkspacePath)
			require.Equal(t, "repository", persisted.WorkspaceLayout)
		}
	}
}

func TestResumeBranchReplacementNativeWorkspace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "task-1")
	first := filepath.Join(root, "first")
	for _, tc := range []struct{ recorded, want string }{{first, ""}, {root, root}} {
		t.Run(filepath.Base(tc.recorded), func(t *testing.T) {
			_, task, env, _ := nativeWorkspaceResumeFixture(t, root)
			env.Repos = env.Repos[:1]
			session := &models.TaskSession{TaskEnvironmentID: env.ID, AgentWorkspacePath: tc.recorded}
			req := &LaunchAgentRequest{StartAgent: true, ExecutorType: "worktree", ACPSessionID: "native", AllowBranchReplacement: true}
			applyRecordedNativeWorkspace(req, task, session, env)
			require.Equal(t, tc.want, req.NativeWorkspacePath)
		})
	}
}

func TestResumeSessionBypassesNativeWorkspace(t *testing.T) {
	for _, tc := range []struct {
		name, executor                           string
		options                                  ResumeOptions
		project, adopted, workspaceOnly, noToken bool
	}{
		{name: "fresh start", options: ResumeOptions{RecoveryAction: RecoveryActionFreshStart}},
		{name: "context continuation", options: ResumeOptions{ForceContextContinuation: true}},
		{name: "project", project: true},
		{name: "local", executor: "local"},
		{name: "container", executor: "local_docker"},
		{name: "adopted checkout", adopted: true},
		{name: "workspace only", workspaceOnly: true},
		{name: "implicit fresh start", noToken: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "task-1")
			e, task, env, repo := nativeWorkspaceResumeFixture(t, root)
			if tc.project {
				task.AgentProjectID = "project"
				e.agentProjectContextPathResolver = func(context.Context, string) (string, error) { return root, nil }
			}
			if tc.executor != "" {
				env.ExecutorType = tc.executor
			}
			if tc.adopted {
				env.Repos[0].WorktreeOrigin = models.WorktreeOriginAdopted
			}
			const executorID = "test-executor"
			repo.executors[executorID] = &models.Executor{ID: executorID, Type: models.ExecutorType(env.ExecutorType)}
			session := &models.TaskSession{
				ID: "session", TaskID: task.ID, TaskEnvironmentID: env.ID, AgentWorkspacePath: root,
				ExecutorID: executorID, AgentProfileID: "profile", State: models.TaskSessionStateWaitingForInput,
			}
			if !tc.noToken {
				session.DownstreamACPSessionID = "native"
			}
			req, _, _, _, _, err := e.buildResumeRequestAtCredentialBoundaryWithOptions(t.Context(), task, session, !tc.workspaceOnly, nil, tc.options)
			require.NoError(t, err)
			require.Empty(t, req.NativeWorkspacePath)
			require.Equal(t, "repository", req.WorkspaceLayout)
		})
	}
}

func nativeWorkspaceResumeFixture(t *testing.T, root string) (*Executor, *v1.Task, *models.TaskEnvironment, *mockRepository) {
	t.Helper()
	repo := newMockRepository()
	task := &v1.Task{ID: "task-1"}
	env := &models.TaskEnvironment{
		ID: "env", TaskID: task.ID, ExecutorType: "worktree", TaskDirName: task.ID, WorkspaceLayout: "repository",
		Repos: []*models.TaskEnvironmentRepo{
			{Position: 0, WorktreePath: filepath.Join(root, "first")},
			{Position: 1, WorktreePath: filepath.Join(root, "second")},
		},
	}
	repo.taskEnvironments[env.ID] = env
	return newTestExecutor(t, &mockAgentManager{}, repo), task, env, repo
}
