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

// PutSessionLaunchEnvironment replaces the session's launch record.
func (r *Repository) PutSessionLaunchEnvironment(ctx context.Context, sessionID string, record []byte) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_session_launch_environments (session_id, record, recorded_at)
		VALUES (?, ?, ?)
		ON CONFLICT (session_id) DO UPDATE SET record = excluded.record, recorded_at = excluded.recorded_at`),
		sessionID, string(record), time.Now().UTC())
	if err != nil {
		return fmt.Errorf("store session launch environment: %w", err)
	}
	return nil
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

// DeleteTaskLaunchEnvironments removes the launch records of every session of
// a task, so no session reports changes against an environment that no longer
// exists.
func (r *Repository) DeleteTaskLaunchEnvironments(ctx context.Context, taskID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM task_session_launch_environments
		WHERE session_id IN (SELECT id FROM task_sessions WHERE task_id = ?)`), taskID)
	if err != nil {
		return fmt.Errorf("delete task launch environments: %w", err)
	}
	return nil
}
