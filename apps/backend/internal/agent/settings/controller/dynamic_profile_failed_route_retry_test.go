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

func newDynamicProfileControllerFixture(t *testing.T) (*Controller, store.DynamicProfileRepository, []dto.DynamicAgentCandidateDTO) {
	t.Helper()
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
	return ctrl, repo.(store.DynamicProfileRepository), candidates
}

func TestDynamicProfileFailedRouteAutoRetryDefaultsRoundTripsAndValidates(t *testing.T) {
	ctrl, dynamicRepo, candidates := newDynamicProfileControllerFixture(t)
	ctx := context.Background()

	created, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agents.DynamicAgentID,
		Name:    "Balanced",
		Dynamic: &dto.DynamicAgentProfileDTO{Candidates: candidates},
	})
	if err != nil {
		t.Fatalf("create dynamic profile: %v", err)
	}
	if created.Dynamic == nil || created.Dynamic.FailedRouteAutoRetryEnabled == nil ||
		*created.Dynamic.FailedRouteAutoRetryEnabled {
		t.Fatalf("created dynamic = %#v, want the automatic retry setting present and off", created.Dynamic)
	}
	if created.Dynamic.FailedRouteAutoRetryMax == nil || *created.Dynamic.FailedRouteAutoRetryMax != 1 {
		t.Fatalf("created dynamic = %#v, want the retry limit at its default 1", created.Dynamic)
	}
	assertStored := func(wantVersion int64, wantEnabled bool, wantMax int) {
		t.Helper()
		stored, _, err := dynamicRepo.GetDynamicAgentProfile(ctx, created.ID)
		if err != nil {
			t.Fatalf("read dynamic profile: %v", err)
		}
		if stored.Version != wantVersion || stored.FailedRouteAutoRetryEnabled != wantEnabled ||
			stored.FailedRouteAutoRetryMax != wantMax {
			t.Fatalf("stored = version %d enabled %v max %d, want version %d enabled %v max %d",
				stored.Version, stored.FailedRouteAutoRetryEnabled, stored.FailedRouteAutoRetryMax,
				wantVersion, wantEnabled, wantMax)
		}
	}
	assertStored(1, false, 1)

	enabled, limit := true, 2
	updated, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{
			Version: 1, Candidates: candidates,
			FailedRouteAutoRetryEnabled: &enabled, FailedRouteAutoRetryMax: &limit,
		},
	})
	if err != nil {
		t.Fatalf("enable automatic failed-route retry: %v", err)
	}
	if updated.Dynamic.FailedRouteAutoRetryEnabled == nil || !*updated.Dynamic.FailedRouteAutoRetryEnabled ||
		updated.Dynamic.FailedRouteAutoRetryMax == nil || *updated.Dynamic.FailedRouteAutoRetryMax != 2 {
		t.Fatalf("updated dynamic = %#v, want enabled with limit 2", updated.Dynamic)
	}
	assertStored(2, true, 2)

	// A client that omits the setting and its limit keeps the stored values.
	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID:      created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{Version: 2, Candidates: candidates},
	}); err != nil {
		t.Fatalf("update without the retry settings: %v", err)
	}
	assertStored(3, true, 2)

	// A stale editor cannot change either value.
	disabled := false
	one := 1
	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{
			Version: 2, Candidates: candidates,
			FailedRouteAutoRetryEnabled: &disabled, FailedRouteAutoRetryMax: &one,
		},
	}); !errors.Is(err, ErrDynamicProfileVersionConflict) {
		t.Fatalf("stale update error = %v, want version conflict", err)
	}
	assertStored(3, true, 2)

	// A limit outside 1 to 3 is a validation error on create and update.
	outOfRange := 4
	if _, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{
		ID: created.ID,
		Dynamic: &dto.DynamicAgentProfileDTO{
			Version: 3, Candidates: candidates,
			FailedRouteAutoRetryMax: &outOfRange,
		},
	}); !errors.Is(err, ErrDynamicProfileRule) {
		t.Fatalf("out-of-range update error = %v, want rule error", err)
	}
	assertStored(3, true, 2)
	if _, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agents.DynamicAgentID,
		Name:    "Out of range",
		Dynamic: &dto.DynamicAgentProfileDTO{
			Candidates: candidates, FailedRouteAutoRetryMax: &outOfRange,
		},
	}); !errors.Is(err, ErrDynamicProfileRule) {
		t.Fatalf("out-of-range create error = %v, want rule error", err)
	}
}
