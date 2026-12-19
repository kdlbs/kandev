package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/prompts/controller"
	"github.com/kandev/kandev/internal/prompts/dto"
	"github.com/kandev/kandev/internal/prompts/service"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
)

type Handlers struct {
	controller *controller.Controller
	logger     *logger.Logger
}

// Prompt fields are validated independently by the service. Leave enough
// room for JSON syntax and escaping around the one-megabyte content field.
const maxPromptRequestBodyBytes = 8 << 20

func NewHandlers(ctrl *controller.Controller, log *logger.Logger) *Handlers {
	return &Handlers{
		controller: ctrl,
		logger:     log.WithFields(zap.String("component", "prompts-handlers")),
	}
}

func RegisterRoutes(router *gin.Engine, ctrl *controller.Controller, log *logger.Logger) {
	handlers := NewHandlers(ctrl, log)
	api := router.Group("/api/v1")
	api.GET("/prompts", handlers.httpListPrompts)
	manageConfig := authz.RequireOrgScope(authz.ScopeOrgConfigManage)
	api.POST("/prompts", manageConfig, handlers.httpCreatePrompt)
	api.PATCH("/prompts/:id", manageConfig, handlers.httpUpdatePrompt)
	api.DELETE("/prompts/:id", manageConfig, handlers.httpDeletePrompt)
	// Transfer routes: export needs no permission beyond the list group;
	// import writes configuration.
	api.GET("/prompts/export", handlers.httpExportPrompts)
	api.GET("/prompts/:id/export", handlers.httpExportPrompt)
	api.POST("/prompts/import", manageConfig, handlers.httpImportPrompts)
}

func (h *Handlers) httpListPrompts(c *gin.Context) {
	resp, err := h.controller.ListPrompts(c.Request.Context())
	if err != nil {
		h.logger.Error("failed to list prompts", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list prompts"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) httpCreatePrompt(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPromptRequestBodyBytes)
	var req dto.CreatePromptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.controller.CreatePrompt(c.Request.Context(), req)
	if err != nil {
		status, message := http.StatusInternalServerError, "failed to create prompt"
		switch {
		case errors.Is(err, service.ErrInvalidPrompt):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, service.ErrPromptAlreadyExists):
			status, message = http.StatusConflict, err.Error()
		case errors.Is(err, service.ErrPromptListLimit):
			status, message = http.StatusUnprocessableEntity, err.Error()
		}
		logRejection(h.logger, "create prompt rejected", "failed to create prompt", err, status)
		c.JSON(status, gin.H{"error": message})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) httpUpdatePrompt(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPromptRequestBodyBytes)
	var req dto.UpdatePromptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.controller.UpdatePrompt(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		status, message := http.StatusInternalServerError, "failed to update prompt"
		switch {
		case errors.Is(err, service.ErrInvalidPrompt):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, service.ErrPromptNotFound):
			status, message = http.StatusNotFound, err.Error()
		case errors.Is(err, promptstore.ErrPromptWriteRejected), errors.Is(err, service.ErrPromptSyncManaged):
			status, message = http.StatusConflict, err.Error()
		case errors.Is(err, service.ErrPromptAlreadyExists):
			status, message = http.StatusConflict, err.Error()
		}
		logRejection(h.logger, "update prompt rejected", "failed to update prompt", err, status)
		c.JSON(status, gin.H{"error": message})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// logRejection keeps the error-rate dashboard clean by logging client-driven
// 4xx outcomes at Info level and reserving Error for unexpected 500s.
func logRejection(log *logger.Logger, infoMsg, errorMsg string, err error, status int) {
	if status >= http.StatusInternalServerError {
		log.Error(errorMsg, zap.Error(err))
		return
	}
	log.Info(infoMsg, zap.Error(err), zap.Int("status", status))
}

func (h *Handlers) httpDeletePrompt(c *gin.Context) {
	if err := h.controller.DeletePrompt(c.Request.Context(), c.Param("id")); err != nil {
		if errors.Is(err, service.ErrPromptSyncManaged) {
			logRejection(h.logger, "delete prompt rejected", "failed to delete prompt", err, http.StatusConflict)
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("failed to delete prompt", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete prompt"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
