package dynamic

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
)

func TestConductorReconcileOrphanedStartingRoutesOwnsClassificationAndWrite(t *testing.T) {
	ctx := context.Background()
	engine := NewEngine()
	profile := Profile{ID: "dynamic-restart", Version: 1, Candidates: []Candidate{
		{ID: "candidate-a", Enabled: true, BindingKey: "binding-a", Policies: routingpolicy.DefaultDocument()},
	}}
	decision, err := engine.Select("orphan-starting", profile, 0, "")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if _, err := engine.Select("orphan-waiting", profile, 0, ""); err != nil {
		t.Fatalf("Select waiting: %v", err)
	}
	if _, err := engine.Select("live-waiting", profile, 0, ""); err != nil {
		t.Fatalf("Select live waiting: %v", err)
	}
	if _, err := engine.Select("running", profile, 0, ""); err != nil {
		t.Fatalf("Select running: %v", err)
	}
	conductor := NewConductor(engine, nil, nil)
	states := []RouteState{
		{SessionID: "orphan-starting", Generation: decision.Generation, Status: routeStatusStarting},
		{SessionID: "orphan-waiting", Generation: 1, Status: routeStatusStarting},
		{SessionID: "live-waiting", Generation: 1, Status: routeStatusStarting},
		{SessionID: "running", Generation: 1, Status: routeStatusStarting},
		{SessionID: "stale", Generation: 1, Status: routeStatusStarting},
	}
	snapshots := map[string]RestartSessionSnapshot{
		"orphan-starting": {SessionID: "orphan-starting", State: "STARTING", RouteGeneration: 1},
		"orphan-waiting":  {SessionID: "orphan-waiting", State: "WAITING_FOR_INPUT", RouteGeneration: 1},
		"live-waiting":    {SessionID: "live-waiting", State: "WAITING_FOR_INPUT", RouteGeneration: 1, HasExecutorRow: true},
		"running":         {SessionID: "running", State: "RUNNING", RouteGeneration: 1},
		"stale":           {SessionID: "stale", State: "STARTING", RouteGeneration: 2},
	}
	orphans, err := conductor.ReconcileOrphanedStartingRoutes(ctx, states, snapshots)
	if err != nil {
		t.Fatalf("ReconcileOrphanedStartingRoutes: %v", err)
	}
	if len(orphans) != 2 {
		t.Fatalf("orphans = %+v, want orphan-starting and orphan-waiting", orphans)
	}
	for _, id := range []string{"orphan-starting", "orphan-waiting"} {
		state, ok := engine.State(id)
		if !ok || state.Status != routeStatusActionRequired {
			t.Fatalf("route %s = %+v ok=%v, want action_required", id, state, ok)
		}
	}
	for _, id := range []string{"live-waiting", "running"} {
		state, _ := engine.State(id)
		if state.Status != routeStatusStarting {
			t.Fatalf("non-orphan %s changed to %+v", id, state)
		}
	}
}

func TestConductorPlanStartupRecoverySeparatesPendingRestoresAndExpirations(t *testing.T) {
	pendingWait := RouteState{SessionID: "pending", Generation: 2, Status: "waiting_for_reset"}
	pending := &PolicyState{}
	pendingJSON, err := json.Marshal(pending)
	if err != nil {
		t.Fatalf("marshal policy: %v", err)
	}
	_ = pendingJSON
	due := time.Now().UTC().Add(time.Minute)
	chain := PolicyState{FailedRouteRetry: &FailedRouteRetryChain{
		Pending: &PendingFailedRouteRetry{
			Generation: 3, Due: due,
			Failure: FailedRouteFailure{ExecutionProfileID: "candidate-a", Code: "rate_limited"},
		},
	}}
	chainJSON, err := json.Marshal(chain)
	if err != nil {
		t.Fatalf("marshal chain: %v", err)
	}
	restore := RouteState{SessionID: "restore", Generation: 3, Status: "action_required", PolicyStateJSON: string(chainJSON)}
	expired := RouteState{SessionID: "expired", Generation: 4, Status: "action_required"}
	conductor := NewConductor(NewEngine(), nil, nil)
	plan := conductor.PlanStartupRecovery(context.Background(), []RouteState{pendingWait}, []RouteState{restore, expired})
	if len(plan.PendingWaits) != 1 || plan.PendingWaits[0].SessionID != "pending" {
		t.Fatalf("pending waits = %+v", plan.PendingWaits)
	}
	if len(plan.FailedRetryRestores) != 1 || plan.FailedRetryRestores[0].SessionID != "restore" ||
		plan.FailedRetryRestores[0].Pending.Generation != 3 {
		t.Fatalf("failed retry restores = %+v", plan.FailedRetryRestores)
	}
	if len(plan.FailedRetryExpired) != 1 || plan.FailedRetryExpired[0].SessionID != "expired" {
		t.Fatalf("failed retry expired = %+v", plan.FailedRetryExpired)
	}
}
