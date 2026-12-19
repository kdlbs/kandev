package storage

import (
	"context"
	"sync"
	"time"
)

const (
	schedulerContinuationDelay = 30 * time.Second
	schedulerMaxContinuations  = 8
)

type SchedulerSettings interface {
	GetSettings(ctx context.Context) (StorageMaintenanceSettings, error)
}

type ScheduledRunner interface {
	Run(ctx context.Context, trigger RunTrigger, settings StorageMaintenanceSettings) (MaintenanceRun, error)
}

type SchedulerOptions struct {
	After func(time.Duration) <-chan time.Time
}

type Scheduler struct {
	settings SchedulerSettings
	runner   ScheduledRunner
	after    func(time.Duration) <-chan time.Time

	lifecycleMu sync.Mutex
	mu          sync.Mutex
	cancel      context.CancelFunc
	wake        chan struct{}
	latest      StorageMaintenanceSettings
	wg          sync.WaitGroup
}

type continuationOutcome struct {
	run   MaintenanceRun
	err   error
	state ContinuationState
}

func NewScheduler(settings SchedulerSettings, runner ScheduledRunner, options SchedulerOptions) *Scheduler {
	after := options.After
	if after == nil {
		after = time.After
	}
	return &Scheduler{settings: settings, runner: runner, after: after}
}

func (s *Scheduler) Start(ctx context.Context) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.mu.Lock()
	running := s.cancel != nil
	s.mu.Unlock()
	if running {
		return nil
	}
	settings, err := s.settings.GetSettings(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	workerCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.wake = make(chan struct{}, 1)
	s.latest = settings
	s.wg.Add(1)
	wake := s.wake
	s.mu.Unlock()
	go s.run(workerCtx, settings, wake)
	return nil
}

func (s *Scheduler) ApplySettings(settings StorageMaintenanceSettings) {
	s.mu.Lock()
	if s.cancel == nil || s.wake == nil {
		s.mu.Unlock()
		return
	}
	s.latest = settings
	wake := s.wake
	s.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (s *Scheduler) Stop() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.wake = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		s.wg.Wait()
	}
}

func (s *Scheduler) run(
	ctx context.Context,
	initial StorageMaintenanceSettings,
	wake <-chan struct{},
) {
	defer s.wg.Done()
	settings := initial
	var fullTimer <-chan time.Time
	if settings.Enabled {
		fullTimer = s.after(settingsInterval(settings))
	}
	var continuationTimer <-chan time.Time
	continuationCount := 0
	continuationToken := ""
	var lastProgress uint64
	var activeCancel context.CancelFunc
	var activeDone chan continuationOutcome

	clearContinuation := func() {
		continuationTimer = nil
		continuationCount = 0
		continuationToken = ""
		lastProgress = 0
	}
	cancelActive := func() {
		if activeCancel != nil {
			activeCancel()
		}
		if activeDone != nil {
			<-activeDone
		}
		activeCancel = nil
		activeDone = nil
	}
	handleFullDue := func() {
		cancelActive()
		clearContinuation()
		fullTimer = nil
		settings = s.latestSettings()
		if !settings.Enabled {
			return
		}
		continuationRunner, ok := s.runner.(GoContinuationRunner)
		var (
			run   MaintenanceRun
			state ContinuationState
		)
		if ok {
			outcome := continuationRunner.RunScheduledWithState(ctx, settings)
			run, state = outcome.Run, outcome.Continuation
		} else {
			run, _ = s.runner.Run(ctx, RunTriggerScheduled, settings)
		}
		fullTimer = s.after(settingsInterval(settings))
		if !ok || !goCacheBudgetExhaustionOnly(run) || !state.Live || state.Token == "" || state.Progress == 0 {
			return
		}
		continuationToken = state.Token
		lastProgress = state.Progress
		continuationCount = 0
		continuationTimer = s.after(schedulerContinuationDelay)
	}
	for {
		if fullTimer != nil {
			select {
			case <-fullTimer:
				handleFullDue()
				continue
			default:
			}
		}
		var doneChannel <-chan continuationOutcome
		if activeDone != nil {
			doneChannel = activeDone
		}
		select {
		case <-ctx.Done():
			cancelActive()
			return
		case <-wake:
			cancelActive()
			clearContinuation()
			settings = s.latestSettings()
			fullTimer = nil
			if settings.Enabled {
				fullTimer = s.after(settingsInterval(settings))
			}
		case <-fullTimer:
			handleFullDue()
		case <-continuationTimer:
			continuationTimer = nil
			if continuationToken == "" || continuationCount >= schedulerMaxContinuations {
				clearContinuation()
				continue
			}
			continuationRunner, ok := s.runner.(GoContinuationRunner)
			if !ok {
				clearContinuation()
				continue
			}
			latest, err := s.settings.GetSettings(ctx)
			if err != nil || !latest.Enabled || !latest.GoCache.Enabled {
				clearContinuation()
				continue
			}
			settings = latest
			workerCtx, cancel := context.WithCancel(ctx)
			done := make(chan continuationOutcome, 1)
			activeCancel = cancel
			activeDone = done
			continuationCount++
			token := continuationToken
			snapshot := settings
			go func() {
				outcome := continuationRunner.RunGoCacheContinuationWithState(
					workerCtx, RunTriggerScheduled, snapshot, token,
				)
				done <- continuationOutcome{run: outcome.Run, err: outcome.Err, state: outcome.Continuation}
			}()
		case outcome := <-doneChannel:
			if activeCancel != nil {
				activeCancel()
			}
			activeCancel = nil
			activeDone = nil
			if ctx.Err() != nil || continuationToken == "" {
				clearContinuation()
				continue
			}
			budgetOnlyFailure := outcome.err == nil || budgetOnlyMaintenanceMessage(outcome.err.Error())
			if !budgetOnlyFailure || !goCacheBudgetExhaustionOnly(outcome.run) {
				clearContinuation()
				continue
			}
			state := outcome.state
			if !state.Live || state.Token != continuationToken || state.Progress <= lastProgress {
				clearContinuation()
				continue
			}
			lastProgress = state.Progress
			if continuationCount >= schedulerMaxContinuations {
				continuationToken = ""
				lastProgress = 0
				continue
			}
			continuationTimer = s.after(schedulerContinuationDelay)
		}
	}
}

func (s *Scheduler) latestSettings() StorageMaintenanceSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest
}

func settingsInterval(settings StorageMaintenanceSettings) time.Duration {
	return time.Duration(settings.CheckIntervalHours) * time.Hour
}
