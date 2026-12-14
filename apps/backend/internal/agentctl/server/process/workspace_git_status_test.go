package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/common/subproc"
	"go.uber.org/zap/zapcore"
)

// TestUpdateGitStatus_CancellationLogsDebugNotWarn verifies that a canceled
// observation (the expected outcome during tracker teardown) is logged at
// Debug, while a genuine failure still warns. This keeps shutdown from
// emitting a burst of "getGitStatus failed" warnings for context.Canceled.
func TestUpdateGitStatus_CancellationLogsDebugNotWarn(t *testing.T) {
	tests := []struct {
		name        string
		observerErr error
		cancelWT    bool
		wantWarn    bool
	}{
		{"context canceled", context.Canceled, false, false},
		{"admission canceled", subproc.ErrAdmissionCanceled, false, false},
		{"tracker context canceled with opaque error", errors.New("exit status 1"), true, false},
		{"real failure", errors.New("git exploded"), false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log, observed := newObservedTestLogger(t)
			wt := NewWorkspaceTracker(t.TempDir(), log)
			t.Cleanup(wt.Stop)
			wt.gitStatusObserver = func(context.Context) (types.GitStatusUpdate, error) {
				return types.GitStatusUpdate{}, tt.observerErr
			}
			if tt.cancelWT {
				wt.cancelFunc()
			}

			if wt.updateGitStatus(context.Background()) {
				t.Fatal("updateGitStatus returned true on error")
			}

			warns := observed.FilterMessage("updateGitStatus: getGitStatus failed").
				FilterLevelExact(zapcore.WarnLevel).Len()
			debugs := observed.FilterMessage("updateGitStatus: getGitStatus canceled").
				FilterLevelExact(zapcore.DebugLevel).Len()

			if tt.wantWarn {
				if warns != 1 {
					t.Fatalf("warn count = %d, want 1", warns)
				}
				if debugs != 0 {
					t.Fatalf("debug count = %d, want 0", debugs)
				}
				return
			}
			if warns != 0 {
				t.Fatalf("warn count = %d, want 0 for cancellation", warns)
			}
			if debugs != 1 {
				t.Fatalf("debug count = %d, want 1 for cancellation", debugs)
			}
		})
	}
}

func TestWorkspaceTrackerIsGitStatusCancellation_NilCancelCtx(t *testing.T) {
	wt := &WorkspaceTracker{}
	if wt.isGitStatusCancellation(errors.New("git exploded")) {
		t.Fatal("isGitStatusCancellation returned true with nil cancelCtx")
	}
}

func TestUnquoteGitPath(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain path", "simple-path.txt", "simple-path.txt"},
		{"path with spaces", `"path with spaces/file.md"`, "path with spaces/file.md"},
		{"path with tab", `"path\twith\ttab"`, "path\twith\ttab"},
		{"path with backslash", `"path\\backslash"`, `path\backslash`},
		{"path with quotes", `"path \"quoted\""`, `path "quoted"`},
		{"empty quotes", `""`, ""},
		{"single char not quoted", "a", "a"},
		{"mismatched quote", `"not closed`, `"not closed`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := unquoteGitPath(tt.in)
			if got != tt.want {
				t.Errorf("unquoteGitPath(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestApplyPorcelainOutput_CancellationStopsLargeLoop(t *testing.T) {
	baseCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ctx := &cancelAfterErrChecksContext{Context: baseCtx, remaining: 2, cancel: cancel}
	wt := NewWorkspaceTracker(t.TempDir(), newTestLogger(t))
	update := &types.GitStatusUpdate{Files: make(map[string]types.FileInfo)}

	err := wt.applyPorcelainOutput(ctx, []byte("?? first.txt\n?? second.txt\n?? third.txt\n"), update)

	if err != context.Canceled {
		t.Fatalf("applyPorcelainOutput() error = %v, want %v", err, context.Canceled)
	}
	if _, ok := update.Files["first.txt"]; !ok {
		t.Fatal("first entry was not parsed before cancellation")
	}
	if _, ok := update.Files["second.txt"]; ok {
		t.Fatal("entry parsed after cancellation")
	}
}

func TestGetGitStatus_PathsWithSpaces(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	// Create a directory and file with spaces in the path.
	dir := filepath.Join(repoDir, "path with spaces")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}
	writeFile(t, dir, "file.md", "initial content")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Add file with spaces in path")

	// Modify the file to create an unstaged change.
	writeFile(t, dir, "file.md", "modified content")

	status, err := wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("failed to get git status: %v", err)
	}

	expectedPath := "path with spaces/file.md"

	// The file should appear in Modified with an unquoted path.
	found := false
	for _, p := range status.Modified {
		if p == expectedPath {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected %q in Modified list, got %v", expectedPath, status.Modified)
	}

	// The Files map key should be the unquoted path.
	fileInfo, exists := status.Files[expectedPath]
	if !exists {
		t.Fatalf("expected Files map to contain key %q, got keys: %v",
			expectedPath, mapKeys(status.Files))
	}
	if fileInfo.Status != "modified" {
		t.Errorf("expected status=modified, got %q", fileInfo.Status)
	}

	// Diff content should be populated (enrichWithDiffData uses the same key).
	if fileInfo.Diff == "" {
		t.Error("expected non-empty Diff for file with spaces in path")
	}
}

func TestGetGitStatus_UntrackedFileWithSpaces(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	// Create an untracked file with spaces in the path.
	dir := filepath.Join(repoDir, "dir with spaces")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}
	writeFile(t, dir, "new file.txt", "hello world")

	status, err := wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("failed to get git status: %v", err)
	}

	expectedPath := "dir with spaces/new file.txt"

	found := false
	for _, p := range status.Untracked {
		if p == expectedPath {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected %q in Untracked list, got %v", expectedPath, status.Untracked)
	}

	fileInfo, exists := status.Files[expectedPath]
	if !exists {
		t.Fatalf("expected Files map to contain key %q, got keys: %v",
			expectedPath, mapKeys(status.Files))
	}
	if fileInfo.Diff == "" {
		t.Error("expected non-empty synthetic Diff for untracked file with spaces")
	}
}

// @covers AC-PLATFORM-WORKSPACE-GIT-STATUS-001.13, AC-PLATFORM-WORKSPACE-GIT-STATUS-001.14
func TestGetGitStatus_ExcludesUntrackedNodeModules(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)

	wt := NewWorkspaceTracker(repoDir, newTestLogger(t))
	t.Cleanup(wt.Stop)

	dependencyFiles := []string{
		"node_modules/root-package/index.js",
		"packages/app/node_modules/nested-package/index.js",
	}
	for _, filePath := range dependencyFiles {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repoDir, filePath)), 0o755); err != nil {
			t.Fatalf("failed to create dependency directory for %s: %v", filePath, err)
		}
		writeFile(t, repoDir, filePath, "dependency content\n")
	}
	const sourcePath = "src/untracked-source.ts"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(repoDir, sourcePath)), 0o755); err != nil {
		t.Fatalf("failed to create source directory: %v", err)
	}
	writeFile(t, repoDir, sourcePath, "export const source = true;\n")

	status, err := wt.getGitStatus(context.Background())
	if err != nil {
		t.Fatalf("failed to get git status: %v", err)
	}

	if len(status.Untracked) != 1 || status.Untracked[0] != sourcePath {
		t.Fatalf("untracked paths = %v, want only %q", status.Untracked, sourcePath)
	}
	if len(status.Files) != 1 {
		t.Fatalf("status files = %v, want only the ordinary source file", mapKeys(status.Files))
	}
	for filePath := range status.Files {
		if strings.Contains(filePath, "node_modules") {
			t.Fatalf("dependency path %q entered the status snapshot", filePath)
		}
	}
	fileInfo, ok := status.Files[sourcePath]
	if !ok {
		t.Fatalf("ordinary untracked source %q is missing from status", sourcePath)
	}
	if fileInfo.Status != "untracked" {
		t.Errorf("source status = %q, want untracked", fileInfo.Status)
	}
	if fileInfo.Diff == "" {
		t.Error("ordinary untracked source did not receive a synthetic diff")
	}
}

// @covers AC-PLATFORM-WORKSPACE-GIT-STATUS-001.14
func TestGetGitStatus_PreservesTrackedNodeModules(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)

	wt := NewWorkspaceTracker(repoDir, newTestLogger(t))
	t.Cleanup(wt.Stop)

	const trackedPath = "node_modules/checked-in-package/index.js"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(repoDir, trackedPath)), 0o755); err != nil {
		t.Fatalf("failed to create tracked dependency directory: %v", err)
	}
	writeFile(t, repoDir, trackedPath, "const version = 1;\n")
	runGit(t, repoDir, "add", "-f", trackedPath)
	runGit(t, repoDir, "commit", "-m", "Track dependency fixture")
	writeFile(t, repoDir, trackedPath, "const version = 2;\n")

	status, err := wt.getGitStatus(context.Background())
	if err != nil {
		t.Fatalf("failed to get git status: %v", err)
	}

	fileInfo, ok := status.Files[trackedPath]
	if !ok {
		t.Fatalf("tracked dependency path %q is missing from status; got %v", trackedPath, mapKeys(status.Files))
	}
	if fileInfo.Status != "modified" || fileInfo.Staged {
		t.Fatalf("tracked dependency status = %#v, want unstaged modified", fileInfo)
	}
	if fileInfo.Diff == "" {
		t.Error("tracked dependency did not receive a diff")
	}
}

func TestGetGitStatus_UsesConsistentIndexSnapshotAcrossTransitions(t *testing.T) {
	tests := []struct {
		name           string
		path           string
		setup          func(t *testing.T, repoDir, path string)
		betweenQueries func(t *testing.T, repoDir, path string)
		wantUntracked  []string
		wantFile       *types.FileInfo
	}{
		{
			name: "untracked to staged",
			path: "staged-between-status-queries.txt",
			setup: func(t *testing.T, repoDir, path string) {
				writeFile(t, repoDir, path, "staged after the first query\n")
			},
			betweenQueries: func(t *testing.T, repoDir, path string) {
				runGit(t, repoDir, "add", path)
			},
			wantUntracked: []string{"staged-between-status-queries.txt"},
			wantFile: &types.FileInfo{
				Path:   "staged-between-status-queries.txt",
				Status: fileStatusUntracked,
			},
		},
		{
			name: "tracked to untracked",
			path: "removed-from-index-between-status-queries.txt",
			setup: func(t *testing.T, repoDir, path string) {
				writeFile(t, repoDir, path, "tracked before the first query\n")
				runGit(t, repoDir, "add", path)
				runGit(t, repoDir, "commit", "-m", "Track transition fixture")
			},
			betweenQueries: func(t *testing.T, repoDir, path string) {
				runGit(t, repoDir, "rm", "--cached", path)
			},
			wantUntracked: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoDir, cleanup := setupTestRepo(t)
			t.Cleanup(cleanup)

			wt := NewWorkspaceTracker(repoDir, newTestLogger(t))
			t.Cleanup(wt.Stop)
			tt.setup(t, repoDir, tt.path)
			wt.gitStatusBetweenQueries = func(context.Context) {
				tt.betweenQueries(t, repoDir, tt.path)
			}

			update := types.GitStatusUpdate{Files: make(map[string]types.FileInfo)}
			if err := wt.parseGitStatusOutput(context.Background(), &update); err != nil {
				t.Fatalf("parseGitStatusOutput failed: %v", err)
			}

			if len(update.Untracked) != len(tt.wantUntracked) {
				t.Fatalf("untracked paths = %v, want %v", update.Untracked, tt.wantUntracked)
			}
			for i, wantPath := range tt.wantUntracked {
				if update.Untracked[i] != wantPath {
					t.Fatalf("untracked path %d = %q, want %q", i, update.Untracked[i], wantPath)
				}
			}

			if tt.wantFile == nil {
				if len(update.Files) != 0 {
					t.Fatalf("status files = %v, want no entries from the stable pre-removal view", mapKeys(update.Files))
				}
				return
			}
			fileInfo, ok := update.Files[tt.wantFile.Path]
			if !ok {
				t.Fatalf("stable transition view omitted %q", tt.wantFile.Path)
			}
			if fileInfo.Status != tt.wantFile.Status || fileInfo.Staged != tt.wantFile.Staged {
				t.Fatalf("file status = %#v, want %#v", fileInfo, *tt.wantFile)
			}
		})
	}
}

// TestGetGitStatus_FreshBypassesStaleCache simulates the bug class where the
// poll loop missed a HEAD change (paused mode, dropped tick) and left
// currentStatus.Files holding pre-commit entries. fresh=true must re-run
// `git status --porcelain` and publish ground truth to the shared cache.
func TestGetGitStatus_FreshBypassesStaleCache(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	t.Cleanup(wt.Stop)
	ctx := context.Background()

	// Commit a file so we have something to modify.
	writeFile(t, repoDir, "tracked.txt", "v1")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "add tracked")

	// Dirty the worktree and capture the status that will become the stale
	// cache snapshot. Seed the cache directly because GetGitStatus falls back
	// to a live read when the cache is empty, which cannot prove it was primed.
	writeFile(t, repoDir, "tracked.txt", "v2")
	cached, err := wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("capturing stale status failed: %v", err)
	}
	if _, ok := cached.Files["tracked.txt"]; !ok {
		t.Fatalf("expected captured status to contain modified tracked.txt; got Files=%v", mapKeys(cached.Files))
	}
	wt.mu.Lock()
	wt.currentStatus = cached
	wt.mu.Unlock()

	primed, err := wt.GetGitStatus(ctx, false)
	if err != nil {
		t.Fatalf("primed GetGitStatus failed: %v", err)
	}
	if _, ok := primed.Files["tracked.txt"]; !ok {
		t.Fatalf("expected seeded cache to contain tracked.txt; got Files=%v", mapKeys(primed.Files))
	}

	// Simulate the bug: commit the file but DO NOT refresh the tracker (this
	// is what happens when the poll loop is paused or drops a tick at the
	// exact moment HEAD moves).
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "commit v2")

	// Precondition: cache must still hold the pre-commit entry — confirms the
	// stale-cache scenario the fresh path is supposed to bypass.
	stale, err := wt.GetGitStatus(ctx, false)
	if err != nil {
		t.Fatalf("stale GetGitStatus failed: %v", err)
	}
	if _, ok := stale.Files["tracked.txt"]; !ok {
		t.Fatalf("expected cache to still hold pre-commit entry (test setup invalid); got Files=%v", mapKeys(stale.Files))
	}

	// fresh=true must bypass the cache and produce a clean status.
	fresh, err := wt.GetGitStatus(ctx, true)
	if err != nil {
		t.Fatalf("fresh GetGitStatus failed: %v", err)
	}
	if len(fresh.Files) != 0 {
		t.Errorf("fresh=true should reflect the clean worktree; got Files=%v", mapKeys(fresh.Files))
	}
	if len(fresh.Modified) != 0 {
		t.Errorf("fresh=true should produce empty Modified; got %v", fresh.Modified)
	}

	// Fresh reads use the same ordered publication path as polling. Cache replay
	// must now preserve the clean membership accepted above.
	afterFresh, err := wt.GetGitStatus(ctx, false)
	if err != nil {
		t.Fatalf("post-fresh GetGitStatus failed: %v", err)
	}
	if _, ok := afterFresh.Files["tracked.txt"]; ok {
		t.Errorf("fresh snapshot was not published to the cache; got stale Files=%v", mapKeys(afterFresh.Files))
	}
}

func TestGetGitStatusFreshReturnsBeforeBackgroundEnrichment(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()
	wt := NewWorkspaceTracker(repoDir, newTestLogger(t))
	t.Cleanup(wt.Stop)

	enrichmentStarted := make(chan struct{})
	releaseEnrichment := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(releaseEnrichment)
		}
	}()
	wt.gitStatusBeforeEnrich = func() {
		close(enrichmentStarted)
		<-releaseEnrichment
	}

	before := subproc.AdmissionSnapshot()
	type statusResult struct {
		status types.GitStatusUpdate
		err    error
	}
	result := make(chan statusResult, 1)
	go func() {
		status, err := wt.GetGitStatus(context.Background(), true)
		result <- statusResult{status: status, err: err}
	}()
	waitForSignal(t, enrichmentStarted, "background enrichment gate")
	var got statusResult
	select {
	case got = <-result:
	case <-time.After(3 * time.Second):
		t.Fatal("fresh status waited for background enrichment")
	}
	if got.err != nil {
		t.Fatalf("fresh GetGitStatus failed: %v", got.err)
	}
	if got.status.StatusState != gitStatusStateReady || !got.status.FilesComplete || got.status.DetailState != gitStatusDetailPending {
		t.Fatalf("fresh status = %+v, want complete membership with pending details", got.status)
	}
	after := subproc.AdmissionSnapshot()
	interactive := after.Classes[string(subproc.GitInteractive)].AcquireTotal -
		before.Classes[string(subproc.GitInteractive)].AcquireTotal
	background := after.Classes[string(subproc.GitBackground)].AcquireTotal -
		before.Classes[string(subproc.GitBackground)].AcquireTotal
	if interactive == 0 {
		t.Fatal("fresh status did not admit any interactive Git commands")
	}
	if background != 0 {
		t.Fatalf("basic status admitted %d background Git commands before enrichment was released", background)
	}
	close(releaseEnrichment)
	released = true
}

// mapKeys returns the keys of a map for diagnostic output.
func mapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// TestCarryAheadBehind covers the carry-forward fallback used when the
// ahead/behind git command fails (timeout, missing upstream). The contract:
// preserve prior counts when HEAD is unchanged, leave them zero when HEAD
// moved (the prior counts are stale by definition) or when prior is empty.
// TestGetGitStatus_RemoteAheadTracksUpstreamNotBaseBranch pins the fix for a
// production bug: push-detection (event_handlers_git.go) needs a signal that
// reaches zero once a branch is pushed. Ahead/Behind are deliberately
// base-branch-relative (see getAheadBehindCounts) and stay elevated for a
// real feature branch's entire life — pushing the branch doesn't move the
// base branch, so Ahead never reflects push state. RemoteAhead/RemoteBehind
// (relative to this branch's own @{upstream}) do reach zero on push, which
// is what this test proves end-to-end against a real git repo and remote.
func TestGetGitStatus_RemoteAheadTracksUpstreamNotBaseBranch(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	runGit(t, repoDir, "checkout", "-b", "feature/x")
	writeFile(t, repoDir, "feature.txt", "first change")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "first change")

	// No upstream yet for feature/x — RemoteBranch empty, RemoteAhead is
	// defined as 0 (nothing to compare against), even though there's a real
	// unpushed commit sitting locally.
	status, err := wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("getGitStatus (pre-push): %v", err)
	}
	if status.RemoteBranch != "" {
		t.Fatalf("expected no upstream before first push, got %q", status.RemoteBranch)
	}
	if status.RemoteAhead != 0 {
		t.Fatalf("RemoteAhead = %d, want 0 (no upstream to compare against)", status.RemoteAhead)
	}

	runGit(t, repoDir, "push", "-u", "origin", "feature/x")

	writeFile(t, repoDir, "feature.txt", "second change")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "second change")

	// One commit ahead of main from the first push, plus this second
	// unpushed commit: Ahead (vs main) = 2, RemoteAhead (vs upstream) = 1 —
	// the two diverge exactly as documented, proving Ahead alone could never
	// signal "just pushed" for a real feature branch.
	status, err = wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("getGitStatus (post-first-push, one unpushed commit): %v", err)
	}
	if status.Ahead != 2 {
		t.Fatalf("Ahead = %d, want 2 (both commits ahead of main)", status.Ahead)
	}
	if status.RemoteAhead != 1 {
		t.Fatalf("RemoteAhead = %d, want 1 (only the second commit is unpushed)", status.RemoteAhead)
	}

	runGit(t, repoDir, "push", "origin", "feature/x")

	// After the second push: RemoteAhead drops to 0 (the push-detection
	// signal), while Ahead stays at 2 (still 2 commits ahead of main —
	// pushing a feature branch never reduces its distance from main).
	status, err = wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("getGitStatus (post-second-push): %v", err)
	}
	if status.RemoteAhead != 0 {
		t.Fatalf("RemoteAhead = %d, want 0 after push", status.RemoteAhead)
	}
	if status.Ahead != 2 {
		t.Fatalf("Ahead = %d, want 2 (unchanged by push — still ahead of main)", status.Ahead)
	}
}

func TestCarryAheadBehind(t *testing.T) {
	head := "abc123"
	tests := []struct {
		name       string
		prior      types.GitStatusUpdate
		updateHead string
		wantAhead  int
		wantBehind int
	}{
		{
			name:       "same head preserves counts",
			prior:      types.GitStatusUpdate{HeadCommit: head, Ahead: 1, Behind: 3},
			updateHead: head,
			wantAhead:  1,
			wantBehind: 3,
		},
		{
			name:       "different head drops counts",
			prior:      types.GitStatusUpdate{HeadCommit: head, Ahead: 1, Behind: 3},
			updateHead: "def456",
			wantAhead:  0,
			wantBehind: 0,
		},
		{
			name:       "empty prior head no-op",
			prior:      types.GitStatusUpdate{Ahead: 9, Behind: 9},
			updateHead: head,
			wantAhead:  0,
			wantBehind: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			update := &types.GitStatusUpdate{HeadCommit: tt.updateHead}
			carryAheadBehind(update, tt.prior)
			if update.Ahead != tt.wantAhead || update.Behind != tt.wantBehind {
				t.Errorf("ahead/behind = %d/%d, want %d/%d", update.Ahead, update.Behind, tt.wantAhead, tt.wantBehind)
			}
		})
	}
}

func TestCarryRemoteAheadBehind(t *testing.T) {
	head := "abc123"
	tests := []struct {
		name       string
		prior      types.GitStatusUpdate
		updateHead string
		wantAhead  int
		wantBehind int
	}{
		{
			name:       "same head preserves counts",
			prior:      types.GitStatusUpdate{HeadCommit: head, RemoteAhead: 1, RemoteBehind: 3},
			updateHead: head,
			wantAhead:  1,
			wantBehind: 3,
		},
		{
			name:       "different head drops counts",
			prior:      types.GitStatusUpdate{HeadCommit: head, RemoteAhead: 1, RemoteBehind: 3},
			updateHead: "def456",
			wantAhead:  0,
			wantBehind: 0,
		},
		{
			name:       "empty prior head no-op",
			prior:      types.GitStatusUpdate{RemoteAhead: 9, RemoteBehind: 9},
			updateHead: head,
			wantAhead:  0,
			wantBehind: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			update := &types.GitStatusUpdate{HeadCommit: tt.updateHead}
			carryRemoteAheadBehind(update, tt.prior)
			if update.RemoteAhead != tt.wantAhead || update.RemoteBehind != tt.wantBehind {
				t.Errorf("remote ahead/behind = %d/%d, want %d/%d", update.RemoteAhead, update.RemoteBehind, tt.wantAhead, tt.wantBehind)
			}
		})
	}
}

func TestCarryRemoteSnapshot(t *testing.T) {
	const (
		localHead    = "local-head"
		remoteBranch = "origin/feature"
		remoteHead   = "remote-head"
	)
	tests := []struct {
		name             string
		prior            types.GitStatusUpdate
		update           types.GitStatusUpdate
		wantRemoteHead   string
		wantRemoteAhead  int
		wantRemoteBehind int
	}{
		{
			name: "same local and upstream identity preserves complete snapshot",
			prior: types.GitStatusUpdate{
				HeadCommit:       localHead,
				RemoteBranch:     remoteBranch,
				RemoteHeadCommit: remoteHead,
				RemoteAhead:      2,
				RemoteBehind:     1,
			},
			update:           types.GitStatusUpdate{HeadCommit: localHead, RemoteBranch: remoteBranch},
			wantRemoteHead:   remoteHead,
			wantRemoteAhead:  2,
			wantRemoteBehind: 1,
		},
		{
			name: "changed local head drops snapshot",
			prior: types.GitStatusUpdate{
				HeadCommit:       localHead,
				RemoteBranch:     remoteBranch,
				RemoteHeadCommit: remoteHead,
				RemoteAhead:      2,
				RemoteBehind:     1,
			},
			update: types.GitStatusUpdate{
				HeadCommit:   "new-local-head",
				RemoteBranch: remoteBranch,
			},
		},
		{
			name: "changed upstream identity drops snapshot",
			prior: types.GitStatusUpdate{
				HeadCommit:       localHead,
				RemoteBranch:     remoteBranch,
				RemoteHeadCommit: remoteHead,
				RemoteAhead:      2,
				RemoteBehind:     1,
			},
			update: types.GitStatusUpdate{
				HeadCommit:   localHead,
				RemoteBranch: "origin/other",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			update := tt.update
			carryRemoteSnapshot(&update, tt.prior)
			if update.RemoteHeadCommit != tt.wantRemoteHead || update.RemoteAhead != tt.wantRemoteAhead || update.RemoteBehind != tt.wantRemoteBehind {
				t.Fatalf("remote snapshot = %q/%d/%d, want %q/%d/%d", update.RemoteHeadCommit, update.RemoteAhead, update.RemoteBehind, tt.wantRemoteHead, tt.wantRemoteAhead, tt.wantRemoteBehind)
			}
		})
	}
}
