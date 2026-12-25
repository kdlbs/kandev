package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/task/repositoryfence"
)

func (r *Repository) initRuntimeCreationSchema() error {
	_, err := r.db.Exec(`
	CREATE TABLE IF NOT EXISTS task_runtime_creations (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		expires_at BIGINT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_task_runtime_creations_task ON task_runtime_creations(task_id);`)
	return err
}

// AdmitRuntimeCreation reserves the creation of one runtime before it reads
// secrets or starts a process. It refuses a workspace that the task has left,
// and a workspace transfer waits for the returned release. The reservation of
// a controller that stopped before releasing expires; registration of the
// execution then still checks the workspace.
func (r *Repository) AdmitRuntimeCreation(
	ctx context.Context, taskID, sessionID, expectedWorkspaceID string,
) (func(context.Context) error, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	id, now := uuid.NewString(), time.Now()
	if err := repositoryfence.EnsureExecutionTx(ctx, tx, taskID, sessionID, id, expectedWorkspaceID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM task_runtime_creations WHERE expires_at <= ?`), now.Unix()); err != nil {
		return nil, fmt.Errorf("remove expired runtime creations: %w", err)
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO task_runtime_creations (id, task_id, session_id, expires_at)
		VALUES (?, ?, ?, ?)`), id, taskID, sessionID, now.Add(2*constants.AgentLaunchTimeout).Unix()); err != nil {
		return nil, fmt.Errorf("reserve runtime creation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_runtime_creations WHERE id = ?`), id)
		return err
	}, nil
}
