package mcp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const pluginRefreshDescription = "Update a Home card on a schedule (every N minutes, or daily). The card must show its content from useSaved. Task lists are already live. off:true stops it."

func (s *Server) registerPluginRefreshTool() {
	s.mcpServer.AddTool(
		mcp.NewTool("set_home_card_refresh_kandev",
			mcp.WithDescription(pluginRefreshDescription),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString(pluginDraftIDArg, mcp.Required(), mcp.Description("Live Home card id from list_home_cards_kandev.")),
			mcp.WithInteger("everyMinutes", mcp.Description("Refresh every 30 to 1440 minutes; 30 minutes is the shortest interval.")),
			mcp.WithString("dailyAt", mcp.Description("Daily local time in 24-hour HH:MM format.")),
			mcp.WithString("timezone", mcp.Description("Optional IANA timezone for dailyAt; otherwise use the latest browser timezone or server timezone.")),
			mcp.WithString("instruction", mcp.Description("What to update, from 1 to 500 characters.")),
			mcp.WithBoolean("off", mcp.Description("Set true by itself to stop this card's schedule.")),
		),
		s.wrapSensitiveHandler("set_home_card_refresh_kandev", s.setPluginRefreshHandler()),
	)
}

func (s *Server) setPluginRefreshHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload, err := pluginRefreshArguments(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.requestPluginTool(ctx, ws.ActionMCPSetPluginRefresh, payload)
	}
}

func pluginRefreshArguments(req mcp.CallToolRequest) (map[string]interface{}, error) {
	args := req.GetArguments()
	if err := validatePluginRefreshFields(args); err != nil {
		return nil, err
	}
	id, err := requiredPluginString(req, pluginDraftIDArg)
	if err != nil {
		return nil, err
	}
	if payload, handled, err := pluginRefreshOffPayload(req, args, id); err != nil || handled {
		return payload, err
	}
	return pluginRefreshSchedulePayload(req, args, id)
}

func validatePluginRefreshFields(args map[string]interface{}) error {
	for name := range args {
		switch name {
		case pluginDraftIDArg, "everyMinutes", "dailyAt", "timezone", "instruction", "off":
		default:
			return fmt.Errorf("unexpected field %q", name)
		}
	}
	return nil
}

func pluginRefreshOffPayload(
	req mcp.CallToolRequest, args map[string]interface{}, id string,
) (map[string]interface{}, bool, error) {
	off, hasOff, err := pluginOptionalBoolArgument(req, "off")
	if err != nil {
		return nil, false, err
	}
	if !hasOff || !off {
		return nil, false, nil
	}
	if len(args) != 2 {
		return nil, true, errors.New("off:true cannot be combined with schedule arguments")
	}
	return map[string]interface{}{pluginDraftIDArg: id, "off": true}, true, nil
}

func pluginRefreshSchedulePayload(
	req mcp.CallToolRequest, args map[string]interface{}, id string,
) (map[string]interface{}, error) {
	payload := map[string]interface{}{pluginDraftIDArg: id}
	modePayload, hasDailyAt, err := pluginRefreshModePayload(req, args)
	if err != nil {
		return nil, err
	}
	for key, value := range modePayload {
		payload[key] = value
	}
	timezone, hasTimezone, err := pluginOptionalStringArgument(req, "timezone")
	if err != nil {
		return nil, err
	}
	if hasTimezone && !hasDailyAt {
		return nil, errors.New("timezone can only be used with dailyAt")
	}
	instruction, hasInstruction, err := pluginOptionalStringArgument(req, "instruction")
	if err != nil {
		return nil, err
	}
	if !hasInstruction || strings.TrimSpace(instruction) == "" {
		return nil, errors.New("instruction is required")
	}
	if hasTimezone {
		payload["timezone"] = timezone
	}
	payload["instruction"] = instruction
	return payload, nil
}

func pluginRefreshModePayload(
	req mcp.CallToolRequest, args map[string]interface{},
) (map[string]interface{}, bool, error) {
	_, hasInterval := args["everyMinutes"]
	dailyAt, hasDailyAt, err := pluginOptionalStringArgument(req, "dailyAt")
	if err != nil {
		return nil, false, err
	}
	if hasInterval == hasDailyAt {
		return nil, false, errors.New("provide exactly one of everyMinutes or dailyAt")
	}
	if hasInterval {
		minutes, err := pluginRefreshInterval(args["everyMinutes"])
		if err != nil {
			return nil, false, err
		}
		return map[string]interface{}{"everyMinutes": minutes}, false, nil
	}
	if strings.TrimSpace(dailyAt) == "" {
		return nil, false, errors.New("dailyAt is required")
	}
	return map[string]interface{}{"dailyAt": dailyAt}, true, nil
}

func pluginRefreshInterval(value interface{}) (int64, error) {
	minutes, err := pluginNumberArgument(value, "everyMinutes")
	if err != nil || math.Trunc(minutes) != minutes || minutes < 0 || minutes > 1440 {
		return 0, errors.New("everyMinutes must be a whole number from 30 to 1440")
	}
	if minutes < 30 {
		return 0, errors.New("30 minutes is the shortest interval")
	}
	return int64(minutes), nil
}
