package plugins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

type cardDraftKey struct {
	userID      string
	synthetic   bool
	workspaceID string
	id          string
	revision    int64
	digest      string
}

type fakeCardDrafts struct {
	mu    sync.Mutex
	items map[cardDraftKey]DraftCandidate
}

func newFakeCardDrafts() *fakeCardDrafts {
	return &fakeCardDrafts{items: map[cardDraftKey]DraftCandidate{}}
}

func (f *fakeCardDrafts) add(author Author, id string, revision int64, title string, module []byte) DraftCandidate {
	candidate := DraftCandidate{
		ID: id, Revision: revision, Title: title, Digest: sha256Hex(module),
		Module: append([]byte(nil), module...),
	}
	key := cardDraftKey{
		author.UserID, author.Synthetic, author.WorkspaceID, id, revision, candidate.Digest,
	}
	f.mu.Lock()
	f.items[key] = candidate
	f.mu.Unlock()
	return candidate
}

func (f *fakeCardDrafts) Candidate(author Author, id string, revision int64, digest string) (DraftCandidate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := cardDraftKey{author.UserID, author.Synthetic, author.WorkspaceID, id, revision, digest}
	candidate, ok := f.items[key]
	if !ok {
		return DraftCandidate{}, &DraftConflictError{
			Reason: "check the current draft before applying it", CurrentRevision: revision,
		}
	}
	return candidate, nil
}

func cardTestAuthor(userID, workspaceID string, synthetic bool) Author {
	return Author{
		UserID: userID, Synthetic: synthetic, WorkspaceID: workspaceID,
		TaskID: "task-1", SessionID: "session-1",
	}
}

func soloResult(solo, joined bool) SoloCheck {
	return func(context.Context) (bool, bool, error) { return solo, joined, nil }
}

func newCardStoreForTest(t *testing.T, drafts cardDrafts, solo SoloCheck) (*CardStore, string) {
	t.Helper()
	dir := t.TempDir()
	if drafts == nil {
		drafts = newFakeCardDrafts()
	}
	return NewCardStore(dir, drafts, solo, nil), dir
}

func applyCard(
	t *testing.T, store *CardStore, author Author,
	requestID, id string, revision int64, digest string, base uint64,
) CardState {
	t.Helper()
	state, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: requestID, ID: id, Draft: revision, Digest: digest, BaseSelection: base,
	})
	require.NoError(t, err)
	return state
}

func claimAndEnter(t *testing.T, store *CardStore, author Author, session, operation string) (CardClaim, []byte) {
	t.Helper()
	claim, err := store.Claim(context.Background(), author, session, operation)
	require.NoError(t, err)
	module, err := store.Entry(author, session, claim.Operation, claim.Handle)
	require.NoError(t, err)
	return claim, module
}

func publishCard(
	t *testing.T, store *CardStore, drafts *fakeCardDrafts, author Author,
	id, title string, module []byte, base uint64,
) (CardState, DraftCandidate, CardClaim) {
	t.Helper()
	candidate := drafts.add(author, id, 1, title, module)
	applied := applyCard(t, store, author, "apply-"+id, id, 1, candidate.Digest, base)
	require.NotNil(t, applied.Pending)
	claim, entry := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	require.Equal(t, candidate.Module, entry)
	state, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, state.Card)
	require.Equal(t, candidate.Digest, state.Card.Digest)
	return state, candidate, claim
}

// TestPrivateTrialClaimsRaceAndSingleEntry covers two racing claims, one entry
// read, confirm before entry, and wrong session or handle refusals.
func TestPrivateTrialClaimsRaceAndSingleEntry(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.add(author, "chat-0000000000000001", 1, "My agent", []byte("module-a"))
	applied := applyCard(t, store, author, "apply-1", candidate.ID, 1, candidate.Digest, 0)

	type claimResult struct {
		session string
		claim   CardClaim
		err     error
	}
	start := make(chan struct{})
	results := make(chan claimResult, 2)
	for _, session := range []string{"sess-1", "sess-2"} {
		go func(session string) {
			<-start
			claim, err := store.Claim(context.Background(), author, session, applied.Pending.Operation)
			results <- claimResult{session: session, claim: claim, err: err}
		}(session)
	}
	close(start)
	var winner claimResult
	conflicts := 0
	for range 2 {
		result := <-results
		if result.err == nil {
			winner = result
			continue
		}
		conflicts++
		require.ErrorIs(t, result.err, ErrDraftConflict)
	}
	require.Equal(t, 1, conflicts)
	require.NotEmpty(t, winner.claim.Handle)
	require.Equal(t, applied.Pending.Operation, winner.claim.Operation)

	otherSession := "sess-other"
	if winner.session == otherSession {
		otherSession = "sess-3"
	}
	operation := winner.claim.Operation
	handle := winner.claim.Handle
	_, err := store.Entry(author, otherSession, operation, handle)
	require.ErrorIs(t, err, ErrDraftConflict)
	_, err = store.Entry(author, winner.session, operation, "wrong-handle")
	require.ErrorIs(t, err, ErrDraftConflict)
	_, err = store.Confirm(context.Background(), author, winner.session, operation, handle)
	require.ErrorIs(t, err, ErrDraftConflict, "confirm before entry must be refused")
	state, err := store.State(author)
	require.NoError(t, err)
	require.Nil(t, state.Card)
	require.NotNil(t, state.Pending)

	entry, err := store.Entry(author, winner.session, operation, handle)
	require.NoError(t, err)
	require.Equal(t, candidate.Module, entry)
	_, err = store.Entry(author, winner.session, operation, handle)
	require.ErrorIs(t, err, ErrDraftConflict, "entry must read once")
	_, err = store.Confirm(context.Background(), author, otherSession, operation, handle)
	require.ErrorIs(t, err, ErrDraftConflict)
	_, err = store.Confirm(context.Background(), author, winner.session, operation, "wrong-handle")
	require.ErrorIs(t, err, ErrDraftConflict)
	confirmed, err := store.Confirm(context.Background(), author, winner.session, operation, handle)
	require.NoError(t, err)
	require.NotNil(t, confirmed.Card)
	require.Equal(t, candidate.Digest, confirmed.Card.Digest)
	require.True(t, confirmed.CanUndo)
	require.Equal(t, CardStatusApplied, confirmed.Last.Status)
}

// TestPrivateTrialFailKeepsCurrentAndStaleSelection covers failure retaining
// Current and rejecting stale base selections.
func TestPrivateTrialFailKeepsCurrentAndStaleSelection(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)

	candidateB := drafts.add(author, candidateA.ID, 2, "B", []byte("module-b"))
	_, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "stale", ID: candidateB.ID, Draft: 2, Digest: candidateB.Digest, BaseSelection: first.Revision + 1,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	var conflict *DraftConflictError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, int64(first.Revision), conflict.CurrentRevision)

	applied := applyCard(t, store, author, "apply-b", candidateB.ID, 2, candidateB.Digest, first.Revision)
	claim, entry := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	require.Equal(t, candidateB.Module, entry)
	failed, err := store.Fail(author, "sess-1", claim.Operation, claim.Handle, "render")
	require.NoError(t, err)
	require.Nil(t, failed.Pending)
	require.NotNil(t, failed.Card)
	require.Equal(t, candidateA.Digest, failed.Card.Digest)
	require.Equal(t, first.Revision, failed.Revision)
	require.True(t, failed.CanUndo)
	require.NotNil(t, failed.Last)
	require.Equal(t, CardStatusFailed, failed.Last.Status)
	require.Equal(t, "render", failed.Last.Reason)

	_, err = store.Entry(author, "sess-1", claim.Operation, claim.Handle)
	require.ErrorIs(t, err, ErrDraftConflict)
	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "already-live", ID: candidateA.ID, Draft: 1, Digest: candidateA.Digest,
		BaseSelection: failed.Revision,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Contains(t, err.Error(), "already live")
}

// TestPrivateTrialExpiryAndRestart covers pending expiry and restart dropping
// pending while Current stays.
func TestPrivateTrialExpiryAndRestart(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, dir := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	now := time.Now()
	store.now = func() time.Time { return now }

	candidateB := drafts.add(author, candidateA.ID, 2, "B", []byte("module-b"))
	applied := applyCard(t, store, author, "apply-b", candidateB.ID, 2, candidateB.Digest, first.Revision)
	claim, err := store.Claim(context.Background(), author, "sess-1", applied.Pending.Operation)
	require.NoError(t, err)
	now = now.Add(cardPendingTTL)
	state, err := store.State(author)
	require.NoError(t, err)
	require.Nil(t, state.Pending)
	require.NotNil(t, state.Card)
	require.Equal(t, candidateA.Digest, state.Card.Digest)
	require.Equal(t, CardStatusExpired, state.Last.Status)
	_, err = store.Entry(author, "sess-1", claim.Operation, claim.Handle)
	require.ErrorIs(t, err, ErrDraftConflict)

	candidateC := drafts.add(author, "chat-c", 1, "C", []byte("module-c"))
	appliedC := applyCard(t, store, author, "apply-c", candidateC.ID, 1, candidateC.Digest, 0)
	require.NotNil(t, appliedC.Pending)
	restarted := NewCardStore(dir, drafts, soloResult(true, false), nil)
	restarted.now = func() time.Time { return now }
	reloaded, err := restarted.State(author)
	require.NoError(t, err)
	require.Nil(t, reloaded.Pending)
	require.NotNil(t, reloaded.Card)
	require.Equal(t, candidateA.Digest, reloaded.Card.Digest)
	require.Equal(t, CardStatusExpired, reloaded.Last.Status)
	_, err = restarted.Claim(context.Background(), author, "sess-1", appliedC.Pending.Operation)
	require.ErrorIs(t, err, ErrDraftConflict)
	module, err := restarted.Module(author, candidateA.Digest)
	require.NoError(t, err)
	require.Equal(t, candidateA.Module, module)
}

// TestPrivateTrialReplayAndChangedReplay covers idempotent replay and changed
// retries under the same request ID.
func TestPrivateTrialReplayAndChangedReplay(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.add(author, "chat-a", 1, "A", []byte("module-a"))
	request := CardApplyRequest{
		RequestID: "apply-1", ID: candidate.ID, Draft: 1, Digest: candidate.Digest, BaseSelection: 0,
	}
	first, err := store.Apply(context.Background(), author, request)
	require.NoError(t, err)
	require.NotNil(t, first.Pending)
	replay, err := store.Apply(context.Background(), author, request)
	require.NoError(t, err)
	require.NotNil(t, replay.Pending)
	require.Equal(t, first.Pending.Operation, replay.Pending.Operation)
	require.Equal(t, first.Revision, replay.Revision)
	record, err := store.load(author)
	require.NoError(t, err)
	require.Len(t, record.Receipts, 1)

	changed := request
	changed.BaseSelection = 9
	_, err = store.Apply(context.Background(), author, changed)
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Contains(t, err.Error(), "different arguments")
	state, err := store.State(author)
	require.NoError(t, err)
	require.NotNil(t, state.Pending)
	require.Equal(t, first.Pending.Operation, state.Pending.Operation)

	claim, entry := claimAndEnter(t, store, author, "sess-1", first.Pending.Operation)
	require.Equal(t, candidate.Module, entry)
	confirmed, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	afterReplay, err := store.Apply(context.Background(), author, request)
	require.NoError(t, err)
	require.Equal(t, confirmed.Card, afterReplay.Card)
	require.Equal(t, confirmed.Revision, afterReplay.Revision)
	record, err = store.load(author)
	require.NoError(t, err)
	require.Len(t, record.Receipts, 1)
}

// TestPrivateTrialSecondHumanRefusesAndStaysRefused covers apply, claim and
// confirm refusal with the sticky shared marker and Current retention.
func TestPrivateTrialSecondHumanRefusesAndStaysRefused(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	solo, joined := true, false
	store.solo = func(context.Context) (bool, bool, error) { return solo, joined, nil }
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)

	candidateB := drafts.add(author, candidateA.ID, 2, "B", []byte("module-b"))
	applied := applyCard(t, store, author, "apply-b", candidateB.ID, 2, candidateB.Digest, first.Revision)
	claim, entry := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	require.Equal(t, candidateB.Module, entry)
	solo, joined = false, true
	_, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.ErrorIs(t, err, ErrAuthoringDenied)
	_, markerErr := os.Stat(filepath.Join(store.dir, cardSharedMarker))
	require.NoError(t, markerErr, "joining writes the shared marker")
	refused, err := store.State(author)
	require.NoError(t, err)
	require.Nil(t, refused.Pending)
	require.NotNil(t, refused.Card)
	require.Equal(t, candidateA.Digest, refused.Card.Digest)
	require.Equal(t, CardStatusFailed, refused.Last.Status)
	require.Equal(t, "refused", refused.Last.Reason)

	solo, joined = true, false
	candidateC := drafts.add(author, "chat-c", 1, "C", []byte("module-c"))
	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-c", ID: candidateC.ID, Draft: 1, Digest: candidateC.Digest,
		BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrAuthoringDenied, "marker keeps refusing even when solo returns")

	// Claim refusal keeps Current and drops pending.
	store2, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	first2, candidate2, _ := publishCard(t, store2, drafts, author, "chat-2a", "2A", []byte("module-2a"), 0)
	store2.solo = func(context.Context) (bool, bool, error) { return solo, joined, nil }
	solo, joined = true, false
	candidate2B := drafts.add(author, candidate2.ID, 2, "2B", []byte("module-2b"))
	applied2 := applyCard(t, store2, author, "apply-2b", candidate2B.ID, 2, candidate2B.Digest, first2.Revision)
	solo, joined = false, true
	_, err = store2.Claim(context.Background(), author, "sess-1", applied2.Pending.Operation)
	require.ErrorIs(t, err, ErrAuthoringDenied)
	refused2, err := store2.State(author)
	require.NoError(t, err)
	require.Nil(t, refused2.Pending)
	require.NotNil(t, refused2.Card)
	require.Equal(t, candidate2.Digest, refused2.Card.Digest)
	require.Equal(t, CardStatusFailed, refused2.Last.Status)
	require.Equal(t, "refused", refused2.Last.Reason)
	_, markerErr = os.Stat(filepath.Join(store2.dir, cardSharedMarker))
	require.NoError(t, markerErr)
}

// TestPrivateTrialApplyRefusedWhenJoined covers an apply refused before any card exists.
func TestPrivateTrialSecondHumanRefusesApply(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(false, true))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.add(author, "chat-a", 1, "A", []byte("module-a"))
	_, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-1", ID: candidate.ID, Draft: 1, Digest: candidate.Digest, BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrAuthoringDenied)
	_, markerErr := os.Stat(filepath.Join(store.dir, cardSharedMarker))
	require.NoError(t, markerErr)
	store.solo = soloResult(true, false)
	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-2", ID: candidate.ID, Draft: 1, Digest: candidate.Digest, BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrAuthoringDenied)
	state, err := store.State(author)
	require.NoError(t, err)
	require.Nil(t, state.Card)
	require.Nil(t, state.Pending)
}

// TestPrivateTrialUndoRestoresOnceAndRemovesFirst covers restoring Previous
// once and removing a first card.
func TestPrivateTrialUndoRestoresOnceAndRemovesFirst(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	candidateB := drafts.add(author, candidateA.ID, 2, "B", []byte("module-b"))
	appliedB := applyCard(t, store, author, "apply-b", candidateB.ID, 2, candidateB.Digest, first.Revision)
	claimB, entryB := claimAndEnter(t, store, author, "sess-1", appliedB.Pending.Operation)
	require.Equal(t, candidateB.Module, entryB)
	second, err := store.Confirm(context.Background(), author, "sess-1", claimB.Operation, claimB.Handle)
	require.NoError(t, err)
	require.Equal(t, candidateB.Digest, second.Card.Digest)
	require.True(t, second.CanUndo)

	rollback, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "rollback-1", ID: candidateB.ID, BaseSelection: second.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, rollback.Pending)
	require.Equal(t, CardKindRollback, rollback.Pending.Kind)
	require.Equal(t, candidateA.Digest, rollback.Pending.Target.Digest)
	require.Equal(t, candidateB.Digest, rollback.Card.Digest)
	require.True(t, rollback.CanUndo)
	claim, entry := claimAndEnter(t, store, author, "sess-1", rollback.Pending.Operation)
	require.Equal(t, candidateA.Module, entry)
	restored, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, restored.Card)
	require.Equal(t, candidateA.Digest, restored.Card.Digest)
	require.False(t, restored.CanUndo)
	require.Equal(t, CardStatusRestored, restored.Last.Status)
	_, err = store.Rollback(author, CardRollbackRequest{
		RequestID: "rollback-2", ID: candidateA.ID, BaseSelection: restored.Revision,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	require.Contains(t, err.Error(), "nothing to undo")

	otherDrafts := newFakeCardDrafts()
	otherStore, _ := newCardStoreForTest(t, otherDrafts, soloResult(true, false))
	otherAuthor := cardTestAuthor("user-b", "ws-1", false)
	only, candidateC, _ := publishCard(t, otherStore, otherDrafts, otherAuthor, "chat-c", "C", []byte("module-c"), 0)
	removed, err := otherStore.Rollback(otherAuthor, CardRollbackRequest{
		RequestID: "rollback-first", ID: candidateC.ID, BaseSelection: only.Revision,
	})
	require.NoError(t, err)
	require.Nil(t, removed.Card)
	require.False(t, removed.CanUndo)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)
	require.Equal(t, only.Revision+1, removed.Revision)
	_, err = otherStore.Module(otherAuthor, candidateC.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound)
	_, err = otherStore.Rollback(otherAuthor, CardRollbackRequest{
		RequestID: "rollback-first-again", ID: candidateC.ID, BaseSelection: removed.Revision,
	})
	require.ErrorIs(t, err, ErrDraftNotFound)
}

// TestPrivateTrialScopingModuleAndTamper covers viewer, workspace and synthetic
// scoping, current-only module bytes and tamper refusal.
func TestPrivateTrialScopingModuleAndTamper(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first, candidateA, _ := publishCard(t, store, drafts, author, "chat-a", "A", []byte("module-a"), 0)
	require.True(t, store.Serves(author, candidateA.ID))
	require.False(t, store.Serves(author, "chat-other"))
	module, err := store.Module(author, candidateA.Digest)
	require.NoError(t, err)
	require.Equal(t, candidateA.Module, module)
	_, err = store.Module(author, "not-the-current-digest")
	require.ErrorIs(t, err, ErrDraftNotFound)

	for name, other := range map[string]Author{
		"foreign viewer":     cardTestAuthor("user-b", "ws-1", false),
		"foreign workspace":  cardTestAuthor("user-a", "ws-2", false),
		"synthetic mismatch": cardTestAuthor("user-a", "ws-1", true),
	} {
		t.Run(name, func(t *testing.T) {
			state, err := store.State(other)
			require.NoError(t, err)
			require.Nil(t, state.Card)
			require.Nil(t, state.Pending)
			require.False(t, state.CanUndo)
			_, err = store.Module(other, candidateA.Digest)
			require.ErrorIs(t, err, ErrDraftNotFound)
			require.False(t, store.Serves(other, candidateA.ID))
		})
	}

	candidateB := drafts.add(author, candidateA.ID, 2, "B", []byte("module-b"))
	appliedB := applyCard(t, store, author, "apply-b", candidateB.ID, 2, candidateB.Digest, first.Revision)
	claimB, entryB := claimAndEnter(t, store, author, "sess-1", appliedB.Pending.Operation)
	require.Equal(t, candidateB.Module, entryB)
	second, err := store.Confirm(context.Background(), author, "sess-1", claimB.Operation, claimB.Handle)
	require.NoError(t, err)
	require.Equal(t, candidateB.Digest, second.Card.Digest)
	_, err = store.Module(author, candidateA.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound, "only the current digest is served")

	tamperPath := store.modulePath(cardOwnerOf(author), candidateB.Digest)
	require.NoError(t, os.WriteFile(tamperPath, []byte("tampered"), 0o600))
	_, err = store.Module(author, candidateB.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound)

	candidateC := drafts.add(author, candidateB.ID, 3, "C", []byte("module-c"))
	appliedC := applyCard(t, store, author, "apply-c", candidateC.ID, 3, candidateC.Digest, second.Revision)
	claim, entry := claimAndEnter(t, store, author, "sess-1", appliedC.Pending.Operation)
	require.Equal(t, candidateC.Module, entry)
	require.NoError(t, os.WriteFile(store.modulePath(cardOwnerOf(author), candidateC.Digest), []byte("bad"), 0o600))
	_, err = store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.ErrorIs(t, err, ErrDraftNotFound)
	state, err := store.State(author)
	require.NoError(t, err)
	require.NotNil(t, state.Card)
	require.Equal(t, candidateB.Digest, state.Card.Digest)
}

// TestPrivateTrialRealDraftStoreChecks covers unchecked and stale digests
// through the real DraftStore candidate path.
func TestPrivateTrialRealDraftStoreChecks(t *testing.T) {
	pluginsDir := t.TempDir()
	checker := &fakeDraftChecker{fn: func(_ context.Context, _, _ string, source []byte) (CheckResult, error) {
		module := []byte("module:" + string(source))
		return CheckResult{
			OK: true, Module: module, Digest: testDigest(module),
			CompilerVersion: tscompiler.Version, RecipeVersion: cardRecipeVersion,
		}, nil
	}}
	drafts := NewDraftStore(pluginsDir, checker)
	store := NewCardStore(pluginsDir, drafts, soloResult(true, false), nil)
	author := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, drafts, author, "create-1", "My agent")
	_, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-unchecked", ID: created.ID, Draft: created.Revision,
		Digest: "not-checked", BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrDraftConflict)

	checked := mustDraftCheck(
		t, drafts, author, "check-1", created.ID, created.Revision, "My agent", string(statusRecipeStarter),
	)
	require.True(t, checked.OK)
	require.NotEmpty(t, checked.Digest)
	checkedAgain := mustDraftCheck(
		t, drafts, author, "check-2", created.ID, checked.Revision, "My agent",
		string(statusRecipeStarter)+"\n",
	)
	require.True(t, checkedAgain.OK)
	require.NotEqual(t, checked.Digest, checkedAgain.Digest)

	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-stale", ID: created.ID, Draft: checked.Revision,
		Digest: checked.Digest, BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	applied, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-current", ID: created.ID, Draft: checkedAgain.Revision,
		Digest: checkedAgain.Digest, BaseSelection: checkedAgain.BaseSelection, AutoApply: checkedAgain.AutoApply,
	})
	require.NoError(t, err)
	require.NotNil(t, applied.Pending)
	claim, entry := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	require.Equal(t, []byte("module:"+string(statusRecipeStarter)+"\n"), entry)
	confirmed, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.NotNil(t, confirmed.Card)
	require.Equal(t, checkedAgain.Digest, confirmed.Card.Digest)
}

func TestPrivateTrialSoloErrorFailsClosed(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, func(context.Context) (bool, bool, error) {
		return true, false, errors.New("accounts unavailable")
	})
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.add(author, "chat-a", 1, "A", []byte("module-a"))
	_, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-1", ID: candidate.ID, Draft: 1, Digest: candidate.Digest, BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrAuthoringDenied)
}
