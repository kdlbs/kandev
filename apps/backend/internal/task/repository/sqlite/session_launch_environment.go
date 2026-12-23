package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/db"
)

// sessionLaunchEnvironmentSchema stores one launch record per session: key
// names and salted digests of the user-manageable environment the session's
// latest successful launch received. It never stores values. kept_revision is
// the settings revision the user chose to keep old values for. The revision is
// keyed by the record's salt, so it matches only the record it was kept for and
// any record a warm resume carries forward with that salt.
const sessionLaunchEnvironmentSchema = `
		CREATE TABLE IF NOT EXISTS task_session_launch_environments (
			session_id TEXT PRIMARY KEY,
			record TEXT NOT NULL,
			recorded_at TIMESTAMP NOT NULL,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
`

func (r *Repository) initSessionLaunchEnvironmentSchema() error {
	if _, err := r.db.ExecContext(r.migrationContext(), sessionLaunchEnvironmentSchema); err != nil {
		return err
	}
	exists, err := db.ColumnExistsContext(r.migrationContext(), r.db, "task_session_launch_environments", "kept_revision")
	if err != nil {
		return fmt.Errorf("inspect session launch environment kept_revision: %w", err)
	}
	if exists {
		return nil
	}
	if err := r.migrate.Apply("task_session_launch_environments.kept_revision",
		`ALTER TABLE task_session_launch_environments ADD COLUMN kept_revision TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("add session launch environment kept_revision: %w", err)
	}
	return nil
}

// PutSessionLaunchEnvironment replaces the record only while executionID is
// still the session's persisted execution owner.
func (r *Repository) PutSessionLaunchEnvironment(ctx context.Context, sessionID, executionID string, record []byte) (bool, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_session_launch_environments (session_id, record, recorded_at)
		SELECT ?, ?, ?
		FROM executors_running
		WHERE session_id = ? AND agent_execution_id = ?
		ON CONFLICT (session_id) DO UPDATE SET record = excluded.record, recorded_at = excluded.recorded_at`),
		sessionID, string(record), time.Now().UTC(), sessionID, executionID)
	if err != nil {
		return false, fmt.Errorf("store session launch environment: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count stored session launch environment rows: %w", err)
	}
	return affected > 0, nil
}

// GetSessionLaunchEnvironment returns the session's launch record. ok is
// false when the session has none.
func (r *Repository) GetSessionLaunchEnvironment(ctx context.Context, sessionID string) (record []byte, ok bool, err error) {
	var value string
	err = r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT record FROM task_session_launch_environments WHERE session_id = ?`), sessionID).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read session launch environment: %w", err)
	}
	return []byte(value), true, nil
}

// SetSessionLaunchEnvironmentKept stores the settings revision whose old
// values the user chose to keep; an empty revision clears it. stored is false
// when the session has no launch record.
func (r *Repository) SetSessionLaunchEnvironmentKept(ctx context.Context, sessionID, revision string) (bool, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(
		`UPDATE task_session_launch_environments SET kept_revision = ? WHERE session_id = ?`), revision, sessionID)
	if err != nil {
		return false, fmt.Errorf("store session launch environment kept revision: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count session launch environment kept rows: %w", err)
	}
	return affected > 0, nil
}

// GetSessionLaunchEnvironmentKept returns the kept settings revision, or ""
// when the user has not kept old values for the current launch record.
func (r *Repository) GetSessionLaunchEnvironmentKept(ctx context.Context, sessionID string) (string, error) {
	var revision string
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT kept_revision FROM task_session_launch_environments WHERE session_id = ?`), sessionID).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read session launch environment kept revision: %w", err)
	}
	return revision, nil
}
