package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	agentSubscriptionStateWaiting = dynamicRouteStatusWaiting
	agentSubscriptionStateRunning = "running"
)

func (s *Service) seedAgentSubscriptionAdmissionBaselines(
	ctx context.Context,
	candidate *models.AgentSubscription,
) error {
	if candidate == nil {
		return nil
	}
	if candidate.Occurrences == nil {
		candidate.Occurrences = make(map[string]models.AgentSubscriptionOccurrence)
	}
	for _, event := range candidate.Events {
		baseline, err := s.agentSubscriptionAdmissionBaseline(ctx, candidate, event)
		if err != nil {
			return err
		}
		if baseline.LastKey != "" || len(baseline.SeenKeys) > 0 || !baseline.SourceUpdatedAt.IsZero() {
			candidate.Occurrences[event] = baseline
		}
	}
	if candidate.TargetKind == models.AgentSubscriptionTargetChangeRequest &&
		containsAgentSubscriptionEvent(candidate.Events, agentSubscriptionEventChecksFinished) {
		baseline, err := s.agentSubscriptionAdmissionBaseline(ctx, candidate, agentSubscriptionEventChecksStalled)
		if err != nil {
			return err
		}
		if baseline.LastKey != "" || len(baseline.SeenKeys) > 0 || !baseline.SourceUpdatedAt.IsZero() {
			candidate.Occurrences[agentSubscriptionEventChecksStalled] = baseline
		}
	}
	return nil
}

func (s *Service) agentSubscriptionAdmissionBaseline(
	ctx context.Context,
	subscription *models.AgentSubscription,
	event string,
) (models.AgentSubscriptionOccurrence, error) {
	switch subscription.TargetKind {
	case models.AgentSubscriptionTargetSession:
		session, err := s.repo.GetTaskSession(ctx, subscription.TargetSessionID)
		if err != nil {
			return models.AgentSubscriptionOccurrence{}, err
		}
		if session == nil || session.TaskID != subscription.TargetTaskID {
			return models.AgentSubscriptionOccurrence{}, nil
		}
		return s.agentSubscriptionSessionAdmissionBaseline(ctx, session, event)
	case models.AgentSubscriptionTargetTask:
		excludedSessionID := ""
		if subscription.SubscriberTaskID == subscription.TargetTaskID {
			excludedSessionID = subscription.SubscriberSessionID
		}
		return s.agentSubscriptionTaskAdmissionBaseline(
			ctx, subscription.TargetTaskID, event, excludedSessionID,
		)
	case models.AgentSubscriptionTargetChangeRequest:
		return s.agentSubscriptionChangeRequestAdmissionBaseline(ctx, subscription, event)
	default:
		return models.AgentSubscriptionOccurrence{}, nil
	}
}

func (s *Service) agentSubscriptionTaskAdmissionBaseline(
	ctx context.Context,
	taskID, event, excludedSessionID string,
) (models.AgentSubscriptionOccurrence, error) {
	if event == agentSubscriptionEventSettled {
		settled, key, _, err := s.agentSubscriptionTaskSettled(ctx, taskID, excludedSessionID)
		if err != nil || !settled {
			return models.AgentSubscriptionOccurrence{}, err
		}
		return models.AgentSubscriptionOccurrence{LastKey: key}, nil
	}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return models.AgentSubscriptionOccurrence{}, err
	}
	keys := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session.ID == excludedSessionID {
			continue
		}
		baseline, err := s.agentSubscriptionSessionAdmissionBaseline(ctx, session, event)
		if err != nil {
			return models.AgentSubscriptionOccurrence{}, err
		}
		if baseline.LastKey != "" {
			keys = append(keys, baseline.LastKey)
		}
		keys = append(keys, baseline.SeenKeys...)
	}
	return agentSubscriptionOccurrenceBaseline(keys), nil
}

func (s *Service) agentSubscriptionSessionAdmissionBaseline(
	ctx context.Context,
	session *models.TaskSession,
	event string,
) (models.AgentSubscriptionOccurrence, error) {
	switch event {
	case agentSubscriptionEventSettled:
		return s.agentSubscriptionSettledAdmissionBaseline(ctx, session)
	case agentSubscriptionEventNeedsInput:
		return s.agentSubscriptionInputAdmissionBaseline(ctx, session)
	case agentSubscriptionEventFailed:
		return s.agentSubscriptionFailureAdmissionBaseline(ctx, session)
	default:
		return models.AgentSubscriptionOccurrence{}, nil
	}
}

func (s *Service) agentSubscriptionSettledAdmissionBaseline(
	ctx context.Context,
	session *models.TaskSession,
) (models.AgentSubscriptionOccurrence, error) {
	settled, turnID, err := s.agentSubscriptionSessionSettled(ctx, session)
	if err != nil || !settled {
		return models.AgentSubscriptionOccurrence{}, err
	}
	return models.AgentSubscriptionOccurrence{LastKey: turnID}, nil
}

func (s *Service) agentSubscriptionInputAdmissionBaseline(
	ctx context.Context,
	session *models.TaskSession,
) (models.AgentSubscriptionOccurrence, error) {
	keys, err := s.agentSubscriptionCurrentInputKeys(ctx, session.ID)
	if err != nil || len(keys) == 0 {
		return models.AgentSubscriptionOccurrence{}, err
	}
	for i := range keys {
		keys[i] = session.ID + ":" + keys[i]
	}
	return agentSubscriptionOccurrenceBaseline(keys), nil
}

func (s *Service) agentSubscriptionFailureAdmissionBaseline(
	ctx context.Context,
	session *models.TaskSession,
) (models.AgentSubscriptionOccurrence, error) {
	turn, err := s.agentSubscriptionLatestTurn(ctx, session.ID)
	if err != nil {
		return models.AgentSubscriptionOccurrence{}, err
	}
	if !agentSubscriptionSessionHasFailed(session, turn) {
		return models.AgentSubscriptionOccurrence{}, nil
	}
	key := agentSubscriptionFailureBaselineKey(session, turn)
	if key == "" {
		return models.AgentSubscriptionOccurrence{}, nil
	}
	return agentSubscriptionOccurrenceBaseline([]string{session.ID + ":" + key}), nil
}

func agentSubscriptionSessionHasFailed(session *models.TaskSession, turn *models.Turn) bool {
	if session.State == models.TaskSessionStateFailed {
		return true
	}
	if turn == nil {
		return false
	}
	failed, _ := turn.Metadata[models.TurnMetaKeyErrorTerminated].(bool)
	return failed
}

func agentSubscriptionFailureBaselineKey(session *models.TaskSession, turn *models.Turn) string {
	return agentSubscriptionFailureOccurrenceKey(session, turn, "")
}

func agentSubscriptionFailureOccurrenceKey(
	session *models.TaskSession,
	turn *models.Turn,
	fallback string,
) string {
	if turn != nil && turn.ID != "" {
		return turn.ID
	}
	if session != nil && session.CompletedAt != nil && !session.CompletedAt.IsZero() {
		return session.CompletedAt.UTC().Format(time.RFC3339Nano)
	}
	return fallback
}

func agentSubscriptionOccurrenceBaseline(keys []string) models.AgentSubscriptionOccurrence {
	if len(keys) == 0 {
		return models.AgentSubscriptionOccurrence{}
	}
	sort.Strings(keys)
	baselineKeys := make([]string, 0, len(keys))
	for _, key := range keys {
		if key == "" || (len(baselineKeys) > 0 && baselineKeys[len(baselineKeys)-1] == key) {
			continue
		}
		baselineKeys = append(baselineKeys, key)
	}
	if len(baselineKeys) == 0 {
		return models.AgentSubscriptionOccurrence{}
	}
	if len(baselineKeys) > models.AgentSubscriptionSeenKeyLimit {
		baselineKeys = append(
			[]string(nil),
			baselineKeys[len(baselineKeys)-models.AgentSubscriptionSeenKeyLimit:]...,
		)
	}
	return models.AgentSubscriptionOccurrence{
		SeenKeys: baselineKeys,
	}
}

type agentSubscriptionInputOccurrence struct {
	pendingID string
	detail    string
}

func (s *Service) agentSubscriptionCurrentInputKeys(
	ctx context.Context,
	sessionID string,
) ([]string, error) {
	occurrences, err := s.agentSubscriptionCurrentInputOccurrences(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(occurrences))
	for _, occurrence := range occurrences {
		keys = append(keys, occurrence.pendingID)
	}
	return keys, nil
}

func (s *Service) agentSubscriptionCurrentInputOccurrences(
	ctx context.Context,
	sessionID string,
) ([]agentSubscriptionInputOccurrence, error) {
	messages, err := s.repo.FindActiveClarificationMessagesBySessionID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	byPendingID := make(map[string]string, len(messages))
	for _, message := range messages {
		if message == nil || message.Type != models.MessageTypeClarificationRequest ||
			message.AuthorType != models.MessageAuthorAgent || !message.RequestsInput {
			continue
		}
		pendingID, _ := message.Metadata["pending_id"].(string)
		if pendingID != "" {
			byPendingID[pendingID] = "question"
		}
	}
	if s.agentManager != nil {
		permissions, err := s.agentManager.ListPendingPermissionsBySessionID(ctx, sessionID)
		if errors.Is(err, agentruntime.ErrNoExecutionForSession) {
			permissions, err = nil, nil
		}
		if err != nil {
			return nil, err
		}
		for _, permission := range permissions {
			if permission.PendingID != "" {
				byPendingID[permission.PendingID] = agentSubscriptionPermissionToolDetail(
					permission.Action.Tool,
				)
			}
		}
	}
	keys := make([]string, 0, len(byPendingID))
	for key := range byPendingID {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	occurrences := make([]agentSubscriptionInputOccurrence, 0, len(keys))
	for _, key := range keys {
		occurrences = append(occurrences, agentSubscriptionInputOccurrence{
			pendingID: key, detail: byPendingID[key],
		})
	}
	return occurrences, nil
}

// AgentSubscriptionCurrentState returns the current MCP state projection for
// an admitted session or task target.
func (s *Service) AgentSubscriptionCurrentState(
	ctx context.Context,
	kind models.AgentSubscriptionTargetKind,
	taskID, sessionID, targetKey string,
) (string, string, error) {
	switch kind {
	case models.AgentSubscriptionTargetSession:
		session, err := s.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return "", "", err
		}
		if session == nil || session.TaskID != taskID {
			return "", "", errors.New("subscription target session is unavailable")
		}
		return s.agentSubscriptionSessionCurrentState(ctx, session)
	case models.AgentSubscriptionTargetTask:
		return s.agentSubscriptionTaskCurrentState(ctx, taskID)
	case models.AgentSubscriptionTargetChangeRequest:
		return s.agentSubscriptionChangeRequestCurrentState(ctx, taskID, targetKey)
	default:
		return "", "", fmt.Errorf("unsupported agent subscription target kind %q", kind)
	}
}

func (s *Service) agentSubscriptionTaskCurrentState(
	ctx context.Context,
	taskID string,
) (string, string, error) {
	return s.agentSubscriptionTaskCurrentStateExcludingSession(ctx, taskID, "")
}

func (s *Service) agentSubscriptionTaskCurrentStateExcludingSession(
	ctx context.Context,
	taskID, excludedSessionID string,
) (string, string, error) {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return "", "", err
	}
	sessions = agentSubscriptionSessionsExcluding(sessions, excludedSessionID)
	activeSessions := len(sessions)
	if activeSessions == 0 {
		return agentSubscriptionStateWaiting, "No sessions.", nil
	}
	counts := make(map[string]int, 5)
	detail := ""
	for _, session := range sessions {
		state, sessionDetail, stateErr := s.agentSubscriptionSessionCurrentState(ctx, session)
		if stateErr != nil {
			return "", "", stateErr
		}
		counts[state]++
		if detail == "" && sessionDetail != "" {
			detail = sessionDetail
		}
	}
	for _, state := range []string{
		agentSubscriptionEventNeedsInput,
		agentSubscriptionEventFailed,
		agentSubscriptionStateRunning,
		agentSubscriptionStateWaiting,
	} {
		if counts[state] > 0 {
			if state == agentSubscriptionStateWaiting && detail != "" {
				return state, detail, nil
			}
			return state, "", nil
		}
	}
	if counts[agentSubscriptionEventSettled] > 0 {
		settled, ended := counts[agentSubscriptionEventSettled], counts[agentSubscriptionEventEnded]
		if ended > 0 {
			return agentSubscriptionEventSettled,
				fmt.Sprintf("%d of %d sessions settled", settled, activeSessions), nil
		}
		return agentSubscriptionEventSettled,
			fmt.Sprintf("All %d sessions settled.", settled), nil
	}
	return agentSubscriptionStateWaiting, "No sessions are active.", nil
}

func agentSubscriptionSessionsExcluding(sessions []*models.TaskSession, excludedSessionID string) []*models.TaskSession {
	if excludedSessionID == "" {
		return sessions
	}
	filtered := make([]*models.TaskSession, 0, len(sessions))
	for _, session := range sessions {
		if session.ID != excludedSessionID {
			filtered = append(filtered, session)
		}
	}
	return filtered
}

func (s *Service) agentSubscriptionSessionCurrentState(
	ctx context.Context,
	session *models.TaskSession,
) (string, string, error) {
	if session.State == models.TaskSessionStateFailed {
		return agentSubscriptionEventFailed, "", nil
	}
	if session.State == models.TaskSessionStateCompleted || session.State == models.TaskSessionStateCancelled {
		return agentSubscriptionEventEnded, "", nil
	}
	switch session.State {
	case models.TaskSessionStateCreated, models.TaskSessionStateStarting, models.TaskSessionStateRunning:
		return agentSubscriptionStateRunning, "", nil
	}
	turn, err := s.agentSubscriptionLatestTurn(ctx, session.ID)
	if err != nil {
		return "", "", err
	}
	if turn != nil {
		if failed, _ := turn.Metadata[models.TurnMetaKeyErrorTerminated].(bool); failed {
			return agentSubscriptionEventFailed, "", nil
		}
	}
	needsInput, err := s.agentSubscriptionNeedsInput(ctx, session.ID)
	if err != nil {
		return "", "", err
	}
	if needsInput {
		return agentSubscriptionEventNeedsInput, "", nil
	}
	settled, _, err := s.agentSubscriptionSessionSettled(ctx, session)
	if err != nil {
		return "", "", err
	}
	if settled {
		return agentSubscriptionEventSettled, "", nil
	}
	detail, err := s.agentSubscriptionWaitingDetail(ctx, session.ID)
	return agentSubscriptionStateWaiting, detail, err
}

func (s *Service) agentSubscriptionNeedsInput(ctx context.Context, sessionID string) (bool, error) {
	messages, err := s.repo.FindActiveClarificationMessagesBySessionID(ctx, sessionID)
	if err != nil || len(messages) > 0 {
		return len(messages) > 0, err
	}
	if s.agentManager == nil {
		return false, nil
	}
	permissions, err := s.agentManager.ListPendingPermissionsBySessionID(ctx, sessionID)
	if errors.Is(err, agentruntime.ErrNoExecutionForSession) {
		permissions, err = nil, nil
	}
	return len(permissions) > 0, err
}

func (s *Service) agentSubscriptionWaitingDetail(ctx context.Context, sessionID string) (string, error) {
	parked, _ := s.ParkedSnapshot(sessionID)
	if parked {
		return "background work", nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return "", err
	}
	subscriptions, err := store.ListBySubscriberSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	for _, subscription := range subscriptions {
		if subscription.Status == models.AgentSubscriptionStatusActive {
			return "own subscriptions", nil
		}
		for _, occurrence := range subscription.Occurrences {
			if occurrence.Pending != nil && occurrence.Pending.Terminal {
				return "own subscriptions", nil
			}
		}
	}
	if s.messageQueue != nil && s.messageQueue.GetStatus(ctx, sessionID).Count > 0 {
		return "queued messages", nil
	}
	return "", nil
}
