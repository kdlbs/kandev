package plugins

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardDataIsClearedWhenEmptyEntryIsReused(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	live, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	_, err := saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidateA.ID, Key: "notes.text", Value: json.RawMessage(`"private note"`),
	})
	require.NoError(t, err)

	undone, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-first-apply", ID: candidateA.ID, BaseSelection: live.Revision,
	})
	require.NoError(t, err)
	candidateB := drafts.add(author, "chat-b", 1, "B", []byte("module-b"))
	applied := applyCard(t, store, author, "apply-b-after-undo", candidateB.ID, 1, candidateB.Digest, undone.Revision)

	view, ok := cardByID(applied, candidateB.ID)
	require.True(t, ok)
	require.Empty(t, view.Saved)
}
