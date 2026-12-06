package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
)

// ExternalAgentTokenTTL is the fixed validity of an external agent token.
const ExternalAgentTokenTTL = 30 * 24 * time.Hour

// ErrExternalAgentAccessInvalid reports an unknown external agent access level.
var ErrExternalAgentAccessInvalid = errors.New("invalid external agent access")

// ErrExternalAgentWorkspaceForbidden reports that the user can see the
// workspace but does not hold the scopes the requested access level needs.
var ErrExternalAgentWorkspaceForbidden = errors.New("insufficient workspace permissions")

// ErrExternalAgentWorkspaceNotFound reports that the workspace is absent or
// unreadable to the current user.
var ErrExternalAgentWorkspaceNotFound = errors.New("workspace not found")

// ExternalAgentAccessScopes lists the workspace scopes an access level needs.
// The highest level includes every scope of the lower ones.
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

// MintExternalAgentToken creates a workspace-bound external agent token.
// Returns the raw token exactly once.
func (s *Service) MintExternalAgentToken(
	ctx context.Context, userID, name, workspaceID, access string,
) (*store.APIToken, string, error) {
	name = strings.TrimSpace(name)
	workspaceID = strings.TrimSpace(workspaceID)
	access = strings.TrimSpace(access)
	if name == "" || len(name) > MaxTokenNameBytes || workspaceID == "" {
		return nil, "", ErrValidation
	}
	scopes, ok := ExternalAgentAccessScopes(access)
	if !ok {
		return nil, "", ErrExternalAgentAccessInvalid
	}
	if err := s.authorizeExternalWorkspace(ctx, workspaceID, scopes); err != nil {
		return nil, "", err
	}
	token, prefix, hash, err := GenerateExternalAgentToken()
	if err != nil {
		return nil, "", err
	}
	expires := time.Now().UTC().Add(ExternalAgentTokenTTL)
	record := &store.APIToken{
		UserID:      userID,
		Name:        name,
		Prefix:      prefix,
		TokenHash:   hash,
		ExpiresAt:   &expires,
		WorkspaceID: &workspaceID,
		Access:      &access,
	}
	if err := s.store.CreateAPIToken(ctx, record); err != nil {
		return nil, "", err
	}
	s.decorateAPIToken(ctx, record)
	return record, token, nil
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

// ListTokens returns the account's bearer token records, enriched with the
// derived kind and, for external agent tokens, their current binding status.
func (s *Service) ListTokens(ctx context.Context, userID string) ([]*store.APIToken, error) {
	tokens, err := s.store.ListAPITokensByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, token := range tokens {
		s.decorateAPIToken(ctx, token)
	}
	return tokens, nil
}

func (s *Service) decorateAPIToken(ctx context.Context, token *store.APIToken) {
	if token == nil {
		return
	}
	if !token.IsExternalAgent() {
		token.Kind = store.APITokenKindPersonalAccess
		return
	}
	token.Kind = store.APITokenKindExternalAgent
	token.Status = store.ExternalAgentStatusActive
	if token.ExpiresAt != nil && !time.Now().UTC().Before(*token.ExpiresAt) {
		token.Status = store.ExternalAgentStatusExpired
	}
	if s.externalWorkspaceAccess == nil || s.externalWorkspaceAccess.Lookup == nil {
		if token.Status == store.ExternalAgentStatusActive {
			token.Status = store.ExternalAgentStatusWorkspaceUnavailable
		}
		return
	}
	name, readable, err := s.externalWorkspaceAccess.Lookup(ctx, *token.WorkspaceID)
	if err != nil || !readable {
		if token.Status == store.ExternalAgentStatusActive {
			token.Status = store.ExternalAgentStatusWorkspaceUnavailable
		}
		return
	}
	token.WorkspaceName = name
}

// ResolveExternalAgentToken authenticates a kandev_agent_ bearer. The returned
// identity is the token owner's real identity; the binding narrows it to one
// workspace and access level. Non-external bearers return false without a
// database read so established credential paths keep their own semantics.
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
	if !record.IsExternalAgent() {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
	}
	now := time.Now().UTC()
	if record.ExpiresAt != nil && !now.Before(*record.ExpiresAt) {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
	}
	if _, ok := ExternalAgentAccessScopes(*record.Access); !ok {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
	}
	user, err := s.activeUser(ctx, record.UserID)
	if err != nil {
		if errors.Is(err, errAccountInactive) || errors.Is(err, sql.ErrNoRows) {
			return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
		}
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, s.lookupUnavailable("external_agent", "account_read", err)
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, s.lookupUnavailable("external_agent", "organization_read", err)
	}
	if !usable {
		return authn.Identity{}, authn.ExternalAgentBinding{}, false, nil
	}
	if record.LastUsedAt == nil || now.Sub(*record.LastUsedAt) > sessionTouchInterval {
		_ = s.store.TouchAPIToken(ctx, record.ID, now)
	}
	return identityOf(user, "", record.ID), authn.ExternalAgentBinding{
		TokenID:     record.ID,
		WorkspaceID: *record.WorkspaceID,
		Access:      *record.Access,
	}, true, nil
}
