package plugins

import (
	"fmt"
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

func TestCardHomeHiddenFreesHomeSlotAndEnforcesPageCap(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)

	// Fill all 6 Home slots.
	for i := 1; i <= cardMaxLive; i++ {
		publishCard(t, store, drafts, author, fmt.Sprintf("card-%d", i), fmt.Sprintf("Card %d", i), []byte("const note = useSaved('note');"), 0)
	}

	// Non-page card cannot be hidden from Home.
	_, err := store.SetHomeHidden(author, CardHomeHiddenRequest{
		RequestID: "hide-non-page", ID: "card-1", BaseSelection: 1, HomeHidden: true,
	})
	require.Error(t, err)

	// Promote card-1 to a page and hide it from Home.
	state, err := store.Page(author, CardPageRequest{
		RequestID: "page-1", ID: "card-1", BaseSelection: 1, Page: true,
	})
	require.NoError(t, err)
	c1, _ := cardByID(state, "card-1")
	state, err = store.SetHomeHidden(author, CardHomeHiddenRequest{
		RequestID: "hide-1", ID: "card-1", BaseSelection: c1.Revision, HomeHidden: true,
	})
	require.NoError(t, err)
	c1, _ = cardByID(state, "card-1")
	require.True(t, c1.HomeHidden)
	require.True(t, c1.Page)

	// Hidden page card stays eligible for refresh.
	_, err = store.SetRefresh(author, CardRefreshRequest{
		ID: "card-1", DailyAt: "09:00", Timezone: "UTC", Instruction: "Refresh hidden page",
	})
	require.NoError(t, err)

	// Now a 7th card can go live on Home!
	publishCard(t, store, drafts, author, "card-7", "Card 7", []byte("mod-7"), 0)

	// Bringing card-1 back to Home is refused because Home has 6 cards again.
	_, err = store.SetHomeHidden(author, CardHomeHiddenRequest{
		RequestID: "show-1-full", ID: "card-1", BaseSelection: c1.Revision, HomeHidden: false,
	})
	require.Error(t, err)
	require.Equal(t, cardLimitMessage, err.Error())

	// Removing card-1's page while Home is full is also refused so it isn't stranded.
	_, err = store.Page(author, CardPageRequest{
		RequestID: "unpage-1-full", ID: "card-1", BaseSelection: c1.Revision, Page: false,
	})
	require.Error(t, err)
	require.Equal(t, cardLimitMessage, err.Error())
}

func TestCardHomeHiddenHandlerAndReorderSkipsHidden(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1", TaskID: "task-1", SessionID: "session-1"}
	publishCard(t, cards, drafts, author, "card-a", "A", []byte("mod-a"), 0)
	_, b, _ := publishCard(t, cards, drafts, author, "card-b", "B", []byte("mod-b"), 0)
	publishCard(t, cards, drafts, author, "card-c", "C", []byte("mod-c"), 0)

	state, err := cards.Page(author, CardPageRequest{
		RequestID: "page-b", ID: b.ID, BaseSelection: 1, Page: true,
	})
	require.NoError(t, err)
	cb, _ := cardByID(state, b.ID)

	rec := cardHandlerRequest(t, router, http.MethodPost, "home-hidden", map[string]any{
		"workspaceId": "ws-1", "id": b.ID, "revision": cb.Revision, "homeHidden": true, "requestId": "req-hide-b",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state = decodeCardValue[CardState](t, rec)
	cb, _ = cardByID(state, b.ID)
	require.True(t, cb.HomeHidden)

	// Reordering card-c up skips hidden card-b and swaps with card-a.
	state, err = cards.Reorder(author, CardReorderRequest{
		RequestID: "move-c-up", ID: "card-c", Direction: CardDirectionUp,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"card-c", "card-b", "card-a"}, cardIDsInOrder(state))

	// Missing homeHidden returns 400.
	rec = cardHandlerRequest(t, router, http.MethodPost, "home-hidden", map[string]any{
		"workspaceId": "ws-1", "id": b.ID, "revision": cb.Revision, "requestId": "req-hide-missing",
	})
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
