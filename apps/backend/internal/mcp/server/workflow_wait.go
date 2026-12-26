package mcp

import (
	"context"
	"encoding/json"
	"strings"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func (s *Server) registerWorkflowWaitTool() {
	s.mcpServer.AddTool(
		mcp.NewTool("wait_for_event_kandev",
			mcp.WithDescription(`Discover safe event handles for this task session, register or cancel a durable wait. Register only a returned source_ref and provide a finite RFC3339 deadline no more than 24 hours away. After a registered wait, end the turn promptly; do not call step_complete_kandev for that turn. Stale handles require discover again. Unsupported source kinds return unsupported.`),
			mcp.WithString("operation", mcp.Required(), mcp.Enum("register", "cancel", "discover"), mcp.Description("Operation to perform.")),
			mcp.WithString("operation_id", mcp.Description("Stable caller generated identity for a register or cancel operation. Reuse it only for an exact retry.")),
			mcp.WithString("kind", mcp.Enum("ci", "process", "lock", "reviewer_reply", "verification"), mcp.Description("Optional source kind filter for discover; source kind for register.")),
			mcp.WithString("source_ref", mcp.Description("Opaque handle returned by discover. Required for register.")),
			mcp.WithString("deadline", mcp.Description("Finite RFC3339 deadline, no more than 24 hours from now. Required for register.")),
			mcp.WithString("cursor", mcp.Description("Optional source cursor returned by discover. It must match the returned handle.")),
			mcp.WithString("wait_id", mcp.Description("Wait identifier returned by register. Required for cancel.")),
		),
		s.wrapHandler("wait_for_event_kandev", s.workflowWaitHandler()),
	)
}

func (s *Server) workflowWaitHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if s.taskID == "" || s.sessionID == "" {
			return mcp.NewToolResultError("wait_for_event_kandev requires a bound task and session"), nil
		}
		operation := strings.TrimSpace(req.GetString("operation", ""))
		if operation == "" {
			return mcp.NewToolResultError("operation is required"), nil
		}
		payload := map[string]any{
			"task_id": s.taskID, "session_id": s.sessionID, "operation": operation,
			"operation_id": strings.TrimSpace(req.GetString("operation_id", "")),
			"kind":         strings.TrimSpace(req.GetString("kind", "")),
			"source_ref":   strings.TrimSpace(req.GetString("source_ref", "")),
			"deadline":     strings.TrimSpace(req.GetString("deadline", "")),
			"cursor":       req.GetString("cursor", ""),
			"wait_id":      strings.TrimSpace(req.GetString("wait_id", "")),
		}
		if turnID := workflowInvocationIDFromContext(ctx); turnID != "" {
			payload["workflow_invocation_id"] = turnID
		}
		var result map[string]any
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPWaitForEvent, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}
