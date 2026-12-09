package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
)

func TestCopilotSkillBudgetWarningIsQuiet(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-skill-budget", "session-skill-budget", "")
	eventBus := &recordingEventBus{}
	service := &Service{repo: repo, eventBus: eventBus, logger: testLogger()}
	at := time.Date(2026, 12, 9, 10, 0, 5, 0, time.UTC)
	first := map[string]any{
		streams.AgentEventDataCopilotSkillBudgetWarningText: "4 of 4 skills exceeded the 100-character budget.",
	}

	service.handleCopilotSkillBudgetWarning(
		context.Background(), "task-skill-budget", "session-skill-budget",
		at.Format(time.RFC3339Nano), first,
	)
	session, err := repo.GetTaskSession(context.Background(), "session-skill-budget")
	if err != nil {
		t.Fatalf("read session: %v", err)
	}
	if session.CopilotSkillBudgetWarningAt == nil ||
		!session.CopilotSkillBudgetWarningAt.Equal(at) ||
		session.CopilotSkillBudgetWarningText != first[streams.AgentEventDataCopilotSkillBudgetWarningText] ||
		session.CopilotSkillBudgetWarningRevision != 0 {
		t.Fatalf("warning snapshot = (%v, %q, %d), want (%v, first text, 0)",
			session.CopilotSkillBudgetWarningAt, session.CopilotSkillBudgetWarningText,
			session.CopilotSkillBudgetWarningRevision, at)
	}
	if len(eventBus.events) != 1 || eventBus.events[0].event.Type != events.SessionCopilotSkillBudgetWarning {
		t.Fatalf("published events = %+v, want one skill budget notification", eventBus.events)
	}
	published := eventBus.events[0].event.Data.(map[string]interface{})
	if published["copilot_skill_budget_warning_at"] != at.Format(time.RFC3339Nano) ||
		published["copilot_skill_budget_warning_text"] != first[streams.AgentEventDataCopilotSkillBudgetWarningText] ||
		published["copilot_skill_budget_warning_revision"] != int64(0) {
		t.Fatalf("published warning = %+v", published)
	}

	// An identical report is quiet and keeps the first timestamp.
	service.handleCopilotSkillBudgetWarning(
		context.Background(), "task-skill-budget", "session-skill-budget",
		at.Add(time.Hour).Format(time.RFC3339Nano), first,
	)
	if len(eventBus.events) != 1 {
		t.Fatalf("repeat published another notification: %+v", eventBus.events)
	}

	// Different details update the same row and advance the revision.
	changed := map[string]any{
		streams.AgentEventDataCopilotSkillBudgetWarningText: "3 of 4 skills exceeded the 450-character budget.",
	}
	service.handleCopilotSkillBudgetWarning(
		context.Background(), "task-skill-budget", "session-skill-budget",
		at.Add(2*time.Hour).Format(time.RFC3339Nano), changed,
	)
	if len(eventBus.events) != 2 {
		t.Fatalf("changed report published %d notifications, want 2", len(eventBus.events))
	}
	published = eventBus.events[1].event.Data.(map[string]interface{})
	if published["copilot_skill_budget_warning_at"] != at.Format(time.RFC3339Nano) ||
		published["copilot_skill_budget_warning_revision"] != int64(1) {
		t.Fatalf("changed warning publication = %+v", published)
	}
}

func TestCopilotSkillBudgetWarningDurableProjectionPublishesOnlyChanges(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-skill-durable", "session-skill-durable", "")
	eventBus := &recordingEventBus{}
	service := &Service{repo: repo, eventBus: eventBus, logger: testLogger()}
	storedAt := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	firstText := "4 of 4 skills exceeded the 100-character budget."
	if _, err := repo.RecordTaskSessionCopilotSkillBudgetWarning(
		t.Context(), "session-skill-durable", storedAt, firstText,
	); err != nil {
		t.Fatalf("store durable warning marker: %v", err)
	}
	firstAt := time.Date(2026, 12, 9, 10, 0, 5, 0, time.UTC)
	firstData := map[string]any{
		streams.AgentEventDataCopilotSkillBudgetWarningText:      firstText,
		streams.AgentEventDataCopilotSkillBudgetWarningProjected: true,
		streams.AgentEventDataCopilotSkillBudgetWarningChanged:   true,
		streams.AgentEventDataCopilotSkillBudgetWarningAt:        firstAt.Format(time.RFC3339Nano),
		streams.AgentEventDataCopilotSkillBudgetWarningRevision:  int64(0),
	}
	service.handleCopilotSkillBudgetWarning(
		t.Context(), "task-skill-durable", "session-skill-durable",
		firstAt.Add(time.Minute).Format(time.RFC3339Nano), firstData,
	)
	if len(eventBus.events) != 1 {
		t.Fatalf("first durable projection published %d notifications, want 1", len(eventBus.events))
	}
	unchanged := map[string]any{
		streams.AgentEventDataCopilotSkillBudgetWarningText:      firstText,
		streams.AgentEventDataCopilotSkillBudgetWarningProjected: true,
		streams.AgentEventDataCopilotSkillBudgetWarningChanged:   false,
	}
	service.handleCopilotSkillBudgetWarning(
		t.Context(), "task-skill-durable", "session-skill-durable",
		firstAt.Add(time.Hour).Format(time.RFC3339Nano), unchanged,
	)
	if len(eventBus.events) != 1 {
		t.Fatalf("unchanged durable projection published another notification: %+v", eventBus.events)
	}
}
