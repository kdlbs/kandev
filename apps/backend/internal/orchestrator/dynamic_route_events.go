package orchestrator

import (
	"context"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

type sessionRouteCapabilitiesReader interface {
	GetModelStateForSession(string) *agentruntime.CachedModelState
	GetModeStateForSession(string) *agentruntime.CachedModeState
	GetAvailableCommandsForSession(string) []streams.AvailableCommand
}

type sessionRouteEventOptions struct {
	EventType               string
	Subject                 func(string) string
	PriorExecutionProfileID string
	Reason                  string
	ErrorCode               string
	ErrorClass              string
	Deadline                *time.Time
	PendingOutcome          string
	DownstreamAction        string
	AvailableActions        []string
	IncludeCapabilities     bool
}

func (s *Service) publishSessionRouteEvent(
	ctx context.Context,
	session *models.TaskSession,
	opts sessionRouteEventOptions,
) {
	if s.eventBus == nil || session == nil || opts.EventType == "" {
		return
	}
	payload := s.sessionRouteEventPayload(ctx, session, opts)
	subject := events.SessionRouteChanged + "." + session.ID
	if opts.Subject != nil {
		subject = opts.Subject(session.ID)
	}
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(opts.EventType, "orchestrator", payload))
}

func (s *Service) sessionRouteEventPayload(
	ctx context.Context,
	session *models.TaskSession,
	opts sessionRouteEventOptions,
) map[string]any {
	provider, model := "", ""
	if s.profileExecutionResolver != nil {
		provider, model = s.profileExecutionResolver.ProfileLabels(ctx, session.ExecutionProfileID)
	}
	reason := firstNonEmpty(opts.Reason, session.RouteReason, "candidate_order")
	payload := map[string]any{
		"session_id":           session.ID,
		"task_id":              session.TaskID,
		"route_generation":     session.RouteGeneration,
		"execution_profile_id": session.ExecutionProfileID,
		"route_state":          session.RouteState,
		"provider":             provider,
		"model":                model,
		"reason":               reason,
		"timestamp":            time.Now().UTC().Format(time.RFC3339Nano),
	}
	if opts.PriorExecutionProfileID != "" {
		payload["prior_execution_profile_id"] = opts.PriorExecutionProfileID
	}
	addSessionRouteEventDetails(payload, session, opts)
	if opts.IncludeCapabilities {
		payload["capabilities"] = s.sessionRouteCapabilities(session.ID, payload["model"])
	}
	return payload
}

func addSessionRouteEventDetails(
	payload map[string]any,
	session *models.TaskSession,
	opts sessionRouteEventOptions,
) {
	if code := firstNonEmpty(opts.ErrorCode, session.RouteErrorCode); code != "" {
		payload["error_code"] = code
	}
	if class := firstNonEmpty(opts.ErrorClass, session.RouteErrorClass); class != "" {
		payload["error_class"] = class
	}
	deadline := opts.Deadline
	if deadline == nil {
		deadline = session.RouteDeadline
	}
	if deadline != nil && !deadline.IsZero() {
		payload["deadline"] = deadline.UTC().Format(time.RFC3339Nano)
	}
	if pending := firstNonEmpty(opts.PendingOutcome, session.RoutePendingOutcome); pending != "" {
		payload["pending_outcome"] = pending
	}
	if opts.DownstreamAction != "" {
		payload["downstream_action"] = opts.DownstreamAction
	}
	if len(opts.AvailableActions) > 0 {
		payload["available_actions"] = opts.AvailableActions
	}
}

func (s *Service) sessionRouteCapabilities(sessionID string, fallbackModel any) map[string]any {
	capabilities := map[string]any{
		"models":          []any{},
		"current_model":   fallbackModel,
		"modes":           []any{},
		"config_options":  []any{},
		"custom_commands": []any{},
	}
	reader, ok := s.agentManager.(sessionRouteCapabilitiesReader)
	if !ok || sessionID == "" {
		return capabilities
	}
	if model := reader.GetModelStateForSession(sessionID); model != nil {
		if model.Models != nil {
			capabilities["models"] = model.Models
		}
		if model.CurrentModelID != "" {
			capabilities["current_model"] = model.CurrentModelID
			capabilities["current_model_id"] = model.CurrentModelID
		}
		if model.ConfigOptions != nil {
			capabilities["config_options"] = model.ConfigOptions
		}
	}
	if mode := reader.GetModeStateForSession(sessionID); mode != nil {
		if mode.AvailableModes != nil {
			capabilities["modes"] = mode.AvailableModes
		}
		capabilities["current_mode_id"] = mode.CurrentModeID
	}
	if commands := reader.GetAvailableCommandsForSession(sessionID); len(commands) > 0 {
		capabilities["custom_commands"] = commands
	}
	return capabilities
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func routeWaitingActions(session *models.TaskSession) []string {
	if session == nil {
		return nil
	}
	switch session.RouteState {
	case dynamicRouteStatusWaiting, "waiting_for_reset", routeStatusRetryWait, dynamicRouteStatusRetrying:
		return []string{"retry", "skip", "cancel_wait", "stop"}
	case "action_required":
		return []string{"retry", "skip", "stop"}
	default:
		return nil
	}
}

func (s *Service) publishRouteWaitingEvent(ctx context.Context, session *models.TaskSession) {
	if session == nil {
		return
	}
	s.publishSessionRouteEvent(ctx, session, sessionRouteEventOptions{
		EventType:        events.SessionRouteWaiting,
		Subject:          events.BuildSessionRouteWaitingSubject,
		AvailableActions: routeWaitingActions(session),
	})
}
