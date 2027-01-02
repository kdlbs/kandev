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
	"github.com/kandev/kandev/internal/agent/settings/store"
)

// providerScopeProfiles is a minimal profile/agent store for provider-scoped
// credential binding tests.
type providerScopeProfiles struct {
	store.Repository
	store.DynamicProfileRepository
	profiles map[string]*agentsettingsmodels.AgentProfile
	agents   map[string]*agentsettingsmodels.Agent
	dynamic  *agentsettingsmodels.DynamicAgentProfile
	routes   []agentsettingsmodels.DynamicAgentRoute
}

func (p *providerScopeProfiles) GetAgentProfile(_ context.Context, id string) (*agentsettingsmodels.AgentProfile, error) {
	profile, ok := p.profiles[id]
	if !ok {
		return nil, errors.New("profile not found")
	}
	return profile, nil
}

func (p *providerScopeProfiles) GetAgent(_ context.Context, id string) (*agentsettingsmodels.Agent, error) {
	agent, ok := p.agents[id]
	if !ok {
		return nil, errors.New("agent not found")
	}
	return agent, nil
}

func (p *providerScopeProfiles) GetDynamicAgentProfile(
	_ context.Context, profileID string,
) (*agentsettingsmodels.DynamicAgentProfile, []agentsettingsmodels.DynamicAgentRoute, error) {
	if p.dynamic == nil || p.dynamic.ProfileID != profileID {
		return nil, nil, errors.New("dynamic profile not found")
	}
	return p.dynamic, p.routes, nil
}

// providerCapabilityResolver mirrors the production registry lookup: it only
// reads a provider from an agent that declares ProviderQualifiedModelAgent.
func providerCapabilityResolver(registered map[string]agents.Agent) func(agentName, model string) string {
	return func(agentName, model string) string {
		agent, ok := registered[agentName]
		if !ok {
			return ""
		}
		qualified, ok := agent.(agents.ProviderQualifiedModelAgent)
		if !ok {
			return ""
		}
		return qualified.ModelProvider(model)
	}
}

// @covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.1
// @covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2
func TestOmpProviderScopedCircuit(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	secrets := []agentsettingsmodels.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", SecretID: "secret-omp"}}
	anthropicSonnet := &agentsettingsmodels.AgentProfile{
		ID: "omp-anthropic-sonnet", AgentID: "omp-acp", Model: "anthropic/claude-sonnet",
		Enabled: true, EnvVars: secrets,
	}
	litellm := &agentsettingsmodels.AgentProfile{
		ID: "omp-litellm-gpt", AgentID: "omp-acp", Model: "litellm/gpt-6.2",
		Enabled: true, EnvVars: secrets,
	}
	anthropicOpus := &agentsettingsmodels.AgentProfile{
		ID: "omp-anthropic-opus", AgentID: "omp-acp", Model: "anthropic/claude-opus",
		Enabled: true, EnvVars: secrets,
	}
	logical := &agentsettingsmodels.AgentProfile{ID: "dynamic-omp", AgentID: agents.DynamicAgentID, Enabled: true}
	profiles := &providerScopeProfiles{
		profiles: map[string]*agentsettingsmodels.AgentProfile{
			anthropicSonnet.ID: anthropicSonnet,
			litellm.ID:         litellm,
			anthropicOpus.ID:   anthropicOpus,
			logical.ID:         logical,
		},
		agents: map[string]*agentsettingsmodels.Agent{
			"omp-acp":             {ID: "omp-acp", Name: "omp-acp"},
			agents.DynamicAgentID: {ID: agents.DynamicAgentID, Name: agents.DynamicAgentID},
		},
		dynamic: &agentsettingsmodels.DynamicAgentProfile{ProfileID: logical.ID, Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{
			{ExecutionProfileID: anthropicSonnet.ID, Enabled: true},
			{ExecutionProfileID: litellm.ID, Enabled: true},
		},
	}
	resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
	resolver.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	resolver.SetModelProviderResolver(providerCapabilityResolver(map[string]agents.Agent{
		"omp-acp": agents.NewOmpACP(),
	}))

	reset := now.Add(time.Hour)
	resolver.RecordFixedProfileFailure(ctx, anthropicSonnet.ID,
		resolver.ResourceCircuitKeyForProfile(anthropicSonnet),
		&routingerr.Error{
			Code: routingerr.CodeRateLimited, Class: routingerr.ClassTransient,
			Confidence: routingerr.ConfHigh, ResetHint: &reset,
		})

	if suspension, known := resolver.FixedProfileSuspension(ctx, litellm.ID, now); !known || suspension.Blocked() {
		t.Fatalf("litellm profile inherited the anthropic circuit: %+v, known=%v", suspension, known)
	}
	if suspension, known := resolver.FixedProfileSuspension(ctx, anthropicSonnet.ID, now); !known || !suspension.Blocked() {
		t.Fatalf("anthropic profile lost its own circuit: %+v, known=%v", suspension, known)
	}
	if suspension, known := resolver.FixedProfileSuspension(ctx, anthropicOpus.ID, now); !known || !suspension.Blocked() {
		t.Fatalf("same-provider profile did not share the circuit: %+v, known=%v", suspension, known)
	}

	profile, err := resolver.LoadDynamicProfileForSession(ctx, "session", logical.ID)
	if err != nil {
		t.Fatalf("load dynamic profile: %v", err)
	}
	var found bool
	for _, candidate := range profile.Candidates {
		if candidate.ID != litellm.ID {
			continue
		}
		found = true
		if want := resolver.ResourceCircuitKeyForProfile(litellm); candidate.BindingKey != want {
			t.Fatalf("dynamic candidate key %q != fixed admission key %q", candidate.BindingKey, want)
		}
	}
	if !found {
		t.Fatalf("litellm candidate missing from dynamic profile: %+v", profile.Candidates)
	}
}

// @covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2
func TestOpenCodeAccountScopedCircuit(t *testing.T) {
	secret := []agentsettingsmodels.ProfileEnvVar{{Key: "OPENCODE_API_KEY", SecretID: "opencode-secret"}}
	tests := []struct {
		name        string
		firstModel  string
		secondModel string
		firstEnv    []agentsettingsmodels.ProfileEnvVar
		secondEnv   []agentsettingsmodels.ProfileEnvVar
		share       bool
	}{
		{
			name: "same provider shares account health", firstModel: "opencode-go/model-a", secondModel: "opencode-go/model-b",
			firstEnv: secret, secondEnv: secret, share: true,
		},
		{
			name: "different providers have separate health", firstModel: "opencode-go/model", secondModel: "routerplus/model",
			firstEnv: secret, secondEnv: secret,
		},
		{
			name: "different XDG data homes have separate health", firstModel: "opencode-go/model", secondModel: "opencode-go/model",
			firstEnv:  append(append([]agentsettingsmodels.ProfileEnvVar(nil), secret...), agentsettingsmodels.ProfileEnvVar{Key: "XDG_DATA_HOME", Value: "/profiles/account-a"}),
			secondEnv: secret,
		},
		{
			name: "OpenCode database override has separate health", firstModel: "opencode-go/model", secondModel: "opencode-go/model",
			firstEnv:  append(append([]agentsettingsmodels.ProfileEnvVar(nil), secret...), agentsettingsmodels.ProfileEnvVar{Key: "OPENCODE_DB", Value: "/profiles/account-a/opencode.db"}),
			secondEnv: secret,
		},
		{
			name: "same literal data home stays profile scoped", firstModel: "opencode-go/model", secondModel: "opencode-go/model",
			firstEnv:  []agentsettingsmodels.ProfileEnvVar{{Key: "XDG_DATA_HOME", Value: "/profiles/shared"}},
			secondEnv: []agentsettingsmodels.ProfileEnvVar{{Key: "XDG_DATA_HOME", Value: "/profiles/shared"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Now()
			first := &agentsettingsmodels.AgentProfile{
				ID: "opencode-first", AgentID: agents.OpenCodeACPAgentID, Model: tt.firstModel,
				BillingType: "api_key", Enabled: true, EnvVars: tt.firstEnv,
			}
			second := &agentsettingsmodels.AgentProfile{
				ID: "opencode-second", AgentID: agents.OpenCodeACPAgentID, Model: tt.secondModel,
				BillingType: "api_key", Enabled: true, EnvVars: tt.secondEnv,
			}
			profiles := &providerScopeProfiles{
				profiles: map[string]*agentsettingsmodels.AgentProfile{first.ID: first, second.ID: second},
				agents: map[string]*agentsettingsmodels.Agent{
					agents.OpenCodeACPAgentID: {ID: agents.OpenCodeACPAgentID, Name: agents.OpenCodeACPAgentID},
				},
			}
			resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
			resolver.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
			resolver.SetModelProviderResolver(providerCapabilityResolver(map[string]agents.Agent{
				agents.OpenCodeACPAgentID: agents.NewOpenCodeACP(),
			}))

			firstKey := resolver.ResourceCircuitKeyForProfile(first)
			secondKey := resolver.ResourceCircuitKeyForProfile(second)
			if got := firstKey == secondKey; got != tt.share {
				t.Fatalf("circuit keys share=%v, want %v (%q, %q)", got, tt.share, firstKey, secondKey)
			}

			reset := now.Add(time.Hour)
			resolver.RecordFixedProfileFailure(ctx, first.ID, firstKey, &routingerr.Error{
				Code: routingerr.CodeRateLimited, Class: routingerr.ClassTransient,
				Confidence: routingerr.ConfHigh, ResetHint: &reset,
			})
			firstSuspension, firstKnown := resolver.FixedProfileSuspension(ctx, first.ID, now)
			if !firstKnown || !firstSuspension.Blocked() {
				t.Fatalf("first profile lost its circuit: %+v, known=%v", firstSuspension, firstKnown)
			}
			secondSuspension, secondKnown := resolver.FixedProfileSuspension(ctx, second.ID, now)
			if !secondKnown || secondSuspension.Blocked() != tt.share {
				t.Fatalf("second profile blocked=%v, want %v: %+v, known=%v", secondSuspension.Blocked(), tt.share, secondSuspension, secondKnown)
			}
		})
	}
}

// @covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2
func TestProviderResolverLeavesOtherHarnessesUnchanged(t *testing.T) {
	profile := &agentsettingsmodels.AgentProfile{
		ID: "claude-profile", AgentID: "claude-acp", Model: "effort/high", Enabled: true,
		EnvVars: []agentsettingsmodels.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", SecretID: "secret-claude"}},
	}
	profiles := &providerScopeProfiles{
		profiles: map[string]*agentsettingsmodels.AgentProfile{profile.ID: profile},
		agents:   map[string]*agentsettingsmodels.Agent{"claude-acp": {ID: "claude-acp", Name: "claude-acp"}},
	}
	engine := dynamic.NewEngine()
	withoutProvider := NewProfileExecutionResolver(profiles, engine, true)
	withoutProvider.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	withProvider := NewProfileExecutionResolver(profiles, engine, true)
	withProvider.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	withProvider.SetModelProviderResolver(providerCapabilityResolver(map[string]agents.Agent{
		"omp-acp": agents.NewOmpACP(),
	}))
	if got, want := withProvider.ResourceCircuitKeyForProfile(profile), withoutProvider.ResourceCircuitKeyForProfile(profile); got != want {
		t.Fatalf("non-provider harness key changed: %q != %q", got, want)
	}
}

// @covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2
func TestStoredProfileUsesAdapterBillingBinding(t *testing.T) {
	profiles := &providerScopeProfiles{
		agents: map[string]*agentsettingsmodels.Agent{
			"claude-acp": {ID: "claude-acp", Name: "claude-acp"},
			"codex-acp":  {ID: "codex-acp", Name: "codex-acp"},
			"unknown":    {ID: "unknown", Name: "unknown"},
		},
	}
	profiles.profiles = map[string]*agentsettingsmodels.AgentProfile{
		"claude-a": {ID: "claude-a", AgentID: "claude-acp", Model: "sonnet", Enabled: true},
		"claude-b": {ID: "claude-b", AgentID: "claude-acp", Model: "opus", Enabled: true},
		"codex":    {ID: "codex", AgentID: "codex-acp", Model: "gpt-5", Enabled: true},
		"unknown":  {ID: "unknown", AgentID: "unknown", Model: "m", Enabled: true},
	}
	methods := map[string]string{"claude-acp": "subscription", "codex-acp": "api_key", "unknown": ""}
	withAdapter := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
	withAdapter.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	withAdapter.SetBillingTypeResolver(func(agentName string) string { return methods[agentName] })

	claudeA := withAdapter.ResourceCircuitKeyForProfile(profiles.profiles["claude-a"])
	claudeB := withAdapter.ResourceCircuitKeyForProfile(profiles.profiles["claude-b"])
	if claudeA != claudeB {
		t.Fatalf("stored profiles with the same adapter billing binding did not share a key: %q != %q", claudeA, claudeB)
	}
	if got := withAdapter.ResourceCircuitKeyForProfile(profiles.profiles["codex"]); got == claudeA {
		t.Fatal("different adapters shared a credential circuit")
	}
	if got, want := withAdapter.ResourceCircuitKeyForProfile(profiles.profiles["unknown"]),
		dynamic.ResourceKey(dynamic.ScopeCredential, "profile:unknown"); got != want {
		t.Fatalf("unknown adapter key = %q, want profile-scoped %q", got, want)
	}

	withoutAdapter := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
	withoutAdapter.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	if got := withoutAdapter.ResourceCircuitKeyForProfile(profiles.profiles["claude-a"]); got == claudeA {
		t.Fatal("missing adapter billing evidence must stay profile-scoped")
	}
}
