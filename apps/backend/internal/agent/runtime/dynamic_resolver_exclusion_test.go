package runtime

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

func TestSessionExcludedProviderSkipsAuthorCandidate(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		logical: &agentsettingsmodels.AgentProfile{
			ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true,
		},
		office: &agentsettingsmodels.AgentProfile{
			ID: "ceo-office", AgentID: agents.DynamicAgentID, Enabled: true,
			ExecutionAgentProfileID: "dynamic-profile",
		},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{{
			DynamicProfileID: "dynamic-profile", ExecutionProfileID: "concrete-profile", Enabled: true,
		}},
	}
	resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
	if _, err := resolver.Resolve(ctx, "seat-session", "ceo-office", 0, ""); err != nil {
		t.Fatalf("ungated resolve: %v", err)
	}
	resolver.SetSessionExcludedProviders(func(_ context.Context, sessionID string) ([]string, error) {
		if sessionID == "seat-session" {
			return []string{"concrete"}, nil
		}
		return nil, nil
	})
	if _, err := resolver.Resolve(ctx, "seat-session", "ceo-office", 0, ""); err == nil {
		t.Fatal("resolve launched excluded author provider")
	}
}
