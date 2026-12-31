package service

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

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
