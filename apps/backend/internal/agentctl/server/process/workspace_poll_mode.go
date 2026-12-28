package process

import (
	"context"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// PollMode controls how aggressively WorkspaceTracker polls for workspace changes.
//
// The mode is driven by the gateway based on UI subscription/focus state for the
// session(s) backed by this workspace. See plan: focus-gated git polling.
type PollMode string

const (
	// PollModeFast is the default fast polling rate used when a UI client is
	// actively focused on a session in this workspace (task details page, task
	// panel modal). Matches the historical polling rate prior to the gating change.
	PollModeFast PollMode = "fast"

	// PollModeSlow is used when sessions in this workspace are subscribed but not
	// focused — typically a sidebar card showing a diff badge. Polls infrequently
	// so the badge can stay roughly fresh without burning CPU on every retained
	// task worktree.
	PollModeSlow PollMode = "slow"

	// PollModePaused suppresses git scans entirely. The polling goroutines stay
	// alive but their tick bodies are no-ops, so the next "fast" or "slow" mode
	// change resumes work within one tick interval (no goroutine restart).
	PollModePaused PollMode = "paused"
)

// IsValid returns true if m is one of the known poll modes.
func (m PollMode) IsValid() bool {
	switch m {
	case PollModeFast, PollModeSlow, PollModePaused:
		return true
	default:
		return false
	}
}

// Slow-mode interval for both monitorLoop (untracked-file scan) and
// pollGitChanges (HEAD/branch/index check). 30 seconds is the default.
// Smaller = fresher sidebar badges but more CPU; larger = staler badges.
const defaultSlowPollInterval = 30 * time.Second

// pausedTickInterval is how often paused-mode timers wake up to check whether
// the mode has changed. The body is a no-op so this is purely a "wake and look
// at the mode" cadence. Kept relatively long because real wake-ups also happen
// via SetPollMode pushing on pollModeChanged.
const pausedTickInterval = 60 * time.Second

// Slow-mode idle backoff. Each polling loop counts its consecutive completed
// scans that observed no change. The first slowBackoffStartTicks of them keep
// the base interval; each later one doubles it, capped at
// slowBackoffMaxMultiplier times the base. An observed change resets that
// loop, and any SetPollMode push resets both, so a workspace with activity or
// renewed interest returns to the base cadence. Fast and paused modes never
// back off.
const (
	slowBackoffStartTicks    = 2
	slowBackoffMaxMultiplier = 10
)

// slowPollInterval returns the slow-mode wait after idleTicks consecutive
// unchanged scans.
func slowPollInterval(idleTicks uint32) time.Duration {
	if idleTicks <= slowBackoffStartTicks {
		return defaultSlowPollInterval
	}
	shift := min(idleTicks-slowBackoffStartTicks, 4)
	multiplier := min(uint32(1)<<shift, slowBackoffMaxMultiplier)
	return defaultSlowPollInterval * time.Duration(multiplier)
}

// pollIntervals returns the file-monitor and git-poll intervals for a mode,
// plus whether the mode is paused (in which case the body should skip git work).
func (wt *WorkspaceTracker) pollIntervals(mode PollMode) (filePoll, gitPoll time.Duration, paused bool) {
	switch mode {
	case PollModeFast:
		return wt.filePollInterval, wt.gitPollInterval, false
	case PollModeSlow:
		return slowPollInterval(wt.slowIdleMonitorTicks.Load()), slowPollInterval(wt.slowIdleGitPollTicks.Load()), false
	case PollModePaused:
		return pausedTickInterval, pausedTickInterval, true
	default:
		// Unknown mode: behave like slow (safe fallback).
		return defaultSlowPollInterval, defaultSlowPollInterval, false
	}
}

// GetPollMode returns the current poll mode.
func (wt *WorkspaceTracker) GetPollMode() PollMode {
	wt.pollModeMu.RLock()
	defer wt.pollModeMu.RUnlock()
	// Access denial masks demand without overwriting the latest gateway mode.
	if wt.accessDenied.Load() {
		return PollModePaused
	}
	return wt.pollMode
}

// resetSlowBackoff returns both polling loops to the base slow interval and
// reports whether either loop's slow interval had been lengthened.
func (wt *WorkspaceTracker) resetSlowBackoff() bool {
	wt.monitorOverruns.Store(0)
	wt.gitOverruns.Store(0)
	monitorIdle := wt.slowIdleMonitorTicks.Swap(0)
	gitIdle := wt.slowIdleGitPollTicks.Swap(0)
	return max(monitorIdle, gitIdle) > slowBackoffStartTicks
}

// noteSlowPollIdle records one completed scan for the loop that owns
// idleTicks: a change resets the loop to the base interval and an unchanged
// scan lets its next slow interval grow.
func (wt *WorkspaceTracker) noteSlowPollIdle(idleTicks, overruns *atomic.Uint32, changed bool, elapsed time.Duration) {
	if changed || elapsed <= slowPollInterval(idleTicks.Load()) || wt.GetPollMode() != PollModeSlow {
		overruns.Store(0)
	} else if overruns.Add(1) >= 2 {
		idleTicks.Add(1)
	}
	if changed {
		idleTicks.Store(0)
		return
	}
	idleTicks.Add(1)
}

// SetPollMode updates the poll mode. Calling with the current mode does not
// change the mode. Transitioning into PollModeFast (from any other mode) wakes
// both polling loops immediately so the focused user sees fresh git state
// without waiting up to the slow-poll interval for the next tick.
//
// Every push, including one that repeats the current mode, resets the
// slow-mode backoff. When that shortens a lengthened slow interval, the loops
// are woken so their timers re-arm at the base interval.
func (wt *WorkspaceTracker) SetPollMode(mode PollMode) {
	if !mode.IsValid() {
		wt.logger.Warn("ignoring invalid poll mode", zap.String("mode", string(mode)))
		return
	}

	wt.pollModeMu.Lock()
	// Record the push and drop the fallback timer before the no-op check: a
	// push that matches the current mode changes nothing about the cadence but
	// still proves the gateway is managing this workspace, which is exactly
	// what the grace demotion exists to detect the absence of.
	wt.pollModePushed = true
	wt.disarmPollModeGraceLocked()
	backoffShortened := wt.resetSlowBackoff()
	retrying := false
	if mode == PollModeFast {
		// Focus is an explicit visible-user retry after an access denial.
		retrying = wt.accessDenied.Swap(false)
	}
	prev := wt.pollMode
	if prev == mode && !retrying {
		wt.pollModeMu.Unlock()
		if backoffShortened && mode == PollModeSlow {
			wt.wakePollLoops()
		}
		return
	}
	wt.pollMode = mode
	wt.pollModeMu.Unlock()

	wt.wakePollLoops()
}

// demoteUnpushedPollMode performs the one startup-grace scan, then pauses the
// tracker when no gateway mode ever arrived. Fires at most once — the timer is
// not rearmed — so a later push always wins. The caller owns the context so
// Stop can cancel both the scan and the transition before it publishes.
func (wt *WorkspaceTracker) demoteUnpushedPollMode(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	wt.pollModeMu.Lock()
	wt.pollModeGraceTimer = nil
	if ctx.Err() != nil || wt.pollModePushed || wt.pollMode == PollModePaused {
		wt.pollModeMu.Unlock()
		return
	}
	if wt.accessDenied.Load() {
		wt.pollMode = PollModePaused
		wt.pollModeMu.Unlock()
		return
	}
	wt.pollModeMu.Unlock()

	wt.RefreshWorkspace(withWorkspaceTrigger(ctx, "startup_grace"), "startup_grace")
	if ctx.Err() != nil {
		return
	}

	wt.pollModeMu.Lock()
	if ctx.Err() != nil || wt.pollModePushed {
		wt.pollModeMu.Unlock()
		return
	}
	wt.pollMode = PollModePaused
	wt.pollModeMu.Unlock()

	wt.logger.Info("no poll mode pushed within grace period, final scan complete, pausing workspace polling",
		zap.Duration("grace", wt.pollModeGrace),
		zap.String("workDir", wt.workDir))
	wt.wakePollLoops()
}

// wakePollLoops nudges both polling loops so they re-read the mode and reset
// their timers immediately. Each has its own buffered(1) channel because a
// single shared channel would let whichever loop selects first steal the
// signal, leaving the other blocked on its old timer interval (potentially
// 30s) before noticing the change. Sends are non-blocking: if the buffer is
// full, a notification is already pending which is fine.
func (wt *WorkspaceTracker) wakePollLoops() {
	for _, ch := range []chan struct{}{wt.monitorModeChanged, wt.gitPollModeChanged} {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
