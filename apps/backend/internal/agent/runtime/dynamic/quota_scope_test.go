package dynamic

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

type scopeOnlyResolver struct{ scope LimitSuspension }

func (r scopeOnlyResolver) ResolveLimitFailure(_ context.Context, _ Candidate, failure *routingerr.Error) (*routingerr.Error, LimitSuspension) {
	return failure, r.scope
}

func goProfile() Profile {
	return Profile{ID: "dynamic-1", Candidates: []Candidate{
		{ID: "go-paid", Enabled: true, BindingKey: "opencode", ModelID: "opencode-go/kimi-k2"},
		{ID: "go-free", Enabled: true, BindingKey: "opencode", ModelID: "opencode-go/some-free"},
		{ID: "zen", Enabled: true, BindingKey: "opencode", ModelID: "opencode/big-pickle"},
	}}
}

func TestGoSubscriptionQuotaWithoutResetNarrowsTheShortBackoffToGoPaidModels(t *testing.T) {
	now := time.Unix(1_000, 0)
	engine := NewEngine(WithClock(func() time.Time { return now }))
	engine.SetLimitFailureResolver(scopeOnlyResolver{scope: SuspensionProvider})
	profile := goProfile()
	decision, err := engine.Select("session-1", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "go-paid" {
		t.Fatalf("decision = %#v, err %v", decision, err)
	}
	failure := &routingerr.Error{Code: routingerr.CodeQuotaLimited, Class: routingerr.ClassHard, FallbackAllowed: true}
	if _, err := engine.RecordFailureCircuit(context.Background(), "session-1", profile, decision.Generation, "go-paid", failure); err != nil {
		t.Fatal(err)
	}
	if engine.Circuits().IsOpen("opencode", now) {
		t.Fatal("a Go subscription quota must not open the shared OpenCode binding")
	}
	next, err := engine.Select("session-2", profile, 0, "")
	if err != nil || next.ExecutionProfileID != "go-free" {
		t.Fatalf("a known free Go model must stay selectable: %#v, err %v", next, err)
	}
}

func TestShortBackoffStaysBindingWideForAnUnknownQuotaScope(t *testing.T) {
	now := time.Unix(1_000, 0)
	engine := NewEngine(WithClock(func() time.Time { return now }))
	engine.SetLimitFailureResolver(scopeOnlyResolver{scope: SuspensionModel})
	profile := goProfile()
	decision, _ := engine.Select("session-1", profile, 0, "")
	// A paid Go quota is not a Zen Free notice, so a model scope without a
	// reset keeps the existing binding-wide backoff.
	failure := &routingerr.Error{Code: routingerr.CodeQuotaLimited, Class: routingerr.ClassHard, FallbackAllowed: true}
	if _, err := engine.RecordFailureCircuit(context.Background(), "session-1", profile, decision.Generation, "go-paid", failure); err != nil {
		t.Fatal(err)
	}
	if !engine.Circuits().IsOpen("opencode", now) {
		t.Fatal("an unproved short scope must keep the binding-wide backoff")
	}
}

func TestZenFreeUsageNoticeIsAModelDailyCause(t *testing.T) {
	zen := Candidate{ModelID: "opencode/big-pickle", CatalogFree: true}
	notice := &routingerr.Error{Code: routingerr.CodeQuotaLimited, ClassifierRule: "opencode.stderr.free_usage_unlabelled.v1"}
	if got := FailureCauseFor(zen, notice); got != CauseFreeDailyLimit {
		t.Fatalf("zen free notice cause = %q", got)
	}
	paid := Candidate{ModelID: "opencode/paid-model"}
	if got := FailureCauseFor(paid, notice); got == CauseFreeDailyLimit {
		t.Fatal("a paid model must not be relabelled as a free daily limit")
	}
	if !shortQuotaSuspension(zen, notice, SuspensionModel) {
		t.Fatal("a Zen Free notice must narrow the short backoff to the model")
	}
	goPaid := Candidate{ModelID: "opencode-go/kimi-k2"}
	if !IsGoSubscriptionQuota(goPaid, &routingerr.Error{Code: routingerr.CodeQuotaLimited}) || IsGoSubscriptionQuota(Candidate{ModelID: "opencode-go/x-free"}, &routingerr.Error{Code: routingerr.CodeQuotaLimited}) {
		t.Fatal("Go subscription quota must cover paid Go models only")
	}
}
