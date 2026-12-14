package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

const defaultSchedulerCheckInterval = 30 * time.Second

// CronScheduler evaluates scheduled triggers on a timer.
// It checks all enabled scheduled triggers and fires those whose cron expression
// indicates they should run based on time elapsed since last evaluation.
type CronScheduler struct {
	svc    *Service
	logger *logger.Logger

	cancel  context.CancelFunc
	wg      sync.WaitGroup
	started bool
}

// NewCronScheduler creates a new cron scheduler.
func NewCronScheduler(svc *Service, log *logger.Logger) *CronScheduler {
	return &CronScheduler{
		svc:    svc,
		logger: log,
	}
}

// Start begins the scheduler loop.
func (cs *CronScheduler) Start(ctx context.Context) {
	if cs.started {
		return
	}
	cs.started = true
	ctx, cs.cancel = context.WithCancel(ctx)

	cs.wg.Add(1)
	go cs.loop(ctx)

	cs.logger.Info("automation cron scheduler started")
}

// Stop cancels the scheduler and waits for it to finish.
func (cs *CronScheduler) Stop() {
	if !cs.started {
		return
	}
	if cs.cancel != nil {
		cs.cancel()
	}
	cs.wg.Wait()
	cs.started = false
	cs.logger.Info("automation cron scheduler stopped")
}

func (cs *CronScheduler) loop(ctx context.Context) {
	defer cs.wg.Done()

	// Initial check on startup.
	cs.evaluate(ctx)

	ticker := time.NewTicker(defaultSchedulerCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cs.evaluate(ctx)
		}
	}
}

// evaluate checks all enabled scheduled triggers and fires those that are due.
func (cs *CronScheduler) evaluate(ctx context.Context) {
	triggers, err := cs.svc.Store().ListEnabledTriggersByType(ctx, TriggerTypeScheduled)
	if err != nil {
		cs.logger.Error("failed to list scheduled triggers", zap.Error(err))
		return
	}
	if len(triggers) == 0 {
		return
	}

	now := time.Now()
	for i := range triggers {
		t := &triggers[i]
		if cs.shouldFire(t, now) {
			cs.fire(ctx, t, now)
		}
	}
}

// shouldFire determines if a scheduled trigger is due based on its cron
// expression. It computes the next fire time after the trigger's anchor (the
// last time it was evaluated, or its creation time on first evaluation) in the
// trigger's configured timezone, and reports whether that time has arrived.
//
// This is a true wall-clock schedule, not an interval approximation: pinned
// expressions ("0 9 * * *"), weekday ranges, and day-of-month schedules all
// resolve to concrete instants, and the configured timezone (including its DST
// transitions) is honored. A schedule missed while the scheduler was down
// fires once on the next tick rather than once per missed occurrence, matching
// the per-minute dedup key in fire().
func (cs *CronScheduler) shouldFire(t *AutomationTrigger, now time.Time) bool {
	due, err := scheduledTriggerDue(t, now)
	if err != nil {
		cs.logger.Debug("invalid scheduled trigger config",
			zap.String("trigger_id", t.ID), zap.Error(err))
		return false
	}
	return due
}

// scheduledTriggerDue reports whether the trigger's saved schedule has an
// occurrence at or before now. The anchor is the last evaluation, falling back
// to the trigger's creation time so a pinned schedule created mid-day does not
// fire immediately.
func scheduledTriggerDue(t *AutomationTrigger, now time.Time) (bool, error) {
	cfg, err := decodeScheduledTriggerConfig(t.Config)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(cfg.CronExpression) == "" {
		return false, nil
	}
	anchor := t.CreatedAt
	if t.LastEvaluatedAt != nil {
		anchor = *t.LastEvaluatedAt
	}
	next, err := nextCronFire(cfg.CronExpression, cfg.Timezone, anchor)
	if err != nil {
		return false, err
	}
	return !next.After(now), nil
}

func (cs *CronScheduler) fire(ctx context.Context, t *AutomationTrigger, now time.Time) {
	data, _ := json.Marshal(map[string]string{
		triggerDataSourceKey: string(TriggerTypeScheduled),
		"timestamp":          now.Format(time.RFC3339),
	})
	dedupKey := fmt.Sprintf("scheduled:%s:%d", t.ID, now.Unix()/60) // Dedup by minute

	if _, err := cs.svc.admitScheduledObservation(ctx, scheduledObservation{
		AutomationID:    t.AutomationID,
		TriggerID:       t.ID,
		TriggerRevision: t.TriggerRevision,
		EvaluatedAt:     now,
		TriggerData:     data,
		Dedup:           DedupKey(dedupKey),
	}); err != nil {
		cs.logger.Error("failed to fire scheduled trigger",
			zap.String("trigger_id", t.ID),
			zap.String("automation_id", t.AutomationID),
			zap.Error(err))
	}
}

// cronParser accepts the standard 5-field cron syntax plus the named
// descriptors (@hourly, @daily, @weekly, @monthly, @yearly) and @every
// interval shorthand that the automation UI exposes as presets.
var cronParser = cron.NewParser(
	cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
)

// nextCronFire computes the next time the given cron expression fires strictly
// after `after`, interpreted in the given timezone. An empty timezone means
// UTC, so scheduling is deterministic regardless of the host's local clock.
// A calendar schedule with no occurrence within cron's five-year search
// horizon returns an error.
//
// Wall-clock schedules honor the timezone's DST transitions (a "0 9 * * *"
// daily schedule always fires at 09:00 local, whether that is 13:00 or 14:00
// UTC). The @every interval shorthand is timezone-independent by nature.
func nextCronFire(expr, timezone string, after time.Time) (time.Time, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return time.Time{}, fmt.Errorf("empty cron expression")
	}

	// Bind the schedule to its timezone. @every is a pure interval and the
	// parser rejects a CRON_TZ prefix on it, so only wall-clock schedules get
	// the prefix. An expression that already carries its own TZ/CRON_TZ prefix
	// is left untouched.
	if !strings.HasPrefix(expr, "@every") && !hasCronTZPrefix(expr) {
		tz := timezone
		if tz == "" {
			tz = "UTC"
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return time.Time{}, fmt.Errorf("invalid timezone %q: %w", tz, err)
		}
		expr = "CRON_TZ=" + tz + " " + expr
	}

	schedule, err := cronParser.Parse(expr)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse cron expression: %w", err)
	}

	// @every is a pure interval (cron.ConstantDelaySchedule), not a wall-clock
	// schedule, so DST fall-back suppression does not apply to it.
	spec, ok := schedule.(*cron.SpecSchedule)
	if !ok {
		return schedule.Next(after), nil
	}

	// schedule.Next returns its candidate in the input's location, so the
	// input must already be in the schedule's own location for ZoneBounds to
	// see the same transitions the schedule fires against.
	candidate := spec.Next(after.In(spec.Location))
	for !candidate.IsZero() && isAmbiguousFallBack(candidate) {
		transitionStart, _ := candidate.ZoneBounds()
		if !after.Before(transitionStart) {
			break
		}
		// The repeated window is bounded by the offset delta, so this advances
		// at most one candidate per matching schedule slot in that window.
		candidate = spec.Next(candidate)
	}
	if candidate.IsZero() {
		return time.Time{}, fmt.Errorf("cron schedule has no occurrence within the five-year search horizon")
	}
	return candidate, nil
}

// isAmbiguousFallBack reports whether t falls within the repeated wall-clock
// window created by a DST "fall back" transition: after the transition, the
// first (transition-end - transition-start)-wide slice of the new period
// repeats wall-clock times already fired once in the pre-transition offset.
func isAmbiguousFallBack(t time.Time) bool {
	start, _ := t.ZoneBounds()
	if start.IsZero() {
		return false
	}
	_, prevOffset := start.Add(-time.Second).Zone()
	_, currOffset := t.Zone()
	delta := time.Duration(prevOffset-currOffset) * time.Second
	if delta <= 0 {
		return false
	}
	return t.Sub(start) < delta
}

func hasCronTZPrefix(expr string) bool {
	return strings.HasPrefix(expr, "TZ=") || strings.HasPrefix(expr, "CRON_TZ=")
}
