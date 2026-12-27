package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/worktree"
)

// freshWorktreeStore holds no earlier worktrees, so a manager Create on it
// materializes a new checkout and task folder through the real code path.
type freshWorktreeStore struct {
	worktree.Store
}

func (*freshWorktreeStore) CreateWorktree(context.Context, *worktree.Worktree) error {
	return nil
}

func (*freshWorktreeStore) GetWorktreeBySessionID(context.Context, string) (*worktree.Worktree, error) {
	return nil, nil
}

func (*freshWorktreeStore) GetWorktreesByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return nil, nil
}

// createManagerTaskWorktree provisions the fixture's checkout through the
// worktree manager, which writes the task-folder ownership marker itself.
func createManagerTaskWorktree(t *testing.T, f *storageTransferFixture, tasksBase string) *worktree.Worktree {
	t.Helper()
	mgr, err := worktree.NewManager(worktree.Config{Enabled: true, TasksBasePath: tasksBase, BranchPrefix: "kandev/"},
		&freshWorktreeStore{}, logger.Default())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	wt, err := mgr.Create(context.Background(), worktree.CreateRequest{
		TaskID:         f.task.ID,
		SessionID:      "session-storage",
		TaskTitle:      "Transfer task",
		WorkspaceID:    "transfer-ws-source",
		RepositoryID:   "source-local",
		RepositoryPath: f.gitDir,
		BaseBranch:     "main",
		TaskDirName:    filepath.Base(f.taskRoot),
		RepoName:       filepath.Base(f.checkout),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return wt
}
