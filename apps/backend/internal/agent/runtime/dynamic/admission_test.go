package dynamic

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

type fixedLimitResolver struct {
	reset time.Time
	scope LimitSuspension
	calls int
}

func (r *fixedLimitResolver) ResolveLimitFailure(_ context.Context, _ Candidate, failure *routingerr.Error) (*routingerr.Error, LimitSuspension) {
	r.calls++
	copy := *failure
	copy.ResetHint = &r.reset
	return &copy, r.scope
}

type recordingLimitObserver struct{ observed []string }

func (o *recordingLimitObserver) ObserveLimit(_ context.Context, candidate Candidate, _ *routingerr.Error, _ time.Time) {
	o.observed = append(o.observed, candidate.ID)
}

func limitTestProfile() Profile {
	return Profile{ID: "dynamic-1", Candidates: []Candidate{
		{ID: "free-a", Enabled: true, BindingKey: "binding", ModelID: "openrouter/a-free"},
		{ID: "free-b", Enabled: true, BindingKey: "binding", ModelID: "openrouter/b-free"},
		{ID: "other-provider", Enabled: true, BindingKey: "binding", ModelID: "opencode/c"},
	}}
}

func TestModelScopedLimitSuspendsOnlyThatModelUntilItsReset(t *testing.T) {
	now := time.Unix(1_000, 0)
	engine := NewEngine(WithClock(func() time.Time { return now }))
	resolver := &fixedLimitResolver{reset: now.Add(time.Hour), scope: SuspensionModel}
	observer := &recordingLimitObserver{}
	engine.SetLimitFailureResolver(resolver)
	engine.SetLimitObserver(observer)
	profile := limitTestProfile()
	decision, err := engine.Select("session-1", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "free-a" {
		t.Fatalf("first decision = %#v, err %v", decision, err)
	}
	failure := &routingerr.Error{Code: routingerr.CodeQuotaLimited, Class: routingerr.ClassHard, FallbackAllowed: true}
	if _, err := engine.RecordFailureCircuit(context.Background(), "session-1", profile, decision.Generation, "free-a", failure); err != nil {
		t.Fatal(err)
	}
	if resolver.calls != 1 || len(observer.observed) != 1 || observer.observed[0] != "free-a" {
		t.Fatalf("resolver calls %d, observed %v", resolver.calls, observer.observed)
	}
	if engine.Circuits().IsOpen("binding", now) {
		t.Fatal("a model-scoped limit must not open the shared credential binding")
	}
	next, err := engine.Select("session-2", profile, 0, "")
	if err != nil || next.ExecutionProfileID != "free-b" {
		t.Fatalf("sibling model decision = %#v, err %v", next, err)
	}
}

func TestProviderScopedLimitKeepsOtherProvidersOnTheBinding(t *testing.T) {
	now := time.Unix(1_000, 0)
	engine := NewEngine(WithClock(func() time.Time { return now }))
	engine.SetLimitFailureResolver(&fixedLimitResolver{reset: now.Add(time.Hour), scope: SuspensionProvider})
	profile := limitTestProfile()
	decision, _ := engine.Select("session-1", profile, 0, "")
	failure := &routingerr.Error{Code: routingerr.CodeQuotaLimited, Class: routingerr.ClassHard, FallbackAllowed: true}
	if _, err := engine.RecordFailureCircuit(context.Background(), "session-1", profile, decision.Generation, "free-a", failure); err != nil {
		t.Fatal(err)
	}
	next, err := engine.Select("session-2", profile, 0, "")
	if err != nil || next.ExecutionProfileID != "other-provider" {
		t.Fatalf("decision after provider suspension = %#v, err %v", next, err)
	}
}

func TestBindingScopeKeepsTheExistingCircuit(t *testing.T) {
	now := time.Unix(1_000, 0)
	engine := NewEngine(WithClock(func() time.Time { return now }))
	engine.SetLimitFailureResolver(&fixedLimitResolver{reset: now.Add(time.Hour), scope: SuspensionBinding})
	profile := limitTestProfile()
	decision, _ := engine.Select("session-1", profile, 0, "")
	failure := &routingerr.Error{Code: routingerr.CodeQuotaLimited, Class: routingerr.ClassHard, FallbackAllowed: true}
	if _, err := engine.RecordFailureCircuit(context.Background(), "session-1", profile, decision.Generation, "free-a", failure); err != nil {
		t.Fatal(err)
	}
	if !engine.Circuits().IsOpen("binding", now) {
		t.Fatal("a binding-scoped limit must keep the binding-wide circuit")
	}
}

func TestFailureCauseReadsProviderWording(t *testing.T) {
	cases := map[string]FailureCause{
		"Rate limit exceeded: 20 requests per minute":     CauseAccountMinuteLimit,
		"Rate limit exceeded: free-models-per-day":        CauseFreeAccountDailyLimit,
		"You have reached the daily limit for this model": CauseFreeDailyLimit,
		"insufficient credits":                            "",
	}
	for text, want := range cases {
		if got := FailureCauseFor(Candidate{}, &routingerr.Error{RawExcerpt: text}); got != want {
			t.Fatalf("FailureCauseFor(%q) = %q, want %q", text, got, want)
		}
	}
	if FailureCauseFor(Candidate{}, nil) != "" {
		t.Fatal("nil failure must have no cause")
	}
}
