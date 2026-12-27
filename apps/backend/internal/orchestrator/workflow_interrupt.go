package orchestrator

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/models"
)

type workflowWaitSupersessionStore interface {
	CancelWorkflowWaitsForSession(context.Context, string, string, string, time.Time) (int64, error)
	CancelWorkflowWaitsForDepartedStep(context.Context, string, string, string, time.Time) (int64, error)
	SupersedeWorkflowWait(context.Context, string, string, time.Time) (*models.WorkflowWait, bool, error)
	MarkWorkflowCompletionCorrection(context.Context, string) error
}

func (s *Service) installWorkflowWaitInputObserver(queue interface {
	SetInputAdmissionObserver(func(context.Context, messagequeue.QueueSessionIdentity, string))
}) {
	if queue == nil {
		return
	}
	queue.SetInputAdmissionObserver(func(ctx context.Context, identity messagequeue.QueueSessionIdentity, queueID string) {
		// A workflow wait wake is itself a synthetic delivery, not new input.
		if queueID != "" && models.WorkflowWaitDeliveryID(ctx) == queueID {
			return
		}
		s.supersedeWorkflowWaitsForInput(ctx, identity.TaskID, identity.SessionID)
	})
}

// supersedeWorkflowWaitsForInput cancels pending waits when material input is
// accepted for the session. The durable message row records proof invalidation.
func (s *Service) supersedeWorkflowWaitsForInput(ctx context.Context, taskID, sessionID string) {
	if s == nil || s.repo == nil {
		return
	}
	store, ok := s.repo.(workflowWaitSupersessionStore)
	if !ok {
		return
	}
	s.removeWorkflowWaitWakeQueueEntries(context.WithoutCancel(ctx), taskID, sessionID)
	if cancelled, err := store.CancelWorkflowWaitsForSession(context.WithoutCancel(ctx), taskID, sessionID,
		"superseded:new_input", time.Now().UTC()); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to supersede workflow waits for new input",
				zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		}
	} else if cancelled > 0 {
		steptelemetry.RecordWorkflowWake("unknown", "superseded")
	}
}

// supersedeWorkflowWaitsForCancellation clears waits and automatic-exit proof
// when an explicit or steering cancellation ends the turn.
func (s *Service) supersedeWorkflowWaitsForCancellation(ctx context.Context, sessionID string) {
	if s == nil || s.repo == nil || sessionID == "" {
		return
	}
	session, err := s.repo.GetTaskSession(context.WithoutCancel(ctx), sessionID)
	if err != nil || session == nil {
		return
	}
	s.supersedeWorkflowWaitsForTaskSession(ctx, session.TaskID, sessionID)
}

func (s *Service) supersedeWorkflowWaitsForTaskSession(ctx context.Context, taskID, sessionID string) {
	if s == nil || s.repo == nil || taskID == "" || sessionID == "" {
		return
	}
	store, ok := s.repo.(workflowWaitSupersessionStore)
	if !ok {
		return
	}
	now := time.Now().UTC()
	if cancelled, err := store.CancelWorkflowWaitsForSession(context.WithoutCancel(ctx), taskID, sessionID,
		"cancelled", now); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to cancel workflow waits for cancellation",
				zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		}
	} else if cancelled > 0 {
		steptelemetry.RecordWorkflowWake("unknown", "cancelled")
	}
	if err := store.MarkWorkflowCompletionCorrection(context.WithoutCancel(ctx), taskID); err != nil && s.logger != nil {
		s.logger.Warn("failed to retire workflow completion proof for cancellation",
			zap.String("task_id", taskID), zap.Error(err))
	}
	s.publishWorkflowCompletionChanged(context.WithoutCancel(ctx), taskID)
}

// supersedeWorkflowWaitsForDepartedStep silently clears waits bound to a step
// the task has left so a completed move never produces an orphan wake.
func (s *Service) supersedeWorkflowWaitsForDepartedStep(ctx context.Context, taskID, fromStepID string) {
	if s == nil || s.repo == nil || taskID == "" || fromStepID == "" {
		return
	}
	store, ok := s.repo.(workflowWaitSupersessionStore)
	if !ok {
		return
	}
	if _, err := store.CancelWorkflowWaitsForDepartedStep(context.WithoutCancel(ctx), taskID, fromStepID,
		"moved", time.Now().UTC()); err != nil && s.logger != nil {
		s.logger.Warn("failed to clear workflow waits for departed step",
			zap.String("task_id", taskID), zap.String("step_id", fromStepID), zap.Error(err))
	}
}

func (s *Service) workflowWaitVisitCurrent(ctx context.Context, wait *models.WorkflowWait) (bool, error) {
	if wait == nil || s.repo == nil {
		return false, nil
	}
	task, err := s.repo.GetTask(ctx, wait.TaskID)
	if err != nil || task == nil {
		return false, err
	}
	if task.WorkflowID != wait.WorkflowID || task.WorkflowStepID != wait.StepID {
		return false, nil
	}
	if reader, ok := s.repo.(workflowTaskStepEntryReader); ok {
		workflowID, stepID, entryID, err := reader.GetTaskWorkflowStepEntry(ctx, wait.TaskID)
		if err != nil {
			return false, err
		}
		if workflowID != wait.WorkflowID || stepID != wait.StepID ||
			(wait.EntryID != 0 && entryID != wait.EntryID) {
			return false, nil
		}
	}
	return true, nil
}

func (s *Service) removeWorkflowWaitWakeQueueEntries(ctx context.Context, taskID, sessionID string) {
	if s.messageQueue == nil || s.repo == nil {
		return
	}
	lister, ok := s.repo.(interface {
		ListWorkflowWaitWakeQueueIDs(context.Context, string, string) ([]string, error)
	})
	if !ok {
		return
	}
	ids, err := lister.ListWorkflowWaitWakeQueueIDs(ctx, taskID, sessionID)
	if err != nil || len(ids) == 0 {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.QueueIncarnationID == "" {
		return
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: session.QueueIncarnationID,
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, removeErr := s.messageQueue.RemoveEntryForSession(ctx, identity, id); removeErr != nil && s.logger != nil {
			s.logger.Debug("workflow wait wake already dispatched or removed",
				zap.String("queue_id", id), zap.Error(removeErr))
		}
	}
}
