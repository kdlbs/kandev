package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	dynamicruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	dbutil "github.com/kdlbs/kandev/apps/backend/internal/db"
)

const preNativeRouteStatesDDL = `
	CREATE TABLE dynamic_route_states (
		session_id TEXT PRIMARY KEY,
		logical_profile_id TEXT NOT NULL,
		execution_profile_id TEXT NOT NULL DEFAULT '',
		route_generation BIGINT NOT NULL DEFAULT 0,
		profile_version BIGINT NOT NULL DEFAULT 0,
		state TEXT NOT NULL DEFAULT 'selecting',
		continuation_json TEXT NOT NULL DEFAULT '',
		policy_state_json TEXT NOT NULL DEFAULT '',
		legacy_active_backfill_applied INTEGER NOT NULL DEFAULT 1,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);`

const preNativeRouteAttemptsDDL = `
	CREATE TABLE dynamic_route_attempts (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		logical_profile_id TEXT NOT NULL,
		execution_profile_id TEXT NOT NULL DEFAULT '',
		route_generation BIGINT NOT NULL,
		profile_version BIGINT NOT NULL,
		reason TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		selection_ordinal BIGINT,
		UNIQUE (session_id, route_generation),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);`

func TestNativeRouteOwnerMigrationPreservesRowsAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openNativeRouteSQLite(t)
	ts := seedPreNativeRouteOwners(t, db)

	if _, err := NewWithDB(db, db, nil); err != nil {
		t.Fatalf("first reopen migration: %v", err)
	}
	// Replay must be idempotent.
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("second reopen migration: %v", err)
	}
	assertNativeRouteHistory(t, ctx, repo, ts)
}

func openNativeRouteSQLite(t *testing.T) *sqlx.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "native-route-owner-migration.db")
	dbConn, err := dbutil.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func seedPreNativeRouteOwners(t *testing.T, db *sqlx.DB) time.Time {
	t.Helper()
	if _, err := NewWithDB(db, db, nil); err != nil {
		t.Fatalf("seed baseline schema: %v", err)
	}
	for _, stmt := range []string{
		`DROP TABLE dynamic_route_attempts`,
		`DROP TABLE dynamic_route_states`,
		preNativeRouteStatesDDL,
		preNativeRouteAttemptsDDL,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("rewind schema (%s): %v", stmt, err)
		}
	}

	ts := time.Date(2026, 5, 1, 12, 30, 0, 0, time.UTC)
	seedLegacyDynamicRouteTaskAndSessionAtGeneration(t, db, "task-mig-1", "sess-mig-1", "running", ts, 2)
	if _, err := db.Exec(db.Rebind(`
		INSERT INTO dynamic_route_states (
			session_id, logical_profile_id, execution_profile_id, route_generation, profile_version,
			state, continuation_json, policy_state_json, legacy_active_backfill_applied, updated_at
		) VALUES (?, 'prof-dyn', 'cand-1', 2, 3, 'active', '{"c":1}', '{"p":2}', 1, ?)`),
		"sess-mig-1", ts); err != nil {
		t.Fatalf("seed route state: %v", err)
	}
	if _, err := db.Exec(db.Rebind(`
		INSERT INTO dynamic_route_attempts (
			id, session_id, logical_profile_id, execution_profile_id, route_generation,
			profile_version, reason, created_at, selection_ordinal
		) VALUES ('att-1', ?, 'prof-dyn', 'cand-1', 2, 3, 'candidate_order', ?, 9)`),
		"sess-mig-1", ts); err != nil {
		t.Fatalf("seed route attempt: %v", err)
	}
	return ts
}

func assertNativeRouteHistory(t *testing.T, ctx context.Context, repo *Repository, ts time.Time) {
	t.Helper()
	state, err := repo.LoadRouteState(ctx, "sess-mig-1")
	if err != nil || state == nil {
		t.Fatalf("LoadRouteState = %#v err=%v, want non-nil", state, err)
	}
	if state.LogicalProfileID != "prof-dyn" || state.ExecutionProfileID != "cand-1" ||
		state.Generation != 2 || state.ProfileVersion != 3 || state.Status != "active" ||
		state.ContinuationJSON != `{"c":1}` || state.PolicyStateJSON != `{"p":2}` ||
		!state.UpdatedAt.Equal(ts) {
		t.Fatalf("migrated state = %#v, want preserved values and timestamp", state)
	}

	ordinals, err := repo.LastRouteSelectionOrdinals(ctx, "prof-dyn")
	if err != nil {
		t.Fatalf("LastRouteSelectionOrdinals: %v", err)
	}
	if ordinals["cand-1"] != 9 {
		t.Fatalf("migrated ordinal = %d, want 9", ordinals["cand-1"])
	}

	// Native route owner (non-task-session) must now persist alongside task sessions.
	if _, err := repo.db.Exec(`CREATE TABLE IF NOT EXISTS office_run_sessions (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatalf("create office_run_sessions: %v", err)
	}
	if _, err := repo.db.Exec(`INSERT INTO office_run_sessions (id) VALUES ('run-1')`); err != nil {
		t.Fatalf("seed office_run_sessions: %v", err)
	}
	nativeDecision := dynamicruntime.RouteDecision{
		SessionID:          "native:office-run-session:run-1",
		LogicalProfileID:   "office-ceo-dynamic",
		HistoryProfileID:   "prof-dyn",
		ExecutionProfileID: "cand-2",
		Generation:         1,
		ProfileVersion:     3,
		Reason:             "candidate_order",
		Status:             "starting",
	}
	nativeState := dynamicruntime.RouteState{
		SessionID:          nativeDecision.SessionID,
		LogicalProfileID:   nativeDecision.LogicalProfileID,
		ExecutionProfileID: nativeDecision.ExecutionProfileID,
		Generation:         1,
		ProfileVersion:     3,
		Status:             "starting",
		UpdatedAt:          ts.Add(time.Minute),
	}
	if err := repo.RecordRouteDecision(ctx, nativeDecision, nativeState); err != nil {
		t.Fatalf("RecordRouteDecision(native): %v", err)
	}
	attempts, err := repo.ListRouteAttempts(ctx, nativeDecision.SessionID)
	if err != nil || len(attempts) != 1 || attempts[0].LogicalProfileID != nativeDecision.LogicalProfileID {
		t.Fatalf("ListRouteAttempts(native) = %#v, %v, want one attempt with logical profile %q", attempts, err, nativeDecision.LogicalProfileID)
	}
	require.Equal(t, nativeDecision.HistoryProfileID, attempts[0].HistoryProfileID)
	require.Equal(t, ts.Add(time.Minute), attempts[0].CreatedAt.UTC())
	ordinals, err = repo.LastRouteSelectionOrdinals(ctx, "prof-dyn")
	if err != nil {
		t.Fatalf("LastRouteSelectionOrdinals after native decision: %v", err)
	}
	if ordinals["cand-2"] != 10 {
		t.Fatalf("shared history ordinal for cand-2 = %d, want 10", ordinals["cand-2"])
	}
}
