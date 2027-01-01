package runtime

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

const tierActivationPolicyPrefix = `{"version":1,"transient":{"on_exhausted":"skip"},"hard":{"on_exhausted":"skip"},"selection":`

func tierActivationProfiles(activation string) *dynamicResolverTestProfiles {
	return &dynamicResolverTestProfiles{
		logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic-profile", AgentID: "dynamic", Enabled: true},
		concrete: &agentsettingsmodels.AgentProfile{ID: "candidate-a", AgentID: "concrete", Enabled: true},
		bound:    &agentsettingsmodels.AgentProfile{ID: "candidate-b", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1, TiersActivation: activation},
		routes: []agentsettingsmodels.DynamicAgentRoute{
			{DynamicProfileID: "dynamic-profile", Position: 0, ExecutionProfileID: "candidate-a", Enabled: true,
				RulesJSON: tierActivationPolicyPrefix + `{"tier":{"mode":"order","on_failure":"same_tier_next"}}}`},
			{DynamicProfileID: "dynamic-profile", Position: 1, ExecutionProfileID: "candidate-b", Enabled: true,
				RulesJSON: tierActivationPolicyPrefix + `{"join_previous":true}}`},
		},
	}
}

func TestActiveTierProfileUsesOrderedChain(t *testing.T) {
	ctx := context.Background()
	resolver := NewProfileExecutionResolver(tierActivationProfiles(agentsettingsmodels.TiersActivationActive), dynamic.NewEngine(), true)
	first, err := resolver.Resolve(ctx, "session-tier", "dynamic-profile", 0, "")
	if err != nil || first.ExecutionProfileID != "candidate-a" {
		t.Fatalf("first = %+v err=%v", first, err)
	}
	second, err := resolver.Resolve(ctx, "session-tier", "dynamic-profile", first.Generation, "candidate-a")
	if err != nil || second.ExecutionProfileID != "candidate-b" {
		t.Fatalf("second = %+v err=%v", second, err)
	}
	if _, err := resolver.Resolve(ctx, "session-tier", "dynamic-profile", second.Generation, "candidate-b"); err == nil {
		t.Fatal("active ordered chain revisited an exhausted candidate")
	}
}

func TestDormantSavedTierProfilePreservesLegacyFlatTraversal(t *testing.T) {
	ctx := context.Background()
	resolver := NewProfileExecutionResolver(tierActivationProfiles(agentsettingsmodels.TiersActivationDormant), dynamic.NewEngine(), true)
	first, err := resolver.Resolve(ctx, "session-dormant", "dynamic-profile", 0, "")
	if err != nil || first.ExecutionProfileID != "candidate-a" {
		t.Fatalf("first = %+v err=%v", first, err)
	}
	second, err := resolver.Resolve(ctx, "session-dormant", "dynamic-profile", first.Generation, "candidate-a")
	if err != nil || second.ExecutionProfileID != "candidate-b" {
		t.Fatalf("second = %+v err=%v", second, err)
	}
	third, err := resolver.Resolve(ctx, "session-dormant", "dynamic-profile", second.Generation, "candidate-b")
	if err != nil || third.ExecutionProfileID != "candidate-a" {
		t.Fatalf("dormant flat traversal third = %+v err=%v, want candidate-a", third, err)
	}
}

func TestUnknownSavedTierProfileKeepsFlatPathUntilReviewed(t *testing.T) {
	ctx := context.Background()
	resolver := NewProfileExecutionResolver(tierActivationProfiles(agentsettingsmodels.TiersActivationUnknown), dynamic.NewEngine(), true)
	first, err := resolver.Resolve(ctx, "session-unknown", "dynamic-profile", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := resolver.Resolve(ctx, "session-unknown", "dynamic-profile", first.Generation, first.ExecutionProfileID)
	if err != nil || second.ExecutionProfileID != "candidate-b" {
		t.Fatalf("second = %+v err=%v", second, err)
	}
	third, err := resolver.Resolve(ctx, "session-unknown", "dynamic-profile", second.Generation, second.ExecutionProfileID)
	if err != nil || third.ExecutionProfileID == second.ExecutionProfileID {
		// Legacy flat traversal may revisit an earlier candidate but never the
		// excluded current one.
		t.Fatalf("third = %+v err=%v", third, err)
	}
}

func TestDisabledRoutingPreventsActiveTierExecution(t *testing.T) {
	ctx := context.Background()
	resolver := NewProfileExecutionResolver(tierActivationProfiles(agentsettingsmodels.TiersActivationActive), dynamic.NewEngine(), false)
	if _, err := resolver.Resolve(ctx, "session-off", "dynamic-profile", 0, ""); err == nil {
		t.Fatal("disabled routing executed an active tier profile")
	}
}
