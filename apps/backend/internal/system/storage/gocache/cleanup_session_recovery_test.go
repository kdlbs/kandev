package gocache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
)

// TestCleanupRestartsRecreatedShardBeforeResume reproduces the incident where a
// bounded pass retained a shard frame, the shard was recreated, and every
// remaining candidate failed its parent identity check on resume.
func TestCleanupRestartsRecreatedShardBeforeResume(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	files := []string{"one", "two", "three"}
	for _, name := range files {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}

	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 3, cacheFilesystemIdentity,
	)
	if err == nil || !first.Partial || !strings.Contains(strings.Join(first.Errors, ","), "entry_limit_reached") {
		t.Fatalf("first pass = (%#v, %v), want a retained entry-limit cursor", first, err)
	}

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	for _, name := range files {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}

	second, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, cleanupEntryLimit, cacheFilesystemIdentity,
	)
	if err != nil || second.Partial {
		t.Fatalf("resumed pass = (%#v, %v), want a clean fresh-discovery pass", second, err)
	}
	if len(second.Errors) != 0 {
		t.Fatalf("resumed pass reported stale-scan errors: %#v", second.Errors)
	}
	if second.ReclaimedBytes != 4 {
		t.Fatalf("resumed pass reclaimed %d bytes, want 4 toward the target", second.ReclaimedBytes)
	}
	if second.BytesAfter == nil || *second.BytesAfter != 2 {
		t.Fatalf("resumed pass measured %v remaining bytes, want 2", second.BytesAfter)
	}
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(backup, name)); err != nil {
			t.Fatalf("retained shard file %s changed: %v", name, err)
		}
	}
	remaining := 0
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(shardPath, name)); err == nil {
			remaining++
		}
	}
	if remaining != 1 {
		t.Fatalf("replacement shard has %d files, want one whole file kept at the target", remaining)
	}
}

// TestCleanupPreservesRecreatedShardBelowThreshold proves that stale threshold
// authority is discarded: the retained scan crossed the configured threshold,
// but fresh discovery of the smaller replacement must not delete it.
func TestCleanupPreservesRecreatedShardBelowThreshold(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	original := map[string]string{"one": "xx", "two": "xx", "three": "xx"}
	for name, contents := range original {
		writeCleanupFixture(t, filepath.Join(shardPath, name), contents)
	}

	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 4, cacheFilesystemIdentity,
	)
	if err == nil || !first.Partial {
		t.Fatalf("first pass = (%#v, %v), want a retained entry-limit cursor", first, err)
	}
	if first.ReclaimedBytes != 0 {
		t.Fatalf("first pass reclaimed %d bytes without deletion budget", first.ReclaimedBytes)
	}
	session := provider.cleanupState
	if session == nil || session.phase != cleanupDiscover || session.traversalDone {
		t.Fatalf("session = %#v, want a retained incomplete discovery cursor", session)
	}
	if session.bytes != 6 {
		t.Fatalf("retained measurement = %d bytes, want 6", session.bytes)
	}

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	replacement := map[string]string{"one": "xx", "two": "x", "three": "x"}
	for name, contents := range replacement {
		writeCleanupFixture(t, filepath.Join(shardPath, name), contents)
	}

	second, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, cleanupEntryLimit, cacheFilesystemIdentity,
	)
	if err != nil || second.Partial || len(second.Errors) != 0 {
		t.Fatalf("resumed pass = (%#v, %v), want a clean pass below the threshold", second, err)
	}
	if second.BytesBefore != 4 {
		t.Fatalf("resumed pass measured %d bytes before cleanup, want fresh four-byte evidence", second.BytesBefore)
	}
	if second.BytesAfter == nil || *second.BytesAfter != 4 {
		t.Fatalf("resumed pass measured %v remaining bytes, want 4", second.BytesAfter)
	}
	if second.ReclaimedBytes != 0 {
		t.Fatalf("resumed pass reclaimed %d below-threshold bytes", second.ReclaimedBytes)
	}
	assertCleanupFixtures(t, shardPath, replacement)
	assertCleanupFixtures(t, backup, original)
}

// TestCleanupRestartsAfterReplacementFollowingPartialUnlink matches the
// incident: a retained pass had already unlinked eligible files, then the shard
// was recreated with below-threshold content.
func TestCleanupRestartsAfterReplacementFollowingPartialUnlink(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	original := map[string]string{
		"one": "xx", "two": "xx", "three": "xx", "four": "xx", "five": "xx",
	}
	for name, contents := range original {
		writeCleanupFixture(t, filepath.Join(shardPath, name), contents)
	}

	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 7, cacheFilesystemIdentity,
	)
	if err == nil || !first.Partial {
		t.Fatalf("first pass = (%#v, %v), want a retained partial-unlink cursor", first, err)
	}
	if first.ReclaimedBytes != 2 {
		t.Fatalf("first pass reclaimed %d bytes, want 2", first.ReclaimedBytes)
	}
	if !strings.Contains(strings.Join(first.Errors, ","), "entry_limit_reached") {
		t.Fatalf("first pass errors = %#v, want entry_limit_reached", first.Errors)
	}
	session := provider.cleanupState
	if session == nil || session.phase != cleanupDelete || session.nextDelete != 1 {
		t.Fatalf("session = %#v, want a delete cursor after one unlink", session)
	}
	if session.bytes != 10 || len(session.entries) != 4 {
		t.Fatalf("retained session = %#v, want ten measured bytes over four selected candidates", session)
	}

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	replacement := map[string]string{
		"one": "x", "two": "x", "three": "x", "four": "x", "five": "x",
	}
	for name, contents := range replacement {
		writeCleanupFixture(t, filepath.Join(shardPath, name), contents)
	}

	second, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, cleanupEntryLimit, cacheFilesystemIdentity,
	)
	if err != nil || second.Partial || len(second.Errors) != 0 {
		t.Fatalf("resumed pass = (%#v, %v), want fresh below-threshold discovery", second, err)
	}
	if second.BytesBefore != 5 || second.BytesAfter == nil || *second.BytesAfter != 5 {
		t.Fatalf(
			"resumed pass = (%d before, %v after), want fresh five-byte evidence",
			second.BytesBefore, second.BytesAfter,
		)
	}
	if second.ReclaimedBytes != 0 {
		t.Fatalf("resumed pass reclaimed %d below-threshold bytes", second.ReclaimedBytes)
	}
	assertCleanupFixtures(t, shardPath, replacement)
	assertCleanupFixtureCount(t, backup, 4, "xx")
}

// TestCleanupFailsClosedOnRetainedMountReplacement keeps a retained directory
// on a different mount from restarting as ordinary cache churn.
func TestCleanupFailsClosedOnRetainedMountReplacement(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	files := map[string]string{"one": "xx", "two": "xx", "three": "xx"}
	for name, contents := range files {
		writeCleanupFixture(t, filepath.Join(shardPath, name), contents)
	}
	var replacementMount atomic.Bool
	identity := func(path string) (string, error) {
		value, err := cacheFilesystemIdentity(path)
		if err != nil {
			return "", err
		}
		if replacementMount.Load() && filepath.Base(path) == "00" {
			return value + "\x00other-mount", nil
		}
		return value, nil
	}

	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 3, identity,
	)
	if err == nil || !first.Partial {
		t.Fatalf("first pass = (%#v, %v), want a retained entry-limit cursor", first, err)
	}

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	for name, contents := range files {
		writeCleanupFixture(t, filepath.Join(shardPath, name), contents)
	}
	replacementMount.Store(true)

	second, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, cleanupEntryLimit, identity,
	)
	if err == nil || !second.Partial {
		t.Fatalf("mount replacement = (%#v, %v), want a closed safety failure", second, err)
	}
	if !strings.Contains(strings.Join(second.Errors, ","), "cache_root_changed") {
		t.Fatalf("mount replacement errors = %#v, want cache_root_changed", second.Errors)
	}
	assertCleanupFixtures(t, shardPath, files)
	assertCleanupFixtures(t, backup, files)
}

// TestCleanupSkipsChangedCandidate covers a selected file replaced before unlink.
func TestCleanupSkipsChangedCandidate(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	files := []string{"one", "two", "three", "four"}
	for _, name := range files {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}

	rootHandle, err := provider.openValidatedCacheRoot(cachePath, false, cacheFilesystemIdentity)
	if err != nil {
		t.Fatalf("open cache root: %v", err)
	}
	session, err := newCleanupSessionWithRoot(
		cachePath, false, 5, "changed-candidate-invalidation-test", cacheFilesystemIdentity, rootHandle,
	)
	if err != nil {
		t.Fatalf("open cleanup session: %v", err)
	}
	provider.cleanupState = session
	if _, err := session.discover(context.Background(), cleanupEntryLimit); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if session.phase != cleanupDelete || len(session.entries) == 0 {
		t.Fatalf("session = %#v, want selected candidates", session)
	}
	selected := session.entries[0].relative
	replaced := filepath.Join(cachePath, selected)
	if err := os.Remove(replaced); err != nil {
		t.Fatalf("remove selected candidate: %v", err)
	}
	writeCleanupFixture(t, replaced, "new")

	result, err := provider.deleteCleanupPass(
		context.Background(), session, cachePath,
		&cleanupEntryBudget{remaining: cleanupEntryLimit}, CleanupResult{}, nil,
	)
	if err != nil || result.Partial {
		t.Fatalf("changed candidate = (%#v, %v), want a successful result", result, err)
	}
	if result.SkippedChangedCount != 1 {
		t.Fatalf("changed candidate count = %d, want 1", result.SkippedChangedCount)
	}
	if result.ReclaimedBytes != 4 {
		t.Fatalf("reclaimed bytes = %d, want 4 from the other planned files", result.ReclaimedBytes)
	}
	if result.BytesAfter == nil || *result.BytesAfter != 5 {
		t.Fatalf("bytes after = %v, want the replacement and unplanned file at the trigger", result.BytesAfter)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("changed candidate errors = %#v, want no failure", result.Errors)
	}
	if data, readErr := os.ReadFile(replaced); readErr != nil || string(data) != "new" {
		t.Fatalf("replacement sentinel changed: data=%q err=%v", data, readErr)
	}
	planned := make(map[string]struct{}, len(session.entries))
	for _, entry := range session.entries {
		planned[entry.relative] = struct{}{}
		if entry.relative == selected {
			continue
		}
		if _, readErr := os.Stat(filepath.Join(cachePath, entry.relative)); !os.IsNotExist(readErr) {
			t.Fatalf("planned entry %q still exists: %v", entry.relative, readErr)
		}
	}
	for _, name := range files {
		relative := filepath.Join("00", name)
		if _, ok := planned[relative]; ok {
			continue
		}
		unplanned := filepath.Join(cachePath, relative)
		if data, readErr := os.ReadFile(unplanned); readErr != nil || string(data) != "xx" {
			t.Fatalf("unplanned file %q changed: data=%q err=%v", relative, data, readErr)
		}
	}
}

func TestExplicitCleanupStopsAfterThreeStaleScanRestarts(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	for _, name := range []string{"one", "two", "three"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}
	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 3, cacheFilesystemIdentity,
	)
	if err == nil || !first.Partial || provider.cleanupState == nil {
		t.Fatalf("first pass = (%#v, %v), want a retained scan", first, err)
	}
	provider.cleanupState.scanRestarts = manualCleanupScanRestartLimit

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	for _, name := range []string{"one", "two", "three"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "new")
	}
	rootHandle, err := provider.openValidatedCacheRoot(cachePath, false, cacheFilesystemIdentity)
	if err != nil {
		t.Fatalf("open replacement cache root: %v", err)
	}
	result, err := provider.cleanupContentsWithPreparedRoot(
		context.Background(), cachePath, false, 5, cleanupEntryLimit,
		"filesystem", cacheFilesystemIdentity, rootHandle,
		manualCleanupScanRestartLimit, manualCleanupScanRestartLimit,
	)
	if !errors.Is(err, errCleanupRestartLimit) || result.Reason != cleanupReasonRestartLimit {
		t.Fatalf("restart-limit result = (%#v, %v), want a safe stop", result, err)
	}
	if result.Partial {
		t.Fatalf("restart-limit result is partial: %#v", result)
	}
	if provider.cleanupState != nil {
		t.Fatal("restart-limit stop retained the stale scan")
	}
	for _, name := range []string{"one", "two", "three"} {
		if data, readErr := os.ReadFile(filepath.Join(shardPath, name)); readErr != nil || string(data) != "new" {
			t.Fatalf("replacement file %s changed: data=%q err=%v", name, data, readErr)
		}
	}
}

func TestNewExplicitCleanupGetsFreshStaleScanRestartBudget(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 5)
	shardPath := filepath.Join(cachePath, "00")
	for _, name := range []string{"one", "two", "three"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "xx")
	}
	first, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, false, 5, 3, cacheFilesystemIdentity,
	)
	if err == nil || !first.Partial || provider.cleanupState == nil {
		t.Fatalf("first pass = (%#v, %v), want a retained scan", first, err)
	}
	provider.cleanupState.scanRestarts = manualCleanupScanRestartLimit

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	for _, name := range []string{"one", "two", "three"} {
		writeCleanupFixture(t, filepath.Join(shardPath, name), "new")
	}

	result, err := provider.CleanupExplicit(context.Background())
	if err != nil || result.Partial || result.Reason == cleanupReasonRestartLimit {
		t.Fatalf("new explicit cleanup = (%#v, %v), want a fresh restart budget", result, err)
	}
	if result.scanRestarts != 1 {
		t.Fatalf("scan restarts = %d, want one restart in the new request", result.scanRestarts)
	}
	if provider.cleanupState != nil {
		t.Fatal("completed explicit cleanup retained its scan")
	}
}

// TestCleanupRetiresDisappearedParentInvalidation covers a retained parent
// directory removed between passes while a discovered candidate remains.
func TestCleanupRetiresDisappearedParentInvalidation(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 1)
	shardPath := filepath.Join(cachePath, "00")
	writeCleanupFixture(t, filepath.Join(shardPath, "one"), "xx")
	writeCleanupFixture(t, filepath.Join(shardPath, "two"), "xx")

	rootHandle, err := provider.openValidatedCacheRoot(cachePath, false, cacheFilesystemIdentity)
	if err != nil {
		t.Fatalf("open cache root: %v", err)
	}
	session, err := newCleanupSessionWithRoot(
		cachePath, false, 1, "disappeared-parent-test", cacheFilesystemIdentity, rootHandle,
	)
	if err != nil {
		t.Fatalf("open cleanup session: %v", err)
	}
	provider.cleanupState = session
	if _, err := session.discover(context.Background(), cleanupEntryLimit); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if session.phase != cleanupDelete || len(session.entries) == 0 {
		t.Fatalf("session = %#v, want a retained delete candidate", session)
	}
	if err := os.RemoveAll(shardPath); err != nil {
		t.Fatalf("remove retained shard: %v", err)
	}

	result, err := provider.deleteCleanupPass(
		context.Background(), session, cachePath,
		&cleanupEntryBudget{remaining: cleanupEntryLimit}, CleanupResult{}, nil,
	)
	if err == nil || !result.Partial {
		t.Fatalf("disappeared parent = (%#v, %v), want a partial result", result, err)
	}
	if result.Reason != "cache_scan_invalidated" {
		t.Fatalf("disappeared parent reason = %q, want cache_scan_invalidated", result.Reason)
	}
	if len(result.Errors) != 1 || result.Errors[0] != "cache_parent_changed" {
		t.Fatalf("disappeared parent errors = %#v, want one cache_parent_changed issue", result.Errors)
	}
	if provider.cleanupState != nil {
		t.Fatal("disappeared parent retained its stale cursor")
	}
}

// TestCleanupRetiresDirectoryRemovalInvalidation covers invalidation detected
// while removing a nested directory frame.
func TestCleanupRetiresDirectoryRemovalInvalidation(t *testing.T) {
	provider, cachePath := newManagedCacheForCleanupTest(t, 1)
	shardPath := filepath.Join(cachePath, "00")
	nestedPath := filepath.Join(shardPath, "sub")
	writeCleanupFixture(t, filepath.Join(nestedPath, "artifact"), "xx")

	rootHandle, err := provider.openValidatedCacheRoot(cachePath, false, cacheFilesystemIdentity)
	if err != nil {
		t.Fatalf("open cache root: %v", err)
	}
	session, err := newCleanupSessionWithRoot(
		cachePath, false, 1, "directory-invalidation-test", cacheFilesystemIdentity, rootHandle,
	)
	if err != nil {
		t.Fatalf("open cleanup session: %v", err)
	}
	provider.cleanupState = session
	if _, err := session.discover(context.Background(), cleanupEntryLimit); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if session.phase != cleanupDelete || len(session.entries) == 0 || session.directories[filepath.Join("00", "sub")] == nil {
		t.Fatalf("session = %#v, want a nested directory ready for pruning", session)
	}
	session.entries = nil
	session.nextDelete = 0

	backup := filepath.Join(t.TempDir(), "00")
	if err := os.Rename(shardPath, backup); err != nil {
		t.Fatalf("move retained shard: %v", err)
	}
	writeCleanupFixture(t, filepath.Join(nestedPath, "artifact"), "new")

	result, err := provider.deleteCleanupPass(
		context.Background(), session, cachePath,
		&cleanupEntryBudget{remaining: cleanupEntryLimit}, CleanupResult{}, nil,
	)
	if err == nil || !result.Partial {
		t.Fatalf("directory invalidation = (%#v, %v), want a partial result", result, err)
	}
	if result.Reason != "cache_scan_invalidated" {
		t.Fatalf("directory invalidation reason = %q, want cache_scan_invalidated", result.Reason)
	}
	if len(result.Errors) != 1 || result.Errors[0] != "cache_parent_changed" {
		t.Fatalf("directory invalidation errors = %#v, want one cache_parent_changed issue", result.Errors)
	}
	if provider.cleanupState != nil {
		t.Fatal("directory invalidation retained its stale cursor")
	}
}

// TestCleanupRetainsInvalidationIssueWhenSamplesFull keeps the stable issue
// when the bounded sample is already full.
func TestCleanupRetainsInvalidationIssueWhenSamplesFull(t *testing.T) {
	session := &cleanupSession{}
	for index := 0; index < cleanupIssueLimit; index++ {
		session.issues = append(session.issues, "entry_delete_failed")
	}
	session.retireInvalidatedScan()

	if !session.scanInvalidated {
		t.Fatal("invalidation was not recorded")
	}
	if len(session.issues) != cleanupIssueLimit {
		t.Fatalf("issues = %#v, want a bounded sample", session.issues)
	}
	count := 0
	for _, issue := range session.issues {
		if issue == "cache_parent_changed" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("issues = %#v, want one cache_parent_changed marker", session.issues)
	}
}

func newSmallBudgetReplacementProvider(
	t *testing.T,
) (*Provider, string, func() (CleanupResult, error)) {
	t.Helper()
	now := time.Now()
	cachePath := t.TempDir()
	for _, name := range []string{"a", "b", "c", "d"} {
		writeCleanupFixtureAt(
			t, filepath.Join(cachePath, name, "x"), strings.Repeat("x", 30), now.Add(-8*time.Hour),
		)
	}
	provider, _ := newRetentionTestProvider(
		t, 100, cachePath, now,
		func(context.Context, string) (metrics.DiskCapacity, error) {
			return metrics.DiskCapacity{TotalBytes: 100, AvailableBytes: 50}, nil
		},
	)
	cleanup := func() (CleanupResult, error) {
		return provider.cleanupContentsWithLimit(
			context.Background(), cachePath, true, 100, 2, cacheFilesystemIdentity,
		)
	}
	return provider, cachePath, cleanup
}

func replaceShardWithEmptyDirectory(t *testing.T, cachePath, name string) {
	t.Helper()
	shardPath := filepath.Join(cachePath, name)
	if err := os.Rename(shardPath, filepath.Join(t.TempDir(), name+"-removed")); err != nil {
		t.Fatalf("move replaced shard: %v", err)
	}
	if err := os.Mkdir(shardPath, 0o700); err != nil {
		t.Fatalf("create empty replacement shard: %v", err)
	}
}

func assertReplacementPreservesBelowThreshold(
	t *testing.T,
	provider *Provider,
	cachePath string,
	cleanup func() (CleanupResult, error),
	replaceWhen func(*cleanupSession) bool,
) {
	t.Helper()
	replaced := false
	for pass := 0; pass < 20; pass++ {
		result, err := cleanup()
		if result.ReclaimedBytes != 0 {
			t.Fatalf("pass %d reclaimed %d bytes below the trigger: %#v", pass, result.ReclaimedBytes, result)
		}
		if !replaced && provider.cleanupState != nil && replaceWhen(provider.cleanupState) {
			replaceShardWithEmptyDirectory(t, cachePath, "b")
			replaced = true
		}
		if err != nil && !result.Partial {
			t.Fatalf("pass %d = (%#v, %v), want partial progress or clean completion", pass, result, err)
		}
		if err == nil && !result.Partial {
			if result.BytesBefore != 90 || result.BytesAfter == nil || *result.BytesAfter != 90 {
				t.Fatalf("clean readback = %#v, want 90 bytes before and after", result)
			}
			for _, name := range []string{"a", "c", "d"} {
				data, readErr := os.ReadFile(filepath.Join(cachePath, name, "x"))
				if readErr != nil || len(data) != 30 {
					t.Fatalf("protected shard %s changed: len=%d err=%v", name, len(data), readErr)
				}
			}
			entries, readErr := os.ReadDir(filepath.Join(cachePath, "b"))
			if readErr != nil || len(entries) != 0 {
				t.Fatalf("replacement shard changed: entries=%d err=%v", len(entries), readErr)
			}
			return
		}
	}
	if !replaced {
		t.Fatal("replacement predicate never matched a retained cleanup state")
	}
	t.Fatal("retained validation did not complete under the small budget")
}

// TestCleanupValidatesDirectoriesDiscoveredAfterResume ensures a retained
// scan does not authorize deletion from stale totals after a directory was
// added after earlier validation and later replaced under a small budget.
func TestCleanupValidatesDirectoriesDiscoveredAfterResume(t *testing.T) {
	provider, cachePath, cleanup := newSmallBudgetReplacementProvider(t)
	passes := 0
	assertReplacementPreservesBelowThreshold(t, provider, cachePath, cleanup, func(*cleanupSession) bool {
		passes++
		return passes == 3
	})
}

// TestCleanupDetectsShardReplacementBeforeDeletionAuthority replaces a shard
// while retained discovery validation is paused and again when validation is
// complete but no unlink has run yet, selecting the moment from state.
func TestCleanupDetectsShardReplacementBeforeDeletionAuthority(t *testing.T) {
	t.Run("paused directory validation", func(t *testing.T) {
		provider, cachePath, cleanup := newSmallBudgetReplacementProvider(t)
		assertReplacementPreservesBelowThreshold(t, provider, cachePath, cleanup, func(state *cleanupSession) bool {
			return state.validationActive && state.validationCursor > 0 &&
				state.validationCursor < len(state.directoryOrder)
		})
	})
	t.Run("validated before first unlink", func(t *testing.T) {
		provider, cachePath, cleanup := newSmallBudgetReplacementProvider(t)
		assertReplacementPreservesBelowThreshold(t, provider, cachePath, cleanup, func(state *cleanupSession) bool {
			return state.directoriesValidated && state.nextDelete == 0 && len(state.entries) > 0
		})
	})
}

func assertCleanupFixtureCount(t *testing.T, root string, wantCount int, wantContents string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read fixture directory: %v", err)
	}
	if len(entries) != wantCount {
		t.Fatalf("fixture directory has %d entries, want %d", len(entries), wantCount)
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil || string(data) != wantContents {
			t.Fatalf("fixture %s changed: data=%q err=%v", entry.Name(), data, err)
		}
	}
}

func assertCleanupFixtures(t *testing.T, root string, fixtures map[string]string) {
	t.Helper()
	for name, want := range fixtures {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(data) != want {
			t.Fatalf("fixture %s changed: data=%q err=%v", name, data, err)
		}
	}
}
