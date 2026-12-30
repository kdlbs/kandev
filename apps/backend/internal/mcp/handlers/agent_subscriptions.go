package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/kandev/kandev/internal/mcp/scope"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const (
	subscriptionErrorInvalidArgument  = "invalid_argument"
	subscriptionErrorNoSession        = "no_session"
	subscriptionErrorNotFound         = "not_found"
	subscriptionErrorSelfTarget       = "self_target"
	subscriptionErrorTargetEnded      = "target_ended"
	subscriptionErrorUnsupportedEvent = "unsupported_event"
	subscriptionErrorWouldNeverSettle = "would_never_settle"
	subscriptionErrorLimitReached     = "limit_reached"
	subscriptionErrorUnavailable      = "unavailable"
)

var subscriptionEvents = []string{"failed", "needs_input", "settled"}

type AgentSubscriptionMCPService interface {
	AdmitAgentSubscription(context.Context, *models.AgentSubscription) (*models.AgentSubscription, bool, error)
	AdmitAgentSubscriptionWithState(
		context.Context,
		*models.AgentSubscription,
	) (*models.AgentSubscription, bool, string, string, error)
	GetAgentSubscription(context.Context, string) (*models.AgentSubscription, error)
	ListAgentSubscriptionsBySession(context.Context, string) ([]*models.AgentSubscription, error)
	EndAgentSubscription(
		context.Context,
		string,
		models.AgentSubscriptionEndReason,
	) (*models.AgentSubscription, bool, error)
	AgentSubscriptionCurrentState(
		context.Context,
		models.AgentSubscriptionTargetKind,
		string,
		string,
	) (string, string, error)
}

func (h *Handlers) handleSubscribeAgent(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	request, response, err := parseSubscriptionRequest(msg)
	if response != nil || err != nil {
		return response, err
	}
	return h.admitSubscriptionRequest(ctx, msg, request)
}

type subscriptionRequest struct {
	kind   models.AgentSubscriptionTargetKind
	target string
	events []string
	mode   models.AgentSubscriptionMode
}

func parseSubscriptionRequest(msg *ws.Message) (*subscriptionRequest, *ws.Message, error) {
	fields, err := subscriptionPayload(msg, "target", "events", "mode")
	if err != nil {
		response, responseErr := subscriptionToolError(msg, subscriptionErrorInvalidArgument, err.Error())
		return nil, response, responseErr
	}
	target, err := requiredSubscriptionString(fields, "target")
	if err != nil {
		response, responseErr := subscriptionToolError(msg, subscriptionErrorInvalidArgument, err.Error())
		return nil, response, responseErr
	}
	kind, targetID, err := parseSubscriptionTarget(target)
	if err != nil {
		response, responseErr := subscriptionToolError(msg, subscriptionErrorInvalidArgument, err.Error())
		return nil, response, responseErr
	}
	events, err := parseSubscriptionEvents(fields["events"])
	if err != nil {
		code := subscriptionErrorInvalidArgument
		if errors.Is(err, errUnsupportedSubscriptionEvent) {
			code = subscriptionErrorUnsupportedEvent
			response, responseErr := subscriptionToolError(msg, code, subscriptionEventsMessage())
			return nil, response, responseErr
		}
		response, responseErr := subscriptionToolError(msg, code, err.Error())
		return nil, response, responseErr
	}
	mode := models.AgentSubscriptionMode("")
	if raw, ok := fields["mode"]; ok {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || (value != "observe" && value != "wait") {
			response, responseErr := subscriptionToolError(msg, subscriptionErrorInvalidArgument, "mode must be observe or wait")
			return nil, response, responseErr
		}
		mode = models.AgentSubscriptionMode(value)
	}
	return &subscriptionRequest{kind: kind, target: targetID, events: events, mode: mode}, nil, nil
}

func (h *Handlers) admitSubscriptionRequest(
	ctx context.Context,
	msg *ws.Message,
	request *subscriptionRequest,
) (*ws.Message, error) {
	principal, response, err := h.subscriptionPrincipal(ctx, msg)
	if response != nil || err != nil {
		return response, err
	}
	if h.agentSubscriptions == nil || h.taskSvc == nil {
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
	if request.kind == models.AgentSubscriptionTargetSession && request.target == principal.CallerSessionID {
		return subscriptionToolError(msg, subscriptionErrorSelfTarget, "A session cannot subscribe to itself.")
	}
	targetTask, targetSession, response, err := h.resolveSubscriptionTarget(
		ctx, msg, principal, request.kind, request.target,
	)
	if response != nil || err != nil {
		return response, err
	}
	candidate := &models.AgentSubscription{
		WorkspaceID:         principal.WorkspaceID,
		SubscriberTaskID:    principal.CallerTaskID,
		SubscriberSessionID: principal.CallerSessionID,
		TargetKind:          request.kind,
		TargetKey:           string(request.kind) + ":" + request.target,
		TargetTaskID:        targetTask.ID,
		Events:              request.events,
		Mode:                request.mode,
		TargetLabel:         subscriptionTargetLabel(request.kind, targetTask, targetSession),
	}
	if targetSession != nil {
		candidate.TargetSessionID = targetSession.ID
	}
	subscription, created, state, detail, err := h.agentSubscriptions.AdmitAgentSubscriptionWithState(
		ctx, candidate,
	)
	if err != nil {
		return subscriptionAdmissionError(msg, err)
	}
	if subscription == nil {
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
	payload := map[string]any{
		"id":      subscription.ID,
		"label":   boundedSubscriptionText(subscription.TargetLabel, 100),
		"events":  subscription.Events,
		"state":   state,
		"created": created,
		"mode":    subscription.Mode,
	}
	if detail = boundedSubscriptionText(detail, 200); detail != "" {
		payload["detail"] = detail
	}
	return boundedSubscriptionResponse(msg, payload, 400)
}

func (h *Handlers) handleUnsubscribeAgent(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	fields, err := subscriptionPayload(msg, "subscription_id")
	if err != nil {
		return subscriptionToolError(msg, subscriptionErrorInvalidArgument, err.Error())
	}
	subscriptionID, err := requiredSubscriptionString(fields, "subscription_id")
	if err != nil || len(subscriptionID) > 128 {
		return subscriptionToolError(msg, subscriptionErrorInvalidArgument, "subscription_id must be a non-empty ID.")
	}
	principal, response, err := h.subscriptionPrincipal(ctx, msg)
	if response != nil || err != nil {
		return response, err
	}
	if h.agentSubscriptions == nil {
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
	subscription, err := h.agentSubscriptions.GetAgentSubscription(ctx, subscriptionID)
	if err != nil {
		if !subscriptionNotFound(err) {
			return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
		}
		return subscriptionToolError(msg, subscriptionErrorNotFound, "Subscription not found.")
	}
	if subscription == nil || subscription.SubscriberSessionID != principal.CallerSessionID {
		return subscriptionToolError(msg, subscriptionErrorNotFound, "Subscription not found.")
	}
	_, ended, err := h.agentSubscriptions.EndAgentSubscription(
		ctx, subscriptionID, models.AgentSubscriptionEndUnsubscribed,
	)
	if err != nil {
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
	return boundedSubscriptionResponse(msg, map[string]any{"id": subscriptionID, "ended": ended}, 400)
}

func (h *Handlers) handleListAgentSubscriptions(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	_, err := subscriptionPayload(msg)
	if err != nil {
		return subscriptionToolError(msg, subscriptionErrorInvalidArgument, err.Error())
	}
	principal, response, err := h.subscriptionPrincipal(ctx, msg)
	if response != nil || err != nil {
		return response, err
	}
	if h.agentSubscriptions == nil {
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
	rows, err := h.agentSubscriptions.ListAgentSubscriptionsBySession(ctx, principal.CallerSessionID)
	if err != nil {
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row == nil || row.Status != models.AgentSubscriptionStatusActive {
			continue
		}
		items = append(items, agentSubscriptionListItem(row))
	}
	payload := map[string]any{"subscriptions": items}
	return ws.NewResponse(msg.ID, msg.Action, payload)
}

func (h *Handlers) subscriptionPrincipal(
	ctx context.Context,
	msg *ws.Message,
) (scope.Principal, *ws.Message, error) {
	principal, ok := scope.PrincipalFromContext(ctx)
	if !ok || strings.TrimSpace(principal.WorkspaceID) == "" {
		response, err := subscriptionToolError(msg, subscriptionErrorNoSession, "This tool requires a task session.")
		return scope.Principal{}, response, err
	}
	return principal, nil, nil
}

func (h *Handlers) resolveSubscriptionTarget(
	ctx context.Context,
	msg *ws.Message,
	principal scope.Principal,
	kind models.AgentSubscriptionTargetKind,
	targetID string,
) (*models.Task, *models.TaskSession, *ws.Message, error) {
	if kind == models.AgentSubscriptionTargetTask {
		task, err := h.taskSvc.GetTask(ctx, targetID)
		if err != nil || task == nil || task.WorkspaceID != principal.WorkspaceID {
			response, responseErr := subscriptionTargetReadError(msg, err)
			return nil, nil, response, responseErr
		}
		if task.ArchivedAt != nil {
			response, responseErr := subscriptionToolError(msg, subscriptionErrorTargetEnded, "Target task has ended: archived.")
			return nil, nil, response, responseErr
		}
		return task, nil, nil, nil
	}
	session, err := h.taskSvc.GetTaskSession(ctx, targetID)
	if err != nil || session == nil {
		response, responseErr := subscriptionTargetReadError(msg, err)
		return nil, nil, response, responseErr
	}
	task, taskErr := h.taskSvc.GetTask(ctx, session.TaskID)
	if taskErr != nil || task == nil || task.WorkspaceID != principal.WorkspaceID {
		response, responseErr := subscriptionTargetReadError(msg, taskErr)
		return nil, nil, response, responseErr
	}
	if task.ArchivedAt != nil {
		response, responseErr := subscriptionToolError(msg, subscriptionErrorTargetEnded, "Target task has ended: archived.")
		return nil, nil, response, responseErr
	}
	switch session.State {
	case models.TaskSessionStateCompleted, models.TaskSessionStateCancelled:
		endState := strings.ToLower(string(session.State))
		response, responseErr := subscriptionToolError(
			msg, subscriptionErrorTargetEnded, "Target session has ended: "+endState+".",
		)
		return nil, nil, response, responseErr
	}
	return task, session, nil, nil
}

func subscriptionTargetReadError(msg *ws.Message, err error) (*ws.Message, error) {
	if err == nil || subscriptionNotFound(err) || errors.Is(err, service.ErrForbidden) {
		return subscriptionToolError(msg, subscriptionErrorNotFound, "Target not found.")
	}
	return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
}

func subscriptionNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows) ||
		errors.Is(err, repoerrors.ErrTaskNotFound) ||
		errors.Is(err, models.ErrTaskSessionNotFound)
}

func subscriptionTargetLabel(
	kind models.AgentSubscriptionTargetKind,
	task *models.Task,
	session *models.TaskSession,
) string {
	taskTitle := boundedSubscriptionText(task.Title, 60)
	if taskTitle == "" {
		taskTitle = boundedSubscriptionText(task.ID, 24)
	}
	if kind == models.AgentSubscriptionTargetTask {
		return "Task " + fmt.Sprintf("%q", taskTitle)
	}
	sessionName := boundedSubscriptionText(session.Name, 60)
	if sessionName == "" {
		sessionName = boundedSubscriptionText(session.ID, 24)
	}
	return "Session " + fmt.Sprintf("%q", sessionName) + " in task " + fmt.Sprintf("%q", taskTitle)
}

func parseSubscriptionTarget(target string) (models.AgentSubscriptionTargetKind, string, error) {
	prefix, value, found := strings.Cut(target, ":")
	if !found || value == "" || strings.TrimSpace(target) != target {
		return "", "", errors.New("target must use session:<id> or task:<id>")
	}
	if prefix == "session" || prefix == "task" {
		if !validSubscriptionTargetID(value) {
			return "", "", errors.New("target ID is invalid")
		}
		if prefix == "session" {
			return models.AgentSubscriptionTargetSession, value, nil
		}
		return models.AgentSubscriptionTargetTask, value, nil
	}
	if strings.HasPrefix(target, "https://") {
		return "", "", errors.New("change-request subscriptions are not available yet")
	}
	return "", "", errors.New("target must use session:<id> or task:<id>")
}

func validSubscriptionTargetID(value string) bool {
	if value == "" || len(value) > 128 || strings.TrimSpace(value) != value {
		return false
	}
	for _, char := range value {
		if unicode.IsControl(char) || unicode.IsSpace(char) || char == ':' {
			return false
		}
	}
	return true
}

var errUnsupportedSubscriptionEvent = errors.New("unsupported subscription event")

func parseSubscriptionEvents(raw json.RawMessage) ([]string, error) {
	var events []string
	if len(raw) == 0 || json.Unmarshal(raw, &events) != nil || len(events) == 0 {
		return nil, errors.New("events must be a non-empty array of strings")
	}
	seen := make(map[string]struct{}, len(events))
	normalized := make([]string, 0, len(events))
	for _, event := range events {
		if event == "" || strings.TrimSpace(event) != event {
			return nil, errors.New("events must contain non-empty event names")
		}
		if !containsString(subscriptionEvents, event) {
			return nil, errUnsupportedSubscriptionEvent
		}
		if _, exists := seen[event]; exists {
			continue
		}
		seen[event] = struct{}{}
		normalized = append(normalized, event)
	}
	sort.Strings(normalized)
	return normalized, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func subscriptionEventsMessage() string {
	return "Event is unsupported for this target. Valid events: failed, needs_input, settled."
}

func subscriptionPayload(msg *ws.Message, allowed ...string) (map[string]json.RawMessage, error) {
	fields := make(map[string]json.RawMessage)
	if len(msg.Payload) == 0 || json.Unmarshal(msg.Payload, &fields) != nil || fields == nil {
		return nil, errors.New("arguments must be a JSON object")
	}
	known := make(map[string]struct{}, len(allowed))
	for _, field := range allowed {
		known[field] = struct{}{}
	}
	for field := range fields {
		if _, ok := known[field]; !ok {
			return nil, fmt.Errorf("unknown argument %q", boundedSubscriptionText(field, 40))
		}
	}
	return fields, nil
}

func requiredSubscriptionString(fields map[string]json.RawMessage, key string) (string, error) {
	raw, ok := fields[key]
	if !ok || strings.TrimSpace(string(raw)) == "null" {
		return "", fmt.Errorf("%s is required", key)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s must be a non-empty string", key)
	}
	return value, nil
}

func subscriptionAdmissionError(msg *ws.Message, err error) (*ws.Message, error) {
	switch {
	case errors.Is(err, repoerrors.ErrAgentSubscriptionTargetUnavailable):
		return subscriptionToolError(msg, subscriptionErrorTargetEnded, "Subscription target or caller is no longer available.")
	case errors.Is(err, repoerrors.ErrAgentSubscriptionLimit):
		return subscriptionToolError(msg, subscriptionErrorLimitReached, "A session can have at most 20 active subscriptions.")
	case errors.Is(err, repoerrors.ErrAgentSubscriptionWouldNeverSettle):
		return subscriptionToolError(msg, subscriptionErrorWouldNeverSettle, "This wait would create a dependency cycle.")
	default:
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
}

func subscriptionToolError(msg *ws.Message, code, message string) (*ws.Message, error) {
	message = boundedSubscriptionText(message, 160)
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, message, map[string]any{
		"error": code, "message": message,
	})
}

func subscriptionUnavailableMessage() string {
	return "Subscription service is temporarily unavailable. Retry later."
}

func boundedSubscriptionResponse(msg *ws.Message, payload map[string]any, maxBytes int) (*ws.Message, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
	}
	for len(data) > maxBytes {
		if detail, ok := payload["detail"].(string); ok && detail != "" {
			payload["detail"] = trimSubscriptionText(detail, max(0, len([]rune(detail))-8))
			if payload["detail"] == "" {
				delete(payload, "detail")
			}
		} else if label, ok := payload["label"].(string); ok && label != "" {
			payload["label"] = trimSubscriptionText(label, max(0, len([]rune(label))-8))
		} else {
			return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
		}
		data, err = json.Marshal(payload)
		if err != nil {
			return subscriptionToolError(msg, subscriptionErrorUnavailable, subscriptionUnavailableMessage())
		}
	}
	return ws.NewResponse(msg.ID, msg.Action, json.RawMessage(data))
}

func boundedSubscriptionText(value string, maxRunes int) string {
	var clean strings.Builder
	for _, char := range value {
		if unicode.IsControl(char) {
			continue
		}
		clean.WriteRune(char)
	}
	return trimSubscriptionText(clean.String(), maxRunes)
}

func trimSubscriptionText(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-1]) + "…"
}

func agentSubscriptionListItem(subscription *models.AgentSubscription) map[string]any {
	item := map[string]any{
		"id":     boundedSubscriptionText(subscription.ID, 64),
		"target": boundedSubscriptionText(agentSubscriptionTarget(subscription), 64),
		"label":  boundedSubscriptionText(subscription.TargetLabel, 60),
		"events": subscription.Events,
		"mode":   subscription.Mode,
	}
	if subscription.LastEvent != "" {
		item["last"] = subscription.LastEvent
	}
	if subscription.LastWakeAt != nil {
		item["last_at"] = subscription.LastWakeAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if subscriptionPending(subscription) {
		item["pending"] = true
	}
	return item
}

func agentSubscriptionTarget(subscription *models.AgentSubscription) string {
	switch subscription.TargetKind {
	case models.AgentSubscriptionTargetSession:
		return "session:" + subscription.TargetSessionID
	case models.AgentSubscriptionTargetTask:
		return "task:" + subscription.TargetTaskID
	case models.AgentSubscriptionTargetChangeRequest:
		if subscription.TargetURL != "" {
			return subscription.TargetURL
		}
	}
	return subscription.TargetKey
}

func subscriptionPending(subscription *models.AgentSubscription) bool {
	for _, occurrence := range subscription.Occurrences {
		if occurrence.Pending != nil && occurrence.Pending.State == models.AgentSubscriptionPendingStatePending {
			return true
		}
	}
	return false
}
