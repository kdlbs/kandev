package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	ws "github.com/kandev/kandev/pkg/websocket"
)

// registerEnvironmentSetupTool registers the proposal tool. It is available
// only when the backend granted CapabilityEnvironmentSetup to this session.
func (s *Server) registerEnvironmentSetupTool() {
	s.mcpServer.AddTool(
		mcp.NewTool("get_environment_setup_kandev",
			mcp.WithDescription("Read the saved environment setup for the current task's repositories, including bounded output for failed preparation steps."),
		),
		s.wrapHandler("get_environment_setup_kandev", s.getEnvironmentSetupHandler()),
	)
	repoItem := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"repository_id": map[string]any{"type": "string", "description": "Repository ID from the setup task."},
			"script":        map[string]any{"type": "string", "description": "Repository setup script, max 64 KiB."},
			"check_command": map[string]any{"type": "string", "description": "Short non-interactive build or test command, max 4 KiB."},
		},
		"required": []string{"repository_id", "script", "check_command"},
	}
	secretItem := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key":     map[string]any{"type": "string", "description": "Environment variable name the scripts expect."},
			"purpose": map[string]any{"type": "string", "description": "Short explanation shown when the user chooses a stored secret."},
		},
		"required": []string{"key", "purpose"},
	}
	s.mcpServer.AddTool(
		mcp.NewTool("propose_environment_setup_kandev",
			mcp.WithDescription("Propose environment setup scripts for the current remote profile. Submit a shared script, one script and check command for every repository in this setup task, required secret names with their purpose, and a short summary. For a prepare-script-only proposal, omit shared_script, repositories and required_secrets. The optional prepare_script replaces the profile prepare script after user approval and a clean check. The tool returns immediately with status awaiting_review; the user must review and approve it, and a clean check must pass before it is saved. Never include secret values."),
			mcp.WithString("summary", mcp.Description("Short summary of what was installed and checked.")),
			mcp.WithString("shared_script", mcp.Description("Shared setup script run once at the workspace root.")),
			mcp.WithString("prepare_script", mcp.Description("Optional replacement for the executor profile prepare script, max 64 KiB.")),
			mcp.WithArray("repositories",
				mcp.Description("One entry for every repository in this setup task."),
				mcp.Items(repoItem),
			),
			mcp.WithArray("required_secrets",
				mcp.Description("Secret names the scripts need; include a purpose for each. Empty array when none are needed."),
				mcp.Items(secretItem),
			),
		),
		s.wrapHandler("propose_environment_setup_kandev", s.proposeEnvironmentSetupHandler()),
	)
}

func (s *Server) getEnvironmentSetupHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload := map[string]interface{}{"task_id": s.taskID, "session_id": s.sessionID}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPGetEnvironmentSetup, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Saved environment setup:\n%s", string(data))), nil
	}
}

func (s *Server) proposeEnvironmentSetupHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		payload := map[string]interface{}{
			"task_id":          s.taskID,
			"session_id":       s.sessionID,
			"summary":          req.GetString("summary", ""),
			"shared_script":    req.GetString("shared_script", ""),
			"repositories":     args["repositories"],
			"required_secrets": args["required_secrets"],
		}
		if prepareScript, ok := args["prepare_script"].(string); ok {
			payload["prepare_script"] = prepareScript
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPProposeEnvironmentSetup, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Environment setup proposal submitted:\n%s", string(data))), nil
	}
}
