package plugins

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCardLeftoverDeclinedListedOnlyToAgent(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-board", board.ID, 1, board.Digest, 0)
	declined, err := store.Decline(author, applied.Pending.Operation)
	require.NoError(t, err)
	require.Empty(t, declined.Cards)
	require.Len(t, declined.Leftovers, 1)
	left := declined.Leftovers[0]
	require.Equal(t, board.ID, left.ID)
	require.Equal(t, "Board", left.Title)
	require.NotNil(t, left.Last)
	require.Equal(t, CardStatusDeclined, left.Last.Status)
	raw, err := json.Marshal(declined)
	require.NoError(t, err)
	require.NotContains(t, string(raw), `"leftovers"`)
	require.NotContains(t, string(raw), `"chat-board"`)
	reloaded := NewCardStore(dir, drafts, soloResult(true, false), nil)
	reloadedState, err := reloaded.State(author)
	require.NoError(t, err)
	require.Empty(t, reloadedState.Cards)
	require.Len(t, reloadedState.Leftovers, 1)
	require.Equal(t, board.ID, reloadedState.Leftovers[0].ID)
	_, err = os.Stat(store.modulePath(cardOwnerOf(author), board.Digest))
	require.ErrorIs(t, err, os.ErrNotExist)

	// Re-applying the same draft id with baseSelection 0 reuses the leftover.
	again := applyCard(t, store, author, "apply-board-2", board.ID, 1, board.Digest, 0)
	require.Len(t, again.Cards, 1)
	require.Equal(t, board.ID, again.Cards[0].ID)
	require.True(t, again.Pending.NeedsApproval)
	declinedAgain, err := store.Decline(author, again.Pending.Operation)
	require.NoError(t, err)
	require.Len(t, declinedAgain.Leftovers, 1)
	rev := declinedAgain.Leftovers[0].Revision
	// Re-applying with the listed revision also reuses the leftover.
	listed := applyCard(t, store, author, "apply-board-3", board.ID, 1, board.Digest, rev)
	require.Len(t, listed.Cards, 1)
	require.Equal(t, board.ID, listed.Cards[0].ID)
}

func TestCardLeftoverRetryWithOtherLiveCardKeepsRevision(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	_, live, _ := publishCard(t, store, drafts, author, "chat-live", "Live", []byte("module-live"), 0)

	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	first := applyCard(t, store, author, "apply-board", board.ID, 1, board.Digest, 0)
	declined, err := store.Decline(author, first.Pending.Operation)
	require.NoError(t, err)
	require.Len(t, declined.Cards, 1)
	require.Len(t, declined.Leftovers, 1)
	leftRevision := declined.Leftovers[0].Revision

	reloaded := NewCardStore(dir, drafts, soloResult(true, false), nil)
	beforeRetry, err := reloaded.State(author)
	require.NoError(t, err)
	require.Len(t, beforeRetry.Cards, 1)
	require.Equal(t, live.ID, beforeRetry.Cards[0].ID)
	require.Len(t, beforeRetry.Leftovers, 1)
	require.Equal(t, leftRevision, beforeRetry.Leftovers[0].Revision)

	retried := applyCard(t, reloaded, author, "apply-board-again", board.ID, 1, board.Digest, leftRevision)
	require.Len(t, retried.Cards, 2)
	require.Empty(t, retried.Leftovers)
	boardView, ok := cardByID(retried, board.ID)
	require.True(t, ok)
	require.NotNil(t, boardView.Pending)
	require.Equal(t, leftRevision, boardView.Revision)

	declinedAgain, err := reloaded.Decline(author, retried.Pending.Operation)
	require.NoError(t, err)
	require.Len(t, declinedAgain.Cards, 1)
	require.Equal(t, live.ID, declinedAgain.Cards[0].ID)
	require.Len(t, declinedAgain.Leftovers, 1)
	require.Equal(t, leftRevision, declinedAgain.Leftovers[0].Revision)
}

func TestCardLeftoverExpiredKeepsTitleAndStatusAfterReload(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	now := time.Now()
	store.now = func() time.Time { return now }
	candidate := drafts.add(author, "chat-expired", 1, "Expired card", []byte("module-expired"))
	applied := applyCard(t, store, author, "apply-expired", candidate.ID, 1, candidate.Digest, 0)
	_, err := store.Claim(context.Background(), author, "browser", applied.Pending.Operation)
	require.NoError(t, err)
	now = now.Add(cardTrialTTL)

	expired, err := store.State(author)
	require.NoError(t, err)
	require.Empty(t, expired.Cards)
	require.Len(t, expired.Leftovers, 1)
	require.Equal(t, candidate.ID, expired.Leftovers[0].ID)
	require.Equal(t, candidate.Title, expired.Leftovers[0].Title)
	require.Equal(t, CardStatusExpired, expired.Leftovers[0].Last.Status)

	reloaded := NewCardStore(dir, drafts, soloResult(true, false), nil)
	reloaded.now = store.now
	afterReload, err := reloaded.State(author)
	require.NoError(t, err)
	require.Empty(t, afterReload.Cards)
	require.Len(t, afterReload.Leftovers, 1)
	require.Equal(t, candidate.ID, afterReload.Leftovers[0].ID)
	require.Equal(t, candidate.Title, afterReload.Leftovers[0].Title)
	require.Equal(t, CardStatusExpired, afterReload.Leftovers[0].Last.Status)
}

func TestCardLeftoversDoNotCountAgainstLiveLimit(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	publishAtLimit(t, store, drafts, author, 5)

	failed := drafts.add(author, "chat-failed", 1, "Failed", []byte("module-failed"))
	apply := applyCard(t, store, author, "apply-failed", failed.ID, 1, failed.Digest, 0)
	claim, _ := claimAndEnter(t, store, author, "browser", apply.Pending.Operation)
	_, err := store.Fail(author, "browser", claim.Operation, claim.Handle, "load")
	require.NoError(t, err)

	sixth := drafts.add(author, "chat-sixth", 1, "Sixth", []byte("module-sixth"))
	state := applyCard(t, store, author, "apply-sixth", sixth.ID, 1, sixth.Digest, 0)
	require.Len(t, state.Cards, 6)
	require.Len(t, state.Leftovers, 1)
	require.Equal(t, failed.ID, state.Leftovers[0].ID)
}

func TestCardLeftoverLimitDropsOldestAndApprovals(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	// Oldest leftover carries an approval, then fails after a claimed trial.
	oldest := drafts.addTasks(author, "chat-old", 1, []byte("module-old"))
	oldApply := applyCard(t, store, author, "apply-old", oldest.ID, 1, oldest.Digest, 0)
	_, err := store.Allow(context.Background(), author, oldApply.Pending.Operation)
	require.NoError(t, err)
	claim, _ := claimAndEnter(t, store, author, "sess-1", oldApply.Pending.Operation)
	failed, err := store.Fail(author, "sess-1", claim.Operation, claim.Handle, "load")
	require.NoError(t, err)
	require.Len(t, failed.Leftovers, 1)
	for _, id := range []string{"chat-2", "chat-3", "chat-4"} {
		candidate := drafts.add(author, id, 1, "Card "+id, []byte("module-"+id))
		applied := applyCard(t, store, author, "apply-"+id, id, 1, candidate.Digest, 0)
		claim, _ := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
		_, err = store.Fail(author, "sess-1", claim.Operation, claim.Handle, "load")
		require.NoError(t, err)
	}
	state, err := store.State(author)
	require.NoError(t, err)
	require.Len(t, state.Leftovers, 3)
	for _, view := range state.Leftovers {
		require.NotEqual(t, oldest.ID, view.ID)
		require.Equal(t, "Card "+view.ID, view.Title)
		require.Equal(t, CardStatusFailed, view.Last.Status)
	}
	store.mu.Lock()
	record, err := store.load(author)
	require.NoError(t, err)
	for _, approval := range record.Approvals {
		require.NotEqual(t, oldest.ID, approval.DraftID)
	}
	store.mu.Unlock()
}

func TestCardLeftoverLimitUsesMostRecentResultTime(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	decline := func(id string, revision int64) {
		t.Helper()
		candidate := drafts.addTasks(author, id, revision, []byte("module-"+id))
		suffix := "-first"
		if revision > 1 {
			suffix = "-again"
		}
		applied := applyCard(t, store, author, "apply-"+id+suffix, id, revision, candidate.Digest, 0)
		_, err := store.Decline(author, applied.Pending.Operation)
		require.NoError(t, err)
		now = now.Add(time.Minute)
	}

	decline("card-a", 1)
	decline("card-b", 1)
	decline("card-c", 1)
	decline("card-a", 2)
	decline("card-d", 1)

	state, err := store.State(author)
	require.NoError(t, err)
	require.Len(t, state.Leftovers, 3)
	ids := make([]string, 0, len(state.Leftovers))
	for _, view := range state.Leftovers {
		ids = append(ids, view.ID)
	}
	require.ElementsMatch(t, []string{"card-a", "card-c", "card-d"}, ids)

	raw, err := json.Marshal(state)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "resultAt")
}

func TestCardJournalKeepsStoredIDsForOlderOutcomes(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	owner := cardOwnerOf(author)
	journal := cardJournal{
		Version: cardJournalVersion,
		Owner:   owner,
		Cards: []cardEntry{
			{
				ID:      "live-id",
				Current: &CardVersion{DraftID: "live-id", Title: "Live"},
				Last:    &CardOutcome{Operation: "old-live-result", Kind: CardKindApply, Status: CardStatusFailed},
			},
			{
				ID:       "removed-id",
				Previous: &CardVersion{DraftID: "removed-id", Title: "Removed"},
				CanUndo:  true,
				Last:     &CardOutcome{Operation: "old-removed-result", Kind: CardKindApply, Status: CardStatusExpired},
			},
		},
	}
	data, err := json.Marshal(journal)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(store.cardDir(owner), 0o700))
	require.NoError(t, os.WriteFile(store.journalPath(owner), data, 0o600))

	loaded, err := store.load(author)
	require.NoError(t, err)
	loaded.selectEntry(0)
	require.NoError(t, store.save(loaded))
	loaded.selectEntry(1)
	require.NoError(t, store.save(loaded))

	data, err = os.ReadFile(store.journalPath(owner))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &journal))
	require.Equal(t, "live-id", journal.Cards[0].ID)
	require.Equal(t, "removed-id", journal.Cards[1].ID)
}

func TestCardStateHidesLeftoversFromHomeAndKeepsAgentRetryRevision(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.add(author, "chat-board", 1, "Board", []byte("module-board"))
	applied := applyCard(t, store, author, "apply-board", candidate.ID, 1, candidate.Digest, 0)
	claim, _ := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	failed, err := store.Fail(author, "sess-1", claim.Operation, claim.Handle, "load")
	require.NoError(t, err)
	require.Len(t, failed.Leftovers, 1)

	// Give the never-live entry a nonzero selection revision to prove it is not
	// copied into the Home compatibility view.
	store.mu.Lock()
	record, err := store.load(author)
	require.NoError(t, err)
	record.selectEntry(0)
	record.Revision = 7
	require.NoError(t, store.save(record))
	store.mu.Unlock()

	state, err := store.State(author)
	require.NoError(t, err)
	require.NotNil(t, state.Cards)
	require.Empty(t, state.Cards)
	require.Len(t, state.Leftovers, 1)
	leftover := state.Leftovers[0]
	require.Equal(t, candidate.ID, leftover.ID)
	require.Equal(t, candidate.Title, leftover.Title)
	require.Equal(t, uint64(7), leftover.Revision)
	require.Equal(t, CardStatusFailed, leftover.Last.Status)
	require.Zero(t, state.Revision)
	require.Nil(t, state.Card)
	require.Nil(t, state.Last)
	require.Nil(t, state.Pending)
	require.False(t, state.CanUndo)

	raw, err := json.Marshal(state)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"cards":[]`)
	require.NotContains(t, string(raw), `"cards":null`)
	require.NotContains(t, string(raw), `"last"`)
	require.NotContains(t, string(raw), `"pending"`)

	// The agent retries with the leftover row's revision, not top-level Home state.
	retried := applyCard(t, store, author, "apply-board-again", candidate.ID, 1, candidate.Digest, leftover.Revision)
	require.NotNil(t, retried.Pending)
}

func TestCardApprovalDoesNotOutliveItsCard(t *testing.T) {
	t.Run("a different draft takes over the only empty entry", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		old := drafts.addTasks(author, "chat-old", 1, []byte("module-old"))
		first := applyCard(t, store, author, "apply-old", old.ID, 1, old.Digest, 0)
		_, err := store.Allow(context.Background(), author, first.Pending.Operation)
		require.NoError(t, err)
		claim, _ := claimAndEnter(t, store, author, "sess-1", first.Pending.Operation)
		failed, err := store.Fail(author, "sess-1", claim.Operation, claim.Handle, "load")
		require.NoError(t, err)
		require.Len(t, failed.Leftovers, 1)
		require.Equal(t, old.ID, failed.Leftovers[0].ID)
		store.mu.Lock()
		record, err := store.load(author)
		require.NoError(t, err)
		record.selectEntry(0)
		record.Revision = 7
		require.NoError(t, store.save(record))
		store.mu.Unlock()
		failed, err = store.State(author)
		require.NoError(t, err)

		newDraft := drafts.addTasks(author, "chat-new", 1, []byte("module-new"))
		taken := applyCard(t, store, author, "apply-new", newDraft.ID, 1, newDraft.Digest, failed.Leftovers[0].Revision)
		require.True(t, taken.Pending.NeedsApproval)
		store.mu.Lock()
		record, err = store.load(author)
		require.NoError(t, err)
		for _, approval := range record.Approvals {
			require.NotEqual(t, old.ID, approval.DraftID)
		}
		store.mu.Unlock()

		declined, err := store.Decline(author, taken.Pending.Operation)
		require.NoError(t, err)
		require.Len(t, declined.Leftovers, 1)
		retriedOld := applyCard(t, store, author, "apply-old-again", old.ID, 1, old.Digest, declined.Leftovers[0].Revision)
		require.True(t, retriedOld.Pending.NeedsApproval)
	})

	t.Run("a finally removed first card drops consent", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		candidate := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
		applied := applyCard(t, store, author, "apply-board", candidate.ID, 1, candidate.Digest, 0)
		live := allowAndPublish(t, store, author, applied.Pending.Operation)
		removed, err := store.Rollback(author, CardRollbackRequest{
			RequestID: "undo-first", ID: candidate.ID, BaseSelection: live.Revision,
		})
		require.NoError(t, err)
		require.Nil(t, removed.Card)
		store.mu.Lock()
		record, err := store.load(author)
		require.NoError(t, err)
		require.Empty(t, record.Approvals)
		store.mu.Unlock()
	})

	t.Run("a removed card retains consent for Undo", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		candidate := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
		applied := applyCard(t, store, author, "apply-board", candidate.ID, 1, candidate.Digest, 0)
		live := allowAndPublish(t, store, author, applied.Pending.Operation)
		removed := removeCard(t, store, author, "remove-board", candidate.ID, live.Revision)
		restored, err := store.Rollback(author, CardRollbackRequest{
			RequestID: "undo-remove", ID: candidate.ID, BaseSelection: removed.Revision,
		})
		require.NoError(t, err)
		require.NotNil(t, restored.Pending)
		require.False(t, restored.Pending.NeedsApproval)
	})
}

func TestCardApplySingleEntryFallbackOnlyEmpty(t *testing.T) {
	t.Run("live entry", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		first, cand, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
		other := drafts.add(author, "chat-other", 1, "Other", []byte("module-other"))
		_, err := store.Apply(context.Background(), author, CardApplyRequest{
			RequestID: "apply-other", ID: other.ID, Draft: 1, Digest: other.Digest, BaseSelection: first.Revision,
		})
		require.ErrorIs(t, err, ErrDraftConflict)
		state, err := store.State(author)
		require.NoError(t, err)
		require.Len(t, state.Cards, 1)
		require.Equal(t, cand.ID, state.Cards[0].ID)
		require.Equal(t, cand.Digest, state.Card.Digest)
	})
	t.Run("removed entry", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		first, cand, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
		removed := removeCard(t, store, author, "remove-a", cand.ID, first.Revision)
		other := drafts.add(author, "chat-other", 1, "Other", []byte("module-other"))
		_, err := store.Apply(context.Background(), author, CardApplyRequest{
			RequestID: "apply-other", ID: other.ID, Draft: 1, Digest: other.Digest, BaseSelection: removed.Revision,
		})
		require.ErrorIs(t, err, ErrDraftConflict)
		state, err := store.State(author)
		require.NoError(t, err)
		_, ok := cardByID(state, other.ID)
		require.False(t, ok)
	})
	t.Run("pending entry", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := cardTestAuthor("user-a", "ws-1", false)
		cand := drafts.add(author, "chat-a", 1, "A", []byte("module-a"))
		applyCard(t, store, author, "apply-a", cand.ID, 1, cand.Digest, 0)
		store.mu.Lock()
		record, err := store.load(author)
		require.NoError(t, err)
		record.Revision = 5
		record.flushSelected()
		require.NoError(t, store.save(record))
		store.mu.Unlock()
		other := drafts.add(author, "chat-other", 1, "Other", []byte("module-other"))
		_, err = store.Apply(context.Background(), author, CardApplyRequest{
			RequestID: "apply-other", ID: other.ID, Draft: 1, Digest: other.Digest, BaseSelection: 5,
		})
		require.ErrorIs(t, err, ErrDraftConflict)
		state, err := store.State(author)
		require.NoError(t, err)
		_, ok := cardByID(state, other.ID)
		require.False(t, ok)
	})
}

func TestCardHandlersAmbiguousEmptyID(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
	first, cand1, _ := publishCard(t, cards, drafts, author, "chat-1", "A", []byte("module-a"), 0)
	second, cand2, _ := publishCard(t, cards, drafts, author, "chat-2", "B", []byte("module-b"), 0)
	before, err := cards.State(author)
	require.NoError(t, err)
	rec := cardHandlerRequest(t, router, http.MethodPost, "undo", map[string]any{
		"workspaceId": "ws-1", "id": "", "revision": before.Revision, "requestId": "undo-empty",
	})
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	rec = cardHandlerRequest(t, router, http.MethodPost, "remove", map[string]any{
		"workspaceId": "ws-1", "id": "", "revision": before.Revision, "requestId": "remove-empty",
	})
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	after, err := cards.State(author)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.Len(t, after.Cards, 2)
	require.Equal(t, cand1.ID, after.Cards[0].ID)
	require.Equal(t, cand2.ID, after.Cards[1].ID)
	_ = first
	_ = second

	// One matching card still works with an empty id.
	oneRouter, _, oneCards, oneDrafts := newCardHandlerEnv(t, true, &synthetic)
	live, cand, _ := publishCard(t, oneCards, oneDrafts, author, "chat-one", "Only", []byte("module-only"), 0)
	rec = cardHandlerRequest(t, oneRouter, http.MethodPost, "remove", map[string]any{
		"workspaceId": "ws-1", "id": "", "revision": live.Revision, "requestId": "remove-one",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	removed := decodeCardValue[CardState](t, rec)
	require.Nil(t, removed.Card)
	rec = cardHandlerRequest(t, oneRouter, http.MethodPost, "undo", map[string]any{
		"workspaceId": "ws-1", "id": "", "revision": removed.Revision, "requestId": "undo-one",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	restoring := decodeCardValue[CardState](t, rec)
	require.NotNil(t, restoring.Pending)
	require.Equal(t, cand.Digest, restoring.Pending.Target.Digest)
}
