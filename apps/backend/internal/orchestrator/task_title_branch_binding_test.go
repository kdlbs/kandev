package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type titleBranchSnapshotCASStub struct {
	sessionExecutorStore
	called         bool
	expectedBranch string
	updatedAt      time.Time
	newBranch      string
}

func (s *titleBranchSnapshotCASStub) CompareAndSwapTaskEnvironmentRepoBranch(
	_ context.Context,
	id string,
	expectedBranch string,
	updatedAt time.Time,
	branch string,
) (bool, error) {
	s.called = true
	s.expectedBranch = expectedBranch
	s.updatedAt = updatedAt
	s.newBranch = branch
	return id != "" && expectedBranch != "" && !updatedAt.IsZero() && branch != "", nil
}

// TestRenameTitleBranchBindingPassesVerifiedOldBranch verifies the title
// handoff carries the recorded generated branch, repository subpath, and
// explicit primary identity into the lifecycle seam.
func TestRenameTitleBranchBindingPassesVerifiedOldBranch(t *testing.T) {
	runtime := &titleBranchRuntimeStub{}
	snapshotStore := &titleBranchSnapshotCASStub{}
	updatedAt := time.Unix(1, 0).UTC()
	service := &Service{titleBranchRuntime: runtime, repo: snapshotStore}
	result := TitleBranchRenameResult{}
	service.renameTitleBranchBinding(
		context.Background(),
		&models.Task{ID: "task-binding", Title: "Final title"},
		"Final title",
		models.ExecutorTypeWorktree,
		&models.TaskEnvironment{
			WorkspacePath: "/workspace",
			Repos:         []*models.TaskEnvironmentRepo{{RepositoryID: "repo-backend", WorktreeBranch: "feature/provisional"}},
		},
		true,
		titleBranchBinding{
			sessionID:      "session-binding",
			taskRepository: &models.TaskRepository{RepositoryID: "repo-backend", Position: 0},
			repository:     &models.Repository{ID: "repo-backend", Name: "backend", WorktreeBranchTemplate: "feature/{title}"},
			worktree:       &models.TaskEnvironmentRepo{RepositoryID: "repo-backend", WorktreeBranch: "feature/provisional", WorktreePath: "/workspace/backend"},
			environmentRepo: &models.TaskEnvironmentRepo{
				ID: "env-repo-backend", RepositoryID: "repo-backend", WorktreeBranch: "feature/provisional", UpdatedAt: updatedAt,
			},
		},
		&result,
	)

	require.Equal(t, TitleBranchStatusRenamed, aggregateTitleBranchRenameStatus(result.Renamed, result.Preserved, result.Failed))
	require.Equal(t, []titleBranchRuntimeCall{{
		sessionID: "session-binding", expectedBranch: "feature/provisional",
		newName: "feature/final-title", repo: "backend",
	}}, runtime.calls)
	require.Equal(t, []bool{true}, runtime.primaryCalls)
	require.Equal(t, "feature/final-title", result.Renamed[0].To)
	require.True(t, snapshotStore.called)
	require.Equal(t, "feature/provisional", snapshotStore.expectedBranch)
	require.Equal(t, updatedAt, snapshotStore.updatedAt)
	require.Equal(t, "feature/final-title", snapshotStore.newBranch)
}
