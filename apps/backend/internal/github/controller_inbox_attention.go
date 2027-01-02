package github

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (c *Controller) httpListInboxAttention(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	workspace := strings.TrimSpace(ctx.Query("workspace_id"))
	if workspace == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "workspace_id is required"})
		return
	}
	limit := inboxAttentionDefaultLimit
	if raw, supplied := ctx.GetQuery("limit"); supplied {
		value, err := strconv.Atoi(raw)
		if err != nil || value <= 0 {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a positive integer"})
			return
		}
		limit = min(value, inboxAttentionMaxLimit)
	}
	readCtx, cancel := context.WithTimeout(ctx.Request.Context(), 10*time.Second)
	defer cancel()
	view := strings.TrimSpace(ctx.Query("view"))
	if view == "" {
		view = "needs-you"
	}
	if view != "needs-you" && view != "hidden" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "view must be needs-you or hidden"})
		return
	}
	page, err := c.service.ListInboxAttentionForUser(readCtx, workspace, InboxAttentionUserID(readCtx), view, limit, ctx.Query("cursor"))
	if err != nil {
		writeInboxAttentionError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, page)
}

func (c *Controller) httpRefreshInboxAttention(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	workspace := strings.TrimSpace(ctx.Query("workspace_id"))
	if workspace == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "workspace_id is required"})
		return
	}
	retry, err := c.service.RequestInboxAttentionRefresh(ctx.Request.Context(), workspace)
	if err != nil {
		writeInboxAttentionError(ctx, err)
		return
	}
	if retry != nil {
		ctx.Header("Retry-After", strconv.Itoa(max(1, int(time.Until(*retry).Seconds())+1)))
		ctx.JSON(http.StatusTooManyRequests, gin.H{"code": "rate_limited", "error": "PR status refresh is temporarily deferred", "retry_at": retry})
		return
	}
	ctx.JSON(http.StatusAccepted, gin.H{})
}

func writeInboxAttentionError(ctx *gin.Context, err error) {
	if writeWatchWorkspaceError(ctx, "PR attention", err) {
		return
	}
	switch {
	case errors.Is(err, errInboxCursor):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid PR attention cursor"})
	case errors.Is(err, context.DeadlineExceeded):
		ctx.Header("Retry-After", "2")
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "PR attention is temporarily unavailable"})
	default:
		status, code := githubAuthErrorResponse(err)
		if status < 400 || status == http.StatusBadRequest {
			status = http.StatusInternalServerError
		}
		ctx.JSON(status, gin.H{"code": code, "error": "PR attention could not be retrieved"})
	}
}
