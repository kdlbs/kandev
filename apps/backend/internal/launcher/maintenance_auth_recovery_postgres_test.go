package launcher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/common/config"
)

func TestOfflineRecoveryPostgresFence(t *testing.T) {
	if os.Getenv("KANDEV_TEST_SSO_RECOVERY_POSTGRES") != "1" {
		t.Skip("set KANDEV_TEST_SSO_RECOVERY_POSTGRES=1 to run PostgreSQL offline recovery fence cases")
	}
	dsn := os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("KANDEV_TEST_POSTGRES_DSN is required when KANDEV_TEST_SSO_RECOVERY_POSTGRES=1")
	}

	t.Run("autovacuum-worker", func(t *testing.T) {
		testRecoveryIgnoresAutovacuumWorker(t, dsn)
	})

	t.Run("other-home", func(t *testing.T) {
		priorBinary, priorSource := requirePinnedPriorBackendInputs(t)
		fixture := newPostgresRecoveryFixture(t, dsn)
		recoveryHome := filepath.Join(t.TempDir(), "recovery-home")
		otherHome := filepath.Join(t.TempDir(), "other-home")
		if err := os.MkdirAll(recoveryHome, 0o700); err != nil {
			t.Fatalf("create recovery home: %v", err)
		}
		if err := os.MkdirAll(otherHome, 0o700); err != nil {
			t.Fatalf("create other backend home: %v", err)
		}
		recoveryCfg := &config.Config{HomeDir: recoveryHome, Database: fixture.database}
		recoveryOwner, err := acquireAuthRecoveryOwnership(recoveryCfg)
		if err != nil {
			t.Fatalf("acquire recovery home's local ownership lock: %v", err)
		}
		defer func() { _ = recoveryOwner.Close() }()
		prior := startPinnedPriorBackend(t, fixture, priorBinary, priorSource, otherHome)
		if filepath.Clean(otherHome) == filepath.Clean(recoveryHome) {
			t.Fatal("prior backend and recovery must use different homes")
		}
		var priorWrite string
		if err := fixture.target.GetContext(context.Background(), &priorWrite,
			`SELECT value FROM recovery_writer_sentinel WHERE id = 1`); err != nil || priorWrite != "prior-backend-write" {
			t.Fatalf("pinned prior backend write = %q err=%v", priorWrite, err)
		}
		before, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil {
			t.Fatalf("snapshot before other-home refusal: %v", err)
		}
		fixture.closeAdmission(t)
		requireRecoveryGate(t, fixture)

		tx := beginRecoveryFenceTransaction(t, fixture)
		if err := lockPostgresRecoveryFence(context.Background(), tx, fixture.info); err == nil || !strings.Contains(err.Error(), "active target connection") {
			_ = tx.Rollback()
			t.Fatalf("recovery fence error = %v, want active prior backend refusal", err)
		}
		_ = tx.Rollback()
		after, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil || after != before {
			t.Fatalf("other-home refusal changed database digest: before=%s after=%s err=%v", before, after, err)
		}
		assertPostgresRecoveryPassword(t, fixture, fixture.oldHash, "initial-password")
		var peerCount int
		if err := fixture.control.GetContext(context.Background(), &peerCount, `SELECT COUNT(*) FROM pg_catalog.pg_stat_activity
			WHERE datname = $1 AND usename = $2 AND pid = $3`, fixture.database.DBName, fixture.applicationRole, prior.pid); err != nil {
			t.Fatalf("read pinned peer after refusal: %v", err)
		}
		if peerCount != 1 || prior.stopped() {
			t.Fatalf("pinned prior application peer PID %d after refusal = %d rows, prior stopped=%v; want the same live peer", prior.pid, peerCount, prior.stopped())
		}
		probe := prior.ping(t)
		if probe.pid != prior.pid || probe.value != "prior-backend-write" {
			t.Fatalf("same prior application connection probe = PID %d value %q, want PID %d and the prior write", probe.pid, probe.value, prior.pid)
		}
		prior.stop(t)
		fixture.restoreAdmission(t)
		assertPostgresRecoveryPassword(t, fixture, fixture.oldHash, "initial-password")

		t.Run("ordinary-database-owner-lacks-maintenance-proof", func(t *testing.T) {
			fixture := newPostgresRecoveryFixture(t, dsn)
			before, err := postgresRecoverySnapshot(context.Background(), fixture.target)
			if err != nil {
				t.Fatalf("snapshot before unprivileged preflight: %v", err)
			}
			targetPool, target, err := openPinnedRecoveryDatabase(fixture.database, fixture.ordinaryOwner, fixture.ordinaryOwnerPassword, fixture.database.DBName)
			if err != nil {
				t.Fatalf("open target as ordinary database owner: %v", err)
			}
			defer closePinnedRecoveryDatabase(targetPool, target)
			controlName := postgresRecoveryControlDatabase("", fixture.database.DBName)
			controlPool, control, err := openPinnedRecoveryDatabase(fixture.database, fixture.ordinaryOwner, fixture.ordinaryOwnerPassword, controlName)
			if err != nil {
				t.Fatalf("open control database as ordinary database owner: %v", err)
			}
			defer closePinnedRecoveryDatabase(controlPool, control)
			if err := setRecoverySessionTimeouts(context.Background(), target); err != nil {
				t.Fatalf("bound ordinary-owner target session: %v", err)
			}
			if err := setRecoverySessionTimeouts(context.Background(), control); err != nil {
				t.Fatalf("bound ordinary-owner control session: %v", err)
			}
			if _, err := preflightPostgresAuthRecovery(context.Background(), target, control, fixture.database, controlName, fixture.userID,
				auth.OfflineRecoveryFeatures{AuthValue: true}); err == nil {
				t.Fatal("ordinary database owner passed PostgreSQL maintenance preflight")
			}
			after, err := postgresRecoverySnapshot(context.Background(), fixture.target)
			if err != nil || after != before {
				t.Fatalf("ordinary-owner refusal changed database digest: before=%s after=%s err=%v", before, after, err)
			}
		})
	})

	t.Run("late-writer", func(t *testing.T) {
		fixture := newPostgresRecoveryFixture(t, dsn)
		fixture.closeAdmission(t)
		requireRecoveryGate(t, fixture)
		before, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil {
			t.Fatalf("snapshot before late-writer attempts: %v", err)
		}

		tx := beginRecoveryFenceTransaction(t, fixture)
		if err := lockPostgresRecoveryFence(context.Background(), tx, fixture.info); err != nil {
			_ = tx.Rollback()
			t.Fatalf("acquire exclusive recovery fence: %v", err)
		}
		for _, credentials := range []struct {
			name     string
			user     string
			password string
		}{
			{name: "application role", user: fixture.applicationRole, password: fixture.applicationPassword},
			{name: "privileged DBA role", user: fixture.maintenanceUser, password: fixture.maintenancePassword},
		} {
			lateWriter, lateErr := openRecoveryTargetPoolError(fixture.database, credentials.user, credentials.password)
			if lateErr == nil {
				_ = lateWriter.Close()
				t.Fatalf("late %s connection succeeded after DBA closed target admission", credentials.name)
			}
		}
		controlName := postgresRecoveryControlDatabase("", fixture.database.DBName)
		unrelatedPool, unrelatedConn, err := openPinnedRecoveryDatabase(fixture.database, fixture.maintenanceUser, fixture.maintenancePassword, controlName)
		if err != nil {
			t.Fatalf("unrelated control database stopped accepting connections: %v", err)
		}
		closePinnedRecoveryDatabase(unrelatedPool, unrelatedConn)

		if _, err := fixture.control.ExecContext(context.Background(), `SET lock_timeout = '150ms'`); err != nil {
			_ = tx.Rollback()
			t.Fatalf("set DBA reopen timeout: %v", err)
		}
		if _, err := fixture.control.ExecContext(context.Background(), `ALTER DATABASE `+fixture.database.DBName+` WITH ALLOW_CONNECTIONS TRUE`); err == nil {
			_ = tx.Rollback()
			t.Fatal("DBA reopen did not wait for the recovery catalog row lock")
		}
		if _, err := fixture.control.ExecContext(context.Background(), `SET lock_timeout = DEFAULT`); err != nil {
			_ = tx.Rollback()
			t.Fatalf("reset DBA lock timeout: %v", err)
		}

		if err := tx.Rollback(); err != nil {
			t.Fatalf("release late-writer exclusion transaction: %v", err)
		}
		after, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil || after != before {
			t.Fatalf("late-writer attempts changed database digest: before=%s after=%s err=%v", before, after, err)
		}
		requireRecoveryGate(t, fixture)
		fixture.restoreAdmission(t)
	})

	t.Run("startup-in-flight-object-lock-refuses-before-mutation", func(t *testing.T) {
		fixture := newPostgresRecoveryFixture(t, dsn)
		before, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil {
			t.Fatalf("snapshot before startup race: %v", err)
		}
		t.Log("preflight passed; opening a separate DBA control connection")
		controlName := postgresRecoveryControlDatabase("", fixture.database.DBName)
		controlPool, controlConn, err := openPinnedRecoveryDatabase(fixture.database, fixture.maintenanceUser, fixture.maintenancePassword, controlName)
		if err != nil {
			t.Fatalf("open separate DBA control connection: %v", err)
		}
		defer closePinnedRecoveryDatabase(controlPool, controlConn)
		if err := setRecoverySessionTimeouts(context.Background(), controlConn); err != nil {
			t.Fatalf("bound separate DBA control session: %v", err)
		}
		t.Log("control connection ready; acquiring role-settings barrier")
		if _, err := fixture.control.ExecContext(context.Background(), `BEGIN`); err != nil {
			t.Fatalf("begin startup barrier transaction: %v", err)
		}
		if _, err := fixture.control.ExecContext(context.Background(), `LOCK TABLE pg_catalog.pg_db_role_setting IN ACCESS EXCLUSIVE MODE`); err != nil {
			_, _ = fixture.control.ExecContext(context.Background(), `ROLLBACK`)
			t.Fatalf("hold startup role-setting barrier: %v", err)
		}
		defer func() { _, _ = fixture.control.ExecContext(context.Background(), `ROLLBACK`) }()
		t.Log("barrier held; starting a target connection")

		type connectResult struct {
			pool *sqlx.DB
			err  error
		}
		connected := make(chan connectResult, 1)
		go func() {
			pool, err := openRecoveryTargetPoolError(fixture.database, fixture.applicationRole, fixture.applicationPassword)
			connected <- connectResult{pool: pool, err: err}
		}()
		deadline := time.Now().Add(10 * time.Second)
		var startupPID int
		for time.Now().Before(deadline) {
			if err := fixture.control.GetContext(context.Background(), &startupPID, `SELECT pid FROM pg_catalog.pg_locks
				WHERE locktype = 'object' AND database = 0 AND classid = 'pg_catalog.pg_database'::regclass
				AND objid = $1::oid AND objsubid = 0 AND pid IS NOT NULL AND pid <> $2
				ORDER BY pid LIMIT 1`, fixture.info.DatabaseOID, fixture.info.BackendPID); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if startupPID == 0 {
			t.Fatal("target startup did not expose a database object lock while waiting for role settings")
		}
		t.Logf("target startup pid %d holds the database object lock", startupPID)
		var activityRows int
		if err := fixture.control.GetContext(context.Background(), &activityRows, `SELECT COUNT(*) FROM pg_catalog.pg_stat_activity
			WHERE datid = $1 AND pid = $2`, fixture.info.DatabaseOID, startupPID); err != nil {
			t.Fatalf("read in-flight startup activity: %v", err)
		}
		if activityRows != 0 {
			t.Fatalf("in-flight startup activity rows = %d, want no registered target activity yet", activityRows)
		}

		t.Log("startup is not yet in activity stats; asking the DBA test connection to close admission")
		if _, err := controlConn.ExecContext(context.Background(), `SET lock_timeout = '2s'`); err != nil {
			t.Fatalf("set startup race gate timeout: %v", err)
		}
		if _, err := controlConn.ExecContext(context.Background(), `ALTER DATABASE `+fixture.database.DBName+` WITH ALLOW_CONNECTIONS FALSE`); err != nil {
			t.Fatalf("DBA close target admission during startup: %v", err)
		}
		if _, err := controlConn.ExecContext(context.Background(), `SET lock_timeout = DEFAULT`); err != nil {
			t.Fatalf("reset startup race gate timeout: %v", err)
		}
		t.Log("gate closed; checking that the recovery fence detects the in-flight lock")
		if err := verifyPostgresRecoveryGate(context.Background(), fixture.target, fixture.control, fixture.info); err == nil || !strings.Contains(err.Error(), "startup remains in flight") {
			t.Fatalf("closed-gate proof during startup race = %v, want bounded startup-object-lock refusal", err)
		}
		after, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil || after != before {
			t.Fatalf("startup-in-flight refusal changed database digest: before=%s after=%s err=%v", before, after, err)
		}
		assertPostgresRecoveryPassword(t, fixture, fixture.oldHash, "initial-password")

		_, _ = fixture.control.ExecContext(context.Background(), `ROLLBACK`)
		var startupPool *sqlx.DB
		select {
		case result := <-connected:
			if result.err != nil {
				t.Fatalf("pre-admitted startup failed after the barrier released: %v", result.err)
			}
			startupPool = result.pool
		case <-time.After(10 * time.Second):
			t.Fatal("pre-admitted startup did not finish after releasing the barrier")
		}
		beforePeerRefusal, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil {
			t.Fatalf("snapshot before registered-startup refusal: %v", err)
		}
		tx := beginRecoveryFenceTransaction(t, fixture)
		if err := lockPostgresRecoveryFence(context.Background(), tx, fixture.info); err == nil || !strings.Contains(err.Error(), "active target connection") {
			_ = tx.Rollback()
			t.Fatalf("registered startup fence error = %v, want active peer refusal", err)
		}
		_ = tx.Rollback()
		afterPeerRefusal, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil || afterPeerRefusal != beforePeerRefusal {
			t.Fatalf("registered-startup refusal changed database digest: before=%s after=%s err=%v", beforePeerRefusal, afterPeerRefusal, err)
		}
		if err := startupPool.Close(); err != nil {
			t.Fatalf("close pre-admitted peer normally: %v", err)
		}
		if _, err := controlConn.ExecContext(context.Background(), `ALTER DATABASE `+fixture.database.DBName+` WITH ALLOW_CONNECTIONS TRUE`); err != nil {
			t.Fatalf("DBA restore target admission after startup race: %v", err)
		}
	})

	t.Run("interruption", func(t *testing.T) {
		fixture := newPostgresRecoveryFixtureWithCommitAckProxy(t, dsn)
		fixture.closeAdmission(t)
		requireRecoveryGate(t, fixture)
		before, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil {
			t.Fatalf("snapshot before interrupted recovery: %v", err)
		}
		tx := beginRecoveryFenceTransaction(t, fixture)
		if err := lockPostgresRecoveryFence(context.Background(), tx, fixture.info); err != nil {
			_ = tx.Rollback()
			t.Fatalf("acquire exclusive recovery fence: %v", err)
		}
		fixture.commitAckProxy.DropConnectionAfterUpdates(2)
		resetErr := auth.ResetLocalAccountCredentialInTransaction(context.Background(), tx, fixture.userID,
			fixture.newHash, "recovery-interrupted", auth.OfflineRecoveryFeatures{AuthValue: true})
		if resetErr == nil {
			t.Fatal("credential reset completed despite the injected client connection loss")
		}
		select {
		case <-fixture.commitAckProxy.connectionLost:
		case <-time.After(5 * time.Second):
			t.Fatalf("reset error %v arrived without the client connection-loss fault firing", resetErr)
		}
		requireDBAClosedGateWithoutTarget(t, fixture)
		// The DBA has already confirmed that the dropped socket removed the
		// server session while admission stayed closed. Release database/sql's
		// local transaction handle only after that proof; Rollback is not the
		// interruption stimulus and cannot reach the lost server connection.
		_ = tx.Rollback()
		startFreshProvenRecoveryWindow(t, fixture)
		after, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil || after != before {
			t.Fatalf("connection loss during reset changed database digest: before=%s after=%s err=%v", before, after, err)
		}
		assertPostgresRecoveryPassword(t, fixture, fixture.oldHash, "initial-password")
		proof := beginRecoveryFenceTransaction(t, fixture)
		if err := lockPostgresRecoveryFence(context.Background(), proof, fixture.info); err != nil {
			_ = proof.Rollback()
			t.Fatalf("reprove fresh recovery window after connection loss: %v", err)
		}
		var auditCount int
		if err := proof.GetContext(context.Background(), &auditCount,
			`SELECT COUNT(*) FROM auth_sso_audit_events WHERE operation_id = 'recovery-interrupted'`); err != nil || auditCount != 0 {
			t.Fatalf("connection-loss recovery audit count = %d err=%v, want zero", auditCount, err)
		}
		var proofHash string
		if err := proof.GetContext(context.Background(), &proofHash,
			`SELECT password_hash FROM auth_identities WHERE user_id = $1 AND provider = 'local'`, fixture.userID); err != nil || proofHash != fixture.oldHash {
			t.Fatalf("fresh-window password state = %q err=%v, want prior hash", proofHash, err)
		}
		if err := proof.Commit(); err != nil {
			t.Fatalf("commit read-only fresh-window proof: %v", err)
		}
		fixture.restoreAdmission(t)
		application, err := openRecoveryTargetPoolError(fixture.database, fixture.applicationRole, fixture.applicationPassword)
		if err != nil {
			t.Fatalf("ordinary application role could not reconnect after DBA restoration: %v", err)
		}
		var connected int
		if err := application.Get(&connected, `SELECT 1`); err != nil || connected != 1 {
			t.Fatalf("ordinary application role post-restoration probe = %d err=%v", connected, err)
		}
		_ = application.Close()
	})

	t.Run("exclusive-commit", func(t *testing.T) {
		priorBinary, priorSource := requirePinnedPriorBackendInputs(t)
		fixture := newPostgresRecoveryFixtureWithCommitAckProxy(t, dsn)
		before, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil {
			t.Fatalf("snapshot before exclusivity refusals: %v", err)
		}
		if err := verifyPostgresRecoveryGate(context.Background(), fixture.target, fixture.control, fixture.info); err == nil {
			t.Fatal("open PostgreSQL admission was accepted as an offline recovery fence")
		}
		wrongTarget := fixture.database
		wrongTarget.DBName += "_wrong"
		controlName := postgresRecoveryControlDatabase("", fixture.database.DBName)
		if _, err := preflightPostgresAuthRecovery(context.Background(), fixture.target, fixture.control, wrongTarget, controlName, fixture.userID,
			auth.OfflineRecoveryFeatures{AuthValue: true}); err == nil {
			t.Fatal("wrong PostgreSQL target name passed recovery preflight")
		}
		after, err := postgresRecoverySnapshot(context.Background(), fixture.target)
		if err != nil || after != before {
			t.Fatalf("open-gate or wrong-target refusal changed database digest: before=%s after=%s err=%v", before, after, err)
		}
		fixture.closeAdmission(t)
		requireRecoveryGate(t, fixture)

		tx := beginRecoveryFenceTransaction(t, fixture)
		if err := lockPostgresRecoveryFence(context.Background(), tx, fixture.info); err != nil {
			_ = tx.Rollback()
			t.Fatalf("acquire exclusive recovery fence: %v", err)
		}
		if err := auth.ResetLocalAccountCredentialInTransaction(context.Background(), tx, fixture.userID,
			fixture.newHash, "recovery-committed", auth.OfflineRecoveryFeatures{AuthValue: true}); err != nil {
			_ = tx.Rollback()
			t.Fatalf("stage eligible reset: %v", err)
		}
		fixture.commitAckProxy.DropNextCommitAcknowledgement()
		if err := tx.Commit(); err == nil {
			t.Fatal("commit acknowledgement was not lost after the durable commit")
		}
		requireDBAClosedGateWithoutTarget(t, fixture)
		// Resolve the unknown outcome only after the old connection is closed,
		// admission is restored and a fresh maintenance window is proven.
		startFreshProvenRecoveryWindow(t, fixture)
		proof := beginRecoveryFenceTransaction(t, fixture)
		if err := lockPostgresRecoveryFence(context.Background(), proof, fixture.info); err != nil {
			_ = proof.Rollback()
			t.Fatalf("lock fresh window while resolving operation ID: %v", err)
		}
		var auditCount int
		if err := proof.GetContext(context.Background(), &auditCount,
			`SELECT COUNT(*) FROM auth_sso_audit_events WHERE operation_id = 'recovery-committed' AND outcome = 'success'`); err != nil || auditCount != 1 {
			t.Fatalf("fresh-window recovery audit count = %d err=%v, want one committed event", auditCount, err)
		}
		var passwordHash string
		if err := proof.GetContext(context.Background(), &passwordHash,
			`SELECT password_hash FROM auth_identities WHERE user_id = $1 AND provider = 'local'`, fixture.userID); err != nil || passwordHash != fixture.newHash {
			t.Fatalf("fresh-window recovery password hash = %q err=%v, want committed replacement", passwordHash, err)
		}
		if err := auth.VerifyPassword("recovered-password", passwordHash); err != nil {
			t.Fatalf("fresh-window replacement credential did not verify: %v", err)
		}
		assertSelectedPostgresRecoveryCredentialsWith(t, proof, fixture)
		if err := proof.Commit(); err != nil {
			t.Fatalf("commit read-only fresh-window outcome proof: %v", err)
		}
		fixture.restoreAdmission(t)
		fresh := openRecoveryTargetPool(t, fixture.database, fixture.maintenanceUser, fixture.maintenancePassword)
		defer func() { _ = fresh.Close() }()
		var version string
		if err := fresh.Get(&version, `SELECT current_setting('server_version')`); err != nil || version == "" {
			t.Fatalf("open target after DBA restoration: version=%q err=%v", version, err)
		}
		application, err := openRecoveryTargetPoolError(fixture.database, fixture.applicationRole, fixture.applicationPassword)
		if err != nil {
			t.Fatalf("original unprivileged application role could not reconnect after DBA restoration: %v", err)
		}
		_ = application.Close()
		recoveredHome := filepath.Join(t.TempDir(), "recovered-home")
		prior := startPinnedPriorBackend(t, fixture, priorBinary, priorSource, recoveredHome)
		var postRecoveryWrite string
		if err := fixture.target.GetContext(context.Background(), &postRecoveryWrite,
			`SELECT value FROM recovery_writer_sentinel WHERE id = 1`); err != nil || postRecoveryWrite != "prior-backend-write" {
			t.Fatalf("pinned prior backend startup after DBA restoration write = %q err=%v", postRecoveryWrite, err)
		}
		prior.stop(t)
	})
}
