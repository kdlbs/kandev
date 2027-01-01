package handlers

import (
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestPluginRefreshHandlerPassesIntervalDailyAndOff(t *testing.T) {
	cards := &fakePluginCards{refreshValue: plugins.CardState{Revision: 7}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)

	interval, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPSetPluginRefresh, map[string]any{
		"id": "chat-card", "everyMinutes": 30, "instruction": "Refresh open work",
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, interval.Type)
	require.Equal(t, []plugins.CardRefreshRequest{{
		ID: "chat-card", EveryMinutes: intPointer(30), Instruction: "Refresh open work",
	}}, cards.refreshReqs)

	daily, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPSetPluginRefresh, map[string]any{
		"id": "chat-card", "dailyAt": "08:15", "timezone": "Europe/Lisbon", "instruction": "Refresh open work",
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, daily.Type)
	require.Equal(t, plugins.CardRefreshRequest{
		ID: "chat-card", DailyAt: "08:15", Timezone: "Europe/Lisbon", Instruction: "Refresh open work",
	}, cards.refreshReqs[1])

	off, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPSetPluginRefresh, map[string]any{
		"id": "chat-card", "off": true,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, off.Type)
	require.Equal(t, plugins.CardRefreshRequest{ID: "chat-card", Off: true}, cards.refreshReqs[2])
	require.Len(t, cards.authors, 3)
	require.Equal(t, "user-1", cards.authors[0].UserID)
	require.Equal(t, "session-1", cards.authors[2].SessionID)
}

func TestPluginRefreshHandlerRejectsMalformedRequests(t *testing.T) {
	cards := &fakePluginCards{}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)
	for _, fields := range []map[string]any{
		{"everyMinutes": 30, "instruction": "Refresh"},
		{"id": "chat-card", "everyMinutes": 30.5, "instruction": "Refresh"},
		{"id": "chat-card", "everyMinutes": "30", "instruction": "Refresh"},
		{"id": "chat-card", "off": "true"},
		{"id": "chat-card", "off": true, "instruction": "Refresh"},
		{"id": "chat-card", "off": true, "unexpected": true},
	} {
		response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPSetPluginRefresh, fields))
		require.NoError(t, err)
		var payload ws.ErrorPayload
		require.NoError(t, json.Unmarshal(response.Payload, &payload))
		require.Equal(t, ws.ErrorCodeBadRequest, payload.Code, "%v", fields)
	}
	require.Empty(t, cards.refreshReqs)
}

func intPointer(value int) *int { return &value }
