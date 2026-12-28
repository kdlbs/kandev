package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// sessionLaunchEnvironmentSchema stores one launch record per session: key
// names and salted digests of the user-manageable environment the session's
// latest successful launch received. It never stores values.
const sessionLaunchEnvironmentSchema = `
		CREATE TABLE IF NOT EXISTS task_session_launch_environments (
			session_id TEXT PRIMARY KEY,
			record TEXT NOT NULL,
			recorded_at TIMESTAMP NOT NULL,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
`

func (r *Repository) initSessionLaunchEnvironmentSchema() error {
	_, err := r.db.ExecContext(r.migrationContext(), sessionLaunchEnvironmentSchema)
	return err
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

// ClearTaskEnvironmentLaunchRecords deletes the launch records of every
// session bound to the environment. A completed reset that keeps the
// environment replaced what those sessions were launched with.
func (r *Repository) ClearTaskEnvironmentLaunchRecords(ctx context.Context, environmentID string) error {
	if _, err := r.db.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM task_session_launch_environments
		WHERE session_id IN (SELECT id FROM task_sessions WHERE task_environment_id = ?)
	`), environmentID); err != nil {
		return fmt.Errorf("clear task environment launch records: %w", err)
	}
	return nil
}
