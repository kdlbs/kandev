package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	agentSubscriptionDispatchWorkspace  = "workspace"
	agentSubscriptionDispatchSuperseded = "superseded"
)

func (s *Service) deliverAgentSubscriptionOccurrence(
	ctx context.Context,
	subscription *models.AgentSubscription,
	event string,
) error {
	pending := agentSubscriptionPending(subscription, event)
	if pending == nil || pending.State != models.AgentSubscriptionPendingStatePending ||
		!agentSubscriptionRetryDue(pending, s.agentSubscriptionRetryTime()) {
		return nil
	}
	key := [2]string{subscription.ID, event}
	if _, active := s.agentSubscriptionEnqueues.LoadOrStore(key, struct{}{}); active {
		return nil
	}
	defer s.agentSubscriptionEnqueues.Delete(key)
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	current, err := store.GetAgentSubscription(ctx, subscription.ID)
	if err != nil {
		return err
	}
	pending = agentSubscriptionPending(current, event)
	if pending == nil || pending.State != models.AgentSubscriptionPendingStatePending ||
		!agentSubscriptionRetryDue(pending, s.agentSubscriptionRetryTime()) {
		return nil
	}
	err = s.deliverPendingAgentSubscriptionOccurrence(ctx, store, current, event, pending)
	if err != nil {
		s.saveAgentSubscriptionRetry(ctx, current, event, *pending, "enqueue")
	}
	return err
}

func (s *Service) deliverPendingAgentSubscriptionOccurrence(
	ctx context.Context,
	store agentSubscriptionStore,
	subscription *models.AgentSubscription,
	event string,
	pending *models.AgentSubscriptionPendingOccurrence,
) error {
	ended, err := s.endDeliveryForMissingSubscriberTask(ctx, subscription, event, pending.OccurrenceID)
	if err != nil || ended {
		return err
	}
	recipient, err := s.agentSubscriptionRecipient(ctx, subscription)
	if errors.Is(err, errTaskPRNoPromptableSession) {
		s.saveAgentSubscriptionRetry(ctx, subscription, event, *pending, "")
		return nil
	}
	if err != nil {
		return err
	}
	return s.queueAgentSubscriptionWake(ctx, store, subscription, event, pending, recipient)
}

func (s *Service) endDeliveryForMissingSubscriberTask(
	ctx context.Context,
	subscription *models.AgentSubscription,
	event, occurrenceID string,
) (bool, error) {
	task, err := s.repo.GetTask(ctx, subscription.SubscriberTaskID)
	if err != nil && !agentSubscriptionNotFound(err) {
		return false, err
	}
	if task == nil || taskArchived(task) || agentSubscriptionNotFound(err) || task.WorkspaceID != subscription.WorkspaceID {
		if subscription.Status == models.AgentSubscriptionStatusEnded {
			_, err := s.clearAgentSubscriptionOccurrence(ctx, subscription.ID, event, occurrenceID)
			return true, err
		}
		_, _, endErr := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndSubscriberTaskArchived, "", "",
		)
		return true, endErr
	}
	return false, nil
}

func (s *Service) queueAgentSubscriptionWake(
	ctx context.Context,
	store agentSubscriptionStore,
	subscription *models.AgentSubscription,
	event string,
	pending *models.AgentSubscriptionPendingOccurrence,
	recipient *models.TaskSession,
) error {
	prompt := s.agentSubscriptionWakeText(ctx, subscription, event, pending)
	queued, identity, err := s.queueLifecyclePrompt(
		ctx, recipient, subscription.SubscriberTaskID, prompt,
		agentSubscriptionQueueMetadata(subscription, event, pending.OccurrenceID, pending.Terminal),
		agentSubscriptionCoalesceKey(subscription.ID, event), errTaskPRAgentInactive,
	)
	if err != nil {
		return s.handleAgentSubscriptionQueueError(ctx, subscription, err)
	}
	marked, changed, err := s.markAgentSubscriptionOccurrenceQueued(
		ctx, subscription.ID, event, pending.OccurrenceID, recipient.ID, queued.ID, time.Now().UTC(),
	)
	if err != nil {
		_, _ = s.messageQueue.RemoveEntryForSession(ctx, identity, queued.ID)
		return err
	}
	if !changed {
		current, err := store.GetAgentSubscription(ctx, subscription.ID)
		if err != nil {
			return err
		}
		currentPending := agentSubscriptionPending(current, event)
		if currentPending != nil &&
			currentPending.State == models.AgentSubscriptionPendingStateQueued &&
			currentPending.OccurrenceID == pending.OccurrenceID &&
			currentPending.EntryID == queued.ID {
			return nil
		}
		_, _ = s.messageQueue.RemoveEntryForSession(ctx, identity, queued.ID)
		return nil
	}
	agentSubscriptionWakesTotal.Add(event, 1)
	s.logger.Info("queued agent subscription wake",
		zap.String("subscription_id", marked.ID),
		zap.String("occurrence_id", pending.OccurrenceID),
		zap.String("event", event),
		zap.String("recipient_session_id", recipient.ID),
		zap.String("entry_id", queued.ID))
	s.drainLifecyclePrompt(ctx, identity)
	return nil
}

func (s *Service) agentSubscriptionRecipient(
	ctx context.Context,
	subscription *models.AgentSubscription,
) (*models.TaskSession, error) {
	session, err := s.repo.GetTaskSession(ctx, subscription.SubscriberSessionID)
	if err == nil && session != nil && session.TaskID == subscription.SubscriberTaskID &&
		ciAutomationSessionCanReceivePrompt(session) {
		return session, nil
	}
	if err != nil && !agentSubscriptionNotFound(err) {
		return nil, err
	}
	return s.resolveTaskPRAgentSession(ctx, subscription.SubscriberTaskID)
}

func (s *Service) handleAgentSubscriptionQueueError(
	ctx context.Context,
	subscription *models.AgentSubscription,
	queueErr error,
) error {
	task, err := s.repo.GetTask(ctx, subscription.SubscriberTaskID)
	if (err == nil && (task == nil || taskArchived(task))) || agentSubscriptionNotFound(err) {
		_, _, endErr := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndSubscriberTaskArchived, "", "",
		)
		return endErr
	}
	return queueErr
}

func (s *Service) agentSubscriptionWakeText(
	ctx context.Context,
	subscription *models.AgentSubscription,
	event string,
	pending *models.AgentSubscriptionPendingOccurrence,
) string {
	label := subscription.TargetLabel
	if label == "" {
		label = s.agentSubscriptionTargetLabel(ctx, subscription)
	}
	detail := agentSubscriptionEventDetail(
		event, subscription.EndReason, subscription.Occurrences[event].LastKey, pending.Detail,
	)
	header := fmt.Sprintf("[kandev subscription=%s event=%s occurrence=%s]",
		subscription.ID, event, pending.OccurrenceID)
	stop := "Stop: unsubscribe_kandev subscription_id=" + subscription.ID
	if pending.Terminal {
		stop = "Subscription ended."
	}
	line := sanitizeAgentSubscriptionText(label) + ": " + detail
	const maxWakeLength = 600
	const guidance = "Read current target state; notifications may coalesce."
	available := maxWakeLength - len(header) - len(stop) - len(guidance) - 3
	if available < 0 {
		available = 0
	}
	line = truncateAgentSubscriptionText(line, available)
	return header + "\n" + line + "\n" + guidance + "\n" + stop
}

func (s *Service) agentSubscriptionTargetLabel(ctx context.Context, subscription *models.AgentSubscription) string {
	switch subscription.TargetKind {
	case models.AgentSubscriptionTargetSession:
		session, err := s.repo.GetTaskSession(ctx, subscription.TargetSessionID)
		if err == nil && session != nil {
			name := session.Name
			if name == "" {
				name = session.ID
			}
			return `Session "` + sanitizeAgentSubscriptionText(name) + `"`
		}
	case models.AgentSubscriptionTargetTask:
		task, err := s.repo.GetTask(ctx, subscription.TargetTaskID)
		if err == nil && task != nil {
			title := task.Title
			if title == "" {
				title = task.ID
			}
			return `Task "` + sanitizeAgentSubscriptionText(title) + `"`
		}
	case models.AgentSubscriptionTargetChangeRequest:
		if subscription.TargetURL != "" {
			return "Change request " + sanitizeAgentSubscriptionText(subscription.TargetURL)
		}
	}
	if subscription.TargetLabel != "" {
		return sanitizeAgentSubscriptionText(subscription.TargetLabel)
	}
	return string(subscription.TargetKind) + " " + subscription.TargetKey
}

func agentSubscriptionEventDetail(
	event string,
	reason models.AgentSubscriptionEndReason,
	occurrenceKey string,
	detail string,
) string {
	switch event {
	case agentSubscriptionEventSettled:
		detail = sanitizeAgentSubscriptionText(detail)
		if detail != "" {
			return detail
		}
		return "settled."
	case agentSubscriptionEventNeedsInput:
		detail = sanitizeAgentSubscriptionText(detail)
		if detail == "" {
			detail = "question"
		}
		return "needs input: " + detail + "."
	case agentSubscriptionEventFailed:
		detail = sanitizeAgentSubscriptionText(detail)
		if detail == "" {
			detail = agentSubscriptionDefaultFailure
		}
		return "failed: " + detail + "."
	case agentSubscriptionEventEnded:
		switch strings.ToLower(occurrenceKey) {
		case agentEventCompleted, stopReasonCancelled, agentSubscriptionTerminalArchived, "deleted":
			return "ended: " + strings.ToLower(occurrenceKey) + "."
		}
		if reason == "" {
			return "ended."
		}
		return "ended: " + strings.ReplaceAll(string(reason), "_", " ") + "."
	case string(models.AgentSubscriptionEndMerged):
		return "merged."
	case string(models.AgentSubscriptionEndClosed):
		return "closed without merging."
	default:
		return sanitizeAgentSubscriptionText(event) + "."
	}
}

func sanitizeAgentSubscriptionText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			if r == '\n' || r == '\r' || r == '\t' {
				return ' '
			}
			return -1
		}
		return r
	}, strings.TrimSpace(value))
}

func truncateAgentSubscriptionText(value string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}

func isAgentSubscriptionQueueMessage(message *messagequeue.QueuedMessage) bool {
	if message == nil || message.Metadata == nil {
		return false
	}
	origin, _ := message.Metadata["origin"].(string)
	return origin == agentSubscriptionOrigin
}

func (s *Service) guardAgentSubscriptionDispatch(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	message *messagequeue.QueuedMessage,
) bool {
	if !isAgentSubscriptionQueueMessage(message) {
		return true
	}
	subscriptionID, _ := message.Metadata["subscription_id"].(string)
	event, _ := message.Metadata["event"].(string)
	occurrenceID, _ := message.Metadata["occurrence_id"].(string)
	terminal, _ := message.Metadata["terminal"].(bool)
	subscription, reason, err := s.agentSubscriptionDispatchTarget(ctx, identity, subscriptionID)
	if err != nil {
		s.retryAgentSubscriptionReservation(ctx, identity, message, subscription)
		return false
	}
	if reason != "" {
		return s.discardAgentSubscriptionReservation(ctx, identity, message, reason)
	}
	pendingMatches, reason := agentSubscriptionDispatchPendingMatches(
		subscription, event, occurrenceID, terminal,
	)
	if reason != "" {
		return s.discardAgentSubscriptionReservation(ctx, identity, message, reason)
	}
	if !pendingMatches {
		return true
	}
	pending := agentSubscriptionPending(subscription, event)
	if !agentSubscriptionRetryDue(pending, s.agentSubscriptionRetryTime()) {
		s.releaseAgentSubscriptionForRecovery(ctx, identity, message)
		return false
	}
	if pending.State == models.AgentSubscriptionPendingStateQueued &&
		(pending.EntryID != message.ID || pending.RecipientSessionID != identity.SessionID) {
		return s.discardAgentSubscriptionReservation(ctx, identity, message, agentSubscriptionDispatchSuperseded)
	}
	clearOccurrence := s.clearAgentSubscriptionOccurrence
	if terminal {
		clearOccurrence = s.clearAgentSubscriptionOccurrenceWithoutNotification
	}
	cleared, err := clearOccurrence(ctx, subscription.ID, event, occurrenceID)
	if err != nil {
		s.logger.Warn("failed to clear dispatched subscription occurrence",
			zap.String("subscription_id", subscription.ID),
			zap.String("occurrence_id", occurrenceID), zap.Error(err))
		s.retryAgentSubscriptionReservation(ctx, identity, message, subscription)
		return false
	}
	if !cleared {
		return s.discardAgentSubscriptionReservation(ctx, identity, message, agentSubscriptionDispatchSuperseded)
	}
	return true
}

func (s *Service) agentSubscriptionDispatchTarget(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	subscriptionID string,
) (*models.AgentSubscription, string, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, "", err
	}
	subscription, err := store.GetAgentSubscription(ctx, subscriptionID)
	if err != nil {
		if agentSubscriptionNotFound(err) {
			return nil, agentSubscriptionEventEnded, nil
		}
		return nil, "", err
	}
	if subscription == nil {
		return nil, agentSubscriptionEventEnded, nil
	}
	if identity.TaskID != subscription.SubscriberTaskID {
		return nil, agentSubscriptionDispatchWorkspace, nil
	}
	task, err := s.repo.GetTask(ctx, identity.TaskID)
	if err != nil {
		if agentSubscriptionNotFound(err) {
			return nil, agentSubscriptionDispatchWorkspace, nil
		}
		return subscription, "", err
	}
	if task == nil || taskArchived(task) || task.WorkspaceID != subscription.WorkspaceID {
		return nil, agentSubscriptionDispatchWorkspace, nil
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil {
		if agentSubscriptionNotFound(err) {
			return nil, agentSubscriptionDispatchWorkspace, nil
		}
		return subscription, "", err
	}
	if session == nil || session.TaskID != identity.TaskID {
		return nil, agentSubscriptionDispatchWorkspace, nil
	}
	return subscription, "", nil
}

func agentSubscriptionDispatchPendingMatches(
	subscription *models.AgentSubscription,
	event, occurrenceID string,
	terminal bool,
) (bool, string) {
	occurrence, ok := subscription.Occurrences[event]
	if !ok || occurrenceID == "" ||
		subscription.ID+":"+event+":"+occurrence.LastKey != occurrenceID {
		return false, agentSubscriptionDispatchSuperseded
	}
	pending := occurrence.Pending
	pendingMatches := pending != nil && pending.OccurrenceID == occurrenceID &&
		pending.Terminal == terminal
	alreadyAdmitted := pending == nil
	if !terminal && subscription.Status != models.AgentSubscriptionStatusActive {
		return false, agentSubscriptionEventEnded
	}
	if terminal && (subscription.Status != models.AgentSubscriptionStatusEnded ||
		!agentSubscriptionTerminalReason(subscription.EndReason)) {
		return false, agentSubscriptionEventEnded
	}
	if !pendingMatches && !alreadyAdmitted {
		return false, agentSubscriptionDispatchSuperseded
	}
	return pendingMatches, ""
}

func (s *Service) discardAgentSubscriptionReservation(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	message *messagequeue.QueuedMessage,
	reason string,
) bool {
	agentSubscriptionWakesDiscarded.Add(reason, 1)
	if s.messageQueue == nil || identity.SessionID == "" {
		return false
	}
	subscriptionID, _ := message.Metadata["subscription_id"].(string)
	event, _ := message.Metadata["event"].(string)
	occurrenceID, _ := message.Metadata["occurrence_id"].(string)
	terminal, _ := message.Metadata["terminal"].(bool)
	if err := s.messageQueue.DiscardLifecycleReservation(ctx, identity, message); err != nil {
		s.logger.Warn("failed to discard fenced agent subscription wake",
			zap.String("queue_id", message.ID), zap.String("reason", reason), zap.Error(err))
		return false
	}
	if terminal && reason != agentSubscriptionDispatchSuperseded {
		cleared, err := s.clearAgentSubscriptionOccurrence(ctx, subscriptionID, event, occurrenceID)
		if err != nil {
			s.logger.Warn("failed to clear discarded terminal subscription notice",
				zap.String("subscription_id", subscriptionID),
				zap.String("occurrence_id", occurrenceID), zap.Error(err))
		} else if cleared {
			s.onAgentSubscriptionSignal(ctx, message.TaskID, identity.SessionID)
		}
	}
	s.publishQueueStatusEventForIdentity(ctx, identity)
	return false
}
