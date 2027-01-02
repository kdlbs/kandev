package worktree

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

type recoveredBranchHistoryStore struct {
	*mockStore
	history    []*Worktree
	historyErr error
}

func (s *recoveredBranchHistoryStore) ListBranchHistoryByTaskID(
	_ context.Context,
	taskID string,
) ([]*Worktree, error) {
	if s.historyErr != nil {
		return nil, s.historyErr
	}
	var rows []*Worktree
	for _, wt := range s.history {
		if wt != nil && wt.TaskID == taskID {
			rows = append(rows, wt)
		}
	}
	return rows, nil
}

func TestCreateWorktree_RecoveredBranch(t *testing.T) {
	for _, tc := range []struct {
		name         string
		prepare      func(*testing.T, string, string) string
		providerSync bool
		wantWarning  bool
	}{
		{
			name:    "unpublished local branch without provider refresh",
			prepare: createRecoveredLocalCommit,
		},
		{
			name: "remote branch deleted after push",
			prepare: func(t *testing.T, repoPath, branch string) string {
				want := createRecoveredLocalCommit(t, repoPath, branch)
				runGit(t, repoPath, "push", "origin", branch)
				runGit(t, repoPath, "push", "origin", "--delete", branch)
				runGit(t, repoPath, "fetch", "--prune", "origin")
				return want
			},
			providerSync: true,
		},
		{
			name: "remote unavailable with tracking ref",
			prepare: func(t *testing.T, repoPath, branch string) string {
				runGit(t, repoPath, "branch", branch, "main")
				runGit(t, repoPath, "checkout", branch)
				runGit(t, repoPath, "commit", "--allow-empty", "-m", "published base")
				runGit(t, repoPath, "push", "origin", branch)
				runGit(t, repoPath, "commit", "--allow-empty", "-m", "unpublished work")
				want := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "HEAD"))
				runGit(t, repoPath, "checkout", "main")
				runGit(t, repoPath, "remote", "set-url", "origin", "https://127.0.0.1:1/unreachable.git")
				return want
			},
			providerSync: true,
			wantWarning:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := initGitRepoWithRemote(t)
			const branch = "feature/recovered"
			wantHead := tc.prepare(t, repoPath, branch)
			store := &recoveredBranchHistoryStore{
				mockStore: newMockStore(),
				history: []*Worktree{{
					ID: "wt-history", TaskID: "task-recovered", RepositoryID: "repo-recovered",
					Branch: branch, BranchOwner: BranchOwnerManaged, Status: StatusDeleted,
				}},
			}
			mgr, err := NewManager(newTestConfig(t), store, newTestLogger())
			if err != nil {
				t.Fatalf("NewManager(): %v", err)
			}
			req := CreateRequest{
				TaskID: "task-recovered", SessionID: "session-recovered", RepositoryID: "repo-recovered",
				RepositoryPath: repoPath, BaseBranch: "main", CheckoutBranch: branch,
				BranchSlug: "primary", PullBeforeWorktree: true,
				TaskDirName: "task-recovered", RepoName: "repo-recovered",
			}
			if tc.providerSync {
				req.RefreshRepository = func(context.Context) error { return nil }
			}

			wt, err := mgr.Create(context.Background(), req)
			if err != nil {
				t.Fatalf("Create(): %v", err)
			}
			assertRecoveredCheckout(t, wt, wantHead, tc.wantWarning)
		})
	}
}

func TestCreateWorktree_RecoveredBranchHistoryFailureKeepsStrictRefresh(t *testing.T) {
	repoPath := initGitRepoWithRemote(t)
	const branch = "feature/recovered"
	createRecoveredLocalCommit(t, repoPath, branch)
	runGit(t, repoPath, "remote", "set-url", "origin", "https://127.0.0.1:1/unreachable.git")
	store := &recoveredBranchHistoryStore{
		mockStore: newMockStore(), historyErr: errors.New("history unavailable"),
	}
	mgr, err := NewManager(newTestConfig(t), store, newTestLogger())
	if err != nil {
		t.Fatalf("NewManager(): %v", err)
	}
	_, err = mgr.Create(context.Background(), CreateRequest{
		TaskID: "task-history-error", SessionID: "session-history-error", RepositoryID: "repo-history-error",
		RepositoryPath: repoPath, BaseBranch: "main", CheckoutBranch: branch,
		BranchSlug: "primary", PullBeforeWorktree: true, RemoteSyncHandled: true,
		TaskDirName: "task-history-error", RepoName: "repo-history-error",
	})
	if err == nil || !strings.Contains(err.Error(), "required fetched remote ref") {
		t.Fatalf("Create() error = %v, want strict missing refreshed remote ref", err)
	}
}

func TestRecreate_RecoveredBranchKeepsManagedOwnerAcrossCycles(t *testing.T) {
	repoPath := initGitRepoWithRemote(t)
	const branch = "feature/recovered"
	wantHead := createRecoveredLocalCommit(t, repoPath, branch)
	existing := &Worktree{
		ID: "wt-recovered", SessionID: "session-recovered", TaskID: "task-recovered",
		TaskDirName: "task-recovered", RepositoryID: "repo-recovered", RepositoryPath: repoPath,
		Path: "", Branch: branch, BranchSlug: "primary", BranchOwner: BranchOwnerManaged,
		BaseBranch: "main", Status: StatusDeleted,
	}
	cfg := newTestConfig(t)
	store := &recoveredBranchHistoryStore{
		mockStore: newMockStore(), history: []*Worktree{existing},
	}
	existing.Path = filepath.Join(cfg.TasksBasePath, existing.TaskDirName, "repo-recovered")
	mgr, err := NewManager(cfg, store, newTestLogger())
	if err != nil {
		t.Fatalf("NewManager(): %v", err)
	}

	for cycle := 1; cycle <= 2; cycle++ {
		req := CreateRequest{
			SessionID: "session-recovered", TaskID: existing.TaskID, RepositoryID: existing.RepositoryID,
			RepositoryPath: repoPath, BaseBranch: "main", CheckoutBranch: branch,
			PullBeforeWorktree: true, TaskDirName: existing.TaskDirName, RepoName: "repo-recovered",
		}
		if cycle == 2 {
			req.SessionID = "session-recovered-second"
			req.RefreshRepository = func(context.Context) error { return nil }
		}
		wt, err := mgr.recreate(context.Background(), existing, req)
		if err != nil {
			t.Fatalf("cycle %d recreate(): %v", cycle, err)
		}
		assertRecoveredCheckout(t, wt, wantHead, false)
		existing.Status = StatusDeleted
	}
}

func createRecoveredLocalCommit(t *testing.T, repoPath, branch string) string {
	t.Helper()
	runGit(t, repoPath, "branch", branch, "main")
	runGit(t, repoPath, "checkout", branch)
	runGit(t, repoPath, "commit", "--allow-empty", "-m", "unpublished work")
	wantHead := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "HEAD"))
	runGit(t, repoPath, "checkout", "main")
	return wantHead
}

func assertRecoveredCheckout(t *testing.T, wt *Worktree, wantHead string, wantWarning bool) {
	t.Helper()
	if wt.BranchOwner != BranchOwnerManaged {
		t.Errorf("branch owner = %q, want %q", wt.BranchOwner, BranchOwnerManaged)
	}
	if got := strings.TrimSpace(runGit(t, wt.Path, "rev-parse", "HEAD")); got != wantHead {
		t.Errorf("worktree HEAD = %q, want recovered local commit %q", got, wantHead)
	}
	if (wt.FetchWarning != "") != wantWarning {
		t.Errorf("fetch warning = %q, want warning %t", wt.FetchWarning, wantWarning)
	}
}
