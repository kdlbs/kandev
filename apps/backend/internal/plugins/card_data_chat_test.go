package plugins

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardDataReadIncludesLiveSourceAndPerKeyRevisions(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	source := `export default function Shopping() { const [items] = host.cardV1.useSaved("todo.items", []); return <ListItem>{items.length}</ListItem>; }`
	state, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	store.mu.Lock()
	record, err := store.load(author)
	require.NoError(t, err)
	idx := record.findEntryByID(candidate.ID)
	record.selectEntry(idx)
	record.Current.Source = source
	require.NoError(t, store.save(record))
	store.mu.Unlock()
	require.NotNil(t, state.Card)

	data, err := store.ReadData(author, candidate.ID)
	require.NoError(t, err)
	require.Equal(t, candidate.ID, data.ID)
	require.Equal(t, "Shopping", data.Title)
	require.Equal(t, source, data.Source)
	require.Empty(t, data.Values)

	_, err = store.SaveData(author, CardDataRequest{
		ID: candidate.ID, Key: "todo.items", BaseRevision: 0, Value: json.RawMessage(`[]`),
	})
	require.NoError(t, err)
	data, err = store.ReadData(author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(data.Values["todo.items"].Value))
	require.Equal(t, uint64(1), data.Values["todo.items"].Revision)
}

func TestCardDataChangesAreAtomicAndRejectStaleOrDifferentTypes(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
		{Key: "notes.text", Revision: 0, Value: json.RawMessage(`"bread"`)},
	}})
	require.NoError(t, err)

	_, err = store.SaveData(author, CardDataRequest{
		ID: candidate.ID, Key: "notes.text", BaseRevision: 1, Value: json.RawMessage(`"changed in browser"`),
	})
	require.NoError(t, err)
	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 1, Value: json.RawMessage(`[{"id":1}]`)},
		{Key: "notes.text", Revision: 1, Value: json.RawMessage(`"chat overwrite"`)},
	}})
	var conflict *CardDataConflictError
	require.ErrorAs(t, err, &conflict)
	require.JSONEq(t, `[]`, string(conflict.Values["todo.items"].Value))
	require.Equal(t, uint64(1), conflict.Values["todo.items"].Revision)
	require.JSONEq(t, `"changed in browser"`, string(conflict.Values["notes.text"].Value))
	require.Equal(t, uint64(2), conflict.Values["notes.text"].Revision)

	data, err := store.ReadData(author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(data.Values["todo.items"].Value), "the non-stale key must not be partially changed")
	require.JSONEq(t, `"changed in browser"`, string(data.Values["notes.text"].Value))

	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "notes.text", Revision: 2, Value: json.RawMessage(`{"wrong":"type"}`)},
	}})
	require.ErrorIs(t, err, ErrDraftValidation)
	data, err = store.ReadData(author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `"changed in browser"`, string(data.Values["notes.text"].Value))
}

func TestCardDataUndoRestoresOnlyChangedKeysAndConsumesOneInverse(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := store.SaveData(author, CardDataRequest{
		ID: candidate.ID, Key: "todo.items", BaseRevision: 0, Value: json.RawMessage(`[{"id":1,"text":"bread","done":false}]`),
	})
	require.NoError(t, err)
	changed, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 1, Value: json.RawMessage(`[{"id":1,"text":"bread","done":true},{"id":2,"text":"milk","done":false}]`)},
	}})
	require.NoError(t, err)
	require.Equal(t, uint64(2), changed.Values["todo.items"].Revision)

	_, err = store.SaveData(author, CardDataRequest{
		ID: candidate.ID, Key: "notes.text", BaseRevision: 0, Value: json.RawMessage(`"added later elsewhere"`),
	})
	require.NoError(t, err)

	undone, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.NoError(t, err)
	require.JSONEq(t, `[{"id":1,"text":"bread","done":false}]`, string(undone.Values["todo.items"].Value))
	require.Equal(t, uint64(3), undone.Values["todo.items"].Revision)
	current, err := store.ReadData(author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `"added later elsewhere"`, string(current.Values["notes.text"].Value))

	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.ErrorIs(t, err, ErrDraftConflict)
}

func TestCardDataUndoRefusesWholeBatchWhenOneKeyChangedLater(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
		{Key: "notes.text", Revision: 0, Value: json.RawMessage(`"before"`)},
	}})
	require.NoError(t, err)
	_, err = store.SaveData(author, CardDataRequest{
		ID: candidate.ID, Key: "notes.text", BaseRevision: 1, Value: json.RawMessage(`"newer"`),
	})
	require.NoError(t, err)

	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	var conflict *CardDataConflictError
	require.ErrorAs(t, err, &conflict)
	require.Contains(t, conflict.Message, "notes.text")
	data, err := store.ReadData(author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(data.Values["todo.items"].Value), "undo must not partially restore another key")
	require.JSONEq(t, `"newer"`, string(data.Values["notes.text"].Value))
}

func TestCardDataReadIncludesRevisionForAnUndoneAbsentKey(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
	}})
	require.NoError(t, err)
	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.NoError(t, err)

	read, err := store.ReadData(author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `null`, string(read.Values["todo.items"].Value))
	require.Equal(t, uint64(2), read.Values["todo.items"].Revision)

	changed, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 2, Value: json.RawMessage(`[]`)},
	}})
	require.NoError(t, err)
	require.Equal(t, uint64(3), changed.Values["todo.items"].Revision)
}

func TestCardDataUndoIsUsedForLatestChatDataChangeAndRemovedWithCard(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	state, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	_, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
	}})
	require.NoError(t, err)

	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "wrong-undo", ID: candidate.ID, BaseSelection: state.Revision,
	})
	var preferred *CardDataUndoPreferredError
	require.ErrorAs(t, err, &preferred)
	require.Equal(t, candidate.ID, preferred.ID)
	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.NoError(t, err)
	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "repeat-undo", ID: candidate.ID, BaseSelection: state.Revision,
	})
	require.ErrorAs(t, err, &preferred)

	user := author
	user.SessionID = ""
	removed := removeCard(t, store, user, "remove-data-card", candidate.ID, state.Revision)
	view, ok := cardByID(removed, candidate.ID)
	require.True(t, ok)
	restore, err := store.Rollback(user, CardRollbackRequest{RequestID: "restore-data-card", ID: candidate.ID, BaseSelection: view.Revision})
	require.NoError(t, err)
	claim, _ := claimAndEnter(t, store, user, "browser", restore.Pending.Operation)
	_, err = store.Confirm(context.Background(), user, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.ErrorIs(t, err, ErrDraftConflict)
}
