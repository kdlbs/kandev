package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
)

func (h *WorkspaceHandlers) httpWorkspaceRunningTaskCounts(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	resp, err := h.service.GetWorkspaceRunningTaskCounts(c.Request.Context())
	if err != nil {
		h.logger.Warn("failed to read workspace running task counts", zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "workspace running task counts unavailable"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *WorkspaceHandlers) httpWorkspaceOverviewTasks(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	filter := c.DefaultQuery("filter", "all")
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > 500 ||
		(filter != "all" && filter != "waiting" && filter != "running") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "filter must be all, waiting or running and limit 1..500"})
		return
	}

	page, err := h.service.GetWorkspaceOverviewTasks(c.Request.Context(), c.Param("id"), filter, limit)
	if err != nil {
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) || service.IsForbidden(err) || isClientDisconnect(err) {
			handleNotFound(c, h.logger, err, "workspace not found")
			return
		}
		h.logger.Warn("failed to read workspace overview tasks", zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "workspace overview tasks unavailable"})
		return
	}
	c.JSON(http.StatusOK, page)
}
