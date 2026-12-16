package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/prompts/models"
	promptservice "github.com/kandev/kandev/internal/prompts/service"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// PromptTransfer is the prompts-service surface the MCP transfer handlers
// need: document export by name list and whole-document import.
type PromptTransfer interface {
	ExportPrompts(context.Context, []string) (*models.PromptExport, error)
	ImportPrompts(context.Context, *models.PromptExport) (*promptservice.ImportResult, error)
}

// SetPromptTransfer wires the export/import transfer service. When no
// SetPromptWriter call has configured the auth flag, identity-less callers are
// treated as an auth-disabled deployment, matching the production wiring.
func (h *Handlers) SetPromptTransfer(transfer PromptTransfer) {
	h.promptTransfer = transfer
	if h.promptAuthEnabled == nil {
		h.promptAuthEnabled = func() bool { return false }
	}
}

// handleExportSharedPrompts returns the portable document as JSON. An empty
// payload or a null names list exports every prompt; a names list is trimmed
// per the saved-prompt name rule before the service match.
func (h *Handlers) handleExportSharedPrompts(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req struct {
		Names []string `json:"names"`
	}
	if len(msg.Payload) > 0 {
		if err := json.Unmarshal(msg.Payload, &req); err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
		}
	}
	names := req.Names
	for i, name := range names {
		names[i] = strings.TrimSpace(name)
	}
	document, err := h.promptTransfer.ExportPrompts(ctx, names)
	if err != nil {
		return h.promptTransferError(msg, err)
	}
	return ws.NewResponse(msg.ID, msg.Action, document)
}

// handleImportSharedPrompts applies the whole-document create/skip/rejection
// rules. Permission is checked before the payload so a denied caller learns
// nothing about the document.
func (h *Handlers) handleImportSharedPrompts(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	if !h.canWriteSharedPrompts(ctx) {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "Shared prompt writes require org.config.manage", nil)
	}
	document, err := unmarshalStringField(msg.Payload, "document")
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if strings.TrimSpace(document) == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "document is required", nil)
	}
	if len(document) > promptservice.MaxImportDocumentBytes {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "document exceeds the 8 MiB import limit", nil)
	}
	parsed, err := promptservice.ParsePromptExport(document)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
	}
	result, err := h.promptTransfer.ImportPrompts(ctx, parsed)
	if err != nil {
		return h.promptTransferError(msg, err)
	}
	return ws.NewResponse(msg.ID, msg.Action, result)
}

// promptTransferError maps transfer errors to wire codes. Unknown failures
// log the detail and return a generic message so database internals never
// reach the caller.
func (h *Handlers) promptTransferError(msg *ws.Message, err error) (*ws.Message, error) {
	code, message := ws.ErrorCodeInternalError, "Saved prompt transfer failed"
	switch {
	case errors.Is(err, promptservice.ErrPromptNotFound):
		code, message = ws.ErrorCodeNotFound, "Saved prompt not found"
	case errors.Is(err, promptservice.ErrInvalidPrompt),
		errors.Is(err, promptservice.ErrPromptAlreadyExists),
		errors.Is(err, promptservice.ErrPromptListLimit):
		code, message = ws.ErrorCodeValidation, err.Error()
	case errors.Is(err, promptstore.ErrPromptWriteRejected):
		code, message = ws.ErrorCodeConflict, err.Error()
	default:
		h.logger.Error("saved prompt transfer failed", zap.Error(err))
	}
	return ws.NewError(msg.ID, msg.Action, code, message, nil)
}
