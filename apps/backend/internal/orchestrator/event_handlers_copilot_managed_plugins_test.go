package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
)

func TestCopilotManagedPluginsWarningIsQuiet(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-copilot-plugins", "session-copilot-plugins", "")
	eventBus := &recordingEventBus{}
	service := &Service{repo: repo, eventBus: eventBus, logger: testLogger()}
	at := time.Date(2026, 11, 30, 10, 0, 5, 0, time.UTC)
	data := map[string]any{
		streams.AgentEventDataCopilotManagedPluginsWarning: streams.CopilotManagedPluginsWarningType,
	}

	service.handleCopilotManagedPluginsWarning(
		context.Background(), "task-copilot-plugins", "session-copilot-plugins",
		at.Format(time.RFC3339Nano), data,
	)

	session, err := repo.GetTaskSession(context.Background(), "session-copilot-plugins")
	if err != nil {
		t.Fatalf("read session: %v", err)
	}
	if session.CopilotManagedPluginsWarningAt == nil ||
		!session.CopilotManagedPluginsWarningAt.Equal(at) {
		t.Fatalf("warning timestamp = %v, want %v", session.CopilotManagedPluginsWarningAt, at)
	}
	if len(eventBus.events) != 1 {
		t.Fatalf("published events = %+v, want one warning notification", eventBus.events)
	}
	if eventBus.events[0].event.Type != events.SessionCopilotManagedPluginsWarning {
		t.Fatalf("published event type = %q, want %q",
			eventBus.events[0].event.Type, events.SessionCopilotManagedPluginsWarning)
	}

	service.handleCopilotManagedPluginsWarning(
		context.Background(), "task-copilot-plugins", "session-copilot-plugins",
		at.Add(time.Hour).Format(time.RFC3339Nano), data,
	)
	if len(eventBus.events) != 1 {
		t.Fatalf("retry published another notification: %+v", eventBus.events)
	}
	session, err = repo.GetTaskSession(context.Background(), "session-copilot-plugins")
	if err != nil {
		t.Fatalf("read session after retry: %v", err)
	}
	if session.CopilotManagedPluginsWarningAt == nil ||
		!session.CopilotManagedPluginsWarningAt.Equal(at) {
		t.Fatalf("retry changed warning timestamp to %v", session.CopilotManagedPluginsWarningAt)
	}
}

func TestCopilotManagedPluginsWarningDurableFirstProjectionPublishesOnce(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-copilot-durable", "session-copilot-durable", "")
	eventBus := &recordingEventBus{}
	service := &Service{repo: repo, eventBus: eventBus, logger: testLogger()}
	storedAt := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if _, _, err := repo.RecordTaskSessionCopilotManagedPluginsWarning(
		t.Context(), "session-copilot-durable", storedAt,
	); err != nil {
		t.Fatalf("store durable warning marker: %v", err)
	}
	firstAt := time.Date(2026, 11, 30, 10, 0, 5, 0, time.UTC)
	firstData := map[string]any{
		streams.AgentEventDataCopilotManagedPluginsWarning:        streams.CopilotManagedPluginsWarningType,
		streams.AgentEventDataCopilotManagedPluginsWarningFirst:   true,
		streams.AgentEventDataCopilotManagedPluginsWarningFirstAt: firstAt.Format(time.RFC3339Nano),
	}
	service.handleCopilotManagedPluginsWarning(
		t.Context(), "task-copilot-durable", "session-copilot-durable",
		firstAt.Add(time.Minute).Format(time.RFC3339Nano), firstData,
	)
	if len(eventBus.events) != 1 {
		t.Fatalf("first durable projection published %d notifications, want 1", len(eventBus.events))
	}
	if got := eventBus.events[0].event.Data.(map[string]interface{})["copilot_managed_plugins_warning_at"]; got != firstAt.Format(time.RFC3339Nano) {
		t.Fatalf("published warning timestamp = %v, want %v", got, firstAt.Format(time.RFC3339Nano))
	}
	service.handleCopilotManagedPluginsWarning(
		t.Context(), "task-copilot-durable", "session-copilot-durable",
		firstAt.Add(time.Hour).Format(time.RFC3339Nano),
		map[string]any{
			streams.AgentEventDataCopilotManagedPluginsWarning: streams.CopilotManagedPluginsWarningType,
		},
	)
	if len(eventBus.events) != 1 {
		t.Fatalf("durable retry published another notification: %+v", eventBus.events)
	}
}
