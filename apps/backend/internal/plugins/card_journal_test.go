package plugins

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type cardJournalFixture struct {
	dir      string
	author   Author
	store    *CardStore
	drafts   *fakeCardDrafts
	legacy   cardRecord
	source   map[string][]byte
	cardJSON []byte
}

func copyCardJournalFixture(t *testing.T, build, scenario string) *cardJournalFixture {
	t.Helper()
	src := filepath.Join("testdata", "cardjournal", build, scenario)
	dir := t.TempDir()
	drafts := newFakeCardDrafts()
	store := NewCardStore(dir, drafts, soloResult(true, false), nil)
	store.now = func() time.Time { return time.Date(2026, 1, 2, 3, 5, 0, 0, time.UTC) }
	store.epoch = "fixture-epoch"
	author := Author{UserID: "fixture-user", WorkspaceID: "ws-fixture", TaskID: "task-fixture", SessionID: "session-fixture"}
	cardDir := store.cardDir(cardOwnerOf(author))
	require.NoError(t, os.MkdirAll(cardDir, 0o700))
	entries, err := os.ReadDir(src)
	require.NoError(t, err)
	source := map[string][]byte{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, entry.Name()))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(cardDir, entry.Name()), data, 0o600))
		source[entry.Name()] = data
	}
	legacyData := source["card.json"]
	require.NotEmpty(t, legacyData)
	var legacy cardRecord
	require.NoError(t, json.Unmarshal(legacyData, &legacy))
	return &cardJournalFixture{dir: dir, author: author, store: store, drafts: drafts, legacy: legacy, source: source, cardJSON: legacyData}
}

func (f *cardJournalFixture) readJournal(t *testing.T) cardJournal {
	t.Helper()
	data, err := os.ReadFile(f.store.journalPath(cardOwnerOf(f.author)))
	require.NoError(t, err)
	var journal cardJournal
	require.NoError(t, json.Unmarshal(data, &journal))
	return journal
}

func (f *cardJournalFixture) assertOldFilesUntouched(t *testing.T) {
	t.Helper()
	dir := f.store.cardDir(cardOwnerOf(f.author))
	for name, want := range f.source {
		got, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err, name)
		require.Equal(t, want, got, name)
	}
}

func (f *cardJournalFixture) assertConvertedModulesCopied(t *testing.T) {
	t.Helper()
	dir := f.store.cardDir(cardOwnerOf(f.author))
	for name, want := range f.source {
		if filepath.Ext(name) != legacyCardModuleExt {
			continue
		}
		got, err := os.ReadFile(filepath.Join(dir, name[:len(name)-len(legacyCardModuleExt)]+cardModuleExt))
		require.NoError(t, err, name)
		require.Equal(t, want, got, name)
	}
}

func (f *cardJournalFixture) assertConversionMetadata(t *testing.T) {
	t.Helper()
	journal := f.readJournal(t)
	require.Equal(t, cardJournalVersion, journal.Version)
	require.Equal(t, cardOwnerOf(f.author), journal.Owner)
	if len(f.legacy.Receipts) == 0 {
		require.Empty(t, journal.Receipts)
	} else {
		require.Equal(t, f.legacy.Receipts, journal.Receipts)
	}
	if len(f.legacy.Approvals) == 0 {
		require.Empty(t, journal.Approvals)
	} else {
		require.Equal(t, f.legacy.Approvals, journal.Approvals)
	}
	require.Len(t, journal.Cards, 1)
	entry := journal.Cards[0]
	require.Equal(t, f.legacy.Revision, entry.Revision)
	require.Equal(t, f.legacy.Current, entry.Current)
	require.Equal(t, f.legacy.Previous, entry.Previous)
	require.Equal(t, f.legacy.CanUndo, entry.CanUndo)
	require.Equal(t, f.legacy.Last, entry.Last)
	if f.legacy.Pending != nil {
		require.Equal(t, f.legacy.Pending, entry.Pending)
	} else {
		require.Nil(t, entry.Pending)
	}
	require.Equal(t, uint64(0), journal.Sequence)
	require.Equal(t, uint64(0), entry.Changed)
	require.Equal(t, "", entry.Session)
}

func TestCardJournalFixturesUpgrade(t *testing.T) {
	const released, approval = "895359d0cd1f", "fb66612900ee"
	t.Run(released+"/live-with-undo", func(t *testing.T) {
		f := copyCardJournalFixture(t, released, "live-with-undo")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.Equal(t, uint64(2), state.Revision)
		require.NotNil(t, state.Card)
		require.Equal(t, "chat-2222222222222222", state.Card.DraftID)
		require.Equal(t, "Fixture second card", state.Card.Title)
		require.True(t, state.CanUndo)
		require.Nil(t, state.Pending)
		require.Equal(t, CardStatusApplied, state.Last.Status)
		f.assertOldFilesUntouched(t)
		f.assertConvertedModulesCopied(t)
		f.assertConversionMetadata(t)
		f.assertStateIdempotent(t)
	})

	t.Run(released+"/pending-apply", func(t *testing.T) {
		f := copyCardJournalFixture(t, released, "pending-apply")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.Equal(t, uint64(2), state.Revision)
		require.Equal(t, "chat-2222222222222222", state.Card.DraftID)
		require.True(t, state.CanUndo)
		require.NotNil(t, state.Pending)
		require.Equal(t, CardKindApply, state.Pending.Kind)
		require.Equal(t, "chat-3333333333333333", state.Pending.Target.DraftID)
		require.Equal(t, "Fixture pending card", state.Pending.Target.Title)
		require.False(t, state.Pending.Claimed)
		require.False(t, state.Pending.NeedsApproval)
		require.Equal(t, CardStatusPending, state.Last.Status)
		f.assertOldFilesUntouched(t)
		f.assertConvertedModulesCopied(t)
		f.assertConversionMetadata(t)
		f.assertStateIdempotent(t)
	})

	t.Run(released+"/after-undo", func(t *testing.T) {
		f := copyCardJournalFixture(t, released, "after-undo")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.Equal(t, uint64(3), state.Revision)
		require.Equal(t, "chat-1111111111111111", state.Card.DraftID)
		require.False(t, state.CanUndo)
		require.Nil(t, state.Pending)
		require.Equal(t, CardStatusRestored, state.Last.Status)
		f.assertOldFilesUntouched(t)
		f.assertConvertedModulesCopied(t)
		f.assertConversionMetadata(t)
		f.assertStateIdempotent(t)
	})

	t.Run(released+"/removed-first-card", func(t *testing.T) {
		f := copyCardJournalFixture(t, released, "removed-first-card")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.Equal(t, uint64(2), state.Revision)
		require.Nil(t, state.Card)
		require.False(t, state.CanUndo)
		require.Nil(t, state.Pending)
		require.Equal(t, CardStatusRemoved, state.Last.Status)
		journal := f.readJournal(t)
		require.Len(t, journal.Cards, 1)
		require.Equal(t, uint64(2), journal.Cards[0].Revision)
		require.Equal(t, CardStatusRemoved, journal.Cards[0].Last.Status)
		require.Equal(t, "", journal.Cards[0].ID)
		require.Nil(t, journal.Cards[0].Current)
		require.Nil(t, journal.Cards[0].Previous)
		require.Nil(t, journal.Cards[0].Pending)
		f.assertOldFilesUntouched(t)
		f.assertConversionMetadata(t)
		f.assertStateIdempotent(t)
	})

	t.Run(approval+"/waiting-for-approval", func(t *testing.T) {
		f := copyCardJournalFixture(t, approval, "waiting-for-approval")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.Equal(t, uint64(1), state.Revision)
		require.Equal(t, "chat-1111111111111111", state.Card.DraftID)
		require.True(t, state.CanUndo)
		require.NotNil(t, state.Pending)
		require.True(t, state.Pending.NeedsApproval)
		require.Equal(t, cardApprovalNote, state.Pending.Note)
		require.Equal(t, "chat-4444444444444444", state.Pending.Target.DraftID)
		require.Equal(t, cardDataTasks, state.Pending.Target.Data)
		require.False(t, f.store.Reads(f.author, "chat-4444444444444444", cardDataTasks))
		require.Equal(t, CardStatusPending, state.Last.Status)
		f.assertOldFilesUntouched(t)
		f.assertConvertedModulesCopied(t)
		f.assertConversionMetadata(t)
		f.assertStateIdempotent(t)
	})

	t.Run(approval+"/approved", func(t *testing.T) {
		f := copyCardJournalFixture(t, approval, "approved")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.Equal(t, uint64(1), state.Revision)
		require.Equal(t, "chat-4444444444444444", state.Card.DraftID)
		require.Equal(t, "Board", state.Card.Title)
		require.Equal(t, cardDataTasks, state.Card.Data)
		require.True(t, state.CanUndo)
		require.Nil(t, state.Pending)
		require.Equal(t, CardStatusApplied, state.Last.Status)
		require.True(t, f.store.Reads(f.author, "chat-4444444444444444", cardDataTasks))
		module, err := f.store.Module(f.author, state.Card.Digest)
		require.NoError(t, err)
		require.Equal(t, f.source[state.Card.Digest+legacyCardModuleExt], module)
		journal := f.readJournal(t)
		require.Equal(t, []cardApproval{{DraftID: "chat-4444444444444444", Data: cardDataTasks}}, journal.Approvals)
		f.assertOldFilesUntouched(t)
		f.assertConvertedModulesCopied(t)
		f.assertConversionMetadata(t)
		f.assertStateIdempotent(t)
	})
}

func (f *cardJournalFixture) assertStateIdempotent(t *testing.T) {
	t.Helper()
	before, err := os.ReadFile(f.store.journalPath(cardOwnerOf(f.author)))
	require.NoError(t, err)
	first, err := f.store.State(f.author)
	require.NoError(t, err)
	again := NewCardStore(f.dir, newFakeCardDrafts(), soloResult(true, false), nil)
	again.now = f.store.now
	again.epoch = f.store.epoch
	second, err := again.State(f.author)
	require.NoError(t, err)
	require.Equal(t, first, second)
	after, err := os.ReadFile(f.store.journalPath(cardOwnerOf(f.author)))
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestCardJournalFreshStateCreatesNoJournal(t *testing.T) {
	dir := t.TempDir()
	store := NewCardStore(dir, newFakeCardDrafts(), soloResult(true, false), nil)
	author := Author{UserID: "fresh-user", WorkspaceID: "fresh-ws"}
	state, err := store.State(author)
	require.NoError(t, err)
	require.Equal(t, CardState{Cards: []CardView{}}, state)
	_, err = os.Stat(store.journalPath(cardOwnerOf(author)))
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(store.legacyRecordPath(cardOwnerOf(author)))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCardJournalRejectsBadJournalWithoutFallback(t *testing.T) {
	owner := cardOwnerOf(Author{UserID: "fixture-user", WorkspaceID: "ws-fixture"})
	cases := map[string][]byte{
		"empty":       []byte(""),
		"bad json":    []byte("{"),
		"no version":  []byte(`{"owner":{"userId":"fixture-user","synthetic":false,"workspaceId":"ws-fixture"},"cards":[],"approvals":[],"receipts":[]}`),
		"old version": []byte(`{"version":1,"owner":{"userId":"fixture-user","synthetic":false,"workspaceId":"ws-fixture"},"sequence":0,"cards":[],"approvals":[],"receipts":[]}`),
		"new version": []byte(`{"version":3,"owner":{"userId":"fixture-user","synthetic":false,"workspaceId":"ws-fixture"},"sequence":0,"cards":[],"approvals":[],"receipts":[]}`),
		"wrong owner": []byte(`{"version":2,"owner":{"userId":"other-user","synthetic":false,"workspaceId":"ws-fixture"},"sequence":0,"cards":[],"approvals":[],"receipts":[]}`),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			f := copyCardJournalFixture(t, "895359d0cd1f", "live-with-undo")
			cardDir := f.store.cardDir(owner)
			journalPath := f.store.journalPath(owner)
			require.NoError(t, os.WriteFile(journalPath, data, 0o600))
			_, err := f.store.State(f.author)
			require.ErrorIs(t, err, errCardStorage)
			got, err := os.ReadFile(journalPath)
			require.NoError(t, err)
			require.Equal(t, data, got)
			f.assertOldFilesUntouched(t)
			for _, digest := range referencedCardDigests(&f.legacy) {
				_, statErr := os.Stat(f.store.modulePath(owner, digest))
				require.ErrorIs(t, statErr, os.ErrNotExist, "no conversion fallback")
			}
			_, err = os.Stat(filepath.Join(cardDir, "cards.json"))
			require.NoError(t, err)
		})
	}
	t.Run("read error", func(t *testing.T) {
		f := copyCardJournalFixture(t, "895359d0cd1f", "live-with-undo")
		owner := cardOwnerOf(f.author)
		journalPath := f.store.journalPath(owner)
		require.NoError(t, os.Mkdir(journalPath, 0o700))
		_, err := f.store.State(f.author)
		require.ErrorIs(t, err, errCardStorage)
		f.assertOldFilesUntouched(t)
	})
}

func TestCardJournalRejectsBadLegacyRecord(t *testing.T) {
	owner := cardOwnerOf(Author{UserID: "fixture-user", WorkspaceID: "ws-fixture"})
	author := Author{UserID: "fixture-user", WorkspaceID: "ws-fixture"}
	cases := map[string][]byte{
		"empty":       []byte(""),
		"bad json":    []byte("{"),
		"wrong owner": []byte(`{"owner":{"userId":"other","synthetic":false,"workspaceId":"ws-fixture"},"revision":1,"canUndo":false}`),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			store := NewCardStore(dir, newFakeCardDrafts(), soloResult(true, false), nil)
			cardDir := store.cardDir(owner)
			require.NoError(t, os.MkdirAll(cardDir, 0o700))
			legacyPath := store.legacyRecordPath(owner)
			require.NoError(t, os.WriteFile(legacyPath, data, 0o600))
			_, err := store.State(author)
			require.ErrorIs(t, err, errCardStorage)
			got, err := os.ReadFile(legacyPath)
			require.NoError(t, err)
			require.Equal(t, data, got)
			_, err = os.Stat(store.journalPath(owner))
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func TestCardJournalLegacyModuleMismatchIsSkipped(t *testing.T) {
	const released = "895359d0cd1f"
	t.Run("live module", func(t *testing.T) {
		f := copyCardJournalFixture(t, released, "live-with-undo")
		owner := cardOwnerOf(f.author)
		dir := f.store.cardDir(owner)
		badDigest := f.legacy.Current.Digest
		badPath := f.store.legacyModulePath(owner, badDigest)
		tampered := []byte("tampered legacy bytes")
		require.NoError(t, os.WriteFile(badPath, tampered, 0o600))
		f.source[badDigest+legacyCardModuleExt] = tampered
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.Equal(t, uint64(2), state.Revision)
		require.Equal(t, "Fixture second card", state.Card.Title)
		require.Equal(t, badDigest, state.Card.Digest)
		require.True(t, state.CanUndo)
		_, err = os.Stat(f.store.modulePath(owner, badDigest))
		require.ErrorIs(t, err, os.ErrNotExist)
		_, err = f.store.Module(f.author, badDigest)
		require.ErrorIs(t, err, ErrDraftNotFound)
		require.FileExists(t, filepath.Join(dir, badDigest+legacyCardModuleExt))
		goodDigest := f.legacy.Previous.Digest
		goodData, err := os.ReadFile(f.store.modulePath(owner, goodDigest))
		require.NoError(t, err)
		require.Equal(t, f.source[goodDigest+legacyCardModuleExt], goodData)
		f.assertOldFilesUntouched(t)
		f.assertConversionMetadata(t)
	})

	t.Run("pending module", func(t *testing.T) {
		f := copyCardJournalFixture(t, released, "pending-apply")
		owner := cardOwnerOf(f.author)
		badDigest := f.legacy.Pending.Target.Digest
		badPath := f.store.legacyModulePath(owner, badDigest)
		require.NoError(t, os.Remove(badPath))
		delete(f.source, badDigest+legacyCardModuleExt)
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.NotNil(t, state.Pending)
		require.Equal(t, badDigest, state.Pending.Target.Digest)
		_, err = os.Stat(f.store.modulePath(owner, badDigest))
		require.ErrorIs(t, err, os.ErrNotExist)
		f.assertOldFilesUntouched(t)
		f.assertConversionMetadata(t)
		claim, err := f.store.Claim(context.Background(), f.author, "browser-1", state.Pending.Operation)
		require.NoError(t, err)
		_, err = f.store.Entry(f.author, "browser-1", claim.Operation, claim.Handle)
		require.ErrorIs(t, err, ErrDraftNotFound)
	})
}

func TestCardJournalLegacyConversionExpiresPendingByEpoch(t *testing.T) {
	f := copyCardJournalFixture(t, "895359d0cd1f", "pending-apply")
	f.store.epoch = "another-epoch"
	state, err := f.store.State(f.author)
	require.NoError(t, err)
	require.Equal(t, uint64(2), state.Revision)
	require.Nil(t, state.Pending)
	require.Equal(t, "Fixture second card", state.Card.Title)
	require.Equal(t, CardStatusExpired, state.Last.Status)
	journal := f.readJournal(t)
	require.Len(t, journal.Cards, 1)
	require.Nil(t, journal.Cards[0].Pending)
	require.Equal(t, CardStatusExpired, journal.Cards[0].Last.Status)
	require.Equal(t, f.legacy.Pending.Operation, journal.Cards[0].Last.Operation)
	f.assertOldFilesUntouched(t)
	again := NewCardStore(f.dir, newFakeCardDrafts(), soloResult(true, false), nil)
	again.now = f.store.now
	again.epoch = "another-epoch"
	reloaded, err := again.State(f.author)
	require.NoError(t, err)
	require.Equal(t, state, reloaded)
}

func TestCardJournalFirstCardUndoKeepsRevisionInEmptyEntry(t *testing.T) {
	dir := t.TempDir()
	drafts := newFakeCardDrafts()
	store := NewCardStore(dir, drafts, soloResult(true, false), nil)
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidate, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	removed, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "rollback-first", ID: candidate.ID, BaseSelection: first.Revision,
	})
	require.NoError(t, err)
	require.Equal(t, uint64(2), removed.Revision)
	require.Nil(t, removed.Card)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)
	journalPath := store.journalPath(cardOwnerOf(author))
	data, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	var journal cardJournal
	require.NoError(t, json.Unmarshal(data, &journal))
	require.Len(t, journal.Cards, 1)
	entry := journal.Cards[0]
	require.Equal(t, candidate.ID, entry.ID, "the empty removed entry must retain the card id for stale-apply fencing")
	require.Nil(t, entry.Current)
	require.Nil(t, entry.Previous)
	require.Nil(t, entry.Pending)
	require.Equal(t, uint64(2), entry.Revision)
	require.Equal(t, CardStatusRemoved, entry.Last.Status)
	require.False(t, entry.CanUndo)
	stale, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "stale-auto-apply", ID: candidate.ID, Draft: candidate.Revision,
		Digest: candidate.Digest, BaseSelection: 0, AutoApply: true,
	})
	require.ErrorIs(t, err, ErrDraftConflict, "a removed card must not be treated as a new card")
	require.Nil(t, stale.Pending)
	reloadedStore := NewCardStore(dir, drafts, soloResult(true, false), nil)
	reloaded, err := reloadedStore.State(author)
	require.NoError(t, err)
	require.Equal(t, removed, reloaded)
	next := drafts.add(author, "chat-b", 1, "B", []byte("module-b"))
	applied, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-after-removed", ID: next.ID, Draft: 1, Digest: next.Digest, BaseSelection: removed.Revision,
	})
	require.NoError(t, err)
	require.Equal(t, uint64(2), applied.Revision)
	require.NotNil(t, applied.Pending)
}

func TestCardJournalConvertedFixturesContinueWorking(t *testing.T) {
	t.Run("live-with-undo", func(t *testing.T) {
		f := copyCardJournalFixture(t, "895359d0cd1f", "live-with-undo")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		rolled, err := f.store.Rollback(f.author, CardRollbackRequest{
			RequestID: "fixture-undo", ID: state.Card.DraftID, BaseSelection: state.Revision,
		})
		require.NoError(t, err)
		require.NotNil(t, rolled.Pending)
		claim, entry := claimAndEnter(t, f.store, f.author, "sess-fixture", rolled.Pending.Operation)
		require.Equal(t, f.source[rolled.Pending.Target.Digest+legacyCardModuleExt], entry)
		restored, err := f.store.Confirm(context.Background(), f.author, "sess-fixture", claim.Operation, claim.Handle)
		require.NoError(t, err)
		require.Equal(t, "chat-1111111111111111", restored.Card.DraftID)
		require.Equal(t, CardStatusRestored, restored.Last.Status)
		f.assertOldFilesUntouched(t)
	})

	t.Run("pending-apply", func(t *testing.T) {
		f := copyCardJournalFixture(t, "895359d0cd1f", "pending-apply")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.NotNil(t, state.Pending)
		claim, entry := claimAndEnter(t, f.store, f.author, "sess-fixture", state.Pending.Operation)
		require.Equal(t, f.source[state.Pending.Target.Digest+legacyCardModuleExt], entry)
		confirmed, err := f.store.Confirm(context.Background(), f.author, "sess-fixture", claim.Operation, claim.Handle)
		require.NoError(t, err)
		require.Equal(t, "chat-3333333333333333", confirmed.Card.DraftID)
		require.Equal(t, "Fixture pending card", confirmed.Card.Title)
		require.Equal(t, uint64(3), confirmed.Revision)
		f.assertOldFilesUntouched(t)
	})

	t.Run("waiting-for-approval", func(t *testing.T) {
		f := copyCardJournalFixture(t, "fb66612900ee", "waiting-for-approval")
		state, err := f.store.State(f.author)
		require.NoError(t, err)
		require.True(t, state.Pending.NeedsApproval)
		allowed, err := f.store.Allow(context.Background(), f.author, state.Pending.Operation)
		require.NoError(t, err)
		require.False(t, allowed.Pending.NeedsApproval)
		claim, entry := claimAndEnter(t, f.store, f.author, "sess-fixture", allowed.Pending.Operation)
		require.Equal(t, f.source[allowed.Pending.Target.Digest+legacyCardModuleExt], entry)
		live, err := f.store.Confirm(context.Background(), f.author, "sess-fixture", claim.Operation, claim.Handle)
		require.NoError(t, err)
		require.Equal(t, "chat-4444444444444444", live.Card.DraftID)
		require.True(t, f.store.Reads(f.author, live.Card.DraftID, cardDataTasks))
		f.assertOldFilesUntouched(t)
	})
}

func TestCardJournalConvertsWaitingFirstCard(t *testing.T) {
	dir := t.TempDir()
	author := Author{UserID: "waiting-user", WorkspaceID: "ws-waiting", TaskID: "task-waiting", SessionID: "session-waiting"}
	module := []byte("export default function WaitingCard() {}\n")
	digest := sha256Hex(module)
	expires := time.Date(2026, 1, 2, 3, 6, 5, 0, time.UTC)
	legacy := cardRecord{
		Owner: cardOwnerOf(author), Revision: 0, CanUndo: false,
		Pending: &cardPending{
			Operation: "operation-waiting", Kind: CardKindApply, Base: 0, Epoch: "waiting-epoch", Expires: expires,
			Target: CardVersion{DraftID: "chat-waiting-1", DraftRevision: 1, Title: "Waiting card", Digest: digest},
		},
		Last:     &CardOutcome{Operation: "operation-waiting", Kind: CardKindApply, Status: CardStatusPending},
		Receipts: []cardReceipt{{RequestID: "apply-waiting", Hash: "hash-waiting"}},
	}
	data, err := json.Marshal(legacy)
	require.NoError(t, err)
	store := NewCardStore(dir, newFakeCardDrafts(), soloResult(true, false), nil)
	store.now = func() time.Time { return time.Date(2026, 1, 2, 3, 5, 0, 0, time.UTC) }
	store.epoch = "waiting-epoch"
	cardDir := store.cardDir(cardOwnerOf(author))
	require.NoError(t, os.MkdirAll(cardDir, 0o700))
	require.NoError(t, os.WriteFile(store.legacyRecordPath(cardOwnerOf(author)), data, 0o600))
	require.NoError(t, os.WriteFile(store.legacyModulePath(cardOwnerOf(author), digest), module, 0o600))
	state, err := store.State(author)
	require.NoError(t, err)
	require.Equal(t, uint64(0), state.Revision)
	require.Nil(t, state.Card)
	require.NotNil(t, state.Pending)
	require.Equal(t, "chat-waiting-1", state.Pending.Target.DraftID)
	journal := storeJournalForTest(t, store, author)
	require.Len(t, journal.Cards, 1)
	require.Equal(t, "chat-waiting-1", journal.Cards[0].ID)
	require.Nil(t, journal.Cards[0].Current)
	claim, entry := claimAndEnter(t, store, author, "browser-waiting", state.Pending.Operation)
	require.Equal(t, module, entry)
	confirmed, err := store.Confirm(context.Background(), author, "browser-waiting", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, confirmed.Card)
	require.Equal(t, "chat-waiting-1", confirmed.Card.DraftID)
	require.Equal(t, uint64(1), confirmed.Revision)
}

func storeJournalForTest(t *testing.T, store *CardStore, author Author) cardJournal {
	t.Helper()
	data, err := os.ReadFile(store.journalPath(cardOwnerOf(author)))
	require.NoError(t, err)
	var journal cardJournal
	require.NoError(t, json.Unmarshal(data, &journal))
	return journal
}
