package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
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

	data, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.Equal(t, candidate.ID, data.ID)
	require.Equal(t, "Shopping", data.Title)
	require.Equal(t, source, data.Source)
	require.Empty(t, data.Values)
	// An unpublished draft changes the author's latest source, but chat data
	// must keep using the exact module currently rendering on Home.
	drafts.add(author, candidate.ID, 2, "Shopping", []byte("new unpublished source"))
	data, err = readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.Equal(t, source, data.Source)

	_, err = saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "todo.items", BaseRevision: 0, Value: json.RawMessage(`[]`),
	})
	require.NoError(t, err)
	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 1, Value: json.RawMessage(`{"wrong":"shape"}`)},
	}})
	require.ErrorIs(t, err, ErrDraftValidation, "array and object are different saved data shapes")
	data, err = readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(data.Values["todo.items"].Value))
	require.Equal(t, uint64(1), data.Values["todo.items"].Revision)
}

func TestCardDataReadRequiresABoundChat(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	author.SessionID = ""

	_, err := store.ReadData(author, candidate.ID)
	require.ErrorIs(t, err, ErrAuthoringDenied)

	author.SessionID = "quick-chat-session"
	data, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.Equal(t, candidate.ID, data.ID)
}

func TestCardDataRefusesAcrossPendingAndChangedCardSelection(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	live, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module-v1"), 0)
	current, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	changedDraft := drafts.add(author, candidate.ID, 2, "Shopping", []byte("module-v2"))
	pending := applyCard(t, store, author, "apply-v2", changedDraft.ID, 2, changedDraft.Digest, live.Revision)

	_, err = store.SaveData(author, CardDataRequest{
		ID: candidate.ID, Key: "notes.text", Value: json.RawMessage(`"old shape"`), RequestID: "old-browser-write",
		BaseRevision: 0, Selection: current.Selection, Changed: current.Changed, Digest: current.Digest,
	})
	var conflict *CardDataConflictError
	require.ErrorAs(t, err, &conflict, "a browser write cannot cross a pending card trial")

	chatAuthor := author
	chatAuthor.SessionID = "data-session"
	_, err = store.ChangeData(chatAuthor, CardDataChangeRequest{
		ID: candidate.ID, Selection: current.Selection, Changed: current.Changed, Digest: current.Digest,
		Changes: []CardDataChange{{Key: "notes.text", Revision: 0, Value: json.RawMessage(`"old shape"`)}},
	})
	require.ErrorAs(t, err, &conflict, "chat writes pause while a card trial waits")

	claim, _ := claimAndEnter(t, store, author, "browser", pending.Pending.Operation)
	_, err = store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	_, err = store.ChangeData(chatAuthor, CardDataChangeRequest{
		ID: candidate.ID, Selection: current.Selection, Changed: current.Changed, Digest: current.Digest,
		Changes: []CardDataChange{{Key: "notes.text", Revision: 0, Value: json.RawMessage(`"old shape"`)}},
	})
	require.ErrorAs(t, err, &conflict, "the old selection cannot write after confirm")
	latest, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.Equal(t, changedDraft.Digest, latest.Digest)
	require.Empty(t, latest.Values)
}

func TestCardDataBrowserWriteRequestIDDoesNotApplyTwice(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	current, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	request := CardDataRequest{
		ID: candidate.ID, Key: "todo.items", Value: json.RawMessage(`[{"id":"milk"}]`), BaseRevision: 0,
		Selection: current.Selection, Changed: current.Changed, Digest: current.Digest, RequestID: "retry-this-write",
	}
	first, err := store.SaveData(author, request)
	require.NoError(t, err)
	retried, err := store.SaveData(author, request)
	require.NoError(t, err)
	firstView, _ := cardByID(first, candidate.ID)
	retryView, _ := cardByID(retried, candidate.ID)
	require.Equal(t, uint64(1), firstView.SavedRevisions["todo.items"])
	require.Equal(t, uint64(1), retryView.SavedRevisions["todo.items"])
	require.JSONEq(t, `[{"id":"milk"}]`, string(retryView.Saved["todo.items"]))

	request.Value = json.RawMessage(`[{"id":"eggs"}]`)
	_, err = store.SaveData(author, request)
	var conflict *CardDataConflictError
	require.ErrorAs(t, err, &conflict, "a request id cannot be reused for a different value")

	newDraft := drafts.add(author, candidate.ID, 2, "Shopping", []byte("module-v2"))
	pending := applyCard(t, store, author, "apply-v2", newDraft.ID, 2, newDraft.Digest, first.Revision)
	claim, _ := claimAndEnter(t, store, author, "browser", pending.Pending.Operation)
	_, err = store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)

	_, err = store.SaveData(author, CardDataRequest{
		ID: candidate.ID, Key: "todo.items", Value: json.RawMessage(`[{"id":"milk"}]`), BaseRevision: 0,
		Selection: current.Selection, Changed: current.Changed, Digest: current.Digest, RequestID: "retry-this-write",
	})
	require.ErrorAs(t, err, &conflict, "a retry receipt cannot make an old card version look live")
}

func TestCardDataLostReplyRetrySurvivesThirtyTwoLaterWrites(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	current, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	lostReply := CardDataRequest{
		ID: candidate.ID, Key: "notes.text", BaseRevision: 0, Value: json.RawMessage(`"first write"`),
		Selection: current.Selection, Changed: current.Changed, Digest: current.Digest, RequestID: "lost-reply-write",
	}
	_, err = store.SaveData(author, lostReply)
	require.NoError(t, err)

	for i := 0; i < 32; i++ {
		current, err = readCardDataForTest(store, author, candidate.ID)
		require.NoError(t, err)
		_, err = saveCardDataForTest(t, store, author, CardDataRequest{
			ID: candidate.ID, Key: "notes.text", BaseRevision: current.Values["notes.text"].Revision,
			Value: json.RawMessage(fmt.Sprintf(`"later write %d"`, i)), RequestID: fmt.Sprintf("later-write-%d", i),
		})
		require.NoError(t, err)
	}

	beforeRetry, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	state, err := store.SaveData(author, lostReply)
	require.NoError(t, err, "the request id still identifies the already-stored write after other saves")
	view, ok := cardByID(state, candidate.ID)
	require.True(t, ok)
	require.Equal(t, beforeRetry.Values["notes.text"].Revision, view.SavedRevisions["notes.text"])
	require.JSONEq(t, string(beforeRetry.Values["notes.text"].Value), string(view.Saved["notes.text"]))
}

func TestCardDataReadUsesPinnedLiveModuleAfterOldDraftSourceIsPruned(t *testing.T) {
	checker := &fakeDraftChecker{fn: func(_ context.Context, _, _ string, source []byte) (CheckResult, error) {
		module := append([]byte("module:"), source...)
		return CheckResult{
			OK: true, Module: module, Digest: testDigest(module),
			CompilerVersion: tscompiler.Version, RecipeVersion: recipeRegistry[draftRecipeStatus].version,
		}, nil
	}}
	drafts := NewDraftStore(t.TempDir(), checker)
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	created := mustDraftCreate(t, drafts, author, "create-live-card", "Shopping")
	liveSource := "export default function Shopping() { const [items] = useSaved(\"todo.items\", []); return items; }"
	checked := mustDraftCheck(t, drafts, author, "check-live-card", created.ID, created.Revision, "Shopping", liveSource)
	candidate, err := drafts.Candidate(author, created.ID, checked.Revision, checked.Digest)
	require.NoError(t, err)
	applied, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-live-card", ID: candidate.ID, Draft: checked.Revision,
		Digest: candidate.Digest, BaseSelection: 0, AutoApply: true,
	})
	require.NoError(t, err)
	claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	_, err = store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)

	store.mu.Lock()
	record, err := store.load(author)
	require.NoError(t, err)
	idx := record.findEntryByID(candidate.ID)
	record.selectEntry(idx)
	record.Current.Source = ""
	require.NoError(t, store.save(record))
	store.mu.Unlock()

	base := checked.Revision
	for i := 0; i < draftMaxRevisions; i++ {
		checked = mustDraftCheck(t, drafts, author, fmt.Sprintf("follow-up-%d", i), candidate.ID, base, "Shopping", fmt.Sprintf("follow-up source %d", i))
		base = checked.Revision
	}
	_, err = drafts.Source(author, candidate.ID, candidate.Revision)
	require.ErrorIs(t, err, ErrDraftNotFound, "the live draft's source revision has been pruned")

	data, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.Equal(t, string(candidate.Module), data.Source, "fall back to the checked module pinned with the live card")
}

func TestCardDataUndoIsBoundToTheChatThatMadeIt(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	chatA, chatB := author, author
	chatA.SessionID, chatB.SessionID = "chat-a-session", "chat-b-session"
	_, err := changeCardDataForTest(t, store, chatA, CardDataChangeRequest{
		ID: candidate.ID, Changes: []CardDataChange{{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)}},
	})
	require.NoError(t, err)
	_, err = changeCardDataForTest(t, store, chatB, CardDataChangeRequest{
		ID: candidate.ID, Changes: []CardDataChange{{Key: "notes.text", Revision: 0, Value: json.RawMessage(`"later"`)}},
	})
	require.NoError(t, err)
	_, err = changeCardDataForTest(t, store, chatA, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.ErrorIs(t, err, ErrDraftConflict, "chat A cannot consume chat B's inverse")
	undone, err := changeCardDataForTest(t, store, chatB, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.NoError(t, err)
	require.Contains(t, undone.Values, "notes.text")
	latest, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(latest.Values["todo.items"].Value))
	require.JSONEq(t, `null`, string(latest.Values["notes.text"].Value))
}

func TestCardDataUndoDoesNotRequireCardScopeArguments(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	author.SessionID = "data-chat"
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{
		ID:      candidate.ID,
		Changes: []CardDataChange{{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)}},
	})
	require.NoError(t, err)

	undone, err := store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.NoError(t, err)
	require.Empty(t, undone.Values["todo.items"].Value)
	latest, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `null`, string(latest.Values["todo.items"].Value))
}

func TestCardDataUndoWithoutScopeStillRefusesAfterCardChange(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	author.SessionID = "data-chat"
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{
		ID:      candidate.ID,
		Changes: []CardDataChange{{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)}},
	})
	require.NoError(t, err)
	state, err := store.State(author)
	require.NoError(t, err)
	_, err = store.Page(author, CardPageRequest{
		RequestID: "page-after-data", ID: candidate.ID, BaseSelection: state.Revision, Page: true,
	})
	require.NoError(t, err)

	_, err = store.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.ErrorIs(t, err, ErrDraftConflict, "an omitted scope must not let data undo cross a newer card change")
}

func TestCardDataChangesAreAtomicAndRejectStaleOrDifferentTypes(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
		{Key: "notes.text", Revision: 0, Value: json.RawMessage(`"bread"`)},
	}})
	require.NoError(t, err)

	_, err = saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "notes.text", BaseRevision: 1, Value: json.RawMessage(`"changed in browser"`),
	})
	require.NoError(t, err)
	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 1, Value: json.RawMessage(`[{"id":1}]`)},
		{Key: "notes.text", Revision: 1, Value: json.RawMessage(`"chat overwrite"`)},
	}})
	var conflict *CardDataConflictError
	require.ErrorAs(t, err, &conflict)
	require.JSONEq(t, `[]`, string(conflict.Values["todo.items"].Value))
	require.Equal(t, uint64(1), conflict.Values["todo.items"].Revision)
	require.JSONEq(t, `"changed in browser"`, string(conflict.Values["notes.text"].Value))
	require.Equal(t, uint64(2), conflict.Values["notes.text"].Revision)

	data, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(data.Values["todo.items"].Value), "the non-stale key must not be partially changed")
	require.JSONEq(t, `"changed in browser"`, string(data.Values["notes.text"].Value))

	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "notes.text", Revision: 1, Value: json.RawMessage(`{"wrong":"type"}`)},
	}})
	require.ErrorAs(t, err, &conflict, "a stale revision returns fresh data even when the proposed type is also wrong")
	require.Equal(t, uint64(2), conflict.Values["notes.text"].Revision)
	require.JSONEq(t, `"changed in browser"`, string(conflict.Values["notes.text"].Value))

	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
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

	_, err := saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "todo.items", BaseRevision: 0, Value: json.RawMessage(`[{"id":1,"text":"bread","done":false}]`),
	})
	require.NoError(t, err)
	changed, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 1, Value: json.RawMessage(`[{"id":1,"text":"bread","done":true},{"id":2,"text":"milk","done":false}]`)},
	}})
	require.NoError(t, err)
	require.Equal(t, uint64(2), changed.Values["todo.items"].Revision)

	_, err = saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "notes.text", BaseRevision: 0, Value: json.RawMessage(`"added later elsewhere"`),
	})
	require.NoError(t, err)

	undone, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.NoError(t, err)
	require.JSONEq(t, `[{"id":1,"text":"bread","done":false}]`, string(undone.Values["todo.items"].Value))
	require.Equal(t, uint64(3), undone.Values["todo.items"].Revision)
	current, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `"added later elsewhere"`, string(current.Values["notes.text"].Value))

	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.ErrorIs(t, err, ErrDraftConflict)
}

func TestCardDataUndoRefusesWholeBatchWhenOneKeyChangedLater(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
		{Key: "notes.text", Revision: 0, Value: json.RawMessage(`"before"`)},
	}})
	require.NoError(t, err)
	_, err = saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "notes.text", BaseRevision: 1, Value: json.RawMessage(`"newer"`),
	})
	require.NoError(t, err)

	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	var conflict *CardDataConflictError
	require.ErrorAs(t, err, &conflict)
	require.Contains(t, conflict.Message, "notes.text")
	data, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(data.Values["todo.items"].Value), "undo must not partially restore another key")
	require.JSONEq(t, `"newer"`, string(data.Values["notes.text"].Value))
}

func TestCardDataReadIncludesRevisionForAnUndoneAbsentKey(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
	}})
	require.NoError(t, err)
	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.NoError(t, err)

	read, err := readCardDataForTest(store, author, candidate.ID)
	require.NoError(t, err)
	require.JSONEq(t, `null`, string(read.Values["todo.items"].Value))
	require.Equal(t, uint64(2), read.Values["todo.items"].Revision)

	changed, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 2, Value: json.RawMessage(`[]`)},
	}})
	require.NoError(t, err)
	require.Equal(t, uint64(3), changed.Values["todo.items"].Revision)
}

func TestCardDataRevisionSurvivesBrowserDeletion(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	_, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)

	_, err := saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "todo.items", BaseRevision: 0, Value: json.RawMessage(`[]`),
	})
	require.NoError(t, err)
	deleted, err := saveCardDataForTest(t, store, author, CardDataRequest{
		ID: candidate.ID, Key: "todo.items", BaseRevision: 1, Value: json.RawMessage(`null`),
	})
	require.NoError(t, err)
	view, ok := cardByID(deleted, candidate.ID)
	require.True(t, ok)
	require.NotContains(t, view.Saved, "todo.items")
	require.Equal(t, uint64(2), view.SavedRevisions["todo.items"])

	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{
		ID:      candidate.ID,
		Changes: []CardDataChange{{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[{"id":"stale"}]`)}},
	})
	var conflict *CardDataConflictError
	require.ErrorAs(t, err, &conflict)
	require.JSONEq(t, `null`, string(conflict.Values["todo.items"].Value))
	require.Equal(t, uint64(2), conflict.Values["todo.items"].Revision)
}

func TestCardDataUndoIsUsedForLatestChatDataChangeAndRemovedWithCard(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	state, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Revision: 0, Value: json.RawMessage(`[]`)},
	}})
	require.NoError(t, err)

	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "wrong-undo", ID: candidate.ID, BaseSelection: state.Revision,
	})
	var preferred *CardDataUndoPreferredError
	require.ErrorAs(t, err, &preferred)
	_, err = store.ChangeData(author, CardDataChangeRequest{
		ID: preferred.ID, Undo: true, Selection: preferred.Selection, Changed: preferred.Changed, Digest: preferred.Digest,
	})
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
	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.ErrorIs(t, err, ErrDraftConflict)
}

func TestCardUndoButtonWorksAfterChatChangedSavedData(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	first, _, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	second := drafts.add(author, "chat-data", 2, "Shopping 2", []byte("module-2"))
	applied := applyCard(t, store, author, "apply-second", "chat-data", 2, second.Digest, first.Revision)
	claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	live, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: "chat-data", Changes: []CardDataChange{
		{Key: "todo.items", Value: json.RawMessage(`["milk"]`)},
	}})
	require.NoError(t, err)

	user := author
	user.SessionID = ""
	undone, err := store.Rollback(user, CardRollbackRequest{RequestID: "button", ID: "chat-data", BaseSelection: live.Revision})
	require.NoError(t, err)
	require.NotNil(t, undone.Pending)
}

func TestCardDataUndoSurvivesADeclinedCardChange(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	state, _, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: "chat-data", Changes: []CardDataChange{
		{Key: "todo.items", Value: json.RawMessage(`["milk"]`)},
	}})
	require.NoError(t, err)
	next := drafts.addTasks(author, "chat-data", 2, []byte("needs-allow"))
	applied := applyCard(t, store, author, "apply-next", "chat-data", 2, next.Digest, state.Revision)
	_, err = store.Decline(author, applied.Pending.Operation)
	require.NoError(t, err)

	undone, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: "chat-data", Undo: true})
	require.NoError(t, err)
	require.Empty(t, undone.Values["todo.items"].Value)
}

func TestCardDataUndoSurvivesAPageChange(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	state, _, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: "chat-data", Changes: []CardDataChange{
		{Key: "todo.items", Value: json.RawMessage(`["milk"]`)},
	}})
	require.NoError(t, err)
	_, err = store.Page(author, CardPageRequest{RequestID: "page", ID: "chat-data", BaseSelection: state.Revision, Page: true})
	require.NoError(t, err)
	undone, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: "chat-data", Undo: true})
	require.NoError(t, err)
	require.Empty(t, undone.Values["todo.items"].Value)
}

func TestCardDataUndoAfterPageChangeAndRestartWorksAfterRead(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-data", "workspace-1", false)
	author.SessionID = "data-chat"
	state, candidate, _ := publishCard(t, store, drafts, author, "chat-data", "Shopping", []byte("module"), 0)
	_, err := changeCardDataForTest(t, store, author, CardDataChangeRequest{ID: candidate.ID, Changes: []CardDataChange{
		{Key: "todo.items", Value: json.RawMessage(`["milk"]`)},
	}})
	require.NoError(t, err)
	_, err = store.Page(author, CardPageRequest{RequestID: "page", ID: candidate.ID, BaseSelection: state.Revision, Page: true})
	require.NoError(t, err)

	reopened := NewCardStore(dir, drafts, soloResult(true, false), nil)
	_, err = reopened.ChangeData(author, CardDataChangeRequest{ID: candidate.ID, Undo: true})
	require.ErrorIs(t, err, ErrDraftConflict, "an unscoped undo must not cross a card change")

	current, err := reopened.ReadData(author, candidate.ID)
	require.NoError(t, err)
	undone, err := reopened.ChangeData(author, CardDataChangeRequest{
		ID: candidate.ID, Undo: true, ScopeProvided: true,
		Selection: current.Selection, Changed: current.Changed, Digest: current.Digest,
	})
	require.NoError(t, err, "a fresh matching card scope should authorize the undo after restart")
	require.Empty(t, undone.Values["todo.items"].Value)
}
