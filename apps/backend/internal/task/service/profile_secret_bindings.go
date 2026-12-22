package service

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

type profileSecretBindingStore interface {
	ListProfileSecretBindings(context.Context, string) ([]models.ProfileSecretBinding, error)
	GetProfileSecretBinding(context.Context, string, string) (*models.ProfileSecretBinding, error)
	PatchProfileSecretBindingsAuthorized(context.Context, string, []models.ProfileSecretBindingPatch, func(context.Context) error) ([]models.ProfileSecretBinding, error)
}

type profileSlotAgentCatalog interface {
	ListAgents(context.Context) ([]*settingsmodels.Agent, error)
	ListAgentProfiles(context.Context, string) ([]*settingsmodels.AgentProfile, error)
}

type workspaceSlotSecretAuthority interface {
	GetOrgReference(context.Context, string, string) (*secrets.Secret, error)
	SharedSecretUsable(context.Context, *secrets.Secret, string) (bool, error)
}

const profileSlotStateBound = "bound"

// ProfileSecretSlotView is a metadata-only projection of a declared input.
type ProfileSecretSlotView struct {
	SlotID      string `json:"slot_id"`
	ProfileKind string `json:"profile_kind"`
	ProfileID   string `json:"profile_id"`
	ProfileName string `json:"profile_name"`
	Key         string `json:"key"`
	Revision    int64  `json:"revision"`
	SecretID    string `json:"secret_id,omitempty"`
	State       string `json:"state"`
	CanManage   bool   `json:"can_manage"`
}

// SetWorkspaceProfileSecretAuthority supplies existing eligibility policy only.
func (s *Service) SetWorkspaceProfileSecretAuthority(authority workspaceSlotSecretAuthority) {
	s.profileSlotSecrets = authority
	if validator, ok := s.agentProfileExecutorValidator.(interface {
		SetWorkspaceSlotValidator(func(context.Context, string, string) error)
	}); ok {
		validator.SetWorkspaceSlotValidator(func(ctx context.Context, slot, workspaceID string) error {
			_, err := s.ResolveWorkspaceProfileSecret(ctx, workspaceID, slot)
			return err
		})
	}
}

func (s *Service) profileSlotStore() (profileSecretBindingStore, error) {
	store, ok := s.workspaces.(profileSecretBindingStore)
	if !ok {
		return nil, errors.New("workspace credential storage unavailable")
	}
	return store, nil
}

func (s *Service) currentProfileSlotContext(ctx context.Context) (context.Context, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic || s.executorIdentityResolver == nil {
		return ctx, nil
	}
	current, active := s.executorIdentityResolver(ctx, identity.UserID)
	if !active {
		return ctx, ErrForbidden
	}
	return authn.WithIdentity(ctx, current), nil
}

func (s *Service) profileSlotDeclarations(ctx context.Context, workspaceID string) ([]ProfileSecretSlotView, error) {
	result := make([]ProfileSecretSlotView, 0)
	if catalog, ok := s.agentProfiles.(profileSlotAgentCatalog); ok {
		agents, err := catalog.ListAgents(ctx)
		if err != nil {
			return nil, err
		}
		for _, agent := range agents {
			profiles, err := catalog.ListAgentProfiles(ctx, agent.ID)
			if err != nil {
				return nil, err
			}
			for _, profile := range profiles {
				if profile.DeletedAt != nil || (profile.WorkspaceID != "" && profile.WorkspaceID != workspaceID) {
					continue
				}
				result = appendProfileEnvSlotViews(result, models.ProfileSecretKindAgent, profile.ID, profile.Name, profile.EnvVars)
				if profile.ProviderAPIKeyWorkspaceSlotID != "" {
					result = append(result, ProfileSecretSlotView{SlotID: profile.ProviderAPIKeyWorkspaceSlotID, ProfileKind: models.ProfileSecretKindAgent, ProfileID: profile.ID, ProfileName: profile.Name, Key: "provider_api_key", State: "unbound"})
				}
			}
		}
	}
	profiles, err := s.executors.ListAllExecutorProfiles(ctx)
	if err != nil {
		return nil, err
	}
	for _, profile := range profiles {
		if s.authorizeExecutorProfile(ctx, profile) != nil {
			continue
		}
		result = appendProfileEnvSlotViews(result, models.ProfileSecretKindExecutor, profile.ID, profile.Name, profile.EnvVars)
	}
	return result, nil
}

func appendProfileEnvSlotViews(result []ProfileSecretSlotView, kind, id, name string, env []models.ProfileEnvVar) []ProfileSecretSlotView {
	for _, entry := range env {
		if entry.WorkspaceSecretSlotID != "" {
			result = append(result, ProfileSecretSlotView{SlotID: entry.WorkspaceSecretSlotID, ProfileKind: kind, ProfileID: id, ProfileName: name, Key: entry.Key, State: "unbound"})
		}
	}
	return result
}

func (s *Service) validateProfileSlotSecret(ctx context.Context, workspaceID, id string) error {
	if secrets.IsInternalID(id) || s.profileSlotSecrets == nil {
		return ErrForbidden
	}
	if secrets.IsOrgSecretID(id) {
		_, err := s.profileSlotSecrets.GetOrgReference(ctx, id, workspaceID)
		return err
	}
	scoped, ok := s.secretStore.(secrets.WorkspaceSecretBindingStore)
	if !ok {
		return ErrForbidden
	}
	secret, err := scoped.GetBindableForWorkspace(ctx, id, workspaceID)
	if err != nil {
		return err
	}
	if secret.OwnerKind != secrets.OwnerKindWorkspace || secret.WorkspaceID != workspaceID {
		return ErrForbidden
	}
	identity, _ := authn.IdentityFromContext(ctx)
	usable, err := s.profileSlotSecrets.SharedSecretUsable(ctx, secret, identity.UserID)
	if err != nil {
		return err
	}
	if !usable {
		return ErrForbidden
	}
	return nil
}

func (s *Service) ListWorkspaceProfileSecretSlots(ctx context.Context, workspaceID string) ([]ProfileSecretSlotView, error) {
	ctx, err := s.currentProfileSlotContext(ctx)
	if err != nil {
		return nil, err
	}
	if err = s.AuthorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return nil, err
	}
	slots, err := s.profileSlotDeclarations(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	store, err := s.profileSlotStore()
	if err != nil {
		return nil, err
	}
	bindings, err := store.ListProfileSecretBindings(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	bySlot := make(map[string]models.ProfileSecretBinding, len(bindings))
	for _, binding := range bindings {
		bySlot[binding.SlotID] = binding
	}
	decision, err := s.WorkspaceDecisionByID(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for i := range slots {
		slot := &slots[i]
		slot.CanManage = decision.Has(authz.ScopeSecretManage)
		binding, ok := bySlot[slot.SlotID]
		if !ok {
			continue
		}
		slot.Revision = binding.Revision
		if binding.SecretID == "" {
			continue
		}
		slot.State = profileSlotStateBound
		if err := s.validateProfileSlotSecret(ctx, workspaceID, binding.SecretID); err != nil {
			if !profileSlotSecretUnavailable(err) {
				return nil, err
			}
			slot.State = "unavailable"
		} else if slot.CanManage {
			slot.SecretID = binding.SecretID
		}
	}
	return slots, nil
}

func (s *Service) PatchWorkspaceProfileSecretBindings(ctx context.Context, workspaceID string, patches []models.ProfileSecretBindingPatch) ([]ProfileSecretSlotView, error) {
	if len(patches) > 200 {
		return nil, fmt.Errorf("%w: too many changes", models.ErrInvalidProfileSecretBinding)
	}
	store, err := s.profileSlotStore()
	if err != nil {
		return nil, err
	}
	var declarations map[string]ProfileSecretSlotView
	authorize := func(callCtx context.Context) error {
		var authErr error
		declarations, authErr = s.authorizeProfileBindingPatch(callCtx, workspaceID, patches)
		return authErr
	}
	if err := authorize(ctx); err != nil {
		return nil, err
	}
	// Secret eligibility has its own coherent transaction. Do not nest its
	// SQLite writer inside the binding writer; runtime rechecks before release.
	for _, patch := range patches {
		if patch.SecretID != "" {
			if err := s.validateProfileSlotSecret(ctx, workspaceID, patch.SecretID); err != nil {
				if !profileSlotSecretUnavailable(err) {
					return nil, err
				}
				return nil, &models.ProfileSecretBindingError{SlotID: patch.SlotID, Err: models.ErrInvalidProfileSecretBinding}
			}
		}
	}
	written, err := store.PatchProfileSecretBindingsAuthorized(ctx, workspaceID, patches, authorize)
	if err != nil {
		return nil, err
	}
	result := profileSecretBindingAcknowledgements(written, declarations)
	if len(patches) > 0 {
		s.publishWorkspaceProfileSecretBindingsChanged(ctx, workspaceID)
	}
	return result, nil
}

func (s *Service) publishWorkspaceProfileSecretBindingsChanged(ctx context.Context, workspaceID string) {
	if s.eventBus == nil {
		return
	}
	event := bus.NewEvent(events.SecretChanged, "task-service", map[string]interface{}{
		"workspace_id": workspaceID,
	})
	if err := s.eventBus.Publish(context.WithoutCancel(ctx), events.SecretChanged, event); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to publish workspace secret binding change",
				zap.String("operation", "profile_secret_bindings_patch"),
				zap.String("failure", profileBindingPublishFailureCategory(err)))
		}
	}
}

func profileBindingPublishFailureCategory(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	default:
		return "publish_failed"
	}
}

func profileSlotSecretUnavailable(err error) bool {
	return errors.Is(err, ErrForbidden) || errors.Is(err, secrets.ErrForbidden) ||
		errors.Is(err, secrets.ErrNotFound) || errors.Is(err, secrets.ErrWorkspaceAccessDenied) ||
		errors.Is(err, secrets.ErrOrgSecretNotPermitted) || errors.Is(err, secrets.ErrSharedSecretNotPermitted)
}

func profileSecretBindingAcknowledgements(rows []models.ProfileSecretBinding, declarations map[string]ProfileSecretSlotView) []ProfileSecretSlotView {
	result := make([]ProfileSecretSlotView, 0, len(rows))
	for _, row := range rows {
		view := declarations[row.SlotID]
		view.Revision, view.SecretID, view.CanManage = row.Revision, row.SecretID, true
		view.State = "unbound"
		if row.SecretID != "" {
			view.State = profileSlotStateBound
		}
		result = append(result, view)
	}
	return result
}

// ResolveWorkspaceProfileSecret returns a current reference, never a value.
// Execution consumers must still enforce the secret's current use policy.
func (s *Service) ResolveWorkspaceProfileSecret(ctx context.Context, workspaceID, slotID string) (string, error) {
	ctx, err := s.currentProfileSlotContext(ctx)
	if err != nil {
		return "", err
	}
	if workspaceID == "" {
		return "", ErrForbidden
	}
	if err = s.AuthorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return "", err
	}
	store, err := s.profileSlotStore()
	if err != nil {
		return "", err
	}
	binding, err := store.GetProfileSecretBinding(ctx, workspaceID, slotID)
	if err != nil {
		return "", err
	}
	if binding == nil || binding.SecretID == "" {
		return "", ErrForbidden
	}
	if !s.profileSlotStillDeclared(ctx, workspaceID, binding) {
		return "", ErrForbidden
	}
	if err = s.validateProfileSlotSecret(ctx, workspaceID, binding.SecretID); err != nil {
		return "", err
	}
	return binding.SecretID, nil
}

func (s *Service) profileSlotStillDeclared(ctx context.Context, workspaceID string, binding *models.ProfileSecretBinding) bool {
	switch binding.ProfileKind {
	case models.ProfileSecretKindAgent:
		if s.agentProfiles == nil {
			return false
		}
		profile, err := s.agentProfiles.GetAgentProfile(ctx, binding.ProfileID)
		if err != nil || profile == nil || profile.DeletedAt != nil || (profile.WorkspaceID != "" && profile.WorkspaceID != workspaceID) {
			return false
		}
		if profile.ProviderAPIKeyWorkspaceSlotID == binding.SlotID {
			return true
		}
		return profileEnvHasSlot(profile.EnvVars, binding.SlotID)
	case models.ProfileSecretKindExecutor:
		profile, err := s.GetExecutorProfile(ctx, binding.ProfileID)
		return err == nil && profile != nil && profileEnvHasSlot(profile.EnvVars, binding.SlotID)
	}
	return false
}
func profileEnvHasSlot(env []models.ProfileEnvVar, slot string) bool {
	for _, entry := range env {
		if entry.WorkspaceSecretSlotID == slot {
			return true
		}
	}
	return false
}

func (s *Service) authorizeProfileBindingPatch(callCtx context.Context, workspaceID string, patches []models.ProfileSecretBindingPatch) (map[string]ProfileSecretSlotView, error) {
	var err error
	callCtx, err = s.currentProfileSlotContext(callCtx)
	if err != nil {
		return nil, err
	}
	if err = s.AuthorizeWorkspaceScope(callCtx, workspaceID, authz.ScopeSecretManage); err != nil {
		return nil, err
	}
	slots, err := s.profileSlotDeclarations(callCtx, workspaceID)
	if err != nil {
		return nil, err
	}
	declared := make(map[string]ProfileSecretSlotView, len(slots))
	for _, slot := range slots {
		declared[slot.SlotID] = slot
	}
	seen := make(map[string]bool, len(patches))
	for _, patch := range patches {
		slot, ok := declared[patch.SlotID]
		if !ok || slot.ProfileKind != patch.ProfileKind || slot.ProfileID != patch.ProfileID || seen[patch.SlotID] {
			return nil, models.ErrProfileSecretBindingConflict
		}
		seen[patch.SlotID] = true

	}
	return declared, nil
}
