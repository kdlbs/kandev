package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	officemodels "github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/office/routing"
	runsmodels "github.com/kandev/kandev/internal/runs/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func TestLegacyOfficeRoutingRowsSurviveUpgrade(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store init: %v", err)
	}
	if _, err := taskrepo.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("task schema init: %v", err)
	}
	exerciseLegacyOfficeRoutingRetention(t, db)
}

func TestPostgresLegacyOfficeRoutingRowsSurviveUpgrade(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	exerciseLegacyOfficeRoutingRetention(t, db)
}

func exerciseLegacyOfficeRoutingRetention(t *testing.T, db *sqlx.DB) {
	t.Helper()
	ctx := context.Background()
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store: %v", err)
	}
	if _, err := taskrepo.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("task schema: %v", err)
	}
	repo, err := sqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("initial schema: %v", err)
	}

	cfg := &routing.WorkspaceConfig{
		Enabled:       true,
		DefaultTier:   routing.TierFrontier,
		ProviderOrder: []routing.ProviderID{"claude-acp", "codex-acp"},
		ProviderProfiles: map[routing.ProviderID]routing.ProviderProfile{
			"claude-acp": {
				TierMap:             routing.TierMap{Frontier: "opus", Balanced: "sonnet"},
				ExecutionProfileIDs: routing.ExecutionProfileIDs{Frontier: "profile-frontier"},
				Mode:                "default",
				Flags:               []string{"--quiet"},
				Env:                 map[string]string{"FOO": "bar"},
			},
		},
		TierPerReason: routing.TierPerReason{
			routing.WakeReasonHeartbeat: routing.TierEconomy,
		},
	}
	if err := repo.UpsertWorkspaceRouting(ctx, "ws-legacy", cfg); err != nil {
		t.Fatalf("seed workspace routing: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	health := officemodels.ProviderHealth{
		WorkspaceID: "ws-legacy", ProviderID: "claude-acp", Scope: officemodels.ProviderHealthScopeProvider,
		State: officemodels.ProviderHealthDegraded, ErrorCode: "quota_exceeded",
		RetryAt: &now, BackoffStep: 2, LastFailure: &now, RawExcerpt: "retained excerpt",
	}
	if err := repo.MarkProviderDegraded(ctx, health); err != nil {
		t.Fatalf("seed provider health: %v", err)
	}
	run := &runsmodels.Run{
		AgentProfileID: "legacy-identity", Reason: "task_assigned", Payload: `{"task_id":"task-legacy"}`,
		Status: "queued", CoalescedCount: 1,
	}
	if err := repo.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	finished := now.Add(time.Second)
	if err := repo.AppendRouteAttempt(ctx, &officemodels.RouteAttempt{
		RunID: run.ID, Seq: 1, ExecutionProfileID: "profile-frontier", ProviderID: "claude-acp",
		Model: "opus", Tier: "frontier", TierSource: "workspace_override", Outcome: "failed_other",
		ErrorCode: "quota_exceeded", RawExcerpt: "legacy row", StartedAt: now, FinishedAt: &finished,
	}); err != nil {
		t.Fatalf("seed route attempt: %v", err)
	}

	// Simulated upgrade: every schema and migration runs again against the
	// existing database containing legacy rows.
	if _, err := sqlite.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("upgrade schema: %v", err)
	}

	gotCfg, err := repo.GetWorkspaceRouting(ctx, "ws-legacy")
	if err != nil {
		t.Fatalf("read workspace routing after upgrade: %v", err)
	}
	if !gotCfg.Enabled || gotCfg.DefaultTier != routing.TierFrontier ||
		len(gotCfg.ProviderOrder) != 2 || gotCfg.ProviderOrder[0] != "claude-acp" ||
		gotCfg.ProviderProfiles["claude-acp"].ExecutionProfileID(routing.TierFrontier) != "profile-frontier" ||
		gotCfg.ProviderProfiles["claude-acp"].Mode != "default" ||
		gotCfg.ProviderProfiles["claude-acp"].Env["FOO"] != "bar" ||
		gotCfg.TierPerReason[routing.WakeReasonHeartbeat] != routing.TierEconomy {
		t.Fatalf("workspace routing row changed across upgrade: %+v", gotCfg)
	}
	gotHealth, err := repo.GetProviderHealth(ctx, "ws-legacy", "claude-acp", string(officemodels.ProviderHealthScopeProvider), "")
	if err != nil || gotHealth == nil {
		t.Fatalf("read provider health after upgrade: %v", err)
	}
	if gotHealth.State != officemodels.ProviderHealthDegraded || gotHealth.ErrorCode != "quota_exceeded" ||
		gotHealth.BackoffStep != 2 || gotHealth.RawExcerpt != "retained excerpt" {
		t.Fatalf("provider health row changed across upgrade: %+v", gotHealth)
	}
	attempts, err := repo.ListRouteAttempts(ctx, run.ID)
	if err != nil {
		t.Fatalf("list route attempts after upgrade: %v", err)
	}
	if len(attempts) != 1 || attempts[0].ExecutionProfileID != "profile-frontier" ||
		attempts[0].TierSource != "workspace_override" || attempts[0].Outcome != "failed_other" ||
		attempts[0].ErrorCode != "quota_exceeded" || attempts[0].RawExcerpt != "legacy row" {
		t.Fatalf("route attempt row changed across upgrade: %+v", attempts)
	}

	// Unrelated Office activity does not mutate the retained rows.
	_, _ = repo.ListRuns(ctx, "ws-legacy")
	gotCfg2, err := repo.GetWorkspaceRouting(ctx, "ws-legacy")
	if err != nil || !gotCfg2.Enabled || gotCfg2.DefaultTier != routing.TierFrontier {
		t.Fatalf("workspace routing row changed after unrelated reads: %+v, %v", gotCfg2, err)
	}
}
