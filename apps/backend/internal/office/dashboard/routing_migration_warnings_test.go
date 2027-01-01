package dashboard_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kandev/kandev/internal/office/dashboard"
)

func TestDashboardRoutingMigrationWarnings(t *testing.T) {
	deps := newTestDeps(t)
	if _, err := deps.db.Exec(`
		CREATE TABLE office_routing_migration (
			workspace_id TEXT PRIMARY KEY,
			status TEXT NOT NULL,
			source_hash TEXT NOT NULL,
			report_json TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		)`); err != nil {
		t.Fatalf("create migration table: %v", err)
	}
	const report = `{"workspace_id":"ws-warn","status":"partial","warnings":[{"code":"legacy_tier_per_reason_not_migrated","workspace_id":"ws-warn","agent_id":"agent-1","agent_name":"CEO","provider_id":"claude-acp","tier":"balanced","reason":"not representable","message":"wake-reason tier policy was not migrated"}]}`
	if _, err := deps.db.Exec(`
		INSERT INTO office_routing_migration
			(workspace_id, status, source_hash, report_json, created_at, updated_at)
		VALUES ('ws-warn', 'partial', 'hash', ?, datetime('now'), datetime('now'))`, report); err != nil {
		t.Fatalf("insert migration report: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/office/workspaces/ws-warn/dashboard", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp dashboard.DashboardResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.RoutingMigrationWarnings) != 1 {
		t.Fatalf("warnings = %+v, want 1", resp.RoutingMigrationWarnings)
	}
	warning := resp.RoutingMigrationWarnings[0]
	if warning.Code != "legacy_tier_per_reason_not_migrated" || warning.AgentName != "CEO" ||
		warning.ProviderID != "claude-acp" || warning.Tier != "balanced" ||
		warning.Message != "wake-reason tier policy was not migrated" {
		t.Fatalf("warning = %+v", warning)
	}
}

func TestDashboardRoutingMigrationWarningsEmptyWhenMigrationTableMissing(t *testing.T) {
	deps := newTestDeps(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/office/workspaces/ws-none/dashboard", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp dashboard.DashboardResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.RoutingMigrationWarnings == nil || len(resp.RoutingMigrationWarnings) != 0 {
		t.Fatalf("warnings = %#v, want non-nil empty slice", resp.RoutingMigrationWarnings)
	}
}
