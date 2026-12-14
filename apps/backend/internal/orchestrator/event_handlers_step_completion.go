package orchestrator

import (
	"context"
	"strings"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/constants"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

// subscribeStepCompletionEvents wires the ADR 0015 out-of-band subscriber
// for `step_complete_kandev` signals that arrive after the agent's turn
// already ended. Safe to call when the feature is gated off — the
// subscriber's gating check short-circuits on every event in that case.
func (s *Service) subscribeStepCompletionEvents() {
	if s.eventBus == nil {
		return
	}
	if _, err := s.eventBus.Subscribe(events.WorkflowStepCompletionSignaled, s.handleStepCompletionSignaled); err != nil {
		s.logger.Error("failed to subscribe to workflow.step_completion_signaled events", zap.Error(err))
	}
}

// handleStepCompletionSignaled adapts the bus.Subscribe callback signature
// (returns error) to onStepCompletionSignaled, which does its own logging
// and does not surface errors to the bus. When a delayed consumer observed a
// signal that a replacement superseded, the returned current signal is given
// one more wakeup after the session guard is released.
func (s *Service) handleStepCompletionSignaled(ctx context.Context, event *bus.Event) error {
	retry := s.onStepCompletionSignaled(ctx, event)
	if retry == nil || ctx.Value(stepCompletionRetryContextKey{}) != nil {
		return nil
	}
	taskID, sessionID, stepID, ok := parseStepCompletionEvent(event)
	if !ok {
		return nil
	}
	s.publishStepCompletionRetry(context.WithValue(ctx, stepCompletionRetryContextKey{}, true), taskID, sessionID, stepID, *retry)
	return nil
}

// stepCompletionRetryContextKey bounds supersession re-wakeups to one extra
// event per delivery chain. The stuck-signal watchdog remains the fallback.
type stepCompletionRetryContextKey struct{}

// publishStepCompletionRetry republishes a wakeup for the current pending
// signal after a superseded consumer released its guard. The event is a
// wakeup only; the subscriber re-reads durable state.
func (s *Service) publishStepCompletionRetry(ctx context.Context, taskID, sessionID, stepID string, signal models.PendingStepCompletionSignal) {
	if s.eventBus == nil || signal.SignalID == "" {
		return
	}
	if err := s.eventBus.Publish(ctx, events.WorkflowStepCompletionSignaled, bus.NewEvent(
		events.WorkflowStepCompletionSignaled, "orchestrator-step-completion",
		map[string]interface{}{
			"task_id":     taskID,
			"session_id":  sessionID,
			"step_id":     stepID,
			"signal_id":   signal.SignalID,
			"source":      signal.Source,
			"summary":     signal.Summary,
			"signaled_at": signal.SignaledAt,
		},
	)); err != nil {
		s.logger.Warn("failed to republish superseded step-completion signal",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
	}
}

// clearPendingStepSignal removes the pending bag entry from the session's
// metadata, both in-memory (so callers operating on the same struct see it
// gone) and in the DB (so a later reload doesn't resurrect a stale entry).
// Best-effort: on DB error the in-memory mutation still wins, since the
// orchestrator's read uses the in-memory copy for the rest of the turn.
func (s *Service) clearPendingStepSignal(ctx context.Context, session *models.TaskSession) {
	if session == nil {
		return
	}
	if session.Metadata != nil {
		delete(session.Metadata, models.SessionMetaKeyPendingStepCompletion)
	}
	s.clearPendingStepSignalByID(ctx, session.ID)
}

// clearPendingStepSignalByID issues only the DB write — skip when the
// caller has no in-memory session struct to update (or already discarded
// it). Same best-effort failure handling as clearPendingStepSignal.
func (s *Service) clearPendingStepSignalByID(ctx context.Context, sessionID string) {
	if sessionID == "" {
		return
	}
	if err := s.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyPendingStepCompletion, nil); err != nil {
		s.logger.Debug("clearPendingStepSignal: failed to persist nil bag entry",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

// recordAutoStepTransition writes the ADR 0015 audit row for an
// orchestrator-driven (non-manual) step transition — shared by the engine
// path (applyEngineTransition, covering on_turn_complete, on_turn_start,
// and on_children_completed) and the legacy on_turn_complete/on_turn_start
// path (executeStepTransition), so the two funnels cannot drift apart.
// The trigger is preserved so on_turn_start and on_children_completed are not
// reported as completion events. Older rows keep auto_complete for turn
// completion and remain readable.
// Nil-safe: no recorder wired, or no session to record against, is a
// no-op. Runtime writes use the workflow service's bounded worker. Failures
// are logged and swallowed because this contract is best-effort telemetry.
func (s *Service) recordAutoStepTransition(ctx context.Context, sessionID, fromStepID, toStepID string, signal *models.PendingStepCompletionSignal, triggers ...wfmodels.StepTransitionTrigger) {
	if s.stepHistoryRecorder == nil || sessionID == "" {
		return
	}
	var metadata map[string]interface{}
	if signal != nil {
		metadata = map[string]interface{}{
			"signal_source":  signal.Source,
			"signal_summary": signal.Summary,
		}
		if handoff := strings.TrimSpace(signal.Handoff); handoff != "" {
			metadata["signal_handoff"] = handoff
		}
		if blockers := strings.TrimSpace(signal.Blockers); blockers != "" {
			metadata["signal_blockers"] = blockers
		}
	}
	trigger := wfmodels.StepTransitionTriggerAutoComplete
	if len(triggers) > 0 && triggers[0] != "" {
		trigger = triggers[0]
	}
	if asyncRecorder, ok := s.stepHistoryRecorder.(asyncStepHistoryRecorder); ok {
		if asyncRecorder.EnqueueStepTransition(sessionID, fromStepID, toStepID, trigger, nil, metadata) {
			return
		}
		// A full or closed worker must not discard a consumed signal's audit
		// payload. Fall through to the bounded synchronous write below.
	}
	// Test doubles remain synchronous, and production falls back here when its
	// bounded worker cannot accept the row.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.StepHistoryWriteTimeout)
	defer cancel()
	if err := s.stepHistoryRecorder.CreateStepTransition(
		writeCtx, sessionID, fromStepID, toStepID, trigger, nil, metadata,
	); err != nil {
		s.logger.Warn("failed to record auto step transition",
			zap.String("session_id", sessionID),
			zap.String("from_step_id", fromStepID),
			zap.String("to_step_id", toStepID),
			zap.Error(err))
	}
}

// recordManualStepTransition writes the ADR 0015 audit row for an
// agent-initiated move_task_kandev call that could not apply inline because
// the calling session was still RUNNING/STARTING (applyPendingMove, deferred
// via messagequeue.PendingMove). This is the agent half of
// StepTransitionTriggerManual — the user/HTTP half is recorded by
// task/service.MoveTaskWithOptions. Nil-safe and failure-swallowing, same as
// recordAutoStepTransition.
func (s *Service) recordManualStepTransition(ctx context.Context, sessionID, fromStepID, toStepID string, actors ...wfmodels.StepTransitionActor) {
	if s.stepHistoryRecorder == nil || sessionID == "" {
		return
	}
	// Test doubles can remain synchronous. Production workflow service uses the
	// queue branch below.
	if asyncRecorder, ok := s.stepHistoryRecorder.(asyncStepHistoryRecorder); ok {
		if asyncRecorder.EnqueueStepTransition(sessionID, fromStepID, toStepID, wfmodels.StepTransitionTriggerManual, nil, nil) {
			return
		}
		// Fall through when the bounded worker is full or closed.
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.StepHistoryWriteTimeout)
	defer cancel()
	if err := s.stepHistoryRecorder.CreateStepTransition(
		writeCtx, sessionID, fromStepID, toStepID, wfmodels.StepTransitionTriggerManual, nil, nil,
	); err != nil {
		s.logger.Warn("failed to record manual step transition",
			zap.String("session_id", sessionID),
			zap.String("from_step_id", fromStepID),
			zap.String("to_step_id", toStepID),
			zap.Error(err))
	}
}

// onStepCompletionSignaled subscribes to events.WorkflowStepCompletionSignaled
// to handle the case where the agent's `step_complete_kandev` call lands
// AFTER the turn already ended — at that point processOnTurnCompleteViaEngine
// has already setSessionWaitingForInput. The subscriber re-triggers the
// transition pipeline so the gated step finally advances.
//
// Happy path (call lands before turn-end): the bag is already populated by
// the time processOnTurnCompleteViaEngine runs, the gating check passes,
// and the transition fires inline — the bus event arrives later and finds
// nothing to do (bag already cleared by the transition). Idempotent.
func (s *Service) onStepCompletionSignaled(ctx context.Context, event *bus.Event) *models.PendingStepCompletionSignal {
	taskID, sessionID, stepID, ok := parseStepCompletionEvent(event)
	if !ok {
		if event != nil && event.Data != nil {
			if _, isMap := event.Data.(map[string]interface{}); !isMap {
				s.logger.Warn("onStepCompletionSignaled: unexpected event payload type")
			}
		}
		return nil
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	ctx = withWorkflowProfileSwitchGuardHeld(ctx, sessionID, "")
	if s.isCancelInFlight(sessionID) {
		s.logger.Debug("deferring workflow step completion signal while cancellation is in progress",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		return nil
	}

	return s.reconcileStepCompletionSignalLocked(ctx, taskID, sessionID, stepID)
}

// reconcileStepCompletionSignalLocked re-checks a pending step-completion
// signal against the task's current state and, if still valid, drives the
// transition. Callers must already hold sessionID's cancelInFlight guard —
// this is the case for onStepCompletionSignaled's bus subscriber; for the
// turn-failure settle point in handleRecoverableFailureLocked, which gives
// the ADR 0015 reconciler a second chance when the turn never reached a
// successful processOnTurnCompleteViaEngine call; and for the stuck-session
// watchdog, which gives it that same second chance when a turn never
// reaches turn-end or a failure event at all.
func (s *Service) reconcileStepCompletionSignalLocked(ctx context.Context, taskID, sessionID, stepID string) *models.PendingStepCompletionSignal {
	ctx = withWorkflowProfileSwitchGuardHeld(ctx, sessionID, "")
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("reconcileStepCompletionSignalLocked: failed to load session",
			zap.String("session_id", sessionID), zap.Error(err))
		return nil
	}
	// If the session is still running (turn hasn't ended yet) the inline
	// turn-end check will pick the signal up — no out-of-band work needed.
	// Only act on signals that arrive while the session is waiting.
	if session.State != models.TaskSessionStateWaitingForInput {
		return nil
	}

	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("reconcileStepCompletionSignalLocked: failed to load task",
			zap.String("task_id", taskID), zap.Error(err))
		return nil
	}
	if task.WorkflowStepID != stepID {
		s.logger.Debug("reconcileStepCompletionSignalLocked: signal stale (step changed)",
			zap.String("signal_step", stepID), zap.String("current_step", task.WorkflowStepID))
		// Only clear the bag when its current contents are themselves
		// stale (matching THIS subscriber's stepID). Re-load the session
		// before checking: the local `session` snapshot was taken when
		// the subscriber fired and may be older than a concurrent
		// write from the new step's agent. Without the reload the
		// in-memory check could see a stale signal that's already been
		// cleared/replaced and erase a freshly-written valid bag entry.
		latestSession, loadErr := s.repo.GetTaskSession(ctx, sessionID)
		if loadErr != nil {
			return nil
		}
		if existing, ok := models.LoadPendingStepSignal(latestSession.Metadata); ok && existing.StepID == stepID {
			s.clearConsumedStepSignal(ctx, latestSession)
		}
		return nil
	}

	if !s.stepIsSignalGated(ctx, task.WorkflowStepID) {
		return nil
	}

	observed, _ := models.LoadPendingStepSignal(session.Metadata)
	// Drive the transition via the engine path. It will re-read the bag
	// and consume it through the same code path the inline turn-end uses.
	s.processOnTurnCompleteViaEngine(ctx, taskID, session)

	latest, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || latest.State != models.TaskSessionStateWaitingForInput {
		return nil
	}
	pending, ok := models.LoadPendingStepSignal(latest.Metadata)
	if !ok || pending.SignalID == "" || pending.SignalID == observed.SignalID {
		return nil
	}
	// A replacement won while this consumer held its guard. Give the current
	// source one more wakeup; the next pass reads durable state again.
	return &pending
}

// parseStepCompletionEvent extracts (task_id, session_id, step_id) from a
// step-completion bus event. Returns ok=false when the event is nil/empty,
// the payload isn't a map, or any required ID is missing.
func parseStepCompletionEvent(event *bus.Event) (taskID, sessionID, stepID string, ok bool) {
	if event == nil || event.Data == nil {
		return "", "", "", false
	}
	data, isMap := event.Data.(map[string]interface{})
	if !isMap {
		return "", "", "", false
	}
	taskID = models.StringFromAny(data["task_id"])
	sessionID = models.StringFromAny(data["session_id"])
	stepID = models.StringFromAny(data["step_id"])
	if taskID == "" || sessionID == "" || stepID == "" {
		return "", "", "", false
	}
	return taskID, sessionID, stepID, true
}

// stepIsSignalGated reports whether the given workflow step opts in to
// the ADR-0015 explicit-signal gate. False on a missing step-getter or
// any lookup error — those land the subscriber on the safe side (don't
// auto-advance a step we can't classify).
func (s *Service) stepIsSignalGated(ctx context.Context, stepID string) bool {
	if s.workflowStepGetter == nil {
		return false
	}
	currentStep, err := s.workflowStepGetter.GetStep(ctx, stepID)
	if err != nil || currentStep == nil {
		s.logger.Debug("onStepCompletionSignaled: cannot load current step, skipping",
			zap.String("step_id", stepID), zap.Error(err))
		return false
	}
	if !currentStep.AutoAdvanceRequiresSignal {
		s.logger.Debug("onStepCompletionSignaled: step is not signal-gated, ignoring",
			zap.String("step_id", currentStep.ID))
		return false
	}
	return true
}
