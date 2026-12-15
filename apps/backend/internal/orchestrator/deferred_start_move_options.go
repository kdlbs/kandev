package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

// takeDeferredMoveOptions consumes a pending move's entry options for a
// deferred start. A profile or plan-mode override replaces the stored
// request's value; the rest reach startTask as entry options. It returns the
// removed marker so a failed launch can put it back.
func (s *Service) takeDeferredMoveOptions(ctx context.Context, taskID string, req *LaunchSessionRequest) interface{} {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil
	}
	options := s.workflowMovePendingOptions(task)
	if options == nil {
		return nil
	}
	removed, err := s.repo.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyWorkflowMovePending)
	if err != nil || !removed {
		return nil
	}
	if options.AgentProfileID != "" {
		req.AgentProfileID = options.AgentProfileID
		req.ProfileExplicit = true
	}
	if options.PlanMode != nil {
		req.PlanMode = *options.PlanMode
	}
	req.entryOptions = options
	return task.Metadata[models.MetaKeyWorkflowMovePending]
}

// restoreDeferredMoveOptions puts a consumed marker back after a failed
// deferred start, unless a newer move already wrote its own.
func (s *Service) restoreDeferredMoveOptions(ctx context.Context, taskID string, marker interface{}) {
	if marker == nil {
		return
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return
	}
	if _, newer := task.Metadata[models.MetaKeyWorkflowMovePending]; newer {
		return
	}
	setter, ok := s.repo.(interface {
		SetTaskMetadataKey(context.Context, string, string, interface{}) error
	})
	if !ok {
		return
	}
	if err := setter.SetTaskMetadataKey(ctx, taskID, models.MetaKeyWorkflowMovePending, marker); err != nil {
		s.logger.Warn("failed to restore workflow move options after a failed deferred start",
			zap.String("task_id", taskID), zap.Error(err))
	}
}
