package dynamic

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
)

type lifecycleTestSubscription struct {
	handler func(context.Context, LifecycleEvent)
	closed  int
}

func (s *lifecycleTestSubscription) Close() error {
	s.closed++
	return nil
}

type lifecycleTestDownstream struct {
	subscriptions []*lifecycleTestSubscription
	stopErr       error
}

func (*lifecycleTestDownstream) Launch(_ context.Context, launch DownstreamLaunch) (DownstreamExecution, error) {
	return DownstreamExecution{
		ID:                 "execution-" + launch.ExecutionProfileID,
		ExecutionProfileID: launch.ExecutionProfileID,
	}, nil
}
func (*lifecycleTestDownstream) Resume(context.Context, DownstreamResume) (DownstreamExecution, error) {
	return DownstreamExecution{}, nil
}
func (d *lifecycleTestDownstream) Stop(context.Context, DownstreamStop) error {
	return d.stopErr
}
func (d *lifecycleTestDownstream) SubscribeLifecycle(
	_ context.Context,
	_ string,
	handler func(context.Context, LifecycleEvent),
) (LifecycleSubscription, error) {
	sub := &lifecycleTestSubscription{handler: handler}
	d.subscriptions = append(d.subscriptions, sub)
	return sub, nil
}
func (d *lifecycleTestDownstream) emit(ctx context.Context, event LifecycleEvent) {
	if len(d.subscriptions) == 0 {
		return
	}
	d.subscriptions[len(d.subscriptions)-1].handler(ctx, event)
}

func lifecycleTestProfile() Profile {
	return Profile{ID: "dynamic-lifecycle", Version: 1, Candidates: []Candidate{
		{ID: "candidate-a", Enabled: true, BindingKey: "binding-a", Policies: routingpolicy.DefaultDocument()},
	}}
}

func TestConductorLifecycleSubscriptionFencesEventsAndClosesOnStop(t *testing.T) {
	engine := NewEngine()
	downstream := &lifecycleTestDownstream{}
	var observed []LifecycleEvent
	conductor := NewConductor(
		engine, conductorTestProfileLoader{profile: lifecycleTestProfile()}, downstream,
		WithLifecycleObserver(func(_ context.Context, event LifecycleEvent) { observed = append(observed, event) }),
	)
	result, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session", LogicalProfileID: "dynamic-lifecycle", Prompt: "hello",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if len(downstream.subscriptions) != 1 {
		t.Fatalf("subscriptions = %d, want 1", len(downstream.subscriptions))
	}
	// A stale execution frame cannot activate the current route.
	downstream.emit(context.Background(), LifecycleEvent{
		SessionID: "session", ExecutionID: "stale-execution",
		Generation: result.Decision.Generation, Kind: LifecycleProcessStarted,
	})
	if state, ok := engine.State("session"); !ok || state.Status == routeStatusActive {
		t.Fatalf("stale lifecycle event changed route: %+v ok=%v", state, ok)
	}
	// The matching event activates the route and reaches the projection hook.
	downstream.emit(context.Background(), LifecycleEvent{
		SessionID: "session", ExecutionID: result.Execution.ID,
		Generation: result.Decision.Generation, Kind: LifecycleProcessStarted,
	})
	state, ok := engine.State("session")
	if !ok || state.Status != routeStatusActive {
		t.Fatalf("route after process started = %+v ok=%v, want active", state, ok)
	}
	if len(observed) != 1 || observed[0].Kind != LifecycleProcessStarted ||
		observed[0].ExecutionID != result.Execution.ID {
		t.Fatalf("lifecycle observer = %+v", observed)
	}
	if err := conductor.Stop(context.Background(), ConductorStop{
		SessionID: "session", ExecutionID: result.Execution.ID,
		ExpectedGeneration: result.Decision.Generation, Reason: "stop",
	}); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if downstream.subscriptions[0].closed != 1 {
		t.Fatalf("stop closed subscription %d times, want 1", downstream.subscriptions[0].closed)
	}
}

func TestConductorLifecycleProcessFailureMarksRouteActionRequired(t *testing.T) {
	engine := NewEngine()
	downstream := &lifecycleTestDownstream{}
	var observed []LifecycleEvent
	conductor := NewConductor(
		engine, conductorTestProfileLoader{profile: lifecycleTestProfile()}, downstream,
		WithLifecycleObserver(func(_ context.Context, event LifecycleEvent) { observed = append(observed, event) }),
	)
	result, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-fail", LogicalProfileID: "dynamic-lifecycle", Prompt: "hello",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	downstream.emit(context.Background(), LifecycleEvent{
		SessionID: "session-fail", ExecutionID: result.Execution.ID,
		Generation: result.Decision.Generation, Kind: LifecycleProcessStartFailed,
		Reason: "agent_process_start_failed",
	})
	state, ok := engine.State("session-fail")
	if !ok || state.Status != routeStatusActionRequired {
		t.Fatalf("route after start failure = %+v ok=%v, want action_required", state, ok)
	}
	if len(observed) != 1 || observed[0].Kind != LifecycleProcessStartFailed {
		t.Fatalf("lifecycle observer = %+v", observed)
	}
}

func TestConductorLifecycleSubscriptionsReplaceOnFallbackAndCloseRestores(t *testing.T) {
	engine := NewEngine()
	profile := Profile{ID: "dynamic-lifecycle", Version: 1, Candidates: []Candidate{
		{ID: "candidate-a", Enabled: true, BindingKey: "binding-a", Policies: routingpolicy.DefaultDocument()},
		{ID: "candidate-b", Enabled: true, BindingKey: "binding-b", Policies: routingpolicy.DefaultDocument()},
	}}
	downstream := &lifecycleTestDownstream{}
	conductor := NewConductor(engine, conductorTestProfileLoader{profile: profile}, downstream)
	first, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-replace", LogicalProfileID: "dynamic-lifecycle", Prompt: "one",
	})
	if err != nil {
		t.Fatalf("first Launch: %v", err)
	}
	// A failing stop retains the active ownership and its subscription.
	downstream.stopErr = errors.New("teardown unavailable")
	if err := conductor.Stop(context.Background(), ConductorStop{
		SessionID: "session-replace", ExecutionID: first.Execution.ID,
		ExpectedGeneration: first.Decision.Generation, Reason: "failed stop",
	}); err == nil {
		t.Fatal("Stop succeeded despite downstream failure")
	}
	if downstream.subscriptions[0].closed != 0 {
		t.Fatal("failed stop closed the active subscription")
	}
	downstream.stopErr = nil
	// A new launch replaces the subscription without dropping future ownership.
	second, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-replace", LogicalProfileID: "dynamic-lifecycle",
		ExpectedGeneration: first.Decision.Generation, ExcludeProfileID: "candidate-a", Prompt: "two",
	})
	if err != nil {
		t.Fatalf("second Launch: %v", err)
	}
	if len(downstream.subscriptions) != 2 || downstream.subscriptions[0].closed != 1 {
		t.Fatalf("subscriptions after replacement = %d, old closed = %d",
			len(downstream.subscriptions), downstream.subscriptions[0].closed)
	}
	if err := conductor.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if downstream.subscriptions[1].closed != 1 {
		t.Fatal("conductor Close did not close active subscription")
	}
	// Close is not a permanent disable: a later launch owns a fresh subscription.
	if err := conductor.Resume(context.Background(), ConductorResume{
		SessionID: "session-replace", ExecutionID: second.Execution.ID,
		ExpectedGeneration: second.Decision.Generation, Prompt: "resume",
	}); err != nil {
		t.Fatalf("Resume after Close: %v", err)
	}
	if len(downstream.subscriptions) != 3 {
		t.Fatalf("subscriptions after Resume = %d, want 3", len(downstream.subscriptions))
	}
}
