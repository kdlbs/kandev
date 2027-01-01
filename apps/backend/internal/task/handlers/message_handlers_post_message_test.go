package handlers

import (
	"context"
	"errors"
	"testing"
)

type postMessageGuidanceOrchestrator struct {
	OrchestratorService
	enabled bool
	err     error
	taskID  string
	session string
}

func (o *postMessageGuidanceOrchestrator) TaskSessionPostMessageGuidance(_ context.Context, taskID, sessionID string) (bool, error) {
	o.taskID, o.session = taskID, sessionID
	return o.enabled, o.err
}

func TestResolvePostMessageGuidanceUsesOrchestratorCapability(t *testing.T) {
	for _, tt := range []struct {
		name string
		orch *postMessageGuidanceOrchestrator
		want bool
	}{
		{name: "offered", orch: &postMessageGuidanceOrchestrator{enabled: true}, want: true},
		{name: "not offered", orch: &postMessageGuidanceOrchestrator{}, want: false},
		{name: "resolver error", orch: &postMessageGuidanceOrchestrator{enabled: true, err: errors.New("denied")}, want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := &MessageHandlers{orchestrator: tt.orch, logger: newTestLogger(t)}
			if got := h.resolvePostMessageGuidance(context.Background(), "task", "session"); got != tt.want {
				t.Fatalf("resolvePostMessageGuidance = %v, want %v", got, tt.want)
			}
			if tt.orch.taskID != "task" || tt.orch.session != "session" {
				t.Fatalf("resolver got %q/%q, want task/session", tt.orch.taskID, tt.orch.session)
			}
		})
	}
	if (&MessageHandlers{}).resolvePostMessageGuidance(context.Background(), "task", "session") {
		t.Fatal("handlers without a resolver must not offer post-message guidance")
	}
}
