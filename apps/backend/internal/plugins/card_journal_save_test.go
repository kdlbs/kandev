package plugins

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type failStepPlan struct {
	step       cardSaveStep
	occurrence int
}

func failAfterStep(store *CardStore, plan failStepPlan, steps *[]cardSaveStep) {
	counts := map[cardSaveStep]int{}
	store.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		counts[step]++
		if steps != nil {
			*steps = append(*steps, step)
		}
		if step == plan.step && counts[step] == plan.occurrence {
			return errCardStorage
		}
		return nil
	}}
}

func TestCardJournalSaveOrder(t *testing.T) {
	f := copyCardJournalFixture(t, "895359d0cd1f", "live-with-undo")
	var steps []cardSaveStep
	f.store.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		steps = append(steps, step)
		return nil
	}}
	_, err := f.store.State(f.author)
	require.NoError(t, err)
	require.Equal(t, []cardSaveStep{
		cardSaveModule, cardSaveModule, cardSaveModuleDir,
		cardSaveJournalTemp, cardSaveJournalRename, cardSaveJournalDir, cardSavePrune,
	}, steps)

	candidate := f.drafts.add(f.author, "chat-3333333333333333", 1, "Fixture pending card", []byte("new module"))
	_, err = f.store.State(f.author)
	require.NoError(t, err)
	steps = nil
	applied, err := f.store.Apply(context.Background(), f.author, CardApplyRequest{
		RequestID: "order-apply", ID: candidate.ID, Draft: 1, Digest: candidate.Digest, BaseSelection: 0,
	})
	require.NoError(t, err)
	require.NotNil(t, applied.Pending)
	require.Equal(t, []cardSaveStep{
		cardSaveModule, cardSaveModuleDir,
		cardSaveJournalTemp, cardSaveJournalRename, cardSaveJournalDir, cardSavePrune,
	}, steps)
}

func TestCardJournalConversionCrashRecovery(t *testing.T) {
	const (
		build    = "895359d0cd1f"
		scenario = "pending-apply"
	)
	reference := copyCardJournalFixture(t, build, scenario)
	expected, err := reference.store.State(reference.author)
	require.NoError(t, err)
	plans := []failStepPlan{
		{cardSaveModule, 1}, {cardSaveModule, 2}, {cardSaveModule, 3}, {cardSaveModuleDir, 1},
		{cardSaveJournalTemp, 1}, {cardSaveJournalRename, 1}, {cardSaveJournalDir, 1}, {cardSavePrune, 1},
	}
	for _, plan := range plans {
		t.Run(string(plan.step)+"-"+itoa(plan.occurrence), func(t *testing.T) {
			f := copyCardJournalFixture(t, build, scenario)
			failAfterStep(f.store, plan, nil)
			_, err := f.store.State(f.author)
			require.ErrorIs(t, err, errCardStorage)
			_, statErr := os.Stat(f.store.journalPath(cardOwnerOf(f.author)))
			if plan.step == cardSaveModule || plan.step == cardSaveModuleDir || plan.step == cardSaveJournalTemp {
				require.ErrorIs(t, statErr, os.ErrNotExist)
			} else {
				require.NoError(t, statErr)
			}
			f.assertOldFilesUntouched(t)
			reload := NewCardStore(f.dir, newFakeCardDrafts(), soloResult(true, false), nil)
			reload.now = f.store.now
			reload.epoch = f.store.epoch
			got, err := reload.State(f.author)
			require.NoError(t, err)
			require.Equal(t, expected, got)
			f.assertOldFilesUntouched(t)
			f.assertConvertedModulesCopied(t)
			reference.assertOldFilesUntouched(t)
		})
	}
}

func TestCardJournalApplyCrashRecovery(t *testing.T) {
	const (
		build    = "895359d0cd1f"
		scenario = "live-with-undo"
	)
	plans := []failStepPlan{
		{cardSaveModule, 1}, {cardSaveModuleDir, 1}, {cardSaveJournalTemp, 1}, {cardSaveJournalRename, 1},
		{cardSaveJournalDir, 1}, {cardSavePrune, 1},
	}
	for _, plan := range plans {
		t.Run(string(plan.step)+"-"+itoa(plan.occurrence), func(t *testing.T) {
			f := copyCardJournalFixture(t, build, scenario)
			oldState, err := f.store.State(f.author)
			require.NoError(t, err)
			candidate := f.drafts.add(f.author, oldState.Card.DraftID, oldState.Card.DraftRevision+1, "Fixture pending card", []byte("new module"))
			failAfterStep(f.store, plan, nil)
			_, err = f.store.Apply(context.Background(), f.author, CardApplyRequest{
				RequestID: "crash-apply", ID: candidate.ID, Draft: candidate.Revision, Digest: candidate.Digest,
				BaseSelection: oldState.Revision,
			})
			require.ErrorIs(t, err, errCardStorage)
			f.assertOldFilesUntouched(t)
			reload := NewCardStore(f.dir, newFakeCardDrafts(), soloResult(true, false), nil)
			reload.now = f.store.now
			reload.epoch = f.store.epoch
			got, err := reload.State(f.author)
			require.NoError(t, err)
			if plan.step == cardSaveModule || plan.step == cardSaveModuleDir || plan.step == cardSaveJournalTemp {
				require.Equal(t, oldState, got, "failure before the rename keeps the old state")
			} else {
				require.Equal(t, oldState.Card, got.Card)
				require.Equal(t, oldState.Revision, got.Revision)
				require.True(t, got.CanUndo)
				require.NotNil(t, got.Pending)
				require.Equal(t, candidate.ID, got.Pending.Target.DraftID)
				require.Equal(t, candidate.Title, got.Pending.Target.Title)
				require.Equal(t, candidate.Digest, got.Pending.Target.Digest)
				require.Equal(t, CardStatusPending, got.Last.Status)
				require.Equal(t, got.Pending.Operation, got.Last.Operation)
			}
			f.assertOldFilesUntouched(t)
		})
	}
}

func TestCardJournalPruneRemovesOnlyUnreferencedModFiles(t *testing.T) {
	f := copyCardJournalFixture(t, "895359d0cd1f", "live-with-undo")
	_, err := f.store.State(f.author)
	require.NoError(t, err)
	owner := cardOwnerOf(f.author)
	dir := f.store.cardDir(owner)
	unreferencedMod := filepath.Join(dir, "unreferenced.mod")
	unreferencedLegacy := filepath.Join(dir, "unreferenced.js")
	tempJournal := filepath.Join(dir, ".cards-leftover")
	tempModule := filepath.Join(dir, ".mod-leftover")
	require.NoError(t, os.WriteFile(unreferencedMod, []byte("unused v2 module"), 0o600))
	require.NoError(t, os.WriteFile(unreferencedLegacy, []byte("unused legacy module"), 0o600))
	require.NoError(t, os.WriteFile(tempJournal, []byte("partial journal"), 0o600))
	require.NoError(t, os.WriteFile(tempModule, []byte("partial module"), 0o600))
	record, err := f.store.load(f.author)
	require.NoError(t, err)
	require.NoError(t, f.store.save(record))
	_, err = os.Stat(unreferencedMod)
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(tempJournal)
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(tempModule)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.FileExists(t, unreferencedLegacy)
	legacyData, err := os.ReadFile(unreferencedLegacy)
	require.NoError(t, err)
	require.Equal(t, []byte("unused legacy module"), legacyData)
	for _, digest := range referencedCardDigests(&f.legacy) {
		require.FileExists(t, f.store.modulePath(owner, digest))
	}
	f.assertOldFilesUntouched(t)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func requireCardChatState(t *testing.T, store *CardStore, author Author, sequence, changed uint64, session string) {
	t.Helper()
	journal := storeJournalForTest(t, store, author)
	require.Equal(t, sequence, journal.Sequence)
	require.Len(t, journal.Cards, 1)
	require.Equal(t, changed, journal.Cards[0].Changed)
	require.Equal(t, session, journal.Cards[0].Session)
}

func chatCardAuthor(session string) Author {
	author := cardTestAuthor("user-a", "ws-1", false)
	author.SessionID = session
	return author
}

func browserCardAuthor() Author {
	author := cardTestAuthor("user-a", "ws-1", false)
	author.SessionID = ""
	return author
}

func TestCardJournalSequenceMovesOnlyWithChatApplyOrRollback(t *testing.T) {
	t.Run("apply claim entry confirm and rollback", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		first := chatCardAuthor("chat-1")
		candidateA := drafts.add(first, "chat-a", 1, "A", []byte("module-a"))
		appliedA := applyCard(t, store, first, "apply-a", candidateA.ID, 1, candidateA.Digest, 0)
		requireCardChatState(t, store, first, 1, 1, "chat-1")
		claim, _ := claimAndEnter(t, store, first, "sess-a", appliedA.Pending.Operation)
		requireCardChatState(t, store, first, 1, 1, "chat-1")
		confirmedA, err := store.Confirm(context.Background(), first, "sess-a", claim.Operation, claim.Handle)
		require.NoError(t, err)
		requireCardChatState(t, store, first, 1, 1, "chat-1")

		second := chatCardAuthor("chat-2")
		candidateB := drafts.add(second, candidateA.ID, 2, "B", []byte("module-b"))
		appliedB := applyCard(t, store, second, "apply-b", candidateB.ID, 2, candidateB.Digest, confirmedA.Revision)
		requireCardChatState(t, store, second, 2, 2, "chat-2")
		claim, _ = claimAndEnter(t, store, second, "sess-b", appliedB.Pending.Operation)
		requireCardChatState(t, store, second, 2, 2, "chat-2")
		confirmedB, err := store.Confirm(context.Background(), second, "sess-b", claim.Operation, claim.Handle)
		require.NoError(t, err)
		requireCardChatState(t, store, second, 2, 2, "chat-2")

		third := chatCardAuthor("chat-3")
		rolled, err := store.Rollback(third, CardRollbackRequest{
			RequestID: "rollback-b", ID: candidateB.ID, BaseSelection: confirmedB.Revision,
		})
		require.NoError(t, err)
		requireCardChatState(t, store, third, 3, 3, "chat-3")
		claim, _ = claimAndEnter(t, store, third, "sess-c", rolled.Pending.Operation)
		requireCardChatState(t, store, third, 3, 3, "chat-3")
		restored, err := store.Confirm(context.Background(), third, "sess-c", claim.Operation, claim.Handle)
		require.NoError(t, err)
		require.Equal(t, candidateA.ID, restored.Card.DraftID)
		requireCardChatState(t, store, third, 3, 3, "chat-3")
	})

	t.Run("browser apply and undo leave chat state unchanged", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		browser := browserCardAuthor()
		candidate := drafts.add(browser, "chat-a", 1, "A", []byte("module-a"))
		applied := applyCard(t, store, browser, "apply-browser", candidate.ID, 1, candidate.Digest, 0)
		requireCardChatState(t, store, browser, 0, 0, "")
		claim, _ := claimAndEnter(t, store, browser, "sess-browser", applied.Pending.Operation)
		requireCardChatState(t, store, browser, 0, 0, "")
		confirmed, err := store.Confirm(context.Background(), browser, "sess-browser", claim.Operation, claim.Handle)
		require.NoError(t, err)
		requireCardChatState(t, store, browser, 0, 0, "")
		removed, err := store.Rollback(browser, CardRollbackRequest{
			RequestID: "undo-browser", ID: candidate.ID, BaseSelection: confirmed.Revision,
		})
		require.NoError(t, err)
		require.Nil(t, removed.Card)
		requireCardChatState(t, store, browser, 0, 0, "")
	})

	t.Run("claim entry and fail leave chat state unchanged", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := chatCardAuthor("chat-fail")
		candidate := drafts.add(author, "chat-a", 1, "A", []byte("module-a"))
		applied := applyCard(t, store, author, "apply-fail", candidate.ID, 1, candidate.Digest, 0)
		requireCardChatState(t, store, author, 1, 1, "chat-fail")
		claim, _ := claimAndEnter(t, store, author, "sess-fail", applied.Pending.Operation)
		requireCardChatState(t, store, author, 1, 1, "chat-fail")
		failed, err := store.Fail(author, "sess-fail", claim.Operation, claim.Handle, "load")
		require.NoError(t, err)
		require.Nil(t, failed.Last)
		require.Len(t, failed.Leftovers, 1)
		require.Equal(t, CardStatusFailed, failed.Leftovers[0].Last.Status)
		requireCardChatState(t, store, author, 1, 1, "chat-fail")
	})

	t.Run("allow and decline leave chat state unchanged", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		author := chatCardAuthor("chat-allow")
		board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
		applied := applyCard(t, store, author, "apply-allow", board.ID, 1, board.Digest, 0)
		requireCardChatState(t, store, author, 1, 1, "chat-allow")
		allowed, err := store.Allow(context.Background(), author, applied.Pending.Operation)
		require.NoError(t, err)
		require.False(t, allowed.Pending.NeedsApproval)
		requireCardChatState(t, store, author, 1, 1, "chat-allow")
		claim, _ := claimAndEnter(t, store, author, "sess-allow", allowed.Pending.Operation)
		requireCardChatState(t, store, author, 1, 1, "chat-allow")
		_, err = store.Confirm(context.Background(), author, "sess-allow", claim.Operation, claim.Handle)
		require.NoError(t, err)
		requireCardChatState(t, store, author, 1, 1, "chat-allow")

		declineDrafts := newFakeCardDrafts()
		declineStore, _ := newCardStoreForTest(t, declineDrafts, soloResult(true, false))
		declineAuthor := chatCardAuthor("chat-decline")
		declineBoard := declineDrafts.addTasks(declineAuthor, "chat-board", 1, []byte("module-board"))
		declineApplied := applyCard(t, declineStore, declineAuthor, "apply-decline", declineBoard.ID, 1, declineBoard.Digest, 0)
		requireCardChatState(t, declineStore, declineAuthor, 1, 1, "chat-decline")
		declined, err := declineStore.Decline(declineAuthor, declineApplied.Pending.Operation)
		require.NoError(t, err)
		require.Nil(t, declined.Last)
		require.Len(t, declined.Leftovers, 1)
		require.Equal(t, CardStatusDeclined, declined.Leftovers[0].Last.Status)
		requireCardChatState(t, declineStore, declineAuthor, 1, 1, "chat-decline")
	})

	t.Run("expiry leaves chat state unchanged", func(t *testing.T) {
		drafts := newFakeCardDrafts()
		store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
		base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		store.now = func() time.Time { return base }
		author := chatCardAuthor("chat-expiry")
		candidate := drafts.add(author, "chat-a", 1, "A", []byte("module-a"))
		applied := applyCard(t, store, author, "apply-expiry", candidate.ID, 1, candidate.Digest, 0)
		require.NotNil(t, applied.Pending)
		requireCardChatState(t, store, author, 1, 1, "chat-expiry")
		store.now = func() time.Time { return base.Add(cardPendingTTL + time.Second) }
		expired, err := store.State(author)
		require.NoError(t, err)
		require.Nil(t, expired.Pending)
		require.Nil(t, expired.Last)
		require.Len(t, expired.Leftovers, 1)
		require.Equal(t, CardStatusExpired, expired.Leftovers[0].Last.Status)
		requireCardChatState(t, store, author, 1, 1, "chat-expiry")
	})
}

func TestCardJournalOldPruneRuleLeavesV2FilesAndReloadServesModule(t *testing.T) {
	f := copyCardJournalFixture(t, "fb66612900ee", "approved")
	state, err := f.store.State(f.author)
	require.NoError(t, err)
	require.NotNil(t, state.Card)
	owner := cardOwnerOf(f.author)
	dir := f.store.cardDir(owner)
	journalPath := f.store.journalPath(owner)
	journalBefore, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	modsBefore := map[string][]byte{}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == cardModuleExt {
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			require.NoError(t, err)
			modsBefore[entry.Name()] = data
		}
	}
	require.NotEmpty(t, modsBefore)
	planted := filepath.Join(dir, "unreferenced.js")
	require.NoError(t, os.WriteFile(planted, []byte("unreferenced legacy module"), 0o600))

	// The old build's prune kept card.json and .js files referenced by it, and
	// deleted every other .js file. It must leave all v2 files untouched.
	keep := map[string]bool{legacyCardRecord: true}
	for _, version := range []*CardVersion{f.legacy.Current, f.legacy.Previous} {
		if version != nil {
			keep[version.Digest+legacyCardModuleExt] = true
		}
	}
	if f.legacy.Pending != nil {
		keep[f.legacy.Pending.Target.Digest+legacyCardModuleExt] = true
	}
	entries, err = os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == legacyCardModuleExt && !keep[entry.Name()] {
			require.NoError(t, os.Remove(filepath.Join(dir, entry.Name())))
		}
	}
	_, err = os.Stat(planted)
	require.ErrorIs(t, err, os.ErrNotExist)
	journalAfter, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	require.Equal(t, journalBefore, journalAfter)
	for name, want := range modsBefore {
		got, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err, name)
		require.Equal(t, want, got, name)
	}
	reload := NewCardStore(f.dir, newFakeCardDrafts(), soloResult(true, false), nil)
	reload.now = f.store.now
	reload.epoch = f.store.epoch
	got, err := reload.State(f.author)
	require.NoError(t, err)
	require.Equal(t, state, got)
	module, err := reload.Module(f.author, state.Card.Digest)
	require.NoError(t, err)
	require.Equal(t, f.source[state.Card.Digest+legacyCardModuleExt], module)
	f.assertOldFilesUntouched(t)
}
