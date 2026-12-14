package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/completion"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/hierarchy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

type taskFieldMetadataOmittedKey struct{}
type taskFieldExecutionGradeSuppliedKey struct{}

// UpdateTaskFieldsWithParentAdmission applies only supplied fields to the
// current row after workspace, step and task-row serialization.
func (r *Repository) UpdateTaskFieldsWithParentAdmission(ctx context.Context, id string, update models.TaskFieldUpdate, validate hierarchy.TaskParentValidator) (*models.TaskFieldUpdateResult, error) {
	return r.updateTaskFieldsWithParentAdmission(ctx, id, update, validate, nil)
}

func (r *Repository) UpdateTaskFieldsWithParentAdmissionAndCompletionAdmission(ctx context.Context, id string, update models.TaskFieldUpdate, validate hierarchy.TaskParentValidator, admission *completion.Admission) (*models.TaskFieldUpdateResult, error) {
	return r.updateTaskFieldsWithParentAdmission(ctx, id, update, validate, admission)
}

func (r *Repository) updateTaskFieldsWithParentAdmission(ctx context.Context, id string, update models.TaskFieldUpdate, validate hierarchy.TaskParentValidator, admission *completion.Admission) (*models.TaskFieldUpdateResult, error) {
	fieldTx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, err
	}
	tx := fieldTx.Tx
	defer func() { _ = tx.Rollback() }()
	task, err := r.lockTaskFieldUpdate(ctx, tx, id, update)
	if err != nil {
		return nil, err
	}
	detached := false
	if update.OfficeEditScope != nil {
		task, detached, err = r.prepareOfficeTaskEdit(ctx, fieldTx, task, update)
		if err != nil {
			return nil, err
		}
	}
	if update.ParentID != nil {
		if err := validate(ctx, taskHierarchyReader{r, tx}, task, *update.ParentID); err != nil {
			return nil, err
		}
	}
	result := &models.TaskFieldUpdateResult{
		Task: task, PriorState: task.State, PriorWorkflowStepID: task.WorkflowStepID,
		ParentChanged: update.ParentID != nil && *update.ParentID != task.ParentID,
	}
	currentMetadata := task.Metadata
	applyTaskFieldUpdate(task, update)
	preserveHierarchyWorkspace(task, currentMetadata)
	if result.ParentChanged {
		workspace, _ := currentMetadata["workspace"].(map[string]interface{})
		if workspace["mode"] == taskWorkspaceModeInheritParent {
			preserveWorkspaceIdentity(task, workspace, taskWorkspaceModeSharedGroup)
		}
	}
	updateCtx := context.WithValue(ctx, admittedTaskParentKey{}, task.ParentID)
	updateCtx = context.WithValue(updateCtx, taskFieldMetadataOmittedKey{}, update.Metadata == nil)
	updateCtx = context.WithValue(updateCtx, taskFieldExecutionGradeSuppliedKey{}, update.ExecutionGrade != nil)
	preservePosition := update.Position == nil
	entry, marker, err := r.updateTaskTx(updateCtx, tx, task, "", preservePosition, preservePosition, nil, admission)
	if err != nil {
		return nil, err
	}
	if update.FlagNote != nil {
		task.FlagNote = strings.TrimSpace(*update.FlagNote)
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE tasks SET flag_note = ? WHERE id = ?`), task.FlagNote, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	r.dispatchStepEntry(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, entry, marker)
	result.ParentChanged = result.ParentChanged || detached
	return result, nil
}

func (r *Repository) lockTaskFieldUpdate(ctx context.Context, tx *sql.Tx, id string, update models.TaskFieldUpdate) (*models.Task, error) {
	ids := []string{id}
	if update.ParentID != nil {
		ids = append(ids, *update.ParentID)
	}
	if err := r.lockTaskHierarchy(ctx, tx, nil, ids); err != nil {
		return nil, err
	}
	if scope, ok := models.ChatTaskWriteScopeFromContext(ctx); ok {
		if err := r.checkChatTaskWrites(ctx, tx, scope, ids); err != nil {
			return nil, err
		}
	}
	destination := &models.Task{ID: id}
	if update.WorkflowStepID != nil {
		destination.WorkflowStepID = *update.WorkflowStepID
	}
	if err := r.lockTaskUpdateSteps(ctx, tx, destination); err != nil {
		return nil, err
	}
	task, err := r.readLockedTaskForUpdate(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if update.ExpectedWorkspaceID != "" && task.WorkspaceID != update.ExpectedWorkspaceID {
		return nil, repoerrors.ErrTaskVersionConflict
	}
	if update.ExpectedUpdatedAt != nil && !task.UpdatedAt.Equal(*update.ExpectedUpdatedAt) {
		return nil, repoerrors.ErrTaskVersionConflict
	}
	return task, nil
}

func (r *Repository) readLockedTaskForUpdate(ctx context.Context, tx *sql.Tx, id string) (*models.Task, error) {
	query := `SELECT ` + taskSelectColumns("t") + ` FROM tasks t WHERE t.id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	task, err := r.scanSingleTask(tx.QueryRowContext(ctx, r.db.Rebind(query), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	return task, err
}

func applyTaskFieldUpdate(task *models.Task, update models.TaskFieldUpdate) {
	if update.ExecutionGrade != nil {
		task.ExecutionGrade = *update.ExecutionGrade
	}
	if update.Description != nil {
		task.Description = *update.Description
	}
	if update.Priority != nil {
		task.Priority = *update.Priority
	}
	if update.State != nil {
		task.State = *update.State
	}
	if update.WorkflowStepID != nil {
		task.WorkflowStepID = *update.WorkflowStepID
	}
	if update.Position != nil {
		task.Position = *update.Position
	}
	if update.ParentID != nil {
		task.ParentID = *update.ParentID
	}
	if update.AssigneeUserID != nil {
		task.AssigneeUserID = *update.AssigneeUserID
	}
	if update.Metadata != nil {
		task.Metadata = models.ProtectedTaskMetadataUpdate(task.Metadata, update.Metadata)
	}
	if update.Title != nil {
		task.Title = *update.Title
		delete(task.Metadata, models.MetaKeyAgentTitlePending)
		delete(task.Metadata, models.MetaKeyAgentTitleOwnerSessionID)
	}
}
