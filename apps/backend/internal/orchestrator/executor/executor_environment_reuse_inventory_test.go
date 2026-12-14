package executor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// @covers AC-TASKS-MCP-WORKSPACE-MODE-004.8
func TestInheritedCheckoutSelectorsStayOutOfMaterialization(t *testing.T) {
	repo := newMockRepository()
	repo.repositories["repo-inherited"] = &models.Repository{
		ID: "repo-inherited", Name: "repo", LocalPath: "/tmp/repo", DefaultBranch: "main",
	}
	repo.tasks["task-inherited"] = &models.Task{ID: "task-inherited"}
	repo.taskRepositories["task-repo-inherited"] = &models.TaskRepository{
		ID: "task-repo-inherited", TaskID: "task-inherited", RepositoryID: "repo-inherited",
		BaseBranch: "main", CheckoutBranch: "feature/adopted",
		Metadata: map[string]interface{}{"inherited_checkout_reuse_only": true},
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{
		TaskID: "task-inherited", SessionID: "session-inherited", ExecutorType: string(models.ExecutorTypeWorktree),
	}
	_, err := exec.applyResumeRepoConfig(
		context.Background(), &v1.Task{ID: "task-inherited"},
		&models.TaskSession{ID: "session-inherited", TaskID: "task-inherited"}, req, nil,
	)
	if err != nil {
		t.Fatalf("applyResumeRepoConfig: %v", err)
	}
	if req.CheckoutBranch != "" {
		t.Fatalf("fresh materialization requested inherited checkout %q", req.CheckoutBranch)
	}
	if req.BranchIdentitySlug != "feature-adopted" {
		t.Fatalf("fresh materialization identity = %q, want inherited slot feature-adopted", req.BranchIdentitySlug)
	}

	reuseReq := &LaunchAgentRequest{
		TaskID: "task-inherited", SessionID: "session-inherited", ExecutorType: string(models.ExecutorTypeWorktree),
		WorkspaceReuseRequired: true,
	}
	_, err = exec.applyResumeRepoConfig(
		context.Background(), &v1.Task{ID: "task-inherited"},
		&models.TaskSession{ID: "session-inherited", TaskID: "task-inherited"}, reuseReq,
		&models.TaskEnvironment{ID: "parent-environment"},
	)
	if err != nil {
		t.Fatalf("applyResumeRepoConfig for inherited reuse: %v", err)
	}
	if reuseReq.CheckoutBranch != "feature/adopted" {
		t.Fatalf("inherited reuse checkout selector = %q, want feature/adopted", reuseReq.CheckoutBranch)
	}
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-008.1
func TestValidateReuseEnvironmentInventory_ZeroRowsFailsClosed(t *testing.T) {
	repo := newMockRepository()
	repo.taskRepositories["task-repo-1"] = &models.TaskRepository{ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1"}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{
		TaskID:                 "task-1",
		WorkspaceReuseRequired: true,
		RepositoryID:           "repo-1",
	}
	env := &models.TaskEnvironment{ID: "env-1"}

	err := e.validateReuseEnvironmentInventory(context.Background(), req, env)
	if !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
		t.Fatalf("validateReuseEnvironmentInventory() with zero recorded rows = %v, want ErrWorkspaceReuseUnsafe", err)
	}
	if !req.WorkspaceReuseRequired {
		t.Fatal("zero inventory disabled WorkspaceReuseRequired and authorized materialization")
	}
}

func TestWorkspaceReuseAllowed_EmptyWorktreeInventoryStillReachesFailClosedGuard(t *testing.T) {
	repo := newMockRepository()
	repo.taskRepositories["task-repo-1"] = &models.TaskRepository{
		ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1",
	}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	env := &models.TaskEnvironment{
		ID:           "env-1",
		TaskID:       "task-1",
		ExecutorType: string(models.ExecutorTypeWorktree),
		Status:       models.TaskEnvironmentStatusReady,
	}
	req := &LaunchAgentRequest{
		TaskID:       "task-1",
		ExecutorType: string(models.ExecutorTypeWorktree),
		RepositoryID: "repo-1",
	}

	req.WorkspaceReuseRequired = workspaceReuseAllowed(
		env, req.ExecutorType, true, true,
	)
	if !req.WorkspaceReuseRequired {
		t.Fatal("empty preserved Worktree inventory authorized fresh materialization before guarded recovery")
	}
	if err := e.validateReuseEnvironmentInventory(context.Background(), req, env); !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
		t.Fatalf("validateReuseEnvironmentInventory() = %v, want ErrWorkspaceReuseUnsafe", err)
	}
}

// The read-side fix must not weaken the guard's actual purpose: a non-empty
// but mismatched canonical inventory (wrong repository, wrong branch, or a
// row explicitly marked failed/deleted) is still an unsafe reuse and must be
// refused.
func TestValidateReuseEnvironmentInventory_MismatchedRowsStillRefused(t *testing.T) {
	repo := newMockRepository()
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{
		TaskID:                 "task-1",
		WorkspaceReuseRequired: true,
		RepositoryID:           "repo-1",
	}
	env := &models.TaskEnvironment{ID: "env-1"}
	repo.taskEnvironmentRepos[env.ID] = []*models.TaskEnvironmentRepo{
		{RepositoryID: "repo-other", WorktreeID: "worktree-other"},
	}

	err := e.validateReuseEnvironmentInventory(context.Background(), req, env)
	if !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
		t.Fatalf("validateReuseEnvironmentInventory() with mismatched rows = %v, want ErrWorkspaceReuseUnsafe", err)
	}
}

func TestCheckoutBranchCanonicalSlotIgnoresDeletedHistoricalHolder(t *testing.T) {
	active := &models.TaskEnvironmentRepo{
		ID: "active-slot", RepositoryID: "repo-1", BranchSlug: "assigned-slot",
		WorktreeID: "active-worktree", WorktreeBranch: "feature/retained", Status: taskEnvironmentRepoStatusActive,
	}
	deleted := *active
	deleted.ID = "deleted-slot"
	deleted.BranchSlug = "historical-slot"
	deleted.WorktreeID = "deleted-worktree"
	deleted.Status = taskEnvironmentRepoStatusDeleted

	slug, ok := checkoutBranchCanonicalSlot(
		RepoSpec{RepositoryID: "repo-1", CheckoutBranch: "feature/retained"}, nil,
		[]*models.TaskEnvironmentRepo{active, &deleted},
	)
	if !ok || slug != active.BranchSlug {
		t.Fatalf("checkoutBranchCanonicalSlot() = %q, %t; want active slot %q", slug, ok, active.BranchSlug)
	}
}

func TestAdoptCheckoutBranchCanonicalSlotsForTopLevelLaunch(t *testing.T) {
	rows := []*models.TaskEnvironmentRepo{{
		ID: "assigned-slot", RepositoryID: "repo-1", BranchSlug: "retained-slot",
		WorktreeID: "worktree-1", WorktreeBranch: "feature/retained", Status: taskEnvironmentRepoStatusActive,
	}}
	req := &LaunchAgentRequest{UseWorktree: true, RepositoryID: "repo-1", CheckoutBranch: "feature/retained"}

	if !adoptCheckoutBranchCanonicalSlots(req, rows) {
		t.Fatal("adoptCheckoutBranchCanonicalSlots() = false, want top-level slot adoption")
	}
	if req.BranchIdentitySlug != "retained-slot" {
		t.Fatalf("top-level branch identity = %q, want retained-slot", req.BranchIdentitySlug)
	}
}

func TestAdoptCheckoutBranchCanonicalSlotsForMultipleRepositories(t *testing.T) {
	rows := []*models.TaskEnvironmentRepo{
		{ID: "slot-1", RepositoryID: "repo-1", BranchSlug: "slot-one", WorktreeID: "wt-1", WorktreeBranch: "feature/one", Status: taskEnvironmentRepoStatusActive},
		{ID: "slot-2", RepositoryID: "repo-2", BranchSlug: "slot-two", WorktreeID: "wt-2", WorktreeBranch: "feature/two", Status: taskEnvironmentRepoStatusActive},
	}
	req := &LaunchAgentRequest{UseWorktree: true, Repositories: []RepoSpec{
		{RepositoryID: "repo-1", CheckoutBranch: "feature/one"},
		{RepositoryID: "repo-2", CheckoutBranch: "feature/two"},
	}}

	if !adoptCheckoutBranchCanonicalSlots(req, rows) {
		t.Fatal("adoptCheckoutBranchCanonicalSlots() = false, want multi-repository slot adoption")
	}
	if req.Repositories[0].BranchIdentitySlug != "slot-one" || req.Repositories[1].BranchIdentitySlug != "slot-two" {
		t.Fatalf("multi-repository branch identities = %q, %q; want slot-one, slot-two", req.Repositories[0].BranchIdentitySlug, req.Repositories[1].BranchIdentitySlug)
	}
}

func TestCheckoutBranchCanonicalSlotRejectsAmbiguousActiveHolders(t *testing.T) {
	rows := []*models.TaskEnvironmentRepo{
		{ID: "slot-1", RepositoryID: "repo-1", BranchSlug: "slot-one", WorktreeID: "wt-1", WorktreeBranch: "feature/retained", Status: taskEnvironmentRepoStatusActive},
		{ID: "slot-2", RepositoryID: "repo-1", BranchSlug: "slot-two", WorktreeID: "wt-2", WorktreeBranch: "feature/retained", Status: taskEnvironmentRepoStatusActive},
	}
	spec := RepoSpec{RepositoryID: "repo-1", CheckoutBranch: "feature/retained"}

	if slug, ok := checkoutBranchCanonicalSlot(spec, nil, rows); ok || slug != "" {
		t.Fatalf("ambiguous checkout slot = %q, %t; want no adoption", slug, ok)
	}
}

func TestCheckoutBranchCanonicalSlotRejectsSiblingCollision(t *testing.T) {
	row := &models.TaskEnvironmentRepo{
		ID: "slot-1", RepositoryID: "repo-1", BranchSlug: "retained-slot",
		WorktreeID: "wt-1", WorktreeBranch: "feature/retained", Status: taskEnvironmentRepoStatusActive,
	}
	req := &LaunchAgentRequest{UseWorktree: true, Repositories: []RepoSpec{
		{RepositoryID: "repo-1", CheckoutBranch: "feature/retained"},
		{RepositoryID: "repo-1", BranchIdentitySlug: "retained-slot"},
	}}

	if adoptCheckoutBranchCanonicalSlots(req, []*models.TaskEnvironmentRepo{row}) {
		t.Fatal("sibling selection of the same canonical row must prevent slot adoption")
	}
	if req.Repositories[0].BranchIdentitySlug != "" {
		t.Fatalf("ambiguous sibling launch changed branch identity to %q", req.Repositories[0].BranchIdentitySlug)
	}
}

// TestValidateReuseEnvironmentInventory_StagingPy3MismatchReproducesFailClosedError
// reproduces the exact fail-closed error observed in the field for task
// 96cfb14c-62f4-4048-bc03-813f1f123875 / session be3a413d-0891-4982-a563-b631028c36c6
// / branch "staging-py3": the canonical inventory has zero rows for the
// environment, so a Human-QA auto-start (or a fresh provider-only session
// retry) on that task must still be refused rather than silently falling
// through to a fresh checkout.
func TestValidateReuseEnvironmentInventory_StagingPy3MismatchReproducesFailClosedError(t *testing.T) {
	const (
		taskID    = "96cfb14c-62f4-4048-bc03-813f1f123875"
		sessionID = "be3a413d-0891-4982-a563-b631028c36c6"
		branch    = "staging-py3"
	)
	repo := newMockRepository()
	repo.taskRepositories["task-repo-1"] = &models.TaskRepository{ID: "task-repo-1", TaskID: taskID, RepositoryID: "repo-1"}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{
		TaskID:                 taskID,
		SessionID:              sessionID,
		WorkspaceReuseRequired: true,
		RepositoryID:           "repo-1",
		Branch:                 branch,
	}
	env := &models.TaskEnvironment{ID: "env-staging-py3", TaskID: taskID}

	err := e.validateReuseEnvironmentInventory(context.Background(), req, env)
	if !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
		t.Fatalf("validateReuseEnvironmentInventory() for staging-py3 reproduction = %v, want ErrWorkspaceReuseUnsafe", err)
	}
	if !strings.Contains(err.Error(), "canonical workspace repository inventory has no matching entry") {
		t.Fatalf("validateReuseEnvironmentInventory() error = %q, want the exact logged fail-closed message", err.Error())
	}
	if !req.WorkspaceReuseRequired {
		t.Fatal("staging-py3 mismatch disabled WorkspaceReuseRequired and authorized materialization")
	}
}

// TestValidateReuseEnvironmentInventory_DevMismatchReproducesFailClosedError
// reproduces the second logged occurrence of the same platform defect on an
// unrelated task, 24cab57c-8e2c-44cc-8214-c0600d559391 / branch "dev": a
// present-but-mismatched canonical row (wrong repository) must be refused
// exactly like the zero-row case, confirming the defect is a reusable
// inventory-identity gap rather than source-task-specific behavior.
func TestValidateReuseEnvironmentInventory_DevMismatchReproducesFailClosedError(t *testing.T) {
	const (
		taskID = "24cab57c-8e2c-44cc-8214-c0600d559391"
		branch = "dev"
	)
	repo := newMockRepository()
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{
		TaskID:                 taskID,
		WorkspaceReuseRequired: true,
		RepositoryID:           "repo-1",
		Branch:                 branch,
	}
	env := &models.TaskEnvironment{ID: "env-dev", TaskID: taskID}
	repo.taskEnvironmentRepos[env.ID] = []*models.TaskEnvironmentRepo{
		{RepositoryID: "repo-other", WorktreeID: "worktree-other", BranchSlug: branch},
	}

	err := e.validateReuseEnvironmentInventory(context.Background(), req, env)
	if !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
		t.Fatalf("validateReuseEnvironmentInventory() for dev reproduction = %v, want ErrWorkspaceReuseUnsafe", err)
	}
	if !strings.Contains(err.Error(), "canonical workspace repository inventory has no matching entry") {
		t.Fatalf("validateReuseEnvironmentInventory() error = %q, want the exact logged fail-closed message", err.Error())
	}
}

// A local executor publishes a branch-scoped row with an empty worktree ID, and
// may still carry a legacy empty-branch worktree row from an older capture. The
// guard must match exactly the scoped row for the branch and not also match the
// legacy row, or it over-counts and falsely refuses an otherwise-complete
// canonical inventory.
func TestValidateReuseEnvironmentInventory_ScopedBranchPlusLegacyEmptyRowAttaches(t *testing.T) {
	repo := newMockRepository()
	repo.taskRepositories["task-repo-1"] = &models.TaskRepository{ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1"}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{
		TaskID:                 "task-1",
		WorkspaceReuseRequired: true,
		Repositories: []RepoSpec{
			{RepositoryID: "repo-1", BranchIdentitySlug: "main"},
		},
	}
	env := &models.TaskEnvironment{ID: "env-1"}
	repo.taskEnvironmentRepos[env.ID] = []*models.TaskEnvironmentRepo{
		{RepositoryID: "repo-1", BranchSlug: "main", WorktreeID: ""},
		{RepositoryID: "repo-1", BranchSlug: "", WorktreeID: "worktree-legacy"},
	}

	if err := e.validateReuseEnvironmentInventory(context.Background(), req, env); err != nil {
		t.Fatalf("validateReuseEnvironmentInventory() = %v, want nil", err)
	}
}

// TestPrepareResumeRepositorySettings_GuestSessionReuseValidatesAgainstResolvedBaseBranch
// is a regression found in review round 1: a guest session resuming a shared
// task environment (MaterializationSessionID belongs to a different session,
// so WorkspaceReuseRequired is true) on a clone-URL executor never got
// req.BaseBranch stamped, because applyResumeCloneURL — the only writer of
// req.BaseBranch outside the worktree path — short-circuits whenever
// WorkspaceReuseRequired is true. validateReuseEnvironmentInventory then derives
// the expected branch identity slug from req.BaseBranch (via
// topLevelLaunchRepoSpec/topLevelBranchIdentitySlug) and compared an empty
// fallback against the canonical inventory's real branch slug, refusing every
// resume of a genuinely-matching environment with ErrWorkspaceReuseUnsafe.
func TestPrepareResumeRepositorySettings_GuestSessionReuseValidatesAgainstResolvedBaseBranch(t *testing.T) {
	repo := newMockRepository()
	repo.repositories["repo-1"] = &models.Repository{ID: "repo-1", LocalPath: "/tmp/repo", RemoteURL: "https://example.com/repo-1.git"}
	repo.taskRepositories["tr-1"] = &models.TaskRepository{
		ID: "tr-1", TaskID: "task-1", RepositoryID: "repo-1", Position: 0, BaseBranch: "feature-x",
	}
	repo.tasks["task-1"] = &models.Task{ID: "task-1"}
	canonicalRows := []*models.TaskEnvironmentRepo{
		{TaskEnvironmentID: "env-1", RepositoryID: "repo-1", BranchSlug: "feature-x", Status: taskEnvironmentRepoStatusActive},
	}
	env := &models.TaskEnvironment{
		ID: "env-1", TaskID: "task-1", ExecutorType: "local_docker",
		// A different session materialized this environment: this session is a
		// guest reusing it, the population WorkspaceReuseRequired gates on.
		MaterializationSessionID: "sess-owner",
		Repos:                    canonicalRows,
	}
	repo.taskEnvironments[env.ID] = env
	repo.taskEnvironmentRepos[env.ID] = canonicalRows

	task := &v1.Task{ID: "task-1"}
	session := &models.TaskSession{ID: "sess-guest", TaskID: "task-1", TaskEnvironmentID: "env-1"}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{TaskID: "task-1", SessionID: "sess-guest", ExecutorType: "local_docker"}

	if _, _, _, err := e.prepareResumeRepositorySettings(context.Background(), task, session, req, ResumeOptions{}); err != nil {
		t.Fatalf("prepareResumeRepositorySettings() = %v, want nil: a guest session reusing a shared environment whose canonical inventory actually matches must not be refused", err)
	}
	if !req.WorkspaceReuseRequired {
		t.Fatalf("req.WorkspaceReuseRequired = false, want true for a live guest-session reuse")
	}
}

func TestPrepareResumeRepositorySettings_DirtyCloneRelocationUsesSelectedWorktreeIdentity(t *testing.T) {
	repo := newMockRepository()
	repo.repositories["repo-1"] = &models.Repository{ID: "repo-1", LocalPath: "/tmp/repo"}
	repo.taskRepositories["tr-1"] = &models.TaskRepository{
		ID: "tr-1", TaskID: "task-1", RepositoryID: "repo-1", Position: 0, BaseBranch: "feature/always",
	}
	repo.tasks["task-1"] = &models.Task{ID: "task-1"}
	canonicalRow := &models.TaskEnvironmentRepo{
		ID: "env-repo-1", TaskEnvironmentID: "env-1", RepositoryID: "repo-1",
		BranchSlug: "main", WorktreeID: "worktree-selected", Status: taskEnvironmentRepoStatusActive,
	}
	env := &models.TaskEnvironment{
		ID: "env-1", TaskID: "task-1", ExecutorType: string(models.ExecutorTypeWorktree),
		MaterializationSessionID: "sess-owner", Repos: []*models.TaskEnvironmentRepo{canonicalRow},
	}
	repo.taskEnvironments[env.ID] = env
	repo.taskEnvironmentRepos[env.ID] = []*models.TaskEnvironmentRepo{canonicalRow}

	session := &models.TaskSession{
		ID: "sess-guest", TaskID: "task-1", TaskEnvironmentID: "env-1", RepositoryID: "repo-1",
		Worktrees: []*models.TaskEnvironmentRepo{canonicalRow},
	}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{TaskID: "task-1", SessionID: session.ID, ExecutorType: string(models.ExecutorTypeWorktree)}
	ctx := worktree.WithDirtyCloneRelocation(context.Background())

	if _, _, _, err := e.prepareResumeRepositorySettings(ctx, &v1.Task{ID: "task-1"}, session, req, ResumeOptions{}); err != nil {
		t.Fatalf("prepareResumeRepositorySettings() = %v, want nil for the exact selected relocated worktree", err)
	}
	if req.BranchIdentitySlug != canonicalRow.BranchSlug {
		t.Fatalf("req.BranchIdentitySlug = %q, want selected environment identity %q", req.BranchIdentitySlug, canonicalRow.BranchSlug)
	}
	if req.WorktreeID != canonicalRow.WorktreeID {
		t.Fatalf("req.WorktreeID = %q, want exact selected worktree %q", req.WorktreeID, canonicalRow.WorktreeID)
	}
}

// TestPrepareResumeRepositorySettings_LocalExecutorResumeWithUntrackedBranchMatches
// covers an ordinary session resume on a Local or Local PC executor. Such a
// resume keeps the branch already checked out on disk, so its canonical row
// must match on repository identity even when the repository default branch
// differs from the saved branch.
func TestPrepareResumeRepositorySettings_LocalExecutorResumeWithUntrackedBranchMatches(t *testing.T) {
	for _, executorType := range []string{string(models.ExecutorTypeLocal), string(models.ExecutorTypeLocalPC)} {
		t.Run(executorType, func(t *testing.T) {
			repo := newMockRepository()
			repo.repositories["repo-1"] = &models.Repository{ID: "repo-1", LocalPath: "/tmp/repo", DefaultBranch: "master"}
			repo.taskRepositories["tr-1"] = &models.TaskRepository{
				ID: "tr-1", TaskID: "task-1", RepositoryID: "repo-1", Position: 0, BaseBranch: "release-v2.56",
			}
			repo.tasks["task-1"] = &models.Task{ID: "task-1"}
			canonicalRows := []*models.TaskEnvironmentRepo{
				{TaskEnvironmentID: "env-1", RepositoryID: "repo-1", BranchSlug: "release-v2.56", Status: taskEnvironmentRepoStatusActive},
			}
			env := &models.TaskEnvironment{
				ID: "env-1", TaskID: "task-1", ExecutorType: executorType,
				Repos: canonicalRows,
			}
			repo.taskEnvironments[env.ID] = env
			repo.taskEnvironmentRepos[env.ID] = canonicalRows

			task := &v1.Task{ID: "task-1"}
			session := &models.TaskSession{ID: "sess-1", TaskID: "task-1", TaskEnvironmentID: "env-1"}
			e := newTestExecutor(t, &mockAgentManager{}, repo)
			req := &LaunchAgentRequest{TaskID: "task-1", SessionID: "sess-1", ExecutorType: executorType, WorkspaceReuseRequired: true}

			if _, _, _, err := e.prepareResumeRepositorySettings(context.Background(), task, session, req, ResumeOptions{}); err != nil {
				t.Fatalf("prepareResumeRepositorySettings() = %v, want nil: a required-reuse %s resume keeps the checkout on disk, so its canonical row must match whatever the repository default branch is", err, executorType)
			}
			if req.BaseBranch != "" || req.CheckoutBranch != "" {
				t.Fatalf("resume branch selection = base %q checkout %q, want both empty to keep the checkout on disk", req.BaseBranch, req.CheckoutBranch)
			}
		})
	}
}

// TestPrepareResumeRepositorySettings_LocalExecutorResumeIgnoresDefaultBranchIdentity
// pins the branch-untracked slot identity: a local resume keeps the branch on
// disk, so the repository default branch must never name its canonical slot.
func TestPrepareResumeRepositorySettings_LocalExecutorResumeIgnoresDefaultBranchIdentity(t *testing.T) {
	repo := newMockRepository()
	repo.repositories["repo-1"] = &models.Repository{
		ID: "repo-1", LocalPath: "/tmp/repo", DefaultBranch: "main",
	}
	repo.taskRepositories["tr-1"] = &models.TaskRepository{
		ID: "tr-1", TaskID: "task-1", RepositoryID: "repo-1", Position: 0,
		BaseBranch: "main", CheckoutBranch: "docs/agents-md",
	}
	repo.tasks["task-1"] = &models.Task{ID: "task-1"}
	canonicalRows := []*models.TaskEnvironmentRepo{
		{TaskEnvironmentID: "env-1", RepositoryID: "repo-1", BranchSlug: "docs-agents-md", Status: taskEnvironmentRepoStatusActive},
	}
	env := &models.TaskEnvironment{
		ID: "env-1", TaskID: "task-1", ExecutorType: "local",
		Repos: canonicalRows,
	}
	repo.taskEnvironments[env.ID] = env
	repo.taskEnvironmentRepos[env.ID] = canonicalRows

	task := &v1.Task{ID: "task-1"}
	session := &models.TaskSession{ID: "sess-1", TaskID: "task-1", TaskEnvironmentID: "env-1"}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{TaskID: "task-1", SessionID: "sess-1", ExecutorType: "local", WorkspaceReuseRequired: true}

	if _, _, _, err := e.prepareResumeRepositorySettings(context.Background(), task, session, req, ResumeOptions{}); err != nil {
		t.Fatalf("prepareResumeRepositorySettings() = %v, want nil: the default branch must not supply the branch-untracked slot identity", err)
	}
	if req.CheckoutBranch != "" {
		t.Fatalf("req.CheckoutBranch = %q, want empty: the on-disk branch must be preserved", req.CheckoutBranch)
	}
	if req.BaseBranch != "" {
		t.Fatalf("req.BaseBranch = %q, want empty: the on-disk branch must be preserved", req.BaseBranch)
	}
}

// TestLocalExecutorResumePersistsBranchUntrackedIdentity extends the admission
// regression through persistence: saving a branch-untracked resume must retain
// the canonical row for its placement, even when a detached sibling checkout
// remains in the same repository inventory, instead of adding another active
// row that makes the next resume ambiguous.
func TestLocalExecutorResumePersistsBranchUntrackedIdentity(t *testing.T) {
	db, _ := remoteSelectionSQLiteTemplate.Open(t)
	repo := tasksqlite.NewWithInitializedDB(db, db, nil)
	ctx := context.Background()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "workspace-1", Name: "Workspace"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	repositoryPath := t.TempDir()
	if err := repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-1", WorkspaceID: "workspace-1", Name: "repo", LocalPath: repositoryPath, DefaultBranch: "master",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-1", WorkspaceID: "workspace-1", Title: "Task"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "tr-1", TaskID: "task-1", RepositoryID: "repo-1", Position: 0,
		BaseBranch: "release-v2.56", WorkspaceRelativePath: "services/api",
	}); err != nil {
		t.Fatalf("CreateTaskRepository: %v", err)
	}
	env := &models.TaskEnvironment{
		ID: "env-1", TaskID: "task-1", ExecutorType: string(models.ExecutorTypeLocal),
		Status: models.TaskEnvironmentStatusReady, WorkspacePath: repositoryPath,
		Repos: []*models.TaskEnvironmentRepo{
			{
				ID: "canonical-active", RepositoryID: "repo-1", BranchSlug: "release-v2.56",
				WorkspaceRelativePath: "services/api", Position: 0, Status: taskEnvironmentRepoStatusActive,
			},
			{
				ID: "detached-sibling", RepositoryID: "repo-1", BranchSlug: "feature-sibling",
				WorkspaceRelativePath: ".claude/worktrees/sibling", Position: 1,
				Status: models.TaskEnvironmentRepoStatusDetached,
			},
			{
				ID: "failed-history", RepositoryID: "repo-1", BranchSlug: "release-v2.55",
				WorkspaceRelativePath: "services/api", Position: 2, Status: taskEnvironmentRepoStatusFailed,
			},
		},
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	session := &models.TaskSession{ID: "sess-1", TaskID: "task-1", TaskEnvironmentID: env.ID, RepositoryID: "repo-1"}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{TaskID: "task-1", SessionID: "sess-1", ExecutorType: string(models.ExecutorTypeLocal)}
	if _, _, _, err := exec.prepareResumeRepositorySettings(ctx, &v1.Task{ID: "task-1"}, session, req, ResumeOptions{}); err != nil {
		t.Fatalf("prepareResumeRepositorySettings() = %v, want nil", err)
	}
	if !req.WorkspaceReuseRequired || req.BaseBranch != "" || req.CheckoutBranch != "" {
		t.Fatalf("resume request = reuse %v base %q checkout %q, want required reuse with no branch selection", req.WorkspaceReuseRequired, req.BaseBranch, req.CheckoutBranch)
	}

	if err := exec.persistTaskEnvironment(ctx, "task-1", session, env, req, &LaunchAgentResponse{}, executorConfig{
		ExecutorID: "local-executor", ExecutorType: string(models.ExecutorTypeLocal),
	}); err != nil {
		t.Fatalf("persistTaskEnvironment: %v", err)
	}

	rows, err := repo.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil {
		t.Fatalf("ListTaskEnvironmentRepos: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("persisted rows = %#v, want the active canonical row, the detached sibling, and the failed historical row", rows)
	}
	active := rows[0]
	if active.ID != "canonical-active" || active.BranchSlug != "release-v2.56" ||
		active.WorkspaceRelativePath != "services/api" || active.Position != 0 ||
		active.Status != taskEnvironmentRepoStatusActive {
		t.Fatalf("active row after save = %#v, want the original canonical row retained", active)
	}
	detached := rows[1]
	if detached.ID != "detached-sibling" || detached.BranchSlug != "feature-sibling" ||
		detached.WorkspaceRelativePath != ".claude/worktrees/sibling" || detached.Position != 1 ||
		detached.Status != models.TaskEnvironmentRepoStatusDetached {
		t.Fatalf("detached row after save = %#v, want its original identity retained", detached)
	}
	failed := rows[2]
	if failed.ID != "failed-history" || failed.Status != taskEnvironmentRepoStatusFailed {
		t.Fatalf("failed row after save = %#v, want the historical row to stay ineligible", failed)
	}
	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.WorkspacePath != repositoryPath {
		t.Fatalf("WorkspacePath = %q, want retained checkout %q", persisted.WorkspacePath, repositoryPath)
	}

	second := newTestExecutor(t, &mockAgentManager{}, repo)
	secondReq := &LaunchAgentRequest{
		TaskID: "task-1", SessionID: "sess-2", ExecutorType: string(models.ExecutorTypeLocal),
		RepositoryID: "repo-1", DefaultBranch: "master", WorkspaceRelativePath: "services/api",
		WorkspaceReuseRequired: true,
	}
	if err := second.validateReuseEnvironmentInventory(ctx, secondReq, persisted); err != nil {
		t.Fatalf("second admission from saved inventory = %v, want reuse of the retained canonical row", err)
	}
}

// TestValidateReuseEnvironmentInventory_NonWorktreeLegacyToleranceRequiresRealMismatch
// is a third regression: a non-worktree (local/local_pc) launch never
// populates TaskEnvironmentRepo.WorktreeID, since that column only has
// meaning on the worktree path. canonicalInventoryMatches used to gate its
// "legacy empty-branch" tolerance on hasBranchScopedEnvironmentRepoRows, which
// requires WorktreeID != "" to recognize a row as carrying real branch
// identity. For a non-worktree launch that check was always false — even when
// a row's BranchSlug held a real value like "main" — so the tolerance branch
// treated every non-worktree canonical inventory as "legacy", let an
// unrelated stray empty-branch-slug row (written by a distinct bug: an
// untracked-branch resume race writing a duplicate row instead of updating
// the existing branch-scoped one in place) also count as a match, and a spec
// requiring branch "main" matched twice instead of once. Confirmed against
// the live code with workflow-session-targeting.spec.ts's "delivers reuse and
// fresh initial targets" case, which failed with the same "canonical
// workspace repository inventory has no matching entry" error (got matches=2)
// before this fix.
func TestValidateReuseEnvironmentInventory_NonWorktreeLegacyToleranceRequiresRealMismatch(t *testing.T) {
	repo := newMockRepository()
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	req := &LaunchAgentRequest{
		TaskID:                 "task-1",
		WorkspaceReuseRequired: true,
		RepositoryID:           "repo-1",
		BaseBranch:             "main",
	}
	env := &models.TaskEnvironment{ID: "env-1"}
	repo.taskEnvironmentRepos[env.ID] = []*models.TaskEnvironmentRepo{
		{RepositoryID: "repo-1", BranchSlug: "main", Status: taskEnvironmentRepoStatusActive},
		{RepositoryID: "repo-1", BranchSlug: "", Status: taskEnvironmentRepoStatusActive},
	}

	err := e.validateReuseEnvironmentInventory(context.Background(), req, env)
	if err != nil {
		t.Fatalf("validateReuseEnvironmentInventory() = %v, want nil: a spec requiring branch %q must match only the branch-scoped row, not also the stray empty-branch row", err, "main")
	}
}

func TestCanonicalInventoryMatchesRequiresWorkspacePlacementIdentity(t *testing.T) {
	spec := RepoSpec{RepositoryID: "repo-1", BranchIdentitySlug: "main", WorkspaceRelativePath: "repo/kandev/api"}
	rows := []*models.TaskEnvironmentRepo{
		{RepositoryID: "repo-1", BranchSlug: "main", WorkspaceRelativePath: "repo/api", WorktreeID: "wt-wrong"},
		{RepositoryID: "repo-1", BranchSlug: "main", WorkspaceRelativePath: "repo/kandev/api", WorktreeID: "wt-right"},
	}
	if got := canonicalInventoryMatches(spec, rows, true); got != 1 {
		t.Fatalf("canonicalInventoryMatches() = %d, want only the matching placement", got)
	}

	rows[1].WorkspaceRelativePath = "repo/other"
	if got := canonicalInventoryMatches(spec, rows, true); got != 0 {
		t.Fatalf("canonicalInventoryMatches() = %d after placement change, want no match", got)
	}
}
