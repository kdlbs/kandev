package service

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
	_ "github.com/mattn/go-sqlite3"
)

func TestServiceRepositoryRecentUseBoundsSuppressesNoopsAndFiltersWorkspaces(t *testing.T) {
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	repo, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("create user repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	eventBus := &casEventBus{}
	svc := newCASService(repo, eventBus)
	svc.SetSidebarWorkspaceAccess(func(context.Context) ([]string, error) {
		return []string{"workspace-visible"}, nil
	})

	input := make([]string, 30)
	for index := range input {
		input[index] = fmt.Sprintf("repository-%02d", index)
	}
	record, err := svc.RecordRepositoryRecentUse(t.Context(), "workspace-visible", input)
	if err != nil {
		t.Fatalf("record repository recent use: %v", err)
	}
	if len(record.RepositoryIDs) != models.RepositoryRecentUseMaxRepositories {
		t.Fatalf("record has %d IDs, want maximum %d", len(record.RepositoryIDs), models.RepositoryRecentUseMaxRepositories)
	}
	if eventBus.count() != 1 {
		t.Fatalf("published events = %d, want one", eventBus.count())
	}
	noOp, err := svc.RecordRepositoryRecentUse(t.Context(), "workspace-visible", input[:3])
	if err != nil {
		t.Fatalf("replay repository recent use: %v", err)
	}
	if noOp.Revision != record.Revision || eventBus.count() != 1 {
		t.Fatalf("replayed record revision = %d, events = %d; want unchanged revision %d and one event", noOp.Revision, eventBus.count(), record.Revision)
	}
	if _, err := svc.RecordRepositoryRecentUse(t.Context(), "workspace-hidden", []string{"hidden-repo"}); err != nil {
		t.Fatalf("record hidden workspace history: %v", err)
	}
	visible, err := svc.GetRepositoryRecentUse(t.Context())
	if err != nil {
		t.Fatalf("get repository recent use: %v", err)
	}
	if len(visible) != 1 || visible[0].WorkspaceID != "workspace-visible" {
		t.Fatalf("visible histories = %+v, want only accessible workspace", visible)
	}
	if len(eventBus.events) != 2 {
		t.Fatalf("published events = %d, want one per workspace write", len(eventBus.events))
	}
	payload, ok := eventBus.events[0].Data.(map[string]interface{})
	if !ok || payload["user_id"] != userstore.DefaultUserID {
		t.Fatalf("event routing payload = %#v, want owning user id", eventBus.events[0].Data)
	}
	if !reflect.DeepEqual(payload["repository_ids"], record.RepositoryIDs) {
		t.Fatalf("event repository_ids = %#v, want persisted IDs", payload["repository_ids"])
	}
}

type conflictRepository struct {
	userstore.Repository
	userstore.RepositoryRecentUseRepository
	conflictOnce bool
	record       *models.RepositoryRecentUse
}

func (r *conflictRepository) GetRepositoryRecentUse(context.Context, string, string) (*models.RepositoryRecentUse, error) {
	if r.record == nil {
		return nil, sql.ErrNoRows
	}
	copy := *r.record
	copy.RepositoryIDs = append([]string(nil), r.record.RepositoryIDs...)
	return &copy, nil
}

func (r *conflictRepository) ListRepositoryRecentUse(context.Context, string) ([]*models.RepositoryRecentUse, error) {
	return nil, nil
}

func (r *conflictRepository) UpsertRepositoryRecentUse(_ context.Context, record *models.RepositoryRecentUse, expectedRevision int64) (*models.RepositoryRecentUse, error) {
	if r.conflictOnce {
		r.conflictOnce = false
		return nil, userstore.ErrRepositoryRecentUseRevisionConflict
	}
	if r.record != nil && r.record.Revision != expectedRevision {
		return nil, userstore.ErrRepositoryRecentUseRevisionConflict
	}
	copy := *record
	copy.RepositoryIDs = append([]string(nil), record.RepositoryIDs...)
	r.record = &copy
	return &copy, nil
}

func (r *conflictRepository) DeleteRepositoryRecentUseByWorkspace(context.Context, string) error {
	return nil
}

func TestServiceRepositoryRecentUseRetriesRevisionConflict(t *testing.T) {
	repo := &conflictRepository{conflictOnce: true}
	eventBus := &casEventBus{}
	svc := newCASService(repo, eventBus)
	updated, err := svc.RecordRepositoryRecentUse(t.Context(), "workspace-a", []string{"repo-a"})
	if err != nil {
		t.Fatalf("record after revision conflict: %v", err)
	}
	if updated.Revision != 1 || !reflect.DeepEqual(updated.RepositoryIDs, []string{"repo-a"}) {
		t.Fatalf("updated record = %+v, want revision 1 with repo-a", updated)
	}
	if eventBus.count() != 1 {
		t.Fatalf("published events = %d, want one after successful retry", eventBus.count())
	}
}
