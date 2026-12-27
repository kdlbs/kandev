package storage

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestSchedulerFirstEnabledRunWaitsFullInterval(t *testing.T) {
	ticks := make(chan time.Time, 1)
	runner := &recordingScheduledRunner{calls: make(chan struct{}, 1)}
	settings := DefaultSettings()
	settings.Enabled = true
	scheduler := NewScheduler(staticSchedulerSettings{settings: settings}, runner, SchedulerOptions{
		After: func(time.Duration) <-chan time.Time { return ticks },
	})
	if err := scheduler.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer scheduler.Stop()
	select {
	case <-runner.calls:
		t.Fatal("scheduler ran before the first full interval")
	default:
	}
	ticks <- time.Now()
	select {
	case <-runner.calls:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not run after the interval")
	}
}

func TestDisabledSchedulerStartsNoDestructiveLoop(t *testing.T) {
	runner := &recordingScheduledRunner{calls: make(chan struct{}, 1)}
	scheduler := NewScheduler(staticSchedulerSettings{settings: DefaultSettings()}, runner, SchedulerOptions{
		After: func(time.Duration) <-chan time.Time {
			t.Fatal("disabled scheduler created a destructive timer")
			return nil
		},
	})
	if err := scheduler.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	scheduler.Stop()
	select {
	case <-runner.calls:
		t.Fatal("disabled scheduler ran maintenance")
	default:
	}
}

func TestSchedulerConcurrentApplySettingsAndStopDoNotBlock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scheduler := NewScheduler(
			staticSchedulerSettings{settings: DefaultSettings()},
			&recordingScheduledRunner{calls: make(chan struct{}, 1)},
			SchedulerOptions{},
		)
		workerCtx, cancel := context.WithCancel(context.Background())
		wake := make(chan struct{})
		scheduler.mu.Lock()
		scheduler.cancel = cancel
		scheduler.wake = wake
		scheduler.wg.Add(1)
		scheduler.mu.Unlock()
		go func() {
			defer scheduler.wg.Done()
			<-workerCtx.Done()
		}()

		applyDone := make(chan struct{})
		go func() {
			scheduler.ApplySettings(DefaultSettings())
			close(applyDone)
		}()
		synctest.Wait()

		scheduler.Stop()
		synctest.Wait()
		select {
		case <-applyDone:
			return
		default:
			// Drain the old implementation's blocking send before failing so the
			// regression test itself does not leak a goroutine.
			<-wake
			synctest.Wait()
			t.Fatal("ApplySettings remained blocked after concurrent Stop")
		}
	})
}

type staticSchedulerSettings struct {
	settings StorageMaintenanceSettings
}

func (s staticSchedulerSettings) GetSettings(context.Context) (StorageMaintenanceSettings, error) {
	return s.settings, nil
}

type recordingScheduledRunner struct {
	mu    sync.Mutex
	calls chan struct{}
}

func (r *recordingScheduledRunner) Run(context.Context, RunTrigger, StorageMaintenanceSettings) (MaintenanceRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls <- struct{}{}
	return MaintenanceRun{}, nil
}

func TestSchedulerGoContinuation(t *testing.T) {
	settings := DefaultSettings()
	settings.Enabled = true
	settings.GoCache.Enabled = true
	settings.CheckIntervalHours = 1
	settings.IdleForMinutes = 0

	t.Run("advances the same session eight times without running other providers", func(t *testing.T) {
		fullTimers := make(chan chan time.Time, 4)
		continuationTimers := make(chan chan time.Time, 32)
		runner := &fakeGoContinuationRunner{
			token: "live-session", statusToken: "manual-session", progress: 1,
			event: make(chan string, 32), status: make(chan struct{}, 32),
		}
		scheduler := NewScheduler(staticSchedulerSettings{settings: settings}, runner, SchedulerOptions{
			After: func(delay time.Duration) <-chan time.Time {
				channel := make(chan time.Time, 1)
				switch delay {
				case schedulerContinuationDelay:
					continuationTimers <- channel
				case time.Hour:
					fullTimers <- channel
				default:
					t.Errorf("unexpected timer delay %s", delay)
				}
				return channel
			},
		})
		if err := scheduler.Start(context.Background()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer scheduler.Stop()
		fullTimer := <-fullTimers
		fullTimer <- time.Now()
		waitSchedulerEvent(t, runner.event, "full")
		<-runner.status
		secondFullTimer := <-fullTimers
		nextContinuation := <-continuationTimers
		for index := 1; index <= schedulerMaxContinuations; index++ {
			nextContinuation <- time.Now()
			waitSchedulerEvent(t, runner.event, "continuation")
			<-runner.status
			if index < schedulerMaxContinuations {
				nextContinuation = <-continuationTimers
			}
		}
		select {
		case extra := <-continuationTimers:
			extra <- time.Now()
			t.Fatal("scheduler armed a ninth continuation")
		case <-time.After(50 * time.Millisecond):
		}
		if runner.continuationCalls != schedulerMaxContinuations {
			t.Fatalf("continuation calls = %d, want %d", runner.continuationCalls, schedulerMaxContinuations)
		}
		if runner.fullCalls != 1 || runner.unrelatedCalls != 1 {
			t.Fatalf("full calls=%d unrelated=%d, want 1/1 before the full interval", runner.fullCalls, runner.unrelatedCalls)
		}
		secondFullTimer <- time.Now()
		waitSchedulerEvent(t, runner.event, "full")
		if runner.fullCalls != 2 || runner.unrelatedCalls != 2 {
			t.Fatalf("full calls=%d unrelated=%d, want 2/2 after the regular interval", runner.fullCalls, runner.unrelatedCalls)
		}
	})

	t.Run("a full due run supersedes a pending continuation", func(t *testing.T) {
		fullTimers := make(chan chan time.Time, 4)
		continuationTimers := make(chan chan time.Time, 4)
		runner := &fakeGoContinuationRunner{
			token: "live-session", progress: 1, event: make(chan string, 16),
			status: make(chan struct{}, 16),
		}
		scheduler := NewScheduler(staticSchedulerSettings{settings: settings}, runner, SchedulerOptions{
			After: func(delay time.Duration) <-chan time.Time {
				channel := make(chan time.Time, 1)
				if delay == schedulerContinuationDelay {
					continuationTimers <- channel
				} else {
					fullTimers <- channel
				}
				return channel
			},
		})
		if err := scheduler.Start(context.Background()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer scheduler.Stop()
		firstFull := <-fullTimers
		firstFull <- time.Now()
		waitSchedulerEvent(t, runner.event, "full")
		secondFull := <-fullTimers
		<-continuationTimers
		secondFull <- time.Now()
		waitSchedulerEvent(t, runner.event, "full")
		<-runner.status
		if runner.continuationCalls != 0 || runner.fullCalls != 2 {
			t.Fatalf("continuations=%d full=%d, want 0/2 before follow-up", runner.continuationCalls, runner.fullCalls)
		}
	})

	t.Run("no progress stops without arming another continuation", func(t *testing.T) {
		fullTimers := make(chan chan time.Time, 4)
		continuationTimers := make(chan chan time.Time, 8)
		runner := &fakeGoContinuationRunner{
			token: "live-session", progress: 1, stalled: true,
			event: make(chan string, 8), status: make(chan struct{}, 8),
		}
		scheduler := NewScheduler(staticSchedulerSettings{settings: settings}, runner, SchedulerOptions{
			After: func(delay time.Duration) <-chan time.Time {
				channel := make(chan time.Time, 1)
				if delay == schedulerContinuationDelay {
					continuationTimers <- channel
				} else {
					fullTimers <- channel
				}
				return channel
			},
		})
		if err := scheduler.Start(context.Background()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer scheduler.Stop()
		firstFull := <-fullTimers
		firstFull <- time.Now()
		waitSchedulerEvent(t, runner.event, "full")
		<-runner.status
		<-fullTimers
		followUp := <-continuationTimers
		followUp <- time.Now()
		waitSchedulerEvent(t, runner.event, "continuation")
		<-runner.status
		select {
		case <-continuationTimers:
			t.Fatal("scheduler armed a continuation after no progress")
		case <-time.After(50 * time.Millisecond):
		}
		if runner.continuationCalls != 1 {
			t.Fatalf("continuation calls = %d, want 1", runner.continuationCalls)
		}
	})

	t.Run("stops when a continuation returns a genuine failure", func(t *testing.T) {
		fullTimers := make(chan chan time.Time, 4)
		continuationTimers := make(chan chan time.Time, 8)
		runner := &fakeGoContinuationRunner{
			token: "live-session", progress: 1, continuationErr: errors.New("go_cache: boom"),
			event: make(chan string, 8), status: make(chan struct{}, 8),
		}
		scheduler := NewScheduler(staticSchedulerSettings{settings: settings}, runner, SchedulerOptions{
			After: func(delay time.Duration) <-chan time.Time {
				channel := make(chan time.Time, 1)
				if delay == schedulerContinuationDelay {
					continuationTimers <- channel
				} else {
					fullTimers <- channel
				}
				return channel
			},
		})
		if err := scheduler.Start(context.Background()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer scheduler.Stop()
		firstFull := <-fullTimers
		firstFull <- time.Now()
		waitSchedulerEvent(t, runner.event, "full")
		<-runner.status
		<-fullTimers
		followUp := <-continuationTimers
		followUp <- time.Now()
		waitSchedulerEvent(t, runner.event, "continuation")
		<-runner.status
		select {
		case <-continuationTimers:
			t.Fatal("scheduler armed a continuation after a genuine failure")
		case <-time.After(50 * time.Millisecond):
		}
		if runner.continuationCalls != 1 {
			t.Fatalf("continuation calls = %d, want 1", runner.continuationCalls)
		}
	})

	t.Run("restart waits for a full interval before running", func(t *testing.T) {
		fullTimers := make(chan chan time.Time, 2)
		runner := &fakeGoContinuationRunner{
			token: "live-session", progress: 1, event: make(chan string, 4),
			status: make(chan struct{}, 4),
		}
		scheduler := NewScheduler(staticSchedulerSettings{settings: settings}, runner, SchedulerOptions{
			After: func(time.Duration) <-chan time.Time {
				channel := make(chan time.Time, 1)
				fullTimers <- channel
				return channel
			},
		})
		if err := scheduler.Start(context.Background()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer scheduler.Stop()
		<-fullTimers
		select {
		case event := <-runner.event:
			t.Fatalf("restarted scheduler ran before the full interval: %s", event)
		case <-time.After(50 * time.Millisecond):
		}
	})
}

func waitSchedulerEvent(t *testing.T, events <-chan string, want string) {
	t.Helper()
	select {
	case got := <-events:
		if got != want {
			t.Fatalf("scheduler event = %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for scheduler event %q", want)
	}
}

type fakeGoContinuationRunner struct {
	mu                sync.Mutex
	token             string
	statusToken       string
	progress          uint64
	stalled           bool
	continuationErr   error
	fullCalls         int
	continuationCalls int
	unrelatedCalls    int
	event             chan string
	status            chan struct{}
}

func (r *fakeGoContinuationRunner) budgetRun(id string) MaintenanceRun {
	encoded, _ := json.Marshal(map[string]any{
		"go_cache": map[string]any{
			"result": map[string]any{
				"partial": true, "reason": "cleanup_in_progress",
				"errors": []string{"entry_limit_reached"},
			},
			"error": "entry_limit_reached",
		},
	})
	return MaintenanceRun{
		ID: id, State: RunStateFailed, Result: encoded,
		Message: "go_cache: entry_limit_reached",
	}
}

func (r *fakeGoContinuationRunner) captureStateLocked() ContinuationState {
	if r.token == "" {
		return ContinuationState{}
	}
	return ContinuationState{Token: r.token, Progress: r.progress, Live: true}
}

func (r *fakeGoContinuationRunner) Run(
	ctx context.Context, _ RunTrigger, settings StorageMaintenanceSettings,
) (MaintenanceRun, error) {
	outcome := r.RunScheduledWithState(ctx, settings)
	return outcome.Run, outcome.Err
}

func (r *fakeGoContinuationRunner) RunScheduledWithState(
	_ context.Context, _ StorageMaintenanceSettings,
) ScheduledRunOutcome {
	r.mu.Lock()
	r.fullCalls++
	r.unrelatedCalls++
	run := r.budgetRun("full")
	state := r.captureStateLocked()
	r.mu.Unlock()
	r.event <- "full"
	r.status <- struct{}{}
	return ScheduledRunOutcome{
		Run: run, Err: errors.New("go_cache: entry_limit_reached"), Continuation: state,
	}
}

func (r *fakeGoContinuationRunner) RunGoCacheContinuation(
	ctx context.Context, trigger RunTrigger, settings StorageMaintenanceSettings, token string,
) (MaintenanceRun, error) {
	outcome := r.RunGoCacheContinuationWithState(ctx, trigger, settings, token)
	return outcome.Run, outcome.Err
}

func (r *fakeGoContinuationRunner) RunGoCacheContinuationWithState(
	_ context.Context, trigger RunTrigger, _ StorageMaintenanceSettings, token string,
) ScheduledRunOutcome {
	r.mu.Lock()
	if trigger != RunTriggerScheduled || token != r.token {
		r.mu.Unlock()
		return ScheduledRunOutcome{}
	}
	r.continuationCalls++
	if !r.stalled {
		r.progress++
	}
	run := r.budgetRun("continuation")
	state := r.captureStateLocked()
	err := r.continuationErr
	if err == nil {
		err = errors.New("go_cache: entry_limit_reached")
	}
	r.mu.Unlock()
	r.event <- "continuation"
	r.status <- struct{}{}
	return ScheduledRunOutcome{Run: run, Err: err, Continuation: state}
}

func (r *fakeGoContinuationRunner) GoCacheContinuationStatus() (string, uint64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	token := r.token
	if r.statusToken != "" {
		token = r.statusToken
	}
	if token == "" {
		return "", 0, false
	}
	return token, r.progress, true
}
