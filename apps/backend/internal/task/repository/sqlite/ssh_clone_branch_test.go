package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-EXECUTORS-REPOSITORY-BRANCH-003.3
func TestSSHCloneBranchGuard(t *testing.T) {
	for name, change := range map[string]string{
		"initial":      "",
		"switched":     "UPDATE task_environment_repos SET worktree_branch='newer'",
		"revision":     "UPDATE task_environment_repos SET updated_at=created_at + 1",
		"physical":     "UPDATE task_environment_repos SET worktree_id='wt'",
		"local":        "UPDATE task_environments SET executor_type='local'",
		"failed":       "UPDATE task_environment_repos SET status='failed'",
		"deleted":      "UPDATE task_environment_repos SET deleted_at=created_at",
		"replaced":     "UPDATE executors_running SET agent_execution_id='other'",
		"rebound":      "UPDATE task_sessions SET task_environment_id=NULL",
		"wrong task":   "UPDATE executors_running SET task_id='wrong'",
		"two branches": "INSERT INTO task_environment_repos (id,task_environment_id,repository_id,branch_slug,created_at,updated_at) SELECT 'second',task_environment_id,repository_id,'other',created_at,updated_at FROM task_environment_repos",
		"two repos":    "INSERT INTO task_environment_repos (id,task_environment_id,repository_id,branch_slug,created_at,updated_at) SELECT 'second',task_environment_id,'other','main',created_at,updated_at FROM task_environment_repos",
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			repo := newRepoForEntityTests(t)
			seedRepoBackedTask(t, repo, "ws", "task")
			seedForMsgTest(t, repo, "task", "session", "turn")
			require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
				ID:           "env",
				TaskID:       "task",
				ExecutorType: "ssh",
				Status:       models.TaskEnvironmentStatusReady,
				Repos: []*models.TaskEnvironmentRepo{{ID: "slot",
					RepositoryID: "task-repo",
					BranchSlug:   "main"}},
			}))
			_, err := repo.db.Exec("UPDATE task_sessions SET task_environment_id='env' WHERE id='session'")
			require.NoError(t, err)
			require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				SessionID:        "session",
				TaskID:           "task",
				AgentExecutionID: "exec",
				Runtime:          agentruntime.RuntimeSSH,
				Status:           "ready",
			}))
			session, err := repo.GetTaskSession(ctx, "session")
			require.NoError(t, err)
			require.Len(t, session.Worktrees, 1)
			if change != "" {
				_, err = repo.db.Exec(change)
				require.NoError(t, err)
			}
			written, err := repo.SeedSSHCloneBranch(ctx, session, "feature/observed")
			require.NoError(t, err)
			require.Equal(t, change == "", written)
			again, err := repo.SeedSSHCloneBranch(ctx, session, "feature/replay")
			require.NoError(t, err)
			require.False(t, again)
			var branch, slug, path string
			require.NoError(t, repo.db.QueryRow("SELECT worktree_branch,branch_slug,worktree_path FROM task_environment_repos WHERE id='slot'").Scan(&branch, &slug, &path))
			require.Equal(t, map[string]string{"initial": "feature/observed", "switched": "newer"}[name], branch)
			require.Equal(t, "main", slug)
			require.Empty(t, path)
		})
	}
}
