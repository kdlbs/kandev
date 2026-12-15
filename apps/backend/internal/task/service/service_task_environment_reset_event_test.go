package service

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/events"
)

func TestResetEnvironmentPublishesResetForDetachedSessions(t *testing.T) {
	svc, _ := seedIdleSessionForReset(t)
	svc.SetExecutionStopper(newRecordingTaskExecutionStopper())
	eventBus, ok := svc.eventBus.(*MockEventBus)
	if !ok {
		t.Fatalf("event bus is %T, want *MockEventBus", svc.eventBus)
	}
	eventBus.ClearEvents()

	if err := svc.ResetTaskEnvironment(context.Background(), resetPromptTaskID, ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment(): %v", err)
	}

	var payload map[string]any
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.SessionEnvironmentReset {
			payload, _ = event.Data.(map[string]any)
		}
	}
	if payload == nil {
		t.Fatalf("no %s event published", events.SessionEnvironmentReset)
	}
	if payload["task_id"] != resetPromptTaskID || payload["environment_id"] != resetPromptEnvID {
		t.Fatalf("payload = %#v, want task %q and environment %q", payload, resetPromptTaskID, resetPromptEnvID)
	}
	sessionIDs, _ := payload["session_ids"].([]string)
	if len(sessionIDs) != 1 || sessionIDs[0] != resetPromptSessionID {
		t.Fatalf("session_ids = %#v, want [%q]", payload["session_ids"], resetPromptSessionID)
	}
}
