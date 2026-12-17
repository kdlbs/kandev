package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const reviseProjectWorkerTool = "revise_agent_project_worker_kandev"

func (s *Server) registerProjectCoordinatorTools() {
	s.mcpServer.AddTool(mcp.NewToolWithRawSchema(
		"get_agent_project_kandev", "Read the current Agent Project and its coordinator status.",
		json.RawMessage(`{"type":"object","properties":{}}`),
	), s.wrapHandler("get_agent_project_kandev", s.projectReadHandler(ws.ActionMCPGetAgentProject)))
	s.mcpServer.AddTool(mcp.NewToolWithRawSchema(
		"list_agent_project_workers_kandev", "List direct workers in the current Agent Project with task, session, result, and repository branch status.",
		json.RawMessage(`{"type":"object","properties":{}}`),
	), s.wrapHandler("list_agent_project_workers_kandev", s.projectReadHandler(ws.ActionMCPListAgentProjectWorkers)))
	s.mcpServer.AddTool(
		mcp.NewTool("create_agent_project_worker_kandev",
			mcp.WithDescription("Create and start a direct project worker. Choose economy or frontier. Omit repositories to use every repository selected on the project; each explicit base_branch must be an available remote branch."),
			mcp.WithString("tier", mcp.Required(), mcp.Enum("economy", "frontier"), mcp.Description("Worker profile tier.")),
			mcp.WithString("title", mcp.Required(), mcp.Description("Short worker task title.")),
			mcp.WithString("prompt", mcp.Required(), mcp.Description("The worker's task instructions.")),
			mcp.WithArray("repositories", mcp.Description("Optional repository subset and remote base branches."), mcp.Items(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repository_id": map[string]any{"type": "string"},
					"base_branch":   map[string]any{"type": "string"},
				},
				"required": []string{"repository_id"},
			})),
			mcp.WithBoolean("auto_archive", mcp.Description("Archive this worker automatically after its report is accepted. Defaults to false and is immutable after creation.")),
			mcp.WithSchemaAdditionalProperties(false),
		),
		s.wrapHandler("create_agent_project_worker_kandev", s.createProjectWorkerHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("message_agent_project_worker_kandev",
			mcp.WithDescription("Send a follow-up message to one direct worker in this project."),
			mcp.WithString("worker_task_id", mcp.Required(), mcp.Description("The worker task ID from list_agent_project_workers_kandev.")),
			mcp.WithString("message", mcp.Required(), mcp.Description("Message for the worker.")),
			mcp.WithString("reply_to_question_id", mcp.Description("Answer only this pending worker question; never falls back to a revision.")),
			mcp.WithSchemaAdditionalProperties(false),
		),
		s.wrapHandler("message_agent_project_worker_kandev", s.messageProjectWorkerHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("stop_agent_project_worker_kandev",
			mcp.WithDescription("Stop one direct worker in this project."),
			mcp.WithString("worker_task_id", mcp.Required(), mcp.Description("The worker task ID from list_agent_project_workers_kandev.")),
			mcp.WithSchemaAdditionalProperties(false),
		),
		s.wrapHandler("stop_agent_project_worker_kandev", s.stopProjectWorkerHandler()),
	)
	registerProjectReviewTools(s)
	registerProjectNotesTools(s)
}

func registerProjectReviewTools(s *Server) {
	for _, tool := range []struct {
		name, description string
	}{
		{"accept_agent_project_worker_kandev", "Accept the latest successful report for a worker revision."},
		{reviseProjectWorkerTool, "Request changes for a worker revision and send the revision message to the same worker."},
		{"cancel_agent_project_cleanup_kandev", "Cancel blocked or pending automatic worker cleanup for an accepted report."},
		{"retry_agent_project_cleanup_kandev", "Retry automatic cleanup for the same accepted report and generation."},
	} {
		s.registerProjectReviewTool(tool.name, tool.description)
	}
}

func (s *Server) registerProjectReviewTool(name, description string) {
	tool := mcp.NewTool(name,
		mcp.WithDescription(description),
		mcp.WithString("worker_task_id", mcp.Required(), mcp.Description("Direct worker task ID.")),
		mcp.WithString("report_id", mcp.Required(), mcp.Description("Latest report ID for the revision.")),
		mcp.WithNumber("generation", mcp.Required(), mcp.Description("Worker review generation.")),
		mcp.WithString("request_id", mcp.Required(), mcp.Description("Idempotent action request ID.")),
		mcp.WithSchemaAdditionalProperties(false),
	)
	if name == reviseProjectWorkerTool {
		tool = mcp.NewTool(name,
			mcp.WithDescription(description),
			mcp.WithString("worker_task_id", mcp.Required(), mcp.Description("Direct worker task ID.")),
			mcp.WithString("report_id", mcp.Required(), mcp.Description("Latest report ID for the revision.")),
			mcp.WithNumber("generation", mcp.Required(), mcp.Description("Worker review generation.")),
			mcp.WithString("request_id", mcp.Required(), mcp.Description("Idempotent action request ID.")),
			mcp.WithString("message", mcp.Required(), mcp.Description("Revision instructions for the worker.")),
			mcp.WithSchemaAdditionalProperties(false),
		)
	}
	s.mcpServer.AddTool(tool, s.wrapHandler(name, s.projectReviewActionHandler(name)))
}

func registerProjectNotesTools(s *Server) {
	s.mcpServer.AddTool(mcp.NewTool("read_agent_project_notes_kandev",
		mcp.WithDescription("Read the current Agent Project notes.md content and revision."),
		mcp.WithSchemaAdditionalProperties(false),
	), s.wrapHandler("read_agent_project_notes_kandev", s.readProjectNotesHandler()))
	s.mcpServer.AddTool(mcp.NewTool("write_agent_project_notes_kandev",
		mcp.WithDescription("Write canonical Agent Project notes.md with expected revision fencing."),
		mcp.WithString("content", mcp.Required(), mcp.Description("Complete notes.md content.")),
		mcp.WithString("expected_revision", mcp.Required(), mcp.Description("Revision hash returned by read_agent_project_notes_kandev.")),
		mcp.WithSchemaAdditionalProperties(false),
	), s.wrapHandler("write_agent_project_notes_kandev", s.writeProjectNotesHandler()))
}

func (s *Server) registerProjectWorkerTools() {
	s.mcpServer.AddTool(mcp.NewToolWithRawSchema(
		"get_agent_project_task_kandev", "Read this worker's project task, session outcome, and repository branch status.",
		json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
	), s.wrapHandler("get_agent_project_task_kandev", s.projectReadHandler(ws.ActionMCPGetAgentProjectTask)))
	s.mcpServer.AddTool(mcp.NewTool("report_agent_project_worker_kandev",
		mcp.WithDescription("Submit a successful worker report for the current revision. Same submission_id and payload returns the original result; changed payload conflicts."),
		mcp.WithString("submission_id", mcp.Required(), mcp.Description("Idempotent submission ID.")),
		mcp.WithString("summary", mcp.Required(), mcp.Description("Bounded report summary.")),
		mcp.WithArray("artifacts", mcp.Description("Artifact references that remain retrievable after cleanup."), mcp.Items(map[string]any{"type": "string"})),
		mcp.WithSchemaAdditionalProperties(false),
	), s.wrapHandler("report_agent_project_worker_kandev", s.reportProjectWorkerHandler()))
}

func (s *Server) projectReadHandler(action string) server.ToolHandlerFunc {
	return func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, action, map[string]interface{}{}, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return projectResult(result), nil
	}
}

func (s *Server) createProjectWorkerHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tier, err := req.RequireString("tier")
		if err != nil {
			return mcp.NewToolResultError("tier is required"), nil
		}
		title, err := req.RequireString("title")
		if err != nil {
			return mcp.NewToolResultError("title is required"), nil
		}
		prompt, err := req.RequireString("prompt")
		if err != nil {
			return mcp.NewToolResultError("prompt is required"), nil
		}
		if err := rejectUnknownToolArguments(req, "tier", "title", "prompt", "repositories", "auto_archive"); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		payload := map[string]interface{}{"tier": tier, "title": title, "prompt": prompt}
		if repositories, ok := req.GetArguments()["repositories"]; ok && repositories != nil {
			payload["repositories"] = repositories
		}
		if autoArchive, ok := req.GetArguments()["auto_archive"]; ok {
			value, valid := autoArchive.(bool)
			if !valid {
				return mcp.NewToolResultError("auto_archive must be a boolean"), nil
			}
			payload["auto_archive"] = value
		}
		return s.callProjectTool(ctx, ws.ActionMCPCreateAgentProjectWorker, payload)
	}
}

func (s *Server) messageProjectWorkerHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := rejectUnknownToolArguments(req, "worker_task_id", "message", "reply_to_question_id"); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		workerID, err := req.RequireString("worker_task_id")
		if err != nil {
			return mcp.NewToolResultError("worker_task_id is required"), nil
		}
		message, err := req.RequireString("message")
		if err != nil {
			return mcp.NewToolResultError("message is required"), nil
		}
		payload := map[string]interface{}{"worker_task_id": workerID, "message": message}
		if questionID := req.GetString("reply_to_question_id", ""); questionID != "" {
			payload["reply_to_question_id"] = questionID
		}
		return s.callProjectTool(ctx, ws.ActionMCPMessageAgentProjectWorker, payload)
	}
}

func (s *Server) stopProjectWorkerHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		workerID, err := req.RequireString("worker_task_id")
		if err != nil {
			return mcp.NewToolResultError("worker_task_id is required"), nil
		}
		return s.callProjectTool(ctx, ws.ActionMCPStopAgentProjectWorker, map[string]interface{}{"worker_task_id": workerID})
	}
}

func (s *Server) callProjectTool(ctx context.Context, action string, payload map[string]interface{}) (*mcp.CallToolResult, error) {
	var result map[string]interface{}
	if err := s.backend.RequestPayload(ctx, action, payload, &result); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return projectResult(result), nil
}

func projectResult(result map[string]interface{}) *mcp.CallToolResult {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return mcp.NewToolResultError("could not format project result")
	}
	return mcp.NewToolResultText(string(data))
}

func rejectUnknownToolArguments(req mcp.CallToolRequest, allowed ...string) error {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		allowedSet[name] = struct{}{}
	}
	for name := range req.GetArguments() {
		if _, ok := allowedSet[name]; !ok {
			return fmt.Errorf("unknown argument %q", name)
		}
	}
	return nil
}

func (s *Server) reportProjectWorkerHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := rejectUnknownToolArguments(req, "submission_id", "summary", "artifacts"); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		submissionID, err := req.RequireString("submission_id")
		if err != nil {
			return mcp.NewToolResultError("submission_id is required"), nil
		}
		summary, err := req.RequireString("summary")
		if err != nil {
			return mcp.NewToolResultError("summary is required"), nil
		}
		artifacts := req.GetStringSlice("artifacts", nil)
		payload := map[string]interface{}{"submission_id": submissionID, "summary": summary}
		if artifacts != nil {
			payload["artifacts"] = artifacts
		}
		return s.callProjectTool(ctx, ws.ActionMCPReportAgentProjectWorker, payload)
	}
}

func (s *Server) projectReviewActionHandler(toolName string) server.ToolHandlerFunc {
	action := map[string]string{
		"accept_agent_project_worker_kandev":  ws.ActionMCPAcceptAgentProjectWorker,
		reviseProjectWorkerTool:               ws.ActionMCPReviseAgentProjectWorker,
		"cancel_agent_project_cleanup_kandev": ws.ActionMCPCancelAgentProjectCleanup,
		"retry_agent_project_cleanup_kandev":  ws.ActionMCPRetryAgentProjectCleanup,
	}[toolName]
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		allowed := []string{"worker_task_id", "report_id", "generation", "request_id"}
		if toolName == reviseProjectWorkerTool {
			allowed = append(allowed, "message")
		}
		if err := rejectUnknownToolArguments(req, allowed...); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		workerID, err := req.RequireString("worker_task_id")
		if err != nil {
			return mcp.NewToolResultError("worker_task_id is required"), nil
		}
		reportID, err := req.RequireString("report_id")
		if err != nil {
			return mcp.NewToolResultError("report_id is required"), nil
		}
		requestID, err := req.RequireString("request_id")
		if err != nil {
			return mcp.NewToolResultError("request_id is required"), nil
		}
		generation := req.GetInt("generation", 0)
		if generation <= 0 {
			return mcp.NewToolResultError("generation must be a positive integer"), nil
		}
		payload := map[string]interface{}{
			"worker_task_id": workerID, "report_id": reportID,
			"generation": generation, "request_id": requestID,
		}
		if toolName == reviseProjectWorkerTool {
			message, err := req.RequireString("message")
			if err != nil {
				return mcp.NewToolResultError("message is required"), nil
			}
			payload["message"] = message
		}
		return s.callProjectTool(ctx, action, payload)
	}
}

func (s *Server) readProjectNotesHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := rejectUnknownToolArguments(req); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.callProjectTool(ctx, ws.ActionMCPReadAgentProjectNotes, map[string]interface{}{})
	}
}

func (s *Server) writeProjectNotesHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := rejectUnknownToolArguments(req, "content", "expected_revision"); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		content, err := req.RequireString("content")
		if err != nil {
			return mcp.NewToolResultError("content is required"), nil
		}
		revision, err := req.RequireString("expected_revision")
		if err != nil {
			return mcp.NewToolResultError("expected_revision is required"), nil
		}
		return s.callProjectTool(ctx, ws.ActionMCPWriteAgentProjectNotes, map[string]interface{}{
			"content": content, "expected_revision": revision,
		})
	}
}
