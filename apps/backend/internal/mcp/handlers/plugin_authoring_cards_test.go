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

func TestAuthorToolsHandlersEmptyListUsesNeutralNext(t *testing.T) {
	cards := &fakePluginCards{state: plugins.CardState{Cards: []plugins.CardView{}}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{listValue: plugins.DraftListResult{}}, cards,
	)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	var payload struct {
		Cards []json.RawMessage `json:"cards"`
		Next  string            `json:"next"`
	}
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(response.Payload, &fields))
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Empty(t, payload.Cards)
	require.NotContains(t, fields, "state")
	require.Equal(t, "To add a card call create_home_card_kandev. To change one call check_home_card_kandev with its id and complete source.", payload.Next)
}

func TestAuthorToolsHandlersListNextRemainsNeutralWithSavedDraft(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{name: "summary"},
		{name: "detail", source: "export default function MyView() { return <div/>; }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := "chat-0123456789abcdef"
			drafts := &fakeDraftService{listValue: plugins.DraftListResult{Drafts: []plugins.DraftSummary{{
				ID: id, Title: "My view", Revision: 1, Source: tc.source,
			}}}}
			cards := &fakePluginCards{state: plugins.CardState{Cards: []plugins.CardView{}}}
			_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
			payload := map[string]any{}
			if tc.name == "detail" {
				payload["id"] = id
			}
			response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, payload))
			require.NoError(t, err)
			var result struct {
				Next string `json:"next"`
			}
			require.NoError(t, json.Unmarshal(response.Payload, &result))
			require.Equal(t, "To add a card call create_home_card_kandev. To change one call check_home_card_kandev with its id and complete source.", result.Next)
		})
	}
}

func TestAuthorToolsUndoRequestsConfirmationBeforeFirstCardRemoval(t *testing.T) {
	cards := &fakePluginCards{rollbackErr: &plugins.CardUndoWouldRemoveError{Title: "My list"}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPRollbackPlugin, map[string]any{
		"requestId": "undo-first", "id": "chat-card", "baseSelection": 7,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	require.Equal(t, []plugins.CardRollbackRequest{{
		RequestID: "undo-first", ID: "chat-card", BaseSelection: 7, RequireRemovalConfirmation: true,
	}}, cards.rollbackReqs)
	var result struct {
		RequiresConfirmation bool   `json:"requiresConfirmation"`
		Message              string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.True(t, result.RequiresConfirmation)
	require.Equal(t, "This would remove the card \"My list\"; ask the user to confirm, then call remove_home_card_kandev.", result.Message)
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

func TestAuthorToolsReadChangeAndUndoCardData(t *testing.T) {
	cards := &fakePluginCards{dataResult: plugins.CardDataResult{
		ID: "chat-card", Title: "List", Source: "source code",
		Selection: 4, Changed: 9, Digest: "live-digest",
		Values: map[string]plugins.CardDataValue{"todo.items": {Value: json.RawMessage(`[]`), Revision: 3}},
	}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)
	read, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPReadPluginCardData, map[string]any{"id": "chat-card"}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, read.Type)
	require.Contains(t, string(read.Payload), "source code")
	require.Contains(t, string(read.Payload), `"selection":4`)
	require.Contains(t, string(read.Payload), `"changed":9`)
	require.Contains(t, string(read.Payload), `"digest":"live-digest"`)
	require.Equal(t, "chat-card", cards.dataReadReqID)

	changed, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPChangePluginCardData, map[string]any{
		"id": "chat-card", "selection": 4, "changed": 9, "digest": "live-digest",
		"changes": []map[string]any{{"key": "todo.items", "revision": 3, "value": []any{"milk"}}},
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, changed.Type)
	require.Len(t, cards.dataChanges, 1)
	require.Equal(t, uint64(3), cards.dataChanges[0].Changes[0].Revision)
	require.Equal(t, uint64(4), cards.dataChanges[0].Selection)
	require.Equal(t, uint64(9), cards.dataChanges[0].Changed)
	require.Equal(t, "live-digest", cards.dataChanges[0].Digest)
	require.Equal(t, "session-1", cards.authors[len(cards.authors)-1].SessionID)

	undone, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPChangePluginCardData, map[string]any{
		"id": "chat-card", "selection": 4, "changed": 9, "digest": "live-digest", "undo": true,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, undone.Type)
	require.True(t, cards.dataChanges[len(cards.dataChanges)-1].Undo)

	bad, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPChangePluginCardData, map[string]any{
		"id": "chat-card", "selection": 4, "changed": 9, "digest": "live-digest",
		"changes": []map[string]any{{"key": "todo.items", "revision": -1, "value": []any{}}},
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, bad.Type)
}
