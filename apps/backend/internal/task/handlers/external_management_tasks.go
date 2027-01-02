package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/archivecascade"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// UpdateTask implements PATCH /workspaces/{workspace_id}/tasks/{task_id}.
func (h *TaskHandlers) UpdateTask(c *gin.Context, workspaceID, taskID string) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalTaskWorkspaceOperation(c, taskID, workspaceID, binding) {
		return
	}
	var body apiv1.TaskUpdateRequest
	if !decodeExternalTaskJSON(c, &body) {
		return
	}
	if body.State != nil && !body.State.Valid() {
		writeExternalError(c, http.StatusBadRequest, "invalid task state")
		return
	}
	updated, err := h.service.UpdateTaskAsHuman(c.Request.Context(), taskID, &service.UpdateTaskRequest{
		ExpectedWorkspaceID: workspaceID,
		ExpectedUpdatedAt:   body.ExpectedUpdatedAt,
		Title:               trimExternalString(body.Title),
		Description:         trimExternalString(body.Description),
		FlagNote:            body.FlagNote,
		Priority:            body.Priority,
		ExecutionGrade:      body.ExecutionGrade,
		State:               externalTaskState(body.State),
		ParentID:            body.ParentId,
		AssigneeUserID:      body.AssigneeUserId,
	})
	if err != nil {
		h.writeExternalTaskMutationError(c, err)
		return
	}
	projected, ok := h.externalTaskProjection(c, updated)
	if !ok {
		return
	}
	h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "updateTask", "updated")
	c.JSON(http.StatusOK, projected)
}

// MoveTask implements POST /workspaces/{workspace_id}/tasks/{task_id}/move.
func (h *TaskHandlers) MoveTask(c *gin.Context, workspaceID, taskID string) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalTaskWorkspaceOperation(c, taskID, workspaceID, binding) {
		return
	}
	var body apiv1.TaskMoveRequest
	if !decodeExternalTaskJSON(c, &body) {
		return
	}
	if body.WorkflowId == "" || body.WorkflowStepId == "" {
		writeExternalError(c, http.StatusBadRequest, "workflow_id and workflow_step_id are required")
		return
	}
	snapshot, err := h.service.GetTask(c.Request.Context(), taskID)
	if err != nil {
		h.writeExternalTaskMutationError(c, err)
		return
	}
	if snapshot == nil || snapshot.WorkspaceID != workspaceID {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return
	}
	position := 0
	if body.Position != nil {
		position = *body.Position
	}
	expectedWorkflowID := snapshot.WorkflowID
	result, err := h.service.MoveTaskWithOptions(
		c.Request.Context(), taskID, body.WorkflowId, body.WorkflowStepId, position,
		service.MoveTaskOptions{
			AllowActivePrimarySession: true,
			StepHistoryActor:          workflowmodels.StepTransitionActorHuman,
			ExpectedWorkflowID:        &expectedWorkflowID,
		},
	)
	if err != nil {
		h.writeExternalTaskMoveError(c, err)
		return
	}
	projected, ok := h.externalTaskProjection(c, result.Task)
	if !ok {
		return
	}
	h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "moveTask", "moved")
	c.JSON(http.StatusOK, apiv1.TaskMoveResponse{Task: projected, MoveId: result.MoveID})
}

// TransferTask implements POST /workspaces/{workspace_id}/tasks/{task_id}/transfer.
func (h *TaskHandlers) TransferTask(c *gin.Context, workspaceID, taskID string) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalTransferSource(c, workspaceID, binding) {
		return
	}
	currentTask, ok := h.externalTransferTaskAdmission(c, taskID, binding)
	if !ok {
		return
	}
	command, ok := h.externalTaskTransferCommand(c, workspaceID, taskID, identity.UserID, binding)
	if !ok {
		return
	}
	var receipt *models.TaskTransferReceipt
	var err error
	if currentTask.WorkspaceID != workspaceID {
		var found bool
		receipt, found, err = h.service.LookupTaskTransferReceipt(c.Request.Context(), command)
		if err != nil {
			h.writeExternalTaskTransferReplayError(c, err)
			return
		}
		if !found || receipt == nil {
			writeExternalError(c, http.StatusNotFound, "task not found")
			return
		}
	} else {
		receipt, err = h.service.TransferTask(c.Request.Context(), command)
		if err != nil {
			h.writeHTTPTaskTransferError(c, err)
			return
		}
	}
	if !receipt.IdempotentReplay {
		h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "transferTask", "transferred")
	}
	c.JSON(http.StatusOK, apiv1.TaskTransferResponse{Receipt: externalTaskTransferReceipt(receipt)})
}

func (h *TaskHandlers) externalTaskTransferCommand(
	c *gin.Context,
	workspaceID, taskID, actorID string,
	binding authn.ExternalAgentBinding,
) (models.TaskTransferCommand, bool) {
	raw, ok := readExternalBody(c)
	if !ok {
		return models.TaskTransferCommand{}, false
	}
	if len(raw) > taskTransferMaxRequestBytes {
		writeExternalError(c, http.StatusRequestEntityTooLarge, "task transfer request exceeds 16 KiB")
		return models.TaskTransferCommand{}, false
	}
	var request httpTaskTransferRequest
	if err := decodeHTTPTaskTransferRequest(bytes.NewReader(raw), &request); err != nil {
		writeExternalError(c, http.StatusBadRequest, taskTransferErrorInvalid)
		return models.TaskTransferCommand{}, false
	}
	command, err := httpTaskTransferCommand(taskID, request)
	if err != nil {
		writeExternalError(c, http.StatusBadRequest, taskTransferErrorInvalid)
		return models.TaskTransferCommand{}, false
	}
	command.Actor = models.TaskTransferActor{Kind: models.TaskTransferActorHuman, ID: actorID}
	if command.ExpectedSourceWorkspaceID != workspaceID {
		h.auditRejectedHTTPTaskTransfer(c.Request.Context(), command, models.TaskTransferAuditDenied)
		writeExternalErrorWithCode(c, http.StatusConflict, taskTransferErrorConflict, string(repoerrors.TaskTransferSourceChanged))
		return models.TaskTransferCommand{}, false
	}
	if !h.requireExternalTaskDestination(c, command.DestinationWorkspaceID, binding) {
		h.auditRejectedHTTPTaskTransfer(c.Request.Context(), command, models.TaskTransferAuditDenied)
		return models.TaskTransferCommand{}, false
	}
	return command, true
}

func (h *TaskHandlers) writeExternalTaskTransferReplayError(c *gin.Context, err error) {
	if errors.Is(err, repoerrors.ErrTaskTransferConflict) || errors.Is(err, repoerrors.ErrTaskNotFound) ||
		errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return
	}
	h.writeHTTPTaskTransferError(c, err)
}

func (h *TaskHandlers) requireExternalTransferSource(
	c *gin.Context,
	workspaceID string,
	binding authn.ExternalAgentBinding,
) bool {
	if workspaceID == "" || !binding.AllowsWorkspace(workspaceID) {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return false
	}
	if err := h.service.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, authz.ScopeTaskWrite); err != nil {
		h.writeExternalServiceError(c, err)
		return false
	}
	if !binding.AllowsManagement(externalTaskManagementGrant) {
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
		return false
	}
	return true
}

func (h *TaskHandlers) externalTransferTaskAdmission(
	c *gin.Context,
	taskID string,
	binding authn.ExternalAgentBinding,
) (*models.Task, bool) {
	task, err := h.service.GetTask(c.Request.Context(), taskID)
	if err != nil {
		h.writeExternalTaskMutationError(c, err)
		return nil, false
	}
	if !externalTaskVisible(task) || !binding.AllowsWorkspace(task.WorkspaceID) {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return nil, false
	}
	if err := h.service.AuthorizeWorkspaceScope(c.Request.Context(), task.WorkspaceID, authz.ScopeTaskWrite); err != nil {
		h.writeExternalServiceError(c, err)
		return nil, false
	}
	return task, true
}

// ArchiveTask implements POST /workspaces/{workspace_id}/tasks/{task_id}/archive.
func (h *TaskHandlers) ArchiveTask(
	c *gin.Context,
	workspaceID, taskID string,
	params apiv1.ArchiveTaskParams,
) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalTaskWorkspaceOperation(c, taskID, workspaceID, binding) {
		return
	}
	if h.handoffSvc == nil {
		writeExternalError(c, http.StatusServiceUnavailable, "task archive is unavailable")
		return
	}
	archiveCtx, cancel := archivecascade.ContinuationContext(c.Request.Context())
	defer cancel()
	h.setExternalArchiveResponseDeadline(c, archiveCtx)
	outcome, err := h.handoffSvc.ArchiveTaskTreeForExternalManagement(
		archiveCtx, taskID, params.Cascade != nil && *params.Cascade,
		h.externalTaskLifecycleAuthorizer(taskID, workspaceID, binding),
	)
	h.writeExternalArchiveResult(c, identity, binding, workspaceID, taskID, outcome, err)
}

func (h *TaskHandlers) setExternalArchiveResponseDeadline(c *gin.Context, ctx context.Context) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return
	}
	err := http.NewResponseController(c.Writer).SetWriteDeadline(deadline.Add(archiveResponseWriteGrace))
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.Warn("failed to set external archive response write deadline", zap.Error(securityutil.SanitizeError(err)))
	}
}

func (h *TaskHandlers) writeExternalArchiveResult(
	c *gin.Context,
	identity authn.Identity,
	binding authn.ExternalAgentBinding,
	workspaceID, taskID string,
	outcome *service.CascadeOutcome,
	err error,
) {
	if err != nil {
		if errors.Is(err, service.ErrTaskAlreadyArchived) {
			alreadyArchived := true
			c.JSON(http.StatusOK, apiv1.TaskArchiveResponse{Success: true, AlreadyArchived: &alreadyArchived})
			return
		}
		if !isCascadePostCommitError(err) {
			h.writeExternalTaskMutationError(c, err)
			return
		}
		h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "archiveTask", "committed_cleanup_pending")
		pending := true
		taskIDValue := taskID
		c.JSON(http.StatusServiceUnavailable, apiv1.TaskArchiveResponse{Success: false, Pending: &pending, TaskId: &taskIDValue})
		return
	}
	response := apiv1.TaskArchiveResponse{Success: true}
	if outcome != nil && len(outcome.ArchivedTaskIDs) == 0 && len(outcome.SkippedTaskIDs) > 0 {
		alreadyArchived := true
		response.AlreadyArchived = &alreadyArchived
	}
	h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "archiveTask", "archived")
	c.JSON(http.StatusOK, response)
}

// UnarchiveTask implements POST /workspaces/{workspace_id}/tasks/{task_id}/unarchive.
func (h *TaskHandlers) UnarchiveTask(c *gin.Context, workspaceID, taskID string) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalTaskWorkspaceOperation(c, taskID, workspaceID, binding) {
		return
	}
	if h.handoffSvc == nil {
		writeExternalError(c, http.StatusServiceUnavailable, "task restore is unavailable")
		return
	}
	unarchiveCtx, cancel := archivecascade.ContinuationContext(c.Request.Context())
	defer cancel()
	h.setExternalUnarchiveResponseDeadline(c, unarchiveCtx)
	outcome, err := h.handoffSvc.UnarchiveTaskTreeForExternalManagement(
		unarchiveCtx, taskID,
		h.externalTaskLifecycleAuthorizer(taskID, workspaceID, binding),
	)
	if errors.Is(err, service.ErrTaskNotArchived) {
		response := externalTaskUnarchiveResponse(&service.CascadeOutcome{}, nil, nil, true)
		c.JSON(http.StatusOK, response)
		return
	}
	if outcome == nil {
		h.writeExternalTaskMutationError(c, err)
		return
	}
	postCommitError := err != nil
	if postCommitError && !isCascadePostCommitError(err) {
		h.writeExternalTaskMutationError(c, err)
		return
	}
	if postCommitError {
		h.logger.Warn("external task restore committed with post-commit errors",
			zap.String("task_id", taskID), zap.Error(securityutil.SanitizeError(err)))
	}
	recoveryCtx, cancelRecovery := context.WithTimeout(
		context.WithoutCancel(c.Request.Context()), h.detachedRecoveryTimeout(),
	)
	defer cancelRecovery()
	recovery := make([]service.BranchRecovery, 0)
	for _, id := range outcome.ArchivedTaskIDs {
		branches, recoveryErr := h.service.RecoverTaskBranches(recoveryCtx, id)
		if recoveryErr != nil {
			h.logger.Warn("external task unarchive branch recovery was incomplete",
				zap.String("task_id", id), zap.Error(securityutil.SanitizeError(recoveryErr)))
			continue
		}
		recovery = append(recovery, branches...)
	}
	workspaceRecovery := make([]storageworkspaces.WorkspaceRecovery, 0, len(outcome.ArchivedTaskIDs))
	if h.workspaceRestorer != nil {
		for _, id := range outcome.ArchivedTaskIDs {
			workspaceRecovery = append(workspaceRecovery, h.workspaceRestorer.RestoreTask(recoveryCtx, id))
		}
	}
	response := externalTaskUnarchiveResponse(outcome, recovery, workspaceRecovery, !postCommitError)
	result := "restored"
	status := http.StatusOK
	if postCommitError {
		result = "committed_cleanup_pending"
		status = http.StatusServiceUnavailable
	}
	h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "unarchiveTask", result)
	c.JSON(status, response)
}

func (h *TaskHandlers) setExternalUnarchiveResponseDeadline(c *gin.Context, ctx context.Context) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return
	}
	deadline = deadline.Add(h.detachedRecoveryTimeout() + archiveResponseWriteGrace)
	if err := http.NewResponseController(c.Writer).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.Warn("failed to set external unarchive response write deadline", zap.Error(securityutil.SanitizeError(err)))
	}
}

// PreflightTaskDelete implements POST /workspaces/{workspace_id}/tasks/{task_id}/delete-preflight.
func (h *TaskHandlers) PreflightTaskDelete(c *gin.Context, workspaceID, taskID string) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalTaskWorkspaceOperation(c, taskID, workspaceID, binding, "delete") {
		return
	}
	var body apiv1.TaskDeletePreflightRequest
	if !decodeExternalTaskJSON(c, &body) {
		return
	}
	options := externalDeleteTaskOptions(
		body.DiscardWorktreeChanges,
		body.WorkspaceCleanup,
		body.AllowUnverifiedWorkspaceChanges,
	)
	result, err := h.service.TaskDeletePreflightForExternalCredential(
		c.Request.Context(), []string{taskID}, body.Cascade != nil && *body.Cascade,
		options, binding.TokenID, h.externalTaskDeleteTargetAuthorizer(taskID, workspaceID, binding),
	)
	if err != nil {
		h.writeExternalTaskDeleteError(c, err)
		return
	}
	h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "preflightTaskDelete", "preview_issued")
	c.JSON(http.StatusOK, apiv1.TaskDeletePreflightResponse{
		WorkspaceInspection:    apiv1.TaskDeletePreflightResponseWorkspaceInspection(result.WorkspaceInspection),
		WorkspaceCleanup:       apiv1.WorkspaceCleanupMode(result.WorkspaceCleanup),
		RequiresDiscardConsent: result.RequiresDiscardConsent,
		ConfirmationId:         result.ConfirmationID,
	})
}

// DeleteTask implements DELETE /workspaces/{workspace_id}/tasks/{task_id}.
func (h *TaskHandlers) DeleteTask(
	c *gin.Context,
	workspaceID, taskID string,
	params apiv1.DeleteTaskParams,
) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalTaskWorkspaceOperation(c, taskID, workspaceID, binding, "delete") {
		return
	}
	confirmationID := ""
	if params.XKandevTaskDeleteConfirmation != nil {
		confirmationID = *params.XKandevTaskDeleteConfirmation
	}
	if confirmationID == "" {
		writeExternalError(c, http.StatusPreconditionRequired, "current task deletion preview is required")
		return
	}
	if h.handoffSvc == nil {
		writeExternalError(c, http.StatusServiceUnavailable, "task delete is unavailable")
		return
	}
	options := externalDeleteTaskOptions(
		params.DiscardWorktreeChanges,
		params.WorkspaceCleanup,
		params.AllowUnverifiedWorkspaceChanges,
	)
	cascade := params.Cascade != nil && *params.Cascade
	deleteCtx, cancel := context.WithTimeout(
		context.WithoutCancel(c.Request.Context()), constants.TaskDeleteTimeout,
	)
	defer cancel()
	deletedIDs, err := h.commitExternalTaskDelete(
		deleteCtx, taskID, workspaceID, binding, confirmationID, cascade, options,
	)
	if err != nil && !isCascadePostCommitError(err) {
		h.writeExternalTaskDeleteError(c, err)
		return
	}
	h.writeExternalTaskDeleteResponse(c, identity, binding, workspaceID, taskID, deleteCtx, deletedIDs, options, err)
}

func (h *TaskHandlers) commitExternalTaskDelete(
	ctx context.Context,
	taskID, workspaceID string,
	binding authn.ExternalAgentBinding,
	confirmationID string,
	cascade bool,
	options service.DeleteTaskOptions,
) ([]string, error) {
	deletedIDs := []string{taskID}
	err := h.service.WithTaskDeleteConfirmationForExternalCredential(
		ctx, confirmationID, taskID, cascade, options, binding.TokenID,
		h.externalTaskDeleteTargetAuthorizer(taskID, workspaceID, binding),
		func() error {
			outcome, err := h.handoffSvc.DeleteTaskTreeWithOptionsForExternalManagement(
				ctx, taskID, cascade, options,
				h.externalTaskLifecycleAuthorizer(taskID, workspaceID, binding, "delete"),
			)
			if outcome != nil && len(outcome.ArchivedTaskIDs) > 0 {
				deletedIDs = outcome.ArchivedTaskIDs
			}
			return err
		},
	)
	return deletedIDs, err
}

func (h *TaskHandlers) writeExternalTaskDeleteResponse(
	c *gin.Context,
	identity authn.Identity,
	binding authn.ExternalAgentBinding,
	workspaceID, taskID string,
	ctx context.Context,
	deletedIDs []string,
	options service.DeleteTaskOptions,
	err error,
) {
	deletion := h.service.CommittedTaskDeletionResult(ctx, deletedIDs, options)
	pending := isCascadePostCommitError(err) || deletion.WorkspaceCleanupPending || deletion.RuntimeStopPending
	response := apiv1.TaskDeleteResponse{
		Success:                 true,
		DeletedTaskIds:          deletedIDs,
		Pending:                 pending,
		WorkspaceCleanup:        apiv1.WorkspaceCleanupMode(deletion.WorkspaceCleanup),
		WorkspaceCleanupPending: deletion.WorkspaceCleanupPending,
		RuntimeStopPending:      deletion.RuntimeStopPending,
		CleanupOperationIds:     deletion.CleanupOperationIDs,
		RetentionOperationIds:   deletion.RetentionOperationIDs,
	}
	if response.DeletedTaskIds == nil {
		response.DeletedTaskIds = []string{}
	}
	if response.CleanupOperationIds == nil {
		response.CleanupOperationIds = []string{}
	}
	if response.RetentionOperationIds == nil {
		response.RetentionOperationIds = []string{}
	}
	result := "deleted"
	if pending {
		result = "deleted_cleanup_pending"
	}
	h.logExternalTaskManagement(identity, binding, workspaceID, taskID, "deleteTask", result)
	c.JSON(http.StatusOK, response)
}

func externalDeleteTaskOptions(discard *bool, cleanup *apiv1.WorkspaceCleanupMode, allowUnverified *bool) service.DeleteTaskOptions {
	options := service.DeleteTaskOptions{}
	if discard != nil {
		options.DiscardWorktreeChanges = *discard
	}
	if cleanup != nil {
		options.WorkspaceCleanup = models.WorkspaceCleanupMode(*cleanup)
	}
	if allowUnverified != nil {
		options.AllowUnverifiedWorkspaceChanges = *allowUnverified
	}
	return options
}

func decodeExternalTaskJSON(c *gin.Context, target any) bool {
	raw, ok := readExternalBody(c)
	if !ok {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeExternalError(c, http.StatusBadRequest, "request body must contain one JSON value")
		return false
	}
	return true
}

func (h *TaskHandlers) externalTaskProjection(c *gin.Context, task *models.Task) (apiv1.Task, bool) {
	if !externalTaskVisible(task) {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return apiv1.Task{}, false
	}
	primary, err := h.primarySessionIDs(c, []string{task.ID})
	if err != nil {
		h.writeExternalServiceError(c, err)
		return apiv1.Task{}, false
	}
	return externalTask(task, primary[task.ID]), true
}

func (h *TaskHandlers) writeExternalTaskMutationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrArchiveCleanupStillRunning):
		writeExternalError(c, http.StatusServiceUnavailable, "task restore is unavailable")
	case errors.Is(err, repoerrors.ErrTaskVersionConflict):
		writeExternalErrorWithCode(c, http.StatusConflict, "task changed since it was read", "task_version_conflict")
	case CompletionGateCode(err) != "":
		writeExternalErrorWithCode(c, http.StatusConflict, "task transition is not available", CompletionGateCode(err))
	case service.IsForbidden(err):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	case isNotFound(err):
		writeExternalError(c, http.StatusNotFound, "task or destination not found")
	case isValidationError(err):
		writeExternalError(c, http.StatusBadRequest, "task update rejected")
	default:
		h.writeExternalServiceError(c, err)
	}
}

func (h *TaskHandlers) writeExternalTaskMoveError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrTaskMoveDifferentWorkspace) || errors.Is(err, service.ErrTaskMoveWorkflowStep) {
		writeExternalError(c, http.StatusNotFound, "task or destination not found")
		return
	}
	if code := CompletionGateCode(err); code != "" {
		writeExternalErrorWithCode(c, http.StatusConflict, "task transition is not available", code)
		return
	}
	if code := MoveConflictCode(err); code != "" {
		writeExternalErrorWithCode(c, http.StatusConflict, "task move conflict", code)
		return
	}
	if isValidationError(err) {
		writeExternalError(c, http.StatusBadRequest, "task move rejected")
		return
	}
	h.writeExternalTaskMutationError(c, err)
}

func (h *TaskHandlers) writeExternalTaskDeleteError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrTaskDeletePreflightInvalid):
		writeExternalError(c, http.StatusBadRequest, "invalid workspace cleanup options")
	case errors.Is(err, service.ErrTaskDeleteExternalAdmissionRequired):
		writeExternalError(c, http.StatusForbidden, "task delete admission is unavailable")
	case errors.Is(err, service.ErrTaskDeleteConfirmationCredential):
		writeExternalError(c, http.StatusUnauthorized, "task delete confirmation requires an external credential")
	case errors.Is(err, service.ErrTaskDeleteConfirmationIdentity):
		writeExternalError(c, http.StatusUnauthorized, "task delete confirmation requires an authenticated user")
	case errors.Is(err, service.ErrTaskDeleteConfirmationRequired):
		writeExternalError(c, http.StatusPreconditionRequired, "current task deletion preview is required")
	case errors.Is(err, service.ErrTaskDeleteConfirmationExpired),
		errors.Is(err, service.ErrTaskDeleteConfirmationStale),
		errors.Is(err, service.ErrTaskDeleteConfirmationReplay),
		errors.Is(err, service.ErrTaskDeleteConfirmationMismatch):
		writeExternalErrorWithCode(c, http.StatusConflict, "task deletion preview is no longer current", "task_delete_preview_stale")
	case errors.Is(err, service.ErrTaskDeletePreflightUnavailable):
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable, "task delete preflight unavailable", authn.AuthUnavailableCode)
	case service.IsForbidden(err):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	case isNotFound(err):
		writeExternalError(c, http.StatusNotFound, "task not found")
	default:
		h.writeExternalServiceError(c, err)
	}
}

func (h *TaskHandlers) logExternalTaskManagement(
	identity authn.Identity,
	binding authn.ExternalAgentBinding,
	workspaceID, taskID, operation, result string,
) {
	h.logger.Info("external_agent.task_management",
		zap.String("user_id", identity.UserID),
		zap.String("token_id", binding.TokenID),
		zap.String("operation", operation),
		zap.String("result", result),
		zap.String("workspace_id", workspaceID),
		zap.String("task_id", taskID),
	)
}

func externalTaskState(state *apiv1.TaskState) *v1.TaskState {
	if state == nil {
		return nil
	}
	converted := v1.TaskState(*state)
	return &converted
}

func trimExternalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

func externalTaskTransferReceipt(receipt *models.TaskTransferReceipt) apiv1.TaskTransferReceipt {
	result := apiv1.TaskTransferReceipt{
		OperationId:                 receipt.OperationID,
		TaskId:                      receipt.TaskID,
		SourceWorkspaceId:           receipt.SourceWorkspaceID,
		SourceWorkflowId:            receipt.SourceWorkflowID,
		SourceWorkflowStepId:        receipt.SourceStepID,
		DestinationWorkspaceId:      receipt.DestinationWorkspaceID,
		DestinationWorkflowId:       receipt.DestinationWorkflowID,
		DestinationWorkflowStepId:   receipt.DestinationStepID,
		DestinationWorkflowStepName: receipt.DestinationStepName,
		TaskGeneration:              receipt.TaskGeneration,
		StepTransitionId:            receipt.StepTransitionID,
		PreservationCounts:          receipt.PreservationCounts,
		PreservationDigest:          receipt.PreservationDigest,
		IdempotencyKey:              receipt.IdempotencyKey,
		PreservationPolicy:          receipt.PreservationPolicy,
		TransferredAt:               receipt.TransferredAt,
		Sessions:                    make([]apiv1.TaskTransferSession, 0, len(receipt.Sessions)),
	}
	for _, session := range receipt.Sessions {
		item := apiv1.TaskTransferSession{Id: session.ID, State: string(session.State), IsPrimary: session.IsPrimary}
		if session.TaskEnvironmentID != "" {
			item.TaskEnvironmentId = &session.TaskEnvironmentID
		}
		if session.TurnID != "" {
			item.TurnId = &session.TurnID
		}
		result.Sessions = append(result.Sessions, item)
	}
	return result
}

func externalTaskUnarchiveResponse(
	outcome *service.CascadeOutcome,
	recovery []service.BranchRecovery,
	workspaceRecovery []storageworkspaces.WorkspaceRecovery,
	success bool,
) apiv1.TaskUnarchiveResponse {
	response := apiv1.TaskUnarchiveResponse{
		Success:           success,
		UnarchivedIds:     append([]string{}, outcome.ArchivedTaskIDs...),
		SkippedIds:        append([]string{}, outcome.SkippedTaskIDs...),
		AffectedGroupIds:  append([]string{}, outcome.ReleasedGroupIDs...),
		Recovery:          make([]apiv1.TaskBranchRecovery, 0, len(recovery)),
		WorkspaceRecovery: make([]apiv1.WorkspaceRecovery, 0, len(workspaceRecovery)),
	}
	if outcome.CascadeID != "" {
		response.CascadeId = &outcome.CascadeID
	}
	for _, item := range recovery {
		response.Recovery = append(response.Recovery, apiv1.TaskBranchRecovery{
			TaskId: item.TaskID, RepositoryId: item.RepositoryID, Branch: item.Branch, Status: item.Status,
		})
	}
	for _, item := range workspaceRecovery {
		projected := apiv1.WorkspaceRecovery{TaskId: item.TaskID, Status: item.Status}
		if item.Message != "" {
			projected.Message = &item.Message
		}
		response.WorkspaceRecovery = append(response.WorkspaceRecovery, projected)
	}
	return response
}
