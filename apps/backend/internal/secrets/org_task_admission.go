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
		secret, getErr := store.GetOrg(ctx, use.SecretID, identity.OrgID)
		if getErr != nil {
			return ErrOrgSecretNotPermitted
		}
		allowed, policyErr := s.OrgSecretUsable(ctx, secret, workspaceID, userID)
		if policyErr != nil || !allowed {
			return ErrOrgSecretNotPermitted
		}
		checked[use.SecretID] = true
	}
	return nil
}
