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
	pluginCreateDescription   = "Create a draft for an additional Home card: a small card on the user's Home. Use when the user asks to make, add, or show a card, widget, badge, agent status, task list, or task board on Home. Create a draft only for an additional card; to change an existing card, check its same draft id instead. Recipes: status (the selected agent's name, state, and an Open chat button) and tasks (read-only; the workspace's open tasks as a list or step board). Edit the returned starter source, then call check_home_card_kandev and apply_home_card_kandev. Check returns located errors to fix. The draft stays private until apply_home_card_kandev and the person's open Kandev window make it live. Components: " + pluginAuthoringComponents + ". No imports, no style or className. The returned starter is the example."
	pluginCheckDescription    = "Save and check a Home card draft after editing its title or source. Use to rename the card, change the badge or layout, or fix located errors. Change a card by checking its same draft id; create a draft only for an additional card. Recipes: status (chat agent status) and tasks (read-only; reads the workspace's open tasks). Check returns located errors to fix, a saved revision and digest, or a conflict when the draft changed. Call apply_home_card_kandev with the revision and digest. The draft stays private until apply_home_card_kandev and the person's open Kandev window make it live. Components: " + pluginAuthoringComponents + ". No imports, no style or className. Example board for the tasks recipe:\n" + pluginBoardExample
	pluginListDescription     = "List the user's Home cards and your Home card drafts. Use first when the user refers to a card on Home, asks to rename or change it, asks for its own page, or asks to undo or remove it. Each card has id, title, revision, canUndo, pending, removed, titleShared, latestFromThisChat, page and address (/pages/<id> when it has a page). Change a card by its id; that card means the latestFromThisChat card. When no card is latest from this chat and several exist, or when a title two cards share is named, ask which one, even if one is the latest. The list also shows whether Undo can restore the previous card. Give id to read one draft with its source and diagnostics."
	pluginApplyDescription    = "Put a checked Home card draft on the user's Home. Use after check_home_card_kandev to make a new card live, or to rename or change an existing card with its same draft id. Pass the current card revision from list_home_cards_kandev as baseSelection; use 0 for a new card. Returns pending; the person's open Kandev window makes it live. Call list_home_cards_kandev to confirm. To rename, call check_home_card_kandev with the new title, then apply_home_card_kandev. Home holds up to six cards; ask the person which one to remove or change an existing card with its id. Only when the pending result includes needsApproval true does the card wait for the person to click Allow on Home first: tell them, and do not apply again while it is pending. Once they allow a card, later edits to that same card go live without another Allow. If they choose Not now, the last status is declined."
	pluginRollbackDescription = "Undo the last Home card change once. Use when the user asks to undo or revert it, or to restore a removed Home card. Restores the previous or removed card, or removes the first card at once; to take a card off Home, use remove_home_card_kandev. If the last change added or removed the card's page, Undo reverses that at once. Returns pending when it restores a card; the person's open Kandev window restores it without asking for Allow. Call list_home_cards_kandev to confirm."
	pluginRemoveDescription   = "Remove a Home card from the user's Home at once. Use when the user asks to remove, delete, or take down a card. Pass the card id and current revision from list_home_cards_kandev as baseSelection. Returns removed; Undo can bring the card back once. Works after a second person joins. Call list_home_cards_kandev to confirm."
	pluginPageDescription     = "Give a Home card its own page and sidebar entry, or remove its page. Use when the person asks for a page or a sidebar entry for a card, or to remove one. The card stays on Home. Pass the card id and current revision from list_home_cards_kandev as baseSelection, and page true to give the card a page or false to remove it. No new approval is involved. If the card still waits for Allow, tell the person the page appears after Allow. Returns page and address (/pages/<id>) on the card; Undo reverses a page change at once. Call list_home_cards_kandev to confirm."
)

// registerPluginAuthoringTools advertises the private draft tools only when the
// backend-issued profile carries CapabilityPluginAuthoring. Every call is
// authorized again by the backend from the execution stream.
func (s *Server) registerPluginAuthoringTools() {
	s.mcpServer.AddTool(
		mcp.NewTool("create_home_card_kandev",
			mcp.WithDescription(pluginCreateDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginTitleArg, mcp.Required(), mcp.Description("Short Home card title.")),
			mcp.WithString(pluginRecipeArg, mcp.Required(), mcp.Description("Recipe name. Use status or tasks.")),
		),
		s.wrapSensitiveHandler("create_home_card_kandev", s.createPluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("check_home_card_kandev",
			mcp.WithDescription(pluginCheckDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Home card draft id from create_home_card_kandev or list_home_cards_kandev.")),
			mcp.WithNumber(pluginBaseDraftArg, mcp.Required(), mcp.Description("Current Home card draft revision from create_home_card_kandev or list_home_cards_kandev.")),
			mcp.WithString(pluginTitleArg, mcp.Required(), mcp.Description("Home card title shown on Home.")),
			mcp.WithString(pluginSourceArg, mcp.Required(), mcp.Description("Complete view.tsx source for the Home card.")),
		),
		s.wrapSensitiveHandler("check_home_card_kandev", s.checkPluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("list_home_cards_kandev",
			mcp.WithDescription(pluginListDescription),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginDraftIDArg, mcp.Description("Optional Home card draft id for its source and diagnostics.")),
		),
		s.wrapSensitiveHandler("list_home_cards_kandev", s.listPluginsHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("apply_home_card_kandev",
			mcp.WithDescription(pluginApplyDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Home card draft id from create_home_card_kandev or list_home_cards_kandev.")),
			mcp.WithNumber(pluginDraftArg, mcp.Required(), mcp.Description("Checked Home card draft revision from check_home_card_kandev or list_home_cards_kandev.")),
			mcp.WithString(pluginDigestArg, mcp.Required(), mcp.Description("Checked Home card module digest from check_home_card_kandev.")),
			mcp.WithNumber(pluginBaseSelectionArg, mcp.Required(), mcp.Description("Current live Home card revision from list_home_cards_kandev. Use 0 before the first card.")),
		),
		s.wrapSensitiveHandler("apply_home_card_kandev", s.applyPluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("undo_home_card_kandev",
			mcp.WithDescription(pluginRollbackDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Draft id of the live or removed Home card from list_home_cards_kandev.")),
			mcp.WithNumber(pluginBaseSelectionArg, mcp.Required(), mcp.Description("Current Home card revision from list_home_cards_kandev.")),
		),
		s.wrapSensitiveHandler("undo_home_card_kandev", s.rollbackPluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("remove_home_card_kandev",
			mcp.WithDescription(pluginRemoveDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Home card draft id from list_home_cards_kandev.")),
			mcp.WithNumber(pluginBaseSelectionArg, mcp.Required(), mcp.Description("Current Home card revision from list_home_cards_kandev.")),
		),
		s.wrapSensitiveHandler("remove_home_card_kandev", s.removePluginHandler()),
	)
	s.mcpServer.AddTool(
		mcp.NewTool("set_home_card_page_kandev",
			mcp.WithDescription(pluginPageDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginRequestIDArg, mcp.Required(), mcp.Description("Unique request id for safe retries.")),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Home card id from list_home_cards_kandev.")),
			mcp.WithNumber(pluginBaseSelectionArg, mcp.Required(), mcp.Description("Current Home card revision from list_home_cards_kandev.")),
			mcp.WithBoolean("page", mcp.Required(), mcp.Description("True to give the card its own page, false to remove the page.")),
		),
		s.wrapSensitiveHandler("set_home_card_page_kandev", s.setPagePluginHandler()),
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

func (s *Server) removePluginHandler() server.ToolHandlerFunc {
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
		return s.requestPluginTool(ctx, ws.ActionMCPRemovePlugin, map[string]interface{}{
			pluginRequestIDArg: requestID, pluginDraftIDArg: id, pluginBaseSelectionArg: baseSelection,
		})
	}
}

func (s *Server) setPagePluginHandler() server.ToolHandlerFunc {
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
		page, err := pluginBoolArgument(req, "page")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.requestPluginTool(ctx, ws.ActionMCPSetPluginPage, map[string]interface{}{
			pluginRequestIDArg: requestID, pluginDraftIDArg: id, pluginBaseSelectionArg: baseSelection, "page": page,
		})
	}
}

func pluginBoolArgument(req mcp.CallToolRequest, name string) (bool, error) {
	value, ok := req.GetArguments()[name]
	if !ok || value == nil {
		return false, fmt.Errorf("%s is required", name)
	}
	flag, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("%s must be a boolean", name)
	}
	return flag, nil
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
