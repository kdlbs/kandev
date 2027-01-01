package handlers

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestListHomeCardsReturnsPerCardStatusAndNeutralNext(t *testing.T) {
	const failedReason = "compiler could not resolve <TaskRow>"
	cards := &fakePluginCards{state: plugins.CardState{Cards: []plugins.CardView{
		{ID: "live", Card: &plugins.CardVersion{DraftID: "live"}},
		{ID: "needs-allow", Pending: &plugins.CardPendingState{NeedsApproval: true}},
		{ID: "waiting", Pending: &plugins.CardPendingState{}},
		{ID: "removed", Removed: true, CanUndo: true},
		{ID: "failed-old", Card: &plugins.CardVersion{DraftID: "failed-old"}, Last: &plugins.CardOutcome{Status: plugins.CardStatusFailed, Reason: failedReason}},
		{ID: "failed-new", Last: &plugins.CardOutcome{Status: plugins.CardStatusFailed, Reason: failedReason}},
		{ID: "declined", Last: &plugins.CardOutcome{Status: plugins.CardStatusDeclined}},
		{ID: "expired", Last: &plugins.CardOutcome{Status: plugins.CardStatusExpired}},
	}}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{listValue: plugins.DraftListResult{}}, cards,
	)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{}))
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(response.Payload, &fields))
	require.NotContains(t, fields, "state")
	var payload struct {
		Cards []pluginCardSummary `json:"cards"`
		Next  string              `json:"next"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, "To add a card call create_home_card_kandev. To change one call check_home_card_kandev with its id and complete source.", payload.Next)
	byID := make(map[string]pluginCardSummary, len(payload.Cards))
	for _, card := range payload.Cards {
		byID[card.ID] = card
	}
	require.Equal(t, "live", byID["live"].State)
	require.Empty(t, byID["live"].Next)
	var rawCards []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(fields["cards"], &rawCards))
	require.NotContains(t, rawCards[0], "next")
	require.Equal(t, "needs_allow", byID["needs-allow"].State)
	require.Equal(t, "Press Allow on Home to make the card live.", byID["needs-allow"].Next)
	require.Equal(t, "waiting_for_window", byID["waiting"].State)
	require.Equal(t, pluginHomeCardWaitingNext, byID["waiting"].Next)
	require.Equal(t, "not_on_home", byID["removed"].State)
	require.Equal(t, "Use undo_home_card_kandev to restore the removed card.", byID["removed"].Next)
	require.Equal(t, "not_on_home", byID["failed-old"].State)
	require.Equal(t, "The card failed: "+failedReason+". The previous version is still on Home. Fix it and call check again.", byID["failed-old"].Next)
	require.Equal(t, "The card failed: "+failedReason+". Fix it and call check again.", byID["failed-new"].Next)
	require.Equal(t, "The user chose Not now. Tell them; do not try again unless they ask.", byID["declined"].Next)
	require.Equal(t, pluginHomeCardExpiredNext, byID["expired"].Next)
}

func TestListHomeCardsDetailIsScopedToRequestedID(t *testing.T) {
	const noteID = "chat-notes-0123456789"
	const boardID = "chat-board-012345678"
	state := plugins.CardState{Cards: []plugins.CardView{{
		ID: noteID, Title: "Notes", Revision: 4,
		Card: &plugins.CardVersion{DraftID: noteID, DraftRevision: 2, Title: "Notes", Digest: "notes-digest"},
	}}}
	drafts := &fakeDraftService{listValue: plugins.DraftListResult{Drafts: []plugins.DraftSummary{{
		ID: boardID, Title: "Board draft", Revision: 2,
	}}}}
	cards := &fakePluginCards{state: state}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)

	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{"id": boardID}))
	require.NoError(t, err)
	var result struct {
		Drafts []plugins.DraftSummary `json:"drafts"`
		Card   plugins.CardState      `json:"card"`
		Cards  []pluginCardSummary    `json:"cards"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Len(t, result.Drafts, 1)
	require.Equal(t, boardID, result.Drafts[0].ID)
	require.Empty(t, result.Cards, "another card's live status must not appear in a detail response")
	require.Nil(t, result.Card.Card)
	require.Empty(t, result.Card.Cards)

	response, err = dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{"id": noteID}))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Len(t, result.Cards, 1)
	require.Equal(t, noteID, result.Cards[0].ID)
	require.Equal(t, "live", result.Cards[0].State)
	require.Equal(t, noteID, result.Card.Card.DraftID)
}

func TestWaitForHomeCardTimeoutExplainsSavedWindowState(t *testing.T) {
	const id = "chat-0123456789abcdef"
	target := plugins.CardVersion{DraftID: id, DraftRevision: 2, Digest: "checked-digest"}
	waiting := plugins.CardState{Cards: []plugins.CardView{{
		ID: id, Pending: &plugins.CardPendingState{Target: target},
	}}}
	states := make([]plugins.CardState, 60)
	for i := range states {
		states[i] = waiting
	}
	h := &Handlers{pluginCards: &singleCallCards{states: states}}
	synctest.Test(t, func(t *testing.T) {
		state, next := h.waitForHomeCard(context.Background(), plugins.Author{}, plugins.DraftCheckResult{
			ID: id, Revision: target.DraftRevision, Digest: target.Digest,
		}, waiting)
		require.Equal(t, "waiting_for_window", state)
		require.Equal(t, pluginHomeCardWaitingNext, next)
	})
}
