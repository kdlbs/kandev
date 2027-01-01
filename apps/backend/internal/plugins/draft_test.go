package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

type fakeDraftChecker struct {
	mu      sync.Mutex
	checks  []string
	recipes []string
	fn      func(ctx context.Context, pluginID, recipe string, source []byte) (CheckResult, error)
}

func (f *fakeDraftChecker) Check(ctx context.Context, pluginID, recipe string, source []byte) (CheckResult, error) {
	f.mu.Lock()
	f.checks = append(f.checks, string(source))
	f.recipes = append(f.recipes, recipe)
	fn := f.fn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, pluginID, recipe, source)
	}
	module := []byte("module:" + string(source))
	return CheckResult{
		OK: true, Module: module, Digest: testDigest(module),
		CompilerVersion: "compiler-test", RecipeVersion: "recipe-test",
	}, nil
}

func testDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func testDraftAuthor(userID string, synthetic bool, workspaceID string) Author {
	return Author{
		UserID: userID, Synthetic: synthetic, WorkspaceID: workspaceID,
		TaskID: "task-1", SessionID: "session-1",
	}
}

func mustDraftCreate(t *testing.T, store *DraftStore, author Author, requestID, title string) DraftCreateResult {
	t.Helper()
	raw, err := store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: requestID, Title: title, Recipe: "status",
	})
	require.NoError(t, err)
	result, ok := raw.(DraftCreateResult)
	require.True(t, ok)
	return result
}

func mustDraftCheck(
	t *testing.T, store *DraftStore, author Author,
	requestID, id string, base int64, title, source string,
) DraftCheckResult {
	t.Helper()
	raw, err := store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: requestID, ID: id, BaseDraft: base, Title: title, Source: source,
	})
	require.NoError(t, err)
	result, ok := raw.(DraftCheckResult)
	require.True(t, ok)
	return result
}

func mustDraftList(t *testing.T, store *DraftStore, author Author, id string) DraftListResult {
	t.Helper()
	raw, err := store.ListDrafts(context.Background(), author, DraftListRequest{ID: id})
	require.NoError(t, err)
	result, ok := raw.(DraftListResult)
	require.True(t, ok)
	return result
}

func TestDraftReplayCreateAfterReopen(t *testing.T) {
	dir := t.TempDir()
	checker := &fakeDraftChecker{}
	store := NewDraftStore(dir, checker)
	author := testDraftAuthor("user-a", false, "ws-1")

	created := mustDraftCreate(t, store, author, "create-1", "My agent")
	require.Regexp(t, `^chat-[0-9a-f]{16}$`, created.ID)
	require.Equal(t, int64(1), created.Revision)
	require.Equal(t, "My agent", created.Title)
	require.Equal(t, "status", created.Recipe)
	require.Equal(t, string(statusRecipeStarter), created.Source)
	require.Equal(t, cardRecipeTypes, created.Types)
	require.Equal(t, "0.13.0", created.SDKVersion)
	require.Equal(t, "7.1.2", created.CompilerVersion)
	require.Equal(t, cardRecipeVersion, created.RecipeVersion)

	reopened := NewDraftStore(dir, &fakeDraftChecker{})
	replayed := mustDraftCreate(t, reopened, author, "create-1", "My agent")
	require.Equal(t, created, replayed)
	list := mustDraftList(t, reopened, author, "")
	require.Len(t, list.Drafts, 1)
	require.Equal(t, created.ID, list.Drafts[0].ID)
	require.Empty(t, list.Drafts[0].Types)
	require.False(t, list.Drafts[0].Checked)
	detail := mustDraftList(t, reopened, author, created.ID)
	require.Equal(t, cardRecipeTypes, detail.Drafts[0].Types)

	_, err := reopened.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-1", Title: "Other title", Recipe: "status",
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	var conflict *DraftConflictError
	require.ErrorAs(t, err, &conflict)
	require.Len(t, mustDraftList(t, reopened, author, "").Drafts, 1)

	draftsDir := filepath.Join(dir, draftDirName)
	requireDraftMode(t, draftsDir, 0o700)
	requireDraftMode(t, filepath.Join(draftsDir, created.ID), 0o700)
	requireDraftMode(t, filepath.Join(draftsDir, created.ID, "record.json"), 0o600)
	requireDraftMode(t, filepath.Join(draftsDir, created.ID, "revisions", "1.tsx"), 0o600)
}

func TestDraftTasksRecipeStarterAndCheck(t *testing.T) {
	dir := t.TempDir()
	checker := &fakeDraftChecker{}
	store := NewDraftStore(dir, checker)
	author := testDraftAuthor("user-a", false, "ws-1")

	raw, err := store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-tasks", Title: "My board", Recipe: "tasks",
	})
	require.NoError(t, err)
	created := raw.(DraftCreateResult)
	require.Equal(t, "tasks", created.Recipe)
	require.Equal(t, string(tasksRecipeStarter), created.Source)
	require.Equal(t, cardRecipeVersion, created.RecipeVersion)
	require.Equal(t, created.RecipeVersion, cardRecipeVersion)

	source := strings.Replace(string(tasksRecipeStarter), "MyTasks", "RenamedTasks", 1)
	checked := mustDraftCheck(t, store, author, "check-tasks", created.ID, 1, "Renamed board", source)
	require.True(t, checked.OK)
	require.Equal(t, []string{"tasks"}, checker.recipes)
	require.Equal(t, []string{source}, checker.checks)

	reopened := NewDraftStore(dir, &fakeDraftChecker{})
	replayed := mustDraftCreateRecipe(t, reopened, author, "create-tasks", "My board", "tasks")
	require.Equal(t, created, replayed)

	_, err = store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-bad", Title: "Bad", Recipe: "calendar",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Contains(t, err.Error(), "recipe must be status, tasks, board, todo, notes, summary or standup")
}

func TestDraftCreateSupportsCardStarters(t *testing.T) {
	store := NewDraftStore(t.TempDir(), &fakeDraftChecker{})
	author := testDraftAuthor("user-a", false, "ws-1")
	for i, recipe := range []string{
		draftRecipeStatus, draftRecipeTasks, draftRecipeBoard, draftRecipeTodo, draftRecipeNotes, draftRecipeSummary, draftRecipeStandup,
	} {
		created, err := store.CreateDraft(context.Background(), author, DraftCreateRequest{
			RequestID: "create-starter-" + strconv.Itoa(i), Title: recipe, Recipe: recipe,
		})
		require.NoError(t, err, recipe)
		result := created.(DraftCreateResult)
		require.Equal(t, recipe, result.Recipe)
		require.Equal(t, string(recipeRegistry[recipe].starter), result.Source)
		require.Equal(t, cardRecipeTypes, result.Types)
		detail := mustDraftList(t, store, author, result.ID)
		require.Equal(t, cardRecipeTypes, detail.Drafts[0].Types)
	}
}

func mustDraftCreateRecipe(
	t *testing.T, store *DraftStore, author Author, requestID, title, recipe string,
) DraftCreateResult {
	t.Helper()
	raw, err := store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: requestID, Title: title, Recipe: recipe,
	})
	require.NoError(t, err)
	result, ok := raw.(DraftCreateResult)
	require.True(t, ok)
	return result
}

func requireDraftMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, want, info.Mode().Perm(), path)
}

func TestDraftReplayCheckAfterReopen(t *testing.T) {
	dir := t.TempDir()
	checker := &fakeDraftChecker{}
	store := NewDraftStore(dir, checker)
	author := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, store, author, "create-1", "My agent")

	source := strings.Replace(string(statusRecipeStarter), "MyAgent", "RenamedView", 1)
	checked := mustDraftCheck(t, store, author, "check-1", created.ID, 1, "Renamed", source)
	require.Equal(t, created.ID, checked.ID)
	require.Equal(t, int64(2), checked.Revision)
	require.Equal(t, uint64(0), checked.BaseSelection)
	require.True(t, checked.OK)
	require.Equal(t, testDigest([]byte("module:"+source)), checked.Digest)
	require.Empty(t, checked.Diagnostics)

	draftDir := filepath.Join(dir, draftDirName, created.ID)
	revisionBytes, err := os.ReadFile(filepath.Join(draftDir, "revisions", "2.tsx"))
	require.NoError(t, err)
	require.Equal(t, source, string(revisionBytes))
	candidateBytes, err := os.ReadFile(filepath.Join(draftDir, "candidate.js"))
	require.NoError(t, err)
	require.Equal(t, "module:"+source, string(candidateBytes))
	requireDraftMode(t, filepath.Join(draftDir, "candidate.js"), 0o600)

	reopened := NewDraftStore(dir, &fakeDraftChecker{})
	replayedRaw, err := reopened.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "check-1", ID: created.ID, BaseDraft: 1, Title: "Renamed", Source: source, BaseSelection: 0,
	})
	require.NoError(t, err)
	require.Equal(t, checked, replayedRaw.(DraftCheckResult))
	detail := mustDraftList(t, reopened, author, created.ID)
	require.Len(t, detail.Drafts, 1)
	require.Equal(t, int64(2), detail.Drafts[0].Revision)
	require.Equal(t, "Renamed", detail.Drafts[0].Title)
	require.Equal(t, source, detail.Drafts[0].Source)
	require.True(t, detail.Drafts[0].Checked)
	require.Equal(t, checked.Digest, detail.Drafts[0].Digest)
	revisionFiles, err := os.ReadDir(filepath.Join(draftDir, "revisions"))
	require.NoError(t, err)
	require.Len(t, revisionFiles, 2, "replay must not create another revision")

	_, err = reopened.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "check-1", ID: created.ID, BaseDraft: 1, Title: "Renamed", Source: source + "\n// changed", BaseSelection: 0,
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	replayedRaw, err = reopened.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "check-1", ID: created.ID, BaseDraft: 1, Title: "Renamed", Source: source, BaseSelection: 9,
	})
	require.NoError(t, err, "the card revision is read by the server, so a repeated call may see a newer one")
	require.Equal(t, checked, replayedRaw.(DraftCheckResult), "a repeated call keeps the revision it first saw")
}

func TestDraftCandidateRecordsWhetherCheckWasDraftOnly(t *testing.T) {
	checker := &fakeDraftChecker{fn: func(_ context.Context, _, _ string, source []byte) (CheckResult, error) {
		module := []byte("module:" + string(source))
		return CheckResult{
			OK: true, Module: module, Digest: testDigest(module),
			CompilerVersion: tscompiler.Version, RecipeVersion: cardRecipeVersion,
		}, nil
	}}
	store := NewDraftStore(t.TempDir(), checker)
	author := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, store, author, "create-1", "My agent")

	autoChecked := mustDraftCheck(t, store, author, "check-auto", created.ID, 1, "Auto card", "auto-source")
	autoCandidate, err := store.Candidate(author, created.ID, autoChecked.Revision, autoChecked.Digest)
	require.NoError(t, err)
	require.True(t, autoCandidate.AutoApply)
	require.False(t, autoCandidate.DraftOnly)

	manualCreated := mustDraftCreate(t, store, author, "create-2", "Manual card")
	manualRaw, err := store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "check-manual", ID: manualCreated.ID, BaseDraft: 1, Title: "Manual card", Source: "manual-source", DraftOnly: true,
	})
	require.NoError(t, err)
	manualChecked := manualRaw.(DraftCheckResult)
	manualCandidate, err := store.Candidate(author, manualCreated.ID, manualChecked.Revision, manualChecked.Digest)
	require.NoError(t, err)
	require.False(t, manualCandidate.AutoApply)
	require.True(t, manualCandidate.DraftOnly)
}

func TestDraftReplayStaleEditAndFailedCheck(t *testing.T) {
	dir := t.TempDir()
	checker := &fakeDraftChecker{}
	store := NewDraftStore(dir, checker)
	author := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, store, author, "create-1", "My agent")

	mustDraftCheck(t, store, author, "check-1", created.ID, 1, "v2", "source-v2")
	_, err := store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "check-stale", ID: created.ID, BaseDraft: 1, Title: "stale", Source: "source-stale",
	})
	require.ErrorIs(t, err, ErrDraftConflict)
	var conflict *DraftConflictError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, int64(2), conflict.CurrentRevision)

	checker.fn = func(context.Context, string, string, []byte) (CheckResult, error) {
		return CheckResult{
			OK: false,
			Diagnostics: []CheckDiagnostic{{
				Phase: "recipe", File: "view.tsx", Code: "missing_status_frame",
				Message: "The view must render StatusFrame",
			}},
			CompilerVersion: "compiler-test", RecipeVersion: "recipe-test",
		}, nil
	}
	failed := mustDraftCheck(t, store, author, "check-failed", created.ID, 2, "v3", "broken-source")
	require.False(t, failed.OK)
	require.Empty(t, failed.Digest)
	require.Len(t, failed.Diagnostics, 1)
	require.Equal(t, "missing_status_frame", failed.Diagnostics[0].Code)
	_, err = os.Stat(filepath.Join(dir, draftDirName, created.ID, "candidate.js"))
	require.True(t, os.IsNotExist(err), "failed check must clear the candidate")

	detail := mustDraftList(t, store, author, created.ID)
	require.Equal(t, int64(3), detail.Drafts[0].Revision)
	require.Equal(t, "broken-source", detail.Drafts[0].Source)
	require.True(t, detail.Drafts[0].Checked)
	require.Len(t, detail.Drafts[0].Diagnostics, 1)

	checker.fn = nil
	fixed := mustDraftCheck(t, store, author, "check-fixed", created.ID, 3, "v4", "fixed-source")
	require.True(t, fixed.OK)
	require.Equal(t, int64(4), fixed.Revision)
	candidate, err := os.ReadFile(filepath.Join(dir, draftDirName, created.ID, "candidate.js"))
	require.NoError(t, err)
	require.Equal(t, "module:fixed-source", string(candidate))
}

func TestDraftReplayConcurrentCheckRace(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	checker := &fakeDraftChecker{}
	checker.fn = func(_ context.Context, _ string, _ string, source []byte) (CheckResult, error) {
		if string(source) == "slow-source" {
			close(started)
			<-release
		}
		module := []byte("module:" + string(source))
		return CheckResult{OK: true, Module: module, Digest: testDigest(module)}, nil
	}
	dir := t.TempDir()
	store := NewDraftStore(dir, checker)
	author := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, store, author, "create-1", "My agent")

	slowDone := make(chan error, 1)
	go func() {
		_, err := store.CheckDraft(context.Background(), author, DraftCheckRequest{
			RequestID: "check-slow", ID: created.ID, BaseDraft: 1, Title: "slow", Source: "slow-source",
		})
		slowDone <- err
	}()
	<-started

	fast := mustDraftCheck(t, store, author, "check-fast", created.ID, 2, "fast", "fast-source")
	require.True(t, fast.OK)
	require.Equal(t, int64(3), fast.Revision)

	close(release)
	err := <-slowDone
	require.ErrorIs(t, err, ErrDraftConflict)
	var conflict *DraftConflictError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, int64(3), conflict.CurrentRevision)

	detail := mustDraftList(t, store, author, created.ID)
	require.Equal(t, int64(3), detail.Drafts[0].Revision)
	require.Equal(t, "fast-source", detail.Drafts[0].Source)
	require.Equal(t, "fast", detail.Drafts[0].Title)
	require.Equal(t, fast.Digest, detail.Drafts[0].Digest)
	candidate, err := os.ReadFile(filepath.Join(dir, draftDirName, created.ID, "candidate.js"))
	require.NoError(t, err)
	require.Equal(t, "module:fast-source", string(candidate), "late check must not replace the candidate")
}

func TestDraftReplayForeignAuthorIsolation(t *testing.T) {
	dir := t.TempDir()
	store := NewDraftStore(dir, &fakeDraftChecker{})
	owner := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, store, owner, "create-1", "My agent")
	mustDraftCheck(t, store, owner, "check-1", created.ID, 1, "v2", "source-v2")

	foreigners := map[string]Author{
		"other user":      testDraftAuthor("user-b", false, "ws-1"),
		"other workspace": testDraftAuthor("user-a", false, "ws-2"),
		"synthetic flip":  testDraftAuthor("user-a", true, "ws-1"),
	}
	for name, author := range foreigners {
		t.Run(name, func(t *testing.T) {
			list := mustDraftList(t, store, author, "")
			require.Empty(t, list.Drafts)

			_, err := store.ListDrafts(context.Background(), author, DraftListRequest{ID: created.ID})
			require.ErrorIs(t, err, ErrDraftNotFound)
			require.NotContains(t, err.Error(), dir)

			_, err = store.CheckDraft(context.Background(), author, DraftCheckRequest{
				RequestID: "foreign-check", ID: created.ID, BaseDraft: 2, Title: "v3", Source: "source-v3",
			})
			require.ErrorIs(t, err, ErrDraftNotFound)
			require.NotContains(t, err.Error(), dir)
			require.NotContains(t, err.Error(), "record.json")
		})
	}

	_, err := store.ListDrafts(context.Background(), owner, DraftListRequest{ID: "chat-0000000000000000"})
	require.ErrorIs(t, err, ErrDraftNotFound)
	_, foreignErr := store.ListDrafts(context.Background(), foreigners["other user"], DraftListRequest{ID: created.ID})
	require.Equal(t, err.Error(), foreignErr.Error())
}

func TestDraftReplayRejectsPathIDsAndBadRequests(t *testing.T) {
	dir := t.TempDir()
	store := NewDraftStore(dir, &fakeDraftChecker{})
	author := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, store, author, "create-1", "My agent")

	for _, id := range []string{"../x", "/etc/passwd", "chat-../../x", "drafts", "chat-XYZ", "chat-1234"} {
		_, err := store.ListDrafts(context.Background(), author, DraftListRequest{ID: id})
		require.ErrorIs(t, err, ErrDraftNotFound, id)
		_, err = store.CheckDraft(context.Background(), author, DraftCheckRequest{
			RequestID: "bad-" + id, ID: id, BaseDraft: 1, Title: "x", Source: "source",
		})
		require.ErrorIs(t, err, ErrDraftNotFound, id)
	}
	_, err := os.Stat(filepath.Join(dir, "x"))
	require.True(t, os.IsNotExist(err))

	cases := []DraftCreateRequest{
		{RequestID: "", Title: "ok", Recipe: "status"},
		{RequestID: "r1", Title: "   ", Recipe: "status"},
		{RequestID: "r2", Title: strings.Repeat("a", 81), Recipe: "status"},
		{RequestID: "r3", Title: "ok", Recipe: "calendar"},
	}
	for _, req := range cases {
		_, err := store.CreateDraft(context.Background(), author, req)
		require.ErrorIs(t, err, ErrDraftValidation)
	}
	_, err = store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "big", ID: created.ID, BaseDraft: 1, Title: "x", Source: strings.Repeat("a", maxRecipeSourceBytes+1),
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	_, err = store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "zero", ID: created.ID, BaseDraft: 0, Title: "x", Source: "source",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
}

func TestDraftReplayCapsDraftsAndRevisions(t *testing.T) {
	dir := t.TempDir()
	store := NewDraftStore(dir, &fakeDraftChecker{})
	author := testDraftAuthor("user-a", false, "ws-1")

	var first DraftCreateResult
	for i := 0; i < draftMaxPerAuthor; i++ {
		created := mustDraftCreate(t, store, author, "create-"+string(rune('a'+i/26))+string(rune('a'+i%26)), "Draft")
		if i == 0 {
			first = created
		}
	}
	_, err := store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-over", Title: "Over", Recipe: "status",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	other := testDraftAuthor("user-b", false, "ws-1")
	mustDraftCreate(t, store, other, "create-over", "Other author")

	base := int64(1)
	for i := 0; i < draftMaxRevisions+2; i++ {
		title := "Revision"
		source := "source-" + string(rune('a'+i))
		checked := mustDraftCheck(t, store, author, "revision-"+string(rune('a'+i)), first.ID, base, title, source)
		require.True(t, checked.OK)
		base = checked.Revision
	}
	require.Equal(t, int64(1+draftMaxRevisions+2), base)
	entries, err := os.ReadDir(filepath.Join(dir, draftDirName, first.ID, "revisions"))
	require.NoError(t, err)
	require.Len(t, entries, draftMaxRevisions)
	_, err = os.Stat(filepath.Join(dir, draftDirName, first.ID, "revisions", "1.tsx"))
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(dir, draftDirName, first.ID, "revisions", "2.tsx"))
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(dir, draftDirName, first.ID, "revisions", "3.tsx"))
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(dir, draftDirName, first.ID, "revisions", "4.tsx"))
	require.NoError(t, err)
}

func TestDraftReplayDoesNotLeakPaths(t *testing.T) {
	dir := t.TempDir()
	store := NewDraftStore(dir, &fakeDraftChecker{})
	author := testDraftAuthor("user-a", false, "ws-1")
	created := mustDraftCreate(t, store, author, "create-1", "My agent")

	_, err := store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "stale", ID: created.ID, BaseDraft: 9, Title: "x", Source: "source",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), dir)
	require.NotContains(t, err.Error(), "record.json")
	var conflict *DraftConflictError
	require.ErrorAs(t, err, &conflict)
	require.NotContains(t, conflict.Error(), dir)

	_, err = store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-1", Title: "different", Recipe: "status",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), dir)
	require.False(t, errors.Is(err, ErrDraftValidation))
}
