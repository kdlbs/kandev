package routingmigration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	runsmodels "github.com/kandev/kandev/internal/runs/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func TestLegacyOfficeRoutingMigratesToDynamicProfilesSQLite(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	exerciseLegacyOfficeRoutingMigration(t, db)
}

func TestLegacyOfficeRoutingMigratesToDynamicProfilesPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	exerciseLegacyOfficeRoutingMigration(t, db)
}

func exerciseLegacyOfficeRoutingMigration(t *testing.T, db *sqlx.DB) {
	t.Helper()
	ctx := context.Background()
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store: %v", err)
	}
	if _, err := taskrepo.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("task schema: %v", err)
	}
	officeRepo, err := officesqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("office schema: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, db.Rebind(query), args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	mustExec(`INSERT INTO workspaces (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		"ws-mig", "Acme", now, now)
	mustExec(`INSERT INTO agents (id, name, supports_mcp, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
		"agent-claude", "claude-acp", now, now)
	mustExec(`INSERT INTO agents (id, name, supports_mcp, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
		"agent-codex", "codex-acp", now, now)

	insertProfile := func(id, agentID, name, model, workspaceID, role, settings, executionAgentProfile string) {
		t.Helper()
		mustExec(`
			INSERT INTO agent_profiles (
				id, agent_id, name, agent_display_name, model, enabled, user_modified,
				created_at, updated_at, workspace_id, role, settings, permissions, status,
				execution_agent_profile_id
			) VALUES (?, ?, ?, ?, ?, 1, 0, ?, ?, ?, ?, ?, '{}', 'idle', ?)
		`, id, agentID, name, "Agent", model, now, now, workspaceID, role, settings, executionAgentProfile)
	}
	insertProfile("p-claude-frontier", "agent-claude", "Claude Frontier", "opus", "", "claude", "{}", "")
	insertProfile("p-claude-balanced", "agent-claude", "Claude Balanced", "sonnet", "", "claude", "{}", "")
	insertProfile("p-claude-economy", "agent-claude", "Claude Economy", "haiku", "", "claude", "{}", "")
	insertProfile("p-codex-frontier", "agent-codex", "Codex Frontier", "gpt-5.5", "", "claude", "{}", "")
	insertProfile("p-codex-balanced", "agent-codex", "Codex Balanced", "gpt-5.4", "", "claude", "{}", "")
	insertProfile("p-existing", "agent-claude", "Existing", "sonnet", "", "claude", "{}", "")
	// Concrete profiles above used role="claude" only to satisfy NOT NULL style;
	// reset to shallow profiles before migration.
	mustExec(`UPDATE agent_profiles SET role = '' WHERE id LIKE 'p-%'`)

	insertProfile("office-ceo", "agent-claude", "CEO", "", "ws-mig", "ceo", "{}", "")
	insertProfile("office-worker", "agent-claude", "Worker", "", "ws-mig", "worker",
		`{"routing":{"provider_order_source":"override","provider_order":["claude-acp"],"tier_source":"override","tier":"frontier"}}`, "")
	insertProfile("office-qa", "agent-claude", "QA", "", "ws-mig", "qa", "{}", "p-existing")

	providerProfiles := `{
		"claude-acp":{"execution_profile_ids":{"frontier":"p-claude-frontier","balanced":"p-claude-balanced","economy":"p-claude-economy"}},
		"codex-acp":{"execution_profile_ids":{"frontier":"p-codex-frontier","balanced":"p-codex-balanced","economy":""}}
	}`
	mustExec(`INSERT INTO office_workspace_routing
		(workspace_id, enabled, default_tier, provider_order, provider_profiles, tier_per_reason, role_tiers, updated_at)
		VALUES (?, 1, 'balanced', '["claude-acp","codex-acp"]', ?, '{"heartbeat":"economy"}', '{"worker":"economy"}', ?)`,
		"ws-mig", providerProfiles, now)
	mustExec(`INSERT INTO office_provider_health
		(workspace_id, provider_id, scope, scope_value, state, error_code, backoff_step, last_failure, raw_excerpt, updated_at)
		VALUES (?, 'claude-acp', 'provider', '', 'degraded', 'quota_exceeded', 2, ?, 'legacy health', ?)`,
		"ws-mig", now, now)
	legacyRun := &runsmodels.Run{
		AgentProfileID: "office-ceo", WorkspaceID: "ws-mig", Reason: "task_assigned",
		Payload: `{"task_id":"task-legacy"}`, Status: "queued", RequestedAt: now,
	}
	if err := officeRepo.CreateRun(ctx, legacyRun); err != nil {
		t.Fatalf("create legacy run: %v", err)
	}
	finishedAt := now.Add(time.Second)
	if err := officeRepo.AppendRouteAttempt(ctx, &officemodels.RouteAttempt{
		RunID: legacyRun.ID, Seq: 1, ExecutionProfileID: "p-claude-balanced",
		ProviderID: "claude-acp", Model: "sonnet", Tier: "balanced",
		TierSource: "workspace_override", Outcome: "failed_other",
		ErrorCode: "quota_exceeded", RawExcerpt: "legacy attempt",
		StartedAt: now, FinishedAt: &finishedAt,
	}); err != nil {
		t.Fatalf("create legacy route attempt: %v", err)
	}

	beforeRouting := snapshotRawRow(t, db, `SELECT workspace_id, enabled, default_tier, provider_order, provider_profiles, tier_per_reason, role_tiers FROM office_workspace_routing WHERE workspace_id = ?`, "ws-mig")
	beforeHealth := snapshotRawRow(t, db, `SELECT workspace_id, provider_id, scope, scope_value, state, error_code, backoff_step, raw_excerpt FROM office_provider_health WHERE workspace_id = ?`, "ws-mig")
	beforeAttempts := snapshotRawRow(t, db, `SELECT run_id, seq, execution_profile_id, provider_id, model, tier, tier_source, outcome, error_code, raw_excerpt FROM office_run_route_attempts WHERE run_id = ?`, legacyRun.ID)

	result, err := Migrate(ctx, db, nil)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(result.Workspaces) != 1 {
		t.Fatalf("workspaces migrated = %d, want 1", len(result.Workspaces))
	}
	report := result.Workspaces[0]
	if report.Status != StatusPartial || len(report.Warnings) == 0 {
		t.Fatalf("report = %+v, want partial with unrepresentable warning", report)
	}
	foundWakeWarning := false
	for _, warning := range report.Warnings {
		if warning.Code == WarningWakeReasonPolicy {
			foundWakeWarning = true
		}
	}
	if !foundWakeWarning {
		t.Fatalf("warnings = %+v, want wake-reason policy warning", report.Warnings)
	}
	if len(report.BoundAgentIDs) != 2 {
		t.Fatalf("bound agents = %v, want CEO and Worker", report.BoundAgentIDs)
	}

	ceoBinding := readExecutionBinding(t, db, "office-ceo")
	workerBinding := readExecutionBinding(t, db, "office-worker")
	if qaBinding := readExecutionBinding(t, db, "office-qa"); qaBinding != "p-existing" {
		t.Fatalf("QA binding overwritten = %q, want p-existing", qaBinding)
	}
	if ceoBinding == "" || workerBinding == "" || ceoBinding == workerBinding {
		t.Fatalf("bindings ceo=%q worker=%q", ceoBinding, workerBinding)
	}
	ceoCandidates := readDynamicCandidateIDs(t, db, ceoBinding)
	wantCEO := []string{"p-claude-balanced", "p-codex-balanced"}
	if !equalStrings(ceoCandidates, wantCEO) {
		t.Fatalf("CEO candidates = %v, want %v", ceoCandidates, wantCEO)
	}
	workerCandidates := readDynamicCandidateIDs(t, db, workerBinding)
	if !equalStrings(workerCandidates, []string{"p-claude-frontier"}) {
		t.Fatalf("Worker candidates = %v, want [p-claude-frontier]", workerCandidates)
	}
	if got := readDynamicCandidateIDs(t, db, findProfileByName(t, db, "Office Acme Economy")); len(got) != 1 || got[0] != "p-claude-economy" {
		t.Fatalf("Economy candidates = %v, want [p-claude-economy]", got)
	}
	var rules string
	if err := db.GetContext(ctx, &rules, db.Rebind(`SELECT rules_json FROM dynamic_agent_routes WHERE dynamic_profile_id = ? AND position = 0`), ceoBinding); err != nil {
		t.Fatalf("read rules: %v", err)
	}
	var policy map[string]any
	if err := json.Unmarshal([]byte(rules), &policy); err != nil || policy["version"] != float64(1) {
		t.Fatalf("rules_json = %q, err=%v", rules, err)
	}

	// Legacy rows are preserved byte-for-byte.
	if after := snapshotRawRow(t, db, `SELECT workspace_id, enabled, default_tier, provider_order, provider_profiles, tier_per_reason, role_tiers FROM office_workspace_routing WHERE workspace_id = ?`, "ws-mig"); after != beforeRouting {
		t.Fatalf("legacy workspace routing changed:\nbefore=%s\nafter=%s", beforeRouting, after)
	}
	if after := snapshotRawRow(t, db, `SELECT workspace_id, provider_id, scope, scope_value, state, error_code, backoff_step, raw_excerpt FROM office_provider_health WHERE workspace_id = ?`, "ws-mig"); after != beforeHealth {
		t.Fatalf("legacy provider health changed:\nbefore=%s\nafter=%s", beforeHealth, after)
	}
	if after := snapshotRawRow(t, db, `SELECT run_id, seq, execution_profile_id, provider_id, model, tier, tier_source, outcome, error_code, raw_excerpt FROM office_run_route_attempts WHERE run_id = ?`, legacyRun.ID); after != beforeAttempts {
		t.Fatalf("legacy route attempt changed:\nbefore=%s\nafter=%s", beforeAttempts, after)
	}

	// A user edit to the migrated profile is never overwritten by a rerun,
	// including after the marker is removed to exercise the defensive path.
	if _, err := db.ExecContext(ctx, db.Rebind(`UPDATE agent_profiles SET name = ? WHERE id = ?`), "My Edited CEO Route", ceoBinding); err != nil {
		t.Fatalf("user edit migrated profile: %v", err)
	}
	if _, err := db.ExecContext(ctx, db.Rebind(`UPDATE dynamic_agent_profiles SET version = version + 1 WHERE profile_id = ?`), ceoBinding); err != nil {
		t.Fatalf("user edit profile version: %v", err)
	}
	second, err := Migrate(ctx, db, nil)
	if err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if len(second.Workspaces) != 0 {
		t.Fatalf("second pass migrated %d workspaces, want idempotent 0", len(second.Workspaces))
	}
	if got := readProfileName(t, db, ceoBinding); got != "My Edited CEO Route" {
		t.Fatalf("migrated profile edit overwritten = %q", got)
	}
	if _, err := db.ExecContext(ctx, db.Rebind(`DELETE FROM office_routing_migration WHERE workspace_id = ?`), "ws-mig"); err != nil {
		t.Fatalf("delete marker: %v", err)
	}
	third, err := Migrate(ctx, db, nil)
	if err != nil {
		t.Fatalf("third Migrate: %v", err)
	}
	if len(third.Workspaces) != 1 || len(third.Workspaces[0].CreatedProfileIDs) != 0 {
		t.Fatalf("rerun after marker removal = %+v, want no created profiles", third.Workspaces)
	}
	if got := readProfileName(t, db, ceoBinding); got != "My Edited CEO Route" {
		t.Fatalf("rerun overwrote user-edited profile = %q", got)
	}
}

func newRoutingMigrationSQLite(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store: %v", err)
	}
	if _, err := taskrepo.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("task schema: %v", err)
	}
	if _, err := officesqlite.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("office schema: %v", err)
	}
	return db
}

func seedLegacyMigrationWorkspace(t *testing.T, db *sqlx.DB, workspaceID string, enabled int, order, profiles string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, db.Rebind(query), args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	exec(`INSERT OR IGNORE INTO agents (id, name, supports_mcp, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
		"agent-claude", "claude-acp", now, now)
	exec(`INSERT OR IGNORE INTO agents (id, name, supports_mcp, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
		"agent-codex", "codex-acp", now, now)
	exec(`INSERT INTO workspaces (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		workspaceID, workspaceID, now, now)
	insertProfile := func(id, agentID, model string) {
		t.Helper()
		exec(`INSERT INTO agent_profiles (
			id, agent_id, name, agent_display_name, model, enabled, user_modified,
			created_at, updated_at, workspace_id, role, settings, permissions, status,
			execution_agent_profile_id
		) VALUES (?, ?, ?, ?, ?, 1, 0, ?, ?, '', '', '{}', '{}', 'idle', '')`,
			id, agentID, id, id, model, now, now)
	}
	insertProfile("p-claude-frontier-"+workspaceID, "agent-claude", "opus")
	insertProfile("p-claude-balanced-"+workspaceID, "agent-claude", "sonnet")
	insertProfile("p-claude-economy-"+workspaceID, "agent-claude", "haiku")
	insertProfile("p-codex-balanced-"+workspaceID, "agent-codex", "gpt")
	exec(`INSERT INTO agent_profiles (
		id, agent_id, name, agent_display_name, model, enabled, user_modified,
		created_at, updated_at, workspace_id, role, settings, permissions, status,
		execution_agent_profile_id
	) VALUES (?, 'agent-claude', 'CEO', 'CEO', '', 1, 0, ?, ?, ?, 'ceo', '{}', '{}', 'idle', '')`,
		"office-"+workspaceID, now, now, workspaceID)
	exec(`INSERT INTO office_workspace_routing
		(workspace_id, enabled, default_tier, provider_order, provider_profiles, tier_per_reason, role_tiers, updated_at)
		VALUES (?, ?, 'balanced', ?, ?, '{}', '{}', ?)`,
		workspaceID, enabled, order, profiles, now)
}

func TestLegacyOfficeRoutingDisabledWorkspaceBindsOnlyFirstProviderCandidate(t *testing.T) {
	db := newRoutingMigrationSQLite(t)
	workspaceID := "ws-disabled"
	profiles := `{"claude-acp":{"execution_profile_ids":{"balanced":"p-claude-balanced-ws-disabled"}},"codex-acp":{"execution_profile_ids":{"balanced":"p-codex-balanced-ws-disabled"}}}`
	seedLegacyMigrationWorkspace(t, db, workspaceID, 0, `["claude-acp","codex-acp"]`, profiles)
	result, err := Migrate(context.Background(), db, nil)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(result.Workspaces) != 1 || len(result.Workspaces[0].BoundAgentIDs) != 1 {
		t.Fatalf("result = %+v, want one bound agent", result)
	}
	binding := readExecutionBinding(t, db, "office-"+workspaceID)
	if binding == "" {
		t.Fatal("disabled workspace Office agent was not bound")
	}
	candidates := readDynamicCandidateIDs(t, db, binding)
	if !equalStrings(candidates, []string{"p-claude-balanced-" + workspaceID}) {
		t.Fatalf("disabled workspace candidates = %v, want only first provider", candidates)
	}
}

func TestLegacyOfficeRoutingDisabledWorkspaceDoesNotBindWhenFirstProviderUnmapped(t *testing.T) {
	db := newRoutingMigrationSQLite(t)
	workspaceID := "ws-disabled-unmapped"
	// The first provider has no mapping; legacy disabled routing did not fall
	// through to the second provider, so binding it would change the model.
	profiles := `{"claude-acp":{"execution_profile_ids":{"balanced":"p-claude-balanced-ws-disabled-unmapped"}}}`
	seedLegacyMigrationWorkspace(t, db, workspaceID, 0, `["codex-acp","claude-acp"]`, profiles)
	result, err := Migrate(context.Background(), db, nil)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(result.Workspaces) != 1 || len(result.Workspaces[0].BoundAgentIDs) != 0 {
		t.Fatalf("result = %+v, want no bound agents", result)
	}
	if binding := readExecutionBinding(t, db, "office-"+workspaceID); binding != "" {
		t.Fatalf("binding = %q, want empty when first provider is unmapped", binding)
	}
	var dynamicProfiles int
	if err := db.Get(&dynamicProfiles, db.Rebind(`SELECT COUNT(*) FROM agent_profiles WHERE agent_id = 'dynamic'`)); err != nil {
		t.Fatalf("count dynamic profiles: %v", err)
	}
	if dynamicProfiles != 0 {
		t.Fatalf("dynamic profiles = %d, want 0", dynamicProfiles)
	}
}

func TestLegacyOfficeRoutingMigrationReturnsDatabaseErrorAndRetries(t *testing.T) {
	db := newRoutingMigrationSQLite(t)
	workspaceID := "ws-retry"
	profiles := `{"claude-acp":{"tier_map":{"frontier":"opus","balanced":"sonnet","economy":"haiku"}}}`
	seedLegacyMigrationWorkspace(t, db, workspaceID, 1, `["claude-acp"]`, profiles)
	if _, err := db.Exec(`ALTER TABLE agent_profiles RENAME TO agent_profiles_unavailable`); err != nil {
		t.Fatalf("rename agent_profiles: %v", err)
	}
	if _, err := Migrate(context.Background(), db, nil); err == nil {
		t.Fatal("Migrate succeeded despite database error during candidate resolution")
	}
	var markers int
	if err := db.Get(&markers, db.Rebind(`SELECT COUNT(*) FROM office_routing_migration WHERE workspace_id = ?`), workspaceID); err != nil {
		t.Fatalf("count marker: %v", err)
	}
	if markers != 0 {
		t.Fatalf("marker rows after failed migration = %d, want 0", markers)
	}
	if _, err := db.Exec(`ALTER TABLE agent_profiles_unavailable RENAME TO agent_profiles`); err != nil {
		t.Fatalf("restore agent_profiles: %v", err)
	}
	result, err := Migrate(context.Background(), db, nil)
	if err != nil {
		t.Fatalf("retry Migrate: %v", err)
	}
	if len(result.Workspaces) != 1 || len(result.Workspaces[0].BoundAgentIDs) != 1 {
		t.Fatalf("retry result = %+v, want one migrated workspace", result)
	}
	if err := db.Get(&markers, db.Rebind(`SELECT COUNT(*) FROM office_routing_migration WHERE workspace_id = ?`), workspaceID); err != nil || markers != 1 {
		t.Fatalf("marker rows after retry = %d, %v; want 1", markers, err)
	}
}

func snapshotRawRow(t *testing.T, db *sqlx.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.Queryx(db.Rebind(query), args...)
	if err != nil {
		t.Fatalf("snapshot query: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []map[string]any
	for rows.Next() {
		row := map[string]any{}
		if err := rows.MapScan(row); err != nil {
			t.Fatalf("map scan: %v", err)
		}
		out = append(out, row)
	}
	payload, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	return string(payload)
}

func readExecutionBinding(t *testing.T, db *sqlx.DB, profileID string) string {
	t.Helper()
	var binding string
	if err := db.Get(&binding, db.Rebind(`SELECT execution_agent_profile_id FROM agent_profiles WHERE id = ?`), profileID); err != nil {
		t.Fatalf("read binding %s: %v", profileID, err)
	}
	return binding
}

func readProfileName(t *testing.T, db *sqlx.DB, profileID string) string {
	t.Helper()
	var name string
	if err := db.Get(&name, db.Rebind(`SELECT name FROM agent_profiles WHERE id = ?`), profileID); err != nil {
		t.Fatalf("read profile name %s: %v", profileID, err)
	}
	return name
}

func findProfileByName(t *testing.T, db *sqlx.DB, name string) string {
	t.Helper()
	var id string
	if err := db.Get(&id, db.Rebind(`SELECT id FROM agent_profiles WHERE name = ? AND agent_id = 'dynamic'`), name); err != nil {
		t.Fatalf("find migrated profile %q: %v", name, err)
	}
	return id
}

func readDynamicCandidateIDs(t *testing.T, db *sqlx.DB, profileID string) []string {
	t.Helper()
	var ids []string
	if err := db.Select(&ids, db.Rebind(`SELECT execution_profile_id FROM dynamic_agent_routes WHERE dynamic_profile_id = ? ORDER BY position`), profileID); err != nil {
		t.Fatalf("read dynamic candidates %s: %v", profileID, err)
	}
	return ids
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
