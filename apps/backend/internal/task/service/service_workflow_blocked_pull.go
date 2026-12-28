package service

import (
	"context"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// blockedTaskLister is the optional "which tasks in these steps are blocked"
// read, kept off BlockerRepository so existing test doubles keep compiling.
type blockedTaskLister interface {
	ListBlockedTaskIDsInSteps(ctx context.Context, stepIDs []string) ([]string, error)
}

// ListBlockedPullCandidates returns the tasks that a pull into step must pass
// over because they have an unresolved dependency. It covers the step's own
// queue and its feeder with one read. A step without a limit has no slot to
// save, so it passes over nothing.
func (s *Service) ListBlockedPullCandidates(ctx context.Context, step *wfmodels.WorkflowStep) ([]string, error) {
	lister, ok := s.blockers.(blockedTaskLister)
	if !ok || step.WIPLimit <= 0 {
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
		if current := s.reconcilableStep(ctx, task.WorkflowStepID); startsAgents(current) {
			return true, nil
		}
	}
	steps, err := s.stepsAwaitingTask(ctx, task)
	if err != nil {
		return false, err
	}
	startInPlace = true
	for _, step := range steps {
		s.pullNextTaskOnVacate(ctx, step.ID, "")
		if startsAgents(step) {
			startInPlace = false
		}
	}
	task, err = s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false, err
	}
	for _, step := range steps {
		if task.QueuedForStepID == "" && task.WorkflowStepID == step.ID {
			return !startsAgents(step), nil
		}
	}
	return startInPlace, nil
}

// stepsAwaitingTask returns the step that the task is queued for, or else the
// steps that pull from its current step.
func (s *Service) stepsAwaitingTask(ctx context.Context, task *models.Task) ([]*wfmodels.WorkflowStep, error) {
	if task.QueuedForStepID == "" {
		return s.stepsPullingFrom(ctx, task.WorkflowID, task.WorkflowStepID)
	}
	if step := s.reconcilableStep(ctx, task.QueuedForStepID); step != nil {
		return []*wfmodels.WorkflowStep{step}, nil
	}
	return nil, nil
}

func startsAgents(step *wfmodels.WorkflowStep) bool {
	return step != nil && step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent)
}
