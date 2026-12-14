package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/editors/controller"
	"github.com/kdlbs/kandev/apps/backend/internal/editors/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/editors/service"
)

// serviceErrorStatus maps known service errors to HTTP status codes so
// client mistakes (bad worktree_id, unknown editor) don't surface as 500s.
func serviceErrorStatus(err error) int {
	switch {
	case errors.Is(err, service.ErrEditorNotFound), errors.Is(err, service.ErrWorkspaceNotFound):
		return http.StatusNotFound
	case errors.Is(err, service.ErrSessionForbidden):
		return http.StatusForbidden
	case errors.Is(err, service.ErrEditorConfigInvalid):
		return http.StatusBadRequest
	case errors.Is(err, service.ErrEditorUnavailable), errors.Is(err, service.ErrFolderUnavailable):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

type Handlers struct {
	controller *controller.Controller
	logger     *logger.Logger
}

func NewHandlers(ctrl *controller.Controller, log *logger.Logger) *Handlers {
	return &Handlers{
		controller: ctrl,
		logger:     log.WithFields(zap.String("component", "editors-handlers")),
	}
}

func RegisterRoutes(router *gin.Engine, ctrl *controller.Controller, log *logger.Logger) {
	handlers := NewHandlers(ctrl, log)
	api := router.Group("/api/v1")
	api.GET("/editors", handlers.httpListEditors)
	manageConfig := authz.RequireOrgScope(authz.ScopeOrgConfigManage)
	api.POST("/editors", manageConfig, handlers.httpCreateEditor)
	api.PATCH("/editors/:id", manageConfig, handlers.httpUpdateEditor)
	api.DELETE("/editors/:id", manageConfig, handlers.httpDeleteEditor)
	api.POST("/task-sessions/:id/open-editor", handlers.httpOpenSessionEditor)
	api.POST("/task-sessions/:id/open-folder", handlers.httpOpenFolder)
}

func (h *Handlers) httpListEditors(c *gin.Context) {
	resp, err := h.controller.ListEditors(c.Request.Context())
	if err != nil {
		h.logger.Error("failed to list editors", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list editors"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) httpOpenSessionEditor(c *gin.Context) {
	var req dto.OpenEditorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.controller.OpenSessionEditor(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		h.logger.Error("failed to open editor", zap.Error(err))
		c.JSON(serviceErrorStatus(err), gin.H{"error": "failed to open editor"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) httpCreateEditor(c *gin.Context) {
	var req dto.CreateEditorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.controller.CreateEditor(c.Request.Context(), req)
	if err != nil {
		h.logger.Error("failed to create editor", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create editor"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) httpUpdateEditor(c *gin.Context) {
	var req dto.UpdateEditorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.controller.UpdateEditor(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		h.logger.Error("failed to update editor", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update editor"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) httpDeleteEditor(c *gin.Context) {
	if err := h.controller.DeleteEditor(c.Request.Context(), c.Param("id")); err != nil {
		h.logger.Error("failed to delete editor", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete editor"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handlers) httpOpenFolder(c *gin.Context) {
	var req dto.OpenFolderRequest
	// The body is optional for backward compatibility; an empty body decodes
	// as EOF and keeps the zero value. Checking ContentLength instead would
	// silently drop the payload of chunked requests (ContentLength == -1).
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.controller.OpenFolder(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		h.logger.Error("failed to open folder", zap.Error(err))
		c.JSON(serviceErrorStatus(err), gin.H{"error": "failed to open folder"})
		return
	}
	c.JSON(http.StatusOK, resp)
}
