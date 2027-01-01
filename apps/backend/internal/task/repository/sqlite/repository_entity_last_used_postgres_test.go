package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

// @covers AC-TASKS-REPO-PICKER-RANKING-003.3
func TestListRepositoriesAttachesNewestWorkspaceTaskUsePostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("initialize postgres repository: %v", err)
	}
	ctx := context.Background()
	workspaceID := "ws-repository-last-used-pg"
	seedWorkspace(t, repo, workspaceID)
	for _, repository := range []*models.Repository{
		{ID: "repo-last-used-pg", WorkspaceID: workspaceID, Name: "Used"},
		{ID: "repo-never-used-pg", WorkspaceID: workspaceID, Name: "Unused"},
	} {
		if err := repo.CreateRepository(ctx, repository); err != nil {
			t.Fatalf("create repository %s: %v", repository.ID, err)
		}
	}

	oldUse := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	newestUse := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for _, task := range []struct {
		id string
		at time.Time
	}{
		{id: "task-last-used-old-pg", at: oldUse},
		{id: "task-last-used-new-pg", at: newestUse},
	} {
		if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
			INSERT INTO tasks (id, workspace_id, title, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)
		`), task.id, workspaceID, task.id, task.at, task.at); err != nil {
			t.Fatalf("insert task %s: %v", task.id, err)
		}
		if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
			INSERT INTO task_repositories (id, task_id, repository_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)
		`), task.id+"-link", task.id, "repo-last-used-pg", task.at, task.at); err != nil {
			t.Fatalf("insert task repository %s: %v", task.id, err)
		}
	}

	repositories, err := repo.ListRepositories(ctx, workspaceID)
	if err != nil {
		t.Fatalf("list repositories: %v", err)
	}
	byID := make(map[string]*models.Repository, len(repositories))
	for _, repository := range repositories {
		byID[repository.ID] = repository
	}
	usedRepository := byID["repo-last-used-pg"]
	if usedRepository == nil || usedRepository.LastUsedAt == nil || !usedRepository.LastUsedAt.Equal(newestUse) {
		var got *time.Time
		if usedRepository != nil {
			got = usedRepository.LastUsedAt
		}
		t.Fatalf("last used = %v, want %s", got, newestUse)
	}
	unusedRepository := byID["repo-never-used-pg"]
	if unusedRepository == nil {
		t.Fatal("unused repository missing from list")
	}
	if got := unusedRepository.LastUsedAt; got != nil {
		t.Fatalf("unused repository last used = %s, want nil", got)
	}
}
