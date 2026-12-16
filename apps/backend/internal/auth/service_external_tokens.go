package auth

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
)

// ExternalAgentTokenTTL is the default validity of an external agent token.
const ExternalAgentTokenTTL = 30 * 24 * time.Hour

// maxExternalAgentTokenTTLHours bounds explicit external token lifetimes to 365 days.
const maxExternalAgentTokenTTLHours = 365 * 24

var (
	// ErrExternalAgentAccessInvalid reports an unknown external agent access level.
	ErrExternalAgentAccessInvalid = errors.New("invalid external agent access")
	// ErrExternalAgentGrantInvalid reports a malformed or unsafe extended grant.
	ErrExternalAgentGrantInvalid = errors.New("invalid external agent grant")
	// ErrExternalAgentTokenTTLInvalid reports an out-of-range token lifetime.
	ErrExternalAgentTokenTTLInvalid = errors.New("invalid external agent token lifetime")
	// ErrExternalAgentWorkspaceForbidden reports missing workspace action scopes.
	ErrExternalAgentWorkspaceForbidden = errors.New("insufficient workspace permissions")
	// ErrExternalAgentWorkspaceNotFound reports an absent or unreadable workspace.
	ErrExternalAgentWorkspaceNotFound = errors.New("workspace not found")
)

var externalManagementGrantOrder = []string{
	store.ExternalAgentGrantTasks,
	store.ExternalAgentGrantSessions,
	store.ExternalAgentGrantWorkspaces,
	store.ExternalAgentGrantAgentProfiles,
	store.ExternalAgentGrantConfigureExecution,
	store.ExternalAgentGrantDelete,
}

// ExternalAgentAccessScopes lists the workspace scopes an original access
// level needs. Management grants are authorized separately by resource family.
func ExternalAgentAccessScopes(access string) ([]authz.Scope, bool) {
	switch access {
	case store.ExternalAgentAccessRead:
		return []authz.Scope{authz.ScopeWorkspaceRead}, true
	case store.ExternalAgentAccessCreate:
		return []authz.Scope{authz.ScopeWorkspaceRead, authz.ScopeTaskWrite}, true
	case store.ExternalAgentAccessCreateAndStart:
		return []authz.Scope{authz.ScopeWorkspaceRead, authz.ScopeTaskWrite, authz.ScopeSessionPrompt}, true
	default:
		return nil, false
	}
}

// MintExternalAgentToken creates an original single-workspace external token.
// Returns the raw token exactly once.
func (s *Service) MintExternalAgentToken(
	ctx context.Context, userID, name, workspaceID, access string, ttlHours ...*int,
) (*store.APIToken, string, error) {
	name, workspaceID, access = strings.TrimSpace(name), strings.TrimSpace(workspaceID), strings.TrimSpace(access)
	if name == "" || len(name) > MaxTokenNameBytes || workspaceID == "" {
		return nil, "", ErrValidation
	}
	scopes, ok := ExternalAgentAccessScopes(access)
	if !ok {
		return nil, "", ErrExternalAgentAccessInvalid
	}
	if err := s.requireExternalAgentTokenIssuer(ctx, userID); err != nil {
		return nil, "", err
	}
	if err := s.authorizeExternalWorkspace(ctx, workspaceID, scopes); err != nil {
		return nil, "", err
	}
	expires, err := externalAgentTokenExpiresAt(ttlHours)
	if err != nil {
		return nil, "", err
	}
	token, prefix, hash, err := GenerateExternalAgentToken()
	if err != nil {
		return nil, "", err
	}
	record := &store.APIToken{
		UserID: userID, Name: name, Prefix: prefix, TokenHash: hash,
		ExpiresAt: expires,
	}
	grant := store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{workspaceID},
		},
		Access: access, LegacyBinding: true,
	}
	if err := s.store.CreateAPITokenWithExternalGrant(ctx, record, grant); err != nil {
		return nil, "", err
	}
	_ = s.decorateLegacyAPIToken(ctx, record, grant)
	return record, token, nil
}

// MintExternalAgentTokenWithGrant creates an extended token with a normalized
// workspace scope and management grant set. Returns the raw token exactly once.
func (s *Service) MintExternalAgentTokenWithGrant(
	ctx context.Context, userID, name string, grant store.ExternalAgentGrant, ttlHours ...*int,
) (*store.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > MaxTokenNameBytes {
		return nil, "", ErrValidation
	}
	normalized, err := NormalizeExternalAgentGrant(grant)
	if err != nil {
		return nil, "", err
	}
	if err := s.requireExternalAgentTokenIssuer(ctx, userID); err != nil {
		return nil, "", err
	}
	workspaces, names, err := s.authorizeExternalAgentGrant(ctx, normalized)
	if err != nil {
		return nil, "", err
	}
	canManage := false
	if normalized.Access == store.ExternalAgentAccessManage {
		canManage, err = s.externalGrantCanManage(ctx, normalized, workspaces)
		if err != nil {
			return nil, "", err
		}
	}
	expires, err := externalAgentTokenExpiresAt(ttlHours)
	if err != nil {
		return nil, "", err
	}
	token, prefix, hash, err := GenerateExternalAgentToken()
	if err != nil {
		return nil, "", err
	}
	record := &store.APIToken{
		UserID: userID, Name: name, Prefix: prefix, TokenHash: hash, ExpiresAt: expires,
	}
	if err := s.store.CreateAPITokenWithExternalGrant(ctx, record, normalized); err != nil {
		return nil, "", err
	}
	setExtendedTokenFields(record, normalized, names, canManage)
	return record, token, nil
}

// externalAgentTokenExpiresAt resolves the optional lifetime override. Omitted or null
// keeps the default 30-day lifetime; explicit zero means no expiration.
func externalAgentTokenExpiresAt(ttlHours []*int) (*time.Time, error) {
	var requested *int
	if len(ttlHours) > 0 {
		requested = ttlHours[0]
	}
	if requested == nil {
		expires := time.Now().UTC().Add(ExternalAgentTokenTTL)
		return &expires, nil
	}
	hours := *requested
	if hours < 0 || hours > maxExternalAgentTokenTTLHours {
		return nil, ErrExternalAgentTokenTTLInvalid
	}
	if hours == 0 {
		return nil, nil
	}
	expires := time.Now().UTC().Add(time.Duration(hours) * time.Hour)
	return &expires, nil
}

func (s *Service) requireExternalAgentTokenIssuer(ctx context.Context, userID string) error {
	if caller, ok := authn.IdentityFromContext(ctx); ok &&
		(caller.UserID != userID || !caller.CanUseExternalAgentCredentials()) {
		return ErrExternalAgentWorkspaceForbidden
	}
	_, eligible, err := s.resolveExternalAgentTokenOwner(ctx, userID, "")
	if err != nil {
		return err
	}
	if !eligible {
		return ErrExternalAgentWorkspaceForbidden
	}
	return nil
}

// NormalizeExternalAgentGrant validates and canonicalizes an extended grant.
func NormalizeExternalAgentGrant(grant store.ExternalAgentGrant) (store.ExternalAgentGrant, error) {
	grant.Access = strings.TrimSpace(grant.Access)
	if grant.Access != store.ExternalAgentAccessManage {
		if _, ok := ExternalAgentAccessScopes(grant.Access); !ok {
			return store.ExternalAgentGrant{}, ErrExternalAgentAccessInvalid
		}
		if len(grant.ManagementGrants) != 0 {
			return store.ExternalAgentGrant{}, ErrExternalAgentGrantInvalid
		}
	} else if len(grant.ManagementGrants) == 0 {
		return store.ExternalAgentGrant{}, ErrExternalAgentGrantInvalid
	}
	if err := normalizeExternalWorkspaceScope(&grant.WorkspaceScope); err != nil {
		return store.ExternalAgentGrant{}, err
	}
	if grant.LegacyBinding && (grant.WorkspaceScope.Mode != store.ExternalAgentWorkspaceModeSelected ||
		len(grant.WorkspaceScope.WorkspaceIDs) != 1 || grant.Access == store.ExternalAgentAccessManage) {
		return store.ExternalAgentGrant{}, ErrExternalAgentGrantInvalid
	}
	if err := normalizeExternalManagementGrants(&grant); err != nil {
		return store.ExternalAgentGrant{}, err
	}
	return grant, nil
}

func normalizeExternalWorkspaceScope(scope *store.ExternalAgentWorkspaceScope) error {
	scope.Mode = strings.TrimSpace(scope.Mode)
	switch scope.Mode {
	case store.ExternalAgentWorkspaceModeSelected:
		if len(scope.WorkspaceIDs) == 0 {
			return ErrExternalAgentGrantInvalid
		}
		seen := make(map[string]struct{}, len(scope.WorkspaceIDs))
		for i, id := range scope.WorkspaceIDs {
			id = strings.TrimSpace(id)
			if id == "" {
				return ErrExternalAgentGrantInvalid
			}
			if _, exists := seen[id]; exists {
				return ErrExternalAgentGrantInvalid
			}
			seen[id] = struct{}{}
			scope.WorkspaceIDs[i] = id
		}
		sort.Strings(scope.WorkspaceIDs)
	case store.ExternalAgentWorkspaceModeAllAccessible:
		if len(scope.WorkspaceIDs) != 0 {
			return ErrExternalAgentGrantInvalid
		}
		scope.WorkspaceIDs = []string{}
	default:
		return ErrExternalAgentGrantInvalid
	}
	return nil
}

func normalizeExternalManagementGrants(grant *store.ExternalAgentGrant) error {
	if grant.Access != store.ExternalAgentAccessManage {
		return nil
	}
	seen := make(map[string]struct{}, len(grant.ManagementGrants))
	for _, value := range grant.ManagementGrants {
		if _, ok := managementGrantKnown(value); !ok {
			return ErrExternalAgentGrantInvalid
		}
		if _, duplicate := seen[value]; duplicate {
			return ErrExternalAgentGrantInvalid
		}
		seen[value] = struct{}{}
	}
	base := false
	for _, value := range []string{
		store.ExternalAgentGrantTasks, store.ExternalAgentGrantSessions,
		store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantAgentProfiles,
	} {
		base = base || containsString(grant.ManagementGrants, value)
	}
	if !base || containsString(grant.ManagementGrants, store.ExternalAgentGrantConfigureExecution) &&
		!containsAny(grant.ManagementGrants, store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantAgentProfiles) ||
		containsString(grant.ManagementGrants, store.ExternalAgentGrantDelete) &&
			!containsAny(grant.ManagementGrants, store.ExternalAgentGrantTasks, store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantAgentProfiles) {
		return ErrExternalAgentGrantInvalid
	}
	ordered := make([]string, 0, len(seen))
	for _, value := range externalManagementGrantOrder {
		if _, ok := seen[value]; ok {
			ordered = append(ordered, value)
		}
	}
	grant.ManagementGrants = ordered
	return nil
}

func managementGrantKnown(value string) (string, bool) {
	for _, known := range externalManagementGrantOrder {
		if value == known {
			return known, true
		}
	}
	return "", false
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func containsAny(values []string, candidates ...string) bool {
	for _, candidate := range candidates {
		if containsString(values, candidate) {
			return true
		}
	}
	return false
}

func (s *Service) authorizeExternalWorkspace(ctx context.Context, workspaceID string, scopes []authz.Scope) error {
	if s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.Authorize == nil {
		return errors.New("external agent access is unavailable")
	}
	for _, scope := range scopes {
		if err := s.externalWorkspaceAccess.Authorize(ctx, workspaceID, scope); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) authorizeExternalAgentGrant(
	ctx context.Context, grant store.ExternalAgentGrant,
) ([]ExternalWorkspace, []string, error) {
	workspaces, err := s.externalGrantWorkspaces(ctx, grant.WorkspaceScope)
	if err != nil {
		return nil, nil, err
	}
	if grant.Access != store.ExternalAgentAccessManage {
		scopes, _ := ExternalAgentAccessScopes(grant.Access)
		allowed, err := s.anyWorkspaceWithScopes(ctx, workspaces, scopes)
		if err != nil {
			return nil, nil, err
		}
		if !allowed {
			return nil, nil, ErrExternalAgentWorkspaceForbidden

		}
		return workspaces, workspaceNames(workspaces), nil
	}
	for _, family := range grant.ManagementGrants {
		if family == store.ExternalAgentGrantConfigureExecution || family == store.ExternalAgentGrantDelete {
			continue
		}
		allowed, err := s.managementFamilyAvailable(ctx, grant, workspaces, family)
		if err != nil {
			return nil, nil, err
		}
		if !allowed {
			return nil, nil, ErrExternalAgentWorkspaceForbidden
		}
	}
	return workspaces, workspaceNames(workspaces), nil
}

func (s *Service) externalGrantWorkspaces(
	ctx context.Context, scope store.ExternalAgentWorkspaceScope,
) ([]ExternalWorkspace, error) {
	if s.externalWorkspaceAccess == nil {
		return nil, errors.New("external agent access is unavailable")
	}
	if scope.Mode == store.ExternalAgentWorkspaceModeAllAccessible {
		if s.externalWorkspaceAccess.List == nil {
			return nil, errors.New("external workspace discovery is unavailable")
		}
		workspaces, err := s.externalWorkspaceAccess.List(ctx)
		if err != nil {
			return nil, err
		}
		sort.Slice(workspaces, func(i, j int) bool { return workspaces[i].ID < workspaces[j].ID })
		for i, workspace := range workspaces {
			if workspace.ID == "" || i > 0 && workspaces[i-1].ID == workspace.ID {
				return nil, ErrExternalAgentGrantInvalid
			}
		}
		return workspaces, nil
	}
	workspaces := make([]ExternalWorkspace, 0, len(scope.WorkspaceIDs))
	for _, workspaceID := range scope.WorkspaceIDs {
		if err := s.authorizeExternalWorkspace(ctx, workspaceID, []authz.Scope{authz.ScopeWorkspaceRead}); err != nil {
			return nil, err
		}
		if s.externalWorkspaceAccess.Lookup == nil {
			return nil, errors.New("external workspace lookup is unavailable")
		}
		name, readable, err := s.externalWorkspaceAccess.Lookup(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
		if !readable {
			return nil, ErrExternalAgentWorkspaceNotFound
		}
		workspaces = append(workspaces, ExternalWorkspace{ID: workspaceID, Name: name})
	}
	return workspaces, nil
}

func (s *Service) anyWorkspaceWithScopes(
	ctx context.Context, workspaces []ExternalWorkspace, scopes []authz.Scope,
) (bool, error) {
	for _, workspace := range workspaces {
		allowed, err := s.workspaceHasScopes(ctx, workspace.ID, scopes)
		if err != nil {
			return false, err
		}
		if allowed {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) workspaceHasScopes(ctx context.Context, workspaceID string, scopes []authz.Scope) (bool, error) {
	for _, scope := range scopes {
		allowed, err := s.workspaceHasScope(ctx, workspaceID, scope)
		if err != nil || !allowed {
			return false, err
		}
	}
	return true, nil
}

func (s *Service) workspaceHasScope(ctx context.Context, workspaceID string, scope authz.Scope) (bool, error) {
	if s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.Authorize == nil {
		return false, errors.New("external agent access is unavailable")
	}
	err := s.externalWorkspaceAccess.Authorize(ctx, workspaceID, scope)
	if errors.Is(err, ErrExternalAgentWorkspaceForbidden) || errors.Is(err, ErrExternalAgentWorkspaceNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) managementFamilyAvailable(
	ctx context.Context, grant store.ExternalAgentGrant, workspaces []ExternalWorkspace, family string,
) (bool, error) {
	var scopes []authz.Scope
	switch family {
	case store.ExternalAgentGrantTasks:
		scopes = []authz.Scope{authz.ScopeTaskWrite}
	case store.ExternalAgentGrantSessions:
		return s.anyWorkspaceWithOneScope(ctx, workspaces, []authz.Scope{authz.ScopeSessionPrompt, authz.ScopeSessionControl})
	case store.ExternalAgentGrantWorkspaces:
		if grant.WorkspaceScope.Mode == store.ExternalAgentWorkspaceModeAllAccessible {
			return true, nil
		}
		allowed, err := s.anyWorkspaceWithOneScope(ctx, workspaces, []authz.Scope{authz.ScopeWorkspaceManage, authz.ScopeWorkspaceConfigure, authz.ScopeRepositoryManage})
		return allowed, err
	case store.ExternalAgentGrantAgentProfiles:
		allowed, err := s.organizationHasScope(ctx, authz.ScopeOrgConfigManage)
		if err != nil || allowed {
			return allowed, err
		}
		return s.anyOfficeWorkspaceWithManageScope(ctx, workspaces)
	default:
		return false, ErrExternalAgentGrantInvalid
	}
	return s.anyWorkspaceWithScopes(ctx, workspaces, scopes)
}

func (s *Service) anyOfficeWorkspaceWithManageScope(
	ctx context.Context,
	workspaces []ExternalWorkspace,
) (bool, error) {
	if s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.OfficeWorkspace == nil {
		return false, nil
	}
	for _, workspace := range workspaces {
		isOffice, err := s.externalWorkspaceAccess.OfficeWorkspace(ctx, workspace.ID)
		if err != nil {
			return false, err
		}
		if !isOffice {
			continue
		}
		allowed, err := s.workspaceHasScope(ctx, workspace.ID, authz.ScopeWorkspaceManage)
		if err != nil {
			return false, err
		}
		if allowed {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) anyWorkspaceWithOneScope(
	ctx context.Context, workspaces []ExternalWorkspace, scopes []authz.Scope,
) (bool, error) {
	for _, workspace := range workspaces {
		for _, scope := range scopes {
			allowed, err := s.workspaceHasScope(ctx, workspace.ID, scope)
			if err != nil {
				return false, err
			}
			if allowed {
				return true, nil
			}
		}
	}
	return false, nil
}

func (s *Service) organizationHasScope(ctx context.Context, scope authz.Scope) (bool, error) {
	if s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.AuthorizeOrganization == nil {
		return false, nil
	}
	err := s.externalWorkspaceAccess.AuthorizeOrganization(ctx, scope)
	if errors.Is(err, ErrExternalAgentWorkspaceForbidden) {
		return false, nil
	}
	return err == nil, err
}

func workspaceNames(workspaces []ExternalWorkspace) []string {
	names := make([]string, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace.Name != "" {
			names = append(names, workspace.Name)
		}
	}
	return names
}

func (s *Service) externalGrantCanManage(
	ctx context.Context, grant store.ExternalAgentGrant, workspaces []ExternalWorkspace,
) (bool, error) {
	for _, family := range grant.ManagementGrants {
		if family == store.ExternalAgentGrantConfigureExecution || family == store.ExternalAgentGrantDelete {
			continue
		}
		allowed, err := s.managementFamilyAvailable(ctx, grant, workspaces, family)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, nil
}

// ListTokens returns the account's tokens with current external grant status.
func (s *Service) ListTokens(ctx context.Context, userID string) ([]*store.APIToken, error) {
	tokens, err := s.store.ListAPITokensByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, token := range tokens {
		grant, err := s.externalAgentGrantForToken(ctx, token.ID)
		if err != nil {
			return nil, err
		}
		if grant == nil {
			token.Kind = store.APITokenKindPersonalAccess
			continue
		}
		token.Kind = store.APITokenKindExternalAgent
		if grant.LegacyBinding {
			err = s.decorateLegacyAPIToken(ctx, token, *grant)
		} else {
			err = s.decorateExtendedAPIToken(ctx, token, *grant)
		}
		if err != nil {
			return nil, err
		}
	}
	return tokens, nil
}

func (s *Service) externalAgentGrantForToken(ctx context.Context, tokenID string) (*store.ExternalAgentGrant, error) {
	stored, err := s.store.GetExternalAgentGrant(ctx, tokenID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, s.lookupUnavailable("external_agent", "grant_read", err)
	}
	grant, err := NormalizeExternalAgentGrant(*stored)
	if err != nil {
		return nil, ErrExternalAgentGrantInvalid
	}
	return &grant, nil
}

func (s *Service) decorateLegacyAPIToken(ctx context.Context, token *store.APIToken, grant store.ExternalAgentGrant) error {
	token.WorkspaceID = &grant.WorkspaceScope.WorkspaceIDs[0]
	token.Access = &grant.Access
	token.Kind = store.APITokenKindExternalAgent
	token.Status = store.ExternalAgentStatusActive
	if token.ExpiresAt != nil && !time.Now().UTC().Before(*token.ExpiresAt) {
		token.Status = store.ExternalAgentStatusExpired
	}
	identity, knownCaller := authn.IdentityFromContext(ctx)
	if (knownCaller && !identity.CanUseExternalAgentCredentials()) ||
		s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.Lookup == nil {
		if token.Status == store.ExternalAgentStatusActive {
			token.Status = store.ExternalAgentStatusWorkspaceUnavailable
		}
		return nil
	}
	name, readable, err := s.externalWorkspaceAccess.Lookup(ctx, *token.WorkspaceID)
	if err != nil {
		return s.lookupUnavailable("external_agent", "workspace_read", err)
	}
	if !readable {
		if token.Status == store.ExternalAgentStatusActive {
			token.Status = store.ExternalAgentStatusWorkspaceUnavailable
		}
		return nil
	}
	token.WorkspaceName = name
	return nil
}

func (s *Service) decorateExtendedAPIToken(
	ctx context.Context, token *store.APIToken, grant store.ExternalAgentGrant,
) error {
	if identity, ok := authn.IdentityFromContext(ctx); ok && !identity.CanUseExternalAgentCredentials() {
		setExtendedTokenFields(token, grant, nil, false)
		if token.Status == store.ExternalAgentStatusActive {
			token.Status = store.ExternalAgentStatusWorkspaceUnavailable
		}
		return nil
	}
	workspaces, err := s.externalGrantWorkspacesForList(ctx, grant.WorkspaceScope)
	if err != nil {
		return err
	}
	canManage := false
	if grant.Access == store.ExternalAgentAccessManage &&
		(token.ExpiresAt == nil || time.Now().UTC().Before(*token.ExpiresAt)) {
		canManage, err = s.externalGrantCanManage(ctx, grant, workspaces)
		if err != nil {
			return err
		}
	}
	setExtendedTokenFields(token, grant, workspaceNames(workspaces), canManage)
	return nil
}

func (s *Service) externalGrantWorkspacesForList(
	ctx context.Context, scope store.ExternalAgentWorkspaceScope,
) ([]ExternalWorkspace, error) {
	if scope.Mode == store.ExternalAgentWorkspaceModeAllAccessible {
		if s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.List == nil {
			return nil, s.lookupUnavailable("external_agent", "workspace_list", errors.New("workspace discovery is unavailable"))
		}
		workspaces, err := s.externalWorkspaceAccess.List(ctx)
		if err != nil {
			return nil, s.lookupUnavailable("external_agent", "workspace_list", err)
		}
		sort.Slice(workspaces, func(i, j int) bool { return workspaces[i].ID < workspaces[j].ID })
		return workspaces, nil
	}
	workspaces := make([]ExternalWorkspace, 0, len(scope.WorkspaceIDs))
	if s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.Lookup == nil {
		return nil, s.lookupUnavailable("external_agent", "workspace_read", errors.New("workspace lookup is unavailable"))
	}
	for _, workspaceID := range scope.WorkspaceIDs {
		name, readable, err := s.externalWorkspaceAccess.Lookup(ctx, workspaceID)
		if err != nil {
			return nil, s.lookupUnavailable("external_agent", "workspace_read", err)
		}
		if readable {
			workspaces = append(workspaces, ExternalWorkspace{ID: workspaceID, Name: name})
		}
	}
	return workspaces, nil
}

func setExtendedTokenFields(
	token *store.APIToken, grant store.ExternalAgentGrant, names []string, canManage bool,
) {
	access := grant.Access
	token.Access = &access
	token.WorkspaceScope = &grant.WorkspaceScope
	managementGrants := append([]string{}, grant.ManagementGrants...)
	token.ManagementGrants = &managementGrants
	workspaceNamesValue := append([]string{}, names...)
	token.WorkspaceNames = &workspaceNamesValue
	unavailable := 0
	if grant.WorkspaceScope.Mode == store.ExternalAgentWorkspaceModeSelected {
		unavailable = len(grant.WorkspaceScope.WorkspaceIDs) - len(names)
	}
	token.UnavailableWorkspaceCount = &unavailable
	if grant.Access == store.ExternalAgentAccessManage {
		canManageValue := canManage
		if token.ExpiresAt != nil && !time.Now().UTC().Before(*token.ExpiresAt) {
			canManageValue = false
		}
		token.CanManage = &canManageValue
	}
	token.Kind = store.APITokenKindExternalAgent
	token.Status = store.ExternalAgentStatusActive
	if token.ExpiresAt != nil && !time.Now().UTC().Before(*token.ExpiresAt) {
		token.Status = store.ExternalAgentStatusExpired
	} else if unavailable > 0 {
		token.Status = store.ExternalAgentStatusWorkspaceUnavailable
	}
}

// ResolveExternalAgentToken authenticates a kandev_agent_ bearer and returns
// the normalized grant plus the token owner's real identity.
func (s *Service) ResolveExternalAgentToken(
	ctx context.Context, token string,
) (authn.Identity, authn.ExternalAgentBinding, bool, error) {
	if !IsExternalAgentTokenFormat(token) {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
	}
	record, err := s.store.GetAPITokenByHash(ctx, HashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
		}
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, s.lookupUnavailable("external_agent", "token_read", err)
	}
	grant, err := s.externalAgentGrantForToken(ctx, record.ID)
	if err != nil {
		if errors.Is(err, ErrExternalAgentGrantInvalid) {
			return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
		}
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, err
	}
	if grant == nil {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
	}
	now := time.Now().UTC()
	if record.ExpiresAt != nil && !now.Before(*record.ExpiresAt) {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
	}
	identity, active, err := s.resolveExternalAgentTokenOwner(ctx, record.UserID, record.ID)
	if err != nil || !active {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, err
	}
	if record.LastUsedAt == nil || now.Sub(*record.LastUsedAt) > sessionTouchInterval {
		_ = s.store.TouchAPIToken(ctx, record.ID, now)
	}
	return identity, bindingForExternalGrant(record.ID, *grant), true, nil
}

func (s *Service) resolveExternalAgentTokenOwner(ctx context.Context, userID, tokenID string) (authn.Identity, bool, error) {
	user, err := s.activeUser(ctx, userID)
	if err != nil {
		if errors.Is(err, errAccountInactive) || errors.Is(err, sql.ErrNoRows) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable("external_agent", "account_read", err)
	}
	identity := identityOf(user, "", tokenID)
	if !identity.CanUseExternalAgentCredentials() {
		return authn.Identity{}, false, nil
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil {
		return authn.Identity{}, false, s.lookupUnavailable("external_agent", "organization_read", err)
	}
	if !usable {
		return authn.Identity{}, false, nil
	}
	return identity, true, nil
}

func bindingForExternalGrant(tokenID string, grant store.ExternalAgentGrant) authn.ExternalAgentBinding {
	binding := authn.ExternalAgentBinding{
		TokenID: tokenID, WorkspaceMode: grant.WorkspaceScope.Mode,
		WorkspaceIDs: append([]string{}, grant.WorkspaceScope.WorkspaceIDs...),
		Access:       grant.Access, ManagementGrants: append([]string{}, grant.ManagementGrants...), Extended: !grant.LegacyBinding,
	}
	if grant.WorkspaceScope.Mode == store.ExternalAgentWorkspaceModeSelected && len(grant.WorkspaceScope.WorkspaceIDs) == 1 {
		binding.WorkspaceID = grant.WorkspaceScope.WorkspaceIDs[0]
	}
	return binding
}
