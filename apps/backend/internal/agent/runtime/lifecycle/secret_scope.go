package lifecycle

import (
	"context"

	"github.com/kandev/kandev/internal/secrets"
)

func revealGlobalSecret(ctx context.Context, store secrets.SecretStore, id string) (string, error) {
	if scoped, ok := store.(secrets.ScopedSecretStore); ok {
		return scoped.RevealGlobal(ctx, id)
	}
	return store.Reveal(ctx, id)
}

// revealSelectedAuthSecret resolves a selected authentication method secret
// using its stored scope. A Workspace binding requires the task's authorized
// workspace; every other binding stays on the global path.
func revealSelectedAuthSecret(
	ctx context.Context,
	store secrets.SecretStore,
	id, workspaceID string,
) (string, error) {
	scoped, ok := store.(secrets.ScopedSecretStore)
	if !ok {
		return revealGlobalSecret(ctx, store, id)
	}
	if workspaceID == "" {
		return scoped.RevealGlobal(ctx, id)
	}
	secret, err := scoped.GetForWorkspace(ctx, id, workspaceID)
	if err != nil {
		return "", err
	}
	if secret.Scope == secrets.ScopeWorkspace {
		return scoped.RevealForWorkspace(ctx, id, workspaceID)
	}
	return scoped.RevealGlobal(ctx, id)
}
