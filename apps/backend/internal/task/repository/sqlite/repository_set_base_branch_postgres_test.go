package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestPostgresRepositorySetBaseBranchMigrationPreservesItems(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	ctx := context.Background()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-pg-base", Name: "ws-pg-base"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-pg-base", WorkspaceID: "ws-pg-base", Name: "repo-pg-base",
		SourceType: "local", LocalPath: "/tmp/repo-pg-base",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	set := &models.RepositorySet{WorkspaceID: "ws-pg-base", Name: "Legacy base"}
	if err := repo.CreateRepositorySet(ctx, set); err != nil {
		t.Fatalf("CreateRepositorySet: %v", err)
	}
	if _, err := repo.db.Exec(`DROP TABLE repository_set_items`); err != nil {
		t.Fatalf("drop current repository_set_items: %v", err)
	}
	if _, err := repo.db.Exec(`
		CREATE TABLE repository_set_items (
			id TEXT PRIMARY KEY,
			repository_set_id TEXT NOT NULL,
			repository_id TEXT NOT NULL,
			position INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (repository_set_id) REFERENCES repository_sets(id) ON DELETE CASCADE,
			FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE,
			UNIQUE(repository_set_id, repository_id)
		)
	`); err != nil {
		t.Fatalf("create legacy repository_set_items: %v", err)
	}
	now := time.Now().UTC()
	if _, err := repo.db.Exec(repo.db.Rebind(`
		INSERT INTO repository_set_items
			(id, repository_set_id, repository_id, position, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`), "item-pg-base", set.ID, "repo-pg-base", 0, now, now); err != nil {
		t.Fatalf("insert legacy repository-set item: %v", err)
	}

	if err := repo.runMigrations(context.Background()); err != nil {
		t.Fatalf("run base-branch migration: %v", err)
	}
	assertBaseBranchColumn := func(stage string) {
		var count int
		err := repo.db.Get(&count, repo.db.Rebind(`
			SELECT COUNT(*)
			FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?
		`), "repository_set_items", "base_branch")
		if err != nil {
			t.Fatalf("inspect base_branch column after %s migration: %v", stage, err)
		}
		if count != 1 {
			t.Fatalf("base_branch column count after %s migration = %d, want 1", stage, count)
		}
	}
	assertBaseBranchColumn("first")
	if err := repo.runMigrations(context.Background()); err != nil {
		t.Fatalf("replay base-branch migration: %v", err)
	}
	assertBaseBranchColumn("replayed")
	loaded, err := repo.GetRepositorySet(ctx, set.ID)
	if err != nil {
		t.Fatalf("GetRepositorySet after migration: %v", err)
	}
	if len(loaded.Items) != 1 || loaded.Items[0].BaseBranch != "" {
		t.Fatalf("migrated item = %+v, want one item with empty base", loaded.Items)
	}
}
