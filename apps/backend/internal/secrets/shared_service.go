package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

// sharedSecretNotPermittedError reports that the account is not eligible for a
// Shared secret under the secret's current use policy and workspace role. Its
// safe reason is the only detail that may reach a launch error.
type sharedSecretNotPermittedError struct{}

func (sharedSecretNotPermittedError) Error() string {
	return "shared secret is not available to this account"
}

// SafeSecretReason returns the stable user-facing reason code.
func (sharedSecretNotPermittedError) SafeSecretReason() string {
	return "shared_secret_not_permitted"
}

// ErrSharedSecretNotPermitted reports that the account is not eligible for a
// Shared secret under the secret's current use policy and workspace role.
var ErrSharedSecretNotPermitted error = sharedSecretNotPermittedError{}

// ErrSecretActorRequired rejects authenticated runtime resolution without an account.
var ErrSecretActorRequired = errors.New("secret resolution requires an authenticated actor")

// ErrSharedSecretNotTransferable reports that copy or move was requested for a
// workspace-owned secret. Shared secrets cannot leave their workspace.
var ErrSharedSecretNotTransferable = errors.New("shared secrets cannot be copied or moved")

// ErrForbidden reports that the caller can read the workspace but lacks the
// scope required to change or reveal a Shared secret.
var ErrForbidden = errors.New("forbidden")

// SharedSecretAuthority resolves a workspace decision for one account. An
// empty user ID resolves the caller from the context. The backend app wires it
// to the task service's WorkspaceDecisionByID so the secrets package stays
// independent of task storage.
type SharedSecretAuthority func(context.Context, string, string) (authz.Decision, error)

// WorkspaceSecretUse describes one runtime resolution of a workspace secret.
// ValidateOnly checks eligibility without recording a use or releasing a value.
type WorkspaceSecretUse struct {
	TaskID          string
	SessionID       string
	AutomationRunID string
	EnvKey          string
	ActorUserID     string
	ValidateOnly    bool
}

// RuntimeResolver resolves workspace secret values into a task environment.
// The runtime lifecycle depends on this narrow interface so it never decides
// shared-secret eligibility itself.
type RuntimeResolver interface {
	ResolveWorkspaceValue(ctx context.Context, use WorkspaceSecretUse, secretID, workspaceID string) (string, error)
}

// RuntimeRevisionResolver resolves a workspace secret value together with the
// transient nonce-derived revision from the same authorized release snapshot.
type RuntimeRevisionResolver interface {
	ResolveWorkspaceValueWithRevision(ctx context.Context, use WorkspaceSecretUse, secretID, workspaceID string) (string, string, error)
}

// SetSharedSecretAuthority wires workspace-role resolution for Shared secrets.
func (s *Service) SetSharedSecretAuthority(authority SharedSecretAuthority) {
	s.sharedAuthority = authority
}

// SetAuthEnabled reports whether account authentication is enforced. Shared
// ownership is unavailable while authentication is off.
func (s *Service) SetAuthEnabled(enabled func() bool) {
	s.authEnabled = enabled
}

// SetSharedSecretUsageEnrichers wires display-name lookups for usage records.
// A failed lookup leaves the field empty rather than hiding the use.
func (s *Service) SetSharedSecretUsageEnrichers(
	actorName func(context.Context, string) (string, error),
	taskTitle func(context.Context, string) (string, error),
) {
	s.sharedActorName = actorName
	s.sharedTaskTitle = taskTitle
}

func (s *Service) authenticationEnabled() bool {
	return s.authEnabled != nil && s.authEnabled()
}

// sharedStore returns the store's shared-secret surface, or nil.
func (s *Service) sharedStore() SharedSecretStore {
	shared, _ := s.store.(SharedSecretStore)
	return shared
}

// sharedDecision resolves a workspace decision for a Shared secret.
func (s *Service) sharedDecision(ctx context.Context, workspaceID, userID string) (authz.Decision, error) {
	if s.sharedAuthority == nil {
		return authz.Denied(), fmt.Errorf("shared secret authority is unavailable")
	}
	return s.sharedAuthority(ctx, workspaceID, userID)
}

// requireSharedManagement enforces the immutable management authority of a Shared secret.
func (s *Service) requireSharedManagement(ctx context.Context, workspaceID string, teamManaged ...bool) error {
	decision, err := s.sharedDecision(ctx, workspaceID, "")
	if err != nil {
		return err
	}
	if !decision.CanRead() {
		return ErrWorkspaceAccessDenied
	}
	if !authz.CanManageTeamResource(decision, len(teamManaged) > 0 && teamManaged[0]) {
		return ErrForbidden
	}
	return nil
}

// requireSharedRead enforces workspace.read for listing or reading metadata.
func (s *Service) requireSharedRead(ctx context.Context, workspaceID string) (authz.Decision, error) {
	decision, err := s.sharedDecision(ctx, workspaceID, "")
	if err != nil {
		return authz.Denied(), err
	}
	if !decision.CanRead() {
		return decision, ErrWorkspaceAccessDenied
	}
	return decision, nil
}

// SharedSecretUsable reports whether an account may use a Shared secret under
// its current policy and workspace role. A lookup failure denies use.
func (s *Service) SharedSecretUsable(ctx context.Context, secret *Secret, userID string) (bool, error) {
	if secret == nil || normalizeOwnerKind(secret.OwnerKind) != OwnerKindWorkspace {
		return false, nil
	}
	if userID == "" {
		if identity, ok := authn.IdentityFromContext(ctx); ok && !identity.Synthetic {
			userID = identity.UserID
		}
	}
	if s.authenticationEnabled() && userID == "" {
		return false, nil
	}
	decision, err := s.sharedDecision(ctx, secret.WorkspaceID, userID)
	if err != nil {
		return false, err
	}
	if !decision.CanRead() {
		return false, nil
	}
	switch normalizeUsePolicy(secret.UsePolicy) {
	case UsePolicyOwner:
		return decision.Role == authz.WorkspaceRoleOwner, nil
	case UsePolicyCollaborators:
		return decision.Role == authz.WorkspaceRoleOwner || decision.Role == authz.WorkspaceRoleCollaborator || decision.Role == authz.WorkspaceRoleMaintainer, nil
	default:
		return false, nil
	}
}

// resolvePersonalWorkspaceValue applies the existing personal reveal path. It
// reports handled=false when the row is not a personal secret in the workspace.
func (s *Service) resolvePersonalWorkspaceValue(
	ctx context.Context,
	use WorkspaceSecretUse,
	secretID, workspaceID string,
) (string, bool, error) {
	if _, err := s.getStoredForWorkspace(ctx, secretID, workspaceID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", false, nil
		}
		return "", true, err
	}
	value, err := s.revealPersonalWorkspaceValue(ctx, secretID, workspaceID)
	if use.ValidateOnly {
		return "", true, err
	}
	return value, true, err
}

// revealPersonalWorkspaceValue decrypts a visible personal Workspace secret.
func (s *Service) revealPersonalWorkspaceValue(ctx context.Context, secretID, workspaceID string) (string, error) {
	if scoped, ok := s.store.(ScopedSecretStore); ok {
		return scoped.RevealForWorkspace(ctx, secretID, workspaceID)
	}
	return s.store.Reveal(ctx, secretID)
}

// ResolveWorkspaceValue resolves one workspace secret into a task environment.
// A Shared secret is recorded before its value is released. A usage-record
// failure fails closed.
func (s *Service) ResolveWorkspaceValue(
	ctx context.Context,
	use WorkspaceSecretUse,
	secretID, workspaceID string,
) (string, error) {
	value, _, err := s.ResolveWorkspaceValueWithRevision(ctx, use, secretID, workspaceID)
	return value, err
}

// ResolveWorkspaceValueWithRevision returns the value and the nonce-derived
// revision from the same authorized Shared or Org snapshot. Unsupported
// personal releases return an empty revision.
func (s *Service) ResolveWorkspaceValueWithRevision(
	ctx context.Context,
	use WorkspaceSecretUse,
	secretID, workspaceID string,
) (string, string, error) {
	if IsOrgSecretID(secretID) {
		return s.resolveOrgValueWithRevision(ctx, use, secretID, workspaceID)
	}
	if err := s.requireWorkspaceSecretActor(ctx); err != nil {
		return "", "", err
	}
	if secretID == "" || workspaceID == "" {
		return "", "", fmt.Errorf("%w: %s", ErrNotFound, secretID)
	}
	if value, handled, err := s.resolvePersonalWorkspaceValue(ctx, use, secretID, workspaceID); handled {
		return value, "", err
	}
	return s.resolveSharedValueWithRevision(ctx, use, secretID, workspaceID)
}

func (s *Service) requireWorkspaceSecretActor(ctx context.Context) error {
	if !s.authenticationEnabled() {
		return nil
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic || identity.UserID == "" {
		return ErrSecretActorRequired
	}
	return nil
}

func (s *Service) resolveSharedValueWithRevision(
	ctx context.Context,
	use WorkspaceSecretUse,
	secretID, workspaceID string,
) (string, string, error) {
	shared := s.sharedStore()
	if shared == nil {
		return "", "", fmt.Errorf("%w: shared secret is unavailable", ErrNotFound)
	}
	secret, value, revision, err := shared.RevealSharedSnapshot(ctx, secretID, workspaceID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", "", fmt.Errorf("%w: shared secret is unavailable", ErrNotFound)
		}
		return "", "", redactedSharedSecretError{err}
	}
	actorUserID := use.ActorUserID
	if actorUserID == "" {
		actorUserID = scopeOwner(ctx)
	}
	if err := s.authorizeSharedInput(ctx, secret, value, use, actorUserID); err != nil {
		return "", "", err
	}
	if use.ValidateOnly {
		return "", revision, nil
	}
	if err := s.recordReleasedSharedSecret(ctx, shared, secret, use, actorUserID); err != nil {
		return "", "", err
	}
	return value, revision, nil
}

func (s *Service) authorizeSharedInput(
	ctx context.Context,
	secret *Secret,
	value string,
	use WorkspaceSecretUse,
	actorUserID string,
) error {
	usable, err := s.SharedSecretUsable(ctx, secret, actorUserID)
	if err != nil || !usable {
		return fmt.Errorf("%w: environment key %q", ErrSharedSecretNotPermitted, use.EnvKey)
	}
	if strings.TrimSpace(value) == "" || strings.ContainsRune(value, '\x00') {
		return ErrSharedSecretNotPermitted
	}
	return nil
}

// RecordReleasedSharedSecret records the restricted exposure of one Shared
// secret release before the value is returned. Operational logs identify only
// the consuming task/session and key, never the stored secret target.
func (s *Service) recordReleasedSharedSecret(
	ctx context.Context,
	shared SharedSecretStore,
	secret *Secret,
	use WorkspaceSecretUse,
	actorUserID string,
) error {
	if err := shared.InsertSharedSecretUse(ctx, &SharedSecretUse{
		SecretID: secret.ID, WorkspaceID: secret.WorkspaceID, TaskID: use.TaskID,
		SessionID: use.SessionID, AutomationRunID: use.AutomationRunID,
		ActorUserID: actorUserID, EnvKey: use.EnvKey,
	}); err != nil {
		return fmt.Errorf("record shared secret use: %w", redactedSharedUseError{err})
	}
	if s.logger != nil {
		s.logger.Info("shared secret used",
			zap.String("task_id", use.TaskID),
			zap.String("session_id", use.SessionID),
			zap.String("env_key", use.EnvKey),
		)
	}
	return nil
}

// redactedSharedUseError keeps the usage-store cause available to errors.Is and
// errors.As while preventing target identifiers in an underlying driver error
// from reaching operational logs or launch errors.
type redactedSharedUseError struct{ err error }

func (e redactedSharedUseError) Error() string { return "shared secret use recording failed" }
func (e redactedSharedUseError) Unwrap() error { return e.err }

// redactedSharedSecretError hides target identifiers from reveal failures while
// preserving the underlying cause for errors.Is and errors.As.
type redactedSharedSecretError struct{ err error }

func (e redactedSharedSecretError) Error() string { return "shared secret resolution failed" }
func (e redactedSharedSecretError) Unwrap() error { return e.err }

// RecordSharedSecretUse records a delivery that bypassed ResolveWorkspaceValue,
// such as an owner grant on a Shared secret. Personal secret IDs are a no-op so
// the same recorder can serve every Workspace grant.
func (s *Service) RecordSharedSecretUse(
	ctx context.Context,
	use WorkspaceSecretUse,
	secretID, workspaceID string,
) error {
	return s.recordSharedSecretUse(ctx, use, secretID, workspaceID, false)
}

// RecordGrantedSharedSecretUse records a release authorized by an owner grant
// so prompt and shell admission can honor the active grant.
func (s *Service) RecordGrantedSharedSecretUse(
	ctx context.Context,
	use WorkspaceSecretUse,
	secretID, workspaceID string,
) error {
	return s.recordSharedSecretUse(ctx, use, secretID, workspaceID, true)
}

func (s *Service) recordSharedSecretUse(
	ctx context.Context,
	use WorkspaceSecretUse,
	secretID, workspaceID string,
	grantAuthorized bool,
) error {
	shared := s.sharedStore()
	if shared == nil {
		return fmt.Errorf("shared secret storage is unavailable")
	}
	secret, err := shared.GetShared(ctx, secretID, workspaceID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	actorUserID := use.ActorUserID
	if actorUserID == "" {
		actorUserID = scopeOwner(ctx)
	}
	if err := shared.InsertSharedSecretUse(ctx, &SharedSecretUse{
		SecretID: secret.ID, WorkspaceID: secret.WorkspaceID, TaskID: use.TaskID,
		SessionID: use.SessionID, AutomationRunID: use.AutomationRunID,
		ActorUserID: actorUserID, EnvKey: use.EnvKey, GrantAuthorized: grantAuthorized,
	}); err != nil {
		return fmt.Errorf("record shared secret use: %w", redactedSharedUseError{err})
	}
	return nil
}

// ListSharedSecretUses returns the newest uses of a Shared secret for a manager.
func (s *Service) ListSharedSecretUses(ctx context.Context, secretID, workspaceID string, limit int) ([]*SharedSecretUse, error) {
	shared := s.sharedStore()
	if shared == nil {
		return nil, fmt.Errorf("shared secret storage is unavailable")
	}
	secret, err := shared.GetShared(ctx, secretID, workspaceID)
	if err != nil {
		return nil, err
	}
	if err := s.requireSharedManagement(ctx, secret.WorkspaceID, secret.TeamManaged); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	uses, err := shared.ListSharedSecretUses(ctx, secretID, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	for _, use := range uses {
		if use == nil {
			continue
		}
		if s.sharedActorName != nil && use.ActorUserID != "" {
			name, nameErr := s.sharedActorName(ctx, use.ActorUserID)
			if nameErr == nil {
				use.ActorName = name
			}
		}
		if s.sharedTaskTitle != nil && use.TaskID != "" {
			title, titleErr := s.sharedTaskTitle(ctx, use.TaskID)
			if titleErr == nil {
				use.TaskTitle = title
			}
		}
	}
	return uses, nil
}

// AuthorizeSharedSecretTaskUse enforces current eligibility for prompt and
// shell admission to a task that received a Shared secret.
func (s *Service) AuthorizeSharedSecretTaskUse(ctx context.Context, taskID, userID string) error {
	shared := s.sharedStore()
	if shared == nil {
		return nil
	}
	uses, err := shared.SharedSecretUsesForTask(ctx, taskID)
	if err != nil {
		return err
	}
	return s.authorizeSharedSecretTaskUses(ctx, uses, userID)
}

func (s *Service) authorizeSharedSecretTaskUses(ctx context.Context, uses []*SharedSecretUse, userID string) error {
	shared := s.sharedStore()
	if shared == nil {
		return nil
	}
	bySecret := make(map[string][]*SharedSecretUse)
	for _, use := range uses {
		if use != nil && use.SecretID != "" && use.OwnerKind != OwnerKindOrg {
			bySecret[use.SecretID] = append(bySecret[use.SecretID], use)
		}
	}
	for secretID, secretUses := range bySecret {
		workspaceID := secretUses[0].WorkspaceID
		if workspaceID == "" {
			return ErrSharedSecretNotPermitted
		}
		secret, err := shared.GetShared(ctx, secretID, workspaceID)
		if errors.Is(err, ErrNotFound) {
			if !s.deletedSharedSecretOwnerAllowed(ctx, workspaceID, userID) {
				return ErrSharedSecretNotPermitted
			}
			continue
		}
		if err != nil {
			return err
		}
		if s.sharedUseGrantedFor(secretUses, userID) {
			// The task service checks the protected run's grant before this
			// admission, so an active grant can stand in for the use policy.
			continue
		}
		usable, err := s.SharedSecretUsable(ctx, secret, userID)
		if err != nil || !usable {
			return ErrSharedSecretNotPermitted
		}
	}
	return nil
}

// sharedUseGrantedFor reports whether one recorded use was released by an owner
// grant to this caller.
func (s *Service) sharedUseGrantedFor(uses []*SharedSecretUse, userID string) bool {
	for _, use := range uses {
		if use != nil && use.GrantAuthorized && use.ActorUserID != "" && use.ActorUserID == userID {
			return true
		}
	}
	return false
}

// deletedSharedSecretOwnerAllowed keeps an existing task usable for the current
// workspace owner after its Shared secret is deleted. Every other account is
// denied because the policy that authorized the value can no longer be read.
func (s *Service) deletedSharedSecretOwnerAllowed(ctx context.Context, workspaceID, userID string) bool {
	decision, err := s.sharedDecision(ctx, workspaceID, userID)
	return err == nil && decision.CanRead() && decision.Role == authz.WorkspaceRoleOwner
}
