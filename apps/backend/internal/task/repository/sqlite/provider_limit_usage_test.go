package sqlite

import (
	"context"
	"testing"
	"time"
)

func TestUsageLimitObservationRoundTrip(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	at := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	observation := UsageLimitObservation{
		ID: "obs-1", ExecutionProfileID: "p1", AccountKey: "openrouter:auth", Code: "rate_limited", ObservedAt: at,
		Tier: "free", Dimension: "model_daily", ModelID: "openrouter/a-free", RequestsMinute: 3, RequestsDay: 50,
		ActiveTurns: 1, WindowUsageJSON: `{"day":{"requests":50}}`, TurnsDay: 7, TokensDay: 1200,
	}
	if err := repo.InsertUsageLimitObservation(ctx, observation); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ListUsageLimitObservationsSince(ctx, at.Add(-time.Minute))
	if err != nil || len(got) != 1 {
		t.Fatalf("observations = %+v, err %v", got, err)
	}
	if got[0].Dimension != "model_daily" || got[0].ModelID != "openrouter/a-free" || got[0].RequestsDay != 50 || got[0].TokensDay != 1200 || !got[0].ObservedAt.Equal(at) {
		t.Fatalf("observation = %+v", got[0])
	}
	if later, err := repo.ListUsageLimitObservationsSince(ctx, at.Add(time.Second)); err != nil || len(later) != 0 {
		t.Fatalf("observations after the hit = %+v, err %v", later, err)
	}
}

func TestManualWindowUsageRequiresProfilesAndCountsNothingWhenEmpty(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if _, err := repo.GetManualWindowUsageForProfiles(ctx, []string{""}, now.Add(-time.Hour), now); err == nil {
		t.Fatal("a window read without a concrete profile must fail")
	}
	usage, err := repo.GetManualWindowUsageForProfiles(ctx, []string{"p1"}, now.Add(-time.Hour), now)
	if err != nil || usage.EventCount != 0 || usage.TurnCount != 0 {
		t.Fatalf("empty ledger usage = %+v, err %v", usage, err)
	}
	groups, err := repo.GetManualModelWindowUsageForProfiles(ctx, []string{"p1"}, now.Add(-time.Hour), now)
	if err != nil || len(groups) != 0 {
		t.Fatalf("empty model groups = %+v, err %v", groups, err)
	}
	if active, err := repo.CountLimitActiveTurns(ctx, []string{"p1"}, "session-1"); err != nil || active != 0 {
		t.Fatalf("active turns = %d, err %v", active, err)
	}
	if active, err := repo.CountLimitActiveTurns(ctx, nil, ""); err != nil || active != 0 {
		t.Fatalf("active turns without profiles = %d, err %v", active, err)
	}
}
