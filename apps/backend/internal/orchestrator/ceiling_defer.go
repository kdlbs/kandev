package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// deferredLaunchCASRetryBudget bounds the read-compare-write retry AC-40a
// requires when a concurrent writer wins the compare-and-set race.
const deferredLaunchCASRetryBudget = 3

// ceilingClaimOwnerSuccessor labels the short-lived claim a new launch takes
// while it settles the stale record that occupies the task's queue slot.
const ceilingClaimOwnerSuccessor = "successor_launch"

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
//
// A different launch already queued for the task wins unless its workflow entry
// is terminally stale. A stale record is settled first, then the refusal is
// recorded in the slot it held.
func (s *Service) deferCeilingRefusal(
	ctx context.Context, taskID, sessionID string, kind models.CeilingLaunchKind, payload map[string]interface{},
	reasonCode string, population int, populationKnown bool, ceiling int, origins ...launchOrigin,
) error {
	// Lost compares and stale-record replacements share one retry budget.
	for attempt := 0; attempt < deferredLaunchCASRetryBudget; attempt++ {
		var (
			result      error
			conflicting *models.CeilingDeferral
			claimed     bool
			retry       bool
			reconcile   bool
			surface     bool
			publish     bool
		)
		// Settlement and publication can re-enter admission. Hold the lock
		// only while reading and writing the queue slot.
		func() {
			admissionCtx, release := s.lockCeilingEntryAdmission(ctx, taskID)
			defer release()
			payload = s.enrichCeilingLaunchPayload(admissionCtx, taskID, sessionID, payload)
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
					// Binding enrichment can write to the stored payload. Leave
					// a live dispatcher's identity intact.
					conflicting = &existingCeiling
					claimed = s.ceilingDeferralClaimed(existingRaw)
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
				retry = true
				return
			}
			result = fmt.Errorf("writing deferred launch for task %s: repository reported neither stored nor a lost compare", taskID)
		}()
		if retry {
			continue
		}
		if conflicting != nil {
			// Never clear the slot without an attempt left to refill it.
			if !claimed && attempt+1 < deferredLaunchCASRetryBudget && s.settleStaleCeilingDeferral(ctx, taskID, *conflicting) {
				continue
			}
			s.logger.Zap().Warn("ceiling refusal superseded by an earlier pending deferral for the same task",
				zap.String("task_id", taskID),
				zap.String("stored_kind", string(conflicting.Kind)),
				zap.String("superseded_kind", string(kind)),
				zap.String(ceilingFieldReasonCode, ceilingReasonSuperseded))
		}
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
	return fmt.Errorf("%w: could not persist deferred launch for task %s after %d attempts",
		ErrCeilingLaunchConflict, taskID, deferredLaunchCASRetryBudget)
}

// settleStaleCeilingDeferral disposes of a stored launch whose workflow entry
// can never become valid again. It reports whether that record left the queue
// slot, so the caller can read the slot again. Uncertain validation, a live
// dispatch claim, a failed settlement, and a valid entry all keep the record.
//
// Settlement calls into automation and Office, so it must run outside the
// admission lock. A caller that already owns the lock keeps the conflict and
// leaves the stale record to the retry sweep.
func (s *Service) settleStaleCeilingDeferral(ctx context.Context, taskID string, stored models.CeilingDeferral) bool {
	if ceilingEntryAdmissionLockHeld(ctx, taskID) {
		return false
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false
	}
	stored, ok := s.prepareCeilingDeferral(ctx, task, stored)
	if !ok {
		return false
	}
	disposition, detail, err := s.validateCeilingEntry(ctx, task, stored)
	if err != nil || (disposition != ceilingEntrySuperseded && disposition != ceilingEntryPermanentlyUnavailable) {
		return false
	}
	claim, matches, err := s.claimExactCeilingDeferral(ctx, taskID, stored, ceilingClaimOwnerSuccessor)
	if err != nil {
		s.logger.Zap().Warn("could not claim a stale ceiling deferral for replacement",
			zap.String("task_id", taskID), zap.Error(err))
		return false
	}
	if claim == nil {
		// A match means another dispatcher owns the record. Without one, the
		// record already changed or disappeared.
		return !matches
	}
	defer claim.releaseIfHeld(ctx)
	return s.dropCeilingDeferral(withCeilingDispatchClaim(ctx, claim), task,
		sessionIDFromCeilingPayload(claim.deferral), claim.deferral, ceilingReasonSuperseded, detail)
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
