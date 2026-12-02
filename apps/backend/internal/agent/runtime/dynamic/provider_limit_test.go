package dynamic

import (
	"testing"
	"time"
)

func TestProviderLimitMonthlyResetRepeatsAndClampsToMonthEnd(t *testing.T) {
	anchor := time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC)
	limit := ProviderLimit{Provider: "opencode-go", MonthlyResetAt: &anchor}
	next, ok := limit.NextMonthlyReset(time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC))
	if !ok || !next.Equal(time.Date(2026, 2, 28, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("February reset = %v %v", next, ok)
	}
	next, _ = limit.NextMonthlyReset(time.Date(2026, 2, 28, 9, 0, 0, 0, time.UTC))
	if !next.Equal(time.Date(2026, 3, 31, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("reset at the instant moves to the next month: %v", next)
	}
	seoul := "Asia/Seoul"
	local := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("KST", 9*3600))
	zoned := ProviderLimit{MonthlyResetAt: &local, MonthlyResetTimezone: seoul}
	next, _ = zoned.NextMonthlyReset(time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	if !next.Equal(time.Date(2026, 1, 31, 15, 0, 0, 0, time.UTC)) {
		t.Fatalf("zoned reset = %v", next.UTC())
	}
	if _, ok := (ProviderLimit{}).NextMonthlyReset(time.Now()); ok {
		t.Fatal("an unset monthly reset must report none")
	}
}

func TestProviderLimitBlockCoversOnlyTheFuture(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	if until, ok := (ProviderLimit{BlockUntil: &future}).BlockedUntil(now); !ok || !until.Equal(future) {
		t.Fatalf("future block = %v %v", until, ok)
	}
	if _, ok := (ProviderLimit{BlockUntil: &past}).BlockedUntil(now); ok {
		t.Fatal("an expired block must not apply")
	}
}

func TestProviderOfNormalizesModelPrefixes(t *testing.T) {
	cases := map[string]string{"OpenRouter/x-free": "openrouter", "opencode-go/kimi": "opencode-go", "model": "", "/model": ""}
	for model, want := range cases {
		if got := ProviderOf(model); got != want {
			t.Fatalf("ProviderOf(%q) = %q, want %q", model, got, want)
		}
	}
}

func TestEngineSkipsCandidateUnderOperatorProviderBlock(t *testing.T) {
	now := time.Unix(100, 0)
	engine := NewEngine(WithClock(func() time.Time { return now }))
	profile := Profile{ID: "dynamic-1", Candidates: []Candidate{
		{ID: "blocked", Enabled: true, BindingKey: "blocked", SuspendedUntil: now.Add(time.Hour)},
		{ID: "fallback", Enabled: true, BindingKey: "fallback"},
	}}
	decision, err := engine.Select("session-1", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "fallback" {
		t.Fatalf("decision = %#v, err %v", decision, err)
	}
	profile.Candidates[0].SuspendedUntil = now.Add(-time.Second)
	decision, err = engine.Select("session-2", profile, 0, "")
	if err != nil || decision.ExecutionProfileID != "blocked" {
		t.Fatalf("expired block decision = %#v, err %v", decision, err)
	}
}
