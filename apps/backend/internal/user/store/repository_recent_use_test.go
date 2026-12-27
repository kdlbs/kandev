package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/user/models"
	_ "github.com/mattn/go-sqlite3"
)

func TestSQLiteRepositoryCreatesRepositoryRecentUseTable(t *testing.T) {
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	repo, cleanup, err := Provide(conn, conn)
	if err != nil {
		t.Fatalf("create repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })

	var tableName string
	err = conn.GetContext(context.Background(), &tableName, `
		SELECT name FROM sqlite_master
		WHERE type = 'table' AND name = 'user_repository_recent_use'
	`)
	if err != nil {
		t.Fatalf("find repository recent-use table: %v", err)
	}
	if tableName != "user_repository_recent_use" {
		t.Fatalf("table name = %q, want repository recent-use table", tableName)
	}

	ctx := context.Background()
	first := &models.RepositoryRecentUse{
		UserID: DefaultUserID, WorkspaceID: "workspace-a", RepositoryIDs: []string{"repo-a", "repo-b"},
		Revision: 1, UpdatedAt: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC),
	}
	created, err := repo.UpsertRepositoryRecentUse(ctx, first, 0)
	if err != nil {
		t.Fatalf("insert repository recent-use record: %v", err)
	}
	if created.Revision != 1 || len(created.RepositoryIDs) != 2 || created.RepositoryIDs[0] != "repo-a" {
		t.Fatalf("created record = %+v, want workspace-a revision 1", created)
	}
	if _, err := repo.UpsertRepositoryRecentUse(ctx, &models.RepositoryRecentUse{
		UserID: DefaultUserID, WorkspaceID: "workspace-a", RepositoryIDs: []string{"repo-c"}, Revision: 1,
	}, 0); !errors.Is(err, ErrRepositoryRecentUseRevisionConflict) {
		t.Fatalf("stale upsert error = %v, want revision conflict", err)
	}
	updated, err := repo.UpsertRepositoryRecentUse(ctx, &models.RepositoryRecentUse{
		UserID: DefaultUserID, WorkspaceID: "workspace-a", RepositoryIDs: []string{"repo-c"}, Revision: 2,
	}, 1)
	if err != nil {
		t.Fatalf("conditional repository recent-use update: %v", err)
	}
	if updated.Revision != 2 || len(updated.RepositoryIDs) != 1 || updated.RepositoryIDs[0] != "repo-c" {
		t.Fatalf("updated record = %+v, want repo-c revision 2", updated)
	}
	if _, err := repo.UpsertRepositoryRecentUse(ctx, &models.RepositoryRecentUse{
		UserID: DefaultUserID, WorkspaceID: "workspace-b", RepositoryIDs: []string{"repo-other"}, Revision: 1,
	}, 0); err != nil {
		t.Fatalf("insert separate workspace history: %v", err)
	}
	listed, err := repo.ListRepositoryRecentUse(ctx, DefaultUserID)
	if err != nil {
		t.Fatalf("list repository recent-use records: %v", err)
	}
	if len(listed) != 2 || listed[0].WorkspaceID != "workspace-a" || listed[1].WorkspaceID != "workspace-b" {
		t.Fatalf("listed records = %+v, want isolated workspace rows", listed)
	}
	if err := repo.DeleteRepositoryRecentUseByWorkspace(ctx, "workspace-a"); err != nil {
		t.Fatalf("delete workspace recent-use records: %v", err)
	}
	if _, err := repo.GetRepositoryRecentUse(ctx, DefaultUserID, "workspace-a"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted workspace record error = %v, want sql.ErrNoRows", err)
	}
}
