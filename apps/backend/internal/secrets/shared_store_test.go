package secrets

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
)

func TestPersonalQueriesExcludeWorkspaceOwnedRows(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner"})
	shared := &SecretWithValue{
		Secret: Secret{Name: "TEAM_KEY", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "team-value",
	}
	if err := store.CreateShared(ctx, shared); err != nil {
		t.Fatalf("create shared: %v", err)
	}

	if _, err := store.Get(ctx, shared.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v, want ErrNotFound", err)
	}
	if _, err := store.Reveal(ctx, shared.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Reveal = %v, want ErrNotFound", err)
	}
	if _, err := store.GetForWorkspace(ctx, shared.ID, "ws-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetForWorkspace = %v, want ErrNotFound", err)
	}
	if _, err := store.RevealForWorkspace(ctx, shared.ID, "ws-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevealForWorkspace = %v, want ErrNotFound", err)
	}
	if err := store.Update(ctx, shared.ID, &UpdateSecretRequest{Name: stringPtr("hijacked")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update = %v, want ErrNotFound", err)
	}
	if err := store.Delete(ctx, shared.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete = %v, want ErrNotFound", err)
	}
	tx, err := store.db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	copyErr := store.CopyCredentialTx(ctx, tx, shared.ID, "copied-shared")
	if rollbackErr := tx.Rollback(); rollbackErr != nil {
		t.Fatalf("rollback: %v", rollbackErr)
	}
	if !errors.Is(copyErr, ErrNotFound) {
		t.Fatalf("CopyCredentialTx = %v, want ErrNotFound", copyErr)
	}
	items, err := store.ListScoped(ctx, SecretListOptions{Scope: ScopeWorkspace, WorkspaceID: "ws-1"})
	if err != nil || len(items) != 0 {
		t.Fatalf("personal ListScoped = %+v, %v", items, err)
	}

	stored, err := store.GetShared(ctx, shared.ID, "ws-1")
	if err != nil {
		t.Fatalf("shared row was changed by personal paths: %v", err)
	}
	if stored.Name != "TEAM_KEY" {
		t.Fatalf("name = %q", stored.Name)
	}
	value, err := store.RevealShared(ctx, shared.ID, "ws-1")
	if err != nil || value != "team-value" {
		t.Fatalf("RevealShared = %q, %v", value, err)
	}
}

func TestGetBindableForWorkspaceAcceptsShared(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()
	shared := &SecretWithValue{
		Secret: Secret{Name: "TEAM_KEY", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "team-value",
	}
	if err := store.CreateShared(ctx, shared); err != nil {
		t.Fatalf("create shared: %v", err)
	}
	secret, err := store.GetBindableForWorkspace(ctx, shared.ID, "ws-1")
	if err != nil || secret.OwnerKind != OwnerKindWorkspace {
		t.Fatalf("bindable = %+v, %v", secret, err)
	}
	if _, err := store.GetBindableForWorkspace(ctx, shared.ID, "ws-2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong workspace = %v, want ErrNotFound", err)
	}
}

func TestUpdateSharedPreservesOmittedColumns(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()
	shared := &SecretWithValue{
		Secret: Secret{Name: "initial", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "initial-value",
	}
	if err := store.CreateShared(ctx, shared); err != nil {
		t.Fatalf("create shared: %v", err)
	}
	p := UsePolicyCollaborators
	if err := store.UpdateShared(ctx, shared.ID, "ws-1", &UpdateSecretRequest{Name: stringPtr("concurrent"), UsePolicy: &p}); err != nil {
		t.Fatalf("prepare concurrent change: %v", err)
	}
	if err := store.UpdateShared(ctx, shared.ID, "ws-1", &UpdateSecretRequest{Value: stringPtr("rotated")}); err != nil {
		t.Fatalf("value-only update: %v", err)
	}
	stored, err := store.GetShared(ctx, shared.ID, "ws-1")
	if err != nil {
		t.Fatalf("get shared: %v", err)
	}
	if stored.Name != "concurrent" || stored.UsePolicy != UsePolicyCollaborators {
		t.Fatalf("omitted columns changed: %+v", stored)
	}
}

func TestDeleteSharedKeepsUsageRows(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()
	shared := &SecretWithValue{
		Secret: Secret{Name: "TEAM_KEY", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "team-value",
	}
	if err := store.CreateShared(ctx, shared); err != nil {
		t.Fatalf("create shared: %v", err)
	}
	if err := store.InsertSharedSecretUse(ctx, &SharedSecretUse{
		SecretID: shared.ID, WorkspaceID: "ws-1", TaskID: "task-1", EnvKey: "TEAM_KEY",
	}); err != nil {
		t.Fatalf("insert use: %v", err)
	}
	if err := store.DeleteShared(ctx, shared.ID, "ws-1"); err != nil {
		t.Fatalf("delete shared: %v", err)
	}
	if got := usageCount(t, store, shared.ID); got != 1 {
		t.Fatalf("usage rows = %d, want 1", got)
	}
}

func TestDeleteWorkspaceRemovesSharedSecretUsageRows(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()
	shared := &SecretWithValue{
		Secret: Secret{Name: "TEAM_KEY", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "team-value",
	}
	if err := store.CreateShared(ctx, shared); err != nil {
		t.Fatalf("create shared: %v", err)
	}
	if err := store.InsertSharedSecretUse(ctx, &SharedSecretUse{
		SecretID: shared.ID, WorkspaceID: "ws-1", TaskID: "task-1", EnvKey: "TEAM_KEY",
	}); err != nil {
		t.Fatalf("insert use: %v", err)
	}
	if err := store.DeleteWorkspaceSecrets(ctx, "ws-1"); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}
	if got := usageCount(t, store, shared.ID); got != 0 {
		t.Fatalf("usage rows = %d, want 0", got)
	}
}
