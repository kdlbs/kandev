package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
)

// dynamicRouteLegacyActiveBackfillColumn marks that
// backfillLegacyActiveDynamicRoutes has already run against this database.
// Its presence is the marker: a fresh install's dynamic_route_states DDL
// declares the column inline (see initDynamicRoutingSchema), so a new
// database never runs the backfill. On an existing database the column is
// absent until this migration adds it in the same transaction as the
// backfill, so a partial apply cannot leave the marker present without the
// backfill having actually run.
const dynamicRouteLegacyActiveBackfillColumn = "legacy_active_backfill_applied"

// dynamicRouteLegacyActiveBackfillMaxVersion is the first stable release that
// includes the active-route transition. Prerelease and unknown versions are
// intentionally rejected because their route lifecycle cannot be proven from
// the stored version alone.
const dynamicRouteLegacyActiveBackfillMaxVersion = "0.94.0"

// dynamicRouteLegacyActiveBackfillLockID serializes concurrent PostgreSQL
// initializers. All instances must derive the same bigint so a second boot
// waits for the first to finish the backfill instead of racing it.
const dynamicRouteLegacyActiveBackfillLockID int64 = 0x4B44_4452_4142 // "KDDRAB" marker

// backfillLegacyActiveDynamicRoutes is a one-time migration for databases
// created before the durable "active" route status existed. Before that
// status was introduced, a successfully-launched dynamic route was persisted
// "starting" and never transitioned further, so on a proven pre-active stable
// database every currently-IDLE Office dynamic session's route is durably
// "starting" only because the marking mechanism did not exist yet - not
// because anything is stuck. The startup orphan sweep
// (isOrphanableDynamicSessionState, internal/orchestrator) treats IDLE as
// orphanable, which is correct for a route that becomes stranded after an
// upgrade, so without this backfill it would also flip every one of these
// healthy legacy routes to action_required on the first restart after
// upgrading.
//
// The backfill runs once, gated on the marker column rather than on the
// "starting"/IDLE row shape itself, because that shape recurs legitimately:
// a route claimed after this migration has already run can also fail before
// reaching "active" and be left "starting" against an IDLE session, and that
// is exactly the orphan the startup sweep exists to catch. Re-running a
// value-based backfill on every boot would silently swallow it instead.
func (r *Repository) backfillLegacyActiveDynamicRoutes() error {
	ctx := r.migrationContext()
	exists, err := db.ColumnExistsContext(ctx, r.db, "dynamic_route_states", dynamicRouteLegacyActiveBackfillColumn)
	if err != nil {
		return fmt.Errorf("dynamic route legacy backfill: probe marker column: %w", err)
	}
	if exists {
		return nil
	}
	tx, err := r.db.BeginTxx(r.migrationContext(), nil)
	if err != nil {
		return fmt.Errorf("dynamic route legacy backfill: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := r.acquireDynamicRouteLegacyActiveBackfillLock(tx); err != nil {
		return err
	}

	// Re-probe inside the lock: a concurrent PostgreSQL initializer may have
	// already run and committed the backfill between the cheap probe above
	// and this transaction acquiring the advisory lock.
	exists, err = db.ColumnExistsContext(ctx, tx, "dynamic_route_states", dynamicRouteLegacyActiveBackfillColumn)
	if err != nil {
		return fmt.Errorf("dynamic route legacy backfill: re-probe marker column: %w", err)
	}
	if exists {
		return nil
	}
	eligible, err := legacyActiveBackfillVersionAllowed(ctx, tx)
	if err != nil {
		return fmt.Errorf("dynamic route legacy backfill: read stored version: %w", err)
	}

	if eligible {
		if _, err := tx.ExecContext(r.migrationContext(), `
			UPDATE dynamic_route_states
			SET state = 'active'
			WHERE state = 'starting'
				AND session_id IN (
					SELECT ts.id
					FROM task_sessions ts
					WHERE ts.id = dynamic_route_states.session_id
						AND ts.state = 'IDLE'
						AND ts.route_state = 'starting'
						AND ts.route_generation = dynamic_route_states.route_generation
				)
		`); err != nil {
			return fmt.Errorf("dynamic route legacy backfill: backfill dynamic_route_states: %w", err)
		}
		// Scoped to sessions whose dynamic_route_states row is now 'active' and
		// whose generation still matches. A session whose authoritative route row
		// or generation differs must keep its projection available for recovery.
		if _, err := tx.ExecContext(r.migrationContext(), `
			UPDATE task_sessions
			SET route_state = 'active'
			WHERE state = 'IDLE' AND route_state = 'starting'
				AND id IN (
					SELECT drs.session_id
					FROM dynamic_route_states drs
					WHERE drs.session_id = task_sessions.id
						AND drs.state = 'active'
						AND drs.route_generation = task_sessions.route_generation
				)
		`); err != nil {
			return fmt.Errorf("dynamic route legacy backfill: backfill task_sessions: %w", err)
		}
	}
	if _, err := tx.ExecContext(r.migrationContext(), `ALTER TABLE dynamic_route_states ADD COLUMN `+
		dynamicRouteLegacyActiveBackfillColumn+` INTEGER NOT NULL DEFAULT 1`); err != nil {
		return fmt.Errorf("dynamic route legacy backfill: add marker column: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("dynamic route legacy backfill: commit: %w", err)
	}
	return nil
}

func legacyActiveBackfillVersionAllowed(ctx context.Context, conn db.ContextSchemaQuerier) (bool, error) {
	exists, err := db.TableExistsContext(ctx, conn, "kandev_meta")
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	var storedVersion string
	err = conn.QueryRowContext(ctx, conn.Rebind(
		`SELECT value FROM kandev_meta WHERE key = 'kandev_version'`,
	)).Scan(&storedVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	storedVersion = strings.TrimSpace(storedVersion)
	if len(storedVersion) > 0 && (storedVersion[0] == 'v' || storedVersion[0] == 'V') {
		storedVersion = storedVersion[1:]
	}
	if strings.Count(strings.SplitN(storedVersion, "+", 2)[0], ".") != 2 {
		return false, nil
	}
	parsed, err := semver.NewVersion(storedVersion)
	if err != nil || parsed.Prerelease() != "" {
		return false, nil
	}
	maxVersion, err := semver.NewVersion(dynamicRouteLegacyActiveBackfillMaxVersion)
	if err != nil {
		return false, fmt.Errorf("parse migration version boundary: %w", err)
	}
	return parsed.LessThan(maxVersion), nil
}

// acquireDynamicRouteLegacyActiveBackfillLock serializes concurrent
// PostgreSQL initializers so the loser waits for the winner's backfill
// (including the marker ADD COLUMN) to commit instead of racing it. SQLite
// relies on the transaction becoming the writer lock.
func (r *Repository) acquireDynamicRouteLegacyActiveBackfillLock(tx *sqlx.Tx) error {
	if !dialect.IsPostgres(r.db.DriverName()) {
		return nil
	}
	if _, err := tx.ExecContext(r.migrationContext(), `SET LOCAL lock_timeout = '30s'`); err != nil {
		return fmt.Errorf("dynamic route legacy backfill: set lock timeout: %w", err)
	}
	if _, err := tx.ExecContext(r.migrationContext(), `SELECT pg_advisory_xact_lock($1)`, dynamicRouteLegacyActiveBackfillLockID); err != nil {
		return fmt.Errorf("dynamic route legacy backfill: acquire migration advisory lock: %w", err)
	}
	return nil
}
