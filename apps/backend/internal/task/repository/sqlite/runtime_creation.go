package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/repositoryfence"
)

func (r *Repository) initRuntimeCreationSchema() error {
	_, err := r.db.Exec(`
	CREATE TABLE IF NOT EXISTS task_runtime_creations (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		changes_repositories INTEGER NOT NULL DEFAULT 0,
		expires_at BIGINT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_task_runtime_creations_task ON task_runtime_creations(task_id);`)
	return err
}

// runtimeCreationLifetime bounds how long the reservation of a stopped
// controller holds a task in place. A live holder renews its own. The launch
// timeout is configurable without an upper limit, so it is capped here.
func runtimeCreationLifetime() time.Duration {
	return 2 * min(constants.AgentLaunchTimeout, 24*time.Hour)
}

// AdmitRuntimeCreation reserves the creation of one runtime before it reads
// secrets or starts a process. It refuses a workspace that the task has left,
// and a workspace transfer waits for the returned release. The work must use
// the returned context, which ends with the release or when the reservation is
// lost.
func (r *Repository) AdmitRuntimeCreation(
	ctx context.Context, taskID, sessionID, expectedWorkspaceID string,
) (context.Context, func(context.Context) error, error) {
	return r.reserveTask(ctx, taskID, sessionID, 0, func(tx *sqlx.Tx, id string) error {
		return repositoryfence.EnsureExecutionTx(ctx, tx, taskID, sessionID, id, expectedWorkspaceID)
	})
}

// ReserveTaskPlacement holds a task in its workspace while work outside a
// runtime changes the task's repositories, such as attaching or checking out
// one. It refuses a task that has left the workspace. Unlike a runtime
// creation, it also holds a task that has no repository yet or any more.
func (r *Repository) ReserveTaskPlacement(
	ctx context.Context, taskID, expectedWorkspaceID string,
) (context.Context, func(context.Context) error, error) {
	return r.reserveTask(ctx, taskID, "", 1, func(tx *sqlx.Tx, _ string) error {
		return repositoryfence.EnsureWorkspaceTx(ctx, tx, taskID, expectedWorkspaceID)
	})
}

// ReserveTaskCreation holds a task from before its row exists until all of its
// repositories are stored.
func (r *Repository) ReserveTaskCreation(ctx context.Context, taskID string) (context.Context, func(context.Context) error, error) {
	return r.reserveTask(ctx, taskID, "", 1, func(*sqlx.Tx, string) error { return nil })
}

// validateRepositoryFreeTransfer refuses a task that lost its last repository
// after preflight or while work on its repositories still holds the task.
func (r *Repository) validateRepositoryFreeTransfer(ctx context.Context, tx *sqlx.Tx, command models.TaskTransferCommand) error {
	if command.RepositoryProof != nil {
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "repository inventory changed since preflight")
	}
	var reserved bool
	if err := tx.GetContext(ctx, &reserved, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM task_runtime_creations WHERE task_id = ? AND changes_repositories = 1 AND expires_at > ?)`),
		command.TaskID, time.Now().Unix()); err != nil {
		return err
	}
	if reserved {
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "repository work holds the task")
	}
	return nil
}

// reserveTask records whether the work changes the task's repositories. Such
// work holds a task without repositories too, a mere runtime does not.
func (r *Repository) reserveTask(
	ctx context.Context, taskID, sessionID string, changesRepositories int, admit func(tx *sqlx.Tx, id string) error,
) (context.Context, func(context.Context) error, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	id := uuid.NewString()
	if err := admit(tx, id); err != nil {
		return nil, nil, err
	}
	// Admission can wait for the task, so the lifetime starts after it.
	now := time.Now()
	expires := now.Add(runtimeCreationLifetime())
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM task_runtime_creations WHERE expires_at <= ?`), now.Unix()); err != nil {
		return nil, nil, fmt.Errorf("remove expired runtime creations: %w", err)
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO task_runtime_creations (id, task_id, session_id, changes_repositories, expires_at)
		VALUES (?, ?, ?, ?, ?)`), id, taskID, sessionID, changesRepositories, expires.Unix()); err != nil {
		return nil, nil, fmt.Errorf("reserve runtime creation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	held, cancel := context.WithCancelCause(ctx)
	stopRenewal := r.renewRuntimeCreation(context.WithoutCancel(ctx), id, runtimeCreationLifetime()/4, expires, func() {
		cancel(repoerrors.ErrTaskReservationLost)
	})
	return held, func(ctx context.Context) error {
		stopRenewal()
		cancel(context.Canceled)
		_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_runtime_creations WHERE id = ?`), id)
		return err
	}, nil
}

// renewRuntimeCreation keeps a reservation alive until the returned stop, so
// that preparation of any length stays reserved. It calls lost, and ends, when
// the reservation is gone or cannot be renewed one interval before it expires.
func (r *Repository) renewRuntimeCreation(
	ctx context.Context, id string, interval time.Duration, expires time.Time, lost func(),
) func() {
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
			}
			next := time.Now().Add(runtimeCreationLifetime())
			held, err := r.extendRuntimeCreation(ctx, id, interval, next)
			switch {
			case ctx.Err() != nil:
				return
			case err == nil && held:
				expires = next
			case err == nil || !time.Now().Add(interval).Before(expires):
				lost()
				return
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (r *Repository) extendRuntimeCreation(ctx context.Context, id string, timeout time.Duration, expires time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result, err := r.db.ExecContext(ctx, r.db.Rebind(
		`UPDATE task_runtime_creations SET expires_at = ? WHERE id = ? AND expires_at > ?`),
		expires.Unix(), id, time.Now().Unix())
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}
