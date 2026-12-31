package plugins

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func cardByID(state CardState, id string) (CardView, bool) {
	for _, card := range state.Cards {
		if card.ID == id {
			return card, true
		}
	}
	return CardView{}, false
}

func publishAtLimit(t *testing.T, store *CardStore, drafts *fakeCardDrafts, author Author, count int) []DraftCandidate {
	t.Helper()
	out := make([]DraftCandidate, 0, count)
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("chat-%02d", i)
		candidate := drafts.add(author, id, 1, fmt.Sprintf("Card %d", i), []byte("module-"+id))
		applied := applyCard(t, store, author, "apply-"+id, id, 1, candidate.Digest, 0)
		claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
		_, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
		require.NoError(t, err)
		out = append(out, candidate)
	}
	return out
}

func TestCardMultiLimitAndEditExisting(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidates := publishAtLimit(t, store, drafts, author, 6)
	state, err := store.State(author)
	require.NoError(t, err)
	require.Len(t, state.Cards, 6)
	require.Equal(t, candidates[0].ID, state.Cards[0].ID)

	seventh := drafts.add(author, "chat-07", 1, "Card 7", []byte("module-07"))
	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-07", ID: seventh.ID, Draft: 1, Digest: seventh.Digest, BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Equal(t, cardLimitMessage, err.Error())

	edit := drafts.add(author, candidates[0].ID, 2, "Card 0 edited", []byte("module-0-v2"))
	applied := applyCard(t, store, author, "edit-0", edit.ID, 2, edit.Digest, state.Cards[0].Revision)
	claim, entry := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	require.Equal(t, edit.Module, entry)
	confirmed, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Len(t, confirmed.Cards, 6)
	edited, ok := cardByID(confirmed, candidates[0].ID)
	require.True(t, ok)
	require.Equal(t, "Card 0 edited", edited.Title)
	require.True(t, edited.CanUndo)
}

func TestCardMultiRemoveFreesLimitAndRestoreHonorsIt(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidates := publishAtLimit(t, store, drafts, author, 6)
	state, err := store.State(author)
	require.NoError(t, err)
	removed := removeCard(t, store, author, "remove-3", candidates[3].ID, state.Cards[3].Revision)
	require.True(t, removed.CanUndo)
	removedView, ok := cardByID(removed, candidates[3].ID)
	require.True(t, ok)
	require.True(t, removedView.Removed)

	extra := drafts.add(author, "chat-07", 1, "Card 7", []byte("module-07"))
	applied := applyCard(t, store, author, "apply-07", extra.ID, 1, extra.Digest, 0)
	claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	live, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, live)
	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-3", ID: candidates[3].ID, BaseSelection: removedView.Revision,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Equal(t, cardLimitMessage, err.Error())
}

func TestCardMultiApplyAfterRemoveKeepsRemovedAndPosition(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	removed := removeCard(t, store, author, "remove-a", candidateA.ID, first.Revision)
	require.True(t, removed.CanUndo)
	candidateB := drafts.add(author, "chat-b", 1, "B", []byte("module-b"))
	applied := applyCard(t, store, author, "apply-b", candidateB.ID, 1, candidateB.Digest, 0)
	claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	live, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Len(t, live.Cards, 2)
	require.Equal(t, candidateA.ID, live.Cards[0].ID)
	require.Equal(t, candidateB.ID, live.Cards[1].ID)
	removedA, _ := cardByID(live, candidateA.ID)
	restore, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "restore-a", ID: candidateA.ID, BaseSelection: removedA.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, restore.Pending)
	claim, entry := claimAndEnter(t, store, author, "browser", restore.Pending.Operation)
	require.Equal(t, candidateA.Module, entry)
	restored, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.Len(t, restored.Cards, 2)
	require.Equal(t, candidateA.ID, restored.Cards[0].ID)
	require.Equal(t, candidateB.ID, restored.Cards[1].ID)
}

func TestCardMultiRemovedLimitDropsOldest(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first := drafts.add(author, "chat-00", 1, "Oldest", []byte("module-oldest"))
	applied := applyCard(t, store, author, "apply-00", first.ID, 1, first.Digest, 0)
	claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
	live, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	removeCard(t, store, author, "remove-00", first.ID, live.Revision)

	for i := 1; i <= 6; i++ {
		id := fmt.Sprintf("chat-%02d", i)
		candidate := drafts.add(author, id, 1, fmt.Sprintf("R %d", i), []byte("module-"+id))
		applied := applyCard(t, store, author, "apply-"+id, id, 1, candidate.Digest, 0)
		claim, _ := claimAndEnter(t, store, author, "browser", applied.Pending.Operation)
		confirmed, err := store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
		require.NoError(t, err)
		view, _ := cardByID(confirmed, id)
		removeCard(t, store, author, "remove-"+id, id, view.Revision)
	}
	state, err := store.State(author)
	require.NoError(t, err)
	_, ok := cardByID(state, first.ID)
	require.False(t, ok, "oldest removed card is dropped")
	_, err = store.Module(author, first.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound)
	removed := 0
	for _, card := range state.Cards {
		if card.Removed {
			removed++
		}
	}
	require.Equal(t, 6, removed)
}

func TestCardMultiReadsAndModuleCoverEveryCard(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	a := drafts.addTasks(author, "chat-board-a", 1, []byte("module-board-a"))
	applied := applyCard(t, store, author, "apply-a", a.ID, 1, a.Digest, 0)
	allowAndPublish(t, store, author, applied.Pending.Operation)
	b := drafts.addTasks(author, "chat-board-b", 1, []byte("module-board-b"))
	applied = applyCard(t, store, author, "apply-b", b.ID, 1, b.Digest, 0)
	state := allowAndPublish(t, store, author, applied.Pending.Operation)
	require.Len(t, state.Cards, 2)
	for _, candidate := range []DraftCandidate{a, b} {
		require.True(t, store.Serves(author, candidate.ID))
		require.True(t, store.Reads(author, candidate.ID, cardDataTasks))
		module, err := store.Module(author, candidate.Digest)
		require.NoError(t, err)
		require.Equal(t, candidate.Module, module)
	}
}
