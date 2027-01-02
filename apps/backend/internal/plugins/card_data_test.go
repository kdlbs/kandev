package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func saveCardDataForTest(t *testing.T, store *CardStore, author Author, request CardDataRequest) (CardState, error) {
	t.Helper()
	if request.RequestID == "" {
		request.RequestID = uuid.NewString()
	}
	if current, err := readCardDataForTest(store, author, request.ID); err == nil {
		request.Selection, request.Changed, request.Digest = current.Selection, current.Changed, current.Digest
	}
	return store.SaveData(author, request)
}

func readCardDataForTest(store *CardStore, author Author, id string) (CardDataResult, error) {
	if author.SessionID == "" {
		author.SessionID = "data-test-chat"
	}
	return store.ReadData(author, id)
}

func changeCardDataForTest(t *testing.T, store *CardStore, author Author, request CardDataChangeRequest) (CardDataResult, error) {
	t.Helper()
	if author.SessionID == "" {
		author.SessionID = "data-test-chat"
	}
	if current, err := readCardDataForTest(store, author, request.ID); err == nil {
		request.Selection, request.Changed, request.Digest = current.Selection, current.Changed, current.Digest
		request.ScopeProvided = true
	}
	return store.ChangeData(author, request)
}

func TestCardDataSurvivesEditsRemoveUndoAndReload(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	live, candidate, _ := publishCard(t, store, drafts, author, "chat-saved", "Saved", []byte("module-v1"), 0)
	value := json.RawMessage(`{"text":"hello"}`)

	state, err := saveCardDataForTest(t, store, author, CardDataRequest{ID: candidate.ID, Key: "notes.v1", Value: value})
	require.NoError(t, err)
	view, ok := cardByID(state, candidate.ID)
	require.True(t, ok)
	require.Equal(t, live.Revision, view.Revision)
	require.JSONEq(t, string(value), string(view.Saved["notes.v1"]))
	require.Nil(t, view.Pending)

	edit := drafts.add(author, candidate.ID, 2, "Saved edited", []byte("module-v2"))
	pending := applyCard(t, store, author, "edit-saved", edit.ID, 2, edit.Digest, live.Revision)
	updatedValue := json.RawMessage(`{"text":"latest"}`)
	_, err = saveCardDataForTest(t, store, author, CardDataRequest{ID: candidate.ID, Key: "notes.v1", BaseRevision: 1, Value: updatedValue})
	var dataConflict *CardDataConflictError
	require.ErrorAs(t, err, &dataConflict, "saved data writes pause while new code is pending")
	claim, _ := claimAndEnter(t, store, author, "browser", pending.Pending.Operation)
	state, err = store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	state, err = saveCardDataForTest(t, store, author, CardDataRequest{ID: candidate.ID, Key: "notes.v1", BaseRevision: 1, Value: updatedValue})
	require.NoError(t, err)
	view, _ = cardByID(state, candidate.ID)
	require.JSONEq(t, string(updatedValue), string(view.Saved["notes.v1"]))

	removed := removeCard(t, store, author, "remove-saved", candidate.ID, view.Revision)
	view, _ = cardByID(removed, candidate.ID)
	require.True(t, view.Removed)
	require.JSONEq(t, string(updatedValue), string(view.Saved["notes.v1"]))
	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-saved", ID: candidate.ID, BaseSelection: view.Revision,
	})
	require.NoError(t, err)
	claim, _ = claimAndEnter(t, store, author, "browser", restore.Pending.Operation)
	state, err = store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	view, _ = cardByID(state, candidate.ID)
	require.JSONEq(t, string(updatedValue), string(view.Saved["notes.v1"]))

	reopened := NewCardStore(dir, drafts, soloResult(true, false), nil)
	state, err = reopened.State(author)
	require.NoError(t, err)
	view, _ = cardByID(state, candidate.ID)
	require.JSONEq(t, string(updatedValue), string(view.Saved["notes.v1"]))
}

func TestCardDataIsScopedToItsCard(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	cards := publishAtLimit(t, store, drafts, author, 2)

	_, err := saveCardDataForTest(t, store, author, CardDataRequest{
		ID: cards[0].ID, Key: "note", Value: json.RawMessage(`"first"`),
	})
	require.NoError(t, err)
	state, err := store.State(author)
	require.NoError(t, err)

	first, ok := cardByID(state, cards[0].ID)
	require.True(t, ok)
	require.JSONEq(t, `"first"`, string(first.Saved["note"]))
	second, ok := cardByID(state, cards[1].ID)
	require.True(t, ok)
	require.Empty(t, second.Saved)
}

func TestCardDataLimitsKeysAndBytes(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-limits", "Limits", []byte("module"), 0)
	var state CardState
	for i := 0; i < cardSavedMaxKeys; i++ {
		var err error
		state, err = saveCardDataForTest(t, store, author, CardDataRequest{
			ID: candidate.ID, Key: fmt.Sprintf("key-%02d", i), Value: json.RawMessage(`true`),
		})
		require.NoError(t, err)
	}
	revision := state.Revision
	_, err := saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "key-33", Value: json.RawMessage(`true`),
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	state, err = store.State(author)
	require.NoError(t, err)
	require.Equal(t, revision, state.Revision)
	view, _ := cardByID(state, candidate.ID)
	require.Len(t, view.Saved, cardSavedMaxKeys)

	tooLarge, err := json.Marshal(strings.Repeat("x", cardSavedMaxBytes+1))
	require.NoError(t, err)
	_, err = saveCardDataForTest(t, store, author, CardDataRequest{ID: candidate.ID, Key: "large", Value: tooLarge})
	require.ErrorIs(t, err, ErrDraftValidation)

	_, err = saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "key-00", BaseRevision: 1, Value: json.RawMessage(`null`),
	})
	require.NoError(t, err)
	state, err = store.State(author)
	require.NoError(t, err)
	view, _ = cardByID(state, candidate.ID)
	require.NotContains(t, view.Saved, "key-00")

	totalStore, _ := newCardStoreForTest(t, newFakeCardDrafts(), soloResult(true, false))
	totalDrafts := totalStore.drafts.(*fakeCardDrafts)
	totalCandidate := totalDrafts.add(author, "chat-total", 1, "Total", []byte("module-total"))
	totalLive := applyCard(t, totalStore, author, "apply-total", totalCandidate.ID, 1, totalCandidate.Digest, 0)
	claim, _ := claimAndEnter(t, totalStore, author, "browser", totalLive.Pending.Operation)
	_, err = totalStore.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	largerThanOldLimit, err := json.Marshal(strings.Repeat("x", 64<<10))
	require.NoError(t, err)
	_, err = saveCardDataForTest(t, totalStore, author, CardDataRequest{ID: totalCandidate.ID, Key: "over-32k", Value: largerThanOldLimit})
	require.NoError(t, err)
	_, err = saveCardDataForTest(t, totalStore, author, CardDataRequest{ID: totalCandidate.ID, Key: "over-32k", BaseRevision: 1, Value: json.RawMessage(`null`)})
	require.NoError(t, err)

	halfValue, err := json.Marshal(strings.Repeat("x", cardSavedMaxBytes/2))
	require.NoError(t, err)
	_, err = saveCardDataForTest(t, totalStore, author, CardDataRequest{ID: totalCandidate.ID, Key: "first", Value: halfValue})
	require.NoError(t, err)
	_, err = saveCardDataForTest(t, totalStore, author, CardDataRequest{ID: totalCandidate.ID, Key: "second", Value: halfValue})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Equal(t, 256<<10, cardSavedMaxBytes)
}

func TestCardDataRejectsBadKeysAndCardsWithoutLiveVersion(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	_, err := saveCardDataForTest(t, store, author, CardDataRequest{ID: "chat-never", Key: "note", Value: json.RawMessage(`1`)})
	require.ErrorIs(t, err, ErrDraftNotFound)

	_, candidate, _ := publishCard(t, store, drafts, author, "chat-removed", "Removed", []byte("module"), 0)
	removed := removeCard(t, store, author, "remove-data", candidate.ID, 1)
	_, err = readCardDataForTest(store, author, candidate.ID)
	require.ErrorIs(t, err, ErrDraftNotFound, "a removed card's saved values are not readable through chat data")
	_, err = saveCardDataForTest(t, store, author, CardDataRequest{ID: candidate.ID, Key: "note", Value: json.RawMessage(`1`)})
	require.ErrorIs(t, err, ErrDraftNotFound)
	_, err = saveCardDataForTest(t, store, author, CardDataRequest{ID: candidate.ID, Key: "bad/key", Value: json.RawMessage(`1`)})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Equal(t, uint64(2), removed.Revision)
}
