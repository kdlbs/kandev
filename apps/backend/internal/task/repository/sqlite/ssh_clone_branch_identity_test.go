package sqlite

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
)

func TestCompareAndSetSSHCloneBranchIdentity(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForEntityTests(t)
	env, row := seedSSHCloneIdentityFixture(t, repo, "main", models.TaskEnvironmentRepoStatusActive, "", "")

	updated, err := repo.CompareAndSetSSHCloneBranchIdentity(ctx, env.ID, row.ID, row.RepositoryID, row.WorkspaceRelativePath, "main", "feature-review")
	if err != nil || !updated {
		t.Fatalf("CompareAndSetSSHCloneBranchIdentity() = %t, %v; want true, nil", updated, err)
	}
	updated, err = repo.CompareAndSetSSHCloneBranchIdentity(ctx, env.ID, row.ID, row.RepositoryID, row.WorkspaceRelativePath, "main", "feature-replayed")
	if err != nil || updated {
		t.Fatalf("stale CompareAndSetSSHCloneBranchIdentity() = %t, %v; want false, nil", updated, err)
	}

	rows, err := repo.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("ListTaskEnvironmentRepos() = %#v, %v", rows, err)
	}
	if rows[0].BranchSlug != "feature-review" {
		t.Fatalf("branch slug = %q, want feature-review", rows[0].BranchSlug)
	}
}

func TestCompareAndSetSSHCloneBranchIdentityRespectsRecoveryClaim(t *testing.T) {
	repo := newRepoForEntityTests(t)
	env, row := seedSSHCloneIdentityFixture(t, repo, "main", models.TaskEnvironmentRepoStatusActive, "", "")
	ctx := context.Background()
	claim, err := repo.AcquireTaskEnvironmentRecoveryClaim(ctx, models.TaskEnvironmentRecoveryClaimRequest{
		TaskEnvironmentID: env.ID, OwnerTaskID: env.TaskID, OwnershipGeneration: env.OwnershipGeneration,
		SessionID: "session-ssh-identity", OperationID: "operation-ssh-identity",
		ExecutorType: string(models.ExecutorTypeSSH),
	})
	if err != nil {
		t.Fatalf("AcquireTaskEnvironmentRecoveryClaim: %v", err)
	}
	t.Cleanup(func() { _ = repo.ReleaseTaskEnvironmentRecoveryClaim(ctx, claim) })

	updated, err := repo.CompareAndSetSSHCloneBranchIdentity(
		ctx, env.ID, row.ID, row.RepositoryID, row.WorkspaceRelativePath, "main", "feature-review",
	)
	if updated || !errors.Is(err, recoveryclaim.ErrBusy) {
		t.Fatalf("CompareAndSetSSHCloneBranchIdentity() = %t, %v; want false, ErrBusy", updated, err)
	}
	rows, err := repo.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil || len(rows) != 1 || rows[0].BranchSlug != "main" {
		t.Fatalf("active recovery claim changed inventory: rows=%+v err=%v", rows, err)
	}
}

func TestPostgresCompareAndSetSSHCloneBranchIdentity(t *testing.T) {
	if os.Getenv("KANDEV_TEST_POSTGRES_DSN") == "" {
		t.Skip("KANDEV_TEST_POSTGRES_DSN is not configured")
	}
	repo := openPostgresRepo(t)
	env, row := seedSSHCloneIdentityFixture(t, repo, "main", models.TaskEnvironmentRepoStatusActive, "", "")

	updated, err := repo.CompareAndSetSSHCloneBranchIdentity(
		context.Background(), env.ID, row.ID, row.RepositoryID, row.WorkspaceRelativePath, "main", "feature-review",
	)
	if err != nil || !updated {
		t.Fatalf("Postgres CompareAndSetSSHCloneBranchIdentity() = %t, %v; want true, nil", updated, err)
	}
	updated, err = repo.CompareAndSetSSHCloneBranchIdentity(
		context.Background(), env.ID, row.ID, row.RepositoryID, row.WorkspaceRelativePath, "main", "feature-replayed",
	)
	if err != nil || updated {
		t.Fatalf("stale Postgres compare-and-set = %t, %v; want false, nil", updated, err)
	}
	rows, err := repo.ListTaskEnvironmentRepos(context.Background(), env.ID)
	if err != nil || len(rows) != 1 || rows[0].BranchSlug != "feature-review" {
		t.Fatalf("Postgres canonical row = %+v, %v; want feature-review", rows, err)
	}
}

func TestCompareAndSetSSHCloneBranchIdentityGuardsRowIdentity(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       string
		worktreeID   string
		worktreePath string
		envID        string
		repositoryID string
		path         string
		expected     string
	}{
		{name: "failed row", status: "failed"},
		{name: "physical worktree", worktreeID: "worktree-1"},
		{name: "wrong environment", envID: "other-env"},
		{name: "wrong repository", repositoryID: "other-repo"},
		{name: "wrong path", path: "other"},
		{name: "stale branch", expected: "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newRepoForEntityTests(t)
			env, row := seedSSHCloneIdentityFixture(t, repo, "main", tc.status, tc.worktreeID, tc.worktreePath)
			envID, repositoryID, relativePath, expected := env.ID, row.RepositoryID, row.WorkspaceRelativePath, "main"
			if tc.envID != "" {
				envID = tc.envID
			}
			if tc.repositoryID != "" {
				repositoryID = tc.repositoryID
			}
			if tc.path != "" {
				relativePath = tc.path
			}
			if tc.expected != "" {
				expected = tc.expected
			}
			updated, err := repo.CompareAndSetSSHCloneBranchIdentity(
				context.Background(), envID, row.ID, repositoryID, relativePath, expected, "feature-review",
			)
			if err != nil || updated {
				t.Fatalf("CompareAndSetSSHCloneBranchIdentity() = %t, %v; want false, nil", updated, err)
			}
			rows, err := repo.ListTaskEnvironmentRepos(context.Background(), env.ID)
			if err != nil || len(rows) != 1 || rows[0].BranchSlug != "main" {
				t.Fatalf("guard changed row: rows=%+v err=%v", rows, err)
			}
		})
	}
}

func seedSSHCloneIdentityFixture(
	t *testing.T,
	repo *Repository,
	branchSlug, status, worktreeID, worktreePath string,
) (*models.TaskEnvironment, *models.TaskEnvironmentRepo) {
	t.Helper()
	ctx := context.Background()
	seedRepoBackedTask(t, repo, "workspace-ssh-identity", "task-ssh-identity")
	env := &models.TaskEnvironment{
		ID: "env-ssh-identity", TaskID: "task-ssh-identity",
		ExecutorType: string(models.ExecutorTypeSSH), Status: models.TaskEnvironmentStatusReady,
		WorkspacePath: "/remote/tasks/ssh-identity",
		Repos: []*models.TaskEnvironmentRepo{{
			ID: "slot-ssh-identity", RepositoryID: "task-ssh-identity-repo",
			BranchSlug: branchSlug, Status: status,
			WorktreeID: worktreeID, WorktreePath: worktreePath,
			WorktreeOrigin: models.WorktreeOriginKandev,
		}},
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	rows, err := repo.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("ListTaskEnvironmentRepos() = %#v, %v", rows, err)
	}
	return env, rows[0]
}
