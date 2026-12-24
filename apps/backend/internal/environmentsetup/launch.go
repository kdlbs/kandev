package environmentsetup

import (
	"context"
	"fmt"
	"strings"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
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
	if !s.Enabled() || s.store == nil || s.tasks == nil {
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

// EnvironmentSetupSessionAuthorized grants the MCP proposal capability only to
// the exact persisted setup task and session that own the active run.
func (s *Service) EnvironmentSetupSessionAuthorized(ctx context.Context, taskID, sessionID string) (bool, error) {
	if !s.Enabled() || s.store == nil || s.tasks == nil || taskID == "" || sessionID == "" {
		return false, nil
	}
	run, err := s.store.GetStartingOrActiveEnvironmentSetupRunForSession(ctx, taskID, sessionID)
	if err != nil {
		return false, err
	}
	if !setupRunOwnsSession(run, taskID, sessionID) {
		return false, nil
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || !isSetupTask(task) {
		return false, nil
	}
	session, err := s.tasks.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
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
