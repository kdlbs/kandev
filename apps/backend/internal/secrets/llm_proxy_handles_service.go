package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
)

var (
	// ErrLLMProxyHandlesRequireAuth is returned when protected handles are used
	// without multi-user authentication enabled.
	ErrLLMProxyHandlesRequireAuth = errors.New("admin-bound secret-use handles require multi-user authentication")
	// ErrLLMProxyCredentialAuthRequired reports authoritative loss of access to
	// an ordinary workspace secret or a protected handle.
	ErrLLMProxyCredentialAuthRequired = errors.New("llm proxy credential access is no longer authorized")
	// ErrLLMProxyCredentialUnavailable reports a retryable handle or authority
	// lookup failure.
	ErrLLMProxyCredentialUnavailable = errors.New("llm proxy credential authorization is unavailable")
	// ErrLLMProxyHandleValidation marks a caller-supplied handle payload or
	// route that cannot be accepted.
	ErrLLMProxyHandleValidation = errors.New("invalid llm proxy handle request")
)

// LLMProxyHandleRouteValidator resolves one server-owned route and validates or
// selects its auth kind. It returns the selected kind.
type LLMProxyHandleRouteValidator func(ctx context.Context, routeID, authKind string) (string, error)

// SetLLMProxyHandleRouteValidator wires the server route registry.
func (s *Service) SetLLMProxyHandleRouteValidator(validator LLMProxyHandleRouteValidator) {
	s.handleRouteValidator = validator
}

func (s *Service) handleStore() LLMProxySecretHandleStore {
	if s.store == nil {
		return nil
	}
	if store, ok := s.store.(LLMProxySecretHandleStore); ok {
		return store
	}
	if userVisible, ok := s.store.(*UserVisibleStore); ok && userVisible.store != nil {
		if store, ok := userVisible.store.(LLMProxySecretHandleStore); ok {
			return store
		}
	}
	return nil
}

func (s *Service) requireMultiUser(ctx context.Context) error {
	if !s.authenticationEnabled() {
		return ErrLLMProxyHandlesRequireAuth
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic {
		return ErrLLMProxyHandlesRequireAuth
	}
	return nil
}

// requireLiveAdmin requires the current request identity to be a real
// installation administrator. Workspace ownership alone is not enough to bind
// or revoke a key that other members can use.
func (s *Service) requireLiveAdmin(ctx context.Context) error {
	if err := s.requireMultiUser(ctx); err != nil {
		return err
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic || !identity.IsAdmin() {
		return ErrForbidden
	}
	return nil
}

// CreateLLMProxyHandle binds one encrypted upstream key to an admin-owned
// workspace handle. Only secret.manage in that workspace may create it.
func (s *Service) CreateLLMProxyHandle(
	ctx context.Context,
	workspaceID string,
	req *CreateLLMProxySecretHandleRequest,
) (*LLMProxySecretHandle, error) {
	if err := s.requireLiveAdmin(ctx); err != nil {
		return nil, err
	}
	store := s.handleStore()
	if store == nil {
		return nil, fmt.Errorf("%w: protected handle storage is unavailable", ErrLLMProxyCredentialUnavailable)
	}
	if req == nil {
		return nil, fmt.Errorf("%w: handle payload is required", ErrLLMProxyHandleValidation)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 100 {
		return nil, fmt.Errorf("%w: name must be 1-100 bytes", ErrLLMProxyHandleValidation)
	}
	if req.Value == "" || len(req.Value) > 10000 {
		return nil, fmt.Errorf("%w: value must be 1-10000 characters", ErrLLMProxyHandleValidation)
	}
	routeID := strings.TrimSpace(req.RouteID)
	if err := llmproxy.ValidateRouteID(routeID); err != nil {
		return nil, fmt.Errorf("%w: route is invalid", ErrLLMProxyHandleValidation)
	}
	if s.handleRouteValidator == nil {
		return nil, fmt.Errorf("%w: server route registry is unavailable", ErrLLMProxyCredentialUnavailable)
	}
	selectedKind, err := s.handleRouteValidator(ctx, routeID, strings.TrimSpace(req.AuthKind))
	if err != nil {
		return nil, fmt.Errorf("%w: route is unavailable", ErrLLMProxyHandleValidation)
	}
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrWorkspaceAccessDenied
	}
	if err := s.requireSharedManagement(ctx, workspaceID); err != nil {
		return nil, err
	}
	handle := &LLMProxySecretHandle{
		WorkspaceID: workspaceID,
		Name:        name,
		RouteID:     routeID,
		AuthKind:    selectedKind,
		CreatedBy:   callerUserID(ctx),
	}
	if err := store.CreateLLMProxyHandle(ctx, handle, req.Value); err != nil {
		return nil, err
	}
	return handle, nil
}

// ListLLMProxyHandles returns metadata for handles the caller may reference.
func (s *Service) ListLLMProxyHandles(ctx context.Context, workspaceID string) ([]*LLMProxySecretHandle, error) {
	if err := s.requireMultiUser(ctx); err != nil {
		return nil, err
	}
	if err := s.AuthorizeLLMProxyCredentialUse(ctx, workspaceID, ""); err != nil {
		return nil, err
	}
	store := s.handleStore()
	if store == nil {
		return nil, fmt.Errorf("%w: protected handle storage is unavailable", ErrLLMProxyCredentialUnavailable)
	}
	return store.ListLLMProxyHandles(ctx, workspaceID)
}

// RevokeLLMProxyHandle deletes one workspace handle. The next Mode A2 stream
// resolves the handle again and receives auth_required.
func (s *Service) RevokeLLMProxyHandle(ctx context.Context, workspaceID, handleID string) error {
	if err := s.requireLiveAdmin(ctx); err != nil {
		return err
	}
	store := s.handleStore()
	if store == nil {
		return fmt.Errorf("%w: protected handle storage is unavailable", ErrLLMProxyCredentialUnavailable)
	}
	if strings.TrimSpace(handleID) == "" {
		return ErrNotFound
	}
	if err := s.requireSharedManagement(ctx, workspaceID); err != nil {
		return err
	}
	return store.DeleteLLMProxyHandle(ctx, handleID, workspaceID)
}

// ValidateLLMProxyHandleSelection verifies a profile selection against current
// handle metadata and the caller's live workspace entitlement. It does not
// decrypt the value.
func (s *Service) ValidateLLMProxyHandleSelection(
	ctx context.Context,
	handleID, workspaceID, routeID, authKind string,
) error {
	if err := s.requireMultiUser(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(handleID) == "" {
		return ErrNotFound
	}
	store := s.handleStore()
	if store == nil {
		return fmt.Errorf("protected handle storage is unavailable")
	}
	handle, err := store.GetLLMProxyHandleForWorkspace(ctx, handleID, workspaceID)
	if err != nil {
		return err
	}
	if handle.RouteID != routeID || handle.AuthKind != authKind {
		return fmt.Errorf("%w: handle metadata does not match the selected route", ErrLLMProxyCredentialAuthRequired)
	}
	return s.AuthorizeLLMProxyCredentialUse(ctx, workspaceID, "")
}

// AuthorizeLLMProxyCredentialUse proves the live account still has
// session-prompt access to the task workspace. An empty userID resolves the
// caller from the context.
func (s *Service) AuthorizeLLMProxyCredentialUse(ctx context.Context, workspaceID, userID string) error {
	return s.AuthorizeLLMProxyCredentialUseForActor(ctx, workspaceID, userID, false)
}

// AuthorizeLLMProxyCredentialUseForActor applies the same workspace decision
// while preserving a committed synthetic actor. Synthetic actors are accepted
// only when authentication is disabled.
func (s *Service) AuthorizeLLMProxyCredentialUseForActor(
	ctx context.Context,
	workspaceID, userID string,
	synthetic bool,
) error {
	if strings.TrimSpace(workspaceID) == "" {
		return ErrLLMProxyCredentialAuthRequired
	}
	if s.authenticationEnabled() && synthetic {
		return ErrLLMProxyCredentialAuthRequired
	}
	if s.authenticationEnabled() {
		if userID != "" {
			ctx = authn.WithIdentity(ctx, authn.Identity{UserID: userID})
		}
		identity, ok := authn.IdentityFromContext(ctx)
		if !ok || identity.Synthetic || identity.UserID == "" {
			return ErrLLMProxyCredentialAuthRequired
		}
	} else if synthetic {
		userID = ""
	}
	decision, err := s.sharedDecision(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, ErrWorkspaceAccessDenied) || errors.Is(err, ErrNotFound) {
			return ErrLLMProxyCredentialAuthRequired
		}
		return fmt.Errorf("%w: %v", ErrLLMProxyCredentialUnavailable, err)
	}
	if !decision.CanRead() || !decision.Has(authz.ScopeSessionPrompt) {
		return ErrLLMProxyCredentialAuthRequired
	}
	return nil
}

// AuthorizeLLMProxySecretReference applies the live workspace-membership check
// to an ordinary workspace-scoped secret. Global personal secrets keep their
// existing store-owned behavior.
func (s *Service) AuthorizeLLMProxySecretReference(
	ctx context.Context,
	secretID, workspaceID, userID string,
	synthetic bool,
) error {
	if strings.TrimSpace(secretID) == "" {
		return ErrLLMProxyCredentialAuthRequired
	}
	if userID != "" || synthetic {
		ctx = authn.WithIdentity(ctx, authn.Identity{UserID: userID, Synthetic: synthetic})
	}
	secret, err := s.getStoredForWorkspace(ctx, secretID, workspaceID)
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrWorkspaceAccessDenied) {
			return ErrLLMProxyCredentialAuthRequired
		}
		return fmt.Errorf("%w: %v", ErrLLMProxyCredentialUnavailable, err)
	}
	if normalizeStoredScope(secret.Scope) != ScopeWorkspace {
		return nil
	}
	if secret.WorkspaceID != workspaceID {
		return ErrLLMProxyCredentialAuthRequired
	}
	return s.AuthorizeLLMProxyCredentialUseForActor(ctx, workspaceID, userID, synthetic)
}

// ValidateLLMProxyHandleForActor checks existence, workspace, and current
// account access without decrypting the value. It is used at binding install
// and recovery before any worker start.
func (s *Service) ValidateLLMProxyHandleForActor(
	ctx context.Context,
	handleID, workspaceID, userID string,
) (*LLMProxySecretHandle, error) {
	if userID != "" {
		ctx = authn.WithIdentity(ctx, authn.Identity{UserID: userID})
	}
	if err := s.requireMultiUser(ctx); err != nil {
		return nil, ErrLLMProxyCredentialAuthRequired
	}
	store := s.handleStore()
	if store == nil {
		return nil, ErrLLMProxyCredentialUnavailable
	}
	handle, err := store.GetLLMProxyHandle(ctx, handleID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrLLMProxyCredentialAuthRequired
		}
		return nil, fmt.Errorf("%w: %v", ErrLLMProxyCredentialUnavailable, err)
	}
	if handle.WorkspaceID != workspaceID {
		return nil, ErrLLMProxyCredentialAuthRequired
	}
	if err := s.AuthorizeLLMProxyCredentialUse(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	return handle, nil
}

// RevealLLMProxyHandleForActor decrypts one handle only after current access is
// proven. It is called by the broker at stream time, never by ordinary secret
// APIs.
func (s *Service) RevealLLMProxyHandleForActor(
	ctx context.Context,
	handleID, workspaceID, userID string,
) (string, error) {
	handle, err := s.ValidateLLMProxyHandleForActor(ctx, handleID, workspaceID, userID)
	if err != nil {
		return "", err
	}
	store := s.handleStore()
	value, err := store.RevealLLMProxyHandle(ctx, handle.ID, handle.WorkspaceID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", ErrLLMProxyCredentialAuthRequired
		}
		return "", fmt.Errorf("%w: %v", ErrLLMProxyCredentialUnavailable, err)
	}
	if strings.TrimSpace(value) == "" {
		return "", ErrLLMProxyCredentialUnavailable
	}
	return value, nil
}

func callerUserID(ctx context.Context) string {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic {
		return ""
	}
	return identity.UserID
}
