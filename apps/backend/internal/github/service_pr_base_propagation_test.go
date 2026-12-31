package github

import (
	"context"
	"errors"
	"testing"
)

type recordingTaskRepositoryUpdater struct {
	err   error
	calls []taskRepositoryUpdateCall
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.12
func TestSyncTaskPR_DoesNotPropagateUnchangedBase(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	updater := &recordingTaskRepositoryUpdater{}
	svc.SetTaskRepositoryBaseBranchUpdater(updater)
	if err := store.CreateTaskPR(ctx, &TaskPR{
		TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "widgets", PRNumber: 42,
		HeadBranch: "feature/child", BaseBranch: "main", State: "open",
	}); err != nil {
		t.Fatalf("CreateTaskPR() error: %v", err)
	}

	if err := svc.SyncTaskPR(ctx, "task-1", &PRStatus{PR: &PR{
		Number: 42, RepoOwner: "acme", RepoName: "widgets", HeadBranch: "feature/child", BaseBranch: "main", State: "open",
	}}); err != nil {
		t.Fatalf("SyncTaskPR() error: %v", err)
	}
	if len(updater.calls) != 0 {
		t.Fatalf("updater calls = %#v, want none", updater.calls)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.12
func TestSyncTaskPR_TaskRepositoryUpdateFailureIsBestEffort(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	updater := &recordingTaskRepositoryUpdater{err: errors.New("task store unavailable")}
	svc.SetTaskRepositoryBaseBranchUpdater(updater)
	if err := store.CreateTaskPR(ctx, &TaskPR{
		TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "widgets", PRNumber: 42,
		HeadBranch: "feature/child", BaseBranch: "feature/parent", State: "open",
	}); err != nil {
		t.Fatalf("CreateTaskPR() error: %v", err)
	}

	if err := svc.SyncTaskPR(ctx, "task-1", &PRStatus{PR: &PR{
		Number: 42, RepoOwner: "acme", RepoName: "widgets", HeadBranch: "feature/child", BaseBranch: "main", State: "open",
	}}); err != nil {
		t.Fatalf("SyncTaskPR() error: %v", err)
	}
	if len(updater.calls) != 1 {
		t.Fatalf("updater calls = %#v, want one best-effort attempt", updater.calls)
	}
	got, err := svc.GetTaskPRByOwnerRepoNumber(ctx, "task-1", "acme", "widgets", 42)
	if err != nil {
		t.Fatalf("GetTaskPRByOwnerRepoNumber() error: %v", err)
	}
	if got == nil || got.BaseBranch != "main" {
		t.Fatalf("persisted TaskPR = %#v, want base main", got)
	}
}

type taskRepositoryUpdateCall struct {
	taskID, repositoryID, headBranch, baseBranch string
}

func (u *recordingTaskRepositoryUpdater) UpdateTaskRepositoryBaseBranch(
	_ context.Context, taskID, repositoryID, headBranch, baseBranch string,
) error {
	u.calls = append(u.calls, taskRepositoryUpdateCall{
		taskID: taskID, repositoryID: repositoryID, headBranch: headBranch, baseBranch: baseBranch,
	})
	return u.err
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.12
func TestSyncTaskPR_DoesNotPropagateBaseForObservation(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	updater := &recordingTaskRepositoryUpdater{}
	svc.SetTaskRepositoryBaseBranchUpdater(updater)
	_, created, err := store.CreateTaskPRObservation(ctx, &TaskPR{
		TaskID:       "task-1",
		RepositoryID: "repo-1",
		Owner:        "acme",
		Repo:         "widgets",
		PRNumber:     42,
		PRURL:        "https://github.com/acme/widgets/pull/42",
		PRTitle:      "Observation",
		HeadBranch:   "feature/stacked-child",
		BaseBranch:   "feature/deleted-parent",
		State:        "open",
		Source:       TaskPRSourceObservation,
	})
	if err != nil || !created {
		t.Fatalf("CreateTaskPRObservation() created=%v error: %v", created, err)
	}

	if err := svc.SyncTaskPR(ctx, "task-1", &PRStatus{
		PR: &PR{
			Number:     42,
			RepoOwner:  "acme",
			RepoName:   "widgets",
			HeadBranch: "feature/stacked-child",
			BaseBranch: "main",
			State:      "open",
		},
		OutcomeFieldsPopulated: true,
	}); err != nil {
		t.Fatalf("SyncTaskPR() error: %v", err)
	}
	if len(updater.calls) != 0 {
		t.Fatalf("observation propagated base branch to task repository: %#v", updater.calls)
	}
	got, err := svc.GetTaskPRByOwnerRepoNumber(ctx, "task-1", "acme", "widgets", 42)
	if err != nil {
		t.Fatalf("GetTaskPRByOwnerRepoNumber() error: %v", err)
	}
	if got == nil || got.BaseBranch != "main" || got.Source != TaskPRSourceObservation {
		t.Fatalf("persisted observation = %#v, want base main and observation source", got)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.12
func TestSyncTaskPR_PropagatesChangedBaseToTaskRepository(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	updater := &recordingTaskRepositoryUpdater{}
	svc.SetTaskRepositoryBaseBranchUpdater(updater)
	if err := store.CreateTaskPR(ctx, &TaskPR{
		TaskID:       "task-1",
		RepositoryID: "repo-1",
		Owner:        "acme",
		Repo:         "widgets",
		PRNumber:     42,
		HeadBranch:   "feature/stacked-child",
		BaseBranch:   "feature/deleted-parent",
		State:        "open",
	}); err != nil {
		t.Fatalf("CreateTaskPR() error: %v", err)
	}

	err := svc.SyncTaskPR(ctx, "task-1", &PRStatus{PR: &PR{
		Number:     42,
		RepoOwner:  "acme",
		RepoName:   "widgets",
		HeadBranch: "feature/stacked-child",
		BaseBranch: "main",
		State:      "open",
	}})
	if err != nil {
		t.Fatalf("SyncTaskPR() error: %v", err)
	}
	want := taskRepositoryUpdateCall{
		taskID: "task-1", repositoryID: "repo-1", headBranch: "feature/stacked-child", baseBranch: "main",
	}
	if len(updater.calls) != 1 || updater.calls[0] != want {
		t.Fatalf("updater calls = %#v, want %#v", updater.calls, want)
	}
}

type rebindingTaskRepositoryUpdater struct {
	recordingTaskRepositoryUpdater
	rebind func()
}

func (u *rebindingTaskRepositoryUpdater) UpdateTaskRepositoryBaseBranch(ctx context.Context, taskID, repositoryID, headBranch, baseBranch string) error {
	_ = u.recordingTaskRepositoryUpdater.UpdateTaskRepositoryBaseBranch(ctx, taskID, repositoryID, headBranch, baseBranch)
	if repositoryID == "repo-source" {
		u.rebind()
		return errors.New("no attachment of the source repository")
	}
	return nil
}

// Later syncs see no base change, so the update has to follow a move at once.
func TestSyncTaskPR_PropagatesBaseToRepositoryReboundByMove(t *testing.T) {
	calls := syncBaseDuringMove(t, `UPDATE github_task_prs SET repository_id = 'repo-destination'`)
	if len(calls) != 2 || calls[1].repositoryID != "repo-destination" || calls[1].baseBranch != "release" {
		t.Fatalf("updater calls = %#v, want a second one for repo-destination", calls)
	}
}

func TestSyncTaskPR_KeepsBaseWhenTheMovedPRWasUnlinked(t *testing.T) {
	calls := syncBaseDuringMove(t, `UPDATE github_task_prs SET repository_id = 'repo-destination', detached_at = CURRENT_TIMESTAMP`)
	if len(calls) != 1 {
		t.Fatalf("updater calls = %#v, want only the refused one", calls)
	}
}

func syncBaseDuringMove(t *testing.T, move string) []taskRepositoryUpdateCall {
	t.Helper()
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	updater := &rebindingTaskRepositoryUpdater{rebind: func() {
		if _, err := store.db.Exec(move); err != nil {
			t.Error(err)
		}
	}}
	svc.SetTaskRepositoryBaseBranchUpdater(updater)
	if err := store.CreateTaskPR(ctx, &TaskPR{TaskID: "task-1", RepositoryID: "repo-source", Owner: "acme", Repo: "widgets",
		PRNumber: 42, HeadBranch: "feature", BaseBranch: "main", State: "open"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SyncTaskPR(ctx, "task-1", &PRStatus{PR: &PR{Number: 42, RepoOwner: "acme", RepoName: "widgets",
		HeadBranch: "feature", BaseBranch: "release", State: "open"}}); err != nil {
		t.Fatal(err)
	}
	return updater.calls
}
