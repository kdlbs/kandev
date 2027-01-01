package dynamic

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
)

type resumeRecordingDownstream struct {
	launch   DownstreamExecution
	loaded   DownstreamExecution
	found    bool
	requests []DownstreamResume
}

func (d *resumeRecordingDownstream) Launch(_ context.Context, launch DownstreamLaunch) (DownstreamExecution, error) {
	execution := d.launch
	if execution.ID == "" {
		execution.ID = "execution-" + launch.ExecutionProfileID
	}
	execution.ExecutionProfileID = launch.ExecutionProfileID
	return execution, nil
}
func (d *resumeRecordingDownstream) Resume(_ context.Context, request DownstreamResume) (DownstreamExecution, error) {
	d.requests = append(d.requests, request)
	execution := request.Execution
	if execution.ID == "" {
		execution.ID = "resumed-execution"
	}
	if execution.ExecutionProfileID == "" {
		execution.ExecutionProfileID = "candidate-a"
	}
	execution.RouteGeneration = request.Generation
	return execution, nil
}
func (*resumeRecordingDownstream) Stop(context.Context, DownstreamStop) error { return nil }
func (d *resumeRecordingDownstream) LoadExecution(context.Context, string) (DownstreamExecution, bool, error) {
	return d.loaded, d.found, nil
}

func resumeTestProfile() Profile {
	return Profile{ID: "dynamic", Version: 1, Candidates: []Candidate{
		{ID: "candidate-a", Enabled: true, BindingKey: "binding-a", Policies: routingpolicy.DefaultDocument()},
	}}
}

func TestConductorResumeForwardsLaunchOptionsAndFencesGeneration(t *testing.T) {
	engine := NewEngine()
	downstream := &resumeRecordingDownstream{launch: DownstreamExecution{ID: "execution-a", RouteGeneration: 1}}
	conductor := NewConductor(engine, conductorTestProfileLoader{profile: resumeTestProfile()}, downstream)
	launched, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-a", LogicalProfileID: "dynamic", Prompt: "hello",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	options := &struct{ Mode string }{Mode: "plan"}
	err = conductor.Resume(context.Background(), ConductorResume{
		SessionID: "session-a", ExecutionID: launched.Execution.ID,
		ExecutionProfileID: launched.Decision.ExecutionProfileID,
		ExpectedGeneration: launched.Decision.Generation,
		Prompt:             "continue", Options: options,
	})
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if len(downstream.requests) != 1 {
		t.Fatalf("downstream resume calls = %d, want 1", len(downstream.requests))
	}
	got := downstream.requests[0]
	if got.SessionID != "session-a" || got.Execution.ID != launched.Execution.ID ||
		got.Execution.ExecutionProfileID != launched.Decision.ExecutionProfileID ||
		got.Generation != launched.Decision.Generation || got.Prompt != "continue" ||
		got.Options != options {
		t.Fatalf("downstream resume = %+v", got)
	}
	err = conductor.Resume(context.Background(), ConductorResume{
		SessionID: "session-a", ExecutionID: launched.Execution.ID,
		ExecutionProfileID: launched.Decision.ExecutionProfileID,
		ExpectedGeneration: launched.Decision.Generation + 1, Prompt: "stale",
	})
	if !errors.Is(err, ErrStaleGeneration) {
		t.Fatalf("stale Resume error = %v, want ErrStaleGeneration", err)
	}
	if len(downstream.requests) != 1 {
		t.Fatalf("stale resume reached downstream: %+v", downstream.requests[1:])
	}
}

func TestConductorResumeFencesLoadedExecutionIdentityAndProfile(t *testing.T) {
	downstream := &resumeRecordingDownstream{
		loaded: DownstreamExecution{
			ID: "durable-execution", ExecutionProfileID: "candidate-b",
			RouteGeneration: 5, LogicalProfileID: "dynamic",
		},
		found: true,
	}
	conductor := NewConductor(NewEngine(), conductorTestProfileLoader{}, downstream)
	for _, request := range []ConductorResume{
		{SessionID: "restored", ExecutionID: "other", ExpectedGeneration: 5},
		{SessionID: "restored", ExecutionID: "durable-execution", ExpectedGeneration: 6},
		{SessionID: "restored", ExecutionID: "durable-execution", ExecutionProfileID: "candidate-a", ExpectedGeneration: 5},
	} {
		if err := conductor.Resume(context.Background(), request); !errors.Is(err, ErrStaleGeneration) {
			t.Fatalf("Resume(%+v) = %v, want ErrStaleGeneration", request, err)
		}
	}
	if len(downstream.requests) != 0 {
		t.Fatalf("stale durable resume reached downstream: %+v", downstream.requests)
	}
	options := struct{ Marker string }{Marker: "resume-options"}
	err := conductor.Resume(context.Background(), ConductorResume{
		SessionID: "restored", ExecutionID: "durable-execution",
		ExecutionProfileID: "candidate-b", ExpectedGeneration: 5,
		Prompt: "resume prompt", Options: options,
	})
	if err != nil {
		t.Fatalf("matching durable Resume: %v", err)
	}
	if len(downstream.requests) != 1 || downstream.requests[0].Options != options ||
		downstream.requests[0].Execution.ID != "durable-execution" {
		t.Fatalf("resume request = %+v", downstream.requests)
	}
}
