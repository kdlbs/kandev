package handlers

import (
	"context"

	"github.com/kandev/kandev/internal/task/dto"
	workflowctrl "github.com/kandev/kandev/internal/workflow/controller"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	"go.uber.org/zap"
)

func (h *Handlers) enrichTasksWithWorkflowStepNames(ctx context.Context, workflowID string, tasks []dto.TaskDTO) error {
	if h.workflowCtrl == nil || len(tasks) == 0 {
		return nil
	}
	steps, err := h.workflowCtrl.ListStepsByWorkflow(ctx, workflowctrl.ListStepsRequest{WorkflowID: workflowID})
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("failed to load workflow steps for list_tasks_kandev", zap.Error(err))
		}
		return err
	}
	if steps == nil {
		return nil
	}
	enrichTaskWorkflowStepNames(tasks, steps.Steps)
	return nil
}

func enrichTaskWorkflowStepNames(tasks []dto.TaskDTO, steps []*workflowmodels.WorkflowStep) {
	names := make(map[string]string, len(steps))
	for _, step := range steps {
		if step != nil {
			names[step.ID] = step.Name
		}
	}
	for i := range tasks {
		tasks[i].WorkflowStepName = names[tasks[i].WorkflowStepID]
	}
}
