package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// ceilingDeferredTaskLister is the narrow repository capability AC-50b's
// sweep needs. Reached through a type assertion on s.repo, following the
// admittedSessionLister idiom in session_ceiling_config.go, rather than
// growing sessionExecutorStore for a capability only the sweep uses.
type ceilingDeferredTaskLister interface {
	ListTasksWithCeilingDeferred(ctx context.Context) ([]*models.Task, error)
}

// ceilingReplayOutcome is the three-way disposition every per-kind replay
// function reduces to, however differently each of the 7 entry points
// reports it.
type ceilingReplayOutcome int

const (
	// ceilingReplayStillDeferred means the launch asked for admission again
	// and was refused again: the record is left exactly as stored (AC-32),
	// including its original queued_at, for a later pass.
	ceilingReplayStillDeferred ceilingReplayOutcome = iota
	// ceilingReplaySucceeded means the launch was admitted and dispatched:
	// the record is cleared.
	ceilingReplaySucceeded
	// ceilingReplayFailed means the launch failed for a reason unrelated to
	// the ceiling (AC-15d): the record is retained for a later pass and the
	// failure is logged, since — unlike a refusal — nothing else observes it.
	ceilingReplayFailed
	// ceilingReplaySuperseded is a terminal disposition for a claimed launch
	// whose workflow entry or destination changed before dispatch.
	ceilingReplaySuperseded
	// ceilingReplayRunClosed is a terminal disposition for a claimed start
	// whose automation run closed before dispatch: nothing was launched.
	ceilingReplayRunClosed
	// ceilingReplayPermanentlyFailed drops a launch failure that a later pass
	// cannot repair, such as a built command that failed validation.
	ceilingReplayPermanentlyFailed
)

// drainDeferredCeilingLaunches walks each existing deferred intent once. The
// all-execution policy uses recorded arrival order; automatic policy retains
// the repository's legacy ID order. A refused grade or transient failure does
// not stop the pass, so another eligible grade can claim the available slot.
func (s *Service) drainDeferredCeilingLaunches(ctx context.Context) {
	lister, ok := s.repo.(ceilingDeferredTaskLister)
	if !ok {
		return
	}
	tasks, err := lister.ListTasksWithCeilingDeferred(ctx)
	if err != nil {
		s.logger.Zap().Warn("could not list ceiling-deferred tasks for the retry sweep", zap.Error(err))
	}
	s.refreshCeilingLaunchQueueSummaries(ctx, tasks)
	for _, task := range s.orderCeilingDeferredTasks(tasks) {
		s.retryOneDeferredCeilingLaunch(ctx, task)
	}
}

// reconcileDeferredCeilingTaskState repairs the state written by older
// versions that left a valid, idle queued destination in REVIEW. It only moves
// REVIEW to SCHEDULING after authoritative queue and session checks; a read
// failure leaves the existing state untouched.
//
//nolint:cyclop // State repair validates queue ownership, route identity, and a final compare-and-set.
func (s *Service) reconcileDeferredCeilingTaskState(
	ctx context.Context, task *models.Task, deferral models.CeilingDeferral,
) {
	if task == nil || task.State != v1.TaskStateReview {
		return
	}
	ctx, release := s.lockCeilingEntryAdmission(ctx, task.ID)
	defer release()
	observedDeferral, valid, err := s.readValidCeilingDeferredLaunch(ctx, task)
	if err != nil || !valid {
		return
	}
	if equivalent, compareErr := sameCeilingDeferralIdentity(observedDeferral, deferral); compareErr != nil || !equivalent {
		return
	}
	if blockingSessionID, ok := s.otherWorkingSessionID(ctx, task.ID, ""); !ok || blockingSessionID != "" {
		return
	}
	// The queue record and task route are independently mutable. Re-read both
	// immediately before the state CAS so an older sweep snapshot cannot repair
	// REVIEW after a successor launch replaced the record.
	latestTask, taskErr := s.repo.GetTask(ctx, task.ID)
	if taskErr != nil || latestTask == nil || latestTask.State != v1.TaskStateReview ||
		latestTask.IsFromOffice || taskArchived(latestTask) {
		return
	}
	current, currentValid, readErr := s.readValidCeilingDeferredLaunch(ctx, latestTask)
	if readErr != nil || !currentValid {
		return
	}
	equivalent, compareErr := sameCeilingDeferralIdentity(current, observedDeferral)
	if compareErr != nil || !equivalent {
		return
	}
	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
		ctx, task.ID, v1.TaskStateScheduling, []v1.TaskState{v1.TaskStateReview},
	)
	if err != nil {
		s.logger.Zap().Warn("could not repair queued task state",
			zap.String("task_id", task.ID), zap.Error(err))
		return
	}
	if updated {
		s.logger.Zap().Info("repaired queued task state from REVIEW to SCHEDULING",
			zap.String("task_id", task.ID), zap.String("kind", string(deferral.Kind)))
		task.State = v1.TaskStateScheduling
	}
}

// prepareCeilingDeferral resolves authority and binds legacy records before
// either the sweep or a competing launch can decide the entry is stale.
func (s *Service) prepareCeilingDeferral(
	ctx context.Context, task *models.Task, deferral models.CeilingDeferral,
) (models.CeilingDeferral, bool) {
	if _, originErr := ceilingStoredOrigin(deferral); originErr != nil {
		s.logger.Zap().Warn("could not resolve deferred launch authority; preserving queued intent",
			zap.String("task_id", task.ID), zap.Error(originErr))
		return deferral, false
	}
	deferral, err := s.enrichCeilingDeferralBinding(ctx, task, deferral)
	// A successor that won the binding update, or a record another dispatcher
	// claimed, is left for a later sweep.
	if err != nil && !errors.Is(err, ErrCeilingLaunchSuperseded) && !errors.Is(err, ErrCeilingLaunchClaimed) {
		s.logger.Zap().Warn("could not bind deferred workflow entry",
			zap.String("task_id", task.ID), zap.Error(err))
	}
	return deferral, err == nil
}

// retryOneDeferredCeilingLaunch reads one task's deferral, evaluates AC-17b's
// drop reasons, and otherwise dispatches to the kind's own replay.
func (s *Service) retryOneDeferredCeilingLaunch(ctx context.Context, task *models.Task) {
	if task == nil || task.ID == "" {
		return
	}
	// The lister snapshot is only an index. Reload both task and record before
	// admission so a later workflow entry cannot inherit the old destination.
	freshTask, err := s.repo.GetTask(ctx, task.ID)
	if err != nil || freshTask == nil {
		return
	}
	task = freshTask
	raw, _, err := s.repo.GetTaskDeferredLaunch(ctx, task.ID)
	if err != nil {
		s.logger.Zap().Warn("could not read deferred launch for retry sweep",
			zap.String("task_id", task.ID), zap.Error(err))
		return
	}
	deferral, err := models.ReadCeilingDeferral(raw)
	if err != nil {
		var unreplayable *models.UnreplayableCeilingRecordError
		if errors.As(err, &unreplayable) {
			s.dropCeilingDeferral(ctx, task, "", deferral, ceilingReasonDroppedUnreplayableRecord,
				fmt.Sprintf("the deferred launch record could not be replayed: %v", err))
		}
		// Any other read failure (most likely: a concurrent writer already
		// cleared the record between the list and this read) is not this
		// task's fault; leave it for the next tick to see the current state.
		return
	}
	deferral, ok := s.prepareCeilingDeferral(ctx, task, deferral)
	if !ok {
		return
	}

	// A valid queued destination repairs the legacy REVIEW projection before a
	// replay attempt. The repair itself is fail-closed on queue/route reads.
	s.reconcileDeferredCeilingTaskState(ctx, task, deferral)

	if reasonCode, detail, drop := s.evaluateCeilingDropReasons(ctx, task, deferral); drop {
		s.dropCeilingDeferral(ctx, task, sessionIDFromCeilingPayload(deferral), deferral, reasonCode, detail)
		return
	}

	claim, found, claimErr := s.claimCeilingDeferredLaunch(
		ctx, task.ID, sessionIDFromCeilingPayload(deferral), ceilingClaimOwnerReplay,
	)
	if claimErr != nil {
		s.logger.Zap().Warn("could not claim deferred launch for retry sweep",
			zap.String("task_id", task.ID), zap.Error(claimErr))
		return
	}
	if !found || claim == nil {
		// No matching record, or Send Now already owns it.
		return
	}
	deferral = claim.deferral
	ctx = withCeilingDispatchClaim(ctx, claim)

	defer claim.releaseIfHeld(ctx)
	currentTask, currentErr := s.repo.GetTask(ctx, task.ID)
	if currentErr != nil || currentTask == nil {
		return
	}
	if disposition, detail, _ := s.validateCeilingEntry(ctx, currentTask, claim.deferral); disposition != ceilingEntryValid {
		if disposition == ceilingEntrySuperseded || disposition == ceilingEntryPermanentlyUnavailable {
			s.dropCeilingDeferral(ctx, currentTask, sessionIDFromCeilingPayload(claim.deferral), claim.deferral,
				ceilingReasonSuperseded, detail)
		}
		return
	}

	s.settleCeilingReplay(ctx, task, claim, deferral, s.replayCeilingDeferral(ctx, currentTask, deferral))
}

// settleCeilingReplay applies a claimed replay's outcome to its record.
func (s *Service) settleCeilingReplay(
	ctx context.Context, task *models.Task, claim *ceilingDeferredLaunchClaim,
	deferral models.CeilingDeferral, result ceilingReplayResult,
) {
	switch result.outcome {
	case ceilingReplaySucceeded:
		claim.settle(ctx)
		s.notifyCeilingDeferredLaunchReplayed(ctx, task.ID, deferral, result)
		s.publishTaskUpdatedByID(ctx, task.ID)
	case ceilingReplaySuperseded:
		s.dropCeilingDeferral(ctx, task, ceilingReplayDropSessionID(claim, deferral), deferral,
			ceilingReasonSuperseded, "workflow destination changed before dispatch")
	case ceilingReplayRunClosed:
		s.dropCeilingDeferral(ctx, task, ceilingReplayDropSessionID(claim, deferral), deferral,
			ceilingReasonDroppedTaskIneligible, ceilingDetailAutomationRunClosed)
	case ceilingReplayPermanentlyFailed:
		s.dropCeilingDeferral(ctx, task, ceilingReplayDropSessionID(claim, deferral), deferral,
			ceilingReasonDroppedLaunchInvalid, result.failureDetail())
	case ceilingReplayFailed:
		s.logger.Zap().Warn("ceiling retry replay failed for a non-ceiling reason; will retry on a later sweep",
			zap.String("task_id", task.ID), zap.String("kind", string(deferral.Kind)),
			zap.String("detail", result.detail), zap.Error(result.err))
	case ceilingReplayStillDeferred:
		// Remove the in-flight claim after the replay gate has restored the
		// durable deferral. The next sweep must be able to own it again.
		claim.releaseIfHeld(ctx)
		// Left exactly as stored: the replay's own admission gate already
		// re-persisted this same record via deferCeilingRefusal's
		// equivalence check (AC-32/AC-55a). AC-49g: retry the card note if
		// an earlier attempt to write it failed.
		s.attemptCeilingSurfaceWrite(ctx, task.ID)
		// Refresh the task projection so the queue keeps the latest capacity
		// observation while its durable recipient and queue time remain stable.
		s.publishTaskUpdatedByID(ctx, task.ID)
	}
}

// sessionIDFromCeilingPayload extracts the session id a deferral's payload
// names, for the six kinds that carry one. CeilingLaunchStart carries none:
// no session exists yet at seam 1.
func sessionIDFromCeilingPayload(deferral models.CeilingDeferral) string {
	if binding, present, err := models.ReadCeilingWorkflowEntryBinding(deferral.Payload); err == nil && present {
		if binding.DestinationSessionID != "" {
			return binding.DestinationSessionID
		}
	}
	if deferral.Kind == models.CeilingLaunchStart {
		return ""
	}
	return stringField(deferral.Payload, metaKeySessionID)
}

// evaluateCeilingDropReasons is AC-17b's closed set of drop reasons. Reasons
// (a)-(c) are universal; (d) and (e) are scoped to the "start" kind only —
// concrete tracing showed only startTask's own gate embeds the terminal-PR
// guard, and none of the other six entry points call shouldAutoStartStep
// internally, so applying either check to an unrelated kind risks dropping a
// legitimate continuation that has nothing to do with step-entry auto-start
// semantics. Reason (f), the unreplayable record, is handled by the caller
// before this is ever reached.
func (s *Service) evaluateCeilingDropReasons(
	ctx context.Context, task *models.Task, deferral models.CeilingDeferral,
) (reasonCode, detail string, drop bool) {
	if task.ArchivedAt != nil {
		return ceilingReasonDroppedTaskIneligible, "task is archived", true
	}
	if task.State == v1.TaskStateCancelled {
		return ceilingReasonDroppedTaskIneligible, "task is cancelled", true
	}
	if sessionID := sessionIDFromCeilingPayload(deferral); sessionID != "" {
		if _, err := s.repo.GetTaskSession(ctx, sessionID); err != nil {
			if errors.Is(err, models.ErrTaskSessionNotFound) {
				return ceilingReasonDroppedTaskIneligible, "session no longer exists", true
			}
			// An unrelated read failure isn't grounds to drop the record;
			// the replay attempt below will hit the same failure and retain it.
			return "", "", false
		}
	}
	if deferral.Kind == models.CeilingLaunchStart {
		if reasonCode, detail, drop := s.evaluateCeilingStartDropReasons(ctx, task, deferral.Payload, launchOrigin(deferral.Origin)); drop {
			return reasonCode, detail, true
		}
	}
	if disposition, detail, validationErr := s.validateCeilingEntry(ctx, task, deferral); validationErr != nil {
		// A route or step read error is uncertainty, not proof that the queued
		// entry is obsolete. Preserve the record for a later sweep.
		return "", "", false
	} else if disposition == ceilingEntrySuperseded {
		return ceilingReasonSuperseded, detail, true
	} else if disposition == ceilingEntryPermanentlyUnavailable {
		// The queued entry is structurally unable to start. Drop it with the
		// same terminal disposition as a superseded entry so it stops
		// consuming a replay attempt on every sweep.
		return ceilingReasonSuperseded, detail, true
	} else if disposition == ceilingEntryUnavailable {
		// Read uncertainty is not a terminal disposition. Keep the durable
		// record for a later pass and leave the current task state untouched.
		return "", "", false
	}
	return "", "", false
}

// evaluateCeilingStartDropReasons applies the drop reasons scoped to the
// "start" kind. An automation run's trigger is its start signal, so a start
// serving a run is not governed by workflow-step auto-start eligibility, as
// Office starts are not; it is dropped instead once its run is no longer open.
func (s *Service) evaluateCeilingStartDropReasons(
	ctx context.Context, task *models.Task, payload map[string]interface{}, origins ...launchOrigin,
) (reasonCode, detail string, drop bool) {
	run := automationRunFromCeilingPayload(payload)
	if run != nil && !s.automationRunAwaitsLaunch(ctx, run.RunID) {
		return ceilingReasonDroppedTaskIneligible, ceilingDetailAutomationRunClosed, true
	}
	if ceilingAdmissionOrigin(origins...) == launchOriginManual {
		return "", "", false
	}
	if run == nil && !task.IsFromOffice {
		if !boolField(payload, "agent_requested") {
			if s.workflowStepGetter == nil {
				return "", "", false
			}
			step, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
			if err != nil && !errors.Is(err, wfmodels.ErrWorkflowStepNotFound) {
				return "", "", false
			}
			if step == nil || !step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
				return ceilingReasonDroppedTaskIneligible, "workflow step no longer auto-starts", true
			}
		}
	}
	if s.shouldSkipTerminalPRAutoStart(ctx, task) {
		return ceilingReasonDroppedLaunchGateDeclined, "terminal PR auto-start gate declined the launch", true
	}
	return "", "", false
}

// dropCeilingDeferral terminally disposes of a deferred launch that will never
// be retried. It settles the served automation run and reports the drop to the
// caller before it clears the record. A failed settlement retains the record
// for a later sweep. It writes the one-shot status note only after the clear,
// and reports whether the record was cleared.
func (s *Service) dropCeilingDeferral(
	ctx context.Context, task *models.Task, sessionID string, deferral models.CeilingDeferral, reasonCode, detail string,
) bool {
	s.logger.Zap().Warn("dropping a ceiling-deferred launch",
		zap.String("task_id", task.ID),
		zap.String("kind", string(deferral.Kind)),
		zap.String(ceilingFieldReasonCode, reasonCode),
		zap.String("detail", detail))

	outcome, _ := s.discardCeilingDeferral(
		ctx, task, deferral, fmt.Sprintf("the queued launch was dropped: %s", detail),
		func() error {
			return s.notifyCeilingDeferredLaunchDropped(ctx, task.ID, deferral, reasonCode, detail)
		},
		false,
	)
	if outcome != models.DeferredLaunchDiscardDiscarded {
		return false
	}
	if sessionID == "" || s.messageCreator == nil {
		return true
	}
	if err := s.messageCreator.CreateSessionMessage(
		ctx, task.ID,
		fmt.Sprintf("The queued launch for this session was dropped: %s.", detail),
		sessionID, string(v1.MessageTypeStatus), "",
		map[string]interface{}{metaKeyVariant: metaVariantCeiling, ceilingFieldReasonCode: reasonCode},
		false,
	); err != nil {
		s.logger.Zap().Warn("could not write the ceiling drop card note",
			zap.String("task_id", task.ID), zap.String("session_id", sessionID), zap.Error(err))
	}
	return true
}

// notifyCeilingDeferredLaunchReplayed reports an admitted replay to the caller
// that queued the launch. The notifier handles its own durable settlement.
func (s *Service) notifyCeilingDeferredLaunchReplayed(
	ctx context.Context, taskID string, deferral models.CeilingDeferral, result ceilingReplayResult,
) {
	if s.ceilingDeferredLaunchSettler == nil {
		return
	}
	causingRunID := stringField(deferral.Payload, ceilingPayloadCausingRunIDKey)
	if causingRunID == "" {
		return
	}
	if err := s.ceilingDeferredLaunchSettler.CeilingDeferredLaunchReplayed(
		ctx, taskID, causingRunID, result.sessionID, result.turnID,
	); err != nil {
		s.logger.Zap().Warn("ceiling replay: caller could not settle its deferred launch",
			zap.String("task_id", taskID),
			zap.String("causing_run_id", causingRunID),
			zap.Error(err))
	}
}

func (s *Service) bindCeilingDeferredLaunchSession(
	ctx context.Context, taskID, causingRunID, sessionID string,
) error {
	claim, ok := ctx.Value(ceilingDispatchClaimContextKey{}).(*ceilingDeferredLaunchClaim)
	if !ok || claim == nil || claim.svc != s || !claim.held || claim.taskID != taskID || causingRunID == "" {
		return nil
	}
	if recordedRunID := stringField(claim.deferral.Payload, ceilingPayloadCausingRunIDKey); recordedRunID != causingRunID {
		return fmt.Errorf("ceiling replay causing run changed before session binding")
	}
	if s.ceilingDeferredLaunchSettler == nil {
		return fmt.Errorf("ceiling replay session binding is unavailable")
	}
	claimedAt, err := s.ceilingDeferredLaunchSettler.CeilingDeferredLaunchSessionPrepared(
		ctx, taskID, causingRunID, sessionID,
	)
	if err != nil {
		return err
	}
	claim.officeSessionID = sessionID
	claim.officeClaimedAt = claimedAt
	claim.officeBindingAttempted = true
	return nil
}

// notifyCeilingDeferredLaunchDropped reports a terminal drop to the caller that
// queued the launch. The caller's settlement must succeed before the deferred
// record is cleared.
func (s *Service) notifyCeilingDeferredLaunchDropped(
	ctx context.Context, taskID string, deferral models.CeilingDeferral, reasonCode, detail string,
) error {
	if s.ceilingDeferredLaunchSettler == nil {
		return nil
	}
	causingRunID := stringField(deferral.Payload, ceilingPayloadCausingRunIDKey)
	if causingRunID == "" {
		return nil
	}
	officeSessionID := ""
	var claimedAt time.Time
	if claim, ok := ctx.Value(ceilingDispatchClaimContextKey{}).(*ceilingDeferredLaunchClaim); ok &&
		claim != nil && claim.svc == s && claim.taskID == taskID && claim.officeBindingAttempted {
		officeSessionID = claim.officeSessionID
		claimedAt = claim.officeClaimedAt
	}
	if err := s.ceilingDeferredLaunchSettler.CeilingDeferredLaunchDropped(
		ctx, taskID, causingRunID, officeSessionID, claimedAt, reasonCode, detail,
	); err != nil {
		s.logger.Zap().Warn("ceiling drop: caller could not settle its deferred launch",
			zap.String("task_id", taskID),
			zap.String("causing_run_id", causingRunID),
			zap.Error(err))
		return err
	}
	return nil
}

func ceilingReplayDropSessionID(claim *ceilingDeferredLaunchClaim, deferral models.CeilingDeferral) string {
	if claim != nil && claim.officeBindingAttempted && claim.officeSessionID != "" {
		return claim.officeSessionID
	}
	return sessionIDFromCeilingPayload(deferral)
}

// ceilingClearResult reports why a ceiling-record clear did or did not land.
// Only ceilingClearStored proves the record is gone; every other value means it
// is still durable.
type ceilingClearResult int

const (
	ceilingClearStored ceilingClearResult = iota
	// ceilingClearSuperseded means the stored record is no longer the one the
	// caller observed, so it belongs to a successor and must not be touched.
	ceilingClearSuperseded
	// ceilingClearClaimed means a dispatcher currently owns the record.
	ceilingClearClaimed
	ceilingClearFailed
)

// clearCeilingDeferredRecord is AC-17's "clear the whole record" disposition,
// applied on both a successful replay and a drop, under the same
// compare-and-set retry loop deferCeilingRefusal itself uses. When an expected
// deferral is supplied, the clear is also bound to that exact record. A stale
// replay must not remove a newer successor that won the intervening CAS.
func (s *Service) clearCeilingDeferredRecord(ctx context.Context, taskID string, expected ...models.CeilingDeferral) bool {
	var want *models.CeilingDeferral
	if len(expected) > 0 {
		want = &expected[0]
	}
	cleared, _ := s.clearCeilingDeferredRecordOutcome(ctx, taskID, want, false, "")
	return cleared == ceilingClearStored
}

// clearCeilingDeferredRecordOutcome is the single clear implementation.
// refuseLiveClaim makes a dispatch claim authoritative rather than advisory, so
// a caller that is not the claim owner (an explicit discard) can never strip a
// record another dispatcher may be launching. A non-empty releaseOwner removes
// that automation start ownership marker in the same task transaction as the
// clear; the second return value reports whether the marker was removed.
func (s *Service) clearCeilingDeferredRecordOutcome(
	ctx context.Context, taskID string, expected *models.CeilingDeferral, refuseLiveClaim bool, releaseOwner string,
) (ceilingClearResult, bool) {
	ctx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	defer release()
	for attempt := 0; attempt < deferredLaunchCASRetryBudget; attempt++ {
		existingRaw, prior, err := s.repo.GetTaskDeferredLaunch(ctx, taskID)
		if err != nil {
			s.logger.Zap().Warn("could not read deferred launch while clearing a ceiling record",
				zap.String("task_id", taskID), zap.Error(err))
			return ceilingClearFailed, false
		}
		if outcome := s.ceilingClearPrecondition(ctx, taskID, existingRaw, expected, refuseLiveClaim); outcome != ceilingClearStored {
			return outcome, false
		}
		record := stripCeilingRecordKeys(existingRaw)
		var (
			stored, lostCompare, released bool
			writeErr                      error
		)
		if releaseOwner == "" {
			stored, lostCompare, writeErr = s.repo.SetTaskDeferredLaunchIfUnchanged(ctx, taskID, prior, record)
		} else {
			clearer, ok := s.repo.(deferredLaunchOwnershipClearer)
			if !ok {
				s.logger.Zap().Warn("deferred launch repository cannot release ownership atomically; retaining the record",
					zap.String("task_id", taskID))
				return ceilingClearFailed, false
			}
			stored, lostCompare, released, writeErr = clearer.ClearTaskDeferredLaunchAndReleaseOwnershipIfUnchanged(
				ctx, taskID, prior, record, releaseOwner,
			)
		}
		if writeErr != nil {
			s.logger.Zap().Warn("could not clear a ceiling deferred record",
				zap.String("task_id", taskID), zap.Error(writeErr))
			return ceilingClearFailed, false
		}
		if stored {
			return ceilingClearStored, released
		}
		if lostCompare {
			continue
		}
		return ceilingClearFailed, false
	}
	s.logger.Zap().Warn("could not clear a ceiling deferred record after repeated compare-and-set losses",
		zap.String("task_id", taskID))
	return ceilingClearFailed, false
}

// ceilingClearPrecondition reports whether the observed record may be cleared.
// It returns ceilingClearStored when it may, and the specific refusal otherwise:
// a successor record, another dispatcher's live claim, or an unreadable record
// whose identity cannot be compared.
func (s *Service) ceilingClearPrecondition(
	ctx context.Context, taskID string, existingRaw map[string]interface{},
	expected *models.CeilingDeferral, refuseLiveClaim bool,
) ceilingClearResult {
	if expected != nil {
		current, readErr := models.ReadCeilingDeferral(existingRaw)
		if readErr != nil {
			return ceilingClearFailed
		}
		equivalent, compareErr := sameCeilingDeferralIdentity(current, *expected)
		if compareErr != nil {
			s.logger.Zap().Warn("could not compare deferred launch while clearing a ceiling record",
				zap.String("task_id", taskID), zap.Error(compareErr))
			return ceilingClearFailed
		}
		if !equivalent {
			s.logger.Zap().Info("leaving a newer ceiling deferred record in place after stale replay",
				zap.String("task_id", taskID))
			return ceilingClearSuperseded
		}
	}
	if refuseLiveClaim && s.ceilingDeferralClaimed(existingRaw) && !ceilingClaimOwnedByContext(ctx, taskID, existingRaw) {
		s.logger.Zap().Info("leaving a claimed ceiling deferred record in place",
			zap.String("task_id", taskID))
		return ceilingClearClaimed
	}
	if claim, ok := ctx.Value(ceilingDispatchClaimContextKey{}).(*ceilingDeferredLaunchClaim); ok && claim.taskID == taskID {
		claimID, _, held := models.ReadCeilingLaunchClaim(existingRaw)
		if !held || claimID != claim.id {
			s.logger.Zap().Debug("skipping ceiling record clear: claim replaced by successor",
				zap.String("task_id", taskID))
			return ceilingClearSuperseded
		}
	}
	return ceilingClearStored
}

// sameCeilingDeferralIdentity compares the stable identity of one queued
// launch. Capacity observations and surface bookkeeping may change while a
// record waits, but a replacement workflow entry must never inherit the state
// repair or dispatch of its predecessor.
func sameCeilingDeferralIdentity(a, b models.CeilingDeferral) (bool, error) {
	if a.Origin != b.Origin || !a.QueuedAt.Equal(b.QueuedAt) {
		return false, nil
	}
	return models.CeilingDeferralsEquivalent(a, b)
}

// stripCeilingRecordKeys removes every ceiling_-prefixed key from a
// deferred_launch record, leaving any coexisting WIP-overflow or
// dependency-chain intent untouched: the ceiling_ prefix (IsCeilingRecordKey)
// is exactly how the two halves of the shared record partition without
// either side tracking the other's keys. SetTaskDeferredLaunchIfUnchanged
// rejects a nil value, so a record with no keys at all is an empty object,
// never nil.
func stripCeilingRecordKeys(existing interface{}) map[string]interface{} {
	current, ok := existing.(map[string]interface{})
	if !ok {
		return map[string]interface{}{}
	}
	stripped := make(map[string]interface{}, len(current))
	for key, value := range current {
		if models.IsCeilingRecordKey(key) {
			continue
		}
		stripped[key] = value
	}
	return stripped
}

// loadCeilingReplayTask releases admission before session guards or provider
// callbacks can run. Only the immutable workflow binding crosses into dispatch;
// the durable claim owns replay until settlement.
func (s *Service) loadCeilingReplayTask(ctx context.Context, taskID string, deferral models.CeilingDeferral) (*models.Task, ceilingReplayResult) {
	ctx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	defer release()
	current, err := s.repo.GetTask(ctx, taskID)
	if err != nil || current == nil {
		return nil, ceilingReplayFailedResult(err, "task could not be reloaded")
	}
	disposition, detail, validationErr := s.validateCeilingEntry(ctx, current, deferral)
	if validationErr != nil || disposition == ceilingEntryUnavailable {
		return nil, ceilingReplayFailedResult(validationErr, "workflow entry ownership unavailable: "+detail)
	}
	if disposition == ceilingEntrySuperseded || disposition == ceilingEntryPermanentlyUnavailable {
		return nil, ceilingReplaySupersededResult()
	}
	return current, ceilingReplaySucceededResult()
}

// replayCeilingDeferral dispatches to the one replay function matching the
// deferral's kind. The closed set is exhaustive; a kind outside it was
// already rejected as unreplayable by ReadCeilingDeferral before this point.
func (s *Service) replayCeilingDeferral(ctx context.Context, task *models.Task, deferral models.CeilingDeferral) ceilingReplayResult {
	if task == nil || task.ID == "" {
		return ceilingReplayFailedResult(nil, "task is unavailable")
	}
	origin, originErr := ceilingStoredOrigin(deferral)
	if originErr != nil {
		return ceilingReplayFailedResult(originErr, "deferred launch origin is unavailable")
	}
	current, load := s.loadCeilingReplayTask(ctx, task.ID, deferral)
	if current == nil {
		return load
	}
	replayCtx := ctx
	if binding, present, bindingErr := models.ReadCeilingWorkflowEntryBinding(deferral.Payload); bindingErr == nil && present {
		replayCtx = withCeilingEntryBinding(ctx, &binding)
	}
	replayCtx = withCeilingEntryKind(replayCtx, deferral.Kind)
	switch deferral.Kind {
	case models.CeilingLaunchStart:
		return s.replayCeilingLaunchStart(replayCtx, current, deferral.Payload)
	case models.CeilingLaunchStartCreated:
		return s.replayCeilingLaunchStartCreated(replayCtx, current, deferral.Payload)
	case models.CeilingLaunchPromptEnsure:
		return s.replayCeilingLaunchPromptEnsure(replayCtx, current, deferral.Payload, origin)
	case models.CeilingLaunchWorkflowStepEnsure:
		return s.replayCeilingLaunchWorkflowStepEnsure(replayCtx, current, deferral.Payload)
	case models.CeilingLaunchQueueDrainEnsure:
		return s.replayCeilingLaunchQueueDrainEnsure(replayCtx, current, deferral.Payload, origin)
	case models.CeilingLaunchResume:
		return s.replayCeilingLaunchResume(replayCtx, current, deferral.Payload, origin)
	case models.CeilingLaunchDynamicRelaunch:
		return s.replayCeilingLaunchDynamicRelaunch(replayCtx, current, deferral.Payload, origin)
	default:
		return ceilingReplayFailedResult(nil, "unrecognized ceiling launch kind")
	}
}

// stringField and boolField read a primitive out of a generically-decoded
// payload map, defaulting to the zero value for an absent or mistyped key.
func stringField(payload map[string]interface{}, key string) string {
	v, _ := payload[key].(string)
	return v
}

func boolField(payload map[string]interface{}, key string) bool {
	v, _ := payload[key].(bool)
	return v
}

// int64Field reads an integer out of a generically-decoded payload map. A
// JSON round trip through map[string]interface{} always decodes numbers as
// float64, so this cannot type-assert int64 directly like boolField does.
func int64Field(payload map[string]interface{}, key string) int64 {
	switch v := payload[key].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	default:
		return 0
	}
}

// remintLaunchCredentials refreshes credentials for the concrete launch session.
// A sessionless replay uses the persisted run session. Refresh errors fail closed.
func (s *Service) remintLaunchCredentials(ctx context.Context, taskID, sessionID string, env map[string]string) (map[string]string, error) {
	if s.launchCredentialReminter == nil || len(env) == 0 {
		return env, nil
	}
	refreshed, err := s.launchCredentialReminter.RemintLaunchCredentials(ctx, taskID, sessionID, env)
	if err != nil {
		return nil, fmt.Errorf("launch credential re-mint: %w", err)
	}
	return refreshed, nil
}

// decodeCeilingPayloadField reconstructs a typed replay field from its
// generically-decoded form. The original payload was built by placing typed
// Go values directly into a map[string]interface{} that the repository then
// json.Marshaled; marshaling this generic form back to bytes and unmarshaling
// into target recovers the original shape through the same struct tags. A
// malformed or absent value leaves target at its zero value.
func decodeCeilingPayloadField(raw interface{}, target interface{}) {
	if raw == nil {
		return
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return
	}
	_ = json.Unmarshal(data, target)
}

// replayCeilingLaunchStart replays a "start" record by calling startTask with
// the payload seam1StartPayload captured. A start that serves an automation
// run is launched inside that run's dispatch, so the launch binds the run or
// fails it, and a run that closed first yields ceilingReplayRunClosed without
// a launch.
func (s *Service) replayCeilingLaunchStart(ctx context.Context, task *models.Task, payload map[string]interface{}) ceilingReplayResult {
	var attachments []v1.MessageAttachment
	decodeCeilingPayloadField(payload[metaKeyAttachments], &attachments)
	var env map[string]string
	decodeCeilingPayloadField(payload["env"], &env)
	var additionalSkillSlugs []string
	decodeCeilingPayloadField(payload["additional_skill_slugs"], &additionalSkillSlugs)
	var entryOptions *workflowmove.EntryOptions
	decodeCeilingPayloadField(payload["entry_options"], &entryOptions)
	var entryBinding *models.CeilingWorkflowEntryBinding
	if binding, present, err := models.ReadCeilingWorkflowEntryBinding(payload); err == nil && present {
		entryBinding = &binding
	}

	// Refresh before Office environment validation; startTask refreshes again
	// after it resolves the concrete session. Failed refreshes retain the record.
	remintedEnv, remintErr := s.remintLaunchCredentials(ctx, task.ID, "", env)
	if remintErr != nil {
		s.logger.Zap().Warn("ceiling replay: credential re-mint failed; retaining the record for a later sweep",
			zap.String("task_id", task.ID), zap.Error(remintErr))
		return ceilingReplayFailedResult(remintErr, "credential refresh failed")
	}
	env = remintedEnv
	automationRun := automationRunFromCeilingPayload(payload)

	opts := startTaskOptions{
		ProfileExplicit:      boolField(payload, "profile_explicit"),
		Env:                  env,
		AdditionalSkillSlugs: additionalSkillSlugs,
		EntryOptions:         entryOptions,
		WorkflowEntryID:      int64Field(payload, "workflow_entry_id"),
		// Older records carry no policy key; its absent value stays false.
		AdHoc:                         boolField(payload, "ad_hoc"),
		PreserveWorkflowSourceBinding: boolField(payload, "preserve_workflow_source_binding"),
		AgentRequested:                boolField(payload, "agent_requested"),
		// Origin must round-trip rather than be re-derived from auto_start:
		// an AC-13d caller (Office-routed launch) passes autoStart=false with
		// an explicit automatic Origin override, and re-deriving from
		// auto_start alone would replay it as a manual override that bypasses
		// the ceiling.
		Origin:              launchOrigin(stringField(payload, "origin")),
		CausingRunID:        stringField(payload, ceilingPayloadCausingRunIDKey),
		AutomationRun:       automationRun,
		ceilingEntryBinding: entryBinding,
	}
	if spawnRaw, ok := payload["spawn_origin"].(map[string]interface{}); ok {
		opts.SpawnOrigin = &SpawnOrigin{
			TaskID:      stringField(spawnRaw, metaKeyTaskID),
			SessionID:   stringField(spawnRaw, metaKeySessionID),
			SessionName: stringField(spawnRaw, "session_name"),
		}
	}

	execution, err := s.startQueuedAutomationRun(ctx, task.ID, automationRun, func() (*executor.TaskExecution, error) {
		return s.startTask(
			ctx, task.ID,
			stringField(payload, metaKeyAgentProfileID),
			stringField(payload, "executor_id"),
			stringField(payload, metaKeyExecutorProfile),
			stringField(payload, "priority"),
			stringField(payload, metaKeyPrompt),
			stringField(payload, metaKeyWorkflowStepID),
			boolField(payload, metaKeyPlanMode),
			boolField(payload, "auto_start"),
			attachments,
			opts,
		)
	})
	// startTask reports a repeat refusal as ErrCeilingLaunchDeferred, not as
	// (nil, nil) — ceilingReplayResultFromExecution's execution==nil case
	// would otherwise never fire and a still-refused replay would be
	// misclassified as ceilingReplayFailed (a non-ceiling failure), skipping
	// the AC-49g card-surface retry and logging a misleading warning.
	if errors.Is(err, ErrCeilingLaunchDeferred) {
		return ceilingReplayDeferredResult()
	}
	if errors.Is(err, errCeilingAutomationRunClosed) {
		return ceilingReplayRunClosedResult()
	}
	return ceilingReplayResultFromExecution(execution, err)
}

// replayCeilingLaunchStartCreated replays an AC-42d "start_created" record.
func (s *Service) replayCeilingLaunchStartCreated(ctx context.Context, task *models.Task, payload map[string]interface{}) ceilingReplayResult {
	var attachments []v1.MessageAttachment
	decodeCeilingPayloadField(payload[metaKeyAttachments], &attachments)
	var references []v1.EntityReference
	decodeCeilingPayloadField(payload["references"], &references)
	var entryBinding *models.CeilingWorkflowEntryBinding
	if binding, present, err := models.ReadCeilingWorkflowEntryBinding(payload); err == nil && present {
		entryBinding = &binding
	}

	options := startCreatedSessionOptions{
		initialCreatePrompt:         boolField(payload, "initial_create_prompt"),
		skipTaskDescriptionFallback: boolField(payload, "skip_task_description_fallback"),
		promptAlreadyComposed:       boolField(payload, "prompt_already_composed"),
		retryPrompt:                 stringField(payload, "retry_prompt"),
		canvasGuidanceResolved:      boolField(payload, "canvas_guidance_resolved"),
		includeCanvasGuidance:       boolField(payload, "include_canvas_guidance"),
		promptReferencesPrepared:    boolField(payload, "prompt_references_prepared"),
		adHoc:                       boolField(payload, "ad_hoc"),
		preserveDirectPrompt:        boolField(payload, "preserve_direct_prompt"),
		ceilingEntryBinding:         entryBinding,
		origin:                      launchOrigin(stringField(payload, "origin")),
	}
	requiredState := models.TaskSessionState(stringField(payload, "required_session_state"))
	if requiredState != "" {
		options.requiredSessionState = &requiredState
	}

	execution, err := s.startCreatedSession(
		ctx, task.ID,
		stringField(payload, metaKeySessionID),
		stringField(payload, metaKeyAgentProfileID),
		stringField(payload, metaKeyPrompt),
		boolField(payload, "skip_message_record"),
		boolField(payload, metaKeyPlanMode),
		boolField(payload, "auto_start"),
		attachments,
		references,
		stringField(payload, "prompt_reference_context"),
		options,
	)
	// Recovery can restore CREATED. The state check can return before the
	// binding check, so confirm a route replacement before settling the start.
	if requiredState == models.TaskSessionStateCreated &&
		entryBinding != nil &&
		errors.Is(err, executor.ErrSessionStateChangedBeforeStart) &&
		s.startCreatedReplayRouteSuperseded(ctx, task.ID, payload) {
		return ceilingReplaySupersededResult()
	}
	return ceilingReplayResultFromExecution(execution, err)
}

func (s *Service) startCreatedReplayRouteSuperseded(ctx context.Context, taskID string, payload map[string]interface{}) bool {
	ctx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	defer release()

	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false
	}
	route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	if !ok || route.Phase != workflowSessionRouteCommitted || route.EntryIdentity == "" || route.DestinationID == "" {
		return false
	}
	deferral := models.CeilingDeferral{Kind: models.CeilingLaunchStartCreated, Payload: payload}
	return !models.CeilingDeferralTargetsSession(task, deferral, sessionIDFromCeilingPayload(deferral))
}

// replayCeilingLaunchPromptEnsure replays an AC-42 "prompt_ensure" record.
// promptTask has no seam-3 "deferred" return of its own; the caller (seam 3's
// own ensureSessionRunning gate) reports a refusal as a *seam3Refusal error,
// and an accept-then-fail-after dispatch as an acceptedPromptDispatchError —
// both distinguishable from an ordinary failure.
func (s *Service) replayCeilingLaunchPromptEnsure(ctx context.Context, task *models.Task, payload map[string]interface{}, origins ...launchOrigin) ceilingReplayResult {
	sessionID := stringField(payload, metaKeySessionID)
	session, sessionErr := s.repo.GetTaskSession(ctx, sessionID)
	if sessionErr != nil || session == nil || sessionHasWakeupHold(session) {
		return ceilingReplayDeferredResult()
	}
	var attachments []v1.MessageAttachment
	decodeCeilingPayloadField(payload[metaKeyAttachments], &attachments)

	options := promptTaskOptions{
		lifecyclePrompt:           boolField(payload, "lifecycle_prompt"),
		preservePromptContext:     boolField(payload, "preserve_prompt_context"),
		reserveTurnUntilDispatch:  boolField(payload, "reserve_turn_until_dispatch"),
		requireNonterminalSession: boolField(payload, "require_nonterminal_session"),
		promptAlreadyComposed:     boolField(payload, "prompt_already_composed"),
		fallbackLaunchPrompt:      stringField(payload, "fallback_launch_prompt"),
		fallbackRetryPrompt:       stringField(payload, "fallback_retry_prompt"),
		promptReferenceContext:    stringField(payload, "prompt_reference_context"),
	}
	if binding, present, bindingErr := models.ReadCeilingWorkflowEntryBinding(payload); bindingErr == nil && present {
		options.ceilingEntryBinding = &binding
	}

	_, err := s.promptTask(
		ctx, task.ID,
		sessionID,
		stringField(payload, metaKeyPrompt),
		stringField(payload, sessionModelConfigKey),
		boolField(payload, metaKeyPlanMode),
		attachments,
		// Always dispatch-only: the single ceiling sweep goroutine runs this
		// replay, and waiting for the whole agent turn would stall admission,
		// queue drain, and deferral expiry for every other task. The stored
		// dispatch_only value reflects the original caller, which no longer
		// waits on this result; turn failures settle through the session path.
		true,
		ceilingAdmissionOrigin(origins...),
		options,
	)
	if err == nil {
		return ceilingReplaySucceededResult()
	}
	if errors.Is(err, ErrCeilingLaunchSuperseded) {
		return ceilingReplaySupersededResult()
	}
	if _, ok := isSeam3Refusal(err); ok {
		return ceilingReplayDeferredResult()
	}
	if IsMessageTurnCapacityRefusal(err) {
		return ceilingReplayDeferredResult()
	}
	if accepted, ok := err.(interface{ DetachedResumeAccepted() bool }); ok && accepted.DetachedResumeAccepted() {
		// agentctl accepted the prompt despite the reported error: the
		// launch did happen, so this is not a ceiling matter any longer.
		return ceilingReplaySucceededResult()
	}
	return ceilingReplayDispatchFailure(err, "prompt ensure dispatch failed")
}

// replayCeilingLaunchWorkflowStepEnsure replays an AC-42 "workflow_step_ensure"
// record. StartSessionForWorkflowStep reports its own still-deferred outcome
// via the distinguishable errSeam3WorkflowStepEnsureDeferred sentinel.
func (s *Service) replayCeilingLaunchWorkflowStepEnsure(ctx context.Context, task *models.Task, payload map[string]interface{}) ceilingReplayResult {
	err := s.StartSessionForWorkflowStep(
		ctx, task.ID,
		stringField(payload, metaKeySessionID),
		stringField(payload, metaKeyWorkflowStepID),
	)
	switch {
	case err == nil:
		return ceilingReplaySucceededResult()
	case errors.Is(err, ErrCeilingLaunchSuperseded):
		return ceilingReplaySupersededResult()
	case errors.Is(err, errSeam3WorkflowStepEnsureDeferred):
		return ceilingReplayDeferredResult()
	default:
		return ceilingReplayDispatchFailure(err, "workflow step ensure dispatch failed")
	}
}

// replayCeilingLaunchQueueDrainEnsure replays an AC-42 "queue_drain_ensure"
// record. tryEnsureExecution reports nothing at all — success is read back
// from the session's own state, the same signal AC-1 population counting
// itself uses.
func (s *Service) replayCeilingLaunchQueueDrainEnsure(ctx context.Context, task *models.Task, payload map[string]interface{}, origins ...launchOrigin) ceilingReplayResult {
	sessionID := stringField(payload, metaKeySessionID)
	err := s.tryEnsureExecutionWithBinding(ctx, sessionID, seam3CallShapeQueueDrain, ceilingAdmissionOrigin(origins...), stringField(payload, "queued_message_id"), ceilingEntryBindingFromContext(ctx))
	if errors.Is(err, ErrCeilingLaunchSuperseded) {
		return ceilingReplaySupersededResult()
	}
	if err != nil {
		if _, ok := isSeam3Refusal(err); !ok {
			return ceilingReplayDispatchFailure(err, "queue drain ensure dispatch failed")
		}
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return ceilingReplayDeferredResult()
	}
	if isAC1SessionState(session.State) {
		return ceilingReplaySucceededResult()
	}
	return ceilingReplayDeferredResult()
}

// replayCeilingLaunchResume replays an AC-42 "resume" record.
func (s *Service) replayCeilingLaunchResume(ctx context.Context, task *models.Task, payload map[string]interface{}, origins ...launchOrigin) ceilingReplayResult {
	identity, hasIdentity, identityErr := transientLaunchIdentityFromPayload(payload)
	if identityErr != nil {
		return ceilingReplaySupersededResult()
	}
	options := executor.ResumeOptions{
		AllowBranchReplacement:          boolField(payload, "allow_branch_replacement"),
		AllowCompletedSessionResume:     boolField(payload, resumePayloadAllowCompletedKey),
		RequireIdleSuspensionProvenance: boolField(payload, resumePayloadIdleProvenanceKey),
		Origin:                          string(ceilingAdmissionOrigin(origins...)),
	}
	if hasIdentity {
		options.TransientRetryAttemptID = identity.attemptID
		options.TransientRetryErrorStamp = identity.errorStamp
		options.TransientRetryUpdatedAt = identity.updatedAt
	}
	execution, err := s.ResumeTaskSessionWithOptions(
		ctx, task.ID,
		stringField(payload, metaKeySessionID),
		options,
	)
	if errors.Is(err, errTransientLaunchRetrySuperseded) {
		return ceilingReplaySupersededResult()
	}
	if errors.Is(err, ErrIdleSuspensionProvenanceRequired) {
		// The session is no longer parked by the idle policy, so the focus
		// resume this record carries no longer applies.
		return ceilingReplaySupersededResult()
	}
	return ceilingReplayResultFromExecution(execution, err)
}

// replayCeilingLaunchDynamicRelaunch replays an AC-42f "dynamic_relaunch"
// record. A repeated ceiling refusal remains deferred; a launch failure after
// admission is retained as a non-ceiling failure for the next sweep without
// being reported as another refusal.
func (s *Service) replayCeilingLaunchDynamicRelaunch(ctx context.Context, task *models.Task, payload map[string]interface{}, origins ...launchOrigin) ceilingReplayResult {
	origin := ceilingAdmissionOrigin(origins...)
	data := watcher.AgentEventData{
		TaskID:           stringField(payload, metaKeyTaskID),
		SessionID:        stringField(payload, metaKeySessionID),
		AgentExecutionID: stringField(payload, "agent_execution_id"),
		AgentProfileID:   stringField(payload, metaKeyAgentProfileID),
	}
	routeReason, routeReasonPresent := payload[ceilingDynamicRouteReasonKey].(string)
	if !routeReasonPresent || routeReason == "" {
		session, err := s.repo.GetTaskSession(ctx, data.SessionID)
		if err != nil {
			return ceilingReplayFailedResult(err, "dynamic route reason could not be reloaded")
		}
		if session == nil {
			return ceilingReplayFailedResult(nil, "dynamic relaunch session is unavailable")
		}
		routeReason = session.RouteReason
		if task.State == v1.TaskStateCompleted && origin != launchOriginManual &&
			routeReason != agentruntime.RouteReasonAutoProviderFailover {
			s.leaveCompletedDynamicRelaunchInManualRecovery(ctx, task.ID, data.SessionID)
			return ceilingReplayPermanentlyFailedResult(nil, "completed task dynamic relaunch has no safe captured route reason")
		}
	}
	outcome, err := s.relaunchDynamicTaskAfterFailureOutcomeWithBinding(
		ctx, data, stringField(payload, "execution_profile_id"), origin,
		ceilingEntryBindingFromContext(ctx), routeReason,
	)
	switch outcome {
	case dynamicRelaunchSucceeded:
		return ceilingReplaySucceededResult()
	case dynamicRelaunchDeferred:
		return ceilingReplayDeferredResult()
	case dynamicRelaunchSuperseded:
		return ceilingReplaySupersededResult()
	case dynamicRelaunchPermanentlyFailed:
		return ceilingReplayPermanentlyFailedResult(err, "completed-task dynamic relaunch is refused")
	default:
		return ceilingReplayDispatchFailure(err, "dynamic relaunch failed")
	}
}
