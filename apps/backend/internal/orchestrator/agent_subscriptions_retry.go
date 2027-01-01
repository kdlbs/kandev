package orchestrator

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	agentSubscriptionRetryPageSize   = 100
	agentSubscriptionRetryInterval   = 5 * time.Second
	agentSubscriptionRecheckInterval = time.Minute
)

type agentSubscriptionQueueRecoveryStore interface {
	ReopenAgentSubscriptionQueueOccurrence(context.Context, string, string, models.AgentSubscriptionPendingOccurrence) (*models.AgentSubscription, bool, error)
}

type agentSubscriptionStaleReservationRecovery struct {
	subscription *models.AgentSubscription
	deliver      bool
	reopened     bool
	discarded    bool
}

type agentSubscriptionRetryRelease struct {
	identity messagequeue.QueueSessionIdentity
	message  *messagequeue.QueuedMessage
}

func (s *Service) agentSubscriptionRetryTime() time.Time {
	if s.agentSubscriptionRetryClock != nil {
		return s.agentSubscriptionRetryClock().UTC()
	}
	return time.Now().UTC()
}

func agentSubscriptionRetryDue(pending *models.AgentSubscriptionPendingOccurrence, now time.Time) bool {
	return pending == nil || pending.NextRetryAt == nil || !now.Before(*pending.NextRetryAt)
}

func (s *Service) retryAgentSubscriptionQueuedOccurrence(
	ctx context.Context,
	store agentSubscriptionStore,
	subscription *models.AgentSubscription,
	event string,
	pending *models.AgentSubscriptionPendingOccurrence,
) error {
	if s.messageQueue == nil || pending == nil || pending.EntryID == "" {
		return nil
	}
	cleared := false
	err := s.messageQueue.WithSessionAdmission(ctx, pending.RecipientSessionID, func(admittedCtx context.Context) error {
		current, err := store.GetAgentSubscription(admittedCtx, subscription.ID)
		if err != nil {
			return err
		}
		currentPending := agentSubscriptionPending(current, event)
		if !agentSubscriptionQueuePendingMatches(currentPending, pending) {
			return nil
		}
		entry, err := s.messageQueue.FindEntryByID(admittedCtx, pending.EntryID)
		if err == nil && agentSubscriptionQueueEntryMatches(entry, current, event, currentPending) {
			return nil
		}
		if err != nil && !errors.Is(err, messagequeue.ErrEntryNotFound) {
			return err
		}
		cleared, err = s.clearAgentSubscriptionOccurrence(
			admittedCtx, current.ID, event, currentPending.OccurrenceID,
		)
		return err
	})
	if err != nil {
		return err
	}
	if cleared {
		s.onAgentSubscriptionSignal(ctx, subscription.SubscriberTaskID, subscription.SubscriberSessionID)
	}
	return nil
}

func agentSubscriptionQueueEntryMatches(
	entry *messagequeue.QueuedMessage,
	subscription *models.AgentSubscription,
	event string,
	pending *models.AgentSubscriptionPendingOccurrence,
) bool {
	if entry == nil || subscription == nil || pending == nil ||
		!entry.IsDurableLifecycle() || !isAgentSubscriptionQueueMessage(entry) ||
		entry.ID != pending.EntryID || entry.SessionID != pending.RecipientSessionID ||
		entry.TaskID != subscription.SubscriberTaskID {
		return false
	}
	subscriptionID, _ := entry.Metadata["subscription_id"].(string)
	entryEvent, _ := entry.Metadata["event"].(string)
	occurrenceID, _ := entry.Metadata["occurrence_id"].(string)
	terminal, _ := entry.Metadata["terminal"].(bool)
	return subscriptionID == subscription.ID && entryEvent == event &&
		occurrenceID == pending.OccurrenceID && terminal == pending.Terminal
}

func agentSubscriptionQueuePendingMatches(
	pending, expected *models.AgentSubscriptionPendingOccurrence,
) bool {
	return pending != nil && expected != nil &&
		pending.OccurrenceID == expected.OccurrenceID &&
		pending.State == models.AgentSubscriptionPendingStateQueued &&
		pending.EntryID == expected.EntryID &&
		pending.RecipientSessionID == expected.RecipientSessionID &&
		pending.Terminal == expected.Terminal
}

func agentSubscriptionQueueOccurrenceIdentity(entry *messagequeue.QueuedMessage) (
	string, string, models.AgentSubscriptionPendingOccurrence, bool,
) {
	subscriptionID, _ := entry.Metadata["subscription_id"].(string)
	event, _ := entry.Metadata["event"].(string)
	occurrenceID, _ := entry.Metadata["occurrence_id"].(string)
	terminal, _ := entry.Metadata["terminal"].(bool)
	if subscriptionID == "" || event == "" || occurrenceID == "" ||
		entry.ID == "" || entry.SessionID == "" || entry.TaskID == "" {
		return "", "", models.AgentSubscriptionPendingOccurrence{}, false
	}
	expected := models.AgentSubscriptionPendingOccurrence{
		OccurrenceID: occurrenceID, State: models.AgentSubscriptionPendingStateQueued,
		EntryID: entry.ID, RecipientSessionID: entry.SessionID, Terminal: terminal,
	}
	return subscriptionID, event, expected, true
}

func agentSubscriptionQueueOccurrenceCanReopen(
	subscription *models.AgentSubscription,
	entry *messagequeue.QueuedMessage,
	event string,
	expected models.AgentSubscriptionPendingOccurrence,
) bool {
	if subscription == nil || subscription.SubscriberTaskID != entry.TaskID {
		return false
	}
	pending := agentSubscriptionPending(subscription, event)
	if pending == nil {
		return true
	}
	return pending.OccurrenceID == expected.OccurrenceID &&
		pending.Terminal == expected.Terminal &&
		pending.State == models.AgentSubscriptionPendingStateQueued &&
		pending.EntryID == expected.EntryID &&
		pending.RecipientSessionID == expected.RecipientSessionID
}

func (s *Service) preserveAgentSubscriptionOccurrenceBeforeDiscard(
	ctx context.Context,
	entry *messagequeue.QueuedMessage,
	identity messagequeue.QueueSessionIdentity,
) error {
	if !isAgentSubscriptionQueueMessage(entry) || entry.IsDeliveryAttempted() {
		return nil
	}
	retained, err := s.messageQueue.FindEntryByID(ctx, entry.ID)
	if errors.Is(err, messagequeue.ErrEntryNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !agentSubscriptionReservationStillCurrent(retained, entry, identity) {
		return nil
	}
	subscriptionID, event, expected, ok := agentSubscriptionQueueOccurrenceIdentity(entry)
	if !ok {
		return nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	subscription, err := store.GetAgentSubscription(ctx, subscriptionID)
	if agentSubscriptionNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !agentSubscriptionQueueOccurrenceCanReopen(subscription, entry, event, expected) {
		return nil
	}
	recoveryStore, ok := store.(agentSubscriptionQueueRecoveryStore)
	if !ok {
		return errors.New("agent subscription queue recovery is unavailable")
	}
	reopened, changed, err := recoveryStore.ReopenAgentSubscriptionQueueOccurrence(
		ctx, subscription.ID, event, expected,
	)
	if err != nil {
		return err
	}
	if changed {
		s.publishAgentSubscriptionChanged(ctx, reopened)
	}
	return nil
}

func agentSubscriptionReservationStillCurrent(
	retained, reserved *messagequeue.QueuedMessage,
	identity messagequeue.QueueSessionIdentity,
) bool {
	if retained == nil || reserved == nil ||
		retained.ID != reserved.ID ||
		retained.SessionID != identity.SessionID || reserved.SessionID != identity.SessionID ||
		retained.TaskID != identity.TaskID || reserved.TaskID != identity.TaskID ||
		!retained.IsDurableLifecycle() || !isAgentSubscriptionQueueMessage(retained) ||
		!retained.IsReservedInFlight() || retained.IsDeliveryAttempted() {
		return false
	}
	reservationIncarnation, _ := retained.Metadata[messagequeue.MetadataLifecycleReservationIncarnation].(string)
	if reservationIncarnation != identity.SessionIncarnationID {
		return false
	}
	for _, key := range []string{"subscription_id", "event", "occurrence_id", "terminal"} {
		if retained.Metadata[key] != reserved.Metadata[key] {
			return false
		}
	}
	return true
}

func (s *Service) recoverStaleAgentSubscriptionReservation(
	ctx context.Context,
	store agentSubscriptionStore,
	event string,
	entry *messagequeue.QueuedMessage,
) {
	if s.messageQueue == nil || store == nil || entry == nil {
		return
	}
	oldIncarnation, _ := entry.Metadata[messagequeue.MetadataLifecycleReservationIncarnation].(string)
	oldIdentity := messagequeue.QueueSessionIdentity{
		TaskID: entry.TaskID, SessionID: entry.SessionID,
		SessionIncarnationID: oldIncarnation,
	}
	var recovery agentSubscriptionStaleReservationRecovery
	err := s.messageQueue.WithSessionAdmission(ctx, oldIdentity.SessionID, func(admittedCtx context.Context) error {
		var err error
		recovery, err = s.recoverStaleAgentSubscriptionReservationUnderAdmission(
			admittedCtx, store, event, entry, oldIdentity,
		)
		return err
	})
	if err != nil {
		s.logger.Warn("failed to recover stale subscription reservation",
			zap.String("queue_id", entry.ID), zap.Error(err))
		return
	}
	if !recovery.discarded {
		return
	}
	if _, err := s.messageQueue.FindEntryByID(ctx, entry.ID); !errors.Is(err, messagequeue.ErrEntryNotFound) {
		return
	}
	if recovery.reopened {
		s.publishAgentSubscriptionChanged(ctx, recovery.subscription)
	}
	if recovery.deliver && recovery.subscription != nil {
		if err := s.deliverAgentSubscriptionOccurrence(ctx, recovery.subscription, event); err != nil {
			s.logger.Debug("stale subscription occurrence remains pending",
				zap.String("subscription_id", recovery.subscription.ID), zap.String("event", event))
		}
	}
}

func (s *Service) recoverStaleAgentSubscriptionReservationUnderAdmission(
	ctx context.Context,
	store agentSubscriptionStore,
	event string,
	entry *messagequeue.QueuedMessage,
	identity messagequeue.QueueSessionIdentity,
) (agentSubscriptionStaleReservationRecovery, error) {
	var recovery agentSubscriptionStaleReservationRecovery
	retained, err := s.messageQueue.FindEntryByID(ctx, entry.ID)
	if errors.Is(err, messagequeue.ErrEntryNotFound) {
		return recovery, nil
	}
	if err != nil {
		return recovery, err
	}
	if !agentSubscriptionReservationStillCurrent(retained, entry, identity) {
		return recovery, nil
	}
	current, err := agentSubscriptionForQueueEntry(ctx, store, entry)
	if err != nil {
		return recovery, err
	}
	expected, retry, deliver := staleAgentSubscriptionReservationState(current, event, entry)
	if retry && current != nil {
		current, deliver, recovery.reopened, err = s.reopenStaleAgentSubscriptionOccurrence(
			ctx, store, current, event, expected,
		)
		if err != nil {
			return recovery, err
		}
	}
	if err := s.messageQueue.DiscardLifecycleReservation(ctx, identity, entry); err != nil {
		return recovery, err
	}
	recovery.subscription, recovery.deliver, recovery.discarded = current, deliver, true
	return recovery, nil
}

func agentSubscriptionForQueueEntry(
	ctx context.Context,
	store agentSubscriptionStore,
	entry *messagequeue.QueuedMessage,
) (*models.AgentSubscription, error) {
	subscriptionID, _ := entry.Metadata["subscription_id"].(string)
	if subscriptionID == "" {
		return nil, nil
	}
	subscription, err := store.GetAgentSubscription(ctx, subscriptionID)
	if agentSubscriptionNotFound(err) {
		return nil, nil
	}
	return subscription, err
}

func (s *Service) reopenStaleAgentSubscriptionOccurrence(
	ctx context.Context,
	store agentSubscriptionStore,
	current *models.AgentSubscription,
	event string,
	expected models.AgentSubscriptionPendingOccurrence,
) (*models.AgentSubscription, bool, bool, error) {
	recoveryStore, ok := store.(agentSubscriptionQueueRecoveryStore)
	if !ok {
		return nil, false, false, errors.New("agent subscription queue recovery is unavailable")
	}
	reopened, changed, err := recoveryStore.ReopenAgentSubscriptionQueueOccurrence(
		ctx, current.ID, event, expected,
	)
	if err != nil {
		return nil, false, false, err
	}
	if changed {
		return reopened, true, true, nil
	}
	return current, false, false, nil
}

func staleAgentSubscriptionReservationState(
	row *models.AgentSubscription,
	event string,
	entry *messagequeue.QueuedMessage,
) (models.AgentSubscriptionPendingOccurrence, bool, bool) {
	occurrenceID, _ := entry.Metadata["occurrence_id"].(string)
	terminal, _ := entry.Metadata["terminal"].(bool)
	expected := models.AgentSubscriptionPendingOccurrence{
		OccurrenceID: occurrenceID, State: models.AgentSubscriptionPendingStateQueued,
		EntryID: entry.ID, RecipientSessionID: entry.SessionID, Terminal: terminal,
	}
	if row == nil {
		return expected, false, false
	}
	pending := agentSubscriptionPending(row, event)
	if pending == nil {
		// The dispatch guard may have admitted this occurrence before its
		// reservation became stale. The same occurrence can be replayed.
		return expected, true, false
	}
	if pending.OccurrenceID != expected.OccurrenceID || pending.Terminal != expected.Terminal {
		return expected, false, false
	}
	switch pending.State {
	case models.AgentSubscriptionPendingStatePending:
		return expected, false, true
	case models.AgentSubscriptionPendingStateQueued:
		if pending.EntryID == expected.EntryID && pending.RecipientSessionID == expected.RecipientSessionID {
			return *pending, true, false
		}
	}
	return expected, false, false
}

func (s *Service) saveAgentSubscriptionRetry(ctx context.Context, row *models.AgentSubscription, event string, pending models.AgentSubscriptionPendingOccurrence, code string) {
	if ctx.Err() != nil {
		return
	}
	if code == "" {
		if pending.RetryAttempt == 0 {
			return
		}
		pending.RetryAttempt, pending.NextRetryAt, pending.FirstRetryAt, pending.LastRetryCode = 0, nil, nil, ""
	} else {
		now := s.agentSubscriptionRetryTime()
		if !agentSubscriptionRetryDue(&pending, now) {
			return
		}
		pending.RetryAttempt = min(pending.RetryAttempt, 9_999) + 1
		if pending.FirstRetryAt == nil {
			pending.FirstRetryAt = &now
		}
		delay := min(agentSubscriptionRetryInterval<<min(pending.RetryAttempt-1, 4), time.Minute)
		next := now.Add(delay)
		pending.NextRetryAt, pending.LastRetryCode = &next, code
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return
	}
	updated, changed, err := store.SetAgentSubscriptionRetry(ctx, row.ID, event, row.Revision, pending)
	if err != nil && !agentSubscriptionNotFound(err) {
		s.logger.Warn("failed to save subscription retry", zap.String("subscription_id", row.ID), zap.String("code", code))
	}
	if err == nil && changed {
		s.publishAgentSubscriptionChanged(ctx, updated)
	}
}

func (s *Service) retryAgentSubscriptionReservation(ctx context.Context, identity messagequeue.QueueSessionIdentity, message *messagequeue.QueuedMessage, row *models.AgentSubscription) {
	if row != nil {
		event, _ := message.Metadata["event"].(string)
		occurrence, _ := message.Metadata["occurrence_id"].(string)
		terminal, _ := message.Metadata["terminal"].(bool)
		current := agentSubscriptionPending(row, event)
		pending := models.AgentSubscriptionPendingOccurrence{
			OccurrenceID: occurrence, State: models.AgentSubscriptionPendingStateQueued,
			EntryID: message.ID, RecipientSessionID: identity.SessionID, Terminal: terminal,
		}
		if current != nil && current.EntryID == message.ID && current.OccurrenceID == occurrence &&
			current.RecipientSessionID == identity.SessionID && current.Terminal == terminal {
			pending = *current
		}
		s.saveAgentSubscriptionRetry(ctx, row, event, pending, "dispatch")
	}
	s.releaseAgentSubscriptionForRecovery(ctx, identity, message)
}

func (s *Service) releaseAgentSubscriptionForRecovery(ctx context.Context, identity messagequeue.QueueSessionIdentity, message *messagequeue.QueuedMessage) {
	if err := s.messageQueue.ReleaseQueuedDeliveryForSession(ctx, identity, message); err != nil {
		// Retain the exact pre-dispatch reservation in memory if the database is
		// unavailable. Startup's queue recovery owns persisted reservations on restart.
		s.agentSubscriptionReleases.Store(message.ID, &agentSubscriptionRetryRelease{identity: identity, message: message})
		return
	}
	s.publishQueueStatusEventForIdentity(ctx, identity)
}

func (s *Service) startAgentSubscriptionRetries(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running || s.recoveryLifecycleCtx != ctx || ctx.Err() != nil || s.agentSubscriptionRetryDone != nil {
		return
	}
	done := make(chan struct{})
	s.agentSubscriptionRetryDone = done
	go func() { defer close(done); s.runAgentSubscriptionRetries(ctx) }()
}

func (s *Service) runAgentSubscriptionRetries(ctx context.Context) {
	ticker := time.NewTicker(agentSubscriptionRetryInterval)
	defer ticker.Stop()
	var lastRecheck time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			reevaluate := now.Sub(lastRecheck) >= agentSubscriptionRecheckInterval
			if err := s.recoverAgentSubscriptionWakes(ctx, reevaluate); err != nil {
				if ctx.Err() == nil {
					s.logger.Warn("subscription wake recovery will retry")
				}
			} else if reevaluate {
				lastRecheck = now
			}
		}
	}
}

func (s *Service) recoverAgentSubscriptionWakes(ctx context.Context, reevaluate bool) error {
	if s.messageQueue == nil {
		return nil
	}
	s.retryAgentSubscriptionReleases(ctx)
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	return errors.Join(s.recoverAgentSubscriptionRows(ctx, store, reevaluate), s.recoverAgentSubscriptionQueue(ctx, store))
}

func (s *Service) retryAgentSubscriptionReleases(ctx context.Context) {
	s.agentSubscriptionReleases.Range(func(key, value any) bool {
		if ctx.Err() != nil {
			return false
		}
		release := value.(*agentSubscriptionRetryRelease)
		err := s.messageQueue.ReleaseQueuedDeliveryForSession(ctx, release.identity, release.message)
		if err == nil || errors.Is(err, messagequeue.ErrSessionIdentityMismatch) {
			s.agentSubscriptionReleases.CompareAndDelete(key, value)
		}
		return true
	})
}

func (s *Service) recoverAgentSubscriptionRows(ctx context.Context, store agentSubscriptionStore, reevaluate bool) error {
	after := ""
	for ctx.Err() == nil {
		rows, err := store.ListAgentSubscriptionRecoveryPage(ctx, after, agentSubscriptionRetryPageSize, reevaluate)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			retry := s.retryAgentSubscriptionPending
			if reevaluate {
				retry = s.reconcileAgentSubscription
			}
			if err := retry(ctx, row); err != nil && !agentSubscriptionNotFound(err) {
				s.logger.Debug("subscription recovery row remains pending", zap.String("subscription_id", row.ID))
			}
			after = row.ID
		}
		if len(rows) < agentSubscriptionRetryPageSize {
			return nil
		}
	}
	return ctx.Err()
}

func (s *Service) recoverAgentSubscriptionQueue(ctx context.Context, store agentSubscriptionStore) error {
	after := ""
	for ctx.Err() == nil {
		entries, err := s.messageQueue.ListLifecycleEntriesByOrigin(ctx, agentSubscriptionOrigin, after, agentSubscriptionRetryPageSize)
		if err != nil {
			return err
		}
		for i := range entries {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.recoverQueuedAgentSubscriptionWake(ctx, store, &entries[i])
			after = entries[i].ID
		}
		if len(entries) < agentSubscriptionRetryPageSize {
			return nil
		}
	}
	return ctx.Err()
}

func (s *Service) recoverQueuedAgentSubscriptionWake(ctx context.Context, store agentSubscriptionStore, entry *messagequeue.QueuedMessage) {
	if !agentSubscriptionWakeNeedsQueueRecovery(entry) {
		return
	}
	id, _ := entry.Metadata["subscription_id"].(string)
	event, _ := entry.Metadata["event"].(string)
	row, err := store.GetAgentSubscription(ctx, id)
	if err != nil && !agentSubscriptionNotFound(err) {
		return
	}
	var pending *models.AgentSubscriptionPendingOccurrence
	if row != nil {
		pending = agentSubscriptionPending(row, event)
	}
	if pending != nil && pending.EntryID == entry.ID && !agentSubscriptionRetryDue(pending, s.agentSubscriptionRetryTime()) {
		return
	}
	identity, err := s.messageQueue.ResolveSessionIdentity(ctx, entry.TaskID, entry.SessionID)
	if err != nil {
		return
	}
	if entry.IsReservedInFlight() {
		reservedIncarnation, _ := entry.Metadata[messagequeue.MetadataLifecycleReservationIncarnation].(string)
		if reservedIncarnation != "" && reservedIncarnation != identity.SessionIncarnationID {
			s.recoverStaleAgentSubscriptionReservation(ctx, store, event, entry)
			return
		}
	}
	// Normal drain reserves the head and applies workspace, occurrence, turn,
	// and transport ownership checks. It never directly replays an accepted send.
	if _, err := s.drainQueuedMessageForPromptableSessionForIdentity(ctx, identity); err != nil && pending != nil && pending.EntryID == entry.ID {
		s.saveAgentSubscriptionRetry(ctx, row, event, *pending, "dispatch")
	}
}

func agentSubscriptionWakeNeedsQueueRecovery(entry *messagequeue.QueuedMessage) bool {
	return isAgentSubscriptionQueueMessage(entry) && entry.IsDurableLifecycle() &&
		entry.Metadata[messagequeue.MetadataDeliveryAttempted] != true
}
