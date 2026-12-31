package dynamic

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
)

type stopRecordingDownstream struct {
	launchExecution DownstreamExecution
	loaded          DownstreamExecution
	loadedFound     bool
	stops           []DownstreamStop
	stopErr         error
}

func (d *stopRecordingDownstream) Launch(_ context.Context, launch DownstreamLaunch) (DownstreamExecution, error) {
	execution := d.launchExecution
	if execution.ID == "" {
		execution.ID = "execution-" + launch.ExecutionProfileID
	}
	execution.ExecutionProfileID = launch.ExecutionProfileID
	return execution, nil
}

func (*stopRecordingDownstream) Resume(context.Context, DownstreamResume) (DownstreamExecution, error) {
	return DownstreamExecution{}, nil
}

func (d *stopRecordingDownstream) Stop(_ context.Context, request DownstreamStop) error {
	d.stops = append(d.stops, request)
	return d.stopErr
}

func (d *stopRecordingDownstream) LoadExecution(context.Context, string) (DownstreamExecution, bool, error) {
	return d.loaded, d.loadedFound, nil
}

func stopTestProfile() Profile {
	return Profile{ID: "dynamic", Version: 1, Candidates: []Candidate{
		{ID: "candidate-a", Enabled: true, BindingKey: "binding-a", Policies: routingpolicy.DefaultDocument()},
		{ID: "candidate-b", Enabled: true, BindingKey: "binding-b", Policies: routingpolicy.DefaultDocument()},
	}}
}

func TestConductorStopForwardsFencedExecutionToDownstream(t *testing.T) {
	engine := NewEngine()
	downstream := &stopRecordingDownstream{launchExecution: DownstreamExecution{ID: "execution-a"}}
	conductor := NewConductor(engine, conductorTestProfileLoader{profile: stopTestProfile()}, downstream)
	result, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-a", LogicalProfileID: "dynamic", Prompt: "hello",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	options := struct{ label string }{label: "stop-options"}
	err = conductor.Stop(context.Background(), ConductorStop{
		SessionID: "session-a", ExecutionID: result.Execution.ID,
		ExecutionProfileID: result.Decision.ExecutionProfileID,
		ExpectedGeneration: result.Decision.Generation,
		Reason:             "user stop", Force: true, Options: options,
	})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if len(downstream.stops) != 1 {
		t.Fatalf("downstream stops = %d, want 1", len(downstream.stops))
	}
	got := downstream.stops[0]
	if got.SessionID != "session-a" || got.ExecutionID != result.Execution.ID ||
		got.ExecutionProfileID != result.Decision.ExecutionProfileID ||
		got.Generation != result.Decision.Generation || got.Reason != "user stop" ||
		!got.Force || got.ExecutionOnly {
		t.Fatalf("downstream stop = %+v", got)
	}
	if got.Options != options {
		t.Fatalf("downstream stop options = %#v, want %#v", got.Options, options)
	}
	if _, active := conductor.active["session-a"]; active {
		t.Fatal("successful stop retained active execution ownership")
	}
}

func TestConductorStopRejectsStaleGenerationAndExecutionWithoutStopping(t *testing.T) {
	engine := NewEngine()
	downstream := &stopRecordingDownstream{launchExecution: DownstreamExecution{ID: "execution-a"}}
	conductor := NewConductor(engine, conductorTestProfileLoader{profile: stopTestProfile()}, downstream)
	result, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-a", LogicalProfileID: "dynamic", Prompt: "hello",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	for _, request := range []ConductorStop{
		{SessionID: "session-a", ExpectedGeneration: result.Decision.Generation + 1, Reason: "stale generation"},
		{SessionID: "session-a", ExecutionID: "replacement", Reason: "stale execution"},
	} {
		err = conductor.Stop(context.Background(), request)
		if !errors.Is(err, ErrStaleGeneration) {
			t.Fatalf("Stop(%+v) error = %v, want ErrStaleGeneration", request, err)
		}
	}
	if len(downstream.stops) != 0 {
		t.Fatalf("stale stops reached downstream: %+v", downstream.stops)
	}
	if active, ok := conductor.active["session-a"]; !ok || active.execution.ID != result.Execution.ID {
		t.Fatalf("stale stop changed active ownership: %+v ok=%v", active, ok)
	}
	if err := conductor.Stop(context.Background(), ConductorStop{
		SessionID: "session-a", ExpectedGeneration: result.Decision.Generation,
		ExecutionID: result.Execution.ID, Reason: "current stop",
	}); err != nil {
		t.Fatalf("current Stop: %v", err)
	}
	if len(downstream.stops) != 1 || downstream.stops[0].ExecutionID != result.Execution.ID {
		t.Fatalf("current stop = %+v", downstream.stops)
	}
}

func TestConductorStopLoadsDurableExecutionAndFencesIt(t *testing.T) {
	downstream := &stopRecordingDownstream{
		loaded: DownstreamExecution{
			ID: "durable-execution", ExecutionProfileID: "candidate-b",
			RouteGeneration: 5, LogicalProfileID: "dynamic",
		},
		loadedFound: true,
	}
	conductor := NewConductor(NewEngine(), conductorTestProfileLoader{}, downstream)
	err := conductor.Stop(context.Background(), ConductorStop{
		SessionID: "restored", ExecutionID: "other-execution",
		ExpectedGeneration: 5, Reason: "stale execution",
	})
	if !errors.Is(err, ErrStaleGeneration) || len(downstream.stops) != 0 {
		t.Fatalf("stale durable stop err=%v stops=%+v", err, downstream.stops)
	}
	err = conductor.Stop(context.Background(), ConductorStop{
		SessionID: "restored", ExecutionID: "durable-execution",
		ExecutionProfileID: "candidate-b", ExpectedGeneration: 5,
		Reason: "restored stop", Force: true,
	})
	if err != nil {
		t.Fatalf("matching durable Stop: %v", err)
	}
	if len(downstream.stops) != 1 {
		t.Fatalf("downstream stops = %+v", downstream.stops)
	}
	got := downstream.stops[0]
	if got.ExecutionID != "durable-execution" || got.ExecutionProfileID != "candidate-b" ||
		got.Generation != 5 || got.Reason != "restored stop" || !got.Force {
		t.Fatalf("durable stop = %+v", got)
	}
}

func TestConductorStopFailureRetainsOwnershipForRetry(t *testing.T) {
	engine := NewEngine()
	downstream := &stopRecordingDownstream{
		launchExecution: DownstreamExecution{ID: "execution-a"},
		stopErr:         errors.New("teardown unavailable"),
	}
	conductor := NewConductor(engine, conductorTestProfileLoader{profile: stopTestProfile()}, downstream)
	result, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-a", LogicalProfileID: "dynamic", Prompt: "hello",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	err = conductor.Stop(context.Background(), ConductorStop{
		SessionID: "session-a", ExpectedGeneration: result.Decision.Generation,
		ExecutionID: result.Execution.ID, Reason: "first",
	})
	if err == nil {
		t.Fatal("Stop succeeded despite downstream failure")
	}
	if active, ok := conductor.active["session-a"]; !ok || active.execution.ID != result.Execution.ID {
		t.Fatalf("failed stop dropped ownership: %+v ok=%v", active, ok)
	}
	downstream.stopErr = nil
	if err := conductor.Stop(context.Background(), ConductorStop{
		SessionID: "session-a", ExpectedGeneration: result.Decision.Generation,
		ExecutionID: result.Execution.ID, Reason: "retry",
	}); err != nil {
		t.Fatalf("retry Stop: %v", err)
	}
	if len(downstream.stops) != 2 || downstream.stops[1].Reason != "retry" {
		t.Fatalf("stops = %+v", downstream.stops)
	}
}
