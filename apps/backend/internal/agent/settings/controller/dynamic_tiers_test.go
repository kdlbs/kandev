package controller

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
)

func TestValidateTierSelectionAcceptsSupportedModes(t *testing.T) {
	for _, raw := range []string{
		`{"tier":{"mode":"order","on_failure":"same_tier_next"}}`,
		`{"tier":{"mode":"round_robin","on_failure":"next_tier"}}`,
		`{"tier":{"mode":"pace"}}`,
		`{"model":{"cost":"free"}}`,
	} {
		if err := validateTierSelection(json.RawMessage(raw), 0); err != nil {
			t.Fatalf("%s rejected: %v", raw, err)
		}
	}
}

func TestValidateTierSelectionRejectsUnsupportedModes(t *testing.T) {
	for _, raw := range []string{
		`{"tier":{"mode":"cost"}}`,
		`{"tier":{"mode":"random"}}`,
		`{"tier":{"mode":"headroom"}}`,
		`{"tier":{"mode":"order","on_failure":"first_tier"}}`,
		`{"tier":"order"}`,
	} {
		err := validateTierSelection(json.RawMessage(raw), 0)
		if !errors.Is(err, ErrDynamicProfileRule) {
			t.Fatalf("%s err = %v, want a dynamic profile rule error", raw, err)
		}
	}
}

func TestPrepareTierSelectionsTrimsExecutionProfileID(t *testing.T) {
	c := &Controller{dynamicProfileTiersEnabled: false}
	routes := []models.DynamicAgentRoute{
		{
			Position:           0,
			ExecutionProfileID: "cand-1",
			Enabled:            true,
			RulesJSON:          `{"version":1,"transient":{"on_exhausted":"skip"},"hard":{"on_exhausted":"skip"},"selection":{"tier":{"mode":"pace","on_failure":"next_tier"}}}`,
		},
	}
	req := &dto.DynamicAgentProfileDTO{
		Candidates: []dto.DynamicAgentCandidateDTO{
			{
				Position:           0,
				ExecutionProfileID: "  cand-1  ",
				Enabled:            true,
				Policies: &dto.DynamicAgentPolicyDTO{
					Version:   1,
					Transient: dto.DynamicErrorPolicyDTO{OnExhausted: "skip"},
					Hard:      dto.DynamicErrorPolicyDTO{OnExhausted: "skip"},
				},
			},
		},
	}
	if err := c.prepareTierSelections(routes, req); err != nil {
		t.Fatalf("prepareTierSelections: %v", err)
	}
	if len(req.Candidates[0].Policies.Selection) == 0 {
		t.Fatal("stored selection metadata was dropped for whitespace-padded execution profile ID")
	}
}
