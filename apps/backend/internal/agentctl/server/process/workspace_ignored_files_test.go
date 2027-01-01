package process

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types"
)

func writeIgnoredFixture(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newIgnoredRepo(t *testing.T, dir string) {
	t.Helper()
	initGitRepoAt(t, dir)
	writeIgnoredFixture(t, dir, ".gitignore", "out/\nnode_modules/\n*.log\n")
	writeIgnoredFixture(t, dir, "trk/out/keep", "tracked")
	writeIgnoredFixture(t, dir, "tracked.log", "tracked")
	runGit(t, dir, "add", "-f", ".gitignore", "trk/out/keep", "tracked.log")
	runGit(t, dir, "commit", "-m", "fixture")
}

func singleRepoManager(t *testing.T, dir string) *Manager {
	t.Helper()
	return &Manager{workspaceTracker: NewWorkspaceTrackerForRepo(dir, "", newTestLogger(t))}
}

func ignoredPaths(listing types.WorkspaceIgnoredFiles) []string {
	paths := make([]string, 0, len(listing.Entries))
	for _, entry := range listing.Entries {
		suffix := ""
		if entry.IsDir {
			suffix = "/"
		}
		paths = append(paths, entry.TreePath+suffix)
	}
	sort.Strings(paths)
	return paths
}

func flaggedPaths(node *types.FileTreeNode, out map[string]bool) {
	for _, child := range node.Children {
		// Tree paths use OS separators.
		out[filepath.ToSlash(child.Path)] = child.IsIgnored
		flaggedPaths(child, out)
	}
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-004.4
func TestIgnoredFilesListing(t *testing.T) {
	dir := t.TempDir()
	newIgnoredRepo(t, dir)
	writeIgnoredFixture(t, dir, "shots/out/a.png", "a")
	writeIgnoredFixture(t, dir, "trk/out/new", "new")
	writeIgnoredFixture(t, dir, "mixed/b.txt", "b")
	// A tab exercises NUL-separated parsing. Windows does not allow it in names.
	oddName := "mixed/c d\té.log"
	if runtime.GOOS == "windows" {
		oddName = "mixed/c d é.log"
	}
	writeIgnoredFixture(t, dir, oddName, "c")
	index := filepath.Join(dir, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	listing, err := singleRepoManager(t, dir).WorkspaceIgnoredEntries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{oddName, "shots/out/", "trk/out/new"}
	if got := ignoredPaths(listing); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("ignored = %q, want %q", got, want)
	}
	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("listing wrote the index")
	}
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-004.5
func TestIgnoredFilesListingLimit(t *testing.T) {
	dir := t.TempDir()
	newIgnoredRepo(t, dir)
	for i := 0; i <= maxIgnoredEntriesPerRepo; i++ {
		writeIgnoredFixture(t, dir, fmt.Sprintf("logs/%05d.log", i), "x")
	}
	writeIgnoredFixture(t, dir, "logs/keep.txt", "x")

	listing, err := singleRepoManager(t, dir).WorkspaceIgnoredEntries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != maxIgnoredEntriesPerRepo || len(listing.TruncatedRepositories) != 1 {
		t.Fatalf("entries=%d truncated=%v", len(listing.Entries), listing.TruncatedRepositories)
	}
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-003.4
func TestIgnoredFilesTree(t *testing.T) {
	dir := t.TempDir()
	newIgnoredRepo(t, dir)
	for i := 0; i <= maxIgnoredEntriesPerRepo; i++ {
		writeIgnoredFixture(t, dir, fmt.Sprintf("logs/%05d.log", i), "x")
	}
	writeIgnoredFixture(t, dir, "logs/keep.txt", "x")
	writeIgnoredFixture(t, dir, "trk/out/new", "new")
	writeIgnoredFixture(t, dir, "node_modules/p/i.js", "x")
	manager := singleRepoManager(t, dir)

	root, failed, err := manager.WorkspaceFileTree(context.Background(), "", 1, true)
	if err != nil || len(failed) != 0 {
		t.Fatalf("root: %v %v", err, failed)
	}
	flags := map[string]bool{}
	flaggedPaths(root, flags)
	if !flags["node_modules"] || flags["trk"] || flags["tracked.log"] || flags[".gitignore"] {
		t.Fatalf("root flags = %v", flags)
	}

	logs, _, err := manager.WorkspaceFileTree(context.Background(), "logs", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	flags = map[string]bool{}
	flaggedPaths(logs, flags)
	ignored := 0
	for _, isIgnored := range flags {
		if isIgnored {
			ignored++
		}
	}
	if ignored != maxIgnoredEntriesPerRepo+1 || flags["logs/keep.txt"] {
		t.Fatalf("ignored siblings = %d, keep = %v", ignored, flags["logs/keep.txt"])
	}

	out, _, err := manager.WorkspaceFileTree(context.Background(), "trk/out", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	flags = map[string]bool{}
	flaggedPaths(out, flags)
	if flags["trk/out/keep"] || !flags["trk/out/new"] {
		t.Fatalf("trk/out flags = %v", flags)
	}

	plain, _, err := manager.WorkspaceFileTree(context.Background(), "", 1, false)
	if err != nil {
		t.Fatal(err)
	}
	flags = map[string]bool{}
	flaggedPaths(plain, flags)
	if _, ok := flags["node_modules"]; ok {
		t.Fatal("default tree must keep skipping dependency folders")
	}
	for path, isIgnored := range flags {
		if isIgnored {
			t.Fatalf("default tree flagged %s", path)
		}
	}
}

func multiRepoIgnoredManager(t *testing.T) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"good", "bad"} {
		newIgnoredRepo(t, filepath.Join(root, name))
		writeIgnoredFixture(t, filepath.Join(root, name), "a.log", "x")
	}
	rootTracker := NewWorkspaceTrackerForRepo(root, "", newTestLogger(t))
	rootTracker.suppressGitPublication = true
	manager := &Manager{workspaceTracker: rootTracker, repoTrackers: []*WorkspaceTracker{
		NewWorkspaceTrackerForRepo(filepath.Join(root, "good"), "good", newTestLogger(t)),
		NewWorkspaceTrackerForRepo(filepath.Join(root, "bad"), "bad", newTestLogger(t)),
	}}
	return manager, root
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-004.3
func TestIgnoredFilesPartialFailure(t *testing.T) {
	manager, root := multiRepoIgnoredManager(t)
	writeIgnoredFixture(t, filepath.Join(root, "bad"), ".git/index", "not an index")

	listing, err := manager.WorkspaceIgnoredEntries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ignoredPaths(listing); fmt.Sprint(got) != fmt.Sprint([]string{"good/a.log"}) {
		t.Fatalf("ignored = %q", got)
	}
	if fmt.Sprint(listing.FailedRepositories) != fmt.Sprint([]string{"bad"}) {
		t.Fatalf("failed = %v", listing.FailedRepositories)
	}
	if listing.Entries[0].Path != "a.log" || listing.Entries[0].RepositoryName != "good" {
		t.Fatalf("entry = %+v", listing.Entries[0])
	}

	tree, failed, err := manager.WorkspaceFileTree(context.Background(), "", 2, true)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	flaggedPaths(tree, flags)
	if !flags["good/a.log"] || flags["bad/a.log"] || fmt.Sprint(failed) != "[bad]" {
		t.Fatalf("flags=%v failed=%v", flags, failed)
	}
	if _, ok := flags["bad/a.log"]; !ok {
		t.Fatal("failed repository nodes must still be returned")
	}
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-003.3
func TestIgnoredFilesSearch(t *testing.T) {
	dir := t.TempDir()
	newIgnoredRepo(t, dir)
	writeIgnoredFixture(t, dir, "shots/out/popover.png", "x")
	writeIgnoredFixture(t, dir, "node_modules/p/popover.js", "x")
	writeIgnoredFixture(t, dir, "popover.ts", "x")
	manager := singleRepoManager(t, dir)
	manager.workspaceTracker.updateFiles(context.Background())

	paths := func(includeIgnored bool) []string {
		results, truncated, err := manager.SearchWorkspaceFiles(context.Background(), "popover", 50, includeIgnored)
		if err != nil || truncated {
			t.Fatalf("search: %v truncated=%v", err, truncated)
		}
		out := []string{}
		for _, result := range results {
			out = append(out, result.Path)
		}
		sort.Strings(out)
		return out
	}
	if got := paths(false); fmt.Sprint(got) != fmt.Sprint([]string{"popover.ts"}) {
		t.Fatalf("default search = %v", got)
	}
	want := []string{"popover.ts", "shots/out/popover.png"}
	if got := paths(true); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("search with ignored = %v", got)
	}

	previous := maxIgnoredSearchFiles
	maxIgnoredSearchFiles = 0
	t.Cleanup(func() { maxIgnoredSearchFiles = previous })
	if _, truncated, err := manager.SearchWorkspaceFiles(context.Background(), "popover", 50, true); err != nil || !truncated {
		t.Fatalf("bounded search truncated=%v err=%v", truncated, err)
	}
}
