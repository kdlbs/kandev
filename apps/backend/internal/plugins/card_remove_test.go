package plugins

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func removeCard(
	t *testing.T, store *CardStore, author Author, requestID, id string, base uint64,
) CardState {
	t.Helper()
	state, err := store.Remove(author, CardRemoveRequest{
		RequestID: requestID, ID: id, BaseSelection: base,
	})
	require.NoError(t, err)
	return state
}

func refusedOperations(
	t *testing.T, store *CardStore, author Author, operation, handle string,
) {
	t.Helper()
	_, err := store.Claim(context.Background(), author, "browser", operation)
	require.ErrorIs(t, err, ErrDraftConflict, "claim %s", operation)
	_, err = store.Entry(author, "browser", operation, handle)
	require.ErrorIs(t, err, ErrDraftConflict, "entry %s", operation)
	_, err = store.Confirm(context.Background(), author, "browser", operation, handle)
	require.ErrorIs(t, err, ErrDraftConflict, "confirm %s", operation)
	_, err = store.Allow(context.Background(), author, operation)
	require.ErrorIs(t, err, ErrDraftConflict, "allow %s", operation)
}

func TestCardRemoveMovesCurrentAndUndoesOnce(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidate, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	removed := removeCard(t, store, author, "remove-1", candidate.ID, first.Revision)
	require.Nil(t, removed.Card)
	require.True(t, removed.CanUndo)
	require.Nil(t, removed.Pending)
	require.Equal(t, first.Revision+1, removed.Revision)
	require.NotNil(t, removed.Last)
	require.Equal(t, CardKindRemove, removed.Last.Kind)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)
	_, err := store.Module(author, candidate.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound)

	// Repeating the same request id is a no-op, even at the new revision.
	again := removeCard(t, store, author, "remove-1", candidate.ID, first.Revision)
	require.Equal(t, removed, again)
	_, err = store.Remove(author, CardRemoveRequest{
		RequestID: "remove-1", ID: candidate.ID, BaseSelection: first.Revision + 1,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Contains(t, err.Error(), "different arguments")
	_, err = store.Remove(author, CardRemoveRequest{
		RequestID: "remove-2", ID: candidate.ID, BaseSelection: removed.Revision,
	})
	require.ErrorIs(t, err, ErrDraftNotFound)

	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-1", ID: candidate.ID, BaseSelection: removed.Revision,
	})
	require.NoError(t, err)
	require.Nil(t, restore.Card)
	require.NotNil(t, restore.Pending)
	require.Equal(t, CardKindRollback, restore.Pending.Kind)
	require.Equal(t, candidate.Digest, restore.Pending.Target.Digest)
	claim, entry := claimAndEnter(t, store, author, "browser", restore.Pending.Operation)
	require.Equal(t, candidate.Module, entry)
	restored, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, restored.Card)
	require.Equal(t, candidate.Digest, restored.Card.Digest)
	require.False(t, restored.CanUndo)
	require.Equal(t, CardStatusRestored, restored.Last.Status)
	require.Equal(t, restore.Revision+1, restored.Revision)
	module, err := store.Module(author, candidate.Digest)
	require.NoError(t, err)
	require.Equal(t, candidate.Module, module)
	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-again", ID: candidate.ID, BaseSelection: restored.Revision,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Contains(t, err.Error(), "nothing to undo")

	// Remove works again after the card returned, still one level deep.
	removedAgain := removeCard(t, store, author, "remove-3", candidate.ID, restored.Revision)
	require.Nil(t, removedAgain.Card)
	require.True(t, removedAgain.CanUndo)
	restoreAgain, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-3", ID: candidate.ID, BaseSelection: removedAgain.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, restoreAgain.Pending)
	claim, _ = claimAndEnter(t, store, author, "browser", restoreAgain.Pending.Operation)
	restoredAgain, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Equal(t, candidate.Digest, restoredAgain.Card.Digest)
	require.False(t, restoredAgain.CanUndo)
}

func TestCardRollbackGuardLeavesFirstCardForExplicitRemoval(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidate, _ := publishCard(t, store, drafts, author, "chat-a", "My list", []byte("module-a"), 0)

	_, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-guarded", ID: candidate.ID, BaseSelection: first.Revision,
		RequireRemovalConfirmation: true,
	})
	var guard *CardUndoWouldRemoveError
	require.ErrorAs(t, err, &guard)
	require.Equal(t, "My list", guard.Title)
	unchanged, err := store.State(author)
	require.NoError(t, err)
	require.Equal(t, first.Revision, unchanged.Revision)
	require.Equal(t, candidate.Digest, unchanged.Card.Digest)
	require.True(t, unchanged.CanUndo)

	// The app's existing Undo path omits the MCP-only guard and still removes
	// the first card immediately.
	removed, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-from-card-ui", ID: candidate.ID, BaseSelection: first.Revision,
	})
	require.NoError(t, err)
	require.Nil(t, removed.Card)
	require.False(t, removed.CanUndo)
}

func TestCardRemoveRefusesStaleSelection(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidate, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	_, err := store.Remove(author, CardRemoveRequest{
		RequestID: "remove-stale", ID: candidate.ID, BaseSelection: first.Revision - 1,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	var conflict *DraftConflictError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, int64(first.Revision), conflict.CurrentRevision)
	unchanged, err := store.State(author)
	require.NoError(t, err)
	require.NotNil(t, unchanged.Card)
	require.Equal(t, first.Revision, unchanged.Revision)
}

func TestCardRemoveDropsApprovalWait(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-1", board.ID, 1, board.Digest, 0)
	require.True(t, applied.Pending.NeedsApproval)
	removed := removeCard(t, store, author, "remove-1", board.ID, applied.Revision)
	require.Nil(t, removed.Card)
	require.Nil(t, removed.Pending)
	require.False(t, removed.CanUndo, "a never-live card has nothing to undo")
	require.Equal(t, applied.Revision+1, removed.Revision)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)
	refusedOperations(t, store, author, applied.Pending.Operation, "handle")
	_, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore", ID: board.ID, BaseSelection: removed.Revision,
	})
	require.ErrorIs(t, err, ErrDraftNotFound)
}

func TestCardRemoveKeepsRemovedIDForAutoApplyFence(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	_, _, _ = publishCard(t, store, drafts, author, "chat-status", "Status", []byte("module-status"), 0)
	candidate := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	candidate.AutoApply = true
	drafts.mu.Lock()
	drafts.items[cardDraftKey{
		author.UserID, author.Synthetic, author.WorkspaceID, candidate.ID, candidate.Revision, candidate.Digest,
	}] = candidate
	drafts.mu.Unlock()

	applied, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "auto-apply", ID: candidate.ID, Draft: candidate.Revision,
		Digest: candidate.Digest, AutoApply: true,
	})
	require.NoError(t, err)
	removed := removeCard(t, store, author, "remove-pending", candidate.ID, applied.Revision)
	var view CardView
	for _, candidateView := range append(append([]CardView{}, removed.Cards...), removed.Leftovers...) {
		if candidateView.ID == candidate.ID {
			view = candidateView
			break
		}
	}
	require.Equal(t, candidate.ID, view.ID)
	require.True(t, view.Removed)
	require.False(t, view.CanUndo)
	require.NotNil(t, view.Last)
	require.Equal(t, CardStatusRemoved, view.Last.Status)
	journal, err := store.load(author)
	require.NoError(t, err)
	index := journal.findEntryByID(candidate.ID)
	require.NotEqual(t, -1, index)
	require.Equal(t, candidate.ID, journal.entries[index].ID)

	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "stale-auto-apply", ID: candidate.ID, Draft: candidate.Revision,
		Digest: candidate.Digest, BaseSelection: 0, AutoApply: true,
	})
	require.ErrorIs(t, err, ErrDraftConflict, "a removed card must not be treated as a new card")
}

func TestCardRemoveStillAllowsExplicitDraftOnlyApply(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.add(author, "chat-board", 1, "Board", []byte("module-board"))
	candidate.DraftOnly = true
	drafts.mu.Lock()
	drafts.items[cardDraftKey{
		author.UserID, author.Synthetic, author.WorkspaceID, candidate.ID, candidate.Revision, candidate.Digest,
	}] = candidate
	drafts.mu.Unlock()

	applied, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "private-apply", ID: candidate.ID, Draft: candidate.Revision, Digest: candidate.Digest,
	})
	require.NoError(t, err)
	removed := removeCard(t, store, author, "remove-pending", candidate.ID, applied.Revision)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)

	restored, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "explicit-republish", ID: candidate.ID, Draft: candidate.Revision, Digest: candidate.Digest,
		BaseSelection: 0,
	})
	require.NoError(t, err)
	require.NotNil(t, restored.Pending, "an explicit manual draft apply can publish after a removal")
}

func TestCardRemoveDropsLiveApprovalWaitAndClaimedApply(t *testing.T) {
	t.Run("approval wait", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		first, _, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
		board := drafts.addTasks(author, "chat-a", 2, []byte("module-board"))
		applied := applyCard(t, store, author, "apply-board", board.ID, 2, board.Digest, first.Revision)
		require.True(t, applied.Pending.NeedsApproval)
		removed := removeCard(t, store, author, "remove-1", "chat-a", first.Revision)
		require.Nil(t, removed.Card)
		require.True(t, removed.CanUndo)
		require.Nil(t, removed.Pending)
		refusedOperations(t, store, author, applied.Pending.Operation, "handle")
	})

	t.Run("claimed apply", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		first, _, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
		next := drafts.add(author, "chat-a", 2, "B", []byte("module-b"))
		applied := applyCard(t, store, author, "apply-b", next.ID, 2, next.Digest, first.Revision)
		claim, err := store.Claim(context.Background(), author, "browser", applied.Pending.Operation)
		require.NoError(t, err)
		removed := removeCard(t, store, author, "remove-1", "chat-a", first.Revision)
		require.Nil(t, removed.Card)
		require.True(t, removed.CanUndo)
		require.Nil(t, removed.Pending)
		refusedOperations(t, store, author, claim.Operation, claim.Handle)
		state, err := store.State(author)
		require.NoError(t, err)
		require.Equal(t, removed, state)
	})
}

func TestCardRemoveDropsClaimedRollback(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	candidateB := drafts.add(author, candidateA.ID, 2, "B", []byte("module-b"))
	applied := applyCard(t, store, author, "apply-b", candidateB.ID, 2, candidateB.Digest, first.Revision)
	claimB, entryB := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	require.Equal(t, candidateB.Module, entryB)
	second, err := store.Confirm(context.Background(), author, "sess-1", claimB.Operation, claimB.Handle)
	require.NoError(t, err)
	undo, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-1", ID: candidateB.ID, BaseSelection: second.Revision,
	})
	require.NoError(t, err)
	claim, err := store.Claim(context.Background(), author, "browser", undo.Pending.Operation)
	require.NoError(t, err)
	removed := removeCard(t, store, author, "remove-1", candidateB.ID, second.Revision)
	require.Nil(t, removed.Card)
	require.True(t, removed.CanUndo)
	require.Nil(t, removed.Pending)
	refusedOperations(t, store, author, claim.Operation, claim.Handle)

	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-1", ID: candidateB.ID, BaseSelection: removed.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending)
	require.Equal(t, candidateB.Digest, restore.Pending.Target.Digest)
	claim, entry := claimAndEnter(t, store, author, "browser", restore.Pending.Operation)
	require.Equal(t, candidateB.Module, entry)
	restored, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Equal(t, candidateB.Digest, restored.Card.Digest)
	require.True(t, restored.CanUndo)
}

func TestCardRemoveDropsClaimedFirstApply(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.add(author, "chat-a", 1, "A", []byte("module-a"))
	applied := applyCard(t, store, author, "apply-1", candidate.ID, 1, candidate.Digest, 0)
	claim, err := store.Claim(context.Background(), author, "browser", applied.Pending.Operation)
	require.NoError(t, err)
	removed := removeCard(t, store, author, "remove-1", candidate.ID, applied.Revision)
	require.Nil(t, removed.Card)
	require.False(t, removed.CanUndo)
	require.Nil(t, removed.Pending)
	require.Equal(t, applied.Revision+1, removed.Revision)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)
	refusedOperations(t, store, author, claim.Operation, claim.Handle)
	_, err = store.Module(author, candidate.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound)
	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "restore", ID: candidate.ID, BaseSelection: removed.Revision,
	})
	require.ErrorIs(t, err, ErrDraftNotFound)
}

func TestCardRemoveDropsNeverLiveApproval(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-1", board.ID, 1, board.Digest, 0)
	_, err := store.Allow(context.Background(), author, applied.Pending.Operation)
	require.NoError(t, err)
	removed := removeCard(t, store, author, "remove-1", board.ID, applied.Revision)
	require.False(t, removed.CanUndo)
	again := applyCard(t, store, author, "apply-2", board.ID, 1, board.Digest, removed.Revision)
	require.True(t, again.Pending.NeedsApproval, "deleted card consent is gone with the card")
}

func TestCardRemoveAfterSecondHuman(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidate, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	solo, joined := true, false
	store.solo = func(context.Context) (bool, bool, error) { return solo, joined, nil }
	solo, joined = false, true
	removed := removeCard(t, store, author, "remove-1", candidate.ID, first.Revision)
	require.Nil(t, removed.Card)
	require.True(t, removed.CanUndo)
	require.NoFileExists(t, store.dir+"/shared")

	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-1", ID: candidate.ID, BaseSelection: removed.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending, "restore still waits for a browser trial")
	require.Nil(t, restore.Card)
	claim, entry := claimAndEnter(t, store, author, "browser", restore.Pending.Operation)
	require.Equal(t, candidate.Module, entry)
	restored, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Equal(t, candidate.Digest, restored.Card.Digest)

	next := drafts.add(author, "chat-b", 1, "B", []byte("module-b"))
	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-b", ID: next.ID, Draft: 1, Digest: next.Digest, BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrAuthoringDenied, "apply stays refused after a second person joins")
}

func TestCardRemoveRestoreKeepsApproval(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-1", board.ID, 1, board.Digest, 0)
	live := allowAndPublish(t, store, author, applied.Pending.Operation)
	removed := removeCard(t, store, author, "remove-1", board.ID, live.Revision)
	require.True(t, removed.CanUndo)
	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-1", ID: board.ID, BaseSelection: removed.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending)
	require.False(t, restore.Pending.NeedsApproval, "an approved version returns without asking again")
	claim, entry := claimAndEnter(t, store, author, "browser", restore.Pending.Operation)
	require.Equal(t, board.Module, entry)
	restored, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Equal(t, board.Digest, restored.Card.Digest)
	require.True(t, store.Reads(author, board.ID, cardDataTasks))
}

func TestCardRemoveThenApplyDiscardsRemoved(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	removed := removeCard(t, store, author, "remove-1", candidateA.ID, first.Revision)
	require.True(t, removed.CanUndo)

	next := drafts.add(author, "chat-b", 1, "B", []byte("module-b"))
	applied := applyCard(t, store, author, "apply-b", next.ID, 1, next.Digest, 0)
	claim, entry := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	require.Equal(t, next.Module, entry)
	live, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, live.Card)
	require.Equal(t, next.Digest, live.Card.Digest)
	require.True(t, live.CanUndo)
	_, err = store.Module(author, candidateA.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound, "the removed card bytes are gone")
	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-b", ID: next.ID, BaseSelection: live.Revision,
	})
	require.NoError(t, err)
	withoutCard, err := store.State(author)
	require.NoError(t, err)
	require.Nil(t, withoutCard.Card, "undo on the new first card removes it instead of restoring A")
	require.True(t, withoutCard.CanUndo, "the removed A card can still be restored")
	removedA, ok := cardByID(withoutCard, candidateA.ID)
	require.True(t, ok)
	require.True(t, removedA.Removed)
}

func TestCardRemoveKeptWhenNewApplyFails(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	removed := removeCard(t, store, author, "remove-1", candidateA.ID, first.Revision)
	require.True(t, removed.CanUndo)
	next := drafts.add(author, "chat-b", 1, "B", []byte("module-b"))
	applied := applyCard(t, store, author, "apply-b", next.ID, 1, next.Digest, 0)
	claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	failed, err := store.Fail(author, "browser", claim.Operation, claim.Handle, "start")
	require.NoError(t, err)
	require.Nil(t, failed.Pending)
	require.Nil(t, failed.Card)
	require.True(t, failed.CanUndo)
	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-a", ID: candidateA.ID, BaseSelection: failed.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending)
	require.Equal(t, candidateA.Digest, restore.Pending.Target.Digest)
}

func TestCardRemoveSequenceMovesOnlyForAgent(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	agent := Author{UserID: "user-a", WorkspaceID: "ws-1", TaskID: "task-1", SessionID: "chat-session"}
	browser := Author{UserID: "user-a", WorkspaceID: "ws-1", TaskID: "task-1"}
	first, candidate, _ := publishCard(t, store, drafts, browser, "chat-a", "A", []byte("module-a"), 0)
	record, err := store.load(browser)
	require.NoError(t, err)
	require.Zero(t, record.sequence)
	require.Zero(t, record.changed)
	require.Empty(t, record.session)

	browserRemoved := removeCard(t, store, agent, "remove-browser", candidate.ID, first.Revision)
	record, err = store.load(browser)
	require.NoError(t, err)
	require.Equal(t, uint64(1), record.sequence)
	require.Equal(t, uint64(1), record.changed)
	require.Equal(t, "chat-session", record.session, "agent remove records the chat")

	restore, err := store.Rollback(browser, CardRollbackRequest{
		RequestID: "restore-1", ID: candidate.ID, BaseSelection: browserRemoved.Revision,
	})
	require.NoError(t, err)
	claim, _ := claimAndEnter(t, store, browser, "browser", restore.Pending.Operation)
	restored, err := store.Confirm(context.Background(), browser, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	removeCard(t, store, browser, "remove-browser-2", candidate.ID, restored.Revision)
	record, err = store.load(browser)
	require.NoError(t, err)
	require.Equal(t, uint64(1), record.sequence, "browser remove does not move sequence")
	require.Equal(t, uint64(1), record.changed)
	require.Equal(t, "chat-session", record.session)
}

func TestCardRollbackRemoveFirstIsReversible(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidate, _ := publishCard(t, store, drafts, author, "chat-a", "Quick notes", []byte("module-a"), 0)

	removed, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-first", ID: candidate.ID, BaseSelection: first.Revision,
		RemoveFirst: true,
	})
	require.NoError(t, err)
	require.Nil(t, removed.Card)
	require.True(t, removed.CanUndo)
	require.NotNil(t, removed.Last)
	require.Equal(t, CardKindRemove, removed.Last.Kind)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)

	// Replaying the same request id is idempotent.
	replayed, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-first", ID: candidate.ID, BaseSelection: first.Revision,
		RemoveFirst: true,
	})
	require.NoError(t, err)
	require.Equal(t, removed, replayed)

	// Undoing again restores the removed card.
	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-first", ID: candidate.ID, BaseSelection: removed.Revision,
		RemoveFirst: true,
	})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending)
	require.Equal(t, candidate.Digest, restore.Pending.Target.Digest)
	claim, _ := claimAndEnter(t, store, author, "browser", restore.Pending.Operation)
	restored, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, restored.Card)
	require.Equal(t, candidate.Digest, restored.Card.Digest)
	require.False(t, restored.CanUndo)
}
