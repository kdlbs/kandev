package mcp

import (
	"context"
	"encoding/json"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

// registerExternalTaskMessageTools registers the user-facing conversation
// tools that belong only to the external MCP surface. Peer agent messaging
// (message_task_kandev) and task-wide stop (stop_task_kandev) keep their
// session-bound authority and are deliberately absent here.
func (s *Server) registerExternalTaskMessageTools() {
	s.mcpServer.AddTool(
		mcp.NewTool("send_task_message_kandev",
			mcp.WithDescription(`Send a plain-text user follow-up to one existing task session.

The caller must supply the exact task, session, and session_incarnation_id returned by list_task_sessions_kandev. client_message_id is the caller's UUID idempotency key: retrying the same arguments returns the original admission and never creates a second queue entry or prompt. Changing content, delivery_mode, or expected_turn_id under the same client_message_id returns CONFLICT.

delivery_mode "queued" (the default) admits the message to the session's user queue; an idle promptable session with an empty queue may dispatch it immediately. delivery_mode "interrupt" requires expected_turn_id and attempts to replace that observed turn with this exact follow-up, but still accepts the message first. Poll get_task_conversation_kandev with its after cursor for delivery and the reply. Use get_task_message_status_kandev after a timeout or lost response.`),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(mcpKeyTaskID, mcp.Required(), mcp.Description("Task UUID that owns the target session.")),
			mcp.WithString("session_id", mcp.Required(), mcp.Description("Existing session UUID belonging to task_id.")),
			mcp.WithString("session_incarnation_id", mcp.Required(), mcp.Description("The session_incarnation_id returned by list_task_sessions_kandev for this session.")),
			mcp.WithString("content", mcp.Required(), mcp.Description("Plain-text follow-up message.")),
			mcp.WithString("client_message_id", mcp.Required(), mcp.Description("Caller-generated UUID idempotency key, scoped to this user and session incarnation.")),
			mcp.WithString("delivery_mode", mcp.Enum("queued", "interrupt"), mcp.Description("queued (default) admits to the session queue; interrupt also attempts to replace expected_turn_id.")),
			mcp.WithString("expected_turn_id", mcp.Description("Active turn ID observed from get_task_conversation_kandev include_active_turn. Required for interrupt and rejected for queued.")),
		),
		s.wrapSensitiveHandler("send_task_message_kandev", s.externalSendTaskMessageHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("get_task_message_status_kandev",
			mcp.WithDescription(`Read whether this caller's send_task_message_kandev request was accepted.

Lookup is scoped to the same user, task, session, and session_incarnation_id as the send. It performs no dispatch, never changes the queue, and never returns the message content. A missing receipt returns status "not_found". Acceptance confirms admission only; use get_task_conversation_kandev with its after cursor to observe delivery and replies.`),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(mcpKeyTaskID, mcp.Required(), mcp.Description("Task UUID that owns the target session.")),
			mcp.WithString("session_id", mcp.Required(), mcp.Description("Target session UUID belonging to task_id.")),
			mcp.WithString("session_incarnation_id", mcp.Required(), mcp.Description("The session incarnation used when the message was sent.")),
			mcp.WithString("client_message_id", mcp.Required(), mcp.Description("The same client_message_id supplied to send_task_message_kandev.")),
		),
		s.wrapHandler("get_task_message_status_kandev", s.externalGetTaskMessageStatusHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("stop_task_session_kandev",
			mcp.WithDescription(`Stop one observed active turn in an existing task session.

Supply the exact task, session, and session_incarnation_id, plus expected_turn_id from get_task_conversation_kandev include_active_turn. The stop is silent: it submits no message, cancels no sibling session or successor turn, and issues no workflow completion signal. A stale turn or an overlapping cancellation returns CONFLICT and leaves the successor alone.`),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithIdempotentHintAnnotation(false),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(mcpKeyTaskID, mcp.Required(), mcp.Description("Task UUID that owns the target session.")),
			mcp.WithString("session_id", mcp.Required(), mcp.Description("Session UUID whose observed turn should stop.")),
			mcp.WithString("session_incarnation_id", mcp.Required(), mcp.Description("The session_incarnation_id returned by list_task_sessions_kandev for this session.")),
			mcp.WithString("expected_turn_id", mcp.Required(), mcp.Description("The active turn ID the caller observed and wants to stop.")),
		),
		s.wrapHandler("stop_task_session_kandev", s.externalStopTaskSessionHandler()),
	)
}

func (s *Server) externalSendTaskMessageHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload, err := externalConversationPayload(req,
			"session_id", "session_incarnation_id", "content", "client_message_id",
		)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		copyOptionalStringArg(payload, req, "delivery_mode")
		copyOptionalStringArg(payload, req, "expected_turn_id")
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPSendTaskMessage, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) externalGetTaskMessageStatusHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload, err := externalConversationPayload(req,
			"session_id", "session_incarnation_id", "client_message_id",
		)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPGetTaskMessageStatus, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) externalStopTaskSessionHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload, err := externalConversationPayload(req,
			"session_id", "session_incarnation_id", "expected_turn_id",
		)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPStopTaskSession, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func externalConversationPayload(
	req mcp.CallToolRequest,
	requiredKeys ...string,
) (map[string]interface{}, error) {
	taskID, err := req.RequireString(mcpKeyTaskID)
	if err != nil {
		return nil, err
	}
	payload := map[string]interface{}{mcpKeyTaskID: taskID}
	for _, key := range requiredKeys {
		value, err := req.RequireString(key)
		if err != nil {
			return nil, err
		}
		payload[key] = value
	}
	return payload, nil
}
