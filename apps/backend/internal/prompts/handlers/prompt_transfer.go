package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/prompts/dto"
	"github.com/kandev/kandev/internal/prompts/models"
	"github.com/kandev/kandev/internal/prompts/service"
)

// httpExportPrompts serves the all-prompts portable document in list order.
func (h *Handlers) httpExportPrompts(c *gin.Context) {
	document, err := h.controller.ExportPrompts(c.Request.Context(), nil)
	if err != nil {
		h.logger.Error("failed to export prompts", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export prompts"})
		return
	}
	respondPromptYAML(c, h.logger, document)
}

// httpExportPrompt serves the one-prompt document identified by :id.
func (h *Handlers) httpExportPrompt(c *gin.Context) {
	document, err := h.controller.ExportPrompt(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, service.ErrPromptNotFound) {
			logRejection(h.logger, "export prompt rejected", "failed to export prompt", err, http.StatusNotFound)
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("failed to export prompt", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export prompt"})
		return
	}
	respondPromptYAML(c, h.logger, document)
}

// httpImportPrompts validates the whole document, then creates new prompts and
// skips existing names. It fails before creating anything on invalid input or
// list-limit overflow.
func (h *Handlers) httpImportPrompts(c *gin.Context) {
	body, tooLarge, err := readPromptImportBody(c)
	if err != nil {
		h.logger.Error("failed to read import body", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read import payload"})
		return
	}
	if tooLarge {
		logRejection(h.logger, "import prompts rejected", "import payload too large",
			errors.New("body exceeds the request limit"), http.StatusRequestEntityTooLarge)
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "payload exceeds the 8 MiB request limit"})
		return
	}
	var req dto.ImportPromptsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		logRejection(h.logger, "import prompts rejected", "failed to import prompts", err, http.StatusBadRequest)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	document, err := service.ParsePromptExport(req.YAML)
	if err != nil {
		logRejection(h.logger, "import prompts rejected", "failed to import prompts", err, http.StatusBadRequest)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, err := h.controller.ImportPrompts(c.Request.Context(), document)
	if err != nil {
		status, message := http.StatusInternalServerError, "failed to import prompts"
		switch {
		case errors.Is(err, service.ErrInvalidPrompt):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, service.ErrPromptListLimit):
			status, message = http.StatusUnprocessableEntity, err.Error()
		case errors.Is(err, service.ErrPromptAlreadyExists):
			status, message = http.StatusConflict, err.Error()
		}
		logRejection(h.logger, "import prompts rejected", "failed to import prompts", err, status)
		c.JSON(status, gin.H{"error": message})
		return
	}
	c.JSON(http.StatusOK, result)
}

// readPromptImportBody reads at most the request limit plus one byte so an
// oversized payload is detected instead of silently truncated.
func readPromptImportBody(c *gin.Context) ([]byte, bool, error) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxPromptRequestBodyBytes+1))
	if err != nil {
		return nil, false, err
	}
	return body, len(body) > maxPromptRequestBodyBytes, nil
}

func respondPromptYAML(c *gin.Context, log *logger.Logger, document *models.PromptExport) {
	data, err := yaml.Marshal(document)
	if err != nil {
		log.Error("failed to marshal prompt export", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to marshal export"})
		return
	}
	c.Data(http.StatusOK, "application/x-yaml", data)
}
