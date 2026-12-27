package service

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestServiceListRepositoriesFlagsRegisteredLinkedWorktreesFromKandevRoots(t *testing.T) {
	isolateGitEnvForTest(t)
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const workspaceID = "ws-picker-linked-worktree"
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "Workspace"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	root := canonicalTempDir(t)
	cloneRoot := filepath.Join(root, "managed-clones")
	kandevOrigin := filepath.Join(cloneRoot, "_providers", "origin")
	kandevLinked := filepath.Join(root, "kandev-linked-worktree")
	developerOrigin := filepath.Join(root, "developer-origin")
	developerLinked := filepath.Join(root, "developer-linked-worktree")
	initRealGitRepo(t, kandevOrigin)
	initRealGitRepo(t, developerOrigin)
	for _, worktree := range []struct {
		origin string
		path   string
		branch string
	}{
		{origin: kandevOrigin, path: kandevLinked, branch: "kandev-linked"},
		{origin: developerOrigin, path: developerLinked, branch: "developer-linked"},
	} {
		cmd := exec.Command("git", "worktree", "add", "-b", worktree.branch, worktree.path, "main")
		cmd.Dir = worktree.origin
		cmd.Env = isolatedGitEnv()
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git worktree add %s: %v: %s", worktree.branch, err, output)
		}
	}
	svc.SetRepoCloneLocation(stubCloneLocation{path: cloneRoot})

	for _, row := range []struct {
		id   string
		path string
	}{
		{id: "repo-kandev-linked", path: kandevLinked},
		{id: "repo-developer-linked", path: developerLinked},
	} {
		if err := repo.CreateRepository(ctx, &models.Repository{
			ID:          row.id,
			WorkspaceID: workspaceID,
			Name:        row.id,
			SourceType:  sourceTypeLocal,
			LocalPath:   canonicalRepoTestPath(t, row.path),
		}); err != nil {
			t.Fatalf("CreateRepository(%s): %v", row.id, err)
		}
	}

	repositories, err := svc.ListRepositories(ctx, workspaceID)
	if err != nil {
		t.Fatalf("ListRepositories: %v", err)
	}
	byID := make(map[string]*models.Repository, len(repositories))
	for _, repository := range repositories {
		byID[repository.ID] = repository
	}
	if repository := byID["repo-kandev-linked"]; repository == nil || !repository.TaskWorktree || repository.ManagedClone {
		t.Fatalf("kandev linked worktree flags = %+v, want task_worktree only", repository)
	}
	if repository := byID["repo-developer-linked"]; repository == nil || repository.TaskWorktree || repository.ManagedClone {
		t.Fatalf("developer linked worktree flags = %+v, want neither flag", repository)
	}
}
