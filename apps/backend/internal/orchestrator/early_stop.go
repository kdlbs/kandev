package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"go.uber.org/zap"
)

const workflowEarlyStopPromptMetadataKey = "workflow_early_stop_prompt"

const (
	workflowEarlyStopPromptContinue = "continue"
	workflowEarlyStopPromptHelp     = "help"
)

var errWorkflowEarlyStopSessionInactive = errors.New("workflow early-stop recipient is inactive")

type workflowEarlyStopPrompt struct {
	Kind      string `json:"kind"`
	SessionID string `json:"session_id"`
	StepID    string `json:"step_id"`
	EntryID   int64  `json:"entry_id"`
	TurnID    string `json:"turn_id"`
	Count     int    `json:"count"`
}

func (s *Service) recordWorkflowEarlyStop(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) {
	if !s.workflowEarlyStopPolicyApplies(task, session, step) {
		return
	}
	entryID, owner := s.workflowEarlyStopOwner(ctx, task, session, step)
	if !owner {
		return
	}
	turn, valid := s.workflowEarlyStopTurn(ctx, task, session, step, entryID)
	if !valid {
		return
	}
	record := models.WorkflowEarlyStopRecord{StepID: step.ID, EntryID: entryID, TurnID: turn.ID, Pending: true}
	s.storeWorkflowEarlyStopRecord(ctx, task.ID, session.ID, record)
}

func (s *Service) workflowEarlyStopPolicyApplies(
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) bool {
	if task == nil || session == nil || step == nil || task.WorkflowStepID != step.ID ||
		!step.AutoAdvanceRequiresSignal || step.EarlyStop == nil || !workflowStepHasCompletionMove(step) {
		return false
	}
	if err := step.EarlyStop.Validate(); err != nil {
		s.logger.Warn("invalid workflow early-stop policy",
			zap.String("task_id", task.ID), zap.String("step_id", step.ID), zap.Error(err))
		return false
	}
	return true
}

func (s *Service) workflowEarlyStopTurn(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	entryID int64,
) (*models.Turn, bool) {
	turnID := models.WorkflowCompletionTurnIDFromContext(ctx, task.ID, session.ID)
	var turn *models.Turn
	var err error
	if turnID != "" {
		if s.turnService != nil {
			turn, err = s.turnService.GetTurn(ctx, turnID)
		} else if reader, ok := s.repo.(interface {
			GetTurn(context.Context, string) (*models.Turn, error)
		}); ok {
			turn, err = reader.GetTurn(ctx, turnID)
		} else {
			return nil, false
		}
	} else {
		turn, err = s.agentSubscriptionLatestTurn(ctx, session.ID)
	}
	if err != nil || turn == nil || turn.CompletedAt == nil || turn.TaskID != task.ID ||
		turn.TaskSessionID != session.ID ||
		models.StringFromAny(turn.Metadata[models.TurnMetaKeyWorkflowStepIDAtStart]) != step.ID {
		return nil, false
	}
	if failed, _ := turn.Metadata[models.TurnMetaKeyErrorTerminated].(bool); failed {
		return nil, false
	}
	rawEntry, hasEntry := turn.Metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart]
	if hasEntry {
		turnEntry, valid := models.WorkflowEntryIDFromAny(rawEntry)
		if !valid || turnEntry != entryID {
			return nil, false
		}
	} else if entryID != 0 {
		return nil, false
	}
	return turn, true
}

func (s *Service) storeWorkflowEarlyStopRecord(
	ctx context.Context,
	taskID, sessionID string,
	record models.WorkflowEarlyStopRecord,
) {
	for attempt := 0; attempt < 4; attempt++ {
		current, readErr := s.repo.GetTaskSession(ctx, sessionID)
		if readErr != nil || current == nil {
			return
		}
		previous, exists := models.LoadWorkflowEarlyStopRecord(current.Metadata)
		if exists && previous.StepID == record.StepID && previous.EntryID == record.EntryID {
			if previous.TurnID == record.TurnID {
				return
			}
			record.Count = previous.Count
			record.AskedInitial = previous.AskedInitial
		}
		var expected *models.WorkflowEarlyStopRecord
		if exists {
			expected = &previous
		}
		stored, writeErr := s.compareAndSwapWorkflowEarlyStop(ctx, sessionID, expected, &record)
		if writeErr != nil {
			s.logger.Warn("failed to record workflow early stop",
				zap.String("task_id", taskID), zap.String("session_id", sessionID),
				zap.String("step_id", record.StepID), zap.Error(writeErr))
			return
		}
		if stored {
			return
		}
	}
}

func workflowStepHasCompletionMove(step *wfmodels.WorkflowStep) bool {
	if step == nil {
		return false
	}
	for _, action := range step.Events.OnTurnComplete {
		switch action.Type {
		case wfmodels.OnTurnCompleteMoveToStep,
			wfmodels.OnTurnCompleteMoveToNext,
			wfmodels.OnTurnCompleteMoveToPrevious:
			return true
		}
	}
	return false
}

func (s *Service) workflowEarlyStopOwner(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) (int64, bool) {
	if task == nil || session == nil || step == nil || task.ID == "" || session.TaskID != task.ID ||
		task.WorkflowID == "" || task.WorkflowStepID != step.ID {
		return 0, false
	}
	reader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return 0, false
	}
	workflowID, currentStepID, entryID, err := reader.GetTaskWorkflowStepEntry(ctx, task.ID)
	if err != nil || workflowID != task.WorkflowID || currentStepID != step.ID {
		return 0, false
	}
	if handled, owner := s.workflowEarlyStopRouteOwner(ctx, task, session, step, entryID); handled {
		return entryID, owner
	}
	initial, hasInitial := models.LoadWorkflowInitialSessionSnapshot(task.Metadata)
	return entryID, hasInitial && initial.SessionID == session.ID
}

func (s *Service) workflowEarlyStopRouteOwner(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	entryID int64,
) (handled, owner bool) {
	if _, hasRoute := task.Metadata[models.MetaKeyWorkflowSessionRoute]; !hasRoute {
		return false, false
	}
	route, valid := models.LoadWorkflowSessionRoute(task.Metadata)
	if !valid {
		return true, false
	}
	if route.DestinationStepID != step.ID {
		return false, false
	}
	committedEntry, owner := s.committedWorkflowOwnerEntry(ctx, task.ID, step.ID, session.ID, route)
	return true, owner && committedEntry == entryID
}

func (s *Service) compareAndSwapWorkflowEarlyStop(
	ctx context.Context,
	sessionID string,
	expected, next *models.WorkflowEarlyStopRecord,
) (bool, error) {
	writer, ok := s.repo.(interface {
		CompareAndSwapWorkflowEarlyStop(context.Context, string, *models.WorkflowEarlyStopRecord, *models.WorkflowEarlyStopRecord) (bool, error)
	})
	if !ok {
		return false, errors.New("workflow early-stop repository is unavailable")
	}
	return writer.CompareAndSwapWorkflowEarlyStop(ctx, sessionID, expected, next)
}

func (s *Service) evaluateWorkflowEarlyStopsForTask(ctx context.Context, taskID string) {
	if s == nil || s.repo == nil || taskID == "" {
		return
	}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to list sessions for workflow early-stop evaluation",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	for _, session := range sessions {
		if _, pending := models.LoadWorkflowEarlyStopRecord(session.Metadata); !pending {
			continue
		}
		s.evaluateWorkflowEarlyStop(ctx, taskID, session.ID)
	}
}

func (s *Service) evaluateWorkflowEarlyStop(ctx context.Context, taskID, sessionID string) {
	candidate, ready := s.loadWorkflowEarlyStopCandidate(ctx, taskID, sessionID)
	if !ready || !s.workflowEarlyStopReady(ctx, candidate) {
		return
	}
	start, completed, found, err := s.workflowEarlyStopTurnInterval(ctx, candidate.record.TurnID)
	if err != nil || !found {
		return
	}
	if direct, err := s.hasDirectUserMessageAfter(ctx, candidate.session.ID, completed); err != nil {
		return
	} else if direct {
		s.resetWorkflowEarlyStop(ctx, candidate.session.ID)
		return
	}
	recipients, err := s.listWorkflowEarlyStopRecipients(ctx, candidate.session.ID, start)
	if err != nil || s.workflowEarlyStopHeldByRecipients(ctx, taskID, candidate.session.ID, recipients) {
		return
	}
	if candidate.record.Count < candidate.step.EarlyStop.MaxContinues {
		s.queueWorkflowEarlyStopContinuation(ctx, candidate.task, candidate.session, candidate.step, candidate.record)
		return
	}
	s.queueWorkflowEarlyStopHelp(ctx, candidate.task, candidate.session, candidate.step, candidate.record)
}

type workflowEarlyStopCandidate struct {
	task    *models.Task
	session *models.TaskSession
	step    *wfmodels.WorkflowStep
	record  models.WorkflowEarlyStopRecord
}

func (s *Service) loadWorkflowEarlyStopCandidate(
	ctx context.Context,
	taskID, sessionID string,
) (workflowEarlyStopCandidate, bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return workflowEarlyStopCandidate{}, false
	}
	record, ok := models.LoadWorkflowEarlyStopRecord(session.Metadata)
	if !ok || !record.Pending {
		return workflowEarlyStopCandidate{}, false
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || taskArchived(task) {
		return workflowEarlyStopCandidate{}, false
	}
	step, err := s.workflowStepGetter.GetStep(ctx, record.StepID)
	if err != nil || step == nil || !s.workflowEarlyStopPolicyApplies(task, session, step) {
		return workflowEarlyStopCandidate{}, false
	}
	entryID, owner := s.workflowEarlyStopOwner(ctx, task, session, step)
	if !owner || entryID != record.EntryID {
		s.clearWorkflowEarlyStop(ctx, session.ID, record)
		return workflowEarlyStopCandidate{}, false
	}
	return workflowEarlyStopCandidate{task: task, session: session, step: step, record: record}, true
}

func (s *Service) workflowEarlyStopReady(ctx context.Context, candidate workflowEarlyStopCandidate) bool {
	task, session, step, record := candidate.task, candidate.session, candidate.step, candidate.record
	settled, settledTurnID, err := s.agentSubscriptionSessionSettled(ctx, session)
	if err != nil || !settled || settledTurnID != record.TurnID {
		return false
	}
	if s.workflowEarlyStopHasCompletionSignal(ctx, task.ID, step.ID, session) {
		s.clearWorkflowEarlyStop(ctx, session.ID, record)
		return false
	}
	if s.workflowEarlyStopHasPendingCompletionEvaluation(ctx, task.ID, step.ID, record.EntryID) {
		return false
	}
	return s.workflowEarlyStopCanQueue(ctx, task, session, record.TurnID)
}

func (s *Service) workflowEarlyStopHasCompletionSignal(
	ctx context.Context,
	taskID, stepID string,
	session *models.TaskSession,
) bool {
	signal, hasSignal := s.matchingStepCompletionSignal(ctx, taskID, stepID, session)
	return hasSignal && signal != nil
}

func (s *Service) workflowEarlyStopHasPendingCompletionEvaluation(
	ctx context.Context,
	taskID, stepID string,
	entryID int64,
) bool {
	if s.workflowCompletionStateStore == nil {
		return false
	}
	evaluation, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, taskID)
	return err != nil || (evaluation != nil && evaluation.StepID == stepID && evaluation.EntryID == entryID)
}

func (s *Service) workflowEarlyStopCanQueue(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	turnID string,
) bool {
	waitReader, ok := s.repo.(workflowWaitTurnReader)
	if !ok {
		return false
	}
	waiting, err := waitReader.HasWorkflowWaitForTurn(ctx, task.ID, session.ID, session.QueueIncarnationID, turnID)
	if err != nil || waiting {
		return false
	}
	if s.messageQueue == nil {
		return false
	}
	identity, err := s.resolveQueueIdentityForSession(ctx, session)
	if err != nil {
		return false
	}
	queue, err := s.messageQueue.Snapshot(ctx, identity)
	if err != nil || !queue.AutoRun || queue.Count > 0 {
		return false
	}
	return true
}

func (s *Service) workflowEarlyStopHeldByRecipients(
	ctx context.Context,
	taskID, sourceSessionID string,
	recipients []models.WorkflowEarlyStopRecipient,
) bool {
	if s.workflowEarlyStopHeldByPersistedRecipients(ctx, taskID, sourceSessionID, recipients) {
		return true
	}
	return s.workflowEarlyStopMessageIsDispatching(sourceSessionID) ||
		s.workflowEarlyStopHasQueuedSiblingMessage(ctx, taskID, sourceSessionID)
}

// workflowEarlyStopMessageIsDispatching reports a message from sourceSessionID
// that left its queue and has not opened the recipient's turn. Neither the
// queue nor the recipient's turns show it during that interval.
func (s *Service) workflowEarlyStopMessageIsDispatching(sourceSessionID string) bool {
	dispatching := false
	inspect := func(_, value any) bool {
		reservation, ok := value.(*queuedDispatchReservation)
		if !ok || reservation.source == nil || reservation.successorTurnID() != "" {
			return true
		}
		sender, _ := reservation.source.Metadata[messagequeue.MetadataSenderSessionID].(string)
		dispatching = sender == sourceSessionID
		return !dispatching
	}
	s.dispatchingQueued.Range(inspect)
	if !dispatching {
		s.acceptedQueuedDispatch.Range(inspect)
	}
	return dispatching
}

func (s *Service) workflowEarlyStopHeldByPersistedRecipients(
	ctx context.Context,
	taskID, sourceSessionID string,
	recipients []models.WorkflowEarlyStopRecipient,
) bool {
	for _, recipient := range recipients {
		if recipient.TaskID != taskID {
			s.cancelWorkflowEarlyStop(ctx, sourceSessionID)
			return true
		}
		if recipient.SessionID == "" || recipient.SessionID == sourceSessionID {
			continue
		}
		if s.workflowEarlyStopRecipientIsActive(ctx, recipient.SessionID) {
			return true
		}
	}
	return false
}

func (s *Service) workflowEarlyStopRecipientIsActive(ctx context.Context, sessionID string) bool {
	target, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || target == nil {
		return true
	}
	if target.State == models.TaskSessionStateCompleted || target.State == models.TaskSessionStateCancelled {
		return false
	}
	settled, _, err := s.agentSubscriptionSessionSettled(ctx, target)
	return err != nil || !settled
}

func (s *Service) workflowEarlyStopHasQueuedSiblingMessage(ctx context.Context, taskID, sourceSessionID string) bool {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return true
	}
	for _, target := range sessions {
		if target.ID != sourceSessionID && s.workflowEarlyStopQueueHasSender(ctx, target.ID, sourceSessionID) {
			return true
		}
	}
	return false
}

func (s *Service) workflowEarlyStopQueueHasSender(ctx context.Context, targetSessionID, sourceSessionID string) bool {
	entries, err := s.messageQueue.ListEntries(ctx, targetSessionID)
	if err != nil {
		return true
	}
	for _, entry := range entries {
		if sender, _ := entry.Metadata[messagequeue.MetadataSenderSessionID].(string); sender == sourceSessionID {
			return true
		}
	}
	return false
}

func (s *Service) queueWorkflowEarlyStopContinuation(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	previous models.WorkflowEarlyStopRecord,
) {
	claimed := previous
	claimed.Pending = false
	claimed.Count++
	claimed.AskedInitial = false
	stored, err := s.compareAndSwapWorkflowEarlyStop(ctx, session.ID, &previous, &claimed)
	if err != nil || !stored {
		return
	}
	prompt := fmt.Sprintf(
		"You stopped without completing this step (%d of %d). Continue the remaining work. If it is done, signal completion with step_complete_kandev. If you are blocked or were told to pause, ask the user.",
		claimed.Count, step.EarlyStop.MaxContinues,
	)
	metadata := workflowEarlyStopPromptMetadata(workflowEarlyStopPromptContinue, session.ID, step, claimed)
	_, identity, err := s.queueLifecyclePrompt(ctx, session, task.ID, prompt, metadata,
		"early-stop:"+session.ID, errWorkflowEarlyStopSessionInactive)
	if err != nil {
		s.rollbackWorkflowEarlyStopClaim(ctx, session.ID, claimed, previous)
		s.logger.Warn("failed to queue workflow early-stop continuation",
			zap.String("task_id", task.ID), zap.String("session_id", session.ID),
			zap.String("step_id", step.ID), zap.Int("count", claimed.Count), zap.Error(err))
		return
	}
	s.launchWorkflowEarlyStopDrain(identity)
}

func (s *Service) queueWorkflowEarlyStopHelp(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	previous models.WorkflowEarlyStopRecord,
) {
	claimed := previous
	claimed.Pending = false
	if s.queueWorkflowEarlyStopInitialHelp(ctx, task, session, step, previous, claimed) {
		return
	}
	claimed.AskedInitial = false
	stored, err := s.compareAndSwapWorkflowEarlyStop(ctx, session.ID, &previous, &claimed)
	if err != nil || !stored {
		return
	}
	message := fmt.Sprintf(
		"The agent stopped again without completing %s. The limit of %d was reached, so this step now needs you.",
		workflowEarlyStopStepLabel(step), step.EarlyStop.MaxContinues,
	)
	if s.messageCreator == nil {
		s.rollbackWorkflowEarlyStopClaim(ctx, session.ID, claimed, previous)
		return
	}
	if err := s.messageCreator.CreateLifecycleSessionMessage(ctx, task.ID, message, session.ID,
		string(models.MessageTypeStatus), map[string]interface{}{
			"workflow_early_stop_limit": map[string]interface{}{
				"step_id": step.ID, "entry_id": claimed.EntryID, "turn_id": claimed.TurnID,
				"count": claimed.Count,
			},
		}); err != nil {
		s.rollbackWorkflowEarlyStopClaim(ctx, session.ID, claimed, previous)
		s.logger.Warn("failed to create workflow early-stop limit message",
			zap.String("task_id", task.ID), zap.String("session_id", session.ID), zap.Error(err))
	}
}

func (s *Service) queueWorkflowEarlyStopInitialHelp(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	previous, claimed models.WorkflowEarlyStopRecord,
) bool {
	if step.EarlyStop.Then != wfmodels.EarlyStopThenInitialAgent || previous.AskedInitial {
		return false
	}
	initial, exists := models.LoadWorkflowInitialSessionSnapshot(task.Metadata)
	if !exists || initial.SessionID == session.ID {
		return false
	}
	recipient, available := s.promptableEarlyStopInitialSession(ctx, task.ID, initial.SessionID)
	if !available {
		return false
	}
	claimed.AskedInitial = true
	stored, err := s.compareAndSwapWorkflowEarlyStop(ctx, session.ID, &previous, &claimed)
	if err != nil || !stored {
		return true
	}
	prompt := fmt.Sprintf(
		"The %q step agent session %q has stopped without completing the step after %d %s. Please review its latest messages and reply to that session with one clear decision, or ask the user if the step is blocked.",
		workflowEarlyStopStepLabel(step), session.ID, claimed.Count,
		workflowEarlyStopContinuationNoun(claimed.Count),
	)
	metadata := workflowEarlyStopPromptMetadata(workflowEarlyStopPromptHelp, session.ID, step, claimed)
	_, identity, queueErr := s.queueLifecyclePrompt(ctx, recipient, task.ID, prompt, metadata,
		"early-stop-help:"+session.ID, errWorkflowEarlyStopSessionInactive)
	if queueErr != nil {
		s.rollbackWorkflowEarlyStopClaim(ctx, session.ID, claimed, previous)
		s.logger.Warn("failed to queue workflow early-stop help request",
			zap.String("task_id", task.ID), zap.String("session_id", session.ID),
			zap.String("recipient_session_id", recipient.ID), zap.Error(queueErr))
		return true
	}
	s.launchWorkflowEarlyStopDrain(identity)
	return true
}

func workflowEarlyStopContinuationNoun(count int) string {
	if count == 1 {
		return "continuation"
	}
	return "continuations"
}

func (s *Service) promptableEarlyStopInitialSession(ctx context.Context, taskID, sessionID string) (*models.TaskSession, bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID ||
		(session.State != models.TaskSessionStateIdle && session.State != models.TaskSessionStateWaitingForInput) {
		return nil, false
	}
	settled, _, err := s.agentSubscriptionSessionSettled(ctx, session)
	if err != nil || !settled || s.messageQueue == nil {
		return nil, false
	}
	identity, err := s.resolveQueueIdentityForSession(ctx, session)
	if err != nil {
		return nil, false
	}
	status, err := s.messageQueue.Snapshot(ctx, identity)
	if err != nil || !status.AutoRun || status.Count > 0 {
		return nil, false
	}
	return session, true
}

func (s *Service) recoverWorkflowEarlyStops(ctx context.Context) {
	sessions, err := s.repo.ListActiveTaskSessions(ctx)
	if err != nil {
		s.logger.Warn("failed to list sessions for workflow early-stop recovery", zap.Error(err))
		return
	}
	for _, session := range sessions {
		if record, ok := models.LoadWorkflowEarlyStopRecord(session.Metadata); ok && record.Pending {
			s.evaluateWorkflowEarlyStop(ctx, session.TaskID, session.ID)
		}
	}
}

func (s *Service) resetWorkflowEarlyStop(ctx context.Context, sessionID string) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return
	}
	record, ok := models.LoadWorkflowEarlyStopRecord(session.Metadata)
	if !ok {
		return
	}
	updated := record
	updated.Pending = false
	updated.Count = 0
	updated.AskedInitial = false
	if _, err := s.compareAndSwapWorkflowEarlyStop(ctx, sessionID, &record, &updated); err != nil {
		s.logger.Warn("failed to reset workflow early-stop count",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

func (s *Service) clearWorkflowEarlyStop(ctx context.Context, sessionID string, record models.WorkflowEarlyStopRecord) {
	updated := record
	updated.Pending = false
	_, _ = s.compareAndSwapWorkflowEarlyStop(ctx, sessionID, &record, &updated)
}

func (s *Service) cancelWorkflowEarlyStop(ctx context.Context, sessionID string) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return
	}
	record, ok := models.LoadWorkflowEarlyStopRecord(session.Metadata)
	if ok && record.Pending {
		s.clearWorkflowEarlyStop(ctx, sessionID, record)
	}
}

func (s *Service) rollbackWorkflowEarlyStopClaim(
	ctx context.Context,
	sessionID string,
	claimed, previous models.WorkflowEarlyStopRecord,
) {
	if _, err := s.compareAndSwapWorkflowEarlyStop(ctx, sessionID, &claimed, &previous); err != nil {
		s.logger.Warn("failed to restore workflow early-stop claim",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

func workflowEarlyStopStepLabel(step *wfmodels.WorkflowStep) string {
	if step == nil {
		return "current"
	}
	if label := strings.TrimSpace(step.Name); label != "" {
		return label
	}
	return step.ID
}

func (s *Service) workflowEarlyStopTurnInterval(
	ctx context.Context,
	turnID string,
) (startedAt, completedAt time.Time, found bool, err error) {
	reader, ok := s.repo.(interface {
		WorkflowEarlyStopTurnInterval(context.Context, string) (time.Time, time.Time, bool, error)
	})
	if !ok {
		return time.Time{}, time.Time{}, false, errors.New("workflow early-stop turn reader is unavailable")
	}
	return reader.WorkflowEarlyStopTurnInterval(ctx, turnID)
}

func (s *Service) listWorkflowEarlyStopRecipients(
	ctx context.Context,
	senderSessionID string,
	startedAt time.Time,
) ([]models.WorkflowEarlyStopRecipient, error) {
	reader, ok := s.repo.(interface {
		ListWorkflowEarlyStopRecipients(context.Context, string, time.Time) ([]models.WorkflowEarlyStopRecipient, error)
	})
	if !ok {
		return nil, errors.New("workflow early-stop recipient reader is unavailable")
	}
	return reader.ListWorkflowEarlyStopRecipients(ctx, senderSessionID, startedAt)
}

func (s *Service) hasDirectUserMessageAfter(ctx context.Context, sessionID string, completedAt time.Time) (bool, error) {
	reader, ok := s.repo.(interface {
		HasDirectUserMessageAfter(context.Context, string, time.Time) (bool, error)
	})
	if !ok {
		return false, errors.New("workflow early-stop user message reader is unavailable")
	}
	return reader.HasDirectUserMessageAfter(ctx, sessionID, completedAt)
}
