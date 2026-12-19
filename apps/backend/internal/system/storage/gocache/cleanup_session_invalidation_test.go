package gocache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// TestCleanupRetiresInvalidatedScanDuringRemoval covers a shard replaced after
// the pass was admitted. Removal must stop at the first identity mismatch, keep
// successful unlink accounting, report one stable issue, and drop the cursor.
func TestCleanupRetiresInvalidatedScanDuringRemoval(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 1)
	shardPath := filepath.Join(cachePath, "00")
	for _, name := range []string{"one", "two"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}
	rootHandle, err := provider.openValidatedCacheRoot(cachePath, false, cacheFilesystemIdentity)
	if err != nil {
		t.Fatalf("open cache root: %v", err)
	}
	session, err := newCleanupSessionWithRoot(
		cachePath, false, 1, "removal-invalidation-test", cacheFilesystemIdentity, rootHandle,
	)
	if err != nil {
		t.Fatalf("open cleanup session: %v", err)
	}
	provider.cleanupState = session
	if _, err := session.discover(context.Background(), cleanupEntryLimit); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if session.directories["00"] == nil || session.phase != cleanupDelete {
		t.Fatalf("session = %#v, want a retained shard cursor in the delete phase", session)
	}
	// The root artifact is discovered later than the shard, so add its planned
	// candidate explicitly. Successful removal through the root must survive the
	// later shard invalidation.
	rootArtifact := filepath.Join(cachePath, "root-artifact")
	writeCleanupFixture(t, rootArtifact, "rootbytes")
	artifactInfo, err := os.Stat(rootArtifact)
	if err != nil {
		t.Fatalf("stat root artifact: %v", err)
	}
	session.entries = append(
		[]cleanupEntry{{relative: "root-artifact", info: artifactInfo, bytes: int64(len("rootbytes"))}},
		session.entries...,
	)

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	writeCleanupFixture(t, filepath.Join(shardPath, "one"), "new")
	writeCleanupFixture(t, filepath.Join(shardPath, "two"), "new")

	result, err := provider.deleteCleanupPass(
		context.Background(), session, cachePath,
		&cleanupEntryBudget{remaining: cleanupEntryLimit}, CleanupResult{}, nil,
	)
	if err == nil || !result.Partial {
		t.Fatalf("invalidated pass = (%#v, %v), want a partial result", result, err)
	}
	if result.Reason != "cache_scan_invalidated" {
		t.Fatalf("invalidated pass reason = %q, want cache_scan_invalidated", result.Reason)
	}
	if len(result.Errors) != 1 || result.Errors[0] != "cache_parent_changed" {
		t.Fatalf("invalidated pass errors = %#v, want one cache_parent_changed issue", result.Errors)
	}
	if result.ReclaimedBytes != int64(len("rootbytes")) {
		t.Fatalf("invalidated pass reclaimed %d bytes, want %d", result.ReclaimedBytes, len("rootbytes"))
	}
	if provider.cleanupState != nil {
		t.Fatal("invalidated pass retained its stale cursor")
	}
	if data, err := os.ReadFile(filepath.Join(shardPath, "one")); err != nil || string(data) != "new" {
		t.Fatalf("replacement shard changed during invalidated removal: data=%q err=%v", data, err)
	}

	// The retired cursor must not replay the invalidated scan. The replacement
	// contains zero-byte entries, so a fresh pass draws no deletion authority.
	for _, name := range []string{"one", "two"} {
		if err := os.Remove(filepath.Join(shardPath, name)); err != nil {
			t.Fatalf("remove replacement file: %v", err)
		}
		writeCleanupFixture(t, filepath.Join(shardPath, name), "")
	}
	fresh, err := provider.Cleanup(context.Background())
	if err != nil || fresh.Partial || len(fresh.Errors) != 0 {
		t.Fatalf("fresh pass = (%#v, %v), want a clean below-threshold pass", fresh, err)
	}
	if fresh.ReclaimedBytes != 0 {
		t.Fatalf("fresh pass reclaimed %d bytes below the threshold", fresh.ReclaimedBytes)
	}
	for _, name := range []string{"one", "two"} {
		if _, err := os.Stat(filepath.Join(shardPath, name)); err != nil {
			t.Fatalf("below-threshold replacement file %s was removed: %v", name, err)
		}
	}
}

// TestCleanupCancelsRetainedValidationBeforeResume keeps a canceled invocation
// from restarting or deleting through retained frames.
func TestCleanupCancelsRetainedValidationBeforeResume(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	for _, name := range []string{"one", "two", "three"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}

	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 3, cacheFilesystemIdentity,
	)
	if err == nil || !first.Partial {
		t.Fatalf("first pass = (%#v, %v), want a retained entry-limit cursor", first, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	second, err := provider.cleanupContentsWithLimit(
		ctx, cachePath, false, 5, cleanupEntryLimit, cacheFilesystemIdentity,
	)
	if err == nil || !second.Partial {
		t.Fatalf("canceled resume = (%#v, %v), want a canceled result", second, err)
	}
	if !strings.Contains(strings.Join(second.Errors, ","), "cleanup_cancelled") {
		t.Fatalf("canceled resume errors = %#v, want cleanup_cancelled", second.Errors)
	}
	if provider.cleanupState != nil {
		t.Fatal("canceled resume retained its traversal cursor")
	}
	for _, name := range []string{"one", "two", "three"} {
		if _, err := os.Stat(filepath.Join(shardPath, name)); err != nil {
			t.Fatalf("canceled resume changed %s: %v", name, err)
		}
	}
}

// TestCleanupFailsClosedOnRetainedShardSymlink ensures an ordinary replacement
// restart never accepts a symlinked retained directory.
func TestCleanupFailsClosedOnRetainedShardSymlink(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	for _, name := range []string{"one", "two", "three"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}

	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 3, cacheFilesystemIdentity,
	)
	if err == nil || !first.Partial {
		t.Fatalf("first pass = (%#v, %v), want a retained entry-limit cursor", first, err)
	}

	external := t.TempDir()
	externalArtifact := filepath.Join(external, "external")
	writeCleanupFixture(t, externalArtifact, "external bytes")
	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	if err := os.Symlink(external, shardPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	second, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, cleanupEntryLimit, cacheFilesystemIdentity,
	)
	if err == nil || !second.Partial {
		t.Fatalf("symlinked replacement = (%#v, %v), want a closed safety failure", second, err)
	}
	if !strings.Contains(strings.Join(second.Errors, ","), "cache_root_changed") {
		t.Fatalf("symlinked replacement errors = %#v, want cache_root_changed", second.Errors)
	}
	if data, err := os.ReadFile(externalArtifact); err != nil || string(data) != "external bytes" {
		t.Fatalf("symlink target changed: data=%q err=%v", data, err)
	}
}

// TestCleanupFailsClosedWhenRetainedMountIdentityUnavailable keeps a valid
// directory but removes mount evidence between passes.
func TestCleanupFailsClosedWhenRetainedMountIdentityUnavailable(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	for _, name := range []string{"one", "two", "three"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}

	var failMount atomic.Bool
	identity := func(path string) (string, error) {
		if failMount.Load() && filepath.Base(path) == "00" {
			return "", errors.New("mount identity unavailable")
		}
		return cacheFilesystemIdentity(path)
	}

	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 3, identity,
	)
	if err == nil || !first.Partial {
		t.Fatalf("first pass = (%#v, %v), want a retained entry-limit cursor", first, err)
	}

	failMount.Store(true)
	second, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, cleanupEntryLimit, identity,
	)
	if err == nil || !second.Partial {
		t.Fatalf("unavailable mount identity = (%#v, %v), want a closed safety failure", second, err)
	}
	if !strings.Contains(strings.Join(second.Errors, ","), "cache_root_changed") {
		t.Fatalf("unavailable mount identity errors = %#v, want cache_root_changed", second.Errors)
	}
	for _, name := range []string{"one", "two", "three"} {
		if _, err := os.Stat(filepath.Join(shardPath, name)); err != nil {
			t.Fatalf("retained shard file %s changed: %v", name, err)
		}
	}
}
