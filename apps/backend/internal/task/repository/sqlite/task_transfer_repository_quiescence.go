package sqlite

import (
	"context"
	"encoding/json"
	"strings"
	"time"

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
	automationCleanup := newTransferQuiescenceGuard("automation_task_cleanup_jobs", transferReachTask, `1 = 1`)
	automationCleanup.reason = repoerrors.TaskTransferCleanupActive
	guards := []transferQuiescenceGuard{
		claims, automationCleanup,
		newTransferQuiescenceGuard(transferTableTaskSessions, transferReachTask, `state IN (?, ?, ?)`,
			models.TaskSessionStateCreated, models.TaskSessionStateStarting, models.TaskSessionStateRunning),
		// A failed row does not confirm that its runtime stopped.
		newTransferQuiescenceGuard("executors_running", transferReachSession, `COALESCE(status, '') NOT IN (?, ?)`,
			models.ExecutorRunningStatusStopped, models.ExecutorRunningStatusComplete),
		newTransferQuiescenceGuard(transferTableRecoveryOperations, transferReachEnvironment, `state = ?`,
			recoveryoperation.StateRunning),
		newTransferQuiescenceGuard("task_runtime_creations", transferReachTask, `expires_at > ?`, time.Now().Unix()),
		newTransferQuiescenceGuard("task_session_turns", transferReachTask, `completed_at IS NULL`),
		newTransferQuiescenceGuard(transferTableTurnChangeSets, transferReachTask, `availability = 'pending'`),
		newTransferQuiescenceGuard("agent_delivery_submissions", transferReachSession, `state IN (?, ?, ?)`,
			models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted, models.DeliverySubmissionDispatching),
		newTransferQuiescenceGuard("session_recovery_blocks", transferReachSession, `state <> ?`, models.RecoveryBlockResolved),
		newTransferQuiescenceGuard("task_review_runs", transferReachTask, `status IN (?, ?)`,
			models.ReviewRunPending, models.ReviewRunRunning),
		newTransferQuiescenceGuard("task_session_background_runs", transferReachSession, `state NOT IN (?, ?, ?, ?)`,
			streams.RunStateCompleted, streams.RunStateFailed, streams.RunStateInterrupted, streams.RunStateEnded),
		// A workload can be observed without any run of its own.
		newTransferQuiescenceGuard("task_session_background_work", transferReachSession, `state NOT IN (?, ?, ?, ?)`,
			streams.RunStateCompleted, streams.RunStateFailed, streams.RunStateInterrupted, streams.RunStateEnded),
		newTransferQuiescenceGuard(transferTableTurnRepositoryChanges, transferReachChangeSet, transferUnfinishedTurnContent,
			models.TurnChangeAvailabilityReady, false, "", models.TurnChangeExportQueued,
			models.TurnChangeExportRunning, models.TurnChangeExportRetrying),
		// An expired wait still wakes its session once.
		newTransferQuiescenceGuard("workflow_waits", transferReachTask, `state NOT IN (?, ?, ?, ?)`,
			models.WorkflowWaitStateCancelled, models.WorkflowWaitStateSuperseded,
			models.WorkflowWaitStateDispatched, models.WorkflowWaitStateAbandoned),
		newTransferQuiescenceGuard("queued_messages", transferReachSession, `1 = 1`),
		newTransferQuiescenceGuard("queue_dispatch_claims", transferReachSession, `1 = 1`),
		newTransferQuiescenceGuard("queue_send_now_claims", transferReachSession, `1 = 1`),
	}
	// A watch deletes the tasks it created when their issue or change request
	// closes and when it is reset, whichever workspace they are in by then. An
	// automation does the same with the task it keeps for a pull request.
	for _, table := range []string{
		"github_issue_watch_tasks", "github_review_pr_tasks", "gitlab_issue_watch_tasks", "gitlab_review_mr_tasks",
		"jira_issue_watch_tasks", "linear_issue_watch_tasks", "sentry_issue_watch_tasks",
		"automation_pr_continuations",
	} {
		watched := newTransferQuiescenceGuard(table, transferReachTask, `1 = 1`)
		watched.reason = repoerrors.TaskTransferWorkspaceRelationUnmapped
		guards = append(guards, watched)
	}
	return guards
}

// transferUnfinishedTurnContent selects captured turns whose content is still
// being preserved or exported, and expired turns whose Git refs still have to be
// removed. All three read or change the recorded source Git directory.
const transferUnfinishedTurnContent = `(preservation_state = 'pending'
	OR (availability = ? AND content_complete = ? AND preservation_state = '' AND export_state IN (?, ?, ?, ?)
		AND EXISTS (SELECT 1 FROM turn_change_sets cs WHERE cs.id = change_set_id AND cs.availability = 'ready'))
	OR ((preservation_receipt <> '' OR (content_source = 'git_common' AND source_git_dir <> ''))
		AND EXISTS (SELECT 1 FROM turn_change_sets cs WHERE cs.id = change_set_id AND cs.availability = 'expired')))`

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
	if err := r.validateTransferUnknownDeliveries(ctx, tx, scope.sessionIDs); err != nil {
		return err
	}
	if err := r.validateTransferEnvironmentsSettled(ctx, tx, scope); err != nil {
		return err
	}
	if err := r.validateTransferDeferredLaunch(ctx, tx, scope.taskID); err != nil {
		return err
	}
	return r.validateTransferConversations(ctx, tx, scope.taskID)
}

// validateTransferConversations refuses a waiting conversation that could only
// start again from nothing: a move promises to continue the same one. An
// ordinary resume needs the token its last execution recorded.
func (r *Repository) validateTransferConversations(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	var rows []struct {
		AgentProfileID     string `db:"agent_profile_id"`
		ExecutionProfileID string `db:"execution_profile_id"`
		RunningProfileID   string `db:"running_profile_id"`
		ResumeToken        string `db:"resume_token"`
	}
	if err := tx.SelectContext(ctx, &rows, r.db.Rebind(`
		SELECT COALESCE(s.agent_profile_id, '') AS agent_profile_id, s.execution_profile_id,
			COALESCE(er.execution_profile_id, '') AS running_profile_id, COALESCE(er.resume_token, '') AS resume_token
		FROM task_sessions s LEFT JOIN executors_running er ON er.session_id = s.id
		WHERE s.task_id = ? AND s.state IN (?, ?)
			AND EXISTS (SELECT 1 FROM task_session_turns turn_row WHERE turn_row.task_session_id = s.id)`),
		taskID, models.TaskSessionStateWaitingForInput, models.TaskSessionStateIdle); err != nil {
		return err
	}
	for _, row := range rows {
		session := &models.TaskSession{AgentProfileID: row.AgentProfileID, ExecutionProfileID: row.ExecutionProfileID}
		running := &models.ExecutorRunning{ExecutionProfileID: row.RunningProfileID, ResumeToken: row.ResumeToken}
		if running.ResumeTokenFor(session.EffectiveExecutionProfileID()) == "" {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "stopped conversation cannot be resumed")
		}
	}
	return nil
}

// validateTransferUnknownDeliveries refuses a prompt whose outcome was never
// established, unless a later settled prompt and an explicit resume decision
// already made it history.
func (r *Repository) validateTransferUnknownDeliveries(ctx context.Context, tx *sqlx.Tx, sessionIDs []string) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	var rows []struct {
		settledHistoricalSubmissionRow
		SessionID     string `db:"session_id"`
		IncarnationID string `db:"incarnation_id"`
	}
	if err := tx.SelectContext(ctx, &rows, r.db.Rebind(`SELECT id, session_id, incarnation_id, harness_generation, state, created_at
		FROM agent_delivery_submissions WHERE session_id IN (`+transferPlaceholders(len(sessionIDs))+`) AND state = ?`),
		append(stringArgs(sessionIDs), models.DeliverySubmissionInterruptedUnknown)...); err != nil {
		return err
	}
	bySession := map[string][]*models.AgentDeliverySubmission{}
	for _, row := range rows {
		bySession[row.SessionID] = append(bySession[row.SessionID], &models.AgentDeliverySubmission{
			ID: row.ID, SessionID: row.SessionID, IncarnationID: row.IncarnationID,
			HarnessGeneration: row.HarnessGeneration, State: row.State, CreatedAt: row.CreatedAt,
		})
	}
	for sessionID, unknown := range bySession {
		unresolved, err := r.filterResolvedHistoricalSubmissionsTx(ctx, tx, sessionID, unknown, false)
		if err != nil {
			return err
		}
		if len(unresolved) > 0 {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "prompt outcome is unknown")
		}
	}
	return nil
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

// validateTransferDeferredLaunch refuses a task that is still owed a start: by
// the session ceiling, or by its creation. A session spends the latter even when
// nothing cleared its marker.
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
	var created map[string]interface{}
	if err := json.Unmarshal([]byte(metadata), &created); err != nil {
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "task launch state is unreadable")
	}
	if !models.HasAutoStartOnCreateIntent(created) && !models.HasAutoStartOnCreateInFlight(created) {
		return nil
	}
	var started bool
	if err := tx.GetContext(ctx, &started, r.db.Rebind(`SELECT EXISTS (SELECT 1 FROM task_sessions WHERE task_id = ?)`), taskID); err != nil {
		return err
	}
	if !started {
		return repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "the created task has not started yet")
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
