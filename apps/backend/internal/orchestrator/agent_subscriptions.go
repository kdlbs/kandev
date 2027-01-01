package orchestrator

import (
	"context"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const (
	agentSubscriptionOrigin              = "agent_subscription"
	agentSubscriptionMaxActive           = 20
	agentSubscriptionEventSettled        = "settled"
	agentSubscriptionEventNeedsInput     = "needs_input"
	agentSubscriptionEventFailed         = "failed"
	agentSubscriptionEventEnded          = "ended"
	agentSubscriptionEventChecksFinished = "checks_finished"
	agentSubscriptionEventChecksStalled  = "checks_stalled"
	agentSubscriptionEventNewFeedback    = "new_feedback"
	agentSubscriptionEventMerged         = "merged"
	agentSubscriptionEventClosed         = "closed"
)

type agentSubscriptionStore interface {
	AdmitAgentSubscription(context.Context, *models.AgentSubscription, int) (*models.AgentSubscription, bool, error)
	EndAgentSubscription(context.Context, string, models.AgentSubscriptionEndReason, string, string) (*models.AgentSubscription, bool, error)
	RecordOccurrence(context.Context, string, string, string) (*models.AgentSubscription, bool, error)
	RecordOccurrenceWithDetail(context.Context, string, string, string, string) (*models.AgentSubscription, bool, error)
	ApplyAgentSubscriptionEvaluation(context.Context, string, time.Time, []models.AgentSubscriptionEvaluationEvent) (*models.AgentSubscription, []string, bool, error)
	MarkOccurrenceQueued(context.Context, string, string, string, string, string, time.Time) (*models.AgentSubscription, bool, error)
	GetAgentSubscription(context.Context, string) (*models.AgentSubscription, error)
	ListActiveByTargetKey(context.Context, string, string) ([]*models.AgentSubscription, error)
	ListBySubscriberSession(context.Context, string) ([]*models.AgentSubscription, error)
	ListBySubscriberTask(context.Context, string) ([]*models.AgentSubscription, error)
	ListForTaskPanel(context.Context, string) ([]*models.AgentSubscription, error)
	ListAgentSubscriptionsForReconciliation(context.Context) ([]*models.AgentSubscription, error)
	ListAgentSubscriptionRecoveryPage(context.Context, string, int, bool) ([]*models.AgentSubscription, error)
	SetAgentSubscriptionRetry(context.Context, string, string, int64, models.AgentSubscriptionPendingOccurrence) (*models.AgentSubscription, bool, error)
	HasAgentSubscriptionSettlementBlocker(context.Context, string) (bool, error)
	ClearAgentSubscriptionOccurrence(context.Context, string, string, string) (bool, error)
	ClearAgentSubscriptionQueuedOccurrence(context.Context, string, string, models.AgentSubscriptionPendingOccurrence) (bool, error)
	DeleteBySubscriberTask(context.Context, string) error
}

func (s *Service) agentSubscriptionRepository() (agentSubscriptionStore, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("agent subscription repository is unavailable")
	}
	store, ok := s.repo.(agentSubscriptionStore)
	if !ok {
		return nil, fmt.Errorf("agent subscription repository is unavailable")
	}
	return store, nil
}

func (s *Service) AdmitAgentSubscription(
	ctx context.Context,
	candidate *models.AgentSubscription,
) (*models.AgentSubscription, bool, error) {
	subscription, created, _, _, err := s.admitAgentSubscription(ctx, candidate, false)
	return subscription, created, err
}

func (s *Service) AdmitAgentSubscriptionWithState(
	ctx context.Context,
	candidate *models.AgentSubscription,
) (*models.AgentSubscription, bool, string, string, error) {
	return s.admitAgentSubscription(ctx, candidate, true)
}

func (s *Service) admitAgentSubscription(
	ctx context.Context,
	candidate *models.AgentSubscription,
	includeState bool,
) (*models.AgentSubscription, bool, string, string, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, false, "", "", err
	}
	if err := s.seedAgentSubscriptionAdmissionBaselines(ctx, candidate); err != nil {
		return nil, false, "", "", err
	}
	state, detail := "", ""
	if includeState {
		if candidate.TargetKind == models.AgentSubscriptionTargetTask &&
			candidate.SubscriberTaskID == candidate.TargetTaskID {
			state, detail, err = s.agentSubscriptionTaskCurrentStateExcludingSession(
				ctx, candidate.TargetTaskID, candidate.SubscriberSessionID,
			)
		} else {
			state, detail, err = s.AgentSubscriptionCurrentState(
				ctx, candidate.TargetKind, candidate.TargetTaskID, candidate.TargetSessionID, candidate.TargetKey,
			)
		}
		if err != nil {
			return nil, false, "", "", err
		}
	}
	subscription, created, err := store.AdmitAgentSubscription(ctx, candidate, agentSubscriptionMaxActive)
	if err != nil {
		return nil, false, "", "", err
	}
	if created && subscription != nil {
		agentSubscriptionsActive.Add(string(subscription.TargetKind), 1)
	}
	s.publishAgentSubscriptionChanged(ctx, subscription)
	if subscription != nil {
		s.onAgentSubscriptionSignal(ctx, subscription.SubscriberTaskID, subscription.SubscriberSessionID)
		if err := s.reconcileAgentSubscription(ctx, subscription); err != nil {
			s.logger.Warn("failed to evaluate agent subscription after admission",
				zap.String("subscription_id", subscription.ID), zap.Error(err))
		}
	}
	return subscription, created, state, detail, nil
}

func (s *Service) GetAgentSubscription(
	ctx context.Context,
	subscriptionID string,
) (*models.AgentSubscription, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, err
	}
	return store.GetAgentSubscription(ctx, subscriptionID)
}

func (s *Service) ListAgentSubscriptionsBySession(
	ctx context.Context,
	sessionID string,
) ([]*models.AgentSubscription, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, err
	}
	return store.ListBySubscriberSession(ctx, sessionID)
}

func (s *Service) ListAgentSubscriptionsForTaskPanel(
	ctx context.Context,
	taskID string,
) ([]*models.AgentSubscription, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, err
	}
	return store.ListForTaskPanel(ctx, taskID)
}

func (s *Service) EndAgentSubscription(
	ctx context.Context,
	subscriptionID string,
	reason models.AgentSubscriptionEndReason,
) (*models.AgentSubscription, bool, error) {
	return s.endAgentSubscription(ctx, subscriptionID, reason, "", "")
}

func (s *Service) endAgentSubscription(
	ctx context.Context,
	subscriptionID string,
	reason models.AgentSubscriptionEndReason,
	terminalEvent, occurrenceKey string,
) (*models.AgentSubscription, bool, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, false, err
	}
	prior, err := store.GetAgentSubscription(ctx, subscriptionID)
	if err != nil {
		return nil, false, err
	}
	ended, changed, err := store.EndAgentSubscription(ctx, subscriptionID, reason, terminalEvent, occurrenceKey)
	if err != nil || !changed {
		return ended, changed, err
	}
	if ended != nil {
		agentSubscriptionsActive.Add(string(ended.TargetKind), -1)
	}
	if terminalEvent == "" {
		s.removeAgentSubscriptionEntries(ctx, prior)
	}
	s.publishAgentSubscriptionChanged(ctx, ended)
	if terminalEvent != "" {
		if err := s.deliverAgentSubscriptionOccurrence(ctx, ended, terminalEvent); err != nil {
			s.logger.Warn("failed to deliver terminal agent subscription notice",
				zap.String("subscription_id", ended.ID), zap.String("event", terminalEvent), zap.Error(err))
		}
	}
	return ended, true, nil
}

func (s *Service) recordAgentSubscriptionOccurrence(
	ctx context.Context,
	subscriptionID, event, key string,
	details ...string,
) (*models.AgentSubscription, bool, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, false, err
	}
	var subscription *models.AgentSubscription
	var changed bool
	if len(details) == 0 {
		subscription, changed, err = store.RecordOccurrence(ctx, subscriptionID, event, key)
	} else {
		subscription, changed, err = store.RecordOccurrenceWithDetail(
			ctx, subscriptionID, event, key, details[0],
		)
	}
	if err == nil && changed {
		s.publishAgentSubscriptionChanged(ctx, subscription)
	}
	return subscription, changed, err
}

func (s *Service) markAgentSubscriptionOccurrenceQueued(
	ctx context.Context,
	subscriptionID, event, occurrenceID, recipientSessionID, entryID string,
	queuedAt time.Time,
) (*models.AgentSubscription, bool, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, false, err
	}
	subscription, changed, err := store.MarkOccurrenceQueued(
		ctx, subscriptionID, event, occurrenceID, recipientSessionID, entryID, queuedAt,
	)
	if err == nil && changed {
		s.publishAgentSubscriptionChanged(ctx, subscription)
	}
	return subscription, changed, err
}

func (s *Service) clearAgentSubscriptionOccurrence(
	ctx context.Context,
	subscriptionID, event, occurrenceID string,
) (bool, error) {
	return s.clearAgentSubscriptionOccurrenceWithNotification(
		ctx, subscriptionID, event, occurrenceID, true,
	)
}

func (s *Service) clearAgentSubscriptionOccurrenceWithoutNotification(
	ctx context.Context,
	subscriptionID, event, occurrenceID string,
) (bool, error) {
	return s.clearAgentSubscriptionOccurrenceWithNotification(
		ctx, subscriptionID, event, occurrenceID, false,
	)
}

func (s *Service) clearAgentSubscriptionOccurrenceWithNotification(
	ctx context.Context,
	subscriptionID, event, occurrenceID string,
	notify bool,
) (bool, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return false, err
	}
	cleared, err := store.ClearAgentSubscriptionOccurrence(ctx, subscriptionID, event, occurrenceID)
	if notify && err == nil && cleared {
		subscription, readErr := store.GetAgentSubscription(ctx, subscriptionID)
		if readErr == nil {
			s.publishAgentSubscriptionChanged(ctx, subscription)
		}
	}
	return cleared, err
}

func (s *Service) publishAgentSubscriptionChanged(ctx context.Context, subscription *models.AgentSubscription) {
	if s == nil || s.eventBus == nil || subscription == nil {
		return
	}
	payload := map[string]interface{}{
		"workspace_id":          subscription.WorkspaceID,
		"subscription_id":       subscription.ID,
		"subscriber_task_id":    subscription.SubscriberTaskID,
		"subscriber_session_id": subscription.SubscriberSessionID,
		"target_task_id":        subscription.TargetTaskID,
		"status":                subscription.Status,
		"revision":              subscription.Revision,
	}
	if err := s.eventBus.Publish(ctx, events.AgentSubscriptionChanged,
		bus.NewEvent(events.AgentSubscriptionChanged, "orchestrator", payload)); err != nil {
		s.logger.Warn("failed to publish agent subscription update",
			zap.String("subscription_id", subscription.ID), zap.Error(err))
	}
}

func (s *Service) removeAgentSubscriptionEntries(ctx context.Context, subscription *models.AgentSubscription) {
	if s.messageQueue == nil || subscription == nil {
		return
	}
	for _, occurrence := range subscription.Occurrences {
		pending := occurrence.Pending
		if pending == nil || pending.EntryID == "" || pending.RecipientSessionID == "" {
			continue
		}
		identity, err := s.messageQueue.ResolveSessionIdentity(
			ctx, subscription.SubscriberTaskID, pending.RecipientSessionID,
		)
		if err != nil {
			continue
		}
		if _, err := s.messageQueue.RemoveEntryForSession(ctx, identity, pending.EntryID); err != nil {
			s.logger.Debug("could not remove ended agent subscription wake",
				zap.String("subscription_id", subscription.ID),
				zap.String("entry_id", pending.EntryID), zap.Error(err))
			continue
		}
		s.publishQueueStatusEventForIdentity(ctx, identity)
	}
}

func agentSubscriptionTargetKey(kind models.AgentSubscriptionTargetKind, id string) string {
	return string(kind) + ":" + id
}

func agentSubscriptionQueueMetadata(subscription *models.AgentSubscription, event, occurrenceID string, terminal bool) map[string]interface{} {
	metadata := NewUserMessageMeta().WithAutoStart(true).WithWorkflowStep("", "Subscription", "").ToMap()
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	metadata["origin"] = agentSubscriptionOrigin
	metadata["subscription_id"] = subscription.ID
	metadata["event"] = event
	metadata["occurrence_id"] = occurrenceID
	metadata["terminal"] = terminal
	return metadata
}

func agentSubscriptionCoalesceKey(subscriptionID, event string) string {
	return "agent-subscription:" + subscriptionID + ":" + event
}

func agentSubscriptionPending(subscription *models.AgentSubscription, event string) *models.AgentSubscriptionPendingOccurrence {
	if subscription == nil {
		return nil
	}
	return subscription.Occurrences[event].Pending
}

func agentSubscriptionTerminalReason(reason models.AgentSubscriptionEndReason) bool {
	switch reason {
	case models.AgentSubscriptionEndTargetEnded, models.AgentSubscriptionEndMerged, models.AgentSubscriptionEndClosed:
		return true
	default:
		return false
	}
}
