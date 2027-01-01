package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

type agentSubscriptionLatestTurnReader interface {
	GetLatestTurnBySessionID(context.Context, string) (*models.Turn, error)
}

type agentSubscriptionSessionTurn struct {
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
}

func (s *Service) evaluateAgentSubscriptionSession(
	ctx context.Context,
	taskID, sessionID string,
) error {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session == nil || session.TaskID != taskID {
		return nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task == nil || taskArchived(task) {
		return s.endAgentSubscriptionsForTargetTask(ctx, taskID, models.AgentSubscriptionEndTargetEnded, "archived")
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	sessionSubscriptions, err := store.ListActiveByTargetKey(
		ctx, task.WorkspaceID, agentSubscriptionTargetKey(models.AgentSubscriptionTargetSession, sessionID),
	)
	if err != nil {
		return err
	}
	if session.State == models.TaskSessionStateCompleted || session.State == models.TaskSessionStateCancelled {
		for _, subscription := range sessionSubscriptions {
			_, _, endErr := s.endAgentSubscription(
				ctx, subscription.ID, models.AgentSubscriptionEndTargetEnded,
				agentSubscriptionEventEnded, string(session.State),
			)
			if endErr != nil {
				s.logger.Warn("failed to end session subscription",
					zap.String("subscription_id", subscription.ID), zap.Error(endErr))
			}
		}
	} else if err := s.evaluateSettledSessionSubscriptions(ctx, session, sessionSubscriptions); err != nil {
		return err
	}
	taskSubscriptions, err := store.ListActiveByTargetKey(
		ctx, task.WorkspaceID, agentSubscriptionTargetKey(models.AgentSubscriptionTargetTask, taskID),
	)
	if err != nil {
		return err
	}
	return s.evaluateSettledTaskSubscriptions(ctx, task, taskSubscriptions)
}

func (s *Service) evaluateSettledSessionSubscriptions(
	ctx context.Context,
	session *models.TaskSession,
	subscriptions []*models.AgentSubscription,
) error {
	settled, turnID, err := s.agentSubscriptionSessionSettled(ctx, session)
	if err != nil || !settled {
		return err
	}
	for _, subscription := range subscriptions {
		if !containsAgentSubscriptionEvent(subscription.Events, agentSubscriptionEventSettled) {
			continue
		}
		if err := s.recordAndDeliverAgentSubscriptionOccurrence(
			ctx, subscription.ID, agentSubscriptionEventSettled, turnID,
		); err != nil {
			s.logger.Warn("failed to evaluate settled session subscription",
				zap.String("subscription_id", subscription.ID), zap.Error(err))
		}
	}
	return nil
}

func (s *Service) evaluateSettledTaskSubscriptions(
	ctx context.Context,
	task *models.Task,
	subscriptions []*models.AgentSubscription,
) error {
	for _, subscription := range subscriptions {
		if !containsAgentSubscriptionEvent(subscription.Events, agentSubscriptionEventSettled) {
			continue
		}
		excludedSessionID := ""
		if subscription.SubscriberTaskID == task.ID {
			excludedSessionID = subscription.SubscriberSessionID
		}
		settled, cycleKey, detail, err := s.agentSubscriptionTaskSettled(
			ctx, task.ID, excludedSessionID,
		)
		if err != nil {
			return err
		}
		if !settled {
			continue
		}
		if err := s.recordAndDeliverAgentSubscriptionOccurrence(
			ctx, subscription.ID, agentSubscriptionEventSettled, cycleKey, detail,
		); err != nil {
			s.logger.Warn("failed to evaluate settled task subscription",
				zap.String("subscription_id", subscription.ID),
				zap.String("detail", detail), zap.Error(err))
		}
	}
	return nil
}

func (s *Service) agentSubscriptionSessionSettled(
	ctx context.Context,
	session *models.TaskSession,
) (bool, string, error) {
	if session == nil || (session.State != models.TaskSessionStateWaitingForInput &&
		session.State != models.TaskSessionStateIdle) {
		return false, "", nil
	}
	turn, err := s.agentSubscriptionLatestTurn(ctx, session.ID)
	if err != nil {
		return false, "", err
	}
	if turn == nil || turn.ID == "" || turn.CompletedAt == nil {
		return false, "", nil
	}
	if errorTerminated, _ := turn.Metadata[models.TurnMetaKeyErrorTerminated].(bool); errorTerminated {
		return false, turn.ID, nil
	}
	blocked, err := s.agentSubscriptionSessionBlocked(ctx, session.ID)
	if err != nil || blocked {
		return false, turn.ID, err
	}
	return true, turn.ID, nil
}

func (s *Service) agentSubscriptionSessionBlocked(ctx context.Context, sessionID string) (bool, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return true, err
	}
	blocked, err := store.HasAgentSubscriptionSettlementBlocker(ctx, sessionID)
	if err != nil || blocked {
		return true, err
	}
	messages, err := s.repo.FindActiveClarificationMessagesBySessionID(ctx, sessionID)
	if err != nil {
		return true, err
	}
	if len(messages) > 0 {
		return true, nil
	}
	if s.agentManager == nil {
		return true, fmt.Errorf("agent manager is unavailable for permission check")
	}
	permissions, err := s.agentManager.ListPendingPermissionsBySessionID(ctx, sessionID)
	if errors.Is(err, agentruntime.ErrNoExecutionForSession) {
		permissions, err = nil, nil
	}
	if err != nil {
		return true, err
	}
	if len(permissions) > 0 {
		return true, nil
	}
	if s.messageQueue != nil {
		entries, err := s.messageQueue.ListEntries(ctx, sessionID)
		if err != nil {
			return true, err
		}
		if len(entries) > 0 {
			return true, nil
		}
	}
	parked, _ := s.ParkedSnapshot(sessionID)
	return parked, nil
}

func (s *Service) agentSubscriptionTaskSettled(
	ctx context.Context,
	taskID, excludedSessionID string,
) (bool, string, string, error) {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return false, "", "", err
	}
	if len(sessions) == 0 {
		return false, "", "", nil
	}
	turns := make([]agentSubscriptionSessionTurn, 0, len(sessions))
	settledCount, endedCount := 0, 0
	for _, session := range sessions {
		if session.ID == excludedSessionID {
			continue
		}
		turn, err := s.agentSubscriptionLatestTurn(ctx, session.ID)
		if err != nil {
			return false, "", "", err
		}
		turnID := ""
		if turn != nil {
			turnID = turn.ID
		}
		turns = append(turns, agentSubscriptionSessionTurn{SessionID: session.ID, TurnID: turnID})
		if session.State == models.TaskSessionStateCompleted || session.State == models.TaskSessionStateCancelled {
			endedCount++
			continue
		}
		settled, _, err := s.agentSubscriptionSessionSettled(ctx, session)
		if err != nil {
			return false, "", "", err
		}
		if !settled {
			return false, "", "", nil
		}
		settledCount++
	}
	if settledCount == 0 {
		return false, "", "", nil
	}
	sort.Slice(turns, func(i, j int) bool { return turns[i].SessionID < turns[j].SessionID })
	encoded, err := json.Marshal(turns)
	if err != nil {
		return false, "", "", err
	}
	digest := sha256.Sum256(encoded)
	detail := fmt.Sprintf("%d settled, %d ended.", settledCount, endedCount)
	if endedCount == 0 {
		detail = fmt.Sprintf("All %d sessions settled.", settledCount)
	}
	return true, hex.EncodeToString(digest[:]), detail, nil
}

func (s *Service) agentSubscriptionLatestTurn(ctx context.Context, sessionID string) (*models.Turn, error) {
	reader, ok := s.repo.(agentSubscriptionLatestTurnReader)
	if !ok {
		return nil, fmt.Errorf("latest turn reader is unavailable")
	}
	return reader.GetLatestTurnBySessionID(ctx, sessionID)
}

func (s *Service) recordAndDeliverAgentSubscriptionOccurrence(
	ctx context.Context,
	subscriptionID, event, key string,
	details ...string,
) error {
	if key == "" {
		return nil
	}
	subscription, _, err := s.recordAgentSubscriptionOccurrence(
		ctx, subscriptionID, event, key, details...,
	)
	if err != nil {
		return err
	}
	return s.deliverAgentSubscriptionOccurrence(ctx, subscription, event)
}

func containsAgentSubscriptionEvent(events []string, target string) bool {
	for _, event := range events {
		if event == target {
			return true
		}
	}
	return false
}

func (s *Service) endAgentSubscriptionsForTargetTask(
	ctx context.Context,
	taskID string,
	reason models.AgentSubscriptionEndReason,
	terminalKey string,
) error {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	rows, err := store.ListForTaskPanel(ctx, taskID)
	if err != nil {
		return err
	}
	for _, subscription := range rows {
		if subscription.TargetTaskID != taskID || subscription.Status != models.AgentSubscriptionStatusActive {
			continue
		}
		terminalEvent, key := agentSubscriptionEventEnded, terminalKey
		if reason == models.AgentSubscriptionEndUnlinked {
			terminalEvent, key = "", ""
		}
		_, _, err := s.endAgentSubscription(ctx, subscription.ID, reason, terminalEvent, key)
		if err != nil {
			s.logger.Warn("failed to end subscription for target task",
				zap.String("subscription_id", subscription.ID), zap.String("target_task_id", taskID),
				zap.Error(err))
		}
	}
	return nil
}
