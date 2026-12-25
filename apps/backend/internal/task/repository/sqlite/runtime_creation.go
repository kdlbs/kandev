package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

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

// runtimeCreationLifetime bounds how long the reservation of a stopped
// controller holds a task in place. A live holder renews its own.
func runtimeCreationLifetime() time.Duration { return 2 * constants.AgentLaunchTimeout }

// AdmitRuntimeCreation reserves the creation of one runtime before it reads
// secrets or starts a process. It refuses a workspace that the task has left,
// and a workspace transfer waits for the returned release. The reservation of
// a controller that stopped before releasing expires; registration of the
// execution then still checks the workspace.
func (r *Repository) AdmitRuntimeCreation(
	ctx context.Context, taskID, sessionID, expectedWorkspaceID string,
) (func(context.Context) error, error) {
	return r.reserveTaskPlacement(ctx, taskID, sessionID, func(tx *sqlx.Tx, id string) error {
		return repositoryfence.EnsureExecutionTx(ctx, tx, taskID, sessionID, id, expectedWorkspaceID)
	})
}

// ReserveTaskPlacement holds a task in its workspace while work outside a
// runtime changes the task's repositories, such as attaching or checking out
// one. It refuses a task that has left the workspace.
func (r *Repository) ReserveTaskPlacement(
	ctx context.Context, taskID, expectedWorkspaceID string,
) (func(context.Context) error, error) {
	return r.reserveTaskPlacement(ctx, taskID, "", func(tx *sqlx.Tx, _ string) error {
		return repositoryfence.EnsureWorkspaceTx(ctx, tx, taskID, expectedWorkspaceID)
	})
}

func (r *Repository) reserveTaskPlacement(
	ctx context.Context, taskID, sessionID string, admit func(tx *sqlx.Tx, id string) error,
) (func(context.Context) error, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	id, now := uuid.NewString(), time.Now()
	if err := admit(tx, id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM task_runtime_creations WHERE expires_at <= ?`), now.Unix()); err != nil {
		return nil, fmt.Errorf("remove expired runtime creations: %w", err)
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO task_runtime_creations (id, task_id, session_id, expires_at)
		VALUES (?, ?, ?, ?)`), id, taskID, sessionID, now.Add(runtimeCreationLifetime()).Unix()); err != nil {
		return nil, fmt.Errorf("reserve runtime creation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	stopRenewal := r.renewRuntimeCreation(context.WithoutCancel(ctx), id, runtimeCreationLifetime()/4)
	return func(ctx context.Context) error {
		stopRenewal()
		_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_runtime_creations WHERE id = ?`), id)
		return err
	}, nil
}

// renewRuntimeCreation keeps a reservation alive until the returned stop, so
// that preparation of any length stays reserved. A failed renewal is retried on
// the next tick, well before the reservation expires.
func (r *Repository) renewRuntimeCreation(ctx context.Context, id string, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = r.db.ExecContext(ctx, r.db.Rebind(`UPDATE task_runtime_creations SET expires_at = ? WHERE id = ?`),
					time.Now().Add(runtimeCreationLifetime()).Unix(), id)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
