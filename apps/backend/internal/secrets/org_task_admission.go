package secrets

import "context"

// AuthorizeOrgSecretTaskUse applies live org policy to the current consuming
// workspace. Historical delivery placement is attribution, not authority.
func (s *Service) AuthorizeOrgSecretTaskUse(ctx context.Context, taskID, userID, workspaceID string) error {
	shared := s.sharedStore()
	if shared == nil {
		return nil
	}
	uses, err := shared.SharedSecretUsesForTask(ctx, taskID)
	if err != nil {
		return err
	}
	return s.authorizeOrgSecretTaskUses(ctx, uses, userID, workspaceID)
}

func (s *Service) authorizeOrgSecretTaskUses(ctx context.Context, uses []*SharedSecretUse, userID, workspaceID string) error {
	checked := make(map[string]bool)
	for _, use := range uses {
		if use == nil || use.OwnerKind != OwnerKindOrg || checked[use.SecretID] {
			continue
		}
		if workspaceID == "" {
			return ErrOrgSecretNotPermitted
		}
		identity, identityErr := s.orgIdentity(ctx)
		if identityErr != nil || identity.UserID != userID {
			return ErrOrgSecretNotPermitted
		}
		store, storeErr := s.orgStore()
		if storeErr != nil {
			return storeErr
		}
		_, getErr := store.GetOrg(ctx, use.SecretID, identity.OrgID, s.orgUseCheck(ctx, workspaceID, userID))
		if getErr != nil {
			return ErrOrgSecretNotPermitted
		}
		checked[use.SecretID] = true
	}
	return nil
}

// AuthorizeTaskSecretUse checks Shared ownership rules and current Org policy
// from one task-use history snapshot.
func (s *Service) AuthorizeTaskSecretUse(ctx context.Context, taskID, userID, workspaceID string) error {
	shared := s.sharedStore()
	if shared == nil {
		return nil
	}
	uses, err := shared.SharedSecretUsesForTask(ctx, taskID)
	if err != nil {
		return err
	}
	if err = s.authorizeSharedSecretTaskUses(ctx, uses, userID); err != nil {
		return err
	}
	return s.authorizeOrgSecretTaskUses(ctx, uses, userID, workspaceID)
}
