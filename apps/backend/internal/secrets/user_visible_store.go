package secrets

import (
	"context"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

const (
	integrationTokenKeySuffix             = "token"
	internalSSHIdentitySecretPrefix       = "ssh-identity:"
	internalGitHubSecretPrefix            = "github:"
	internalRuntimeSecretPrefix           = "kandev-runtime:"
	internalAutomationWebhookSecretPrefix = "automation-webhook:"
	internalPluginSecretPrefix            = "plugin:"
)

// IsWorkspaceIntegrationID identifies backend-generated workspace or instance
// credential keys. Personal provider accounts and arbitrary secret IDs stay scoped.
func IsWorkspaceIntegrationID(id string) bool {
	parts := strings.Split(id, ":")
	if len(parts) < 3 || parts[1] == "" {
		return false
	}
	switch parts[0] {
	case "jira":
		return len(parts) == 3 && (parts[2] == integrationTokenKeySuffix || parts[2] == "oauth_access_token" || parts[2] == "oauth_refresh_token")
	case "linear", "gitlab":
		return len(parts) == 3 && parts[2] == integrationTokenKeySuffix
	case "sentry":
		return isSentryIntegrationKey(parts)
	case "github":
		return isGitHubWorkspaceIntegrationKey(parts)
	default:
		return false
	}
}

func isSentryIntegrationKey(parts []string) bool {
	if len(parts) == 3 {
		return parts[2] == integrationTokenKeySuffix
	}
	return len(parts) == 4 && parts[1] == "instance" && parts[2] != "" && parts[3] == integrationTokenKeySuffix
}

func isGitHubWorkspaceIntegrationKey(parts []string) bool {
	if parts[1] != "workspace" || len(parts) < 4 || parts[2] == "" {
		return false
	}
	if len(parts) == 4 {
		return parts[3] == "pat"
	}
	return len(parts) >= 6 && parts[3] == "host" && parts[4] != "" && parts[len(parts)-1] == "pat"
}

// IsInternalID reports whether a secret is owned by backend infrastructure
// and must never be listed, revealed, or selected as an agent credential.
func IsInternalID(id string) bool {
	normalized := strings.ToLower(strings.TrimSpace(id))
	return IsWorkspaceIntegrationID(id) ||
		strings.HasPrefix(normalized, internalSSHIdentitySecretPrefix) ||
		strings.HasPrefix(normalized, internalGitHubSecretPrefix) ||
		strings.HasPrefix(normalized, internalRuntimeSecretPrefix) ||
		strings.HasPrefix(normalized, internalAutomationWebhookSecretPrefix) ||
		strings.HasPrefix(normalized, internalPluginSecretPrefix)
}

// UserVisibleStore restricts a SecretStore to user-managed credentials. The
// underlying store remains available to integration services for their
// deterministic internal keys.
type UserVisibleStore struct {
	store SecretStore
	// scoped carries both the scope-aware read/lifecycle surface and the
	// transfer surface the wrapper exposes to the service.
	scoped userVisibleScopedStore
}

// userVisibleScopedStore is the store surface UserVisibleStore forwards:
// scope-aware reads/lifecycle plus atomic scope transfers.
type userVisibleScopedStore interface {
	ScopedSecretStore
	SecretTransferStore
}

// NewUserVisibleStore wraps a SecretStore, returning a store that exposes
// only user-managed credentials; it returns nil when store is nil.
func NewUserVisibleStore(store SecretStore) SecretStore {
	if store == nil {
		return nil
	}
	scoped, _ := store.(userVisibleScopedStore)
	return &UserVisibleStore{store: store, scoped: scoped}
}

// Create creates a secret owned by the current user.
func (s *UserVisibleStore) Create(ctx context.Context, secret *SecretWithValue) error {
	if secret != nil && IsInternalID(secret.ID) {
		return internalSecretNotFound(secret.ID)
	}
	return s.store.Create(ctx, secret)
}

// Get returns the global user-visible secret with the given id, treating
// internal ids and non-global scopes as not found.
func (s *UserVisibleStore) Get(ctx context.Context, id string) (*Secret, error) {
	if IsInternalID(id) {
		return nil, internalSecretNotFound(id)
	}
	secret, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if normalizeStoredScope(secret.Scope) != ScopeGlobal {
		return nil, internalSecretNotFound(id)
	}
	return secret, nil
}

// Reveal returns the plaintext value of the user-visible secret with the given id.
func (s *UserVisibleStore) Reveal(ctx context.Context, id string) (string, error) {
	if IsInternalID(id) {
		return "", internalSecretNotFound(id)
	}
	if s.scoped != nil {
		return s.scoped.RevealGlobal(ctx, id)
	}
	return s.store.Reveal(ctx, id)
}

// Update updates the user-visible secret with the given id.
func (s *UserVisibleStore) Update(ctx context.Context, id string, req *UpdateSecretRequest) error {
	if IsInternalID(id) {
		return internalSecretNotFound(id)
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return s.store.Update(ctx, id, req)
}

// Delete deletes the user-visible secret with the given id.
func (s *UserVisibleStore) Delete(ctx context.Context, id string) error {
	if IsInternalID(id) {
		return internalSecretNotFound(id)
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return s.store.Delete(ctx, id)
}

// UpdateForWorkspace updates a visible Global or same-workspace secret after
// the service has authorized access to the requested workspace.
func (s *UserVisibleStore) UpdateForWorkspace(ctx context.Context, id, workspaceID string, req *UpdateSecretRequest) error {
	if _, err := s.GetForWorkspace(ctx, id, workspaceID); err != nil {
		return err
	}
	return s.store.Update(ctx, id, req)
}

// DeleteForWorkspace removes a visible Global or same-workspace secret after
// the service has authorized access to the requested workspace.
func (s *UserVisibleStore) DeleteForWorkspace(ctx context.Context, id, workspaceID string) error {
	if _, err := s.GetForWorkspace(ctx, id, workspaceID); err != nil {
		return err
	}
	return s.store.Delete(ctx, id)
}

// List returns all user-visible (non-internal) secrets.
func (s *UserVisibleStore) List(ctx context.Context) ([]*SecretListItem, error) {
	if s.scoped != nil {
		return s.ListScoped(ctx, SecretListOptions{Scope: ScopeGlobal})
	}
	items, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	visible := make([]*SecretListItem, 0, len(items))
	for _, item := range items {
		if item != nil && !IsInternalID(item.ID) {
			visible = append(visible, item)
		}
	}
	return visible, nil
}

// ListScoped returns user-visible secrets matching the given scope options.
func (s *UserVisibleStore) ListScoped(ctx context.Context, opts SecretListOptions) ([]*SecretListItem, error) {
	if opts.Scope == "" {
		opts.Scope = ScopeGlobal
	}
	if s.scoped == nil {
		if opts.Scope == ScopeGlobal {
			return s.List(ctx)
		}
		return nil, fmt.Errorf("workspace-scoped secret storage is unavailable")
	}
	items, err := s.scoped.ListScoped(ctx, opts)
	if err != nil {
		return nil, err
	}
	return filterInternalSecretItems(items), nil
}

// GetForWorkspace returns the user-visible secret with the given id scoped to the workspace.
func (s *UserVisibleStore) GetForWorkspace(ctx context.Context, id, workspaceID string) (*Secret, error) {
	if IsInternalID(id) {
		return nil, internalSecretNotFound(id)
	}
	if s.scoped == nil {
		return nil, fmt.Errorf("workspace-scoped secret storage is unavailable")
	}
	return s.scoped.GetForWorkspace(ctx, id, workspaceID)
}

// GetLLMProxyHandleForWorkspace forwards metadata-only protected-handle reads
// for admission checks.
func (s *UserVisibleStore) GetLLMProxyHandleForWorkspace(
	ctx context.Context,
	id, workspaceID string,
) (*LLMProxySecretHandle, error) {
	reader, ok := s.store.(LLMProxyHandleMetadataReader)
	if !ok {
		return nil, ErrNotFound
	}
	return reader.GetLLMProxyHandleForWorkspace(ctx, id, workspaceID)
}

// GetBindableForWorkspace returns a personal or Shared Workspace secret for
// repository binding validation.
func (s *UserVisibleStore) GetBindableForWorkspace(ctx context.Context, id, workspaceID string) (*Secret, error) {
	if IsInternalID(id) {
		return nil, internalSecretNotFound(id)
	}
	bindable, ok := s.store.(WorkspaceSecretBindingStore)
	if !ok {
		if s.scoped == nil {
			return nil, fmt.Errorf("workspace-scoped secret storage is unavailable")
		}
		return s.scoped.GetForWorkspace(ctx, id, workspaceID)
	}
	return bindable.GetBindableForWorkspace(ctx, id, workspaceID)
}

// RevealGlobal returns the plaintext value of the global user-visible secret with the given id.
func (s *UserVisibleStore) RevealGlobal(ctx context.Context, id string) (string, error) {
	if IsInternalID(id) {
		return "", internalSecretNotFound(id)
	}
	if s.scoped != nil {
		return s.scoped.RevealGlobal(ctx, id)
	}
	return s.store.Reveal(ctx, id)
}

// RevealForWorkspace returns the plaintext value of the user-visible secret with the given id scoped to the workspace.
func (s *UserVisibleStore) RevealForWorkspace(ctx context.Context, id, workspaceID string) (string, error) {
	if IsInternalID(id) {
		return "", internalSecretNotFound(id)
	}
	if s.scoped != nil {
		return s.scoped.RevealForWorkspace(ctx, id, workspaceID)
	}
	if _, err := s.GetForWorkspace(ctx, id, workspaceID); err != nil {
		return "", err
	}
	return s.store.Reveal(ctx, id)
}

// DeleteWorkspaceSecrets deletes all user-visible secrets scoped to the given workspace.
func (s *UserVisibleStore) DeleteWorkspaceSecrets(ctx context.Context, workspaceID string) error {
	if s.scoped == nil {
		return fmt.Errorf("workspace-scoped secret storage is unavailable")
	}
	return s.scoped.DeleteWorkspaceSecrets(ctx, workspaceID)
}

// CopyScoped copies the user-visible secret to the target scope after the destination verifier approves.
func (s *UserVisibleStore) CopyScoped(ctx context.Context, sourceID, sourceWorkspaceID string, targetScope SecretScope, targetWorkspaceID string, requestedName *string, verifyDestination func(context.Context) error) (*Secret, error) {
	if IsInternalID(sourceID) {
		return nil, internalSecretNotFound(sourceID)
	}
	if s.scoped == nil {
		return nil, fmt.Errorf("workspace-scoped secret storage is unavailable")
	}
	return s.scoped.CopyScoped(ctx, sourceID, sourceWorkspaceID, targetScope, targetWorkspaceID, requestedName, verifyDestination)
}

// MoveScoped moves the user-visible secret to the target scope after the destination verifier approves.
func (s *UserVisibleStore) MoveScoped(ctx context.Context, sourceID, sourceWorkspaceID string, targetScope SecretScope, targetWorkspaceID string, requestedName *string, verifyDestination func(context.Context) error) (*Secret, error) {
	if IsInternalID(sourceID) {
		return nil, internalSecretNotFound(sourceID)
	}
	if s.scoped == nil {
		return nil, fmt.Errorf("workspace-scoped secret storage is unavailable")
	}
	return s.scoped.MoveScoped(ctx, sourceID, sourceWorkspaceID, targetScope, targetWorkspaceID, requestedName, verifyDestination)
}

// DeleteWorkspaceSecretsTx deletes workspace-scoped user-visible secrets inside the given transaction.
func (s *UserVisibleStore) DeleteWorkspaceSecretsTx(ctx context.Context, tx *sqlx.Tx, workspaceID string) error {
	if s.scoped == nil {
		return fmt.Errorf("workspace-scoped secret storage is unavailable")
	}
	transactional, ok := s.scoped.(WorkspaceSecretTransactionalDeleter)
	if !ok {
		return fmt.Errorf("transactional workspace-scoped secret storage is unavailable")
	}
	return transactional.DeleteWorkspaceSecretsTx(ctx, tx, workspaceID)
}

// SharedSecretStore forwarding. The service authorizes every call before it
// reaches this wrapper; internal ids stay invisible.

func (s *UserVisibleStore) CreateShared(ctx context.Context, secret *SecretWithValue) error {
	if secret != nil && IsInternalID(secret.ID) {
		return internalSecretNotFound(secret.ID)
	}
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.CreateShared(ctx, secret)
}

func (s *UserVisibleStore) GetShared(ctx context.Context, id, workspaceID string) (*Secret, error) {
	if IsInternalID(id) {
		return nil, internalSecretNotFound(id)
	}
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return nil, fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.GetShared(ctx, id, workspaceID)
}

func (s *UserVisibleStore) RevealShared(ctx context.Context, id, workspaceID string) (string, error) {
	if IsInternalID(id) {
		return "", internalSecretNotFound(id)
	}
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return "", fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.RevealShared(ctx, id, workspaceID)
}

func (s *UserVisibleStore) RevealSharedSnapshot(ctx context.Context, id, workspaceID string) (*Secret, string, string, error) {
	if IsInternalID(id) {
		return nil, "", "", internalSecretNotFound(id)
	}
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return nil, "", "", fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.RevealSharedSnapshot(ctx, id, workspaceID)
}

func (s *UserVisibleStore) SharedSecretRevision(ctx context.Context, id, workspaceID string) (string, error) {
	if IsInternalID(id) {
		return "", internalSecretNotFound(id)
	}
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return "", fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.SharedSecretRevision(ctx, id, workspaceID)
}

func (s *UserVisibleStore) UpdateShared(ctx context.Context, id, workspaceID string, req *UpdateSecretRequest) error {
	if IsInternalID(id) {
		return internalSecretNotFound(id)
	}
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.UpdateShared(ctx, id, workspaceID, req)
}

func (s *UserVisibleStore) DeleteShared(ctx context.Context, id, workspaceID string) error {
	if IsInternalID(id) {
		return internalSecretNotFound(id)
	}
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.DeleteShared(ctx, id, workspaceID)
}

func (s *UserVisibleStore) ListShared(ctx context.Context, workspaceID string) ([]*SecretListItem, error) {
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return nil, fmt.Errorf("shared secret storage is unavailable")
	}
	items, err := shared.ListShared(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	return filterInternalSecretItems(items), nil
}

func (s *UserVisibleStore) InsertSharedSecretUse(ctx context.Context, use *SharedSecretUse) error {
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.InsertSharedSecretUse(ctx, use)
}

func (s *UserVisibleStore) ListSharedSecretUses(ctx context.Context, secretID, workspaceID string, limit int) ([]*SharedSecretUse, error) {
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return nil, fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.ListSharedSecretUses(ctx, secretID, workspaceID, limit)
}

func (s *UserVisibleStore) SharedSecretIDsForTask(ctx context.Context, taskID string) ([]string, error) {
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return nil, fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.SharedSecretIDsForTask(ctx, taskID)
}

func (s *UserVisibleStore) SharedSecretUsesForTask(ctx context.Context, taskID string) ([]*SharedSecretUse, error) {
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return nil, fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.SharedSecretUsesForTask(ctx, taskID)
}

func (s *UserVisibleStore) SharedSecretWorkspaceIDForTaskSecret(ctx context.Context, secretID string) (string, error) {
	shared, ok := s.store.(SharedSecretStore)
	if !ok {
		return "", fmt.Errorf("shared secret storage is unavailable")
	}
	return shared.SharedSecretWorkspaceIDForTaskSecret(ctx, secretID)
}

// The wrapped store is owned and closed by the repository container.
func (s *UserVisibleStore) Close() error { return nil }

// internalSecretNotFound returns the store's sentinel not-found error annotated with the given secret id.
func internalSecretNotFound(id string) error {
	return fmt.Errorf("%w: %s", ErrNotFound, id)
}

// filterInternalSecretItems returns only the user-managed items, dropping internal ones.
func filterInternalSecretItems(items []*SecretListItem) []*SecretListItem {
	visible := make([]*SecretListItem, 0, len(items))
	for _, item := range items {
		if item != nil && !IsInternalID(item.ID) {
			visible = append(visible, item)
		}
	}
	return visible
}
