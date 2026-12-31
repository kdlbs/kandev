package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const taskTransferOperationIndex = "idx_task_transfer_operations_idempotency"

const sqliteTaskTransferOperationViolation = "UNIQUE constraint failed: task_transfer_operations.source_workspace_id, task_transfer_operations.idempotency_key"
const postgresForUpdateClause = " FOR UPDATE"

type persistedTaskTransfer struct {
	RequestDigest  string `db:"request_digest"`
	ReceiptJSON    string `db:"receipt_json"`
	ActorKind      string `db:"actor_kind"`
	ActorID        string `db:"actor_id"`
	ActorSessionID string `db:"actor_session_id"`
}

type transferTaskPlacement struct {
	WorkspaceID  string    `db:"workspace_id"`
	WorkflowID   string    `db:"workflow_id"`
	StepID       string    `db:"workflow_step_id"`
	State        string    `db:"state"`
	QueuedStepID string    `db:"queued_for_step_id"`
	ProjectID    string    `db:"project_id"`
	WIPAdmitted  int       `db:"wip_admitted"`
	UpdatedAt    time.Time `db:"updated_at"`
}

type transferRelationInventory struct {
	labels, groups, pendingMoves, participants, decisions, treeHolds, agentProfiles, automationCleanupJobs bool
	repositories                                                                                           transferRepositoryCatalog
}

type transferStepSemantics struct {
	Prompt                      string `db:"prompt"`
	WorkflowPrompt              string `db:"workflow_prompt"`
	Events                      string `db:"events"`
	EffectiveAgentProfileID     string `db:"effective_agent_profile_id"`
	StageType                   string `db:"stage_type"`
	PullFromName                string `db:"pull_from_name"`
	AllowManualMove             int    `db:"allow_manual_move"`
	IsStartStep                 int    `db:"is_start_step"`
	AutoArchiveAfterHours       int    `db:"auto_archive_after_hours"`
	AutoAdvanceRequiresSignal   int    `db:"auto_advance_requires_signal"`
	CancelTriggersTurnComplete  int    `db:"cancel_triggers_turn_complete"`
	WIPLimit                    int    `db:"wip_limit"`
	ProfileSessionStartPolicy   string `db:"profile_session_start_policy"`
	ProfileSessionEndPolicy     string `db:"profile_session_end_policy"`
	DisableUnclassifiedFallback int    `db:"disable_unclassified_fallback"`
	CompleteTaskOnEnter         int    `db:"complete_task_on_enter"`
	CompletionConditions        string `db:"completion_conditions"`
	SessionTarget               string `db:"session_target"`
}

type transferStepParticipantSemantics struct {
	Role             string `db:"role"`
	AgentProfileID   string `db:"agent_profile_id"`
	DecisionRequired int    `db:"decision_required"`
	Position         int    `db:"position"`
	Provenance       string `db:"provenance"`
}

// TransferTask atomically rebinds one exact task placement while preserving
// every task-keyed durable/runtime association.
func (r *Repository) TransferTask(
	ctx context.Context,
	command models.TaskTransferCommand,
) (*models.TaskTransferReceipt, error) {
	command.DestinationStepName = strings.TrimSpace(command.DestinationStepName)
	if err := validateTaskTransferCommand(command); err != nil {
		return nil, errors.Join(err, r.RecordTaskTransferAttempt(ctx, command, models.TaskTransferAuditConflict))
	}
	requestDigest, err := taskTransferRequestDigest(command)
	if err != nil {
		return nil, errors.Join(err, r.RecordTaskTransferAttempt(ctx, command, models.TaskTransferAuditFailed))
	}
	if command.DurableRejection {
		return r.transferTaskWithDurableRejection(ctx, command, requestDigest)
	}
	if receipt, found, replayErr := r.replayTaskTransferCommitted(ctx, command, requestDigest); replayErr != nil {
		return nil, errors.Join(replayErr, r.RecordTaskTransferAttempt(ctx, command, taskTransferResultForError(command, replayErr)))
	} else if found {
		return receipt, nil
	}
	projections, counts, inventory, err := r.inspectTaskTransferRelations(ctx)
	if err != nil {
		return nil, errors.Join(err, r.RecordTaskTransferAttempt(ctx, command, models.TaskTransferAuditFailed))
	}

	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, errors.Join(err, r.RecordTaskTransferAttempt(ctx, command, models.TaskTransferAuditFailed))
	}
	defer func() { _ = tx.Rollback() }()
	workspaces := []string{command.ExpectedSourceWorkspaceID, command.DestinationWorkspaceID}
	sort.Strings(workspaces)
	for i, workspaceID := range workspaces {
		if i > 0 && workspaceID == workspaces[i-1] {
			continue
		}
		if err := lockAgentSubscriptionAdmission(ctx, tx, r.db, workspaceID); err != nil {
			_ = tx.Rollback()
			return r.handleTaskTransferApplyError(ctx, command, requestDigest, err)
		}
	}
	if err := r.lockTaskTransferWorkspaces(ctx, tx, command); err != nil {
		_ = tx.Rollback()
		return r.handleTaskTransferApplyError(ctx, command, requestDigest, err)
	}
	if err := r.lockTaskTransferRelations(ctx, tx, projections, counts, inventory, command.RepositoryProof != nil); err != nil {
		_ = tx.Rollback()
		return r.handleTaskTransferApplyError(ctx, command, requestDigest, err)
	}
	receipt, err := r.applyTaskTransfer(ctx, tx, command, requestDigest, projections, counts, inventory)
	if err != nil {
		_ = tx.Rollback()
		return r.handleTaskTransferApplyError(ctx, command, requestDigest, err)
	}
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		return nil, errors.Join(err, r.RecordTaskTransferAttempt(ctx, command, models.TaskTransferAuditFailed))
	}
	return receipt, nil
}

func (r *Repository) handleTaskTransferApplyError(
	ctx context.Context,
	command models.TaskTransferCommand,
	requestDigest string,
	applyErr error,
) (*models.TaskTransferReceipt, error) {
	if errors.Is(applyErr, repoerrors.ErrTaskTransferConflict) || isTaskTransferOperationViolation(applyErr) {
		replay, found, replayErr := r.replayTaskTransferCommitted(ctx, command, requestDigest)
		switch {
		case replayErr != nil:
			return nil, errors.Join(replayErr, r.RecordTaskTransferAttempt(ctx, command, models.TaskTransferAuditConflict))
		case found:
			return replay, nil
		case isTaskTransferOperationViolation(applyErr):
			applyErr = repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferIdempotencyConflict, "idempotency key request differs")
		}
	}
	result := models.TaskTransferAuditFailed
	if errors.Is(applyErr, repoerrors.ErrTaskTransferConflict) {
		result = models.TaskTransferAuditConflict
	}
	return nil, errors.Join(applyErr, r.RecordTaskTransferAttempt(ctx, command, result))
}

func isTaskTransferOperationViolation(err error) bool {
	if err == nil {
		return false
	}
	if strings.Contains(err.Error(), sqliteTaskTransferOperationViolation) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == taskTransferOperationIndex
}

// taskTransferResultForError audits a failed attempt. A durable Web attempt that
// ends here never settles a domain guard, so it stays a retryable conflict.
func taskTransferResultForError(command models.TaskTransferCommand, err error) string {
	if command.DurableRejection || errors.Is(err, repoerrors.ErrTaskTransferConflict) {
		return models.TaskTransferAuditConflict
	}
	return models.TaskTransferAuditFailed
}

func validateTaskTransferCommand(command models.TaskTransferCommand) error {
	if taskTransferCommandMissingPredicate(command) {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferUnsupported, "required transfer predicate is missing")
	}
	if taskTransferCommandUnsupported(command) {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferUnsupported, "unsupported transfer request")
	}
	if command.Actor.Kind != models.TaskTransferActorHuman && command.Actor.Kind != models.TaskTransferActorCoordinator {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferUnsupported, "actor is not attested")
	}
	if command.Actor.Kind == models.TaskTransferActorCoordinator && command.Actor.CallerTaskID == "" {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferUnsupported, "coordinator caller task is missing")
	}
	return nil
}

func taskTransferCommandMissingPredicate(command models.TaskTransferCommand) bool {
	return command.TaskID == "" || command.ExpectedSourceWorkspaceID == "" ||
		command.ExpectedSourceWorkflowID == "" || command.ExpectedSourceStepID == "" ||
		command.ExpectedTaskUpdatedAt.IsZero() || command.DestinationWorkspaceID == "" ||
		command.DestinationWorkflowID == "" || command.IdempotencyKey == ""
}

func taskTransferCommandUnsupported(command models.TaskTransferCommand) bool {
	return command.ExpectedSourceWorkspaceID == command.DestinationWorkspaceID ||
		(command.DestinationStepID == "" && command.DestinationStepName == "") ||
		command.PreservationPolicy != models.TaskTransferPreservationPolicyV1 || !command.OwnerPredicateSet
}

func taskTransferRequestDigest(command models.TaskTransferCommand) (string, error) {
	command.Actor = models.TaskTransferActor{}
	command.AuthorizedOwnerID = ""
	command.OwnerPredicateSet = false
	command.DestinationStepName = strings.TrimSpace(command.DestinationStepName)
	encoded, err := json.Marshal(command)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

// ResolveTaskTransferReplayActor returns the actor bound to an exact committed
// request. It never authorizes a new transfer.
func (r *Repository) ResolveTaskTransferReplayActor(
	ctx context.Context,
	command models.TaskTransferCommand,
) (models.TaskTransferActor, bool, error) {
	digest, err := taskTransferRequestDigest(command)
	if err != nil {
		return models.TaskTransferActor{}, false, err
	}
	var persisted persistedTaskTransfer
	err = r.ro.GetContext(ctx, &persisted, r.ro.Rebind(`
		SELECT request_digest, receipt_json, actor_kind, actor_id, actor_session_id
		FROM task_transfer_operations WHERE source_workspace_id = ? AND idempotency_key = ?`),
		command.ExpectedSourceWorkspaceID, command.IdempotencyKey)
	if errors.Is(err, sql.ErrNoRows) {
		return models.TaskTransferActor{}, false, nil
	}
	if err != nil {
		return models.TaskTransferActor{}, false, err
	}
	if persisted.RequestDigest != digest {
		return models.TaskTransferActor{}, false, repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferIdempotencyConflict, "")
	}
	return models.TaskTransferActor{
		Kind: models.TaskTransferActorKind(persisted.ActorKind), ID: persisted.ActorID,
		SessionID: persisted.ActorSessionID,
	}, true, nil
}

// ReplayTaskTransfer returns a committed receipt without consulting mutable
// task, workflow, or lane state. The persisted actor binding remains required.
func (r *Repository) ReplayTaskTransfer(
	ctx context.Context,
	command models.TaskTransferCommand,
) (*models.TaskTransferReceipt, bool, error) {
	digest, err := taskTransferRequestDigest(command)
	if err != nil {
		return nil, false, err
	}
	receipt, found, err := r.replayTaskTransferCommitted(ctx, command, digest)
	if err == nil {
		return receipt, found, nil
	}
	return nil, found, errors.Join(err, r.RecordTaskTransferAttempt(ctx, command, taskTransferResultForError(command, err)))
}

// LookupTaskTransferReceipt returns an exact committed receipt without writing
// transfer audit rows or consulting mutable placement and workflow state.
func (r *Repository) LookupTaskTransferReceipt(
	ctx context.Context,
	command models.TaskTransferCommand,
) (*models.TaskTransferReceipt, bool, error) {
	command.DestinationStepName = strings.TrimSpace(command.DestinationStepName)
	digest, err := taskTransferRequestDigest(command)
	if err != nil {
		return nil, false, err
	}
	var persisted persistedTaskTransfer
	err = r.ro.GetContext(ctx, &persisted, r.ro.Rebind(`
		SELECT request_digest, receipt_json, actor_kind, actor_id, actor_session_id
		FROM task_transfer_operations WHERE source_workspace_id = ? AND idempotency_key = ?`),
		command.ExpectedSourceWorkspaceID, command.IdempotencyKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if persisted.RequestDigest != digest || persisted.ActorKind != string(command.Actor.Kind) ||
		persisted.ActorID != command.Actor.ID || persisted.ActorSessionID != command.Actor.SessionID {
		return nil, true, repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferIdempotencyConflict, "")
	}
	var receipt models.TaskTransferReceipt
	if err := json.Unmarshal([]byte(persisted.ReceiptJSON), &receipt); err != nil {
		return nil, true, fmt.Errorf("decode task transfer receipt: %w", err)
	}
	receipt.IdempotentReplay = true
	return &receipt, true, nil
}

func (r *Repository) replayTaskTransfer(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
	requestDigest string,
) (*models.TaskTransferReceipt, bool, error) {
	var persisted persistedTaskTransfer
	err := tx.GetContext(ctx, &persisted, r.db.Rebind(`
		SELECT request_digest, receipt_json, actor_kind, actor_id, actor_session_id FROM task_transfer_operations
		WHERE source_workspace_id = ? AND idempotency_key = ?`),
		command.ExpectedSourceWorkspaceID, command.IdempotencyKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if persisted.RequestDigest != requestDigest {
		return nil, true, repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferIdempotencyConflict, "idempotency key request differs")
	}
	if persisted.ActorKind != string(command.Actor.Kind) || persisted.ActorID != command.Actor.ID ||
		persisted.ActorSessionID != command.Actor.SessionID {
		return nil, true, repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferIdempotencyConflict, "idempotency actor differs")
	}
	var receipt models.TaskTransferReceipt
	if err := json.Unmarshal([]byte(persisted.ReceiptJSON), &receipt); err != nil {
		return nil, true, fmt.Errorf("decode task transfer receipt: %w", err)
	}
	receipt.IdempotentReplay = true
	return &receipt, true, nil
}

func (r *Repository) replayTaskTransferCommitted(
	ctx context.Context,
	command models.TaskTransferCommand,
	requestDigest string,
) (*models.TaskTransferReceipt, bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	receipt, found, err := r.replayTaskTransfer(ctx, tx, command, requestDigest)
	if err != nil || !found {
		return nil, found, err
	}
	if err := r.insertTaskTransferAudit(ctx, tx, command, receipt, "idempotent_replay"); err != nil {
		return nil, true, err
	}
	if err := tx.Commit(); err != nil {
		return nil, true, err
	}
	return receipt, true, nil
}

func (r *Repository) applyTaskTransfer(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
	requestDigest string,
	projections []transferWorkspaceProjection,
	countTables []transferWorkspaceProjection,
	inventory transferRelationInventory,
) (*models.TaskTransferReceipt, error) {
	placement, err := r.lockAndValidateTaskTransferSource(ctx, tx, command, countTables)
	if err != nil {
		return nil, err
	}
	destinationStepID, destinationStepName, err := r.resolveTransferDestination(ctx, tx, command)
	if err != nil {
		return nil, err
	}
	agentProfileMappings, err := r.resolveTransferAgentProfileMappings(ctx, tx, command, inventory)
	if err != nil {
		return nil, err
	}
	if err := r.validateTransferInvariants(ctx, tx, placement, command.TaskID, command.ExpectedSourceStepID,
		destinationStepID, command.DestinationWorkspaceID, command.DestinationWorkflowID,
		command.AuthorizedOwnerID, inventory); err != nil {
		return nil, err
	}
	queuedStepID, pendingStepIDs, err := r.resolveTransferPendingState(ctx, tx, command, placement, inventory)
	if err != nil {
		return nil, err
	}
	repositoryRemap, err := r.prepareTransferRepositoryRemap(ctx, tx, command, inventory.repositories)
	if err != nil {
		return nil, err
	}
	sessions, err := r.taskTransferSessions(ctx, tx, command.TaskID)
	if err != nil {
		return nil, err
	}
	_, beforeDigest, err := r.taskTransferPreservation(ctx, tx, command.TaskID, sessions, countTables)
	if err != nil {
		return nil, err
	}
	transferredAt := r.nowUTC()
	taskGeneration := transferredAt
	if placement.State == string(v1.TaskStateCompleted) {
		taskGeneration = placement.UpdatedAt
	}
	agentSubscriptions, err := endTaskAgentSubscriptionsForTransfer(
		ctx, tx, r.db, command.TaskID, transferredAt,
	)
	if err != nil {
		return nil, err
	}
	transitionID, err := r.updateTaskTransferPlacement(ctx, tx, command, destinationStepID, queuedStepID,
		pendingStepIDs, agentProfileMappings, taskGeneration, projections, inventory)
	if err == nil {
		err = r.applyTransferRepositoryRemap(ctx, tx, command, inventory.repositories, repositoryRemap)
	}
	if err != nil {
		return nil, err
	}
	if err := r.remapTransferInitialStep(ctx, tx, command, destinationStepID); err != nil {
		return nil, err
	}
	afterSessions, err := r.taskTransferSessions(ctx, tx, command.TaskID)
	if err != nil {
		return nil, err
	}
	afterCounts, afterDigest, err := r.taskTransferPreservation(ctx, tx, command.TaskID, afterSessions, countTables)
	if err != nil {
		return nil, err
	}
	if beforeDigest != afterDigest {
		return nil, repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferUnsupported, "preservation census changed")
	}
	var transitionCount int
	if err := tx.GetContext(ctx, &transitionCount,
		r.db.Rebind(`SELECT COUNT(*) FROM task_step_transitions WHERE task_id = ?`), command.TaskID); err != nil {
		return nil, err
	}
	afterCounts["task_step_transitions"] = transitionCount

	receipt := &models.TaskTransferReceipt{
		OperationID: uuid.NewString(), TaskID: command.TaskID,
		SourceWorkspaceID: command.ExpectedSourceWorkspaceID, SourceWorkflowID: command.ExpectedSourceWorkflowID,
		SourceStepID: command.ExpectedSourceStepID, DestinationWorkspaceID: command.DestinationWorkspaceID,
		DestinationWorkflowID: command.DestinationWorkflowID, DestinationStepID: destinationStepID,
		DestinationStepName: destinationStepName, TaskGeneration: taskGeneration, StepTransitionID: transitionID,
		Sessions: afterSessions, AgentSubscriptions: agentSubscriptions,
		PreservationCounts: afterCounts, PreservationDigest: afterDigest, IdempotencyKey: command.IdempotencyKey,
		PreservationPolicy: command.PreservationPolicy, TransferredAt: transferredAt,
	}
	if err := r.persistTaskTransfer(ctx, tx, command, requestDigest, receipt); err != nil {
		return nil, err
	}
	return receipt, nil
}

func (r *Repository) lockAndValidateTaskTransferSource(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
	countTables []transferWorkspaceProjection,
) (*transferTaskPlacement, error) {
	placement, err := r.lockTransferTask(ctx, tx, command.TaskID)
	if err != nil || !taskTransferSourceMatches(placement, command) {
		return nil, taskTransferConflict(err, repoerrors.TaskTransferSourceChanged, "source predicate changed")
	}
	if err := r.validateTransferCoordinatorActor(ctx, tx, command); err != nil {
		return nil, err
	}
	if err := r.validateUnmappedTransferRelations(ctx, tx, command.TaskID, countTables); err != nil {
		return nil, err
	}
	if err := r.validateTaskTransferRejectedKey(ctx, tx, command); err != nil {
		return nil, err
	}
	return placement, nil
}

func (r *Repository) lockTransferTask(ctx context.Context, tx *sqlx.Tx, taskID string) (*transferTaskPlacement, error) {
	query := `SELECT workspace_id, workflow_id, workflow_step_id, state, COALESCE(queued_for_step_id, '') AS queued_for_step_id,
		COALESCE(project_id, '') AS project_id, wip_admitted, updated_at FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += postgresForUpdateClause
	}
	var placement transferTaskPlacement
	if err := tx.GetContext(ctx, &placement, r.db.Rebind(query), taskID); err != nil {
		return nil, err
	}
	return &placement, nil
}

func taskTransferSourceMatches(placement *transferTaskPlacement, command models.TaskTransferCommand) bool {
	return placement != nil && placement.WorkspaceID == command.ExpectedSourceWorkspaceID &&
		placement.WorkflowID == command.ExpectedSourceWorkflowID && placement.StepID == command.ExpectedSourceStepID &&
		placement.UpdatedAt.Equal(command.ExpectedTaskUpdatedAt)
}

func taskTransferConflict(err error, reason repoerrors.TaskTransferConflictReason, detail string) error {
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return repoerrors.NewTaskTransferConflict(reason, detail)
}

func (r *Repository) resolveTransferDestination(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
) (string, string, error) {
	var workflowWorkspaceID string
	err := tx.GetContext(ctx, &workflowWorkspaceID,
		r.db.Rebind(`SELECT workspace_id FROM workflows WHERE id = ?`), command.DestinationWorkflowID)
	if err != nil || workflowWorkspaceID != command.DestinationWorkspaceID {
		return "", "", taskTransferConflict(err, repoerrors.TaskTransferDestinationUnavailable, "destination unavailable")
	}
	if command.DestinationStepID != "" {
		var step struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}
		err := tx.GetContext(ctx, &step, r.db.Rebind(
			`SELECT id, name FROM workflow_steps WHERE id = ? AND workflow_id = ?`),
			command.DestinationStepID, command.DestinationWorkflowID)
		if err != nil || (command.DestinationStepName != "" && step.Name != command.DestinationStepName) {
			return "", "", taskTransferConflict(err, repoerrors.TaskTransferDestinationUnavailable, "destination lane unavailable")
		}
		return step.ID, step.Name, nil
	}
	var steps []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := tx.SelectContext(ctx, &steps, r.db.Rebind(
		`SELECT id, name FROM workflow_steps WHERE workflow_id = ? AND name = ? ORDER BY id`),
		command.DestinationWorkflowID, command.DestinationStepName); err != nil {
		return "", "", err
	}
	if len(steps) != 1 {
		return "", "", repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferDestinationUnavailable, "destination lane mapping is not unique")
	}
	return steps[0].ID, steps[0].Name, nil
}

func (r *Repository) validateTransferInvariants(
	ctx context.Context,
	tx *sqlx.Tx,
	placement *transferTaskPlacement,
	taskID, sourceStepID, destinationStepID, destinationWorkspaceID, destinationWorkflowID, authorizedOwnerID string,
	inventory transferRelationInventory,
) error {
	if err := r.validateTransferWorkspaceBoundary(ctx, tx, destinationWorkspaceID, destinationWorkflowID,
		placement, authorizedOwnerID); err != nil {
		return err
	}
	if err := r.validateTransferLane(ctx, tx, placement, sourceStepID, destinationStepID); err != nil {
		return err
	}
	if placement.ProjectID != "" {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped,
			"source task is project-bound; cross-workspace transfer requires resolving project membership first")
	}
	if err := r.validateTransferCleanup(ctx, tx, taskID, inventory.automationCleanupJobs); err != nil {
		return err
	}
	return r.validateTransferWorkspaceRelations(ctx, tx, taskID, destinationWorkspaceID, inventory)
}

func (r *Repository) validateTransferWorkspaceBoundary(
	ctx context.Context,
	tx *sqlx.Tx,
	destinationWorkspaceID, destinationWorkflowID string,
	placement *transferTaskPlacement,
	authorizedOwnerID string,
) error {
	var compatible int
	if err := tx.GetContext(ctx, &compatible, r.db.Rebind(`
		SELECT COUNT(*) FROM workspaces source
		JOIN workspaces destination ON destination.id = ?
		JOIN workflows source_workflow ON source_workflow.id = ? AND source_workflow.workspace_id = source.id
		JOIN workflows destination_workflow ON destination_workflow.id = ?
			AND destination_workflow.workspace_id = destination.id
		WHERE source.id = ? AND source.owner_id = ? AND destination.owner_id = ?`),
		destinationWorkspaceID, placement.WorkflowID, destinationWorkflowID, placement.WorkspaceID,
		authorizedOwnerID, authorizedOwnerID); err != nil {
		return err
	}
	if compatible != 1 {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferDestinationUnavailable, "workspace boundary changed")
	}
	return nil
}

func (r *Repository) validateTransferLane(
	ctx context.Context,
	tx *sqlx.Tx,
	placement *transferTaskPlacement,
	sourceStepID, destinationStepID string,
) error {
	if dialect.IsPostgres(r.db.DriverName()) {
		var lockedStepID string
		query := `SELECT id FROM workflow_steps WHERE id = ?` + postgresForUpdateClause
		if err := tx.GetContext(ctx, &lockedStepID, r.db.Rebind(query), destinationStepID); err != nil {
			return taskTransferConflict(err, repoerrors.TaskTransferDestinationUnavailable, "destination lane unavailable")
		}
	}
	equivalent, destination, err := r.transferStepsEquivalent(ctx, tx, sourceStepID, destinationStepID)
	if err != nil {
		return err
	}
	if !equivalent {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferStepIncompatible, "destination lane changes task semantics")
	}
	if placement.WIPAdmitted != 0 && destination.WIPLimit > 0 {
		var occupants int
		if err := tx.GetContext(ctx, &occupants, r.db.Rebind(`
			SELECT COUNT(*) FROM tasks WHERE workflow_step_id = ?
				AND archived_at IS NULL AND is_ephemeral = 0 AND wip_admitted = 1
				AND COALESCE(origin, '') <> 'automation_run'
				AND (queued_for_step_id = '' OR queued_for_step_id IS NULL)`), destinationStepID); err != nil {
			return err
		}
		if occupants >= destination.WIPLimit {
			return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferDestinationFull, "destination lane is at capacity")
		}
	}
	return nil
}

func (r *Repository) validateTransferWorkspaceRelations(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID, destinationWorkspaceID string,
	inventory transferRelationInventory,
) error {
	if inventory.labels {
		var incompatibleLabelCount int
		if err := tx.GetContext(ctx, &incompatibleLabelCount, r.db.Rebind(`
			SELECT COUNT(*) FROM office_task_labels task_labels
			JOIN office_labels labels ON labels.id = task_labels.label_id
			WHERE task_labels.task_id = ? AND labels.workspace_id <> ?`), taskID, destinationWorkspaceID); err != nil {
			return err
		}
		if incompatibleLabelCount != 0 {
			return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped, "destination label mapping is required")
		}
	}
	if inventory.groups {
		var groupCount int
		if err := tx.GetContext(ctx, &groupCount, r.db.Rebind(`
			SELECT (SELECT COUNT(*) FROM task_workspace_group_members WHERE task_id = ?) +
				(SELECT COUNT(*) FROM task_workspace_groups WHERE owner_task_id = ?)`), taskID, taskID); err != nil {
			return err
		}
		if groupCount != 0 {
			return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped, "workspace group mapping is incompatible")
		}
	}
	if inventory.treeHolds {
		var holdCount int
		if err := tx.GetContext(ctx, &holdCount, r.db.Rebind(`
			SELECT (SELECT COUNT(*) FROM office_task_tree_holds WHERE root_task_id = ?) +
				(SELECT COUNT(*) FROM office_task_tree_hold_members WHERE task_id = ?)`), taskID, taskID); err != nil {
			return err
		}
		if holdCount != 0 {
			return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped, "destination tree-hold mapping is required")
		}
	}
	return nil
}

func (r *Repository) transferStepsEquivalent(
	ctx context.Context, tx *sqlx.Tx, sourceStepID, destinationStepID string,
) (bool, transferStepSemantics, error) {
	names := transferStepNames{}
	source, err := r.readTransferStepSemantics(ctx, tx, sourceStepID, names)
	if err != nil {
		return false, transferStepSemantics{}, err
	}
	destination, err := r.readTransferStepSemantics(ctx, tx, destinationStepID, names)
	if err != nil {
		return false, transferStepSemantics{}, err
	}
	if source != destination {
		return false, destination, nil
	}
	participantsEqual, err := r.transferStepParticipantsEquivalent(ctx, tx, sourceStepID, destinationStepID)
	return participantsEqual, destination, err
}

func (r *Repository) transferStepParticipantsEquivalent(
	ctx context.Context, tx *sqlx.Tx, sourceStepID, destinationStepID string,
) (bool, error) {
	read := func(stepID string) ([]transferStepParticipantSemantics, error) {
		var rows []transferStepParticipantSemantics
		err := tx.SelectContext(ctx, &rows, r.db.Rebind(`
			SELECT role, agent_profile_id, decision_required, position, COALESCE(provenance, 'manual') AS provenance
			FROM workflow_step_participants WHERE step_id = ? AND task_id = ''
			ORDER BY role, position, agent_profile_id, decision_required, provenance`), stepID)
		return rows, err
	}
	source, err := read(sourceStepID)
	if err != nil {
		return false, err
	}
	destination, err := read(destinationStepID)
	if err != nil || len(source) != len(destination) {
		return false, err
	}
	for index := range source {
		if source[index] != destination[index] {
			return false, nil
		}
	}
	return true, nil
}

func (r *Repository) taskTransferSessions(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
) ([]models.TaskTransferSessionReceipt, error) {
	var rows []struct {
		ID                string `db:"id"`
		State             string `db:"state"`
		IsPrimary         int    `db:"is_primary"`
		TaskEnvironmentID string `db:"task_environment_id"`
		TurnID            string `db:"turn_id"`
	}
	err := tx.SelectContext(ctx, &rows, r.db.Rebind(`
		SELECT s.id, s.state, s.is_primary, COALESCE(s.task_environment_id, '') AS task_environment_id,
			COALESCE((SELECT t.id FROM task_session_turns t
				WHERE t.task_session_id = s.id AND t.completed_at IS NULL
				ORDER BY t.started_at DESC, t.id DESC LIMIT 1), '') AS turn_id
		FROM task_sessions s WHERE s.task_id = ? ORDER BY s.id`), taskID)
	if err != nil {
		return nil, err
	}
	receipts := make([]models.TaskTransferSessionReceipt, 0, len(rows))
	for _, row := range rows {
		receipts = append(receipts, models.TaskTransferSessionReceipt{
			ID: row.ID, State: models.TaskSessionState(row.State), IsPrimary: row.IsPrimary != 0,
			TaskEnvironmentID: row.TaskEnvironmentID, TurnID: row.TurnID,
		})
	}
	return receipts, nil
}

func (r *Repository) taskTransferPreservation(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	sessions []models.TaskTransferSessionReceipt,
	tables []transferWorkspaceProjection,
) (map[string]int, string, error) {
	counts := make(map[string]int, len(tables)+1)
	identities := make(map[string][]string, len(tables))
	for _, table := range tables {
		query := fmt.Sprintf(`SELECT CAST(%s AS TEXT) FROM %s WHERE %s = ? ORDER BY CAST(%s AS TEXT)`,
			table.identityColumn, table.table, table.taskColumn, table.identityColumn)
		var ids []string
		if err := tx.SelectContext(ctx, &ids, r.db.Rebind(query), taskID); err != nil {
			return nil, "", err
		}
		key := table.receiptKey
		if key == "" {
			key = table.table
		}
		counts[key] = len(ids)
		identities[key] = ids
	}
	var childCount int
	if err := tx.GetContext(ctx, &childCount,
		r.db.Rebind(`SELECT COUNT(*) FROM tasks WHERE parent_id = ?`), taskID); err != nil {
		return nil, "", err
	}
	counts["task_children"] = childCount
	var compactionIDs []string
	if err := tx.SelectContext(ctx, &compactionIDs, r.db.Rebind(`
		SELECT c.session_id || '|' || c.provider || '|' || c.native_session_id || '|' || c.compaction_attempt_id
		FROM task_session_compactions c
		JOIN task_sessions s ON s.id = c.session_id
		WHERE s.task_id = ?
		ORDER BY 1`), taskID); err != nil {
		return nil, "", err
	}
	counts["task_session_compactions"] = len(compactionIDs)
	identities["task_session_compactions"] = compactionIDs
	payload := struct {
		TaskID       string                              `json:"task_id"`
		Sessions     []models.TaskTransferSessionReceipt `json:"sessions"`
		Counts       map[string]int                      `json:"counts"`
		Associations map[string][]string                 `json:"associations"`
	}{TaskID: taskID, Sessions: sessions, Counts: counts, Associations: identities}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(encoded)
	return counts, hex.EncodeToString(digest[:]), nil
}

func (r *Repository) updateTaskTransferPlacement(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
	destinationStepID string,
	queuedStepID string,
	pendingStepIDs, agentProfileMappings map[string]string,
	transferredAt time.Time,
	projections []transferWorkspaceProjection,
	inventory transferRelationInventory,
) (int64, error) {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workspace_id = ?, workflow_id = ?, workflow_step_id = ?, queued_for_step_id = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND workflow_id = ? AND workflow_step_id = ? AND updated_at = ?`),
		command.DestinationWorkspaceID, command.DestinationWorkflowID, destinationStepID, queuedStepID, transferredAt,
		command.TaskID, command.ExpectedSourceWorkspaceID, command.ExpectedSourceWorkflowID,
		command.ExpectedSourceStepID, command.ExpectedTaskUpdatedAt)
	if err != nil {
		return 0, err
	}
	if rows, _ := result.RowsAffected(); rows != 1 {
		return 0, repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferSourceChanged, "source predicate changed")
	}
	attribution := steptelemetry.Attribution{
		Trigger: steptelemetry.TriggerTaskTransfer, ActorID: command.Actor.ID, SessionID: command.Actor.SessionID,
	}
	if command.Actor.Kind == models.TaskTransferActorHuman {
		attribution.ActorKind = steptelemetry.ActorHuman
	} else {
		attribution.ActorKind = steptelemetry.ActorAgent
	}
	transitionCtx := steptelemetry.WithAttribution(ctx, attribution)
	transitionID, err := r.recordStepTransition(transitionCtx, tx, stepTransitionInput{
		taskID: command.TaskID, fromWorkflowID: command.ExpectedSourceWorkflowID,
		fromWorkflowStepID: command.ExpectedSourceStepID, toWorkflowID: command.DestinationWorkflowID,
		toWorkflowStepID: destinationStepID, occurredAt: transferredAt,
	})
	if err != nil {
		return 0, err
	}
	if err := r.updateTaskTransferRelations(ctx, tx, command, pendingStepIDs, agentProfileMappings,
		projections, inventory); err != nil {
		return 0, err
	}
	return transitionID, nil
}

// lockTaskTransferWorkspaces acquires the complete authorized set before the
// exceptional relation reservation. The source is rechecked again under its
// row lock after reservation, so a stale locator never grows a held lock set.
func (r *Repository) lockTaskTransferWorkspaces(ctx context.Context, tx *sqlx.Tx, command models.TaskTransferCommand) error {
	if err := r.lockTaskHierarchy(ctx, tx, []string{command.ExpectedSourceWorkspaceID, command.DestinationWorkspaceID}, nil); err != nil {
		return err
	}
	var workspace, workflow, step string
	var version time.Time
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT workspace_id,workflow_id,workflow_step_id,updated_at FROM tasks WHERE id=?`), command.TaskID).Scan(&workspace, &workflow, &step, &version)
	if err != nil {
		return taskTransferConflict(err, repoerrors.TaskTransferSourceChanged, "source predicate changed")
	}
	if workspace != command.ExpectedSourceWorkspaceID || workflow != command.ExpectedSourceWorkflowID || step != command.ExpectedSourceStepID || !version.Equal(command.ExpectedTaskUpdatedAt) {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferSourceChanged, "source predicate changed")
	}
	return nil
}
