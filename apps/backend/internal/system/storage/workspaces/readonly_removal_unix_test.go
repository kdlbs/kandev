//go:build !windows

package workspaces

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/system/storage"
)

func skipWhenPermissionBitsAreIgnored(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permission bits")
	}
}

// writeReadOnlyTree builds the shape Bazel outputs and Go module caches leave
// behind: nested 0555 directories that contain 0444 files.
func writeReadOnlyTree(t *testing.T, root string) {
	t.Helper()
	nested := filepath.Join(root, "external", "module@v1.0.0", "pkg")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	for _, file := range []string{
		filepath.Join(root, "external", "module@v1.0.0", "go.mod"),
		filepath.Join(nested, "source.go"),
	} {
		if err := os.WriteFile(file, []byte("read-only"), 0o444); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	for _, dir := range []string{nested, filepath.Dir(nested), filepath.Join(root, "external")} {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatalf("Chmod: %v", err)
		}
	}
	t.Cleanup(func() { restoreOwnerWrite(root) })
}

func restoreOwnerWrite(root string) {
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			_ = os.Chmod(path, 0o755)
		}
		return nil
	})
}

// resolvedTempDir avoids platform temp roots behind symlinks, such as macOS
// /var, which no-follow traversal intentionally rejects.
func resolvedTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	return dir
}

func requireRemoved(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Lstat(%s) error = %v, want not exist", path, err)
	}
}

func TestRemoveDirectoryNoFollowRemovesOwnerReadOnlyTree(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	parent := resolvedTempDir(t)
	target := filepath.Join(parent, "workspace")
	writeReadOnlyTree(t, target)
	if err := os.Chmod(target, 0o555); err != nil {
		t.Fatalf("Chmod target: %v", err)
	}

	if err := RemoveDirectoryNoFollow(context.Background(), parent, target); err != nil {
		t.Fatalf("RemoveDirectoryNoFollow: %v", err)
	}
	requireRemoved(t, target)
}

func TestDirectoryHandleRemovesOwnerReadOnlyTree(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	parent := resolvedTempDir(t)
	target := filepath.Join(parent, "task_abc")
	writeReadOnlyTree(t, target)
	handle, err := OpenDirectoryNoFollow(parent, target)
	if err != nil {
		t.Fatalf("OpenDirectoryNoFollow: %v", err)
	}
	defer func() { _ = handle.Close() }()

	if err := handle.RemoveDirectory(context.Background()); err != nil {
		t.Fatalf("RemoveDirectory: %v", err)
	}
	requireRemoved(t, target)
}

func TestReadOnlyTreeRemovalLeavesSymlinkTargetUnchanged(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	parent := resolvedTempDir(t)
	target := filepath.Join(parent, "workspace")
	external := filepath.Join(t.TempDir(), "external-cache")
	if err := os.MkdirAll(external, 0o755); err != nil {
		t.Fatalf("MkdirAll external: %v", err)
	}
	keep := filepath.Join(external, "keep")
	if err := os.WriteFile(keep, []byte("external"), 0o444); err != nil {
		t.Fatalf("WriteFile external: %v", err)
	}
	if err := os.Chmod(external, 0o555); err != nil {
		t.Fatalf("Chmod external: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(external, 0o755) })
	writeReadOnlyTree(t, target)
	linkDir := filepath.Join(target, "external", "module@v1.0.0")
	if err := os.Chmod(linkDir, 0o755); err != nil {
		t.Fatalf("Chmod link dir: %v", err)
	}
	if err := os.Symlink(external, filepath.Join(linkDir, "cache-link")); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	if err := os.Chmod(linkDir, 0o555); err != nil {
		t.Fatalf("Chmod link dir: %v", err)
	}

	if err := RemoveDirectoryNoFollow(context.Background(), parent, target); err != nil {
		t.Fatalf("RemoveDirectoryNoFollow: %v", err)
	}
	requireRemoved(t, target)
	info, err := os.Stat(external)
	if err != nil {
		t.Fatalf("Stat external: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o555 {
		t.Fatalf("external directory mode = %o, want 555", got)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("external file removed: %v", err)
	}
}

func TestPermanentDeleteRemovesOwnerReadOnlyQuarantine(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	provider, root, store := newProviderFixture(t, Inventory{Complete: true}, nil)
	candidate := createOwnedCandidate(t, root, "bazel-task_abc", OwnershipMarker{
		TaskID: "bazel-task", TaskDirName: "bazel-task_abc", LayoutVersion: LayoutVersionSemantic,
	})
	writeReadOnlyTree(t, candidate)
	old := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(candidate, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if _, err := provider.Cleanup(context.Background()); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	entry := store.entries["entry-1"]
	t.Cleanup(func() { restoreOwnerWrite(entry.QuarantinePath) })
	provider.config.Now = func() time.Time { return entry.DeleteAfter }

	deleted, err := provider.PermanentDelete(context.Background(), entry.ID, storage.QuarantineConfirmationDelete)
	if err != nil {
		t.Fatalf("PermanentDelete: %v", err)
	}
	if deleted.State != storage.QuarantineStateDeleted {
		t.Fatalf("state = %q, want deleted", deleted.State)
	}
	requireRemoved(t, entry.QuarantinePath)
}

func writePopulatedNoSearchTree(t *testing.T, root string) {
	t.Helper()
	nested := filepath.Join(root, "cache", "no-search")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "artifact"), []byte("read-only"), 0o444); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Chmod(nested, 0o644); err != nil {
		t.Fatalf("Chmod nested: %v", err)
	}
	if err := os.Chmod(filepath.Dir(nested), 0o644); err != nil {
		t.Fatalf("Chmod parent: %v", err)
	}
	t.Cleanup(func() { restoreOwnerWrite(root) })
}

func TestRemoveDirectoryNoFollowRemovesPopulatedNoSearchTree(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	parent := resolvedTempDir(t)
	target := filepath.Join(parent, "workspace")
	writePopulatedNoSearchTree(t, target)

	if err := RemoveDirectoryNoFollow(context.Background(), parent, target); err != nil {
		t.Fatalf("RemoveDirectoryNoFollow: %v", err)
	}
	requireRemoved(t, target)
}

func TestDirectoryHandleRemovesPopulatedNoSearchTree(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	parent := resolvedTempDir(t)
	target := filepath.Join(parent, "task_abc")
	writePopulatedNoSearchTree(t, target)
	handle, err := OpenDirectoryNoFollow(parent, target)
	if err != nil {
		t.Fatalf("OpenDirectoryNoFollow: %v", err)
	}
	defer func() { _ = handle.Close() }()

	if err := handle.RemoveDirectory(context.Background()); err != nil {
		t.Fatalf("RemoveDirectory: %v", err)
	}
	requireRemoved(t, target)
}

func TestPermanentDeleteRemovesPopulatedNoSearchQuarantine(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	provider, root, store := newProviderFixture(t, Inventory{Complete: true}, nil)
	quarantinePath := filepath.Join(provider.config.TrashRoot, "tasks", "entry-1")
	writePopulatedNoSearchTree(t, quarantinePath)
	now := provider.config.Now()
	entry := storage.QuarantineEntry{
		ID:             "entry-1",
		ResourceType:   storage.ResourceTypeTaskWorkspace,
		TaskID:         "nosearch-task",
		OriginalPath:   filepath.Join(root, "nosearch-task_abc"),
		QuarantinePath: quarantinePath,
		SizeBytes:      9,
		State:          storage.QuarantineStateQuarantined,
		QuarantinedAt:  now.Add(-8 * 24 * time.Hour),
		DeleteAfter:    now,
	}
	if err := store.CreateQuarantineEntry(context.Background(), &entry); err != nil {
		t.Fatalf("CreateQuarantineEntry: %v", err)
	}

	deleted, err := provider.PermanentDelete(context.Background(), entry.ID, storage.QuarantineConfirmationDelete)
	if err != nil {
		t.Fatalf("PermanentDelete: %v", err)
	}
	if deleted.State != storage.QuarantineStateDeleted {
		t.Fatalf("state = %q, want deleted", deleted.State)
	}
	requireRemoved(t, entry.QuarantinePath)
}

func TestCleanupDependenciesRemovesPopulatedNoSearchTree(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	provider, root, _ := newProviderFixture(t, Inventory{
		Complete:        true,
		KnownTaskIDs:    map[string]struct{}{"dep-task": {}},
		ArchivedTaskIDs: map[string]struct{}{"dep-task": {}},
	}, nil)
	candidate := createOwnedCandidate(t, root, "dep-task_abc", OwnershipMarker{
		TaskID: "dep-task", TaskDirName: "dep-task_abc", LayoutVersion: LayoutVersionSemantic,
	})
	nodeModules := filepath.Join(candidate, "repo", "node_modules")
	writePopulatedNoSearchTree(t, nodeModules)

	result, err := provider.CleanupDependencies(context.Background())
	if err != nil {
		t.Fatalf("CleanupDependencies: %v", err)
	}
	if result.Directories != 1 {
		t.Fatalf("Directories = %d, want 1 (warnings=%v)", result.Directories, result.Warnings)
	}
	requireRemoved(t, nodeModules)
}

func TestPermanentDeleteSupportsSymlinkedHomeAncestor(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	base := resolvedTempDir(t)
	realParent := filepath.Join(base, "real-parent")
	linkParent := filepath.Join(base, "link-parent")
	home := filepath.Join(linkParent, "home")
	tasksRoot := filepath.Join(home, "tasks")
	trashRoot := filepath.Join(home, "trash")
	if err := os.MkdirAll(filepath.Join(realParent, "home", "tasks"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.Symlink(realParent, linkParent); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	store := newFakeQuarantineStore()
	now := time.Date(2026, time.July, 14, 0, 0, 0, 0, time.UTC)
	provider := New(Config{
		TasksRoot:   tasksRoot,
		TrashRoot:   trashRoot,
		Inventory:   fakeInventorySource{inventory: Inventory{Complete: true}},
		Store:       store,
		GracePeriod: 7 * 24 * time.Hour,
		Retention:   7 * 24 * time.Hour,
		Now:         func() time.Time { return now },
		NewID:       func() string { return "entry-1" },
	})
	candidate := createOwnedCandidate(t, tasksRoot, "symlink-home_abc", OwnershipMarker{
		TaskID: "symlink-home", TaskDirName: "symlink-home_abc", LayoutVersion: LayoutVersionSemantic,
	})
	writeReadOnlyTree(t, candidate)
	old := now.Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(candidate, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if _, err := provider.Cleanup(context.Background()); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	entry := store.entries["entry-1"]
	t.Cleanup(func() { restoreOwnerWrite(entry.QuarantinePath) })
	provider.config.Now = func() time.Time { return entry.DeleteAfter }

	deleted, err := provider.PermanentDelete(context.Background(), entry.ID, storage.QuarantineConfirmationDelete)
	if err != nil {
		t.Fatalf("PermanentDelete: %v", err)
	}
	if deleted.State != storage.QuarantineStateDeleted {
		t.Fatalf("state = %q, want deleted", deleted.State)
	}
	requireRemoved(t, entry.QuarantinePath)
}

func TestReadOnlyTreeRemovalLeavesOutsideParentUnchanged(t *testing.T) {
	skipWhenPermissionBitsAreIgnored(t)
	root := resolvedTempDir(t)
	outsideParent := filepath.Join(root, "outside-parent")
	target := filepath.Join(outsideParent, "workspace")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.Chmod(outsideParent, 0o555); err != nil {
		t.Fatalf("Chmod outsideParent: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(outsideParent, 0o755) })

	err := RemoveDirectoryNoFollow(context.Background(), root, target)
	if err == nil {
		t.Fatal("RemoveDirectoryNoFollow succeeded despite read-only outside parent")
	}
	info, statErr := os.Stat(outsideParent)
	if statErr != nil {
		t.Fatalf("Stat outsideParent: %v", statErr)
	}
	if got := info.Mode().Perm(); got != 0o555 {
		t.Fatalf("outsideParent mode = %o, want 555", got)
	}
}
