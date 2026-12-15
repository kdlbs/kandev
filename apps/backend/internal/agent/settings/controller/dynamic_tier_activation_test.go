package controller

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agent/settings/store"
)

func newDynamicActivationController(t *testing.T) (*Controller, store.DynamicProfileRepository, string) {
	t.Helper()
	ctrl, repo := newSQLiteBackedController(t)
	if err := ctrl.agentRegistry.Register(agents.NewDynamicAgent()); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.agentRegistry.Register(agents.NewClaudeACP()); err != nil {
		t.Fatal(err)
	}
	ctrl.SetDynamicAgentRoutingEnabled(true)
	ctx := context.Background()
	if err := repo.CreateAgent(ctx, &models.Agent{ID: agents.DynamicAgentID, Name: agents.DynamicAgentID}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateAgent(ctx, &models.Agent{ID: "claude-family", Name: "claude-acp"}); err != nil {
		t.Fatal(err)
	}
	candidate := &models.AgentProfile{AgentID: "claude-family", Name: "Claude", AgentDisplayName: "Claude"}
	if err := repo.CreateAgentProfile(ctx, candidate); err != nil {
		t.Fatal(err)
	}
	return ctrl, repo.(store.DynamicProfileRepository), candidate.ID
}

func candidateWithSelection(id string, position int, selection json.RawMessage) dto.DynamicAgentCandidateDTO {
	policy := &dto.DynamicAgentPolicyDTO{
		Version:   1,
		Transient: dto.DynamicErrorPolicyDTO{OnExhausted: "skip"},
		Hard:      dto.DynamicErrorPolicyDTO{OnExhausted: "skip"},
		Selection: selection,
	}
	return dto.DynamicAgentCandidateDTO{Position: position, ExecutionProfileID: id, Enabled: true, Policies: policy}
}

func TestDormantSavedTiersRequireExplicitActivation(t *testing.T) {
	ctrl, dynamicRepo, candidateID := newDynamicActivationController(t)
	ctx := context.Background()
	created, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agents.DynamicAgentID, Name: "Tiered",
		Dynamic: &dto.DynamicAgentProfileDTO{Candidates: []dto.DynamicAgentCandidateDTO{
			candidateWithSelection(candidateID, 0, json.RawMessage(`{"tier":{"mode":"pace","on_failure":"next_tier"},"model":{"note":"kept"}}`)),
		}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Dynamic == nil || created.Dynamic.TiersActivation != models.TiersActivationActive {
		t.Fatalf("created activation = %#v, want active", created.Dynamic)
	}
	doc, routes, err := dynamicRepo.GetDynamicAgentProfile(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	doc.TiersActivation = models.TiersActivationDormant
	if err := dynamicRepo.UpdateDynamicAgentProfile(ctx, doc, created.Dynamic.Version, routes); err != nil {
		t.Fatal(err)
	}
	version := doc.Version
	savedSelection := routes[0].RulesJSON

	// Changing tier selection without an explicit activation is rejected.
	_, err = ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: version, Candidates: []dto.DynamicAgentCandidateDTO{
			candidateWithSelection(candidateID, 0, json.RawMessage(`{"tier":{"mode":"round_robin","on_failure":"next_tier"},"model":{"note":"kept"}}`)),
		}},
	})
	if !errors.Is(err, ErrDynamicProfileRule) {
		t.Fatalf("dormant selection edit error = %v, want rule error", err)
	}
	stored, storedRoutes, err := dynamicRepo.GetDynamicAgentProfile(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.TiersActivation != models.TiersActivationDormant || storedRoutes[0].RulesJSON != savedSelection {
		t.Fatalf("rejected edit mutated stored profile: activation=%q rules=%s", stored.TiersActivation, storedRoutes[0].RulesJSON)
	}

	// Unrelated edits preserve the saved tier metadata and dormant decision.
	updated, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: version, Candidates: []dto.DynamicAgentCandidateDTO{
			candidateWithSelection(candidateID, 0, json.RawMessage(`{"tier":{"mode":"pace","on_failure":"next_tier"},"model":{"note":"kept"}}`)),
		}},
	})
	if err != nil {
		t.Fatalf("unrelated update: %v", err)
	}
	if updated.Dynamic.TiersActivation != models.TiersActivationDormant {
		t.Fatalf("unrelated update activation = %q, want dormant", updated.Dynamic.TiersActivation)
	}

	// Explicit activation persists on the existing profile and allows the
	// selection change.
	activate := true
	activated, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: updated.Dynamic.Version, ActivateTiers: &activate, Candidates: []dto.DynamicAgentCandidateDTO{
			candidateWithSelection(candidateID, 0, json.RawMessage(`{"tier":{"mode":"round_robin","on_failure":"next_tier"},"model":{"note":"kept"}}`)),
		}},
	})
	if err != nil {
		t.Fatalf("activate update: %v", err)
	}
	if activated.Dynamic.TiersActivation != models.TiersActivationActive {
		t.Fatalf("activated state = %q, want active", activated.Dynamic.TiersActivation)
	}
	reloaded, reloadedRoutes, err := dynamicRepo.GetDynamicAgentProfile(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.TiersActivation != models.TiersActivationActive {
		t.Fatalf("reloaded activation = %q, want active", reloaded.TiersActivation)
	}
	var policy struct {
		Selection map[string]json.RawMessage `json:"selection"`
	}
	if err := json.Unmarshal([]byte(reloadedRoutes[0].RulesJSON), &policy); err != nil {
		t.Fatalf("decode reloaded rules: %v", err)
	}
	if string(policy.Selection["tier"]) != `{"mode":"round_robin","on_failure":"next_tier"}` ||
		string(policy.Selection["model"]) != `{"note":"kept"}` {
		t.Fatalf("activated selection = %s", reloadedRoutes[0].RulesJSON)
	}
}

func TestLegacyProfileCanAddTiersAndBecomesActive(t *testing.T) {
	ctrl, _, candidateID := newDynamicActivationController(t)
	ctx := context.Background()
	created, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agents.DynamicAgentID, Name: "Flat",
		Dynamic: &dto.DynamicAgentProfileDTO{Candidates: []dto.DynamicAgentCandidateDTO{
			candidateWithSelection(candidateID, 0, nil),
		}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Dynamic.TiersActivation != models.TiersActivationLegacy {
		t.Fatalf("flat activation = %q, want legacy", created.Dynamic.TiersActivation)
	}
	updated, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: created.Dynamic.Version, Candidates: []dto.DynamicAgentCandidateDTO{
			candidateWithSelection(candidateID, 0, json.RawMessage(`{"tier":{"mode":"order","on_failure":"same_tier_next"}}`)),
		}},
	})
	if err != nil {
		t.Fatalf("add tier: %v", err)
	}
	if updated.Dynamic.TiersActivation != models.TiersActivationActive {
		t.Fatalf("activation after adding tier = %q, want active", updated.Dynamic.TiersActivation)
	}
}
