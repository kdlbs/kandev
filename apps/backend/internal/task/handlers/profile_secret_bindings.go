package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

func (h *WorkspaceHandlers) httpProfileSecretBindings(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	slots, err := h.service.ListWorkspaceProfileSecretSlots(c.Request.Context(), c.Param("id"))
	if err != nil {
		profileSecretBindingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"slots": slots})
}

func (h *WorkspaceHandlers) httpPatchProfileSecretBindings(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, models.ErrProfileSecretBindingConflict):
		status = http.StatusConflict
	case errors.Is(err, service.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, repoerrors.ErrWorkspaceNotFound):
		status = http.StatusNotFound
	case errors.Is(err, models.ErrInvalidProfileSecretBinding):
		status = http.StatusBadRequest
	}
	body := gin.H{"error": "workspace profile credentials unavailable", "code": "workspace_profile_credentials_unavailable"}
	var field *models.ProfileSecretBindingError
	if errors.As(err, &field) && (status == http.StatusConflict || status == http.StatusBadRequest) {
		body["slot_id"] = field.SlotID
	}
	c.JSON(status, body)
}
