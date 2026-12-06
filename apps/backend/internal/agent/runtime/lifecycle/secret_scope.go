package lifecycle

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/secrets"
)

// runtimeSecretContext returns the caller context for the lifecycle manager's
// own runtime secrets. They belong to the runtime, not to the user who
// launched it, so they are written unowned and read, updated and deleted
// without per-user scoping. Who may resume a session is decided by the API
// layer.
func runtimeSecretContext(ctx context.Context) context.Context {
	return authn.WithIdentity(ctx, authn.Identity{Synthetic: true})
}

func revealGlobalSecret(ctx context.Context, store secrets.SecretStore, id string) (string, error) {
	if store == nil {
		return "", errors.New("secret store unavailable")
	}
	if scoped, ok := store.(secrets.ScopedSecretStore); ok {
		return scoped.RevealGlobal(ctx, id)
	}
	secret, err := store.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if secret == nil {
		return "", errors.New("secret is unavailable")
	}
	if secret.Scope != "" && secret.Scope != secrets.ScopeGlobal {
		return "", errors.New("secret reference must use the global scope")
	}
	return store.Reveal(ctx, id)
}

// revealSelectedAuthSecret resolves a selected authentication method secret
// using its stored scope.
func revealSelectedAuthSecret(
	ctx context.Context,
	store secrets.SecretStore,
	id, workspaceID string,
) (string, error) {
	return secrets.RevealSelected(ctx, store, id, workspaceID)
}
