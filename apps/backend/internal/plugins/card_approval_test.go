package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

func (f *fakeCardDrafts) addTasks(author Author, id string, revision int64, module []byte) DraftCandidate {
	candidate := f.add(author, id, revision, "Board", module)
	candidate.Data = cardDataTasks
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[cardDraftKey{
		author.UserID, author.Synthetic, author.WorkspaceID, id, revision, candidate.Digest,
	}] = candidate
	return candidate
}

// allowAndPublish takes a waiting change through consent, trial and confirm.
func allowAndPublish(t *testing.T, store *CardStore, author Author, operation string) CardState {
	t.Helper()
	_, err := store.Allow(context.Background(), author, operation)
	require.NoError(t, err)
	claim, _ := claimAndEnter(t, store, author, "sess-1", operation)
	state, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	return state
}

func dropApprovals(t *testing.T, store *CardStore, author Author) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	record, err := store.load(author)
	require.NoError(t, err)
	record.Approvals = nil
	require.NoError(t, store.save(record))
}

func TestCardApprovalBlocksTasksCardUntilAllowed(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-1", candidate.ID, 1, candidate.Digest, 0)
	require.True(t, applied.Pending.NeedsApproval)
	require.Contains(t, applied.Pending.Note, "Allow")
	require.Equal(t, cardDataTasks, applied.Pending.Target.Data)

	_, err := store.Claim(context.Background(), author, "sess-1", applied.Pending.Operation)
	require.ErrorIs(t, err, ErrDraftConflict)
	require.False(t, store.Reads(author, candidate.ID, cardDataTasks))
	_, err = store.Allow(context.Background(), author, "another-operation")
	require.ErrorIs(t, err, ErrDraftConflict)
	_, err = store.Allow(context.Background(), cardTestAuthor("user-b", "ws-1", false), applied.Pending.Operation)
	require.ErrorIs(t, err, ErrDraftConflict)

	// The person may take longer than a browser trial to answer.
	store.now = func() time.Time { return time.Now().Add(time.Hour) }
	state := allowAndPublish(t, store, author, applied.Pending.Operation)
	require.Equal(t, candidate.Digest, state.Card.Digest)
	require.True(t, store.Reads(author, candidate.ID, cardDataTasks))
	require.False(t, store.Reads(author, "chat-other", cardDataTasks))
}

func TestCardApprovalDeclineKeepsLiveCard(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	_, status, _ := publishCard(t, store, drafts, author, "chat-status", "Mine", []byte("module-status"), 0)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	applied := applyCard(t, store, author, "apply-board", board.ID, 1, board.Digest, 0)
	operation := applied.Pending.Operation

	declined, err := store.Decline(author, operation)
	require.NoError(t, err)
	require.Nil(t, declined.Pending)
	require.Equal(t, status.Digest, declined.Card.Digest)
	_, err = store.Decline(author, operation)
	require.NoError(t, err)
	_, err = store.Allow(context.Background(), author, operation)
	require.ErrorIs(t, err, ErrDraftConflict)
	require.False(t, store.Reads(author, board.ID, cardDataTasks))
	// A status card never gains the task kind.
	require.False(t, store.Reads(author, status.ID, cardDataTasks))
	// Declining records nothing, so the next apply asks again.
	require.Len(t, declined.Leftovers, 1)
	leftover := declined.Leftovers[0]
	require.Equal(t, board.ID, leftover.ID)
	require.Equal(t, CardStatusDeclined, leftover.Last.Status)
	again := applyCard(t, store, author, "apply-again", board.ID, 1, board.Digest, leftover.Revision)
	require.True(t, again.Pending.NeedsApproval)
}

func TestCardApprovalManualApplyCannotReplayAutoAppliedCandidate(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	candidate := drafts.addTasks(author, "chat-board", 1, []byte("module-board"))
	candidate.AutoApply = true
	drafts.mu.Lock()
	drafts.items[cardDraftKey{
		author.UserID, author.Synthetic, author.WorkspaceID, candidate.ID, candidate.Revision, candidate.Digest,
	}] = candidate
	drafts.mu.Unlock()

	queued, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "auto-apply", ID: candidate.ID, Draft: candidate.Revision, Digest: candidate.Digest, AutoApply: true,
	})
	require.NoError(t, err)
	require.True(t, queued.Pending.NeedsApproval)
	declined, err := store.Decline(author, queued.Pending.Operation)
	require.NoError(t, err)
	declinedRevision := declined.Leftovers[0].Revision

	_, err = store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "legacy-follow-up-apply", ID: candidate.ID, Draft: candidate.Revision,
		Digest: candidate.Digest, BaseSelection: declinedRevision,
	})
	require.EqualError(t, err, "invalid draft request: The user chose Not now.")
	afterRetry, err := store.State(author)
	require.NoError(t, err)
	require.Nil(t, afterRetry.Pending)
	require.Equal(t, declinedRevision, afterRetry.Leftovers[0].Revision)
	require.Equal(t, CardStatusDeclined, afterRetry.Leftovers[0].Last.Status)

	// A fresh clean check after the user asks again creates a new revision and
	// may queue a new approval request.
	newCandidate := drafts.addTasks(author, candidate.ID, candidate.Revision+1, []byte("module-board-v2"))
	newCandidate.AutoApply = true
	drafts.mu.Lock()
	drafts.items[cardDraftKey{
		author.UserID, author.Synthetic, author.WorkspaceID, newCandidate.ID, newCandidate.Revision, newCandidate.Digest,
	}] = newCandidate
	drafts.mu.Unlock()
	askedAgain, err := store.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "check-after-user-asked", ID: newCandidate.ID, Draft: newCandidate.Revision,
		Digest: newCandidate.Digest, BaseSelection: declinedRevision, AutoApply: true,
	})
	require.NoError(t, err)
	require.NotNil(t, askedAgain.Pending)
	require.True(t, askedAgain.Pending.NeedsApproval)
}

func TestCardApprovalIsPerCardAndWorkspace(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first := drafts.addTasks(author, "chat-board", 1, []byte("module-v1"))
	applied := applyCard(t, store, author, "a1", first.ID, 1, first.Digest, 0)
	state := allowAndPublish(t, store, author, applied.Pending.Operation)

	edit := drafts.addTasks(author, "chat-board", 2, []byte("module-v2"))
	applied = applyCard(t, store, author, "a2", edit.ID, 2, edit.Digest, state.Revision)
	require.False(t, applied.Pending.NeedsApproval)
	claim, _ := claimAndEnter(t, store, author, "sess-1", applied.Pending.Operation)
	state, err := store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)

	undo, err := store.Rollback(author, CardRollbackRequest{RequestID: "u1", BaseSelection: state.Revision})
	require.NoError(t, err)
	require.False(t, undo.Pending.NeedsApproval)
	claim, _ = claimAndEnter(t, store, author, "sess-1", undo.Pending.Operation)
	state, err = store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)

	other := drafts.addTasks(author, "chat-second", 1, []byte("module-second"))
	applied = applyCard(t, store, author, "a3", other.ID, 1, other.Digest, 0)
	require.True(t, applied.Pending.NeedsApproval)

	elsewhere := cardTestAuthor("user-a", "ws-2", false)
	moved := drafts.addTasks(elsewhere, "chat-board", 1, []byte("module-v1"))
	applied = applyCard(t, store, elsewhere, "a4", moved.ID, 1, moved.Digest, 0)
	require.True(t, applied.Pending.NeedsApproval)
}

func TestCardApprovalWriteAbilityAddsOnlyMissingConsent(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	read := drafts.addTasks(author, "chat-board", 1, []byte("module-read"))
	first := applyCard(t, store, author, "apply-read", read.ID, 1, read.Digest, 0)
	state := allowAndPublish(t, store, author, first.Pending.Operation)
	require.True(t, store.Reads(author, read.ID, cardDataTasks))

	write := drafts.add(author, read.ID, 2, "Board with actions", []byte("module-write"))
	write.Data = cardDataTasks + " " + cardDataTasksWrite
	drafts.mu.Lock()
	drafts.items[cardDraftKey{author.UserID, author.Synthetic, author.WorkspaceID, write.ID, write.Revision, write.Digest}] = write
	drafts.mu.Unlock()
	pending := applyCard(t, store, author, "apply-write", write.ID, 2, write.Digest, state.Revision)
	require.True(t, pending.Pending.NeedsApproval)
	require.True(t, store.Reads(author, read.ID, cardDataTasks))
	require.False(t, store.Reads(author, read.ID, cardDataTasksWrite))

	allowed, err := store.Allow(context.Background(), author, pending.Pending.Operation)
	require.NoError(t, err)
	require.False(t, allowed.Pending.NeedsApproval)
	claim, _ := claimAndEnter(t, store, author, "sess-1", allowed.Pending.Operation)
	require.True(t, store.Reads(author, read.ID, cardDataTasksWrite))
	state, err = store.Confirm(context.Background(), author, "sess-1", claim.Operation, claim.Handle)
	require.NoError(t, err)
	require.True(t, store.Reads(author, read.ID, cardDataTasks))
	require.True(t, store.Reads(author, read.ID, cardDataTasksWrite))
}

func TestCardApprovalNewerChangeReplacesWaitingOne(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	first := drafts.addTasks(author, "chat-board", 1, []byte("module-v1"))
	stale := applyCard(t, store, author, "a1", first.ID, 1, first.Digest, 0).Pending.Operation
	second := drafts.addTasks(author, first.ID, 2, []byte("module-v2"))
	applied := applyCard(t, store, author, "a2", second.ID, 2, second.Digest, 0)
	require.Equal(t, second.Digest, applied.Pending.Target.Digest)
	_, err := store.Allow(context.Background(), author, stale)
	require.ErrorIs(t, err, ErrDraftConflict)
}

func TestCardApprovalIsCheckedAtEveryStep(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("user-a", "ws-1", false)
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-v1"))
	operation := applyCard(t, store, author, "a1", board.ID, 1, board.Digest, 0).Pending.Operation
	_, err := store.Allow(context.Background(), author, operation)
	require.NoError(t, err)
	claim, err := store.Claim(context.Background(), author, "sess-1", operation)
	require.NoError(t, err)

	dropApprovals(t, store, author)
	_, err = store.Entry(author, "sess-1", operation, claim.Handle)
	require.ErrorIs(t, err, ErrDraftConflict)
	require.False(t, store.Reads(author, board.ID, cardDataTasks))

	_, err = store.Allow(context.Background(), author, operation)
	require.NoError(t, err)
	_, err = store.Entry(author, "sess-1", operation, claim.Handle)
	require.NoError(t, err)
	dropApprovals(t, store, author)
	_, err = store.Confirm(context.Background(), author, "sess-1", operation, claim.Handle)
	require.ErrorIs(t, err, ErrDraftConflict)

	_, err = store.Allow(context.Background(), author, operation)
	require.NoError(t, err)
	_, err = store.Confirm(context.Background(), author, "sess-1", operation, claim.Handle)
	require.NoError(t, err)
	dropApprovals(t, store, author)
	_, err = store.Module(author, board.Digest)
	require.ErrorIs(t, err, ErrDraftNotFound)
	require.False(t, store.Reads(author, board.ID, cardDataTasks))
}

func TestCardApprovalGatesTaskDataReads(t *testing.T) {
	svc, source := newDataTestService(t)
	drafts := newFakeCardDrafts()
	cards := NewCardStore(t.TempDir(), drafts, soloResult(true, false), nil)
	svc.SetChatCards(cards, false)
	author := cardTestAuthor("user-a", "ws-1", false)
	openTestWorkspace(source, "ws-1", "wf-1")
	source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", time.Now()))
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-v1"))
	operation := applyCard(t, cards, author, "a1", board.ID, 1, board.Digest, 0).Pending.Operation
	router := dataRouterAs(t, svc, dataUser("user-a"))
	base := "/api/plugins/chat-board/data/v1/"
	allowed := []string{
		base + "tasks?workspace_id=ws-1&view=open",
		base + "open-target?workspace_id=ws-1&task_id=task-1",
	}
	denied := []string{
		base + "tasks?workspace_id=ws-1&workflow_id=wf-1",
		base + "sessions?workspace_id=ws-1&task_id=task-1",
		base + "open-target?workspace_id=ws-1&task_id=task-1&session_id=s-1",
		base + "tasks?workspace_id=ws-2&view=open",
	}
	requireDenied := func(paths []string) {
		t.Helper()
		for _, path := range paths {
			requireDataCode(t, dataGet(router, path), http.StatusForbidden, dataCodeDenied)
		}
	}
	requireDenied(append(append([]string{}, allowed...), denied...))

	allowAndPublish(t, cards, author, operation)
	for _, path := range allowed {
		rec := dataGet(router, path)
		require.Equal(t, http.StatusOK, rec.Code, path+" "+rec.Body.String())
	}
	requireDenied(denied)
	other := dataRouterAs(t, svc, dataUser("user-b"))
	requireDataCode(t, dataGet(other, allowed[0]), http.StatusForbidden, dataCodeDenied)

	dropApprovals(t, cards, author)
	requireDenied(allowed)
}

func TestCardApprovalRoutes(t *testing.T) {
	member := dataUser("user-a")
	synthetic := dataSyntheticUser()
	for _, path := range []string{"allow", "decline"} {
		router, _, _, _ := newCardHandlerEnv(t, true, &member)
		rec := cardHandlerRequest(t, router, http.MethodPost, path, map[string]any{
			"workspaceId": "ws-1", "operation": "op",
		})
		requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	}
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
	board := drafts.addTasks(author, "chat-board", 1, []byte("module-v1"))
	operation := applyCard(t, cards, author, "a1", board.ID, 1, board.Digest, 0).Pending.Operation
	body := map[string]any{"workspaceId": "ws-1", "operation": operation}
	rec := cardHandlerRequest(t, router, http.MethodPost, "claim", body)
	requireDataCode(t, rec, http.StatusConflict, "conflict")
	rec = cardHandlerRequest(t, router, http.MethodPost, "allow", body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.False(t, decodeCardValue[CardState](t, rec).Pending.NeedsApproval)
	rec = cardHandlerRequest(t, router, http.MethodPost, "decline", body)
	requireDataCode(t, rec, http.StatusConflict, "conflict")
}

func decodeDraftResult[T any](t *testing.T, result any) T {
	t.Helper()
	raw, err := json.Marshal(result)
	require.NoError(t, err)
	var decoded T
	require.NoError(t, json.Unmarshal(raw, &decoded))
	return decoded
}

func TestCardApprovalDataComesFromCheckedRecipe(t *testing.T) {
	checker := &fakeDraftChecker{fn: func(_ context.Context, _, recipe string, source []byte) (CheckResult, error) {
		module := []byte(recipe + ":" + string(source))
		return CheckResult{
			OK: true, Module: module, Digest: testDigest(module),
			CompilerVersion: tscompiler.Version, RecipeVersion: recipeRegistry[recipe].version,
			Data: cardAbilitiesFromJS(source),
		}, nil
	}}
	drafts := NewDraftStore(t.TempDir(), checker)
	author := cardTestAuthor("user-a", "ws-1", false)
	cases := []struct {
		recipe string
		source string
		data   string
	}{
		{recipe: draftRecipeStatus, source: `function View() { return StatusFrame; }`},
		{recipe: draftRecipeTasks, source: `function View() { return TasksFrame; }`, data: cardDataTasks},
		{recipe: draftRecipeTasks, source: `function View() { return useCreateTask; }`, data: "tasks tasks.write"},
	}
	for i, tc := range cases {
		recipe := tc.recipe
		created, err := drafts.CreateDraft(context.Background(), author, DraftCreateRequest{
			RequestID: "c-" + fmt.Sprint(i), Title: recipe, Recipe: recipe,
		})
		require.NoError(t, err)
		id := decodeDraftResult[DraftCreateResult](t, created).ID
		checked, err := drafts.CheckDraft(context.Background(), author, DraftCheckRequest{
			RequestID: "k-" + fmt.Sprint(i), ID: id, BaseDraft: 1, Title: recipe, Source: tc.source,
		})
		require.NoError(t, err)
		result := decodeDraftResult[DraftCheckResult](t, checked)
		candidate, err := drafts.Candidate(author, id, result.Revision, result.Digest)
		require.NoError(t, err)
		require.Equal(t, tc.data, candidate.Data, recipe)
		require.Equal(t, tc.source, candidate.Source, recipe)
	}
}
