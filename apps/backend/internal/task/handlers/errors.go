package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	"github.com/kandev/kandev/internal/worktree"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// statusClientClosedRequest is nginx's 499. Go defines no constant for it and
// no standard 4xx says "the client hung up", which is what actually happened.
const statusClientClosedRequest = 499

const (
	moveConflictCodeActiveSession       = "task_move_active_session"
	moveConflictCodeArchived            = "task_move_archived"
	moveConflictCodeDifferentWorkspace  = "task_move_different_workspace"
	moveConflictCodeWorkflowStep        = "task_move_workflow_step"
	moveConflictCodeWIPLimit            = "task_move_wip_limit"
	moveConflictCodePending             = "task_move_pending"
	moveConflictCodeExecutorUnavailable = "task_move_executor_unavailable"
	moveConflictCodeWorkflowChange      = "workflow_change_conflict"
	moveConflictCodeWorkflowRouting     = "workflow_step_routing_conflict"
	moveExecutorUnavailableMessage      = "The task's executor is no longer available for this step."
)

// errorDetailKeyErrorCode is the JSON key every machine-readable error detail
// map keys its code under, so a client can branch on it without parsing the
// human-readable message.
const errorDetailKeyErrorCode = "error_code"

const requestFailedMessage = "request failed"

// handleNotFound maps a service error to an HTTP response. logFields are
// added to the error log of an unmapped (500) failure so the caller can name
// the request it was serving.
func handleNotFound(c *gin.Context, log *logger.Logger, err error, fallback string, logFields ...zap.Field) {
	if handleBuiltinCreationHTTPError(c, err) {
		return
	}
	var approvalsErr *service.ApprovalsPendingMoveError
	if errors.As(err, &approvalsErr) || errors.Is(err, service.ErrWorkflowChangeConflict) {
		handleSelectedMoveError(c, log, err)
		return
	}
	if isClientDisconnect(err) {
		abortClientDisconnect(c)
		return
	}
	if status, ok := repositorySelectionHTTPStatus(err); ok {
		c.JSON(status, taskErrorBody(err))
		return
	}
	if taskDeleteChildConflictHasCompensationErrors(err) {
		fields := append(append([]zap.Field{}, logFields...), zap.Error(err))
		log.Warn("task delete conflict compensation failed", fields...)
	}
	if handleTaskMutationHTTPError(c, err) {
		return
	}
	if isNotFound(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": fallback})
		return
	}
	// A scope denial is 403, not 404: workspace.read was already granted, so
	// existence is known to the caller and there is nothing left to hide.
	if service.IsForbidden(err) {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	// A rejected assignee is the caller naming someone who cannot reach the
	// workspace, not a server fault. Its message is written to be shown.
	if errors.Is(err, service.ErrAssigneeCannotReachWorkspace) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, service.ErrWIPLimitExceeded) {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	var dirtyWorktreeErr *service.TaskDeleteDirtyWorktreeError
	if errors.As(err, &dirtyWorktreeErr) {
		c.JSON(http.StatusConflict, taskErrorBody(err))
		return
	}
	if isValidationError(err) {
		c.JSON(http.StatusBadRequest, taskErrorBody(err))
		return
	}
	fields := append(append([]zap.Field{}, logFields...), cleanupInspectionFields(err)...)
	log.Error(requestFailedMessage, append(fields, zap.Error(err))...)
	c.JSON(http.StatusInternalServerError, gin.H{"error": requestFailedMessage})
}

func handleTaskMutationHTTPError(c *gin.Context, err error) bool {
	if errors.Is(err, service.ErrArchiveCleanupStillRunning) {
		c.JSON(http.StatusConflict, gin.H{errorDetailKeyErrorCode: "archive_cleanup_in_progress"})
		return true
	}
	if errors.Is(err, taskrepository.ErrTaskHierarchyConflict) {
		c.JSON(http.StatusConflict, taskErrorBody(err))
		return true
	}
	if errors.Is(err, taskrepository.ErrTaskCompletionGateBlocked) {
		c.JSON(http.StatusConflict, gin.H{"code": "task_completion_gate_blocked"})
		return true
	}
	if errors.Is(err, models.ErrWorkspaceDefaultExecutorUnavailable) {
		c.JSON(http.StatusConflict, taskErrorBody(err))
		return true
	}
	if errors.Is(err, models.ErrExecutorMutationDenied) {
		c.JSON(http.StatusForbidden, gin.H{"error": models.ErrExecutorMutationDenied.Error()})
		return true
	}
	var childConflictErr *service.TaskDeleteChildWorkspaceConflictError
	if errors.As(err, &childConflictErr) {
		c.JSON(http.StatusConflict, taskErrorBody(err))
		return true
	}
	return false
}

func cleanupInspectionFields(err error) []zap.Field {
	var inspection *worktree.CleanupInspectionError
	if !errors.As(err, &inspection) {
		return nil
	}
	return []zap.Field{zap.String("stage", inspection.Stage), zap.String("reason", inspection.Reason)}
}

func taskErrorBody(err error) gin.H {
	if errors.Is(err, models.ErrWorkspaceDefaultExecutorUnavailable) {
		return gin.H{
			"error":      models.ErrWorkspaceDefaultExecutorUnavailable.Error(),
			"error_code": models.WorkspaceDefaultExecutorUnavailableErrorCode,
		}
	}
	message := err.Error()
	if conflictMessage, ok := taskDeleteChildConflictMessage(err); ok {
		message = conflictMessage
	}
	body := gin.H{"error": message}
	for key, value := range taskErrorDetails(err) {
		body[key] = value
	}
	return body
}

func taskDeleteChildConflictMessage(err error) (string, bool) {
	var conflict *service.TaskDeleteChildWorkspaceConflictError
	if !errors.As(err, &conflict) {
		return "", false
	}
	return conflict.Error(), true
}

func taskDeleteChildConflictHasCompensationErrors(err error) bool {
	return service.TaskDeleteChildConflictHasCompensationErrors(err)
}

func taskErrorDetails(err error) map[string]interface{} {
	if errors.Is(err, service.ErrWorkspaceFolderManagedTaskRoot) {
		return map[string]interface{}{errorDetailKeyErrorCode: service.WorkspaceFolderManagedTaskRootErrorCode}
	}
	var selectionErr *service.RepositorySelectionError
	if errors.As(err, &selectionErr) {
		return map[string]interface{}{errorDetailKeyErrorCode: string(selectionErr.Code)}
	}
	if errors.Is(err, service.ErrRepositoryBranchPolicyStale) {
		return map[string]interface{}{errorDetailKeyErrorCode: service.BranchPolicyStaleErrorCode}
	}
	var dirtyWorktreeErr *service.TaskDeleteDirtyWorktreeError
	if errors.As(err, &dirtyWorktreeErr) {
		return map[string]interface{}{
			errorDetailKeyErrorCode: service.TaskDeleteDirtyWorktreeErrorCode,
			"dirty_worktrees":       dirtyWorktreeErr.DirtyWorktrees,
		}
	}
	if details, ok := taskDeleteChildConflictDetails(err); ok {
		return details
	}
	return nil
}

// taskDeleteChildConflictDetails is the machine-readable body shared by the
// HTTP and WebSocket delete responses for a child that changed concurrently.
func taskDeleteChildConflictDetails(err error) (map[string]interface{}, bool) {
	var conflict *service.TaskDeleteChildWorkspaceConflictError
	if !errors.As(err, &conflict) {
		return nil, false
	}
	return map[string]interface{}{
		errorDetailKeyErrorCode: service.TaskDeleteChildWorkspaceConflictErrorCode,
		"child_task_id":         conflict.ChildID,
		"reason":                string(conflict.Reason),
	}, true
}

func repositorySelectionHTTPStatus(err error) (int, bool) {
	var selectionErr *service.RepositorySelectionError
	if !errors.As(err, &selectionErr) {
		return 0, false
	}
	switch selectionErr.Code {
	case service.RepositorySelectionErrorInvalid:
		return http.StatusBadRequest, true
	case service.RepositorySelectionErrorInsecureHTTP:
		return http.StatusBadRequest, true
	case service.RepositorySelectionErrorNotFound:
		return http.StatusNotFound, true
	case service.RepositorySelectionErrorUnavailable:
		return http.StatusServiceUnavailable, true
	default:
		return http.StatusInternalServerError, true
	}
}

func quickChatCreateHTTPStatus(err error) (int, bool) {
	var preAllocationErr *service.PreAllocationTaskCreateError
	if !errors.As(err, &preAllocationErr) {
		return 0, false
	}
	switch {
	case errors.Is(err, service.ErrTaskReferenceNotFound), errors.Is(err, taskrepository.ErrRepositoryNotFound):
		return http.StatusNotFound, true
	case errors.Is(err, service.ErrInvalidRepositorySet),
		errors.Is(err, service.ErrInvalidInitialWorkspaceLayout),
		errors.Is(err, service.ErrInvalidWorkspaceRepositoryPlacement),
		errors.Is(err, service.ErrInvalidWorkspaceSource):
		return http.StatusBadRequest, true
	}
	if status, ok := repositorySelectionHTTPStatus(err); ok && status < http.StatusInternalServerError {
		return status, true
	}
	return 0, false
}

func repositorySelectionWSCode(err error) (string, bool) {
	var selectionErr *service.RepositorySelectionError
	if !errors.As(err, &selectionErr) {
		return "", false
	}
	switch selectionErr.Code {
	case service.RepositorySelectionErrorInvalid:
		return ws.ErrorCodeValidation, true
	case service.RepositorySelectionErrorInsecureHTTP:
		return ws.ErrorCodeValidation, true
	case service.RepositorySelectionErrorNotFound:
		return ws.ErrorCodeNotFound, true
	case service.RepositorySelectionErrorUnavailable:
		return ws.ErrorCodeUnavailable, true
	default:
		return ws.ErrorCodeInternalError, true
	}
}

func handleSelectedMoveError(c *gin.Context, log *logger.Logger, err error) {
	var approvalsErr *service.ApprovalsPendingMoveError
	switch {
	case isClientDisconnect(err):
		abortClientDisconnect(c)
	case errors.As(err, &approvalsErr):
		c.JSON(http.StatusConflict, gin.H{
			"code":              "task_approvals_pending",
			"error":             approvalsErr.Error(),
			"pending_approvers": pendingApproversBody(approvalsErr.Pending),
		})
	case CompletionGateCode(err) != "":
		c.JSON(http.StatusConflict, gin.H{"code": CompletionGateCode(err)})
	case errors.Is(err, workflowmove.ErrDestinationExecutorUnavailable):
		c.JSON(http.StatusConflict, gin.H{
			"code":  moveConflictCodeExecutorUnavailable,
			"error": moveExecutorUnavailableMessage,
		})
	case isNotFound(err):
		c.JSON(http.StatusNotFound, gin.H{"error": "task or workflow not found"})
	case isMoveConflict(err):
		body := gin.H{"error": err.Error()}
		if code := moveConflictCode(err); code != "" {
			body["code"] = code
		}
		c.JSON(http.StatusConflict, body)
	case isValidationError(err):
		var changeErr *service.WorkflowChangeValidationError
		if errors.As(err, &changeErr) {
			body := gin.H{"code": changeErr.Code}
			if changeErr.SourceProfileID != "" {
				body["source_profile_id"] = changeErr.SourceProfileID
			}
			c.JSON(http.StatusBadRequest, body)
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		log.Error("task move failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "task move failed"})
	}
}

// isClientDisconnect reports a request the caller abandoned. Handlers derive
// their context from c.Request.Context(), which the server cancels when the
// peer goes away, so context.Canceled here means the browser navigated,
// unmounted a component, or aborted an in-flight fetch. Nothing failed
// server-side and nobody is left to read a response.
//
// DeadlineExceeded is deliberately not included: that is our own timeout
// firing, and it stays a logged 500.
func isClientDisconnect(err error) bool {
	return err != nil && errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

func isRequestCancellation(ctx context.Context, err error) bool {
	return errors.Is(ctx.Err(), context.Canceled) && errors.Is(err, context.Canceled)
}

func abortClientDisconnect(c *gin.Context) {
	c.AbortWithStatus(statusClientClosedRequest)
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, taskrepo.ErrTaskNotFound) ||
		errors.Is(err, taskrepo.ErrWorkspaceNotFound) ||
		errors.Is(err, taskrepo.ErrNoPrimarySession) ||
		errors.Is(err, service.ErrDocumentNotFound) ||
		errors.Is(err, service.ErrTaskPlanNotFound) ||
		errors.Is(err, service.ErrRevisionNotFound) {
		return true
	}
	// Legacy fallback for repository methods (sessions, environments, etc.)
	// that have not yet adopted a typed sentinel.
	return strings.Contains(strings.ToLower(err.Error()), "not found")
}

// CompletionGateCode returns the stable code for a move refused by the task
// completion gate, or "" for any other error.
func CompletionGateCode(err error) string {
	switch {
	case errors.Is(err, taskrepository.ErrTaskCompletionGateBlocked):
		return "task_completion_gate_blocked"
	case errors.Is(err, taskrepository.ErrTaskCompletionCriteriaConflict):
		return "task_completion_criteria_conflict"
	case errors.Is(err, taskrepository.ErrTaskCompletionHumanConfirmationRequired):
		return "task_completion_human_confirmation_required"
	default:
		return ""
	}
}

// MoveConflictCode returns the stable code for a refused task move, or ""
// when the error is not a move conflict.
func MoveConflictCode(err error) string {
	return moveConflictCode(err)
}

func isMoveConflict(err error) bool {
	return moveConflictCode(err) != ""
}

// moveEntryOptionsWSError classifies one-shot move-entry validation and
// conflict failures for the WebSocket move handler, returning a stable
// error code and the safe error message (which never carries option values).
func moveEntryOptionsWSError(err error) (string, string, bool) {
	switch {
	case errors.Is(err, service.ErrWorkflowStepChoiceConflict):
		return ws.ErrorCodeConflict, moveConflictCodeWorkflowRouting, true
	case errors.Is(err, service.ErrWorkflowChangeConflict):
		return ws.ErrorCodeConflict, moveConflictCodeWorkflowChange, true
	case errors.Is(err, workflowmove.ErrMoveConflict):
		return ws.ErrorCodeConflict, err.Error(), true
	case errors.Is(err, workflowmove.ErrConflictingInstructions),
		errors.Is(err, workflowmove.ErrEntryOptionsRequireStepChange),
		errors.Is(err, workflowmove.ErrEntryOptionsUnsupported),
		errors.Is(err, workflowmove.ErrEntryTargetUnavailable):
		return ws.ErrorCodeValidation, err.Error(), true
	default:
		var changeErr *service.WorkflowChangeValidationError
		if errors.As(err, &changeErr) {
			return ws.ErrorCodeValidation, changeErr.Code, true
		}
		return "", "", false
	}
}

func moveConflictCode(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, workflowmove.ErrDestinationExecutorUnavailable) {
		return moveConflictCodeExecutorUnavailable
	}
	if errors.Is(err, workflowmove.ErrMoveConflict) {
		return moveConflictCodePending
	}
	if errors.Is(err, service.ErrWorkflowStepChoiceConflict) {
		return moveConflictCodeWorkflowRouting
	}
	if errors.Is(err, service.ErrWorkflowChangeConflict) || errors.Is(err, service.ErrWorkflowResolutionConflict) {
		return moveConflictCodeWorkflowChange
	}
	switch {
	case errors.Is(err, service.ErrTaskMoveActiveSession):
		return moveConflictCodeActiveSession
	case errors.Is(err, service.ErrTaskMoveArchived):
		return moveConflictCodeArchived
	case errors.Is(err, service.ErrTaskMoveDifferentWorkspace):
		return moveConflictCodeDifferentWorkspace
	case errors.Is(err, service.ErrTaskMoveWorkflowStep):
		return moveConflictCodeWorkflowStep
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "wip limit exceeded"):
		return moveConflictCodeWIPLimit
	default:
		return ""
	}
}

func isValidationError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, service.ErrInvalidParent) || errors.Is(err, service.ErrAutoTitleUnsupportedForOffice) ||
		errors.Is(err, service.ErrWorkspaceIdleTimeoutInvalid) {
		return true
	}
	if errors.Is(err, service.ErrInvalidWorkflowChange) {
		return true
	}
	if errors.Is(err, service.ErrTaskTitleTooLong) || errors.Is(err, service.ErrTaskFlagNoteTooLong) {
		return true
	}
	if errors.Is(err, service.ErrExternalIDInvalid) || errors.Is(err, service.ErrReservedMetadata) {
		return true
	}
	if errors.Is(err, workflowmove.ErrConflictingInstructions) ||
		errors.Is(err, workflowmove.ErrEntryOptionsRequireStepChange) ||
		errors.Is(err, workflowmove.ErrEntryOptionsUnsupported) ||
		errors.Is(err, workflowmove.ErrEntryTargetUnavailable) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "pending approval") ||
		strings.Contains(msg, "validation") ||
		strings.Contains(msg, "required") ||
		strings.Contains(msg, "invalid") ||
		strings.Contains(msg, "not allowed in a git ref name")
}

func isTaskCreateValidationError(err error) bool {
	if err == nil {
		return false
	}
	return isValidationError(err) ||
		errors.Is(err, service.ErrInvalidWorkspaceSource) ||
		errors.Is(err, service.ErrWorkspaceSourceConflict) ||
		strings.Contains(strings.ToLower(err.Error()), "workflow not found")
}

func pendingApproversBody(pending []service.PendingApprover) []gin.H {
	out := make([]gin.H, 0, len(pending))
	for _, p := range pending {
		out = append(out, gin.H{"agent_profile_id": p.AgentProfileID, "name": p.Name})
	}
	return out
}

// humanCompletionWSError preserves the existing refusal shapes on state edits.
func humanCompletionWSError(msg *ws.Message, err error) (*ws.Message, error) {
	var approvals *service.ApprovalsPendingMoveError
	if errors.As(err, &approvals) {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, approvals.Error(), map[string]interface{}{"error_code": "task_approvals_pending", "pending_approvers": pendingApproversBody(approvals.Pending)})
	}
	if errors.Is(err, service.ErrWorkflowChangeConflict) {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), map[string]interface{}{"error_code": moveConflictCodeWorkflowChange})
	}
	return nil, nil
}
