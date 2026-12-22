package storage

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/activity"
)

func TestScheduledGoCleanupRunsWhileTasksAreActiveAndSkipsOtherProviders(t *testing.T) {
	coordinator := activity.NewCoordinator(activity.Options{})
	task, err := coordinator.AcquireTask(context.Background(), activity.KindTestCommand)
	if err != nil {
		t.Fatalf("AcquireTask: %v", err)
	}
	defer task.Release()

	goCache := &testNamedCleanupProvider{name: "go_cache", result: map[string]any{"removed": int64(12)}}
	other := &testNamedCleanupProvider{name: "workspaces"}
	settings := DefaultSettings()
	settings.Enabled = true
	settings.IdleForMinutes = 10
	settings.GoCache.Enabled = true
	settings.GoCache.AllowCleanupWhileBusy = true
	runner := NewRunner(RunnerConfig{
		Activity: coordinator,
		Store:    &resultRunStore{},
		Providers: []CleanupProvider{
			other,
			goCache,
		},
		NewID: func() string { return "go-cache-busy" },
	})

	run, err := runner.Run(context.Background(), RunTriggerScheduled, settings)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.State != RunStateSucceeded || goCache.calls != 1 || other.calls != 0 {
		t.Fatalf("run=%#v go calls=%d other calls=%d", run, goCache.calls, other.calls)
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(run.Result, &result); err != nil {
		t.Fatal(err)
	}
	if len(result["go_cache"]) == 0 || len(result["skipped_providers"]) == 0 {
		t.Fatalf("run result = %s, want completed Go data and skipped providers", run.Result)
	}
	var skipped map[string]struct {
		Reason        string                  `json:"reason"`
		BusyResources []activity.BusyResource `json:"busy_resources"`
	}
	if err := json.Unmarshal(result["skipped_providers"], &skipped); err != nil {
		t.Fatalf("decode skipped providers: %v", err)
	}
	if skipped["workspaces"].Reason != "activity_busy" || len(skipped["workspaces"].BusyResources) != 1 ||
		skipped["workspaces"].BusyResources[0].Label == "" {
		t.Fatalf("skipped provider result = %#v, want labeled busy resources", skipped["workspaces"])
	}
}

func TestBusyGoCleanupDoesNotRunWhenPolicyOrPrerequisitesAreOff(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*StorageMaintenanceSettings)
	}{
		{
			name: "policy disabled",
			configure: func(settings *StorageMaintenanceSettings) {
				settings.Enabled = true
				settings.GoCache.Enabled = true
			},
		},
		{
			name: "scheduled maintenance disabled",
			configure: func(settings *StorageMaintenanceSettings) {
				settings.GoCache.Enabled = true
				settings.GoCache.AllowCleanupWhileBusy = true
			},
		},
		{
			name: "Go cache management disabled",
			configure: func(settings *StorageMaintenanceSettings) {
				settings.Enabled = true
				settings.GoCache.AllowCleanupWhileBusy = true
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := activity.NewCoordinator(activity.Options{})
			task, err := coordinator.AcquireTask(context.Background(), activity.KindTestCommand)
			if err != nil {
				t.Fatal(err)
			}
			defer task.Release()
			goCache := &testNamedCleanupProvider{name: "go_cache"}
			settings := DefaultSettings()
			settings.IdleForMinutes = 10
			test.configure(&settings)
			runner := NewRunner(RunnerConfig{
				Activity: coordinator,
				Store:    &recordingRunStore{},
				Providers: []CleanupProvider{
					goCache,
				},
			})

			run, err := runner.Run(context.Background(), RunTriggerScheduled, settings)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if run.State != RunStateSkippedBusy || goCache.calls != 0 {
				t.Fatalf("run=%#v Go calls=%d, want skipped_busy/0", run, goCache.calls)
			}
		})
	}
}

func TestNewTaskAdmissionDoesNotCancelBusyGoCleanup(t *testing.T) {
	coordinator := activity.NewCoordinator(activity.Options{})
	goCache := &barrierCleanupProvider{
		name:    "go_cache",
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	settings := DefaultSettings()
	settings.Enabled = true
	settings.IdleForMinutes = 10
	settings.GoCache.Enabled = true
	settings.GoCache.AllowCleanupWhileBusy = true
	runner := NewRunner(RunnerConfig{
		Activity: coordinator,
		Store:    &recordingRunStore{},
		Providers: []CleanupProvider{
			goCache,
		},
	})
	runDone := make(chan runnerResult, 1)
	go func() {
		run, err := runner.Run(context.Background(), RunTriggerScheduled, settings)
		runDone <- runnerResult{run: run, err: err}
	}()
	select {
	case <-goCache.started:
	case <-time.After(time.Second):
		t.Fatal("Go cleanup did not start")
	}

	taskDone := make(chan *activity.TaskLease, 1)
	go func() {
		lease, err := coordinator.AcquireTask(context.Background(), activity.KindExecutionStarting)
		if err == nil {
			taskDone <- lease
		}
	}()
	var task *activity.TaskLease
	select {
	case task = <-taskDone:
	case <-time.After(time.Second):
		t.Fatal("new task was blocked by Go cleanup")
	}
	defer task.Release()
	close(goCache.release)

	select {
	case result := <-runDone:
		if result.err != nil || result.run.State != RunStateSucceeded {
			t.Fatalf("run=%#v error=%v", result.run, result.err)
		}
	case <-time.After(time.Second):
		t.Fatal("Go cleanup did not finish")
	}
}

func TestBusyGoCleanupDoesNotOverlapAnotherMaintenanceRun(t *testing.T) {
	coordinator := activity.NewCoordinator(activity.Options{})
	goCache := &barrierCleanupProvider{
		name: "go_cache", started: make(chan struct{}), release: make(chan struct{}),
	}
	settings := DefaultSettings()
	settings.Enabled = true
	settings.GoCache.Enabled = true
	settings.GoCache.AllowCleanupWhileBusy = true
	first := NewRunner(RunnerConfig{
		Activity: coordinator, Store: &recordingRunStore{}, Providers: []CleanupProvider{goCache},
	})
	firstDone := make(chan runnerResult, 1)
	go func() {
		run, err := first.Run(context.Background(), RunTriggerScheduled, settings)
		firstDone <- runnerResult{run: run, err: err}
	}()
	select {
	case <-goCache.started:
	case <-time.After(time.Second):
		t.Fatal("first Go-cache cleanup did not start")
	}

	secondProvider := &testNamedCleanupProvider{name: "go_cache"}
	second := NewRunner(RunnerConfig{
		Activity: coordinator, Store: &recordingRunStore{}, Providers: []CleanupProvider{secondProvider},
	})
	secondRun, err := second.Run(context.Background(), RunTriggerScheduled, settings)
	if err != nil || secondRun.State != RunStateSkippedBusy || secondProvider.calls != 0 {
		t.Fatalf("second cleanup = (%#v, %v), calls=%d, want skipped while maintenance is active", secondRun, err, secondProvider.calls)
	}
	close(goCache.release)
	select {
	case result := <-firstDone:
		if result.err != nil || result.run.State != RunStateSucceeded {
			t.Fatalf("first cleanup = (%#v, %v), want success", result.run, result.err)
		}
	case <-time.After(time.Second):
		t.Fatal("first Go-cache cleanup did not finish")
	}
}

func TestBusyGoResultSurvivesOtherProviderFailure(t *testing.T) {
	coordinator := activity.NewCoordinator(activity.Options{})
	goCache := &testNamedCleanupProvider{name: "go_cache", result: map[string]any{"removed": int64(12)}}
	other := &testNamedCleanupProvider{name: "workspaces", err: errors.New("workspace cleanup failed")}
	settings := DefaultSettings()
	settings.Enabled = true
	settings.IdleForMinutes = 0
	settings.GoCache.Enabled = true
	settings.GoCache.AllowCleanupWhileBusy = true
	runner := NewRunner(RunnerConfig{
		Activity:  coordinator,
		Store:     &resultRunStore{},
		Providers: []CleanupProvider{goCache, other},
	})

	run, err := runner.Run(context.Background(), RunTriggerScheduled, settings)
	if err == nil || run.State != RunStateFailed {
		t.Fatalf("Run = (%#v, %v), want failed result", run, err)
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(run.Result, &result); err != nil {
		t.Fatal(err)
	}
	if len(result["go_cache"]) == 0 || len(result["workspaces"]) == 0 {
		t.Fatalf("run result = %s, want both Go and failed provider results", run.Result)
	}
}

func TestBusyGoCleanupRemainsCancellable(t *testing.T) {
	coordinator := activity.NewCoordinator(activity.Options{})
	goCache := &cancellableNamedProvider{started: make(chan struct{}), stopped: make(chan struct{})}
	settings := DefaultSettings()
	settings.Enabled = true
	settings.GoCache.Enabled = true
	settings.GoCache.AllowCleanupWhileBusy = true
	runner := NewRunner(RunnerConfig{
		Activity: coordinator,
		Store:    &recordingRunStore{},
		Providers: []CleanupProvider{
			goCache,
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan runnerResult, 1)
	go func() {
		run, err := runner.Run(ctx, RunTriggerScheduled, settings)
		runDone <- runnerResult{run: run, err: err}
	}()
	<-goCache.started
	cancel()
	<-goCache.stopped
	result := <-runDone
	if !errors.Is(result.err, context.Canceled) || result.run.State != RunStateCancelled {
		t.Fatalf("run=%#v error=%v, want cancelled run", result.run, result.err)
	}
}

type testNamedCleanupProvider struct {
	name   string
	calls  int
	result map[string]any
	err    error
}

func (p *testNamedCleanupProvider) Name() string { return p.name }
func (p *testNamedCleanupProvider) Cleanup(context.Context) (map[string]any, error) {
	p.calls++
	return p.result, p.err
}

type barrierCleanupProvider struct {
	name    string
	started chan struct{}
	release chan struct{}
}

func (p *barrierCleanupProvider) Name() string { return p.name }
func (p *barrierCleanupProvider) Cleanup(context.Context) (map[string]any, error) {
	close(p.started)
	<-p.release
	return map[string]any{"cleaned": true}, nil
}

type cancellableNamedProvider struct {
	started chan struct{}
	stopped chan struct{}
}

func (*cancellableNamedProvider) Name() string { return "go_cache" }
func (p *cancellableNamedProvider) Cleanup(ctx context.Context) (map[string]any, error) {
	close(p.started)
	<-ctx.Done()
	close(p.stopped)
	return nil, ctx.Err()
}

type resultRunStore struct {
	recordingRunStore
	terminal MaintenanceRun
}

func (s *resultRunStore) TransitionRun(
	ctx context.Context,
	id string,
	state RunState,
	result json.RawMessage,
	message string,
) (MaintenanceRun, error) {
	run, err := s.recordingRunStore.TransitionRun(ctx, id, state, result, message)
	s.terminal = run
	return run, err
}

func TestGoCacheContinuationAdmission(t *testing.T) {
	enabled := DefaultSettings()
	enabled.Enabled = true
	enabled.GoCache.Enabled = true
	enabled.IdleForMinutes = 0

	t.Run("active task blocks continuation unless busy cleanup is allowed", func(t *testing.T) {
		coordinator := activity.NewCoordinator(activity.Options{})
		task, err := coordinator.AcquireTask(context.Background(), activity.KindTestCommand)
		if err != nil {
			t.Fatal(err)
		}
		defer task.Release()
		blocked := &continuationTestProvider{token: "live-token", progress: 1}
		other := &testNamedCleanupProvider{name: "workspaces"}
		blockedSettings := enabled
		blockedSettings.GoCache.AllowCleanupWhileBusy = false
		blockedRunner := NewRunner(RunnerConfig{
			Activity: coordinator, Store: &threadSafeRunStore{},
			Providers: []CleanupProvider{blocked, other},
		})
		run, err := blockedRunner.RunGoCacheContinuation(
			context.Background(), RunTriggerScheduled, blockedSettings, "live-token",
		)
		if err != nil || run.State != RunStateSkippedBusy {
			t.Fatalf("blocked continuation = (%#v, %v), want skipped busy", run, err)
		}
		if blocked.continuationCalls != 0 || other.calls != 0 {
			t.Fatalf("blocked calls go=%d other=%d, want 0/0", blocked.continuationCalls, other.calls)
		}

		allowed := &continuationTestProvider{token: "live-token", progress: 1, clearTokenOnSuccess: true}
		allowedSettings := enabled
		allowedSettings.GoCache.AllowCleanupWhileBusy = true
		store := &threadSafeRunStore{}
		allowedRunner := NewRunner(RunnerConfig{
			Activity: coordinator, Store: store,
			Providers: []CleanupProvider{allowed, other},
		})
		run, err = allowedRunner.RunGoCacheContinuation(
			context.Background(), RunTriggerScheduled, allowedSettings, "live-token",
		)
		if err != nil || run.State != RunStateSucceeded {
			t.Fatalf("allowed continuation = (%#v, %v), want success", run, err)
		}
		if allowed.continuationCalls != 1 || other.calls != 0 {
			t.Fatalf("allowed calls go=%d other=%d, want 1/0", allowed.continuationCalls, other.calls)
		}
		var result map[string]json.RawMessage
		if err := json.Unmarshal(run.Result, &result); err != nil {
			t.Fatal(err)
		}
		if len(result) != 1 || len(result["go_cache"]) == 0 {
			t.Fatalf("continuation result = %s, want only go_cache", run.Result)
		}
		duplicate, err := allowedRunner.RunGoCacheContinuation(
			context.Background(), RunTriggerScheduled, allowedSettings, "live-token",
		)
		if err != nil || duplicate.ID != "" {
			t.Fatalf("duplicate wake = (%#v, %v), want no run", duplicate, err)
		}
		if allowed.continuationCalls != 1 || len(store.created) != 1 {
			t.Fatalf("duplicate wake calls=%d runs=%d, want 1/1", allowed.continuationCalls, len(store.created))
		}
	})

	t.Run("disabled policy and stale token never dispatch or record a sweep", func(t *testing.T) {
		provider := &continuationTestProvider{token: "live-token", progress: 1}
		store := &threadSafeRunStore{}
		runner := NewRunner(RunnerConfig{
			Activity: activity.NewCoordinator(activity.Options{}), Store: store,
			Providers: []CleanupProvider{provider},
		})
		for name, changed := range map[string]StorageMaintenanceSettings{
			"disabled": func() StorageMaintenanceSettings { value := enabled; value.Enabled = false; return value }(),
			"go off":   func() StorageMaintenanceSettings { value := enabled; value.GoCache.Enabled = false; return value }(),
		} {
			t.Run(name, func(t *testing.T) {
				run, err := runner.RunGoCacheContinuation(context.Background(), RunTriggerScheduled, changed, "live-token")
				if err != nil || run.ID != "" || provider.continuationCalls != 0 || len(store.created) != 0 {
					t.Fatalf("disabled continuation = (%#v, %v) calls=%d runs=%d", run, err, provider.continuationCalls, len(store.created))
				}
			})
		}
		run, err := runner.RunGoCacheContinuation(context.Background(), RunTriggerScheduled, enabled, "stale-token")
		if err != nil || run.ID != "" || provider.continuationCalls != 0 || len(store.created) != 0 {
			t.Fatalf("stale continuation = (%#v, %v) calls=%d runs=%d", run, err, provider.continuationCalls, len(store.created))
		}
	})

	t.Run("waiting continuation cancels while the manual owner completes", func(t *testing.T) {
		coordinator := activity.NewCoordinator(activity.Options{})
		provider := &continuationTestProvider{
			token: "live-token", progress: 1,
			manualStarted: make(chan struct{}), manualRelease: make(chan struct{}),
			continuationStarted: make(chan struct{}), blockContinuation: true,
		}
		store := &threadSafeRunStore{}
		runner := NewRunner(RunnerConfig{
			Activity: coordinator, Store: store,
			Providers: []CleanupProvider{provider},
		})
		manualDone := make(chan error, 1)
		go func() {
			_, err := provider.Cleanup(context.Background())
			manualDone <- err
		}()
		select {
		case <-provider.manualStarted:
		case <-time.After(time.Second):
			t.Fatal("manual cleanup did not start")
		}
		ctx, cancel := context.WithCancel(context.Background())
		continuationDone := make(chan runnerResult, 1)
		go func() {
			run, err := runner.RunGoCacheContinuation(ctx, RunTriggerScheduled, enabled, "live-token")
			continuationDone <- runnerResult{run: run, err: err}
		}()
		select {
		case <-provider.continuationStarted:
		case <-time.After(time.Second):
			t.Fatal("continuation did not wait for the mutation gate")
		}
		cancel()
		select {
		case outcome := <-continuationDone:
			if outcome.run.State != RunStateCancelled || provider.continuationCalls != 0 {
				t.Fatalf("cancelled continuation = (%#v, %v) calls=%d", outcome.run, outcome.err, provider.continuationCalls)
			}
		case <-time.After(time.Second):
			t.Fatal("cancelled continuation did not return")
		}
		close(provider.manualRelease)
		select {
		case err := <-manualDone:
			if err != nil {
				t.Fatalf("manual owner failed: %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("manual owner did not complete")
		}
	})

	t.Run("provider and manual failures remain in history", func(t *testing.T) {
		providerErr := errors.New("go-cache provider failure")
		provider := &continuationTestProvider{token: "live-token", progress: 3, continuationErr: providerErr}
		store := &threadSafeRunStore{}
		runner := NewRunner(RunnerConfig{
			Activity: activity.NewCoordinator(activity.Options{}), Store: store,
			Providers: []CleanupProvider{provider},
		})
		run, err := runner.RunGoCacheContinuation(context.Background(), RunTriggerScheduled, enabled, "live-token")
		if err == nil || !strings.Contains(err.Error(), providerErr.Error()) || run.State != RunStateFailed {
			t.Fatalf("provider error continuation = (%#v, %v), want failed", run, err)
		}
		if !strings.Contains(string(run.Result), "go-cache provider failure") {
			t.Fatalf("failed continuation result = %s, want provider error", run.Result)
		}
		store.mu.Lock()
		lastState := store.states[len(store.states)-1]
		store.mu.Unlock()
		if lastState != RunStateFailed {
			t.Fatalf("stored continuation state = %q, want failed", lastState)
		}

		manualErr := errors.New("manual cleanup failed")
		manualProvider := &continuationTestProvider{token: "manual-token", cleanupErr: manualErr}
		manualStore := &threadSafeRunStore{}
		manualRunner := NewRunner(RunnerConfig{
			Activity: activity.NewCoordinator(activity.Options{}), Store: manualStore,
			Providers: []CleanupProvider{manualProvider},
		})
		manualRun, manualRunErr := manualRunner.Run(context.Background(), RunTriggerManual, enabled)
		if manualRunErr == nil || manualRun.State != RunStateFailed {
			t.Fatalf("manual failure = (%#v, %v), want failed", manualRun, manualRunErr)
		}
		stale, staleErr := manualRunner.RunGoCacheContinuation(
			context.Background(), RunTriggerScheduled, enabled, "expired-token",
		)
		if staleErr != nil || stale.ID != "" || manualProvider.continuationCalls != 0 {
			t.Fatalf("stale continuation = (%#v, %v) calls=%d, want refused", stale, staleErr, manualProvider.continuationCalls)
		}
		manualStore.mu.Lock()
		failedManual := 0
		for _, state := range manualStore.states {
			if state == RunStateFailed {
				failedManual++
			}
		}
		manualStore.mu.Unlock()
		if failedManual != 1 {
			t.Fatalf("manual failure states = %d, want 1 retained", failedManual)
		}
	})
}

type threadSafeRunStore struct {
	mu      sync.Mutex
	created []MaintenanceRun
	states  []RunState
}

func (s *threadSafeRunStore) CreateRun(_ context.Context, run *MaintenanceRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, *run)
	return nil
}

func (s *threadSafeRunStore) TransitionRun(
	_ context.Context,
	id string,
	state RunState,
	result json.RawMessage,
	message string,
) (MaintenanceRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states = append(s.states, state)
	now := time.Now().UTC()
	return MaintenanceRun{ID: id, State: state, Result: result, Message: message, CompletedAt: &now}, nil
}

type continuationTestProvider struct {
	mu                  sync.Mutex
	token               string
	progress            uint64
	cleanupCalls        int
	continuationCalls   int
	cleanupErr          error
	continuationErr     error
	manualStarted       chan struct{}
	manualRelease       chan struct{}
	continuationStarted chan struct{}
	blockContinuation   bool
	clearTokenOnSuccess bool
	startedOnce         sync.Once
	continuationOnce    sync.Once
}

func (p *continuationTestProvider) Name() string { return "go_cache" }

func (p *continuationTestProvider) Cleanup(ctx context.Context) (map[string]any, error) {
	p.mu.Lock()
	p.cleanupCalls++
	started := p.manualStarted
	release := p.manualRelease
	err := p.cleanupErr
	p.mu.Unlock()
	if started != nil {
		p.startedOnce.Do(func() { close(started) })
	}
	if release != nil {
		<-release
	}
	if err != nil {
		return map[string]any{"partial": true}, err
	}
	return map[string]any{"reclaimed_bytes": int64(1)}, nil
}

func (p *continuationTestProvider) CleanupWithSettings(
	ctx context.Context, _ StorageMaintenanceSettings,
) (map[string]any, error) {
	return p.Cleanup(ctx)
}

func (p *continuationTestProvider) CleanupContinuationWithSettings(
	ctx context.Context, _ StorageMaintenanceSettings, token string,
) (map[string]any, bool, error) {
	p.mu.Lock()
	started := p.continuationStarted
	block := p.blockContinuation
	p.mu.Unlock()
	if started != nil {
		p.continuationOnce.Do(func() { close(started) })
	}
	if block {
		<-ctx.Done()
		return map[string]any{"partial": true, "errors": []string{"cleanup_cancelled"}}, false, ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token == "" || token != p.token {
		return nil, false, nil
	}
	p.continuationCalls++
	err := p.continuationErr
	if err != nil {
		return map[string]any{"partial": true, "errors": []string{"provider_error"}}, true, err
	}
	p.progress++
	if p.clearTokenOnSuccess {
		p.token = ""
	}
	return map[string]any{"reclaimed_bytes": int64(1)}, true, nil
}

func (p *continuationTestProvider) ContinuationStatus() (string, uint64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token == "" {
		return "", 0, false
	}
	return p.token, p.progress, true
}
