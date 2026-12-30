package sqlite

import (
	"context"
	"fmt"
	"github.com/jmoiron/sqlx"
)

// ExecutorBindingGuard participates in the caller's transaction so a managed
// connection reference and its saved executor cannot diverge.
type ExecutorBindingGuard interface {
	BindExecutorIn(context.Context, *sqlx.Tx, string, string, map[string]string) error
}

// SetExecutorBindingGuard is configured before serving requests.
func (r *Repository) SetExecutorBindingGuard(guard ExecutorBindingGuard) {
	r.executorBindingGuard = guard
}

func (r *Repository) beginExecutorWrite(ctx context.Context, id, kind string, config map[string]string) (*sqlx.Tx, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if r.executorBindingGuard != nil {
		err = r.executorBindingGuard.BindExecutorIn(ctx, tx, id, kind, config)
	} else if config["ssh_connection_id"] != "" {
		err = fmt.Errorf("managed SSH connections unavailable")
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

type runtimeReferenceGuard interface {
	ReleaseRuntimeIn(context.Context, *sqlx.Tx, string) error
}

// releaseRuntimeReferenceIn releases the session's protected runtime reference.
// It accompanies deletion of the retained executors_running row in the same
// transaction; callers that delete only task/session rows use
// releaseRuntimeReferenceUnlessRunningIn instead.
func (r *Repository) releaseRuntimeReferenceIn(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	if guard, ok := r.executorBindingGuard.(runtimeReferenceGuard); ok {
		return guard.ReleaseRuntimeIn(ctx, tx, sessionID)
	}
	return nil
}

// releaseRuntimeReferenceUnlessRunningIn releases the session's protected
// runtime reference only while no retained executors_running row still owns it.
// Task/session row purge runs before the durable cleanup job stops a retained
// SSH runtime, so dropping the reference early makes the cleanup job's
// AdmitRuntime call fail with ssh_resource_changed. Row deletion releases the
// reference in the same transaction instead.
func (r *Repository) releaseRuntimeReferenceUnlessRunningIn(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	running, err := r.executorRunningRowExistsTx(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	if running {
		return nil
	}
	return r.releaseRuntimeReferenceIn(ctx, tx, sessionID)
}
