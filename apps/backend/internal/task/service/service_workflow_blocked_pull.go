package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// blockedTaskLister is the optional "which tasks in these steps are blocked"
// read, kept off BlockerRepository so existing test doubles keep compiling.
type blockedTaskLister interface {
	ListBlockedTaskIDsInSteps(ctx context.Context, stepIDs []string) ([]string, error)
}

func (s *Service) hasBlockedTaskLister() bool {
	_, ok := s.blockers.(blockedTaskLister)
	return ok
}

// ListBlockedPullCandidates returns the tasks that a pull into step must pass
// over because they have an unresolved dependency. It covers the step's own
// queue and its feeder with one read.
func (s *Service) ListBlockedPullCandidates(ctx context.Context, step *wfmodels.WorkflowStep) ([]string, error) {
	lister, ok := s.blockers.(blockedTaskLister)
	if !ok || step == nil {
		return nil, nil
	}
	stepIDs := []string{step.ID}
	if step.PullFromStepID != "" {
		stepIDs = append(stepIDs, step.PullFromStepID)
	}
	return lister.ListBlockedTaskIDsInSteps(ctx, stepIDs)
}

// AdmitUnblockedTask pulls for a task whose dependencies have resolved. It
// reports whether the caller still owns a recorded start. If a step admits the
// task, that step decides: false if it starts agents, so admission starts the
// task. If the task still waits, false means that a step it waits for starts
// agents, so the start waits for a slot.
//
// A task with a recorded start in a feeder that itself starts agents runs there
// first and is not pulled.
func (s *Service) AdmitUnblockedTask(ctx context.Context, taskID string) (startInPlace bool, err error) {
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false, err
	}
	if task.QueuedForStepID == "" && HasStartWhenUnblockedIntent(task) {
		current, err := s.reconcilableStep(ctx, task.WorkflowStepID)
		if err != nil {
			return false, err
		}
		if startsAgents(current) {
			return true, nil
		}
	}
	steps, err := s.stepsAwaitingTask(ctx, task)
	if err != nil {
		return false, err
	}
	pullErr := s.pullForAwaitedTask(ctx, steps, taskID)
	task, err = s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false, err
	}
	for _, step := range steps {
		if task.QueuedForStepID == "" && task.WorkflowStepID == step.ID {
			return !startsAgents(step), nil
		}
	}
	if pullErr != nil {
		return false, pullErr
	}
	return !slices.ContainsFunc(steps, startsAgents), nil
}

func (s *Service) pullForAwaitedTask(ctx context.Context, steps []*wfmodels.WorkflowStep, taskID string) error {
	var errs error
	for _, step := range steps {
		pull := &queuedPull{
			skipped: map[string]struct{}{}, requireDependenciesResolved: true, awaitedTaskID: taskID,
		}
		if err := s.runQueuedPull(ctx, step.ID, pull); err != nil {
			errs = errors.Join(errs, fmt.Errorf("pull into step %s: %w", step.ID, err))
		}
	}
	return errs
}

// queuedPull is one pull into a step. Failures that can keep a task out of the
// step are kept in err so that an admission can be retried.
type queuedPull struct {
	step                        *wfmodels.WorkflowStep
	position                    int
	skipped                     map[string]struct{}
	requireDependenciesResolved bool
	// awaitedTaskID is the task that the pull is meant to admit, if any.
	awaitedTaskID string
	err           error
}

// skip passes over a candidate. An error matters to the caller only if it kept
// the awaited task out.
func (p *queuedPull) skip(taskID string, err error) {
	p.skipped[taskID] = struct{}{}
	if err != nil && taskID == p.awaitedTaskID {
		p.err = errors.Join(p.err, err)
	}
}

// stop ends the pull with an error. It returns false, which means that no task
// was promoted.
func (p *queuedPull) stop(err error) bool {
	p.err = errors.Join(p.err, err)
	return false
}

type queuedClaim int

const (
	queuedClaimUnsupported queuedClaim = iota
	queuedClaimAdmitted
	queuedClaimSkipped
	queuedClaimStopped
)

// claimQueuedCandidate claims a slot in the pull's step. A failed atomic
// promotion stops the pull; any other unclaimed candidate is passed over.
func (s *Service) claimQueuedCandidate(ctx context.Context, pull *queuedPull, candidate *models.Task, fromStepID string) queuedClaim {
	step := pull.step
	supported, claimed, err := promoteQueuedTaskAtomically(ctx, s.tasks, candidate, fromStepID, step.ID, step.WIPLimit,
		pull.requireDependenciesResolved && s.hasBlockedTaskLister())
	if supported && err != nil {
		pull.stop(fmt.Errorf("promote task %s: %w", candidate.ID, err))
		return queuedClaimStopped
	}
	if !supported {
		admissionRepo, ok := s.tasks.(workflowMoveAdmissionRepository)
		if !ok {
			return queuedClaimUnsupported
		}
		claimed, err = admissionRepo.UpdateTaskWithWorkflowStepAdmission(ctx, candidate, fromStepID, step.ID, step.WIPLimit)
		if err != nil {
			s.logger.Warn("failed to promote queued task", zap.String("task_id", candidate.ID), zap.Error(err))
		}
	}
	if err != nil || !claimed {
		pull.skip(candidate.ID, err)
		return queuedClaimSkipped
	}
	return queuedClaimAdmitted
}

// feederStartIntentMustStayInPlace reports whether a feeder task still has a
// saved start that its own step will run. A start that opted out of recovery
// does not run there on its own, so it does not hold the task back.
func (s *Service) feederStartIntentMustStayInPlace(ctx context.Context, task *models.Task) (bool, error) {
	if !models.CanRecoverDependencyLaunch(task) {
		return false, nil
	}
	if s.workflowStepGetter == nil {
		s.logger.Warn("cannot inspect feeder entry before pulling dependency launch",
			zap.String("task_id", task.ID), zap.String("step_id", task.WorkflowStepID))
		return true, nil
	}
	step, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil {
		s.logger.Warn("cannot inspect feeder entry before pulling dependency launch",
			zap.String("task_id", task.ID), zap.String("step_id", task.WorkflowStepID), zap.Error(err))
		return true, err
	}
	return startsAgents(step), nil
}

// stepsAwaitingTask returns the step that the task is queued for, or else the
// steps that pull from its current step.
func (s *Service) stepsAwaitingTask(ctx context.Context, task *models.Task) ([]*wfmodels.WorkflowStep, error) {
	if task.QueuedForStepID == "" {
		return s.stepsPullingFrom(ctx, task.WorkflowID, task.WorkflowStepID)
	}
	step, err := s.reconcilableStep(ctx, task.QueuedForStepID)
	if err != nil || step == nil {
		return nil, err
	}
	return []*wfmodels.WorkflowStep{step}, nil
}

func startsAgents(step *wfmodels.WorkflowStep) bool {
	return step != nil && step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent)
}
