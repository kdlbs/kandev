package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

const automaticPrimaryRecoveryActionPredicate = `(
	EXISTS (
		SELECT 1 FROM dynamic_route_states route
		WHERE route.session_id = ts.id
			AND route.logical_profile_id = ts.agent_profile_id
			AND route.route_generation > 0
			AND route.state = 'action_required'
	)
	OR (
		NOT EXISTS (
			SELECT 1 FROM dynamic_route_states route
			WHERE route.session_id = ts.id
				AND route.logical_profile_id = ts.agent_profile_id
				AND route.route_generation > 0
		)
		AND ts.route_state = 'action_required'
	)
	OR EXISTS (
		SELECT 1 FROM session_recovery_blocks blocked
		WHERE blocked.session_id = ts.id
			AND blocked.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)
			AND blocked.expected_generation = COALESCE((
				SELECT MAX(generation) FROM harness_session_generations current_generation
				WHERE current_generation.session_id = ts.id
					AND current_generation.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)
			), 0)
			AND blocked.state = '` + models.RecoveryBlockOpen + `'
	)
)`

func primarySessionNotPromoted(sessionID string, requireNonterminal bool) (bool, error) {
	if requireNonterminal {
		return false, nil
	}
	return false, fmt.Errorf("session not found: %s", sessionID)
}

func (r *Repository) lockNonterminalPrimarySession(ctx context.Context, tx *sqlx.Tx, sessionID string) (bool, error) {
	query := `SELECT id FROM task_sessions WHERE id = ? AND state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var lockedSessionID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), sessionID).Scan(&lockedSessionID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return true, err
}

// SetSessionPrimary marks a session as primary and clears the primary flag
// on every other session for the same task, atomically. Both writes go
// through a single transaction so a concurrent caller can't observe (or
// write) a half-applied state — e.g. two sessions racing on is_primary=1,
// or a reader seeing zero primary sessions mid-swap.
//
// On SQLite the writer pool is a single connection (see
// internal/db.NewSQLiteDB), so only one transaction can hold it at a time —
// the transaction alone fully serializes concurrent callers. On Postgres,
// separate connections could otherwise run two of these transactions truly
// concurrently, each seeing zero primary sessions and both promoting; to
// close that window we take an exclusive row lock on the owning task
// (`SELECT ... FOR UPDATE`) before touching its sessions, so a second
// concurrent promotion for the same task blocks until the first commits.
func (r *Repository) SetSessionPrimary(ctx context.Context, sessionID string) error {
	_, err := r.setSessionPrimary(ctx, sessionID, false, nil, nil)
	return err
}

// SetSessionPrimaryIfNonterminal marks a session primary only while it remains
// nonterminal. It is used by workflow profile switching so a completed agent
// cannot be promoted from a stale lookup and have its ACP conversation resumed.
func (r *Repository) SetSessionPrimaryIfNonterminal(ctx context.Context, sessionID string) (bool, error) {
	return r.setSessionPrimary(ctx, sessionID, true, nil, nil)
}

// SetSessionPrimaryIfAutomaticCandidate promotes a ranked candidate only when
// its task, lifecycle state, and recovery status still match the selection.
// Stop promotions require activeOnly and disallow recovery fallback; removal
// promotions allow nonterminal sessions and use recovery fallback as the last rank.
func (r *Repository) SetSessionPrimaryIfAutomaticCandidate(
	ctx context.Context, taskID, sessionID string,
	activeOnly, allowRecoveryFallback, awaitingRecoveryAction bool,
) (bool, error) {
	if !allowRecoveryFallback && awaitingRecoveryAction {
		return false, nil
	}
	return r.setSessionPrimary(ctx, sessionID, true, nil, &automaticPrimaryPromotionEligibility{
		taskID: taskID, activeOnly: activeOnly, allowRecoveryFallback: allowRecoveryFallback,
		awaitingRecoveryAction: awaitingRecoveryAction,
	})
}

// SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal promotes a route
// destination and commits its prepared route in the same database transaction.
// The operation and destination checks fence a delayed workflow entry from
// promoting or committing over a newer route.
func (r *Repository) SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal(
	ctx context.Context,
	sessionID string,
	route models.WorkflowSessionRoute,
) (bool, error) {
	return r.setSessionPrimary(ctx, sessionID, true, &route, nil)
}

// CommitWorkflowSessionRouteIfNonterminal binds route and its owner to the
// current step entry without changing the task's primary session.
func (r *Repository) CommitWorkflowSessionRouteIfNonterminal(
	ctx context.Context,
	sessionID string,
	route models.WorkflowSessionRoute,
) (bool, error) {
	return r.setSessionPrimary(ctx, sessionID, true, &route, &automaticPrimaryPromotionEligibility{keepPrimary: true})
}

func (r *Repository) PromoteNewerLiveSession(ctx context.Context, taskID, expectedPrimary, candidate string) (bool, error) {
	if expectedPrimary == "" {
		return false, nil
	}
	return r.setSessionPrimary(ctx, candidate, true, nil, &automaticPrimaryPromotionEligibility{
		taskID: taskID, expectedPrimary: expectedPrimary, activeOnly: true,
	})
}

type automaticPrimaryPromotionEligibility struct {
	// keepPrimary commits the route only; the other fields do not apply.
	keepPrimary            bool
	expectedPrimary        string
	taskID                 string
	activeOnly             bool
	allowRecoveryFallback  bool
	awaitingRecoveryAction bool
}

//nolint:cyclop // Primary promotion preserves one transaction boundary for both legacy and route-aware callers.
func (r *Repository) setSessionPrimary(
	ctx context.Context,
	sessionID string,
	requireNonterminal bool,
	route *models.WorkflowSessionRoute,
	automatic *automaticPrimaryPromotionEligibility,
) (bool, error) {
	now := time.Now().UTC()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.managedSessionDeletionBarrierTx(ctx, tx, sessionID); err != nil {
		return false, err
	}

	// First, get the task_id for this session. Do not lock the target row here:
	// every primary promotion must take the owning task lock first so concurrent
	// promotions keep one lock order.
	var taskID string
	query := `SELECT task_id FROM task_sessions WHERE id = ?`
	err = tx.QueryRowContext(ctx, r.db.Rebind(query), sessionID).Scan(&taskID)
	if err == sql.ErrNoRows {
		return primarySessionNotPromoted(sessionID, requireNonterminal)
	}
	if err != nil {
		return false, err
	}
	keepPrimary := automatic != nil && automatic.keepPrimary
	if keepPrimary {
		automatic = nil
	}
	if automatic != nil && taskID != automatic.taskID {
		return false, nil
	}

	if err := r.lockPrimaryTaskTx(ctx, tx, taskID); err != nil {
		return false, err
	}

	// Once the task lock is held, lock and validate the target row before
	// promoting it. This serializes the nonterminal check with a concurrent
	// state transition without reversing the task -> session lock order above.
	if requireNonterminal && automatic == nil {
		valid, err := r.lockNonterminalPrimarySession(ctx, tx, sessionID)
		if err != nil {
			return false, err
		}
		if !valid {
			return false, nil
		}
	}

	if route != nil {
		if err := r.commitWorkflowSessionRouteTx(ctx, tx, taskID, sessionID, route, now); err != nil {
			return false, err
		}
	}
	var promoted bool
	switch {
	case keepPrimary:
		promoted = true
	case automatic != nil:
		promoted, err = r.promoteAutomaticPrimaryCandidateTx(ctx, tx, taskID, sessionID, automatic, now)
	default:
		promoted, err = r.promotePrimaryCandidateTx(ctx, tx, taskID, sessionID, requireNonterminal, now)
	}
	if err != nil || !promoted {
		return promoted, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) lockPrimaryTaskTx(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	// SQLite serializes writers with its single-connection pool. Postgres needs
	// a task lock so concurrent promotions use the same transaction order.
	if !dialect.IsPostgres(r.db.DriverName()) {
		return nil
	}
	var lockedTaskID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT id FROM tasks WHERE id = ? FOR UPDATE`), taskID).Scan(&lockedTaskID)
	if err == sql.ErrNoRows {
		return nil
	}
	return err
}

func (r *Repository) promotePrimaryCandidateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID, sessionID string,
	requireNonterminal bool,
	now time.Time,
) (bool, error) {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET is_primary = 0, updated_at = ? WHERE task_id = ?
	`), now, taskID); err != nil {
		return false, err
	}
	query := `UPDATE task_sessions SET is_primary = 1, updated_at = ? WHERE id = ?`
	if requireNonterminal {
		query += ` AND state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')`
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), now, sessionID)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return primarySessionNotPromoted(sessionID, requireNonterminal)
	}
	return true, nil
}

func (r *Repository) promoteAutomaticPrimaryCandidateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID, sessionID string,
	eligibility *automaticPrimaryPromotionEligibility,
	now time.Time,
) (bool, error) {
	if eligibility.expectedPrimary != "" {
		ok, err := r.newerLiveSelectionCurrent(ctx, tx, taskID, eligibility.expectedPrimary, sessionID)
		if err != nil || !ok {
			return false, err
		}
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET is_primary = 0, updated_at = ? WHERE task_id = ?
	`), now, taskID); err != nil {
		return false, err
	}
	query := `UPDATE task_sessions AS ts SET is_primary = 1, updated_at = ? WHERE id = ? AND task_id = ?`
	args := []interface{}{now, sessionID, taskID}
	if eligibility.activeOnly {
		query += ` AND state IN ('STARTING', 'RUNNING', 'WAITING_FOR_INPUT')`
	} else {
		query += ` AND state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')`
	}
	if eligibility.allowRecoveryFallback && eligibility.awaitingRecoveryAction {
		query += ` AND ` + automaticPrimaryRecoveryActionPredicate
	} else {
		query += ` AND NOT ` + automaticPrimaryRecoveryActionPredicate
	}

	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}
