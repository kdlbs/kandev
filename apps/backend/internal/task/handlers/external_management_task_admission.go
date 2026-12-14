package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

const externalTaskManagementGrant = "tasks"

var errExternalTaskManagementForbidden = errors.New("external task management grant is required")

// requireExternalTaskWorkspaceOperation checks issued reach, canonical task
// placement, the owner's live workspace scope, and the token's operation grant.
func (h *TaskHandlers) requireExternalTaskWorkspaceOperation(
	c *gin.Context,
	taskID string,
	workspaceID string,
	binding authn.ExternalAgentBinding,
	optIns ...string,
) bool {
	if err := h.authorizeExternalTaskWorkspaceOperation(
		c.Request.Context(), taskID, workspaceID, binding, optIns...,
	); err != nil {
		h.writeExternalTaskAdmissionError(c, err)
		return false
	}
	return true
}

func (h *TaskHandlers) authorizeExternalTaskWorkspaceOperation(
	ctx context.Context,
	taskID string,
	workspaceID string,
	binding authn.ExternalAgentBinding,
	optIns ...string,
) error {
	if workspaceID == "" || !binding.AllowsWorkspace(workspaceID) {
		return repoerrors.ErrTaskNotFound
	}
	if err := h.service.AuthorizeTaskWorkspaceScope(ctx, taskID, workspaceID, authz.ScopeTaskWrite); err != nil {
		return err
	}
	task, err := h.service.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if !externalTaskVisible(task) {
		return repoerrors.ErrTaskNotFound
	}
	if !binding.AllowsManagement(externalTaskManagementGrant, optIns...) {
		return errExternalTaskManagementForbidden
	}
	return nil
}

func (h *TaskHandlers) externalTaskDeleteTargetAuthorizer(
	rootTaskID string,
	workspaceID string,
	binding authn.ExternalAgentBinding,
) service.TaskDeleteTargetAuthorizer {
	return func(ctx context.Context, taskID string) error {
		task, err := h.service.GetTask(ctx, taskID)
		if err != nil {
			return err
		}
		if task == nil || task.WorkspaceID == "" {
			return repoerrors.ErrTaskNotFound
		}
		if taskID == rootTaskID && task.WorkspaceID != workspaceID {
			return repoerrors.ErrTaskNotFound
		}
		return h.authorizeExternalTaskWorkspaceOperation(
			ctx, taskID, task.WorkspaceID, binding, "delete",
		)
	}
}

func (h *TaskHandlers) externalTaskLifecycleAuthorizer(
	rootTaskID string,
	workspaceID string,
	binding authn.ExternalAgentBinding,
	optIns ...string,
) service.ExternalTaskLifecycleAuthorizer {
	return func(ctx context.Context, taskID, targetWorkspaceID string) error {
		if targetWorkspaceID == "" || !binding.AllowsWorkspace(targetWorkspaceID) {
			return repoerrors.ErrTaskNotFound
		}
		if taskID == rootTaskID && targetWorkspaceID != workspaceID {
			return repoerrors.ErrTaskNotFound
		}
		return h.authorizeExternalTaskWorkspaceOperation(
			ctx, taskID, targetWorkspaceID, binding, optIns...,
		)
	}
}

func (h *TaskHandlers) writeExternalTaskAdmissionError(c *gin.Context, err error) {
	if errors.Is(err, errExternalTaskManagementForbidden) {
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
		return
	}
	h.writeExternalServiceError(c, err)
}

// requireExternalTaskDestination checks a transfer destination independently
// from its source task workspace.
func (h *TaskHandlers) requireExternalTaskDestination(
	c *gin.Context,
	workspaceID string,
	binding authn.ExternalAgentBinding,
) bool {
	if workspaceID == "" || !binding.AllowsWorkspace(workspaceID) {
		writeExternalError(c, http.StatusNotFound, "workspace not found")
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
