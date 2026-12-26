package environmentsetup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/orchestrator"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// RunRepositoryInput selects one repository and branch for a setup task.
type RunRepositoryInput struct {
	RepositoryID string `json:"repository_id"`
	BaseBranch   string `json:"base_branch"`
}

// StartRunRequest starts a setup task or replaces the active one.
type StartRunRequest struct {
	WorkspaceID       string               `json:"workspace_id,omitempty"`
	Repositories      []RunRepositoryInput `json:"repositories"`
	AgentProfileID    string               `json:"agent_profile_id"`
	AgentProfileIDs   []string             `json:"agent_profile_ids,omitempty"`
	ExtraInstructions string               `json:"extra_instructions,omitempty"`
	Replace           bool                 `json:"replace,omitempty"`
}

// RunView is the active run payload with enough identity for the profile card
// to link to the setup task and session.
type RunView struct {
	ID                string                               `json:"id"`
	ExecutorProfileID string                               `json:"executor_profile_id"`
	WorkspaceID       string                               `json:"workspace_id"`
	TaskID            string                               `json:"task_id"`
	SessionID         string                               `json:"session_id"`
	AgentProfileIDs   []string                             `json:"agent_profile_ids"`
	ExtraInstructions string                               `json:"extra_instructions,omitempty"`
	Status            taskmodels.EnvironmentSetupRunStatus `json:"status"`
	CreatedBy         string                               `json:"created_by,omitempty"`
	ErrorMessage      string                               `json:"error_message,omitempty"`
	CleanupError      string                               `json:"cleanup_error,omitempty"`
	CreatedAt         interface{}                          `json:"created_at"`
	UpdatedAt         interface{}                          `json:"updated_at"`
}

type startRunResolver struct {
	profile    *taskmodels.ExecutorProfile
	workspace  string
	repos      []taskmodels.EnvironmentSetupRepository
	reposInput []taskservice.TaskRepositoryInput
	repoByID   map[string]*taskmodels.Repository
}

func (s *Service) resolveStartRunInput(ctx context.Context, profile *taskmodels.ExecutorProfile, req *StartRunRequest) (*startRunResolver, error) {
	if req == nil || strings.TrimSpace(req.AgentProfileID) == "" {
		return nil, fmt.Errorf("%w: agent_profile_id is required", ErrInvalidInput)
	}
	if len(req.Repositories) == 0 && strings.TrimSpace(req.WorkspaceID) == "" {
		return nil, fmt.Errorf("%w: choose a repository or workspace", ErrInvalidInput)
	}
	resolved := &startRunResolver{
		profile: profile, workspace: strings.TrimSpace(req.WorkspaceID), repoByID: map[string]*taskmodels.Repository{},
	}
	for _, input := range req.Repositories {
		repositoryID := strings.TrimSpace(input.RepositoryID)
		if repositoryID == "" {
			return nil, fmt.Errorf("%w: repository_id is required", ErrInvalidInput)
		}
		repo, err := s.tasks.GetRepository(ctx, repositoryID)
		if err != nil || repo == nil {
			return nil, ErrForbidden
		}
		if resolved.workspace == "" {
			resolved.workspace = repo.WorkspaceID
		} else if resolved.workspace != repo.WorkspaceID {
			return nil, fmt.Errorf("%w: repositories must share one workspace", ErrInvalidInput)
		}
		baseBranch := strings.TrimSpace(input.BaseBranch)
		if baseBranch == "" {
			baseBranch = repo.DefaultBranch
		}
		if baseBranch == "" {
			return nil, fmt.Errorf("%w: base_branch is required for repository %q", ErrInvalidInput, repositoryID)
		}
		resolved.repoByID[repositoryID] = repo
		resolved.repos = append(resolved.repos, taskmodels.EnvironmentSetupRepository{
			RepositoryID: repositoryID, BaseBranch: baseBranch,
		})
		resolved.reposInput = append(resolved.reposInput, taskservice.TaskRepositoryInput{
			RepositoryID: repositoryID, BaseBranch: baseBranch,
		})
	}
	if resolved.workspace == "" {
		return nil, fmt.Errorf("%w: workspace_id is required", ErrInvalidInput)
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, resolved.workspace, authz.ScopeTaskWrite); err != nil {
		return nil, ErrForbidden
	}
	return resolved, nil
}

func (s *Service) validateStartRunAgent(ctx context.Context, profile *taskmodels.ExecutorProfile, executor *taskmodels.Executor, agentProfileID string) error {
	if s.agentProfiles == nil || s.agentValidator == nil {
		return ErrAgentCredentials
	}
	agentProfile, err := s.agentProfiles.GetAgentProfile(ctx, agentProfileID)
	if err != nil || agentProfile == nil || agentProfile.DeletedAt != nil || !agentProfile.Enabled {
		return fmt.Errorf("%w: agent profile %q is unavailable", ErrAgentCredentials, agentProfileID)
	}
	if agentProfile.CLIPassthrough {
		return fmt.Errorf("%w: passthrough agent profile %q cannot run a setup task", ErrInvalidInput, agentProfileID)
	}
	if err := s.agentValidator.ValidateAgentProfileForExecutor(ctx, agentProfile, executor, profile); err != nil {
		return fmt.Errorf("%w: %s", ErrAgentCredentials, err.Error())
	}
	return nil
}

// StartRun creates an ephemeral setup task on the profile, inserts the active
// run, and launches the selected agent. No sandbox is created when the setup
// agent lacks usable credentials.
func (s *Service) StartRun(ctx context.Context, profileID string, req *StartRunRequest) (*RunView, error) {
	profile, executor, err := s.authorizeProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	resolved, err := s.resolveStartRunInput(ctx, profile, req)
	if err != nil {
		return nil, err
	}
	if err := s.validateStartRunAgent(ctx, profile, executor, strings.TrimSpace(req.AgentProfileID)); err != nil {
		return nil, err
	}
	active, err := s.store.GetActiveEnvironmentSetupRun(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if active != nil {
		if !req.Replace {
			return nil, taskmodels.ErrEnvironmentSetupRunActive
		}
		if err := s.cancelRun(ctx, active); err != nil {
			return nil, err
		}
	}
	previous, err := s.store.GetLatestEnvironmentSetupRun(ctx, profileID)
	if err != nil {
		return nil, err
	}
	run, err := s.createSetupRun(ctx, profile, executor, resolved, req)
	if err != nil {
		return nil, err
	}
	s.deleteFailedRunTask(ctx, previous)
	s.publishUpdated(ctx, profileID)
	if err := s.startRunLaunch(ctx, profile, run, resolved, req); err != nil {
		s.failSetupRun(context.Background(), run, err)
		current, readErr := s.store.GetEnvironmentSetupRun(ctx, run.ID)
		if readErr == nil && current != nil {
			run = current
		}
	}
	return runView(run), nil
}

func (s *Service) createSetupRun(
	ctx context.Context,
	profile *taskmodels.ExecutorProfile,
	executor *taskmodels.Executor,
	resolved *startRunResolver,
	req *StartRunRequest,
) (*taskmodels.EnvironmentSetupRun, error) {
	agentProfileID := strings.TrimSpace(req.AgentProfileID)
	agentIDs := uniqueStrings(req.AgentProfileIDs)
	run := &taskmodels.EnvironmentSetupRun{
		ExecutorProfileID: profile.ID,
		WorkspaceID:       resolved.workspace,
		AgentProfileIDs:   agentIDs,
		ExtraInstructions: strings.TrimSpace(req.ExtraInstructions),
		Status:            taskmodels.EnvironmentSetupRunStarting,
	}
	if identity, ok := callerIdentity(ctx); ok {
		run.CreatedBy = identity
	}
	createReq := &taskservice.CreateTaskRequest{
		WorkspaceID:  resolved.workspace,
		Title:        "Environment setup: " + profile.Name,
		Description:  run.ExtraInstructions,
		Origin:       taskmodels.TaskOriginEnvironmentSetup,
		IsEphemeral:  true,
		Repositories: append([]taskservice.TaskRepositoryInput(nil), resolved.reposInput...),
		Metadata: map[string]interface{}{
			taskmodels.MetaKeyAgentProfileID:    agentProfileID,
			taskmodels.MetaKeyExecutorProfileID: profile.ID,
		},
		StartAgent:                true,
		ExecutorID:                executor.ID,
		ExecutorProfileID:         profile.ID,
		ExecutorProfileIDExplicit: true,
	}
	created, err := s.tasks.CreateTask(ctx, createReq)
	if err != nil {
		return nil, err
	}
	if created.Task == nil {
		return nil, errors.New("setup task creation returned no task")
	}
	run.TaskID = created.Task.ID
	if err := s.store.CreateEnvironmentSetupRun(ctx, run); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = s.tasks.DeleteTaskWithLifecycle(cleanupCtx, created.Task.ID)
		if errors.Is(err, taskmodels.ErrEnvironmentSetupRunActive) {
			return nil, taskmodels.ErrEnvironmentSetupRunActive
		}
		return nil, err
	}
	return run, nil
}

func (s *Service) startRunLaunch(
	ctx context.Context,
	profile *taskmodels.ExecutorProfile,
	run *taskmodels.EnvironmentSetupRun,
	resolved *startRunResolver,
	req *StartRunRequest,
) error {
	timeout := s.preparationTimeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	launchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	s.runLaunchMu.Lock()
	if s.runLaunchClosed {
		s.runLaunchMu.Unlock()
		cancel()
		return errors.New("environment setup is shutting down")
	}
	s.runLaunchCancel[run.ID] = cancel
	s.runLaunchWorkers.Add(1)
	s.runLaunchMu.Unlock()
	launchRun := *run
	go func() {
		defer s.runLaunchWorkers.Done()
		defer s.untrackRunLaunch(run.ID)
		defer cancel()
		if err := s.launchSetupRun(launchCtx, profile, &launchRun, resolved, req); err != nil {
			s.logger.Warn("environment setup launch worker failed",
				zap.String("profile_id", profile.ID), zap.String("run_id", run.ID), zap.Error(err))
		}
	}()
	return nil
}

func (s *Service) launchSetupRun(
	ctx context.Context,
	profile *taskmodels.ExecutorProfile,
	run *taskmodels.EnvironmentSetupRun,
	resolved *startRunResolver,
	req *StartRunRequest,
) error {
	activeRevision, err := s.store.GetActiveEnvironmentSetupRevision(ctx, profile.ID)
	if err != nil {
		activeRevision = nil
	}
	prompt := buildSetupPrompt(profile, run, resolved.repos, resolved.repoByID, activeRevision)
	response, launchErr := s.launcher.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		TaskID:            run.TaskID,
		Intent:            orchestrator.IntentStart,
		AgentProfileID:    strings.TrimSpace(req.AgentProfileID),
		ProfileExplicit:   true,
		ExecutorID:        profile.ExecutorID,
		ExecutorProfileID: profile.ID,
		Prompt:            prompt,
		Origin:            orchestrator.LaunchOriginAutomatic,
	})
	if launchErr == nil && ctx.Err() != nil {
		launchErr = ctx.Err()
	}
	if launchErr == nil && (response == nil || response.SessionID == "") {
		launchErr = errors.New("setup task launch returned no session")
	}
	if launchErr != nil {
		s.failSetupRun(ctx, run, launchErr)
		return launchErr
	}
	run.SessionID = response.SessionID
	if err := s.store.SetEnvironmentSetupRunSession(ctx, run.ID, run.SessionID); err != nil {
		s.failSetupRun(ctx, run, err)
		return err
	}
	s.publishUpdated(ctx, profile.ID)
	s.logger.Info("environment setup run started",
		zap.String("profile_id", profile.ID), zap.String("run_id", run.ID),
		zap.String("task_id", run.TaskID))
	return nil
}

func (s *Service) untrackRunLaunch(runID string) {
	s.runLaunchMu.Lock()
	delete(s.runLaunchCancel, runID)
	s.runLaunchMu.Unlock()
}

func (s *Service) cancelRunLaunch(runID string) {
	s.runLaunchMu.Lock()
	cancel := s.runLaunchCancel[runID]
	s.runLaunchMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// failSetupRun records the launch failure and releases the environment. The task
// stays so its conversation can explain the failure until the next setup starts.
func (s *Service) failSetupRun(ctx context.Context, run *taskmodels.EnvironmentSetupRun, cause error) {
	message := sanitizeSetupRunError(cause)
	if err := s.store.SetEnvironmentSetupRunLaunchError(context.WithoutCancel(ctx), run.ID, message); err != nil {
		if !errors.Is(err, taskmodels.ErrEnvironmentSetupRunNotStarting) {
			s.logger.Warn("failed to record setup launch failure",
				zap.String("profile_id", run.ExecutorProfileID), zap.String("run_id", run.ID), zap.Error(err))
		}
		return
	}
	if cleanupError := s.releaseSetupEnvironment(ctx, run); cleanupError != "" {
		run.CleanupError = cleanupError
		if err := s.persistRunCleanupError(ctx, run.ID, cleanupError); err != nil {
			s.logger.Warn("failed to record setup launch cleanup error",
				zap.String("profile_id", run.ExecutorProfileID), zap.String("run_id", run.ID), zap.Error(err))
		}
	}
	s.publishUpdated(context.WithoutCancel(ctx), run.ExecutorProfileID)
	s.logger.Warn("environment setup run failed to launch",
		zap.String("profile_id", run.ExecutorProfileID), zap.String("run_id", run.ID), zap.Error(cause))
}

// deleteFailedRunTask removes the task a failed launch left behind for reading.
func (s *Service) deleteFailedRunTask(ctx context.Context, run *taskmodels.EnvironmentSetupRun) {
	if run == nil || run.Status != taskmodels.EnvironmentSetupRunFailed || run.TaskID == "" {
		return
	}
	cleanupCtx, cancel := s.newCleanupContext(ctx)
	defer cancel()
	if err := s.tasks.DeleteTaskWithLifecycle(cleanupCtx, run.TaskID); err != nil && !errors.Is(err, repoerrors.ErrTaskNotFound) {
		s.logger.Warn("failed to delete superseded setup task",
			zap.String("run_id", run.ID), zap.String("task_id", run.TaskID), zap.Error(err))
	}
}

func sanitizeSetupRunError(cause error) string {
	if cause == nil {
		return "setup launch failed"
	}
	message := strings.TrimSpace(securityutil.SanitizeCredentialsUnbounded(cause.Error()))
	if message == "" {
		return "setup launch failed"
	}
	const maxRunErrorLength = 512
	if len([]rune(message)) > maxRunErrorLength {
		message = string([]rune(message)[:maxRunErrorLength])
	}
	return message
}

func runView(run *taskmodels.EnvironmentSetupRun) *RunView {
	if run == nil {
		return nil
	}
	return &RunView{
		ID: run.ID, ExecutorProfileID: run.ExecutorProfileID, WorkspaceID: run.WorkspaceID,
		TaskID: run.TaskID, SessionID: run.SessionID, AgentProfileIDs: run.AgentProfileIDs,
		ExtraInstructions: run.ExtraInstructions, Status: run.Status, CreatedBy: run.CreatedBy,
		ErrorMessage: run.LaunchError, CleanupError: run.CleanupError,
		CreatedAt: run.CreatedAt, UpdatedAt: run.UpdatedAt,
	}
}

// CancelRun stops the active setup run and deletes its task.
func (s *Service) CancelRun(ctx context.Context, profileID, runID string) error {
	if _, _, err := s.authorizeProfile(ctx, profileID); err != nil {
		return err
	}
	run, err := s.store.GetEnvironmentSetupRun(ctx, runID)
	if err != nil || run == nil || run.ExecutorProfileID != profileID {
		return ErrRunNotFound
	}
	if run.Status != taskmodels.EnvironmentSetupRunStarting && run.Status != taskmodels.EnvironmentSetupRunActive {
		if (run.Status == taskmodels.EnvironmentSetupRunFailed || run.Status == taskmodels.EnvironmentSetupRunCancelled) && run.CleanupError != "" {
			_, retryErr := s.RetryRunCleanup(ctx, profileID, runID)
			return retryErr
		}
		return nil
	}
	if err := s.cancelRun(ctx, run); err != nil {
		s.publishUpdated(context.WithoutCancel(ctx), profileID)
		return err
	}
	s.publishUpdated(ctx, profileID)
	return nil
}

func (s *Service) cancelRun(ctx context.Context, run *taskmodels.EnvironmentSetupRun) error {
	if err := s.store.UpdateEnvironmentSetupRunStatus(ctx, run.ID, taskmodels.EnvironmentSetupRunCancelled); err != nil && !errors.Is(err, ErrRunNotFound) {
		return err
	}
	s.cancelRunLaunch(run.ID)
	cleanupCtx, cancel := s.newCleanupContext(ctx)
	err := s.tasks.DeleteTaskWithLifecycle(cleanupCtx, run.TaskID)
	cancel()
	if errors.Is(err, repoerrors.ErrTaskNotFound) {
		return nil
	}
	if err != nil {
		run.CleanupError = sanitizeSetupRunError(err)
		if saveErr := s.persistRunCleanupError(ctx, run.ID, run.CleanupError); saveErr != nil {
			return errors.Join(err, saveErr)
		}
		return err
	}
	run.CleanupError = ""
	return nil
}

// RetryRunCleanup retries releasing a terminal setup run's environment or task.
func (s *Service) RetryRunCleanup(ctx context.Context, profileID, runID string) (*taskmodels.EnvironmentSetupRun, error) {
	if _, _, err := s.authorizeProfile(ctx, profileID); err != nil {
		return nil, err
	}
	run, err := s.store.GetEnvironmentSetupRun(ctx, runID)
	if err != nil || run == nil || run.ExecutorProfileID != profileID {
		return nil, ErrRunNotFound
	}
	if run.Status != taskmodels.EnvironmentSetupRunFinished &&
		run.Status != taskmodels.EnvironmentSetupRunFailed &&
		run.Status != taskmodels.EnvironmentSetupRunCancelled {
		return nil, ErrRunInactive
	}
	if run.CleanupError == "" {
		return nil, ErrRunInactive
	}
	cleanupCtx, cancel := s.newCleanupContext(ctx)
	err = s.cleanupTerminalRunTask(cleanupCtx, run)
	cancel()
	if errors.Is(err, taskservice.ErrNoEnvironment) || errors.Is(err, repoerrors.ErrTaskNotFound) {
		err = nil
	}
	if err != nil {
		message := sanitizeSetupRunError(err)
		if saveErr := s.persistRunCleanupError(ctx, run.ID, message); saveErr != nil {
			return nil, errors.Join(err, saveErr)
		}
		run.CleanupError = message
		s.publishUpdated(context.WithoutCancel(ctx), profileID)
		return run, nil
	}
	if err := s.persistRunCleanupError(ctx, run.ID, ""); err != nil {
		return nil, err
	}
	run.CleanupError = ""
	s.publishUpdated(ctx, profileID)
	return run, nil
}

func (s *Service) cleanupTerminalRunTask(ctx context.Context, run *taskmodels.EnvironmentSetupRun) error {
	if run.TaskID == "" {
		return nil
	}
	switch run.Status {
	case taskmodels.EnvironmentSetupRunFinished:
		return s.tasks.ResetTaskEnvironment(ctx, run.TaskID, taskservice.ResetOptions{})
	case taskmodels.EnvironmentSetupRunFailed, taskmodels.EnvironmentSetupRunCancelled:
		return s.tasks.DeleteTaskWithLifecycle(ctx, run.TaskID)
	default:
		return ErrRunInactive
	}
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func callerIdentity(ctx context.Context) (string, bool) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.UserID == "" {
		return "", false
	}
	return identity.UserID, true
}
