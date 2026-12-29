package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestGetWorkspaceInfoUsesRecordedNativeWorkspace(t *testing.T) {
	ctx := t.Context()
	f := newRetainedLocalProjectionFixture(t, string(models.ExecutorTypeWorktree))
	root := filepath.Join(t.TempDir(), "managed")
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	f.environment.TaskDirName = "managed"
	f.environment.WorkspacePath = first
	f.environment.WorkspaceLayout = "repository"
	f.environment.Repos[0].Status = models.TaskEnvironmentRepoStatusActive
	f.environment.Repos[0].WorktreePath = first
	f.environment.Repos[0].WorktreeID = "wt-first"
	require.NoError(t, f.repo.CreateRepository(ctx, &models.Repository{
		ID: "second", WorkspaceID: f.child.WorkspaceID, Name: "second", LocalPath: t.TempDir(),
	}))
	require.NoError(t, f.repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "link-second", TaskID: f.child.ID, RepositoryID: "second", BaseBranch: "main", Position: 1,
	}))

	f.environment.Repos = append(f.environment.Repos, &models.TaskEnvironmentRepo{
		ID: "inventory-second", RepositoryID: "second", Position: 1, Status: models.TaskEnvironmentRepoStatusActive,
		WorktreeID: "wt-second", WorktreePath: second,
	})
	f.persist(t)

	now := time.Now().UTC()
	committed, err := f.repo.CommitHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: f.session.ID, IncarnationID: f.session.QueueIncarnationID, Generation: 1,
		NativeSessionID: "native", CreationReason: "initial", CurrentWorkspace: root, CreatedAt: now, CommittedAt: now,
	}, 0)
	require.NoError(t, err)
	require.True(t, committed)

	info, err := f.service.GetWorkspaceInfoForSession(ctx, f.child.ID, f.session.ID)
	require.NoError(t, err)
	require.True(t, info.NativeWorkspaceSelected)
	require.Equal(t, root, info.WorkspacePath)
	require.Equal(t, "task_root", info.WorkspaceLayout)
	require.Len(t, info.WorkspaceRepositories, 2)
}
