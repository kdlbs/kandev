package cleanup

import (
	"context"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
)

// Shrink explicitly reclaims database pages for a run whose cleanup succeeded.
// It never repeats deletion.
func (s *Service) Shrink(ctx context.Context, operationID string) (RunView, error) {
	if !s.supported() || s.opts.Candidates == nil {
		return RunView{}, errors.New(errorCodeUnsupported)
	}
	release, admitErr := s.enterAdmission()
	if admitErr != nil {
		return RunView{}, admitErr
	}
	defer release()
	if err := s.generationGuard(); err != nil {
		return RunView{}, err
	}
	now := s.now()
	generation := s.currentGeneration()
	var activated *Run
	var existing *Run
	_, err := s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		if r.ActiveRun != nil && r.ActiveRun.State == stateRunning {
			return errors.New("busy")
		}
		target := r.LastRun
		if target == nil || (operationID != "" && target.ID != operationID) {
			return errors.New("conflict")
		}
		if target.Generation != generation {
			return errors.New("conflict")
		}
		if target.Cleanup.State != stateSucceeded {
			return errors.New("cleanup_required")
		}
		if target.Shrink.State == stateSucceeded {
			existing = cloneRun(target)
			return nil
		}
		copy := cloneRun(target)
		copy.State = stateRunning
		copy.Phase = phaseShrinking
		copy.Error = ""
		copy.FinishedAt = nil
		copy.UpdatedAt = now
		copy.CancelRequested = false
		copy.CancelAllowed = false
		copy.Shrink = ShrinkResult{Requested: true, State: statePending}
		r.LastRun = nil
		r.ActiveRun = copy
		activated = cloneRun(copy)
		return nil
	})
	if err != nil {
		return RunView{}, err
	}
	if existing != nil {
		return runView(existing), nil
	}
	s.notify()
	return runView(activated), nil
}

func (s *Service) shrinkRun(ctx context.Context, id string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if r.ActiveRun == nil || r.ActiveRun.ID != id || r.ActiveRun.Phase != phaseShrinking {
		return nil
	}
	before, free, ready, err := s.shrinkReadiness(ctx, id, r.ActiveRun)
	if err != nil {
		return err
	}
	if !ready {
		return nil
	}
	now := s.now()
	stale, err := s.markShrinkRunning(ctx, id, before, free, now)
	if err != nil {
		return err
	}
	if stale {
		return s.finishShrinkFailure(ctx, id, errorCodeDatabaseChanged)
	}
	return s.vacuumAndFinishShrink(ctx, id)
}

func (s *Service) shrinkReadiness(ctx context.Context, id string, run *Run) (volumeMeasure, int64, bool, error) {
	if err := s.generationGuard(); err != nil {
		return volumeMeasure{}, 0, false, s.finishShrinkFailure(ctx, id, "generation_unavailable")
	}
	if run.Generation != s.currentGeneration() {
		return volumeMeasure{}, 0, false, s.finishShrinkFailure(ctx, id, errorCodeDatabaseChanged)
	}
	if run.Shrink.State == stateRunning {
		return volumeMeasure{}, 0, false, s.finishShrinkFailure(ctx, id, "shrink_interrupted")
	}
	before, free, code := s.shrinkCapacity(ctx)
	if code != "" {
		return volumeMeasure{}, 0, false, s.finishShrinkFailure(ctx, id, code)
	}
	return before, free, true, nil
}

func (s *Service) shrinkCapacity(ctx context.Context) (volumeMeasure, int64, string) {
	before, _ := s.measureVolumes(ctx)
	if before.Database == nil {
		return before, 0, "capacity_unknown"
	}
	free, spaceErr := s.availableSpace()
	if spaceErr != nil {
		return before, 0, "capacity_unknown"
	}
	if free < 2*(*before.Database)+s.opts.ShrinkReserve {
		return before, free, "insufficient_space"
	}
	return before, free, ""
}

type shrinkAdmissionError struct{ code string }

func (e shrinkAdmissionError) Error() string { return e.code }

func (s *Service) markShrinkRunning(
	ctx context.Context,
	id string,
	before volumeMeasure,
	free int64,
	now time.Time,
) (bool, error) {
	stale := false
	_, err := s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.Phase != phaseShrinking || run.State != stateRunning {
			return nil
		}
		if run.Generation != s.currentGeneration() {
			stale = true
			return nil
		}
		started := now
		run.Shrink.Requested = true
		run.Shrink.State = stateRunning
		run.Shrink.StartedAt = &started
		run.Shrink.SizeBefore = cloneInt64(before.Database)
		run.Shrink.WALBefore = cloneInt64(before.WAL)
		run.Shrink.FreeBefore = cloneInt64(&free)
		run.UpdatedAt = now
		return nil
	})
	return stale, err
}

func (s *Service) vacuumAndFinishShrink(ctx context.Context, id string) error {
	if err := s.generationGuard(); err != nil {
		return s.finishShrinkFailure(ctx, id, "generation_unavailable")
	}
	current, readErr := readRecord(ctx, s.pool.Reader())
	if readErr != nil {
		return readErr
	}
	if current.ActiveRun == nil || current.ActiveRun.ID != id {
		return nil
	}
	if current.ActiveRun.Generation != s.currentGeneration() {
		return s.finishShrinkFailure(ctx, id, errorCodeDatabaseChanged)
	}
	if s.opts.Vacuum == nil {
		return s.finishShrinkFailure(ctx, id, "vacuum_unavailable")
	}
	generation := current.ActiveRun.Generation
	precheck := func(checkCtx context.Context) error {
		if err := s.generationGuard(); err != nil {
			return shrinkAdmissionError{code: "generation_unavailable"}
		}
		if s.currentGeneration() != generation {
			return shrinkAdmissionError{code: errorCodeDatabaseChanged}
		}
		if _, _, code := s.shrinkCapacity(checkCtx); code != "" {
			return shrinkAdmissionError{code: code}
		}
		return nil
	}
	result, vacuumErr := s.opts.Vacuum(ctx, precheck)
	if ctx.Err() != nil {
		return nil
	}
	if vacuumErr != nil {
		var admission shrinkAdmissionError
		if errors.As(vacuumErr, &admission) {
			return s.finishShrinkFailure(ctx, id, admission.code)
		}
		return s.finishShrinkFailure(ctx, id, "vacuum_failed")
	}
	after, _ := s.measureVolumes(ctx)
	return s.completeShrink(ctx, id, result, after, s.now())
}

func (s *Service) completeShrink(ctx context.Context, id string, result VacuumResult, after volumeMeasure, now time.Time) error {
	_, err := s.changeAndInvalidateStorage(ctx, func(r *record, tx *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.Phase != phaseShrinking || run.State != stateRunning {
			return nil
		}
		finished := now
		run.Shrink.State = stateSucceeded
		run.Shrink.Error = ""
		run.Shrink.FinishedAt = &finished
		run.Shrink.SizeAfter = cloneInt64(after.Database)
		run.Shrink.WALAfter = cloneInt64(after.WAL)
		run.Shrink.FreeAfter = cloneInt64(after.DiskFree)
		run.Shrink.ReclaimedBytes = reclaimedBytes(run.Shrink, result)
		if run.Shrink.SizeBefore == nil {
			run.Shrink.SizeBefore = &result.SizeBefore
		}
		if run.Shrink.SizeAfter == nil {
			run.Shrink.SizeAfter = &result.SizeAfter
		}
		run.Cleanup.State = stateSucceeded
		finalizeRunInRecord(ctx, r, tx, run, stateSucceeded, "complete", "", now, &after)
		return nil
	})
	return err
}

func reclaimedBytes(shrink ShrinkResult, result VacuumResult) *int64 {
	if shrink.SizeBefore != nil && shrink.SizeAfter != nil {
		value := *shrink.SizeBefore - *shrink.SizeAfter
		if value < 0 {
			value = 0
		}
		return &value
	}
	value := result.ReclaimedBytes
	return &value
}

func (s *Service) finishShrinkFailure(ctx context.Context, id, code string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if r.ActiveRun == nil || r.ActiveRun.ID != id || r.ActiveRun.State != stateRunning {
		return nil
	}
	now := s.now()
	after, _ := s.measureVolumes(ctx)
	_, err = s.changeAndInvalidateStorage(ctx, func(r *record, tx *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning {
			return nil
		}
		finished := now
		run.Shrink.State = stateFailed
		run.Shrink.Error = code
		run.Shrink.FinishedAt = &finished
		run.Shrink.SizeAfter = cloneInt64(after.Database)
		run.Shrink.WALAfter = cloneInt64(after.WAL)
		run.Shrink.FreeAfter = cloneInt64(after.DiskFree)
		run.Cleanup.State = stateSucceeded
		finalizeRunInRecord(ctx, r, tx, run, "partial", "shrink_failed", "shrink_failed", now, &after)
		return nil
	})
	return err
}
