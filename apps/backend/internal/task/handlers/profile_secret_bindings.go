package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
)

func (h *WorkspaceHandlers) httpProfileSecretBindings(c *gin.Context) {
	slots, err := h.service.ListWorkspaceProfileSecretSlots(c.Request.Context(), c.Param("id"))
	if err != nil {
		profileSecretBindingError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"slots": slots})
}

func (h *WorkspaceHandlers) httpPatchProfileSecretBindings(c *gin.Context) {
	var body struct {
		Bindings []models.ProfileSecretBindingPatch `json:"bindings"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid profile credential changes"})
		return
	}
	slots, err := h.service.PatchWorkspaceProfileSecretBindings(c.Request.Context(), c.Param("id"), body.Bindings)
	if err != nil {
		profileSecretBindingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"slots": slots})
}
func profileSecretBindingError(c *gin.Context, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, models.ErrProfileSecretBindingConflict):
		status = http.StatusConflict
	case errors.Is(err, service.ErrForbidden):
		status = http.StatusForbidden
	}
	c.JSON(status, gin.H{"error": "workspace profile credentials unavailable", "code": "workspace_profile_credentials_unavailable"})
}
