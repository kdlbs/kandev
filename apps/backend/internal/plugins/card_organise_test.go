package plugins

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func cardIDsInOrder(state CardState) []string {
	ids := make([]string, 0, len(state.Cards))
	for _, card := range state.Cards {
		ids = append(ids, card.ID)
	}
	return ids
}

func TestCardReorderMovesCardsAndPersists(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)

	publishCard(t, store, drafts, author, "card-a", "A", []byte("mod-a"), 0)
	publishCard(t, store, drafts, author, "card-b", "B", []byte("mod-b"), 0)
	publishCard(t, store, drafts, author, "card-c", "C", []byte("mod-c"), 0)

	state, err := store.State(author)
	require.NoError(t, err)
	require.Equal(t, []string{"card-a", "card-b", "card-c"}, cardIDsInOrder(state))

	state, err = store.Reorder(author, CardReorderRequest{
		RequestID: "move-a-down", ID: "card-a", Direction: CardDirectionDown,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"card-b", "card-a", "card-c"}, cardIDsInOrder(state))

	// Replay with same requestId is a no-op.
	state, err = store.Reorder(author, CardReorderRequest{
		RequestID: "move-a-down", ID: "card-a", Direction: CardDirectionDown,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"card-b", "card-a", "card-c"}, cardIDsInOrder(state))

	// Move card-c up.
	state, err = store.Reorder(author, CardReorderRequest{
		RequestID: "move-c-up", ID: "card-c", Direction: CardDirectionUp,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"card-b", "card-c", "card-a"}, cardIDsInOrder(state))

	// Boundary moves are no-ops.
	state, err = store.Reorder(author, CardReorderRequest{
		RequestID: "move-b-up", ID: "card-b", Direction: CardDirectionUp,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"card-b", "card-c", "card-a"}, cardIDsInOrder(state))

	// Order persists when reloaded from disk.
	reloaded := NewCardStore(store.dir[:len(store.dir)-len(cardDirName)-1], drafts, soloResult(true, false), nil)
	state, err = reloaded.State(author)
	require.NoError(t, err)
	require.Equal(t, []string{"card-b", "card-c", "card-a"}, cardIDsInOrder(state))

	// Invalid direction fails validation.
	_, err = store.Reorder(author, CardReorderRequest{
		RequestID: "bad-dir", ID: "card-b", Direction: "sideways",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
}

func TestCardReorderSkipsRemovedCards(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)

	publishCard(t, store, drafts, author, "card-a", "A", []byte("mod-a"), 0)
	_, b, _ := publishCard(t, store, drafts, author, "card-b", "B", []byte("mod-b"), 0)
	publishCard(t, store, drafts, author, "card-c", "C", []byte("mod-c"), 0)
	removeCard(t, store, author, "remove-b", b.ID, 1)

	state, err := store.Reorder(author, CardReorderRequest{
		RequestID: "move-c-up", ID: "card-c", Direction: CardDirectionUp,
	})
	require.NoError(t, err)
	// card-c jumped past removed card-b and swapped with live card-a.
	require.Equal(t, []string{"card-c", "card-b", "card-a"}, cardIDsInOrder(state))
}

func TestCardReorderHandler(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1", TaskID: "task-1", SessionID: "session-1"}
	publishCard(t, cards, drafts, author, "card-1", "One", []byte("mod-1"), 0)
	publishCard(t, cards, drafts, author, "card-2", "Two", []byte("mod-2"), 0)

	rec := cardHandlerRequest(t, router, http.MethodPost, "reorder", map[string]any{
		"workspaceId": "ws-1", "id": "card-2", "direction": "up", "requestId": "req-reorder-1",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state := decodeCardValue[CardState](t, rec)
	require.Equal(t, []string{"card-2", "card-1"}, cardIDsInOrder(state))

	rec = cardHandlerRequest(t, router, http.MethodPost, "reorder", map[string]any{
		"workspaceId": "ws-1", "id": "card-2", "direction": "left", "requestId": "req-reorder-bad",
	})
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
