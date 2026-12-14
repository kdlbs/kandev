package state

import (
	"context"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kdlbs/kandev/apps/backend/internal/db"
)

func newSourceIssueLinkStore(t *testing.T) (*CommandStore, *db.Pool) {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	pool := db.NewPool(conn, conn)
	store, err := NewCommandStore(pool)
	if err != nil {
		t.Fatalf("NewCommandStore: %v", err)
	}
	if _, err := conn.Exec(`
		CREATE TABLE IF NOT EXISTS tasks (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
	`); err != nil {
		t.Fatalf("create tasks: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO tasks (id, workspace_id, updated_at) VALUES ('task-1', 'workspace-1', ?)`,
		sourceIssueLinkTaskTime); err != nil {
		t.Fatalf("insert task: %v", err)
	}
	return store, pool
}

const sourceIssueLinkTaskTime = "2026-11-30T10:00:00Z"

func sourceIssueLinkFixture() SourceIssueLink {
	return SourceIssueLink{
		WorkspaceID: "workspace-1", TaskID: "task-1", Provider: "acme",
		InstallationID: "installation-1", SourceID: "issue-7",
		SourceURL: "https://tracker.example/issues/7",
	}
}

func TestCommandStoreSourceIssueLink(t *testing.T) {
	ctx := context.Background()
	store, _ := newSourceIssueLinkStore(t)

	created, replayed, err := store.LinkTaskSourceIssue(ctx, sourceIssueLinkFixture(), sourceIssueLinkTaskTime)
	if err != nil {
		t.Fatalf("first link: %v", err)
	}
	if replayed || created.Provider != "acme" || created.SourceID != "issue-7" {
		t.Fatalf("created = %+v replayed=%v", created, replayed)
	}
	if created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("link timestamps = %+v", created)
	}

	repeated, replayed, err := store.LinkTaskSourceIssue(ctx, sourceIssueLinkFixture(), sourceIssueLinkTaskTime)
	if err != nil || !replayed {
		t.Fatalf("identical replay: replayed=%v err=%v", replayed, err)
	}
	if repeated.CreatedAt != created.CreatedAt || repeated.UpdatedAt != created.UpdatedAt {
		t.Fatalf("identical replay changed timestamps: %+v vs %+v", repeated, created)
	}

	conflict := sourceIssueLinkFixture()
	conflict.SourceID = "issue-8"
	if _, _, err := store.LinkTaskSourceIssue(ctx, conflict, sourceIssueLinkTaskTime); !errors.Is(err, ErrSourceIssueLinkConflict) {
		t.Fatalf("conflicting link error = %v, want conflict", err)
	}

	foreign := sourceIssueLinkFixture()
	foreign.WorkspaceID = "workspace-2"
	if _, _, err := store.LinkTaskSourceIssue(ctx, foreign, sourceIssueLinkTaskTime); !errors.Is(err, ErrSourceIssueLinkTaskNotFound) {
		t.Fatalf("foreign workspace link error = %v, want task not found", err)
	}

	stale := sourceIssueLinkFixture()
	stale.SourceID = "issue-9"
	if _, _, err := store.LinkTaskSourceIssue(ctx, stale, "2026-11-30T11:00:00Z"); !errors.Is(err, ErrSourceIssueLinkStale) {
		t.Fatalf("stale task version error = %v, want stale", err)
	}

	got, err := store.GetTaskSourceIssueLink(ctx, "workspace-1", "task-1")
	if err != nil || got.SourceID != "issue-7" {
		t.Fatalf("GetTaskSourceIssueLink = %+v err=%v", got, err)
	}
	if _, err := store.GetTaskSourceIssueLink(ctx, "workspace-2", "task-1"); !errors.Is(err, ErrSourceIssueLinkNotFound) {
		t.Fatalf("foreign workspace read error = %v", err)
	}

	if err := store.DeleteTaskSourceIssueLink(ctx, "workspace-1", "task-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.GetTaskSourceIssueLink(ctx, "workspace-1", "task-1"); !errors.Is(err, ErrSourceIssueLinkNotFound) {
		t.Fatalf("read after delete error = %v", err)
	}
}

func TestCommandStoreSourceIssueLinkSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	store, pool := newSourceIssueLinkStore(t)
	if _, _, err := store.LinkTaskSourceIssue(ctx, sourceIssueLinkFixture(), sourceIssueLinkTaskTime); err != nil {
		t.Fatalf("link: %v", err)
	}
	// NewCommandStore re-runs schema initialization against the same database.
	reopened, err := NewCommandStore(pool)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := reopened.GetTaskSourceIssueLink(ctx, "workspace-1", "task-1")
	if err != nil || got.SourceID != "issue-7" {
		t.Fatalf("link after reopen = %+v err=%v", got, err)
	}
}
