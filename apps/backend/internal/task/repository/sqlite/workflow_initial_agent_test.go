package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func initialAgentOf(t *testing.T, repo *Repository, taskID string) models.WorkflowInitialAgent {
	t.Helper()
	task, err := repo.GetTask(t.Context(), taskID)
	require.NoError(t, err)
	agent, _ := models.LoadWorkflowInitialAgent(task.Metadata)
	return agent
}

func createFamilySession(t *testing.T, repo *Repository, taskID, id, family string, adHoc bool) {
	t.Helper()
	metadata := map[string]any{}
	if adHoc {
		metadata[models.SessionMetaKeyAdHoc] = true
	}
	require.NoError(t, repo.CreateTaskSession(t.Context(), &models.TaskSession{
		ID: id, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
		AgentProfileSnapshot: map[string]any{"agent_name": family}, Metadata: metadata,
	}))
}

func TestWorkflowInitialAgentIsTheFirstAgentThatRan(t *testing.T) {
	checkFirstAgentThatRan(t, newRepoForSessionTests)
}

func TestPostgresWorkflowInitialAgentIsTheFirstAgentThatRan(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	checkFirstAgentThatRan(t, func(t *testing.T) *Repository {
		return newPostgresMetadataCASRepo(t, testutil.OpenIsolatedPostgres(t, dsn))
	})
}

func checkFirstAgentThatRan(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	enterRunning := map[string]func(context.Context, *Repository, *models.TaskSession) error{
		"unconditional": func(ctx context.Context, repo *Repository, s *models.TaskSession) error {
			return repo.UpdateTaskSessionState(ctx, s.ID, models.TaskSessionStateRunning, "")
		},
		"current state": func(ctx context.Context, repo *Repository, s *models.TaskSession) error {
			_, _, err := repo.UpdateTaskSessionStateIfCurrent(ctx, s.ID, s.State, models.TaskSessionStateRunning, "")
			return err
		},
		"queue identity": func(ctx context.Context, repo *Repository, s *models.TaskSession) error {
			_, _, err := repo.UpdateTaskSessionStateIfCurrentIdentity(ctx, s.TaskID, s.ID, s.QueueIncarnationID, s.State, models.TaskSessionStateRunning, "")
			return err
		},
		"prompt claim": func(ctx context.Context, repo *Repository, s *models.TaskSession) error {
			_, err := repo.ClaimPromptableTaskSessionIfActive(ctx, s.ID)
			return err
		},
	}
	for name, run := range enterRunning {
		t.Run(name, func(t *testing.T) {
			repo := newRepo(t)
			ctx := t.Context()
			task := &models.Task{ID: "task", Title: "Initial agent", WorkflowStepID: "backlog"}
			require.NoError(t, repo.CreateTask(ctx, task))
			createFamilySession(t, repo, "task", "prepared", "codex", false)
			createFamilySession(t, repo, "task", "tab", "gemini", true)
			createFamilySession(t, repo, "task", "worker", "claude", false)
			require.NoError(t, repo.UpdateTaskSessionState(ctx, "tab", models.TaskSessionStateRunning, ""))
			require.NoError(t, repo.UpdateTaskSessionState(ctx, "prepared", models.TaskSessionStateStarting, ""))
			require.NoError(t, repo.UpdateTaskSessionState(ctx, "prepared", models.TaskSessionStateFailed, "launch failed"))
			require.Empty(t, initialAgentOf(t, repo, "task"))

			stale, err := repo.GetTask(ctx, "task")
			require.NoError(t, err)
			stale.WorkflowStepID = "analyse"
			require.NoError(t, repo.UpdateTask(ctx, stale))
			worker, err := repo.GetTaskSession(ctx, "worker")
			require.NoError(t, err)
			require.NoError(t, run(ctx, repo, worker))
			want := models.WorkflowInitialAgent{AgentName: "claude", WorkflowStepID: "analyse"}
			require.Equal(t, want, initialAgentOf(t, repo, "task"))

			stale.WorkflowStepID = "review"
			require.NoError(t, repo.UpdateTask(ctx, stale))
			require.NoError(t, repo.UpdateTaskSessionState(ctx, "prepared", models.TaskSessionStateRunning, ""))
			require.Equal(t, want, initialAgentOf(t, repo, "task"))
		})
	}
}

func TestWorkflowInitialAgentStaysUnknown(t *testing.T) {
	t.Run("task from before the upgrade", func(t *testing.T) {
		repo := newRepoForSessionTests(t)
		ctx := t.Context()
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "Legacy", WorkflowStepID: "start"}))
		createFamilySession(t, repo, "task", "old", "codex", false)
		_, err := repo.RemoveTaskMetadataKey(ctx, "task", models.MetaKeyWorkflowInitialAgent)
		require.NoError(t, err)
		createFamilySession(t, repo, "task", "later", "claude", false)
		require.NoError(t, repo.UpdateTaskSessionState(ctx, "later", models.TaskSessionStateRunning, ""))
		require.Empty(t, initialAgentOf(t, repo, "task"))
	})
	t.Run("first run without a resolvable family", func(t *testing.T) {
		repo := newRepoForSessionTests(t)
		ctx := t.Context()
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "No family", WorkflowStepID: "start"}))
		createFamilySession(t, repo, "task", "first", "", false)
		createFamilySession(t, repo, "task", "second", "claude", false)
		require.NoError(t, repo.UpdateTaskSessionState(ctx, "first", models.TaskSessionStateRunning, ""))
		require.NoError(t, repo.UpdateTaskSessionState(ctx, "second", models.TaskSessionStateRunning, ""))
		require.Empty(t, initialAgentOf(t, repo, "task").AgentName)
	})
}

func TestWorkflowInitialAgentKeepsDynamicFamilyAfterRouting(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := t.Context()
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "Dynamic", WorkflowStepID: "start"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session", TaskID: "task", State: models.TaskSessionStateStarting,
		AgentProfileID: "dynamic-profile", ExecutionProfileID: "codex-profile", RouteGeneration: 1,
		AgentProfileSnapshot: map[string]any{"agent_name": "codex"},
	}))
	require.NoError(t, repo.UpdateTaskSessionState(ctx, "session", models.TaskSessionStateRunning, ""))
	require.Equal(t, models.WorkflowInitialAgent{AgentName: "dynamic", WorkflowStepID: "start"}, initialAgentOf(t, repo, "task"))
}
