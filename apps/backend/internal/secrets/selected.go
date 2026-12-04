package secrets

import (
	"context"
	"errors"
	"strings"
)

// RevealSelected resolves a selected credential reference using its stored
// scope. A workspace-scoped reference requires the authorized workspace;
// global references use the global path. The helper keeps the same actor and
// scope checks on every launch and resume path.
func RevealSelected(ctx context.Context, store SecretStore, id, workspaceID string) (string, error) {
	if store == nil {
		return "", errors.New("secret store is unavailable")
	}
	if strings.TrimSpace(id) == "" {
		return "", errors.New("secret reference is required")
	}
	scoped, ok := store.(ScopedSecretStore)
	if !ok {
		if err := ValidateGlobalReference(ctx, store, id); err != nil {
			return "", err
		}
		return store.Reveal(ctx, id)
	}
	if strings.TrimSpace(workspaceID) == "" {
		return scoped.RevealGlobal(ctx, id)
	}
	secret, err := scoped.GetForWorkspace(ctx, id, workspaceID)
	if err != nil {
		return "", err
	}
	if secret.Scope == ScopeWorkspace {
		return scoped.RevealForWorkspace(ctx, id, workspaceID)
	}
	return scoped.RevealGlobal(ctx, id)
}
