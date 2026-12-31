package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

func TestResolveScheduledExecutionReselectsAfterCircuitCooldown(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()
	engine := dynamic.NewEngine(dynamic.WithClock(func() time.Time { return now }))
	profiles := &dynamicResolverTestProfiles{
		logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-a", AgentID: "concrete", Enabled: true},
		bound:    &agentsettingsmodels.AgentProfile{ID: "concrete-b", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{
			{DynamicProfileID: "dynamic-profile", Position: 0, ExecutionProfileID: "concrete-a", Enabled: true, RulesJSON: `{"on_provider_error":"try_next"}`},
			{DynamicProfileID: "dynamic-profile", Position: 1, ExecutionProfileID: "concrete-b", Enabled: true, RulesJSON: `{"on_provider_error":"try_next"}`},
		},
	}
	resolver := NewProfileExecutionResolver(profiles, engine, true)
	const routeID = "native:office-run-session:scheduled"
	first, err := resolver.ResolveScheduledExecution(ctx, routeID, "dynamic-profile")
	if err != nil || first.ExecutionProfileID != "concrete-a" || first.Generation != 1 {
		t.Fatalf("initial ResolveScheduledExecution = %#v err=%v, want concrete-a generation 1", first, err)
	}
	failure := routingerr.Classify(routingerr.Input{
		Phase: routingerr.PhaseProcessStart, ProviderID: "concrete", Stderr: "Error: provider temporarily unavailable",
	})
	next, err := resolver.ResolveExecutionAfterFailureForRoute(ctx, routeID, "dynamic-profile", "concrete-a", failure)
	if err != nil || next.ExecutionProfileID != "concrete-b" || next.Generation != 2 {
		t.Fatalf("first failure = %#v err=%v, want concrete-b generation 2", next, err)
	}
	if _, err := resolver.ResolveExecutionAfterFailureForRoute(ctx, routeID, "dynamic-profile", "concrete-b", failure); !errors.Is(err, dynamic.ErrNoEligibleCandidate) {
		t.Fatalf("second failure error = %v, want no eligible candidate", err)
	}
	waiting, exists, err := engine.LoadState(ctx, routeID)
	if err != nil || !exists || waiting.ExecutionProfileID != "" || waiting.Status != "waiting" {
		t.Fatalf("exhausted state = %#v exists=%v err=%v, want candidate-less waiting state", waiting, exists, err)
	}

	now = now.Add(24 * time.Hour)
	reselected, err := resolver.ResolveScheduledExecution(ctx, routeID, "dynamic-profile")
	if err != nil {
		t.Fatalf("ResolveScheduledExecution after cooldown: %v", err)
	}
	if reselected.ExecutionProfileID != "concrete-a" || reselected.Generation != waiting.Generation+1 {
		t.Fatalf("reselected = %#v, want concrete-a generation %d", reselected, waiting.Generation+1)
	}
}
