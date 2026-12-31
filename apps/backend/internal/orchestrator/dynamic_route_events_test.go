package orchestrator

import (
	"context"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
)

func TestPublishSessionRouteEventUsesNamedSubjectAndSafePayload(t *testing.T) {
	eb := &recordingEventBus{}
	svc := &Service{eventBus: eb}
	deadline := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	session := &models.TaskSession{
		ID: "session-route", TaskID: "task-route",
		ExecutionProfileID: "candidate-b", RouteGeneration: 4,
		RouteState: "action_required", RouteReason: "quota_limited",
		RouteErrorCode: "quota_limited", RouteErrorClass: "hard",
		RouteDeadline: &deadline, RoutePendingOutcome: "skip",
	}
	svc.publishSessionRouteEvent(context.Background(), session, sessionRouteEventOptions{
		EventType:               events.SessionRouteWaiting,
		Subject:                 events.BuildSessionRouteWaitingSubject,
		PriorExecutionProfileID: "candidate-a",
		AvailableActions:        routeWaitingActions(session),
	})
	if len(eb.events) != 1 {
		t.Fatalf("published events = %d, want 1", len(eb.events))
	}
	if eb.events[0].subject != "session.route_waiting.session-route" {
		t.Fatalf("subject = %q", eb.events[0].subject)
	}
	payload, ok := eb.events[0].event.Data.(map[string]any)
	if !ok {
		t.Fatalf("payload type = %T", eb.events[0].event.Data)
	}
	if payload["route_generation"] != int64(4) || payload["route_state"] != "action_required" ||
		payload["reason"] != "quota_limited" || payload["prior_execution_profile_id"] != "candidate-a" {
		t.Fatalf("payload = %#v", payload)
	}
	if payload["deadline"] != deadline.Format(time.RFC3339Nano) {
		t.Fatalf("deadline = %#v", payload["deadline"])
	}
	actions, ok := payload["available_actions"].([]string)
	if !ok || len(actions) == 0 || actions[0] != "retry" {
		t.Fatalf("actions = %#v", payload["available_actions"])
	}
}

func TestPublishCapabilitiesReplacedCarriesReplacementEnvelope(t *testing.T) {
	eb := &recordingEventBus{}
	manager := &mockAgentManager{
		modelState: &agentruntime.CachedModelState{
			CurrentModelID: "model-b",
			Models:         []streams.SessionModelInfo{{ModelID: "model-b", Name: "Model B"}},
			ConfigOptions:  []streams.ConfigOption{{ID: "speed", Name: "Speed", CurrentValue: "fast"}},
		},
		modeState: &agentruntime.CachedModeState{
			CurrentModeID:  "plan",
			AvailableModes: []streams.SessionModeInfo{{ID: "plan", Name: "Plan"}},
		},
		availableCommands: []streams.AvailableCommand{{Name: "review", Description: "Review the diff"}},
	}
	svc := &Service{eventBus: eb, agentManager: manager}
	session := &models.TaskSession{ID: "session-cap", TaskID: "task-cap", ExecutionProfileID: "candidate-b", RouteGeneration: 2, RouteState: "active"}
	svc.publishSessionRouteEvent(context.Background(), session, sessionRouteEventOptions{
		EventType:           events.SessionCapabilitiesReplaced,
		Subject:             events.BuildSessionCapabilitiesReplacedSubject,
		IncludeCapabilities: true,
	})
	if len(eb.events) != 1 || eb.events[0].subject != "session.capabilities_replaced.session-cap" {
		t.Fatalf("events = %#v", eb.events)
	}
	payload := eb.events[0].event.Data.(map[string]any)
	caps, ok := payload["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities missing: %#v", payload)
	}
	if caps["current_model_id"] != "model-b" || caps["current_model"] != "model-b" ||
		caps["current_mode_id"] != "plan" {
		t.Fatalf("capabilities = %#v", caps)
	}
	models, ok := caps["models"].([]streams.SessionModelInfo)
	if !ok || len(models) != 1 || models[0].ModelID != "model-b" {
		t.Fatalf("models = %#v", caps["models"])
	}
	options, ok := caps["config_options"].([]streams.ConfigOption)
	if !ok || len(options) != 1 || options[0].ID != "speed" {
		t.Fatalf("config_options = %#v", caps["config_options"])
	}
	modes, ok := caps["modes"].([]streams.SessionModeInfo)
	if !ok || len(modes) != 1 || modes[0].ID != "plan" {
		t.Fatalf("modes = %#v", caps["modes"])
	}
	commands, ok := caps["custom_commands"].([]streams.AvailableCommand)
	if !ok || len(commands) != 1 || commands[0].Name != "review" {
		t.Fatalf("custom_commands = %#v", caps["custom_commands"])
	}
}
