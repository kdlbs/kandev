package lifecycle

import (
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestUnnumberedDeliveryCancellationCannotCompleteSuccessor(t *testing.T) {
	manager, bus := createTestManagerWithTracking()
	execution := createTestExecution("execution", "task", "session")
	execution.promptGeneration = 2
	execution.setDeliverySubmissionID("successor")
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	if manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type: "complete", DeliverySubmissionID: "cancelled-predecessor",
		Data: map[string]any{"stop_reason": "cancelled"},
	}) {
		t.Fatal("predecessor cancellation completed the successor")
	}
	if execution.Status != v1.AgentStatusRunning || execution.deliverySubmissionIDSnapshot() != "successor" {
		t.Fatalf("successor changed: status=%s submission=%s", execution.Status, execution.deliverySubmissionIDSnapshot())
	}
	if len(bus.PublishedEvents) != 0 || len(execution.promptDoneCh) != 0 {
		t.Fatal("predecessor cancellation published or signalled completion")
	}
}

func TestUnnumberedDeliveryCancellationClaimsOnlyItsActiveGeneration(t *testing.T) {
	manager, _ := createTestManagerWithTracking()
	execution := createTestExecution("execution", "task", "session")
	execution.promptGeneration = 2
	execution.setDeliverySubmissionID("active")
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	event := &agentctl.AgentEvent{
		Type: "complete", DeliverySubmissionID: "active",
		Data: map[string]any{"stop_reason": "cancelled"},
	}
	if !manager.handleCompleteEvent(execution, event) {
		t.Fatal("active cancellation was ignored")
	}
	if event.PromptGeneration != 2 || execution.Status != v1.AgentStatusReady || execution.deliverySubmissionIDSnapshot() != "" {
		t.Fatalf("active cancellation not fenced: generation=%d status=%s submission=%s", event.PromptGeneration, execution.Status, execution.deliverySubmissionIDSnapshot())
	}
	if manager.handleCompleteEvent(execution, event) {
		t.Fatal("duplicate cancellation was applied twice")
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4
// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.5
func TestUnnumberedCancelledEndCannotCompleteSuccessor(t *testing.T) {
	lateEnd := func() *agentctl.AgentEvent {
		return &agentctl.AgentEvent{
			Type: "complete", DeliveryStreamID: "stream", DeliverySequence: 9,
			Data: map[string]any{
				"stop_reason": "cancelled", streams.AgentEventDataSynthetic: true,
				streams.AgentEventDataSyntheticReason: streams.SyntheticReasonCancelledPromptEnd,
			},
		}
	}
	for name, successor := range map[string]bool{"newer prompt is active": true, "turn was reopened": false} {
		t.Run(name, func(t *testing.T) {
			manager, bus := createTestManagerWithTracking()
			execution := createTestExecution("execution", "task", "session")
			execution.promptGeneration, execution.promptCompletionGeneration = 2, 2
			if successor {
				execution.promptCompletionGeneration = 1
				execution.setDeliverySubmissionID("successor")
			}
			if err := manager.executionStore.Add(execution); err != nil {
				t.Fatal(err)
			}
			if completed := manager.handleCompleteEvent(execution, lateEnd()); completed == successor {
				t.Fatalf("late end completed = %v with an active successor = %v", completed, successor)
			}
			if successor {
				if execution.Status != v1.AgentStatusRunning || execution.deliverySubmissionIDSnapshot() != "successor" ||
					len(bus.PublishedEvents) != 0 {
					t.Fatalf("successor changed: status=%s events=%d", execution.Status, len(bus.PublishedEvents))
				}
				return
			}
			if execution.Status != v1.AgentStatusReady {
				t.Fatalf("status = %s, want ready", execution.Status)
			}
			payload, ok := bus.PublishedEvents[len(bus.PublishedEvents)-1].Event.Data.(AgentEventPayload)
			if !ok || !payload.CancelledPromptEnd || payload.DeliveryOutcome != "cancelled" {
				t.Fatalf("ready payload = %#v", bus.PublishedEvents[len(bus.PublishedEvents)-1].Event.Data)
			}
		})
	}
}
