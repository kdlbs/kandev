package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// A task created with a working branch that differs from its base records the
// checkout slug in its environment inventory. Resume must look up that same
// slug, or validateReuseEnvironmentInventory rejects every resume.
func TestResumeCheckoutBranchIdentity_MatchesInventoryWrittenAtLaunch(t *testing.T) {
	repos := []*repoInfo{{RepositoryID: "repo-1", BaseBranch: "release/x", CheckoutBranch: "feature/y"}}
	slug := resumeCheckoutBranchIdentity("repo-1", repos)
	if slug != "feature-y" {
		t.Fatalf("slug = %q, want %q", slug, "feature-y")
	}

	// The row the initial launch wrote, keyed on the checkout branch.
	rows := []*models.TaskEnvironmentRepo{{RepositoryID: "repo-1", BranchSlug: "feature-y", Status: taskEnvironmentRepoStatusActive}}

	resumeReq := &LaunchAgentRequest{RepositoryID: "repo-1", BaseBranch: "release/x", BranchIdentitySlug: slug}
	spec, ok := topLevelLaunchRepoSpec(resumeReq)
	if !ok {
		t.Fatal("topLevelLaunchRepoSpec: no spec")
	}
	if got := canonicalInventoryMatches(spec, rows, false); got != 1 {
		t.Fatalf("resume with checkout identity matched %d rows, want 1", got)
	}

	// Before the fix: resume carried only BaseBranch and missed the row.
	before, _ := topLevelLaunchRepoSpec(&LaunchAgentRequest{RepositoryID: "repo-1", BaseBranch: "release/x"})
	if got := canonicalInventoryMatches(before, rows, false); got != 0 {
		t.Fatalf("base-only resume matched %d rows, want 0 (the bug this guards)", got)
	}
}

func TestResumeCheckoutBranchIdentity_EmptyWhenNoCheckoutOrAmbiguous(t *testing.T) {
	if got := resumeCheckoutBranchIdentity("repo-1", []*repoInfo{{RepositoryID: "repo-1", BaseBranch: "main"}}); got != "" {
		t.Fatalf("no checkout branch: got %q, want empty", got)
	}
	twice := []*repoInfo{
		{RepositoryID: "repo-1", CheckoutBranch: "feature/a"},
		{RepositoryID: "repo-1", CheckoutBranch: "feature/b"},
	}
	if got := resumeCheckoutBranchIdentity("repo-1", twice); got != "" {
		t.Fatalf("ambiguous rows: got %q, want empty", got)
	}
	if got := resumeCheckoutBranchIdentity("repo-2", []*repoInfo{{RepositoryID: "repo-1", CheckoutBranch: "feature/a"}}); got != "" {
		t.Fatalf("other repository: got %q, want empty", got)
	}
}

// A retained clone-URL session can carry only the repository default branch
// when it has no recorded base or task attachment. Admission and persistence
// must still use that branch key; a non-Local reuse request keeps the default
// fallback.
func TestPrepareResumeRepositorySettings_CloneURLDefaultBranchInventoryMatches(t *testing.T) {
	tests := []struct {
		name       string
		branchSlug string
		wantErr    bool
	}{
		{name: "matching default branch", branchSlug: "master"},
		{name: "unrelated branch", branchSlug: "release-v2.56", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockRepository()
			repo.repositories["repo-1"] = &models.Repository{
				ID: "repo-1", LocalPath: "/tmp/repo", RemoteURL: "https://example.com/repo-1.git", DefaultBranch: "master",
			}
			repo.tasks["task-1"] = &models.Task{ID: "task-1"}
			canonicalRows := []*models.TaskEnvironmentRepo{{
				ID: "canonical", TaskEnvironmentID: "env-1", RepositoryID: "repo-1",
				BranchSlug: tc.branchSlug, Status: taskEnvironmentRepoStatusActive,
			}}
			env := &models.TaskEnvironment{
				ID: "env-1", TaskID: "task-1", ExecutorType: "local_docker",
				MaterializationSessionID: "sess-owner", Repos: canonicalRows,
			}
			repo.taskEnvironments[env.ID] = env
			repo.taskEnvironmentRepos[env.ID] = canonicalRows

			session := &models.TaskSession{
				ID: "sess-guest", TaskID: "task-1", TaskEnvironmentID: env.ID, RepositoryID: "repo-1",
			}
			exec := newTestExecutor(t, &mockAgentManager{}, repo)
			req := &LaunchAgentRequest{TaskID: "task-1", SessionID: "sess-guest", ExecutorType: "local_docker"}
			_, _, _, err := exec.prepareResumeRepositorySettings(context.Background(), &v1.Task{ID: "task-1"}, session, req, ResumeOptions{})
			if tc.wantErr {
				if !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
					t.Fatalf("prepareResumeRepositorySettings() error = %v, want ErrWorkspaceReuseUnsafe", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("prepareResumeRepositorySettings() = %v, want nil", err)
			}
			if req.DefaultBranch != "master" || req.BaseBranch != "" || req.CheckoutBranch != "" {
				t.Fatalf("resume branches = default %q base %q checkout %q, want the default-only identity",
					req.DefaultBranch, req.BaseBranch, req.CheckoutBranch)
			}
			rows := environmentReposForLaunch(req, &LaunchAgentResponse{})
			if len(rows) != 1 || rows[0].BranchSlug != "master" {
				t.Fatalf("saved inventory = %#v, want the default branch key projected for persistence", rows)
			}
		})
	}
}

// TestApplyResumeRepoConfig_CarriesCheckoutBranchIdentity drives the real
// resume path: clone-URL executors must carry the checkout-branch identity
// (without re-checking anything out), and non-clone executors stay untouched.
func TestApplyResumeRepoConfig_CarriesCheckoutBranchIdentity(t *testing.T) {
	cases := []struct {
		executorType string
		wantSlug     string
	}{
		{executorType: "local_docker", wantSlug: "feature-y"},
		{executorType: "remote_docker", wantSlug: "feature-y"},
		{executorType: "sprites", wantSlug: "feature-y"},
		{executorType: "local", wantSlug: ""},
	}

	for _, tc := range cases {
		t.Run(tc.executorType, func(t *testing.T) {
			repo := newMockRepository()
			repo.repositories["repo-1"] = &models.Repository{
				ID:            "repo-1",
				LocalPath:     "/tmp/repo",
				Provider:      "github",
				ProviderOwner: "kdlbs",
				ProviderName:  "kandev",
			}
			repo.tasks["task-1"] = &models.Task{ID: "task-1"}
			repo.taskRepositories["task-repo-1"] = &models.TaskRepository{
				ID:             "task-repo-1",
				TaskID:         "task-1",
				RepositoryID:   "repo-1",
				BaseBranch:     "release/x",
				CheckoutBranch: "feature/y",
			}
			session := &models.TaskSession{ID: "sess-1", TaskID: "task-1", RepositoryID: "repo-1", BaseBranch: "release/x"}
			exec := newTestExecutor(t, &mockAgentManager{}, repo)
			req := &LaunchAgentRequest{TaskID: "task-1", SessionID: "sess-1", ExecutorType: tc.executorType, WorkspaceReuseRequired: true}

			if _, err := exec.applyResumeRepoConfig(context.Background(), &v1.Task{ID: "task-1"}, session, req, nil); err != nil {
				t.Fatalf("applyResumeRepoConfig: %v", err)
			}
			if req.BranchIdentitySlug != tc.wantSlug {
				t.Fatalf("BranchIdentitySlug = %q, want %q", req.BranchIdentitySlug, tc.wantSlug)
			}
			if req.CheckoutBranch != "" {
				t.Fatalf("CheckoutBranch = %q, want empty (identity only, no re-checkout)", req.CheckoutBranch)
			}
		})
	}
}
