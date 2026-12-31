package handlers

import (
	"context"
	"encoding/json"
	"errors"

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
