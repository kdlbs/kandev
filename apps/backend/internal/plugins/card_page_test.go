package plugins

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func pageCard(
	t *testing.T, store *CardStore, author Author, requestID, id string, base uint64, page bool,
) CardState {
	t.Helper()
	state, err := store.Page(author, CardPageRequest{
		RequestID: requestID, ID: id, BaseSelection: base, Page: page,
	})
	require.NoError(t, err)
	return state
}

func publishEdit(t *testing.T, store *CardStore, drafts *fakeCardDrafts, author Author, id string, revision int64, title string, module []byte, base uint64) CardState {
	t.Helper()
	edit := drafts.add(author, id, revision, title, module)
	applied := applyCard(t, store, author, "apply-"+id+"-"+title, id, revision, edit.Digest, base)
	claim, entry := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	require.Equal(t, edit.Module, entry)
	confirmed, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	return confirmed
}

func TestCardPage(t *testing.T) {
	t.Run("add remove replay stale and undo", cardPageAddRemoveReplayStaleUndo)
	t.Run("pending claim and lost reply", cardPagePendingClaimAndLostReply)
	t.Run("waiting first card and approvals", cardPageWaitingFirstCardAndApprovals)
	t.Run("removed card and empty entry", cardPageRemovedAndEmptyEntry)
	t.Run("reload and other card change", cardPageReloadAndOtherCardChange)
}

func cardPageAddRemoveReplayStaleUndo(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, cand, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	require.False(t, first.Cards[0].Page)
	edited := publishEdit(t, store, drafts, author, cand.ID, 2, "A2", []byte("module-a2"), first.Revision)
	require.True(t, edited.CanUndo)
	lastBefore := edited.Last

	// Add a page: revision rises, Last stays, Undo records the earlier Undo.
	added := pageCard(t, store, author, "page-add", cand.ID, edited.Revision, true)
	require.True(t, added.Cards[0].Page)
	require.Equal(t, edited.Revision+1, added.Revision)
	require.Equal(t, edited.Card.Digest, added.Card.Digest)
	require.Equal(t, lastBefore, added.Last)
	require.True(t, added.CanUndo)
	replayed := pageCard(t, store, author, "page-add", cand.ID, edited.Revision, true)
	require.Equal(t, added, replayed)
	_, err := store.Page(author, CardPageRequest{RequestID: "page-add", ID: cand.ID, BaseSelection: edited.Revision, Page: false})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Contains(t, err.Error(), "different arguments")
	_, err = store.Page(author, CardPageRequest{RequestID: "page-stale", ID: cand.ID, BaseSelection: edited.Revision, Page: false})
	require.ErrorIs(t, err, ErrDraftConflict)
	var conflict *DraftConflictError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, int64(added.Revision), conflict.CurrentRevision)
	same := pageCard(t, store, author, "page-same", cand.ID, added.Revision, true)
	require.Equal(t, added, same)

	// Undo reverses the page add at once; the earlier Undo still restores A.
	undone, err := store.Rollback(author, CardRollbackRequest{RequestID: "undo-page-add", ID: cand.ID, BaseSelection: added.Revision})
	require.NoError(t, err)
	require.Nil(t, undone.Pending)
	require.False(t, undone.Cards[0].Page)
	require.True(t, undone.CanUndo)
	require.Equal(t, edited.Card.Digest, undone.Card.Digest)
	require.Equal(t, added.Revision+1, undone.Revision)
	restore, err := store.Rollback(author, CardRollbackRequest{RequestID: "undo-edit", ID: cand.ID, BaseSelection: undone.Revision})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending)
	require.Equal(t, first.Card.Digest, restore.Pending.Target.Digest)
	claim, _ := claimAndEnter(t, store, author, "sess-1", restore.Pending.Operation)
	restored, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Equal(t, first.Card.Digest, restored.Card.Digest)
	require.False(t, restored.Cards[0].Page)
	require.False(t, restored.CanUndo)

	// Remove page with an earlier Undo available, then undo the remove page.
	readded := pageCard(t, store, author, "page-add-2", cand.ID, restored.Revision, true)
	edited3 := publishEdit(t, store, drafts, author, cand.ID, 3, "A3", []byte("module-a3"), readded.Revision)
	require.True(t, edited3.Cards[0].Page)
	unpaged := pageCard(t, store, author, "page-remove", cand.ID, edited3.Revision, false)
	require.False(t, unpaged.Cards[0].Page)
	require.True(t, unpaged.CanUndo)
	undoneRemove, err := store.Rollback(author, CardRollbackRequest{RequestID: "undo-page-remove", ID: cand.ID, BaseSelection: unpaged.Revision})
	require.NoError(t, err)
	require.True(t, undoneRemove.Cards[0].Page)
	require.True(t, undoneRemove.CanUndo)
	require.Nil(t, undoneRemove.Pending)
	restoreEdit, err := store.Rollback(author, CardRollbackRequest{RequestID: "undo-a3", ID: cand.ID, BaseSelection: undoneRemove.Revision})
	require.NoError(t, err)
	require.NotNil(t, restoreEdit.Pending)
	require.Equal(t, restored.Card.Digest, restoreEdit.Pending.Target.Digest)
	claim2, _ := claimAndEnter(t, store, author, "sess-1", restoreEdit.Pending.Operation)
	restored2, err := store.Confirm(context.Background(), author, "sess-1", claim2.Operation, claim2.Handle)
	require.NoError(t, err)
	require.True(t, restored2.Cards[0].Page)
	require.False(t, restored2.CanUndo)

	// A page change works after a second person joins (no requireSolo).
	store.solo = soloResult(false, true)
	joined := pageCard(t, store, author, "page-joined", cand.ID, restored2.Revision, false)
	require.False(t, joined.Cards[0].Page)
	require.True(t, joined.CanUndo)
}

func cardPagePendingClaimAndLostReply(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, cand, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	edit := drafts.add(author, "chat-a", 2, "A2", []byte("module-a2"))
	applied := applyCard(t, store, author, "apply-edit", cand.ID, 2, edit.Digest, first.Revision)
	claim, _ := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	// Change the page between Claim and Confirm: Pending.Base moves to the new revision.
	added := pageCard(t, store, author, "page-claim", cand.ID, applied.Revision, true)
	require.Equal(t, applied.Revision+1, added.Revision)
	confirmed, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Equal(t, edit.Digest, confirmed.Card.Digest)
	require.True(t, confirmed.Cards[0].Page)
	require.Nil(t, confirmed.Pending)
	require.True(t, confirmed.CanUndo)

	// A page change before a lost-reply Confirm keeps the repeat confirm harmless.
	edit2 := drafts.add(author, "chat-a", 3, "A3", []byte("module-a3"))
	applied2 := applyCard(t, store, author, "apply-edit-2", cand.ID, 3, edit2.Digest, confirmed.Revision)
	claim2, _ := claimAndEnter(t, store, author, "sess-1", applied2.Pending.Operation)
	committed, err := store.Confirm(context.Background(), author, "sess-1", claim2.Operation, claim2.Handle)
	require.NoError(t, err)
	unpaged := pageCard(t, store, author, "page-lost", cand.ID, committed.Revision, false)
	require.False(t, unpaged.Cards[0].Page)
	replied, err := store.Confirm(context.Background(), author, "sess-1", claim2.Operation, claim2.Handle)
	require.NoError(t, err)
	require.False(t, replied.Cards[0].Page)
	require.Equal(t, edit2.Digest, replied.Card.Digest)
	require.Equal(t, unpaged.Revision, replied.Revision)
}

func cardPageWaitingFirstCardAndApprovals(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-board", board.ID, 1, board.Digest, 0)
	require.True(t, applied.Pending.NeedsApproval)
	require.False(t, applied.CanUndo)
	require.False(t, store.Reads(author, board.ID, cardDataTasks))

	// A never-live card cannot be given a page while it waits for approval.
	_, err := store.Page(author, CardPageRequest{
		RequestID: "page-waiting", ID: board.ID, BaseSelection: applied.Revision, Page: true,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	waiting, err := store.State(author)
	require.NoError(t, err)
	require.NotNil(t, waiting.Pending)
	require.True(t, waiting.Pending.NeedsApproval)
	require.False(t, waiting.Cards[0].Page)
	require.Equal(t, applied.Revision, waiting.Revision)
	require.False(t, store.Reads(author, board.ID, cardDataTasks))

	// Allow, claim and confirm still work; the card starts without a page.
	live := allowAndPublish(t, store, author, applied.Pending.Operation)
	require.False(t, live.Cards[0].Page)
	require.Equal(t, board.Digest, live.Card.Digest)
	require.True(t, store.Reads(author, board.ID, cardDataTasks))

	// Page changes leave approvals and data reads unchanged.
	unpaged := pageCard(t, store, author, "unpage-board", board.ID, live.Revision, false)
	require.False(t, unpaged.Cards[0].Page)
	require.True(t, store.Reads(author, board.ID, cardDataTasks))
	module, err := store.Module(author, board.Digest)
	require.NoError(t, err)
	require.Equal(t, board.Module, module)
}

func TestCardPageRefusesLeftover(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-board", board.ID, 1, board.Digest, 0)
	declined, err := store.Decline(author, applied.Pending.Operation)
	require.NoError(t, err)
	require.Len(t, declined.Leftovers, 1)

	_, err = store.Page(author, CardPageRequest{
		RequestID: "page-leftover", ID: board.ID, BaseSelection: declined.Leftovers[0].Revision, Page: true,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	after, err := store.State(author)
	require.NoError(t, err)
	require.Empty(t, after.Cards)
	require.Len(t, after.Leftovers, 1)
	require.False(t, after.Leftovers[0].Page)
}

func TestCardPageUndoWithMultipleCards(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	_, first, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	state, second, _ := publishCard(t, store, drafts, author, "chat-b", "B", []byte("module-b"), 0)
	firstView, ok := cardByID(state, first.ID)
	require.True(t, ok)
	secondView, ok := cardByID(state, second.ID)
	require.True(t, ok)

	paged := pageCard(t, store, author, "page-a", first.ID, firstView.Revision, true)
	pagedFirst, ok := cardByID(paged, first.ID)
	require.True(t, ok)
	require.True(t, pagedFirst.Page)
	require.Equal(t, secondView.Revision, paged.Cards[1].Revision)

	undone, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-page-a", ID: first.ID, BaseSelection: pagedFirst.Revision,
	})
	require.NoError(t, err)
	undoneFirst, ok := cardByID(undone, first.ID)
	require.True(t, ok)
	undoneSecond, ok := cardByID(undone, second.ID)
	require.True(t, ok)
	require.False(t, undoneFirst.Page)
	require.True(t, undoneFirst.CanUndo)
	require.False(t, undoneSecond.Page)
	require.Equal(t, secondView.Revision, undoneSecond.Revision)
}

func cardPageRemovedAndEmptyEntry(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, cand, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	added := pageCard(t, store, author, "page-add", cand.ID, first.Revision, true)
	removed := removeCard(t, store, author, "remove-a", cand.ID, added.Revision)
	require.Nil(t, removed.Card)
	view, ok := cardByID(removed, cand.ID)
	require.True(t, ok)
	require.True(t, view.Page)
	require.True(t, view.Removed)
	require.True(t, removed.CanUndo)
	_, err := store.Page(author, CardPageRequest{RequestID: "page-removed", ID: cand.ID, BaseSelection: removed.Revision, Page: false})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Contains(t, err.Error(), "this card is removed; undo it first")

	// Remove then Undo brings the card and its page back.
	restore, err := store.Rollback(author, CardRollbackRequest{RequestID: "undo-remove", ID: cand.ID, BaseSelection: removed.Revision})
	require.NoError(t, err)
	claim, _ := claimAndEnter(t, store, author, "sess-1", restore.Pending.Operation)
	restored, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Equal(t, cand.Digest, restored.Card.Digest)
	require.True(t, restored.Cards[0].Page)
	// Removing the page after restore can still be undone, returning to the earlier Undo state.
	unpaged := pageCard(t, store, author, "unpage-restored", cand.ID, restored.Revision, false)
	require.False(t, unpaged.Cards[0].Page)
	require.True(t, unpaged.CanUndo)
	back, err := store.Rollback(author, CardRollbackRequest{RequestID: "undo-unpage", ID: cand.ID, BaseSelection: unpaged.Revision})
	require.NoError(t, err)
	require.True(t, back.Cards[0].Page)
	require.False(t, back.CanUndo)
	require.Nil(t, back.Pending)

	// A first card whose entry is left empty loses both page and PageUndo.
	emptyDrafts := newFakeCardDrafts()
	emptyStore, dir := newCardStoreForTest(t, emptyDrafts, soloResult(true, false))
	only, onlyCand, _ := publishCard(t, emptyStore, emptyDrafts, author, "chat-only", "Only", []byte("module-only"), 0)
	onlyPaged := pageCard(t, emptyStore, author, "page-only", onlyCand.ID, only.Revision, true)
	require.True(t, onlyPaged.Cards[0].Page)
	undoPage, err := emptyStore.Rollback(author, CardRollbackRequest{RequestID: "undo-only-page", ID: onlyCand.ID, BaseSelection: onlyPaged.Revision})
	require.NoError(t, err)
	require.False(t, undoPage.Cards[0].Page)
	require.True(t, undoPage.CanUndo)
	gone, err := emptyStore.Rollback(author, CardRollbackRequest{RequestID: "undo-only", ID: onlyCand.ID, BaseSelection: undoPage.Revision})
	require.NoError(t, err)
	require.Nil(t, gone.Card)
	require.Empty(t, gone.Cards)
	reloaded := NewCardStore(dir, emptyDrafts, soloResult(true, false), nil)
	after, err := reloaded.State(author)
	require.NoError(t, err)
	require.Nil(t, after.Card)
	require.Empty(t, after.Cards)
}

func cardPageReloadAndOtherCardChange(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	aState, aCand, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	bState, bCand, _ := publishCard(t, store, drafts, author, "chat-b", "B", []byte("module-b"), 0)
	aView, _ := cardByID(bState, aCand.ID)
	added := pageCard(t, store, author, "page-a", aCand.ID, aView.Revision, true)
	require.True(t, added.Cards[0].Page)

	reloaded := NewCardStore(dir, drafts, soloResult(true, false), nil)
	state, err := reloaded.State(author)
	require.NoError(t, err)
	viewA, _ := cardByID(state, aCand.ID)
	viewB, _ := cardByID(state, bCand.ID)
	require.True(t, viewA.Page)
	require.False(t, viewB.Page)

	changed := publishEdit(t, reloaded, drafts, author, bCand.ID, 2, "B2", []byte("module-b2"), viewB.Revision)
	require.Equal(t, "B2", changed.Card.Title)
	state2, err := reloaded.State(author)
	require.NoError(t, err)
	viewA2, _ := cardByID(state2, aCand.ID)
	viewB2, _ := cardByID(state2, bCand.ID)
	require.True(t, viewA2.Page)
	require.Equal(t, "B2", viewB2.Title)
	_ = aState
	_ = bState
}

func TestCardPageLegacyCardsJSONWithoutPageFields(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, cand, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	edit := drafts.add(author, "chat-a", 2, "A2", []byte("module-a2"))
	applied := applyCard(t, store, author, "apply-a2", cand.ID, 2, edit.Digest, first.Revision)
	claim, _ := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	edited, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	boardApplied := applyCard(t, store, author, "apply-board", board.ID, 1, board.Digest, 0)
	require.True(t, boardApplied.Pending.NeedsApproval)
	allowed := allowAndPublish(t, store, author, boardApplied.Pending.Operation)
	boardView, ok := cardByID(allowed, board.ID)
	require.True(t, ok)
	require.Equal(t, board.Digest, boardView.Card.Digest)
	require.True(t, store.Reads(author, board.ID, cardDataTasks))
	added := pageCard(t, store, author, "page-a", cand.ID, edited.Revision, true)
	require.True(t, added.Cards[0].Page)

	// Simulate an older cards.json written before page fields existed.
	path := filepath.Join(store.cardDir(cardOwnerOf(author)), cardJournalName)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))
	entries := doc["cards"].([]any)
	require.Len(t, entries, 2)
	for _, item := range entries {
		m := item.(map[string]any)
		delete(m, "page")
		delete(m, "pageUndo")
	}
	stripped, err := json.Marshal(doc)
	require.NoError(t, err)
	require.NotContains(t, string(stripped), `"page"`)
	require.NoError(t, os.WriteFile(path, stripped, 0o600))

	reloaded := NewCardStore(dir, drafts, soloResult(true, false), nil)
	state, err := reloaded.State(author)
	require.NoError(t, err)
	require.Len(t, state.Cards, 2)
	viewA, ok := cardByID(state, cand.ID)
	require.True(t, ok)
	require.False(t, viewA.Page)
	require.True(t, viewA.CanUndo)
	require.NotNil(t, viewA.Card)
	require.Equal(t, edit.Digest, viewA.Card.Digest)
	viewBoard, ok := cardByID(state, board.ID)
	require.True(t, ok)
	require.False(t, viewBoard.Page)
	require.NotNil(t, viewBoard.Card)
	require.Equal(t, board.Digest, viewBoard.Card.Digest)
	require.True(t, reloaded.Reads(author, board.ID, cardDataTasks))
	module, err := reloaded.Module(author, edit.Digest)
	require.NoError(t, err)
	require.Equal(t, edit.Module, module)

	// Undo still restores the previous version after loading the old journal.
	restore, err := reloaded.Rollback(author, CardRollbackRequest{RequestID: "undo-a2", ID: cand.ID, BaseSelection: viewA.Revision})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending)
	require.Equal(t, cand.Digest, restore.Pending.Target.Digest)
	// Approvals still allow the tasks card data after loading the old journal.
	unpaged := pageCard(t, reloaded, author, "page-board-legacy", board.ID, viewBoard.Revision, true)
	viewBoardAfter, _ := cardByID(unpaged, board.ID)
	require.True(t, viewBoardAfter.Page)
	require.True(t, reloaded.Reads(author, board.ID, cardDataTasks))
}

func TestCardHandlersPageRoute(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
	live, candidate, _ := publishCard(t, cards, drafts, author, "chat-1", "My agent", []byte("module-a"), 0)
	rec := cardHandlerRequest(t, router, http.MethodPost, "page", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "revision": live.Revision, "requestId": "page-1", "page": true,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Header().Get("Cache-Control"), "private, no-store")
	paged := decodeCardValue[CardState](t, rec)
	require.NotNil(t, paged.Card)
	require.Equal(t, live.Revision+1, paged.Revision)
	require.Len(t, paged.Cards, 1)
	require.True(t, paged.Cards[0].Page)
	rec = cardHandlerRequest(t, router, http.MethodPost, "page", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "revision": paged.Revision, "requestId": "page-2", "page": false,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	unpaged := decodeCardValue[CardState](t, rec)
	require.Len(t, unpaged.Cards, 1)
	require.False(t, unpaged.Cards[0].Page)
}

func TestCardHandlersPageRouteRequiresPageField(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
	live, candidate, _ := publishCard(t, cards, drafts, author, "chat-1", "My agent", []byte("module-a"), 0)
	for name, body := range map[string]map[string]any{
		"missing page": {"workspaceId": "ws-1", "id": candidate.ID, "revision": live.Revision, "requestId": "page-missing"},
		"null page":    {"workspaceId": "ws-1", "id": candidate.ID, "revision": live.Revision, "requestId": "page-null", "page": nil},
	} {
		rec := cardHandlerRequest(t, router, http.MethodPost, "page", body)
		require.Equal(t, http.StatusBadRequest, rec.Code, name+": "+rec.Body.String())
		state, err := cards.State(author)
		require.NoError(t, err)
		require.Equal(t, live.Revision, state.Revision, name)
		require.Len(t, state.Cards, 1, name)
		require.False(t, state.Cards[0].Page, name)
	}
}
