package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

type workflowProfileSnapshotCapturer interface {
	CaptureWorkflowProfileSnapshot(ctx context.Context, taskID string, adHoc bool) (*models.WorkflowProfileSnapshot, error)
}

// captureWorkflowProfileSnapshot records the task's workflow profiles after
// launch admission and before any session is claimed or created. A failed
// capture fails the start so routing never launches under an unrecorded
// profile selection.
func (s *Service) captureWorkflowProfileSnapshot(ctx context.Context, taskID string, adHoc bool) error {
	if adHoc {
		return nil
	}
	capturer, ok := s.repo.(workflowProfileSnapshotCapturer)
	if !ok {
		return nil
	}
	snapshot, err := capturer.CaptureWorkflowProfileSnapshot(ctx, taskID, adHoc)
	if err != nil {
		return err
	}
	if snapshot != nil && s.logger != nil {
		s.logger.Info("captured workflow profile snapshot",
			zap.String("task_id", taskID),
			zap.String("workflow_id", snapshot.WorkflowID),
			zap.Int("step_count", len(snapshot.Steps)))
	}
	return nil
}
