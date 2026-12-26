package lifecycle

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestRuntimeSuspensionKeepsExecutions(t *testing.T) {
	owner := agentctl.NewRuntimeOwner(nil, newTestLogger(), "boot-one")
	t.Cleanup(owner.Stop)
	candidate, err := owner.PrepareBinding()
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.Configure("127.0.0.1", 1, "secret", 11, nil); err != nil {
		t.Fatal(err)
	}
	if err := candidate.Commit(); err != nil {
		t.Fatal(err)
	}
	manager, eventBus := createTestManagerWithTracking()
	manager.SetRuntimeOwner(owner)
	execution := createTestExecution("execution", "task-1", "session-1")
	execution.RuntimeName = executor.NameStandalone
	execution.runtimeEpoch = candidate.Epoch()
	execution.Status = v1.AgentStatusRunning
	execution.promptGeneration = 1
	execution.setDeliverySubmissionID("submission-1")
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	if !candidate.Suspend() {
		t.Fatal("suspend")
	}
	snapshot, _ := owner.Snapshot()
	if err := manager.handleRuntimeAvailabilityChanged(context.Background(),
		bus.NewEvent(events.AgentRuntimeAvailabilityChanged, "agentctl", snapshot)); err != nil {
		t.Fatal(err)
	}

	if !manager.runtimeExecutionCurrent(execution) || manager.isRetiredLocalExecution(execution) {
		t.Fatal("suspension retired the execution")
	}
	if execution.FailureCode != "" || len(eventBus.PublishedEvents) != 0 {
		t.Fatalf("suspension disturbed the execution: failure %q, events %+v",
			execution.FailureCode, eventBus.PublishedEvents)
	}
}
