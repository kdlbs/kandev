package handlers

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestAuthorToolsHandlersListCardIdentity(t *testing.T) {
	cards := &fakePluginCards{state: plugins.CardState{
		Revision: 2,
		Cards: []plugins.CardView{
			{ID: "chat-one", Title: "Board", Revision: 1, CanUndo: true, Session: "session-1", Changed: 1},
			{
				ID: "chat-two", Title: "Board", Revision: 3, CanUndo: true, Removed: true,
				Pending: &plugins.CardPendingState{Operation: "op-2", Kind: plugins.CardKindRollback},
				Session: "session-1", Changed: 4,
			},
			{ID: "chat-three", Title: "Other", Revision: 2, Session: "another-chat", Changed: 9},
		},
	}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{listValue: plugins.DraftListResult{}}, cards,
	)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	var payload struct {
		Cards []struct {
			ID                 string `json:"id"`
			Title              string `json:"title"`
			Revision           uint64 `json:"revision"`
			CanUndo            bool   `json:"canUndo"`
			Removed            bool   `json:"removed"`
			TitleShared        bool   `json:"titleShared"`
			LatestFromThisChat bool   `json:"latestFromThisChat"`
			Pending            *struct {
				Operation string `json:"operation"`
			} `json:"pending"`
		} `json:"cards"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Len(t, payload.Cards, 3)
	ids := map[string]bool{}
	latest := 0
	for _, card := range payload.Cards {
		ids[card.ID] = true
		if card.LatestFromThisChat {
			latest++
		}
	}
	require.Len(t, ids, 3, "card ids are distinct")
	require.Equal(t, "chat-one", payload.Cards[0].ID)
	require.True(t, payload.Cards[0].TitleShared)
	require.True(t, payload.Cards[1].TitleShared)
	require.False(t, payload.Cards[0].LatestFromThisChat)
	require.True(t, payload.Cards[1].LatestFromThisChat)
	require.True(t, payload.Cards[1].Removed)
	require.NotNil(t, payload.Cards[1].Pending)
	require.Equal(t, "op-2", payload.Cards[1].Pending.Operation)
	require.False(t, payload.Cards[2].TitleShared)
	require.False(t, payload.Cards[2].LatestFromThisChat)
	require.Equal(t, 1, latest, "at most one latest from this chat")
}

func TestAuthorToolsHandlersListNoLatestFromUnrelatedChat(t *testing.T) {
	cards := &fakePluginCards{state: plugins.CardState{Cards: []plugins.CardView{
		{ID: "chat-one", Title: "One", Revision: 1, Session: "other", Changed: 1},
	}}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{listValue: plugins.DraftListResult{}}, cards,
	)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{}))
	require.NoError(t, err)
	var payload struct {
		Cards []struct {
			LatestFromThisChat bool `json:"latestFromThisChat"`
		} `json:"cards"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Len(t, payload.Cards, 1)
	require.False(t, payload.Cards[0].LatestFromThisChat)
}

func TestAuthorToolsResponsesDoNotExposeSavedCardData(t *testing.T) {
	cardState := func() plugins.CardState {
		return plugins.CardState{Cards: []plugins.CardView{{
			ID: "chat-card", Title: "Private", Revision: 1,
			Saved: map[string]json.RawMessage{"notes.text": json.RawMessage(`"private note"`)},
		}}}
	}
	cards := &fakePluginCards{
		state: cardState(), applyValue: cardState(), rollbackValue: cardState(),
		removeValue: cardState(), pageValue: cardState(),
	}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{listValue: plugins.DraftListResult{}}, cards,
	)
	cases := []struct {
		action  string
		payload map[string]any
	}{
		{ws.ActionMCPListPlugins, map[string]any{}},
		{ws.ActionMCPApplyPlugin, map[string]any{
			"requestId": "r1", "id": "chat-card", "draft": 1, "digest": "digest", "baseSelection": 0,
		}},
		{ws.ActionMCPRollbackPlugin, map[string]any{"requestId": "r2", "id": "chat-card", "baseSelection": 1}},
		{ws.ActionMCPRemovePlugin, map[string]any{"requestId": "r3", "id": "chat-card", "baseSelection": 1}},
		{ws.ActionMCPSetPluginPage, map[string]any{"requestId": "r4", "id": "chat-card", "baseSelection": 1, "page": true}},
	}
	for _, tc := range cases {
		response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, tc.action, tc.payload))
		require.NoError(t, err, tc.action)
		require.Equal(t, ws.MessageTypeResponse, response.Type, tc.action)
		require.NotContains(t, string(response.Payload), `"saved"`, tc.action)
		require.NotContains(t, string(response.Payload), "private note", tc.action)
	}
	require.NotEmpty(t, cards.state.Cards[0].Saved, "the MCP projection must not mutate browser state")
}
