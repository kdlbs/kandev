package plugins

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardDataDoesNotExpandAcrossReload(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-html", "HTML", []byte("module"), 0)

	text := strings.Repeat("&", 8000)
	value := json.RawMessage(`"` + text + `"`)
	_, err := saveCardDataForTest(t, store, author, CardDataRequest{ID: candidate.ID, Key: "notes.text", Value: value})
	require.NoError(t, err)

	reopened := NewCardStore(dir, drafts, soloResult(true, false), nil)
	state, err := saveCardDataForTest(t, reopened, author, CardDataRequest{
		ID: candidate.ID, Key: "another", Value: json.RawMessage(`true`),
	})
	require.NoError(t, err)
	view, ok := cardByID(state, candidate.ID)
	require.True(t, ok)
	require.JSONEq(t, string(value), string(view.Saved["notes.text"]))
	require.JSONEq(t, `true`, string(view.Saved["another"]))
}
