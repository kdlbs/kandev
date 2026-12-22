package secrets

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type orgSecretNotPermittedError struct{}

func (orgSecretNotPermittedError) Error() string {
	return "organization secret is not available to this account"
}
func (orgSecretNotPermittedError) SafeSecretReason() string { return "org_secret_not_permitted" }

// ErrOrgSecretNotPermitted never discloses hidden workspace or value metadata.
var ErrOrgSecretNotPermitted error = orgSecretNotPermittedError{}

// SetOrganizationsEnabled supplies the existing Organizations feature state.
func (s *Service) SetOrganizationsEnabled(enabled func() bool) { s.organizationsEnabled = enabled }

func validOrgPolicy(p OrgSecretAccessPolicy) bool {
	return p == AccessPolicyAdminsOnly || p == AccessPolicyOrg || p == AccessPolicySelectedWorkspaces
}
func validateOrgCreate(req *CreateSecretRequest) error {
	if req.Scope != ScopeGlobal || req.WorkspaceID != "" || req.UsePolicy != "" {
		return fmt.Errorf("org secrets require global scope and separate access policy")
	}
	if req.AccessPolicy == "" {
		req.AccessPolicy = AccessPolicyAdminsOnly
	}
	if !validOrgPolicy(req.AccessPolicy) {
		return fmt.Errorf("access policy is invalid")
	}
	if req.AccessPolicy != AccessPolicySelectedWorkspaces && len(req.AllowedWorkspaceIDs) > 0 {
		return fmt.Errorf("selected workspaces require selected_workspaces policy")
	}
	return nil
}

// SetOrgIdentityResolver refreshes active account authority for long-lived connections.
func (s *Service) SetOrgIdentityResolver(resolve func(context.Context, string) (authn.Identity, bool)) {
	s.orgIdentityResolver = resolve
}

func (s *Service) orgIdentity(ctx context.Context) (authn.Identity, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !s.authenticationEnabled() || !ok || identity.UserID == "" || identity.Synthetic {
		return identity, ErrOrgSecretNotPermitted
	}
	if s.orgIdentityResolver != nil {
		current, active := s.orgIdentityResolver(ctx, identity.UserID)
		if !active || current.UserID != identity.UserID || current.Synthetic {
			return identity, ErrOrgSecretNotPermitted
		}
		identity = current
	}
	if identity.Instance && identity.OrgID == "" {
		return identity, ErrOrgSecretNotPermitted
	}
	if s.organizationsEnabled != nil && s.organizationsEnabled() && identity.OrgID == "" {
		return identity, ErrOrgSecretNotPermitted
	}
	return identity, nil
}
func (s *Service) orgManager(ctx context.Context) (authn.Identity, error) {
	identity, err := s.orgIdentity(ctx)
	if err != nil {
		return identity, err
	}
	if !authz.OrgScopes(authz.NormalizeOrgRole(string(identity.Role))).Has(authz.ScopeOrgConfigManage) {
		return identity, ErrForbidden
	}
	return identity, nil
}
func (s *Service) orgStore() (OrgSecretStore, error) {
	store, ok := s.store.(OrgSecretStore)
	if !ok {
		return nil, fmt.Errorf("org secret storage is unavailable")
	}
	return store, nil
}

func (s *Service) checkOrgWorkspaces(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return ErrSecretValidation
		}
		d, err := s.sharedDecision(ctx, id, "")
		if err != nil {
			return err
		}
		if !d.CanRead() {
			return ErrWorkspaceAccessDenied
		}
	}
	return nil
}
func (s *Service) createOrg(ctx context.Context, req *CreateSecretRequest) (*SecretListItem, error) {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return nil, err
	}
	ctx = authn.WithIdentity(ctx, identity)
	if err = s.checkOrgWorkspaces(ctx, req.AllowedWorkspaceIDs); err != nil {
		return nil, err
	}
	store, err := s.orgStore()
	if err != nil {
		return nil, err
	}
	v := &SecretWithValue{Secret: Secret{Name: req.Name, Scope: ScopeGlobal, OwnerKind: OwnerKindOrg, OrgID: identity.OrgID, AccessPolicy: req.AccessPolicy, AllowedWorkspaceIDs: req.AllowedWorkspaceIDs}, Value: req.Value}
	if err = store.CreateOrg(ctx, v, func(locked context.Context) error {
		current, e := s.orgManager(locked)
		if e != nil {
			return e
		}
		if current.OrgID != identity.OrgID {
			return ErrOrgSecretNotPermitted
		}
		return s.checkOrgWorkspaces(authn.WithIdentity(locked, current), req.AllowedWorkspaceIDs)
	}); err != nil {
		return nil, err
	}
	item := secretListItem(&v.Secret)
	item.CanManage = true
	return item, nil
}

// GetOrgSecret returns management metadata with inaccessible eligibility omitted.
func (s *Service) GetOrgSecret(ctx context.Context, id string) (*Secret, error) {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return nil, err
	}
	ctx = authn.WithIdentity(ctx, identity)
	store, err := s.orgStore()
	if err != nil {
		return nil, err
	}
	var visible []string
	v, err := store.GetOrg(ctx, id, identity.OrgID, func(checkCtx context.Context, v *Secret) error {
		current, e := s.orgManagerContext(checkCtx, identity.OrgID)
		if e != nil {
			return e
		}
		visible, e = s.visibleOrgWorkspaces(current, v.AllowedWorkspaceIDs)
		return e
	})
	if err != nil {
		return nil, err
	}
	v.AllowedWorkspaceIDs = visible
	return v, nil
}

func (s *Service) visibleOrgWorkspaces(ctx context.Context, ids []string) ([]string, error) {
	visible := []string{}
	for _, id := range ids {
		d, err := s.sharedDecision(ctx, id, "")
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if d.CanRead() {
			visible = append(visible, id)
		}
	}
	return visible, nil
}

// OrgSecretUsable evaluates the current actor, tenant, policy and consuming workspace.
func (s *Service) OrgSecretUsable(ctx context.Context, v *Secret, workspaceID, userID string) (bool, error) {
	identity, err := s.orgIdentity(ctx)
	if err != nil {
		return false, nil
	}
	if v == nil || v.OwnerKind != OwnerKindOrg || v.OrgID != identity.OrgID || (userID != "" && userID != identity.UserID) {
		return false, nil
	}
	if workspaceID != "" {
		d, e := s.sharedDecision(ctx, workspaceID, identity.UserID)
		if e != nil {
			return false, e
		}
		if !d.CanRead() {
			return false, nil
		}
	}
	return s.orgPolicyAllows(ctx, identity, v, workspaceID)
}

func (s *Service) orgPolicyAllows(ctx context.Context, identity authn.Identity, v *Secret, workspaceID string) (bool, error) {
	switch v.AccessPolicy {
	case AccessPolicyAdminsOnly:
		return authz.OrgScopes(authz.NormalizeOrgRole(string(identity.Role))).Has(authz.ScopeOrgConfigManage), nil
	case AccessPolicyOrg:
		return identity.Role == authn.RoleAdmin || identity.Role == authn.RoleMember, nil
	case AccessPolicySelectedWorkspaces:
		if workspaceID == "" || !slices.Contains(v.AllowedWorkspaceIDs, workspaceID) {
			return false, nil
		}
		d, e := s.sharedDecision(ctx, workspaceID, identity.UserID)
		return e == nil && (d.Role == authz.WorkspaceRoleOwner || d.Role == authz.WorkspaceRoleCollaborator || d.Role == authz.WorkspaceRoleMaintainer), e
	default:
		return false, nil
	}
}

// GetOrgReference validates eligible metadata without revealing or recording a value.
func (s *Service) GetOrgReference(ctx context.Context, id, workspaceID string) (*Secret, error) {
	identity, err := s.orgIdentity(ctx)
	if err != nil {
		return nil, err
	}
	ctx = authn.WithIdentity(ctx, identity)
	store, err := s.orgStore()
	if err != nil {
		return nil, err
	}
	v, err := store.GetOrg(ctx, id, identity.OrgID, s.orgUseCheck(workspaceID, identity.UserID))
	if err != nil {
		return nil, err
	}
	v.AllowedWorkspaceIDs = nil
	return v, nil
}

func (s *Service) orgUseCheck(workspaceID, userID string) func(context.Context, *Secret) error {
	return func(checkCtx context.Context, v *Secret) error {
		usable, err := s.OrgSecretUsable(checkCtx, v, workspaceID, userID)
		if err != nil {
			return err
		}
		if !usable {
			return ErrOrgSecretNotPermitted
		}
		return nil
	}
}

func (s *Service) orgManagerContext(ctx context.Context, orgID string) (context.Context, error) {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return nil, err
	}
	if identity.OrgID != orgID {
		return nil, ErrOrgSecretNotPermitted
	}
	return authn.WithIdentity(ctx, identity), nil
}

// ValidateOrgProfileReference allows an org configuration manager to select a
// tenant-owned default; workspace policy is evaluated when that default is used.
func (s *Service) ValidateOrgProfileReference(ctx context.Context, id string) error {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return err
	}
	ctx = authn.WithIdentity(ctx, identity)
	store, err := s.orgStore()
	if err != nil {
		return err
	}
	_, err = store.GetOrg(ctx, id, identity.OrgID)
	return err
}

// UpdateOrgSecret atomically merges the caller's visible replacement with hidden selections.
func (s *Service) UpdateOrgSecret(ctx context.Context, id string, req *UpdateSecretRequest) (*SecretListItem, error) {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return nil, err
	}
	ctx = authn.WithIdentity(ctx, identity)
	if err = s.validateUpdate(req); err != nil {
		return nil, err
	}
	if req.UsePolicy != nil || (req.AccessPolicy != nil && !validOrgPolicy(*req.AccessPolicy)) {
		return nil, ErrSecretValidation
	}
	store, err := s.orgStore()
	if err != nil {
		return nil, err
	}
	var merge func(context.Context, []string) ([]string, error)
	if req.AllowedWorkspaceIDs != nil {
		if err = s.checkOrgWorkspaces(ctx, *req.AllowedWorkspaceIDs); err != nil {
			return nil, err
		}
		merge = func(mergeCtx context.Context, existing []string) ([]string, error) {
			current, e := s.orgManagerContext(mergeCtx, identity.OrgID)
			if e != nil {
				return nil, e
			}
			return s.mergeOrgVisibleWorkspaces(current, *req.AllowedWorkspaceIDs, existing)
		}
	}
	var visible []string
	v, err := store.UpdateOrg(ctx, id, identity.OrgID, req, merge, func(checkCtx context.Context, v *Secret) error {
		current, e := s.orgManagerContext(checkCtx, identity.OrgID)
		if e != nil {
			return e
		}
		visible, e = s.visibleOrgWorkspaces(current, v.AllowedWorkspaceIDs)
		return e
	})
	if err != nil {
		return nil, err
	}
	v.AllowedWorkspaceIDs = visible
	item := secretListItem(v)
	item.CanManage = true
	return item, nil
}

// RevealOrgSecret is the central settings/API reveal path.
func (s *Service) RevealOrgSecret(ctx context.Context, id string) (string, error) {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return "", err
	}
	ctx = authn.WithIdentity(ctx, identity)
	store, err := s.orgStore()
	if err != nil {
		return "", err
	}
	_, value, _, err := store.RevealOrgSnapshot(ctx, id, identity.OrgID, func(checkCtx context.Context, _ *Secret) error {
		_, e := s.orgManagerContext(checkCtx, identity.OrgID)
		return e
	})
	return value, err
}

// DeleteOrgSecret removes central value and eligibility while retaining delivered uses.
func (s *Service) DeleteOrgSecret(ctx context.Context, id string, force bool) error {
	_, err := s.deleteOrgSecret(ctx, id, force)
	return err
}

func (s *Service) deleteOrgSecret(ctx context.Context, id string, force bool) (string, error) {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return "", err
	}
	ctx = authn.WithIdentity(ctx, identity)
	store, err := s.orgStore()
	if err != nil {
		return "", err
	}
	if _, err = store.GetOrg(ctx, id, identity.OrgID); err != nil {
		return "", err
	}
	if !force {
		refs, e := s.listReferences(ctx, id)
		if e != nil {
			return "", e
		}
		if len(refs) > 0 {
			return "", &InUseError{References: refs}
		}
	}
	if err = store.DeleteOrg(ctx, id, identity.OrgID, func(checkCtx context.Context, _ *Secret) error {
		_, e := s.orgManagerContext(checkCtx, identity.OrgID)
		return e
	}); err != nil {
		return "", err
	}
	return identity.OrgID, nil
}

// ListOrgSecrets returns management metadata or eligible workspace-picker metadata.
func (s *Service) ListOrgSecrets(ctx context.Context, workspaceID string) ([]*SecretListItem, error) {
	identity, err := s.orgIdentity(ctx)
	if err != nil {
		return nil, err
	}
	ctx = authn.WithIdentity(ctx, identity)
	store, err := s.orgStore()
	if err != nil {
		return nil, err
	}
	manager := authz.OrgScopes(authz.NormalizeOrgRole(string(identity.Role))).Has(authz.ScopeOrgConfigManage)
	rows, err := store.ListOrg(ctx, identity.OrgID)
	if err != nil {
		return nil, err
	}
	result := []*SecretListItem{}
	for _, row := range rows {
		if workspaceID != "" || !manager {
			v, e := s.GetOrgReference(ctx, row.ID, workspaceID)
			if errors.Is(e, ErrOrgSecretNotPermitted) || errors.Is(e, ErrNotFound) {
				continue
			}
			if e != nil {
				return nil, e
			}
			row = secretListItem(v)
		} else {
			row.AllowedWorkspaceIDs, err = s.visibleOrgWorkspaces(ctx, row.AllowedWorkspaceIDs)
			if err != nil {
				return nil, err
			}
		}
		row.CanManage = manager
		result = append(result, row)
	}
	return result, nil
}

// ResolveOrgValue checks current eligibility and records task exposure before release.
func (s *Service) ResolveOrgValue(ctx context.Context, use WorkspaceSecretUse, id, workspaceID string) (string, error) {
	value, _, err := s.resolveOrgValueWithRevision(ctx, use, id, workspaceID)
	return value, err
}

func (s *Service) resolveOrgValueWithRevision(ctx context.Context, use WorkspaceSecretUse, id, workspaceID string) (string, string, error) {
	identity, err := s.orgIdentity(ctx)
	if err != nil {
		return "", "", err
	}
	ctx = authn.WithIdentity(ctx, identity)
	if use.ActorUserID != "" && use.ActorUserID != identity.UserID {
		return "", "", ErrOrgSecretNotPermitted
	}

	store, err := s.orgStore()
	if err != nil {
		return "", "", err
	}
	_, value, revision, err := store.RevealOrgSnapshot(ctx, id, identity.OrgID, s.orgUseCheck(workspaceID, identity.UserID))
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(value) == "" || strings.ContainsRune(value, '\x00') {
		return "", "", ErrOrgSecretNotPermitted
	}
	if use.ValidateOnly {
		return "", revision, nil
	}
	if use.TaskID != "" {
		if workspaceID == "" {
			return "", "", ErrOrgSecretNotPermitted
		}
		shared := s.sharedStore()
		if shared == nil {
			return "", "", fmt.Errorf("secret use storage is unavailable")
		}
		err = shared.InsertSharedSecretUse(ctx, &SharedSecretUse{OrgID: identity.OrgID, OwnerKind: OwnerKindOrg, SecretID: id, WorkspaceID: workspaceID, TaskID: use.TaskID, SessionID: use.SessionID, AutomationRunID: use.AutomationRunID, ActorUserID: identity.UserID, EnvKey: use.EnvKey})
		if err != nil {
			return "", "", err
		}
	}
	return value, revision, nil
}

// findOrgSecret probes only the exact current tenant and leaves legacy personal paths unchanged.
func (s *Service) findOrgSecret(ctx context.Context, id string) (*Secret, error) {
	if !IsOrgSecretID(id) {
		return nil, nil
	}
	identity, err := s.orgIdentity(ctx)
	if err != nil {
		return nil, nil
	}
	store, err := s.orgStore()
	if err != nil {
		return nil, nil
	}
	v, err := store.GetOrg(ctx, id, identity.OrgID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return v, err
}

func (s *Service) mergeOrgVisibleWorkspaces(ctx context.Context, submitted, existing []string) ([]string, error) {
	if err := s.checkOrgWorkspaces(ctx, submitted); err != nil {
		return nil, err
	}
	ids := slices.Clone(submitted)
	for _, wid := range existing {
		decision, err := s.sharedDecision(ctx, wid, "")
		if err != nil {
			return nil, err
		}
		if !decision.CanRead() && !slices.Contains(ids, wid) {
			ids = append(ids, wid)
		}
	}
	return ids, nil
}
