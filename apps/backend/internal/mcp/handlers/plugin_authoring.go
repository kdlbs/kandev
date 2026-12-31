package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// pluginAuthorizer verifies the running chat on every tool call.
type pluginAuthorizer interface {
	Authorize(ctx context.Context, taskID, sessionID string) (plugins.Author, error)
}

// pluginAuthoringContext is the only way a plugin authoring handler learns who
// is calling. Identity comes from the execution stream; arguments that name an
// identity are rejected. A non-nil response or error is the refusal to return.
func pluginAuthoringContext(
	ctx context.Context, msg *ws.Message, authorizer pluginAuthorizer,
) (map[string]json.RawMessage, plugins.Author, *ws.Message, error) {
	fields, response, err := canvasPayloadFields(msg)
	if response != nil || err != nil {
		return nil, plugins.Author{}, response, err
	}
	if identityErr := rejectCanvasIdentityFields(fields); identityErr != nil {
		response, err = canvasBadRequest(msg, identityErr.Error())
		return nil, plugins.Author{}, response, err
	}
	execution, ok := streams.MCPExecutionContextFromContext(ctx)
	if !ok || authorizer == nil {
		response, err = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeUnauthorized,
			"plugin authoring requires a bound chat execution", nil)
		return nil, plugins.Author{}, response, err
	}
	author, authErr := authorizer.Authorize(ctx, execution.TaskID, execution.SessionID)
	if authErr != nil {
		message := plugins.ErrAuthoringDenied.Error()
		if errors.Is(authErr, plugins.ErrAuthoringDenied) {
			message = authErr.Error()
		}
		response, err = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, message, nil)
		return nil, plugins.Author{}, response, err
	}
	return fields, author, nil, nil
}

// SetPluginAuthoring wires the private draft handlers. Both values are
// required; without them the actions stay unregistered.
func (h *Handlers) SetPluginAuthoring(authorizer pluginAuthorizer, drafts plugins.DraftService) {
	h.pluginAuthorizer = authorizer
	h.pluginDrafts = drafts
}

func (h *Handlers) registerPluginAuthoringHandlers(d mcpActionRegistrar) {
	if h.pluginAuthorizer == nil || h.pluginDrafts == nil {
		return
	}
	d.RegisterFunc(ws.ActionMCPCreatePlugin, h.handleCreatePlugin)
	d.RegisterFunc(ws.ActionMCPCheckPlugin, h.handleCheckPlugin)
	d.RegisterFunc(ws.ActionMCPListPlugins, h.handleListPlugin)
}

func (h *Handlers) handleCreatePlugin(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	fields, author, response, err := pluginAuthoringContext(ctx, msg, h.pluginAuthorizer)
	if response != nil || err != nil {
		return response, err
	}
	if err := pluginAllowFields(fields, "requestId", "title", "recipe"); err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	requestID, err := pluginStringField(fields, "requestId", true)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	title, err := pluginStringField(fields, "title", true)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	recipe, err := pluginStringField(fields, "recipe", true)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	result, callErr := h.pluginDrafts.CreateDraft(ctx, author, plugins.DraftCreateRequest{
		RequestID: requestID, Title: title, Recipe: recipe,
	})
	return h.pluginDraftResponse(msg, result, callErr)
}

func (h *Handlers) handleCheckPlugin(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	fields, author, response, err := pluginAuthoringContext(ctx, msg, h.pluginAuthorizer)
	if response != nil || err != nil {
		return response, err
	}
	if err := pluginAllowFields(fields, "requestId", "id", "baseDraft", "title", "source"); err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	if _, present := fields["source"]; !present {
		return canvasBadRequest(msg, "source is required")
	}
	requestID, err := pluginStringField(fields, "requestId", true)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	id, err := pluginStringField(fields, "id", true)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	baseDraft, err := pluginBaseDraftField(fields)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	title, err := pluginStringField(fields, "title", true)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	source, err := pluginStringField(fields, "source", false)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	result, callErr := h.pluginDrafts.CheckDraft(ctx, author, plugins.DraftCheckRequest{
		RequestID: requestID, ID: id, BaseDraft: baseDraft, Title: title, Source: source,
	})
	return h.pluginDraftResponse(msg, result, callErr)
}

func (h *Handlers) handleListPlugin(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	fields, author, response, err := pluginAuthoringContext(ctx, msg, h.pluginAuthorizer)
	if response != nil || err != nil {
		return response, err
	}
	if err := pluginAllowFields(fields, "id"); err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	id, err := pluginStringField(fields, "id", false)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	result, callErr := h.pluginDrafts.ListDrafts(ctx, author, plugins.DraftListRequest{ID: id})
	return h.pluginDraftResponse(msg, result, callErr)
}

func pluginAllowFields(fields map[string]json.RawMessage, allowed ...string) error {
	names := make(map[string]bool, len(allowed))
	for _, name := range allowed {
		names[name] = true
	}
	for name := range fields {
		if !names[name] {
			return fmt.Errorf("unexpected field %q", name)
		}
	}
	return nil
}

func pluginStringField(fields map[string]json.RawMessage, name string, required bool) (string, error) {
	raw, present := fields[name]
	if !present {
		if required {
			return "", fmt.Errorf("%s is required", name)
		}
		return "", nil
	}
	var value string
	if string(raw) == jsonNull || json.Unmarshal(raw, &value) != nil {
		return "", fmt.Errorf("%s must be a string", name)
	}
	if required && strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}

func pluginBaseDraftField(fields map[string]json.RawMessage) (int64, error) {
	raw, present := fields["baseDraft"]
	if !present || string(raw) == jsonNull {
		return 0, errors.New("baseDraft is required")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return 0, errors.New("baseDraft must be a positive integer")
	}
	number, ok := value.(json.Number)
	if !ok {
		return 0, errors.New("baseDraft must be a positive integer")
	}
	revision, err := number.Int64()
	if err != nil || revision < 1 {
		return 0, errors.New("baseDraft must be a positive integer")
	}
	return revision, nil
}

func (h *Handlers) pluginDraftResponse(msg *ws.Message, result any, operationErr error) (*ws.Message, error) {
	if operationErr == nil {
		return ws.NewResponse(msg.ID, msg.Action, result)
	}
	switch {
	case errors.Is(operationErr, plugins.ErrDraftNotFound):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "draft not found", nil)
	case errors.Is(operationErr, plugins.ErrDraftConflict):
		return pluginDraftConflictResponse(msg, operationErr)
	case errors.Is(operationErr, plugins.ErrDraftValidation):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, operationErr.Error(), nil)
	case errors.Is(operationErr, plugins.ErrAuthoringDenied):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, operationErr.Error(), nil)
	default:
		if h.logger != nil {
			h.logger.Warn("plugin draft operation failed", zap.Error(operationErr))
		}
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "plugin draft operation failed", nil)
	}
}

func pluginDraftConflictResponse(msg *ws.Message, operationErr error) (*ws.Message, error) {
	message := "draft conflict"
	var details map[string]interface{}
	var conflict *plugins.DraftConflictError
	if errors.As(operationErr, &conflict) && conflict != nil {
		if conflict.Reason != "" {
			message = conflict.Reason
		}
		if conflict.CurrentRevision > 0 {
			details = map[string]interface{}{"revision": conflict.CurrentRevision}
		}
	}
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, message, details)
}
