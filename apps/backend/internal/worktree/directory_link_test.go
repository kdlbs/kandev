package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
)

// canonicalTempDir resolves symlinks in t.TempDir() so tests hand production
// code a canonical owned control root (macOS /var -> /private/var).
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks(TempDir): %v", err)
	}
	return d
}

func TestCreateOwnedDirectoryLinkCreatesLiveLinkInsideOwnedRoot(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	target := filepath.Join(t.TempDir(), "source")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}

	link, err := CreateOwnedDirectoryLink(root, "source", target)
	if err != nil {
		t.Fatalf("CreateOwnedDirectoryLink: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(link, "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("read through link = %q, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(target, "live.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(link, "live.txt")); err != nil || string(got) != "two" {
		t.Fatalf("link is not live: %q, %v", got, err)
	}
}

func TestCreateOwnedDirectoryLinkRejectsCollision(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tasks", "task-1")
	target := t.TempDir()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "source"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateOwnedDirectoryLink(root, "source", target); err == nil {
		t.Fatal("CreateOwnedDirectoryLink succeeded for collision")
	}
}

func TestDirectoryLinkBatchContention(test *testing.T) {
	for _, different := range []bool{false, true} {
		synctest.Test(test, func(test *testing.T) {
			root, target := canonicalTempDir(test), canonicalTempDir(test)
			link := DirectoryLink{Root: root, Name: "shared", Target: target}
			entry := filepath.Join(root, link.Name)
			release, err := acquireWorktreeTargetPath(test.Context(), entry)
			require.NoError(test, err)
			defer release()
			result := make(chan error, 1)
			go func() { result <- CreateDirectoryLinks([]DirectoryLink{link}) }()
			synctest.Wait()
			if different {
				target = canonicalTempDir(test)
			}
			require.NoError(test, createPlatformDirectoryLink(target, entry))
			before, err := os.Lstat(entry)
			require.NoError(test, err)
			release()
			if different {
				require.Error(test, <-result)
			} else {
				require.NoError(test, <-result)
			}
			after, err := os.Lstat(entry)
			require.NoError(test, err)
			require.True(test, os.SameFile(before, after))
			_, err = CreateOwnedDirectoryLink(root, link.Name, target)
			require.Error(test, err)
		})
	}
}

func TestDirectoryLinkBatchRollback(test *testing.T) {
	root, target := canonicalTempDir(test), canonicalTempDir(test)
	shared := DirectoryLink{Root: root, Name: "existing", Target: target}
	created := DirectoryLink{Root: root, Name: "new", Target: target}
	conflict := DirectoryLink{Root: root, Name: "occupied", Target: target}
	seedOwnedDirectoryLink(test, root, shared.Name, target)
	require.NoError(test, os.Mkdir(filepath.Join(root, conflict.Name), 0o755))
	err := CreateDirectoryLinks([]DirectoryLink{shared, created, conflict})
	require.ErrorContains(test, err, conflict.Name)
	matches, err := linkTargetsRoot(target, filepath.Join(root, shared.Name))
	require.NoError(test, err)
	require.True(test, matches)
	_, err = os.Lstat(filepath.Join(root, created.Name))
	require.ErrorIs(test, err, os.ErrNotExist)
}

func TestDirectoryLinkBatchDoesNotPublishOverUserLink(test *testing.T) {
	root, target := canonicalTempDir(test), canonicalTempDir(test)
	path := filepath.Join(root, "shared")
	seedOwnedDirectoryLink(test, root, "shared", canonicalTempDir(test))
	before, err := os.Lstat(path)
	require.NoError(test, err)
	_, err = publishDirectoryLink(root, path, target)
	require.Error(test, err)
	after, err := os.Lstat(path)
	require.NoError(test, err)
	require.True(test, os.SameFile(before, after))
	entries, err := os.ReadDir(root)
	require.NoError(test, err)
	require.Len(test, entries, 1)
}

func TestDirectoryLinkBatchCaseVariants(test *testing.T) {
	root, target := canonicalTempDir(test), canonicalTempDir(test)
	first := DirectoryLink{Root: root, Name: "shared", Target: target}
	second := DirectoryLink{Root: root, Name: "SHARED", Target: target}
	seedOwnedDirectoryLink(test, root, first.Name, target)
	upper := filepath.Join(root, second.Name)
	if IsDirectoryLink(upper) {
		require.ErrorContains(test, CreateDirectoryLinks([]DirectoryLink{first, second}), "duplicate")
	} else {
		second.Target = canonicalTempDir(test)
		require.NoError(test, CreateDirectoryLinks([]DirectoryLink{first, second}))
	}
	for _, link := range []DirectoryLink{first, second} {
		matches, err := linkTargetsRoot(link.Target, filepath.Join(root, link.Name))
		require.NoError(test, err)
		require.True(test, matches)
	}
}

func TestDirectoryLinkCleanupSharesCaseVariantLock(test *testing.T) {
	synctest.Test(test, func(test *testing.T) {
		root, target := canonicalTempDir(test), canonicalTempDir(test)
		release, err := lockTaskDirectoryWorktrees(test.Context(), []*Worktree{
			{Path: filepath.Join(root, "shared")}, {Path: filepath.Join(root, "SHARED")},
		})
		require.NoError(test, err)
		result := make(chan error, 1)
		go func() {
			_, err := CreateOwnedDirectoryLink(root, "Shared", target)
			result <- err
		}()
		synctest.Wait()
		select {
		case err := <-result:
			release()
			test.Fatalf("writer returned while cleanup held the lock: %v", err)
		default:
		}
		release()
		require.NoError(test, <-result)
	})
}

func TestDirectoryLinkBatchHoldsLockThroughRollback(test *testing.T) {
	for _, replace := range []bool{false, true} {
		synctest.Test(test, func(test *testing.T) {
			root, target := canonicalTempDir(test), canonicalTempDir(test)
			shared := DirectoryLink{Root: root, Name: "one", Target: target}
			blocked := DirectoryLink{Root: root, Name: "two", Target: target}
			path := filepath.Join(root, shared.Name)
			conflict := filepath.Join(root, blocked.Name)
			release, err := acquireWorktreeTargetPath(test.Context(), conflict)
			require.NoError(test, err)
			defer release()
			first, second := make(chan error, 1), make(chan error, 1)
			go func() { first <- CreateDirectoryLinks([]DirectoryLink{blocked, shared}) }()
			synctest.Wait()
			require.True(test, IsDirectoryLink(path))
			follower := shared
			if !replace && IsDirectoryLink(filepath.Join(root, strings.ToUpper(shared.Name))) {
				follower.Name = strings.ToUpper(shared.Name)
			}
			go func() { second <- CreateDirectoryLinks([]DirectoryLink{follower}) }()
			synctest.Wait()
			select {
			case result := <-second:
				test.Fatalf("second batch returned before rollback: %v", result)
			default:
			}
			if replace {
				target = canonicalTempDir(test)
				require.NoError(test, os.Rename(path, path+"-old"))
				require.NoError(test, createPlatformDirectoryLink(target, path))
			}
			require.NoError(test, os.Mkdir(conflict, 0o755))
			release()
			require.ErrorContains(test, <-first, blocked.Name)
			if replace {
				require.Error(test, <-second)
			} else {
				require.NoError(test, <-second)
			}
			matches, err := linkTargetsRoot(target, path)
			require.NoError(test, err)
			require.True(test, matches)
		})
	}
}

func TestCreateOwnedDirectoryLinkRejectsSymlinkedControlAncestor(t *testing.T) {
	realBase := t.TempDir()
	linkBase := filepath.Join(t.TempDir(), "tasks")
	if err := os.Symlink(realBase, linkBase); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := CreateOwnedDirectoryLink(filepath.Join(linkBase, "task-1"), "source", t.TempDir()); err == nil {
		t.Fatal("CreateOwnedDirectoryLink accepted symlinked control ancestor")
	}
}

// seedOwnedDirectoryLink plants a link through the production creation path so
// the test exercises the same reparse point / symlink a real launch produced.
// Creation failure is fatal, not a skip: a directory junction needs no elevation
// on Windows and a symlink is always available on the Unix runners, so a failure
// here is a real regression rather than an unsupported platform.
func seedOwnedDirectoryLink(t *testing.T, root, name, target string) {
	t.Helper()
	if _, err := CreateOwnedDirectoryLink(root, name, target); err != nil {
		t.Fatalf("CreateOwnedDirectoryLink: %v", err)
	}
}

func testOwnedDirectoryLinkOwner() OwnedDirectoryLinkOwner {
	return OwnedDirectoryLinkOwner{TaskID: "task-1", TaskDirName: "task-1"}
}

func writeOwnershipMarker(t *testing.T, root string, owner OwnedDirectoryLinkOwner) {
	t.Helper()
	if err := storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: owner.TaskID, TaskDirName: owner.TaskDirName, LayoutVersion: storageworkspaces.LayoutVersionSemantic,
	}); err != nil {
		t.Fatalf("WriteOwnershipMarker: %v", err)
	}
}

// The predicate only reports. Every case below additionally asserts that the
// inspected entry is still on disk afterwards, since it may be a link the user
// or the repository keeps on purpose.
func TestIsSelfReferentialDirectoryLinkDetectsSelfLink(t *testing.T) {
	root := canonicalTempDir(t)
	seedOwnedDirectoryLink(t, root, "self", root)

	selfLink, err := IsSelfReferentialDirectoryLink(root, "self")
	if err != nil || !selfLink {
		t.Fatalf("IsSelfReferentialDirectoryLink = %v, %v; want true, nil", selfLink, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "self")); err != nil {
		t.Fatalf("entry was removed: %v", err)
	}
}

func TestIsSelfReferentialDirectoryLinkIgnoresForeignLink(t *testing.T) {
	root, target := canonicalTempDir(t), t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "source", target)

	selfLink, err := IsSelfReferentialDirectoryLink(root, "source")
	if err != nil || selfLink {
		t.Fatalf("IsSelfReferentialDirectoryLink = %v, %v; want false, nil", selfLink, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "source", "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("read through kept link = %q, %v", got, err)
	}
}

func TestIsSelfReferentialDirectoryLinkIgnoresRealDirectory(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "api")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}

	selfLink, err := IsSelfReferentialDirectoryLink(root, "api")
	if err != nil || selfLink {
		t.Fatalf("IsSelfReferentialDirectoryLink = %v, %v; want false, nil", selfLink, err)
	}
	if got, err := os.ReadFile(filepath.Join(real, "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("real directory content = %q, %v", got, err)
	}
}

func TestIsSelfReferentialDirectoryLinkIgnoresMissingEntry(t *testing.T) {
	selfLink, err := IsSelfReferentialDirectoryLink(t.TempDir(), "absent")
	if err != nil || selfLink {
		t.Fatalf("IsSelfReferentialDirectoryLink = %v, %v; want false, nil", selfLink, err)
	}
}

// Every relaunch and resume re-runs Ensure over unchanged links, so a second
// call must be a no-op. A path-text comparison rejected Windows junctions here
// because filepath.EvalSymlinks does not traverse them.
func TestEnsureOwnedDirectoryLinkIsIdempotent(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := EnsureOwnedDirectoryLink(root, "api", target, testOwnedDirectoryLinkOwner())
	if err != nil || !first.Created {
		t.Fatalf("first EnsureOwnedDirectoryLink: created=%v err=%v", first.Created, err)
	}

	second, err := EnsureOwnedDirectoryLink(root, "api", target, testOwnedDirectoryLinkOwner())
	if err != nil {
		t.Fatalf("second EnsureOwnedDirectoryLink: %v; an unchanged link must be reused", err)
	}
	if second.Created {
		t.Fatal("second EnsureOwnedDirectoryLink reported creation")
	}
	if second.Path != first.Path {
		t.Fatalf("second link = %q, want %q", second.Path, first.Path)
	}
	if got, err := os.ReadFile(filepath.Join(second.Path, "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("read through reused link = %q, %v", got, err)
	}
}

// A Kandev-owned task root is Kandev's to reconcile: an owned directory link is
// a pointer, not content, so a stale target left by an earlier launch must be
// repointed rather than wedging every launch and resume with a target mismatch.
func TestEnsureOwnedDirectoryLinkRepointsOwnedLinkOnMismatch(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	target, other := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "live.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "api", target)

	result, err := EnsureOwnedDirectoryLink(root, "api", other, testOwnedDirectoryLinkOwner())
	if err != nil {
		t.Fatalf("EnsureOwnedDirectoryLink repoint: %v", err)
	}
	if !result.Created {
		t.Fatal("EnsureOwnedDirectoryLink did not report a recreate on mismatch")
	}
	linkInfo, err := os.Stat(result.Path)
	if err != nil {
		t.Fatalf("stat repointed link: %v", err)
	}
	otherInfo, err := os.Stat(other)
	if err != nil {
		t.Fatalf("stat new target: %v", err)
	}
	if !os.SameFile(linkInfo, otherInfo) {
		t.Fatal("link was not repointed to the new target")
	}
	if got, err := os.ReadFile(filepath.Join(result.Path, "live.txt")); err != nil || string(got) != "two" {
		t.Fatalf("read through repointed link = %q, %v", got, err)
	}
}

func TestEnsureOwnedDirectoryLinkRepointsDanglingOwnedLink(t *testing.T) {
	root, owner := filepath.Join(canonicalTempDir(t), "tasks", "task-1"), testOwnedDirectoryLinkOwner()
	prior, target := t.TempDir(), t.TempDir()
	seedOwnedDirectoryLink(t, root, "api", prior)
	writeOwnershipMarker(t, root, owner)
	if err := os.RemoveAll(prior); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "live.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := EnsureOwnedDirectoryLink(root, "api", target, owner)
	if err != nil {
		t.Fatalf("EnsureOwnedDirectoryLink repoint dangling link: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(result.Path, "live.txt")); err != nil || string(got) != "new" {
		t.Fatalf("read through repaired link = %q, %v", got, err)
	}
}

func TestEnsureOwnedDirectoryLinkRepointsOwnedLinkWithMatchingMarker(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	current, other := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "live.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "api", current)
	writeOwnershipMarker(t, root, testOwnedDirectoryLinkOwner())

	result, err := EnsureOwnedDirectoryLink(root, "api", other, testOwnedDirectoryLinkOwner())
	if err != nil {
		t.Fatalf("EnsureOwnedDirectoryLink with matching marker: %v", err)
	}
	if !result.Created || result.PriorTarget == "" {
		t.Fatalf("result = %+v, want Created with a prior target", result)
	}
	if got, err := os.ReadFile(filepath.Join(result.Path, "live.txt")); err != nil || string(got) != "two" {
		t.Fatalf("read through matching-marker repoint = %q, %v", got, err)
	}
}

func TestEnsureOwnedDirectoryLinkRejectsMarkerConflictOnMismatch(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	current, other := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(current, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "live.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "api", current)
	writeOwnershipMarker(t, root, testOwnedDirectoryLinkOwner())

	_, err := EnsureOwnedDirectoryLink(root, "api", other, OwnedDirectoryLinkOwner{TaskID: "task-2", TaskDirName: "task-2"})
	if err == nil || !strings.Contains(err.Error(), errWorkspaceOwnershipMarkerConflict) {
		t.Fatalf("EnsureOwnedDirectoryLink error = %v, want marker conflict", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "api", "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("marker-conflict repoint disturbed original link = %q, %v", got, err)
	}
}

func TestEnsureOwnedDirectoryLinkRejectsTraversalBeforeRepoint(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	current, other := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(current, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "live.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "api", current)

	if _, err := EnsureOwnedDirectoryLink(root, "../api", other, testOwnedDirectoryLinkOwner()); err == nil {
		t.Fatal("EnsureOwnedDirectoryLink accepted a traversal entry name")
	}
	if got, err := os.ReadFile(filepath.Join(root, "api", "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("traversal attempt disturbed original link = %q, %v", got, err)
	}
}

func TestRemoveOwnedDirectoryLinkRemovesDirectoryLink(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	target := t.TempDir()
	seedOwnedDirectoryLink(t, root, "notes", target)

	if err := RemoveOwnedDirectoryLink(root, "notes"); err != nil {
		t.Fatalf("RemoveOwnedDirectoryLink: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "notes")); !os.IsNotExist(err) {
		t.Fatalf("removed directory link still exists: %v", err)
	}
}

func TestRemoveOwnedDirectoryLinkPreservesNonLinkEntry(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	path := filepath.Join(root, "notes")
	const contents = "user content"
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RemoveOwnedDirectoryLink(root, "notes"); err == nil {
		t.Fatal("RemoveOwnedDirectoryLink removed a non-link entry")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != contents {
		t.Fatalf("non-link entry = %q, %v; want it preserved", got, err)
	}
}

func TestEnsureOwnedDirectoryLinkKeepsOriginalLinkWhenReplacementTargetIsInvalid(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	current := t.TempDir()
	if err := os.WriteFile(filepath.Join(current, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "api", current)

	if _, err := EnsureOwnedDirectoryLink(root, "api", filepath.Join(t.TempDir(), "missing"), testOwnedDirectoryLinkOwner()); err == nil {
		t.Fatal("EnsureOwnedDirectoryLink accepted a missing replacement target")
	}
	if got, err := os.ReadFile(filepath.Join(root, "api", "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("failed replacement disturbed original link = %q, %v", got, err)
	}
}

func TestRestoreOwnedDirectoryLinkKeepsCurrentLinkWhenReplacementTargetIsInvalid(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	current := t.TempDir()
	if err := os.WriteFile(filepath.Join(current, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "api", current)

	if err := RestoreOwnedDirectoryLink(root, "api", filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("RestoreOwnedDirectoryLink accepted a missing replacement target")
	}
	if got, err := os.ReadFile(filepath.Join(root, "api", "live.txt")); err != nil || string(got) != "one" {
		t.Fatalf("failed restore disturbed current link = %q, %v", got, err)
	}
}

func TestRenameInspectedDirectoryLinkRejectsChangedEntry(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	current, other := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(current, "live.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "live.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedOwnedDirectoryLink(t, root, "api", current)
	inspected, err := os.Lstat(filepath.Join(root, "api"))
	if err != nil {
		t.Fatalf("Lstat(api): %v", err)
	}
	tempLink := filepath.Join(root, "api.tmp")
	if err := createPlatformDirectoryLink(other, tempLink); err != nil {
		t.Fatalf("create temp replacement link: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "api")); err != nil {
		t.Fatalf("remove original link: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "api"), 0o755); err != nil {
		t.Fatalf("create replacement directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "api", "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := renameInspectedDirectoryLink(tempLink, filepath.Join(root, "api"), inspected); err == nil {
		t.Fatal("renameInspectedDirectoryLink accepted a changed entry")
	}
	if got, err := os.ReadFile(filepath.Join(root, "api", "keep.txt")); err != nil || string(got) != "keep" {
		t.Fatalf("changed entry was disturbed = %q, %v", got, err)
	}
}

// A non-link entry (a real file or directory a reconcile did not create) is not
// Kandev's pointer to replace: it stays fail-closed and is never removed.
func TestEnsureOwnedDirectoryLinkRejectsNonLinkEntry(t *testing.T) {
	root := filepath.Join(canonicalTempDir(t), "tasks", "task-1")
	if err := os.MkdirAll(filepath.Join(root, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "api", "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := EnsureOwnedDirectoryLink(root, "api", t.TempDir(), testOwnedDirectoryLinkOwner()); err == nil {
		t.Fatal("EnsureOwnedDirectoryLink overwrote a non-link entry")
	}
	if got, err := os.ReadFile(filepath.Join(root, "api", "keep.txt")); err != nil || string(got) != "keep" {
		t.Fatalf("non-link entry was disturbed = %q, %v", got, err)
	}

	// A regular file occupying the entry name is likewise not Kandev's pointer to
	// replace: it stays fail-closed and its bytes must survive untouched.
	file := filepath.Join(root, "web")
	if err := os.WriteFile(file, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureOwnedDirectoryLink(root, "web", t.TempDir(), testOwnedDirectoryLinkOwner()); err == nil {
		t.Fatal("EnsureOwnedDirectoryLink overwrote a non-link file")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "keep" {
		t.Fatalf("non-link file was disturbed = %q, %v", got, err)
	}
}

func TestPreparationRootAcceptsFlatLayoutUnderSymlinkedAncestor(t *testing.T) {
	root := canonicalTempDir(t)
	realParent := filepath.Join(root, "actual")
	if err := os.Mkdir(realParent, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(realParent, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	base := filepath.Join(alias, "tasks")
	manager, err := NewManager(Config{Enabled: true, TasksBasePath: base}, nil, newTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "task")
	got, err := manager.PreparationRoot("task")
	if err != nil || got != want {
		t.Fatalf("preparation root = %q, %v; want %q", got, err, want)
	}
	if _, err := manager.PreparationRoot("../outside"); err == nil {
		t.Fatal("preparation root accepted an escaping name")
	}
}
