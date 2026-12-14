package sqlite

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestPersistTaskEnvironmentTransitionUntrackedResumeSelectsMatchingPlacement(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-untracked-placement")
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-untracked-placement", WorkspaceID: "workspace-untracked-placement", Title: "task",
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	env := &models.TaskEnvironment{
		ID: "env-untracked-placement", TaskID: "task-untracked-placement",
		ExecutorType: string(models.ExecutorTypeLocal), Status: models.TaskEnvironmentStatusReady,
		WorkspacePath: "/workspace",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	for _, row := range []*models.TaskEnvironmentRepo{
		{
			ID: "api-slot", TaskEnvironmentID: env.ID, RepositoryID: "repo",
			BranchSlug: "api-branch", WorkspaceRelativePath: "services/api", Position: 0,
		},
		{
			ID: "web-slot", TaskEnvironmentID: env.ID, RepositoryID: "repo",
			BranchSlug: "web-branch", WorkspaceRelativePath: "apps/web", Position: 1,
		},
	} {
		if err := repo.CreateTaskEnvironmentRepo(ctx, row); err != nil {
			t.Fatalf("CreateTaskEnvironmentRepo %s: %v", row.ID, err)
		}
	}

	for _, expected := range []struct {
		id     string
		branch string
		path   string
	}{
		{id: "api-slot", branch: "api-branch", path: "services/api"},
		{id: "web-slot", branch: "web-branch", path: "apps/web"},
	} {
		if err := repo.PersistTaskEnvironmentTransition(ctx, env, []*models.TaskEnvironmentRepo{{
			RepositoryID: "repo", WorkspaceRelativePath: expected.path,
		}}, false); err != nil {
			t.Fatalf("PersistTaskEnvironmentTransition %s: %v", expected.id, err)
		}
		rows, err := repo.ListTaskEnvironmentRepos(ctx, env.ID)
		if err != nil {
			t.Fatalf("ListTaskEnvironmentRepos %s: %v", expected.id, err)
		}
		if len(rows) != 2 {
			t.Fatalf("inventory after %s = %#v, want both original placement rows", expected.id, rows)
		}
		byID := make(map[string]*models.TaskEnvironmentRepo, len(rows))
		for _, row := range rows {
			byID[row.ID] = row
		}
		slot := byID[expected.id]
		if slot == nil || slot.BranchSlug != expected.branch ||
			slot.WorkspaceRelativePath != expected.path {
			t.Fatalf("slot after %s = %#v, want its original identity retained", expected.id, slot)
		}
	}
}

func TestPersistTaskEnvironmentTransitionUntrackedResumeInsertsUnmatchedPlacement(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-untracked-unmatched")
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-untracked-unmatched", WorkspaceID: "workspace-untracked-unmatched", Title: "task",
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	env := &models.TaskEnvironment{
		ID: "env-untracked-unmatched", TaskID: "task-untracked-unmatched",
		ExecutorType: string(models.ExecutorTypeLocal), Status: models.TaskEnvironmentStatusReady,
		WorkspacePath: "/workspace",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		ID: "api-slot", TaskEnvironmentID: env.ID, RepositoryID: "repo",
		BranchSlug: "api-branch", WorkspaceRelativePath: "services/api", Position: 0,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironmentRepo: %v", err)
	}

	if err := repo.PersistTaskEnvironmentTransition(ctx, env, []*models.TaskEnvironmentRepo{
		{RepositoryID: "repo", WorkspaceRelativePath: "services/api", Position: 0},
		{RepositoryID: "repo", WorkspaceRelativePath: "apps/web", Position: 1},
	}, false); err != nil {
		t.Fatalf("PersistTaskEnvironmentTransition: %v", err)
	}
	rows, err := repo.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil {
		t.Fatalf("ListTaskEnvironmentRepos: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("inventory = %#v, want the matched slot plus an inserted unmatched placement", rows)
	}
	byID := make(map[string]*models.TaskEnvironmentRepo, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	api := byID["api-slot"]
	if api == nil || api.BranchSlug != "api-branch" || api.WorkspaceRelativePath != "services/api" {
		t.Fatalf("matched slot = %#v, want its original placement retained", api)
	}
	inserted := rows[0]
	if inserted.ID == "api-slot" {
		inserted = rows[1]
	}
	if inserted.ID == "api-slot" || inserted.WorkspaceRelativePath != "apps/web" || inserted.BranchSlug != "" {
		t.Fatalf("inserted slot = %#v, want a new untracked row for the unmatched placement", inserted)
	}
}
