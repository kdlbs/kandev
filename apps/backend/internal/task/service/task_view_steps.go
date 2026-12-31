package service

import (
	"context"
	"errors"
	"sort"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// WorkflowStepSummary is the display name and position of one workflow step.
type WorkflowStepSummary struct {
	Name  string
	Order int
}

// ListWorkflowStepSummaries returns every step of one workflow in display
// order. A missing or non-listing step getter gives an empty list.
func (s *Service) ListWorkflowStepSummaries(
	ctx context.Context,
	workflowID string,
) ([]WorkflowStepSummary, error) {
	lister, ok := s.workflowStepGetter.(workflowStepLister)
	if !ok || workflowID == "" {
		return nil, nil
	}
	steps, err := lister.ListStepsByWorkflow(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	summaries := make([]WorkflowStepSummary, 0, len(steps))
	for _, step := range steps {
		if step != nil {
			summaries = append(summaries, WorkflowStepSummary{Name: step.Name, Order: step.Position})
		}
	}
	sort.SliceStable(summaries, func(i, j int) bool {
		if summaries[i].Order != summaries[j].Order {
			return summaries[i].Order < summaries[j].Order
		}
		return summaries[i].Name < summaries[j].Name
	})
	return summaries, nil
}

// GetWorkflowStepSummary returns the display name and position of one workflow
// step. A missing step or an unwired step lookup gives empty values.
func (s *Service) GetWorkflowStepSummary(ctx context.Context, stepID string) (string, int, error) {
	if s.workflowStepGetter == nil || stepID == "" {
		return "", 0, nil
	}
	step, err := s.workflowStepGetter.GetStep(ctx, stepID)
	if err != nil {
		if errors.Is(err, wfmodels.ErrWorkflowStepNotFound) {
			return "", 0, nil
		}
		return "", 0, err
	}
	if step == nil {
		return "", 0, nil
	}
	return step.Name, step.Position, nil
}

// TaskForegroundActivityForSessions exposes the task-level foreground activity
// aggregate for callers that already hold the task's sessions.
func (s *Service) TaskForegroundActivityForSessions(
	sessions []*models.TaskSession,
) v1.ForegroundActivity {
	return s.computeTaskForegroundActivityForSessions(sessions)
}
