package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
)

// Service provides business logic and validation for secrets.
type Service struct {
	orgIdentityResolver  func(context.Context, string) (authn.Identity, bool)
	organizationsEnabled func() bool
	store                SecretStore
	logger               *logger.Logger
	workspaceAuthorizer  func(context.Context, string) error
	workspaceExistence   func(context.Context, string) error
	referenceChecker     func(context.Context, string) ([]Reference, error)
	sharedAuthority      SharedSecretAuthority
	authEnabled          func() bool
	sharedActorName      func(context.Context, string) (string, error)
	sharedTaskTitle      func(context.Context, string) (string, error)
	orgTaskMetadata      func(context.Context, string) (string, string, error)
	handleRouteValidator LLMProxyHandleRouteValidator
	changePublisher      func(context.Context, ChangeEvent)
	workspaceSlotRouter  WorkspaceProfileSlotRouter
}

// NewService creates a new secrets service.
func NewService(store SecretStore, log *logger.Logger) *Service {
	return &Service{
		store:  store,
		logger: log,
	}
}

// SetWorkspaceAuthorizer wires the workspace reach check used by the
// workspace-scoped API. The callback is intentionally a function so the
// secrets package does not depend on the task service package.
func (s *Service) SetWorkspaceAuthorizer(authorizer func(context.Context, string) error) {
	s.workspaceAuthorizer = authorizer
}

// SetWorkspaceExistenceChecker wires a workspace-existence check that runs
// unconditionally for copy/move destinations, including auth-disabled
// contexts where the authorizer is a no-op. A nil checker fails closed:
// workspace destinations resolve as ErrWorkspaceAccessDenied.
func (s *Service) SetWorkspaceExistenceChecker(checker func(context.Context, string) error) {
	s.workspaceExistence = checker
}

// validateCreate validates a create request, trimming the name and checking
// length, scope, and workspace constraints.
func (s *Service) validateCreate(req *CreateSecretRequest) error {
	req.Name = strings.TrimSpace(req.Name)

	if req.Name == "" || len(req.Name) > 100 {
		return fmt.Errorf("name must be 1-100 bytes")
	}
	if req.Value == "" || len(req.Value) > 10000 {
		return fmt.Errorf("value must be 1-10000 characters")
	}
	if req.Scope == "" {
		req.Scope = ScopeGlobal
	}
	if err := validateSecretScope(req.Scope, req.WorkspaceID); err != nil {
		return fmt.Errorf("scope validation: %w", err)
	}
	if req.OwnerKind == "" {
		req.OwnerKind = OwnerKindUser
	}
	if req.OwnerKind != OwnerKindUser && req.OwnerKind != OwnerKindWorkspace && req.OwnerKind != OwnerKindOrg {
		return fmt.Errorf("owner kind is invalid")
	}
	if req.OwnerKind == OwnerKindOrg {
		return validateOrgCreate(req)
	}
	if req.AccessPolicy != "" || req.AllowedWorkspaceIDs != nil {
		return fmt.Errorf("org fields require org ownership")
	}
	if req.OwnerKind == OwnerKindUser {
		if req.UsePolicy != "" && req.UsePolicy != UsePolicyOwner {
			return fmt.Errorf("use policy applies only to shared secrets")
		}
		req.UsePolicy = UsePolicyOwner
		return nil
	}
	if req.UsePolicy == "" {
		req.UsePolicy = UsePolicyOwner
	}
	if req.UsePolicy != UsePolicyOwner && req.UsePolicy != UsePolicyCollaborators {
		return fmt.Errorf("use policy is invalid")
	}
	return nil
}

// validateUpdate validates an update request, trimming the name and checking
// length constraints on the fields that are present.
func (s *Service) validateUpdate(req *UpdateSecretRequest) error {
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		req.Name = &name
		if name == "" || len(name) > 100 {
			return fmt.Errorf("name must be 1-100 bytes")
		}
	}
	if req.Value != nil && (len(*req.Value) == 0 || len(*req.Value) > 10000) {
		return fmt.Errorf("value must be 1-10000 characters")
	}
	if req.UsePolicy != nil && *req.UsePolicy != UsePolicyOwner && *req.UsePolicy != UsePolicyCollaborators {
		return fmt.Errorf("use policy is invalid")
	}
	return nil
}

// Create validates and stores a new secret. Workspace ownership is available
// only to a workspace manager while authentication is enabled.
func (s *Service) Create(ctx context.Context, req *CreateSecretRequest) (*SecretListItem, error) {
	if err := s.validateCreate(req); err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	if req.OwnerKind == OwnerKindOrg {
		return s.createOrg(ctx, req)
	}
	if req.OwnerKind == OwnerKindWorkspace {
		return s.createShared(ctx, req)
	}
	if err := s.authorizeScope(ctx, req.Scope, req.WorkspaceID); err != nil {
		return nil, err
	}

	secret := &SecretWithValue{
		Secret: Secret{
			Name:        req.Name,
			Scope:       req.Scope,
			OwnerKind:   OwnerKindUser,
			UsePolicy:   UsePolicyOwner,
			WorkspaceID: req.WorkspaceID,
		},
		Value: req.Value,
	}

	if err := s.store.Create(ctx, secret); err != nil {
		return nil, fmt.Errorf("create secret: %w", err)
	}

	return secretListItem(&secret.Secret), nil
}

// createShared stores a workspace-owned secret after manager authorization.
func (s *Service) createShared(ctx context.Context, req *CreateSecretRequest) (*SecretListItem, error) {
	if !s.authenticationEnabled() {
		return nil, fmt.Errorf("validation: shared secrets require authentication")
	}
	store := s.sharedStore()
	if store == nil {
		return nil, fmt.Errorf("validation: shared secret storage is unavailable")
	}
	if req.Scope != ScopeWorkspace || strings.TrimSpace(req.WorkspaceID) == "" {
		return nil, fmt.Errorf("validation: shared secrets require the workspace scope")
	}
	decision, err := s.sharedDecision(ctx, req.WorkspaceID, "")
	if err != nil {
		return nil, err
	}
	teamManaged := req.TeamManaged || !decision.Has(authz.ScopeSecretManage)
	if err := s.requireSharedManagement(ctx, req.WorkspaceID, teamManaged); err != nil {
		return nil, err
	}
	secret := &SecretWithValue{
		Secret: Secret{
			Name:        req.Name,
			TeamManaged: teamManaged,
			Scope:       ScopeWorkspace,
			OwnerKind:   OwnerKindWorkspace,
			UsePolicy:   normalizeUsePolicy(req.UsePolicy),
			WorkspaceID: req.WorkspaceID,
		},
		Value: req.Value,
	}
	if err := store.CreateShared(ctx, secret); err != nil {
		return nil, fmt.Errorf("create shared secret: %w", err)
	}
	item := secretListItem(&secret.Secret)
	item.CanManage = true
	return item, nil
}

// Get retrieves secret metadata.
func (s *Service) Get(ctx context.Context, id string) (*Secret, error) {
	if org, err := s.findOrgSecret(ctx, id); err != nil {
		return nil, err
	} else if org != nil {
		return s.GetOrgSecret(ctx, id)
	}
	secret, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if normalizeStoredScope(secret.Scope) != ScopeGlobal {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return secret, nil
}

// GetForWorkspace retrieves a Global or same-workspace secret after checking
// the caller's workspace access.
func (s *Service) GetForWorkspace(ctx context.Context, id, workspaceID string) (*Secret, error) {
	if err := s.authorizeScope(ctx, ScopeWorkspace, workspaceID); err != nil {
		return nil, err
	}
	return s.getStoredForWorkspace(ctx, id, workspaceID)
}

// getStoredForWorkspace applies store visibility after the caller authorizes access.
func (s *Service) getStoredForWorkspace(ctx context.Context, id, workspaceID string) (*Secret, error) {
	if scoped, ok := s.store.(ScopedSecretStore); ok {
		return scoped.GetForWorkspace(ctx, id, workspaceID)
	}
	secret, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if normalizeStoredScope(secret.Scope) == ScopeGlobal || secret.WorkspaceID == workspaceID {
		return secret, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
}

// GetWorkspaceSecret retrieves a Workspace secret's metadata. Members with
// workspace read access can read metadata for personal secrets they can see and
// for every Shared secret; mutations still require management authority.
func (s *Service) GetWorkspaceSecret(ctx context.Context, id, workspaceID string) (*Secret, error) {
	if _, err := s.requireWorkspaceRead(ctx, workspaceID); err != nil {
		return nil, err
	}
	return s.getWorkspaceSecretAny(ctx, id, workspaceID)
}

// getWorkspaceSecretAny returns a personal Workspace secret visible to the
// caller or a Shared secret in the workspace. It checks row visibility only;
// each caller applies management authority before mutating or revealing.
func (s *Service) getWorkspaceSecretAny(ctx context.Context, id, workspaceID string) (*Secret, error) {
	secret, err := s.getStoredForWorkspace(ctx, id, workspaceID)
	if err == nil {
		if normalizeStoredScope(secret.Scope) != ScopeWorkspace || secret.WorkspaceID != workspaceID {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return secret, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	shared := s.sharedStore()
	if shared == nil {
		return nil, err
	}
	return shared.GetShared(ctx, id, workspaceID)
}

// requireWorkspaceRead enforces workspace read access for secret metadata. The
// shared authority also reports management scopes; without it the historical
// management check applies.
func (s *Service) requireWorkspaceRead(ctx context.Context, workspaceID string) (authz.Decision, error) {
	if s.sharedAuthority != nil {
		return s.requireSharedRead(ctx, workspaceID)
	}
	if err := s.authorizeScope(ctx, ScopeWorkspace, workspaceID); err != nil {
		return authz.Denied(), err
	}
	return authz.Decision{Role: authz.WorkspaceRoleOwner}, nil
}

// Reveal returns the decrypted secret value.
func (s *Service) Reveal(ctx context.Context, id string) (string, error) {
	if org, err := s.findOrgSecret(ctx, id); err != nil {
		return "", err
	} else if org != nil {
		return s.RevealOrgSecret(ctx, id)
	}
	if _, err := s.Get(ctx, id); err != nil {
		return "", err
	}
	if scoped, ok := s.store.(ScopedSecretStore); ok {
		return scoped.RevealGlobal(ctx, id)
	}
	return s.store.Reveal(ctx, id)
}

// RevealForWorkspace reveals a Global or same-workspace secret.
func (s *Service) RevealForWorkspace(ctx context.Context, id, workspaceID string) (string, error) {
	if _, err := s.GetForWorkspace(ctx, id, workspaceID); err != nil {
		return "", err
	}
	if scoped, ok := s.store.(ScopedSecretStore); ok {
		return scoped.RevealForWorkspace(ctx, id, workspaceID)
	}
	return s.store.Reveal(ctx, id)
}

// RevealWorkspaceSecret returns the decrypted value of a Workspace secret
// after checking the caller's management authority.
func (s *Service) RevealWorkspaceSecret(ctx context.Context, id, workspaceID string) (string, error) {
	secret, err := s.getWorkspaceSecretAny(ctx, id, workspaceID)
	if err != nil {
		return "", err
	}
	if normalizeOwnerKind(secret.OwnerKind) == OwnerKindWorkspace {
		if err := s.requireSharedManagement(ctx, secret.WorkspaceID, secret.TeamManaged); err != nil {
			return "", err
		}
		shared := s.sharedStore()
		if shared == nil {
			return "", fmt.Errorf("shared secret storage is unavailable")
		}
		return shared.RevealShared(ctx, id, secret.WorkspaceID)
	}
	if err := s.authorizeScope(ctx, ScopeWorkspace, workspaceID); err != nil {
		return "", err
	}
	if scoped, ok := s.store.(ScopedSecretStore); ok {
		return scoped.RevealForWorkspace(ctx, id, workspaceID)
	}
	return s.store.Reveal(ctx, id)
}

// updateStored routes a workspace write through the workspace-aware update
// surface when the store provides one; the UserVisibleStore's global Update
// accepts Global secrets only.
func (s *Service) updateStored(ctx context.Context, id, workspaceID string, req *UpdateSecretRequest) error {
	if scoped, ok := s.store.(WorkspaceSecretUpdater); ok && workspaceID != "" {
		return scoped.UpdateForWorkspace(ctx, id, workspaceID, req)
	}
	return s.store.Update(ctx, id, req)
}

// getStored reads back a write using the authorized scope. Its caller already
// authorized workspace access; only store visibility is checked again.
func (s *Service) getStored(ctx context.Context, id, workspaceID string) (*Secret, error) {
	if workspaceID != "" {
		return s.getStoredForWorkspace(ctx, id, workspaceID)
	}
	return s.Get(ctx, id)
}

// Update validates and updates a secret.
func (s *Service) Update(ctx context.Context, id string, req *UpdateSecretRequest) (*SecretListItem, error) {
	if org, err := s.findOrgSecret(ctx, id); err != nil {
		return nil, err
	} else if org != nil {
		return s.UpdateOrgSecret(ctx, id, req)
	}
	if req != nil && (req.AccessPolicy != nil || req.AllowedWorkspaceIDs != nil) {
		return nil, ErrSecretValidation
	}
	if req != nil && req.UsePolicy != nil {
		return nil, fmt.Errorf("validation: use policy applies only to shared secrets")
	}
	if err := s.validateUpdate(req); err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}

	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, id, req); err != nil {
		return nil, fmt.Errorf("update secret: %w", err)
	}

	secret, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	return secretListItem(secret), nil
}

// UpdateForWorkspace updates a Global or Workspace secret after checking the
// caller's access. Shared secrets route through manager authority.
func (s *Service) UpdateForWorkspace(ctx context.Context, id, workspaceID string, req *UpdateSecretRequest) (*SecretListItem, error) {
	return s.updateWorkspaceScoped(ctx, id, workspaceID, req, true)
}

// UpdateWorkspaceSecret validates and updates a Workspace secret after
// checking the caller's management authority.
func (s *Service) UpdateWorkspaceSecret(ctx context.Context, id, workspaceID string, req *UpdateSecretRequest) (*SecretListItem, error) {
	return s.updateWorkspaceScoped(ctx, id, workspaceID, req, false)
}

func (s *Service) updateWorkspaceScoped(
	ctx context.Context, id, workspaceID string, req *UpdateSecretRequest, allowGlobal bool,
) (*SecretListItem, error) {
	if req != nil && (req.AccessPolicy != nil || req.AllowedWorkspaceIDs != nil) {
		return nil, ErrSecretValidation
	}
	if err := s.validateUpdate(req); err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	secret, personalAuthorized, err := s.loadSecretForUpdate(ctx, id, workspaceID, allowGlobal)
	if err != nil {
		return nil, err
	}
	if normalizeOwnerKind(secret.OwnerKind) == OwnerKindWorkspace {
		return s.updateSharedSecret(ctx, id, secret, req)
	}
	if req.UsePolicy != nil {
		return nil, fmt.Errorf("validation: use policy applies only to shared secrets")
	}
	if !personalAuthorized {
		if err := s.authorizeScope(ctx, ScopeWorkspace, workspaceID); err != nil {
			return nil, err
		}
	}
	if err := s.updateStored(ctx, id, workspaceID, req); err != nil {
		return nil, fmt.Errorf("update secret: %w", err)
	}
	updated, err := s.getStored(ctx, id, workspaceID)
	if err != nil {
		return nil, err
	}
	return secretListItem(updated), nil
}

// loadSecretForUpdate resolves the row and whether personal management was
// already authorized by the selection lookup.
func (s *Service) loadSecretForUpdate(
	ctx context.Context, id, workspaceID string, allowGlobal bool,
) (*Secret, bool, error) {
	if !allowGlobal {
		secret, err := s.getWorkspaceSecretAny(ctx, id, workspaceID)
		return secret, false, err
	}
	secret, err := s.GetForWorkspace(ctx, id, workspaceID)
	if err == nil {
		return secret, true, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}
	secret, err = s.sharedSecretInWorkspace(ctx, id, workspaceID)
	return secret, false, err
}

// updateSharedSecret applies a manager update to a workspace-owned secret.
func (s *Service) updateSharedSecret(
	ctx context.Context, id string, secret *Secret, req *UpdateSecretRequest,
) (*SecretListItem, error) {
	if err := s.requireSharedManagement(ctx, secret.WorkspaceID, secret.TeamManaged); err != nil {
		return nil, err
	}
	shared := s.sharedStore()
	if shared == nil {
		return nil, fmt.Errorf("shared secret storage is unavailable")
	}
	if err := shared.UpdateShared(ctx, id, secret.WorkspaceID, req); err != nil {
		return nil, fmt.Errorf("update shared secret: %w", err)
	}
	updated, err := shared.GetShared(ctx, id, secret.WorkspaceID)
	if err != nil {
		return nil, err
	}
	item := secretListItem(updated)
	item.CanManage = true
	return item, nil
}

// sharedSecretInWorkspace returns a workspace-owned secret or ErrNotFound.
func (s *Service) sharedSecretInWorkspace(ctx context.Context, id, workspaceID string) (*Secret, error) {
	shared := s.sharedStore()
	if shared == nil {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return shared.GetShared(ctx, id, workspaceID)
}

// Delete removes a secret.
func (s *Service) Delete(ctx context.Context, id string, force ...bool) error {
	if org, err := s.findOrgSecret(ctx, id); err != nil {
		return err
	} else if org != nil {
		return s.DeleteOrgSecret(ctx, id, len(force) > 0 && force[0])
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	forceDelete := len(force) > 0 && force[0]
	return s.deleteChecked(ctx, id, "", forceDelete)
}

// DeleteForWorkspace deletes a Global or same-workspace secret.
func (s *Service) DeleteForWorkspace(ctx context.Context, id, workspaceID string, force ...bool) error {
	if _, err := s.GetForWorkspace(ctx, id, workspaceID); err != nil {
		return err
	}
	forceDelete := len(force) > 0 && force[0]
	return s.deleteChecked(ctx, id, workspaceID, forceDelete)
}

// DeleteWorkspaceSecret deletes a Workspace secret after checking the
// caller's management authority.
func (s *Service) DeleteWorkspaceSecret(ctx context.Context, id, workspaceID string, force ...bool) error {
	secret, err := s.getWorkspaceSecretAny(ctx, id, workspaceID)
	if err != nil {
		return err
	}
	forceDelete := len(force) > 0 && force[0]
	if normalizeOwnerKind(secret.OwnerKind) == OwnerKindWorkspace {
		return s.deleteSharedSecret(ctx, id, secret, forceDelete)
	}
	if err := s.authorizeScope(ctx, ScopeWorkspace, workspaceID); err != nil {
		return err
	}
	return s.deleteChecked(ctx, id, workspaceID, forceDelete)
}

// deleteSharedSecret removes a workspace-owned secret after manager checks.
func (s *Service) deleteSharedSecret(ctx context.Context, id string, secret *Secret, force bool) error {
	if err := s.requireSharedManagement(ctx, secret.WorkspaceID, secret.TeamManaged); err != nil {
		return err
	}
	if !force {
		refs, err := s.listReferences(ctx, id)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return &InUseError{References: refs}
		}
	}
	shared := s.sharedStore()
	if shared == nil {
		return fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.DeleteShared(ctx, id, secret.WorkspaceID)
}

// References returns the environment bindings for a Global secret without
// exposing the secret value or changing stored state.
func (s *Service) References(ctx context.Context, id string) ([]Reference, error) {
	secret, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if secret.OwnerKind == OwnerKindOrg {
		identity, err := s.orgManager(ctx)
		if err != nil {
			return nil, err
		}
		ctx = authn.WithIdentity(ctx, identity)
	}
	return s.listReferences(ctx, id)
}

// WorkspaceSecretReferences returns the environment bindings for a Workspace
// secret after checking the caller's workspace access.
func (s *Service) WorkspaceSecretReferences(ctx context.Context, id, workspaceID string) ([]Reference, error) {
	secret, err := s.getWorkspaceSecretAny(ctx, id, workspaceID)
	if err != nil {
		return nil, err
	}
	if normalizeOwnerKind(secret.OwnerKind) == OwnerKindWorkspace {
		if err := s.requireSharedManagement(ctx, secret.WorkspaceID, secret.TeamManaged); err != nil {
			return nil, err
		}
	} else if err := s.authorizeScope(ctx, ScopeWorkspace, workspaceID); err != nil {
		return nil, err
	}
	return s.listReferences(ctx, id)
}

// List returns all secrets without values.
func (s *Service) List(ctx context.Context) ([]*SecretListItem, error) {
	return s.ListScoped(ctx, SecretListOptions{Scope: ScopeGlobal})
}

// ListScoped lists secrets in one scope. Workspace listings require access to
// that workspace before any metadata is returned.
func (s *Service) ListScoped(ctx context.Context, opts SecretListOptions) ([]*SecretListItem, error) {
	if opts.OwnerKind == OwnerKindOrg {
		return s.ListOrgSecrets(ctx, opts.WorkspaceID)
	}
	if opts.Scope == "" {
		opts.Scope = ScopeGlobal
	}
	if err := validateListOptions(opts); err != nil {
		return nil, err
	}
	if opts.Scope != ScopeWorkspace {
		return s.listGlobalSecrets(ctx, opts)
	}
	decision, err := s.requireWorkspaceRead(ctx, opts.WorkspaceID)
	if err != nil {
		return nil, err
	}
	scoped, ok := s.store.(ScopedSecretStore)
	if !ok {
		return nil, fmt.Errorf("workspace-scoped secret storage is unavailable")
	}
	personal, err := scoped.ListScoped(ctx, opts)
	if err != nil {
		return nil, err
	}
	shared, err := s.listSharedSecrets(ctx, opts.WorkspaceID, decision)
	if err != nil {
		return nil, err
	}
	for _, item := range personal {
		if item != nil {
			// Personal rows are already filtered to the caller's own secrets;
			// Shared rows use their persisted management authority for row actions.
			item.CanManage = true
		}
	}
	items := make([]*SecretListItem, 0, len(shared)+len(personal))
	items = append(items, shared...)
	items = append(items, personal...)
	if opts.IncludeOrg && s.authenticationEnabled() {
		org, e := s.ListOrgSecrets(ctx, opts.WorkspaceID)
		if e != nil {
			return nil, e
		}
		items = append(items, org...)
	}
	return items, nil
}

func (s *Service) listGlobalSecrets(ctx context.Context, opts SecretListOptions) ([]*SecretListItem, error) {
	var items []*SecretListItem
	var err error
	if scoped, ok := s.store.(ScopedSecretStore); ok {
		items, err = scoped.ListScoped(ctx, opts)
	} else {
		items, err = s.store.List(ctx)
	}
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item != nil {
			item.CanManage = true
		}
	}
	if opts.IncludeOrg && s.authenticationEnabled() {
		org, e := s.ListOrgSecrets(ctx, "")
		if e != nil {
			return nil, e
		}
		items = append(items, org...)
	}
	return items, nil
}

// listSharedSecrets returns Shared rows with the caller's management capability.
func (s *Service) listSharedSecrets(ctx context.Context, workspaceID string, decision authz.Decision) ([]*SecretListItem, error) {
	shared := s.sharedStore()
	if shared == nil {
		return nil, nil
	}
	items, err := shared.ListShared(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item != nil {
			item.CanManage = s.sharedAuthority == nil || authz.CanManageTeamResource(decision, item.TeamManaged)
		}
	}
	return items, nil
}

// authorizeScope enforces workspace authorization for workspace-scoped
// requests; global scope requires no check.
func (s *Service) authorizeScope(ctx context.Context, scope SecretScope, workspaceID string) error {
	if scope != ScopeWorkspace {
		return nil
	}
	if s.workspaceAuthorizer == nil {
		return fmt.Errorf("workspace secret access is unavailable")
	}
	return s.workspaceAuthorizer(ctx, workspaceID)
}

// secretListItem converts a stored secret into a list item with a
// normalized scope.
func secretListItem(secret *Secret) *SecretListItem {
	return &SecretListItem{
		OrgID: secret.OrgID, AccessPolicy: secret.AccessPolicy, AllowedWorkspaceIDs: secret.AllowedWorkspaceIDs,
		TeamManaged: secret.TeamManaged,
		ID:          secret.ID,
		Name:        secret.Name,
		Scope:       normalizeStoredScope(secret.Scope),
		OwnerKind:   normalizeOwnerKind(secret.OwnerKind),
		UsePolicy:   normalizeUsePolicy(secret.UsePolicy),
		WorkspaceID: secret.WorkspaceID,
		HasValue:    true,
		CanManage:   normalizeOwnerKind(secret.OwnerKind) != OwnerKindWorkspace,
		CreatedAt:   secret.CreatedAt,
		UpdatedAt:   secret.UpdatedAt,
	}
}

// Copy copies a secret into another scope/workspace without removing the
// source. Errors are classified with the package sentinels: validation
// failures wrap ErrSecretValidation, missing/unauthorized sources and
// destinations surface ErrNotFound or ErrWorkspaceAccessDenied, and raw
// lookup/storage failures pass through unclassified (sanitized 500 upstream).
func (s *Service) Copy(ctx context.Context, sourceID, sourceWorkspaceID string, req *CopySecretRequest) (*SecretListItem, error) {
	return s.copyOrMove(ctx, sourceID, sourceWorkspaceID, req, false)
}

// Move copies a secret into another scope/workspace and removes the source in
// one atomic store operation.
func (s *Service) Move(ctx context.Context, sourceID, sourceWorkspaceID string, req *CopySecretRequest) (*SecretListItem, error) {
	return s.copyOrMove(ctx, sourceID, sourceWorkspaceID, req, true)
}

// copyOrMove is the shared implementation behind Copy and Move: it validates
// the request, resolves the source secret and target name, and performs the
// copy or move in one store operation.
func (s *Service) copyOrMove(ctx context.Context, sourceID, sourceWorkspaceID string, req *CopySecretRequest, move bool) (*SecretListItem, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is required", ErrSecretValidation)
	}
	if err := validateSecretScope(req.Scope, req.WorkspaceID); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSecretValidation, err)
	}

	var source *Secret
	var err error
	if strings.TrimSpace(sourceWorkspaceID) == "" {
		source, err = s.Get(ctx, sourceID)
	} else {
		source, err = s.GetWorkspaceSecret(ctx, sourceID, sourceWorkspaceID)
	}
	if err != nil {
		return nil, err
	}
	if normalizeOwnerKind(source.OwnerKind) == OwnerKindOrg {
		return nil, fmt.Errorf("%w: org secrets cannot be copied or moved", ErrSecretValidation)
	}
	if normalizeOwnerKind(source.OwnerKind) == OwnerKindWorkspace {
		return nil, fmt.Errorf("%w: %s", ErrSharedSecretNotTransferable, sourceID)
	}
	if strings.TrimSpace(sourceWorkspaceID) != "" {
		if err := s.authorizeScope(ctx, ScopeWorkspace, sourceWorkspaceID); err != nil {
			return nil, err
		}
	}

	// An explicit name (or an explicit null) is validated here; an omitted
	// name is resolved from the source row inside the store's transaction so
	// a concurrent rename can never split the copied name from its value.
	if req.nameNull || req.Name != nil {
		if _, err := resolveTransferName(req, ""); err != nil {
			return nil, err
		}
	}

	if normalizeStoredScope(req.Scope) == normalizeStoredScope(source.Scope) && req.WorkspaceID == source.WorkspaceID {
		return nil, fmt.Errorf("%w: source and destination scope are the same", ErrSecretValidation)
	}

	transferStore, ok := s.store.(SecretTransferStore)
	if !ok {
		return nil, fmt.Errorf("secret transfer storage is unavailable")
	}

	verifyDestination := s.destinationVerifier(ctx, req)

	var secret *Secret
	if move {
		secret, err = transferStore.MoveScoped(ctx, sourceID, source.WorkspaceID, req.Scope, req.WorkspaceID, req.Name, verifyDestination)
	} else {
		secret, err = transferStore.CopyScoped(ctx, sourceID, source.WorkspaceID, req.Scope, req.WorkspaceID, req.Name, verifyDestination)
	}
	if err != nil {
		return nil, err
	}
	return secretListItem(secret), nil
}

// resolveTransferName applies the name presence contract: an omitted name
// (and the absence of an explicit null) uses the source name; an explicit
// null, empty, whitespace-only, or over-length name is a validation error.
// The limit is 100 UTF-8 bytes, matching create/update validation.
func resolveTransferName(req *CopySecretRequest, sourceName string) (string, error) {
	if req.nameNull {
		return "", fmt.Errorf("%w: name must not be null", ErrSecretValidation)
	}
	if req.Name == nil {
		return sourceName, nil
	}
	name := strings.TrimSpace(*req.Name)
	if name == "" {
		return "", fmt.Errorf("%w: name must not be empty", ErrSecretValidation)
	}
	if len(name) > 100 {
		return "", fmt.Errorf("%w: name must be 1-100 bytes", ErrSecretValidation)
	}
	return name, nil
}

// destinationVerifier returns the in-transaction callback the store invokes
// while holding the destination lock: workspace existence (unconditional,
// fail-closed when unconfigured) then workspace authorization. Global targets
// need no verification.
func (s *Service) destinationVerifier(ctx context.Context, req *CopySecretRequest) func(context.Context) error {
	if normalizeStoredScope(req.Scope) != ScopeWorkspace {
		return nil
	}
	// The callback ignores the store-supplied context and uses the outer
	// request ctx: the auth callbacks run inside the store's transaction,
	// whose context is not the one the request handlers set up.
	return func(_ context.Context) error {
		if s.workspaceExistence == nil {
			return ErrWorkspaceAccessDenied
		}
		if err := s.workspaceExistence(ctx, req.WorkspaceID); err != nil {
			return err
		}
		return s.authorizeScope(ctx, ScopeWorkspace, req.WorkspaceID)
	}
}
