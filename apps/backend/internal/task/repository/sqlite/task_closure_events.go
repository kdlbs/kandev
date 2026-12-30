package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/db/dialect"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// Closure event kinds. A failed task stays open because it can be retried.
const (
	ClosureCompleted = "completed"
	ClosureCancelled = "cancelled"
	ClosureArchived  = "archived"
	ClosureReopened  = "reopened"
)

// trackTaskClosureTx reads the task's closed status before a mutation of
// tasks.state or tasks.archived_at. The returned function, called after the
// mutation in the same transaction, records a closure, a change of closure kind
// or a reopening when that status changed. Every such mutator must use it.
func (r *Repository) trackTaskClosureTx(
	ctx context.Context, tx stepTransitionTx, taskID string,
) (func() error, error) {
	before, err := r.readTaskClosureTx(ctx, tx, taskID)
	if err != nil {
		return nil, err
	}
	return func() error {
		after, err := r.readTaskClosureTx(ctx, tx, taskID)
		if err != nil {
			return err
		}
		var kind string
		switch {
		case before == after:
			return nil
		case after == "":
			kind = ClosureReopened
		default:
			kind = after
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(
			`INSERT INTO task_closure_events (task_id, kind, occurred_at) VALUES (?, ?, ?)`,
		), taskID, kind, r.nowUTC()); err != nil {
			return fmt.Errorf("record task closure: %w", err)
		}
		return nil
	}, nil
}

// readTaskClosureTx returns "" for an open or unknown task. It takes the task
// row lock on PostgreSQL so the before and after reads bracket the mutation.
func (r *Repository) readTaskClosureTx(ctx context.Context, tx stepTransitionTx, taskID string) (string, error) {
	query := `SELECT state, archived_at FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	var state sql.NullString
	var archivedAt sql.NullTime
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&state, &archivedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read task closed status: %w", err)
	}
	switch v1.TaskState(state.String) {
	case v1.TaskStateCompleted:
		return ClosureCompleted, nil
	case v1.TaskStateCancelled:
		return ClosureCancelled, nil
	}
	if archivedAt.Valid {
		return ClosureArchived, nil
	}
	return "", nil
}
