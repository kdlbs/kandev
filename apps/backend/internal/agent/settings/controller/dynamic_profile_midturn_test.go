package controller

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agent/settings/store"
)

func TestDynamicProfileMidTurnFailoverSettingDefaultsOffAndRoundTrips(t *testing.T) {
	ctrl, repo := newSQLiteBackedController(t)
	if err := ctrl.agentRegistry.Register(agents.NewDynamicAgent()); err != nil {
		t.Fatalf("register dynamic agent: %v", err)
	}
	if err := ctrl.agentRegistry.Register(agents.NewClaudeACP()); err != nil {
		t.Fatalf("register concrete agent: %v", err)
	}
	ctrl.SetDynamicAgentRoutingEnabled(true)
	ctx := context.Background()
	if err := repo.CreateAgent(ctx, &models.Agent{ID: agents.DynamicAgentID, Name: agents.DynamicAgentID}); err != nil {
		t.Fatalf("create dynamic family: %v", err)
	}
	if err := repo.CreateAgent(ctx, &models.Agent{ID: "claude-family", Name: "claude-acp"}); err != nil {
		t.Fatalf("create concrete family: %v", err)
	}
	candidate := &models.AgentProfile{AgentID: "claude-family", Name: "Claude", AgentDisplayName: "Claude"}
	if err := repo.CreateAgentProfile(ctx, candidate); err != nil {
		t.Fatalf("create candidate: %v", err)
	}
	candidates := []dto.DynamicAgentCandidateDTO{{Position: 0, ExecutionProfileID: candidate.ID, Enabled: true}}

	created, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agents.DynamicAgentID,
		Name:    "Balanced",
		Dynamic: &dto.DynamicAgentProfileDTO{Candidates: candidates},
	})
	if err != nil {
		t.Fatalf("create dynamic profile: %v", err)
	}
	if created.Dynamic == nil || created.Dynamic.MidTurnFailoverEnabled == nil || *created.Dynamic.MidTurnFailoverEnabled {
		t.Fatalf("created dynamic = %#v, want the setting present and off", created.Dynamic)
	}
	dynamicRepo := repo.(store.DynamicProfileRepository)
	assertStored := func(wantVersion int64, want bool) {
		t.Helper()
		stored, _, err := dynamicRepo.GetDynamicAgentProfile(ctx, created.ID)
		if err != nil {
			t.Fatalf("read dynamic profile: %v", err)
		}
		if stored.Version != wantVersion || stored.MidTurnFailoverEnabled != want {
			t.Fatalf("stored = version %d failover %v, want version %d failover %v",
				stored.Version, stored.MidTurnFailoverEnabled, wantVersion, want)
		}
	}
	assertStored(1, false)

	enabled := true
	updated, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID:      created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: 1, Candidates: candidates, MidTurnFailoverEnabled: &enabled},
	})
	if err != nil {
		t.Fatalf("enable mid-turn failover: %v", err)
	}
	if updated.Dynamic.MidTurnFailoverEnabled == nil || !*updated.Dynamic.MidTurnFailoverEnabled {
		t.Fatalf("updated dynamic = %#v, want the setting on", updated.Dynamic)
	}
	assertStored(2, true)

	// A client that omits the setting keeps the stored value.
	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID:      created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: 2, Candidates: candidates},
	}); err != nil {
		t.Fatalf("update without the setting: %v", err)
	}
	assertStored(3, true)

	// A stale editor cannot turn it off.
	disabled := false
	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID:      created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: 2, Candidates: candidates, MidTurnFailoverEnabled: &disabled},
	}); !errors.Is(err, ErrDynamicProfileVersionConflict) {
		t.Fatalf("stale update error = %v, want version conflict", err)
	}
	assertStored(3, true)
}

func TestDynamicProfileFailedRouteAutoRetrySettingDefaultsAndValidates(t *testing.T) {
	ctrl, repo := newSQLiteBackedController(t)
	if err := ctrl.agentRegistry.Register(agents.NewDynamicAgent()); err != nil {
		t.Fatalf("register dynamic agent: %v", err)
	}
	if err := ctrl.agentRegistry.Register(agents.NewClaudeACP()); err != nil {
		t.Fatalf("register concrete agent: %v", err)
	}
	ctrl.SetDynamicAgentRoutingEnabled(true)
	ctx := context.Background()
	if err := repo.CreateAgent(ctx, &models.Agent{ID: agents.DynamicAgentID, Name: agents.DynamicAgentID}); err != nil {
		t.Fatalf("create dynamic family: %v", err)
	}
	if err := repo.CreateAgent(ctx, &models.Agent{ID: "claude-family", Name: "claude-acp"}); err != nil {
		t.Fatalf("create concrete family: %v", err)
	}
	candidate := &models.AgentProfile{AgentID: "claude-family", Name: "Claude", AgentDisplayName: "Claude"}
	if err := repo.CreateAgentProfile(ctx, candidate); err != nil {
		t.Fatalf("create candidate: %v", err)
	}
	candidates := []dto.DynamicAgentCandidateDTO{{Position: 0, ExecutionProfileID: candidate.ID, Enabled: true}}

	tooMany := 4
	if _, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agents.DynamicAgentID, Name: "Invalid",
		Dynamic: &dto.DynamicAgentProfileDTO{Candidates: candidates, FailedRouteAutoRetryMax: &tooMany},
	}); !errors.Is(err, ErrDynamicProfileRule) {
		t.Fatalf("create with limit 4 error = %v, want %v", err, ErrDynamicProfileRule)
	}

	created, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agents.DynamicAgentID, Name: "Balanced",
		Dynamic: &dto.DynamicAgentProfileDTO{Candidates: candidates},
	})
	if err != nil {
		t.Fatalf("create dynamic profile: %v", err)
	}
	if created.Dynamic.FailedRouteAutoRetryEnabled == nil || *created.Dynamic.FailedRouteAutoRetryEnabled ||
		created.Dynamic.FailedRouteAutoRetryMax == nil || *created.Dynamic.FailedRouteAutoRetryMax != 1 {
		t.Fatalf("created dynamic = %#v, want the retry off with limit 1", created.Dynamic)
	}
	dynamicRepo := repo.(store.DynamicProfileRepository)
	assertStored := func(wantVersion int64, wantEnabled bool, wantMax int) {
		t.Helper()
		stored, _, err := dynamicRepo.GetDynamicAgentProfile(ctx, created.ID)
		if err != nil {
			t.Fatalf("read dynamic profile: %v", err)
		}
		if stored.Version != wantVersion || stored.FailedRouteAutoRetryEnabled != wantEnabled ||
			stored.FailedRouteAutoRetryMax != wantMax {
			t.Fatalf("stored = version %d retry %v max %d, want version %d retry %v max %d",
				stored.Version, stored.FailedRouteAutoRetryEnabled, stored.FailedRouteAutoRetryMax,
				wantVersion, wantEnabled, wantMax)
		}
	}
	assertStored(1, false, 1)

	enabled, two := true, 2
	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{
			Version: 1, Candidates: candidates, FailedRouteAutoRetryEnabled: &enabled, FailedRouteAutoRetryMax: &two,
		},
	}); err != nil {
		t.Fatalf("enable automatic retry: %v", err)
	}
	assertStored(2, true, 2)

	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID:      created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: 2, Candidates: candidates, FailedRouteAutoRetryMax: &tooMany},
	}); !errors.Is(err, ErrDynamicProfileRule) {
		t.Fatalf("update with limit 4 error = %v, want %v", err, ErrDynamicProfileRule)
	}
	assertStored(2, true, 2)

	// A client that omits the settings keeps them.
	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID:      created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: 2, Candidates: candidates},
	}); err != nil {
		t.Fatalf("update without the settings: %v", err)
	}
	assertStored(3, true, 2)
}
