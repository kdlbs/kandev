package automation

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type PersonalCredentialBindingValidator interface {
	ValidatePersonalCredentialBindings(context.Context, *Automation, []PersonalCredentialBindingInput) ([]AutomationCredentialChoice, error)
}

type CredentialRepositoryReader interface {
	GetRepository(context.Context, string) (*taskmodels.Repository, error)
}

type CredentialSecretStore interface {
	GetForWorkspace(context.Context, string, string) (*secrets.Secret, error)
	RevealForWorkspace(context.Context, string, string) (string, error)
}

type CredentialOwnerContext func(context.Context, string) (context.Context, error)

// SharedSecretEligibility reports whether an account may use a workspace-owned
// secret under its current policy and workspace role.
type SharedSecretEligibility func(context.Context, *secrets.Secret, string) (bool, error)

// SharedSecretUseRecorder records a Shared secret released outside the ordinary
// runtime resolver, such as an owner grant on an automation.
type SharedSecretUseRecorder func(context.Context, secrets.WorkspaceSecretUse, string, string) error

// SetSharedSecretEligibility wires Shared-secret use checks into projection.
func (s *Service) SetSharedSecretEligibility(checker SharedSecretEligibility) {
	s.sharedSecretEligibility = checker
}

// SetSharedSecretUseRecorder wires the usage record written before a granted
// Shared secret is released to an automation run.
func (s *Service) SetSharedSecretUseRecorder(recorder SharedSecretUseRecorder) {
	s.sharedSecretUseRecorder = recorder
}

type credentialChoiceViewer struct {
	identity      authn.Identity
	hasIdentity   bool
	ownerID       string
	ownerRevision int64
}

func (v credentialChoiceViewer) authenticatedUserIs(userID string) bool {
	return v.hasIdentity && !v.identity.Synthetic && v.identity.UserID == userID
}

func (v credentialChoiceViewer) canGrantWorkspace() bool {
	return v.authenticatedUserIs(v.ownerID) && v.ownerRevision > 0
}

func (s *Service) SetPersonalCredentialBindingValidator(validator PersonalCredentialBindingValidator) {
	s.personalCredentialValidator = validator
}

func (s *Service) SetWorkspaceCredentialGrantDependencies(
	ownerLookup func(context.Context, string) (string, error),
	repositories CredentialRepositoryReader,
	secretStore CredentialSecretStore,
	ownerContext CredentialOwnerContext,
	creatorAccess CredentialCreatorAccess,
) {
	s.workspaceOwnerLookup = ownerLookup
	s.credentialRepositoryReader = repositories
	s.credentialSecretStore = secretStore
	s.credentialOwnerContext = ownerContext
	s.credentialCreatorAccess = creatorAccess
}

func (s *Service) SetWorkspaceCredentialOwnerRevisionLookup(lookup func(context.Context, string) (int64, error)) {
	s.workspaceOwnerRevisionLookup = lookup
}

func (s *Service) SetCredentialCreatorNameLookup(lookup func(context.Context, string) (string, error)) {
	s.credentialCreatorNameLookup = lookup
}

func (s *Service) projectCredentialChoices(ctx context.Context, a *Automation) (*Automation, error) {
	if a == nil {
		return nil, nil
	}
	rows, err := s.store.credentialChoices(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	viewer, err := s.credentialChoiceViewer(ctx, a)
	if err != nil {
		return nil, err
	}
	a.CanManageCredentialChoices = !viewer.hasIdentity || viewer.identity.Synthetic || viewer.identity.UserID == a.CreatedByUserID
	a.CredentialChoices = make([]CredentialChoiceProjection, 0, len(rows))
	seen, err := s.projectSavedCredentialChoices(ctx, a, rows, viewer)
	if err != nil {
		return nil, err
	}
	if err := s.projectCurrentWorkspaceCredentialChoices(ctx, a, viewer, seen); err != nil {
		return nil, err
	}
	a.CanTriggerNow = automationCanTriggerNow(ctx, a)
	return a, nil
}

func (s *Service) credentialChoiceViewer(ctx context.Context, a *Automation) (credentialChoiceViewer, error) {
	identity, hasIdentity := authn.IdentityFromContext(ctx)
	viewer := credentialChoiceViewer{identity: identity, hasIdentity: hasIdentity}
	if !hasIdentity || identity.Synthetic || s.workspaceOwnerLookup == nil {
		return viewer, nil
	}
	ownerID, err := s.workspaceOwnerLookup(ctx, a.WorkspaceID)
	if err != nil {
		return credentialChoiceViewer{}, err
	}
	viewer.ownerID = ownerID
	if s.workspaceOwnerRevisionLookup == nil {
		return viewer, nil
	}
	viewer.ownerRevision, err = s.workspaceOwnerRevisionLookup(ctx, a.WorkspaceID)
	return viewer, err
}

func (s *Service) projectSavedCredentialChoices(
	ctx context.Context,
	a *Automation,
	rows []AutomationCredentialChoice,
	viewer credentialChoiceViewer,
) (map[string]struct{}, error) {
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		projection, err := s.projectSavedCredentialChoice(ctx, a, row, viewer)
		if err != nil {
			return nil, err
		}
		a.CredentialChoices = append(a.CredentialChoices, projection)
		seen[credentialChoiceProjectionKey(projection.RepositoryID, projection.Key)] = struct{}{}
	}
	return seen, nil
}

func (s *Service) projectSavedCredentialChoice(
	ctx context.Context,
	a *Automation,
	row AutomationCredentialChoice,
	viewer credentialChoiceViewer,
) (CredentialChoiceProjection, error) {
	projection := CredentialChoiceProjection{
		Kind: row.Kind, ProfileID: row.ProfileID, RepositoryID: row.RepositoryID,
		Key: row.Key, State: row.State,
	}
	if row.Kind == CredentialChoiceWorkspace {
		if err := s.projectSavedWorkspaceCredential(ctx, a, row, viewer, &projection); err != nil {
			return CredentialChoiceProjection{}, err
		}
	}
	if viewer.authenticatedUserIs(row.CreatorUserID) && row.Kind == CredentialChoicePersonal {
		projection.SecretID = row.SecretID
		projection.SecretName = row.SecretName
	}
	return projection, nil
}

func (s *Service) projectSavedWorkspaceCredential(
	ctx context.Context,
	a *Automation,
	row AutomationCredentialChoice,
	viewer credentialChoiceViewer,
	projection *CredentialChoiceProjection,
) error {
	stale, err := s.workspaceCredentialChoiceIsStale(ctx, a, row, viewer.ownerID, viewer.ownerRevision)
	if err != nil {
		return err
	}
	if stale && row.State == CredentialChoiceGranted {
		projection.State = CredentialChoiceStale
	}
	binding, err := s.workspaceCredentialBindingProjection(
		ctx, a, row.RepositoryID, row.Key, viewer,
	)
	if err != nil {
		return err
	}
	if binding.SharedAvailable {
		projection.State = CredentialChoiceSharedAvailable
	}
	projection.CanGrant = binding.CanGrant
	projection.SecretName = binding.SecretName
	projection.BindingUpdatedAt = binding.BindingUpdatedAt
	projection.WorkspaceOwnerRevision = viewer.ownerRevision
	if viewer.authenticatedUserIs(viewer.ownerID) {
		projection.Revision = row.Revision
		projection.CanRevoke = row.Revision > 0 &&
			(row.State == CredentialChoiceGranted || row.State == CredentialChoiceStale)
		if binding.CanGrant && s.credentialCreatorNameLookup != nil {
			projection.CreatorName, err = s.credentialCreatorNameLookup(ctx, a.CreatedByUserID)
		}
	}
	return err
}

func (s *Service) projectCurrentWorkspaceCredentialChoices(
	ctx context.Context,
	a *Automation,
	viewer credentialChoiceViewer,
	seen map[string]struct{},
) error {
	for _, selected := range a.Repositories {
		if selected.RepositoryID == "" || s.credentialRepositoryReader == nil {
			continue
		}
		if err := s.projectRepositoryWorkspaceChoices(ctx, a, viewer, selected.RepositoryID, seen); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) projectRepositoryWorkspaceChoices(
	ctx context.Context,
	a *Automation,
	viewer credentialChoiceViewer,
	repositoryID string,
	seen map[string]struct{},
) error {
	repository, err := s.credentialRepositoryReader.GetRepository(ctx, repositoryID)
	if err != nil {
		return err
	}
	if repository == nil || repository.WorkspaceID != a.WorkspaceID {
		return nil
	}
	for _, binding := range repository.SecretBindings {
		key := credentialChoiceProjectionKey(repositoryID, binding.Key)
		if _, exists := seen[key]; exists {
			continue
		}
		projection, err := s.workspaceCredentialBindingProjection(
			ctx, a, repositoryID, binding.Key, viewer,
		)
		if err != nil {
			return err
		}
		if !projection.IsWorkspaceSecret {
			continue
		}
		state := CredentialChoiceApproval
		if projection.SharedAvailable {
			state = CredentialChoiceSharedAvailable
		}
		choice := CredentialChoiceProjection{
			Kind: CredentialChoiceWorkspace, RepositoryID: repositoryID, Key: binding.Key,
			State: state, SecretName: projection.SecretName, CanGrant: projection.CanGrant,
			BindingUpdatedAt: projection.BindingUpdatedAt, WorkspaceOwnerRevision: viewer.ownerRevision,
		}
		if choice.CanGrant && s.credentialCreatorNameLookup != nil {
			name, nameErr := s.credentialCreatorNameLookup(ctx, a.CreatedByUserID)
			if nameErr != nil {
				return nameErr
			}
			choice.CreatorName = name
		}
		a.CredentialChoices = append(a.CredentialChoices, choice)
		seen[key] = struct{}{}
	}
	return nil
}

func automationCanTriggerNow(ctx context.Context, a *Automation) bool {
	if a == nil || !a.Enabled {
		return false
	}
	if len(a.CredentialChoices) == 0 {
		return true
	}
	if hasNonSharedCredentialChoices(a.CredentialChoices) {
		if err := validateCredentialChoiceSettings(a, a.Triggers); err != nil {
			return false
		}
	}
	for _, choice := range a.CredentialChoices {
		if choice.Kind == CredentialChoiceWorkspace && !automationSelectsRepository(a, choice.RepositoryID) {
			continue
		}
		if choice.State != CredentialChoiceSelected && choice.State != CredentialChoiceGranted &&
			choice.State != CredentialChoiceSharedAvailable {
			return false
		}
	}
	identity, ok := authn.IdentityFromContext(ctx)
	return !ok || identity.Synthetic || identity.UserID == a.CreatedByUserID
}

// workspaceBindingProjection is the safe projection of one repository binding
// for the automation editor.
type workspaceBindingProjection struct {
	CanGrant          bool
	SecretName        string
	IsWorkspaceSecret bool
	SharedAvailable   bool
	BindingUpdatedAt  time.Time
}

// workspaceCredentialBindingProjection resolves whether a repository binding
// is a personal Workspace secret owned by the workspace owner, or a
// workspace-owned Shared secret and whether the creator may already use it.
func (s *Service) workspaceCredentialBindingProjection(
	ctx context.Context,
	a *Automation,
	repositoryID, key string,
	viewer credentialChoiceViewer,
) (workspaceBindingProjection, error) {
	if s.credentialSecretStore == nil || s.credentialRepositoryReader == nil ||
		!automationSelectsRepository(a, repositoryID) {
		return workspaceBindingProjection{}, nil
	}
	repository, err := s.credentialRepositoryReader.GetRepository(ctx, repositoryID)
	if err != nil {
		return workspaceBindingProjection{}, err
	}
	binding, ok := findRepositorySecretBinding(repository, a.WorkspaceID, key)
	if !ok {
		return workspaceBindingProjection{}, nil
	}
	result := workspaceBindingProjection{BindingUpdatedAt: binding.UpdatedAt}
	if s.projectSharedCredentialBinding(ctx, a, binding, viewer, &result) {
		return result, nil
	}
	return s.projectPersonalCredentialBinding(ctx, a, binding, viewer, result), nil
}

// projectPersonalCredentialBinding fills result for a personal Workspace secret
// owned by the workspace owner. The owner sees the approval only for someone
// else's automation.
func (s *Service) projectPersonalCredentialBinding(
	ctx context.Context,
	a *Automation,
	binding taskmodels.RepositorySecretBinding,
	viewer credentialChoiceViewer,
	result workspaceBindingProjection,
) workspaceBindingProjection {
	if viewer.ownerID == "" || s.credentialOwnerContext == nil || a.CreatedByUserID == viewer.ownerID {
		return result
	}
	ownerCtx, err := s.credentialOwnerContext(ctx, viewer.ownerID)
	if err != nil {
		return result
	}
	secret, err := s.credentialSecretStore.GetForWorkspace(ownerCtx, binding.SecretID, a.WorkspaceID)
	if err != nil || secret == nil || secret.Scope != secrets.ScopeWorkspace ||
		secret.OwnerKind == secrets.OwnerKindWorkspace ||
		secret.WorkspaceID != a.WorkspaceID || secret.OwnerUserID != viewer.ownerID {
		return result
	}
	result.IsWorkspaceSecret = true
	if viewer.canGrantWorkspace() {
		result.CanGrant = true
		result.SecretName = secret.Name
	}
	return result
}

// projectSharedCredentialBinding fills result for a workspace-owned binding. It
// reports whether the binding was shared, so callers can skip the personal path.
func (s *Service) projectSharedCredentialBinding(
	ctx context.Context,
	a *Automation,
	binding taskmodels.RepositorySecretBinding,
	viewer credentialChoiceViewer,
	result *workspaceBindingProjection,
) bool {
	reader, ok := s.credentialSecretStore.(interface {
		GetShared(context.Context, string, string) (*secrets.Secret, error)
	})
	if !ok {
		return false
	}
	secret, err := reader.GetShared(ctx, binding.SecretID, a.WorkspaceID)
	if err != nil || secret == nil || secret.OwnerKind != secrets.OwnerKindWorkspace {
		return false
	}
	result.IsWorkspaceSecret = true
	result.SecretName = secret.Name
	eligible := false
	if s.sharedSecretEligibility != nil {
		eligible, _ = s.sharedSecretEligibility(ctx, secret, a.CreatedByUserID)
	}
	if eligible {
		result.SharedAvailable = true
		result.CanGrant = false
		return true
	}
	if secret.UsePolicy == secrets.UsePolicyOwner {
		result.CanGrant = viewer.canGrantWorkspace()
	}
	return true
}

func credentialChoiceProjectionKey(repositoryID, key string) string {
	return repositoryID + "\x00" + key
}

func (s *Service) workspaceCredentialChoiceIsStale(
	ctx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
	ownerID string,
	ownerRevision int64,
) (bool, error) {
	if choice.State != CredentialChoiceGranted || ownerID == "" || ownerID != choice.GrantorUserID ||
		choice.WorkspaceOwnerRevision == nil || *choice.WorkspaceOwnerRevision != ownerRevision || s.credentialRepositoryReader == nil {
		return true, nil
	}
	if !automationSelectsRepository(a, choice.RepositoryID) {
		return true, nil
	}
	repository, err := s.credentialRepositoryReader.GetRepository(ctx, choice.RepositoryID)
	if err != nil {
		return false, err
	}
	if repository == nil || repository.WorkspaceID != a.WorkspaceID {
		return true, nil
	}
	binding, exists := findRepositorySecretBinding(repository, a.WorkspaceID, choice.Key)
	return !exists || binding.SecretID != choice.SourceSecretID || !binding.UpdatedAt.Equal(choice.SourceUpdatedAt), nil
}

func (s *Service) hasCredentialChoices(ctx context.Context, automationID string) (bool, error) {
	return s.store.HasCredentialChoices(ctx, automationID)
}

func (s *Service) requireCreatorForCredentialMutation(ctx context.Context, a *Automation) (bool, error) {
	hasChoices, err := s.hasCredentialChoices(ctx, a.ID)
	if err != nil || !hasChoices {
		return hasChoices, err
	}
	return true, requireCredentialCreator(ctx, a)
}

// hasNonSharedCredentialChoices reports whether a credential choice needs the
// automation-run settings contract. Policy-authorized Shared bindings work for
// normal-task automations too.
func hasNonSharedCredentialChoices(choices []CredentialChoiceProjection) bool {
	for _, choice := range choices {
		if choice.State != CredentialChoiceSharedAvailable {
			return true
		}
	}
	return false
}

func hasWorkspaceCredentialChoices(choices []CredentialChoiceProjection) bool {
	for _, choice := range choices {
		if choice.Kind == CredentialChoiceWorkspace {
			return true
		}
	}
	return false
}

func workspaceRepositorySelectionChanged(previous, current []AutomationRepository) bool {
	key := func(rows []AutomationRepository) []string {
		keys := make([]string, 0, len(rows))
		for _, row := range rows {
			keys = append(keys, row.RepositoryID+"\x00"+row.BaseBranch)
		}
		sort.Strings(keys)
		return keys
	}
	left, right := key(previous), key(current)
	if len(left) != len(right) {
		return true
	}
	for index := range left {
		if left[index] != right[index] {
			return true
		}
	}
	return false
}

func requireCredentialCreator(ctx context.Context, a *Automation) error {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic {
		return nil
	}
	if a == nil || a.CreatedByUserID == "" || identity.UserID != a.CreatedByUserID {
		return ErrCredentialCreatorRequired
	}
	return nil
}

func validateCredentialChoiceSettings(a *Automation, triggers []AutomationTrigger) error {
	if a == nil || a.TaskMode != TaskModeAutomationRun ||
		a.ContinuationPolicy != "" && a.ContinuationPolicy != ContinuationPolicyNewTask ||
		a.AgentProfileID == "" || a.ExecutorProfileID == "" {
		return ErrCredentialSettingsUnsupported
	}
	for _, trigger := range triggers {
		if trigger.Type != TriggerTypeScheduled && trigger.Type != TriggerTypeManual {
			return ErrCredentialSettingsUnsupported
		}
	}
	return nil
}

func ValidateCredentialChoiceSettingsForRuntime(a *Automation, triggerType TriggerType) error {
	if err := validateCredentialChoiceSettings(a, a.Triggers); err != nil {
		return err
	}
	if triggerType != TriggerTypeManual && triggerType != TriggerTypeScheduled {
		return ErrCredentialSettingsUnsupported
	}
	return nil
}

func (s *Service) validatePersonalBindings(
	ctx context.Context,
	a *Automation,
	inputs []PersonalCredentialBindingInput,
) ([]AutomationCredentialChoice, error) {
	if err := requireCredentialCreator(ctx, a); err != nil {
		return nil, err
	}
	if len(inputs) == 0 {
		return []AutomationCredentialChoice{}, nil
	}
	if err := validateCredentialChoiceSettings(a, a.Triggers); err != nil {
		return nil, err
	}
	if s.personalCredentialValidator == nil {
		return nil, ErrCredentialChoiceUnavailable
	}
	choices, err := s.personalCredentialValidator.ValidatePersonalCredentialBindings(ctx, a, inputs)
	if err != nil {
		return nil, err
	}
	if len(choices) != len(inputs) {
		return nil, ErrCredentialChoiceUnavailable
	}
	return choices, nil
}

func (s *Service) CredentialChoicesForRun(ctx context.Context, runID string) (*Automation, *AutomationRun, []AutomationCredentialChoice, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil || run == nil {
		return nil, run, nil, err
	}
	a, err := s.store.GetAutomation(ctx, run.AutomationID)
	if err != nil || a == nil {
		return nil, run, nil, errors.Join(ErrCredentialChoiceUnavailable, err)
	}
	choices, err := decodeRunCredentialChoiceSnapshot(a.ID, run.CredentialChoicesSnapshot)
	return a, run, choices, err
}
