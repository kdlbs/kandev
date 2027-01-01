package dynamic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

type failedRouteRetryFixture struct {
	t       *testing.T
	ctx     context.Context
	now     time.Time
	engine  *Engine
	profile Profile
}

func newFailedRouteRetryFixture(t *testing.T) *failedRouteRetryFixture {
	t.Helper()
	f := &failedRouteRetryFixture{
		t: t, ctx: context.Background(), now: time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC),
		profile: Profile{ID: "dynamic", Version: 1, Candidates: []Candidate{
			{ID: "a", Enabled: true, BindingKey: ResourceKey(ScopeProfile, "a")},
			{ID: "b", Enabled: true, BindingKey: ResourceKey(ScopeProfile, "b")},
		}},
	}
	f.engine = NewEngine(WithClock(func() time.Time { return f.now }))
	return f
}

// exhaust claims candidate a and then leaves the route waiting with both
// circuits open, as two capacity failures would.
func (f *failedRouteRetryFixture) exhaust(aUntil, bUntil time.Time) int64 {
	f.t.Helper()
	first, err := f.engine.Select("session", f.profile, 0, "")
	if err != nil {
		f.t.Fatalf("Select: %v", err)
	}
	f.engine.Circuits().Open(ResourceKey(ScopeProfile, "a"), aUntil, routingerr.CodeRateLimited)
	f.engine.Circuits().Open(ResourceKey(ScopeProfile, "b"), bUntil, routingerr.CodeRateLimited)
	_, err = f.engine.Select("session", f.profile, first.Generation, "a")
	var noCandidate *NoEligibleCandidateError
	if !errors.As(err, &noCandidate) {
		f.t.Fatalf("Select error = %v, want no eligible candidate", err)
	}
	return noCandidate.Generation
}

func (f *failedRouteRetryFixture) schedule(generation int64, failure FailedRouteFailure, limit int) (PendingFailedRouteRetry, bool, error) {
	return f.engine.ScheduleFailedRouteRetry(f.ctx, "session", f.profile, generation, failure, limit, time.Minute)
}

var rateLimitedOnA = FailedRouteFailure{ExecutionProfileID: "a", Code: routingerr.CodeRateLimited}

func TestScheduleFailedRouteRetryDueIsEarliestCircuitExpiryButNotBeforeMinimum(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(10*time.Minute), f.now.Add(4*time.Minute))
	pending, scheduled, err := f.schedule(generation, rateLimitedOnA, 1)
	if err != nil || !scheduled || !pending.Due.Equal(f.now.Add(4*time.Minute)) {
		t.Fatalf("schedule = %#v scheduled=%v err=%v, want due at b's expiry", pending, scheduled, err)
	}

	short := newFailedRouteRetryFixture(t)
	generation = short.exhaust(short.now.Add(10*time.Second), short.now.Add(20*time.Second))
	pending, _, err = short.schedule(generation, rateLimitedOnA, 1)
	if err != nil || !pending.Due.Equal(short.now.Add(time.Minute)) {
		t.Fatalf("schedule = %#v err=%v, want the one-minute minimum", pending, err)
	}
}

func TestScheduleFailedRouteRetryActionRequiredWaitsForOwnCircuit(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	decision, err := f.engine.Select("session", f.profile, 0, "")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if _, err := f.engine.MarkActionRequired(f.ctx, "session", decision.Generation, "rate_limited"); err != nil {
		t.Fatalf("MarkActionRequired: %v", err)
	}
	f.engine.Circuits().Open(ResourceKey(ScopeProfile, "a"), f.now.Add(3*time.Minute), routingerr.CodeRateLimited)
	// b recovers sooner but an action_required Retry resumes a, not b.
	f.engine.Circuits().Open(ResourceKey(ScopeProfile, "b"), f.now.Add(90*time.Second), routingerr.CodeRateLimited)
	pending, _, err := f.schedule(decision.Generation, rateLimitedOnA, 1)
	if err != nil || !pending.Due.Equal(f.now.Add(3*time.Minute)) {
		t.Fatalf("schedule = %#v err=%v, want a's own circuit expiry", pending, err)
	}
}

func TestScheduleFailedRouteRetryIsIdempotentPerGeneration(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(2*time.Minute), f.now.Add(2*time.Minute))
	first, scheduled, err := f.schedule(generation, rateLimitedOnA, 1)
	if err != nil || !scheduled {
		t.Fatalf("first schedule: scheduled=%v err=%v", scheduled, err)
	}
	f.now = f.now.Add(30 * time.Second)
	again, scheduled, err := f.schedule(generation, rateLimitedOnA, 1)
	if err != nil || scheduled || again != first {
		t.Fatalf("duplicate schedule = %#v scheduled=%v err=%v, want the existing schedule", again, scheduled, err)
	}
}

func TestClaimFailedRouteRetryConsumesOnceWhenDue(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(2*time.Minute), f.now.Add(2*time.Minute))
	pending, _, err := f.schedule(generation, rateLimitedOnA, 1)
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, generation, 2); !errors.Is(err, ErrRecoveryNotDue) {
		t.Fatalf("early claim error = %v, want not due", err)
	}
	f.now = pending.Due
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, generation, 2); err != nil {
		t.Fatalf("due claim: %v", err)
	}
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, generation, 2); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Fatalf("second claim error = %v, want declined", err)
	}
	chain, err := f.engine.FailedRouteRetryChainFor(f.ctx, "session")
	if err != nil || chain.Attempts != 1 || chain.Pending != nil || len(chain.Failures) != 1 {
		t.Fatalf("chain = %#v err=%v, want one consumed attempt", chain, err)
	}
}

func TestFailedRouteRetryKeepsTurnIdentityWhenRetryIsDeclined(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(time.Minute), f.now.Add(time.Minute))
	failure := FailedRouteFailure{ExecutionProfileID: "a", Code: routingerr.CodeRateLimited, TurnID: "turn-1"}
	pending, _, err := f.schedule(generation, failure, 1)
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	f.now = pending.Due
	noCandidates := Profile{ID: f.profile.ID, Version: f.profile.Version, Candidates: []Candidate{{ID: "a", Enabled: false}}}
	claimed, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", noCandidates, generation, 1)
	if !errors.Is(err, ErrFailedRouteRetryDeclined) || claimed.Failure.TurnID != "turn-1" {
		t.Fatalf("claim = %#v err=%v, want the declined retry's turn identity", claimed, err)
	}
	state, ok := f.engine.State("session")
	if !ok || FailedRouteRetryNotificationTurnID(state) != "turn-1" {
		t.Fatalf("notification turn = %q, want turn-1", FailedRouteRetryNotificationTurnID(state))
	}
}

func TestManualRetryConsumesPendingScheduleAndPreservesHistory(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(time.Minute), f.now.Add(time.Minute))
	pending, _, err := f.schedule(generation, rateLimitedOnA, 2)
	if err != nil {
		t.Fatalf("schedule first retry: %v", err)
	}
	f.now = pending.Due
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, generation, 2); err != nil {
		t.Fatalf("claim first retry: %v", err)
	}
	retried, err := f.engine.SelectContextWithReason(f.ctx, "session", f.profile, generation, "", "auto_failed_route_retry")
	if err != nil {
		t.Fatalf("select first retry: %v", err)
	}
	if _, err := f.engine.MarkActionRequired(f.ctx, "session", retried.Generation, "quota_limited"); err != nil {
		t.Fatalf("mark second failure: %v", err)
	}
	secondFailure := FailedRouteFailure{ExecutionProfileID: retried.ExecutionProfileID, Code: routingerr.CodeQuotaLimited}
	second, _, err := f.schedule(retried.Generation, secondFailure, 2)
	if err != nil {
		t.Fatalf("schedule second retry: %v", err)
	}
	if _, err := f.engine.ResumePendingNow(f.ctx, "session", retried.Generation); err != nil {
		t.Fatalf("manual retry: %v", err)
	}
	chain, err := f.engine.FailedRouteRetryChainFor(f.ctx, "session")
	if err != nil || chain.Attempts != 1 || len(chain.Failures) != 1 || chain.Failures[0] != rateLimitedOnA || chain.Pending != nil {
		t.Fatalf("retry chain = %#v err=%v, want prior history preserved and pending schedule cleared", chain, err)
	}
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, second.Generation, 2); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Fatalf("old timer claim = %v, want declined after manual retry", err)
	}
}

func TestFailedRouteRetryChainSurvivesNewGenerationAndCapsAttempts(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(time.Minute), f.now.Add(time.Minute))
	pending, _, _ := f.schedule(generation, rateLimitedOnA, 2)
	f.now = pending.Due
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, generation, 2); err != nil {
		t.Fatalf("claim: %v", err)
	}
	// The retry reselects a (its circuit expired and admits a probe), a fails
	// again, b is still limited, and the route is waiting at a later
	// generation.
	retried, err := f.engine.SelectContextWithReason(f.ctx, "session", f.profile, generation, "", "auto_failed_route_retry")
	if err != nil {
		t.Fatalf("retry select: %v", err)
	}
	f.engine.ReleaseProbe(retried, false)
	f.engine.Circuits().Open(ResourceKey(ScopeProfile, "b"), f.now.Add(time.Minute), routingerr.CodeRateLimited)
	_, err = f.engine.Select("session", f.profile, retried.Generation, retried.ExecutionProfileID)
	var noCandidate *NoEligibleCandidateError
	if !errors.As(err, &noCandidate) {
		t.Fatalf("Select error = %v, want no eligible candidate", err)
	}
	chain, _ := f.engine.FailedRouteRetryChainFor(f.ctx, "session")
	if chain.Attempts != 1 || chain.Pending != nil {
		t.Fatalf("carried chain = %#v, want one attempt and no pending schedule", chain)
	}
	if _, _, err := f.schedule(noCandidate.Generation, rateLimitedOnA, 2); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Fatalf("repeat of a failure already retried: err = %v, want declined", err)
	}
	onB := FailedRouteFailure{ExecutionProfileID: "b", Code: routingerr.CodeRateLimited}
	if _, _, err := f.schedule(noCandidate.Generation, onB, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Fatalf("limit reached: err = %v, want declined", err)
	}
	second, scheduled, err := f.schedule(noCandidate.Generation, onB, 2)
	if err != nil || !scheduled {
		t.Fatalf("second attempt within limit: scheduled=%v err=%v", scheduled, err)
	}
	f.now = second.Due
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, noCandidate.Generation, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Fatalf("claim after lowering limit: %v; want declined", err)
	}
	chain, err = f.engine.FailedRouteRetryChainFor(f.ctx, "session")
	if err != nil || chain.Attempts != 1 || chain.Pending != nil {
		t.Fatalf("chain after lowering limit = %#v, %v; want no new attempt or schedule", chain, err)
	}
}

func TestClearFailedRouteRetryResetsChain(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(time.Minute), f.now.Add(time.Minute))
	if _, _, err := f.schedule(generation, rateLimitedOnA, 1); err != nil {
		t.Fatalf("schedule: %v", err)
	}
	if err := f.engine.ClearFailedRouteRetry(f.ctx, "session", generation); err != nil {
		t.Fatalf("ClearFailedRouteRetry: %v", err)
	}
	if state, _ := f.engine.State("session"); state.PolicyStateJSON != `{"failure_code":"","failure_class":"","catalogue_version":"","policy_json":"","retry_ordinal":0,"reset_wait_used":false,"pending_outcome":""}` {
		t.Fatalf("policy state = %s, want the chain removed", state.PolicyStateJSON)
	}
	if _, scheduled, err := f.schedule(generation, rateLimitedOnA, 1); err != nil || !scheduled {
		t.Fatalf("schedule after reset: scheduled=%v err=%v", scheduled, err)
	}
}

func TestClearFailedRouteRetryRejectsStaleGeneration(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(time.Minute), f.now.Add(time.Minute))
	pending, _, err := f.schedule(generation, rateLimitedOnA, 1)
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	if err := f.engine.ClearFailedRouteRetry(f.ctx, "session", generation+1); !errors.Is(err, ErrStaleGeneration) {
		t.Fatalf("ClearFailedRouteRetry with stale generation: %v, want stale generation", err)
	}
	state, ok := f.engine.State("session")
	if !ok {
		t.Fatal("route state is missing")
	}
	got, scheduled := FailedRouteRetryPending(state)
	if !scheduled || got != pending {
		t.Fatalf("pending retry after stale clear = %#v scheduled=%v, want %#v", got, scheduled, pending)
	}
}

func TestScheduleFailedRouteRetryDeclinesUnrecoverableRoutes(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	decision, err := f.engine.Select("session", f.profile, 0, "")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if _, _, err := f.schedule(decision.Generation, rateLimitedOnA, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Fatalf("starting route: err = %v, want declined", err)
	}
	if _, err := f.engine.MarkActionRequired(f.ctx, "session", decision.Generation, "account_blocked"); err != nil {
		t.Fatalf("MarkActionRequired: %v", err)
	}
	if err := f.engine.HoldAccountBlock("a", routingerr.CodeAccountBlocked); err != nil {
		t.Fatalf("HoldAccountBlock: %v", err)
	}
	if _, _, err := f.schedule(decision.Generation, rateLimitedOnA, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Fatalf("held candidate: err = %v, want declined", err)
	}
	if _, _, err := f.schedule(decision.Generation-1, rateLimitedOnA, 1); !errors.Is(err, ErrStaleGeneration) {
		t.Fatalf("stale generation: err = %v, want stale", err)
	}
}

func TestCancelPendingStopsFailedRouteRetry(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	decision, err := f.engine.Select("session", f.profile, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.engine.MarkActionRequired(f.ctx, "session", decision.Generation, "rate_limited"); err != nil {
		t.Fatal(err)
	}
	pending, _, err := f.schedule(decision.Generation, rateLimitedOnA, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.engine.CancelPending(f.ctx, "session", decision.Generation, "manual_stop"); err != nil {
		t.Fatal(err)
	}
	f.now = pending.Due
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, decision.Generation, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Errorf("retry after Stop: %v; want declined", err)
	}
	if _, _, err := f.schedule(decision.Generation, rateLimitedOnA, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Errorf("redelivered failure after Stop: %v; want declined", err)
	}
}

func TestFailedRouteRetryWaitsForAllCandidateCircuitsAndRechecksAtClaim(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	a := &f.profile.Candidates[0]
	a.KeywordContextEnabled, a.ModelID, a.KeywordAccountID = true, "model-a", "account-a"
	selected, err := f.engine.Select("session", f.profile, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.engine.MarkActionRequired(f.ctx, "session", selected.Generation, "rate_limited"); err != nil {
		t.Fatal(err)
	}
	keys := candidateCircuitKeys(*a)
	if len(keys) != 4 {
		t.Fatalf("got %d circuit keys, want binding, model, path-model and account", len(keys))
	}
	for i, key := range keys {
		f.engine.Circuits().Open(key, f.now.Add(time.Duration(i+2)*time.Minute), routingerr.CodeRateLimited)
	}
	pending, _, err := f.schedule(selected.Generation, rateLimitedOnA, 1)
	if err != nil || !pending.Due.Equal(f.now.Add(5*time.Minute)) {
		t.Fatalf("scheduled %#v, err %v; want the latest candidate circuit expiry", pending, err)
	}
	late := f.now.Add(7 * time.Minute)
	f.engine.Circuits().Open(keys[2], late, routingerr.CodeRateLimited)
	f.now = pending.Due
	pending, err = f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, selected.Generation, 1)
	if !errors.Is(err, ErrRecoveryNotDue) || !pending.Due.Equal(late) {
		t.Fatalf("claim = %#v, %v; want deferral until new expiry", pending, err)
	}
	chain, err := f.engine.FailedRouteRetryChainFor(f.ctx, "session")
	if err != nil || chain.Attempts != 0 {
		t.Fatalf("chain = %#v, %v; deferral must not consume the attempt", chain, err)
	}
	f.now = late
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, selected.Generation, 1); err != nil {
		t.Fatalf("claim after expiry: %v", err)
	}
}

func TestCancelPendingStopsWaitingFailedRouteRetry(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	generation := f.exhaust(f.now.Add(10*time.Minute), f.now.Add(4*time.Minute))
	pending, _, err := f.schedule(generation, rateLimitedOnA, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.engine.CancelPending(f.ctx, "session", generation, "manual_stop"); err != nil {
		t.Fatalf("CancelPending(waiting): %v", err)
	}
	state, exists, err := f.engine.LoadState(f.ctx, "session")
	if err != nil || !exists {
		t.Fatalf("LoadState: %v exists=%v", err, exists)
	}
	if state.Status != routeStatusActionRequired {
		t.Fatalf("status = %q, want action_required", state.Status)
	}
	f.now = pending.Due
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, generation, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Errorf("retry after Stop: %v; want declined", err)
	}
	if _, _, err := f.schedule(generation, rateLimitedOnA, 1); !errors.Is(err, ErrFailedRouteRetryDeclined) {
		t.Errorf("redelivered failure after Stop: %v; want declined", err)
	}
}

func TestScheduleFailedRouteRetryWaitsForPaceTierUsageReset(t *testing.T) {
	f := newFailedRouteRetryFixture(t)
	pace := usageTierSelectionJSON(t, tierModePace)
	for i := range f.profile.Candidates {
		f.profile.Candidates[i].SelectionJSON = pace
	}
	b := &f.profile.Candidates[1]
	b.Usage = CandidateUsage{
		Bucket:    UsageBucket{Provider: "anthropic", AccountRef: "b", Window: "5h"},
		FetchedAt: f.now, Known: true, RemainingPct: 0, Limited: true,
		ResetAtKnown: true, ResetAt: f.now.Add(7 * time.Minute),
	}
	generation := f.exhaust(f.now.Add(10*time.Minute), f.now.Add(4*time.Minute))
	pending, scheduled, err := f.schedule(generation, rateLimitedOnA, 1)
	if err != nil || !scheduled || !pending.Due.Equal(f.now.Add(7*time.Minute)) {
		t.Fatalf("schedule = %#v scheduled=%v err=%v, want due at b's usage reset", pending, scheduled, err)
	}
	f.now = pending.Due
	if _, err := f.engine.ClaimFailedRouteRetry(f.ctx, "session", f.profile, generation, 1); err != nil {
		t.Fatalf("ClaimFailedRouteRetry at usage reset: %v", err)
	}
}
