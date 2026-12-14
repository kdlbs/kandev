package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// deferredLaunchCASRetryBudget bounds the read-compare-write retry AC-40a
// requires when a concurrent writer wins the compare-and-set race.
const deferredLaunchCASRetryBudget = 3

// ErrCeilingLaunchConflict reports an automatic launch refusal that could not
// replace a different launch already queued for the same task. The first
// record remains durable, while the caller retains ownership of the second
// launch because no replay record was created for it.
var ErrCeilingLaunchConflict = errors.New("a different ceiling launch is already deferred for this task")

// publishTaskUpdatedByID reloads taskID and publishes it. The ceiling
// deferral CAS helpers (GetTaskDeferredLaunch/SetTaskDeferredLaunchIfUnchanged)
// write tasks.metadata directly and do not publish on their own, so a caller
// that lands a ceiling_deferred change uses this to keep the WS-driven UI
// (queued/cleared state) in sync with the row it just wrote.
func (s *Service) publishTaskUpdatedByID(ctx context.Context, taskID string) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Zap().Warn("could not reload task after a ceiling deferral change; task.updated not published",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	s.publishTaskUpdated(ctx, task)
}

// deferCeilingRefusal persists a ceiling_deferred record for a refused launch
// the admission controller refused, merging it into whatever the task's shared
// deferred_launch value already holds (AC-46/AC-46a) under a row-locked
// compare-and-set (AC-12e/AC-40). All-policy admission can defer manual launches,
// so the trusted admission origin must survive alongside the first payload.
//
// kind and payload describe the launch to replay; reasonCode is carried onto the
// record's bookkeeping (AC-22a) and is never nested with the payload. sessionID,
// population, populationKnown and ceiling describe this refusal for the AC-49
// card carrier; sessionID is empty for seam 1, which AC-49 excludes entirely.
func (s *Service) deferCeilingRefusal(
	ctx context.Context, taskID, sessionID string, kind models.CeilingLaunchKind, payload map[string]interface{},
	reasonCode string, population int, populationKnown bool, ceiling int, origins ...launchOrigin,
) error {
	// The admission lock protects only the read/merge/CAS sequence. State
	// repair, card surfacing, and task publication can invoke other runtime
	// paths, so they run after the durable record is released.
	admissionCtx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	var (
		result    error
		reconcile bool
		surface   bool
		publish   bool
	)
	func() {
		defer release()
		// Capture the route/entry identity that is already committed at the
		// admission boundary. The payload remains the first launch description;
		// this only adds the durable binding needed to reject stale replay.
		payload = s.enrichCeilingLaunchPayload(admissionCtx, taskID, sessionID, payload)
		for attempt := 0; attempt < deferredLaunchCASRetryBudget; attempt++ {
			existingRaw, prior, err := s.repo.GetTaskDeferredLaunch(admissionCtx, taskID)
			if err != nil {
				result = fmt.Errorf("reading deferred launch for task %s: %w", taskID, err)
				return
			}

			deferral := models.CeilingDeferral{
				Kind:            kind,
				Payload:         payload,
				Origin:          string(ceilingAdmissionOrigin(origins...)),
				ReasonCode:      reasonCode,
				QueuedAt:        time.Now(),
				Population:      population,
				PopulationKnown: populationKnown,
				Ceiling:         ceiling,
			}

			if existingCeiling, readErr := models.ReadCeilingDeferral(existingRaw); readErr == nil {
				// A ceiling_deferred record already exists for this task (AC-12d).
				equivalent, cmpErr := ceilingDeferralsEquivalentForAdmission(existingCeiling, deferral)
				if cmpErr != nil {
					result = fmt.Errorf("comparing deferred launch payloads for task %s: %w", taskID, cmpErr)
					return
				}
				if !equivalent || !sameCeilingAdmissionOrigin(existingCeiling, deferral) {
					// A different launch: retain the one already stored and report
					// the collision rather than losing either payload silently.
					s.logger.Zap().Warn("ceiling refusal superseded by an earlier pending deferral for the same task",
						zap.String("task_id", taskID),
						zap.String("stored_kind", string(existingCeiling.Kind)),
						zap.String("superseded_kind", string(kind)),
						zap.String(ceilingFieldReasonCode, ceilingReasonSuperseded))
					result = fmt.Errorf("%w: task %s already holds %s", ErrCeilingLaunchConflict, taskID, existingCeiling.Kind)
					return
				}
				if existingCeiling.ReasonCode == reasonCode {
					// AC-12a/AC-49e: the same launch, refused for the same reason,
					// already recorded. Leave it exactly as stored, including its
					// queued_at (AC-32) and its card-surface bookkeeping.
					reconcile = true
					return
				}
				// AC-49f: the same pending launch, but the reason changed (for
				// example a transient population read failure resolved into an
				// ordinary refusal). Update the stored reason and this refusal's
				// population/ceiling reading, preserve queued_at, and reset the
				// surface stamps so the new reason gets its own note (AC-49g1).
				updated := existingCeiling
				updated.ReasonCode = reasonCode
				updated.Population = population
				updated.PopulationKnown = populationKnown
				updated.Ceiling = ceiling
				if s.writeCeilingDeferralUpdate(admissionCtx, taskID, existingRaw, prior, updated) {
					reconcile = true
					surface = true
					publish = true
				}
				return
			}

			record, discarded, replaced := models.MergeCeilingRecord(existingRaw, deferral)
			if replaced {
				s.logger.Zap().Warn("deferred_launch held a non-object value; the ceiling refusal replaced it",
					zap.String("task_id", taskID), zap.Any("discarded_value", discarded))
			}

			stored, lostCompare, err := s.repo.SetTaskDeferredLaunchIfUnchanged(admissionCtx, taskID, prior, record)
			if err != nil {
				result = fmt.Errorf("writing deferred launch for task %s: %w", taskID, err)
				return
			}
			if stored {
				reconcile = true
				surface = true
				publish = true
				return
			}
			if lostCompare {
				continue
			}
			result = fmt.Errorf("writing deferred launch for task %s: repository reported neither stored nor a lost compare", taskID)
			return
		}
		result = fmt.Errorf("%s: could not persist deferred launch for task %s after %d attempts",
			ceilingReasonDeferWriteFailed, taskID, deferredLaunchCASRetryBudget)
	}()
	if result != nil {
		return result
	}
	if reconcile {
		s.reconcileQueuedTaskState(ctx, taskID)
	}
	if surface {
		s.attemptCeilingSurfaceWrite(ctx, taskID)
	}
	// A lost compare means a concurrent writer already moved the record; their
	// admission path will fire the side effects.
	if publish {
		s.publishTaskUpdatedByID(ctx, taskID)
	}
	return nil
}

// reconcileQueuedTaskState repairs legacy task rows as soon as the durable
// ceiling entry is known to exist. It only changes an authoritative queued
// destination with no working session, so a message or turn that legitimately
// made the task active remains the owner of IN_PROGRESS.
func (s *Service) reconcileQueuedTaskState(ctx context.Context, taskID string) {
	if s == nil || s.repo == nil || s.taskRepo == nil || taskID == "" {
		return
	}
	ctx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	defer release()
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		if err != nil {
			s.logger.Zap().Warn("could not load task before repairing state after ceiling deferral",
				zap.String("task_id", taskID), zap.Error(err))
		}
		return
	}
	deferral, queued, err := s.readValidCeilingDeferredLaunch(ctx, task)
	if err != nil || !queued {
		if err != nil {
			s.logger.Zap().Warn("could not validate deferred launch before repairing task state",
				zap.String("task_id", taskID), zap.Error(err))
		}
		return
	}
	if blockingSessionID, readable := s.otherWorkingSessionID(ctx, taskID, ""); !readable || blockingSessionID != "" {
		return
	}
	allowedStates := []v1.TaskState{v1.TaskStateReview, v1.TaskStateInProgress}
	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
		ctx, taskID, v1.TaskStateScheduling, allowedStates,
	)
	if err != nil {
		s.logger.Zap().Warn("could not repair task state after ceiling deferral",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if updated {
		s.logger.Zap().Info("repaired task state after ceiling deferral",
			zap.String("task_id", taskID), zap.String("kind", string(deferral.Kind)))
	}
}

// writeCeilingDeferralUpdate writes an updated deferral over the record that
// produced it, clearing the AC-49 surface stamps explicitly: CeilingRecordKeys
// does not emit them at all, so without this a stale ceiling_surface_written_at
// from before the reason changed would otherwise survive the merge untouched
// and permanently suppress the new note. Reports whether the write landed; a
// lost compare is treated as "someone else already moved this record on" and
// is not retried here, since the next admission attempt will see fresh state.
func (s *Service) writeCeilingDeferralUpdate(
	ctx context.Context, taskID string, existingRaw interface{}, prior interface{}, updated models.CeilingDeferral,
) bool {
	record, _, _ := models.MergeCeilingRecord(existingRaw, updated)
	delete(record, models.CeilingSurfaceWrittenAtKey)
	delete(record, models.CeilingSurfaceAttemptCountKey)
	stored, _, err := s.repo.SetTaskDeferredLaunchIfUnchanged(ctx, taskID, prior, record)
	if err != nil {
		s.logger.Zap().Warn("could not update a ceiling deferral's reason code",
			zap.String("task_id", taskID), zap.Error(err))
		return false
	}
	return stored
}
