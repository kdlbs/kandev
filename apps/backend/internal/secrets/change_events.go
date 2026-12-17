package secrets

import (
	"context"

	"github.com/kandev/kandev/internal/auth/authn"
)

// ChangeEvent names a secret that was created, updated, moved, copied, or
// deleted. It carries no name, value, or policy.
type ChangeEvent struct {
	SecretID string
	// WorkspaceID is set for a Workspace secret.
	WorkspaceID string
	// ActorUserID is the authenticated caller; for a personal secret it is
	// the owner.
	ActorUserID string
	// Personal is set for a secret owned by one account. Only that account
	// can list it, so its changes go to the actor, not to workspace readers.
	Personal bool
}

// SetChangePublisher sets the function called after each successful secret
// write made through the secrets API.
func (s *Service) SetChangePublisher(publish func(context.Context, ChangeEvent)) {
	s.changePublisher = publish
}

func (s *Service) publishChange(ctx context.Context, secretID, workspaceID string, personal bool) {
	if s.changePublisher == nil || secretID == "" {
		return
	}
	change := ChangeEvent{SecretID: secretID, WorkspaceID: workspaceID, Personal: personal}
	if identity, ok := authn.IdentityFromContext(ctx); ok && !identity.Synthetic {
		change.ActorUserID = identity.UserID
	}
	s.changePublisher(context.WithoutCancel(ctx), change)
}

func (s *Service) publishItemChange(ctx context.Context, item *SecretListItem) {
	if item == nil {
		return
	}
	workspaceID := ""
	if normalizeStoredScope(item.Scope) == ScopeWorkspace {
		workspaceID = item.WorkspaceID
	}
	s.publishChange(ctx, item.ID, workspaceID, normalizeOwnerKind(item.OwnerKind) == OwnerKindUser)
}

// isPersonalSecret reports whether a secret about to be deleted or moved is
// owned by one account. A Global secret, or one that cannot be read, counts
// as personal, so its change reaches only the actor.
func (s *Service) isPersonalSecret(ctx context.Context, id, workspaceID string) bool {
	if workspaceID == "" {
		return true
	}
	secret, err := s.getWorkspaceSecretAny(ctx, id, workspaceID)
	return err != nil || normalizeOwnerKind(secret.OwnerKind) == OwnerKindUser
}
