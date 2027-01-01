package environmentsetup

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/securityutil"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const (
	checkStepKindPreparation = "prepare"
	maxStepOutputBytes       = 32 * 1024
)

// StartCheckRequest starts a saved-setup verification or an agents-only check.
type StartCheckRequest struct {
	Kind            string   `json:"kind"`
	AgentProfileIDs []string `json:"agent_profile_ids,omitempty"`
}

// StartCheck starts verify or agents kind checks for a profile.
func (s *Service) StartCheck(ctx context.Context, profileID string, req StartCheckRequest) (*taskmodels.EnvironmentSetupCheck, error) {
	profile, executor, err := s.authorizeProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	kind := taskmodels.EnvironmentSetupCheckKind(strings.TrimSpace(req.Kind))
	if kind != taskmodels.EnvironmentSetupCheckVerify && kind != taskmodels.EnvironmentSetupCheckAgents {
		return nil, fmt.Errorf("%w: kind must be verify or agents", ErrInvalidInput)
	}
	active, err := s.store.GetActiveEnvironmentSetupRevision(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if kind == taskmodels.EnvironmentSetupCheckVerify && active == nil {
		return nil, fmt.Errorf("%w: no saved setup to verify", ErrInvalidInput)
	}
	if err := s.authorizeRevisionRepositories(ctx, active); err != nil && active != nil {
		return nil, err
	}
	if err := s.authorizeAgentProfiles(ctx, req.AgentProfileIDs); err != nil {
		return nil, err
	}
	running, err := s.store.GetRunningEnvironmentSetupCheck(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if running != nil {
		return nil, taskmodels.ErrEnvironmentSetupCheckRunning
	}
	check := &taskmodels.EnvironmentSetupCheck{
		ExecutorProfileID: profileID,
		Kind:              kind,
		Status:            taskmodels.EnvironmentSetupCheckRunning,
		Steps:             []taskmodels.EnvironmentSetupCheckStep{},
		AgentProfileIDs:   uniqueStrings(req.AgentProfileIDs),
	}
	if active != nil {
		check.RevisionID = active.ID
	}
	if err := s.store.CreateEnvironmentSetupCheck(ctx, check); err != nil {
		return nil, err
	}
	s.publishUpdated(ctx, profileID)
	if !s.startCheckRunner(ctx, check.ID, func(runCtx context.Context) {
		s.runCheck(runCtx, check.ID, profile, executor)
	}) {
		s.interruptCheckStart(ctx, check)
		return nil, ErrServiceShuttingDown
	}
	return check, nil
}

func (s *Service) authorizeAgentProfiles(ctx context.Context, ids []string) error {
	if s.agentProfiles == nil {
		if len(ids) > 0 {
			return fmt.Errorf("%w: agent profiles are unavailable", ErrInvalidInput)
		}
		return nil
	}
	for _, id := range uniqueStrings(ids) {
		profile, err := s.agentProfiles.GetAgentProfile(ctx, id)
		if err != nil || profile == nil || profile.DeletedAt != nil {
			return fmt.Errorf("%w: agent profile %q is unavailable", ErrInvalidInput, id)
		}
	}
	return nil
}

func (s *Service) startCheckRunner(parent context.Context, checkID string, fn func(context.Context)) bool {
	s.checkMu.Lock()
	if s.checkClosed {
		s.checkMu.Unlock()
		return false
	}
	// Retain the caller identity while allowing the worker to outlive its request.
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	s.checkCancel[checkID] = cancel
	s.runningChecks.Add(1)
	s.checkMu.Unlock()
	go func() {
		defer s.runningChecks.Done()
		defer func() {
			s.checkMu.Lock()
			delete(s.checkCancel, checkID)
			s.checkMu.Unlock()
			cancel()
			s.expectedEnvMu.Lock()
			delete(s.expectedEnv, checkID)
			s.expectedEnvMu.Unlock()
		}()
		fn(ctx)
	}()
	return true
}

func (s *Service) interruptCheckStart(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) {
	now := s.now()
	check.Status = taskmodels.EnvironmentSetupCheckInterrupted
	check.FinishedAt = &now
	s.updateCheck(ctx, check, true)
	if check.Kind == taskmodels.EnvironmentSetupCheckCandidate && check.RevisionID != "" {
		_ = s.store.UpdateEnvironmentSetupRevisionStatus(context.WithoutCancel(ctx), check.RevisionID,
			[]taskmodels.EnvironmentSetupRevisionStatus{taskmodels.EnvironmentSetupRevisionChecking},
			taskmodels.EnvironmentSetupRevisionProposed)
	}
	s.expectedEnvMu.Lock()
	delete(s.expectedEnv, check.ID)
	s.expectedEnvMu.Unlock()
}

func (s *Service) cancelCheckRunner(checkID string) {
	s.checkMu.Lock()
	cancel := s.checkCancel[checkID]
	s.checkMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Service) checkStillRunning(ctx context.Context, checkID string) (*taskmodels.EnvironmentSetupCheck, bool) {
	check, err := s.store.GetEnvironmentSetupCheck(ctx, checkID)
	if err != nil || check == nil || check.Status != taskmodels.EnvironmentSetupCheckRunning {
		return check, false
	}
	return check, true
}

func (s *Service) updateCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, publish bool) {
	if check == nil {
		return
	}
	if err := s.store.UpdateEnvironmentSetupCheck(context.WithoutCancel(ctx), check); err != nil {
		s.logger.Warn("failed to update environment setup check",
			zap.String("check_id", check.ID), zap.Error(err))
	}
	if publish {
		s.publishUpdated(context.WithoutCancel(ctx), check.ExecutorProfileID)
	}
}

func sanitizeStepOutput(output string) string {
	output = securityutil.SanitizeCredentialsUnbounded(output)
	return truncateTail(output, maxStepOutputBytes)
}

func truncateTail(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[len(text)-limit:]
}

// runCandidateCheck loads the check context and runs a candidate approval.
func (s *Service) runCandidateCheck(ctx context.Context, checkID, revisionID, profileID string) {
	check, err := s.store.GetEnvironmentSetupCheck(ctx, checkID)
	if err != nil || check == nil {
		return
	}
	failEarly := func(message string) {
		if check.Kind == taskmodels.EnvironmentSetupCheckCandidate {
			var revision *taskmodels.EnvironmentSetupRevision
			if check.RevisionID != "" {
				revision, _ = s.store.GetEnvironmentSetupRevision(ctx, check.RevisionID)
			}
			s.failCandidateActivation(ctx, check, revision, errors.New(message))
			return
		}
		s.finishCheck(ctx, check, taskmodels.EnvironmentSetupCheckFailed, message)
	}
	if check.RevisionID == "" && revisionID != "" {
		check.RevisionID = revisionID
	}
	profile, err := s.tasks.GetExecutorProfile(ctx, profileID)
	if err != nil || profile == nil {
		failEarly("executor profile is unavailable")
		return
	}
	executor, err := s.tasks.GetExecutor(ctx, profile.ExecutorID)
	if err != nil || executor == nil {
		failEarly("executor is unavailable")
		return
	}
	s.runCheck(ctx, checkID, profile, executor)
}

var errCheckRevisionUnavailable = errors.New("environment setup revision is unavailable")

func (s *Service) runCheck(ctx context.Context, checkID string, profile *taskmodels.ExecutorProfile, executor *taskmodels.Executor) {
	check, ok := s.checkStillRunning(ctx, checkID)
	if !ok || check == nil {
		return
	}
	revision, err := s.resolveCheckRevision(ctx, check)
	if err != nil {
		s.failCheck(ctx, check, nil, err)
		return
	}
	taskID, err := s.createCheckTask(ctx, check, profile, executor, revision)
	if err != nil {
		s.failCheck(ctx, check, revision, err)
		return
	}
	check.TaskID = taskID
	s.updateCheck(ctx, check, true)

	prep, err := s.prepareCheckEnvironment(ctx, check.ID, taskID, profile)
	if prep != nil && len(prep.Steps) > 0 {
		check.Steps = translatePreparationSteps(prep.Steps)
	}
	if err != nil {
		s.stopCheck(ctx, check, revision, err)
		return
	}
	if len(prep.Steps) == 0 {
		check.Steps = []taskmodels.EnvironmentSetupCheckStep{{
			Name: "New environment", Kind: checkStepKindPreparation, Status: taskmodels.EnvironmentSetupStepPassed,
		}}
	}
	s.updateCheck(ctx, check, true)

	if check.Kind == taskmodels.EnvironmentSetupCheckCandidate {
		if err := s.activateCandidate(ctx, check, revision); err != nil {
			s.stopCheck(ctx, check, revision, err)
			return
		}
	}

	s.runAgentChecks(ctx, check, prep.SessionID)
	s.finishPassedCheck(ctx, check)
}

// resolveCheckRevision returns the revision a check runs. An agent check
// without its own revision uses the active one, or none when nothing is saved.
func (s *Service) resolveCheckRevision(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) (*taskmodels.EnvironmentSetupRevision, error) {
	if check.RevisionID != "" {
		revision, err := s.store.GetEnvironmentSetupRevision(ctx, check.RevisionID)
		if err != nil || revision == nil {
			return nil, errCheckRevisionUnavailable
		}
		return revision, nil
	}
	switch check.Kind {
	case taskmodels.EnvironmentSetupCheckCandidate:
		return nil, errCheckRevisionUnavailable
	case taskmodels.EnvironmentSetupCheckAgents:
		active, _ := s.store.GetActiveEnvironmentSetupRevision(ctx, check.ExecutorProfileID)
		if active != nil {
			check.RevisionID = active.ID
		}
		return active, nil
	}
	return nil, nil
}

func (s *Service) checkAbandoned(ctx context.Context, checkID string) bool {
	return ctx.Err() != nil || checkCancelledByStore(ctx, s, checkID)
}

// stopCheck ends a check after an error. A cancelled check keeps its stored
// status and only loses its environment.
func (s *Service) stopCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, revision *taskmodels.EnvironmentSetupRevision, cause error) {
	if s.checkAbandoned(ctx, check.ID) {
		s.cleanupCheckTask(ctx, check)
		return
	}
	s.failCheck(ctx, check, revision, cause)
}

func (s *Service) failCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, revision *taskmodels.EnvironmentSetupRevision, cause error) {
	if check.Kind == taskmodels.EnvironmentSetupCheckCandidate {
		s.failCandidateActivation(ctx, check, revision, cause)
		return
	}
	s.finishCheck(ctx, check, taskmodels.EnvironmentSetupCheckFailed, cause.Error())
	s.cleanupCheckTask(ctx, check)
}

func (s *Service) finishPassedCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) {
	if s.checkAbandoned(ctx, check.ID) {
		s.cleanupCheckTask(ctx, check)
		return
	}
	// Re-load so a concurrent cancellation is not overwritten.
	latest, ok := s.checkStillRunning(ctx, check.ID)
	if !ok || latest == nil {
		s.cleanupCheckTask(ctx, check)
		return
	}
	latest.Steps = check.Steps
	s.finishCheck(ctx, latest, taskmodels.EnvironmentSetupCheckPassed, "")
	s.cleanupCheckTask(ctx, latest)
	s.publishUpdated(context.WithoutCancel(ctx), check.ExecutorProfileID)
}

func checkCancelledByStore(ctx context.Context, s *Service, checkID string) bool {
	check, err := s.store.GetEnvironmentSetupCheck(context.WithoutCancel(ctx), checkID)
	return err == nil && check != nil && check.Status != taskmodels.EnvironmentSetupCheckRunning
}

func (s *Service) createCheckTask(
	ctx context.Context,
	check *taskmodels.EnvironmentSetupCheck,
	profile *taskmodels.ExecutorProfile,
	executor *taskmodels.Executor,
	revision *taskmodels.EnvironmentSetupRevision,
) (string, error) {
	workspaceID, err := s.resolveCheckWorkspace(ctx, check, revision)
	if err != nil {
		return "", err
	}
	repositories := make([]taskservice.TaskRepositoryInput, 0)
	if revision != nil {
		for _, repository := range revision.Repositories {
			repositories = append(repositories, taskservice.TaskRepositoryInput{
				RepositoryID: repository.RepositoryID,
				BaseBranch:   repository.BaseBranch,
			})
		}
	}
	title := "Environment check: " + profile.Name
	if check.Kind == taskmodels.EnvironmentSetupCheckAgents {
		title = "Agent check: " + profile.Name
	}
	result, err := s.tasks.CreateTask(ctx, &taskservice.CreateTaskRequest{
		WorkspaceID:               workspaceID,
		Title:                     title,
		Origin:                    taskmodels.TaskOriginEnvironmentCheck,
		IsEphemeral:               true,
		Repositories:              repositories,
		Metadata:                  map[string]interface{}{taskmodels.MetaKeyExecutorProfileID: profile.ID},
		ExecutorID:                executor.ID,
		ExecutorProfileID:         profile.ID,
		ExecutorProfileIDExplicit: true,
	})
	if err != nil {
		return "", fmt.Errorf("create check task: %w", err)
	}
	if result.Task == nil {
		return "", errors.New("create check task: no task returned")
	}
	return result.Task.ID, nil
}

func (s *Service) resolveCheckWorkspace(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, revision *taskmodels.EnvironmentSetupRevision) (string, error) {
	if revision != nil {
		for _, repository := range revision.Repositories {
			repo, err := s.repositoriesRecord(ctx, repository.RepositoryID)
			if err != nil || repo == nil {
				continue
			}
			if repo.WorkspaceID != "" {
				return repo.WorkspaceID, nil
			}
		}
	}
	workspaces, err := s.tasks.ListWorkspaces(ctx)
	if err != nil {
		return "", err
	}
	for _, workspace := range workspaces {
		if workspace != nil && workspace.ID != "" {
			return workspace.ID, nil
		}
	}
	return "", errors.New("no workspace is available for the check environment")
}

func (s *Service) repositoriesRecord(ctx context.Context, repositoryID string) (*taskmodels.Repository, error) {
	if s.repositories != nil {
		repo, err := s.repositories.GetRepository(ctx, repositoryID)
		if err == nil && repo != nil {
			return repo, nil
		}
	}
	repo, err := s.tasks.GetRepository(ctx, repositoryID)
	if errors.Is(err, repoerrors.ErrRepositoryNotFound) {
		return nil, nil
	}
	return repo, err
}

func (s *Service) activateCandidate(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, revision *taskmodels.EnvironmentSetupRevision) error {
	expected, hasExpected := s.expectedEnvForCheck(check.ID)
	var expectedPtr *[]taskmodels.ProfileEnvVar
	if hasExpected {
		expectedPtr = &expected
	}
	if _, _, err := s.store.ActivateEnvironmentSetupRevision(ctx, check.ExecutorProfileID, revision.ID, revision.SecretBindings, expectedPtr); err != nil {
		return err
	}
	s.logger.Info("environment setup revision activated",
		zap.String("profile_id", check.ExecutorProfileID), zap.String("revision_id", revision.ID),
		zap.String("check_id", check.ID))
	if err := s.finishSetupRunOnSave(ctx, revision.RunID); err != nil {
		s.logger.Warn("failed to finish environment setup run after activation",
			zap.String("profile_id", check.ExecutorProfileID), zap.String("run_id", revision.RunID), zap.Error(err))
	}
	return nil
}

func (s *Service) finishSetupRunOnSave(ctx context.Context, runID string) error {
	if strings.TrimSpace(runID) == "" || s.store == nil {
		return nil
	}
	run, err := s.store.GetEnvironmentSetupRun(ctx, runID)
	if err != nil {
		if errors.Is(err, taskmodels.ErrEnvironmentSetupRunNotFound) {
			return nil
		}
		return err
	}
	if run == nil || run.Status != taskmodels.EnvironmentSetupRunActive {
		return nil
	}
	s.completeSavedSetupSession(ctx, run)
	cleanupError := s.releaseSetupEnvironment(ctx, run)
	if err := s.persistRunCleanupError(ctx, run.ID, cleanupError); err != nil {
		s.logger.Warn("failed to record setup environment release result",
			zap.String("profile_id", run.ExecutorProfileID), zap.String("run_id", run.ID), zap.Error(err))
	} else {
		run.CleanupError = cleanupError
	}
	statusCtx, cancel := s.newCleanupStoreContext(ctx)
	err = s.store.UpdateEnvironmentSetupRunStatus(statusCtx, run.ID, taskmodels.EnvironmentSetupRunFinished)
	cancel()
	if err != nil {
		return err
	}
	s.publishUpdated(context.WithoutCancel(ctx), run.ExecutorProfileID)
	return nil
}

func (s *Service) completeSavedSetupSession(ctx context.Context, run *taskmodels.EnvironmentSetupRun) {
	if s.sessionStopper == nil || run.SessionID == "" {
		return
	}
	completionCtx, cancel := s.newCleanupContext(ctx)
	defer cancel()
	stop := s.sessionStopper.StopSessionSynchronously
	if completer, ok := s.sessionStopper.(SessionCompleter); ok {
		stop = completer.CompleteSessionSynchronously
	}
	if err := stop(completionCtx, run.SessionID, "environment setup saved", true); err != nil {
		s.logger.Warn("failed to complete finished setup session",
			zap.String("profile_id", run.ExecutorProfileID), zap.String("run_id", run.ID),
			zap.String("session_id", run.SessionID), zap.Error(err))
	}
}

// releaseSetupEnvironment removes the setup task's environment and returns
// the sanitized error to show when the removal failed.
func (s *Service) releaseSetupEnvironment(ctx context.Context, run *taskmodels.EnvironmentSetupRun) string {
	if run.TaskID == "" || s.tasks == nil {
		return ""
	}
	releaseCtx, cancel := s.newCleanupContext(ctx)
	defer cancel()
	err := s.tasks.ResetTaskEnvironment(releaseCtx, run.TaskID, taskservice.ResetOptions{})
	if err == nil || errors.Is(err, taskservice.ErrNoEnvironment) || errors.Is(err, repoerrors.ErrTaskNotFound) {
		return ""
	}
	s.logger.Warn("failed to release ended setup task environment",
		zap.String("profile_id", run.ExecutorProfileID), zap.String("run_id", run.ID),
		zap.String("task_id", run.TaskID), zap.Error(err))
	return sanitizeSetupRunError(err)
}

func (s *Service) expectedEnvForCheck(checkID string) ([]taskmodels.ProfileEnvVar, bool) {
	s.expectedEnvMu.Lock()
	defer s.expectedEnvMu.Unlock()
	env, ok := s.expectedEnv[checkID]
	if !ok {
		return nil, false
	}
	if env == nil {
		env = []taskmodels.ProfileEnvVar{}
	}
	return append([]taskmodels.ProfileEnvVar(nil), env...), true
}

func (s *Service) failCandidateActivation(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, revision *taskmodels.EnvironmentSetupRevision, cause error) {
	message := securityutil.SanitizeCredentialsUnbounded(cause.Error())
	review := ""
	switch {
	case errors.Is(cause, taskmodels.ErrEnvironmentSetupPrepareScriptChanged):
		if revision != nil {
			_ = s.store.UpdateEnvironmentSetupRevisionStatus(context.WithoutCancel(ctx), revision.ID,
				[]taskmodels.EnvironmentSetupRevisionStatus{taskmodels.EnvironmentSetupRevisionChecking},
				taskmodels.EnvironmentSetupRevisionFailed)
		}
		review = " The profile prepare script changed. Read the current script and propose again."
	case errors.Is(cause, taskmodels.ErrProfileCredentialSourcesChanged) ||
		errors.Is(cause, taskmodels.ErrEnvironmentSetupRevisionChanged):
		// The proposal returns to review unchanged; the user may re-approve
		// the current content against the new profile state.
		if revision != nil {
			_ = s.store.UpdateEnvironmentSetupRevisionStatus(context.WithoutCancel(ctx), revision.ID,
				[]taskmodels.EnvironmentSetupRevisionStatus{taskmodels.EnvironmentSetupRevisionChecking},
				taskmodels.EnvironmentSetupRevisionProposed)
		}
		review = " The saved setup did not change; review the proposal and approve again."
	case revision != nil:
		_ = s.store.UpdateEnvironmentSetupRevisionStatus(context.WithoutCancel(ctx), revision.ID,
			[]taskmodels.EnvironmentSetupRevisionStatus{taskmodels.EnvironmentSetupRevisionChecking},
			taskmodels.EnvironmentSetupRevisionFailed)
	}
	message += review
	s.finishCheck(ctx, check, taskmodels.EnvironmentSetupCheckFailed, message)
	s.cleanupCheckTask(ctx, check)
	if revision != nil {
		s.notifyCheckFailure(ctx, check, revision, message, check.Steps)
	}
	s.publishUpdated(context.WithoutCancel(ctx), check.ExecutorProfileID)
}

func (s *Service) finishCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, status taskmodels.EnvironmentSetupCheckStatus, message string) {
	if check == nil {
		return
	}
	now := s.now()
	check.Status = status
	check.ErrorMessage = securityutil.SanitizeCredentialsUnbounded(message)
	check.FinishedAt = &now
	s.updateCheck(ctx, check, true)
	if err := s.store.TrimEnvironmentSetupChecks(context.WithoutCancel(ctx), check.ExecutorProfileID); err != nil {
		s.logger.Warn("failed to trim environment setup checks", zap.Error(err))
	}
}

func (s *Service) notifyCheckFailure(
	ctx context.Context,
	check *taskmodels.EnvironmentSetupCheck,
	revision *taskmodels.EnvironmentSetupRevision,
	message string,
	steps []taskmodels.EnvironmentSetupCheckStep,
) {
	if revision == nil || (revision.RunID == "" && revision.SourceSessionID == "") {
		return
	}
	var b strings.Builder
	b.WriteString("The clean environment check failed. The saved setup did not change.\n\n")
	b.WriteString(securityutil.SanitizeCredentialsUnbounded(message))
	b.WriteString("\n")
	for _, step := range steps {
		if step.Status != taskmodels.EnvironmentSetupStepFailed && step.Error == "" {
			continue
		}
		label := "Warning"
		if step.Status == taskmodels.EnvironmentSetupStepFailed {
			label = "Failed step"
		}
		fmt.Fprintf(&b, "\n%s: %s\n", label, step.Name)
		if step.Command != "" {
			fmt.Fprintf(&b, "Command: %s\n", step.Command)
		}
		if step.Error != "" {
			fmt.Fprintf(&b, "Error: %s\n", step.Error)
		}
		if step.Output != "" {
			fmt.Fprintf(&b, "Output:\n%s\n", step.Output)
		}
	}
	b.WriteString("\nPropose a corrected setup with propose_environment_setup_kandev.")
	if err := s.deliverRevisionMessage(context.WithoutCancel(ctx), check.ExecutorProfileID, revision, b.String()); err != nil {
		s.logger.Warn("failed to notify setup agent about check failure",
			zap.String("profile_id", check.ExecutorProfileID), zap.String("run_id", revision.RunID), zap.Error(err))
	}
}

func (s *Service) cleanupCheckTask(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) {
	if check == nil || check.TaskID == "" {
		return
	}
	cleanupCtx, cancel := s.newCleanupContext(ctx)
	defer cancel()
	hadCleanupError := check.CleanupError != ""
	check.CleanupError = ""
	if err := s.tasks.DeleteTaskWithLifecycle(cleanupCtx, check.TaskID); err != nil && !s.checkTaskGone(cleanupCtx, check.TaskID, err) {
		check.CleanupError = securityutil.SanitizeCredentialsUnbounded(err.Error())
		s.logger.Warn("failed to remove environment check task",
			zap.String("profile_id", check.ExecutorProfileID), zap.String("check_id", check.ID),
			zap.String("task_id", check.TaskID), zap.Error(err))
	}
	if err := s.persistCheckCleanupError(ctx, check.ID, check.CleanupError); err != nil {
		s.logger.Warn("failed to record environment cleanup result", zap.String("check_id", check.ID), zap.Error(err))
	}
	if hadCleanupError || check.CleanupError != "" {
		s.publishUpdated(context.WithoutCancel(ctx), check.ExecutorProfileID)
	}
}

// checkTaskGone reports whether a failed deletion still left no task behind.
func (s *Service) checkTaskGone(ctx context.Context, taskID string, deleteErr error) bool {
	if errors.Is(deleteErr, repoerrors.ErrTaskNotFound) {
		return true
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	return (err == nil && task == nil) || errors.Is(err, repoerrors.ErrTaskNotFound)
}

// RetryCleanup retries removing a check environment whose deletion failed.
func (s *Service) RetryCleanup(ctx context.Context, profileID, checkID string) (*taskmodels.EnvironmentSetupCheck, error) {
	if _, _, err := s.authorizeProfile(ctx, profileID); err != nil {
		return nil, err
	}
	check, err := s.store.GetEnvironmentSetupCheck(ctx, checkID)
	if err != nil || check == nil || check.ExecutorProfileID != profileID {
		return nil, ErrCheckNotFound
	}
	if check.TaskID != "" {
		if err := s.tasks.DeleteTaskWithLifecycle(ctx, check.TaskID); err != nil {
			return nil, err
		}
		if err := s.store.SetEnvironmentSetupCheckCleanupError(ctx, check.ID, ""); err != nil {
			return nil, err
		}
		check.CleanupError = ""
	}
	s.publishUpdated(ctx, profileID)
	return check, nil
}

// CancelCheck stops a running check, returns a candidate to review, and
// removes its environment.
func (s *Service) CancelCheck(ctx context.Context, profileID, checkID string) (*taskmodels.EnvironmentSetupCheck, error) {
	if _, _, err := s.authorizeProfile(ctx, profileID); err != nil {
		return nil, err
	}
	check, err := s.store.GetEnvironmentSetupCheck(ctx, checkID)
	if err != nil || check == nil || check.ExecutorProfileID != profileID {
		return nil, ErrCheckNotFound
	}
	if check.Status != taskmodels.EnvironmentSetupCheckRunning {
		return check, nil
	}
	s.cancelCheckRunner(check.ID)
	if check.Kind == taskmodels.EnvironmentSetupCheckCandidate && check.RevisionID != "" {
		_ = s.store.UpdateEnvironmentSetupRevisionStatus(ctx, check.RevisionID,
			[]taskmodels.EnvironmentSetupRevisionStatus{taskmodels.EnvironmentSetupRevisionChecking},
			taskmodels.EnvironmentSetupRevisionProposed)
	}
	now := s.now()
	check.Status = taskmodels.EnvironmentSetupCheckCancelled
	check.FinishedAt = &now
	s.updateCheck(ctx, check, true)
	s.cleanupCheckTask(ctx, check)
	s.publishUpdated(ctx, profileID)
	return check, nil
}

func (s *Service) runAgentChecks(ctx context.Context, check *taskmodels.EnvironmentSetupCheck, sessionID string) {
	if check == nil || len(check.AgentProfileIDs) == 0 || s.agentCheckRunner == nil {
		return
	}
	profile, err := s.tasks.GetExecutorProfile(ctx, check.ExecutorProfileID)
	if err != nil || profile == nil {
		return
	}
	for _, agentProfileID := range check.AgentProfileIDs {
		if ctx.Err() != nil {
			return
		}
		result, checkErr := s.agentCheckRunner.CheckAgentProfile(ctx, sessionID, agentProfileID)
		entry := &taskmodels.EnvironmentSetupAgentResult{
			ExecutorProfileID: check.ExecutorProfileID,
			AgentProfileID:    agentProfileID,
			Installed:         taskmodels.EnvironmentSetupAgentNotRun,
			SignedIn:          taskmodels.EnvironmentSetupAgentNotRun,
			Prompted:          taskmodels.EnvironmentSetupAgentNotRun,
			ConfigFingerprint: s.agentConfigFingerprint(ctx, profile, agentProfileID),
			CheckedAt:         s.now(),
		}
		if checkErr != nil {
			entry.Installed = taskmodels.EnvironmentSetupAgentFailed
			entry.Message = securityutil.SanitizeCredentialsUnbounded(checkErr.Error())
		} else if result != nil {
			entry.Installed = result.Installed
			entry.SignedIn = result.SignedIn
			entry.Prompted = result.Prompted
			entry.Unsupported = result.Unsupported
			entry.Message = securityutil.SanitizeCredentialsUnbounded(result.Message)
		}
		if entry.Unsupported {
			entry.Installed = taskmodels.EnvironmentSetupAgentNotRun
			entry.SignedIn = taskmodels.EnvironmentSetupAgentNotRun
			entry.Prompted = taskmodels.EnvironmentSetupAgentNotRun
		}
		if err := s.store.UpsertEnvironmentSetupAgentResult(ctx, entry); err != nil {
			s.logger.Warn("failed to store agent check result",
				zap.String("profile_id", check.ExecutorProfileID), zap.String("agent_profile_id", agentProfileID), zap.Error(err))
		}
	}
	s.publishUpdated(context.WithoutCancel(ctx), check.ExecutorProfileID)
}
