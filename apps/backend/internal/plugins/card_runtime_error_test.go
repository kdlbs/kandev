package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
)

func promoteCardForRuntimeErrorTest(
	t *testing.T, store *CardStore, drafts *fakeCardDrafts, author Author,
	requestID, id string, rev int64, title string, module []byte, base uint64,
) CardVersion {
	t.Helper()
	candidate := drafts.add(author, id, rev, title, module)
	state := applyCard(t, store, author, requestID, id, rev, candidate.Digest, base)
	require.NotNil(t, state.Pending)
	claim, err := store.Claim(context.Background(), author, "browser-1", state.Pending.Operation)
	require.NoError(t, err)
	_, err = store.Entry(author, "browser-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	after, err := store.Confirm(context.Background(), author, "browser-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, after.Card)
	return *after.Card
}

func TestCardRuntimeErrorSanitizesCapsDeduplicatesAndClearsOnNewVersion(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	author := cardTestAuthor("admin-1", "ws-1", false)

	live := promoteCardForRuntimeErrorTest(t, store, drafts, author, "req-1", "chat-0123456789abcdef", 1, "Budget", []byte("export const View = () => 1;"), 0)

	// Stale digest is ignored.
	recorded, err := store.RecordRuntimeError(author, live.DraftID, "stale-digest", "TypeError", "boom")
	require.NoError(t, err)
	require.False(t, recorded)

	// Sanitize newlines, stack traces, file URLs, control/bidi chars, and cap lengths.
	longMsg := "bad value at file:///secret/card.js:12:3\n  at render (/root/secret.js:9:1)" + strings.Repeat("x", 300)
	recorded, err = store.RecordRuntimeError(author, live.DraftID, live.Digest, "Type\u202eError\nExtra", longMsg)
	require.NoError(t, err)
	require.True(t, recorded)

	state, err := store.State(author)
	require.NoError(t, err)
	require.Len(t, state.Cards, 1)
	require.Len(t, state.Cards[0].RuntimeErrors, 1)
	got := state.Cards[0].RuntimeErrors[0]
	require.Equal(t, live.Digest, got.Digest)
	require.Equal(t, "TypeError", got.Name)
	require.Equal(t, "bad value", got.Message)

	// Browser JSON state must NOT include RuntimeErrors.
	encoded, err := json.Marshal(state)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "runtimeErrors")
	require.NotContains(t, string(encoded), "bad value")

	// Overlong single-line message is capped at 240 runes.
	recorded, err = store.RecordRuntimeError(author, live.DraftID, live.Digest, strings.Repeat("N", 80), strings.Repeat("m", 300))
	require.NoError(t, err)
	require.True(t, recorded)
	state, err = store.State(author)
	require.NoError(t, err)
	require.Len(t, state.Cards[0].RuntimeErrors[1].Name, cardRuntimeErrorMaxNameRunes)
	require.Len(t, state.Cards[0].RuntimeErrors[1].Message, cardRuntimeErrorMaxMsgRunes)

	// Add 5 more distinct errors and verify only the 5 most recent remain.
	for i := 1; i <= 5; i++ {
		recorded, err = store.RecordRuntimeError(author, live.DraftID, live.Digest, "Error", fmt.Sprintf("err-%d", i))
		require.NoError(t, err)
		require.True(t, recorded)
	}
	state, err = store.State(author)
	require.NoError(t, err)
	require.Len(t, state.Cards[0].RuntimeErrors, cardMaxRuntimeErrors)
	require.Equal(t, "err-1", state.Cards[0].RuntimeErrors[0].Message)
	require.Equal(t, "err-5", state.Cards[0].RuntimeErrors[4].Message)

	// Duplicate message refreshes position instead of adding a sixth entry.
	recorded, err = store.RecordRuntimeError(author, live.DraftID, live.Digest, "Error", "err-1")
	require.NoError(t, err)
	require.True(t, recorded)
	state, err = store.State(author)
	require.NoError(t, err)
	require.Len(t, state.Cards[0].RuntimeErrors, cardMaxRuntimeErrors)
	require.Equal(t, "err-2", state.Cards[0].RuntimeErrors[0].Message)
	require.Equal(t, "err-1", state.Cards[0].RuntimeErrors[4].Message)

	// Rate limit drops bursts past 10 per minute for the same digest.
	for i := 0; i < 4; i++ {
		recorded, err = store.RecordRuntimeError(author, live.DraftID, live.Digest, "Error", fmt.Sprintf("burst-%d", i))
		require.NoError(t, err)
	}
	require.False(t, recorded)

	// Confirming a new live version clears runtime errors automatically.
	v2 := promoteCardForRuntimeErrorTest(t, store, drafts, author, "req-2", live.DraftID, 2, "Budget", []byte("export const View = () => 2;"), state.Cards[0].Revision)
	require.NotEqual(t, live.Digest, v2.Digest)
	state, err = store.State(author)
	require.NoError(t, err)
	require.Empty(t, state.Cards[0].RuntimeErrors)
}

func TestCardRuntimeErrorHTTPRoute(t *testing.T) {
	admin := authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin, SessionID: "sess-admin"}
	router, _, cards, drafts := newCardHandlerEnv(t, true, &admin)
	author := Author{UserID: "admin-1", WorkspaceID: "ws-1"}

	live := promoteCardForRuntimeErrorTest(t, cards, drafts, author, "req-http", "chat-abcdef0123456789", 1, "Stats", []byte("export const View = () => 1;"), 0)

	rec := cardHandlerRequest(t, router, http.MethodPost, "runtime-error", map[string]any{
		"workspaceId": "ws-1",
		"id":          live.DraftID,
		"digest":      live.Digest,
		"name":        "ReferenceError",
		"message":     "foo is not defined\n at View (card.js:1:1)",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	value := decodeCardValue[map[string]bool](t, rec)
	require.True(t, value["recorded"])

	state, err := cards.State(author)
	require.NoError(t, err)
	require.Len(t, state.Cards[0].RuntimeErrors, 1)
	require.Equal(t, "ReferenceError", state.Cards[0].RuntimeErrors[0].Name)
	require.Equal(t, "foo is not defined", state.Cards[0].RuntimeErrors[0].Message)
}
