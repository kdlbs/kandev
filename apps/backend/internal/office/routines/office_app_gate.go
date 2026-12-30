package routines

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/office/shared"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type officeAppLookup func(context.Context, string) (taskmodels.OfficeApp, error)

// SetOfficeAppGate wires the per-workspace Office switch read by every routine
// fire.
func (s *RoutineService) SetOfficeAppGate(g shared.OfficeAppGate) { s.officeGate = g }

func (s *RoutineService) officeApp(ctx context.Context, workspaceID string) (taskmodels.OfficeApp, error) {
	if s.officeGate == nil || workspaceID == "" {
		return taskmodels.OfficeApp{}, nil
	}
	return s.officeGate.OfficeApp(ctx, workspaceID)
}

// tickOfficeApps reads each workspace's switch once per tick, so several due
// routines cost one query and a tick with nothing due costs none.
func (s *RoutineService) tickOfficeApps() officeAppLookup {
	type result struct {
		app taskmodels.OfficeApp
		err error
	}
	seen := map[string]result{}
	return func(ctx context.Context, workspaceID string) (taskmodels.OfficeApp, error) {
		r, ok := seen[workspaceID]
		if !ok {
			r.app, r.err = s.officeApp(ctx, workspaceID)
			seen[workspaceID] = r
		}
		return r.app, r.err
	}
}

// checkOfficeApp re-reads the switch at dispatch, after any claim, so turning
// Office off between the two still stops the fire. No run row is written.
func (s *RoutineService) checkOfficeApp(ctx context.Context, workspaceID, routineID string) error {
	app, err := s.officeApp(ctx, workspaceID)
	if err != nil {
		s.logger.Warn("routine dispatch: Office switch read failed",
			zap.String("routine_id", routineID), zap.Error(err))
		return shared.ErrOfficeStateUnavailable
	}
	if app.Off {
		return shared.ErrOfficeOff
	}
	return nil
}

// skipForOffice handles a due cron slot before it is claimed. It reports true
// when the slot must not fire: while Office is off, or when the slot came due
// before Office was switched back on, the cursor moves to the next future time
// and nothing is caught up. An unreadable switch leaves the slot due.
func (s *RoutineService) skipForOffice(
	ctx context.Context, trigger *RoutineTrigger, routine *Routine, now time.Time, lookup officeAppLookup,
) (bool, error) {
	app, err := lookup(ctx, routine.WorkspaceID)
	if err != nil {
		s.logger.Warn("routine tick: Office switch read failed",
			zap.String("routine_id", routine.ID), zap.Error(err))
		return true, nil
	}
	if !app.Off && !trigger.NextRunAt.Before(app.ResumedAt) {
		return false, nil
	}
	return true, s.suppressCronSlot(ctx, trigger, routine, now)
}
