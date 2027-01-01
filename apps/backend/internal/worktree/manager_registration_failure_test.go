package worktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type interruptedRegistrationStore struct {
	*mockStore
	write   func(context.Context, *Worktree) error
	readErr error
}

func (s *interruptedRegistrationStore) CreateWorktree(ctx context.Context, wt *Worktree) error {
	if s.write != nil {
		return s.write(ctx, wt)
	}
	return s.mockStore.CreateWorktree(ctx, wt)
}

func (s *interruptedRegistrationStore) GetWorktreesByTaskID(ctx context.Context, taskID string) ([]*Worktree, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return s.mockStore.GetWorktreesByTaskID(ctx, taskID)
}

func newRegistrationFailureFixture(t *testing.T) (*Manager, *interruptedRegistrationStore, CreateRequest) {
	t.Helper()
	store := &interruptedRegistrationStore{mockStore: newMockStore()}
	manager, err := NewManager(newTestConfig(t), store, newTestLogger())
	require.NoError(t, err)
	req := CreateRequest{TaskID: "task", TaskDirName: "task", SessionID: "session", TaskEnvironmentID: "environment",
		RepositoryID: "repo", RepoName: "repo", RepositoryPath: initGitRepoForNewBranchTest(t), BaseBranch: "main"}
	return manager, store, req
}

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.14
func TestCreate_RegistrationCancellationCanRetry(t *testing.T) {
	manager, store, req := newRegistrationFailureFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var created *Worktree
	store.write = func(ctx context.Context, wt *Worktree) error {
		created = wt
		cancel()
		return ctx.Err()
	}
	_, err := manager.Create(ctx, req)
	require.ErrorIs(t, err, context.Canceled)
	require.NotNil(t, created)
	require.NoDirExists(t, created.Path)
	require.NotContains(t, runGitWithFileProtocol(t, req.RepositoryPath, "worktree", "list", "--porcelain"), filepath.ToSlash(created.Path))
	require.NoError(t, managerBranchExists(manager, req.RepositoryPath, created.Branch))
	store.write = nil
	reopened, err := NewManager(manager.config, store, newTestLogger())
	require.NoError(t, err)
	retry, err := reopened.Create(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, created.Path, retry.Path)
	require.Len(t, store.worktrees, 1)
}

func managerBranchExists(manager *Manager, repo, branch string) error {
	ok, err := manager.branchExists(context.Background(), repo, "refs/heads/"+branch)
	if err == nil && !ok {
		return errors.New("original branch was removed")
	}
	return err
}

func TestCreate_RegistrationReadbackPreservesUncertainCheckout(t *testing.T) {
	for _, outcome := range []string{"committed", "unknown", "dirty", "replaced"} {
		t.Run(outcome, func(t *testing.T) {
			testUncertainRegistration(t, outcome)
		})
	}
}

func testUncertainRegistration(t *testing.T, outcome string) {
	t.Helper()
	manager, store, req := newRegistrationFailureFixture(t)
	ctx := context.Background()
	writeErr := errors.New("store write interrupted")
	var created *Worktree
	store.write = func(ctx context.Context, wt *Worktree) error {
		created = wt
		switch outcome {
		case "committed":
			require.NoError(t, store.mockStore.CreateWorktree(ctx, wt))
		case "unknown":
			store.readErr = errors.New("store unavailable")
		case "replaced":
			require.NoError(t, os.Rename(wt.Path, wt.Path+"-original"))
			require.NoError(t, os.Mkdir(wt.Path, 0o700))
		case "dirty":
			require.NoError(t, os.WriteFile(filepath.Join(wt.Path, "keep"), []byte("keep"), 0o600))
		}
		return writeErr
	}
	_, err := manager.Create(ctx, req)
	require.ErrorIs(t, err, writeErr)
	require.NotNil(t, created)
	require.DirExists(t, created.Path)
	if outcome == "dirty" {
		require.FileExists(t, filepath.Join(created.Path, "keep"))
	}
	if outcome == "committed" {
		store.write = nil
		retry, err := manager.Create(ctx, req)
		require.NoError(t, err)
		require.Equal(t, created.ID, retry.ID)
	}
}
