package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/tracing"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
	"github.com/kandev/kandev/internal/task/repository/admission"
	"github.com/kandev/kandev/internal/task/repository/completion"
	"github.com/kandev/kandev/internal/task/repository/hierarchy"
	managed "github.com/kandev/kandev/internal/task/repository/managedconversation"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	usermodels "github.com/kandev/kandev/internal/user/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	"github.com/kandev/kandev/internal/workflow/stepentry"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// forUpdateClause is the Postgres row-lock suffix appended to a conditionally
// built SELECT. Not used on SQLite (dialect.IsPostgres gates every call site).
const forUpdateClause = " FOR UPDATE"
const taskWorkspaceFencePredicate = " AND workspace_id = ?"

// defaultTaskAlias is the fallback alias the projection helpers use when
// the caller passes an empty string — i.e., when the SELECT references
// the `tasks` table directly rather than through a join alias.
const defaultTaskAlias = "tasks"

const (
	taskWorkspaceModeInheritParent = "inherit_parent"
	taskWorkspaceModeSharedGroup   = "shared_group"
)

var errNoCascadeWorkspaceChangedDuringRestore = errors.New("task workspace changed during compensation")
var errNoCascadeParentChangedDuringRestore = errors.New("task parent changed during compensation")

type taskScanColumn struct {
	name       string
	selectExpr func(alias string) string
}

// Automation runs and Office chat tasks live outside the delivery board.
// Their origin is independent of the quick-chat is_ephemeral flag.
const (
	andNotAutomationOrigin  = ` AND COALESCE(origin, '') NOT IN ('` + models.TaskOriginAutomationRun + `', '` + models.TaskOriginOfficeAgentChat + `', '` + models.TaskOriginEnvironmentSetup + `', '` + models.TaskOriginEnvironmentCheck + `')`
	andNotAutomationOriginT = ` AND COALESCE(t.origin, '') NOT IN ('` + models.TaskOriginAutomationRun + `', '` + models.TaskOriginOfficeAgentChat + `', '` + models.TaskOriginEnvironmentSetup + `', '` + models.TaskOriginEnvironmentCheck + `')`
)

var taskScanColumns = []taskScanColumn{
	{name: "id"},
	{name: "workspace_id"},
	{name: "initial_workspace_layout"},
	{name: "workflow_id"},
	{name: "workflow_step_id"},
	{name: "workflow_agent_overrides"},
	{name: "workflow_profile_snapshot"},
	{name: "workflow_profile_pinning"},
	{name: "title"},
	{name: "description"},
	{name: "flag_note"},
	{name: "state"},
	{name: "priority"},
	{name: "execution_grade"},
	{name: "position"},
	{name: "wip_admitted"},
	{name: "queued_for_step_id"},
	{name: "queued_at"},
	{name: "metadata"},
	{name: "is_ephemeral"},
	{name: "parent_id"},
	{name: "autopilot_enabled"},
	{name: "archived_at"},
	{name: "archived_by_cascade_id", selectExpr: func(alias string) string {
		return `COALESCE(` + alias + `.archived_by_cascade_id, '') AS archived_by_cascade_id`
	}},
	{name: "created_at"},
	{name: "updated_at"},
	{name: "assignee_agent_profile_id", selectExpr: func(alias string) string {
		return runnerProjection(alias) + ` AS assignee_agent_profile_id`
	}},
	// The HUMAN assignee, independent of the agent one above. A task can have
	// both: an Office agent doing the work and a person accountable for it.
	{name: "assignee_user_id"},
	{name: "origin"},
	{name: "project_id"},
	{name: "agent_project_id", selectExpr: func(alias string) string {
		return `COALESCE(` + alias + `.agent_project_id, '') AS agent_project_id`
	}},
	{name: "agent_project_tier", selectExpr: func(alias string) string {
		return `COALESCE(` + alias + `.agent_project_tier, '') AS agent_project_tier`
	}},
	{name: "agent_project_profile_id", selectExpr: func(alias string) string {
		return `COALESCE(` + alias + `.agent_project_profile_id, '') AS agent_project_profile_id`
	}},
	{name: "labels"},
	{name: "identifier"},
	{name: "external_id"},
	{name: "external_id_settled_at"},
	{name: "is_from_office", selectExpr: func(alias string) string {
		return isFromOfficeProjection(alias) + ` AS is_from_office`
	}},
}

// taskSelectColumns returns the column projection (with runner subquery)
// for a SELECT against tasks aliased as `alias`. The output column order
// matches scanSingleTask / scanTasks.
func taskSelectColumns(alias string) string {
	if alias == "" {
		alias = defaultTaskAlias
	}
	return taskScanColumnSQL(alias, true)
}

func taskProjectedColumns(alias string) string {
	if alias == "" {
		alias = defaultTaskAlias
	}
	return taskScanColumnSQL(alias, false)
}

func taskScanColumnSQL(alias string, useExpressions bool) string {
	prefix := alias + "."
	cols := make([]string, 0, len(taskScanColumns))
	for _, col := range taskScanColumns {
		if useExpressions && col.selectExpr != nil {
			cols = append(cols, col.selectExpr(alias))
			continue
		}
		cols = append(cols, prefix+col.name)
	}
	return strings.Join(cols, ", ")
}

// isFromOfficeProjection returns a SQL boolean expression that is true
// when the task is owned by office: either it has a non-empty project_id
// (explicit office task), its workflow matches the canonical office_workflow_id,
// or it belongs to that Office workspace's system-owned builtin Routine workflow.
// Ordinary Kanban and user-owned routine-template workflows remain distinct.
func isFromOfficeProjection(alias string) string {
	if alias == "" {
		alias = defaultTaskAlias
	}
	return `(
		COALESCE(` + alias + `.project_id, '') != ''
		OR EXISTS (
			SELECT 1 FROM workspaces w
			WHERE w.id = ` + alias + `.workspace_id
			  AND COALESCE(w.office_workflow_id, '') != ''
			  AND w.office_workflow_id = ` + alias + `.workflow_id
		)
		OR EXISTS (
			SELECT 1 FROM workspaces w
			JOIN workflows wf ON wf.workspace_id = w.id
			WHERE w.id = ` + alias + `.workspace_id
			  AND COALESCE(w.office_workflow_id, '') != ''
			  AND wf.id = ` + alias + `.workflow_id
			  AND wf.is_system = 1
			  AND wf.workflow_template_id = 'routine'
		)
	)`
}

// IsFromOfficePredicate returns the shared SQL predicate for authoritative
// Office-task identity. Callers that query tasks outside this repository must
// use this expression so project-linked tasks and canonical Office-workflow
// tasks are classified consistently with models.Task.IsFromOffice.
func IsFromOfficePredicate(alias string) string {
	return isFromOfficeProjection(alias)
}

// excludeConfigModePredicate delegates to the shared dialect helper (also
// used by internal/analytics/repository/sqlite's CodeStats read, so both
// cover the same office config-mode exclusion).
func excludeConfigModePredicate(driver, col string) string {
	return dialect.ExcludeConfigModePredicate(driver, col)
}

// runnerProjection produces the correlated subquery (without alias) that
// resolves the runner for the row of `tasks` with the given alias. Used
// inline in SELECT projections.
func runnerProjection(alias string) string {
	if alias == "" {
		alias = defaultTaskAlias
	}
	return `COALESCE(
		(SELECT wsp.agent_profile_id FROM workflow_step_participants wsp
		 WHERE wsp.step_id = ` + alias + `.workflow_step_id
		   AND wsp.task_id = ` + alias + `.id
		   AND wsp.role = 'runner'
		 ORDER BY wsp.position ASC, wsp.id ASC LIMIT 1),
		(SELECT ws.agent_profile_id FROM workflow_steps ws WHERE ws.id = ` + alias + `.workflow_step_id),
		''
	)`
}

// CreateTask creates a new task. The assignee column has been removed
// (ADR 0005 Wave F); when the request carries AssigneeAgentProfileID we
// upsert a 'runner' row in workflow_step_participants instead.
func (r *Repository) CreateTask(ctx context.Context, task *models.Task) error {
	if task.WorkflowStepID != "" && task.QueuedForStepID == "" && !task.IsEphemeral {
		task.WIPAdmitted = true
		models.DropWIPDeferredLaunch(task)
	}
	return r.createTask(ctx, task, "", 0)
}

// CreateTaskIfWorkflowStepHasCapacity atomically admits a task into a
// WIP-limited workflow step. The occupancy check and insert share one writer
// transaction, so concurrent watcher events cannot overfill the step.
func (r *Repository) CreateTaskIfWorkflowStepHasCapacity(ctx context.Context, task *models.Task, targetStepID string, limit int) error {
	if limit <= 0 {
		return r.CreateTask(ctx, task)
	}
	task.WIPAdmitted = true
	task.QueuedForStepID = ""
	task.QueuedAt = nil
	return r.createTask(ctx, task, targetStepID, limit)
}

// CreateTaskWithWorkflowStepAdmission persists a task according to the
// destination step's WIP state. Overflow is either kept visibly queued in the
// destination or placed in the configured feeder for one-hop promotion.
func (r *Repository) CreateTaskWithWorkflowStepAdmission(
	ctx context.Context,
	task *models.Task,
	targetStepID string,
	targetLimit int,
	feederStepID string,
	feederLimit int,
) error {
	if task.IsEphemeral || targetStepID == "" || targetLimit <= 0 {
		task.WIPAdmitted = !task.IsEphemeral
		task.QueuedForStepID = ""
		task.QueuedAt = nil
		models.DropWIPDeferredLaunch(task)
		return r.CreateTask(ctx, task)
	}

	if err := r.prepareTaskForCreate(task); err != nil {
		return err
	}

	// The actual placement (target or feeder) is decided inside tx by
	// applyAdmissionPlacement below, so both candidates' arrival locks must
	// be held before tx opens — see withStepArrivalLocks.
	var unlock func()
	ctx, unlock = r.withStepArrivalLocks(ctx, targetStepID, feederStepID)
	defer unlock()

	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, []string{task.WorkspaceID}, []string{task.ParentID}); err != nil {
		return err
	}
	if err := r.validateCreationParentTx(ctx, tx, task); err != nil {
		return err
	}

	// Same order as createTask and the workspace cascade: workspace row
	// first, then workflow-step locks. Without it an admission holding a step
	// lock while the cascade holds the workspace and waits for that step
	// deadlocks on Postgres.
	if err := r.lockWorkspaceRowStdTx(ctx, tx, task.WorkspaceID); err != nil {
		return err
	}
	if err := r.lockWorkflowStepsForAdmission(ctx, tx, targetStepID, feederStepID); err != nil {
		return err
	}
	targetOccupants, err := r.countAdmittedInTx(ctx, tx, targetStepID, "")
	if err != nil {
		return err
	}
	if err := r.applyAdmissionPlacement(ctx, tx, task, targetStepID, targetLimit, feederStepID, feederLimit, targetOccupants); err != nil {
		return err
	}

	// task.WorkflowStepID is now the actual placement (target or feeder) —
	// REQ-TASKS-KANBAN-TASK-REORDERING-001.28 applies to creation too. Both
	// candidate steps are already locked above (lockWorkflowStepsForAdmission),
	// so this only needs the read.
	if err := r.assignArrivalPosition(ctx, tx, task, task.WorkflowStepID); err != nil {
		return err
	}

	entryID, err := r.insertTaskTx(ctx, tx, task)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, entryID, 0)
	return nil
}

func (r *Repository) applyAdmissionPlacement(
	ctx context.Context,
	tx *sql.Tx,
	task *models.Task,
	targetStepID string,
	targetLimit int,
	feederStepID string,
	feederLimit int,
	targetOccupants int,
) error {
	switch {
	case targetOccupants < targetLimit:
		task.WorkflowStepID = targetStepID
		task.WIPAdmitted = true
		task.QueuedForStepID = ""
		task.QueuedAt = nil
		models.DropWIPDeferredLaunch(task)
	case feederStepID == "":
		task.WorkflowStepID = targetStepID
		task.WIPAdmitted = false
		task.QueuedForStepID = targetStepID
		task.QueuedAt = &task.CreatedAt
	case feederStepID == targetStepID:
		return wfmodels.NewWIPLimitError(targetStepID, targetLimit, targetOccupants)
	default:
		feederOccupants, err := r.countAdmittedInTx(ctx, tx, feederStepID, "")
		if err != nil {
			return err
		}
		if feederLimit > 0 && feederOccupants >= feederLimit {
			return wfmodels.NewWIPLimitError(feederStepID, feederLimit, feederOccupants)
		}
		task.WorkflowStepID = feederStepID
		task.WIPAdmitted = true
		task.QueuedForStepID = targetStepID
		task.QueuedAt = &task.CreatedAt
	}
	return nil
}

func (r *Repository) createTask(ctx context.Context, task *models.Task, targetStepID string, limit int) error {
	if err := r.prepareTaskForCreate(task); err != nil {
		return err
	}

	// task.WorkflowStepID (not targetStepID) is the row's actual destination
	// — see the assignArrivalPosition call below — and is already final at
	// this point, so the arrival lock can be taken before tx opens.
	isArrival := task.WorkflowStepID != "" && !isHiddenArrival(task)
	if isArrival {
		var unlock func()
		ctx, unlock = r.withStepArrivalLocks(ctx, task.WorkflowStepID)
		defer unlock()
	}

	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, []string{task.WorkspaceID}, []string{task.ParentID}); err != nil {
		return err
	}
	if err := r.validateCreationParentTx(ctx, tx, task); err != nil {
		return err
	}

	// Serialize with the workspace delete cascade: the cascade locks the
	// workspace row before inventorying its tasks, so a task created here
	// either commits before the cascade's inventory (and is purged with the
	// rest) or blocks until the cascade finishes, when the workspace is gone
	// and the insert fails its foreign key. The workspace lock is taken
	// before any workflow-step lock so the creation/admission paths share one
	// order with the cascade.
	if err := r.lockWorkspaceRowStdTx(ctx, tx, task.WorkspaceID); err != nil {
		return err
	}

	if err := r.ensureWorkflowStepCapacity(ctx, tx, targetStepID, limit); err != nil {
		return err
	}

	// Creation is an arrival too (REQ-TASKS-KANBAN-TASK-REORDERING-001.28):
	// task.WorkflowStepID, not targetStepID, is the row's actual destination
	// — targetStepID is "" whenever this runs through the bare CreateTask
	// path (no WIP check requested), which is the common case since most
	// steps carry no WIP limit.
	if isArrival {
		if err := r.assignArrivalPosition(ctx, tx, task, task.WorkflowStepID); err != nil {
			return err
		}
	}

	entryID, err := r.insertTaskTx(ctx, tx, task)
	if err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return fmt.Errorf("failed to rollback task insert: %w", rollbackErr)
		}
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, entryID, 0)
	return nil
}

func (r *Repository) prepareTaskForCreate(task *models.Task) error {
	if task.ID == "" {
		task.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	task.CreatedAt = now
	task.UpdatedAt = now
	if task.Metadata == nil {
		task.Metadata = map[string]interface{}{}
	}
	if task.Labels == "" {
		task.Labels = "[]"
	}
	if task.Priority == "" {
		task.Priority = "medium"
	}
	return nil
}

func (r *Repository) insertTaskTx(ctx context.Context, tx *sql.Tx, task *models.Task) (entryID string, err error) {
	if err := r.validateProjectWorkspaceTx(ctx, tx, task); err != nil {
		return "", err
	}
	metadata, err := json.Marshal(task.Metadata)
	if err != nil {
		metadata = []byte("{}")
	}
	var externalID interface{}
	if task.ExternalID != "" {
		externalID = task.ExternalID
	}
	workflowAgentOverrides, err := models.EncodeWorkflowAgentOverrides(task.WorkflowAgentOverrides)
	if err != nil {
		return "", err
	}
	var workflowAgentOverridesValue interface{}
	if workflowAgentOverrides != "" {
		workflowAgentOverridesValue = workflowAgentOverrides
	}
	// An imported task can be created already closed.
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, task.ID)
	if err != nil {
		return "", err
	}
	workflowProfilePinning := task.WorkflowProfilePinning
	if workflowProfilePinning == "" {
		workflowProfilePinning = models.WorkflowProfilePinningEligible
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO tasks (executor_actor_user_id, id, workspace_id, initial_workspace_layout, workflow_id, workflow_step_id, workflow_agent_overrides, workflow_profile_snapshot, workflow_profile_pinning, title, description, flag_note, state, priority, execution_grade, position, wip_admitted, queued_for_step_id, queued_at, metadata, is_ephemeral, parent_id, autopilot_enabled, created_at, updated_at, origin, project_id, agent_project_id, agent_project_tier, agent_project_profile_id, labels, identifier, external_id, assignee_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), workflowCreator(ctx), task.ID, task.WorkspaceID, task.InitialWorkspaceLayout, task.WorkflowID, task.WorkflowStepID, workflowAgentOverridesValue, nil, workflowProfilePinning, task.Title, task.Description, task.FlagNote, task.State, task.Priority, task.ExecutionGrade, task.Position, dialect.BoolToInt(task.WIPAdmitted), task.QueuedForStepID, task.QueuedAt, string(metadata), dialect.BoolToInt(task.IsEphemeral), task.ParentID, dialect.BoolToInt(task.Autopilot), task.CreatedAt, task.UpdatedAt, task.Origin, task.ProjectID, nullableAgentProjectID(task.AgentProjectID), task.AgentProjectTier, task.AgentProjectProfileID, task.Labels, task.Identifier, externalID, task.AssigneeUserID)
	if err != nil {
		if isExternalIDUniqueViolation(err) {
			return "", fmt.Errorf("%w: %w", ErrExternalIDConflict, err)
		}
		return "", err
	}
	if err := recordClosure(); err != nil {
		return "", err
	}
	// Genesis ledger row. By this point applyAdmissionPlacement has already
	// rewritten task.WorkflowStepID to the actual placement (feeder step when
	// WIP diverted it), so this satisfies the spec's feeder-step scenario for
	// free. A task created with no workflow writes nothing.
	genesisCtx := steptelemetry.WithAttribution(ctx, genesisAttribution(ctx))
	transitionID, err := r.recordStepTransition(genesisCtx, tx, stepTransitionInput{
		taskID:           task.ID,
		toWorkflowID:     task.WorkflowID,
		toWorkflowStepID: task.WorkflowStepID,
		occurredAt:       task.CreatedAt,
	})
	if err != nil {
		return "", err
	}
	task.WorkflowStepTransitionID = transitionID
	entryID = formatEntryID(transitionID)
	if task.AssigneeAgentProfileID != "" && task.WorkflowStepID != "" {
		if err := upsertRunnerInTx(ctx, tx, r.db.Rebind, task.WorkflowStepID, task.ID, task.AssigneeAgentProfileID); err != nil {
			return "", err
		}
		// A task created already assigned starts at generation 1, the same
		// value UpdateTaskAssignee would commit for a first assignment - a
		// creation and a following first assignment must not both mint
		// generation 1.
		if _, err := tx.ExecContext(ctx, r.db.Rebind(
			`UPDATE tasks SET assignment_generation = 1 WHERE id = ?`), task.ID); err != nil {
			return "", err
		}
	}
	if err := r.claimCreationAttachmentsTx(ctx, tx, task); err != nil {
		return "", err
	}
	return entryID, nil
}

func (r *Repository) validateProjectWorkspaceTx(ctx context.Context, tx *sql.Tx, task *models.Task) error {
	expectation, ok := admission.ProjectWorkspaceValidation(ctx)
	if !ok {
		return nil
	}
	if task.ProjectID != expectation.ProjectID || task.WorkspaceID != expectation.WorkspaceID {
		return repoerrors.ErrProjectMembershipChanged
	}
	query := `SELECT workspace_id FROM office_projects WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR SHARE`
	}
	var workspaceID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), expectation.ProjectID).Scan(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return repoerrors.ErrProjectMembershipChanged
	}
	if err != nil {
		return err
	}
	if workspaceID != expectation.WorkspaceID {
		return repoerrors.ErrProjectMembershipChanged
	}
	return nil
}

func (r *Repository) lockWorkflowStepsForAdmission(ctx context.Context, tx *sql.Tx, targetStepID, feederStepID string) error {
	ids := []string{targetStepID}
	if feederStepID != "" && feederStepID != targetStepID {
		ids = append(ids, feederStepID)
	}
	if ids[0] > ids[len(ids)-1] && len(ids) == 2 {
		ids[0], ids[1] = ids[1], ids[0]
	}
	for _, id := range ids {
		if err := lockWorkflowStepForWrite(ctx, tx, r.db.DriverName(), r.db.Rebind, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) countAdmittedInTx(ctx context.Context, tx *sql.Tx, stepID, excludeTaskID string) (int, error) {
	query := `SELECT COUNT(*) FROM tasks WHERE workflow_step_id = ? AND wip_admitted = 1 AND archived_at IS NULL AND is_ephemeral = 0` + andNotAutomationOrigin
	args := []interface{}{stepID}
	if excludeTaskID != "" {
		query += " AND id != ?"
		args = append(args, excludeTaskID)
	}
	var count int
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), args...).Scan(&count)
	return count, err
}

func (r *Repository) ensureWorkflowStepCapacity(ctx context.Context, tx *sql.Tx, targetStepID string, limit int) error {
	if limit <= 0 {
		return nil
	}
	if err := lockWorkflowStepForWrite(ctx, tx, r.db.DriverName(), r.db.Rebind, targetStepID); err != nil {
		return err
	}
	var occupants int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COUNT(*) FROM tasks
		WHERE workflow_step_id = ?
		  AND wip_admitted = 1
		  AND archived_at IS NULL
		  AND is_ephemeral = 0`+andNotAutomationOrigin+`
	`), targetStepID).Scan(&occupants); err != nil {
		return err
	}
	if occupants >= limit {
		return wfmodels.NewWIPLimitError(targetStepID, limit, occupants)
	}
	return nil
}

// lockWorkflowStepForWrite serializes callers writing tasks.position for the
// same step: a reorder's renumbering, and an arrival's max(position)+1
// read-then-write, must not straddle each other. On SQLite the writer pool
// is a single connection (db.SetMaxOpenConns(1)), so any caller running this
// inside its own write transaction already gets that serialization for free
// and this is a no-op. On Postgres it takes the step row's FOR UPDATE lock
// for the rest of the transaction. A stepID with no matching row has no
// concurrent writer to serialize against either (nothing else can look it
// up), so a missing row is not an error here — callers that need the step
// to exist verify that separately.
func lockWorkflowStepForWrite(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, driver string, rebind func(string) string, stepID string) error {
	if !dialect.IsPostgres(driver) {
		return nil
	}
	var lockedID string
	err := tx.QueryRowContext(ctx, rebind(`SELECT id FROM workflow_steps WHERE id = ? FOR UPDATE`), stepID).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// lockTaskStepForWriteSavepoint is the name of the per-attempt Postgres
// savepoint lockTaskStepForWrite wraps each lock attempt in, so a retry can
// release a stale step's lock (see the function doc) via ROLLBACK TO
// SAVEPOINT. Reused across attempts: ROLLBACK TO SAVEPOINT does not destroy
// the named savepoint, so a later SAVEPOINT with the same name nests rather
// than replaces it. Each attempt still releases its own lock (via RELEASE or
// ROLLBACK TO) before the next attempt locks a different step, bounded by
// maxAttempts; every savepoint, nested or not, is discarded when the
// surrounding transaction ends.
const lockTaskStepForWriteSavepoint = "lock_task_step_for_write"

// taskStepLockSavepointTx is the minimal transaction surface the three
// lockTaskStepForWrite savepoint helpers below need.
type taskStepLockSavepointTx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// beginTaskStepLockSavepoint opens the per-attempt savepoint a Postgres
// caller can later release or roll back to; a no-op on every other dialect.
func beginTaskStepLockSavepoint(ctx context.Context, tx taskStepLockSavepointTx, usePostgres bool) error {
	if !usePostgres {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "SAVEPOINT "+lockTaskStepForWriteSavepoint); err != nil {
		return fmt.Errorf("lockTaskStepForWrite: savepoint: %w", err)
	}
	return nil
}

// releaseTaskStepLockSavepoint keeps the attempt's step lock for the rest of
// the transaction.
func releaseTaskStepLockSavepoint(ctx context.Context, tx taskStepLockSavepointTx, usePostgres bool) error {
	if !usePostgres {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT "+lockTaskStepForWriteSavepoint); err != nil {
		return fmt.Errorf("lockTaskStepForWrite: release savepoint: %w", err)
	}
	return nil
}

// rollbackTaskStepLockSavepoint releases the attempt's step lock: the task
// moved to a different step, or left its step entirely, while the lock was
// held, so this attempt's step is no longer the one to protect.
func rollbackTaskStepLockSavepoint(ctx context.Context, tx taskStepLockSavepointTx, usePostgres bool) error {
	if !usePostgres {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT "+lockTaskStepForWriteSavepoint); err != nil {
		return fmt.Errorf("lockTaskStepForWrite: rollback to savepoint: %w", err)
	}
	return nil
}

// resolveTaskStepIDForLock resolves the step lockTaskStepForWrite's current
// attempt should lock: a plain read of taskID's workflow_step_id, falling
// back to lockTaskRowIfStepless when that read finds none. found reports
// whether there is a step to lock at all; when it does not,
// lockTaskRowIfStepless has already secured the task's own row instead, and
// the caller should return success rather than treat the missing step as an
// error.
func (r *Repository) resolveTaskStepIDForLock(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, usePostgres bool, taskID string) (stepID string, found bool, err error) {
	stepID, found, err = r.readTaskWorkflowStepID(ctx, tx, taskID, false)
	if err != nil || found {
		return stepID, found, err
	}
	return r.lockTaskRowIfStepless(ctx, tx, usePostgres, taskID)
}

// lockTaskStepForWrite locks the workflow step taskID currently belongs to
// (see lockWorkflowStepForWrite), so a caller hiding or removing the task
// (archive, delete, unarchive) cannot straddle a concurrent ReorderStepTasks
// of that same step: whichever acquires the step's row lock first runs to
// completion before the other proceeds. A task with no step has no step to
// lock against, but lockTaskRowIfStepless still locks the task's own row in
// that case (unless the row itself no longer exists), so a concurrent
// reattachment cannot slip the task into a step behind the caller's back.
//
// The step to lock is resolved with a plain read and re-confirmed with a
// second, locked read taken only after that step's lock is held - not with
// a single locked read up front. Locking the task row before the step would
// invert this package's established order (step lock(s) acquired before any
// task-row lock — see rebaseTaskForStepAdmissionCAS's call to
// readTaskStepInTx, which runs after updateTaskWithWorkflowStepAdmission has
// already taken its step locks) and could deadlock against a concurrent
// CAS-guarded move doing the reverse. If a move changes the task's step in
// the gap between the plain read and the step lock, the confirming re-read
// (safe to take FOR UPDATE here, since the step lock already held orders it
// correctly) detects the mismatch and this retries against the task's real
// current step.
//
// A retry must not simply move on to the new step while still holding the
// stale one: this package's other multi-step lockers (lockWorkflowStepsForAdmission)
// always acquire two step locks in ascending sorted order specifically to
// avoid an AB-BA deadlock against each other, and on Postgres a row lock is
// held until end of transaction with no in-place unlock — so accumulating
// stale-then-new locks here would deadlock against a concurrent sorted-order
// locker taking the same two steps in the opposite order. Each attempt
// therefore runs inside its own savepoint: a mismatch rolls back to it
// (releasing that attempt's step lock, per Postgres subtransaction
// semantics) before the next attempt locks a different step, so this
// function never holds more than one step lock at a time.
func (r *Repository) lockTaskStepForWrite(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, taskID string) error {
	const maxAttempts = 10
	usePostgres := dialect.IsPostgres(r.db.DriverName())
	for attempt := 0; attempt < maxAttempts; attempt++ {
		stepID, found, err := r.resolveTaskStepIDForLock(ctx, tx, usePostgres, taskID)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		if r.taskStepLockBeforeAcquireHook != nil {
			r.taskStepLockBeforeAcquireHook(stepID)
		}
		if err := beginTaskStepLockSavepoint(ctx, tx, usePostgres); err != nil {
			return err
		}
		if err := lockWorkflowStepForWrite(ctx, tx, r.db.DriverName(), r.db.Rebind, stepID); err != nil {
			return err
		}
		confirmedStepID, found, err := r.readTaskWorkflowStepID(ctx, tx, taskID, true)
		if err != nil {
			return err
		}
		if !found {
			// The task left its step entirely (workflow_step_id cleared, or
			// the row is gone) while we waited for stepID's lock.
			hasNewStep, err := r.releaseStaleStepAndRecheckStepless(ctx, tx, usePostgres, taskID)
			if err != nil {
				return err
			}
			if !hasNewStep {
				return nil
			}
			continue
		}
		if confirmedStepID == stepID {
			return releaseTaskStepLockSavepoint(ctx, tx, usePostgres)
		}
		// The task moved to a different step while we waited for stepID's
		// lock. Release that now-stale step's lock before retrying against
		// the task's real current step.
		if err := rollbackTaskStepLockSavepoint(ctx, tx, usePostgres); err != nil {
			return err
		}
	}
	return fmt.Errorf("lockTaskStepForWrite: task %s kept changing steps", taskID)
}

// releaseStaleStepAndRecheckStepless handles lockTaskStepForWrite's
// confirming read finding the task no longer in the step it just locked. It
// releases that now-stale step's lock, then re-verifies under
// lockTaskRowIfStepless rather than trusting the confirming read's snapshot:
// see that function's doc for why a naked rollback here would leave the
// caller's subsequent mutation unprotected against a concurrent
// reattachment. hasNewStep reports whether the task has since gained a
// different step to retry the loop against, as opposed to having none at
// all (in which case lockTaskRowIfStepless has already secured the task's
// own row, and the caller should return success).
func (r *Repository) releaseStaleStepAndRecheckStepless(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, usePostgres bool, taskID string) (hasNewStep bool, err error) {
	if err := rollbackTaskStepLockSavepoint(ctx, tx, usePostgres); err != nil {
		return false, err
	}
	_, found, err := r.lockTaskRowIfStepless(ctx, tx, usePostgres, taskID)
	if err != nil {
		return false, err
	}
	return found, nil
}

// lockTaskRowIfStepless is called whenever lockTaskStepForWrite's read of
// taskID - the unlocked first read of an attempt, or the confirming read
// after a step lock turned out stale - finds no current step. Releasing a
// stale step's savepoint (ROLLBACK TO SAVEPOINT) frees every lock taken
// since that savepoint, not only the step: the confirming read's own FOR
// UPDATE on the task's row goes with it, so returning success right after
// that rollback would leave the caller's subsequent mutation (archive,
// delete, unarchive) racing a concurrent reattachment with nothing locked
// at all.
//
// This re-verifies under its own savepoint, locking ONLY the task's own
// row - never a step, so this cannot invert lockTaskStepForWrite's
// documented step-lock-before-task-row-lock order. If the task still has
// no step, the savepoint is released and that row lock kept for the rest
// of the transaction: nothing can reattach the task without first taking
// it, so the caller's mutation is protected even though there is no step
// left to lock. If the task has gained a step since the read that led
// here - a reattachment landing in this exact gap - the savepoint is
// rolled back (releasing this function's own row lock, so the retry it
// triggers never stacks a task-row lock underneath the step lock it is
// about to request) and the new step id is returned so
// lockTaskStepForWrite's loop can lock it the normal way instead.
func (r *Repository) lockTaskRowIfStepless(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, usePostgres bool, taskID string) (string, bool, error) {
	if r.taskRowReconfirmHook != nil {
		r.taskRowReconfirmHook()
	}
	if err := beginTaskStepLockSavepoint(ctx, tx, usePostgres); err != nil {
		return "", false, err
	}
	stepID, found, err := r.readTaskWorkflowStepID(ctx, tx, taskID, true)
	if err != nil {
		return "", false, err
	}
	if found {
		if err := rollbackTaskStepLockSavepoint(ctx, tx, usePostgres); err != nil {
			return "", false, err
		}
		return stepID, true, nil
	}
	if err := releaseTaskStepLockSavepoint(ctx, tx, usePostgres); err != nil {
		return "", false, err
	}
	return "", false, nil
}

// readTaskWorkflowStepID reads taskID's current workflow_step_id. forUpdate
// requests Postgres' FOR UPDATE, which is only safe to set once any step
// lock this read must be ordered after is already held (see
// lockTaskStepForWrite's confirming re-read).
func (r *Repository) readTaskWorkflowStepID(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, taskID string, forUpdate bool) (stepID string, found bool, err error) {
	query := `SELECT workflow_step_id FROM tasks WHERE id = ?`
	if forUpdate && dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	err = tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&stepID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if stepID == "" {
		return "", false, nil
	}
	return stepID, true, nil
}

// stepArrivalLockHeldKey marks, in a context, that the caller already holds
// stepArrivalMutex(stepID) for the rest of this call chain — see
// withStepArrivalLocks.
type stepArrivalLockHeldKey struct{ stepID string }

func contextWithStepArrivalLockHeld(ctx context.Context, stepID string) context.Context {
	return context.WithValue(ctx, stepArrivalLockHeldKey{stepID}, true)
}

func stepArrivalLockAlreadyHeld(ctx context.Context, stepID string) bool {
	held, _ := ctx.Value(stepArrivalLockHeldKey{stepID}).(bool)
	return held
}

// stepArrivalMutex returns the process-wide mutex serializing
// assignArrivalPosition calls for stepID, creating one on first use.
func (r *Repository) stepArrivalMutex(stepID string) *sync.Mutex {
	mu, _ := r.stepArrivalLocks.LoadOrStore(stepID, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

// withStepArrivalLocks acquires stepArrivalMutex for every distinct,
// non-empty step in stepIDs (sorted first, so any two callers locking the
// same set always agree on acquisition order) and returns a context carrying
// that fact plus an unlock func releasing them in reverse. A step already
// marked held by an ancestor call (see the returned context of a previous
// call) is skipped, since Go's sync.Mutex is not reentrant.
//
// Every caller MUST acquire this lock before opening the database
// transaction that will call assignArrivalPosition for the same step(s) —
// never after. assignArrivalPosition itself no longer locks: it runs inside
// an already-open tx, and this process's SQLite pool holds only one
// connection, so a mutex taken there would already be holding that
// connection while it waits — a caller that (like a bulk move) takes the
// mutex first and only then opens its transaction can never get the
// connection back to finish, deadlocking against the one holding it.
// Locking before BeginTx keeps acquisition order identical (mutex, then
// connection) for every path.
//
// This also lets a caller that assigns several tasks' arrival positions
// across several sequential transactions — a bulk move — hold a step's
// arrival serialization across the whole sequence instead of only within
// each individual call's own transaction. A per-call-only lock leaves a
// window between transactions where an unrelated arrival (another create,
// move, WIP promotion, or automatic transition) into the same step can land
// in the middle of the batch's own sequence, breaking the batch-scoped
// consecutiveness REQ-TASKS-KANBAN-TASK-REORDERING-001.29 requires (see
// AC .29). The caller must call the returned unlock func exactly once, after
// its whole sequence completes.
func (r *Repository) withStepArrivalLocks(ctx context.Context, stepIDs ...string) (context.Context, func()) {
	ids := dedupeSortedStepIDs(stepIDs)
	unlocks := make([]func(), 0, len(ids))
	for _, id := range ids {
		if stepArrivalLockAlreadyHeld(ctx, id) {
			continue
		}
		mu := r.stepArrivalMutex(id)
		mu.Lock()
		ctx = contextWithStepArrivalLockHeld(ctx, id)
		unlocks = append(unlocks, mu.Unlock)
	}
	return ctx, func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
}

func dedupeSortedStepIDs(stepIDs []string) []string {
	seen := make(map[string]bool, len(stepIDs))
	ids := make([]string, 0, len(stepIDs))
	for _, id := range stepIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// LockStepArrivalsForBatch acquires every step in stepIDs as one
// ascending-ordered lock set for a caller outside this package
// (BulkMoveSelectedTasks, BulkMoveTasks) — see withStepArrivalLocks. The
// caller must pass the target step plus every distinct source step its
// batch will touch, known before the dispatch loop starts: locking only the
// target up front and letting each per-task MoveTask pick up its own source
// step mid-loop fixes the acquisition order at target-then-source, which
// deadlocks against an ordinary single move running the opposite direction
// between the same two steps.
func (r *Repository) LockStepArrivalsForBatch(ctx context.Context, stepIDs ...string) (context.Context, func()) {
	return r.withStepArrivalLocks(ctx, stepIDs...)
}

// assignArrivalPosition locks stepID for the rest of tx (see
// lockWorkflowStepForWrite) and sets task.Position to one greater than the
// highest position held by any non-hidden task already in stepID, or 0 when
// the step holds none (REQ-TASKS-KANBAN-TASK-REORDERING-001.28). Callers
// must run this inside the same transaction that performs the arriving
// insert/update, so the read cannot straddle a concurrent reorder's
// renumbering — see the design's worked displacement example. Ignores
// whatever position the caller had already set: every arrival path
// (creation, manual move, bulk move, WIP promotion, automatic workflow
// transition) computes it here instead. Callers must already hold stepID's
// arrival lock (withStepArrivalLocks) before opening tx.
func (r *Repository) assignArrivalPosition(ctx context.Context, tx *sql.Tx, task *models.Task, stepID string) error {
	if err := lockWorkflowStepForWrite(ctx, tx, r.db.DriverName(), r.db.Rebind, stepID); err != nil {
		return err
	}
	var maxPosition sql.NullInt64
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT MAX(position) FROM tasks
		WHERE workflow_step_id = ? AND archived_at IS NULL AND is_ephemeral = 0`+andNotAutomationOrigin+`
	`), stepID).Scan(&maxPosition); err != nil {
		return err
	}
	if maxPosition.Valid {
		task.Position = int(maxPosition.Int64) + 1
	} else {
		task.Position = 0
	}
	return nil
}

// isHiddenArrival reports whether task is excluded from the arrival-position
// guarantee (REQ-TASKS-KANBAN-TASK-REORDERING-001.28's "non-hidden"
// qualifier): ephemeral, automation-run, or Office chat tasks are never shown
// in a step list, so locking a step to compute their position would be
// unobservable overhead. Archived is not checked here — nothing arrives
// pre-archived.
func isHiddenArrival(task *models.Task) bool {
	return task.IsEphemeral || task.Origin == models.TaskOriginAutomationRun ||
		task.Origin == models.TaskOriginOfficeAgentChat || models.IsEnvironmentSetupOrigin(task.Origin)
}

// upsertRunnerInTx writes (or replaces) a 'runner' participant row for
// (stepID, taskID) inside the provided transaction. Mirrors
// workflow.Repository.SetTaskRunner but reuses the caller's tx.
//
// rebind is the caller's r.db.Rebind — required on Postgres, where the raw
// "?" placeholders below are not valid bind syntax (unlike SQLite, which
// accepts them natively). Mirrors lockWorkflowStepForWrite's pattern for
// a free function that isn't a *Repository method.
func upsertRunnerInTx(ctx context.Context, tx *sql.Tx, rebind func(string) string, stepID, taskID, agentProfileID string) error {
	if stepID == "" || taskID == "" || agentProfileID == "" {
		return nil
	}
	var existing string
	err := tx.QueryRowContext(ctx, rebind(`SELECT id FROM workflow_step_participants
		WHERE step_id = ? AND task_id = ? AND role = 'runner' LIMIT 1`),
		stepID, taskID).Scan(&existing)
	if err == nil {
		_, uerr := tx.ExecContext(ctx,
			rebind(`UPDATE workflow_step_participants SET agent_profile_id = ? WHERE id = ?`),
			agentProfileID, existing)
		return uerr
	}
	if err != sql.ErrNoRows {
		return err
	}
	id := uuid.New().String()
	_, ierr := tx.ExecContext(ctx, rebind(`INSERT INTO workflow_step_participants
		(id, step_id, task_id, role, agent_profile_id, decision_required, position, created_at)
		VALUES (?, ?, ?, 'runner', ?, 0, 0, ?)`),
		id, stepID, taskID, agentProfileID, time.Now().UTC())
	return ierr
}

// clearRunnerInTx removes any 'runner' participant row for (stepID, taskID).
func clearRunnerInTx(ctx context.Context, tx *sql.Tx, rebind func(string) string, stepID, taskID string) error {
	if stepID == "" || taskID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx,
		rebind(`DELETE FROM workflow_step_participants
		 WHERE step_id = ? AND task_id = ? AND role = 'runner'`),
		stepID, taskID)
	return err
}

// syncRunnerInTx upserts the runner participant when agentProfileID is set,
// otherwise clears it. No-op when stepID is empty.
func syncRunnerInTx(ctx context.Context, tx *sql.Tx, rebind func(string) string, stepID, taskID, agentProfileID string) error {
	if stepID == "" {
		return nil
	}
	if agentProfileID != "" {
		return upsertRunnerInTx(ctx, tx, rebind, stepID, taskID, agentProfileID)
	}
	return clearRunnerInTx(ctx, tx, rebind, stepID, taskID)
}

// GetTask retrieves a task by ID
func (r *Repository) GetTask(ctx context.Context, id string) (*models.Task, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+taskSelectColumns("t")+` FROM tasks t WHERE t.id = ?`), id)
	task, err := r.scanSingleTask(row)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	return task, err
}

// UpdateTaskPriority updates only the priority column and its modification
// timestamp. Priority changes must not write a task snapshot that can carry
// stale title, metadata, workflow, or position values.
func (r *Repository) UpdateTaskPriority(ctx context.Context, taskID, priority string) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(
		`UPDATE tasks SET priority = ?, updated_at = ? WHERE id = ?`),
		priority, r.nowUTC(), taskID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	return nil
}

// UpdateTask updates an existing task. The runner write lands as an
// upsert/clear on workflow_step_participants inside the same tx as the
// task UPDATE.
func (r *Repository) UpdateTask(ctx context.Context, task *models.Task) error {
	return r.updateTaskCommit(ctx, task, "", true, false, nil)
}

func (r *Repository) UpdateTaskWithCompletionAdmission(ctx context.Context, task *models.Task, admission *completion.Admission) error {
	return r.updateTaskCommit(ctx, task, "", true, false, admission)
}

// UpdateTaskPreservingDeferredLaunch is UpdateTask for callers that hold a
// task snapshot old enough to have missed a concurrent write to
// deferred_launch. Internal snapshot callers can commit after the session
// ceiling's compare-and-set writers (SetTaskDeferredLaunchIfUnchanged) have
// moved that key on. It performs the same write as UpdateTask, except
// deferred_launch in the write payload is replaced by the row's own current
// value at write time, so a stale in-memory snapshot can never resurrect or
// clobber whatever those writers did to it in the meantime. Every other key
// keeps ordinary replace semantics, including deletion by omission.
func (r *Repository) UpdateTaskPreservingDeferredLaunch(ctx context.Context, task *models.Task) error {
	return r.updateTaskCommit(ctx, task, "", true, true, nil)
}

func (r *Repository) UpdateTaskPreservingDeferredLaunchWithCompletionAdmission(ctx context.Context, task *models.Task, admission *completion.Admission) error {
	return r.updateTaskCommit(ctx, task, "", true, true, admission)
}

func (r *Repository) updateTaskCommit(ctx context.Context, task *models.Task, expectedWorkflowID string, preservePosition, protectDeferredLaunch bool, admission *completion.Admission) error {

	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{task.ID}); err != nil {
		return err
	}
	if err := r.lockTaskUpdateSteps(ctx, tx, task); err != nil {
		return err
	}

	entryID, markerEntryID, err := r.updateTaskTx(ctx, tx, task, expectedWorkflowID, preservePosition, protectDeferredLaunch, nil, admission)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, entryID, markerEntryID)
	return nil
}

// UpdateTaskExactOperation commits a full task-row update and its durable
// operation identity in one transaction. The identity check precedes version
// validation so a retry after a lost receipt acknowledgement can recover the
// already-committed result even though the task version has advanced.
//
//nolint:cyclop,funlen,gocognit // The exact update transaction binds all field writes to one observed task version.
func (r *Repository) UpdateTaskExactOperation(
	ctx context.Context,
	task *models.Task,
	workspaceID, expectedResourceVersion, operationID, payloadDigest string,
	claimFence ...models.TaskManagementClaimFence,
) (bool, error) {
	if task == nil || task.ID == "" || workspaceID == "" || expectedResourceVersion == "" ||
		operationID == "" || payloadDigest == "" {
		return false, errors.New("exact task operation identity is incomplete")
	}
	expectedVersion, err := time.Parse(time.RFC3339Nano, expectedResourceVersion)
	if err != nil {
		return false, fmt.Errorf("invalid expected task resource version: %w", err)
	}
	if task.WorkspaceID != workspaceID {
		return false, repoerrors.ErrTaskVersionConflict
	}
	if len(claimFence) > 1 {
		return false, errors.New("exact task operation accepts one management claim fence")
	}
	fence := models.TaskManagementClaimFence{}
	if len(claimFence) == 1 {
		fence = claimFence[0]
	}

	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{task.ID}); err != nil {
		return false, err
	}

	var storedWorkspaceID, storedTaskID, storedDigest, resultVersion string
	err = tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT workspace_id, task_id, payload_digest, result_resource_version
		FROM exact_task_command_operations WHERE operation_id = ?
	`), operationID).Scan(&storedWorkspaceID, &storedTaskID, &storedDigest, &resultVersion)
	if err == nil {
		if storedWorkspaceID != workspaceID || storedTaskID != task.ID || storedDigest != payloadDigest {
			return false, repoerrors.ErrTaskOperationConflict
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		task.UpdatedAt, err = time.Parse(time.RFC3339Nano, resultVersion)
		if err != nil {
			return false, fmt.Errorf("stored exact task operation version is invalid: %w", err)
		}
		return true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	if err := r.lockTaskUpdateSteps(ctx, tx, task); err != nil {
		return false, err
	}
	query := `SELECT workspace_id, updated_at FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	var currentWorkspaceID string
	var currentVersion time.Time
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), task.ID).Scan(&currentWorkspaceID, &currentVersion); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, fmt.Errorf("%w: %s", ErrTaskNotFound, task.ID)
		}
		return false, err
	}
	if currentWorkspaceID != workspaceID || !currentVersion.Equal(expectedVersion) {
		return false, repoerrors.ErrTaskVersionConflict
	}
	// SQLite does not support row-level locks. Acquire its writer lock before
	// reading the manager so a claim transfer cannot commit between the fence
	// check and this exact task update.
	lockResult, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET updated_at = updated_at
		WHERE id = ? AND workspace_id = ? AND updated_at = ?
	`), task.ID, workspaceID, currentVersion)
	if err != nil {
		return false, err
	}
	if affected, err := lockResult.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return false, err
		}
		return false, repoerrors.ErrTaskVersionConflict
	}
	if err := r.checkTaskManagementClaimFence(ctx, tx, task.ID, fence); err != nil {
		return false, err
	}

	entryID, markerEntryID, err := r.updateTaskTx(ctx, tx, task, "", true, false, nil, nil)
	if err != nil {
		return false, err
	}
	resultVersion = task.UpdatedAt.UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO exact_task_command_operations (
			operation_id, workspace_id, task_id, payload_digest,
			result_resource_version, created_at
		) VALUES (?, ?, ?, ?, ?, ?)
	`), operationID, workspaceID, task.ID, payloadDigest, resultVersion, task.UpdatedAt); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, entryID, markerEntryID)
	return false, nil
}

// UpdateTaskIfWorkflowMatches is the same-step counterpart of the
// expectedWorkflowID guard threaded through updateTaskWithWorkflowStepAdmission:
// it performs the same write as UpdateTask, but first rechecks — inside the
// same write transaction, via the readTaskStepInTx row lock — that the task's
// persisted workflow_id still equals expectedWorkflowID. This closes the
// same-step half of the plugin-move TOCTOU window: a caller that resolved
// "the task's current workflow" via a separate pre-read (see
// service.MoveTaskOptions.ExpectedWorkflowID) can otherwise silently overwrite
// a concurrent legitimate reassignment landing between that pre-read and this
// write. A mismatch returns repoerrors.ErrWorkflowResolutionConflict and the
// transaction rolls back untouched.
func (r *Repository) UpdateTaskIfWorkflowMatches(ctx context.Context, task *models.Task, expectedWorkflowID string) error {
	return r.updateTaskCommit(ctx, task, expectedWorkflowID, true, false, nil)
}

func (r *Repository) UpdateTaskIfWorkflowMatchesWithCompletionAdmission(ctx context.Context, task *models.Task, expectedWorkflowID string, admission *completion.Admission) error {
	return r.updateTaskCommit(ctx, task, expectedWorkflowID, true, false, admission)
}

// UpdateTaskWithExplicitPosition performs the same write as UpdateTask
// except it writes task.Position as given rather than preserving whatever
// is currently persisted. It is the one path allowed to write a
// caller-supplied position outside the reorder and arrival contract
// (REQ-TASKS-KANBAN-TASK-REORDERING-001.28/.31): the generic task-update
// API's explicit position field, which predates that contract.
func (r *Repository) UpdateTaskWithExplicitPosition(ctx context.Context, task *models.Task) error {
	return r.updateTaskCommit(ctx, task, "", false, false, nil)
}

// readTaskPositionInTx reads a task's currently-persisted position inside
// the write transaction, taking the same Postgres row lock as
// readTaskStepInTx. A writer that must not disturb position (AC-TASKS-
// KANBAN-TASK-REORDERING-001.28/.31: only a renumbering or an arrival may
// rewrite it) uses this to observe the value after any concurrent reorder or
// arrival of the same row rather than before, instead of writing back
// whatever a pre-transaction read left in memory.
func (r *Repository) readTaskPositionInTx(ctx context.Context, tx *sql.Tx, taskID string) (position int, found bool, err error) {
	query := `SELECT position FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	err = tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return position, true, nil
}

func (r *Repository) readTaskUpdatedAtInTx(ctx context.Context, tx *sql.Tx, taskID string) (time.Time, error) {
	query := `SELECT updated_at FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	var updatedAt time.Time
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&updatedAt); err != nil {
		return time.Time{}, err
	}
	return updatedAt, nil
}

func (r *Repository) validateWorkflowChangeSourceInTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, workflowID, stepID string,
	source *models.WorkflowChangeSource,
) error {
	if source == nil || workflowID != source.WorkflowID || stepID != source.StepID {
		return repoerrors.ErrWorkflowChangeConflict
	}
	updatedAt, err := r.readTaskUpdatedAtInTx(ctx, tx, taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	if err != nil {
		return err
	}
	if !updatedAt.Equal(source.UpdatedAt) {
		return repoerrors.ErrWorkflowChangeConflict
	}
	return nil
}

// applyPreservedPositionInTx overwrites task.Position with the value read
// fresh inside this transaction when preservePosition is set, so a caller's
// task object read before the transaction began does not clobber a
// concurrent reorder or arrival's position with a stale one.
func (r *Repository) applyPreservedPositionInTx(ctx context.Context, tx *sql.Tx, task *models.Task, preservePosition bool) error {
	if !preservePosition {
		return nil
	}
	currentPosition, positionFound, err := r.readTaskPositionInTx(ctx, tx, task.ID)
	if err != nil {
		return err
	}
	if positionFound {
		task.Position = currentPosition
	}
	return nil
}

// buildTaskUpdateQuery builds updateTaskTx's UPDATE statement and the
// metadata payload it binds. protectDeferredLaunch strips deferred_launch
// from the payload regardless of which query shape below owns the write: a
// key absent from the patch document leaves the row's own current value in
// place for both merge mechanisms (json_patch/jsonb `||` in the
// title-pending branch below, and the explicit splice
// protectedTaskMetadataMergeExpression performs for the plain-replace
// branch), so a stale in-memory snapshot can never resurrect or clobber
// whatever the session ceiling's own CAS writers did to that key in the
// meantime.
func (r *Repository) buildTaskUpdateQuery(
	task *models.Task, metadata []byte, protectDeferredLaunch, preserveLockedMetadata, writeOverrides bool,
) (query string, finalMetadata []byte, workflowAgentOverrides interface{}, err error) {
	overridesSet := ""
	if writeOverrides {
		encodedWorkflowAgentOverrides, encodeErr := models.EncodeWorkflowAgentOverrides(task.WorkflowAgentOverrides)
		if encodeErr != nil {
			return "", nil, nil, encodeErr
		}
		if encodedWorkflowAgentOverrides != "" {
			workflowAgentOverrides = encodedWorkflowAgentOverrides
		}
		overridesSet = "workflow_agent_overrides = ?, "
	}
	metadataExpr := "?"
	if protectDeferredLaunch && !preserveLockedMetadata {
		stripped, marshalErr := stripProtectedTaskMetadata(metadata)
		if marshalErr != nil {
			return "", nil, nil, marshalErr
		}
		metadata = stripped
		if !models.IsAgentTitlePending(task.Metadata) {
			metadataExpr = protectedTaskMetadataMergeExpression(r.db.DriverName())
		}
	}
	updateQuery := fmt.Sprintf(`
		UPDATE tasks SET workspace_id = ?, workflow_id = ?, workflow_step_id = ?, %s title = ?, description = ?, state = ?, priority = ?, execution_grade = ?, position = ?, wip_admitted = ?, queued_for_step_id = ?, queued_at = ?, metadata = %s, parent_id = ?, updated_at = ?, origin = ?, project_id = ?, agent_project_id = ?, agent_project_tier = ?, agent_project_profile_id = ?, labels = ?, identifier = ?, assignee_user_id = ?
		WHERE id = ?
	`, overridesSet, metadataExpr)
	if models.IsAgentTitlePending(task.Metadata) {
		pending := agentTitlePendingPredicate(r.db.DriverName())
		metadataMerge := pendingTaskMetadataMergeExpression(r.db.DriverName())
		if preserveLockedMetadata {
			// Omitted metadata comes from this transaction's locked row. Merge
			// patch null deletion applies only to supplied metadata maps.
			metadataMerge = "?"
		}
		updateQuery = fmt.Sprintf(`
			UPDATE tasks SET workspace_id = ?, workflow_id = ?, workflow_step_id = ?, %s
				title = CASE WHEN %s THEN ? ELSE title END,
				description = ?, state = ?, priority = ?, execution_grade = ?, position = ?, wip_admitted = ?,
				queued_for_step_id = ?, queued_at = ?,
				metadata = %s,
				parent_id = ?, updated_at = ?, origin = ?, project_id = ?, agent_project_id = ?, agent_project_tier = ?, agent_project_profile_id = ?, labels = ?, identifier = ?, assignee_user_id = ?
			WHERE id = ?
		`, overridesSet, pending, metadataMerge)
	}
	return updateQuery, metadata, workflowAgentOverrides, nil
}

func nullableAgentProjectID(projectID string) interface{} {
	if projectID == "" {
		return nil
	}
	return projectID
}

// updateTaskTx writes the full task row. preservePosition, true for every
// caller except the one path that honors an explicit caller-supplied
// position (UpdateTaskWithExplicitPosition), overwrites task.Position with
// the value read fresh inside this transaction rather than the one already
// in the struct: a caller's task object was read before this transaction
// began, and by the time this write commits a concurrent reorder or arrival
// (AC-TASKS-KANBAN-TASK-REORDERING-001.28) may have moved the row to a
// different position that this write must not clobber. protectDeferredLaunch,
// set only by UpdateTaskPreservingDeferredLaunch, re-merges the row's own
// current deferred_launch value into the write so a stale in-memory snapshot
// can never resurrect or clobber a concurrent session-ceiling CAS write.
func (r *Repository) updateTaskTx(
	ctx context.Context,
	tx *sql.Tx,
	task *models.Task,
	expectedWorkflowID string,
	preservePosition, protectDeferredLaunch bool,
	workflowChangeSource *models.WorkflowChangeSource,
	admission *completion.Admission,
) (entryID string, markerEntryID int64, err error) {
	if err := r.managedDeletionBarrierTx(ctx, tx, task.ID); err != nil {
		return "", 0, err
	}
	fromWorkflowID, fromStepID, err := r.readAndValidateTaskUpdateSourceInTx(
		ctx, tx, task, expectedWorkflowID, preservePosition, workflowChangeSource,
	)
	if err != nil {
		return "", 0, err
	}
	current, err := r.readTaskCompletionMoveSourceTx(ctx, tx, task.ID, fromWorkflowID, fromStepID)
	if err != nil {
		return "", 0, err
	}
	if err := refuseMovedTaskSnapshot(&current, task); err != nil {
		return "", 0, err
	}
	if err := r.admitCompletionTx(ctx, tx, admission, task); err != nil {
		return "", 0, err
	}
	if supplied, _ := ctx.Value(taskFieldExecutionGradeSuppliedKey{}).(bool); !supplied {
		task.ExecutionGrade = current.ExecutionGrade
	}
	if err := r.guardTaskCompletionTransitionTx(ctx, tx, &current, task); err != nil {
		return "", 0, err
	}
	metadata, err := r.preserveTaskHierarchySnapshot(ctx, tx, task)
	if err != nil {
		return "", 0, err
	}
	metadata, err = r.preserveProtectedLiveMetadata(ctx, tx, task.ID, metadata)
	if err != nil {
		return "", 0, err
	}
	// Stamped after the transactional read/lock above, not before BeginTx: on
	// Postgres, readTaskStepInTx's FOR UPDATE blocks until this transaction's
	// turn to touch the row, so the timestamp now reflects true serialization
	// order. Stamping it earlier let two concurrent movers commit out of
	// timestamp order relative to their actual commit order, which broke the
	// (occurred_at, id) chain invariant under real concurrent load — SQLite's
	// single-writer connection pool serializes callers regardless, so this
	// was invisible until exercised against Postgres with real concurrency.
	task.UpdatedAt = r.nowUTC()

	preserveLockedMetadata, _ := ctx.Value(taskFieldMetadataOmittedKey{}).(bool)
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, task.ID)
	if err != nil {
		return "", 0, err
	}
	writeOverrides := workflowChangeSource != nil || workflowStepChoiceEditFromContext(ctx) != nil
	updateQuery, metadata, workflowAgentOverrides, err := r.buildTaskUpdateQuery(task, metadata, protectDeferredLaunch, preserveLockedMetadata, writeOverrides)
	if err != nil {
		return "", 0, err
	}
	args := []interface{}{task.WorkspaceID, task.WorkflowID, task.WorkflowStepID}
	if writeOverrides {
		args = append(args, workflowAgentOverrides)
	}
	args = append(args, task.Title, task.Description, task.State, task.Priority, task.ExecutionGrade, task.Position, dialect.BoolToInt(task.WIPAdmitted), task.QueuedForStepID, task.QueuedAt, string(metadata), task.ParentID, task.UpdatedAt, task.Origin, task.ProjectID, nullableAgentProjectID(task.AgentProjectID), task.AgentProjectTier, task.AgentProjectProfileID, task.Labels, task.Identifier, task.AssigneeUserID, task.ID)
	if workflowChangeSource != nil {
		updateQuery += ` AND workflow_id = ? AND workflow_step_id = ? AND updated_at = ?`
		args = append(args, workflowChangeSource.WorkflowID, workflowChangeSource.StepID, workflowChangeSource.UpdatedAt)
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(updateQuery), args...)
	if err != nil {
		return "", 0, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		if workflowChangeSource != nil {
			return "", 0, repoerrors.ErrWorkflowChangeConflict
		}
		return "", 0, fmt.Errorf("%w: %s", ErrTaskNotFound, task.ID)
	}

	if err := recordClosure(); err != nil {
		return "", 0, err
	}

	transitionID, err := r.recordStepTransition(ctx, tx, stepTransitionInput{
		taskID:             task.ID,
		fromWorkflowID:     fromWorkflowID,
		fromWorkflowStepID: fromStepID,
		toWorkflowID:       task.WorkflowID,
		toWorkflowStepID:   task.WorkflowStepID,
		occurredAt:         task.UpdatedAt,
	})
	if err != nil {
		return "", 0, err
	}
	task.WorkflowStepTransitionID = transitionID
	entryID = formatEntryID(transitionID)
	if holder, ok := stepentry.ResultHolderFromContext(ctx); ok {
		holder.TransitionID = transitionID
	}
	if transitionID != 0 {
		task.FromWorkflowID = fromWorkflowID
		task.FromStepID = fromStepID
	} else {
		task.FromWorkflowID = ""
		task.FromStepID = ""
	}

	// Both sides kept. pr-2907's allocateStepEntryIfPending is a write with its
	// own concern; #3043's entryID is a pure format of transitionID (line above),
	// so neither subsumes the other and dropping either loses real behaviour.
	markerEntryID, err = r.allocateStepEntryIfPending(ctx, tx, task.ID, task.UpdatedAt)
	if err != nil {
		return "", 0, err
	}

	if err := syncRunnerInTx(ctx, tx, r.db.Rebind, task.WorkflowStepID, task.ID, task.AssigneeAgentProfileID); err != nil {
		return "", 0, err
	}
	return entryID, markerEntryID, nil
}

func (r *Repository) readAndValidateTaskUpdateSourceInTx(
	ctx context.Context,
	tx *sql.Tx,
	task *models.Task,
	expectedWorkflowID string,
	preservePosition bool,
	workflowChangeSource *models.WorkflowChangeSource,
) (string, string, error) {
	fromWorkflowID, fromStepID, found, err := r.readTaskStepInTx(ctx, tx, task.ID)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", fmt.Errorf("%w: %s", ErrTaskNotFound, task.ID)
	}
	if err := r.applyPreservedPositionInTx(ctx, tx, task, preservePosition); err != nil {
		return "", "", err
	}
	if expectedWorkflowID != "" && fromWorkflowID != expectedWorkflowID {
		return "", "", fmt.Errorf("%w: expected %q, task is now in %q",
			ErrWorkflowResolutionConflict, expectedWorkflowID, fromWorkflowID)
	}
	if workflowChangeSource != nil {
		if err := r.validateWorkflowChangeSourceInTx(ctx, tx, task.ID, fromWorkflowID, fromStepID, workflowChangeSource); err != nil {
			return "", "", err
		}
	}
	return fromWorkflowID, fromStepID, nil
}

// UpdateTaskWithWorkflowStepAdmission atomically moves a task into a workflow
// step. A limited full target stores the task in that destination as queued;
// it never rejects the move for WIP capacity. sourceStepID is the step the
// task is leaving ("" when there is none, e.g. this task's first placement);
// see updateTaskWithWorkflowStepAdmission for why it must be locked too.
func (r *Repository) UpdateTaskWithWorkflowStepAdmission(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
) (bool, error) {
	admitted, _, err := r.updateTaskWithWorkflowStepAdmission(ctx, task, sourceStepID, targetStepID, limit, nil, false, "", "", nil, nil, nil, false, nil)
	return admitted, err
}

// UpdateTaskWithWorkflowStepAdmissionReportingApplied is the automatic-
// transition variant of UpdateTaskWithWorkflowStepAdmission. It reports the
// transition's applied state so the orchestrator can stop destination effects
// when admission refused the write, and it guards the commit with the state
// observed on the caller's snapshot.
//
// A later business-state write owns the row: when the locked current state is
// BLOCKED, or no longer matches the caller's observed state, admission returns
// admitted=false, applied=false and leaves the task row untouched.
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionReportingApplied(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
) (admitted, applied bool, err error) {
	return r.updateTaskWithWorkflowStepAdmission(ctx, task, sourceStepID, targetStepID, limit, nil, false, "", "", nil, nil, nil, true, nil)
}

// UpdateTaskWithWorkflowStepAdmissionAndEffect atomically moves a task into a
// workflow step and records the durable delivery effect key. A repeated effect
// returns admitted=false, applied=false without rewriting the task row.
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionAndEffect(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	effect *models.AgentDeliveryEffect,
) (admitted, applied bool, err error) {
	if effect == nil || effect.EffectKey == "" {
		return false, false, fmt.Errorf("effect key is required")
	}
	if effect.CreatedAt.IsZero() {
		effect.CreatedAt = r.nowUTC()
	}
	return r.updateTaskWithWorkflowStepAdmission(
		ctx, task, sourceStepID, targetStepID, limit, nil, false, "", "", nil, nil, effect, true, nil,
	)
}

// UpdateTaskWithWorkflowStepAdmissionAndState is the manual-move variant of
// UpdateTaskWithWorkflowStepAdmission. It keeps the destination admission,
// the state that applies after admission, and the queued source-exit marker
// in one transaction so a later full-row update cannot strand the move.
//
// expectedWorkflowID, when non-empty, is rechecked atomically inside this
// transaction (see updateTaskTx) immediately before the row is written,
// closing the step-changed half of the plugin-move TOCTOU window — see
// UpdateTaskIfWorkflowMatches for the same-step half. Pass "" for callers that
// do not carry a pre-resolved expected workflow (e.g. queue promotion/pull).
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionAndState(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedWorkflowID string,
) (bool, error) {
	admitted, _, err := r.updateTaskWithWorkflowStepAdmission(
		ctx, task, sourceStepID, targetStepID, limit, admittedState, queueExitPending, "", expectedWorkflowID, nil, nil, nil, false, nil,
	)
	return admitted, err
}

// UpdateTaskWithWorkflowStepAdmissionAndStateWithCompletionAdmission applies
// one trusted human admission to a manually initiated cross-step move.
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionAndStateWithCompletionAdmission(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedWorkflowID string,
	admission *completion.Admission,
) (bool, error) {
	admitted, _, err := r.updateTaskWithWorkflowStepAdmission(
		ctx, task, sourceStepID, targetStepID, limit, admittedState, queueExitPending,
		"", expectedWorkflowID, nil, nil, nil, false, admission,
	)
	return admitted, err
}

// UpdateTaskWithWorkflowStepAdmissionAndStateIfAtStep is the compare-and-swap
// form of a cross-step move: the transition commits only while the task's
// persisted workflow_step_id still equals expectedStepID inside the write
// transaction. applied=false means the task left that step first and the task
// row is untouched. The optional admission carries a trusted human completion.
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionAndStateIfAtStep(
	ctx context.Context,
	task *models.Task,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedStepID string,
	expectedWorkflowID string,
	admission *completion.Admission,
) (admitted bool, applied bool, err error) {
	// The caller-built task carries this move's own lifecycle fields, so the
	// strict source check must not rebase it from the stored row the way the
	// expectedStepID transition path does.
	return r.updateTaskWithWorkflowStepAdmissionExactInner(
		ctx, task, expectedStepID, targetStepID, limit, admittedState, queueExitPending,
		"", expectedWorkflowID, nil, nil, nil, nil, nil, false, admission, true,
	)
}

// UpdateTaskWithWorkflowStepAdmissionExact couples exact operation identity,
// resource-version fencing, WIP admission, and the workflow transition commit.
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionExact(
	ctx context.Context,
	task *models.Task,
	sourceStepID, targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedWorkflowID string,
	workspaceID, expectedResourceVersion, operationID, payloadDigest string,
	claimFences ...models.TaskManagementClaimFence,
) (admitted, alreadyApplied bool, err error) {
	if task == nil || task.ID == "" || workspaceID == "" || expectedResourceVersion == "" || operationID == "" || payloadDigest == "" {
		return false, false, errors.New("exact task move identity is incomplete")
	}
	if task.WorkspaceID != workspaceID {
		return false, false, repoerrors.ErrTaskVersionConflict
	}
	if _, err := time.Parse(time.RFC3339Nano, expectedResourceVersion); err != nil {
		return false, false, fmt.Errorf("invalid expected task resource version: %w", err)
	}
	if len(claimFences) > 1 {
		return false, false, errors.New("exact task move accepts one management claim fence")
	}
	fence := models.TaskManagementClaimFence{}
	if len(claimFences) == 1 {
		fence = claimFences[0]
	}
	if task.Metadata == nil {
		task.Metadata = map[string]interface{}{}
	}
	alreadyApplied = false
	currentSourceStepID := sourceStepID
	for attempt := 0; attempt < admissionSourceRetryLimit; attempt++ {
		attemptCtx, unlock := r.withStepArrivalLocks(ctx, targetStepID, currentSourceStepID)
		admitted, _, err = r.updateTaskWithWorkflowStepAdmissionAttempt(
			attemptCtx, task, currentSourceStepID, targetStepID, limit, admittedState,
			queueExitPending, "", expectedWorkflowID, nil, nil,
			&exactTaskMoveOperation{workspaceID: workspaceID, expectedVersion: expectedResourceVersion, operationID: operationID, payloadDigest: payloadDigest, claimFence: fence},
			&alreadyApplied,
			nil,
			false,
			nil,
		)
		unlock()
		var changed *admissionSourceChangedError
		if !errors.As(err, &changed) {
			return admitted, alreadyApplied, err
		}
		currentSourceStepID = changed.stepID
	}
	return false, false, fmt.Errorf("task source step kept changing after %d attempts", admissionSourceRetryLimit)
}

// UpdateTaskWithWorkflowChangeAdmissionAndState writes a change-workflow
// transition only while the persisted source identity and version still match.
func (r *Repository) UpdateTaskWithWorkflowChangeAdmissionAndState(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	source *models.WorkflowChangeSource,
	admission *completion.Admission,
) (bool, error) {
	if source == nil {
		return false, fmt.Errorf("workflow change source guard is required")
	}
	admitted, _, err := r.updateTaskWithWorkflowStepAdmission(
		ctx, task, sourceStepID, targetStepID, limit, admittedState, queueExitPending, "", "", nil, source, nil, false, admission,
	)
	return admitted, err
}

// UpdateTaskWithWorkflowStepAdmissionIfAtStep is the AC-46/48 compare-and-swap
// variant used by the workflow engine's guarded-transition re-evaluation
// apply path (see engine.TransitionStore.ApplyTransitionIfAtStep). The move
// is applied only if the task's persisted workflow_step_id still equals
// expectedStepID when read inside this transaction, after the workspace row
// lock — so on PostgreSQL a concurrent admission for the same workspace
// cannot race between the check and the write. applied=false means the
// precondition failed (the task already left expectedStepID by the time this
// ran) and is not an error; the task row is left untouched.
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionIfAtStep(
	ctx context.Context,
	task *models.Task,
	expectedStepID string,
	targetStepID string,
	limit int,
) (applied bool, err error) {
	// expectedStepID doubles as the source step to lock: it is, by
	// construction, the step this task is expected to currently occupy.
	_, applied, err = r.updateTaskWithWorkflowStepAdmission(ctx, task, expectedStepID, targetStepID, limit, nil, false, expectedStepID, "", nil, nil, nil, true, nil)
	return applied, err
}

// UpdateTaskWithWorkflowStepAdmissionIfAtStepAndEffect is the guarded
// transition variant that records a durable delivery effect in the same
// transaction as the compare-and-swap task move.
func (r *Repository) UpdateTaskWithWorkflowStepAdmissionIfAtStepAndEffect(
	ctx context.Context,
	task *models.Task,
	expectedStepID, targetStepID string,
	limit int,
	effect *models.AgentDeliveryEffect,
) (applied bool, err error) {
	if effect == nil || effect.EffectKey == "" {
		return false, fmt.Errorf("effect key is required")
	}
	if effect.CreatedAt.IsZero() {
		effect.CreatedAt = r.nowUTC()
	}
	_, applied, err = r.updateTaskWithWorkflowStepAdmission(
		ctx, task, expectedStepID, targetStepID, limit, nil, false, expectedStepID, "", nil, nil, effect, true, nil,
	)
	return applied, err
}

func (r *Repository) UpdateTaskWithWorkflowStepAdmissionForDeferredMove(
	ctx context.Context,
	task *models.Task,
	expectedStepID, targetStepID string,
	limit int,
	record messagequeue.PendingMoveRecord,
) (admitted, applied bool, err error) {
	// expectedStepID doubles as the source step to lock: it is, by
	// construction, the step this task is expected to currently occupy.
	return r.updateTaskWithWorkflowStepAdmission(
		ctx, task, expectedStepID, targetStepID, limit, nil, false, expectedStepID, "", &record, nil, nil, false, nil,
	)
}

func (r *Repository) MarkDeferredMoveAppliedForSession(
	ctx context.Context,
	taskID, moveID string,
	record messagequeue.PendingMoveRecord,
) (bool, error) {
	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{taskID}); err != nil {
		return false, err
	}
	if err := r.lockTaskUpdateSteps(ctx, tx, &models.Task{ID: taskID}); err != nil {
		return false, err
	}
	if err := r.validateDeferredMoveGuardTx(ctx, tx, record); err != nil {
		return false, err
	}
	if _, _, found, err := r.readTaskStepInTx(ctx, tx, taskID); err != nil {
		return false, err
	} else if !found {
		return false, sql.ErrNoRows
	}
	task, err := r.scanSingleTask(tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT `+taskSelectColumns("t")+` FROM tasks t WHERE t.id = ?`), taskID))
	if err != nil {
		return false, err
	}
	if task.Metadata == nil {
		task.Metadata = map[string]interface{}{}
	}
	applied, _ := task.Metadata[models.MetaKeyAppliedDeferredMoves].(map[string]interface{})
	if _, exists := applied[moveID]; exists {
		return false, nil
	}
	if applied == nil {
		applied = map[string]interface{}{}
	}
	applied[moveID] = true
	task.Metadata[models.MetaKeyAppliedDeferredMoves] = applied
	task.UpdatedAt = time.Now().UTC()
	_, err = json.Marshal(task.Metadata)
	if err != nil {
		return false, err
	}
	if _, _, err := r.updateTaskTx(ctx, tx, task, "", true, false, nil, nil); err != nil {
		return false, err
	}
	if err := r.deleteDeferredMoveGuardTx(ctx, tx, record); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) validateDeferredMoveGuardTx(
	ctx context.Context,
	tx *sql.Tx,
	record messagequeue.PendingMoveRecord,
) error {
	move := record.Move
	if record.SessionID == "" || move.SessionIncarnationID == "" || move.TaskID == "" {
		return messagequeue.ErrSessionIdentityMismatch
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queue_session_locks (session_id) VALUES (?)
		ON CONFLICT(session_id) DO UPDATE SET session_id = excluded.session_id
	`), record.SessionID); err != nil {
		return fmt.Errorf("lock deferred move session: %w", err)
	}
	var matched int
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COUNT(*)
		  FROM task_sessions s
		  JOIN pending_moves p ON p.session_id = s.id
		 WHERE s.id = ? AND s.task_id = ? AND s.queue_incarnation_id = ?
		   AND p.move_id = ? AND p.session_incarnation_id = ?
		   AND p.task_id = ? AND p.workflow_id = ? AND p.workflow_step_id = ?
		   AND p.step_position = ? AND p.queued_at = ?
		   AND p.actor = ? AND p.sender_session_id = ?
	`), record.SessionID, move.TaskID, move.SessionIncarnationID,
		move.MoveID, move.SessionIncarnationID, move.TaskID, move.WorkflowID,
		move.WorkflowStepID, move.Position, move.QueuedAt, move.Actor, move.SenderSessionID,
	).Scan(&matched)
	if err != nil {
		return fmt.Errorf("validate deferred move identity: %w", err)
	}
	if matched != 1 {
		return messagequeue.ErrSessionIdentityMismatch
	}
	return nil
}

func (r *Repository) deleteDeferredMoveGuardTx(
	ctx context.Context,
	tx *sql.Tx,
	record messagequeue.PendingMoveRecord,
) error {
	move := record.Move
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM pending_moves
		 WHERE session_id = ? AND move_id = ? AND session_incarnation_id = ?
		   AND task_id = ? AND workflow_id = ? AND workflow_step_id = ?
		   AND step_position = ? AND queued_at = ?
		   AND actor = ? AND sender_session_id = ?
	`), record.SessionID, move.MoveID, move.SessionIncarnationID, move.TaskID,
		move.WorkflowID, move.WorkflowStepID, move.Position, move.QueuedAt,
		move.Actor, move.SenderSessionID,
	)
	if err != nil {
		return fmt.Errorf("consume deferred move: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return messagequeue.ErrSessionIdentityMismatch
	}
	return nil
}

// rebaseTaskForStepAdmissionCAS applies the AC-46/48 compare-and-swap
// precondition for the CAS-guarded admission path: it reads the task's
// current step inside the transaction, after the workspace lock, via
// readTaskStepInTx so the read also takes its row-level FOR UPDATE lock on
// PostgreSQL. The workspace lock alone only serializes this method against
// other callers that take it (other admission calls); a plain writer like
// UpdateTask never takes the workspace lock and instead relies on that same
// FOR UPDATE lock via readTaskStepInTx, so a bare (lockless) SELECT here
// could read a stale expectedStepID, let UpdateTask commit a concurrent
// move, and then have this transaction's own write below overwrite it — a
// lost update. Taking the same row lock here blocks that writer until this
// transaction commits or rolls back, closing the race.
//
// This CAS path also reloads and rebases the full row (instead of writing
// the caller's snapshot) into task. The CAS caller (the workflow engine's
// guarded re-evaluation) can hold a task snapshot loaded well before this
// write — long enough for an unrelated concurrent edit (title, other
// metadata keys) to land in between. Writing that stale snapshot would
// silently clobber the concurrent edit. Only the fields this operation owns
// (workflow id, the deferred-moves metadata sub-map) are carried forward
// from the caller's request. Completion guards also preserve their owned handoff
// carry update or removal; everything else comes from the fresh row.
//
// The unconditional (expectedStepID == "") callers — manual/bulk/feeder
// moves — must NOT call this: their caller-built `task` already carries
// this operation's own field changes (Position, move-lifecycle metadata,
// …) that have no other source of truth, so rebasing from a fresh row would
// drop them instead of protecting them.
//
// Returns applied=false, err=nil when the CAS precondition fails (the task
// already left expectedStepID) — that is a lost race, not an error.
func (r *Repository) rebaseTaskForStepAdmissionCAS(
	ctx context.Context,
	tx *sql.Tx,
	task *models.Task,
	expectedStepID string,
	now time.Time,
) (applied bool, err error) {
	requestedWorkflowID := task.WorkflowID
	requestedAppliedMoves := map[string]interface{}{}
	if appliedMoves, ok := task.Metadata[models.MetaKeyAppliedDeferredMoves].(map[string]interface{}); ok {
		for moveID, value := range appliedMoves {
			requestedAppliedMoves[moveID] = value
		}
	}

	_, currentStepID, found, err := r.readTaskStepInTx(ctx, tx, task.ID)
	if err != nil {
		return false, fmt.Errorf("read task step for admission CAS check: %w", err)
	}
	if !found {
		return false, fmt.Errorf("%w: %s", ErrTaskNotFound, task.ID)
	}
	if currentStepID != expectedStepID {
		return false, nil
	}
	if matches, err := r.taskStepTransitionGuardMatches(ctx, tx, task.ID, expectedStepID); !matches {
		return false, err
	}
	if matches, err := r.workflowSessionOwnerGuardMatchesTx(ctx, tx, task.ID, expectedStepID); !matches {
		return false, err
	}
	currentTask, err := r.scanSingleTask(tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT `+taskSelectColumns("t")+` FROM tasks t WHERE t.id = ?`), task.ID))
	if err != nil {
		return false, fmt.Errorf("reload task for admission CAS rebase: %w", err)
	}
	if requestedWorkflowID == "" {
		requestedWorkflowID = currentTask.WorkflowID
	}
	rebaseCompletionHandoff(ctx, task, currentTask, expectedStepID)
	*task = *currentTask
	if requestedWorkflowID != "" {
		task.WorkflowID = requestedWorkflowID
	}
	if task.Metadata == nil {
		task.Metadata = map[string]interface{}{}
	}
	if len(requestedAppliedMoves) > 0 {
		currentAppliedMoves := map[string]interface{}{}
		if existing, ok := task.Metadata[models.MetaKeyAppliedDeferredMoves].(map[string]interface{}); ok {
			for moveID, value := range existing {
				currentAppliedMoves[moveID] = value
			}
		}
		for moveID, value := range requestedAppliedMoves {
			currentAppliedMoves[moveID] = value
		}
		task.Metadata[models.MetaKeyAppliedDeferredMoves] = currentAppliedMoves
	}
	task.UpdatedAt = now
	return true, nil
}

// The task row lock remains held while checking its immutable arrival identity.
func (r *Repository) taskStepTransitionGuardMatches(ctx context.Context, tx *sql.Tx, taskID, stepID string) (bool, error) {
	expected, guarded := models.WorkflowStepTransitionGuardFromContext(ctx, taskID, stepID)
	if !guarded {
		return true, nil
	}
	latest, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	if err != nil {
		return false, fmt.Errorf("read task arrival for admission CAS check: %w", err)
	}
	return latest == expected, nil
}

// Inner descriptor keys for the one-shot MetaKeyWorkflowMovePending marker.
const (
	pendingMoveFromStepIDKey = "from_step_id"
	pendingMoveIDKey         = "move_id"
	pendingMoveOptionsKey    = "options"
)

const admissionSourceRetryLimit = 8

type admissionSourceChangedError struct {
	stepID string
}

func (e *admissionSourceChangedError) Error() string {
	if e.stepID == "" {
		return "task source step changed"
	}
	return fmt.Sprintf("task source step changed to %s", e.stepID)
}

func (r *Repository) updateTaskWithWorkflowStepAdmission(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedStepID string,
	expectedWorkflowID string,
	deferredMove *messagequeue.PendingMoveRecord,
	workflowChangeSource *models.WorkflowChangeSource,
	effect *models.AgentDeliveryEffect,
	guardBusinessState bool,
	admission *completion.Admission,
) (admitted bool, applied bool, err error) {
	return r.updateTaskWithWorkflowStepAdmissionExactInner(ctx, task, sourceStepID, targetStepID, limit, admittedState, queueExitPending,
		expectedStepID, expectedWorkflowID, deferredMove, workflowChangeSource, nil, nil, effect, guardBusinessState, admission, false)
}

type exactTaskMoveOperation struct {
	workspaceID     string
	expectedVersion string
	operationID     string
	payloadDigest   string
	claimFence      models.TaskManagementClaimFence
}

func (r *Repository) updateTaskWithWorkflowStepAdmissionExactInner(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedStepID string,
	expectedWorkflowID string,
	deferredMove *messagequeue.PendingMoveRecord,
	workflowChangeSource *models.WorkflowChangeSource,
	exactOperation *exactTaskMoveOperation,
	alreadyApplied *bool,
	effect *models.AgentDeliveryEffect,
	guardBusinessState bool,
	admission *completion.Admission,
	strictSource bool,
) (admitted bool, applied bool, err error) {
	currentSourceStepID := sourceStepID
	for attempt := 0; attempt < admissionSourceRetryLimit; attempt++ {
		attemptCtx, unlock := r.withStepArrivalLocks(ctx, targetStepID, currentSourceStepID)
		admitted, applied, err = r.updateTaskWithWorkflowStepAdmissionAttempt(
			attemptCtx,
			task,
			currentSourceStepID,
			targetStepID,
			limit,
			admittedState,
			queueExitPending,
			expectedStepID,
			expectedWorkflowID,
			deferredMove,
			workflowChangeSource,
			exactOperation,
			alreadyApplied,
			effect,
			guardBusinessState,
			admission,
		)
		unlock()

		var changed *admissionSourceChangedError
		if !errors.As(err, &changed) {
			return admitted, applied, err
		}
		if workflowChangeSource != nil {
			return false, false, repoerrors.ErrWorkflowChangeConflict
		}
		if expectedStepID != "" || strictSource {
			// CAS callers preserve their existing applied=false contract when
			// the task has left the expected step. They must not retry against
			// the new step and turn a stale transition into a new one.
			return false, false, nil
		}
		currentSourceStepID = changed.stepID
	}
	return false, false, fmt.Errorf("task source step kept changing after %d attempts", admissionSourceRetryLimit)
}

//nolint:cyclop,funlen,gocognit,nestif // Admission and rollback remain inside the task update transaction.
func (r *Repository) updateTaskWithWorkflowStepAdmissionAttempt(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedStepID string,
	expectedWorkflowID string,
	deferredMove *messagequeue.PendingMoveRecord,
	workflowChangeSource *models.WorkflowChangeSource,
	exactOperation *exactTaskMoveOperation,
	alreadyApplied *bool,
	effect *models.AgentDeliveryEffect,
	guardBusinessState bool,
	admission *completion.Admission,
) (admitted bool, applied bool, err error) {
	now := time.Now().UTC()
	task.UpdatedAt = now
	if task.Metadata == nil {
		task.Metadata = map[string]interface{}{}
	}

	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{task.ID}); err != nil {
		return false, false, err
	}

	if exactOperation != nil {
		var storedWorkspaceID, storedTaskID, storedDigest, resultVersion string
		replayErr := tx.QueryRowContext(ctx, r.db.Rebind(`
			SELECT workspace_id, task_id, payload_digest, result_resource_version
			FROM exact_task_command_operations WHERE operation_id = ?
		`), exactOperation.operationID).Scan(&storedWorkspaceID, &storedTaskID, &storedDigest, &resultVersion)
		if replayErr == nil {
			if storedWorkspaceID != exactOperation.workspaceID || storedTaskID != task.ID || storedDigest != exactOperation.payloadDigest {
				return false, false, repoerrors.ErrTaskOperationConflict
			}
			task.UpdatedAt, replayErr = time.Parse(time.RFC3339Nano, resultVersion)
			if replayErr != nil {
				return false, false, fmt.Errorf("stored exact task move version is invalid: %w", replayErr)
			}
			if err := tx.Commit(); err != nil {
				return false, false, err
			}
			if alreadyApplied != nil {
				*alreadyApplied = true
			}
			return false, true, nil
		}
		if !errors.Is(replayErr, sql.ErrNoRows) {
			return false, false, replayErr
		}
	}

	// Workspace row before workflow-step lock, matching createTask and the
	// workspace cascade: the update path must not hold a step lock while the
	// cascade holds the workspace and waits for that step (Postgres
	// deadlock). The task's workspace is read from its row so the caller's
	// model cannot bypass the ordering.
	var workspaceID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), task.ID).Scan(&workspaceID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Preserve the ErrTaskNotFound sentinel callers relied on before
			// the workspace read was introduced (a task deleted concurrently
			// with a move is reachable).
			return false, false, fmt.Errorf("%w: %s", ErrTaskNotFound, task.ID)
		}
		return false, false, fmt.Errorf("read task workspace for admission: %w", err)
	}
	if err := r.lockWorkspaceRowStdTx(ctx, tx, workspaceID); err != nil {
		return false, false, err
	}
	if deferredMove != nil {
		if err := r.validateDeferredMoveGuardTx(ctx, tx, *deferredMove); err != nil {
			return false, false, err
		}
	}
	if edit := workflowStepChoiceEditFromContext(ctx); edit != nil {
		if err := r.lockWorkflowRowForChoiceTx(ctx, tx, edit.WorkflowID); err != nil {
			return false, false, err
		}
	}
	if err := r.lockWorkflowStepsForAdmission(ctx, tx, targetStepID, sourceStepID); err != nil {
		return false, false, err
	}

	// The caller's sourceStepID came from an earlier task snapshot. Confirm it
	// after the target and supplied source locks are held. A mismatch releases
	// the whole transaction, and the outer loop retries with the task's real
	// source so it acquires the complete sorted lock set before assigning an
	// arrival position. This closes the single-move TOCTOU window without
	// acquiring a newly discovered source beneath an already-held lock.
	actualWorkflowID, actualSourceStepID, found, err := r.readTaskStepInTx(ctx, tx, task.ID)
	if err != nil {
		return false, false, err
	}
	if !found {
		return false, false, fmt.Errorf("%w: %s", ErrTaskNotFound, task.ID)
	}
	if actualSourceStepID != sourceStepID {
		if workflowChangeSource != nil {
			return false, false, repoerrors.ErrWorkflowChangeConflict
		}
		return false, false, &admissionSourceChangedError{stepID: actualSourceStepID}
	}
	// A completion-owned move may commit only while the accepted signal still
	// owns the pending bag for this exact entry. The bag is read under the task
	// lock that also serializes signal replacement.
	if matches, err := r.stepCompletionSignalMatchesGuardTx(ctx, tx, task.ID, actualSourceStepID); err != nil {
		return false, false, err
	} else if !matches {
		return false, false, nil
	}
	// A later move may have left and returned to the same source step: the step
	// id still matches, but the transition ledger advanced. Compare the ledger id
	// the deferred move captured when it was requested, so a move superseded by a
	// later move is not applied against the returned-to step. A legacy row
	// (FromTransitionID 0) skips this guard and keeps its behavior.
	if deferredMove != nil && deferredMove.Move.FromTransitionID != 0 {
		latestTransitionID, ledgerErr := r.getLatestTaskStepTransitionIDTx(ctx, tx, task.ID)
		if ledgerErr != nil {
			return false, false, ledgerErr
		}
		if latestTransitionID != deferredMove.Move.FromTransitionID {
			return false, false, &admissionSourceChangedError{stepID: actualSourceStepID}
		}
	}
	// The automatic transition's business precondition is the locked current
	// state. A BLOCKED task is owned by the decision that set it, and a state
	// that no longer matches the caller's snapshot means another writer
	// committed a newer outcome after this transition was decided. Either way
	// the move is not applied: report it as a lost comparison, not an error,
	// and leave the row, any delivery effect, and the destination untouched.
	if guardBusinessState {
		currentState, err := r.readTaskStateInTx(ctx, tx, task.ID)
		if err != nil {
			return false, false, err
		}
		if currentState == v1.TaskStateBlocked {
			return false, false, nil
		}
		if task.State != "" && currentState != task.State {
			return false, false, nil
		}
	}
	if exactOperation != nil {
		currentVersion, err := r.readTaskUpdatedAtInTx(ctx, tx, task.ID)
		if err != nil {
			return false, false, err
		}
		expectedVersion, err := time.Parse(time.RFC3339Nano, exactOperation.expectedVersion)
		if err != nil {
			return false, false, fmt.Errorf("invalid expected task move version: %w", err)
		}
		if workspaceID != exactOperation.workspaceID || !currentVersion.Equal(expectedVersion) {
			return false, false, repoerrors.ErrTaskVersionConflict
		}
		lockResult, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE tasks SET updated_at = updated_at
			WHERE id = ? AND workspace_id = ? AND updated_at = ?
		`), task.ID, exactOperation.workspaceID, currentVersion)
		if err != nil {
			return false, false, err
		}
		if affected, err := lockResult.RowsAffected(); err != nil || affected != 1 {
			if err != nil {
				return false, false, err
			}
			return false, false, repoerrors.ErrTaskVersionConflict
		}
		if err := r.checkTaskManagementClaimFence(ctx, tx, task.ID, exactOperation.claimFence); err != nil {
			return false, false, err
		}
	}
	if workflowChangeSource != nil {
		if err := r.validateWorkflowChangeSourceInTx(ctx, tx, task.ID, actualWorkflowID, actualSourceStepID, workflowChangeSource); err != nil {
			return false, false, err
		}
	}

	// AC-46/48 compare-and-swap precondition, only for CAS callers (see
	// rebaseTaskForStepAdmissionCAS for the full rationale). A mismatch means
	// the task already left expectedStepID (lost the race) — that is
	// reported as applied=false, not an error, and the transaction is rolled
	// back untouched.
	if expectedStepID != "" {
		casApplied, err := r.rebaseTaskForStepAdmissionCAS(ctx, tx, task, expectedStepID, now)
		if err != nil {
			return false, false, err
		}
		if !casApplied {
			return false, false, nil
		}
	}
	if guardBusinessState {
		completionMatches, err := r.workflowCompletionProofMatchesTx(ctx, tx, task.ID, actualWorkflowID, actualSourceStepID)
		if err != nil {
			return false, false, err
		}
		if !completionMatches {
			return false, false, nil
		}
	}
	if effect != nil {
		if effect.WorkflowStepID != "" || effect.WorkflowPolicyUpdatedAt != nil {
			policyMatches, err := r.workflowPolicyMatchesTx(ctx, tx, actualWorkflowID, actualSourceStepID, effect)
			if err != nil {
				return false, false, err
			}
			if !policyMatches {
				return false, false, nil
			}
		}
		if effect.TaskID != "" && effect.SessionID != "" && effect.IncarnationID != "" &&
			effect.HarnessGeneration > 0 && effect.SubmissionID != "" && effect.StreamID != "" && effect.Sequence > 0 {
			if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), effect.SessionID); err != nil {
				return false, false, err
			}
			if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{effect.SessionID}, []string{effect.StreamID}); err != nil {
				return false, false, err
			}
			terminalMatches, err := r.agentDeliveryWorkflowTerminalMatchesTx(ctx, tx, effect)
			if err != nil {
				return false, false, err
			}
			if !terminalMatches {
				return false, false, nil
			}
		}
		inserted, err := insertDeliveryEffectTx(ctx, tx, r.db.Rebind, effect)
		if err != nil {
			return false, false, err
		}
		if !inserted {
			return false, false, nil
		}
	}

	if err := r.applyWorkflowStepChoiceEditTx(ctx, tx, task, actualWorkflowID, actualSourceStepID, targetStepID); err != nil {
		return false, false, err
	}
	// updateTaskWithWorkflowStepAdmission is always an arrival: every caller
	// (manual cross-step move, CAS-guarded plugin/engine transitions, and
	// feeder/same-step promotion's UpdateTaskWithWorkflowStepAdmission
	// fallback) admits into targetStepID from a different step, never a
	// same-step reorder — see updateMovedTaskSameStep, which writes through
	// plain UpdateTask instead. So the caller-supplied task.Position is
	// always overwritten here (REQ-TASKS-KANBAN-TASK-REORDERING-001.28).
	if err := r.assignArrivalPosition(ctx, tx, task, targetStepID); err != nil {
		return false, false, err
	}
	limit, err = r.refreshHumanAdmissionLimitTx(ctx, tx, task, limit, admission)
	if err != nil {
		return false, false, err
	}
	occupants, err := r.countAdmittedInTx(ctx, tx, targetStepID, task.ID)
	if err != nil {
		return false, false, err
	}
	admitted = task.IsEphemeral || limit <= 0 || occupants < limit
	if _, hasCompletionProof := models.WorkflowCompletionProofFromContext(ctx, task.ID, actualSourceStepID); hasCompletionProof && !admitted {
		return false, false, ErrWorkflowCompletionDestinationFull
	}
	task.WorkflowStepID = targetStepID
	if admitted {
		task.WIPAdmitted = !task.IsEphemeral
		task.QueuedForStepID = ""
		task.QueuedAt = nil
		if admittedState != nil {
			task.State = *admittedState
		} else if guardBusinessState && (actualWorkflowID != task.WorkflowID || actualSourceStepID != targetStepID) {
			if err := r.completeAutomaticStepEntryTx(ctx, tx, task); err != nil {
				return false, false, err
			}
		}
	} else {
		task.WIPAdmitted = false
		task.QueuedForStepID = targetStepID
		task.QueuedAt = &now
	}
	if queueExitPending {
		if admitted {
			delete(task.Metadata, models.MetaKeyQueuedMoveExitPending)
		} else {
			if _, exists := task.Metadata[models.MetaKeyQueuedMoveExitPending]; !exists {
				task.Metadata[models.MetaKeyQueuedMoveExitPending] = true
			}
		}
	}
	// A deferred move that cannot enter because the target is full has already
	// consumed its pending-move row in this transaction. Keep its one-shot
	// options on the queued task before the task update and pending-row delete
	// commit, so promotion cannot observe the destination without its options.
	if deferredMove != nil && !admitted && deferredMove.Move.EntryOptions != nil {
		encoded, err := workflowmove.EncodeEntryOptionsJSON(deferredMove.Move.EntryOptions)
		if err != nil {
			return false, false, fmt.Errorf("encode deferred workflow move options: %w", err)
		}
		task.Metadata[models.MetaKeyWorkflowMovePending] = map[string]interface{}{
			pendingMoveFromStepIDKey: expectedStepID,
			pendingMoveIDKey:         deferredMove.Move.MoveID,
			pendingMoveOptionsKey:    string(encoded),
		}
	}
	if exactOperation != nil && !admitted {
		task.Metadata[models.MetaKeyTaskManagementDeferredFence] = map[string]interface{}{
			"installation_id": exactOperation.claimFence.InstallationID,
			"instance_key":    exactOperation.claimFence.InstanceKey,
			"generation":      exactOperation.claimFence.Generation,
		}
	} else {
		delete(task.Metadata, models.MetaKeyTaskManagementDeferredFence)
	}
	entryID, markerEntryID, err := r.updateTaskTx(ctx, tx, task, expectedWorkflowID, false, false, workflowChangeSource, admission)
	if err != nil {
		return false, false, err
	}
	// Commit proof for the exact accepted signal with the move. A missing
	// receipt rolls the move back so the signal stays retryable instead of
	// leaving an untraceable transition.
	if err := r.recordStepCompletionProofTx(ctx, tx, task.ID, actualSourceStepID, task, admitted); err != nil {
		return false, false, err
	}
	if err := r.recordWorkflowCompletionProofTx(ctx, tx, task.ID, actualSourceStepID, task.WorkflowStepTransitionID); err != nil {
		return false, false, err
	}
	if exactOperation != nil {
		resultVersion := task.UpdatedAt.UTC().Format(time.RFC3339Nano)
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			INSERT INTO exact_task_command_operations (
				operation_id, workspace_id, task_id, payload_digest,
				result_resource_version, created_at
			) VALUES (?, ?, ?, ?, ?, ?)
		`), exactOperation.operationID, exactOperation.workspaceID, task.ID,
			exactOperation.payloadDigest, resultVersion, task.UpdatedAt); err != nil {
			return false, false, err
		}
	}
	if deferredMove != nil {
		result, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_sessions SET review_status = ''
			 WHERE id = ? AND task_id = ? AND queue_incarnation_id = ?
		`), deferredMove.SessionID, deferredMove.Move.TaskID, deferredMove.Move.SessionIncarnationID)
		if err != nil {
			return false, false, err
		}
		if affected, rowsErr := result.RowsAffected(); rowsErr != nil || affected != 1 {
			if rowsErr != nil {
				return false, false, rowsErr
			}
			return false, false, messagequeue.ErrSessionIdentityMismatch
		}
	}
	if deferredMove != nil {
		if err := r.deleteDeferredMoveGuardTx(ctx, tx, *deferredMove); err != nil {
			return false, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, entryID, markerEntryID)
	return admitted, true, nil
}

// RemoveTaskMetadataKey removes one metadata key without replacing concurrent
// task fields. It returns whether the key was present and removed.
func (r *Repository) RemoveTaskMetadataKey(ctx context.Context, taskID, key string) (bool, error) {
	return r.removeTaskMetadataKeyWithExecutor(ctx, r.db, taskID, key)
}

// RemoveTaskMetadataKeyIfValue removes one metadata key only when its scalar
// JSON value still equals expectedValue. Recovery callbacks use this compare
// and set boundary so a delayed callback cannot erase a newer interruption
// marker written by a later restart.
func (r *Repository) RemoveTaskMetadataKeyIfValue(
	ctx context.Context,
	taskID, key, expectedValue string,
) (bool, error) {
	if strings.TrimSpace(expectedValue) == "" {
		return false, nil
	}
	return r.removeTaskMetadataKeyIfValueWithExecutor(ctx, r.db, taskID, key, expectedValue)
}

// removeTaskMetadataKeyIfValueWithExecutor is the transaction-capable form of
// RemoveTaskMetadataKeyIfValue, so a conditional removal can share one task
// transaction with another metadata write.
func (r *Repository) removeTaskMetadataKeyIfValueWithExecutor(
	ctx context.Context,
	exec taskSessionExecutor,
	taskID, key, expectedValue string,
) (bool, error) {
	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks
			SET metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END #- ARRAY[?]::text[])::text, updated_at = ?
			WHERE id = ? AND jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) = ?
		`
		args = []interface{}{key, time.Now().UTC(), taskID, key, expectedValue}
	} else {
		path := jsonPath(key)
		query = `
			UPDATE tasks
			SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?), updated_at = ?
			WHERE id = ? AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = ?
		`
		args = []interface{}{path, time.Now().UTC(), taskID, path, expectedValue}
	}
	result, err := exec.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// ClearManualMoveLifecycleMarkersIfCompleted atomically removes the pending
// and completed markers for a manual move without advancing tasks.updated_at,
// and only while the completed marker and task update generation still match
// the recovery snapshot. A new move clears the old completed marker in the
// same task write that creates its pending marker, and a later completion
// reuses the boolean marker value, so the generation predicate prevents either
// newer move from being erased.
func (r *Repository) ClearManualMoveLifecycleMarkersIfCompleted(ctx context.Context, taskID string, completedAt time.Time) (bool, error) {
	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks
			SET metadata = (
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END
				#- ARRAY[?]::text[] #- ARRAY[?]::text[]
			)::text
			WHERE id = ?
			  AND jsonb_extract_path(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END,
				?
			  ) IS NOT NULL
			  AND updated_at = ?
		`
		args = []interface{}{
			models.MetaKeyManualMoveLifecyclePending,
			models.MetaKeyManualMoveLifecycleCompleted,
			taskID,
			models.MetaKeyManualMoveLifecycleCompleted,
			completedAt,
		}
	} else {
		query = `
			UPDATE tasks
			SET metadata = json_remove(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END,
				?, ?
			)
			WHERE id = ?
			  AND json_type(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END,
				?
			  ) IS NOT NULL
			  AND updated_at = ?
		`
		args = []interface{}{
			jsonPath(models.MetaKeyManualMoveLifecyclePending),
			jsonPath(models.MetaKeyManualMoveLifecycleCompleted),
			taskID,
			jsonPath(models.MetaKeyManualMoveLifecycleCompleted),
			completedAt,
		}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// RemoveTaskMetadataKeyIfStamp removes one metadata object only when its
// nested stamp still equals expectedStamp. The comparison and key removal are
// one statement so a successful launch cannot erase a newer failure.
func (r *Repository) RemoveTaskMetadataKeyIfStamp(
	ctx context.Context,
	taskID, key, expectedStamp string,
) (bool, error) {
	if strings.TrimSpace(expectedStamp) == "" {
		return false, nil
	}
	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks
			SET metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END #- ARRAY[?]::text[])::text, updated_at = ?
			WHERE id = ? AND jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?, 'stamp') = ?
		`
		args = []interface{}{key, time.Now().UTC(), taskID, key, expectedStamp}
	} else {
		path := jsonPath(key)
		stampPath := path + ".stamp"
		query = `
			UPDATE tasks
			SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?), updated_at = ?
			WHERE id = ? AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = ?
		`
		args = []interface{}{path, time.Now().UTC(), taskID, stampPath, expectedStamp}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// TakeTaskMetadataKeyIfDestinationStep removes one metadata object only when
// its nested step_id and stamp both equal the caller's expectations, and
// returns the object's raw JSON on a successful claim. The advisory read
// happens before the conditional removal; since stamp is a fresh unique value
// minted on every write (never content-derived), a removal that matches both
// step_id and stamp can only have removed the exact object just read.
func (r *Repository) TakeTaskMetadataKeyIfDestinationStep(
	ctx context.Context,
	taskID, key, expectedStepID, expectedStamp string,
) (json.RawMessage, bool, error) {
	if strings.TrimSpace(expectedStepID) == "" || strings.TrimSpace(expectedStamp) == "" {
		return nil, false, nil
	}
	task, err := r.GetTask(ctx, taskID)
	if err != nil {
		return nil, false, err
	}
	value, present := task.Metadata[key]
	if !present {
		return nil, false, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, false, err
	}

	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks
			SET metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END #- ARRAY[?]::text[])::text, updated_at = ?
			WHERE id = ?
			  AND jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?, 'step_id') = ?
			  AND jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?, 'stamp') = ?
		`
		args = []interface{}{key, time.Now().UTC(), taskID, key, expectedStepID, key, expectedStamp}
	} else {
		path := jsonPath(key)
		stepIDPath := path + ".step_id"
		stampPath := path + ".stamp"
		query = `
			UPDATE tasks
			SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?), updated_at = ?
			WHERE id = ?
			  AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = ?
			  AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = ?
		`
		args = []interface{}{path, time.Now().UTC(), taskID, stepIDPath, expectedStepID, stampPath, expectedStamp}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	if rows == 0 {
		return nil, false, nil
	}
	return raw, true, nil
}

func (r *Repository) removeTaskMetadataKeyWithExecutor(
	ctx context.Context,
	exec taskSessionExecutor,
	taskID, key string,
) (bool, error) {
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks SET metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END #- ARRAY[?]::text[])::text, updated_at = ?
			WHERE id = ? AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) IS NOT NULL
		`
	} else {
		query = `
			UPDATE tasks SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?), updated_at = ?
			WHERE id = ? AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NOT NULL
		`
	}
	path := jsonPath(key)
	if dialect.IsPostgres(r.db.DriverName()) {
		path = key
	}
	result, err := exec.ExecContext(ctx, r.db.Rebind(query), path, time.Now().UTC(), taskID, path)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// ClaimTaskTitleSession atomically assigns the first eligible session as the
// owner of a pending title handoff. Repeated calls by that same session are
// idempotent; a different session observes the existing owner and returns
// false.
func (r *Repository) ClaimTaskTitleSession(ctx context.Context, taskID, sessionID string) (bool, bool, error) {
	if sessionID == "" {
		return false, false, nil
	}

	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks
			SET metadata = jsonb_set(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END,
				ARRAY['agent_title_owner_session_id']::text[], ?::jsonb, true
			)::text,
				updated_at = ?
			WHERE id = ?
			  AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, 'agent_title_pending') = 'true'::jsonb
			  AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, 'agent_title_owner_session_id') IS NULL
		`
		payload, err := json.Marshal(sessionID)
		if err != nil {
			return false, false, err
		}
		args = []interface{}{string(payload), time.Now().UTC(), taskID}
	} else {
		query = `
			UPDATE tasks
			SET metadata = json_set(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END,
				'$.agent_title_owner_session_id', json(?)
			), updated_at = ?
			WHERE id = ?
			  AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, '$.agent_title_pending') = 'true'
			  AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, '$.agent_title_owner_session_id') IS NULL
		`
		payload, err := json.Marshal(sessionID)
		if err != nil {
			return false, false, err
		}
		args = []interface{}{string(payload), time.Now().UTC(), taskID}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, false, err
	}
	if rows, rowsErr := result.RowsAffected(); rowsErr == nil && rows > 0 {
		return true, true, nil
	}

	task, err := r.GetTask(ctx, taskID)
	if err != nil {
		return false, false, err
	}
	return models.IsAgentTitleOwner(task.Metadata, sessionID), false, nil
}

// SetTaskTitleIfPending replaces a provisional title and removes its pending
// and owner markers in one conditional write. The compare-and-set prevents two
// agent sessions (or a late agent call racing a human rename) from both winning.
func (r *Repository) SetTaskTitleIfPending(ctx context.Context, taskID, sessionID, title string) (bool, error) {
	if sessionID == "" {
		return false, nil
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks
			SET title = ?,
				metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END #- ARRAY['agent_title_pending']::text[] #- ARRAY['agent_title_owner_session_id']::text[])::text,
				updated_at = ?
			WHERE id = ?
			  AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) = 'true'::jsonb
			  AND jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, 'agent_title_owner_session_id') = ?
		`
	} else {
		query = `
			UPDATE tasks
			SET title = ?,
				metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, '$.agent_title_pending', '$.agent_title_owner_session_id'),
				updated_at = ?
			WHERE id = ?
			  AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = 'true'
			  AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, '$.agent_title_owner_session_id') = ?
			`
	}
	path := jsonPath(models.MetaKeyAgentTitlePending)
	if dialect.IsPostgres(r.db.DriverName()) {
		path = models.MetaKeyAgentTitlePending
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), title, time.Now().UTC(), taskID, path, sessionID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskMetadataKey updates one metadata key without replacing concurrent
// task fields. It is used to restore a deferred launch after a failed launch.
func (r *Repository) SetTaskMetadataKey(ctx context.Context, taskID, key string, value interface{}) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ? WHERE id = ?`
	} else {
		query = `UPDATE tasks SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ? WHERE id = ?`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	_, err = r.db.ExecContext(ctx, r.db.Rebind(query), path, string(payload), time.Now().UTC(), taskID)
	return err
}

// SetTaskMetadataKeyIfNoActiveSession writes one metadata key only when the
// task has no session in STARTING or RUNNING. This prevents a delayed failure
// callback from re-adding a marker after a newer launch has already started.
func (r *Repository) SetTaskMetadataKeyIfNoActiveSession(
	ctx context.Context, taskID, key string, value interface{},
) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks
			SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ?
			WHERE id = ?
			  AND NOT EXISTS (
				SELECT 1 FROM task_sessions
				WHERE task_id = ? AND state IN (?, ?)
			  )`
	} else {
		query = `UPDATE tasks
			SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ?
			WHERE id = ?
			  AND NOT EXISTS (
				SELECT 1 FROM task_sessions
				WHERE task_id = ? AND state IN (?, ?)
			  )`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), path, string(payload), time.Now().UTC(),
		taskID, taskID, models.TaskSessionStateStarting, models.TaskSessionStateRunning)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskMetadataKeyIfNotArchived writes one metadata key atomically with the
// archived_at guard: the write only lands when the task row still has
// archived_at IS NULL, and reports whether it landed. Startup reconciliation
// uses it for the interrupted_at marker so an archive that commits between the
// guard read and the metadata write can never leave a marker on an archived
// task (the check and the write are one statement).
func (r *Repository) SetTaskMetadataKeyIfNotArchived(ctx context.Context, taskID, key string, value interface{}) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ? WHERE id = ? AND archived_at IS NULL`
	} else {
		query = `UPDATE tasks SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ? WHERE id = ? AND archived_at IS NULL`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), path, string(payload), time.Now().UTC(), taskID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskMetadataKeyIfAbsentNotArchived writes one metadata key only when the
// task is live and the key is absent. Recovery marker creation uses this
// compare-and-set boundary so an older settlement cannot overwrite a newer
// interruption generation.
func (r *Repository) SetTaskMetadataKeyIfAbsentNotArchived(ctx context.Context, taskID, key string, value interface{}) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks
			SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ?
			WHERE id = ? AND archived_at IS NULL
			  AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) IS NULL`
	} else {
		query = `UPDATE tasks
			SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ?
			WHERE id = ? AND archived_at IS NULL
			  AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NULL`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), path, string(payload), time.Now().UTC(), taskID, path)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskMetadataKeyIfRecoveryCurrent writes a marker only while the session
// that owns the recovery settlement is still waiting at the same generation.
// The settlement token check is deliberately in the same UPDATE as the task
// metadata write: a successor that changes the session state or consumes the
// token cannot be followed by a delayed recovery callback that re-adds the
// interruption warning.
func (r *Repository) SetTaskMetadataKeyIfRecoveryCurrent(
	ctx context.Context,
	taskID, sessionID string,
	expectedSessionUpdatedAt time.Time,
	expectedRecoveryToken, key string,
	value interface{},
) (bool, error) {
	if taskID == "" || sessionID == "" || expectedRecoveryToken == "" {
		return false, nil
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		base := postgresMetadataObject
		query = `UPDATE tasks
			SET metadata = jsonb_set(` + base + `, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ?
			WHERE id = ? AND archived_at IS NULL
			  AND jsonb_extract_path(` + base + `, ?) IS NULL
			  AND EXISTS (
				SELECT 1 FROM task_sessions recovery_session
				WHERE recovery_session.id = ?
				  AND recovery_session.task_id = tasks.id
				  AND recovery_session.state = ?
				  AND recovery_session.updated_at = ?
				  AND jsonb_extract_path_text(
					CASE WHEN recovery_session.metadata IS NULL OR recovery_session.metadata = 'null' OR recovery_session.metadata = '' THEN '{}'::jsonb ELSE recovery_session.metadata::jsonb END,
					?, 'token'
				  ) = ?
			  )`
		args = []interface{}{
			key, string(payload), now, taskID,
			key, sessionID, string(models.TaskSessionStateWaitingForInput), expectedSessionUpdatedAt,
			models.SessionMetaKeyRecoverySettlementPending, expectedRecoveryToken,
		}
	} else {
		path := jsonPath(key)
		markerPath := jsonPath(key)
		settlementTokenPath := jsonPath(models.SessionMetaKeyRecoverySettlementPending + ".token")
		base := sqliteMetadataObject
		query = `UPDATE tasks
			SET metadata = json_set(` + base + `, ?, json(?)), updated_at = ?
			WHERE id = ? AND archived_at IS NULL
			  AND json_type(` + base + `, ?) IS NULL
			  AND EXISTS (
				SELECT 1 FROM task_sessions recovery_session
				WHERE recovery_session.id = ?
				  AND recovery_session.task_id = tasks.id
				  AND recovery_session.state = ?
				  AND recovery_session.updated_at = ?
				  AND json_extract(CASE WHEN recovery_session.metadata IS NULL OR recovery_session.metadata = 'null' OR recovery_session.metadata = '' THEN '{}' ELSE recovery_session.metadata END, ?) = ?
			  )`
		args = []interface{}{
			path, string(payload), now, taskID,
			markerPath, sessionID, string(models.TaskSessionStateWaitingForInput), expectedSessionUpdatedAt,
			settlementTokenPath, expectedRecoveryToken,
		}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskMetadataKeyIfPresent rewrites one metadata key only while that key is
// still present, and reports whether the write landed.
//
// It is the compare-and-swap counterpart to RemoveTaskMetadataKey: an editor
// that read a key, decided to change it, and then writes it back must not
// RE-CREATE the key if a concurrent claim removed it in between. Editing a
// deferred launch prompt is the case this exists for — a full-row UpdateTask
// there would resurrect a launch intent that a just-started task had already
// consumed, and the gate would then fire a second session.
func (r *Repository) SetTaskMetadataKeyIfPresent(ctx context.Context, taskID, key string, value interface{}) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ?
			WHERE id = ? AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) IS NOT NULL`
	} else {
		query = `UPDATE tasks SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ?
			WHERE id = ? AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NOT NULL`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), path, string(payload), time.Now().UTC(), taskID, path)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskMetadataKeyIfAbsent writes one task metadata key only while the key
// is absent. The predicate and write share one statement so concurrent first
// session creation cannot replace the immutable workflow snapshot.
func (r *Repository) SetTaskMetadataKeyIfAbsent(ctx context.Context, taskID, key string, value interface{}) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks
			SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ?
			WHERE id = ? AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) IS NULL`
	} else {
		query = `UPDATE tasks
			SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ?
			WHERE id = ? AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NULL`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), path, string(payload), time.Now().UTC(), taskID, path)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func jsonPath(key string) string { return "$." + key }

func agentTitlePendingPredicate(driver string) string {
	if dialect.IsPostgres(driver) {
		return "jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, 'agent_title_pending') = 'true'::jsonb"
	}
	return "json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, '$.agent_title_pending') = 'true'"
}

func pendingTaskMetadataMergeExpression(driver string) string {
	if dialect.IsPostgres(driver) {
		return "(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END || (?::jsonb - 'agent_title_pending' - 'agent_title_owner_session_id'))::text"
	}
	return "json_patch(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, json_remove(?, '$.agent_title_pending', '$.agent_title_owner_session_id'))"
}

// stripProtectedTaskMetadata returns metadata (already-marshaled JSON) with
// deferred_launch removed, for updateTaskTx's protectDeferredLaunch mode
// (UpdateTaskPreservingDeferredLaunch), applied to the write payload
// regardless of which of the two query shapes below owns the write. The key
// is owned by its own compare-and-set writers (the session ceiling's
// admission machinery) and can change between the moment a request-scoped
// caller read this snapshot and the moment this write commits. A key absent
// from the payload leaves the row's own current value in place under both
// merge mechanisms: protectedTaskMetadataMergeExpression's explicit splice
// for the plain-replace shape, and pendingTaskMetadataMergeExpression's
// json_patch/jsonb `||` merge for the agent-title-pending shape. Either way
// a stale snapshot can never resurrect or clobber whatever the ceiling's own
// writers did to the key in between.
//
// It must operate on the metadata bytes updateTaskTx passes in — already
// merged by preserveProtectedLiveMetadata with the row's live handoffs/
// handoff_source — rather than re-deriving from task.Metadata: re-deriving
// would rebuild the payload from the caller's pre-transaction snapshot and
// silently discard that merge, reverting a concurrently committed handoff
// provenance write. Decoding into map[string]json.RawMessage rather than
// map[string]interface{} avoids a float64 round-trip that would corrupt an
// unrelated large or high-precision numeric field elsewhere in the document
// (AC-27), matching preserveProtectedLiveMetadata's own approach.
//
// step_handoff_carry is deliberately NOT included here even though
// service_task_metadata.go's protectedTaskMetadataUpdate treats it the same
// way deferred_launch is treated at the HTTP PATCH boundary: unlike
// deferred_launch, step_handoff_carry has a legitimate direct write path
// through the ordinary in-memory task.Metadata + UpdateTask sequence
// (event_handlers_workflow.go's step-transition handling), not only a CAS
// primitive, so protecting it here would silently drop that write.
func stripProtectedTaskMetadata(metadata []byte) ([]byte, error) {
	// Always yields a non-nil map, even for absent/null input: json.Marshal
	// of a nil map produces the JSON scalar `null`, and Postgres's jsonb `||`
	// merge expression below concatenates a scalar with an object into a
	// two-element array instead of merging, corrupting the metadata column.
	decoded := make(map[string]json.RawMessage)
	trimmed := strings.TrimSpace(string(metadata))
	if trimmed != "" && trimmed != jsonNull {
		if err := json.Unmarshal(metadata, &decoded); err != nil {
			return nil, err
		}
	}
	delete(decoded, models.MetaKeyDeferredLaunch)
	return json.Marshal(decoded)
}

// protectedTaskMetadataMergeExpression is updateTaskTx's metadata write when
// protectDeferredLaunch is set (UpdateTaskPreservingDeferredLaunch). The
// payload (?, already stripped of deferred_launch by
// stripProtectedTaskMetadata) is the write's target — every other key
// behaves exactly like the historical plain replace, including deletion by
// omission — and only deferred_launch is patched back in from the row's own
// pre-write value, so a stale in-memory snapshot can never resurrect or
// clobber whatever the row's own CAS writers (the session ceiling's
// admission machinery) did to it in the meantime. A protected key absent
// from the current row must end up absent from the result too, not present
// with a JSON null — SQLite's json_patch treats a null overlay value as
// "remove if present, otherwise no-op" (RFC 7396), which is exactly that;
// Postgres has no such rule for its jsonb `||` operator, so
// jsonb_strip_nulls first removes the key jsonb_build_object had to
// represent as JSON null because the row does not have it.
func protectedTaskMetadataMergeExpression(driver string) string {
	if dialect.IsPostgres(driver) {
		return fmt.Sprintf(
			"(?::jsonb || jsonb_strip_nulls(jsonb_build_object('%s', (%s)->'%s')))::text",
			models.MetaKeyDeferredLaunch, postgresMetadataObject, models.MetaKeyDeferredLaunch,
		)
	}
	return fmt.Sprintf(
		"json_patch(?, json_object('%s', json_extract(%s, '$.%s')))",
		models.MetaKeyDeferredLaunch, sqliteMetadataObject, models.MetaKeyDeferredLaunch,
	)
}

// DetachTask clears only the hierarchy fields involved in detachment. Keeping
// this as a targeted update prevents concurrent task edits from being replaced
// by a stale full-row write.
func (r *Repository) DetachTask(ctx context.Context, taskID string) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	changed, err := r.detachTaskTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	return changed, tx.Commit()
}

func (r *Repository) detachTaskTx(ctx context.Context, tx *sqlx.Tx, taskID string) (bool, error) {
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{taskID}); err != nil {
		return false, err
	}
	parentID, groupID, err := r.loadDetachmentState(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	if parentID == "" {
		return false, nil
	}
	lockedTaskIDs := []string{parentID, taskID}
	sort.Strings(lockedTaskIDs)
	for _, lockedTaskID := range lockedTaskIDs {
		if err := r.taskCleanupBarrierLocked(ctx, tx, lockedTaskID); err != nil {
			return false, err
		}
	}
	lockedParentID, lockedGroupID, err := r.loadDetachmentState(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	if lockedParentID != parentID || lockedGroupID != groupID {
		return false, fmt.Errorf("detach task %s: hierarchy changed concurrently", taskID)
	}
	if err := recoveryclaim.EnsureTaskAvailableTx(ctx, r.db, tx, taskID); err != nil {
		return false, err
	}

	result, err := tx.ExecContext(ctx, r.db.Rebind(detachTaskQuery(r.db.DriverName())), time.Now().UTC(), taskID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows != 1 {
		return false, fmt.Errorf("detach task %s: hierarchy changed concurrently", taskID)
	}
	if groupID == "" {
		return true, nil
	}
	err = r.transferDetachedWorkspaceStewardship(ctx, tx, groupID, taskID)
	if errors.Is(err, errDetachedWorkspaceTransferNotApplicable) {
		err = nil
	}
	return err == nil, err
}

func (r *Repository) loadDetachmentState(ctx context.Context, tx *sqlx.Tx, taskID string) (string, string, error) {
	var parentID, rawMetadata string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT parent_id, COALESCE(metadata, '{}') FROM tasks WHERE id = ?`,
	), taskID).Scan(&parentID, &rawMetadata); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
		}
		return "", "", err
	}
	var metadata map[string]interface{}
	if trimmed := strings.TrimSpace(rawMetadata); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &metadata); err != nil {
			return "", "", fmt.Errorf("decode task workspace metadata: %w", err)
		}
	}
	workspace, _ := metadata["workspace"].(map[string]interface{})
	groupID, _ := workspace["group_id"].(string)
	if groupID == "" {
		if err := tx.QueryRowContext(ctx, r.db.Rebind(`
			SELECT workspace_group_id
			FROM task_workspace_group_members
			WHERE task_id = ? AND released_at IS NULL
			ORDER BY created_at DESC, workspace_group_id DESC
			LIMIT 1
		`), taskID).Scan(&groupID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			// Minimal legacy task databases may not have the optional office
			// membership tables. In that case metadata remains the only
			// available ownership signal; a missing table is not a detach
			// failure.
			if !internaldb.IsMissingTableError(err) {
				return "", "", err
			}
		}
	}
	return parentID, groupID, nil
}

func (r *Repository) transferDetachedWorkspaceStewardship(
	ctx context.Context,
	tx *sqlx.Tx,
	groupID, taskID string,
) error {
	// Read the prospective owners without locking workspace rows first. The
	// corresponding task rows must be locked before any group/environment row
	// locks, otherwise two concurrent detachments can acquire those resources
	// in opposite order and deadlock on PostgreSQL.
	state, err := r.loadDetachedWorkspaceStewardship(ctx, tx, groupID, taskID, false)
	if err != nil {
		return err
	}
	if err := r.lockDetachedWorkspaceTransferTaskRows(ctx, tx, taskID, state); err != nil {
		return err
	}
	lockedState, err := r.loadDetachedWorkspaceStewardship(ctx, tx, groupID, taskID, true)
	if err != nil {
		return err
	}
	if lockedState.groupOwnerTaskID != state.groupOwnerTaskID ||
		lockedState.environmentOwnerTaskID != state.environmentOwnerTaskID {
		// Ownership changed between the unlocked read and the task-row locks.
		// Acquire any newly-discovered task barriers before applying the final
		// state; all normal paths already hold their initial barriers.
		if err := r.lockDetachedWorkspaceTransferTaskRows(ctx, tx, taskID, lockedState); err != nil {
			return err
		}
		lockedState, err = r.loadDetachedWorkspaceStewardship(ctx, tx, groupID, taskID, true)
		if err != nil {
			return err
		}
	}
	return r.applyDetachedWorkspaceStewardship(ctx, tx, groupID, taskID, lockedState)
}

type detachedWorkspaceStewardship struct {
	groupOwnerTaskID       string
	environmentID          string
	environmentOwnerTaskID string
	environmentGeneration  int64
}

func (r *Repository) loadDetachedWorkspaceStewardship(
	ctx context.Context,
	tx *sqlx.Tx,
	groupID, taskID string,
	lockRows bool,
) (detachedWorkspaceStewardship, error) {
	query := `
		SELECT g.owner_task_id, g.materialized_environment_id
		FROM task_workspace_groups g
		JOIN task_workspace_group_members m ON m.workspace_group_id = g.id
		WHERE g.id = ? AND m.task_id = ? AND m.released_at IS NULL
		  AND g.cleanup_status IN ('active', 'cleanup_failed')
	`
	if lockRows && dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE OF g, m`
	}
	var state detachedWorkspaceStewardship
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), groupID, taskID).
		Scan(&state.groupOwnerTaskID, &state.environmentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return state, fmt.Errorf("%w: detach task %s: active workspace group %s not found", errDetachedWorkspaceTransferNotApplicable, taskID, groupID)
		}
		return state, err
	}
	if state.environmentID == "" {
		return state, nil
	}
	owner, generation, err := r.loadDetachedEnvironmentOwnership(ctx, tx, state.environmentID, taskID, lockRows)
	state.environmentOwnerTaskID = owner
	state.environmentGeneration = generation
	return state, err
}

func (r *Repository) loadDetachedEnvironmentOwnership(
	ctx context.Context,
	tx *sqlx.Tx,
	environmentID, taskID string,
	lockRow bool,
) (string, int64, error) {
	query := taskEnvironmentOwnershipQuery
	if lockRow && dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var ownerTaskID string
	var generation int64
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), environmentID).
		Scan(&ownerTaskID, &generation); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", 0, fmt.Errorf("detach task %s: materialized environment %s not found", taskID, environmentID)
		}
		return "", 0, err
	}
	return ownerTaskID, generation, nil
}

func (r *Repository) lockDetachedWorkspaceTransferTaskRows(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	state detachedWorkspaceStewardship,
) error {
	ids := make([]string, 0, 2)
	if state.groupOwnerTaskID != "" && state.groupOwnerTaskID != taskID {
		ids = append(ids, state.groupOwnerTaskID)
	}
	if state.environmentOwnerTaskID != "" &&
		state.environmentOwnerTaskID != taskID &&
		state.environmentOwnerTaskID != state.groupOwnerTaskID {
		ids = append(ids, state.environmentOwnerTaskID)
	}
	sort.Strings(ids)
	for _, ownerTaskID := range ids {
		if err := r.taskCleanupBarrierLocked(ctx, tx, ownerTaskID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) applyDetachedWorkspaceStewardship(
	ctx context.Context,
	tx *sqlx.Tx,
	groupID, taskID string,
	state detachedWorkspaceStewardship,
) error {
	if state.environmentID != "" {
		if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, state.environmentID); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workspace_group_members SET role = 'member'
		WHERE workspace_group_id = ? AND released_at IS NULL
	`), groupID); err != nil {
		return err
	}
	if result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workspace_group_members SET role = 'owner'
		WHERE workspace_group_id = ? AND task_id = ? AND released_at IS NULL
	`), groupID, taskID); err != nil {
		return err
	} else if rows, rowsErr := result.RowsAffected(); rowsErr != nil || rows != 1 {
		return errors.Join(rowsErr, fmt.Errorf("detach task %s: owner membership changed concurrently", taskID))
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workspace_groups
		SET owner_task_id = ?, ownership_generation = ownership_generation + 1,
			cleanup_status = 'active', cleanup_error = '', cleaned_at = NULL, updated_at = ?
		WHERE id = ?
	`), taskID, now, groupID); err != nil {
		return err
	}
	if state.environmentID == "" {
		return nil
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments
		SET task_id = ?, ownership_generation = ownership_generation + 1, updated_at = ?
		WHERE id = ? AND task_id = ? AND ownership_generation = ?
	`), taskID, now, state.environmentID, state.environmentOwnerTaskID, state.environmentGeneration)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return fmt.Errorf("detach task %s: materialized environment %s changed concurrently", taskID, state.environmentID)
	}
	return nil
}

func detachTaskQuery(driver string) string {
	if dialect.IsPostgres(driver) {
		return `
			UPDATE tasks
			SET parent_id = '',
				metadata = CASE
					WHEN jsonb_extract_path_text(
						CASE WHEN metadata IS NULL OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END,
						'workspace', 'mode'
					) = 'inherit_parent'
					THEN jsonb_set(metadata::jsonb, '{workspace,mode}', '"shared_group"'::jsonb, true)::text
					ELSE metadata
				END,
				updated_at = ?
			WHERE id = ? AND parent_id != ''
		`
	}
	return `
		UPDATE tasks
		SET parent_id = '',
			metadata = CASE
				WHEN json_valid(metadata) THEN CASE
					WHEN json_extract(metadata, '$.workspace.mode') = 'inherit_parent'
					THEN json_set(metadata, '$.workspace.mode', 'shared_group')
					ELSE metadata
				END
				ELSE metadata
			END,
			updated_at = ?
		WHERE id = ? AND parent_id != ''
	`
}

// UpdateTaskIfWorkflowStepHasCapacity updates a task inside the same write
// transaction that checks a WIP-limited target step's current occupancy.
func (r *Repository) UpdateTaskIfWorkflowStepHasCapacity(ctx context.Context, task *models.Task, targetStepID, excludeTaskID string, limit int) error {
	var unlock func()
	ctx, unlock = r.withStepArrivalLocks(ctx, targetStepID)
	defer unlock()

	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{task.ID}); err != nil {
		return err
	}
	if err := r.lockTaskUpdateSteps(ctx, tx, task); err != nil {
		return err
	}
	fromWorkflowID, fromStepID, _, err := r.readTaskStepInTx(ctx, tx, task.ID)
	if err != nil {
		return err
	}
	current, err := r.readTaskCompletionMoveSourceTx(ctx, tx, task.ID, fromWorkflowID, fromStepID)
	if err != nil {
		return err
	}
	if err := refuseMovedTaskSnapshot(&current, task); err != nil {
		return err
	}
	task.ExecutionGrade = current.ExecutionGrade

	// Always an arrival into targetStepID (the fallback promotion path used
	// when the atomic PromoteQueuedTaskIfWorkflowStepHasCapacity is
	// unavailable) — REQ-TASKS-KANBAN-TASK-REORDERING-001.28.
	if err := r.assignArrivalPosition(ctx, tx, task, targetStepID); err != nil {
		return err
	}

	var occupants int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COUNT(*) FROM tasks
		WHERE workflow_step_id = ?
		  AND wip_admitted = 1
		  AND id != ?
		  AND archived_at IS NULL
		  AND is_ephemeral = 0`+andNotAutomationOrigin+`
	`), targetStepID, excludeTaskID).Scan(&occupants); err != nil {
		return err
	}
	if occupants >= limit {
		return wfmodels.NewWIPLimitError(targetStepID, limit, occupants)
	}

	if err := r.guardTaskCompletionTransitionTx(ctx, tx, &current, task); err != nil {
		return err
	}
	metadata, err := r.preserveTaskHierarchySnapshot(ctx, tx, task)
	if err != nil {
		return err
	}
	// See updateTaskTx's comment: stamped after the transactional lock, not
	// before BeginTx, so occurred_at reflects true commit-serialization order
	// under concurrent Postgres callers.
	task.UpdatedAt = time.Now().UTC()

	recordClosure, err := r.trackTaskClosureTx(ctx, tx, task.ID)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workspace_id = ?, workflow_id = ?, workflow_step_id = ?, title = ?, description = ?, state = ?, priority = ?, position = ?, wip_admitted = ?, queued_for_step_id = ?, queued_at = ?, metadata = ?, parent_id = ?, updated_at = ?, origin = ?, project_id = ?, agent_project_id = ?, agent_project_tier = ?, agent_project_profile_id = ?, labels = ?, identifier = ?
		WHERE id = ?
	`), task.WorkspaceID, task.WorkflowID, task.WorkflowStepID, task.Title, task.Description, task.State, task.Priority, task.Position, dialect.BoolToInt(task.WIPAdmitted), task.QueuedForStepID, task.QueuedAt, string(metadata), task.ParentID, task.UpdatedAt, task.Origin, task.ProjectID, nullableAgentProjectID(task.AgentProjectID), task.AgentProjectTier, task.AgentProjectProfileID, task.Labels, task.Identifier, task.ID)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, task.ID)
	}
	if err := recordClosure(); err != nil {
		return err
	}
	transitionID, err := r.recordStepTransition(ctx, tx, stepTransitionInput{
		taskID:             task.ID,
		fromWorkflowID:     fromWorkflowID,
		fromWorkflowStepID: fromStepID,
		toWorkflowID:       task.WorkflowID,
		toWorkflowStepID:   task.WorkflowStepID,
		occurredAt:         task.UpdatedAt,
	})
	if err != nil {
		return err
	}
	task.WorkflowStepTransitionID = transitionID
	entryID := formatEntryID(transitionID)
	if transitionID != 0 {
		task.FromWorkflowID = fromWorkflowID
		task.FromStepID = fromStepID
	} else {
		task.FromWorkflowID = ""
		task.FromStepID = ""
	}
	if err := syncRunnerInTx(ctx, tx, r.db.Rebind, task.WorkflowStepID, task.ID, task.AssigneeAgentProfileID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, entryID, 0)
	return nil
}

// PromoteQueuedTaskIfWorkflowStepHasCapacity atomically claims a queued task
// for a destination step. The queue marker is part of the UPDATE predicate so
// concurrent reconcilers cannot promote the same row twice.
func (r *Repository) PromoteQueuedTaskIfWorkflowStepHasCapacity(
	ctx context.Context,
	task *models.Task,
	fromStepID,
	destinationStepID string,
	limit int,
) (bool, error) {
	return r.promoteQueuedTaskIfWorkflowStepHasCapacity(ctx, task, fromStepID, destinationStepID, limit, false)
}

// PromoteQueuedTaskIfWorkflowStepHasCapacityAndDependenciesResolved claims a
// queued task only when it has no unresolved predecessor. Dependency-aware
// pull callers serialize this check with dependency mutations.
func (r *Repository) PromoteQueuedTaskIfWorkflowStepHasCapacityAndDependenciesResolved(
	ctx context.Context,
	task *models.Task,
	fromStepID,
	destinationStepID string,
	limit int,
) (bool, error) {
	return r.promoteQueuedTaskIfWorkflowStepHasCapacity(ctx, task, fromStepID, destinationStepID, limit, true)
}

// queuedPromotionBlocked reports whether a management fence or, when required,
// an unresolved predecessor prevents the promotion.
func (r *Repository) queuedPromotionBlocked(
	ctx context.Context, tx *sql.Tx, task *models.Task, requireDependenciesResolved bool,
) (bool, error) {
	blocked, err := r.deferredTaskManagementFenceBlocksPromotion(ctx, tx, task)
	if err != nil || blocked || !requireDependenciesResolved {
		return blocked, err
	}
	err = tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT EXISTS (
			SELECT 1
			FROM task_blockers b
			JOIN tasks p ON p.id = b.blocker_task_id
			WHERE b.task_id = ? AND COALESCE(p.state, '') <> ?
		)
	`), task.ID, v1.TaskStateCompleted).Scan(&blocked)
	return blocked, err
}

// prepareQueuedPromotion locks the rows that a promotion touches and assigns the
// arrival position. It reports whether the task may take a slot.
func (r *Repository) prepareQueuedPromotion(
	ctx context.Context, tx *sql.Tx, task *models.Task,
	fromStepID, destinationStepID string, limit int, requireDependenciesResolved bool,
) (bool, error) {
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{task.ID}); err != nil {
		return false, err
	}

	// A promotion also leaves fromStepID's queued/admitted band, not only
	// destinationStepID's, so a concurrent reorder of fromStepID must see
	// the departure rather than commit a write against stale membership.
	// Both locks are acquired here, sorted, mirroring
	// updateTaskWithWorkflowStepAdmission's target+source pair.
	if err := r.lockWorkflowStepsForAdmission(ctx, tx, destinationStepID, fromStepID); err != nil {
		return false, err
	}
	if err := r.lockTaskAndLoadPromotionMetadata(ctx, tx, task); err != nil {
		return false, err
	}
	blocked, err := r.queuedPromotionBlocked(ctx, tx, task, requireDependenciesResolved)
	if err != nil || blocked {
		return false, err
	}
	if fromStepID == destinationStepID {
		if err := r.pinSameStepPromotionEntry(ctx, tx, task); err != nil {
			return false, err
		}
	}

	// This is always an arrival — a promotion enters destinationStepID from a
	// queued band, never a reorder — so the caller-supplied task.Position is
	// overwritten (REQ-TASKS-KANBAN-TASK-REORDERING-001.28).
	if err := r.assignArrivalPosition(ctx, tx, task, destinationStepID); err != nil {
		return false, err
	}
	if limit <= 0 {
		return true, nil
	}
	var occupants int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COUNT(*) FROM tasks
		WHERE workflow_step_id = ?
		  AND wip_admitted = 1
		  AND id != ?
		  AND archived_at IS NULL
		  AND is_ephemeral = 0`+andNotAutomationOrigin+`
	`), destinationStepID, task.ID).Scan(&occupants); err != nil {
		return false, err
	}
	return occupants < limit, nil
}

// guardPromotionCompletion applies the completion rules to the promoted task and
// returns the workflow and step that it leaves.
func (r *Repository) guardPromotionCompletion(ctx context.Context, tx *sql.Tx, task *models.Task) (string, string, error) {
	fromWorkflowID, fromStepID, _, err := r.readTaskStepInTx(ctx, tx, task.ID)
	if err != nil {
		return "", "", err
	}
	current, err := r.readTaskCompletionMoveSourceTx(ctx, tx, task.ID, fromWorkflowID, fromStepID)
	if err != nil {
		return "", "", err
	}
	if err := refuseMovedTaskSnapshot(&current, task); err != nil {
		return "", "", err
	}
	task.ExecutionGrade = current.ExecutionGrade
	if err := r.guardTaskCompletionTransitionTx(ctx, tx, &current, task); err != nil {
		return "", "", err
	}
	return fromWorkflowID, fromStepID, nil
}

// promotionQueuePredicate returns the condition that a row must meet to be
// promoted. Its arguments are the source step and the destination step.
func promotionQueuePredicate(sameStep bool) string {
	if sameStep {
		// A same-step promotion is a claim on a visible queue row. Once the
		// first reconciler admits it, the row has no queue marker and must not
		// satisfy a second promotion attempt. The empty-marker form remains
		// reserved for legacy feeder rows below.
		return `
		  AND workflow_step_id = ?
		  AND wip_admitted = 0
		  AND queued_for_step_id = ?`
	}
	return `
		  AND workflow_step_id = ?
		  AND (queued_for_step_id = ? OR queued_for_step_id = '' OR queued_for_step_id IS NULL)`
}

// recordPromotionTransition writes the ledger row of a promotion and copies its
// identity to the task. A same-step promotion records no transition.
func (r *Repository) recordPromotionTransition(
	ctx context.Context, tx *sql.Tx, task *models.Task,
	fromWorkflowID, fromStepID, destinationStepID string,
) (int64, error) {
	transitionID, err := r.recordStepTransition(ctx, tx, stepTransitionInput{
		taskID:             task.ID,
		fromWorkflowID:     fromWorkflowID,
		fromWorkflowStepID: fromStepID,
		toWorkflowID:       task.WorkflowID,
		toWorkflowStepID:   task.WorkflowStepID,
		occurredAt:         task.UpdatedAt,
	})
	if err != nil {
		return 0, err
	}
	task.WorkflowStepTransitionID = transitionID
	if err := r.pinCrossStepPromotionEntry(ctx, tx, task, fromStepID, destinationStepID, transitionID); err != nil {
		return 0, err
	}
	task.FromWorkflowID, task.FromStepID = "", ""
	if transitionID != 0 {
		task.FromWorkflowID, task.FromStepID = fromWorkflowID, fromStepID
	}
	return transitionID, nil
}

func (r *Repository) promoteQueuedTaskIfWorkflowStepHasCapacity(
	ctx context.Context, task *models.Task,
	fromStepID, destinationStepID string,
	limit int, requireDependenciesResolved bool,
) (bool, error) {
	var unlock func()
	ctx, unlock = r.withStepArrivalLocks(ctx, destinationStepID, fromStepID)
	defer unlock()

	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	ready, err := r.prepareQueuedPromotion(ctx, tx, task, fromStepID, destinationStepID, limit, requireDependenciesResolved)
	if err != nil || !ready {
		return false, err
	}
	delete(task.Metadata, models.MetaKeyTaskManagementDeferredFence)
	metadata, err := r.preserveTaskHierarchySnapshot(ctx, tx, task)
	if err != nil {
		return false, err
	}
	queuePredicate := promotionQueuePredicate(fromStepID == destinationStepID)
	predicateArgs := []interface{}{fromStepID, destinationStepID}
	fromWorkflowID, fromStepID, err := r.guardPromotionCompletion(ctx, tx, task)
	if err != nil {
		return false, err
	}
	// See updateTaskTx's comment: stamped after the transactional lock, not
	// before BeginTx, so occurred_at reflects true commit-serialization order
	// under concurrent Postgres callers.
	task.UpdatedAt = time.Now().UTC()

	recordClosure, err := r.trackTaskClosureTx(ctx, tx, task.ID)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workspace_id = ?, workflow_id = ?, workflow_step_id = ?, title = ?, description = ?, state = ?, priority = ?, position = ?, wip_admitted = ?, queued_for_step_id = ?, queued_at = ?, metadata = ?, parent_id = ?, updated_at = ?, origin = ?, project_id = ?, agent_project_id = ?, agent_project_tier = ?, agent_project_profile_id = ?, labels = ?, identifier = ?
		WHERE id = ?
		`+queuePredicate+`
		  AND archived_at IS NULL
		  AND is_ephemeral = 0`+andNotAutomationOrigin+`
	`), append([]interface{}{
		task.WorkspaceID, task.WorkflowID, task.WorkflowStepID, task.Title, task.Description, task.State, task.Priority, task.Position, dialect.BoolToInt(task.WIPAdmitted), task.QueuedForStepID, task.QueuedAt, string(metadata), task.ParentID, task.UpdatedAt, task.Origin, task.ProjectID, nullableAgentProjectID(task.AgentProjectID), task.AgentProjectTier, task.AgentProjectProfileID, task.Labels, task.Identifier, task.ID,
	}, predicateArgs...)...)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return false, nil
	}
	if err := recordClosure(); err != nil {
		return false, err
	}
	transitionID, err := r.recordPromotionTransition(ctx, tx, task, fromWorkflowID, fromStepID, destinationStepID)
	if err != nil {
		return false, err
	}
	if err := syncRunnerInTx(ctx, tx, r.db.Rebind, task.WorkflowStepID, task.ID, task.AssigneeAgentProfileID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, formatEntryID(transitionID), 0)
	return true, nil
}

// pinSameStepPromotionEntry records, on the promotion marker the caller set,
// the ledger row of the entry a same-step promotion admits. The task entered
// the step when it was queued, so the promotion itself records no transition.
// Reading the latest row inside the promotion transaction, after the task row
// is locked, pins that queued entry before any later move can add a newer row.
func (r *Repository) pinSameStepPromotionEntry(ctx context.Context, tx *sql.Tx, task *models.Task) error {
	marker, ok := task.Metadata[models.MetaKeyQueuePromotionPending].(map[string]interface{})
	if !ok {
		return nil
	}
	var entryID int64
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT id
		FROM task_step_transitions
		WHERE task_id = ?
		ORDER BY id DESC
		LIMIT 1
	`), task.ID).Scan(&entryID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if entryID > 0 {
		marker[models.QueuePromotionEntryTransitionIDKey] = strconv.FormatInt(entryID, 10)
	}
	return nil
}

func (r *Repository) pinCrossStepPromotionEntry(
	ctx context.Context,
	tx *sql.Tx,
	task *models.Task,
	fromStepID string,
	destinationStepID string,
	transitionID int64,
) error {
	if fromStepID == destinationStepID || transitionID <= 0 {
		return nil
	}
	marker, ok := task.Metadata[models.MetaKeyQueuePromotionPending].(map[string]interface{})
	if !ok {
		return nil
	}
	marker[models.QueuePromotionEntryTransitionIDKey] = strconv.FormatInt(transitionID, 10)
	encodedMetadata, err := json.Marshal(task.Metadata)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE tasks SET metadata = ? WHERE id = ?`), string(encodedMetadata), task.ID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrTaskNotFound
	}
	return nil
}

func (r *Repository) lockTaskAndLoadPromotionMetadata(ctx context.Context, tx *sql.Tx, task *models.Task) error {
	if task == nil || task.ID == "" {
		return ErrTaskNotFound
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		var metadata sql.NullString
		if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT metadata FROM tasks WHERE id = ? FOR UPDATE`), task.ID).Scan(&metadata); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrTaskNotFound
			}
			return err
		}
		mergeCurrentTaskManagementFence(task, decodeTaskMetadata(metadata))
		return nil
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE tasks SET updated_at = updated_at WHERE id = ?`), task.ID)
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		if err != nil {
			return err
		}
		return ErrTaskNotFound
	}
	var metadata sql.NullString
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT metadata FROM tasks WHERE id = ?`), task.ID).Scan(&metadata); err != nil {
		return err
	}
	mergeCurrentTaskManagementFence(task, decodeTaskMetadata(metadata))
	return nil
}

func mergeCurrentTaskManagementFence(task *models.Task, currentMetadata map[string]interface{}) {
	if task.Metadata == nil {
		task.Metadata = make(map[string]interface{})
	}
	if current, exists := currentMetadata[models.MetaKeyTaskManagementDeferredFence]; exists {
		task.Metadata[models.MetaKeyTaskManagementDeferredFence] = current
	} else {
		delete(task.Metadata, models.MetaKeyTaskManagementDeferredFence)
	}
}

func decodeTaskMetadata(metadata sql.NullString) map[string]interface{} {
	if !metadata.Valid || metadata.String == "" || metadata.String == "null" {
		return map[string]interface{}{}
	}
	decoded := make(map[string]interface{})
	if err := json.Unmarshal([]byte(metadata.String), &decoded); err != nil || decoded == nil {
		return map[string]interface{}{}
	}
	return decoded
}

func (r *Repository) deferredTaskManagementFenceBlocksPromotion(
	ctx context.Context,
	tx *sql.Tx,
	task *models.Task,
) (bool, error) {
	if task.Metadata == nil {
		return false, nil
	}
	value, exists := task.Metadata[models.MetaKeyTaskManagementDeferredFence]
	if !exists {
		return false, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return true, nil
	}
	var stored struct {
		InstallationID string `json:"installation_id"`
		InstanceKey    string `json:"instance_key"`
		Generation     int64  `json:"generation"`
	}
	if err := json.Unmarshal(encoded, &stored); err != nil || stored.Generation < 0 {
		return true, nil
	}
	err = r.checkTaskManagementClaimFence(ctx, tx, task.ID, models.TaskManagementClaimFence{
		InstallationID: stored.InstallationID,
		InstanceKey:    stored.InstanceKey,
		Generation:     stored.Generation,
	})
	if errors.Is(err, repoerrors.ErrTaskManagementClaimConflict) {
		return true, nil
	}
	return false, err
}

// DeleteTask deletes a task by ID
func (r *Repository) DeleteTask(ctx context.Context, id string) error {
	_, err := r.DeleteTaskWithVacatedStep(ctx, id)
	return err
}

// DeleteTaskWithVacatedStep deletes a task and returns the workflow step read
// under the same task-row lock as the deletion.
func (r *Repository) DeleteTaskWithVacatedStep(ctx context.Context, id string) (string, error) {
	return r.deleteTaskWithVacatedStep(ctx, id, nil, "")
}

// DeleteTaskWithVacatedStepInWorkspace is the external lifecycle variant
// that keeps the row in its admitted workspace through the locked delete.
func (r *Repository) DeleteTaskWithVacatedStepInWorkspace(
	ctx context.Context,
	id, expectedWorkspaceID string,
) (string, error) {
	if expectedWorkspaceID == "" {
		return "", errors.New("expected workspace id is required")
	}
	return r.deleteTaskWithVacatedStep(ctx, id, nil, expectedWorkspaceID)
}

func (r *Repository) deleteTaskWithVacatedStep(
	ctx context.Context,
	id string,
	claim *managed.DeleteClaim,
	expectedWorkspaceID string,
) (string, error) {
	usageDeleted := false
	if r.usageHistoryLifecycle != nil && r.usageHistoryIsEnabled() {
		if err := r.usageHistoryLifecycle.PreserveTaskUsage(ctx, id, expectedWorkspaceID); err != nil {
			if expectedWorkspaceID != "" && errors.Is(err, sql.ErrNoRows) {
				return "", fmt.Errorf("%w: %s", ErrTaskNotFound, id)
			}
			return "", fmt.Errorf("preserve task usage before deletion: %w", err)
		}
		defer func() {
			if !usageDeleted {
				_ = r.usageHistoryLifecycle.ReleaseTaskUsage(context.Background(), id)
			}
		}()
	}
	started := time.Now()
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return "", err
	}
	entered := time.Now()
	defer func() { _ = tx.Rollback() }()
	vacatedStepID, sessions, err := r.prepareTaskDeletionInTx(ctx, tx, id, claim, expectedWorkspaceID)
	if err != nil {
		return "", err
	}
	if r.usageHistoryLifecycle != nil {
		if err := r.usageHistoryLifecycle.CompleteTaskUsageTx(ctx, tx, id); err != nil {
			return "", fmt.Errorf("detach retained task usage before deletion: %w", err)
		}
	}
	prepared := time.Now()
	if err := r.deleteTaskRowInTx(ctx, tx, id, expectedWorkspaceID); err != nil {
		return "", err
	}
	deleted := time.Now()
	if err := r.purgeTaskUsageWritesTx(ctx, tx, id); err != nil {
		return "", err
	}
	if err := r.purgeTaskQueueInTx(ctx, tx, id, sessions, true); err != nil {
		return "", err
	}
	if err := r.purgeQueueSessionPoliciesInTx(ctx, tx, sessions); err != nil {
		return "", err
	}
	settling := time.Now()
	if err := tx.Commit(); err != nil {
		return "", err
	}
	usageDeleted = true
	if r.log != nil {
		r.log.Debug("task deletion timings", zap.String("task_id", id), zap.Duration("writer_entry", entered.Sub(started)), zap.Duration("prepare", prepared.Sub(entered)), zap.Duration("cascade", deleted.Sub(prepared)), zap.Duration("cleanup", settling.Sub(deleted)), zap.Duration("commit", time.Since(settling)))
	}
	r.notifyTaskQueuePurged(ctx, id)
	return vacatedStepID, nil
}

func (r *Repository) prepareTaskDeletionInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id string,
	claim *managed.DeleteClaim,
	expectedWorkspaceID string,
) (string, []string, error) {
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{id}); err != nil {
		return "", nil, err
	}
	// Lock the task's step first, so a concurrent ReorderStepTasks of that
	// step cannot straddle this delete (see lockTaskStepForWrite): either the
	// reorder's whole read-then-write runs first and sees this task still
	// live, or it waits behind this transaction and then correctly excludes
	// the now-deleted task instead of blindly renumbering a row that is gone.
	if err := r.lockTaskStepForWrite(ctx, tx, id); err != nil {
		return "", nil, err
	}
	// Serialize with session/worktree creation next (task-row lock), then
	// capture the authoritative session set: a concurrent CreateTaskSession
	// holds the same task-row barrier, so every session committed before this
	// lock is visible to the capture and anything after blocks until the task
	// row is gone. Capturing before the lock could use a stale set (a session
	// created mid-flight would never be purged). The session capture must also
	// precede the task-row DELETE because task_sessions cascades on deletion.
	_, vacatedStepID, found, err := r.readTaskStepInTx(ctx, tx, id)
	if err != nil {
		return "", nil, err
	}
	if !found {
		return "", nil, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	if err := r.requireTaskWorkspaceInTx(ctx, tx, id, expectedWorkspaceID); err != nil {
		return "", nil, err
	}
	if err := r.validateTaskDeletionTx(ctx, tx, id, claim); err != nil {
		return "", nil, err
	}
	sessions, err := r.taskQueueSessionsInTx(ctx, tx, id)
	if err != nil {
		return "", nil, err
	}
	if err := r.purgeTaskPromptSequenceTx(ctx, tx, id, sessions); err != nil {
		return "", nil, err
	}
	if err := r.retireAgentDeliveryTaskSessionsTx(ctx, tx, id); err != nil {
		return "", nil, err
	}
	if err := r.StageTurnHistoryCleanupForTask(ctx, tx, id); err != nil {
		return "", nil, err
	}
	return vacatedStepID, sessions, nil
}

func (r *Repository) deleteTaskRowInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id, expectedWorkspaceID string,
) error {
	deleteQuery := `DELETE FROM tasks WHERE id = ?`
	deleteArgs := []interface{}{id}
	if expectedWorkspaceID != "" {
		deleteQuery += taskWorkspaceFencePredicate
		deleteArgs = append(deleteArgs, expectedWorkspaceID)
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(deleteQuery), deleteArgs...)
	if err != nil {
		return err
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	return nil
}

// ListTasks returns all non-archived, non-ephemeral tasks for a workflow
func (r *Repository) ListTasks(ctx context.Context, workflowID string) ([]*models.Task, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListTasks")
	defer span.End()
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.workflow_id = ? AND t.archived_at IS NULL AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.created_at ASC
	`), workflowID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return r.scanTasks(rows)
}

// CountTasksByWorkflow returns the number of non-archived, non-ephemeral tasks in a workflow
func (r *Repository) CountTasksByWorkflow(ctx context.Context, workflowID string) (int, error) {
	var count int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`SELECT COUNT(*) FROM tasks t WHERE t.workflow_id = ? AND t.archived_at IS NULL AND t.is_ephemeral = 0`+andNotAutomationOriginT), workflowID).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// ListWorkflowBlockerTasks returns the live blockers for the given workflows in
// one ordered, workspace-scoped read. It uses exactly the same predicate as
// CountTasksByWorkflow so an empty list and a zero count always agree.
func (r *Repository) ListWorkflowBlockerTasks(
	ctx context.Context,
	workspaceID string,
	workflowIDs []string,
) ([]models.WorkflowSyncBlockerTask, error) {
	tasks := make([]models.WorkflowSyncBlockerTask, 0)
	if len(workflowIDs) == 0 {
		return tasks, nil
	}
	placeholders := make([]string, len(workflowIDs))
	args := make([]interface{}, 0, len(workflowIDs)+1)
	args = append(args, workspaceID)
	for i, workflowID := range workflowIDs {
		placeholders[i] = "?"
		args = append(args, workflowID)
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT t.id, t.workflow_id, t.title
		FROM tasks t
		WHERE t.workspace_id = ? AND t.workflow_id IN (`+strings.Join(placeholders, ", ")+`)
		  AND t.archived_at IS NULL
		  AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.created_at ASC, t.id ASC
	`), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var task models.WorkflowSyncBlockerTask
		if err := rows.Scan(&task.ID, &task.WorkflowID, &task.Title); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tasks, nil
}

// CountTasksByWorkflowStep returns the number of non-archived, non-ephemeral tasks in a workflow step
func (r *Repository) CountTasksByWorkflowStep(ctx context.Context, stepID string) (int, error) {
	var count int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`SELECT COUNT(*) FROM tasks WHERE workflow_step_id = ? AND archived_at IS NULL AND is_ephemeral = 0`+andNotAutomationOrigin), stepID).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// CountTasksByWorkflowStepExcludingTask returns active, admitted WIP occupants
// in a workflow step, excluding the task currently being moved.
func (r *Repository) CountTasksByWorkflowStepExcludingTask(ctx context.Context, stepID, excludeTaskID string) (int, error) {
	var count int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT COUNT(*) FROM tasks
		WHERE workflow_step_id = ?
		  AND id != ?
		  AND wip_admitted = 1
		  AND archived_at IS NULL
		  AND is_ephemeral = 0`+andNotAutomationOrigin+`
	`), stepID, excludeTaskID).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// CountAdmittedTasksByWorkflowStep returns the active WIP occupants of a
// workflow step, excluding visible queued overflow cards.
func (r *Repository) CountAdmittedTasksByWorkflowStep(ctx context.Context, stepID string) (int, error) {
	var count int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT COUNT(*) FROM tasks
		WHERE workflow_step_id = ?
		  AND wip_admitted = 1
		  AND archived_at IS NULL
		  AND is_ephemeral = 0`+andNotAutomationOrigin+`
	`), stepID).Scan(&count)
	return count, err
}

// NextPullCandidate returns the next active, visible task from a feeder step.
func (r *Repository) NextPullCandidate(ctx context.Context, stepID, excludeTaskID string) (*models.Task, error) {
	excludeTaskIDs := []string(nil)
	if excludeTaskID != "" {
		excludeTaskIDs = append(excludeTaskIDs, excludeTaskID)
	}
	return r.NextPullCandidateExcluding(ctx, stepID, excludeTaskIDs)
}

// NextPullCandidateExcluding returns the next active, visible task from a
// feeder step, skipping any candidate IDs the caller already tried.
func (r *Repository) NextPullCandidateExcluding(ctx context.Context, stepID string, excludeTaskIDs []string) (*models.Task, error) {
	args := []any{stepID}
	excludeClause := ""
	if len(excludeTaskIDs) > 0 {
		placeholders := make([]string, 0, len(excludeTaskIDs))
		for _, id := range excludeTaskIDs {
			if id == "" {
				continue
			}
			placeholders = append(placeholders, "?")
			args = append(args, id)
		}
		if len(placeholders) > 0 {
			excludeClause = " AND t.id NOT IN (" + strings.Join(placeholders, ", ") + ")"
		}
	}
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
			SELECT `+taskSelectColumns("t")+`
			FROM tasks t
			WHERE t.workflow_step_id = ?
			  AND t.archived_at IS NULL
			  AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
			  AND (t.queued_for_step_id = '' OR t.queued_for_step_id IS NULL)
			  `+excludeClause+`
			ORDER BY
			  t.position ASC,
			  CASE LOWER(COALESCE(t.priority, ''))
		    WHEN 'critical' THEN 0
		    WHEN 'high' THEN 1
		    WHEN 'medium' THEN 2
		    WHEN 'low' THEN 3
		    WHEN 'none' THEN 4
		    ELSE 4
		  END ASC,
		  t.created_at ASC,
			  t.id ASC
			LIMIT 1
		`), args...)
	task, err := r.scanSingleTask(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return task, err
}

// NextQueuedTaskForStepExcluding returns the next task queued for destination
// from a feeder. Empty queue destinations preserve legacy feeder pull behavior.
func (r *Repository) NextQueuedTaskForStepExcluding(ctx context.Context, feederStepID, destinationStepID string, excludeTaskIDs []string) (*models.Task, error) {
	args := []any{feederStepID, destinationStepID}
	excludeClause := ""
	if len(excludeTaskIDs) > 0 {
		placeholders := make([]string, 0, len(excludeTaskIDs))
		for _, id := range excludeTaskIDs {
			if id == "" {
				continue
			}
			placeholders = append(placeholders, "?")
			args = append(args, id)
		}
		if len(placeholders) > 0 {
			excludeClause = " AND t.id NOT IN (" + strings.Join(placeholders, ", ") + ")"
		}
	}
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.workflow_step_id = ?
		  AND t.archived_at IS NULL
		  AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		  AND (t.queued_for_step_id = '' OR t.queued_for_step_id IS NULL OR t.queued_for_step_id = ?)
		  `+excludeClause+`
		ORDER BY
		  t.position ASC,
		  CASE LOWER(COALESCE(t.priority, ''))
		    WHEN 'critical' THEN 0
		    WHEN 'high' THEN 1
		    WHEN 'medium' THEN 2
		    WHEN 'low' THEN 3
		    WHEN 'none' THEN 4
		    ELSE 4
		  END ASC,
		  COALESCE(t.queued_at, t.created_at) ASC,
		  t.created_at ASC,
		  t.id ASC
		LIMIT 1
	`), args...)
	task, err := r.scanSingleTask(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return task, err
}

// ListChildren returns non-archived, non-ephemeral children of parentID.
// Returns an empty list when parentID is empty (so root tasks resolve to
// "no children" cleanly).
func (r *Repository) ListChildren(ctx context.Context, parentID string) ([]*models.Task, error) {
	return r.listChildren(ctx, parentID, false, "", 0)
}

// ListChildrenLimited returns at most limit active children without
// materializing the complete sibling list.
func (r *Repository) ListChildrenLimited(ctx context.Context, parentID string, limit int) ([]*models.Task, error) {
	return r.listChildren(ctx, parentID, false, "", limit)
}

// ListChildCompletionRows returns active direct children with the compact
// fields needed for on_children_completed readiness and operation idempotency.
func (r *Repository) ListChildCompletionRows(ctx context.Context, parentID string) ([]models.ChildCompletionRow, error) {
	if parentID == "" {
		return []models.ChildCompletionRow{}, nil
	}
	var rows []models.ChildCompletionRow
	err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
		SELECT id, state, title, workflow_step_id, updated_at
		FROM tasks
		WHERE parent_id = ? AND archived_at IS NULL AND is_ephemeral = 0`+andNotAutomationOrigin+`
		ORDER BY created_at ASC, id ASC
	`), parentID)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListChildrenIncludingArchived returns every child task of parentID
// regardless of archived state. Used by the office task-handoffs
// unarchive cascade (phase 6) to walk a previously-archived descendant
// subtree.
func (r *Repository) ListChildrenIncludingArchived(ctx context.Context, parentID string) ([]*models.Task, error) {
	return r.listChildren(ctx, parentID, true, "", 0)
}

// ListChildrenIncludingArchivedLimited returns at most limit children,
// including archived rows, for bounded cascade recovery.
func (r *Repository) ListChildrenIncludingArchivedLimited(ctx context.Context, parentID string, limit int) ([]*models.Task, error) {
	return r.listChildren(ctx, parentID, true, "", limit)
}

// ListStructuralChildrenLimited returns every direct child row, including
// ephemeral and automation-origin rows. Structural lifecycle validation must
// inspect these rows before a parent is deleted.
func (r *Repository) ListStructuralChildrenLimited(
	ctx context.Context, parentID string, limit int,
) ([]*models.Task, error) {
	if parentID == "" {
		return []*models.Task{}, nil
	}
	if limit <= 0 {
		limit = 1
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.parent_id = ?
		ORDER BY t.created_at ASC, t.id ASC
		LIMIT ?
	`), parentID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListChildrenIncludingArchivedByCascadeLimited returns at most limit
// children belonging to cascadeID, including archived rows.
func (r *Repository) ListChildrenIncludingArchivedByCascadeLimited(
	ctx context.Context,
	parentID, cascadeID string,
	limit int,
) ([]*models.Task, error) {
	return r.listChildren(ctx, parentID, true, cascadeID, limit)
}

func (r *Repository) listChildren(
	ctx context.Context,
	parentID string,
	includeArchived bool,
	cascadeID string,
	limit int,
) ([]*models.Task, error) {
	if parentID == "" {
		return []*models.Task{}, nil
	}
	archivedClause := " AND t.archived_at IS NULL"
	if includeArchived {
		archivedClause = ""
	}
	cascadeClause := ""
	args := []any{parentID}
	if cascadeID != "" {
		cascadeClause = " AND t.archived_by_cascade_id = ?"
		args = append(args, cascadeID)
	}
	limitClause := ""
	if limit > 0 {
		limitClause = " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.parent_id = ?`+archivedClause+cascadeClause+` AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.created_at ASC, t.id ASC`+limitClause+`
	`), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ReparentDirectChildren swaps the parent_id of every row matching
// oldParentID (archived or not) to newParentID. Used by no-cascade
// delete so the soon-to-be-orphaned direct children become roots
// instead of pointing at a row that's about to vanish.
func (r *Repository) ReparentDirectChildren(ctx context.Context, oldParentID, newParentID string) error {
	if oldParentID == "" {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{oldParentID, newParentID}); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET parent_id = ?, updated_at = ?
		WHERE parent_id = ?
	`), newParentID, time.Now().UTC(), oldParentID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ReparentDirectChildrenInWorkspace limits no-cascade reparenting to the
// authorized root's workspace so a corrupt cross-workspace parent edge cannot
// mutate an unrelated task.
func (r *Repository) ReparentDirectChildrenInWorkspace(
	ctx context.Context, oldParentID, newParentID, workspaceID string,
) error {
	_, err := r.reparentDirectChildrenInWorkspaceReturningIDs(ctx, oldParentID, newParentID, workspaceID, nil, false, false)
	return err
}

// ReparentDirectChildrenInWorkspaceReturningIDs changes only the listed child
// rows and returns the IDs changed by this operation.
func (r *Repository) ReparentDirectChildrenInWorkspaceReturningIDs(
	ctx context.Context, oldParentID, newParentID, workspaceID string, childIDs []string,
) ([]string, error) {
	return r.reparentDirectChildrenInWorkspaceReturningIDs(ctx, oldParentID, newParentID, workspaceID, childIDs, true, false)
}

// ReparentDirectChildrenInWorkspaceReturningIDsWithExpectedRoot also locks
// and checks the root row against the workspace admitted by an external call.
func (r *Repository) ReparentDirectChildrenInWorkspaceReturningIDsWithExpectedRoot(
	ctx context.Context,
	rootID, newParentID, expectedWorkspaceID string,
	childIDs []string,
) ([]string, error) {
	if expectedWorkspaceID == "" {
		return nil, errors.New("expected workspace id is required")
	}
	return r.reparentDirectChildrenInWorkspaceReturningIDs(
		ctx, rootID, newParentID, expectedWorkspaceID, childIDs, true, true,
	)
}

func (r *Repository) reparentDirectChildrenInWorkspaceReturningIDs(
	ctx context.Context,
	oldParentID, newParentID, workspaceID string,
	childIDs []string,
	restrictToChildIDs bool,
	checkRootWorkspace bool,
) ([]string, error) {
	if oldParentID == "" {
		return nil, nil
	}
	if restrictToChildIDs && len(childIDs) == 0 {
		return nil, nil
	}
	if workspaceID == "" {
		return nil, errors.New("workspace id is required")
	}
	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	lockIDs := []string{oldParentID, newParentID}
	if restrictToChildIDs {
		lockIDs = append(lockIDs, childIDs...)
	}
	if err := r.lockTaskHierarchy(ctx, tx, nil, lockIDs); err != nil {
		return nil, err
	}
	if checkRootWorkspace {
		result, lockErr := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE tasks SET updated_at = updated_at WHERE id = ? AND workspace_id = ?
		`), oldParentID, workspaceID)
		if lockErr != nil {
			return nil, lockErr
		}
		rows, affectedErr := result.RowsAffected()
		if affectedErr != nil {
			return nil, affectedErr
		}
		if rows != 1 {
			return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, oldParentID)
		}
	}
	query := `
		UPDATE tasks SET parent_id = ?, updated_at = ?
		WHERE parent_id = ? AND workspace_id = ?
	`
	args := []interface{}{newParentID, time.Now().UTC(), oldParentID, workspaceID}
	if restrictToChildIDs {
		query += ` AND id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(childIDs)), ",") + `)`
		for _, childID := range childIDs {
			args = append(args, childID)
		}
	}
	query += ` RETURNING id`
	rows, err := tx.QueryContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	var reparentedIDs []string
	for rows.Next() {
		var childID string
		if err := rows.Scan(&childID); err != nil {
			_ = rows.Close()
			return nil, err
		}
		reparentedIDs = append(reparentedIDs, childID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	sort.Strings(reparentedIDs)
	return reparentedIDs, nil
}

// ListSiblings returns non-archived, non-ephemeral sibling tasks. A task
// is a sibling when parent_id matches AND the parent_id is non-empty AND
// the workspace matches. Root tasks (empty parent_id) deliberately return
// an empty list so unrelated workspace roots don't surface as siblings.
func (r *Repository) ListSiblings(ctx context.Context, taskID string) ([]*models.Task, error) {
	self, err := r.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if self == nil || self.ParentID == "" {
		return []*models.Task{}, nil
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.parent_id = ?
		  AND t.workspace_id = ?
		  AND t.id != ?
		  AND t.archived_at IS NULL
		  AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.created_at ASC, t.id ASC
	`), self.ParentID, self.WorkspaceID, self.ID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListTasksByWorkflowStep returns all non-archived, non-ephemeral tasks in a workflow step
func (r *Repository) ListTasksByWorkflowStep(ctx context.Context, workflowStepID string) ([]*models.Task, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.workflow_step_id = ? AND t.archived_at IS NULL AND t.is_ephemeral = 0`+andNotAutomationOriginT+` ORDER BY t.created_at ASC
	`), workflowStepID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return r.scanTasks(rows)
}

// ListQueuedTasks returns non-archived, non-ephemeral tasks that are waiting
// for admission into a workflow step. It is used by startup reconciliation.
func (r *Repository) ListQueuedTasks(ctx context.Context) ([]*models.Task, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.queued_for_step_id IS NOT NULL AND t.queued_for_step_id != ''
		  AND t.archived_at IS NULL AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.queued_at ASC, t.created_at ASC, t.id ASC
	`))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListSchedulingTasks returns non-archived, non-ephemeral tasks whose durable
// state is SCHEDULING. It is used by startup reconciliation: a task left in
// SCHEDULING by a restart during an automatic start has no deferred_launch
// record, no queue destination, and no lifecycle token, so no other startup
// pass lists it. Oldest update first, so recovery order is deterministic.
func (r *Repository) ListSchedulingTasks(ctx context.Context) ([]*models.Task, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`, COALESCE((
			SELECT id FROM task_step_transitions
			WHERE task_id = t.id ORDER BY id DESC LIMIT 1
		), 0)
		FROM tasks t
		WHERE t.state = ? AND t.archived_at IS NULL AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.updated_at ASC, t.created_at ASC, t.id ASC
	`), string(v1.TaskStateScheduling))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	// Entry identity and task revision belong to the same statement snapshot.
	return r.scanTaskRows(rows, true)
}

// ListTasksWithMetadataKey returns active, non-ephemeral tasks carrying a
// named metadata key. It is used by startup lifecycle recovery, where queue
// destination columns alone cannot find already-admitted work whose entry or
// source-exit side effect still needs to run.
func (r *Repository) ListTasksWithMetadataKey(ctx context.Context, key string) ([]*models.Task, error) {
	var predicate, path string
	if dialect.IsPostgres(r.ro.DriverName()) {
		predicate = "jsonb_extract_path(CASE WHEN t.metadata IS NULL OR t.metadata = 'null' OR t.metadata = '' THEN '{}'::jsonb ELSE t.metadata::jsonb END, ?) IS NOT NULL"
		path = key
	} else {
		predicate = "json_type(CASE WHEN t.metadata IS NULL OR t.metadata = 'null' OR t.metadata = '' THEN '{}' ELSE t.metadata END, ?) IS NOT NULL"
		path = jsonPath(key)
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE `+predicate+`
		  AND t.archived_at IS NULL
		  AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.updated_at ASC, t.created_at ASC, t.id ASC
	`), path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListTasksWithCeilingDeferred returns every task carrying a ceiling_deferred
// record — archived, ephemeral and automation-origin tasks included, because
// AC-17b requires the sweep to find and drop archived/cancelled records and
// AC-2/AC-2a require ephemeral and automation-origin tasks to participate on
// the same terms as any other. It deliberately does not reuse
// ListTasksWithMetadataKey, whose WHERE excludes exactly those tasks.
// Ordered by id ascending alone (AC-50b, AC-50c) — no timestamp term, so an
// unrelated write to a deferred task cannot move it in the drain order
// between ticks, unlike ListTasksWithMetadataKey's three-column sort.
//
// The predicate matches on value equality, not mere key presence: a
// key-presence test would also match a record left behind with the flag
// explicitly false.
func (r *Repository) ListTasksWithCeilingDeferred(ctx context.Context) ([]*models.Task, error) {
	var predicate string
	var args []interface{}
	if dialect.IsPostgres(r.ro.DriverName()) {
		predicate = "jsonb_extract_path(CASE WHEN t.metadata IS NULL OR t.metadata = 'null' OR t.metadata = '' THEN '{}'::jsonb ELSE t.metadata::jsonb END, ?, ?) = 'true'::jsonb"
		args = []interface{}{models.MetaKeyDeferredLaunch, models.CeilingDeferredKey}
	} else {
		predicate = "json_type(CASE WHEN t.metadata IS NULL OR t.metadata = 'null' OR t.metadata = '' THEN '{}' ELSE t.metadata END, ?) = 'true'"
		args = []interface{}{jsonPath(models.MetaKeyDeferredLaunch + "." + models.CeilingDeferredKey)}
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE `+predicate+`
		ORDER BY t.id ASC
	`), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListTasksWithAutomationStartOwned returns every task whose metadata reserves
// its initial start for an automation dispatch. The marker is stamped on
// automation-origin tasks, so unlike ListTasksWithMetadataKey this includes
// automation-origin, ephemeral and archived tasks.
func (r *Repository) ListTasksWithAutomationStartOwned(ctx context.Context) ([]*models.Task, error) {
	var predicate, path string
	if dialect.IsPostgres(r.ro.DriverName()) {
		predicate = "jsonb_extract_path(CASE WHEN t.metadata IS NULL OR t.metadata = 'null' OR t.metadata = '' THEN '{}'::jsonb ELSE t.metadata::jsonb END, ?) IS NOT NULL"
		path = models.MetaKeyAutomationStartOwned
	} else {
		predicate = "json_type(CASE WHEN t.metadata IS NULL OR t.metadata = 'null' OR t.metadata = '' THEN '{}' ELSE t.metadata END, ?) IS NOT NULL"
		path = jsonPath(models.MetaKeyAutomationStartOwned)
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE `+predicate+`
		ORDER BY t.id ASC
	`), path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListTasksByWorkspace returns paginated tasks for a workspace with total count
// If query is non-empty, filters by task title, description, repository name, or repository path
// If includeArchived is false, archived tasks are excluded. If onlyArchived
// is true, only archived tasks are returned and it takes precedence over
// includeArchived.
// If includeEphemeral is false, ephemeral tasks are excluded
// If onlyEphemeral is true, only ephemeral tasks are returned
func (r *Repository) ListTasksByWorkspace(ctx context.Context, workspaceID, workflowID, repositoryID, query string, page, pageSize int, sort string, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig bool) ([]*models.Task, int, error) {
	return r.ListTasksByWorkspaceWithArchiveMode(ctx, workspaceID, workflowID, repositoryID, query, page, pageSize, sort, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig, false)
}

// ListEphemeralTasksAllWorkspaces returns every ephemeral task across every
// workspace, unpaginated. Used by plugin uninstall (Service.DeleteAllForPlugin)
// to find every managed conversation a plugin owns regardless of which
// workspace it lives in — ListTasksByWorkspace cannot answer that because it
// always scopes to one workspace_id. Filtering on the boolean is_ephemeral
// column (rather than a JSON metadata predicate) keeps this portable across
// SQLite and Postgres; callers narrow further (e.g. by plugin ownership
// metadata) in application code.
func (r *Repository) ListEphemeralTasksAllWorkspaces(ctx context.Context) ([]*models.Task, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListEphemeralTasksAllWorkspaces")
	defer span.End()

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.is_ephemeral = 1`+andNotAutomationOriginT+`
	`))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return r.scanTasks(rows)
}

// ListTasksByWorkspaceWithArchiveMode is the additive workspace-list contract
// used by the sidebar archive view. onlyArchived takes precedence over
// includeArchived when both are true.
func (r *Repository) ListTasksByWorkspaceWithArchiveMode(ctx context.Context, workspaceID, workflowID, repositoryID, query string, page, pageSize int, sort string, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig, onlyArchived bool) ([]*models.Task, int, error) {
	return r.ListTasksByWorkspaceScoped(ctx, singleIDParams(workspaceID, workflowID, repositoryID, query, page, pageSize, sort, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig, onlyArchived, false))
}

func singleIDParams(workspaceID, workflowID, repositoryID, query string, page, pageSize int, sort string, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig, onlyArchived, commandPanelVisible bool) models.TaskListParams {
	p := models.TaskListParams{
		WorkspaceID: workspaceID, Query: query, Page: page, PageSize: pageSize, Sort: sort,
		IncludeArchived: includeArchived, IncludeEphemeral: includeEphemeral, OnlyEphemeral: onlyEphemeral,
		ExcludeConfig: excludeConfig, OnlyArchived: onlyArchived, CommandPanelVisible: commandPanelVisible,
	}
	if workflowID != "" {
		p.WorkflowIDs = []string{workflowID}
	}
	if repositoryID != "" {
		p.RepositoryIDs = []string{repositoryID}
	}
	return p
}

func (r *Repository) ListTasksByWorkspaceForCommandPanel(ctx context.Context, workspaceID, workflowID, repositoryID, query string, page, pageSize int, sort string, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig, onlyArchived bool) ([]*models.Task, int, error) {
	if workflowID == "" || query != "" {
		return nil, 0, fmt.Errorf("command panel listing requires a workflow and empty query")
	}
	return r.ListTasksByWorkspaceScoped(ctx, singleIDParams(workspaceID, workflowID, repositoryID, query, page, pageSize, sort, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig, onlyArchived, true))
}

// ListTasksByWorkspaceScoped lists tasks for a workspace restricted to any of
// the given workflows and any of the given repositories.
func (r *Repository) ListTasksByWorkspaceScoped(ctx context.Context, params models.TaskListParams) ([]*models.Task, int, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListTasksByWorkspace")
	defer span.End()
	workspaceID, query, page, pageSize := params.WorkspaceID, params.Query, params.Page, params.PageSize
	sort := params.Sort
	includeEphemeral, onlyEphemeral, excludeConfig := params.IncludeEphemeral, params.OnlyEphemeral, params.ExcludeConfig
	includeArchived, onlyArchived := params.IncludeArchived, params.OnlyArchived
	// Calculate offset
	offset := (page - 1) * pageSize
	if offset < 0 {
		offset = 0
	}
	sort = usermodels.TasksListApiSort(sort)

	// Build filter conditions
	filter := " AND COALESCE(agent_project_id, '') = ''"
	if onlyEphemeral {
		// Only ephemeral tasks
		filter += " AND is_ephemeral = 1"
	} else if !includeEphemeral {
		// Exclude ephemeral tasks
		filter += " AND is_ephemeral = 0"
	}
	// If includeEphemeral is true and onlyEphemeral is false, include both
	// Automation runs are excluded regardless of the ephemeral toggles: they
	// are hidden by provenance, and "include quick chats" is not a request to
	// see them.
	filter += andNotAutomationOrigin

	if onlyArchived {
		filter += " AND archived_at IS NOT NULL"
	} else if !includeArchived {
		filter += " AND archived_at IS NULL"
	}

	if excludeConfig {
		filter += " AND " + excludeConfigModePredicate(r.ro.DriverName(), "metadata")
	}

	var rows *sql.Rows
	var total int
	var err error

	if query == "" {
		rows, total, err = r.queryAllTasks(ctx, workspaceID, filter, params.WorkflowIDs, params.RepositoryIDs, pageSize, offset, sort, params.CommandPanelVisible)
	} else {
		rows, total, err = r.searchTasks(ctx, workspaceID, query, filter, params.WorkflowIDs, params.RepositoryIDs, pageSize, offset, sort)
	}

	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	tasks, err := r.scanTasks(rows)
	if err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

// ListTasksForDeletion returns every task in a workspace or workflow,
// including archived, ephemeral, and automation-origin tasks. Destructive
// callers use this contract instead of the user-facing list filters.
func (r *Repository) ListTasksForDeletion(
	ctx context.Context,
	workspaceID, workflowID string,
	page, pageSize int,
) ([]*models.Task, int, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListTasksForDeletion")
	defer span.End()
	offset := (page - 1) * pageSize
	if offset < 0 {
		offset = 0
	}
	if pageSize <= 0 {
		pageSize = 1
	}
	var workflowIDs []string
	if workflowID != "" {
		workflowIDs = []string{workflowID}
	}
	rows, total, err := r.queryAllTasks(ctx, workspaceID, "", workflowIDs, nil, pageSize, offset, "", false)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	tasks, err := r.scanTasks(rows)
	if err != nil {
		return nil, 0, err
	}
	return tasks, total, nil
}

// RestoreTaskParentIfUnchanged restores only the structural fields changed by
// no-cascade deletion. The row lock and parent comparison are in one
// transaction so compensation cannot overwrite a concurrent reparent or edit.
func (r *Repository) RestoreTaskParentIfUnchanged(
	ctx context.Context,
	taskID, expectedParentID, restoredParentID string,
	restoredWorkspaceMode string,
) error {
	return r.restoreTaskParentAndMetadataIfUnchanged(
		ctx, taskID, expectedParentID, restoredParentID,
		func(metadata map[string]interface{}) error {
			if restoredWorkspaceMode != taskWorkspaceModeInheritParent {
				return nil
			}
			if workspace, ok := metadata["workspace"].(map[string]interface{}); ok &&
				workspace["mode"] == taskWorkspaceModeSharedGroup {
				workspace["mode"] = restoredWorkspaceMode
			}
			return nil
		},
	)
}

// RestoreNoCascadeChildIfUnchanged compensates only the parent and workspace
// fields changed by non-cascade deletion. It leaves concurrent edits intact.
func (r *Repository) RestoreNoCascadeChildIfUnchanged(
	ctx context.Context,
	expected, restored *models.Task,
	restoreWorkspace bool,
) error {
	if expected == nil || restored == nil || expected.ID == "" || expected.ID != restored.ID {
		return errors.New("invalid child snapshot for compensation")
	}
	var compensationErrs []error
	err := r.restoreTaskParentAndMetadata(
		ctx, expected.ID, []string{expected.ParentID, restored.ParentID},
		func(currentParentID string, metadata map[string]interface{}) (string, error) {
			nextParentID := currentParentID
			if currentParentID == expected.ParentID {
				nextParentID = restored.ParentID
			} else {
				compensationErrs = append(compensationErrs, fmt.Errorf("task %s: %w", expected.ID, errNoCascadeParentChangedDuringRestore))
			}
			if !restoreWorkspace {
				return nextParentID, nil
			}
			if err := restoreNoCascadeWorkspaceFields(metadata, expected.Metadata, restored.Metadata); err != nil {
				if errors.Is(err, errNoCascadeWorkspaceChangedDuringRestore) {
					compensationErrs = append(compensationErrs, fmt.Errorf("task %s: %w", expected.ID, err))
				} else {
					return currentParentID, err
				}
			}
			return nextParentID, nil
		},
	)
	return errors.Join(err, errors.Join(compensationErrs...))
}

func (r *Repository) restoreTaskParentAndMetadataIfUnchanged(
	ctx context.Context,
	taskID, expectedParentID, restoredParentID string,
	restoreMetadata func(map[string]interface{}) error,
) error {
	return r.restoreTaskParentAndMetadata(
		ctx, taskID, []string{expectedParentID, restoredParentID},
		func(currentParentID string, metadata map[string]interface{}) (string, error) {
			if currentParentID != expectedParentID {
				return currentParentID, fmt.Errorf("task %s parent changed during compensation", taskID)
			}
			if err := restoreMetadata(metadata); err != nil {
				return currentParentID, err
			}
			return restoredParentID, nil
		},
	)
}

func (r *Repository) restoreTaskParentAndMetadata(
	ctx context.Context,
	taskID string,
	parentIDs []string,
	restore func(string, map[string]interface{}) (string, error),
) error {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, append([]string{taskID}, parentIDs...)); err != nil {
		return err
	}
	if err := r.restoreTaskParentAndMetadataInTx(ctx, tx, taskID, restore); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) restoreTaskParentAndMetadataInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	restore func(string, map[string]interface{}) (string, error),
) error {
	reader := taskHierarchyReader{r, tx.Tx}
	current, err := reader.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	query := `SELECT parent_id, metadata FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var currentParent sql.NullString
	var metadataJSON []byte
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(query), taskID).Scan(&currentParent, &metadataJSON); err != nil {
		return err
	}
	metadata := map[string]interface{}{}
	if len(metadataJSON) > 0 {
		if err := json.Unmarshal(metadataJSON, &metadata); err != nil {
			return fmt.Errorf("decode task %s metadata during compensation: %w", taskID, err)
		}
	}
	originalMetadata := map[string]interface{}{}
	if len(metadataJSON) > 0 {
		if err := json.Unmarshal(metadataJSON, &originalMetadata); err != nil {
			return fmt.Errorf("decode task %s metadata before compensation: %w", taskID, err)
		}
	}
	nextParentID, err := restore(currentParent.String, metadata)
	if err != nil {
		return err
	}
	if currentParent.String != nextParentID {
		current.ParentID = currentParent.String
		if err := hierarchy.ValidateParent(ctx, reader, current, nextParentID); err != nil {
			return err
		}
	}
	if currentParent.String == nextParentID && reflect.DeepEqual(metadata, originalMetadata) {
		return nil
	}
	metadataJSON, err = json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("encode task %s metadata during compensation: %w", taskID, err)
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET parent_id = ?, metadata = ?, updated_at = ? WHERE id = ?
	`), nextParentID, string(metadataJSON), r.nowUTC(), taskID)
	if err != nil {
		return err
	}
	return nil
}

func restoreNoCascadeWorkspaceFields(
	metadata, expectedMetadata, restoredMetadata map[string]interface{},
) error {
	expectedWorkspace, _ := expectedMetadata["workspace"].(map[string]interface{})
	restoredWorkspace, _ := restoredMetadata["workspace"].(map[string]interface{})
	currentWorkspace, ok := metadata["workspace"].(map[string]interface{})
	if _, exists := metadata["workspace"]; exists && !ok {
		return errNoCascadeWorkspaceChangedDuringRestore
	}
	if !ok {
		currentWorkspace = make(map[string]interface{})
	}
	keys := []string{
		models.WorkspaceModeKey,
		models.WorkspaceOrphanedKey,
		models.WorkspaceOrphanedReasonKey,
		models.WorkspaceOrphanedParentIDKey,
		models.WorkspaceOrphanedAtKey,
	}
	changedDuringDelete := false
	for _, key := range keys {
		currentValue, currentHasKey := currentWorkspace[key]
		expectedValue, expectedHasKey := expectedWorkspace[key]
		if currentHasKey != expectedHasKey ||
			(currentHasKey && !reflect.DeepEqual(currentValue, expectedValue)) {
			changedDuringDelete = true
			continue
		}
		if value, exists := restoredWorkspace[key]; exists {
			if !currentHasKey || !reflect.DeepEqual(currentValue, value) {
				currentWorkspace[key] = value
			}
		} else if currentHasKey {
			delete(currentWorkspace, key)
		}
	}
	if _, exists := metadata["workspace"]; exists || len(currentWorkspace) > 0 {
		metadata["workspace"] = currentWorkspace
	}
	if changedDuringDelete {
		return errNoCascadeWorkspaceChangedDuringRestore
	}
	return nil
}

// queryAllTasks fetches all tasks (no search) for a workspace with pagination.
func (r *Repository) queryAllTasks(ctx context.Context, workspaceID, taskFilter string, workflowIDs, repositoryIDs []string, pageSize, offset int, sort string, commandPanelVisible bool) (*sql.Rows, int, error) {
	args := []interface{}{workspaceID}
	if len(workflowIDs) > 0 {
		taskFilter += " AND workflow_id IN (" + placeholders(len(workflowIDs)) + ")"
		args = append(args, stringsToArgs(workflowIDs)...)
	}
	if len(repositoryIDs) > 0 {
		taskFilter += " AND id IN (SELECT task_id FROM task_repositories WHERE repository_id IN (" + placeholders(len(repositoryIDs)) + "))"
		args = append(args, stringsToArgs(repositoryIDs)...)
	}
	var total int
	countFilter, selectFilter := taskFilter, rewriteFilterForAlias(taskFilter, "t")
	if commandPanelVisible {
		countFilter += commandPanelStepPredicate("tasks")
		selectFilter += commandPanelStepPredicate("t")
	}
	if err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`SELECT COUNT(*) FROM tasks WHERE workspace_id = ?`+countFilter), args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.workspace_id = ?`+selectFilter+`
		ORDER BY `+taskListOrderBy(r.ro.DriverName(), "t", sort)+`
		LIMIT ? OFFSET ?
	`), append(append([]interface{}{}, args...), pageSize, offset)...)
	return rows, total, err
}

func stringsToArgs(values []string) []interface{} {
	args := make([]interface{}, len(values))
	for i, v := range values {
		args[i] = v
	}
	return args
}

func commandPanelStepPredicate(alias string) string {
	return ` AND EXISTS (SELECT 1 FROM workflow_steps panel_step WHERE panel_step.id = ` + alias + `.workflow_step_id AND panel_step.workflow_id = ` + alias + `.workflow_id AND panel_step.show_in_command_panel = 1)`
}

func taskListOrderBy(driver, alias, sort string) string {
	prefix := alias + "."
	switch sort {
	case usermodels.TasksListSortUpdatedAsc:
		return prefix + "updated_at ASC, " + taskTitleOrder(driver, prefix, "ASC") + ", " + prefix + "id ASC"
	case usermodels.TasksListSortCreatedDesc:
		return prefix + "created_at DESC, " + taskTitleOrder(driver, prefix, "ASC") + ", " + prefix + "id ASC"
	case usermodels.TasksListSortCreatedAsc:
		return prefix + "created_at ASC, " + taskTitleOrder(driver, prefix, "ASC") + ", " + prefix + "id ASC"
	case usermodels.TasksListSortTitleAsc:
		return taskTitleOrder(driver, prefix, "ASC") + ", " + prefix + "updated_at DESC, " + prefix + "id ASC"
	case usermodels.TasksListSortTitleDesc:
		return taskTitleOrder(driver, prefix, "DESC") + ", " + prefix + "updated_at DESC, " + prefix + "id ASC"
	case usermodels.TasksListSortUpdatedDesc:
		fallthrough
	default:
		return prefix + "updated_at DESC, " + taskTitleOrder(driver, prefix, "ASC") + ", " + prefix + "id ASC"
	}
}

func taskTitleOrder(driver, prefix, direction string) string {
	if dialect.IsPostgres(driver) {
		return "LOWER(" + prefix + "title) " + direction + ", " + prefix + "title " + direction
	}
	return prefix + "title COLLATE NOCASE " + direction
}

// rewriteFilterForAlias prefixes bare column references in `filter` with
// the given alias. Only used for the small, controlled fragments built
// in queryAllTasks and searchTasks.
func rewriteFilterForAlias(filter, alias string) string {
	if alias == "" {
		return filter
	}
	out := filter
	for _, col := range []string{"is_ephemeral", "archived_at", "metadata", "workflow_id", "origin"} {
		// Replace " <col>" only when not already prefixed by `alias.`.
		out = simplePrefixCol(out, col, alias)
	}
	return out
}

// simplePrefixCol replaces standalone occurrences of column names in
// SQL fragments with their aliased form. Naïve string substitution but
// adequate for the filters built locally above.
func simplePrefixCol(s, col, alias string) string {
	if s == "" {
		return s
	}
	prefix := alias + "."
	out := ""
	i := 0
	for i < len(s) {
		idx := indexFrom(s, col, i)
		if idx == -1 {
			out += s[i:]
			break
		}
		// Boundary check: char before must not be alphanumeric or '.'.
		if idx > 0 {
			c := s[idx-1]
			if c == '.' || isWordByte(c) {
				out += s[i : idx+len(col)]
				i = idx + len(col)
				continue
			}
		}
		// Boundary after: char after must not be alphanumeric.
		end := idx + len(col)
		if end < len(s) && isWordByte(s[end]) {
			out += s[i : idx+len(col)]
			i = idx + len(col)
			continue
		}
		out += s[i:idx] + prefix + col
		i = end
	}
	return out
}

func indexFrom(s, sub string, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// searchTasks fetches tasks matching a search query for a workspace with pagination.
func (r *Repository) searchTasks(ctx context.Context, workspaceID, query, filter string, workflowIDs, repositoryIDs []string, pageSize, offset int, sort string) (*sql.Rows, int, error) {
	escaper := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	searchPattern := "%" + escaper.Replace(query) + "%"
	like := dialect.Like(r.ro.DriverName())

	// Reuse the same archive, ephemeral, and config predicates as the
	// non-search path so count and page results cannot diverge by mode.
	tFilter := rewriteFilterForAlias(filter, "t")

	// Collect extra filter args in query-argument order
	var extraArgs []interface{}
	if len(workflowIDs) > 0 {
		tFilter += " AND t.workflow_id IN (" + placeholders(len(workflowIDs)) + ")"
		extraArgs = append(extraArgs, stringsToArgs(workflowIDs)...)
	}
	if len(repositoryIDs) > 0 {
		tFilter += " AND tr.repository_id IN (" + placeholders(len(repositoryIDs)) + ")"
		extraArgs = append(extraArgs, stringsToArgs(repositoryIDs)...)
	}

	countQuery := fmt.Sprintf(`
		SELECT COUNT(DISTINCT t.id) FROM tasks t
		LEFT JOIN task_repositories tr ON t.id = tr.task_id
		LEFT JOIN repositories r ON tr.repository_id = r.id
		WHERE t.workspace_id = ?%s
		AND (
			t.title %s ? ESCAPE '\' OR
			t.description %s ? ESCAPE '\' OR
			r.name %s ? ESCAPE '\' OR
			r.local_path %s ? ESCAPE '\'
		)
	`, tFilter, like, like, like, like)
	countArgs := append(append([]interface{}{workspaceID}, extraArgs...), searchPattern, searchPattern, searchPattern, searchPattern)
	var total int
	if err := r.ro.QueryRowContext(ctx, r.ro.Rebind(countQuery), countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	selectQuery := taskSearchSelectQuery(r.ro.DriverName(), tFilter, like, sort)
	selectArgs := append(append([]interface{}{}, countArgs...), pageSize, offset)
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(selectQuery), selectArgs...)
	return rows, total, err
}

func taskSearchSelectQuery(driver, tFilter, like, sort string) string {
	return fmt.Sprintf(`
		SELECT %s
		FROM (
			SELECT DISTINCT %s
			FROM tasks t
			LEFT JOIN task_repositories tr ON t.id = tr.task_id
			LEFT JOIN repositories r ON tr.repository_id = r.id
			WHERE t.workspace_id = ?%s
			AND (
				t.title %s ? ESCAPE '\' OR
				t.description %s ? ESCAPE '\' OR
				r.name %s ? ESCAPE '\' OR
				r.local_path %s ? ESCAPE '\'
			)
		) task_search
		ORDER BY %s
		LIMIT ? OFFSET ?
	`, taskProjectedColumns("task_search"), taskSelectColumns("t"), tFilter, like, like, like, like, taskListOrderBy(driver, "task_search", sort))
}

// scanSingleTask scans a single row into a Task.
func (r *Repository) scanSingleTask(row *sql.Row) (*models.Task, error) {
	task := &models.Task{}
	var metadata string
	var workflowAgentOverrides sql.NullString
	var workflowProfileSnapshot sql.NullString
	var workflowProfilePinning sql.NullString
	var archivedAt sql.NullTime
	var queuedAt sql.NullTime
	var identifier sql.NullString
	var externalID sql.NullString
	var externalIDSettledAt sql.NullTime
	err := row.Scan(
		&task.ID, &task.WorkspaceID, &task.InitialWorkspaceLayout, &task.WorkflowID, &task.WorkflowStepID, &workflowAgentOverrides, &workflowProfileSnapshot, &workflowProfilePinning,
		&task.Title, &task.Description, &task.FlagNote, &task.State, &task.Priority, &task.ExecutionGrade, &task.Position,
		&task.WIPAdmitted, &task.QueuedForStepID, &queuedAt,
		&metadata, &task.IsEphemeral, &task.ParentID, &task.Autopilot, &archivedAt, &task.ArchivedByCascadeID,
		&task.CreatedAt, &task.UpdatedAt,
		&task.AssigneeAgentProfileID, &task.AssigneeUserID, &task.Origin, &task.ProjectID, &task.AgentProjectID, &task.AgentProjectTier, &task.AgentProjectProfileID,
		&task.Labels, &identifier, &externalID, &externalIDSettledAt, &task.IsFromOffice,
	)
	if err != nil {
		return nil, err
	}
	if workflowAgentOverrides.Valid {
		task.WorkflowAgentOverrides, err = models.DecodeWorkflowAgentOverrides(workflowAgentOverrides.String)
		if err != nil {
			return nil, err
		}
	}
	if workflowProfileSnapshot.Valid {
		task.WorkflowProfileSnapshot, err = models.DecodeWorkflowProfileSnapshot(workflowProfileSnapshot.String)
		if err != nil {
			return nil, err
		}
	}
	if workflowProfilePinning.Valid {
		task.WorkflowProfilePinning = workflowProfilePinning.String
	}
	if archivedAt.Valid {
		task.ArchivedAt = &archivedAt.Time
	}
	if queuedAt.Valid {
		task.QueuedAt = &queuedAt.Time
	}
	if identifier.Valid {
		task.Identifier = identifier.String
	}
	if externalID.Valid {
		task.ExternalID = externalID.String
	}
	if externalIDSettledAt.Valid {
		task.ExternalIDSettledAt = &externalIDSettledAt.Time
	}
	_ = json.Unmarshal([]byte(metadata), &task.Metadata)
	return task, nil
}

// scanTasks is a helper to scan task rows
func (r *Repository) scanTasks(rows *sql.Rows) ([]*models.Task, error) {
	return r.scanTaskRows(rows, false)
}

func (r *Repository) scanTaskRows(rows *sql.Rows, includeEntryIdentity bool) ([]*models.Task, error) {
	var result []*models.Task
	for rows.Next() {
		task := &models.Task{}
		var metadata string
		var workflowAgentOverrides sql.NullString
		var workflowProfileSnapshot sql.NullString
		var workflowProfilePinning sql.NullString
		var archivedAt sql.NullTime
		var queuedAt sql.NullTime
		var identifier sql.NullString
		var externalID sql.NullString
		var externalIDSettledAt sql.NullTime
		destinations := []interface{}{
			&task.ID, &task.WorkspaceID, &task.InitialWorkspaceLayout, &task.WorkflowID, &task.WorkflowStepID, &workflowAgentOverrides, &workflowProfileSnapshot, &workflowProfilePinning,
			&task.Title, &task.Description, &task.FlagNote, &task.State, &task.Priority, &task.ExecutionGrade, &task.Position,
			&task.WIPAdmitted, &task.QueuedForStepID, &queuedAt,
			&metadata, &task.IsEphemeral, &task.ParentID, &task.Autopilot, &archivedAt, &task.ArchivedByCascadeID,
			&task.CreatedAt, &task.UpdatedAt,
			&task.AssigneeAgentProfileID, &task.AssigneeUserID, &task.Origin, &task.ProjectID, &task.AgentProjectID, &task.AgentProjectTier, &task.AgentProjectProfileID,
			&task.Labels, &identifier, &externalID, &externalIDSettledAt, &task.IsFromOffice,
		}
		if includeEntryIdentity {
			destinations = append(destinations, &task.WorkflowStepTransitionID)
		}
		err := rows.Scan(destinations...)
		if err != nil {
			return nil, err
		}
		if workflowAgentOverrides.Valid {
			task.WorkflowAgentOverrides, err = models.DecodeWorkflowAgentOverrides(workflowAgentOverrides.String)
			if err != nil {
				return nil, err
			}
		}
		if workflowProfileSnapshot.Valid {
			task.WorkflowProfileSnapshot, err = models.DecodeWorkflowProfileSnapshot(workflowProfileSnapshot.String)
			if err != nil {
				return nil, err
			}
		}
		if workflowProfilePinning.Valid {
			task.WorkflowProfilePinning = workflowProfilePinning.String
		}
		if archivedAt.Valid {
			task.ArchivedAt = &archivedAt.Time
		}
		if queuedAt.Valid {
			task.QueuedAt = &queuedAt.Time
		}
		if identifier.Valid {
			task.Identifier = identifier.String
		}
		if externalID.Valid {
			task.ExternalID = externalID.String
		}
		if externalIDSettledAt.Valid {
			task.ExternalIDSettledAt = &externalIDSettledAt.Time
		}
		_ = json.Unmarshal([]byte(metadata), &task.Metadata)
		result = append(result, task)
	}
	return result, rows.Err()
}

// GetTasksByIDs fetches multiple tasks in a single query. Missing IDs are
// silently omitted; result order is not guaranteed, so callers that need a
// specific order should reorder by ID themselves.
func (r *Repository) GetTasksByIDs(ctx context.Context, ids []string) ([]*models.Task, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var tasks []*models.Task
	for _, chunk := range chunkIDs(ids, sqliteMaxHostParams) {
		placeholders, args := buildInPlaceholders(chunk)
		query := fmt.Sprintf(`SELECT %s FROM tasks t WHERE t.id IN (%s)`,
			taskSelectColumns("t"), placeholders)
		rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
		if err != nil {
			return nil, err
		}
		chunkTasks, err := r.scanTasks(rows)
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, chunkTasks...)
	}
	return tasks, nil
}

// ArchiveTask sets the archived_at timestamp on a task
func (r *Repository) ArchiveTask(ctx context.Context, id string) error {
	now := time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{id}); err != nil {
		return err
	}
	if err := r.lockTaskStepForWrite(ctx, tx, id); err != nil {
		return err
	}
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE tasks SET archived_at = ?, updated_at = ? WHERE id = ?`), now, now, id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	if err := recordClosure(); err != nil {
		return err
	}
	sessions, err := r.taskQueueSessionsInTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := r.purgeTaskQueueInTx(ctx, tx, id, sessions, false); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.notifyTaskQueuePurged(ctx, id)
	return nil
}

// ArchiveTaskExact fences an archive against the observed task version and
// commits its operation identity with the archive marker and queue purge.
//
//nolint:cyclop,funlen // The archive transaction persists task, child, relation, and receipt effects together.
func (r *Repository) ArchiveTaskExact(
	ctx context.Context,
	taskID, workspaceID, expectedResourceVersion, operationID, payloadDigest string,
	claimFences ...models.TaskManagementClaimFence,
) (bool, error) {
	if taskID == "" || workspaceID == "" || expectedResourceVersion == "" || operationID == "" || payloadDigest == "" {
		return false, errors.New("exact task archive identity is incomplete")
	}
	expectedVersion, err := time.Parse(time.RFC3339Nano, expectedResourceVersion)
	if err != nil {
		return false, fmt.Errorf("invalid expected task archive version: %w", err)
	}
	if len(claimFences) > 1 {
		return false, errors.New("exact task archive accepts one management claim fence")
	}
	fence := models.TaskManagementClaimFence{}
	if len(claimFences) == 1 {
		fence = claimFences[0]
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{taskID}); err != nil {
		return false, err
	}
	if found, err := exactTaskCommandOperationInTx(ctx, tx, r.db.Rebind, workspaceID, taskID, operationID, payloadDigest); err != nil {
		return false, err
	} else if found {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if err := r.lockTaskStepForWrite(ctx, tx, taskID); err != nil {
		return false, err
	}
	var currentWorkspaceID string
	var currentVersion time.Time
	var archivedAt sql.NullTime
	query := `SELECT workspace_id, updated_at, archived_at FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&currentWorkspaceID, &currentVersion, &archivedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
		}
		return false, err
	}
	if currentWorkspaceID != workspaceID || !currentVersion.Equal(expectedVersion) || archivedAt.Valid {
		return false, repoerrors.ErrTaskVersionConflict
	}
	lockResult, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET updated_at = updated_at
		WHERE id = ? AND workspace_id = ? AND updated_at = ?
	`), taskID, workspaceID, currentVersion)
	if err != nil {
		return false, err
	}
	if affected, err := lockResult.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return false, err
		}
		return false, repoerrors.ErrTaskVersionConflict
	}
	if err := r.checkTaskManagementClaimFence(ctx, tx, taskID, fence); err != nil {
		return false, err
	}
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE tasks SET archived_at = ?, updated_at = ? WHERE id = ?`), now, now, taskID); err != nil {
		return false, err
	}
	if err := recordClosure(); err != nil {
		return false, err
	}
	sessions, err := r.taskQueueSessionsInTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	if err := r.purgeTaskQueueInTx(ctx, tx, taskID, sessions, false); err != nil {
		return false, err
	}
	resultVersion := now.UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO exact_task_command_operations (
			operation_id, workspace_id, task_id, payload_digest,
			result_resource_version, created_at
		) VALUES (?, ?, ?, ?, ?, ?)
	`), operationID, workspaceID, taskID, payloadDigest, resultVersion, now); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	r.notifyTaskQueuePurged(ctx, taskID)
	return false, nil
}

func (r *Repository) GetTaskCommandOperation(
	ctx context.Context,
	workspaceID, taskID, operationID, payloadDigest string,
) (string, bool, error) {
	var storedWorkspaceID, storedTaskID, storedDigest, resultVersion string
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT workspace_id, task_id, payload_digest, result_resource_version
		FROM exact_task_command_operations WHERE operation_id = ?
	`), operationID).Scan(&storedWorkspaceID, &storedTaskID, &storedDigest, &resultVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if storedWorkspaceID != workspaceID || storedTaskID != taskID || storedDigest != payloadDigest {
		return "", false, repoerrors.ErrTaskOperationConflict
	}
	return resultVersion, true, nil
}

func exactTaskCommandOperationInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	rebind func(string) string,
	workspaceID, taskID, operationID, payloadDigest string,
) (bool, error) {
	var storedWorkspaceID, storedTaskID, storedDigest string
	err := tx.QueryRowContext(ctx, rebind(`
		SELECT workspace_id, task_id, payload_digest
		FROM exact_task_command_operations WHERE operation_id = ?
	`), operationID).Scan(&storedWorkspaceID, &storedTaskID, &storedDigest)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if storedWorkspaceID != workspaceID || storedTaskID != taskID || storedDigest != payloadDigest {
		return false, repoerrors.ErrTaskOperationConflict
	}
	return true, nil
}

// ArchiveTaskIfActive is the CAS variant used by office task-handoffs
// cascade archives. The update only fires when the task is currently
// active (archived_at IS NULL); this lets the cascade walk all
// descendants and archive only the ones not already archived by an
// earlier (manual or cascade) archive. Returns whether the row was
// actually updated.
//
// cascadeID is stamped on the archived row so UnarchiveTaskByCascade
// can scope its restoration to exactly the tasks this cascade owned.
// Pass empty cascadeID to opt out of cascade tracking (single-task
// manual archive); the column will simply not get set.
func (r *Repository) ArchiveTaskIfActive(ctx context.Context, id, cascadeID string) (bool, error) {
	_, changed, err := r.ArchiveTaskIfActiveWithVacatedStep(ctx, id, cascadeID)
	return changed, err
}

// ArchiveTaskIfAutoArchiveEligible atomically archives a candidate returned
// by ListTasksForAutoArchive only while its task timestamp is unchanged and
// its current workflow step still has an active auto-archive policy.
func (r *Repository) ArchiveTaskIfAutoArchiveEligible(
	ctx context.Context,
	id string,
	expectedUpdatedAt time.Time,
	cascadeID string,
) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{id}); err != nil {
		return false, err
	}
	now := time.Now().UTC()
	query := fmt.Sprintf(`
		UPDATE tasks AS t
		SET archived_at = ?, archived_by_cascade_id = ?, updated_at = ?
		WHERE t.id = ? AND t.archived_at IS NULL AND t.updated_at = ?
			AND EXISTS (
				SELECT 1
				FROM workflow_steps ws
				WHERE ws.id = t.workflow_step_id
					AND ws.auto_archive_after_hours > 0
					AND t.updated_at <= %s
			)
	`, dialect.NowMinusHours(r.db.DriverName(), "ws.auto_archive_after_hours"))
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), now, cascadeID, now, id, expectedUpdatedAt)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := recordClosure(); err != nil {
		return false, err
	}
	sessions, err := r.taskQueueSessionsInTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	if err := r.purgeTaskQueueInTx(ctx, tx, id, sessions, false); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	r.notifyTaskQueuePurged(ctx, id)
	return true, nil
}

// ArchiveTaskIfActiveWithVacatedStep archives an active task and returns the
// workflow step read under the same task-row lock as the archive mutation.
func (r *Repository) ArchiveTaskIfActiveWithVacatedStep(
	ctx context.Context,
	id string,
	cascadeID string,
) (string, bool, error) {
	return r.archiveTaskIfActiveWithVacatedStep(ctx, id, cascadeID, "", "", time.Time{})
}

// ArchiveTaskIfActiveWithVacatedStepInWorkspace fences an externally
// admitted archive to the task's observed workspace at the row update.
func (r *Repository) ArchiveTaskIfActiveWithVacatedStepInWorkspace(
	ctx context.Context,
	id, cascadeID, expectedWorkspaceID string,
) (string, bool, error) {
	if expectedWorkspaceID == "" {
		return "", false, errors.New("expected workspace id is required")
	}
	return r.archiveTaskIfActiveWithVacatedStep(ctx, id, cascadeID, expectedWorkspaceID, "", time.Time{})
}

// ArchiveTaskIfActiveWithVacatedStepInWorkspaceAndVersion additionally fences
// the write to the workflow and updated_at observed by the caller. A move or
// edit after that observation loses the conditional update instead of
// archiving a task that no longer matches the requested blocker row.
func (r *Repository) ArchiveTaskIfActiveWithVacatedStepInWorkspaceAndVersion(
	ctx context.Context,
	id, cascadeID, expectedWorkspaceID, expectedWorkflowID string,
	expectedUpdatedAt time.Time,
) (string, bool, error) {
	if expectedWorkspaceID == "" || expectedWorkflowID == "" || expectedUpdatedAt.IsZero() {
		return "", false, errors.New("expected archive identity is required")
	}
	return r.archiveTaskIfActiveWithVacatedStep(
		ctx, id, cascadeID, expectedWorkspaceID, expectedWorkflowID, expectedUpdatedAt,
	)
}

func (r *Repository) archiveTaskIfActiveWithVacatedStep(
	ctx context.Context,
	id, cascadeID, expectedWorkspaceID, expectedWorkflowID string,
	expectedUpdatedAt time.Time,
) (string, bool, error) {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{id}); err != nil {
		return "", false, err
	}
	if err := r.lockTaskStepForWrite(ctx, tx, id); err != nil {
		return "", false, err
	}
	vacatedStepID, archived, err := r.archiveTaskRowInTx(
		ctx, tx, id, cascadeID, expectedWorkspaceID, expectedWorkflowID, expectedUpdatedAt,
	)
	if err != nil {
		return "", false, err
	}
	if !archived {
		return "", false, tx.Commit()
	}
	sessions, err := r.taskQueueSessionsInTx(ctx, tx, id)
	if err != nil {
		return "", false, err
	}
	if err := r.purgeTaskQueueInTx(ctx, tx, id, sessions, false); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	r.notifyTaskQueuePurged(ctx, id)
	return vacatedStepID, true, nil
}

func (r *Repository) archiveTaskRowInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id, cascadeID, expectedWorkspaceID, expectedWorkflowID string,
	expectedUpdatedAt time.Time,
) (string, bool, error) {
	_, vacatedStepID, found, err := r.readTaskStepInTx(ctx, tx, id)
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, r.requireTaskWorkspaceInTx(ctx, tx, id, expectedWorkspaceID)
	}
	now := time.Now().UTC()
	updateQuery := `
		UPDATE tasks SET archived_at = ?, archived_by_cascade_id = ?, updated_at = ?
		WHERE id = ? AND archived_at IS NULL
	`
	updateArgs := []interface{}{now, cascadeID, now, id}
	if expectedWorkspaceID != "" {
		updateQuery += taskWorkspaceFencePredicate
		updateArgs = append(updateArgs, expectedWorkspaceID)
	}
	if expectedWorkflowID != "" {
		updateQuery += " AND workflow_id = ?"
		updateArgs = append(updateArgs, expectedWorkflowID)
	}
	if !expectedUpdatedAt.IsZero() {
		updateQuery += " AND updated_at = ?"
		updateArgs = append(updateArgs, expectedUpdatedAt)
	}
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return "", false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(updateQuery), updateArgs...)
	if err != nil {
		return "", false, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		if err := r.requireTaskWorkspaceInTx(ctx, tx, id, expectedWorkspaceID); err != nil {
			return "", false, err
		}
	}
	if err := recordClosure(); err != nil {
		return "", false, err
	}
	return vacatedStepID, rows > 0, nil
}

// taskQueueSessionsInTx returns the task's authoritative session set (its
// task_sessions rows). Callers must capture it BEFORE any statement that
// deletes the task row: task_sessions cascades on task deletion, so a
// post-delete discovery returns nothing and a concurrent admission to an
// empty session could survive the purge.
func (r *Repository) taskQueueSessionsInTx(ctx context.Context, tx *sqlx.Tx, taskID string) ([]string, error) {
	var sessions []string
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`SELECT id FROM task_sessions WHERE task_id = ?`), taskID)
	if err != nil {
		return nil, fmt.Errorf("list task purge sessions: %w", err)
	}
	for rows.Next() {
		var sessionID string
		if err := rows.Scan(&sessionID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan task purge session: %w", err)
		}
		sessions = append(sessions, sessionID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate task purge sessions: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close task purge sessions: %w", err)
	}
	return sessions, nil
}

func (r *Repository) purgeTaskQueueInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	sessions []string,
	deleteTask bool,
) error {
	if deleteTask {
		for _, sessionID := range sessions {
			if err := r.releaseRuntimeReferenceUnlessRunningIn(ctx, tx, sessionID); err != nil {
				return err
			}
		}
	}
	r.notifyTaskQueuePurging(ctx, taskID)
	if dialect.IsPostgres(r.db.DriverName()) {
		return r.purgeTaskQueuePostgres(ctx, tx, taskID, sessions, deleteTask)
	}
	queuedIDs, err := r.archiveQueuedIDsOrNil(ctx, tx, taskID, deleteTask)
	if err != nil {
		if internaldb.IsMissingTableError(err) {
			return nil
		}
		return err
	}
	if _, err := messagequeue.PurgeTaskInTransaction(ctx, tx, r.db, taskID, sessions); err != nil {
		if internaldb.IsMissingTableError(err) {
			return nil
		}
		return err
	}
	if deleteTask {
		return nil
	}
	return r.releaseUnreferencedTaskAttachmentClaimsTx(ctx, tx, taskID, queuedIDs)
}

// purgeTaskQueuePostgres purges under a savepoint so a missing queue schema
// does not abort the enclosing archive/delete transaction. The attachment
// release runs after the savepoint is released, with no cursor open across
// statements on the single-connection transaction.
func (r *Repository) purgeTaskQueuePostgres(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	sessions []string,
	deleteTask bool,
) error {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT purge_task_queue"); err != nil {
		return err
	}
	queuedIDs, err := r.archiveQueuedIDsOrNil(ctx, tx, taskID, deleteTask)
	if err != nil {
		return r.abortPurgeSavepoint(ctx, tx, err)
	}
	if _, err := messagequeue.PurgeTaskInTransaction(ctx, tx, r.db, taskID, sessions); err != nil {
		return r.abortPurgeSavepoint(ctx, tx, err)
	}
	if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT purge_task_queue"); err != nil {
		return err
	}
	if deleteTask {
		return nil
	}
	return r.releaseUnreferencedTaskAttachmentClaimsTx(ctx, tx, taskID, queuedIDs)
}

// archiveQueuedIDsOrNil collects the pre-purge queued attachment set for the
// archive release. The delete path needs no ownership set. A missing queue
// schema means bare task storage with no queue-owned claims.
func (r *Repository) archiveQueuedIDsOrNil(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	deleteTask bool,
) (map[string]struct{}, error) {
	if deleteTask {
		return nil, nil
	}
	queuedIDs, err := r.queuedAttachmentIDsForTaskTx(ctx, tx, taskID)
	if err != nil {
		return nil, err
	}
	return queuedIDs, nil
}

// abortPurgeSavepoint rolls back the purge savepoint. A missing queue schema
// is not an archive failure: bare task repositories never had queue rows, so
// there is nothing queue-owned to release.
func (r *Repository) abortPurgeSavepoint(ctx context.Context, tx *sqlx.Tx, cause error) error {
	if _, rbErr := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT purge_task_queue"); rbErr != nil {
		return cause
	}
	if _, relErr := tx.ExecContext(ctx, "RELEASE SAVEPOINT purge_task_queue"); relErr != nil {
		return cause
	}
	if internaldb.IsMissingTableError(cause) {
		return nil
	}
	return cause
}

func (r *Repository) purgeQueueSessionPoliciesInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionIDs []string,
) error {
	// Queue policy storage is optional when task storage is used without the
	// queue repository. Probe before DELETE: PostgreSQL marks the transaction
	// failed after a missing-table statement even if the caller treats that
	// error as an optional no-op.
	present, err := internaldb.TableExists(tx, "queue_session_state")
	if err != nil {
		return fmt.Errorf("check queue session policy table: %w", err)
	}
	if !present {
		return nil
	}
	for _, sessionID := range sessionIDs {
		if _, err := tx.ExecContext(
			ctx,
			r.db.Rebind(`DELETE FROM queue_session_state WHERE session_id = ?`),
			sessionID,
		); err != nil {
			return fmt.Errorf("purge queue session policy for %s: %w", sessionID, err)
		}
	}
	return nil
}

// UnarchiveTaskByCascade clears archived_at + archived_by_cascade_id only
// when the row was archived by the named cascade. Manually-archived tasks
// (empty cascade id) and tasks owned by a different cascade are left
// untouched — fixing the resurrection bug where unarchiving a parent
// would also un-archive descendants the user had archived manually
// before the cascade ran.
func (r *Repository) UnarchiveTaskByCascade(ctx context.Context, id, cascadeID string) (bool, error) {
	return r.unarchiveTaskByCascadeInWorkspace(ctx, id, cascadeID, "")
}

// UnarchiveTaskByCascadeInWorkspace retains the observed task workspace
// through the locked cascade restore write.
func (r *Repository) UnarchiveTaskByCascadeInWorkspace(
	ctx context.Context,
	id, cascadeID, expectedWorkspaceID string,
) (bool, error) {
	if expectedWorkspaceID == "" {
		return false, errors.New("expected workspace id is required")
	}
	return r.unarchiveTaskByCascadeInWorkspace(ctx, id, cascadeID, expectedWorkspaceID)
}

func (r *Repository) unarchiveTaskByCascadeInWorkspace(
	ctx context.Context,
	id, cascadeID, expectedWorkspaceID string,
) (bool, error) {
	if cascadeID == "" {
		return false, fmt.Errorf("cascadeID is required")
	}
	return r.unarchiveTaskWithWorkspace(ctx, id, cascadeID, expectedWorkspaceID, true)
}

func (r *Repository) unarchiveTaskWithWorkspace(
	ctx context.Context,
	id, cascadeID, expectedWorkspaceID string,
	cascadeScoped bool,
) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{id}); err != nil {
		return false, err
	}
	changed, err := r.unarchiveTaskRowInTx(ctx, tx, id, cascadeID, expectedWorkspaceID, cascadeScoped)
	if err != nil {
		return false, err
	}
	if changed {
		if err := r.reopenTaskArchivedRecoveryBlocksTx(ctx, tx, id); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return changed, nil
}

// UnarchiveTask clears archived_at for a manually/legacy-archived task
// (no cascade stamp). The CAS guard on archived_by_cascade_id keeps a
// delayed manual unarchive from erasing a newer cascade archive that
// landed between the caller's read and this update — cascade-stamped
// rows are only restored via UnarchiveTaskByCascade. Returns whether a
// row was actually updated.
func (r *Repository) UnarchiveTask(ctx context.Context, id string) (bool, error) {
	return r.unarchiveTaskInWorkspace(ctx, id, "")
}

// UnarchiveTaskInWorkspace fences a manual restore to the admitted workspace.
func (r *Repository) UnarchiveTaskInWorkspace(
	ctx context.Context,
	id, expectedWorkspaceID string,
) (bool, error) {
	if expectedWorkspaceID == "" {
		return false, errors.New("expected workspace id is required")
	}
	return r.unarchiveTaskInWorkspace(ctx, id, expectedWorkspaceID)
}

func (r *Repository) unarchiveTaskInWorkspace(
	ctx context.Context,
	id, expectedWorkspaceID string,
) (bool, error) {
	return r.unarchiveTaskWithWorkspace(ctx, id, "", expectedWorkspaceID, false)
}

func (r *Repository) unarchiveTaskRowInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id, cascadeID, expectedWorkspaceID string,
	cascadeScoped bool,
) (bool, error) {
	locked, err := r.lockTaskArchiveLifecycleForWrite(ctx, tx, id)
	if err != nil {
		return false, err
	}
	if !locked {
		return false, r.requireTaskWorkspaceInTx(ctx, tx, id, expectedWorkspaceID)
	}
	if err := r.ensureArchiveCleanupAbsentInTx(ctx, tx, id); err != nil {
		return false, err
	}
	updateQuery, updateArgs := unarchiveTaskUpdate(cascadeID, id, cascadeScoped)
	if expectedWorkspaceID != "" {
		updateQuery += taskWorkspaceFencePredicate
		updateArgs = append(updateArgs, expectedWorkspaceID)
	}
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(updateQuery), updateArgs...)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return false, r.requireTaskWorkspaceInTx(ctx, tx, id, expectedWorkspaceID)
	}
	if err := recordClosure(); err != nil {
		return false, err
	}
	return true, nil
}

func unarchiveTaskUpdate(cascadeID, id string, cascadeScoped bool) (string, []interface{}) {
	updateQuery := `
		UPDATE tasks SET archived_at = NULL, archived_by_cascade_id = '', updated_at = ?
		WHERE id = ? AND archived_at IS NOT NULL
	`
	updateArgs := []interface{}{time.Now().UTC(), id}
	if cascadeScoped {
		updateQuery = `
			UPDATE tasks SET archived_at = NULL, archived_by_cascade_id = '', updated_at = ?
			WHERE id = ? AND archived_by_cascade_id = ?
		`
		updateArgs = append(updateArgs, cascadeID)
	} else {
		updateQuery += ` AND (archived_by_cascade_id = '' OR archived_by_cascade_id IS NULL)`
	}
	return updateQuery, updateArgs
}

func (r *Repository) requireTaskWorkspaceInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID, expectedWorkspaceID string,
) error {
	if expectedWorkspaceID == "" {
		return nil
	}
	matches, err := r.taskWorkspaceMatchesInTx(ctx, tx, taskID, expectedWorkspaceID)
	if err != nil {
		return err
	}
	if !matches {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	return nil
}

func (r *Repository) taskWorkspaceMatchesInTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID, expectedWorkspaceID string,
) (bool, error) {
	var workspaceID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), taskID).Scan(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return workspaceID == expectedWorkspaceID, nil
}

// lockTaskArchiveLifecycleForWrite orders archive state changes and reclaim
// insertion on the task row. lockTaskStepForWrite preserves the workflow-step
// lock order on Postgres; the no-op task update also reserves SQLite's writer
// before the archive-job check, matching recoveryclaim's cleanup insertion
// lock on both drivers.
func (r *Repository) lockTaskArchiveLifecycleForWrite(ctx context.Context, tx *sqlx.Tx, taskID string) (bool, error) {
	if err := r.lockTaskStepForWrite(ctx, tx, taskID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET updated_at = updated_at WHERE id = ?
	`), taskID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (r *Repository) ensureArchiveCleanupAbsentInTx(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	var operationID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT operation_id FROM task_resource_cleanup_jobs
		WHERE task_id = ? AND trigger IN (?, ?, ?)
			AND state IN (?, ?, ?, ?, ?)
		LIMIT 1
	`), taskID,
		models.TaskResourceCleanupTriggerArchive,
		models.TaskResourceCleanupTriggerCascadeArchive,
		models.TaskResourceCleanupTriggerArchiveReclaim,
		models.TaskResourceCleanupStatePrepared,
		models.TaskResourceCleanupStatePending,
		models.TaskResourceCleanupStateRunning,
		models.TaskResourceCleanupStateRetryWait,
		models.TaskResourceCleanupStateWaitingForClean,
	).Scan(&operationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check archive cleanup before unarchive: %w", err)
	}
	return fmt.Errorf("%w: task %s cleanup %s appeared during unarchive", repoerrors.ErrArchiveCleanupInProgress, taskID, operationID)
}

// ListTasksForAutoArchive returns tasks eligible for auto-archiving based on workflow step settings
func (r *Repository) ListTasksForAutoArchive(ctx context.Context) ([]*models.Task, error) {
	drv := r.ro.DriverName()
	query := fmt.Sprintf(`
		SELECT %s
		FROM tasks t
		JOIN workflow_steps ws ON ws.id = t.workflow_step_id
		WHERE ws.auto_archive_after_hours > 0
			AND t.archived_at IS NULL
			AND t.updated_at <= %s
	`, taskSelectColumns("t"), dialect.NowMinusHours(drv, "ws.auto_archive_after_hours"))
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListUnarchivedTasksWithActiveSessions returns the unarchived tasks that
// still have at least one task_sessions row in an active DB state
// (CREATED/STARTING/RUNNING/WAITING_FOR_INPUT). This is the candidate list
// for the session reconciliation sweep's active-task pass (see
// service.StartSessionReconciliationLoop): an active session on an
// unarchived task whose execution is absent from the in-memory execution
// store is left over from a lost actor (e.g. a backend restart) and must be
// detected or healed by the sweep, not by any request path. The sweep
// re-derives this list every pass, so tasks that regain a live execution
// between passes are simply no longer candidates.
func (r *Repository) ListUnarchivedTasksWithActiveSessions(ctx context.Context) ([]*models.Task, error) {
	rows, err := r.ro.QueryContext(ctx, `
		SELECT DISTINCT `+taskSelectColumns("t")+`
		FROM tasks t
		JOIN task_sessions ts ON ts.task_id = t.id
		WHERE t.archived_at IS NULL
			AND ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListArchivedTasksWithActiveSessions returns the IDs of archived tasks that
// still have at least one task_sessions row in an active DB state
// (CREATED/STARTING/RUNNING/WAITING_FOR_INPUT). This is the candidate list
// for the periodic reconciliation sweep (see
// service.StartSessionReconciliationLoop): finalizeCancelledSessions
// bounds its session-cancellation retry to a handful of attempts, so
// sustained SQLite writer contention can exhaust it and leave an archived
// task's sessions stuck active with no session.state_changed event ever
// delivered. The sweep re-derives this list every pass, so a later attempt
// recovers the task once the contention clears.
func (r *Repository) ListArchivedTasksWithActiveSessions(ctx context.Context) ([]string, error) {
	var ids []string
	err := r.ro.SelectContext(ctx, &ids, `
		SELECT DISTINCT t.id
		FROM tasks t
		JOIN task_sessions ts ON ts.task_id = t.id
		WHERE t.archived_at IS NOT NULL
			AND ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
	`)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListCoordinatorOriginTasks returns every task with origin "coordinator"
// (all workspaces when workspaceID is empty), ordered by id
// (docs/specs/coordinator/system-design/copilot.md#conversation-cleanup).
// Archived and unarchived tasks are both included: the coordinator deletion
// and startup cleanup callers both need to see and act on archived rows too.
// coordinator_id is read from the returned Metadata in Go, so this query has
// no dialect-specific JSON extraction.
func (r *Repository) ListCoordinatorOriginTasks(ctx context.Context, workspaceID string) ([]*models.Task, error) {
	query := fmt.Sprintf(`SELECT %s FROM tasks t WHERE t.origin = ?`, taskSelectColumns("t"))
	args := []interface{}{models.TaskOriginCoordinator}
	if workspaceID != "" {
		query += " AND t.workspace_id = ?"
		args = append(args, workspaceID)
	}
	query += " ORDER BY t.id"
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// isSafeMetadataKey reports whether s is a safe JSON metadata key to splice
// into a json_extract path. The key is concatenated into the SQL text (it
// cannot be a bind parameter inside the '$.<key>' path literal), so it must be
// constrained to a fixed identifier alphabet to keep the query injection-safe.
// Callers pass compile-time constants today (WatcherSource.WatchMetadataKey),
// but validating here keeps the repository safe regardless of caller.
func isSafeMetadataKey(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_':
		default:
			return false
		}
	}
	return true
}

// CountOpenWatcherCreatedTasks returns the number of open watcher-created tasks
// for a single watch, identified by the task-metadata key the integration
// writes (metadataKey, e.g. "sentry_issue_watch_id") and the watch id. "Open"
// means non-archived AND not in a terminal state (COMPLETED, FAILED,
// CANCELLED). Distinct integrations use distinct metadata keys, so counts are
// naturally scoped per integration without this repository knowing which
// integrations exist — the caller supplies the key.
//
// An empty watchID returns (0, nil) — no watch to count. A malformed
// metadataKey (not a bare [A-Za-z0-9_] identifier) returns an error rather
// than silently counting nothing, so a wiring bug surfaces in the logs (the
// throttle gate fails open on the error).
func (r *Repository) CountOpenWatcherCreatedTasks(ctx context.Context, metadataKey, watchID string) (int, error) {
	if watchID == "" {
		return 0, nil
	}
	if !isSafeMetadataKey(metadataKey) {
		return 0, fmt.Errorf("invalid watcher metadata key %q", metadataKey)
	}
	query := r.ro.Rebind(fmt.Sprintf(`
		SELECT COUNT(*) FROM tasks
		WHERE archived_at IS NULL
			AND state NOT IN (?, ?, ?)
			AND %s = ?
	`, dialect.JSONExtract(r.ro.DriverName(), "metadata", metadataKey)))
	var n int
	if err := r.ro.QueryRowxContext(ctx, query,
		v1.TaskStateCompleted, v1.TaskStateFailed, v1.TaskStateCancelled, watchID,
	).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// UpdateTaskState updates the state of a task
func (r *Repository) UpdateTaskState(ctx context.Context, id string, state v1.TaskState) error {
	return r.updateTaskState(ctx, id, state, nil)
}

func (r *Repository) UpdateTaskStateWithCompletionAdmission(ctx context.Context, id string, state v1.TaskState, admission *completion.Admission) error {
	return r.updateTaskState(ctx, id, state, admission)
}

func (r *Repository) updateTaskState(ctx context.Context, id string, state v1.TaskState, admission *completion.Admission) error {
	if admission != nil {
		_, _, _, err := r.updateHumanTaskState(ctx, id, state, admission)
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var currentState v1.TaskState
	var workflowID, stepID string
	query := `SELECT state, workflow_id, workflow_step_id FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), id).Scan(&currentState, &workflowID, &stepID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrTaskNotFound, id)
		}
		return err
	}
	if err := r.guardTaskCompletionStateTx(ctx, tx, id, currentState, state, workflowID, stepID); err != nil {
		return err
	}
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE tasks SET state = ?, updated_at = ? WHERE id = ?`), state, r.nowUTC(), id); err != nil {
		return err
	}
	if err := recordClosure(); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateTaskStateIfWorkflowStep atomically checks the current workflow step,
// applies completion guards, and writes the new state.
func (r *Repository) UpdateTaskStateIfWorkflowStep(
	ctx context.Context, taskID, expectedStepID string, state v1.TaskState,
) (bool, error) {
	return r.updateTaskStateIfWorkflowStep(ctx, taskID, expectedStepID, nil, state)
}

// UpdateTaskStateIfWorkflowStepAndState atomically checks the observed task
// state and workflow step before applying a state transition.
func (r *Repository) UpdateTaskStateIfWorkflowStepAndState(
	ctx context.Context, taskID, expectedStepID string,
	expectedState, state v1.TaskState,
) (bool, error) {
	return r.updateTaskStateIfWorkflowStep(ctx, taskID, expectedStepID, &expectedState, state)
}

func (r *Repository) updateTaskStateIfWorkflowStep(
	ctx context.Context, taskID, expectedStepID string,
	expectedState *v1.TaskState, state v1.TaskState,
) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	query := `SELECT state, workflow_id, workflow_step_id FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	var currentState v1.TaskState
	var workflowID, stepID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&currentState, &workflowID, &stepID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
		}
		return false, err
	}
	if stepID != expectedStepID || (expectedState != nil && currentState != *expectedState) {
		return false, nil
	}
	if err := r.guardTaskCompletionStateTx(ctx, tx, taskID, currentState, state, workflowID, stepID); err != nil {
		return false, err
	}
	updateQuery := `UPDATE tasks SET state = ?, updated_at = ?
		WHERE id = ? AND COALESCE(workflow_step_id, '') = ?`
	args := []any{state, r.nowUTC(), taskID, expectedStepID}
	if expectedState != nil {
		updateQuery += ` AND state = ?`
		args = append(args, *expectedState)
	}
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(updateQuery), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 0 {
		return false, tx.Commit()
	}
	if err := recordClosure(); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// UpdateTaskStateIfSessionState atomically ties a task-state write to the
// current state of one owning session and to the task remaining unarchived.
// The task-state predicate makes the returned old state authoritative for
// task.state_changed events; a concurrent task or session write retries with
// a fresh snapshot or makes this update a no-op.
func (r *Repository) UpdateTaskStateIfSessionState(
	ctx context.Context,
	taskID, sessionID string,
	expectedSessionState models.TaskSessionState,
	state v1.TaskState,
) (v1.TaskState, bool, error) {
	return r.updateTaskStateIfSessionState(
		ctx, taskID, sessionID, expectedSessionState, state, false,
	)
}

// UpdateTaskStateIfPrimarySessionState additionally requires the named
// session to remain primary.
func (r *Repository) UpdateTaskStateIfPrimarySessionState(
	ctx context.Context,
	taskID, sessionID string,
	expectedSessionState models.TaskSessionState,
	state v1.TaskState,
) (v1.TaskState, bool, error) {
	return r.updateTaskStateIfSessionState(
		ctx, taskID, sessionID, expectedSessionState, state, true,
	)
}

func (r *Repository) updateTaskStateIfSessionState(
	ctx context.Context,
	taskID, sessionID string,
	expectedSessionState models.TaskSessionState,
	state v1.TaskState,
	requirePrimary bool,
) (v1.TaskState, bool, error) {
	for attempt := range updateTaskStateIfNotArchivedMaxAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", false, ctx.Err()
			case <-time.After(updateTaskStateIfNotArchivedBackoff):
			}
		}
		oldState, updated, retry, err := r.tryUpdateTaskStateIfSessionState(
			ctx, taskID, sessionID, expectedSessionState, state, requirePrimary,
		)
		if err != nil || !retry {
			return oldState, updated, err
		}
	}
	return "", false, fmt.Errorf("update task state if session state: exceeded %d attempts for task %s",
		updateTaskStateIfNotArchivedMaxAttempts, taskID)
}

func (r *Repository) tryUpdateTaskStateIfSessionState(
	ctx context.Context,
	taskID, sessionID string,
	expectedSessionState models.TaskSessionState,
	state v1.TaskState,
	requirePrimary bool,
) (oldState v1.TaskState, updated, retry bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var archivedAt sql.NullTime
	var currentSessionState models.TaskSessionState
	var currentSessionIsPrimary bool
	var workflowID, stepID string
	err = tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT tasks.state, tasks.archived_at, task_sessions.state, task_sessions.is_primary,
			tasks.workflow_id, tasks.workflow_step_id
		FROM tasks
		JOIN task_sessions ON task_sessions.task_id = tasks.id
		WHERE tasks.id = ? AND task_sessions.id = ?
	`), taskID, sessionID).Scan(&oldState, &archivedAt, &currentSessionState, &currentSessionIsPrimary, &workflowID, &stepID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	if oldState == v1.TaskStateCompleted &&
		(state == v1.TaskStateInProgress || state == v1.TaskStateFailed) {
		return oldState, false, false, nil
	}
	if archivedAt.Valid || currentSessionState != expectedSessionState ||
		(requirePrimary && !currentSessionIsPrimary) {
		return oldState, false, false, nil
	}
	if err := r.guardTaskCompletionStateTx(ctx, tx, taskID, oldState, state, workflowID, stepID); err != nil {
		return oldState, false, false, err
	}
	requirePrimaryValue := 0
	if requirePrimary {
		requirePrimaryValue = 1
	}

	recordClosure, err := r.trackTaskClosureTx(ctx, tx, taskID)
	if err != nil {
		return "", false, false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks
		SET state = ?, updated_at = ?
		WHERE id = ?
		  AND state = ?
		  AND archived_at IS NULL
		  AND EXISTS (
			SELECT 1
			FROM task_sessions
			WHERE task_sessions.id = ?
			  AND task_sessions.task_id = tasks.id
			  AND task_sessions.state = ?
			  AND (? = 0 OR task_sessions.is_primary = 1)
		  )
	`), state, time.Now().UTC(), taskID, oldState, sessionID, expectedSessionState, requirePrimaryValue)
	if err != nil {
		if isRetryableStateRaceError(err) {
			return oldState, false, true, nil
		}
		return "", false, false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return "", false, false, err
	}
	if rows == 0 {
		return oldState, false, true, nil
	}
	if err := recordClosure(); err != nil {
		return "", false, false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, false, err
	}
	return oldState, true, false, nil
}

// RestoreTaskMessageRollbackIfSessionState atomically restores the two task
// fields changed by message_task's on-turn-start preparation, but only while
// both the owning session and prepared task state still match the rollback's
// observed state. A later independent task update therefore cannot be rewound.
func (r *Repository) RestoreTaskMessageRollbackIfSessionState(
	ctx context.Context,
	task *models.Task,
	sessionID string,
	expectedSessionState models.TaskSessionState,
	expectedTaskState v1.TaskState,
	expectedWorkflowStepID string,
) (bool, error) {
	if task == nil {
		return false, errors.New("restore task message rollback: task is nil")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	fromWorkflowID, fromStepID, _, err := r.readTaskStepInTx(ctx, tx, task.ID)
	if err != nil {
		return false, err
	}
	// See updateTaskTx's comment: stamped after the transactional lock, not
	// before BeginTx, so occurred_at reflects true commit-serialization order
	// under concurrent Postgres callers.
	updatedAt := time.Now().UTC()

	recordClosure, err := r.trackTaskClosureTx(ctx, tx, task.ID)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks
		SET state = ?, workflow_step_id = ?, updated_at = ?
		WHERE id = ?
		  AND state = ?
		  AND workflow_step_id = ?
		  AND EXISTS (
			SELECT 1
			FROM task_sessions
			WHERE task_sessions.id = ?
			  AND task_sessions.task_id = tasks.id
			  AND task_sessions.state = ?
		  )
	`), task.State, task.WorkflowStepID, updatedAt, task.ID, expectedTaskState, expectedWorkflowStepID, sessionID, expectedSessionState)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 0 {
		return false, tx.Commit()
	}
	if err := recordClosure(); err != nil {
		return false, err
	}
	// workflow_id is not part of this UPDATE — a rollback restore only moves
	// the step, never the workflow — so to_workflow_id equals from_workflow_id.
	transitionID, err := r.recordStepTransition(ctx, tx, stepTransitionInput{
		taskID:             task.ID,
		fromWorkflowID:     fromWorkflowID,
		fromWorkflowStepID: fromStepID,
		toWorkflowID:       fromWorkflowID,
		toWorkflowStepID:   task.WorkflowStepID,
		occurredAt:         updatedAt,
	})
	if err != nil {
		return false, err
	}
	task.WorkflowStepTransitionID = transitionID
	entryID := formatEntryID(transitionID)
	if transitionID != 0 {
		task.FromWorkflowID = fromWorkflowID
		task.FromStepID = fromStepID
	} else {
		task.FromWorkflowID = ""
		task.FromStepID = ""
	}
	if err := syncRunnerInTx(ctx, tx, r.db.Rebind, task.WorkflowStepID, task.ID, task.AssigneeAgentProfileID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	task.UpdatedAt = updatedAt
	r.dispatchStepEntry(ctx, task.ID, fromWorkflowID, task.WorkflowStepID, entryID, 0)
	return true, nil
}

// UpdateTaskStateIfCurrentIn transitions state inside a transaction, re-checking
// the current state on write so concurrent handlers cannot clobber a task that
// moved out of allowed between read and update. The write is also scoped to
// archived_at IS NULL: if ArchiveTask commits between the caller's earlier
// archived-state guard and this call, the archived_at check in the UPDATE's
// WHERE clause (not just the state check) makes the no-op atomic, so a late
// runtime write can never resurrect an archived task's state.
func (r *Repository) UpdateTaskStateIfCurrentIn(
	ctx context.Context, id string, state v1.TaskState, allowed []v1.TaskState,
) (v1.TaskState, bool, error) {
	if len(allowed) == 0 {
		return "", false, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()

	var currentState v1.TaskState
	var workflowID, stepID string
	err = tx.QueryRowContext(ctx, r.db.Rebind(`SELECT state, workflow_id, workflow_step_id FROM tasks WHERE id = ?`), id).Scan(&currentState, &workflowID, &stepID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
		}
		return "", false, err
	}
	if !taskStateInSet(currentState, allowed) {
		return currentState, false, nil
	}
	if err := r.guardTaskCompletionStateTx(ctx, tx, id, currentState, state, workflowID, stepID); err != nil {
		return currentState, false, err
	}

	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return "", false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET state = ?, updated_at = ?
		WHERE id = ? AND state = ? AND archived_at IS NULL
	`), state, time.Now().UTC(), id, currentState)
	if err != nil {
		return "", false, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return currentState, false, nil
	}
	if err := recordClosure(); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	return currentState, true, nil
}

// updateTaskStateIfNotArchivedMaxAttempts bounds the optimistic-retry loop in
// UpdateTaskStateIfNotArchived. A retry only fires when another writer
// changed tasks.state (not archived_at) in the gap between this method's
// read and its write; real contention on a single task's state column is
// rare enough that a handful of attempts is generous headroom, not a
// meaningful latency risk. updateTaskStateIfNotArchivedBackoff is a fixed
// delay between attempts, giving the concurrent writer time to finish
// (commit or roll back) before the next attempt re-reads — without it, a
// tight spin-retry can exhaust every attempt in well under a millisecond,
// faster than any real concurrent write completes.
const (
	updateTaskStateIfNotArchivedMaxAttempts = 8
	updateTaskStateIfNotArchivedBackoff     = 15 * time.Millisecond
)

// UpdateTaskStateIfNotArchived atomically transitions state unless the task
// is archived — no prior-state constraint, unlike UpdateTaskStateIfCurrentIn.
// IN_PROGRESS writes (unlike the REVIEW CAS) are legitimately reachable from
// many prior states, so there is no "allowed" set to check; the only
// invariant that must hold atomically is archived_at IS NULL. Closes the
// same TOCTOU window as UpdateTaskStateIfCurrentIn: if ArchiveTask commits
// between a caller's earlier archived-state guard and this call, the
// archived_at check inside the transaction (not just the caller's read)
// makes the no-op atomic. Returns the pre-update state and whether a row
// was modified.
//
// The UPDATE's WHERE clause also pins state = currentState (the value read
// moments earlier in the same transaction), so the returned "pre-update
// state" is never stale: without that pin, a concurrent state write landing
// between the SELECT and the UPDATE would still match archived_at IS NULL
// alone, silently clobbering the newer state while this method kept
// reporting the old (now wrong) value as the pre-update state — which the
// service layer publishes as the task.state_changed event's old_state
// (CodeRabbit review on PR #1706). Losing the race on state (rows==0 while
// the row is still unarchived) means state moved, not that the row is gone
// or archived, so this is optimistic-concurrency-retried rather than
// treated as a no-op — an IN_PROGRESS write has no prior-state restriction
// to honor, so it always still applies once the retry re-reads a fresh
// state.
func (r *Repository) UpdateTaskStateIfNotArchived(
	ctx context.Context, id string, state v1.TaskState,
) (v1.TaskState, bool, error) {
	for attempt := range updateTaskStateIfNotArchivedMaxAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", false, ctx.Err()
			case <-time.After(updateTaskStateIfNotArchivedBackoff):
			}
		}
		currentState, updated, retry, err := r.tryUpdateTaskStateIfNotArchived(ctx, id, state)
		if err != nil || !retry {
			return currentState, updated, err
		}
	}
	return "", false, fmt.Errorf("update task state if not archived: exceeded %d attempts for task %s",
		updateTaskStateIfNotArchivedMaxAttempts, id)
}

// tryUpdateTaskStateIfNotArchived is one attempt of the optimistic-retry loop
// above. retry=true means the state changed concurrently while the row
// stayed unarchived — the caller should re-read and try again.
func (r *Repository) tryUpdateTaskStateIfNotArchived(
	ctx context.Context, id string, state v1.TaskState,
) (currentState v1.TaskState, updated, retry bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var archivedAt sql.NullTime
	var workflowID, stepID string
	err = tx.QueryRowContext(ctx, r.db.Rebind(`SELECT state, archived_at, workflow_id, workflow_step_id FROM tasks WHERE id = ?`), id).
		Scan(&currentState, &archivedAt, &workflowID, &stepID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, false, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
		}
		return "", false, false, err
	}
	if archivedAt.Valid {
		return currentState, false, false, nil
	}
	if err := r.guardTaskCompletionStateTx(ctx, tx, id, currentState, state, workflowID, stepID); err != nil {
		return currentState, false, false, err
	}

	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return "", false, false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET state = ?, updated_at = ?
		WHERE id = ? AND state = ? AND archived_at IS NULL
	`), state, time.Now().UTC(), id, currentState)
	if err != nil {
		if isRetryableStateRaceError(err) {
			// SQLite (under WAL) can refuse to upgrade this transaction's
			// already-established read snapshot to a writer once another
			// connection committed a conflicting write in between — it
			// returns SQLITE_BUSY ("database is locked") on the UPDATE
			// itself rather than a clean 0-rows-affected. Same underlying
			// condition as the rows==0 branch below: retry with a fresh
			// transaction/snapshot instead of surfacing a transient error.
			return currentState, false, true, nil
		}
		return "", false, false, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		// archived_at IS NULL was true moments ago (checked above, inside
		// this same transaction) — a concurrent writer changed state, not
		// archived_at. Retry with a fresh read rather than reporting a
		// stale old-state/no-op.
		return currentState, false, true, nil
	}
	if err := recordClosure(); err != nil {
		return "", false, false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, false, err
	}
	return currentState, true, false, nil
}

// isRetryableStateRaceError reports whether err is a database-level
// contention error rather than a genuine failure: SQLite's WAL snapshot
// conflict (a write following a read in the same transaction, after
// another connection committed a conflicting write — surfaces as
// SQLITE_BUSY/"database is locked" on the write itself, not a clean
// 0-rows-affected), or a Postgres serialization/deadlock/lock-timeout
// error. UpdateTaskStateIfNotArchived's retry loop treats this the same as
// rows==0: the underlying condition (another writer changed the row) is
// exactly the one it already retries for.
func isRetryableStateRaceError(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "40001", "40P01", "55P03": // serialization_failure, deadlock_detected, lock_not_available
			return true
		}
		return false
	}
	s := err.Error()
	return strings.Contains(s, "database is locked") || strings.Contains(s, "database table is locked")
}

func taskStateInSet(state v1.TaskState, allowed []v1.TaskState) bool {
	for _, candidate := range allowed {
		if state == candidate {
			return true
		}
	}
	return false
}

// ListTasksByProject returns all non-archived, non-ephemeral tasks for a project.
func (r *Repository) ListTasksByProject(ctx context.Context, projectID string) ([]*models.Task, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE t.project_id = ? AND t.archived_at IS NULL AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.created_at ASC
	`), projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListTasksByAssignee returns all non-archived, non-ephemeral tasks assigned to an agent.
// The lookup goes through the runner participant projection so it picks
// up both per-task overrides and step-primary fallbacks (ADR 0005 Wave F).
func (r *Repository) ListTasksByAssignee(ctx context.Context, agentInstanceID string) ([]*models.Task, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSelectColumns("t")+`
		FROM tasks t
		WHERE `+runnerProjection("t")+` = ?
		  AND t.archived_at IS NULL AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		ORDER BY t.created_at ASC
	`), agentInstanceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// ListTaskTree returns a flat list of non-archived tasks for a workspace, suitable for
// building a tree using each task's ParentID field.
func (r *Repository) ListTaskTree(ctx context.Context, workspaceID string, filters models.TaskTreeFilters) ([]*models.Task, error) {
	query := `SELECT ` + taskSelectColumns("t") + ` FROM tasks t WHERE t.workspace_id = ? AND t.archived_at IS NULL AND t.is_ephemeral = 0` + andNotAutomationOriginT
	args := []interface{}{workspaceID}

	if filters.ProjectID != "" {
		query += " AND t.project_id = ?"
		args = append(args, filters.ProjectID)
	}
	if filters.AssigneeID != "" {
		query += " AND " + runnerProjection("t") + " = ?"
		args = append(args, filters.AssigneeID)
	}
	if filters.WorkflowID != "" {
		query += " AND t.workflow_id = ?"
		args = append(args, filters.WorkflowID)
	}
	if filters.Origin != "" {
		query += " AND t.origin = ?"
		args = append(args, filters.Origin)
	}
	query += " ORDER BY t.created_at ASC"

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTasks(rows)
}

// IncrementTaskSequence atomically increments the workspace task_sequence and returns the new value.
func (r *Repository) IncrementTaskSequence(ctx context.Context, workspaceID string) (int, error) {
	var seq int
	err := r.db.QueryRowContext(ctx, r.db.Rebind(`
		UPDATE workspaces SET task_sequence = task_sequence + 1
		WHERE id = ?
		RETURNING task_sequence
	`), workspaceID).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("increment task sequence for workspace %s: %w", workspaceID, err)
	}
	return seq, nil
}

// GetWorkspaceTaskPrefix returns the task prefix and office workflow ID for a workspace.
func (r *Repository) GetWorkspaceTaskPrefix(ctx context.Context, workspaceID string) (prefix, officeWorkflowID string, err error) {
	err = r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT COALESCE(task_prefix, 'KAN'), COALESCE(office_workflow_id, '')
		FROM workspaces WHERE id = ?
	`), workspaceID).Scan(&prefix, &officeWorkflowID)
	return
}
