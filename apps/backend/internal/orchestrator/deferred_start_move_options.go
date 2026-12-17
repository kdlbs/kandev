package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// deferredEntry is the step entry a deferred start was chosen for, read from
// one task snapshot: its step and the move marker it saw. The claim matches
// both, so a start never launches for an entry a later move replaced.
type deferredEntry struct {
	stepID  string
	moveID  string
	options *workflowmove.EntryOptions
}

func (s *Service) deferredEntryFromTask(task *models.Task) deferredEntry {
	return deferredEntry{
		stepID:  task.WorkflowStepID,
		moveID:  workflowMoveIDFromTask(task),
		options: s.workflowMovePendingOptions(task),
	}
}

func workflowMoveIDFromTask(task *models.Task) string {
	if task == nil {
		return ""
	}
	fields, _ := task.Metadata[models.MetaKeyWorkflowMovePending].(map[string]interface{})
	moveID, _ := fields[workflowMoveIDKey].(string)
	return moveID
}

// claimDeferredEntry takes the deferred start's launch keys and the entry's
// move marker together. It returns nil when the task left the entry, a later
// move replaced the marker, or another launcher already took the start.
func (s *Service) claimDeferredEntry(
	ctx context.Context, taskID string, entry deferredEntry, eventName string,
) *models.DeferredEntryClaim {
	claim, claimed, err := s.repo.TakeTaskDeferredEntry(ctx, taskID, entry.stepID, entry.moveID)
	if err != nil {
		s.logger.Warn(eventName+": failed to claim deferred start", zap.String("task_id", taskID), zap.Error(err))
		return nil
	}
	if !claimed {
		return nil
	}
	return claim
}

// restoreDeferredEntry returns a failed launch's claim. The marker comes back
// only while the task is still on the claimed entry.
func (s *Service) restoreDeferredEntry(
	ctx context.Context, taskID string, claim *models.DeferredEntryClaim, eventName string,
) {
	if claim == nil {
		return
	}
	if err := s.repo.RestoreTaskDeferredEntry(ctx, taskID, claim); err != nil {
		s.logger.Warn(eventName+": failed to restore deferred start", zap.String("task_id", taskID), zap.Error(err))
	}
}

// applyDeferredEntryOptions applies a claimed move's options to the deferred
// start. A profile or plan-mode override replaces the stored request's value;
// the rest reach startTask as entry options.
func applyDeferredEntryOptions(req *LaunchSessionRequest, options *workflowmove.EntryOptions) {
	if options == nil {
		return
	}
	if options.AgentProfileID != "" {
		req.AgentProfileID = options.AgentProfileID
		req.ProfileExplicit = true
	}
	if options.PlanMode != nil {
		req.PlanMode = *options.PlanMode
	}
	req.entryOptions = options
}

// cancelDeferredStartForIdleMove consumes the move marker and the deferred
// start together when the entry the move asked to keep idle unblocks, so no
// later sweep launches the start the move turned off. The marker alone is
// cleared only when the entry has no deferred start; a failed claim keeps both.
func (s *Service) cancelDeferredStartForIdleMove(ctx context.Context, task *models.Task, eventName string) {
	entry := s.deferredEntryFromTask(task)
	_, claimed, err := s.repo.TakeTaskDeferredEntry(ctx, task.ID, entry.stepID, entry.moveID)
	if err != nil {
		s.logger.Warn(eventName+": failed to cancel deferred start for idle move", zap.String("task_id", task.ID), zap.Error(err))
		return
	}
	if !claimed {
		s.clearWorkflowMovePending(ctx, task)
	}
}
