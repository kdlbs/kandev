package secrets

import (
	"context"
	"sort"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
)

// ChangeEvent names only the redacted routing audience of a secret write: a
// workspace for workspace readers, or an account for identity-routed changes.
// It carries no name, value, policy, or secret ID.
type ChangeEvent struct {
	// WorkspaceID is set for a Workspace secret or an affected Org workspace.
	WorkspaceID string
	// ActorUserID is the authenticated caller; for a personal secret it is
	// the owner.
	ActorUserID string
	// Personal is set for a secret owned by one account. Only that account
	// can list it, so its changes go to the actor, not to workspace readers.
	Personal bool
}

// WorkspaceProfileSlotRouter resolves the distinct same-tenant workspaces whose
// active profile slot bindings reference an Org secret. It is metadata-only.
type WorkspaceProfileSlotRouter func(ctx context.Context, secretID, orgID string) ([]string, error)

// SetChangePublisher sets the function called after each successful secret
// write made through the secrets API.
func (s *Service) SetChangePublisher(publish func(context.Context, ChangeEvent)) {
	s.changePublisher = publish
}

// SetWorkspaceProfileSlotRouter wires metadata-only Org secret invalidation
// routing to workspaces that reference the target through slot bindings.
func (s *Service) SetWorkspaceProfileSlotRouter(router WorkspaceProfileSlotRouter) {
	s.workspaceSlotRouter = router
}

func (s *Service) changeActorUserID(ctx context.Context) string {
	if identity, ok := authn.IdentityFromContext(ctx); ok && !identity.Synthetic {
		return identity.UserID
	}
	return ""
}

func (s *Service) publishChangeEvent(ctx context.Context, change ChangeEvent) {
	if s.changePublisher == nil {
		return
	}
	s.changePublisher(context.WithoutCancel(ctx), change)
}

func (s *Service) publishChange(ctx context.Context, workspaceID string, personal bool) {
	if s.changePublisher == nil {
		return
	}
	s.publishChangeEvent(ctx, ChangeEvent{
		WorkspaceID: workspaceID, ActorUserID: s.changeActorUserID(ctx), Personal: personal,
	})
}

func (s *Service) publishItemChange(ctx context.Context, item *SecretListItem) {
	if item == nil {
		return
	}
	if normalizeOwnerKind(item.OwnerKind) == OwnerKindOrg {
		s.publishOrgChange(ctx, item.ID, item.OrgID)
		return
	}
	workspaceID := ""
	if normalizeStoredScope(item.Scope) == ScopeWorkspace {
		workspaceID = item.WorkspaceID
	}
	s.publishChangeEvent(ctx, ChangeEvent{
		WorkspaceID: workspaceID,
		ActorUserID: s.changeActorUserID(ctx),
		Personal:    normalizeOwnerKind(item.OwnerKind) == OwnerKindUser,
	})
}

func (s *Service) publishOrgChange(ctx context.Context, secretID, orgID string) {
	if s.changePublisher == nil {
		return
	}
	// The write already committed; a client disconnect must not cancel the
	// routing lookup that discovers the other workspaces needing invalidation.
	ctx = context.WithoutCancel(ctx)
	workspaces, routingErr := s.orgSecretReferencingWorkspaces(ctx, secretID, orgID)
	if routingErr != nil && s.logger != nil {
		s.logger.Warn("secret change workspace routing failed",
			zap.String("operation", "org_workspace_route"), zap.String("failure", "lookup_failed"))
	}
	s.publishChangeEvent(ctx, ChangeEvent{ActorUserID: s.changeActorUserID(ctx)})
	if routingErr != nil {
		return
	}
	for _, workspaceID := range workspaces {
		s.publishChangeEvent(ctx, ChangeEvent{WorkspaceID: workspaceID})
	}
}

func (s *Service) orgSecretReferencingWorkspaces(ctx context.Context, secretID, orgID string) ([]string, error) {
	if s.workspaceSlotRouter == nil || strings.TrimSpace(secretID) == "" {
		return nil, nil
	}
	workspaces, err := s.workspaceSlotRouter(ctx, secretID, orgID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(workspaces))
	unique := make([]string, 0, len(workspaces))
	for _, workspaceID := range workspaces {
		workspaceID = strings.TrimSpace(workspaceID)
		if workspaceID == "" {
			continue
		}
		if _, exists := seen[workspaceID]; exists {
			continue
		}
		seen[workspaceID] = struct{}{}
		unique = append(unique, workspaceID)
	}
	sort.Strings(unique)
	return unique, nil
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
