package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func (h *Handlers) handleSetPluginRefresh(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	fields, author, response, err := pluginAuthoringContext(ctx, msg, h.pluginAuthorizer)
	if response != nil || err != nil {
		return response, err
	}
	if err := pluginAllowFields(fields, "id", "everyMinutes", "dailyAt", "timezone", "instruction", "off"); err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	request, err := parsePluginRefreshRequest(fields)
	if err != nil {
		return canvasBadRequest(msg, err.Error())
	}
	result, operationErr := h.pluginCards.SetRefresh(author, request)
	return h.pluginDraftResponse(msg, result, operationErr)
}

func parsePluginRefreshRequest(fields map[string]json.RawMessage) (plugins.CardRefreshRequest, error) {
	id, err := pluginStringField(fields, "id", true)
	if err != nil {
		return plugins.CardRefreshRequest{}, err
	}
	off, err := pluginOptionalBoolField(fields, "off")
	if err != nil {
		return plugins.CardRefreshRequest{}, err
	}
	request := plugins.CardRefreshRequest{ID: id, Off: off}
	if off {
		if len(fields) != 2 {
			return plugins.CardRefreshRequest{}, errors.New("off:true cannot be combined with schedule arguments")
		}
		return request, nil
	}
	if _, present := fields["everyMinutes"]; present {
		number, err := pluginWholeNumberField(fields, "everyMinutes")
		if err != nil {
			return plugins.CardRefreshRequest{}, err
		}
		minutes, err := strconv.Atoi(number.String())
		if err != nil {
			return plugins.CardRefreshRequest{}, errors.New("everyMinutes must be a whole number")
		}
		request.EveryMinutes = &minutes
	}
	if request.DailyAt, err = pluginStringField(fields, "dailyAt", false); err != nil {
		return plugins.CardRefreshRequest{}, err
	}
	if request.Timezone, err = pluginStringField(fields, "timezone", false); err != nil {
		return plugins.CardRefreshRequest{}, err
	}
	if request.Instruction, err = pluginStringField(fields, "instruction", false); err != nil {
		return plugins.CardRefreshRequest{}, err
	}
	return request, nil
}
