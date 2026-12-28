package process

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestLateTerminalKeepsItsSubmissionDuringSuccessorDispatch(t *testing.T) {
	manager := &Manager{deliveryActiveID: "successor"}
	manager.TrackDeliverySubmission("predecessor", 1)
	manager.TrackDeliverySubmission("successor", 2)
	id := manager.deliverySubmissionIDForEvent(adapter.AgentEvent{
		Type: adapter.EventTypeComplete, PromptGeneration: 1,
	})
	if id != "predecessor" {
		t.Fatalf("late terminal submission = %q, want predecessor", id)
	}
	if manager.deliverySubmissionIDForEvent(adapter.AgentEvent{PromptGeneration: 2}) != "successor" {
		t.Fatal("late terminal removed successor association")
	}
}

func TestCurrentRichOutputBindingUsesSuccessorAndKeepsLateAttribution(t *testing.T) {
	manager := newAllToolManager(t, 1<<20)
	manager.cfg.RichOutputPublication = true
	manager.TrackDeliverySubmission("predecessor", 1)
	manager.TrackDeliverySubmission("successor", 2)

	generation, submission, err := manager.RichOutputBinding()
	if err != nil {
		t.Fatal(err)
	}
	if generation != 2 || submission != "successor" {
		t.Fatalf("current rich output binding = %d/%q, want successor generation 2", generation, submission)
	}
	if got := manager.deliverySubmissionIDForEvent(adapter.AgentEvent{
		Type: adapter.EventTypeComplete, PromptGeneration: 1,
	}); got != "predecessor" {
		t.Fatalf("late predecessor terminal submission = %q", got)
	}
	if generation, submission, err = manager.RichOutputBinding(); err != nil || generation != 2 || submission != "successor" {
		t.Fatalf("late predecessor terminal changed current binding to %d/%q, error %v", generation, submission, err)
	}
}

func TestAsyncIdleCompletionDoesNotClaimActiveSubmission(t *testing.T) {
	manager := &Manager{deliveryActiveID: "pending-prompt"}
	manager.TrackDeliverySubmission("pending-prompt", 1)
	for _, eventType := range []string{adapter.EventTypeComplete, adapter.EventTypeError} {
		idle := adapter.AgentEvent{
			Type: eventType,
			Data: map[string]any{"synthetic": true, "synthetic_reason": "async_turn_idle"},
		}
		if got := manager.deliverySubmissionIDForEvent(idle); got != "" {
			t.Fatalf("autonomous %s submission = %q, want no prompt attribution", eventType, got)
		}
	}
	if got := manager.deliverySubmissionIDForEvent(adapter.AgentEvent{
		Type: adapter.EventTypeComplete, PromptGeneration: 1,
	}); got != "pending-prompt" {
		t.Fatalf("prompt completion submission = %q, want pending-prompt", got)
	}
}

func TestScheduledWakeupTerminalDoesNotClaimActiveSubmission(t *testing.T) {
	manager := &Manager{deliveryActiveID: "pending-prompt"}
	manager.TrackDeliverySubmission("pending-prompt", 1)
	for _, eventType := range []string{adapter.EventTypeComplete, adapter.EventTypeError} {
		t.Run(eventType, func(t *testing.T) {
			wakeup := adapter.AgentEvent{
				Type:                 eventType,
				DeliverySubmissionID: "pending-prompt",
				Data: map[string]any{
					streams.AgentEventDataSyntheticReason: streams.SyntheticReasonScheduleWakeup,
				},
			}
			if got := manager.deliverySubmissionIDForEvent(wakeup); got != "" {
				t.Fatalf("scheduled wakeup submission = %q, want no foreground attribution", got)
			}
		})
	}
	if got := manager.deliverySubmissionIDForEvent(adapter.AgentEvent{
		Type: adapter.EventTypeComplete, PromptGeneration: 1,
	}); got != "pending-prompt" {
		t.Fatalf("foreground prompt completion submission = %q, want pending-prompt", got)
	}
}

func TestCopilotManagedPluginsWarningDoesNotClaimSubmission(t *testing.T) {
	manager := &Manager{deliveryActiveID: "active-submission"}
	manager.TrackDeliverySubmission("generation-submission", 42)
	warning := adapter.AgentEvent{
		Type:                 "copilot_managed_plugins_warning",
		PromptGeneration:     42,
		DeliverySubmissionID: "provider-submission",
	}
	if got := manager.deliverySubmissionIDForEvent(warning); got != "" {
		t.Fatalf("managed plugin warning submission = %q, want no prompt attribution", got)
	}
	if got := manager.deliverySubmissionIDForEvent(adapter.AgentEvent{PromptGeneration: 42}); got != "generation-submission" {
		t.Fatalf("managed plugin warning consumed prompt attribution = %q, want generation-submission", got)
	}
}

func TestCodexMCPStartupWarningDoesNotClaimSubmission(t *testing.T) {
	manager := &Manager{deliveryActiveID: "active-submission"}
	manager.TrackDeliverySubmission("generation-submission", 42)
	warning := adapter.AgentEvent{
		Type:                 "mcp_startup_warning",
		PromptGeneration:     42,
		DeliverySubmissionID: "provider-submission",
	}
	if got := manager.deliverySubmissionIDForEvent(warning); got != "" {
		t.Fatalf("startup warning submission = %q, want no prompt attribution", got)
	}
	if got := manager.deliverySubmissionIDForEvent(adapter.AgentEvent{PromptGeneration: 42}); got != "generation-submission" {
		t.Fatalf("startup warning consumed prompt attribution = %q, want generation-submission", got)
	}
}
