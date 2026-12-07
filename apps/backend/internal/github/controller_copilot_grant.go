package github

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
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
		writeCopilotGrantError(ctx, err)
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
		writeCopilotGrantError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func writeCopilotGrantError(ctx *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "github_internal_error"
	switch {
	case errors.Is(err, ErrCopilotAppGrantRequired):
		status, code = http.StatusUnauthorized, "copilot_grant_required"
	case errors.Is(err, ErrCopilotAppGrantInvalid):
		status, code = http.StatusUnauthorized, "copilot_grant_invalid"
	case errors.Is(err, ErrCopilotAppGrantForbidden), errors.Is(err, ErrDeploymentAppOperatorRequired):
		status, code = http.StatusForbidden, "copilot_grant_forbidden"
	case errors.Is(err, ErrCopilotAppGrantConflict):
		status, code = http.StatusConflict, "copilot_grant_conflict"
	case errors.Is(err, ErrCopilotAppGrantVerificationFailed):
		status, code = http.StatusBadRequest, "copilot_grant_invalid"
	case errors.Is(err, ErrCopilotAppGrantUnavailable):
		status, code = http.StatusServiceUnavailable, "copilot_grant_unavailable"
	case errors.Is(err, ErrOAuthFlowStale), errors.Is(err, ErrGitHubWorkspaceRequired):
		status, code = http.StatusBadRequest, "github_invalid_request"
	}
	ctx.JSON(status, gin.H{"code": code, "error": err.Error()})
}
