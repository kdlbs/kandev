package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

func newAutoTryNextResolver(t *testing.T) (*ProfileExecutionResolver, int64) {
	t.Helper()
	engine := dynamic.NewEngine()
	profiles := &dynamicResolverTestProfiles{
		logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-a", AgentID: "concrete", Enabled: true},
		bound:    &agentsettingsmodels.AgentProfile{ID: "concrete-b", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{
			{DynamicProfileID: "dynamic-profile", ExecutionProfileID: "concrete-a", Enabled: true},
			{DynamicProfileID: "dynamic-profile", ExecutionProfileID: "concrete-b", Enabled: true},
		},
	}
	initial, err := engine.Select("session-auto", dynamic.Profile{
		ID: "dynamic-profile", Version: 1,
		Candidates: []dynamic.Candidate{{ID: "concrete-a", Enabled: true}, {ID: "concrete-b", Enabled: true}},
	}, 0, "")
	if err != nil {
		t.Fatalf("initial Select: %v", err)
	}
	return NewProfileExecutionResolver(profiles, engine, true), initial.Generation
}

func TestResolveRouteActionAutoTryNextSelectsNextCandidateWithItsReason(t *testing.T) {
	resolver, generation := newAutoTryNextResolver(t)
	execution, err := resolver.ResolveRouteAction(
		context.Background(), "session-auto", "dynamic-profile", "concrete-a", generation, RouteActionAutoTryNext,
	)
	if err != nil {
		t.Fatalf("ResolveRouteAction: %v", err)
	}
	if execution.ExecutionProfileID != "concrete-b" || execution.Generation != generation+1 ||
		execution.Decision.Reason != RouteReasonAutoProviderFailover {
		t.Fatalf("execution = %#v, want concrete-b at the next generation with the automatic reason", execution)
	}
}

func TestResolveRouteActionAutoTryNextIsGenerationFenced(t *testing.T) {
	resolver, generation := newAutoTryNextResolver(t)
	_, err := resolver.ResolveRouteAction(
		context.Background(), "session-auto", "dynamic-profile", "concrete-a", generation-1, RouteActionAutoTryNext,
	)
	if !errors.Is(err, dynamic.ErrStaleGeneration) {
		t.Fatalf("ResolveRouteAction error = %v, want stale generation", err)
	}
}

func TestMidTurnFailoverEnabledReadsTheDrivingProfile(t *testing.T) {
	resolver, _ := newAutoTryNextResolver(t)
	ctx := context.Background()
	if resolver.MidTurnFailoverEnabled(ctx, "dynamic-profile") {
		t.Fatal("MidTurnFailoverEnabled = true for a profile without the setting, want false")
	}
	resolver.dynamic.(*dynamicResolverTestProfiles).dynamic.MidTurnFailoverEnabled = true
	if !resolver.MidTurnFailoverEnabled(ctx, "dynamic-profile") {
		t.Fatal("MidTurnFailoverEnabled = false for an opted-in profile, want true")
	}
	if resolver.MidTurnFailoverEnabled(ctx, "") {
		t.Fatal("MidTurnFailoverEnabled = true without a profile, want false")
	}
	resolver.SetEnabled(false)
	if resolver.MidTurnFailoverEnabled(ctx, "dynamic-profile") {
		t.Fatal("MidTurnFailoverEnabled = true while dynamic routing is off, want false")
	}
}

func TestFailedRouteAutoRetryLimitReadsTheDrivingProfile(t *testing.T) {
	resolver, _ := newAutoTryNextResolver(t)
	ctx := context.Background()
	config := resolver.dynamic.(*dynamicResolverTestProfiles).dynamic
	if got := resolver.FailedRouteAutoRetryLimit(ctx, "dynamic-profile"); got != 0 {
		t.Fatalf("FailedRouteAutoRetryLimit = %d for a profile without the setting, want 0", got)
	}
	config.FailedRouteAutoRetryEnabled, config.FailedRouteAutoRetryMax = true, 3
	if got := resolver.FailedRouteAutoRetryLimit(ctx, "dynamic-profile"); got != 3 {
		t.Fatalf("FailedRouteAutoRetryLimit = %d, want 3", got)
	}
	config.FailedRouteAutoRetryMax = 9
	if got := resolver.FailedRouteAutoRetryLimit(ctx, "dynamic-profile"); got != 1 {
		t.Fatalf("FailedRouteAutoRetryLimit = %d for an out-of-range stored limit, want the default 1", got)
	}
	resolver.SetEnabled(false)
	if got := resolver.FailedRouteAutoRetryLimit(ctx, "dynamic-profile"); got != 0 {
		t.Fatalf("FailedRouteAutoRetryLimit = %d while dynamic routing is off, want 0", got)
	}
}
