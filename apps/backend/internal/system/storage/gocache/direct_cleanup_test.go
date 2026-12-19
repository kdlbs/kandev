package gocache

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
	"github.com/kandev/kandev/internal/system/storage"
)

func TestCleanupDeletesContentsWithoutQuarantine(t *testing.T) {
	home := t.TempDir()
	settings := storage.DefaultSettings()
	settings.GoCache.Enabled = true
	settings.GoCache.MaxBytes = 1
	provider := New(Config{
		HomeDir:  home,
		TrashDir: filepath.Join(home, "trash"),
		Settings: staticSettings{settings: settings},
	})
	environment, err := provider.ExecutionEnvironment(context.Background())
	if err != nil {
		t.Fatalf("ExecutionEnvironment: %v", err)
	}
	cachePath := environment["GOCACHE"]
	artifact := filepath.Join(cachePath, "00", "compiled-artifact")
	writeCleanupFixture(t, artifact, "compiled bytes")

	result, err := provider.Cleanup(context.Background())
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(artifact); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache artifact still exists: %v", err)
	}
	if info, err := os.Stat(filepath.Join(cachePath, "00")); err != nil || !info.IsDir() {
		t.Fatalf("Go cache shard directory was not preserved: info=%v err=%v", info, err)
	}
	if !hasValidMarker(cachePath) {
		t.Fatal("cleanup did not preserve the ownership marker")
	}
	if result.QuarantineEntry != nil {
		t.Fatalf("cleanup created a quarantine entry: %#v", result.QuarantineEntry)
	}
	if _, err := os.Stat(filepath.Join(home, "trash", "go-cache")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup created Go-cache trash: %v", err)
	}
}

func diskCapacityFunc(capacity metrics.DiskCapacity, err error) func(context.Context, string) (metrics.DiskCapacity, error) {
	return func(context.Context, string) (metrics.DiskCapacity, error) {
		return capacity, err
	}
}

func newRetentionTestProvider(
	t *testing.T,
	maxBytes int64,
	adoptedPath string,
	scanTime time.Time,
	usage func(context.Context, string) (metrics.DiskCapacity, error),
) (*Provider, storage.StorageMaintenanceSettings) {
	t.Helper()
	home := t.TempDir()
	settings := storage.DefaultSettings()
	settings.GoCache.Enabled = true
	settings.GoCache.MaxBytes = maxBytes
	if adoptedPath != "" {
		settings.GoCache.AdoptedPath = adoptedPath
	}
	provider := New(Config{
		HomeDir: home, TrashDir: filepath.Join(home, "trash"),
		Settings: staticSettings{settings: settings},
	})
	provider.now = func() time.Time { return scanTime }
	if usage != nil {
		provider.diskUsage = usage
	}
	return provider, settings
}

func seedRetentionFixture(t *testing.T, cachePath string, scanTime time.Time) []string {
	t.Helper()
	if err := os.MkdirAll(cachePath, 0o700); err != nil {
		t.Fatal(err)
	}
	writeCleanupFixtureAt(t, filepath.Join(cachePath, "00", "old-a"), strings.Repeat("a", 20), scanTime.Add(-4*time.Hour))
	writeCleanupFixtureAt(t, filepath.Join(cachePath, "01", "old-b"), strings.Repeat("b", 20), scanTime.Add(-3*time.Hour))
	recent := make([]string, 0, 7)
	for index := 0; index < 7; index++ {
		relative := filepath.Join("02", "recent-"+string(rune('a'+index)))
		recent = append(recent, relative)
		writeCleanupFixtureAt(
			t, filepath.Join(cachePath, relative), strings.Repeat(string(rune('A'+index)), 10),
			scanTime.Add(-10*time.Minute).Add(time.Duration(index)*time.Second),
		)
	}
	return recent
}

func assertRetentionContents(t *testing.T, cachePath string, recent []string) {
	t.Helper()
	for _, removed := range []string{filepath.Join("00", "old-a"), filepath.Join("01", "old-b")} {
		if _, err := os.Stat(filepath.Join(cachePath, removed)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("old cache entry %s remains: %v", removed, err)
		}
	}
	for index, relative := range recent {
		data, err := os.ReadFile(filepath.Join(cachePath, relative))
		want := strings.Repeat(string(rune('A'+index)), 10)
		if err != nil || string(data) != want {
			t.Fatalf("recent cache entry %s changed: data=%q err=%v", relative, data, err)
		}
	}
}

func TestCleanupRetention(t *testing.T) {
	scanTime := time.Date(2026, 12, 18, 12, 30, 0, 0, time.UTC)
	normalCapacity := diskCapacityFunc(metrics.DiskCapacity{TotalBytes: 1000, AvailableBytes: 500}, nil)

	t.Run("bounded passes reclaim older entries to the 75 percent goal", func(t *testing.T) {
		cachePath := filepath.Join(t.TempDir(), "adopted-cache")
		recent := seedRetentionFixture(t, cachePath, scanTime)
		provider, _ := newRetentionTestProvider(t, 100, cachePath, scanTime, normalCapacity)
		var reclaimed int64
		var measuredAfter *int64
		for pass := 0; pass < 20; pass++ {
			result, err := provider.cleanupContentsWithLimit(
				context.Background(), cachePath, true, 100, 3, cacheFilesystemIdentity,
			)
			reclaimed += result.ReclaimedBytes
			if result.BytesAfter != nil {
				measuredAfter = result.BytesAfter
			}
			if !result.Partial && err == nil {
				break
			}
			if pass == 19 {
				t.Fatalf("cleanup did not complete within bounded passes: %#v err=%v", result, err)
			}
		}
		if reclaimed != 40 {
			t.Fatalf("reclaimed bytes = %d, want 40", reclaimed)
		}
		if measuredAfter == nil || *measuredAfter != 70 {
			t.Fatalf("measured remaining bytes = %v, want 70", measuredAfter)
		}
		assertRetentionContents(t, cachePath, recent)
	})

	t.Run("equality at the trigger deletes nothing", func(t *testing.T) {
		cachePath := filepath.Join(t.TempDir(), "adopted-cache")
		recent := seedRetentionFixture(t, cachePath, scanTime)
		if err := os.Remove(filepath.Join(cachePath, "00", "old-a")); err != nil {
			t.Fatal(err)
		}
		writeCleanupFixtureAt(t, filepath.Join(cachePath, "00", "old-a"), strings.Repeat("a", 10), scanTime.Add(-4*time.Hour))

		provider, _ := newRetentionTestProvider(t, 100, cachePath, scanTime, normalCapacity)
		result, err := provider.cleanupContentsWithLimit(
			context.Background(), cachePath, true, 100, cleanupEntryLimit, cacheFilesystemIdentity,
		)
		if err != nil || result.Partial || result.ReclaimedBytes != 0 || len(result.Errors) != 0 {
			t.Fatalf("equality cleanup = (%#v, %v), want a clean no-op", result, err)
		}
		if result.BytesBefore != 100 || result.BytesAfter == nil || *result.BytesAfter != 100 {
			t.Fatalf("equality measurements = %#v, want 100 before and after", result)
		}
		if _, err := os.Stat(filepath.Join(cachePath, "00", "old-a")); err != nil {
			t.Fatalf("equality cleanup removed old-a: %v", err)
		}
		if _, err := os.Stat(filepath.Join(cachePath, "01", "old-b")); err != nil {
			t.Fatalf("equality cleanup removed old-b: %v", err)
		}
		for _, relative := range recent {
			if _, err := os.Stat(filepath.Join(cachePath, relative)); err != nil {
				t.Fatalf("equality cleanup removed recent entry %s: %v", relative, err)
			}
		}
	})

	for _, explicit := range []bool{false, true} {
		t.Run(map[bool]string{false: "scheduled", true: "explicit"}[explicit], func(t *testing.T) {
			cachePath := filepath.Join(t.TempDir(), "adopted-cache")
			recent := seedRetentionFixture(t, cachePath, scanTime)
			provider, settings := newRetentionTestProvider(t, 100, cachePath, scanTime, normalCapacity)
			settings.GoCache.Enabled = !explicit
			provider.config.Settings = staticSettings{settings: settings}

			var result CleanupResult
			var err error
			if explicit {
				result, err = provider.CleanupExplicitWithSettings(context.Background(), settings)
			} else {
				result, err = provider.CleanupWithSettings(context.Background(), settings)
			}
			if err != nil || result.Partial || result.ReclaimedBytes != 40 {
				t.Fatalf("cleanup = (%#v, %v), want clean 40-byte reclamation", result, err)
			}
			if result.BytesBefore != 110 || result.BytesAfter == nil || *result.BytesAfter != 70 {
				t.Fatalf("cleanup measurements = %#v, want 110 before and 70 after", result)
			}
			assertRetentionContents(t, cachePath, recent)
		})
	}
}

func TestCleanupRetentionCapacityBoundary(t *testing.T) {
	states := []struct {
		name     string
		capacity metrics.DiskCapacity
		want     bool
	}{
		{"ten percent available is not critical", metrics.DiskCapacity{TotalBytes: 1000, AvailableBytes: 100}, false},
		{"below ten percent is critical", metrics.DiskCapacity{TotalBytes: 1000, AvailableBytes: 99}, true},
		{"unknown total is not critical", metrics.DiskCapacity{TotalBytes: 0, AvailableBytes: 0}, false},
		{"full disk is critical", metrics.DiskCapacity{TotalBytes: 1000, AvailableBytes: 0}, true},
	}
	for _, state := range states {
		t.Run(state.name, func(t *testing.T) {
			if got := cleanupCapacityCritical(state.capacity); got != state.want {
				t.Fatalf("cleanupCapacityCritical(%#v) = %v, want %v", state.capacity, got, state.want)
			}
		})
	}
}

func TestCleanupRetentionTargetBytes(t *testing.T) {
	for maxBytes, want := range map[int64]int64{1: 0, 5: 3, 6: 4, 60 << 30: 45 << 30, 100: 75} {
		if got := retentionTargetBytes(maxBytes); got != want {
			t.Fatalf("retentionTargetBytes(%d) = %d, want %d", maxBytes, got, want)
		}
	}
}

type cleanupTestFileInfo struct {
	size    int64
	modTime time.Time
}

func (i cleanupTestFileInfo) Name() string { return "candidate" }
func (i cleanupTestFileInfo) Size() int64  { return i.size }
func (i cleanupTestFileInfo) Mode() os.FileMode {
	return 0o600
}
func (i cleanupTestFileInfo) ModTime() time.Time { return i.modTime }
func (i cleanupTestFileInfo) IsDir() bool        { return false }
func (i cleanupTestFileInfo) Sys() any           { return nil }

func TestCleanupCandidateWindowKeepsColdEntryInHotBucket(t *testing.T) {
	scanTime := time.Date(2026, 12, 18, 12, 30, 0, 0, time.UTC)
	session := &cleanupSession{scanTime: scanTime}
	hotModTime := scanTime.Add(-50 * time.Minute)
	for index := 0; index < cleanupCandidateLimit; index++ {
		session.trackCandidate(
			fmt.Sprintf("hot-%d", index),
			cleanupTestFileInfo{size: 1, modTime: hotModTime},
		)
	}
	session.trackCandidate(
		"cold",
		cleanupTestFileInfo{size: 200_000, modTime: scanTime.Add(-80 * time.Minute)},
	)

	candidates := sortedCleanupCandidates(session.candidates)
	if len(candidates) != cleanupCandidateLimit {
		t.Fatalf("retained candidates = %d, want %d", len(candidates), cleanupCandidateLimit)
	}
	for _, candidate := range candidates {
		if candidate.entry.relative == "cold" {
			return
		}
	}
	t.Fatal("cold candidate sharing the hot bucket was evicted from the bounded window")
}

func TestCleanupTargetUnmetReasonUsesFinalMeasurement(t *testing.T) {
	bytesAfter := func(value int64) *int64 { return &value }
	tests := []struct {
		name           string
		session        cleanupSession
		result         CleanupResult
		wantReason     string
		wantIssue      string
		wantErrorCount int
	}{
		{
			name: "complete measurement at target ignores stale selection flag",
			session: cleanupSession{
				targetBytes: 75, selectionUnmet: true, selectionHotProtected: true,
			},
			result: CleanupResult{BytesAfter: bytesAfter(70)},
		},
		{
			name: "complete measurement above target reports unmet target",
			session: cleanupSession{
				targetBytes: 75,
			},
			result:         CleanupResult{BytesAfter: bytesAfter(80)},
			wantReason:     cleanupReasonTargetUnmet,
			wantIssue:      cleanupIssueTargetUnmet,
			wantErrorCount: 1,
		},
		{
			name: "complete measurement above target preserves hot protection",
			session: cleanupSession{
				targetBytes: 75, selectionUnmet: true, selectionHotProtected: true,
			},
			result:         CleanupResult{BytesAfter: bytesAfter(80)},
			wantReason:     cleanupReasonTargetUnmet,
			wantIssue:      cleanupIssueHotProtected,
			wantErrorCount: 1,
		},
		{
			name: "unavailable measurement falls back to selection state",
			session: cleanupSession{
				targetBytes: 75, selectionUnmet: true,
			},
			result:         cleanupResultNoMeasurement(),
			wantReason:     cleanupReasonTargetUnmet,
			wantIssue:      cleanupIssueTargetUnmet,
			wantErrorCount: 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cleanupTargetUnmetReason(&test.session, &test.result)
			if test.result.Reason != test.wantReason {
				t.Fatalf("reason = %q, want %q", test.result.Reason, test.wantReason)
			}
			if len(test.result.Errors) != test.wantErrorCount {
				t.Fatalf("errors = %#v, want %d entries", test.result.Errors, test.wantErrorCount)
			}
			if test.wantIssue != "" && test.result.Errors[0] != test.wantIssue {
				t.Fatalf("errors = %#v, want %q", test.result.Errors, test.wantIssue)
			}
		})
	}
}

func cleanupResultNoMeasurement() CleanupResult {
	return CleanupResult{}
}

func TestCleanupRetentionUnmetTargetPreservesHotEntries(t *testing.T) {
	scanTime := time.Date(2026, 12, 18, 12, 30, 0, 0, time.UTC)
	normal := diskCapacityFunc(metrics.DiskCapacity{TotalBytes: 1000, AvailableBytes: 500}, nil)
	cachePath := filepath.Join(t.TempDir(), "adopted-cache")
	if err := os.MkdirAll(cachePath, 0o700); err != nil {
		t.Fatal(err)
	}
	writeCleanupFixtureAt(t, filepath.Join(cachePath, "00", "cold"), strings.Repeat("c", 20), scanTime.Add(-4*time.Hour))
	writeCleanupFixtureAt(t, filepath.Join(cachePath, "00", "hot-a"), strings.Repeat("h", 15), scanTime.Add(-50*time.Minute))
	writeCleanupFixtureAt(t, filepath.Join(cachePath, "01", "hot-b"), strings.Repeat("H", 75), scanTime.Add(-10*time.Minute))
	provider, _ := newRetentionTestProvider(t, 100, cachePath, scanTime, normal)
	result, err := provider.cleanupContentsWithLimit(
		context.Background(), cachePath, true, 100, cleanupEntryLimit, cacheFilesystemIdentity,
	)
	if err == nil || !result.Partial {
		t.Fatalf("normal-capacity retention = (%#v, %v), want partial hot protection", result, err)
	}
	if result.Reason != cleanupReasonTargetUnmet ||
		!strings.Contains(strings.Join(result.Errors, ","), cleanupIssueHotProtected) {
		t.Fatalf("normal-capacity retention reasons = %#v, want hot target unmet", result)
	}
	if _, statErr := os.Stat(filepath.Join(cachePath, "00", "cold")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("cold entry remains: %v", statErr)
	}
	hotFixtures := map[string]struct {
		directory string
		contents  string
	}{
		"hot-a": {directory: "00", contents: strings.Repeat("h", 15)},
		"hot-b": {directory: "01", contents: strings.Repeat("H", 75)},
	}
	for name, fixture := range hotFixtures {
		data, readErr := os.ReadFile(filepath.Join(cachePath, fixture.directory, name))
		if readErr != nil || string(data) != fixture.contents {
			t.Fatalf("hot entry %s changed: data=%q err=%v", name, data, readErr)
		}
	}
	if result.BytesAfter == nil || *result.BytesAfter != 90 {
		t.Fatalf("normal-capacity remaining = %v, want 90", result.BytesAfter)
	}
}
