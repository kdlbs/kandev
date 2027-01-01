package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
	"go.uber.org/zap"
)

func (h *RepositoryHandlers) httpRepositoryUsage(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	usage, err := h.service.ListRepositoryUsage(c.Request.Context(), c.Param("id"))
	switch {
	case errors.Is(err, service.ErrRepositoryUsageIdentity):
		c.Status(http.StatusUnauthorized)
	case errors.Is(err, repoerrors.ErrWorkspaceNotFound):
		handleNotFound(c, h.logger, err, "workspace not found")
	case errors.Is(err, service.ErrForbidden):
		c.Status(http.StatusForbidden)
	case err != nil:
		h.logger.Error("failed to read repository usage", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read repository usage"})
	default:
		c.JSON(http.StatusOK, gin.H{"usage": usage})
	}
}
