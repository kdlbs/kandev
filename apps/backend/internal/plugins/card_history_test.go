package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func publishCardVersion(
	t *testing.T, store *CardStore, drafts *fakeCardDrafts, author Author,
	id string, rev int64, title string, module []byte, base uint64,
) (CardState, DraftCandidate) {
	t.Helper()
	cand := drafts.add(author, id, rev, title, module)
	applied := applyCard(t, store, author, fmt.Sprintf("apply-%s-%d", id, rev), id, rev, cand.Digest, base)
	require.NotNil(t, applied.Pending)
	claim, _ := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	state, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	return state, cand
}

func undoAndConfirm(t *testing.T, store *CardStore, author Author, reqID, id string, base uint64) CardState {
	t.Helper()
	pending, err := store.Rollback(author, CardRollbackRequest{
		RequestID: reqID, ID: id, BaseSelection: base,
	})
	require.NoError(t, err)
	require.NotNil(t, pending.Pending)
	claim, _ := claimAndEnter(t, store, author, "sess-1", pending.Pending.Operation)
	state, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	return state
}

func TestCardHistoryKeepsFiveVersionsAndPrunesOldest(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	owner := cardOwnerOf(author)

	const id = "chat-hist"
	var cands [8]DraftCandidate
	var state CardState
	for v := 1; v <= 7; v++ {
		state, cands[v] = publishCardVersion(
			t, store, drafts, author, id, int64(v),
			fmt.Sprintf("V%d", v), []byte(fmt.Sprintf("module-v%d", v)), state.Revision,
		)
		require.True(t, state.CanUndo)
		require.Equal(t, cands[v].Digest, state.Card.Digest)
	}

	// History holds v2..v6 (5 entries); v1 is evicted and its .mod file is pruned.
	_, err := os.Stat(store.modulePath(owner, cands[1].Digest))
	require.True(t, os.IsNotExist(err), "oldest evicted module should be pruned")
	for v := 2; v <= 7; v++ {
		_, err := os.Stat(store.modulePath(owner, cands[v].Digest))
		require.NoError(t, err, "pinned module v%d must stay on disk", v)
	}

	// Step back through all 5 previous versions: v6, v5, v4, v3, v2.
	for step, expectV := 1, 6; expectV >= 2; step, expectV = step+1, expectV-1 {
		state = undoAndConfirm(t, store, author, fmt.Sprintf("undo-%d", step), id, state.Revision)
		require.Equal(t, cands[expectV].Digest, state.Card.Digest)
		require.Equal(t, fmt.Sprintf("V%d", expectV), state.Card.Title)
		require.Equal(t, CardStatusRestored, state.Last.Status)
		if expectV > 2 {
			require.True(t, state.CanUndo, "expected another undo step after restoring v%d", expectV)
		} else {
			require.False(t, state.CanUndo, "expected no more undo steps after restoring oldest kept v2")
		}
	}

	// One more undo attempt must be refused.
	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-extra", ID: id, BaseSelection: state.Revision,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
}

func TestCardHistoryBackwardCompatibleWithLegacyPreviousOnly(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	owner := cardOwnerOf(author)

	const id = "chat-legacy"
	v1 := drafts.add(author, id, 1, "V1", []byte("module-legacy-v1"))
	v2 := drafts.add(author, id, 2, "V2", []byte("module-legacy-v2"))
	require.NoError(t, store.pinModule(owner, v1.Digest, v1.Module))
	require.NoError(t, store.pinModule(owner, v2.Digest, v2.Module))

	// Write a pre-history v2 journal with only Previous (no History field).
	legacy := cardJournal{
		Version:  cardJournalVersion,
		Owner:    owner,
		Sequence: 1,
		Cards: []cardEntry{{
			ID:       id,
			Current:  &CardVersion{DraftID: id, DraftRevision: 2, Title: "V2", Digest: v2.Digest},
			Previous: &CardVersion{DraftID: id, DraftRevision: 1, Title: "V1", Digest: v1.Digest},
			CanUndo:  true,
			Revision: 2,
		}},
		Approvals: []cardApproval{},
		Receipts:  []cardReceipt{},
	}
	data, err := json.Marshal(legacy)
	require.NoError(t, err)
	require.NoError(t, store.writeJournal(store.cardDir(owner), store.journalPath(owner), data))

	// Applying v3 preserves legacy Previous (v1) underneath v2.
	state, v3 := publishCardVersion(t, store, drafts, author, id, 3, "V3", []byte("module-legacy-v3"), 2)
	require.Equal(t, v3.Digest, state.Card.Digest)
	require.True(t, state.CanUndo)

	// Undo to v2.
	state = undoAndConfirm(t, store, author, "undo-1", id, state.Revision)
	require.Equal(t, v2.Digest, state.Card.Digest)
	require.True(t, state.CanUndo)

	// Undo to legacy v1.
	state = undoAndConfirm(t, store, author, "undo-2", id, state.Revision)
	require.Equal(t, v1.Digest, state.Card.Digest)
	require.False(t, state.CanUndo)
}

func TestCardHistoryRemovePreservesEarlierUndoAndDoesNotWidenAbilitiesOrData(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)

	const id = "chat-perm"
	v1 := drafts.addWithData(author, id, 1, "Plain", "", []byte("module-plain"))
	v2 := drafts.addWithData(author, id, 2, "Tasks", cardDataTasks, []byte("module-tasks"))
	v3 := drafts.addWithData(author, id, 3, "Write", cardDataTasks+" "+cardDataTasksWrite, []byte("module-write"))

	applied := applyCard(t, store, author, "apply-1", id, 1, v1.Digest, 0)
	claim, _ := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	state, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)

	applied = applyCard(t, store, author, "apply-2", id, 2, v2.Digest, state.Revision)
	state = allowAndPublish(t, store, author, applied.Pending.Operation)
	require.True(t, store.Reads(author, id, cardDataTasks))
	require.False(t, store.Reads(author, id, cardDataTasksWrite))

	applied = applyCard(t, store, author, "apply-3", id, 3, v3.Digest, state.Revision)
	state = allowAndPublish(t, store, author, applied.Pending.Operation)
	require.True(t, store.Reads(author, id, cardDataTasksWrite))

	// Save data while on v3; undoing must keep saved data untouched.
	state, err = store.SaveData(author, CardDataRequest{
		ID: id, Key: "count", Value: json.RawMessage(`42`),
		BaseRevision: 0, Selection: state.Revision, Changed: state.Cards[0].Changed,
		Digest: v3.Digest, RequestID: "save-count-1",
	})
	require.NoError(t, err)

	// Remove v3, then Undo to restore v3, then v2, then v1.
	state, err = store.Remove(author, CardRemoveRequest{RequestID: "rm-1", ID: id, BaseSelection: state.Revision})
	require.NoError(t, err)
	require.True(t, state.CanUndo)

	state = undoAndConfirm(t, store, author, "undo-rm", id, state.Revision)
	require.Equal(t, v3.Digest, state.Card.Digest)
	require.True(t, state.CanUndo)
	require.True(t, store.Reads(author, id, cardDataTasksWrite))
	require.Equal(t, json.RawMessage(`42`), state.Cards[0].Saved["count"])

	state = undoAndConfirm(t, store, author, "undo-v2", id, state.Revision)
	require.Equal(t, v2.Digest, state.Card.Digest)
	require.True(t, state.CanUndo)
	require.True(t, store.Reads(author, id, cardDataTasks))
	require.False(t, store.Reads(author, id, cardDataTasksWrite), "restored v2 must not keep v3 write ability")
	require.Equal(t, json.RawMessage(`42`), state.Cards[0].Saved["count"])

	state = undoAndConfirm(t, store, author, "undo-v1", id, state.Revision)
	require.Equal(t, v1.Digest, state.Card.Digest)
	require.False(t, state.CanUndo)
	require.False(t, store.Reads(author, id, cardDataTasks), "restored v1 must not keep v2 tasks ability")
	require.Equal(t, json.RawMessage(`42`), state.Cards[0].Saved["count"])
}

func TestCardHistoryRollbackRequiresApprovalForUnapprovedChatSendVersion(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)

	const id = "chat-send-hist"
	v1 := drafts.addWithData(author, id, 1, "Send1", cardDataChatSend, []byte("module-send-1"))
	v2 := drafts.addWithData(author, id, 2, "Send2", cardDataChatSend, []byte("module-send-2"))

	applied := applyCard(t, store, author, "apply-send-1", id, 1, v1.Digest, 0)
	state := allowAndPublish(t, store, author, applied.Pending.Operation)
	require.True(t, store.Reads(author, id, cardDataChatSend))

	applied = applyCard(t, store, author, "apply-send-2", id, 2, v2.Digest, state.Revision)
	state = allowAndPublish(t, store, author, applied.Pending.Operation)

	// Drop only v1's digest-pinned approval; v2 remains approved.
	store.mu.Lock()
	rec, err := store.load(author)
	require.NoError(t, err)
	filtered := rec.Approvals[:0]
	for _, a := range rec.Approvals {
		if a.Digest != v1.Digest {
			filtered = append(filtered, a)
		}
	}
	rec.Approvals = filtered
	require.NoError(t, store.save(rec))
	store.mu.Unlock()

	pending, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-send-1", ID: id, BaseSelection: state.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, pending.Pending)
	require.True(t, pending.Pending.NeedsApproval, "restoring unapproved chat.send digest must require approval")

	_, err = store.Claim(context.Background(), author, "sess-1", pending.Pending.Operation)
	require.ErrorIs(t, err, ErrDraftConflict)
}

func TestCardHistoryFirstVersionStillRequiresRemovalConfirmation(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)

	state, _ := publishCardVersion(t, store, drafts, author, "chat-first", 1, "First", []byte("module-first"), 0)
	_, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-confirm", ID: "chat-first", BaseSelection: state.Revision,
		RequireRemovalConfirmation: true,
	})
	var confirmErr *CardUndoWouldRemoveError
	require.ErrorAs(t, err, &confirmErr)
	require.Equal(t, "First", confirmErr.Title)
}
