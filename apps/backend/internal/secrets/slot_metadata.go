package secrets

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/auth/authn"
)

var errSlotRevisionUnverifiable = errors.New("workspace secret revision is unavailable")

// WorkspaceSecretRevisionForAuthorities returns the nonce-derived value
// revision of a Shared or Org secret after requiring current eligibility for
// both the authenticated viewer in ctx and the explicit launch account. It
// never decrypts or reveals a value and never records a use.
func (s *Service) WorkspaceSecretRevisionForAuthorities(
	ctx context.Context,
	secretID, workspaceID, launchUserID string,
) (string, error) {
	viewer, ok := authn.IdentityFromContext(ctx)
	if !ok || viewer.Synthetic || viewer.UserID == "" || launchUserID == "" || secretID == "" || workspaceID == "" {
		return "", errSlotRevisionUnverifiable
	}
	if IsOrgSecretID(secretID) {
		return s.orgSecretRevisionForAuthorities(ctx, secretID, workspaceID, viewer.UserID, launchUserID)
	}
	return s.sharedSecretRevisionForAuthorities(ctx, secretID, workspaceID, viewer.UserID, launchUserID)
}

func (s *Service) sharedSecretRevisionForAuthorities(
	ctx context.Context,
	secretID, workspaceID, viewerUserID, launchUserID string,
) (string, error) {
	shared := s.sharedStore()
	if shared == nil {
		return "", errSlotRevisionUnverifiable
	}
	secret, err := shared.GetShared(ctx, secretID, workspaceID)
	if err != nil || secret == nil {
		return "", errSlotRevisionUnverifiable
	}
	if err := s.requireSharedSlotEligibility(ctx, secret, viewerUserID, launchUserID); err != nil {
		return "", errSlotRevisionUnverifiable
	}
	revision, err := shared.SharedSecretRevision(ctx, secretID, workspaceID)
	if err != nil || revision == "" || revision == MissingValueRevision {
		return "", errSlotRevisionUnverifiable
	}
	after, err := shared.GetShared(ctx, secretID, workspaceID)
	if err != nil || after == nil || !sameSharedSlotMetadata(secret, after) {
		return "", errSlotRevisionUnverifiable
	}
	if err := s.requireSharedSlotEligibility(ctx, after, viewerUserID, launchUserID); err != nil {
		return "", errSlotRevisionUnverifiable
	}
	return revision, nil
}

func sameSharedSlotMetadata(left, right *Secret) bool {
	return left.ID == right.ID && left.WorkspaceID == right.WorkspaceID &&
		normalizeOwnerKind(left.OwnerKind) == normalizeOwnerKind(right.OwnerKind) &&
		normalizeUsePolicy(left.UsePolicy) == normalizeUsePolicy(right.UsePolicy) &&
		left.TeamManaged == right.TeamManaged
}

func (s *Service) requireSharedSlotEligibility(
	ctx context.Context,
	secret *Secret,
	viewerUserID, launchUserID string,
) error {
	for _, userID := range distinctUserIDs(viewerUserID, launchUserID) {
		usable, err := s.SharedSecretUsable(ctx, secret, userID)
		if err != nil || !usable {
			return ErrSharedSecretNotPermitted
		}
	}
	return nil
}

func distinctUserIDs(first, second string) []string {
	if first == second {
		return []string{first}
	}
	return []string{first, second}
}

func (s *Service) orgSecretRevisionForAuthorities(
	ctx context.Context,
	secretID, workspaceID, viewerUserID, launchUserID string,
) (string, error) {
	viewer, err := s.orgIdentityForUser(ctx, viewerUserID)
	if err != nil {
		return "", errSlotRevisionUnverifiable
	}
	launch, err := s.orgIdentityForUser(ctx, launchUserID)
	if err != nil || launch.OrgID != viewer.OrgID {
		return "", errSlotRevisionUnverifiable
	}
	store, err := s.orgStore()
	if err != nil {
		return "", errSlotRevisionUnverifiable
	}
	checks := []func(context.Context, *Secret) error{
		func(checkCtx context.Context, v *Secret) error {
			return s.orgSlotUseCheck(checkCtx, viewer, v, workspaceID)
		},
	}
	if launch.UserID != viewer.UserID {
		checks = append(checks, func(checkCtx context.Context, v *Secret) error {
			return s.orgSlotUseCheck(checkCtx, launch, v, workspaceID)
		})
	}
	revision, err := store.OrgSecretRevision(ctx, secretID, viewer.OrgID, checks...)
	if err != nil || revision == "" || revision == MissingValueRevision {
		return "", errSlotRevisionUnverifiable
	}
	revisionAgain, err := store.OrgSecretRevision(ctx, secretID, viewer.OrgID, checks...)
	if err != nil || revisionAgain != revision {
		return "", errSlotRevisionUnverifiable
	}
	return revision, nil
}

func (s *Service) orgSlotUseCheck(
	checkCtx context.Context,
	identity authn.Identity,
	v *Secret,
	workspaceID string,
) error {
	identityCtx := authn.WithIdentity(checkCtx, identity)
	usable, err := s.OrgSecretUsable(identityCtx, v, workspaceID, identity.UserID)
	if err != nil {
		return err
	}
	if !usable {
		return ErrOrgSecretNotPermitted
	}
	return nil
}

func (s *Service) orgIdentityForUser(ctx context.Context, userID string) (authn.Identity, error) {
	if !s.authenticationEnabled() || userID == "" {
		return authn.Identity{}, ErrOrgSecretNotPermitted
	}
	identity, err := s.resolveOrgIdentityForUser(ctx, userID)
	if err != nil {
		return authn.Identity{}, err
	}
	if identity.UserID == "" || identity.Synthetic {
		return authn.Identity{}, ErrOrgSecretNotPermitted
	}
	if identity.Instance && identity.OrgID == "" {
		return authn.Identity{}, ErrOrgSecretNotPermitted
	}
	if s.organizationsEnabled != nil && s.organizationsEnabled() && identity.OrgID == "" {
		return authn.Identity{}, ErrOrgSecretNotPermitted
	}
	return identity, nil
}

func (s *Service) resolveOrgIdentityForUser(ctx context.Context, userID string) (authn.Identity, error) {
	if s.orgIdentityResolver != nil {
		current, active := s.orgIdentityResolver(ctx, userID)
		if !active || current.UserID != userID || current.Synthetic {
			return authn.Identity{}, ErrOrgSecretNotPermitted
		}
		return current, nil
	}
	if existing, ok := authn.IdentityFromContext(ctx); ok && !existing.Synthetic && existing.UserID == userID {
		return existing, nil
	}
	return authn.Identity{}, ErrOrgSecretNotPermitted
}
