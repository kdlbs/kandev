package dynamic

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func tierHeadJSON(t *testing.T, mode, onFailure string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(orderedSelection{Tier: &struct {
		Mode      string `json:"mode"`
		OnFailure string `json:"on_failure"`
	}{Mode: mode, OnFailure: onFailure}})
	if err != nil {
		t.Fatalf("marshal tier head: %v", err)
	}
	return raw
}

func tierProfile(t *testing.T, mode, onFailure string) Profile {
	return Profile{ID: "tiers", Version: 1, Candidates: []Candidate{
		{ID: "a", Enabled: true, SelectionJSON: tierHeadJSON(t, mode, onFailure)},
		{ID: "b", Enabled: true, SelectionJSON: joinedTierSelectionJSON(t)},
		{ID: "c", Enabled: true, SelectionJSON: tierHeadJSON(t, orderedTierMode, orderedSameTier)},
	}}
}

func TestOrderedTiersDoNotRevisitATriedCandidate(t *testing.T) {
	engine := NewEngine(WithOrderedTiers(true))
	profile := tierProfile(t, orderedTierMode, orderedSameTier)
	ctx := context.Background()

	first, err := engine.Select("s", profile, 0, "")
	if err != nil || first.ExecutionProfileID != "a" {
		t.Fatalf("first = %#v err=%v, want a", first, err)
	}
	second, err := engine.SelectContextWithReason(ctx, "s", profile, first.Generation, "a", "try_next")
	if err != nil || second.ExecutionProfileID != "b" {
		t.Fatalf("second = %#v err=%v, want b in the same tier", second, err)
	}
	third, err := engine.SelectContextWithReason(ctx, "s", profile, second.Generation, "b", "try_next")
	if err != nil || third.ExecutionProfileID != "c" {
		t.Fatalf("third = %#v err=%v, want c without revisiting a", third, err)
	}
	_, err = engine.SelectContextWithReason(ctx, "s", profile, third.Generation, "c", "try_next")
	var none *NoEligibleCandidateError
	if !errors.As(err, &none) {
		t.Fatalf("exhausted chain err = %v, want no eligible candidate", err)
	}
}

func TestOrderedTiersNextTierSkipsTheRestOfTheTier(t *testing.T) {
	engine := NewEngine(WithOrderedTiers(true))
	profile := tierProfile(t, orderedTierMode, orderedNextTier)

	first, err := engine.Select("s", profile, 0, "")
	if err != nil || first.ExecutionProfileID != "a" {
		t.Fatalf("first = %#v err=%v, want a", first, err)
	}
	next, err := engine.SelectContextWithReason(context.Background(), "s", profile, first.Generation, "a", "try_next")
	if err != nil || next.ExecutionProfileID != "c" {
		t.Fatalf("next = %#v err=%v, want c in the next tier", next, err)
	}
}

func TestOrderedTiersOffKeepsFlatOrder(t *testing.T) {
	engine := NewEngine(WithOrderedTiers(false))
	profile := tierProfile(t, "unsupported", orderedSameTier)
	decision, err := engine.Select("s", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "a" {
		t.Fatalf("flat = %#v err=%v, want a while tiers are off", decision, err)
	}
}

func TestLegacyFlatProfileKeepsFlatTraversalWithoutRevisitingChain(t *testing.T) {
	engine := NewEngine()
	profile := tierProfile(t, orderedTierMode, orderedSameTier)
	profile.LegacyFlat = true
	decision, err := engine.Select("s", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "a" {
		t.Fatalf("first = %#v err=%v, want a", decision, err)
	}
	// The legacy flat path can select an earlier candidate again; only active
	// tier profiles record a no-revisit selection chain.
	second, err := engine.SelectContextWithReason(context.Background(), "s", profile, decision.Generation, "a", "try_next")
	if err != nil || second.ExecutionProfileID != "b" {
		t.Fatalf("second = %#v err=%v, want b", second, err)
	}
	state, _, err := engine.LoadState(context.Background(), "s")
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if state.PolicyStateJSON != "" {
		t.Fatalf("legacy flat profile recorded a tier chain: %s", state.PolicyStateJSON)
	}
}

type roundRobinHistory struct {
	ordinals map[string]int64
	err      error
}

func (h *roundRobinHistory) SaveRouteState(context.Context, RouteState) error       { return nil }
func (h *roundRobinHistory) AppendRouteAttempt(context.Context, RouteAttempt) error { return nil }
func (h *roundRobinHistory) LastRouteSelectionOrdinals(context.Context, string) (map[string]int64, error) {
	return h.ordinals, h.err
}

func TestRoundRobinRotatesAfterTheLastCommittedChoice(t *testing.T) {
	history := &roundRobinHistory{ordinals: map[string]int64{"a": 7}}
	engine := NewEngine(WithOrderedTiers(true), WithPersistence(history))
	profile := tierProfile(t, tierModeRoundRobin, orderedSameTier)

	decision, err := engine.Select("s1", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "b" {
		t.Fatalf("decision = %#v err=%v, want b after a", decision, err)
	}
	history.ordinals = map[string]int64{"a": 7, "b": 8}
	decision, err = engine.Select("s2", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "a" {
		t.Fatalf("decision = %#v err=%v, want a after wrapping", decision, err)
	}
}

func TestRoundRobinHistoryFailureDoesNotBlockAnEarlierTier(t *testing.T) {
	history := &roundRobinHistory{err: errors.New("history unavailable")}
	engine := NewEngine(WithOrderedTiers(true), WithPersistence(history))
	profile := Profile{ID: "tiers", Version: 1, Candidates: []Candidate{
		{ID: "a", Enabled: true, SelectionJSON: tierHeadJSON(t, orderedTierMode, orderedSameTier)},
		{ID: "b", Enabled: true, SelectionJSON: tierHeadJSON(t, tierModeRoundRobin, orderedSameTier)},
	}}
	decision, err := engine.Select("s", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "a" {
		t.Fatalf("decision = %#v err=%v, want a without reading round-robin history", decision, err)
	}
}

func TestOrderedTiersManualRetryStartsFreshChain(t *testing.T) {
	engine := NewEngine(WithOrderedTiers(true))
	profile := tierProfile(t, orderedTierMode, orderedSameTier)
	ctx := context.Background()

	first, err := engine.Select("s", profile, 0, "")
	if err != nil || first.ExecutionProfileID != "a" {
		t.Fatalf("first = %#v err=%v, want a", first, err)
	}
	second, err := engine.SelectContextWithReason(ctx, "s", profile, first.Generation, "a", "try_next")
	if err != nil || second.ExecutionProfileID != "b" {
		t.Fatalf("second = %#v err=%v, want b", second, err)
	}
	third, err := engine.SelectContextWithReason(ctx, "s", profile, second.Generation, "b", "try_next")
	if err != nil || third.ExecutionProfileID != "c" {
		t.Fatalf("third = %#v err=%v, want c", third, err)
	}
	if _, err := engine.SelectContextWithReason(ctx, "s", profile, third.Generation, "c", "try_next"); err == nil {
		t.Fatal("expected exhausted chain to leave route waiting")
	}
	state, exists, err := engine.LoadState(ctx, "s")
	if err != nil || !exists || state.Status != "waiting" || state.ExecutionProfileID != "" {
		t.Fatalf("exhausted state = %#v exists=%v err=%v, want waiting with no candidate", state, exists, err)
	}
	retried, err := engine.SelectContextWithReason(ctx, "s", profile, state.Generation, "", ReasonManualRetry)
	if err != nil || retried.ExecutionProfileID != "a" {
		t.Fatalf("manual retry = %#v err=%v, want fresh chain starting at a", retried, err)
	}
}

func TestOrderedTiersWaitWhenTheTraversalBoundaryWasDeleted(t *testing.T) {
	engine := NewEngine(WithOrderedTiers(true))
	ctx := context.Background()
	profile := Profile{ID: "tiers", Version: 1, Candidates: []Candidate{
		{ID: "a"},
		{ID: "b", Enabled: true, SelectionJSON: tierHeadJSON(t, orderedTierMode, orderedSameTier)},
		{ID: "c", Enabled: true, SelectionJSON: tierHeadJSON(t, orderedTierMode, orderedSameTier)},
	}}
	first, err := engine.Select("s", profile, 0, "")
	if err != nil || first.ExecutionProfileID != "b" {
		t.Fatalf("initial route = %#v, %v, want b", first, err)
	}
	profile.Version++
	profile.Candidates = []Candidate{
		{ID: "a", Enabled: true, SelectionJSON: tierHeadJSON(t, orderedTierMode, orderedSameTier)},
		{ID: "c", Enabled: true, SelectionJSON: tierHeadJSON(t, orderedTierMode, orderedSameTier)},
	}
	decision, err := engine.SelectContextWithReason(ctx, "s", profile, first.Generation, "b", "try_next")
	var noCandidate *NoEligibleCandidateError
	if !errors.As(err, &noCandidate) {
		t.Fatalf("automatic fallback = %#v, %v, want a waiting route", decision, err)
	}
	state, _, err := engine.LoadState(ctx, "s")
	if err != nil || state.Status != "waiting" {
		t.Fatalf("state = %#v, %v, want waiting", state, err)
	}
	decision, err = engine.SelectContextWithReason(ctx, "s", profile, state.Generation, "", ReasonManualRetry)
	if err != nil || decision.ExecutionProfileID != "a" {
		t.Fatalf("manual retry = %#v, %v, want a", decision, err)
	}
}

func TestNonPaceTierIsNotUsageExcluded(t *testing.T) {
	engine := NewEngine(WithOrderedTiers(true))
	profile := Profile{ID: "mixed", Version: 1, Candidates: []Candidate{
		{
			ID: "a", Enabled: true, SelectionJSON: tierHeadJSON(t, orderedTierMode, orderedSameTier),
			Usage: CandidateUsage{Known: true, Limited: true, RemainingPct: 0},
		},
		{ID: "b", Enabled: true, SelectionJSON: tierHeadJSON(t, tierModePace, orderedSameTier)},
	}}
	decision, err := engine.Select("s", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "a" {
		t.Fatalf("decision = %#v err=%v, want order-tier candidate a not excluded by usage", decision, err)
	}
}
