package service

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
)

func TestWorktreeObserved_RelocatesMovedRoot(t *testing.T) {
	isolateGitEnvForTest(t)
	svc, bus, repo := createTestService(t)
	ctx := context.Background()
	taskRoot := t.TempDir()
	primary := filepath.Join(taskRoot, "primary")
	initRealGitRepo(t, primary)
	linked := filepath.Join(primary, ".claude", "worktrees", "fix-b")
	task := createAdoptionTask(t, ctx, svc, repo, primary)
	createAdoptionEnvironment(t, ctx, repo, task.ID, primary)
	addLinkedWorktree(t, primary, linked, "fix-b")

	adopted, err := svc.AdoptWorktree(ctx, AdoptWorktreeRequest{
		TaskID: task.ID, Path: linked, BaseBranch: "release",
	})
	if err != nil {
		t.Fatalf("AdoptWorktree: %v", err)
	}
	beforeEnv := adoptedEnvironmentRow(t, ctx, repo, "env-1")
	exclusions := &recordingNestedExclusioner{}
	svc.SetNestedWorkspaceExclusioner(exclusions)
	rescanner := &recordingWorkspaceRescanner{}
	svc.SetWorkspaceSourceRescanner(rescanner)
	bus.ClearEvents()

	moved := filepath.Join(primary, ".claude", "worktrees", "fix-b-moved")
	moveWorktree(t, primary, linked, moved)
	commonDir := filepath.Join(primary, ".git")
	svc.processWorkspaceWorktreesObserved(ctx, observedInventory(task, commonDir, moved, "fix-b"))

	taskRows, err := repo.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		t.Fatalf("ListTaskRepositories: %v", err)
	}
	if len(taskRows) != 2 {
		t.Fatalf("task repositories after move = %d, want 2", len(taskRows))
	}
	var movedRepo *models.TaskRepository
	for _, row := range taskRows {
		if row.ID == adopted.ID {
			movedRepo = row
		}
	}
	if movedRepo == nil {
		t.Fatalf("moved attachment lost its task repository ID %q: %+v", adopted.ID, taskRows)
	}
	if movedRepo.BaseBranch != "release" || movedRepo.CheckoutBranch != "fix-b" {
		t.Fatalf("moved attachment identity = %+v, want unchanged base and branch", movedRepo)
	}
	wantRelative := "primary/.claude/worktrees/fix-b-moved"
	if movedRepo.WorkspaceRelativePath != wantRelative {
		t.Fatalf("task repository relative path = %q, want %q", movedRepo.WorkspaceRelativePath, wantRelative)
	}
	afterEnv := adoptedEnvironmentRow(t, ctx, repo, "env-1")
	if afterEnv.ID != beforeEnv.ID || afterEnv.WorktreeID != beforeEnv.WorktreeID ||
		afterEnv.BranchSlug != beforeEnv.BranchSlug || afterEnv.WorktreeBranch != "fix-b" ||
		afterEnv.WorktreeOrigin != models.WorktreeOriginAdopted || afterEnv.Status != models.TaskEnvironmentRepoStatusActive {
		t.Fatalf("environment row identity changed: before=%+v after=%+v", beforeEnv, afterEnv)
	}
	if !sameResolvedPath(afterEnv.WorktreePath, moved) || afterEnv.WorkspaceRelativePath != wantRelative {
		t.Fatalf("environment row path = %q / %q, want %q / %q", afterEnv.WorktreePath, afterEnv.WorkspaceRelativePath, moved, wantRelative)
	}
	if len(exclusions.added) != 1 || !sameResolvedPath(exclusions.added[0][0], primary) || !sameResolvedPath(exclusions.added[0][1], moved) {
		t.Fatalf("nested exclusion add after move = %+v, want primary + moved path", exclusions.added)
	}
	if len(exclusions.removed) != 1 || !sameResolvedPath(exclusions.removed[0][0], primary) || !sameResolvedPath(exclusions.removed[0][1], linked) {
		t.Fatalf("nested exclusion removals = %+v, want old path removed", exclusions.removed)
	}
	if len(rescanner.sessions) == 0 {
		t.Fatal("expected a live workspace rescan after relocation")
	}
	if !publishedEventSubject(bus, events.TaskUpdated) {
		t.Fatal("expected task.updated after relocation")
	}
}

func TestWorktreeObserved_RetiresIneligibleMoves(t *testing.T) {
	isolateGitEnvForTest(t)
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	taskRoot, primary, linkedB := setupAdoptionRepository(t)
	linkedC := filepath.Join(taskRoot, ".claude", "worktrees", "fix-c")
	task := createAdoptionTask(t, ctx, svc, repo, primary)
	createAdoptionEnvironment(t, ctx, repo, task.ID, primary)
	addLinkedWorktree(t, primary, linkedB, "fix-b")
	addLinkedWorktree(t, primary, linkedC, "fix-c")
	if _, err := svc.AdoptWorktree(ctx, AdoptWorktreeRequest{TaskID: task.ID, Path: linkedB}); err != nil {
		t.Fatalf("adopt fix-b: %v", err)
	}
	if _, err := svc.AdoptWorktree(ctx, AdoptWorktreeRequest{TaskID: task.ID, Path: linkedC}); err != nil {
		t.Fatalf("adopt fix-c: %v", err)
	}
	store, ok := svc.taskEnvironments.(taskrepository.TaskDetachedWorktreeRepository)
	if !ok {
		t.Fatal("test repository does not expose detachment storage")
	}
	detachedTarget := filepath.Join(taskRoot, ".claude", "worktrees", "fix-c-moved")
	if err := store.MarkTaskWorktreeDetached(ctx, task.ID, detachedTarget, time.Now().UTC()); err != nil {
		t.Fatalf("mark detached candidate path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(detachedTarget), 0o755); err != nil {
		t.Fatal(err)
	}
	outsideTarget := filepath.Join(t.TempDir(), "outside-moved")
	if err := os.MkdirAll(filepath.Dir(outsideTarget), 0o755); err != nil {
		t.Fatal(err)
	}
	moveWorktree(t, primary, linkedB, outsideTarget)
	moveWorktree(t, primary, linkedC, detachedTarget)

	commonDir := filepath.Join(primary, ".git")
	svc.processWorkspaceWorktreesObserved(ctx, observedInventory(task, commonDir, detachedTarget, "fix-c"))

	taskRows, _ := repo.ListTaskRepositories(ctx, task.ID)
	if len(taskRows) != 1 || taskRows[0].CheckoutBranch != "main" {
		t.Fatalf("ineligible moves must retire old roots and attach neither new path: %+v", taskRows)
	}
	envRows, _ := repo.ListTaskEnvironmentRepos(ctx, "env-1")
	for _, row := range envRows {
		if row.WorktreeOrigin == models.WorktreeOriginAdopted && row.Status == models.TaskEnvironmentRepoStatusActive {
			t.Fatalf("adopted environment root stayed active: %+v", row)
		}
	}
	for _, path := range []string{detachedTarget, outsideTarget} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("ineligible move must not delete %q: %v", path, err)
		}
	}
}

func TestReconcileMovedWorktrees(t *testing.T) {
	isolateGitEnvForTest(t)
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	_, primary, linked := setupAdoptionRepository(t)
	task := createAdoptionTask(t, ctx, svc, repo, primary)
	createAdoptionEnvironment(t, ctx, repo, task.ID, primary)
	addLinkedWorktree(t, primary, linked, "fix-b")
	adopted, err := svc.AdoptWorktree(ctx, AdoptWorktreeRequest{
		TaskID: task.ID, Path: linked, BaseBranch: "release",
	})
	if err != nil {
		t.Fatalf("AdoptWorktree: %v", err)
	}
	beforeEnv := adoptedEnvironmentRow(t, ctx, repo, "env-1")
	moved := filepath.Join(filepath.Dir(primary), "moved", "fix-b")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	moveWorktree(t, primary, linked, moved)

	if err := svc.ReconcileMovedWorktrees(ctx, task.ID); err != nil {
		t.Fatalf("ReconcileMovedWorktrees: %v", err)
	}
	taskRows, _ := repo.ListTaskRepositories(ctx, task.ID)
	if len(taskRows) != 2 {
		t.Fatalf("task repositories after reconcile = %d, want 2", len(taskRows))
	}
	var movedRepo *models.TaskRepository
	for _, row := range taskRows {
		if row.ID == adopted.ID {
			movedRepo = row
		}
	}
	if movedRepo == nil || movedRepo.BaseBranch != "release" || movedRepo.CheckoutBranch != "fix-b" {
		t.Fatalf("reconciled attachment = %+v, want existing ID with base release", movedRepo)
	}
	if movedRepo.WorkspaceRelativePath != "moved/fix-b" {
		t.Fatalf("reconciled relative path = %q, want moved/fix-b", movedRepo.WorkspaceRelativePath)
	}
	afterEnv := adoptedEnvironmentRow(t, ctx, repo, "env-1")
	if afterEnv.ID != beforeEnv.ID || afterEnv.WorktreeID != beforeEnv.WorktreeID || afterEnv.BranchSlug != beforeEnv.BranchSlug {
		t.Fatalf("environment identity changed: before=%+v after=%+v", beforeEnv, afterEnv)
	}
	if !sameResolvedPath(afterEnv.WorktreePath, moved) || afterEnv.WorkspaceRelativePath != "moved/fix-b" {
		t.Fatalf("environment path = %q / %q, want %q", afterEnv.WorktreePath, afterEnv.WorkspaceRelativePath, moved)
	}
}

func TestReconcileMovedWorktrees_LeavesIneligibleMove(t *testing.T) {
	isolateGitEnvForTest(t)
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	_, primary, linked := setupAdoptionRepository(t)
	task := createAdoptionTask(t, ctx, svc, repo, primary)
	createAdoptionEnvironment(t, ctx, repo, task.ID, primary)
	addLinkedWorktree(t, primary, linked, "fix-b")
	adopted, err := svc.AdoptWorktree(ctx, AdoptWorktreeRequest{TaskID: task.ID, Path: linked})
	if err != nil {
		t.Fatalf("AdoptWorktree: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(filepath.Dir(outside), 0o755); err != nil {
		t.Fatal(err)
	}
	moveWorktree(t, primary, linked, outside)

	if err := svc.ReconcileMovedWorktrees(ctx, task.ID); err != nil {
		t.Fatalf("ReconcileMovedWorktrees: %v", err)
	}
	taskRows, _ := repo.ListTaskRepositories(ctx, task.ID)
	if len(taskRows) != 2 {
		t.Fatalf("ineligible reconcile changed task repositories: %+v", taskRows)
	}
	for _, row := range taskRows {
		if row.ID == adopted.ID && row.WorkspaceRelativePath != ".claude/worktrees/fix-b" {
			t.Fatalf("ineligible move rewrote relative path: %+v", row)
		}
	}
	afterEnv := adoptedEnvironmentRow(t, ctx, repo, "env-1")
	if !sameResolvedPath(afterEnv.WorktreePath, linked) {
		t.Fatalf("ineligible move rewrote environment path: %+v", afterEnv)
	}
}

func TestReconcileMovedWorktrees_SkipsWhileRecoveryClaimExists(t *testing.T) {
	isolateGitEnvForTest(t)
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	_, primary, linked := setupAdoptionRepository(t)
	task := createAdoptionTask(t, ctx, svc, repo, primary)
	createAdoptionEnvironment(t, ctx, repo, task.ID, primary)
	addLinkedWorktree(t, primary, linked, "fix-b")
	if _, err := svc.AdoptWorktree(ctx, AdoptWorktreeRequest{TaskID: task.ID, Path: linked}); err != nil {
		t.Fatalf("AdoptWorktree: %v", err)
	}
	environment, err := repo.GetTaskEnvironment(ctx, "env-1")
	if err != nil || environment == nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	claim, err := repo.AcquireTaskEnvironmentRecoveryClaim(ctx, models.TaskEnvironmentRecoveryClaimRequest{
		TaskEnvironmentID: "env-1", OwnerTaskID: task.ID, OwnershipGeneration: environment.OwnershipGeneration,
		SessionID: "session-1", OperationID: "op-move", ExecutorType: string(models.ExecutorTypeWorktree),
	})
	if err != nil {
		t.Fatalf("AcquireTaskEnvironmentRecoveryClaim: %v", err)
	}
	t.Cleanup(func() {
		_ = repo.ReleaseTaskEnvironmentRecoveryClaim(context.Background(), claim)
	})
	moved := filepath.Join(filepath.Dir(primary), "moved", "fix-b")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	moveWorktree(t, primary, linked, moved)

	if err := svc.ReconcileMovedWorktrees(ctx, task.ID); err != nil {
		t.Fatalf("ReconcileMovedWorktrees: %v", err)
	}
	afterEnv := adoptedEnvironmentRow(t, ctx, repo, "env-1")
	if !sameResolvedPath(afterEnv.WorktreePath, linked) {
		t.Fatalf("recovery claim must prevent relocation, got %q", afterEnv.WorktreePath)
	}
}

func TestWorktreeObserved_RetriesMovedRootAfterRecoveryClaim(t *testing.T) {
	isolateGitEnvForTest(t)
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	_, primary, linked := setupAdoptionRepository(t)
	task := createAdoptionTask(t, ctx, svc, repo, primary)
	createAdoptionEnvironment(t, ctx, repo, task.ID, primary)
	addLinkedWorktree(t, primary, linked, "fix-b")
	adopted, err := svc.AdoptWorktree(ctx, AdoptWorktreeRequest{TaskID: task.ID, Path: linked, BaseBranch: "release"})
	if err != nil {
		t.Fatalf("AdoptWorktree: %v", err)
	}
	environment, err := repo.GetTaskEnvironment(ctx, "env-1")
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	claim, err := repo.AcquireTaskEnvironmentRecoveryClaim(ctx, models.TaskEnvironmentRecoveryClaimRequest{
		TaskEnvironmentID: "env-1", OwnerTaskID: task.ID, OwnershipGeneration: environment.OwnershipGeneration,
		SessionID: "session-1", OperationID: "op-observed-move", ExecutorType: string(models.ExecutorTypeWorktree),
	})
	if err != nil {
		t.Fatalf("AcquireTaskEnvironmentRecoveryClaim: %v", err)
	}
	moved := linked + "-moved"
	moveWorktree(t, primary, linked, moved)

	worker := svc.worktreeObservationWorker()
	worker.retryDelay = 20 * time.Millisecond
	processed := make(chan struct{}, 100)
	worker.process = func(ctx context.Context, payload *events.WorktreeInventoryData) {
		svc.processWorkspaceWorktreesObserved(ctx, payload)
		processed <- struct{}{}
	}
	svc.StartWorktreeAdoptionWorker(ctx)
	t.Cleanup(svc.StopWorktreeAdoptionWorker)
	svc.HandleWorkspaceWorktreesObserved(ctx, observedInventory(task, filepath.Join(primary, ".git"), moved, "fix-b"))

	waitProcessed := func() {
		t.Helper()
		select {
		case <-processed:
		case <-time.After(10 * time.Second):
			t.Fatal("deferred snapshot was not processed again")
		}
	}
	waitProcessed()
	if row := adoptedEnvironmentRow(t, ctx, repo, "env-1"); !sameResolvedPath(row.WorktreePath, linked) ||
		row.Status != models.TaskEnvironmentRepoStatusActive {
		t.Fatalf("row changed while the recovery claim was held: %+v", row)
	}
	if err := repo.ReleaseTaskEnvironmentRecoveryClaim(ctx, claim); err != nil {
		t.Fatalf("ReleaseTaskEnvironmentRecoveryClaim: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !sameResolvedPath(adoptedEnvironmentRow(t, ctx, repo, "env-1").WorktreePath, moved) {
		if time.Now().After(deadline) {
			t.Fatal("moved root was not relocated after the recovery claim was released")
		}
		waitProcessed()
	}
	rows, err := repo.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		t.Fatalf("ListTaskRepositories: %v", err)
	}
	for _, row := range rows {
		if row.ID == adopted.ID && row.BaseBranch == "release" {
			return
		}
	}
	t.Fatalf("attachment %q was not kept: %+v", adopted.ID, rows)
}

func adoptedEnvironmentRow(t *testing.T, ctx context.Context, repo interface {
	ListTaskEnvironmentRepos(context.Context, string) ([]*models.TaskEnvironmentRepo, error)
}, envID string) *models.TaskEnvironmentRepo {
	t.Helper()
	rows, err := repo.ListTaskEnvironmentRepos(ctx, envID)
	if err != nil {
		t.Fatalf("ListTaskEnvironmentRepos: %v", err)
	}
	for _, row := range rows {
		if row.WorktreeOrigin == models.WorktreeOriginAdopted {
			return row
		}
	}
	t.Fatalf("no adopted environment row in %+v", rows)
	return nil
}

func moveWorktree(t *testing.T, primary, from, to string) {
	t.Helper()
	cmd := exec.Command("git", "worktree", "move", from, to)
	cmd.Dir = primary
	cmd.Env = isolatedGitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree move %q %q: %v: %s", from, to, err, out)
	}
}

func publishedEventSubject(bus *MockEventBus, subject string) bool {
	for _, event := range bus.GetPublishedEvents() {
		if event.Subject == subject || event.Type == subject {
			return true
		}
	}
	return false
}
