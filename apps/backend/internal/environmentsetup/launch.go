package environmentsetup

import (
	"context"
	"fmt"
	"strings"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/authz"
	executorpkg "github.com/kandev/kandev/internal/orchestrator/executor"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

var _ executorpkg.EnvironmentSetupReader = (*Service)(nil)

// ResolveEnvironmentSetupLaunch resolves the setup scripts for a launch. A
// setup task returns nil so its agent starts from the plain sandbox. A check
// task returns its candidate/verify or active revision with checks enabled.
// Every other eligible task receives the active saved revision.
func (s *Service) ResolveEnvironmentSetupLaunch(
	ctx context.Context,
	req executorpkg.EnvironmentSetupLaunchRequest,
) (*agentruntime.EnvironmentSetupLaunch, error) {
	if !s.launchCanUseSetup(req) {
		return nil, nil
	}
	task, err := s.tasks.GetTask(ctx, req.TaskID)
	if err != nil || task == nil {
		return nil, nil
	}
	switch task.Origin {
	case taskmodels.TaskOriginEnvironmentSetup:
		return nil, nil
	case taskmodels.TaskOriginEnvironmentCheck:
		return s.resolveCheckLaunch(ctx, req, task)
	}
	active, err := s.store.GetActiveEnvironmentSetupRevision(ctx, req.ExecutorProfileID)
	if err != nil || active == nil {
		return nil, err
	}
	if active.Repositories == nil && active.SharedScript == "" {
		return nil, nil
	}
	plan := environmentSetupPlanFromRevision(active, "active", false)
	return plan, nil
}

func (s *Service) launchCanUseSetup(req executorpkg.EnvironmentSetupLaunchRequest) bool {
	if s.store == nil || s.tasks == nil {
		return false
	}
	if req.TaskID == "" || req.ExecutorProfileID == "" {
		return false
	}
	return req.ExecutorType == "" || taskmodels.IsRemoteExecutorType(taskmodels.ExecutorType(req.ExecutorType))
}

func (s *Service) resolveCheckLaunch(
	ctx context.Context,
	req executorpkg.EnvironmentSetupLaunchRequest,
	task *taskmodels.Task,
) (*agentruntime.EnvironmentSetupLaunch, error) {
	check, err := s.store.GetEnvironmentSetupCheckByTask(ctx, task.ID)
	if err != nil || check == nil || check.ExecutorProfileID != req.ExecutorProfileID {
		return nil, err
	}
	var revision *taskmodels.EnvironmentSetupRevision
	if check.RevisionID != "" {
		revision, err = s.store.GetEnvironmentSetupRevision(ctx, check.RevisionID)
		if err != nil {
			return nil, err
		}
	}
	if revision == nil && check.Kind != taskmodels.EnvironmentSetupCheckAgents {
		return nil, fmt.Errorf("environment setup check %s has no revision", check.ID)
	}
	if check.Kind == taskmodels.EnvironmentSetupCheckAgents {
		if revision == nil {
			revision, err = s.store.GetActiveEnvironmentSetupRevision(ctx, check.ExecutorProfileID)
			if err != nil || revision == nil {
				return nil, err
			}
		}
		return environmentSetupPlanFromRevision(revision, string(check.Kind), false), nil
	}
	plan := environmentSetupPlanFromRevision(revision, string(check.Kind), true)
	if check.Kind == taskmodels.EnvironmentSetupCheckCandidate {
		for _, binding := range revision.SecretBindings {
			plan.SecretBindings = append(plan.SecretBindings, agentruntime.EnvironmentSetupSecretBindingLaunch{
				Key: binding.Key, SecretID: binding.SecretID,
			})
		}
	}
	return plan, nil
}

func environmentSetupPlanFromRevision(
	revision *taskmodels.EnvironmentSetupRevision,
	kind string,
	runChecks bool,
) *agentruntime.EnvironmentSetupLaunch {
	if revision == nil {
		return nil
	}
	plan := &agentruntime.EnvironmentSetupLaunch{
		RevisionID:        revision.ID,
		ExecutorProfileID: revision.ExecutorProfileID,
		Kind:              kind,
		SharedScript:      revision.SharedScript,
		RunChecks:         runChecks,
	}
	if kind == string(taskmodels.EnvironmentSetupCheckCandidate) {
		plan.PrepareScript = cloneStringPointer(revision.PrepareScript)
	}
	for _, repository := range revision.Repositories {
		if strings.TrimSpace(repository.Script) == "" && (!runChecks || strings.TrimSpace(repository.CheckCommand) == "") {
			continue
		}
		plan.Repositories = append(plan.Repositories, agentruntime.EnvironmentSetupRepositoryLaunch{
			RepositoryID: repository.RepositoryID,
			BaseBranch:   repository.BaseBranch,
			Script:       repository.Script,
			CheckCommand: repository.CheckCommand,
		})
	}
	return plan
}

// EnvironmentSetupSessionAuthorized grants setup access to an active setup
// session or an eligible session in its own remote board environment.
func (s *Service) EnvironmentSetupSessionAuthorized(ctx context.Context, taskID, sessionID string) (bool, error) {
	if s.store == nil || s.tasks == nil || taskID == "" || sessionID == "" {
		return false, nil
	}
	run, err := s.store.GetStartingOrActiveEnvironmentSetupRunForSession(ctx, taskID, sessionID)
	if err != nil {
		return false, err
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false, nil
	}
	session, err := s.tasks.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return false, nil
	}
	if session.IsPassthrough {
		return false, nil
	}
	if isSetupTask(task) {
		return setupRunOwnsSession(run, taskID, sessionID), nil
	}
	if run != nil || !ordinaryBoardTask(task) {
		return false, nil
	}
	return s.ordinaryTaskEnvironmentAuthorized(ctx, task, session)
}

// EnvironmentSetupLaunchSessionAuthorized permits the initial launch to use
// its selected remote profile before the task environment row is persisted.
func (s *Service) EnvironmentSetupLaunchSessionAuthorized(
	ctx context.Context,
	taskID string,
	session *taskmodels.TaskSession,
) (bool, error) {
	if !validEnvironmentSetupLaunchSession(s.store, s.tasks, taskID, session) {
		return false, nil
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || !ordinaryBoardTask(task) {
		return false, nil
	}
	environmentReader, ok := s.tasks.(taskEnvironmentByTaskReader)
	if !ok {
		return false, nil
	}
	environment, err := environmentReader.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		return false, err
	}
	if !environmentSetupLaunchOwnsEnvironment(environment, taskID, session) {
		return false, nil
	}
	if err := s.tasks.AuthorizeTaskWorkspaceScope(ctx, taskID, task.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return false, nil
	}
	profile, executor, err := s.loadEligibleProfile(ctx, session.ExecutorProfileID)
	if err != nil || profile.ID != session.ExecutorProfileID || !EligibleExecutor(executor, profile) {
		return false, nil
	}
	if !environmentSetupLaunchMatchesProfile(environment, profile, executor) {
		return false, nil
	}
	return true, nil
}

func validEnvironmentSetupLaunchSession(
	store Store,
	tasks TaskGateway,
	taskID string,
	session *taskmodels.TaskSession,
) bool {
	return store != nil && tasks != nil && taskID != "" && session != nil && session.ID != "" &&
		session.TaskID == taskID && session.ExecutorProfileID != "" && !session.IsPassthrough
}

func environmentSetupLaunchOwnsEnvironment(
	environment *taskmodels.TaskEnvironment,
	taskID string,
	session *taskmodels.TaskSession,
) bool {
	if environment == nil {
		return session.TaskEnvironmentID == ""
	}
	return ownsCreatingTaskEnvironment(environment, taskID, session)
}

func environmentSetupLaunchMatchesProfile(
	environment *taskmodels.TaskEnvironment,
	profile *taskmodels.ExecutorProfile,
	executor *taskmodels.Executor,
) bool {
	return environment == nil ||
		(environment.ExecutorID == profile.ExecutorID && environment.ExecutorType == string(executor.Type))
}

func ownsCreatingTaskEnvironment(
	environment *taskmodels.TaskEnvironment,
	taskID string,
	session *taskmodels.TaskSession,
) bool {
	return environment != nil && session != nil && environment.ID != "" && environment.ID == session.TaskEnvironmentID &&
		environment.TaskID == taskID && environment.ExecutorProfileID == session.ExecutorProfileID &&
		environment.Status == taskmodels.TaskEnvironmentStatusCreating && environment.MaterializationSessionID == session.ID
}

type taskEnvironmentByTaskReader interface {
	GetTaskEnvironmentByTaskID(context.Context, string) (*taskmodels.TaskEnvironment, error)
}

func ordinaryBoardTask(task *taskmodels.Task) bool {
	if task == nil || task.WorkspaceID == "" || task.IsEphemeral || task.IsFromOffice || task.AgentProjectID != "" {
		return false
	}
	switch task.Origin {
	case taskmodels.TaskOriginAutomationRun, taskmodels.TaskOriginAutomationTask,
		taskmodels.TaskOriginCoordinator, taskmodels.TaskOriginOfficeAgentChat,
		taskmodels.TaskOriginAgentProject, taskmodels.TaskOriginEnvironmentSetup,
		taskmodels.TaskOriginEnvironmentCheck, taskmodels.TaskOriginOnboarding:
		return false
	default:
		return true
	}
}

func (s *Service) ordinaryTaskEnvironmentAuthorized(
	ctx context.Context,
	task *taskmodels.Task,
	session *taskmodels.TaskSession,
) (bool, error) {
	environmentReader, ok := s.tasks.(taskEnvironmentByTaskReader)
	if !ok {
		return false, nil
	}
	environment, err := environmentReader.GetTaskEnvironmentByTaskID(ctx, task.ID)
	if err != nil || environment == nil || environment.TaskID != task.ID || environment.ExecutorProfileID == "" {
		return false, err
	}
	if environment.ExecutorProfileID != session.ExecutorProfileID {
		return false, nil
	}
	if err := s.tasks.AuthorizeTaskWorkspaceScope(ctx, task.ID, task.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return false, nil
	}
	profile, executor, err := s.loadEligibleProfile(ctx, environment.ExecutorProfileID)
	if err != nil {
		return false, nil
	}
	if profile.ID != environment.ExecutorProfileID || profile.ExecutorID != environment.ExecutorID ||
		!taskmodels.IsRemoteExecutorType(taskmodels.ExecutorType(environment.ExecutorType)) {
		return false, nil
	}
	if !EligibleExecutor(executor, profile) {
		return false, nil
	}
	return true, nil
}

// setupRunOwnsSession reports whether the run belongs to the exact task and
// session pair. A starting run has no recorded session yet.
func setupRunOwnsSession(run *taskmodels.EnvironmentSetupRun, taskID, sessionID string) bool {
	return run != nil && run.TaskID == taskID && (run.SessionID == "" || run.SessionID == sessionID)
}

func isSetupTask(task *taskmodels.Task) bool {
	return task != nil && task.Origin == taskmodels.TaskOriginEnvironmentSetup && task.IsEphemeral && task.WorkflowID == ""
}
