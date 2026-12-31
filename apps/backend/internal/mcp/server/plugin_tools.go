package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	pluginRequestIDArg = "requestId"
	pluginDraftIDArg   = "id"
	pluginTitleArg     = "title"
	pluginRecipeArg    = "recipe"
	pluginBaseDraftArg = "baseDraft"
	pluginSourceArg    = "source"

	pluginAuthoringComponents = "status recipe: StatusFrame, Card, CardHeader, CardTitle, CardContent, Badge, Action. tasks recipe: TasksFrame, TaskList, TaskRow, Columns, Column, Card, CardHeader, CardTitle, CardContent, Badge, Action"
	pluginBoardExample        = `export default function Board() {
  return (
    <TasksFrame>
      {({ steps, openTask }) => (
        <Columns>
          {steps.map((step) => (
            <Column key={step.name} title={step.name} count={step.tasks.length}>
              {step.tasks.map((task) => <TaskRow key={task.id} task={task} onOpen={openTask} />)}
            </Column>
          ))}
        </Columns>
      )}
    </TasksFrame>
  );
}`
	pluginCreateDescription = "Create a private plugin draft from a starter recipe. Recipes: status (chat agent status) and tasks (read-only; reads the workspace's open tasks). Check returns located errors to fix. Nothing goes live. Components: " + pluginAuthoringComponents + ". No imports, no style or className. The returned starter is the example."
	pluginCheckDescription  = "Save and check plugin draft source against the previous revision. Recipes: status (chat agent status) and tasks (read-only; reads the workspace's open tasks). Check returns located errors to fix, a saved revision, or a conflict when the draft changed. Components: " + pluginAuthoringComponents + ". No imports, no style or className. Nothing goes live. Example board for the tasks recipe:\n" + pluginBoardExample
	pluginListDescription   = "List your private plugin drafts. Give id to read one draft with its source and diagnostics."
)

// registerPluginAuthoringTools advertises the private draft tools only when the
// backend-issued profile carries CapabilityPluginAuthoring. Every call is
// authorized again by the backend from the execution stream.
func (s *Server) registerPluginAuthoringTools() {
	s.mcpServer.AddTool(
		mcp.NewTool("create_plugin_kandev",
			mcp.WithDescription(pluginCreateDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginTitleArg, mcp.Required(), mcp.Description("Short draft title.")),
			mcp.WithString(pluginRecipeArg, mcp.Required(), mcp.Description("Recipe name. Use status or tasks.")),
		),
		s.wrapSensitiveHandler("create_plugin_kandev", s.createPluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("check_plugin_kandev",
			mcp.WithDescription(pluginCheckDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Draft id returned by create_plugin_kandev or list_plugins_kandev.")),
			mcp.WithNumber(pluginBaseDraftArg, mcp.Required(), mcp.Description("Current draft revision from create_plugin_kandev or list_plugins_kandev.")),
			mcp.WithString(pluginTitleArg, mcp.Required(), mcp.Description("Draft title.")),
			mcp.WithString(pluginSourceArg, mcp.Required(), mcp.Description("Complete view.tsx source.")),
		),
		s.wrapSensitiveHandler("check_plugin_kandev", s.checkPluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("list_plugins_kandev",
			mcp.WithDescription(pluginListDescription),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginDraftIDArg, mcp.Description("Optional draft id for source and diagnostics.")),
		),
		s.wrapSensitiveHandler("list_plugins_kandev", s.listPluginsHandler()),
	)
}

func (s *Server) createPluginHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		requestID, err := requiredPluginString(req, pluginRequestIDArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		title, err := requiredPluginString(req, pluginTitleArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		recipe, err := requiredPluginString(req, pluginRecipeArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.requestPluginTool(ctx, ws.ActionMCPCreatePlugin, map[string]interface{}{
			pluginRequestIDArg: requestID, pluginTitleArg: title, pluginRecipeArg: recipe,
		})
	}
}

func (s *Server) checkPluginHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		requestID, err := requiredPluginString(req, pluginRequestIDArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		id, err := requiredPluginString(req, pluginDraftIDArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		baseDraft, err := pluginBaseDraftArgument(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		title, err := requiredPluginString(req, pluginTitleArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		source, err := req.RequireString(pluginSourceArg)
		if err != nil {
			return mcp.NewToolResultError("source is required"), nil
		}
		return s.requestPluginTool(ctx, ws.ActionMCPCheckPlugin, map[string]interface{}{
			pluginRequestIDArg: requestID, pluginDraftIDArg: id, pluginBaseDraftArg: baseDraft,
			pluginTitleArg: title, pluginSourceArg: source,
		})
	}
}

func (s *Server) listPluginsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload := map[string]interface{}{}
		if id := req.GetString(pluginDraftIDArg, ""); id != "" {
			payload[pluginDraftIDArg] = id
		}
		return s.requestPluginTool(ctx, ws.ActionMCPListPlugins, payload)
	}
}

func requiredPluginString(req mcp.CallToolRequest, name string) (string, error) {
	value, err := req.RequireString(name)
	if err != nil || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}

func pluginBaseDraftArgument(req mcp.CallToolRequest) (int64, error) {
	value, ok := req.GetArguments()[pluginBaseDraftArg]
	if !ok || value == nil {
		return 0, fmt.Errorf("%s is required", pluginBaseDraftArg)
	}
	var number float64
	switch typed := value.(type) {
	case float64:
		number = typed
	case float32:
		number = float64(typed)
	case int:
		number = float64(typed)
	case int64:
		number = float64(typed)
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, fmt.Errorf("%s must be a positive integer", pluginBaseDraftArg)
		}
		number = parsed
	default:
		return 0, fmt.Errorf("%s must be a positive integer", pluginBaseDraftArg)
	}
	if number < 1 || number >= float64(math.MaxInt64) || math.Trunc(number) != number ||
		math.IsInf(number, 0) || math.IsNaN(number) {
		return 0, fmt.Errorf("%s must be a positive integer", pluginBaseDraftArg)
	}
	return int64(number), nil
}

func (s *Server) requestPluginTool(ctx context.Context, action string, payload interface{}) (*mcp.CallToolResult, error) {
	var result interface{}
	if err := s.backend.RequestPayload(ctx, action, payload, &result); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return mcp.NewToolResultError("failed to encode plugin response"), nil
	}
	return mcp.NewToolResultText(string(data)), nil
}
