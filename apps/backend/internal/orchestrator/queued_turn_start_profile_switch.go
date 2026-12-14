package orchestrator

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// queuedTurnStartRestartError ends a claimed dispatch after its entry returns
// to a queue. redrainSessionID is set only when a committed transition names a
// recipient session. It stays empty when evaluation or application fails, so
// the worker leaves the entry queued without recording or prompting it.
type queuedTurnStartRestartError struct {
	sourceSessionID  string
	redrainSessionID string
	turnStartErr     error
}

type queuedTurnStartTransitionRequeue struct {
	attempted bool
	requeued  bool
}

func (e *queuedTurnStartRestartError) Error() string {
	switch {
	case e.redrainSessionID == "":
		return fmt.Sprintf("queued on_turn_start failed; entry retained on session %s: %v",
			e.sourceSessionID, e.turnStartErr)
	case e.redrainSessionID != e.sourceSessionID:
		return fmt.Sprintf("queued on_turn_start switched session %s to %s",
			e.sourceSessionID, e.redrainSessionID)
	default:
		return fmt.Sprintf("queued on_turn_start applied on session %s", e.sourceSessionID)
	}
}

func (s *Service) newQueuedTurnStartTransitionRequeue(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	lifecyclePrompt bool,
) (*queuedTurnStartTransitionRequeue, func() error) {
	if lifecyclePrompt || s.messageQueue == nil {
		return nil, nil
	}
	if _, managed := managedInputIDFromQueueMessage(queuedMsg); managed {
		return nil, nil
	}
	state := &queuedTurnStartTransitionRequeue{}
	return state, func() error {
		state.attempted = true
		if err := s.requeueQueuedTurnStartEntry(ctx, identity, queuedMsg, true); err != nil {
			return err
		}
		state.requeued = true
		return nil
	}
}

// requeueQueuedTurnStartEntry returns the claimed entry to its source queue.
// The processed marker is set only when the evaluated transition is about to
// run, so a failed evaluation can be retried without losing turn-start work.
func (s *Service) requeueQueuedTurnStartEntry(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	processed bool,
) error {
	retained := *queuedMsg
	retained.Metadata = make(map[string]interface{}, len(queuedMsg.Metadata)+1)
	for key, value := range queuedMsg.Metadata {
		retained.Metadata[key] = value
	}
	if processed {
		retained.Metadata[MetaKeyTurnStartAlreadyProcessed] = true
	} else {
		delete(retained.Metadata, MetaKeyTurnStartAlreadyProcessed)
	}
	var requeueErr error
	if identity.SessionIncarnationID != "" {
		requeueErr = s.messageQueue.RequeueAtHeadForSession(ctx, identity, &retained)
	} else {
		requeueErr = s.messageQueue.RequeueAtHead(ctx, &retained)
	}
	if requeueErr != nil {
		return fmt.Errorf("return queued entry before on_turn_start: %w", requeueErr)
	}
	s.publishQueueStatusEvent(ctx, queuedMsg.SessionID)
	return nil
}

// finishQueuedTurnStartRestart settles the source worker after the entry was
// returned to a queue. The entry is never acknowledged here: it is delivered
// by the drain of the session that now owns it, or it stays queued.
func (s *Service) finishQueuedTurnStartRestart(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
	restart *queuedTurnStartRestartError,
) {
	if restart.redrainSessionID == "" {
		s.logger.Warn("queued on_turn_start failed; message stays queued on its session",
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("session_id", restart.sourceSessionID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(restart.turnStartErr))
		return
	}
	s.logger.Info("queued message re-dispatched after on_turn_start",
		zap.String("task_id", queuedMsg.TaskID),
		zap.String("source_session_id", restart.sourceSessionID),
		zap.String("delivery_session_id", restart.redrainSessionID),
		zap.String("queue_id", queuedMsg.ID))
	if restart.redrainSessionID != restart.sourceSessionID {
		s.publishQueueStatusEvent(ctx, restart.sourceSessionID)
		s.publishQueueStatusEvent(ctx, restart.redrainSessionID)
	}
	outcome := s.drainQueuedMessageForPromptableSessionOutcome(ctx, restart.redrainSessionID)
	if restart.redrainSessionID == restart.sourceSessionID && outcome != queueDrainDispatched {
		s.publishRetainedQueueSessionWaiting(ctx, queuedMsg.TaskID, restart.sourceSessionID)
	}
}

func (s *Service) publishRetainedQueueSessionWaiting(ctx context.Context, taskID, sessionID string) {
	if s.messageQueue.GetStatus(ctx, sessionID).Count == 0 {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.State != models.TaskSessionStateWaitingForInput {
		return
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		s.logger.Warn("failed to publish waiting state for retained queued message",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	s.publishSessionWaitingEvent(ctx, taskID, sessionID, task.WorkflowStepID, session)
}
