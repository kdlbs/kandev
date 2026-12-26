package lifecycle

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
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

func TestStandaloneInstanceCreatedDuringSuspensionIsKept(t *testing.T) {
	var candidate *agentctl.RuntimeBindingCandidate
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/instances" {
			candidate.Suspend()
			_ = json.NewEncoder(w).Encode(agentctl.CreateInstanceResponse{ID: "std-1", Port: 45678})
		}
	}))
	t.Cleanup(server.Close)
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	owner := agentctl.NewRuntimeOwner(nil, newTestLogger(), "boot-one")
	t.Cleanup(owner.Stop)
	if candidate, err = owner.PrepareBinding(); err != nil {
		t.Fatal(err)
	}
	if err := candidate.Configure(host, port, "secret", 11, nil); err != nil {
		t.Fatal(err)
	}
	if err := candidate.Commit(); err != nil {
		t.Fatal(err)
	}
	standalone := NewStandaloneExecutor(nil, host, port, newTestLogger())
	standalone.SetRuntimeOwner(owner)

	instance, err := standalone.CreateInstance(context.Background(),
		&ExecutorCreateRequest{InstanceID: "instance-1", TaskID: "task-1", SessionID: "session-1"})
	if err != nil {
		t.Fatalf("CreateInstance() = %v, want the created instance", err)
	}
	if instance.StandaloneInstanceID != "std-1" || instance.Client.RuntimeEpoch() != candidate.Epoch() {
		t.Fatalf("instance = %q at epoch %d", instance.StandaloneInstanceID, instance.Client.RuntimeEpoch())
	}
}
