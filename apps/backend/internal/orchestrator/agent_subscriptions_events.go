package orchestrator

import (
	"context"
	"encoding/json"
	"expvar"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/events/occurrence"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	agentSubscriptionPermissionFallback = "permission"
	agentSubscriptionDefaultFailure     = "agent turn"
)

func (s *Service) subscribeAgentSubscriptionEvents() {
	if s.eventBus == nil {
		return
	}
	for _, subscription := range []struct {
		subject string
		handler bus.EventHandler
	}{
		{events.TaskSessionStateChanged, s.handleAgentSubscriptionSessionState},
		{events.MessageQueueStatusChanged, s.handleAgentSubscriptionQueueChanged},
		{events.MessageAdded, s.handleAgentSubscriptionMessageAdded},
		{events.ClarificationAnswered, s.handleAgentSubscriptionClarificationChanged},
		{events.ClarificationPrimaryAnswered, s.handleAgentSubscriptionClarificationChanged},
		{events.ClarificationCancelled, s.handleAgentSubscriptionClarificationChanged},
		{events.ClarificationStaleDismissed, s.handleAgentSubscriptionClarificationChanged},
		{events.BuildPermissionRequestWildcardSubject(), s.handleAgentSubscriptionPermissionRequested},
		{events.SessionPendingActionChanged, s.handleAgentSubscriptionPendingActionChanged},
		{events.TaskSessionActivityChanged, s.handleAgentSubscriptionActivityChanged},
		{events.TaskSessionTurnFailed, s.handleAgentSubscriptionTurnFailed},
		{events.SessionRemoved, s.handleAgentSubscriptionSessionRemoved},
		{events.TaskUpdated, s.handleAgentSubscriptionTaskUpdated},
		{events.TaskDeleted, s.handleAgentSubscriptionTaskDeleted},
		{events.GitHubTaskPRUpdated, s.handleAgentSubscriptionGitHubPRUpdated},
		{events.GitHubTaskPRDeleted, s.handleAgentSubscriptionGitHubPRDeleted},
		{events.GitLabTaskMRDeleted, s.handleAgentSubscriptionGitLabMRDeleted},
		{events.AgentSubscriptionChanged, s.handleAgentSubscriptionChanged},
	} {
		if _, err := s.eventBus.Subscribe(subscription.subject, subscription.handler); err != nil {
			s.logger.Error("failed to subscribe to agent subscription signal",
				zap.String("subject", subscription.subject), zap.Error(err))
		}
	}
}

func (s *Service) handleAgentSubscriptionSessionState(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID    string `json:"task_id"`
		SessionID string `json:"session_id"`
		NewState  string `json:"new_state"`
		UpdatedAt string `json:"updated_at"`
	}
	if !decodeAgentSubscriptionEvent(event, &payload) {
		return nil
	}
	if payload.NewState == string(models.TaskSessionStateFailed) {
		session, _ := s.repo.GetTaskSession(ctx, payload.SessionID)
		turn, _ := s.agentSubscriptionLatestTurn(ctx, payload.SessionID)
		key := agentSubscriptionFailureOccurrenceKey(session, turn, payload.UpdatedAt)
		if key == "" && event != nil {
			key = event.ID
		}
		if err := s.recordAgentSubscriptionFailure(ctx, payload.TaskID, payload.SessionID, key); err != nil {
			s.logger.Warn("failed to record session failure subscription",
				zap.String("session_id", payload.SessionID), zap.Error(err))
		}
	}
	s.onAgentSubscriptionSignal(ctx, payload.TaskID, payload.SessionID)
	return nil
}

func (s *Service) handleAgentSubscriptionQueueChanged(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID    string `json:"task_id"`
		SessionID string `json:"session_id"`
	}
	if decodeAgentSubscriptionEvent(event, &payload) {
		if err := s.clearRemovedTerminalAgentSubscriptionNotices(
			ctx, payload.TaskID, payload.SessionID,
		); err != nil {
			s.logger.Warn("failed to reconcile removed terminal subscription notice",
				zap.String("task_id", payload.TaskID),
				zap.String("session_id", payload.SessionID), zap.Error(err))
		}
		s.onAgentSubscriptionSignal(ctx, payload.TaskID, payload.SessionID)
	}
	return nil
}

func (s *Service) clearRemovedTerminalAgentSubscriptionNotices(
	ctx context.Context,
	taskID, sessionID string,
) error {
	if taskID == "" || sessionID == "" || s.messageQueue == nil {
		return nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	rows, err := store.ListAgentSubscriptionsForReconciliation(ctx)
	if err != nil {
		return err
	}
	entries, err := s.messageQueue.ListEntries(ctx, sessionID)
	if err != nil {
		return err
	}
	queued := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		queued[entry.ID] = struct{}{}
	}
	for _, subscription := range rows {
		if err := s.clearRemovedTerminalNoticesForSubscription(
			ctx, store, subscription, taskID, sessionID, queued,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) clearRemovedTerminalNoticesForSubscription(
	ctx context.Context,
	store agentSubscriptionStore,
	subscription *models.AgentSubscription,
	taskID, sessionID string,
	queued map[string]struct{},
) error {
	if subscription == nil ||
		subscription.SubscriberTaskID != taskID ||
		subscription.Status != models.AgentSubscriptionStatusEnded {
		return nil
	}
	for event, occurrence := range subscription.Occurrences {
		pending := occurrence.Pending
		if !agentSubscriptionTerminalNoticeRemoved(pending, sessionID, queued) {
			continue
		}
		cleared, err := store.ClearAgentSubscriptionQueuedOccurrence(
			ctx, subscription.ID, event, *pending,
		)
		if err != nil {
			return err
		}
		if cleared {
			updated, readErr := store.GetAgentSubscription(ctx, subscription.ID)
			if readErr == nil {
				s.publishAgentSubscriptionChanged(ctx, updated)
			}
			s.onAgentSubscriptionSignal(ctx, subscription.SubscriberTaskID,
				subscription.SubscriberSessionID)
		}
	}
	return nil
}

func agentSubscriptionTerminalNoticeRemoved(
	pending *models.AgentSubscriptionPendingOccurrence,
	sessionID string,
	queued map[string]struct{},
) bool {
	if pending == nil || !pending.Terminal ||
		pending.State != models.AgentSubscriptionPendingStateQueued ||
		pending.RecipientSessionID != sessionID || pending.EntryID == "" {
		return false
	}
	_, exists := queued[pending.EntryID]
	return !exists
}

func (s *Service) handleAgentSubscriptionMessageAdded(ctx context.Context, event *bus.Event) error {
	var payload map[string]interface{}
	if !decodeAgentSubscriptionEvent(event, &payload) {
		return nil
	}
	taskID, _ := payload["task_id"].(string)
	sessionID, _ := payload["session_id"].(string)
	if authorType, _ := payload["author_type"].(string); authorType == string(models.MessageAuthorUser) {
		metadata, _ := payload["metadata"].(map[string]interface{})
		senderSessionID, _ := metadata["sender_session_id"].(string)
		if senderSessionID == "" {
			if models.IsDirectUserInputMessage(models.MessageAuthorType(authorType), metadata) {
				s.resetWorkflowEarlyStop(ctx, sessionID)
			}
			s.onAgentSubscriptionSignal(ctx, taskID, sessionID)
		}
	}
	taskID, sessionID, pendingID, ok := occurrence.ClarificationNotification(payload)
	if !ok {
		return nil
	}
	if err := s.recordAgentSubscriptionNeedsInput(ctx, taskID, sessionID, pendingID, "question"); err != nil {
		s.logger.Warn("failed to record clarification subscription occurrence",
			zap.String("session_id", sessionID), zap.Error(err))
	}
	s.onAgentSubscriptionSignal(ctx, taskID, sessionID)
	return nil
}

func (s *Service) handleAgentSubscriptionPermissionRequested(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	taskID, sessionID, pendingID, ok := occurrence.PermissionNotification(event.Data)
	if !ok {
		return nil
	}
	if err := s.recordAgentSubscriptionNeedsInput(
		ctx, taskID, sessionID, pendingID, agentSubscriptionPermissionDetail(event.Data),
	); err != nil {
		s.logger.Warn("failed to record permission subscription occurrence",
			zap.String("session_id", sessionID), zap.Error(err))
	}
	s.onAgentSubscriptionSignal(ctx, taskID, sessionID)
	return nil
}

func (s *Service) handleAgentSubscriptionClarificationChanged(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID    string `json:"task_id"`
		SessionID string `json:"session_id"`
	}
	if decodeAgentSubscriptionEvent(event, &payload) {
		s.onAgentSubscriptionSignal(ctx, payload.TaskID, payload.SessionID)
	}
	return nil
}

func (s *Service) handleAgentSubscriptionPendingActionChanged(ctx context.Context, event *bus.Event) error {
	return s.handleAgentSubscriptionSessionSignal(ctx, event)
}

func (s *Service) handleAgentSubscriptionActivityChanged(ctx context.Context, event *bus.Event) error {
	return s.handleAgentSubscriptionSessionSignal(ctx, event)
}

func (s *Service) handleAgentSubscriptionSessionSignal(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID    string `json:"task_id"`
		SessionID string `json:"session_id"`
	}
	if decodeAgentSubscriptionEvent(event, &payload) {
		s.onAgentSubscriptionSignal(ctx, payload.TaskID, payload.SessionID)
	}
	return nil
}

func (s *Service) handleAgentSubscriptionTurnFailed(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID    string `json:"task_id"`
		SessionID string `json:"session_id"`
		TurnID    string `json:"turn_id"`
	}
	if !decodeAgentSubscriptionEvent(event, &payload) {
		return nil
	}
	key := payload.TurnID
	if key == "" && event != nil {
		key = event.ID
	}
	if err := s.recordAgentSubscriptionFailure(ctx, payload.TaskID, payload.SessionID, key); err != nil {
		s.logger.Warn("failed to record turn-failure subscription occurrence",
			zap.String("session_id", payload.SessionID), zap.Error(err))
	}
	s.onAgentSubscriptionSignal(ctx, payload.TaskID, payload.SessionID)
	return nil
}

func (s *Service) handleAgentSubscriptionSessionRemoved(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID    string `json:"task_id"`
		SessionID string `json:"session_id"`
	}
	if !decodeAgentSubscriptionEvent(event, &payload) || payload.SessionID == "" {
		return nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	rows, err := store.ListActiveByTargetKey(
		ctx, "", agentSubscriptionTargetKey(models.AgentSubscriptionTargetSession, payload.SessionID),
	)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		rows, err = s.agentSubscriptionRowsForTarget(ctx, payload.SessionID)
		if err != nil {
			return err
		}
	}
	for _, subscription := range rows {
		_, _, endErr := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndTargetEnded,
			agentSubscriptionEventEnded, "deleted",
		)
		if endErr != nil {
			s.logger.Warn("failed to end removed session subscription",
				zap.String("subscription_id", subscription.ID), zap.Error(endErr))
		}
	}
	s.onAgentSubscriptionSignal(ctx, payload.TaskID, payload.SessionID)
	return nil
}

func (s *Service) agentSubscriptionRowsForTarget(
	ctx context.Context,
	targetSessionID string,
) ([]*models.AgentSubscription, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, err
	}
	rows, err := store.ListAgentSubscriptionsForReconciliation(ctx)
	if err != nil {
		return nil, err
	}
	matches := make([]*models.AgentSubscription, 0)
	for _, row := range rows {
		if row.TargetKind == models.AgentSubscriptionTargetSession &&
			row.TargetSessionID == targetSessionID &&
			row.Status == models.AgentSubscriptionStatusActive {
			matches = append(matches, row)
		}
	}
	return matches, nil
}

func (s *Service) handleAgentSubscriptionTaskUpdated(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID             string                                        `json:"task_id"`
		ID                 string                                        `json:"id"`
		ArchivedAt         any                                           `json:"archived_at"`
		SourceWorkspaceID  string                                        `json:"source_workspace_id"`
		AgentSubscriptions []models.TaskTransferAgentSubscriptionReceipt `json:"agent_subscriptions"`
	}
	if !decodeAgentSubscriptionEvent(event, &payload) {
		return nil
	}
	taskID := payload.TaskID
	if taskID == "" {
		taskID = payload.ID
	}
	if taskID == "" {
		return nil
	}
	if payload.SourceWorkspaceID != "" {
		s.handleAgentSubscriptionTransfer(ctx, payload.AgentSubscriptions)
		return s.refreshAgentSubscriptionMetrics(ctx)
	}
	if payload.ArchivedAt != nil && payload.ArchivedAt != "" {
		s.endSubscriberTaskSubscriptions(ctx, taskID)
		return s.endAgentSubscriptionsForTargetTask(
			ctx, taskID, models.AgentSubscriptionEndTargetEnded, "archived",
		)
	}
	s.onAgentSubscriptionSignal(ctx, taskID, "")
	return nil
}

func (s *Service) handleAgentSubscriptionTransfer(
	ctx context.Context,
	subscriptions []models.TaskTransferAgentSubscriptionReceipt,
) {
	for _, row := range subscriptions {
		for _, pending := range row.Pending {
			if pending.EntryID == "" || pending.RecipientSessionID == "" || s.messageQueue == nil {
				continue
			}
			identity, err := s.messageQueue.ResolveSessionIdentity(
				ctx, row.SubscriberTaskID, pending.RecipientSessionID,
			)
			if err != nil {
				s.logger.Info("subscription transfer recipient is no longer available",
					zap.String("subscription_id", row.ID),
					zap.String("entry_id", pending.EntryID), zap.Error(err))
				continue
			}
			if _, err := s.messageQueue.RemoveEntryForSession(ctx, identity, pending.EntryID); err != nil {
				s.logger.Warn("failed to remove transferred subscription wake",
					zap.String("subscription_id", row.ID),
					zap.String("entry_id", pending.EntryID), zap.Error(err))
				continue
			}
			if _, err := s.clearAgentSubscriptionOccurrence(
				ctx, row.ID, pending.Event, pending.OccurrenceID,
			); err != nil {
				s.logger.Warn("failed to clear transferred subscription occurrence",
					zap.String("subscription_id", row.ID),
					zap.String("occurrence_id", pending.OccurrenceID), zap.Error(err))
			}
			s.publishQueueStatusEventForIdentity(ctx, identity)
		}
		s.publishAgentSubscriptionChanged(ctx, &models.AgentSubscription{
			ID: row.ID, WorkspaceID: row.WorkspaceID,
			SubscriberTaskID:    row.SubscriberTaskID,
			SubscriberSessionID: row.SubscriberSessionID,
			TargetTaskID:        row.TargetTaskID, TargetKind: row.TargetKind,
			Status: row.Status, EndReason: row.EndReason, Revision: row.Revision,
		})
		s.onAgentSubscriptionSignal(ctx, row.SubscriberTaskID, row.SubscriberSessionID)
	}
}

func (s *Service) handleAgentSubscriptionTaskDeleted(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID string `json:"task_id"`
	}
	if !decodeAgentSubscriptionEvent(event, &payload) || payload.TaskID == "" {
		return nil
	}
	s.endSubscriberTaskSubscriptions(ctx, payload.TaskID)
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	if err := store.DeleteBySubscriberTask(ctx, payload.TaskID); err != nil {
		return err
	}
	return s.endAgentSubscriptionsForTargetTask(
		ctx, payload.TaskID, models.AgentSubscriptionEndTargetEnded, "deleted",
	)
}

func (s *Service) endSubscriberTaskSubscriptions(ctx context.Context, taskID string) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		s.logger.Warn("agent subscription cleanup unavailable",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	rows, err := store.ListBySubscriberTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to list subscriber task subscriptions",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	for _, subscription := range rows {
		if subscription.Status != models.AgentSubscriptionStatusActive {
			continue
		}
		_, _, err := s.endAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndSubscriberTaskArchived, "", "",
		)
		if err != nil {
			s.logger.Warn("failed to end subscription for archived subscriber task",
				zap.String("subscription_id", subscription.ID), zap.Error(err))
		}
	}
}

func (s *Service) handleAgentSubscriptionChanged(ctx context.Context, event *bus.Event) error {
	var payload struct {
		TaskID    string `json:"subscriber_task_id"`
		SessionID string `json:"subscriber_session_id"`
	}
	if decodeAgentSubscriptionEvent(event, &payload) {
		s.onAgentSubscriptionSignal(ctx, payload.TaskID, payload.SessionID)
	}
	return nil
}

func (s *Service) onAgentSubscriptionSignal(ctx context.Context, taskID, sessionID string) {
	if taskID == "" && sessionID != "" {
		if session, err := s.repo.GetTaskSession(ctx, sessionID); err == nil && session != nil {
			taskID = session.TaskID
		}
	}
	if taskID != "" && sessionID != "" {
		if err := s.evaluateAgentSubscriptionSession(ctx, taskID, sessionID); err != nil {
			s.logger.Warn("agent subscription session evaluation failed",
				zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		}
	}
	if taskID != "" {
		s.evaluateWorkflowEarlyStopsForTask(ctx, taskID)
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return
	}
	var rows []*models.AgentSubscription
	if taskID != "" {
		rows, err = store.ListBySubscriberTask(ctx, taskID)
	} else if sessionID != "" {
		rows, err = store.ListBySubscriberSession(ctx, sessionID)
	}
	if err != nil {
		s.logger.Warn("failed to list pending agent subscription wakes",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	for _, subscription := range rows {
		for event, occurrence := range subscription.Occurrences {
			if occurrence.Pending == nil || occurrence.Pending.State != models.AgentSubscriptionPendingStatePending {
				continue
			}
			if err := s.deliverAgentSubscriptionOccurrence(ctx, subscription, event); err != nil {
				s.logger.Warn("failed to retry pending agent subscription wake",
					zap.String("subscription_id", subscription.ID),
					zap.String("event", event), zap.Error(err))
			}
		}
	}
}

func (s *Service) recordAgentSubscriptionNeedsInput(
	ctx context.Context,
	taskID, sessionID, pendingID, detail string,
) error {
	return s.recordAgentSubscriptionEventForTargets(
		ctx, taskID, sessionID, agentSubscriptionEventNeedsInput, pendingID, detail,
	)
}

func (s *Service) recordAgentSubscriptionFailure(
	ctx context.Context,
	taskID, sessionID, occurrenceKey string,
) error {
	if occurrenceKey == "" {
		return fmt.Errorf("failure occurrence key is required")
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	detail := agentSubscriptionFailureKind(session)
	return s.recordAgentSubscriptionEventForTargets(
		ctx, taskID, sessionID, agentSubscriptionEventFailed, occurrenceKey, detail,
	)
}

func (s *Service) recordAgentSubscriptionEventForTargets(
	ctx context.Context,
	taskID, sessionID, event, key string,
	details ...string,
) error {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return err
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return err
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	targets := []struct {
		kind models.AgentSubscriptionTargetKind
		id   string
		key  string
	}{
		{models.AgentSubscriptionTargetSession, sessionID, sessionID + ":" + key},
		{models.AgentSubscriptionTargetTask, taskID, sessionID + ":" + key},
	}
	for _, target := range targets {
		rows, err := store.ListActiveByTargetKey(ctx, task.WorkspaceID, agentSubscriptionTargetKey(target.kind, target.id))
		if err != nil {
			return err
		}
		for _, subscription := range rows {
			if !containsAgentSubscriptionEvent(subscription.Events, event) {
				continue
			}
			if target.kind == models.AgentSubscriptionTargetTask &&
				subscription.SubscriberTaskID == taskID &&
				subscription.SubscriberSessionID == sessionID {
				continue
			}
			if err := s.recordAndDeliverAgentSubscriptionOccurrence(
				ctx, subscription.ID, event, target.key, details...,
			); err != nil {
				s.logger.Warn("failed to deliver agent subscription event",
					zap.String("subscription_id", subscription.ID),
					zap.String("event", event), zap.Error(err))
			}
		}
	}
	return nil
}

func agentSubscriptionPermissionDetail(data any) string {
	var payload struct {
		ActionType    string                 `json:"action_type"`
		ActionDetails map[string]interface{} `json:"action_details"`
	}
	if !decodeAgentSubscriptionEvent(&bus.Event{Data: data}, &payload) ||
		payload.ActionType != "mcp_tool" {
		return agentSubscriptionPermissionFallback
	}
	tool, _ := payload.ActionDetails["tool"].(string)
	return agentSubscriptionPermissionToolDetail(tool)
}

func agentSubscriptionPermissionToolDetail(tool string) string {
	tool = truncateAgentSubscriptionText(sanitizeAgentSubscriptionText(tool), 100)
	if tool == "" {
		return agentSubscriptionPermissionFallback
	}
	return "permission for " + tool
}

func agentSubscriptionFailureKind(session *models.TaskSession) string {
	if session == nil {
		return agentSubscriptionDefaultFailure
	}
	failure, ok := models.LoadLastAgentError(session.Metadata)
	if !ok {
		return agentSubscriptionDefaultFailure
	}
	kind := strings.TrimSpace(failure.Code)
	if kind == "" && len(failure.Causes) > 0 {
		kind = failure.Causes[0].Code
	}
	if !validAgentSubscriptionFailureCode(kind) {
		return agentSubscriptionDefaultFailure
	}
	return strings.ReplaceAll(strings.ToLower(kind), "_", " ")
}

func validAgentSubscriptionFailureCode(kind string) bool {
	if kind == "" || len(kind) > 64 {
		return false
	}
	for _, char := range kind {
		if !agentSubscriptionFailureCodeCharacterAllowed(char) {
			return false
		}
	}
	return true
}

func agentSubscriptionFailureCodeCharacterAllowed(char rune) bool {
	return char >= 'a' && char <= 'z' ||
		char >= 'A' && char <= 'Z' ||
		char >= '0' && char <= '9' ||
		char == '_' || char == '-'
}

func (s *Service) refreshAgentSubscriptionMetrics(ctx context.Context) error {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	rows, err := store.ListAgentSubscriptionsForReconciliation(ctx)
	if err != nil {
		return err
	}
	counts := map[string]int64{}
	for _, row := range rows {
		if row.Status == models.AgentSubscriptionStatusActive {
			counts[string(row.TargetKind)]++
		}
	}
	for _, kind := range []string{"session", "task", "change_request"} {
		value := new(expvar.Int)
		value.Set(counts[kind])
		agentSubscriptionsActive.Set(kind, value)
	}
	return nil
}

func decodeAgentSubscriptionEvent(event *bus.Event, target any) bool {
	if event == nil {
		return false
	}
	data, err := json.Marshal(event.Data)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, target) == nil
}
