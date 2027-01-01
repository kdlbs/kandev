package backendapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/activity"
	storagepkg "github.com/kandev/kandev/internal/system/storage"
	"github.com/kandev/kandev/internal/system/storage/gocache"
)

type countingQuarantinePurger struct {
	mu    sync.Mutex
	calls int
}

func (p *countingQuarantinePurger) Purge(
	context.Context, storagepkg.QuarantinePurgeScope, string,
) (storagepkg.QuarantinePurgeResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return storagepkg.QuarantinePurgeResult{}, nil
}

func (p *countingQuarantinePurger) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func TestStorageMaintenanceGoCacheContinuation(t *testing.T) {
	ctx := context.Background()
	settingsStore, store := newStorageMaintenanceStores(t)
	if _, err := settingsStore.SaveSettings(ctx, func() storagepkg.StorageMaintenanceSettings {
		value := storagepkg.DefaultSettings()
		value.Enabled = true
		value.CheckIntervalHours = 1
		value.IdleForMinutes = 1
		value.Enabled = true
		value.Workspaces.Enabled = false
		value.KandevContainers.Enabled = false
		value.TemporaryArtifacts.Enabled = false
		value.GoCache.Enabled = true
		value.GoCache.MaxBytes = storagepkg.MinCacheBytes
		return value
	}()); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	home := t.TempDir()
	goCache := gocache.New(gocache.Config{
		HomeDir: home, TrashDir: filepath.Join(home, "trash"),
		Settings: settingsStore, Mutations: storagepkg.NewMutationGate(), EntryLimit: 5,
	})
	environment, err := goCache.ExecutionEnvironment(ctx)
	if err != nil {
		t.Fatalf("ExecutionEnvironment: %v", err)
	}
	cachePath := environment["GOCACHE"]
	now := time.Now()
	files := []string{"oldest", "middle", "newest"}
	for index, name := range files {
		path := filepath.Join(cachePath, "00", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := file.Truncate(400 << 20); err != nil {
			_ = file.Close()
			t.Fatal(err)
		}
		_ = file.Close()
		modified := now.Add(-time.Duration(3-index) * time.Hour)
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	quarantine := &countingQuarantinePurger{}
	providers := storageCleanupProviders(settingsStore, nil, goCache, nil, quarantine, nil)
	current := time.Now()
	coordinator := activity.NewCoordinator(activity.Options{
		Now: func() time.Time { return current },
	})
	current = current.Add(2 * time.Hour)
	runner := storagepkg.NewRunner(storagepkg.RunnerConfig{
		Activity: coordinator, Store: store, Providers: providers,
	})
	fullTimers := make(chan chan time.Time, 4)
	continuationTimers := make(chan chan time.Time, 4)
	scheduler := storagepkg.NewScheduler(settingsStore, runner, storagepkg.SchedulerOptions{
		After: func(delay time.Duration) <-chan time.Time {
			channel := make(chan time.Time, 1)
			switch delay {
			case 30 * time.Second:
				continuationTimers <- channel
			case time.Hour:
				fullTimers <- channel
			default:
				t.Errorf("unexpected scheduler delay %s", delay)
			}
			return channel
		},
	})
	if err := scheduler.Start(ctx); err != nil {
		t.Fatalf("Start scheduler: %v", err)
	}
	defer scheduler.Stop()

	firstTimer := <-fullTimers
	firstTimer <- time.Now()
	waitForTerminalRuns(t, store, 1)
	nextTimer := waitForTimer(t, continuationTimers)
	nextTimer <- time.Now()
	waitForTerminalRuns(t, store, 2)
	select {
	case extra := <-continuationTimers:
		t.Error("scheduler armed an extra continuation after the Go cache finished")
		_ = extra
	default:
	}

	runs, err := store.ListRuns(ctx, 10)
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("run history length = %d, want initial and one continuation: %#v", len(runs), runs)
	}
	initialFailed, continuationSucceeded := 0, 0
	var continuation map[string]json.RawMessage
	for _, run := range runs {
		if run.Trigger != storagepkg.RunTriggerScheduled {
			t.Fatalf("run trigger = %q, want scheduled", run.Trigger)
		}
		var result map[string]json.RawMessage
		if err := json.Unmarshal(run.Result, &result); err != nil {
			t.Fatalf("decode run result: %v", err)
		}
		switch run.State {
		case storagepkg.RunStateFailed:
			initialFailed++
			if run.Message != "go_cache: entry_limit_reached" {
				t.Fatalf("initial message = %q, want Go budget exhaustion", run.Message)
			}
			if len(result["quarantine"]) == 0 {
				t.Fatalf("initial run result missing quarantine provider: %s", run.Result)
			}
		case storagepkg.RunStateSucceeded:
			continuationSucceeded++
			continuation = result
		default:
			t.Fatalf("unexpected run state %q: %s", run.State, run.Result)
		}
	}
	if initialFailed != 1 || continuationSucceeded != 1 {
		t.Fatalf("run states initial=%d continuation=%d, want 1/1: %#v", initialFailed, continuationSucceeded, runs)
	}
	if len(continuation) != 1 || len(continuation["go_cache"]) == 0 {
		t.Fatalf("continuation result = %#v, want Go-only provider result", continuation)
	}
	var goCacheEntry struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(continuation["go_cache"], &goCacheEntry); err != nil {
		t.Fatalf("decode continuation go_cache: %v", err)
	}
	if goCacheEntry.Result["bytes_after"] != float64(400<<20) {
		t.Fatalf("continuation bytes_after = %v, want remaining 400 MiB", goCacheEntry.Result["bytes_after"])
	}
	if quarantine.Calls() != 1 {
		t.Fatalf("quarantine purge calls = %d, want only the initial scheduled run", quarantine.Calls())
	}
	if _, err := os.Stat(filepath.Join(cachePath, "00", "oldest")); !os.IsNotExist(err) {
		t.Fatalf("oldest cache entry remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cachePath, "00", "middle")); !os.IsNotExist(err) {
		t.Fatalf("middle cache entry remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cachePath, "00", "newest")); err != nil {
		t.Fatalf("newest retained cache entry is missing: %v", err)
	}
}

func waitForTerminalRuns(t *testing.T, store *storagepkg.Store, count int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		runs, err := store.ListRuns(context.Background(), 10)
		if err != nil {
			t.Fatal(err)
		}
		terminal := 0
		for _, run := range runs {
			switch run.State {
			case storagepkg.RunStateSucceeded, storagepkg.RunStateFailed,
				storagepkg.RunStateCancelled, storagepkg.RunStateSkippedBusy:
				terminal++
			}
		}
		if terminal >= count {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d terminal maintenance runs", count)
}

func waitForTimer(t *testing.T, timers <-chan chan time.Time) chan time.Time {
	t.Helper()
	select {
	case timer := <-timers:
		return timer
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not arm the follow-up timer")
		return nil
	}
}
