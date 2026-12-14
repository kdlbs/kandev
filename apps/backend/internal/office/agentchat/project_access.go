package agentchat

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
)

func (h *handler) projectAccess(c *gin.Context) {
	ids, err := h.repo.AgentChatProjectAccess(c.Request.Context(), c.Param("wsId"), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load project access"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"project_ids": ids})
}

func (h *handler) setProjectAccess(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "enabled is required"})
		return
	}
	err := h.repo.SetAgentChatProjectAccess(c.Request.Context(), c.Param("wsId"), c.Param("id"), c.Param("projectId"), *req.Enabled)
	if errors.Is(err, sqlite.ErrInvalidChatProject) {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save project access"})
		return
	}
	c.Status(http.StatusNoContent)
}
