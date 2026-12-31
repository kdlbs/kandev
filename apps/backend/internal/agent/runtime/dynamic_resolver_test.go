package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agent/settings/store"
)

// @covers AC-AGENTS-PROVIDER-ERROR-SIGNATURES-002.5
func TestKeywordAccountContextSeparatesLiteralCredentialHomes(t *testing.T) {
	profile := &agentsettingsmodels.AgentProfile{
		ID: "concrete-profile", AgentID: "concrete", Enabled: true,
		EnvVars: []agentsettingsmodels.ProfileEnvVar{{Key: "HOME", Value: "/accounts/first"}},
	}
	r := NewProfileExecutionResolver(&dynamicResolverTestProfiles{concrete: profile}, dynamic.NewEngine(), true)
	r.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	first := r.ProviderKeywordContext(context.Background(), profile.ID)
	profile.EnvVars[0].Value = "/accounts/second"
	second := r.ProviderKeywordContext(context.Background(), profile.ID)
	if first.AccountID != "" && first.AccountID == second.AccountID {
		t.Fatal("different literal launch homes share an account suspension identity")
	}
}

// @covers AC-AGENTS-PROVIDER-ERROR-SIGNATURES-002.5
func TestKeywordAccountBindingUsesSessionContextAndSharesKnownAccounts(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic", AgentID: agents.DynamicAgentID, Enabled: true},
		concrete: &agentsettingsmodels.AgentProfile{ID: "first", AgentID: "family", Model: "model-a", Enabled: true},
		bound:    &agentsettingsmodels.AgentProfile{ID: "same-account", AgentID: "family", Model: "model-b", Enabled: true},
		office:   &agentsettingsmodels.AgentProfile{ID: "unknown-account", AgentID: "family", Model: "model-c", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{
			{ExecutionProfileID: "first", Enabled: true},
			{ExecutionProfileID: "same-account", Enabled: true},
			{ExecutionProfileID: "unknown-account", Enabled: true},
		},
	}
	r := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), false)
	r.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	calls := 0
	r.SetKeywordCredentialBindingResolver(func(_ context.Context, sessionID string, profile *agentsettingsmodels.AgentProfile, _ string) dynamic.CredentialBindingDescriptor {
		calls++
		if sessionID != "session" || profile.ID == "unknown-account" {
			return dynamic.CredentialBindingDescriptor{}
		}
		return dynamic.CredentialBindingDescriptor{
			AgentFamilyID: "family", AuthenticationMethod: "subscription",
			CredentialSourceKind: "agent_credentials", CredentialLocator: "known-home",
			ExecutorNamespace: "local", AuthorizationScope: "agent_runtime",
		}
	})
	if got := r.ProviderKeywordContext(ctx, "first", "session"); got.AccountID != "" || calls != 0 {
		t.Fatal("OFF consulted launch credential context")
	}
	if _, err := r.LoadDynamicProfileForSession(ctx, "session", "dynamic"); err == nil || calls != 0 {
		t.Fatal("OFF candidate loader consulted launch credential context")
	}
	r.SetEnabled(true)
	if got := r.ProviderKeywordContext(ctx, "first"); got.AccountID != "" || calls != 0 {
		t.Fatal("sessionless context inferred an account")
	}
	first := r.ProviderKeywordContext(ctx, "first", "session")
	second := r.ProviderKeywordContext(ctx, "same-account", "session")
	unknown := r.ProviderKeywordContext(ctx, "unknown-account", "session")
	if first.AccountID == "" || first.AccountID != second.AccountID || unknown.AccountID != "" {
		t.Fatal("known shared binding or unknown isolation was lost")
	}
	first.Enabled, first.Diagnostic = true, true
	failure := routingerr.Classify(routingerr.Input{
		Phase: routingerr.PhasePromptSend, KeywordContext: first, Stderr: "API Error: balance insufficient",
	})
	if failure.Keyword == nil || failure.Keyword.Scope != "account" {
		t.Fatalf("known account limit not classified at account scope: %+v", failure)
	}
	selected, err := r.Resolve(ctx, "session", "dynamic", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	decision, err := r.NewConductor(nil).RouteAfterFailure(ctx, "session", "dynamic", "first", selected.Generation, failure)
	if err != nil || decision.ExecutionProfileID != "unknown-account" {
		t.Fatalf("same-account sibling was not skipped by actual conductor: %+v, %v", decision, err)
	}
}

func TestKeywordAccountContextRejectsIncompleteLaunchBinding(t *testing.T) {
	profile := &agentsettingsmodels.AgentProfile{ID: "candidate", AgentID: "family"}
	r := NewProfileExecutionResolver(&dynamicResolverTestProfiles{concrete: profile}, dynamic.NewEngine(), true)
	r.SetCredentialBindingResolver(dynamic.NewCredentialBindingResolver([]byte("test-installation")))
	r.SetKeywordCredentialBindingResolver(func(context.Context, string, *agentsettingsmodels.AgentProfile, string) dynamic.CredentialBindingDescriptor {
		return dynamic.CredentialBindingDescriptor{
			AgentFamilyID: "family", AuthenticationMethod: "subscription",
			CredentialSourceKind: "agent_credentials", CredentialLocator: "known-home",
		}
	})
	if got := r.ProviderKeywordContext(context.Background(), profile.ID, "session"); got.AccountID != "" || got.Tier != "" {
		t.Fatal("missing executor namespace established account context")
	}
}

func TestResolveRouteActionRejectsManualRetryAfterRecoveryClaim(t *testing.T) {
	ctx := context.Background()
	resolver, engine, generation := newRetryingRouteActionResolver(t)
	_, err := resolver.ResolveRouteAction(
		ctx, "session-retry", "dynamic-profile", "concrete-profile", generation, "retry",
	)
	if !errors.Is(err, dynamic.ErrRecoveryPending) {
		t.Fatalf("ResolveRouteAction error = %v, want recovery pending", err)
	}
	state, ok := engine.State("session-retry")
	if !ok || state.Generation != generation || state.Status != "retrying" {
		t.Fatalf("route state = %#v, ok=%v, want unchanged claimed state", state, ok)
	}
}

func TestResolveRouteActionRejectsSkipAfterRecoveryClaim(t *testing.T) {
	resolver, _, generation := newRetryingRouteActionResolver(t)
	_, err := resolver.ResolveRouteAction(
		context.Background(), "session-retry", "dynamic-profile", "concrete-profile", generation, "skip",
	)
	if !errors.Is(err, dynamic.ErrRecoveryPending) {
		t.Fatalf("ResolveRouteAction error = %v, want recovery pending", err)
	}
}

func TestMarkRouteActionRequiredUnblocksRetryAndSkipAfterFailedLaunch(t *testing.T) {
	ctx := context.Background()
	resolver, engine, generation := newRetryingRouteActionResolver(t)

	// Simulate the launch-failure handler's sync (dynamic_policy_recovery.go
	// and dynamic_routing.go both call this after a resumed launch fails).
	if err := resolver.MarkRouteRecoveryActionRequired(ctx, "session-retry", generation); err != nil {
		t.Fatalf("MarkRouteRecoveryActionRequired: %v", err)
	}
	state, ok := engine.State("session-retry")
	if !ok || state.Status != "action_required" {
		t.Fatalf("route state after sync = %#v, ok=%v, want action_required", state, ok)
	}

	if _, err := resolver.ResolveRouteAction(
		ctx, "session-retry", "dynamic-profile", "concrete-profile", generation, "retry",
	); err != nil {
		t.Fatalf("ResolveRouteAction retry after sync = %v, want success", err)
	}
}

func TestResolveRouteActionReclaimsRetryingRouteAfterRestart(t *testing.T) {
	ctx := context.Background()
	_, firstEngine, generation := newRetryingRouteActionResolver(t)
	persisted, ok := firstEngine.State("session-retry")
	if !ok || persisted.Status != "retrying" {
		t.Fatalf("precondition route state = %#v, ok=%v", persisted, ok)
	}

	restartedEngine := dynamic.NewEngine(dynamic.WithStateLoader(&singleRouteStateLoader{state: persisted}))
	profiles := &dynamicResolverTestProfiles{
		logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{{
			DynamicProfileID: "dynamic-profile", ExecutionProfileID: "concrete-profile", Enabled: true,
		}},
	}
	restartedResolver := NewProfileExecutionResolver(profiles, restartedEngine, true)

	result, err := restartedResolver.ResolveRouteAction(
		ctx, "session-retry", "dynamic-profile", "concrete-profile", generation, "retry",
	)
	if err != nil {
		t.Fatalf("ResolveRouteAction after restart: %v", err)
	}
	if result.Generation != generation+1 || result.ExecutionProfileID != "concrete-profile" || result.Decision.Status != "starting" {
		t.Fatalf("result = %+v, want new generation %d on same candidate", result, generation+1)
	}
	state, ok := restartedEngine.State("session-retry")
	if !ok || state.Generation != generation+1 || state.Status != "starting" {
		t.Fatalf("restarted route state = %#v, ok=%v, want fenced successor", state, ok)
	}
}

func TestResolveRouteActionRetriesFlatWaitingRouteAfterAccountHoldRelease(t *testing.T) {
	ctx := context.Background()
	for _, testCase := range []struct {
		name       string
		activation string
		rulesJSON  string
	}{
		{name: "legacy flat", activation: agentsettingsmodels.TiersActivationLegacy},
		{
			name:       "dormant tiers",
			activation: agentsettingsmodels.TiersActivationDormant,
			rulesJSON:  tierActivationPolicyPrefix + `{"tier":{"mode":"order","on_failure":"same_tier_next"}}}`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			const sessionID = "session-flat-waiting"
			profiles := &dynamicResolverTestProfiles{
				logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true},
				concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
				dynamic: &agentsettingsmodels.DynamicAgentProfile{
					ProfileID: "dynamic-profile", Version: 1, TiersActivation: testCase.activation,
				},
				routes: []agentsettingsmodels.DynamicAgentRoute{{
					DynamicProfileID: "dynamic-profile", ExecutionProfileID: "concrete-profile",
					Enabled: true, RulesJSON: testCase.rulesJSON,
				}},
			}
			resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
			profileConfig, err := resolver.LoadDynamicProfileForSession(ctx, sessionID, "dynamic-profile")
			if err != nil {
				t.Fatalf("LoadDynamicProfileForSession: %v", err)
			}
			if !profileConfig.LegacyFlat {
				t.Fatal("test profile did not keep flat traversal")
			}
			if err := resolver.engine.HoldAccountBlock("concrete-profile", routingerr.CodeAccountBlocked); err != nil {
				t.Fatalf("HoldAccountBlock: %v", err)
			}
			if _, err := resolver.engine.Select(sessionID, profileConfig, 0, ""); err == nil {
				t.Fatal("Select succeeded while the only candidate was account-blocked")
			}
			waiting, exists, err := resolver.engine.LoadState(ctx, sessionID)
			if err != nil || !exists || waiting.Status != "waiting" || waiting.ExecutionProfileID != "" {
				t.Fatalf("waiting state = %#v exists=%v err=%v", waiting, exists, err)
			}
			if released, err := resolver.engine.ReleaseAccountBlock("concrete-profile"); err != nil || !released {
				t.Fatalf("ReleaseAccountBlock = %v, %v; want released", released, err)
			}

			result, err := resolver.ResolveRouteAction(
				ctx, sessionID, "dynamic-profile", "", waiting.Generation, "retry",
			)
			if err != nil {
				t.Fatalf("ResolveRouteAction retry after hold release: %v", err)
			}
			if result.ExecutionProfileID != "concrete-profile" ||
				result.Generation != waiting.Generation+1 || result.Decision.Status != "starting" {
				t.Fatalf("result = %+v, want concrete-profile generation %d starting", result, waiting.Generation+1)
			}
		})
	}
}

// TestResolveExecutionFollowsOfficeBinding reproduces the Office defect where
// a CEO row inherits agent_id=dynamic but has no dynamic profile of its own.
// The binding names the dynamic profile that owns the route, while the Office
// ID stays the logical profile.

func TestExistingExecutionIsCandidateFollowsOfficeBindingChange(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		office: &agentsettingsmodels.AgentProfile{
			ID: "ceo-office", AgentID: agents.DynamicAgentID, Enabled: true,
			ExecutionAgentProfileID: "dynamic-a",
		},
		concrete: &agentsettingsmodels.AgentProfile{ID: "old-candidate", AgentID: "concrete", Enabled: true},
		extraProfiles: map[string]*agentsettingsmodels.AgentProfile{
			"new-candidate": {ID: "new-candidate", AgentID: "concrete", Enabled: true},
			"dynamic-a":     {ID: "dynamic-a", AgentID: agents.DynamicAgentID, Enabled: true},
			"dynamic-b":     {ID: "dynamic-b", AgentID: agents.DynamicAgentID, Enabled: true},
		},
		dynamicProfiles: map[string]*agentsettingsmodels.DynamicAgentProfile{
			"dynamic-a": {ProfileID: "dynamic-a", Version: 1},
			"dynamic-b": {ProfileID: "dynamic-b", Version: 1},
		},
		routesByProfile: map[string][]agentsettingsmodels.DynamicAgentRoute{
			"dynamic-a": {{DynamicProfileID: "dynamic-a", ExecutionProfileID: "old-candidate", Enabled: true}},
			"dynamic-b": {{DynamicProfileID: "dynamic-b", ExecutionProfileID: "new-candidate", Enabled: true}},
		},
	}
	resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
	valid, err := resolver.ExistingExecutionIsCandidate(ctx, "session-office", "ceo-office", "old-candidate")
	if err != nil || !valid {
		t.Fatalf("dynamic-a old candidate = %v, %v; want true", valid, err)
	}
	profiles.office.ExecutionAgentProfileID = "dynamic-b"
	valid, err = resolver.ExistingExecutionIsCandidate(ctx, "session-office", "ceo-office", "old-candidate")
	if err != nil || valid {
		t.Fatalf("dynamic-b old candidate = %v, %v; want false", valid, err)
	}
	valid, err = resolver.ExistingExecutionIsCandidate(ctx, "session-office", "ceo-office", "new-candidate")
	if err != nil || !valid {
		t.Fatalf("dynamic-b new candidate = %v, %v; want true", valid, err)
	}
}

func TestResolveExecutionFollowsOfficeBinding(t *testing.T) {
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

	result, err := resolver.Resolve(ctx, "session-office", "ceo-office", 0, "")
	if err != nil {
		t.Fatalf("Resolve office profile: %v", err)
	}
	if result.LogicalProfileID != "ceo-office" || result.ExecutionProfileID != "concrete-profile" {
		t.Fatalf("result = %+v, want logical ceo-office concrete concrete-profile", result)
	}
}

func TestResolveOfficeDynamicBindingWhileRoutingDisabledUsesFirstEnabledCandidate(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		office: &agentsettingsmodels.AgentProfile{
			ID: "ceo-office", AgentID: agents.DynamicAgentID, Enabled: true,
			ExecutionAgentProfileID: "dynamic-profile",
		},
		dynamicProfiles: map[string]*agentsettingsmodels.DynamicAgentProfile{
			"dynamic-profile": {ProfileID: "dynamic-profile", Version: 1},
		},
		routesByProfile: map[string][]agentsettingsmodels.DynamicAgentRoute{
			"dynamic-profile": {
				{DynamicProfileID: "dynamic-profile", ExecutionProfileID: "disabled-candidate", Enabled: false},
				{DynamicProfileID: "dynamic-profile", ExecutionProfileID: "first-enabled", Enabled: true},
				{DynamicProfileID: "dynamic-profile", ExecutionProfileID: "second-enabled", Enabled: true},
			},
		},
		extraProfiles: map[string]*agentsettingsmodels.AgentProfile{
			"dynamic-profile":    {ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true},
			"disabled-candidate": {ID: "disabled-candidate", AgentID: "concrete", Model: "disabled", Enabled: true},
			"first-enabled":      {ID: "first-enabled", AgentID: "concrete", Model: "first", Enabled: true},
			"second-enabled":     {ID: "second-enabled", AgentID: "concrete", Model: "second", Enabled: true},
		},
	}
	resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), false)
	if err := resolver.ValidateProfile(ctx, "ceo-office"); err != nil {
		t.Fatalf("ValidateProfile Office binding: %v", err)
	}
	if err := resolver.ValidateProfile(ctx, "dynamic-profile"); !errors.Is(err, ErrDynamicRoutingDisabled) {
		t.Fatalf("ValidateProfile direct dynamic profile = %v, want ErrDynamicRoutingDisabled", err)
	}
	for name, resolve := range map[string]func() (ProfileExecution, error){
		"resolve": func() (ProfileExecution, error) {
			return resolver.Resolve(ctx, "session-office", "ceo-office", 0, "")
		},
		"resume": func() (ProfileExecution, error) {
			return resolver.ResolveExisting(ctx, "session-office", "ceo-office", "second-enabled", 5, 1, "resume")
		},
		"failure": func() (ProfileExecution, error) {
			return resolver.ResolveExecutionAfterFailure(ctx, "session-office", "ceo-office", "second-enabled", 5, nil)
		},
	} {
		resolved, err := resolve()
		if err != nil {
			t.Fatalf("%s Office binding while disabled: %v", name, err)
		}
		if resolved.ExecutionProfileID != "first-enabled" || resolved.LogicalProfileID != "ceo-office" || resolved.Generation != 0 {
			t.Fatalf("%s resolved = %+v, want first-enabled with no route generation", name, resolved)
		}
	}
	details, err := resolver.ResolveExecutionDetails(ctx, "native:office-run-session:s1", "ceo-office")
	if err != nil || details.ExecutionProfileID != "first-enabled" {
		t.Fatalf("ResolveExecutionDetails = %+v, %v", details, err)
	}
	preview, err := resolver.PreviewExecutionProfile(ctx, "ceo-office")
	if err != nil || preview != "first-enabled" {
		t.Fatalf("PreviewExecutionProfile = %q, %v", preview, err)
	}
	if _, err := resolver.Resolve(ctx, "session-dynamic", "dynamic-profile", 0, ""); !errors.Is(err, ErrDynamicRoutingDisabled) {
		t.Fatalf("direct dynamic resolve = %v, want ErrDynamicRoutingDisabled", err)
	}
}

func TestResolveExecutionAfterFailureFollowsConcreteOfficeBinding(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		office: &agentsettingsmodels.AgentProfile{
			ID: "ceo-office", AgentID: "concrete", Enabled: true,
			ExecutionAgentProfileID: "concrete-profile",
		},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "unused-dynamic", Version: 1},
	}
	resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), false)

	result, err := resolver.ResolveExecutionAfterFailure(ctx, "session-office", "ceo-office", "concrete-profile", 0, nil)
	if err != nil {
		t.Fatalf("ResolveExecutionAfterFailure office profile: %v", err)
	}
	if result.LogicalProfileID != "ceo-office" || result.ExecutionProfileID != "concrete-profile" {
		t.Fatalf("result = %+v, want logical ceo-office concrete concrete-profile", result)
	}
}

func TestResetCircuitFailuresRespectsDynamicRoutingFlag(t *testing.T) {
	ctx := context.Background()
	engine := dynamic.NewEngine()
	profiles := &dynamicResolverTestProfiles{
		logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{{
			DynamicProfileID: "dynamic-profile", ExecutionProfileID: "concrete-profile", Enabled: true,
		}},
	}
	resolver := NewProfileExecutionResolver(profiles, engine, true)
	execution, err := resolver.Resolve(ctx, "session-reset", "dynamic-profile", 0, "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	key := dynamic.ResourceKey(dynamic.ScopeProfile, "concrete-profile")
	engine.Circuits().OpenFailure(key, dynamic.FailureOpen{Code: routingerr.CodeRateLimited, Now: time.Now()})
	if got := engine.Circuits().Snapshots()[0].Failures; got != 1 {
		t.Fatalf("test circuit history was not established: %d", got)
	}

	resolver.SetEnabled(false)
	cleared, err := resolver.ResetCircuitFailures(ctx, "session-reset", "dynamic-profile", execution.ExecutionProfileID, execution.Generation)
	if err != nil || cleared {
		t.Fatalf("disabled ResetCircuitFailures = (%v, %v), want no mutation", cleared, err)
	}
	if got := engine.Circuits().Snapshots()[0].Failures; got != 1 {
		t.Fatalf("disabled routing reset failure count to %d", got)
	}

	resolver.SetEnabled(true)
	cleared, err = resolver.ResetCircuitFailures(ctx, "session-reset", "dynamic-profile", execution.ExecutionProfileID, execution.Generation)
	if err != nil {
		t.Fatalf("enabled ResetCircuitFailures: %v", err)
	}
	if !cleared || engine.Circuits().Snapshots()[0].Failures != 0 {
		t.Fatalf("enabled routing did not reset failure count: cleared=%v snapshots=%+v", cleared, engine.Circuits().Snapshots())
	}
}

// TestResolveExecutionFailsClosedWhenOfficeBindingDisabled covers the disabled
// bound profile: the binding still names a dynamic profile with a live route
// document, but that profile is no longer enabled, so resolution fails closed
// instead of launching through its candidates.
func TestResolveExecutionFailsClosedWhenOfficeBindingDisabled(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		office: &agentsettingsmodels.AgentProfile{
			ID: "ceo-office", AgentID: agents.DynamicAgentID, Enabled: true,
			ExecutionAgentProfileID: "disabled-dynamic",
		},
		bound:    &agentsettingsmodels.AgentProfile{ID: "disabled-dynamic", AgentID: agents.DynamicAgentID, Enabled: false},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "disabled-dynamic", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{{
			DynamicProfileID: "disabled-dynamic", ExecutionProfileID: "concrete-profile", Enabled: true,
		}},
	}
	resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)

	if _, err := resolver.Resolve(ctx, "session-office", "ceo-office", 0, ""); err == nil {
		t.Fatal("Resolve succeeded with a disabled office binding")
	}
}

func TestResolveExecutionFailsClosedWhenOfficeBindingMissing(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		logical: &agentsettingsmodels.AgentProfile{
			ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true,
		},
		office: &agentsettingsmodels.AgentProfile{
			ID: "ceo-office", AgentID: agents.DynamicAgentID, Enabled: true,
			ExecutionAgentProfileID: "deleted-dynamic-profile",
		},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1},
	}
	resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)

	if _, err := resolver.Resolve(ctx, "session-office", "ceo-office", 0, ""); err == nil {
		t.Fatal("Resolve succeeded with a dangling office binding")
	}
}

func TestResolveExecutionFailsClosedWhenBoundDynamicSourceUnavailable(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*agentsettingsmodels.AgentProfile, *agentsettingsmodels.AgentProfile)
	}{
		{
			name:   "disabled",
			mutate: func(source, _ *agentsettingsmodels.AgentProfile) { source.Enabled = false },
		},
		{
			name: "deleted",
			mutate: func(source, _ *agentsettingsmodels.AgentProfile) {
				deletedAt := time.Now().UTC()
				source.DeletedAt = &deletedAt
			},
		},
		{
			name: "foreign workspace",
			mutate: func(source, office *agentsettingsmodels.AgentProfile) {
				source.WorkspaceID = "ws-foreign"
				office.WorkspaceID = "ws-office"
			},
		},
		{
			name:   "wrong profile family",
			mutate: func(source, _ *agentsettingsmodels.AgentProfile) { source.AgentID = "concrete-agent" },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := &agentsettingsmodels.AgentProfile{
				ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true,
			}
			office := &agentsettingsmodels.AgentProfile{
				ID: "ceo-office", AgentID: agents.DynamicAgentID, Enabled: true,
				ExecutionAgentProfileID: source.ID,
			}
			tc.mutate(source, office)
			profiles := &dynamicResolverTestProfiles{
				logical: source, office: office,
				concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
				dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: source.ID, Version: 1},
				routes: []agentsettingsmodels.DynamicAgentRoute{{
					DynamicProfileID: source.ID, ExecutionProfileID: "concrete-profile", Enabled: true,
				}},
			}
			resolver := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)
			if _, err := resolver.Resolve(context.Background(), "session-office", office.ID, 0, ""); err == nil {
				t.Fatal("Resolve succeeded with an unavailable bound dynamic source")
			}
		})
	}
}

type singleRouteStateLoader struct {
	state dynamic.RouteState
}

func (l *singleRouteStateLoader) LoadRouteState(_ context.Context, sessionID string) (*dynamic.RouteState, error) {
	if sessionID != l.state.SessionID {
		return nil, nil
	}
	state := l.state
	return &state, nil
}

func newRetryingRouteActionResolver(t *testing.T) (*ProfileExecutionResolver, *dynamic.Engine, int64) {
	t.Helper()
	ctx := context.Background()
	engine := dynamic.NewEngine()
	document := routingpolicy.DefaultDocument()
	document.Transient.Retry = routingpolicy.RetryPolicy{
		Enabled: true, MaxRetries: 1, InitialIntervalSeconds: 60,
	}
	profile := dynamic.Profile{ID: "dynamic-profile", Version: 1, Candidates: []dynamic.Candidate{
		{ID: "concrete-profile", Enabled: true, Policies: document},
	}}
	initial, err := engine.Select("session-retry", profile, 0, "")
	if err != nil {
		t.Fatalf("initial Select: %v", err)
	}
	if _, err := engine.ApplyFailure(
		"session-retry", profile, initial.Generation, initial.ExecutionProfileID,
		&routingerr.Error{Code: routingerr.CodeRateLimited, Class: routingerr.ClassTransient, FallbackAllowed: true},
	); !errors.Is(err, dynamic.ErrRecoveryPending) {
		t.Fatalf("ApplyFailure error = %v, want recovery pending", err)
	}
	if _, err := engine.ResumePendingNow(ctx, "session-retry", initial.Generation); err != nil {
		t.Fatalf("ResumePendingNow: %v", err)
	}

	profiles := &dynamicResolverTestProfiles{
		logical:  &agentsettingsmodels.AgentProfile{ID: "dynamic-profile", AgentID: agents.DynamicAgentID, Enabled: true},
		concrete: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete", Enabled: true},
		dynamic:  &agentsettingsmodels.DynamicAgentProfile{ProfileID: "dynamic-profile", Version: 1},
		routes: []agentsettingsmodels.DynamicAgentRoute{{
			DynamicProfileID: "dynamic-profile", ExecutionProfileID: "concrete-profile", Enabled: true,
		}},
	}
	return NewProfileExecutionResolver(profiles, engine, true), engine, initial.Generation
}

type dynamicResolverTestProfiles struct {
	store.Repository
	store.DynamicProfileRepository
	logical         *agentsettingsmodels.AgentProfile
	office          *agentsettingsmodels.AgentProfile
	bound           *agentsettingsmodels.AgentProfile
	concrete        *agentsettingsmodels.AgentProfile
	dynamic         *agentsettingsmodels.DynamicAgentProfile
	routes          []agentsettingsmodels.DynamicAgentRoute
	extraProfiles   map[string]*agentsettingsmodels.AgentProfile
	dynamicProfiles map[string]*agentsettingsmodels.DynamicAgentProfile
	routesByProfile map[string][]agentsettingsmodels.DynamicAgentRoute
}

func (p *dynamicResolverTestProfiles) GetAgentProfile(_ context.Context, id string) (*agentsettingsmodels.AgentProfile, error) {
	switch {
	case p.bound != nil && id == p.bound.ID:
		return p.bound, nil
	case p.logical != nil && id == p.logical.ID:
		return p.logical, nil
	case p.office != nil && id == p.office.ID:
		return p.office, nil
	case p.concrete != nil && id == p.concrete.ID:
		return p.concrete, nil
	case p.extraProfiles != nil && p.extraProfiles[id] != nil:
		return p.extraProfiles[id], nil
	default:
		return nil, errors.New("profile not found")
	}
}

func (p *dynamicResolverTestProfiles) GetAgent(_ context.Context, id string) (*agentsettingsmodels.Agent, error) {
	if id == agents.DynamicAgentID {
		return &agentsettingsmodels.Agent{ID: id, Name: agents.DynamicAgentID}, nil
	}
	return &agentsettingsmodels.Agent{ID: id, Name: "concrete"}, nil
}

func (p *dynamicResolverTestProfiles) GetDynamicAgentProfile(
	_ context.Context, profileID string,
) (*agentsettingsmodels.DynamicAgentProfile, []agentsettingsmodels.DynamicAgentRoute, error) {
	if p.dynamicProfiles != nil {
		profile := p.dynamicProfiles[profileID]
		if profile == nil {
			return nil, nil, errors.New("dynamic profile not found")
		}
		return profile, p.routesByProfile[profileID], nil
	}
	if profileID != p.dynamic.ProfileID {
		return nil, nil, errors.New("dynamic profile not found")
	}
	return p.dynamic, p.routes, nil
}

func TestProfileAgentIDReturnsConcreteProfileAgent(t *testing.T) {
	ctx := context.Background()
	profiles := &dynamicResolverTestProfiles{
		concrete: &agentsettingsmodels.AgentProfile{ID: "codex-profile", AgentID: "codex-acp", Enabled: true},
		bound:    &agentsettingsmodels.AgentProfile{ID: "agentless-profile", Enabled: true},
	}
	r := NewProfileExecutionResolver(profiles, dynamic.NewEngine(), true)

	agent, err := r.ProfileAgentID(ctx, "codex-profile")
	if err != nil || agent != "codex-acp" {
		t.Fatalf("ProfileAgentID = (%q, %v), want (%q, nil)", agent, err, "codex-acp")
	}
	if _, err := r.ProfileAgentID(ctx, "agentless-profile"); err == nil {
		t.Fatal("profile without an agent returned no error")
	}
	if _, err := r.ProfileAgentID(ctx, "missing-profile"); err == nil {
		t.Fatal("missing profile returned no error")
	}
}
