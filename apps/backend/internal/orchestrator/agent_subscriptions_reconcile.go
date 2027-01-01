package orchestrator

import (
	"context"
	"database/sql"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	agentSubscriptionTerminalArchived = "archived"
	agentSubscriptionTerminalDeleted  = "deleted"
)

func (s *Service) reconcileAgentSubscriptions(ctx context.Context) error {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	rows, err := store.ListAgentSubscriptionsForReconciliation(ctx)
	if err != nil {
		return err
	}
	for _, subscription := range rows {
		if err := s.reconcileAgentSubscription(ctx, subscription); err != nil {
			s.logger.Warn("agent subscription reconciliation skipped",
				zap.String("subscription_id", subscription.ID), zap.Error(err))
		}
	}
	if err := s.refreshAgentSubscriptionMetrics(ctx); err != nil {
		return err
	}
	return nil
}

func (s *Service) reconcileAgentSubscription(
	ctx context.Context,
	subscription *models.AgentSubscription,
) error {
	if subscription == nil {
		return nil
	}
	if subscription.Status == models.AgentSubscriptionStatusEnded {
		return s.retryAgentSubscriptionPending(ctx, subscription)
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	subscriberTask, err := s.repo.GetTask(ctx, subscription.SubscriberTaskID)
	if err != nil && !agentSubscriptionNotFound(err) {
		return err
	}
	if subscriberTask == nil || taskArchived(subscriberTask) || agentSubscriptionNotFound(err) {
		_, _, err := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndSubscriberTaskArchived, "", "",
		)
		return err
	}
	switch subscription.TargetKind {
	case models.AgentSubscriptionTargetSession:
		err = s.reconcileAgentSessionTarget(ctx, subscription)
	case models.AgentSubscriptionTargetTask:
		err = s.reconcileAgentTaskTarget(ctx, subscription)
	case models.AgentSubscriptionTargetChangeRequest:
		err = s.reconcileAgentChangeRequestTarget(ctx, subscription)
	default:
		return s.retryAgentSubscriptionPending(ctx, subscription)
	}
	if err != nil {
		return err
	}
	refreshed, err := store.GetAgentSubscription(ctx, subscription.ID)
	if err != nil {
		return err
	}
	return s.retryAgentSubscriptionPending(ctx, refreshed)
}

func (s *Service) reconcileAgentSessionTarget(
	ctx context.Context,
	subscription *models.AgentSubscription,
) error {
	target, err := s.repo.GetTaskSession(ctx, subscription.TargetSessionID)
	if err != nil && !agentSubscriptionNotFound(err) {
		return err
	}
	if target == nil || agentSubscriptionNotFound(err) {
		_, _, err := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndTargetEnded,
			agentSubscriptionEventEnded, agentSubscriptionTerminalDeleted,
		)
		return err
	}
	targetTask, err := s.repo.GetTask(ctx, target.TaskID)
	if err != nil && !agentSubscriptionNotFound(err) {
		return err
	}
	if targetTask == nil || taskArchived(targetTask) || agentSubscriptionNotFound(err) {
		terminalKey := agentSubscriptionTerminalArchived
		if targetTask == nil || agentSubscriptionNotFound(err) {
			terminalKey = agentSubscriptionTerminalDeleted
		}
		_, _, err := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndTargetEnded,
			agentSubscriptionEventEnded, terminalKey,
		)
		return err
	}
	if err := s.reconcileAgentSessionSignals(ctx, target); err != nil {
		return err
	}
	return s.evaluateAgentSubscriptionSession(ctx, target.TaskID, target.ID)
}

func (s *Service) reconcileAgentTaskTarget(
	ctx context.Context,
	subscription *models.AgentSubscription,
) error {
	target, err := s.repo.GetTask(ctx, subscription.TargetTaskID)
	if err != nil && !agentSubscriptionNotFound(err) {
		return err
	}
	if target == nil || taskArchived(target) || agentSubscriptionNotFound(err) {
		terminalKey := agentSubscriptionTerminalArchived
		if target == nil || agentSubscriptionNotFound(err) {
			terminalKey = agentSubscriptionTerminalDeleted
		}
		_, _, err := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndTargetEnded,
			agentSubscriptionEventEnded, terminalKey,
		)
		return err
	}
	sessions, err := s.repo.ListTaskSessions(ctx, target.ID)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if err := s.reconcileAgentSessionSignals(ctx, session); err != nil {
			s.logger.Warn("failed to restore subscription input events",
				zap.String("session_id", session.ID), zap.Error(err))
		}
	}
	if len(sessions) > 0 {
		return s.evaluateAgentSubscriptionSession(ctx, target.ID, sessions[0].ID)
	}
	return nil
}

func agentSubscriptionNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows) ||
		errors.Is(err, repoerrors.ErrTaskNotFound) ||
		errors.Is(err, models.ErrTaskSessionNotFound)
}

func (s *Service) reconcileAgentSessionSignals(ctx context.Context, session *models.TaskSession) error {
	if session == nil {
		return nil
	}
	inputs, err := s.agentSubscriptionCurrentInputOccurrences(ctx, session.ID)
	if err != nil {
		return err
	}
	for _, input := range inputs {
		if err := s.recordAgentSubscriptionNeedsInput(
			ctx, session.TaskID, session.ID, input.pendingID, input.detail,
		); err != nil {
			return err
		}
	}
	turn, err := s.agentSubscriptionLatestTurn(ctx, session.ID)
	if err != nil {
		return err
	}
	if !agentSubscriptionSessionHasFailed(session, turn) {
		return nil
	}
	key := agentSubscriptionFailureOccurrenceKey(session, turn, "")
	if key == "" {
		return nil
	}
	return s.recordAgentSubscriptionFailure(ctx, session.TaskID, session.ID, key)
}

func (s *Service) retryAgentSubscriptionPending(
	ctx context.Context,
	subscription *models.AgentSubscription,
) error {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	for event, occurrence := range subscription.Occurrences {
		if occurrence.Pending == nil {
			continue
		}
		switch occurrence.Pending.State {
		case models.AgentSubscriptionPendingStatePending:
			if err := s.deliverAgentSubscriptionOccurrence(ctx, subscription, event); err != nil {
				return err
			}
		case models.AgentSubscriptionPendingStateQueued:
			if err := s.retryAgentSubscriptionQueuedOccurrence(ctx, store, subscription, event, occurrence.Pending); err != nil {
				return err
			}
		}
	}
	return nil
}
