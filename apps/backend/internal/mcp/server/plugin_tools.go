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
	pluginRequestIDArg     = "requestId"
	pluginDraftIDArg       = "id"
	pluginTitleArg         = "title"
	pluginRecipeArg        = "recipe"
	pluginBaseDraftArg     = "baseDraft"
	pluginDraftArg         = "draft"
	pluginDigestArg        = "digest"
	pluginBaseSelectionArg = "baseSelection"
	pluginSourceArg        = "source"

	pluginAuthoringComponents = "status recipe: StatusFrame, Row, Card, CardHeader, CardTitle, CardContent, Badge, Action, Button. tasks recipe: TasksFrame, TaskList, TaskRow, Columns, Column, Card, CardHeader, CardTitle, CardContent, Badge, Action"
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
	pluginCreateDescription   = "Create a private plugin draft from a starter recipe. Recipes: status (chat agent status) and tasks (read-only; reads the workspace's open tasks). Check returns located errors to fix. The draft stays private until apply_plugin_kandev and the person's open Kandev window make it live. Components: " + pluginAuthoringComponents + ". No imports, no style or className. The returned starter is the example."
	pluginCheckDescription    = "Save and check plugin draft source against the previous revision. Recipes: status (chat agent status) and tasks (read-only; reads the workspace's open tasks). Check returns located errors to fix, a saved revision, or a conflict when the draft changed. The draft stays private until apply_plugin_kandev and the person's open Kandev window make it live. Components: " + pluginAuthoringComponents + ". No imports, no style or className. Example board for the tasks recipe:\n" + pluginBoardExample
	pluginListDescription     = "List your private plugin drafts and chat card state. Give id to read one draft with its source and diagnostics."
	pluginApplyDescription    = "Apply a checked plugin draft revision as your private chat card. Returns pending; the person's open Kandev window makes it live. Call list_plugins_kandev to confirm. To rename, check the draft with a new title, then apply. A card that reads tasks waits until the person clicks Allow on Home: tell them, and do not apply again while it is pending. If they choose Not now, the last status is declined."
	pluginRollbackDescription = "Undo your live chat card once. Restores the previous card, or removes the first card at once. Returns pending when it restores a previous card; call list_plugins_kandev to confirm."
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
	s.mcpServer.AddTool(
		mcp.NewTool("apply_plugin_kandev",
			mcp.WithDescription(pluginApplyDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Draft id returned by create_plugin_kandev or list_plugins_kandev.")),
			mcp.WithNumber(pluginDraftArg, mcp.Required(), mcp.Description("Checked draft revision from check_plugin_kandev or list_plugins_kandev.")),
			mcp.WithString(pluginDigestArg, mcp.Required(), mcp.Description("Checked module digest from check_plugin_kandev.")),
			mcp.WithNumber(pluginBaseSelectionArg, mcp.Required(), mcp.Description("Current card revision from list_plugins_kandev. Use 0 before the first card.")),
		),
		s.wrapSensitiveHandler("apply_plugin_kandev", s.applyPluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("rollback_plugin_kandev",
			mcp.WithDescription(pluginRollbackDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Draft id of the live card from list_plugins_kandev.")),
			mcp.WithNumber(pluginBaseSelectionArg, mcp.Required(), mcp.Description("Current card revision from list_plugins_kandev.")),
		),
		s.wrapSensitiveHandler("rollback_plugin_kandev", s.rollbackPluginHandler()),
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

func (s *Server) applyPluginHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		requestID, err := requiredPluginString(req, pluginRequestIDArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		id, err := requiredPluginString(req, pluginDraftIDArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		draft, err := pluginPositiveIntegerArgument(req, pluginDraftArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		digest, err := requiredPluginString(req, pluginDigestArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		baseSelection, err := pluginSelectionArgument(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.requestPluginTool(ctx, ws.ActionMCPApplyPlugin, map[string]interface{}{
			pluginRequestIDArg: requestID, pluginDraftIDArg: id, pluginDraftArg: draft,
			pluginDigestArg: digest, pluginBaseSelectionArg: baseSelection,
		})
	}
}

func (s *Server) rollbackPluginHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		requestID, err := requiredPluginString(req, pluginRequestIDArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		id, err := requiredPluginString(req, pluginDraftIDArg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		baseSelection, err := pluginSelectionArgument(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.requestPluginTool(ctx, ws.ActionMCPRollbackPlugin, map[string]interface{}{
			pluginRequestIDArg: requestID, pluginDraftIDArg: id, pluginBaseSelectionArg: baseSelection,
		})
	}
}

func pluginPositiveIntegerArgument(req mcp.CallToolRequest, name string) (int64, error) {
	value, ok := req.GetArguments()[name]
	if !ok || value == nil {
		return 0, fmt.Errorf("%s is required", name)
	}
	number, err := pluginNumberArgument(value, name)
	if err != nil {
		return 0, err
	}
	if number < 1 || number >= float64(math.MaxInt64) || math.Trunc(number) != number {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return int64(number), nil
}

func pluginSelectionArgument(req mcp.CallToolRequest) (uint64, error) {
	value, ok := req.GetArguments()[pluginBaseSelectionArg]
	if !ok || value == nil {
		return 0, fmt.Errorf("%s is required", pluginBaseSelectionArg)
	}
	number, err := pluginNumberArgument(value, pluginBaseSelectionArg)
	if err != nil {
		return 0, err
	}
	if number < 0 || number > 1<<53 || math.Trunc(number) != number {
		return 0, fmt.Errorf("%s must be a non-negative integer", pluginBaseSelectionArg)
	}
	return uint64(number), nil
}

func pluginNumberArgument(value interface{}, name string) (float64, error) {
	bad := fmt.Errorf("%s must be a whole number", name)
	switch typed := value.(type) {
	case float64:
		if math.IsInf(typed, 0) || math.IsNaN(typed) {
			return 0, bad
		}
		return typed, nil
	case float32:
		return float64(typed), nil
	case int:
		return float64(typed), nil
	case int64:
		return float64(typed), nil
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil || math.IsInf(parsed, 0) || math.IsNaN(parsed) {
			return 0, bad
		}
		return parsed, nil
	default:
		return 0, bad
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
	return pluginPositiveIntegerArgument(req, pluginBaseDraftArg)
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
