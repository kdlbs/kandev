package orchestrator

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// preflightSessionlessMoveStart checks the launch executor of a task without a
// session before an optioned move that starts its first agent commits. The
// launch uses the executor recorded on the task, so a refusal here is the
// refusal the start would hit after the move.
func (s *Service) preflightSessionlessMoveStart(
	ctx context.Context, taskID string, candidate *models.Task, targetStep *wfmodels.WorkflowStep,
) error {
	if targetStep.EntryOverride() == nil || !targetStep.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
		return nil
	}
	task, err := s.preflightTaskProjection(ctx, taskID, candidate)
	if err != nil {
		return fmt.Errorf("get task for session-less start preflight: %w", err)
	}
	if task.IsFromOffice {
		return nil
	}
	executorID, _ := task.Metadata[models.MetaKeyExecutorID].(string)
	executorProfileID, _ := task.Metadata[models.MetaKeyExecutorProfileID].(string)
	launch := &models.TaskSession{ExecutorID: executorID, ExecutorProfileID: executorProfileID}
	if err := s.preflightDestinationExecutorAdmission(ctx, task, launch); err != nil {
		return err
	}
	return s.executor.PreflightManagedGitCredentials(ctx, task.WorkspaceID, taskID, executorID, executorProfileID)
}
