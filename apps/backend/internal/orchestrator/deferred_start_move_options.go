package orchestrator

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// pendingWorkflowMove is one move's marker as read from the same task snapshot
// that chose the deferred start's step. The move ID binds the claim to it.
type pendingWorkflowMove struct {
	moveID  string
	stepID  string
	marker  interface{}
	options *workflowmove.EntryOptions
}

type workflowMoveMarkerClaimer interface {
	RemoveTaskMetadataKeyIfField(ctx context.Context, taskID, key, field, expected string) (bool, error)
}

type workflowMoveMarkerRestorer interface {
	SetTaskMetadataKeyIfAbsentAtStep(ctx context.Context, taskID, stepID, key string, value interface{}) (bool, error)
}

var errMoveMarkerStoreUnavailable = errors.New("workflow move marker store does not support conditional writes")

// pendingMoveFromTask returns the task's pending move with its entry options,
// or nil when the snapshot carries no optioned move.
func (s *Service) pendingMoveFromTask(task *models.Task) *pendingWorkflowMove {
	options := s.workflowMovePendingOptions(task)
	if options == nil {
		return nil
	}
	marker := task.Metadata[models.MetaKeyWorkflowMovePending]
	fields, _ := marker.(map[string]interface{})
	moveID, _ := fields[workflowMoveIDKey].(string)
	if moveID == "" {
		return nil
	}
	return &pendingWorkflowMove{moveID: moveID, stepID: task.WorkflowStepID, marker: marker, options: options}
}

// claimDeferredMoveOptions consumes the pending move's entry options for a
// deferred start. It removes the marker only while it still belongs to that
// move, so a newer move keeps its own options. A profile or plan-mode override
// replaces the stored request's value; the rest reach startTask as entry
// options. A storage error is returned so the caller can abort the launch.
func (s *Service) claimDeferredMoveOptions(
	ctx context.Context, taskID string, pending *pendingWorkflowMove, req *LaunchSessionRequest,
) (bool, error) {
	if pending == nil {
		return false, nil
	}
	claimer, ok := s.repo.(workflowMoveMarkerClaimer)
	if !ok {
		return false, errMoveMarkerStoreUnavailable
	}
	claimed, err := claimer.RemoveTaskMetadataKeyIfField(
		ctx, taskID, models.MetaKeyWorkflowMovePending, workflowMoveIDKey, pending.moveID)
	if err != nil || !claimed {
		return false, err
	}
	options := pending.options
	if options.AgentProfileID != "" {
		req.AgentProfileID = options.AgentProfileID
		req.ProfileExplicit = true
	}
	if options.PlanMode != nil {
		req.PlanMode = *options.PlanMode
	}
	req.entryOptions = options
	return true, nil
}

// restoreDeferredMoveOptions puts a claimed marker back after a failed
// deferred start, unless a newer move wrote its own or the task left the step.
func (s *Service) restoreDeferredMoveOptions(ctx context.Context, taskID string, pending *pendingWorkflowMove) {
	if pending == nil {
		return
	}
	restorer, ok := s.repo.(workflowMoveMarkerRestorer)
	if !ok {
		return
	}
	if _, err := restorer.SetTaskMetadataKeyIfAbsentAtStep(
		ctx, taskID, pending.stepID, models.MetaKeyWorkflowMovePending, pending.marker); err != nil {
		s.logger.Warn("failed to restore workflow move options after a failed deferred start",
			zap.String("task_id", taskID), zap.Error(err))
	}
}
