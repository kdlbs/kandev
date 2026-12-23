package sqlite

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryoperation"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// transferQuiescenceGuard selects the rows of one admission table that are
// live, pending, or of unknown outcome. Any such row can still use source
// repository authority, so it keeps the task in its workspace.
type transferQuiescenceGuard struct {
	relation transferRepositoryRelation
	live     string
	args     []interface{}
	reason   repoerrors.TaskTransferConflictReason
}

func newTransferQuiescenceGuard(
	table string, reach transferRepositoryReach, live string, args ...interface{},
) transferQuiescenceGuard {
	return transferQuiescenceGuard{
		relation: transferRepositoryRelation{table: table, reaches: []transferRepositoryReach{reach}},
		live:     live, args: args, reason: repoerrors.TaskTransferRepositoryRuntimeBusy,
	}
}

// transferQuiescenceGuards lists every persisted admission that precedes or
// outlives repository work. Queue tables belong to the message queue and can be
// absent from a database that never created one.
func transferQuiescenceGuards() []transferQuiescenceGuard {
	claims := newTransferQuiescenceGuard("task_environment_recovery_claims", transferReachEnvironment, `1 = 1`)
	claims.reason = repoerrors.TaskTransferCleanupActive
	return []transferQuiescenceGuard{
		claims,
		newTransferQuiescenceGuard(transferTableTaskSessions, transferReachTask, `state IN (?, ?, ?)`,
			models.TaskSessionStateCreated, models.TaskSessionStateStarting, models.TaskSessionStateRunning),
		// A failed row does not confirm that its runtime stopped.
		newTransferQuiescenceGuard("executors_running", transferReachSession, `COALESCE(status, '') NOT IN (?, ?)`,
			models.ExecutorRunningStatusStopped, models.ExecutorRunningStatusComplete),
		newTransferQuiescenceGuard(transferTableRecoveryOperations, transferReachEnvironment, `state = ?`,
			recoveryoperation.StateRunning),
		newTransferQuiescenceGuard("task_session_turns", transferReachTask, `completed_at IS NULL`),
		newTransferQuiescenceGuard("turn_change_sets", transferReachTask, `availability = 'pending'`),
		newTransferQuiescenceGuard("agent_delivery_submissions", transferReachSession, `state IN (?, ?, ?)`,
			models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted, models.DeliverySubmissionDispatching),
		newTransferQuiescenceGuard("session_recovery_blocks", transferReachSession, `state <> ?`, models.RecoveryBlockResolved),
		newTransferQuiescenceGuard("task_review_runs", transferReachTask, `status IN (?, ?)`,
			models.ReviewRunPending, models.ReviewRunRunning),
		newTransferQuiescenceGuard("task_session_background_runs", transferReachSession, `state NOT IN (?, ?, ?, ?)`,
			streams.RunStateCompleted, streams.RunStateFailed, streams.RunStateInterrupted, streams.RunStateEnded),
		newTransferQuiescenceGuard("queued_messages", transferReachSession, `1 = 1`),
		newTransferQuiescenceGuard("queue_dispatch_claims", transferReachSession, `1 = 1`),
		newTransferQuiescenceGuard("queue_send_now_claims", transferReachSession, `1 = 1`),
	}
}

func (r *Repository) presentTransferQuiescenceGuards(ctx context.Context) ([]transferQuiescenceGuard, error) {
	var present []transferQuiescenceGuard
	for _, guard := range transferQuiescenceGuards() {
		ok, err := r.relationHasColumns(ctx, guard.relation.table, string(guard.relation.reaches[0]))
		if err != nil {
			return nil, err
		}
		if ok {
			present = append(present, guard)
		}
	}
	return present, nil
}

// validateTransferRepositoryQuiescence reads the persisted admissions under the
// transfer reservation, which also excludes new ones until commit.
func (r *Repository) validateTransferRepositoryQuiescence(
	ctx context.Context, tx *sqlx.Tx, guards []transferQuiescenceGuard, scope *transferRepositoryScope,
) error {
	for _, guard := range guards {
		predicate, args, ok := transferReachPredicate(guard.relation, scope)
		if !ok {
			continue
		}
		var live bool
		query := `SELECT EXISTS (SELECT 1 FROM "` + guard.relation.table + `" WHERE ` + predicate + ` AND ` + guard.live + `)`
		if err := tx.GetContext(ctx, &live, r.db.Rebind(query), append(args, guard.args...)...); err != nil {
			return err
		}
		if live {
			return repositoryTransferConflict(guard.reason, "repository work is not settled in "+guard.relation.table)
		}
	}
	if err := r.validateTransferEnvironmentsSettled(ctx, tx, scope); err != nil {
		return err
	}
	return r.validateTransferDeferredLaunch(ctx, tx, scope.taskID)
}

func (r *Repository) validateTransferEnvironmentsSettled(ctx context.Context, tx *sqlx.Tx, scope *transferRepositoryScope) error {
	if len(scope.environmentIDs) == 0 {
		return nil
	}
	var preparing bool
	if err := tx.GetContext(ctx, &preparing, r.db.Rebind(`SELECT EXISTS (SELECT 1 FROM task_environments
		WHERE id IN (`+transferPlaceholders(len(scope.environmentIDs))+`) AND (status = ?
			OR COALESCE(materialization_session_id, '') <> '' OR worktree_preparation_root IS NOT NULL))`),
		append(stringArgs(scope.environmentIDs), models.TaskEnvironmentStatusCreating)...); err != nil {
		return err
	}
	if preparing {
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "task environment is being prepared")
	}
	return nil
}

func (r *Repository) validateTransferDeferredLaunch(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	var metadata string
	if err := tx.GetContext(ctx, &metadata, r.db.Rebind(
		`SELECT COALESCE(CAST(metadata AS TEXT), '') FROM tasks WHERE id = ?`), taskID); err != nil {
		return err
	}
	if strings.TrimSpace(metadata) == "" {
		return nil
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal([]byte(metadata), &decoded); err != nil {
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "task launch state is unreadable")
	}
	if raw, ok := decoded[models.MetaKeyDeferredLaunch]; ok && strings.TrimSpace(string(raw)) != jsonNull {
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "task launch is deferred")
	}
	return nil
}

// validateTransferEnvironmentRuntime refuses an environment that only its own
// executor can use. Waiting does not make it transferable.
func validateTransferEnvironmentRuntime(environments []models.TaskTransferRepositoryEnvironment) error {
	for _, environment := range environments {
		switch models.ExecutorType(environment.ExecutorType) {
		// The default host executor records no type.
		case "", models.ExecutorTypeLocal, models.ExecutorTypeLocalPC, models.ExecutorTypeWorktree:
		default:
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "task environment needs its source executor")
		}
		if environment.ContainerID != "" || environment.SandboxID != "" {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "task environment retains a source runtime")
		}
	}
	return nil
}

func validateTransferRepositoryStorage(verdict models.TaskTransferStorageVerdict) error {
	switch verdict {
	case models.TaskTransferStorageReusable:
		return nil
	case models.TaskTransferStorageUnsupported:
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "retained storage belongs to the source workspace")
	default:
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "retained storage is not proved")
	}
}
