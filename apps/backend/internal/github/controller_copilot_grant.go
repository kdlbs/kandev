package github

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// httpImportCopilotAppGrant accepts an operator-supplied, separately issued
// GitHub App user-to-server grant for Copilot. The response is safe metadata
// and an opaque reference only.
func (c *Controller) httpImportCopilotAppGrant(ctx *gin.Context) {
	var req CopilotAppGrantImportRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"code": "github_invalid_request", "error": "invalid payload"})
		return
	}
	info, err := c.service.ImportCopilotAppGrant(ctx.Request.Context(), currentGitHubUserID(ctx), req)
	if err != nil {
		c.writeCopilotGrantError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, info)
}

// httpRevokeCopilotAppGrant removes one grant owned by the caller.
func (c *Controller) httpRevokeCopilotAppGrant(ctx *gin.Context) {
	grantID := strings.TrimSpace(ctx.Param("grantId"))
	if grantID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"code": "github_invalid_request", "error": "grant id is required"})
		return
	}
	if err := c.service.RevokeCopilotAppGrant(ctx.Request.Context(), currentGitHubUserID(ctx), grantID); err != nil {
		if errors.Is(err, ErrCopilotAppGrantRequired) {
			ctx.JSON(http.StatusNotFound, gin.H{"code": "copilot_grant_not_found", "error": "Copilot App grant not found"})
			return
		}
		c.writeCopilotGrantError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (c *Controller) writeCopilotGrantError(ctx *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "github_internal_error"
	message := "Copilot App grant operation failed"
	switch {
	case errors.Is(err, ErrCopilotAppGrantInvalidRequest):
		status, code, message = http.StatusBadRequest, "copilot_grant_invalid_request", err.Error()
	case errors.Is(err, repoerrors.ErrWorkspaceNotFound):
		status, code, message = http.StatusNotFound, "github_workspace_required", "workspace not found"
	case errors.Is(err, ErrCopilotAppGrantRequired):
		status, code = http.StatusUnauthorized, "copilot_grant_required"
	case errors.Is(err, ErrCopilotAppGrantInvalid):
		status, code, message = http.StatusUnauthorized, "copilot_grant_invalid", err.Error()
	case errors.Is(err, ErrCopilotAppGrantForbidden), errors.Is(err, ErrDeploymentAppOperatorRequired):
		status, code, message = http.StatusForbidden, "copilot_grant_forbidden", err.Error()
	case errors.Is(err, ErrCopilotAppGrantConflict):
		status, code, message = http.StatusConflict, "copilot_grant_conflict", err.Error()
	case errors.Is(err, ErrCopilotAppGrantVerificationFailed):
		status, code, message = http.StatusBadRequest, "copilot_grant_invalid", err.Error()
	case errors.Is(err, ErrCopilotAppGrantUnavailable):
		status, code, message = http.StatusServiceUnavailable, "copilot_grant_unavailable", err.Error()
	case errors.Is(err, ErrOAuthFlowStale), errors.Is(err, ErrGitHubWorkspaceRequired):
		status, code, message = http.StatusBadRequest, "github_invalid_request", err.Error()
	default:
		if c != nil && c.logger != nil {
			// Preserve correlation without echoing provider or store text.
			c.logger.Warn("Copilot App grant operation failed", zap.Error(err))
		}
	}
	ctx.JSON(status, gin.H{"code": code, "error": message})
}
