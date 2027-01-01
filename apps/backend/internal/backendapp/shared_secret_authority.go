package backendapp

import (
	"context"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/secrets"
)

type sharedSecretDecisionResolver interface {
	WorkspaceDecisionByID(context.Context, string) (authz.Decision, error)
}

type sharedSecretIdentityResolver interface {
	IdentityForUser(context.Context, string) (authn.Identity, bool)
}

// sharedSecretAuthorityFor resolves a Shared-secret decision for the caller or
// for an explicit launch account. The task service owns workspace roles, so
// both paths converge on its single resolver.
func sharedSecretAuthorityFor(
	tasks sharedSecretDecisionResolver,
	auth sharedSecretIdentityResolver,
) secrets.SharedSecretAuthority {
	return func(ctx context.Context, workspaceID, userID string) (authz.Decision, error) {
		if userID == "" {
			return tasks.WorkspaceDecisionByID(ctx, workspaceID)
		}
		identity, ok := auth.IdentityForUser(ctx, userID)
		if !ok {
			return authz.Denied(), nil
		}
		return tasks.WorkspaceDecisionByID(authn.WithIdentity(ctx, identity), workspaceID)
	}
}
