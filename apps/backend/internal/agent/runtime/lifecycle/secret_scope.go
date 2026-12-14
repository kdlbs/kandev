package lifecycle

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

// runtimeSecretContext is used only after runtimeSecretRef verifies ownership
// and purpose. The store leaves these credentials independent of user ownership.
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
	id, workspaceID, envKey string,
) (string, error) {
	if secrets.IsOrgSecretID(id) {
		operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
		if operation.resolve == nil {
			return "", secrets.ErrOrgSecretNotPermitted
		}
		return operation.resolve(ctx, id, envKey, false)
	}
	return secrets.RevealSelected(ctx, store, id, workspaceID)
}
