package sqlite

import (
	"context"
	"testing"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentusage "github.com/kandev/kandev/internal/agent/usage"
)

func TestProviderLimitRoundTripReplacesAndClearsSettings(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	reset := time.Date(2026, 1, 15, 9, 0, 0, 0, time.FixedZone("KST", 9*3600))
	block := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	if err := repo.SaveProviderLimit(ctx, dynamicruntime.ProviderLimit{Provider: "opencode-go", MonthlyResetAt: &reset, MonthlyResetTimezone: "Asia/Seoul", BlockUntil: &block}); err != nil {
		t.Fatal(err)
	}
	limits, err := repo.ListProviderLimits(ctx)
	if err != nil || len(limits) != 1 {
		t.Fatalf("limits = %+v, err %v", limits, err)
	}
	got := limits[0]
	if got.Provider != "opencode-go" || got.MonthlyResetAt == nil || !got.MonthlyResetAt.Equal(reset) || got.MonthlyResetTimezone != "Asia/Seoul" || got.BlockUntil == nil || !got.BlockUntil.Equal(block) || got.UpdatedAt.IsZero() {
		t.Fatalf("stored limit = %+v", got)
	}
	if err := repo.SaveProviderLimit(ctx, dynamicruntime.ProviderLimit{Provider: "opencode-go"}); err != nil {
		t.Fatal(err)
	}
	limits, _ = repo.ListProviderLimits(ctx)
	if len(limits) != 1 || limits[0].MonthlyResetAt != nil || limits[0].BlockUntil != nil {
		t.Fatalf("cleared limit = %+v", limits)
	}
}

func TestAccountTierConfigKeepsOwnerAndLearnedSeparate(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	owner, learned, err := repo.LoadAccountTierConfig(ctx, "openrouter:auth")
	if err != nil || owner.Tiers != nil || learned.Tiers != nil {
		t.Fatalf("missing account = %+v %+v %v", owner, learned, err)
	}
	perDay := 500.0
	learnedDay := 900.0
	ownerConfig := agentusage.AccountTierConfig{Tiers: map[agentusage.BillingTier]agentusage.TierLimits{agentusage.TierFree: {RequestsPerDay: &perDay}}}
	learnedConfig := agentusage.AccountTierConfig{Tiers: map[agentusage.BillingTier]agentusage.TierLimits{agentusage.TierFree: {RequestsPerDay: &learnedDay, Learned: true}}}
	if err := repo.SaveAccountTierLearned(ctx, "openrouter:auth", learnedConfig); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveAccountTierOverrides(ctx, "openrouter:auth", ownerConfig); err != nil {
		t.Fatal(err)
	}
	owner, learned, err = repo.LoadAccountTierConfig(ctx, "openrouter:auth")
	if err != nil {
		t.Fatal(err)
	}
	if v := owner.Tiers[agentusage.TierFree].RequestsPerDay; v == nil || *v != 500 {
		t.Fatalf("owner = %+v", owner)
	}
	if v := learned.Tiers[agentusage.TierFree].RequestsPerDay; v == nil || *v != 900 || !learned.Tiers[agentusage.TierFree].Learned {
		t.Fatalf("learned value was replaced by the owner save: %+v", learned)
	}
}
