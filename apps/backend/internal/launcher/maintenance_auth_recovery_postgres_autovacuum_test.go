package launcher

import (
	"context"
	"testing"
	"time"
)

// testRecoveryIgnoresAutovacuumWorker holds a real autovacuum worker on the
// target database and requires every peer check to accept it.
func testRecoveryIgnoresAutovacuumWorker(t *testing.T, dsn string) {
	t.Helper()
	ctx := context.Background()
	fixture := newPostgresRecoveryFixture(t, dsn)
	exec := func(statement string) {
		t.Helper()
		if _, err := fixture.target.ExecContext(ctx, statement); err != nil {
			t.Fatalf("prepare autovacuum worker: %s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = fixture.control.ExecContext(ctx, `ALTER SYSTEM RESET autovacuum_naptime`)
		_, _ = fixture.control.ExecContext(ctx, `SELECT pg_reload_conf()`)
	})
	// The cost limits keep the worker connected for longer than this test runs.
	exec(`CREATE TABLE recovery_autovacuum_probe (payload text) WITH (
		autovacuum_vacuum_threshold = 0, autovacuum_vacuum_scale_factor = 0,
		autovacuum_vacuum_cost_delay = 100, autovacuum_vacuum_cost_limit = 1)`)
	exec(`INSERT INTO recovery_autovacuum_probe SELECT repeat('x', 1000) FROM generate_series(1, 20000)`)
	exec(`DELETE FROM recovery_autovacuum_probe`)
	exec(`ALTER SYSTEM SET autovacuum_naptime = '1s'`)
	exec(`SELECT pg_reload_conf()`)
	requireAutovacuumWorker := func() {
		t.Helper()
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			var workers int
			if err := fixture.control.GetContext(ctx, &workers, `SELECT COUNT(*) FROM pg_stat_activity
				WHERE datid = $1 AND backend_type = 'autovacuum worker'`, fixture.info.DatabaseOID); err != nil {
				t.Fatalf("read autovacuum workers: %v", err)
			}
			if workers > 0 {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("no autovacuum worker connected to the recovery target")
	}
	requireAutovacuumWorker()

	if err := verifyPostgresNoPeers(ctx, fixture.target, fixture.info); err != nil {
		t.Fatalf("peer check with an autovacuum worker: %v", err)
	}
	fixture.closeAdmission(t)
	requireRecoveryGate(t, fixture)
	tx := beginRecoveryFenceTransaction(t, fixture)
	defer func() { _ = tx.Rollback() }()
	if err := lockPostgresRecoveryFence(ctx, tx, fixture.info); err != nil {
		t.Fatalf("recovery fence with an autovacuum worker: %v", err)
	}
	if err := checkSSOPrepareActivity(ctx, tx); err != nil {
		t.Fatalf("SSO preparation check with an autovacuum worker: %v", err)
	}
	requireAutovacuumWorker()
}
