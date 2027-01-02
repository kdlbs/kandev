package automation

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/secrets"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type CredentialCreatorAccess func(context.Context, string, string, string) error

func (s *Service) SetCredentialCreatorAccessChecker(checker CredentialCreatorAccess) {
	s.credentialCreatorAccess = checker
}

func (s *Service) GrantWorkspaceSecret(
	ctx context.Context,
	automationID string,
	req *WorkspaceCredentialGrantRequest,
) (*Automation, error) {
	a, ownerID, ownerRevision, err := s.workspaceCredentialGrantContext(ctx, automationID)
	if err != nil {
		return nil, err
	}
	if err := validateWorkspaceCredentialGrantRequest(req, ownerRevision); err != nil {
		return nil, err
	}
	if err := validateCredentialChoiceSettings(a, a.Triggers); err != nil {
		return nil, err
	}
	if err := s.validateWorkspaceCredentialGrantCreator(ctx, a); err != nil {
		return nil, ErrCredentialCreatorUnavailable
	}
	binding, secret, err := s.resolveGrantableWorkspaceCredential(ctx, a, ownerID, req)
	if err != nil {
		return nil, err
	}
	choice := AutomationCredentialChoice{
		AutomationID: automationID, Kind: CredentialChoiceWorkspace, RepositoryID: req.RepositoryID,
		Key: req.Key, SecretID: secret.ID, SourceSecretID: binding.SecretID,
		SourceUpdatedAt: binding.UpdatedAt, WorkspaceOwnerRevision: &ownerRevision, CreatorUserID: a.CreatedByUserID,
		GrantorUserID: ownerID, State: CredentialChoiceGranted, SecretName: secret.Name,
	}
	if err := s.store.SaveWorkspaceCredentialGrant(
		ctx, choice, req.ExpectedAutomationRevision, req.ExpectedCredentialRevision,
		req.ExpectedWorkspaceOwnerRevision,
	); err != nil {
		return nil, err
	}
	return s.GetAutomation(ctx, automationID)
}

func (s *Service) workspaceCredentialGrantContext(
	ctx context.Context,
	automationID string,
) (*Automation, string, int64, error) {
	if err := s.authorizeAutomationScope(ctx, automationID, authz.ScopeTaskWrite); err != nil {
		return nil, "", 0, err
	}
	a, err := s.store.GetAutomation(ctx, automationID)
	if err != nil || a == nil {
		return nil, "", 0, errors.Join(ErrAutomationNotFound, err)
	}
	ownerID, err := s.requireWorkspaceCredentialOwner(ctx, a.WorkspaceID)
	if err != nil {
		return nil, "", 0, err
	}
	ownerRevision, err := s.workspaceOwnerRevision(ctx, a.WorkspaceID)
	return a, ownerID, ownerRevision, err
}

func validateWorkspaceCredentialGrantRequest(req *WorkspaceCredentialGrantRequest, ownerRevision int64) error {
	if req == nil || req.RepositoryID == "" || req.Key == "" || req.ExpectedCredentialRevision < 0 ||
		req.ExpectedBindingUpdatedAt.IsZero() || req.ExpectedWorkspaceOwnerRevision <= 0 || ownerRevision <= 0 {
		return ErrCredentialChoiceUnavailable
	}
	if ownerRevision != req.ExpectedWorkspaceOwnerRevision {
		return ErrCredentialSettingsConflict
	}
	return nil
}

func (s *Service) validateWorkspaceCredentialGrantCreator(ctx context.Context, a *Automation) error {
	if s.credentialCreatorAccess == nil {
		return ErrCredentialCreatorUnavailable
	}
	return s.credentialCreatorAccess(ctx, a.WorkspaceID, a.CreatedByUserID, a.ExecutorProfileID)
}

func (s *Service) resolveGrantableWorkspaceCredential(
	ctx context.Context,
	a *Automation,
	ownerID string,
	req *WorkspaceCredentialGrantRequest,
) (taskmodels.RepositorySecretBinding, *secrets.Secret, error) {
	if !automationSelectsRepository(a, req.RepositoryID) || s.credentialRepositoryReader == nil || s.credentialSecretStore == nil {
		return taskmodels.RepositorySecretBinding{}, nil, ErrCredentialChoiceUnavailable
	}
	repository, err := s.credentialRepositoryReader.GetRepository(ctx, req.RepositoryID)
	if err != nil {
		return taskmodels.RepositorySecretBinding{}, nil, ErrCredentialStorageUnavailable
	}
	binding, ok := findRepositorySecretBinding(repository, a.WorkspaceID, req.Key)
	if !ok {
		return taskmodels.RepositorySecretBinding{}, nil, ErrCredentialChoiceUnavailable
	}
	if !binding.UpdatedAt.Equal(req.ExpectedBindingUpdatedAt) {
		return taskmodels.RepositorySecretBinding{}, nil, ErrCredentialSettingsConflict
	}
	secret, err := s.getWorkspaceCredentialSecret(ctx, binding.SecretID, a.WorkspaceID)
	if err != nil {
		return taskmodels.RepositorySecretBinding{}, nil, workspaceGrantSecretReadError(err)
	}
	if !workspaceSecretOwnedBy(secret, ownerID, a.WorkspaceID) {
		return taskmodels.RepositorySecretBinding{}, nil, ErrWorkspaceCredentialGrantDenied
	}
	if _, err := s.revealWorkspaceCredentialSecret(ctx, secret, a.WorkspaceID); err != nil {
		return taskmodels.RepositorySecretBinding{}, nil, workspaceGrantSecretReadError(err)
	}
	return binding, secret, nil
}

// getWorkspaceCredentialSecret resolves a personal Workspace secret owned by
// the caller or a workspace-owned Shared secret in the same workspace.
func (s *Service) getWorkspaceCredentialSecret(ctx context.Context, id, workspaceID string) (*secrets.Secret, error) {
	secret, err := s.credentialSecretStore.GetForWorkspace(ctx, id, workspaceID)
	if err == nil {
		return secret, nil
	}
	if !errors.Is(err, secrets.ErrNotFound) {
		return nil, err
	}
	reader, ok := s.credentialSecretStore.(interface {
		GetShared(context.Context, string, string) (*secrets.Secret, error)
	})
	if !ok {
		return nil, err
	}
	return reader.GetShared(ctx, id, workspaceID)
}

// revealWorkspaceCredentialSecret decrypts a personal or Shared Workspace
// secret after the caller has resolved its authority.
func (s *Service) revealWorkspaceCredentialSecret(ctx context.Context, secret *secrets.Secret, workspaceID string) (string, error) {
	if secret == nil {
		return "", secrets.ErrNotFound
	}
	if secret.OwnerKind == secrets.OwnerKindWorkspace {
		reader, ok := s.credentialSecretStore.(interface {
			RevealShared(context.Context, string, string) (string, error)
		})
		if !ok {
			return "", ErrCredentialStorageUnavailable
		}
		return reader.RevealShared(ctx, secret.ID, workspaceID)
	}
	return s.credentialSecretStore.RevealForWorkspace(ctx, secret.ID, workspaceID)
}

func workspaceGrantSecretReadError(err error) error {
	if errors.Is(err, secrets.ErrNotFound) {
		return ErrWorkspaceCredentialGrantDenied
	}
	return ErrCredentialStorageUnavailable
}

func workspaceSecretOwnedBy(secret *secrets.Secret, ownerID, workspaceID string) bool {
	if secret == nil || secret.Scope != secrets.ScopeWorkspace || secret.WorkspaceID != workspaceID {
		return false
	}
	// A workspace-owned Shared secret belongs to the workspace. The caller has
	// already passed the manager check; the creator id is diagnostics only.
	if secret.OwnerKind == secrets.OwnerKindWorkspace {
		return true
	}
	return secret.OwnerUserID == ownerID
}

func (s *Service) RevokeWorkspaceSecret(
	ctx context.Context,
	automationID string,
	req *WorkspaceCredentialGrantRequest,
) (*Automation, error) {
	if err := s.authorizeAutomationScope(ctx, automationID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	a, err := s.store.GetAutomation(ctx, automationID)
	if err != nil || a == nil {
		return nil, errors.Join(ErrAutomationNotFound, err)
	}
	ownerID, err := s.requireWorkspaceCredentialOwner(ctx, a.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if req == nil || req.RepositoryID == "" || req.Key == "" || req.ExpectedCredentialRevision <= 0 || req.ExpectedWorkspaceOwnerRevision <= 0 {
		return nil, ErrCredentialChoiceUnavailable
	}
	if err := s.store.RevokeWorkspaceCredentialGrant(
		ctx, automationID, req.RepositoryID, req.Key,
		req.ExpectedAutomationRevision, req.ExpectedCredentialRevision, ownerID, req.ExpectedWorkspaceOwnerRevision,
	); err != nil {
		return nil, err
	}
	return s.GetAutomation(ctx, automationID)
}

func (s *Service) ResolveAutomationCredentialBindingValue(
	ctx context.Context,
	taskID, automationID, runID, repositoryID, key string,
) (string, error) {
	a, run, choices, err := s.CredentialChoicesForRun(ctx, runID)
	if err != nil || !protectedCredentialRunMatches(a, run, automationID, taskID) {
		return "", credentialUnavailable(key)
	}
	if err := ValidateCredentialChoiceSettingsForRuntime(a, run.TriggerType); err != nil {
		return "", credentialUnavailable(key)
	}
	selected := workspaceCredentialChoice(choices, repositoryID, key)
	if selected == nil || !workspaceCredentialChoiceGranted(*selected) {
		return "", credentialUnavailable(key)
	}
	value, err := s.resolveWorkspaceCredentialChoiceValue(ctx, a, *selected)
	if err != nil {
		return "", err
	}
	if err := s.recordGrantedSharedSecretUse(ctx, a, taskID, runID, key, selected.SecretID); err != nil {
		return "", err
	}
	return value, nil
}

// recordGrantedSharedSecretUse writes the usage record that authorizes later
// prompt and shell admission to the granted run. A recorder failure fails the
// launch before the value is returned.
func (s *Service) recordGrantedSharedSecretUse(
	ctx context.Context,
	a *Automation,
	taskID, runID, key, secretID string,
) error {
	if s.sharedSecretUseRecorder == nil {
		return ErrCredentialStorageUnavailable
	}
	err := s.sharedSecretUseRecorder(ctx, secrets.WorkspaceSecretUse{
		TaskID: taskID, AutomationRunID: runID, EnvKey: key, ActorUserID: a.CreatedByUserID,
	}, secretID, a.WorkspaceID)
	if err != nil {
		return ErrCredentialStorageUnavailable
	}
	return nil
}

func protectedCredentialRunMatches(a *Automation, run *AutomationRun, automationID, taskID string) bool {
	return a != nil && run != nil && a.ID == automationID && run.TaskID == taskID &&
		run.ProtectedCreatorUserID != "" && run.ProtectedCreatorUserID == a.CreatedByUserID
}

func workspaceCredentialChoice(choices []AutomationCredentialChoice, repositoryID, key string) *AutomationCredentialChoice {
	for index := range choices {
		choice := &choices[index]
		if choice.Kind == CredentialChoiceWorkspace && choice.RepositoryID == repositoryID && choice.Key == key {
			return choice
		}
	}
	return nil
}

func workspaceCredentialChoiceGranted(choice AutomationCredentialChoice) bool {
	return choice.State == CredentialChoiceGranted && choice.SecretID != "" && choice.SecretID == choice.SourceSecretID
}

// ResolveAutomationCredentialChoice returns the current approved binding and
// its value so enabled-save validation uses runtime grant authority.
func (s *Service) ResolveAutomationCredentialChoice(
	ctx context.Context,
	a *Automation,
	repositoryID, key string,
) (AutomationCredentialChoice, string, error) {
	if a == nil || repositoryID == "" || key == "" {
		return AutomationCredentialChoice{}, "", credentialUnavailable(key)
	}
	choices, err := s.store.credentialChoices(ctx, a.ID)
	if err != nil {
		return AutomationCredentialChoice{}, "", ErrCredentialStorageUnavailable
	}
	for _, choice := range choices {
		if choice.Kind == CredentialChoiceWorkspace && choice.RepositoryID == repositoryID && choice.Key == key {
			value, err := s.resolveWorkspaceCredentialChoiceValue(ctx, a, choice)
			return choice, value, err
		}
	}
	return AutomationCredentialChoice{}, "", credentialUnavailable(key)
}

func (s *Service) resolveWorkspaceCredentialChoiceValue(
	ctx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
) (string, error) {
	key := choice.Key
	if !workspaceCredentialChoiceMatchesAutomation(a, choice) {
		return "", credentialUnavailable(key)
	}
	var value string
	err := s.store.WithWorkspaceCredentialGrant(ctx, a.ID, choice.RepositoryID, key, choice.Revision, func(current AutomationCredentialChoice) error {
		if !workspaceCredentialChoiceMatchesAutomation(a, current) {
			return credentialUnavailable(key)
		}
		var resolveErr error
		value, resolveErr = s.resolveCurrentWorkspaceCredential(ctx, a, current)
		return resolveErr
	})
	if err != nil {
		return "", workspaceCredentialResolutionError(key, err)
	}
	if value == "" {
		return "", credentialUnavailable(key)
	}
	return value, nil
}

func workspaceCredentialChoiceMatchesAutomation(a *Automation, choice AutomationCredentialChoice) bool {
	return a != nil && choice.Kind == CredentialChoiceWorkspace && choice.State == CredentialChoiceGranted &&
		choice.AutomationID == a.ID && automationSelectsRepository(a, choice.RepositoryID) && choice.CreatorUserID == a.CreatedByUserID &&
		choice.GrantorUserID != "" && choice.SecretID != "" && choice.SecretID == choice.SourceSecretID
}

func workspaceCredentialResolutionError(key string, err error) error {
	if errors.Is(err, ErrCredentialStorageUnavailable) {
		return ErrCredentialStorageUnavailable
	}
	if errors.Is(err, ErrCredentialChoiceUnavailable) || errors.Is(err, ErrCredentialsUnavailable) {
		return credentialUnavailable(key)
	}
	return ErrCredentialStorageUnavailable
}

// ProtectedAutomationRunUseAccessForTask checks the current authority before
// a protected task accepts another prompt or runtime attachment.
func (s *Service) ProtectedAutomationRunUseAccessForTask(
	ctx context.Context,
	taskID, userID string,
) (bool, bool, error) {
	protectedCreator, err := s.store.ProtectedCreatorForTask(ctx, taskID)
	if err != nil || protectedCreator == "" {
		return false, false, err
	}
	run, err := s.store.ProtectedRunForTask(ctx, taskID)
	if err != nil {
		return true, false, err
	}
	if run == nil || run.ProtectedCreatorUserID != protectedCreator {
		return true, false, nil
	}
	if protectedCreator != userID {
		return true, false, nil
	}
	a, err := s.store.GetAutomation(ctx, run.AutomationID)
	if err != nil {
		return true, false, err
	}
	if a == nil {
		return true, false, nil
	}
	usable, err := s.protectedRunChoicesRemainAuthorized(ctx, a, run)
	if err != nil {
		return true, false, err
	}
	return true, usable, nil
}

func (s *Service) protectedRunChoicesRemainAuthorized(
	ctx context.Context,
	a *Automation,
	run *AutomationRun,
) (bool, error) {
	expectedChoices, err := decodeRunCredentialChoiceSnapshot(a.ID, run.CredentialChoicesSnapshot)
	if err != nil || len(expectedChoices) == 0 {
		return false, err
	}
	currentChoices, err := s.store.credentialChoices(ctx, a.ID)
	if err != nil {
		return false, err
	}
	for _, expected := range expectedChoices {
		current := findCredentialChoice(currentChoices, expected)
		if current == nil || !credentialChoiceAuthorityMatches(expected, *current) {
			return false, nil
		}
		if expected.Kind == CredentialChoiceWorkspace {
			if !automationSelectsRepository(a, expected.RepositoryID) {
				return false, nil
			}
			if err := s.validateCurrentWorkspaceCredentialChoice(ctx, a, expected); err != nil {
				if errors.Is(err, ErrCredentialStorageUnavailable) {
					return false, err
				}
				return false, nil
			}
		}
	}
	return true, nil
}

func findCredentialChoice(choices []AutomationCredentialChoice, expected AutomationCredentialChoice) *AutomationCredentialChoice {
	for index := range choices {
		current := &choices[index]
		if current.Kind == expected.Kind && current.ProfileID == expected.ProfileID &&
			current.RepositoryID == expected.RepositoryID && current.Key == expected.Key {
			return current
		}
	}
	return nil
}

func credentialChoiceAuthorityMatches(expected, current AutomationCredentialChoice) bool {
	return expected.AutomationID == current.AutomationID && expected.SecretID == current.SecretID &&
		expected.SourceSecretID == current.SourceSecretID && expected.SourceUpdatedAt.Equal(current.SourceUpdatedAt) &&
		expected.CreatorUserID == current.CreatorUserID && expected.GrantorUserID == current.GrantorUserID &&
		expected.State == current.State && expected.Revision == current.Revision &&
		sameOptionalInt64(expected.WorkspaceOwnerRevision, current.WorkspaceOwnerRevision)
}

func sameOptionalInt64(left, right *int64) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func (s *Service) validateCurrentWorkspaceCredentialChoice(
	ctx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
) error {
	key := choice.Key
	if a == nil || choice.Kind != CredentialChoiceWorkspace || choice.State != CredentialChoiceGranted ||
		choice.AutomationID != a.ID || choice.RepositoryID == "" || choice.CreatorUserID != a.CreatedByUserID ||
		choice.GrantorUserID == "" || choice.SecretID == "" || choice.SecretID != choice.SourceSecretID {
		return credentialUnavailable(key)
	}
	return s.store.WithWorkspaceCredentialGrant(ctx, a.ID, choice.RepositoryID, key, choice.Revision, func(current AutomationCredentialChoice) error {
		if current.State != CredentialChoiceGranted || current.GrantorUserID == "" ||
			current.CreatorUserID != a.CreatedByUserID || current.SecretID != current.SourceSecretID {
			return credentialUnavailable(key)
		}
		_, _, err := s.currentWorkspaceCredentialSecret(ctx, a, current)
		return err
	})
}

func (s *Service) resolveCurrentWorkspaceCredential(
	ctx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
) (string, error) {
	ownerCtx, secret, err := s.currentWorkspaceCredentialSecret(ctx, a, choice)
	if err != nil {
		return "", err
	}
	value, err := s.revealWorkspaceCredentialSecret(ownerCtx, secret, a.WorkspaceID)
	if err != nil {
		if errors.Is(err, secrets.ErrNotFound) {
			return "", ErrCredentialChoiceUnavailable
		}
		return "", ErrCredentialStorageUnavailable
	}
	return value, nil
}

func (s *Service) currentWorkspaceCredentialSecret(
	ctx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
) (context.Context, *secrets.Secret, error) {
	ownerCtx, ownerID, err := s.currentWorkspaceCredentialOwner(ctx, a, choice)
	if err != nil {
		return nil, nil, err
	}
	if err := s.validateCurrentWorkspaceCredentialBinding(ownerCtx, a, choice); err != nil {
		return nil, nil, err
	}
	secret, err := s.currentWorkspaceCredentialSecretRecord(ownerCtx, a, choice, ownerID)
	return ownerCtx, secret, err
}

func (s *Service) currentWorkspaceCredentialOwner(
	ctx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
) (context.Context, string, error) {
	if a == nil {
		return nil, "", ErrCredentialChoiceUnavailable
	}
	if s.workspaceOwnerLookup == nil {
		return nil, "", ErrCredentialStorageUnavailable
	}
	ownerID, err := s.workspaceOwnerLookup(ctx, a.WorkspaceID)
	if err != nil {
		return nil, "", ErrCredentialStorageUnavailable
	}
	ownerRevision, err := s.workspaceOwnerRevision(ctx, a.WorkspaceID)
	if err != nil {
		return nil, "", err
	}
	if ownerID == "" || ownerID != choice.GrantorUserID || choice.WorkspaceOwnerRevision == nil ||
		*choice.WorkspaceOwnerRevision != ownerRevision {
		return nil, "", ErrCredentialChoiceUnavailable
	}
	if s.credentialOwnerContext == nil {
		return nil, "", ErrCredentialChoiceUnavailable
	}
	ownerCtx, err := s.credentialOwnerContext(ctx, ownerID)
	if err != nil {
		return nil, "", ErrCredentialChoiceUnavailable
	}
	return ownerCtx, ownerID, nil
}

func (s *Service) validateCurrentWorkspaceCredentialBinding(
	ownerCtx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
) error {
	if !automationSelectsRepository(a, choice.RepositoryID) || s.credentialRepositoryReader == nil || s.credentialSecretStore == nil {
		return ErrCredentialChoiceUnavailable
	}
	repository, err := s.credentialRepositoryReader.GetRepository(ownerCtx, choice.RepositoryID)
	if err != nil {
		return ErrCredentialStorageUnavailable
	}
	binding, ok := findRepositorySecretBinding(repository, a.WorkspaceID, choice.Key)
	if !ok || binding.SecretID != choice.SourceSecretID || !binding.UpdatedAt.Equal(choice.SourceUpdatedAt) {
		return ErrCredentialChoiceUnavailable
	}
	return nil
}

func (s *Service) currentWorkspaceCredentialSecretRecord(
	ownerCtx context.Context,
	a *Automation,
	choice AutomationCredentialChoice,
	ownerID string,
) (*secrets.Secret, error) {
	secret, err := s.getWorkspaceCredentialSecret(ownerCtx, choice.SecretID, a.WorkspaceID)
	if err != nil {
		if errors.Is(err, secrets.ErrNotFound) {
			return nil, ErrCredentialChoiceUnavailable
		}
		return nil, ErrCredentialStorageUnavailable
	}
	if !workspaceSecretOwnedBy(secret, ownerID, a.WorkspaceID) {
		return nil, ErrCredentialChoiceUnavailable
	}
	return secret, nil
}

func (s *Service) requireWorkspaceCredentialOwner(ctx context.Context, workspaceID string) (string, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic || identity.UserID == "" || s.workspaceOwnerLookup == nil {
		return "", ErrWorkspaceCredentialGrantDenied
	}
	ownerID, err := s.workspaceOwnerLookup(ctx, workspaceID)
	if err != nil {
		return "", ErrCredentialStorageUnavailable
	}
	if ownerID == "" || identity.UserID != ownerID {
		return "", ErrWorkspaceCredentialGrantDenied
	}
	return ownerID, nil
}

func (s *Service) workspaceOwnerRevision(ctx context.Context, workspaceID string) (int64, error) {
	if s.workspaceOwnerRevisionLookup == nil {
		return 0, ErrCredentialStorageUnavailable
	}
	revision, err := s.workspaceOwnerRevisionLookup(ctx, workspaceID)
	if err != nil {
		return 0, ErrCredentialStorageUnavailable
	}
	if revision <= 0 {
		return 0, ErrCredentialStorageUnavailable
	}
	return revision, nil
}

func automationSelectsRepository(a *Automation, repositoryID string) bool {
	for _, repository := range a.Repositories {
		if repository.RepositoryID == repositoryID {
			return true
		}
	}
	return false
}

func findRepositorySecretBinding(repository *taskmodels.Repository, workspaceID, key string) (taskmodels.RepositorySecretBinding, bool) {
	if repository == nil || repository.WorkspaceID != workspaceID {
		return taskmodels.RepositorySecretBinding{}, false
	}
	var selected taskmodels.RepositorySecretBinding
	for _, binding := range repository.SecretBindings {
		if binding.Key != key {
			continue
		}
		if selected.Key != "" || binding.SecretID == "" {
			return taskmodels.RepositorySecretBinding{}, false
		}
		selected = binding
	}
	return selected, selected.Key != ""
}

func credentialUnavailable(key string) error {
	return &CredentialValidationError{Field: key, Source: "Selected repository"}
}
