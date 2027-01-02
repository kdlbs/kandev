package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"go.uber.org/zap"
)

func (h *TaskHandlers) httpTaskArchivePreflight(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "archive details are unavailable"})
		return
	}
	result, err := h.service.GetTaskArchivePreflight(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
			return
		}
		h.logger.Error("failed to load task archive preflight",
			zap.String("task_id", c.Param("id")), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load archive details"})
		return
	}
	c.JSON(http.StatusOK, result)
}
