package gocache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
)

func TestCleanupHotProtection(t *testing.T) {
	scanTime := time.Date(2026, 12, 18, 12, 30, 0, 0, time.UTC)
	states := []struct {
		name             string
		usage            func(context.Context, string) (metrics.DiskCapacity, error)
		wantReclaimed    int64
		wantRemaining    int64
		wantPartial      bool
		wantHotProtected bool
	}{
		{
			name:             "normal capacity preserves hot-only excess",
			usage:            diskCapacityFunc(metrics.DiskCapacity{TotalBytes: 1000, AvailableBytes: 500}, nil),
			wantReclaimed:    0,
			wantRemaining:    130,
			wantPartial:      false,
			wantHotProtected: true,
		},
		{
			name:             "unavailable capacity stays conservative",
			usage:            diskCapacityFunc(metrics.DiskCapacity{}, errors.New("capacity unavailable")),
			wantReclaimed:    0,
			wantRemaining:    130,
			wantPartial:      false,
			wantHotProtected: true,
		},
		{
			name:             "critical capacity may release hot entries",
			usage:            diskCapacityFunc(metrics.DiskCapacity{TotalBytes: 1000, AvailableBytes: 99}, nil),
			wantReclaimed:    60,
			wantRemaining:    70,
			wantPartial:      false,
			wantHotProtected: false,
		},
	}
	for _, state := range states {
		t.Run(state.name, func(t *testing.T) {
			cachePath := filepath.Join(t.TempDir(), "adopted-cache")
			if err := os.MkdirAll(cachePath, 0o700); err != nil {
				t.Fatal(err)
			}
			writeCleanupFixtureAt(
				t, filepath.Join(cachePath, "fuzz", "seed"), strings.Repeat("f", 20),
				scanTime.Add(-8*time.Hour),
			)
			writeCleanupFixtureAt(
				t, filepath.Join(cachePath, "00", "hot-a"), strings.Repeat("a", 30),
				scanTime.Add(-50*time.Minute),
			)
			// Keep both eviction candidates in the older hour bucket so the
			// expected survivors do not depend on directory traversal order.
			writeCleanupFixtureAt(
				t, filepath.Join(cachePath, "01", "hot-b"), strings.Repeat("b", 30),
				scanTime.Add(-40*time.Minute),
			)
			writeCleanupFixtureAt(
				t, filepath.Join(cachePath, "01", "hot-c"), strings.Repeat("c", 70),
				scanTime.Add(-5*time.Minute),
			)
			provider, _ := newRetentionTestProvider(t, 100, cachePath, scanTime, state.usage)
			result, err := provider.cleanupContentsWithLimit(
				context.Background(), cachePath, true, 100, cleanupEntryLimit, cacheFilesystemIdentity,
			)
			if state.wantPartial {
				if err == nil || !result.Partial {
					t.Fatalf("cleanup = (%#v, %v), want partial result", result, err)
				}
				if result.Reason != cleanupReasonTargetUnmet {
					t.Fatalf("reason = %q, want %q", result.Reason, cleanupReasonTargetUnmet)
				}
			} else if err != nil || result.Partial {
				t.Fatalf("cleanup = (%#v, %v), want clean completion", result, err)
			}
			if result.HotProtected != state.wantHotProtected {
				t.Fatalf("hot protected = %v, want %v", result.HotProtected, state.wantHotProtected)
			}
			if state.wantHotProtected && (result.CanContinue == nil || *result.CanContinue) {
				t.Fatalf("can continue = %v, want false when hot files are the only cause", result.CanContinue)
			}
			if result.ReclaimedBytes != state.wantReclaimed {
				t.Fatalf("reclaimed bytes = %d, want %d", result.ReclaimedBytes, state.wantReclaimed)
			}
			if result.BytesAfter == nil || *result.BytesAfter != state.wantRemaining {
				t.Fatalf("remaining bytes = %v, want %d", result.BytesAfter, state.wantRemaining)
			}
			hotA := filepath.Join(cachePath, "00", "hot-a")
			hotB := filepath.Join(cachePath, "01", "hot-b")
			hotC := filepath.Join(cachePath, "01", "hot-c")
			if state.wantReclaimed == 0 {
				for _, path := range []string{hotA, hotB, hotC} {
					if _, statErr := os.Stat(path); statErr != nil {
						t.Fatalf("protected entry %s disappeared: %v", path, statErr)
					}
				}
			} else {
				for _, path := range []string{hotA, hotB} {
					if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
						t.Fatalf("eligible hot entry %s remains: %v", path, statErr)
					}
				}
				if data, readErr := os.ReadFile(hotC); readErr != nil || string(data) != strings.Repeat("c", 70) {
					t.Fatalf("remaining hot entry changed: data=%q err=%v", data, readErr)
				}
			}
			if data, readErr := os.ReadFile(filepath.Join(cachePath, "fuzz", "seed")); readErr != nil || string(data) != strings.Repeat("f", 20) {
				t.Fatalf("fuzz corpus changed: data=%q err=%v", data, readErr)
			}
		})
	}
}

func TestCleanupHotProtectionRevalidatesCapacity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		recovered func() (metrics.DiskCapacity, error)
	}{
		{
			name: "recovered capacity",
			recovered: func() (metrics.DiskCapacity, error) {
				return metrics.DiskCapacity{TotalBytes: 100, AvailableBytes: 50}, nil
			},
		},
		{
			name: "unknown capacity",
			recovered: func() (metrics.DiskCapacity, error) {
				return metrics.DiskCapacity{}, errors.New("capacity unavailable")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			cachePath := t.TempDir()
			for _, name := range []string{"a", "b", "c", "d"} {
				writeCleanupFixtureAt(
					t, filepath.Join(cachePath, name), strings.Repeat("x", 50),
					now.Add(-time.Minute),
				)
			}
			calls := 0
			restored := false
			usage := func(context.Context, string) (metrics.DiskCapacity, error) {
				calls++
				if restored {
					return tc.recovered()
				}
				return metrics.DiskCapacity{TotalBytes: 100, AvailableBytes: 5}, nil
			}
			provider, _ := newRetentionTestProvider(t, 100, cachePath, now, usage)
			for pass := 0; pass < 12; pass++ {
				result, err := provider.cleanupContentsWithLimit(
					context.Background(), cachePath, true, 100, 1, cacheFilesystemIdentity,
				)
				if restored && result.ReclaimedBytes > 0 {
					t.Fatalf("pass %d removed hot data after %s: %#v err=%v", pass, tc.name, result, err)
				}
				if calls > 0 && !restored {
					restored = true
				}
				if !result.Partial {
					break
				}
			}
			if !restored {
				t.Fatal("capacity was never observed")
			}
			entries, err := os.ReadDir(cachePath)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "recovered capacity" && len(entries) != 3 {
				t.Fatalf("remaining entries = %d, want one emergency removal and three protected hot entries", len(entries))
			}
		})
	}
}
