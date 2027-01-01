package store

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/agent/settings/models"
)

func seedDynamicActivationRows(t *testing.T, db *sqlx.DB, repo *sqliteRepository) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateAgent(ctx, &models.Agent{ID: "dynamic", Name: "dynamic"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p-active", "p-dormant", "p-unknown", "p-legacy", "cand-a", "cand-b"} {
		if err := repo.CreateAgentProfile(ctx, &models.AgentProfile{
			ID: id, AgentID: "dynamic", Name: id, AgentDisplayName: "Dynamic",
		}); err != nil {
			t.Fatal(err)
		}
	}
	routes := map[string][]models.DynamicAgentRoute{
		"p-active": {
			{DynamicProfileID: "p-active", Position: 0, ExecutionProfileID: "cand-a", Enabled: true,
				RulesJSON: `{"version":1,"selection":{"tier":{"mode":"round_robin","on_failure":"next_tier"},"model":{"note":"kept"}}}`},
			{DynamicProfileID: "p-active", Position: 1, ExecutionProfileID: "cand-b", Enabled: true,
				RulesJSON: `{"version":1,"selection":{"join_previous":true,"future":{"x":1}}}`},
		},
		"p-dormant": {
			{DynamicProfileID: "p-dormant", Position: 0, ExecutionProfileID: "cand-a", Enabled: true,
				RulesJSON: `{"version":1,"selection":{"tier":{"mode":"pace"}}}`},
		},
		"p-unknown": {
			{DynamicProfileID: "p-unknown", Position: 0, ExecutionProfileID: "cand-a", Enabled: true,
				RulesJSON: `{"version":1,"selection":{"join_previous":true}}`},
		},
		"p-legacy": {
			{DynamicProfileID: "p-legacy", Position: 0, ExecutionProfileID: "cand-a", Enabled: true,
				RulesJSON: `{"version":1,"selection":{"model":{"cost":"low"}}}`},
		},
	}
	for profileID, profileRoutes := range routes {
		doc := &models.DynamicAgentProfile{ProfileID: profileID, Version: 1}
		if err := repo.CreateDynamicAgentProfile(ctx, doc, profileRoutes); err != nil {
			t.Fatalf("create %s: %v", profileID, err)
		}
		// Simulate rows created before the activation column existed.
		if _, err := db.Exec(`UPDATE dynamic_agent_profiles SET tiers_activation = NULL WHERE profile_id = ?`, profileID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMigrateDynamicTierActivationsClassifiesExistingProfiles(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	repo, err := newSQLiteRepository(db, db, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	seedDynamicActivationRows(t, db, repo)

	if err := repo.MigrateDynamicTierActivations(ctx, true, true); err != nil {
		t.Fatalf("migrate active: %v", err)
	}
	assertActivation := func(profileID, want string) *models.DynamicAgentProfile {
		t.Helper()
		doc, _, err := repo.GetDynamicAgentProfile(ctx, profileID)
		if err != nil {
			t.Fatal(err)
		}
		if doc.TiersActivation != want {
			t.Fatalf("%s activation = %q, want %q", profileID, doc.TiersActivation, want)
		}
		return doc
	}
	assertActivation("p-active", models.TiersActivationActive)
	assertActivation("p-dormant", models.TiersActivationActive)
	assertActivation("p-unknown", models.TiersActivationActive)
	assertActivation("p-legacy", models.TiersActivationLegacy)

	// Saved selection documents and unknown metadata survive byte-for-byte.
	_, routes, err := repo.GetDynamicAgentProfile(ctx, "p-active")
	if err != nil {
		t.Fatal(err)
	}
	if routes[0].RulesJSON != `{"version":1,"selection":{"tier":{"mode":"round_robin","on_failure":"next_tier"},"model":{"note":"kept"}}}` {
		t.Fatalf("active route metadata rewritten: %s", routes[0].RulesJSON)
	}
	if routes[1].RulesJSON != `{"version":1,"selection":{"join_previous":true,"future":{"x":1}}}` {
		t.Fatalf("joined route metadata rewritten: %s", routes[1].RulesJSON)
	}
	// Re-running with a different prior setting never rewrites a settled
	// decision.
	if err := repo.MigrateDynamicTierActivations(ctx, false, false); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	assertActivation("p-active", models.TiersActivationActive)
	assertActivation("p-dormant", models.TiersActivationActive)
	assertActivation("p-unknown", models.TiersActivationActive)
}

func TestMigrateDynamicTierActivationsDormantAndUnknown(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	repo, err := newSQLiteRepository(db, db, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	seedDynamicActivationRows(t, db, repo)
	if err := repo.MigrateDynamicTierActivations(ctx, false, true); err != nil {
		t.Fatalf("migrate dormant: %v", err)
	}
	for _, id := range []string{"p-active", "p-dormant", "p-unknown"} {
		doc, _, err := repo.GetDynamicAgentProfile(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if doc.TiersActivation != models.TiersActivationDormant {
			t.Fatalf("%s activation = %q, want dormant", id, doc.TiersActivation)
		}
	}
	if err := repo.MigrateDynamicTierActivations(ctx, true, false); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	// Already settled rows keep dormant; the persisted decision is independent
	// of later restarts.
	settled, _, err := repo.GetDynamicAgentProfile(ctx, "p-active")
	if err != nil {
		t.Fatal(err)
	}
	if settled.TiersActivation != models.TiersActivationDormant {
		t.Fatalf("settled activation changed to %q", settled.TiersActivation)
	}
}

func TestMigrateDynamicTierActivationsUnknownKeepsFlatReview(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	repo, err := newSQLiteRepository(db, db, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	seedDynamicActivationRows(t, db, repo)
	if err := repo.MigrateDynamicTierActivations(context.Background(), false, false); err != nil {
		t.Fatalf("migrate unknown: %v", err)
	}
	for _, id := range []string{"p-active", "p-dormant", "p-unknown"} {
		doc, _, err := repo.GetDynamicAgentProfile(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if doc.TiersActivation != models.TiersActivationUnknown {
			t.Fatalf("%s activation = %q, want unknown", id, doc.TiersActivation)
		}
	}
}

func TestCreateDynamicAgentProfilePersistsExplicitActivation(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	repo, err := newSQLiteRepository(db, db, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := repo.CreateAgent(ctx, &models.Agent{ID: "dynamic", Name: "dynamic"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateAgentProfile(ctx, &models.AgentProfile{ID: "p", AgentID: "dynamic", Name: "p", AgentDisplayName: "D"}); err != nil {
		t.Fatal(err)
	}
	doc := &models.DynamicAgentProfile{ProfileID: "p", Version: 1, TiersActivation: models.TiersActivationDormant}
	if err := repo.CreateDynamicAgentProfile(ctx, doc, nil); err != nil {
		t.Fatal(err)
	}
	got, _, err := repo.GetDynamicAgentProfile(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if got.TiersActivation != models.TiersActivationDormant {
		t.Fatalf("activation = %q, want dormant", got.TiersActivation)
	}
	// An update that omits activation preserves the stored decision.
	updated := &models.DynamicAgentProfile{ProfileID: "p"}
	if err := repo.UpdateDynamicAgentProfile(ctx, updated, 1, nil); err != nil {
		t.Fatal(err)
	}
	got, _, err = repo.GetDynamicAgentProfile(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if got.TiersActivation != models.TiersActivationDormant {
		t.Fatalf("activation after update = %q, want dormant", got.TiersActivation)
	}
}
