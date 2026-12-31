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

type agentSubscriptionDeliveryGate struct {
	sem  chan struct{}
	refs int
}

// acquireAgentSubscriptionDelivery serializes deliveries for one subscription
// occurrence stream. Concurrent signals must wait and re-read the current
// pending occurrence rather than returning while another caller still holds
// the earlier occurrence snapshot.
func (s *Service) acquireAgentSubscriptionDelivery(ctx context.Context, key [2]string) (func(), error) {
	s.agentSubscriptionDeliveriesMu.Lock()
	if s.agentSubscriptionDeliveries == nil {
		s.agentSubscriptionDeliveries = make(map[[2]string]*agentSubscriptionDeliveryGate)
	}
	gate := s.agentSubscriptionDeliveries[key]
	if gate == nil {
		gate = &agentSubscriptionDeliveryGate{sem: make(chan struct{}, 1)}
		s.agentSubscriptionDeliveries[key] = gate
	}
	gate.refs++
	s.agentSubscriptionDeliveriesMu.Unlock()
	select {
	case gate.sem <- struct{}{}:
		return func() {
			<-gate.sem
			s.agentSubscriptionDeliveriesMu.Lock()
			s.releaseAgentSubscriptionDelivery(key, gate)
			s.agentSubscriptionDeliveriesMu.Unlock()
		}, nil
	case <-ctx.Done():
		s.agentSubscriptionDeliveriesMu.Lock()
		s.releaseAgentSubscriptionDelivery(key, gate)
		s.agentSubscriptionDeliveriesMu.Unlock()
		return nil, ctx.Err()
	}
}

func (s *Service) releaseAgentSubscriptionDelivery(key [2]string, gate *agentSubscriptionDeliveryGate) {
	gate.refs--
	if gate.refs == 0 {
		delete(s.agentSubscriptionDeliveries, key)
	}
}

type agentSubscriptionDeliveryHeldKey struct{}

func withAgentSubscriptionDeliveryHeld(ctx context.Context, key [2]string) context.Context {
	held, _ := ctx.Value(agentSubscriptionDeliveryHeldKey{}).(map[[2]string]struct{})
	next := make(map[[2]string]struct{}, len(held)+1)
	for k := range held {
		next[k] = struct{}{}
	}
	next[key] = struct{}{}
	return context.WithValue(ctx, agentSubscriptionDeliveryHeldKey{}, next)
}

func agentSubscriptionDeliveryHeld(ctx context.Context, key [2]string) bool {
	held, _ := ctx.Value(agentSubscriptionDeliveryHeldKey{}).(map[[2]string]struct{})
	_, ok := held[key]
	return ok
}

func sameAgentSubscriptionPending(
	left, right *models.AgentSubscriptionPendingOccurrence,
) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.OccurrenceID == right.OccurrenceID &&
		left.State == right.State &&
		left.RecipientSessionID == right.RecipientSessionID &&
		left.EntryID == right.EntryID &&
		left.Detail == right.Detail &&
		left.Terminal == right.Terminal &&
		left.RetryAttempt == right.RetryAttempt &&
		sameAgentSubscriptionRetryTime(left.NextRetryAt, right.NextRetryAt) &&
		sameAgentSubscriptionRetryTime(left.FirstRetryAt, right.FirstRetryAt) &&
		left.LastRetryCode == right.LastRetryCode
}

func sameAgentSubscriptionRetryTime(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.Equal(*right)
}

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
	if agentSubscriptionDeliveryHeld(ctx, key) {
		// A nested synchronous event handler must not wait on the gate its
		// own call chain holds. The outer holder re-reads and loops instead.
		return nil
	}
	release, err := s.acquireAgentSubscriptionDelivery(ctx, key)
	if err != nil {
		return err
	}
	defer release()
	heldCtx := withAgentSubscriptionDeliveryHeld(ctx, key)
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	var lastAttempted *models.AgentSubscriptionPendingOccurrence
	for {
		current, err := store.GetAgentSubscription(heldCtx, subscription.ID)
		if err != nil {
			return err
		}
		pending = agentSubscriptionPending(current, event)
		if pending == nil || pending.State != models.AgentSubscriptionPendingStatePending ||
			!agentSubscriptionRetryDue(pending, s.agentSubscriptionRetryTime()) {
			return nil
		}
		if sameAgentSubscriptionPending(lastAttempted, pending) {
			return nil
		}
		snapshot := *pending
		lastAttempted = &snapshot
		if err := s.deliverPendingAgentSubscriptionOccurrence(
			heldCtx, store, current, event, pending,
		); err != nil {
			s.saveAgentSubscriptionRetry(heldCtx, current, event, *pending, "enqueue")
			return err
		}
	}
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
	return s.agentSubscriptionFallbackRecipient(ctx, subscription)
}

// agentSubscriptionFallbackRecipient picks another session of the subscriber
// task. A watched session never receives its own wake, because the resulting
// turn would settle and produce the next wake.
func (s *Service) agentSubscriptionFallbackRecipient(
	ctx context.Context,
	subscription *models.AgentSubscription,
) (*models.TaskSession, error) {
	sessions, err := s.repo.ListTaskSessions(ctx, subscription.SubscriberTaskID)
	if err != nil {
		return nil, err
	}
	var fallback *models.TaskSession
	for _, session := range sessions {
		if !ciAutomationSessionCanReceivePrompt(session) || agentSubscriptionWatches(subscription, session) {
			continue
		}
		if session.IsPrimary {
			return session, nil
		}
		if fallback == nil {
			fallback = session
		}
	}
	if fallback == nil {
		return nil, fmt.Errorf("%w: %s", errTaskPRNoPromptableSession, subscription.SubscriberTaskID)
	}
	return fallback, nil
}

func agentSubscriptionWatches(subscription *models.AgentSubscription, session *models.TaskSession) bool {
	switch subscription.TargetKind {
	case models.AgentSubscriptionTargetSession:
		return session.ID == subscription.TargetSessionID
	case models.AgentSubscriptionTargetTask:
		return session.TaskID == subscription.TargetTaskID
	default:
		return false
	}
}

// selectAgentSubscriptionWakeSession keeps a queued wake on its recipient
// while that session can receive prompts, whichever session is primary.
func (s *Service) selectAgentSubscriptionWakeSession(
	ctx context.Context,
	sessionID string,
	message *messagequeue.QueuedMessage,
) (*models.TaskSession, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil && !agentSubscriptionNotFound(err) {
		return nil, err
	}
	if err == nil && ciAutomationSessionCanReceivePrompt(session) {
		return session, nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, err
	}
	subscriptionID, _ := message.Metadata["subscription_id"].(string)
	subscription, err := store.GetAgentSubscription(ctx, subscriptionID)
	if agentSubscriptionNotFound(err) {
		return nil, fmt.Errorf("%w: subscription is unavailable", errTaskPRNoPromptableSession)
	}
	if err != nil {
		return nil, err
	}
	return s.agentSubscriptionRecipient(ctx, subscription)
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
	return s.renderAgentSubscriptionWakeText(ctx, subscription, event, pending)
}

func sanitizeAgentSubscriptionText(value string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			if r == '\n' || r == '\r' || r == '\t' {
				return ' '
			}
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	return strings.TrimSpace(clean)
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
	if !ok || !occurrence.IsCurrentOccurrenceID(occurrenceID) {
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
