package secrets

import (
	"context"
	"errors"
	"testing"
)

func TestUserVisibleStoreHidesPluginVaultNamespace(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()
	internalID := "plugin:kandev-plugin-oidc:config:client_secret"
	internal := &SecretWithValue{Secret: Secret{ID: internalID, Name: "plugin secret"}, Value: "plugin-secret"}
	visible := &SecretWithValue{Secret: Secret{ID: "user-secret", Name: "user secret"}, Value: "user-value"}
	for _, secret := range []*SecretWithValue{internal, visible} {
		if err := store.Create(ctx, secret); err != nil {
			t.Fatalf("create %s: %v", secret.ID, err)
		}
	}
	if !IsInternalID(internalID) {
		t.Fatalf("plugin vault id %q must be internal", internalID)
	}
	wrapped := NewUserVisibleStore(store)
	items, err := wrapped.List(ctx)
	if err != nil || len(items) != 1 || items[0].ID != visible.ID {
		t.Fatalf("visible secrets = %+v err=%v, want only %q", items, err, visible.ID)
	}
	for _, operation := range []func() error{
		func() error { _, err := wrapped.Get(ctx, internalID); return err },
		func() error { _, err := wrapped.Reveal(ctx, internalID); return err },
		func() error { return wrapped.Update(ctx, internalID, &UpdateSecretRequest{}) },
		func() error { return wrapped.Delete(ctx, internalID) },
	} {
		if err := operation(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("plugin vault operation error = %v, want not found", err)
		}
	}
	if got, err := store.Reveal(ctx, internalID); err != nil || got != "plugin-secret" {
		t.Fatalf("raw plugin vault reveal = %q err=%v", got, err)
	}
}
