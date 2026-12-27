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
	c := &Controller{}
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
	if _, err := c.prepareTierSelections(routes, models.TiersActivationActive, req); err != nil {
		t.Fatalf("prepareTierSelections: %v", err)
	}
	if len(req.Candidates[0].Policies.Selection) == 0 {
		t.Fatal("stored selection metadata was dropped for whitespace-padded execution profile ID")
	}
}

func TestPrepareTierSelectionsWhileDormantPreservesSavedGroup(t *testing.T) {
	c := &Controller{}
	const policy = `{"version":1,"transient":{"on_exhausted":"skip"},"hard":{"on_exhausted":"skip"}`
	routes := []models.DynamicAgentRoute{
		{Position: 0, ExecutionProfileID: "a", RulesJSON: policy + `,"selection":{"tier":{"mode":"pace"}}}`},
		{Position: 1, ExecutionProfileID: "b", RulesJSON: policy + `,"selection":{"join_previous":true,"model":{"note":"kept"}}}`},
		{Position: 2, ExecutionProfileID: "c", RulesJSON: policy + `}`},
	}
	for _, tt := range []struct {
		name string
		ids  []string
		want error
	}{
		{name: "inserting a row inside a tier", ids: []string{"a", "c", "b"}, want: ErrDynamicProfileRule},
		{name: "removing the tier head", ids: []string{"b", "c"}, want: ErrDynamicProfileRule},
		{name: "moving the intact tier", ids: []string{"c", "a", "b"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := &dto.DynamicAgentProfileDTO{}
			for i, id := range tt.ids {
				req.Candidates = append(req.Candidates, dto.DynamicAgentCandidateDTO{Position: i, ExecutionProfileID: id})
			}
			if _, err := c.prepareTierSelections(routes, models.TiersActivationDormant, req); !errors.Is(err, tt.want) {
				t.Fatalf("prepareTierSelections error = %v, want %v", err, tt.want)
			}
			if tt.want == nil {
				for i, want := range []string{"", `{"tier":{"mode":"pace"}}`, `{"join_previous":true,"model":{"note":"kept"}}`} {
					if got := string(req.Candidates[i].Policies.Selection); got != want {
						t.Errorf("selection at position %d = %s, want %s", i, got, want)
					}
				}
			}
		})
	}
}
