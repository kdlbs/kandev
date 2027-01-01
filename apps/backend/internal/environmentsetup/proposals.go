package environmentsetup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"go.uber.org/zap"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/secrets"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

const activeRevisionProposalAttempts = 3

const (
	maxScriptBytes          = 64 * 1024
	maxCheckCommandBytes    = 4 * 1024
	maxSecretCount          = 50
	maxSummaryBytes         = 16 * 1024
	minSecretLeakValueChars = securityutil.MinSecretValueLength
)

// ProposalRepositoryInput is one repository entry supplied by the setup agent.
type ProposalRepositoryInput struct {
	RepositoryID string `json:"repository_id"`
	Script       string `json:"script"`
	CheckCommand string `json:"check_command"`
}

// ProposalInput is the input of propose_environment_setup_kandev.
type ProposalInput struct {
	Summary         string                                      `json:"summary"`
	SharedScript    string                                      `json:"shared_script"`
	Repositories    []ProposalRepositoryInput                   `json:"repositories"`
	RequiredSecrets []taskmodels.EnvironmentSetupRequiredSecret `json:"required_secrets"`
	PrepareScript   *string                                     `json:"prepare_script,omitempty"`
}

// SubmitProposal validates an agent proposal and stores it as the profile's
// open revision. It requires the active run that owns the exact calling
// task+session pair.
func (s *Service) SubmitProposal(ctx context.Context, taskID, sessionID string, input ProposalInput) (*RevisionView, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(sessionID) == "" {
		return nil, ErrNotFound
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil, ErrNotFound
	}
	if ordinaryBoardTask(task) {
		return s.SubmitTaskProposal(ctx, taskID, sessionID, input)
	}
	run, err := s.store.GetStartingOrActiveEnvironmentSetupRunForSession(ctx, taskID, sessionID)
	if err != nil || !setupRunOwnsSession(run, taskID, sessionID) {
		return nil, ErrNotFound
	}
	if !isSetupTask(task) {
		return nil, ErrNotFound
	}
	profile, _, err := s.loadEligibleProfile(ctx, run.ExecutorProfileID)
	if err != nil {
		return nil, err
	}
	if err := s.validatePrepareScriptReplacement(ctx, run, profile, input); err != nil {
		return nil, err
	}
	repos, err := s.validateProposalInput(ctx, task, input)
	if err != nil {
		return nil, err
	}
	if err := s.rejectSecretValues(ctx, run, profile, input); err != nil {
		return nil, err
	}
	revision, err := s.createProposalRetryingActiveRevision(ctx, run.ExecutorProfileID, func(active *taskmodels.EnvironmentSetupRevision) *taskmodels.EnvironmentSetupRevision {
		sharedScript := input.SharedScript
		requiredSecrets := append([]taskmodels.EnvironmentSetupRequiredSecret(nil), input.RequiredSecrets...)
		proposalRepositories := append([]taskmodels.EnvironmentSetupRepository(nil), repos...)
		if prepareScriptOnlyProposal(input) && active != nil {
			sharedScript = active.SharedScript
			proposalRepositories = mergeTaskProposalRepositories(active, proposalRepositories)
			requiredSecrets = mergeTaskProposalSecrets(active, requiredSecrets)
		}
		proposal := &taskmodels.EnvironmentSetupRevision{
			ExecutorProfileID: run.ExecutorProfileID,
			RunID:             run.ID,
			SourceTaskID:      taskID,
			SourceSessionID:   sessionID,
			Source:            "agent",
			Status:            taskmodels.EnvironmentSetupRevisionProposed,
			PrepareScript:     cloneStringPointer(input.PrepareScript),
			BasePrepareScript: proposalPrepareScriptBase(profile, input.PrepareScript),
			SharedScript:      sharedScript,
			Repositories:      proposalRepositories,
			RequiredSecrets:   requiredSecrets,
			Summary:           strings.TrimSpace(input.Summary),
		}
		if prepareScriptOnlyProposal(input) && active != nil {
			proposal.SecretBindings = append([]taskmodels.EnvironmentSetupSecretBinding(nil), active.SecretBindings...)
		}
		proposal.RefreshDigest()
		return proposal
	})
	if err != nil {
		return nil, err
	}
	s.publishUpdated(ctx, run.ExecutorProfileID)
	s.logger.Info("environment setup proposal received",
		zap.String("profile_id", run.ExecutorProfileID), zap.String("run_id", run.ID),
		zap.String("revision_id", revision.ID))
	return s.revisionView(ctx, revision, profile)
}

func (s *Service) createProposalRetryingActiveRevision(
	ctx context.Context,
	profileID string,
	build func(*taskmodels.EnvironmentSetupRevision) *taskmodels.EnvironmentSetupRevision,
) (*taskmodels.EnvironmentSetupRevision, error) {
	for attempt := 0; attempt < activeRevisionProposalAttempts; attempt++ {
		active, err := s.store.GetActiveEnvironmentSetupRevision(ctx, profileID)
		if err != nil {
			return nil, err
		}
		revision := build(active)
		expectedActiveID := ""
		if active != nil {
			expectedActiveID = active.ID
		}
		err = s.store.CreateEnvironmentSetupProposal(ctx, revision, expectedActiveID)
		if errors.Is(err, taskmodels.ErrEnvironmentSetupActiveRevisionChanged) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return revision, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRevisionChanged
}

func (s *Service) validateProposalInput(
	ctx context.Context,
	task *taskmodels.Task,
	input ProposalInput,
) ([]taskmodels.EnvironmentSetupRepository, error) {
	if len(input.SharedScript) > maxScriptBytes || len(input.Summary) > maxSummaryBytes ||
		(input.PrepareScript != nil && len(*input.PrepareScript) > maxScriptBytes) {
		return nil, fmt.Errorf("%w: proposal text exceeds its limit", ErrInvalidInput)
	}
	if input.PrepareScript != nil && strings.TrimSpace(*input.PrepareScript) == "" {
		return nil, fmt.Errorf("%w: prepare_script cannot be empty", ErrInvalidInput)
	}
	if len(input.RequiredSecrets) > maxSecretCount {
		return nil, fmt.Errorf("%w: too many required secrets", ErrInvalidInput)
	}
	if prepareScriptOnlyProposal(input) {
		return []taskmodels.EnvironmentSetupRepository{}, nil
	}
	if len(input.Repositories) == 0 {
		return nil, fmt.Errorf("%w: at least one repository entry is required", ErrInvalidInput)
	}
	out, err := validateProposalRepositories(task, input.Repositories)
	if err != nil {
		return nil, err
	}
	if err := validateRequiredSecrets(input.RequiredSecrets); err != nil {
		return nil, err
	}
	// Every included repository must remain accessible; a deleted repository
	// is skipped at launch but the proposing task still had access when it ran.
	if err := s.authorizeRevisionRepositories(ctx, &taskmodels.EnvironmentSetupRevision{Repositories: out}); err != nil {
		return nil, ErrForbidden
	}
	return out, nil
}

func prepareScriptOnlyProposal(input ProposalInput) bool {
	return input.PrepareScript != nil && input.SharedScript == "" &&
		len(input.Repositories) == 0 && len(input.RequiredSecrets) == 0
}

// validateProposalRepositories requires exactly one valid entry for every
// repository of the setup task and pins each entry to the task's base branch.
func validateProposalRepositories(
	task *taskmodels.Task,
	entries []ProposalRepositoryInput,
) ([]taskmodels.EnvironmentSetupRepository, error) {
	runRepos := make(map[string]string, len(task.Repositories))
	for _, repo := range task.Repositories {
		if repo == nil || strings.TrimSpace(repo.RepositoryID) == "" {
			continue
		}
		if _, exists := runRepos[repo.RepositoryID]; !exists {
			runRepos[repo.RepositoryID] = repo.BaseBranch
		}
	}
	seen := make(map[string]struct{}, len(entries))
	out := make([]taskmodels.EnvironmentSetupRepository, 0, len(entries))
	for index, entry := range entries {
		repositoryID := strings.TrimSpace(entry.RepositoryID)
		if repositoryID == "" {
			return nil, fmt.Errorf("%w: repositories[%d].repository_id is required", ErrInvalidInput, index)
		}
		baseBranch, ok := runRepos[repositoryID]
		if !ok {
			return nil, fmt.Errorf("%w: repository %q is not part of this setup run", ErrInvalidInput, repositoryID)
		}
		if _, duplicate := seen[repositoryID]; duplicate {
			return nil, fmt.Errorf("%w: duplicate repository %q", ErrInvalidInput, repositoryID)
		}
		seen[repositoryID] = struct{}{}
		if len(entry.Script) > maxScriptBytes || len(entry.CheckCommand) > maxCheckCommandBytes {
			return nil, fmt.Errorf("%w: repository %q script or check is too large", ErrInvalidInput, repositoryID)
		}
		if strings.TrimSpace(entry.CheckCommand) == "" {
			return nil, fmt.Errorf("%w: repository %q needs a check command", ErrInvalidInput, repositoryID)
		}
		out = append(out, taskmodels.EnvironmentSetupRepository{
			RepositoryID: repositoryID,
			BaseBranch:   baseBranch,
			Script:       entry.Script,
			CheckCommand: strings.TrimSpace(entry.CheckCommand),
		})
	}
	for repositoryID := range runRepos {
		if _, ok := seen[repositoryID]; !ok {
			return nil, fmt.Errorf("%w: repository %q needs an entry", ErrInvalidInput, repositoryID)
		}
	}
	return out, nil
}

func validateRequiredSecrets(required []taskmodels.EnvironmentSetupRequiredSecret) error {
	seen := make(map[string]struct{}, len(required))
	for index, secret := range required {
		key := strings.TrimSpace(secret.Key)
		if !validEnvKey(key) {
			return fmt.Errorf("%w: required_secrets[%d] has an invalid key", ErrInvalidInput, index)
		}
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("%w: duplicate required secret %q", ErrInvalidInput, key)
		}
		seen[key] = struct{}{}
		if strings.TrimSpace(secret.Purpose) == "" {
			return fmt.Errorf("%w: required secret %q needs a purpose", ErrInvalidInput, key)
		}
	}
	return nil
}

func (s *Service) rejectSecretValues(
	ctx context.Context,
	run *taskmodels.EnvironmentSetupRun,
	profile *taskmodels.ExecutorProfile,
	input ProposalInput,
) error {
	values := s.setupSecretValues(ctx, run, profile)
	if len(values) == 0 {
		return nil
	}
	texts := []string{input.SharedScript, input.Summary}
	if input.PrepareScript != nil {
		texts = append(texts, *input.PrepareScript)
	}
	for _, entry := range input.Repositories {
		texts = append(texts, entry.Script, entry.CheckCommand)
	}
	for id, value := range values {
		for _, text := range texts {
			if strings.Contains(text, value) {
				key := secretKeyForValue(profile, input, id)
				s.logger.Warn("rejected environment setup proposal containing a secret value",
					zap.String("profile_id", run.ExecutorProfileID), zap.String("secret_key", key))
				return fmt.Errorf("%w: %s", ErrSecretValueIncluded, key)
			}
		}
	}
	return nil
}

func (s *Service) validatePrepareScriptReplacement(
	ctx context.Context,
	run *taskmodels.EnvironmentSetupRun,
	profile *taskmodels.ExecutorProfile,
	input ProposalInput,
) error {
	if input.PrepareScript == nil {
		return nil
	}
	values := s.setupSecretValues(ctx, run, profile)
	if prepareScriptWithheld(profile.PrepareScript, values) {
		s.logger.Warn("prepare script replacement refused because the saved script is withheld",
			zap.String("profile_id", profile.ID))
		return fmt.Errorf("%w: saved prepare script is withheld", ErrSecretValueIncluded)
	}
	for secretID, value := range values {
		if strings.Contains(profile.PrepareScript, value) {
			key := secretKeyForValue(profile, input, secretID)
			s.logger.Warn("prepare script replacement refused because the saved script contains a secret value",
				zap.String("profile_id", profile.ID), zap.String("secret_key", key))
			return fmt.Errorf("%w: saved prepare script contains %s", ErrSecretValueIncluded, key)
		}
	}
	return nil
}

func prepareScriptWithheld(script string, values map[string]string) bool {
	return securityutil.RedactSecretValues(script, values) != script || securityutil.SanitizeCredentialsUnbounded(script) != script
}

func proposalPrepareScriptBase(profile *taskmodels.ExecutorProfile, proposed *string) *string {
	if proposed == nil || profile == nil {
		return nil
	}
	base := profile.PrepareScript
	return &base
}

func cloneStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

// setupSecretValues reveals the secrets the setup session could read, keyed by
// secret ID. Values too short to match reliably are left out.
func (s *Service) setupSecretValues(
	ctx context.Context,
	run *taskmodels.EnvironmentSetupRun,
	profile *taskmodels.ExecutorProfile,
) map[string]string {
	envVars := append([]taskmodels.ProfileEnvVar(nil), profile.EnvVars...)
	for _, envVar := range s.setupAgentEnvVars(ctx, run) {
		envVars = append(envVars, taskmodels.ProfileEnvVar{Key: envVar.Key, SecretID: envVar.SecretID})
	}
	values := make(map[string]string)
	for _, envVar := range envVars {
		id := strings.TrimSpace(envVar.SecretID)
		if id == "" {
			continue
		}
		value, err := s.revealSetupSecret(ctx, id, run.WorkspaceID)
		if err == nil && len(value) >= minSecretLeakValueChars {
			values[id] = value
		}
	}
	return values
}

func (s *Service) setupAgentEnvVars(ctx context.Context, run *taskmodels.EnvironmentSetupRun) []settingsmodels.ProfileEnvVar {
	if run.SessionID == "" || s.agentProfiles == nil {
		return nil
	}
	session, err := s.tasks.GetTaskSession(ctx, run.SessionID)
	if err != nil || session == nil {
		return nil
	}
	agentProfile, err := s.agentProfiles.GetAgentProfile(ctx, session.AgentProfileID)
	if err != nil || agentProfile == nil {
		return nil
	}
	return agentProfile.EnvVars
}

func secretKeyForValue(profile *taskmodels.ExecutorProfile, input ProposalInput, secretID string) string {
	if profile != nil {
		for _, envVar := range profile.EnvVars {
			if envVar.SecretID == secretID && envVar.Key != "" {
				return envVar.Key
			}
		}
	}
	for _, secret := range input.RequiredSecrets {
		if secret.Key != "" {
			return secret.Key
		}
	}
	return "secret"
}

func (s *Service) revealSetupSecret(ctx context.Context, secretID, workspaceID string) (string, error) {
	if s.secrets == nil {
		return "", errors.New("secret store unavailable")
	}
	return secrets.RevealSelected(ctx, s.secrets, secretID, workspaceID)
}

// ApproveRevision validates the exact displayed digest and secret bindings,
// then records the revision as checking and starts a clean check. The values
// are not activated until the check passes.
func (s *Service) ApproveRevision(
	ctx context.Context,
	profileID, revisionID, digest string,
	bindings []taskmodels.EnvironmentSetupSecretBinding,
) (*taskmodels.EnvironmentSetupCheck, error) {
	profile, executor, err := s.authorizeProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	revision, err := s.store.GetEnvironmentSetupRevision(ctx, revisionID)
	if err != nil || revision == nil || revision.ExecutorProfileID != profileID {
		return nil, ErrRevisionNotFound
	}
	if revision.Status != taskmodels.EnvironmentSetupRevisionProposed && revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		return nil, taskmodels.ErrEnvironmentSetupRevisionChanged
	}
	if strings.TrimSpace(digest) == "" || digest != revision.Digest {
		return nil, ErrDigestMismatch
	}
	if err := s.authorizeApproverRepositories(ctx, revision); err != nil {
		return nil, err
	}
	normalizedBindings, err := s.validateApprovalBindings(ctx, profile, revision, bindings)
	if err != nil {
		return nil, err
	}
	running, err := s.store.GetRunningEnvironmentSetupCheck(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if running != nil {
		return nil, taskmodels.ErrEnvironmentSetupCheckRunning
	}
	expectedEnv := append([]taskmodels.ProfileEnvVar{}, profile.EnvVars...)
	approver, _ := callerIdentity(ctx)
	if _, err := s.store.SetEnvironmentSetupRevisionChecking(ctx, revision.ID, digest, approver, normalizedBindings); err != nil {
		if errors.Is(err, taskmodels.ErrEnvironmentSetupPrepareScriptChanged) {
			s.notifyPrepareScriptChanged(ctx, profileID, revision)
		}
		return nil, err
	}
	check := &taskmodels.EnvironmentSetupCheck{
		ExecutorProfileID: profileID,
		RevisionID:        revision.ID,
		Kind:              taskmodels.EnvironmentSetupCheckCandidate,
		Status:            taskmodels.EnvironmentSetupCheckRunning,
		Steps:             []taskmodels.EnvironmentSetupCheckStep{},
	}
	check.AgentProfileIDs = s.agentProfileIDsForRevision(ctx, revision)
	if err := s.store.CreateEnvironmentSetupCheck(ctx, check); err != nil {
		_ = s.store.UpdateEnvironmentSetupRevisionStatus(ctx, revision.ID,
			[]taskmodels.EnvironmentSetupRevisionStatus{taskmodels.EnvironmentSetupRevisionChecking},
			taskmodels.EnvironmentSetupRevisionProposed)
		return nil, err
	}
	return s.startCandidateCheck(ctx, profileID, revision, executor, check, expectedEnv)
}

func (s *Service) notifyPrepareScriptChanged(ctx context.Context, profileID string, revision *taskmodels.EnvironmentSetupRevision) {
	message := "The profile prepare script changed. Read the current prepare script and propose again."
	if err := s.deliverRevisionMessage(context.WithoutCancel(ctx), profileID, revision, message); err != nil {
		s.logger.Warn("failed to notify source session that the prepare script changed",
			zap.String("profile_id", profileID), zap.String("revision_id", revision.ID), zap.Error(err))
	}
	s.publishUpdated(context.WithoutCancel(ctx), profileID)
}

func (s *Service) startCandidateCheck(
	ctx context.Context,
	profileID string,
	revision *taskmodels.EnvironmentSetupRevision,
	executor *taskmodels.Executor,
	check *taskmodels.EnvironmentSetupCheck,
	expectedEnv []taskmodels.ProfileEnvVar,
) (*taskmodels.EnvironmentSetupCheck, error) {
	s.expectedEnvMu.Lock()
	s.expectedEnv[check.ID] = expectedEnv
	s.expectedEnvMu.Unlock()
	s.publishUpdated(ctx, profileID)
	s.logger.Info("environment setup approved for clean check",
		zap.String("profile_id", profileID), zap.String("revision_id", revision.ID),
		zap.String("check_id", check.ID), zap.String("executor_type", string(executor.Type)))
	if !s.startCheckRunner(ctx, check.ID, func(runCtx context.Context) {
		s.runCandidateCheck(runCtx, check.ID, revision.ID, profileID)
	}) {
		s.interruptCheckStart(ctx, check)
		return nil, ErrServiceShuttingDown
	}
	return check, nil
}

func (s *Service) authorizeApproverRepositories(ctx context.Context, revision *taskmodels.EnvironmentSetupRevision) error {
	for _, repository := range revision.Repositories {
		if _, err := s.tasks.GetRepository(ctx, repository.RepositoryID); err != nil {
			return ErrForbidden
		}
	}
	return nil
}

func (s *Service) validateApprovalBindings(
	ctx context.Context,
	profile *taskmodels.ExecutorProfile,
	revision *taskmodels.EnvironmentSetupRevision,
	bindings []taskmodels.EnvironmentSetupSecretBinding,
) ([]taskmodels.EnvironmentSetupSecretBinding, error) {
	provided := make(map[string]string, len(bindings))
	for _, binding := range bindings {
		key := strings.TrimSpace(binding.Key)
		if key == "" || strings.TrimSpace(binding.SecretID) == "" {
			return nil, fmt.Errorf("%w: binding key and secret_id are required", ErrInvalidInput)
		}
		if _, duplicate := provided[key]; duplicate {
			return nil, fmt.Errorf("%w: duplicate binding %q", ErrInvalidInput, key)
		}
		provided[key] = strings.TrimSpace(binding.SecretID)
	}
	required := make(map[string]struct{}, len(revision.RequiredSecrets))
	for _, secret := range revision.RequiredSecrets {
		required[secret.Key] = struct{}{}
	}
	for key := range provided {
		if _, ok := required[key]; !ok {
			return nil, fmt.Errorf("%w: unknown secret %q", ErrInvalidInput, key)
		}
	}
	configured := configuredProfileEnvKeys(profile)
	normalized := make([]taskmodels.EnvironmentSetupSecretBinding, 0, len(bindings))
	for _, secret := range revision.RequiredSecrets {
		key := secret.Key
		secretID, hasBinding := provided[key]
		if !hasBinding {
			if _, hasValue := configured[key]; hasValue {
				continue
			}
			return nil, fmt.Errorf("%w: %s", ErrSecretRequired, key)
		}
		if err := s.verifySecretBinding(ctx, secretID); err != nil {
			return nil, fmt.Errorf("%w: secret for %s is unavailable", ErrInvalidInput, key)
		}
		normalized = append(normalized, taskmodels.EnvironmentSetupSecretBinding{Key: key, SecretID: secretID})
	}
	return normalized, nil
}

func (s *Service) verifySecretBinding(ctx context.Context, secretID string) error {
	if s.validateSecretBinding != nil {
		return s.validateSecretBinding(ctx, secretID)
	}
	return secrets.ValidateGlobalReference(ctx, s.secrets, secretID)
}

// RequestChanges sends the user's comments back to the active setup agent.
func (s *Service) RequestChanges(ctx context.Context, profileID, revisionID, message string) error {
	if _, _, err := s.authorizeProfile(ctx, profileID); err != nil {
		return err
	}
	revision, err := s.store.GetEnvironmentSetupRevision(ctx, revisionID)
	if err != nil || revision == nil || revision.ExecutorProfileID != profileID {
		return ErrRevisionNotFound
	}
	if revision.Status == taskmodels.EnvironmentSetupRevisionChecking {
		return taskmodels.ErrEnvironmentSetupCheckRunning
	}
	if revision.Status != taskmodels.EnvironmentSetupRevisionProposed && revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		return taskmodels.ErrEnvironmentSetupRevisionChanged
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return fmt.Errorf("%w: message is required", ErrInvalidInput)
	}
	if utf8.RuneCountInString(message) > 8000 {
		return fmt.Errorf("%w: message is too long", ErrInvalidInput)
	}
	if err := s.deliverRevisionMessage(ctx, profileID, revision, buildRequestChangesMessage(message)); err != nil {
		return err
	}
	return nil
}

func buildRequestChangesMessage(message string) string {
	message = securityutil.SanitizeCredentialsUnbounded(message)
	return "The user requested changes to your environment setup proposal:\n\n" + message +
		"\n\nSubmit a revised proposal with propose_environment_setup_kandev. The previous proposal stays open until you replace it; the revised proposal needs its own approval."
}

// deliverSetupMessage queues a message for the active setup session. The
// durable queue returns once the message is stored or dispatched, so callers
// never wait for the agent's full turn.
func (s *Service) deliverSetupMessage(ctx context.Context, profileID, runID, message string) error {
	if runID == "" {
		return ErrRunInactive
	}
	run, err := s.store.GetEnvironmentSetupRun(ctx, runID)
	if err != nil {
		if errors.Is(err, taskmodels.ErrEnvironmentSetupRunNotFound) {
			return ErrRunInactive
		}
		return err
	}
	if run == nil || run.Status != taskmodels.EnvironmentSetupRunActive || run.SessionID == "" || run.TaskID == "" {
		return ErrRunInactive
	}
	if s.promptSender == nil {
		return errors.New("environment setup message queue is unavailable")
	}
	if err := s.promptSender.QueueUserPrompt(ctx, run.TaskID, run.SessionID, message, "", false, nil, map[string]interface{}{
		"source": "environment_setup",
	}, false); err != nil {
		s.logger.Warn("failed to queue environment setup message",
			zap.String("profile_id", profileID), zap.String("run_id", run.ID), zap.Error(err))
		return fmt.Errorf("%w: %v", ErrRunInactive, err)
	}
	return nil
}

func (s *Service) deliverRevisionMessage(
	ctx context.Context,
	profileID string,
	revision *taskmodels.EnvironmentSetupRevision,
	message string,
) error {
	if revision == nil {
		return ErrRunInactive
	}
	if revision.RunID != "" {
		return s.deliverSetupMessage(ctx, profileID, revision.RunID, message)
	}
	if revision.SourceTaskID == "" || revision.SourceSessionID == "" || s.promptSender == nil {
		return ErrRunInactive
	}
	task, err := s.tasks.GetTask(ctx, revision.SourceTaskID)
	if err != nil || task == nil {
		return ErrRunInactive
	}
	session, err := s.tasks.GetTaskSession(ctx, revision.SourceSessionID)
	if err != nil || session == nil || session.TaskID != task.ID {
		return ErrRunInactive
	}
	if err := s.promptSender.QueueUserPrompt(ctx, task.ID, session.ID, message, "", false, nil, map[string]interface{}{
		"source": "environment_setup",
	}, false); err != nil {
		s.logger.Warn("failed to queue environment setup message",
			zap.String("profile_id", profileID), zap.String("task_id", task.ID), zap.Error(err))
		return fmt.Errorf("%w: %v", ErrRunInactive, err)
	}
	return nil
}

func (s *Service) agentProfileIDsForRevision(ctx context.Context, revision *taskmodels.EnvironmentSetupRevision) []string {
	if revision == nil {
		return []string{}
	}
	if strings.TrimSpace(revision.RunID) == "" {
		if revision.SourceSessionID == "" {
			return []string{}
		}
		session, err := s.tasks.GetTaskSession(ctx, revision.SourceSessionID)
		if err != nil || session == nil || session.TaskID != revision.SourceTaskID || session.AgentProfileID == "" {
			return []string{}
		}
		return []string{session.AgentProfileID}
	}
	run, err := s.store.GetEnvironmentSetupRun(ctx, revision.RunID)
	if err != nil || run == nil {
		return []string{}
	}
	return uniqueStrings(run.AgentProfileIDs)
}
