//revive:disable:file-length-limit // Workflow event handlers share one transition dispatch boundary.
package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/entityrefs"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	runsservice "github.com/kandev/kandev/internal/runs/service"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	workflowadapters "github.com/kandev/kandev/internal/workflow/adapters"
	"github.com/kandev/kandev/internal/workflow/engine"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	"github.com/kandev/kandev/internal/workflow/stepentry"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// workflowMoveMarkerOptionsKey is the sub-key under the transient
// workflow_move_pending task marker that stores the encoded one-shot entry
// options. It must match the writer in task/service (workflowMoveOptionsKey).
const workflowMoveMarkerOptionsKey = "options"

type turnCompletionCause string

var (
	errDeferredMoveAlreadyApplied           = errors.New("deferred move already applied")
	errDeferredMoveSourceChanged            = errors.New("deferred move source changed")
	errReusableSessionNoLongerActive        = errors.New("reusable session is no longer active")
	errWorkflowAutoStartSessionTerminalized = errors.New("workflow auto-start session terminalized")
	errContextResetCancellationConflict     = errors.New("context reset cancellation is already in progress")
	errSessionAttachmentTransferUnavailable = errors.New("session attachment transfer service is unavailable")
)

const (
	workflowResetFailureCode    = "workflow_context_reset_failed"
	workflowResetFailureMessage = "Context reset failed. The workflow step prompt did not start."
)

// workflowResetFailureCleanupTimeout bounds each failure-settlement stage. It
// remains a variable so tests can force a persistence timeout without waiting
// for the production budget.
var workflowResetFailureCleanupTimeout = 5 * time.Second

func sessionAttachmentTransfererAvailable(transfer SessionAttachmentTransferer) bool {
	if transfer == nil {
		return false
	}
	value := reflect.ValueOf(transfer)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !value.IsNil()
	default:
		return true
	}
}

type workflowAutoStartSessionTerminalizedError struct {
	state models.TaskSessionState
}

func (e *workflowAutoStartSessionTerminalizedError) Error() string {
	return errWorkflowAutoStartSessionTerminalized.Error()
}

func (e *workflowAutoStartSessionTerminalizedError) Unwrap() error {
	return errWorkflowAutoStartSessionTerminalized
}

func newWorkflowAutoStartSessionTerminalizedError(session *models.TaskSession) error {
	var state models.TaskSessionState
	if session != nil {
		state = session.State
	}
	return &workflowAutoStartSessionTerminalizedError{state: state}
}

func workflowAutoStartWasCancelled(err error) bool {
	var terminalized *workflowAutoStartSessionTerminalizedError
	return errors.As(err, &terminalized) && terminalized.state == models.TaskSessionStateCancelled
}

type taskMetadataKeyRemover interface {
	RemoveTaskMetadataKey(context.Context, string, string) (bool, error)
}

type manualMoveLifecycleMarkerCleaner interface {
	ClearManualMoveLifecycleMarkersIfCompleted(context.Context, string, time.Time) (bool, error)
}

type taskMetadataKeySetter interface {
	SetTaskMetadataKey(context.Context, string, string, interface{}) error
}

type taskMetadataKeySetterIfNoActiveSession interface {
	SetTaskMetadataKeyIfNoActiveSession(context.Context, string, string, interface{}) (bool, error)
}

// taskMetadataCarryTaker is the compare-and-swap claim behind the
// completion-handoff carry token. A repository that lacks it degrades to
// today's behavior (no handoff delivered) rather than erroring.
type taskMetadataCarryTaker interface {
	TakeTaskMetadataKeyIfDestinationStep(
		ctx context.Context, taskID, key, expectedStepID, expectedStamp string,
	) (json.RawMessage, bool, error)
}

type lifecycleTaskMetadataLister interface {
	ListTasksWithMetadataKey(context.Context, string) ([]*models.Task, error)
}

type taskMovedLifecyclePrerequisites struct {
	session    *models.TaskSession
	fromStep   *wfmodels.WorkflowStep
	targetStep *wfmodels.WorkflowStep
}

const (
	turnCompletionCauseAgentTurn        turnCompletionCause = "agent_turn"
	turnCompletionCauseUserCancellation turnCompletionCause = "user_cancellation"
)

// processOnTurnComplete processes the on_turn_complete events for the current step.
// Returns true if a transition occurred (step change happened).
func (s *Service) processOnTurnComplete(ctx context.Context, task *models.Task, session *models.TaskSession) bool {
	return s.processOnTurnCompleteWithCause(ctx, task, session, turnCompletionCauseAgentTurn)
}

func (s *Service) processOnTurnCompleteWithCause(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	cause turnCompletionCause,
) bool {
	if task != nil {
		ctx = models.WithWorkflowCompletionCause(ctx, task.ID, string(cause))
	}
	if task != nil && session != nil && s.suppressTurnCompletionForWorkflowWait(ctx, task.ID, session) {
		s.setSessionWaitingForInput(ctx, task.ID, session.ID, session)
		return false
	}
	if s.shouldSkipLegacyTurnCompletion(task, session, cause) {
		return false
	}

	taskID := task.ID
	sessionID := session.ID
	currentStep, ok := s.loadLegacyTurnCompletionStep(ctx, task, session)
	if !ok || !s.shouldRunLegacyTurnCompletion(ctx, task, session, currentStep, cause) {
		return false
	}
	ctx, ok = s.withWorkflowSessionOwnerGuardForCompletion(ctx, task, session, currentStep)
	if !ok {
		s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
		return false
	}

	ctx = s.withStepCompletionEntryGuard(ctx, taskID, session, currentStep, cause)
	ctx, completionAllowed := s.verifyAutomaticWorkflowCompletion(ctx, taskID, task, currentStep)
	if !completionAllowed {
		s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
		return false
	}

	// Process side-effect actions first, then find the first transition action
	transitionAction := s.processTurnCompleteActions(ctx, session, currentStep)

	// If no transition action found, just apply side effects and wait
	if transitionAction == nil {
		s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
		return false
	}
	targetStepID, ok := s.resolveTransitionTargetStep(ctx, taskID, sessionID, currentStep, transitionAction)
	if !ok {
		return false
	}
	if cause == turnCompletionCauseUserCancellation {
		ctx = cancellationTransitionAttribution(ctx)
	}
	transitionCapture := &workflowTransitionErrorCapture{}
	s.executeStepTransition(withWorkflowTransitionErrorCapture(ctx, transitionCapture), taskID, sessionID, currentStep, targetStepID, true)
	return transitionCapture.err == nil
}

func (s *Service) shouldSkipLegacyTurnCompletion(
	task *models.Task,
	session *models.TaskSession,
	cause turnCompletionCause,
) bool {
	if task == nil || session == nil || session.ID == "" || s.workflowStepGetter == nil {
		return true
	}
	if cause != turnCompletionCauseUserCancellation {
		return false
	}
	if isTerminalSessionState(session.State) {
		return true
	}
	if task.IsEphemeral || task.IsFromOffice || taskArchived(task) {
		s.logger.Debug("skipping user cancellation completion for ineligible task",
			zap.String("task_id", task.ID))
		return true
	}
	return false
}

func (s *Service) loadLegacyTurnCompletionStep(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
) (*wfmodels.WorkflowStep, bool) {
	if task.WorkflowStepID == "" {
		s.logger.Debug("task has no workflow step, skipping transition",
			zap.String("session_id", session.ID))
		return nil, false
	}
	currentStep, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil || currentStep == nil {
		s.logger.Warn("failed to get workflow step for transition",
			zap.String("workflow_step_id", task.WorkflowStepID),
			zap.Error(err))
		return nil, false
	}
	return currentStep, true
}

func (s *Service) shouldRunLegacyTurnCompletion(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	currentStep *wfmodels.WorkflowStep,
	cause turnCompletionCause,
) bool {
	if len(currentStep.Events.OnTurnComplete) == 0 {
		s.logger.Debug("step has no on_turn_complete actions, waiting for user",
			zap.String("step_id", currentStep.ID),
			zap.String("step_name", currentStep.Name))
		s.setSessionWaitingForInput(ctx, task.ID, session.ID, session)
		return false
	}
	if cause == turnCompletionCauseUserCancellation && !currentStep.CancelTriggersTurnComplete {
		s.logger.Debug("user cancellation completion is disabled for step",
			zap.String("step_id", currentStep.ID),
			zap.String("step_name", currentStep.Name))
		return false
	}
	if s.turnCompleteBlockedByUserInput(ctx, task.ID, session.ID, session) {
		return false
	}
	if cause != turnCompletionCauseUserCancellation && currentStep.AutoAdvanceRequiresSignal {
		_, has := s.matchingStepCompletionSignal(ctx, task.ID, currentStep.ID, session)
		if !has {
			s.logger.Debug("on_turn_complete gated on explicit signal (legacy path)",
				zap.String("step_id", currentStep.ID))
			s.setSessionWaitingForInput(ctx, task.ID, session.ID, session)
			return false
		}
	}
	return true
}

func (s *Service) resolveTransitionTargetStep(ctx context.Context, taskID, sessionID string, currentStep *wfmodels.WorkflowStep, action *wfmodels.OnTurnCompleteAction) (string, bool) {
	switch action.Type {
	case wfmodels.OnTurnCompleteMoveToNext:
		nextStep, err := s.workflowStepGetter.GetNextStepByPosition(ctx, currentStep.WorkflowID, currentStep.Position)
		if err != nil {
			s.logger.Warn("failed to get next step by position",
				zap.String("workflow_id", currentStep.WorkflowID),
				zap.Int("current_position", currentStep.Position),
				zap.Error(err))
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
			return "", false
		}
		if nextStep == nil {
			s.logger.Debug("no next step found (last step), staying", zap.String("step_name", currentStep.Name))
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
			return "", false
		}
		return nextStep.ID, true
	case wfmodels.OnTurnCompleteMoveToPrevious:
		prevStep, err := s.workflowStepGetter.GetPreviousStepByPosition(ctx, currentStep.WorkflowID, currentStep.Position)
		if err != nil {
			s.logger.Warn("failed to get previous step by position",
				zap.String("workflow_id", currentStep.WorkflowID),
				zap.Int("current_position", currentStep.Position),
				zap.Error(err))
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
			return "", false
		}
		if prevStep == nil {
			s.logger.Debug("no previous step found (first step), staying", zap.String("step_name", currentStep.Name))
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
			return "", false
		}
		return prevStep.ID, true
	case wfmodels.OnTurnCompleteMoveToStep:
		var targetStepID string
		if action.Config != nil {
			if sid, ok := action.Config["step_id"].(string); ok {
				targetStepID = sid
			}
		}
		if targetStepID == "" {
			s.logger.Warn("move_to_step action missing step_id config", zap.String("step_id", currentStep.ID))
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
			return "", false
		}
		return targetStepID, true
	}
	return "", false
}

// processOnTurnStart processes the on_turn_start events for the current step.
// This is called when a user sends a message. Returns true if a transition occurred.
func (s *Service) processOnTurnStart(ctx context.Context, task *models.Task, session *models.TaskSession) bool {
	transitioned, _ := s.processOnTurnStartWithBeforeTransition(ctx, task, session, nil, false)
	return transitioned
}

func (s *Service) processOnTurnStartWithBeforeTransition(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	beforeTransition func() error,
	strictEvaluation bool,
) (bool, error) {
	if session.ID == "" || s.workflowStepGetter == nil || task.WorkflowStepID == "" {
		return false, nil
	}

	currentStep, transitionAction, found, err := s.findOnTurnStartTransitionAction(
		ctx, task.WorkflowStepID, strictEvaluation,
	)
	if err != nil || !found {
		return false, err
	}
	targetStepID, ok, resolveErr := s.resolveTurnStartTargetStep(ctx, currentStep, transitionAction)
	if resolveErr != nil && strictEvaluation {
		return false, resolveErr
	}
	if !ok {
		return false, nil
	}
	if beforeTransition != nil {
		if err := beforeTransition(); err != nil {
			return false, err
		}
	}

	s.logger.Info("on_turn_start triggered step transition",
		zap.String("task_id", task.ID),
		zap.String("session_id", session.ID),
		zap.String("from_step", currentStep.Name),
		zap.String("action", string(transitionAction.Type)))

	// Execute the step transition WITHOUT triggering on_enter auto-start
	// (user is about to send a message, the prompt will come from them)
	s.executeStepTransition(ctx, task.ID, session.ID, currentStep, targetStepID, false)
	return true, nil
}

func (s *Service) findOnTurnStartTransitionAction(
	ctx context.Context,
	workflowStepID string,
	strictEvaluation bool,
) (*wfmodels.WorkflowStep, *wfmodels.OnTurnStartAction, bool, error) {
	currentStep, err := s.loadOnTurnStartStep(ctx, workflowStepID, strictEvaluation)
	if err != nil || currentStep == nil || len(currentStep.Events.OnTurnStart) == 0 {
		return nil, nil, false, err
	}
	for i := range currentStep.Events.OnTurnStart {
		action := &currentStep.Events.OnTurnStart[i]
		if isTurnStartTransitionAction(action) {
			return currentStep, action, true, nil
		}
	}
	return nil, nil, false, nil
}

func (s *Service) loadOnTurnStartStep(
	ctx context.Context,
	workflowStepID string,
	strictEvaluation bool,
) (*wfmodels.WorkflowStep, error) {
	currentStep, err := s.workflowStepGetter.GetStep(ctx, workflowStepID)
	if err == nil && currentStep != nil {
		return currentStep, nil
	}
	if strictEvaluation {
		if err != nil {
			return nil, fmt.Errorf("load on_turn_start workflow step %q: %w", workflowStepID, err)
		}
		return nil, fmt.Errorf("load on_turn_start workflow step %q: step is nil", workflowStepID)
	}
	s.logger.Warn("failed to get workflow step for on_turn_start",
		zap.String("workflow_step_id", workflowStepID),
		zap.Error(err))
	return nil, nil
}

func isTurnStartTransitionAction(action *wfmodels.OnTurnStartAction) bool {
	switch action.Type {
	case wfmodels.OnTurnStartMoveToNext, wfmodels.OnTurnStartMoveToPrevious, wfmodels.OnTurnStartMoveToStep:
		return true
	default:
		return false
	}
}

// ProcessOnTurnStartResult reports whether the initiating prompt must wait for
// WIP admission before it can be delivered.
type ProcessOnTurnStartResult struct {
	Queued bool
}

// ProcessOnTurnStart is the public API for triggering on_turn_start events.
// Called by message handlers before sending a prompt to the agent.
func (s *Service) ProcessOnTurnStart(ctx context.Context, taskID, sessionID string) (ProcessOnTurnStartResult, error) {
	return s.processOnTurnStartAdmission(ctx, taskID, sessionID, false)
}

func (s *Service) processOnTurnStartAdmission(
	ctx context.Context,
	taskID, sessionID string,
	strict bool,
) (ProcessOnTurnStartResult, error) {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	return s.processOnTurnStartAdmissionWithGuard(ctx, taskID, sessionID, strict, lock, true)
}

func (s *Service) processOnTurnStartAdmissionWithGuard(
	ctx context.Context,
	taskID, sessionID string,
	strict bool,
	lock *cancelInFlightMutex,
	waitForCancellation bool,
) (ProcessOnTurnStartResult, error) {
	ctx = withWorkflowProfileSwitchGuardHeld(ctx, sessionID, "")
	if waitForCancellation {
		if err := s.waitForCancellationWithGuard(ctx, sessionID, lock.Unlock, lock.Lock); err != nil {
			return ProcessOnTurnStartResult{}, err
		}
	} else if s.currentCancellation(sessionID) != nil {
		return ProcessOnTurnStartResult{}, executor.ErrExecutionAlreadyRunning
	}

	session, err := s.prepareOnTurnStartSession(ctx, taskID, sessionID)
	if err != nil {
		return ProcessOnTurnStartResult{}, err
	}
	if err := s.evaluateOnTurnStartWorkflow(ctx, taskID, session, strict); err != nil {
		return ProcessOnTurnStartResult{}, err
	}
	return s.onTurnStartTaskAdmission(ctx, taskID)
}

func (s *Service) prepareOnTurnStartSession(
	ctx context.Context,
	taskID, sessionID string,
) (*models.TaskSession, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session for on_turn_start: %w", err)
	}
	s.clearInitialCreatePromptPassthroughForAcceptedUserTurn(ctx, session)
	if isTerminalSessionState(session.State) {
		return nil, &executor.SessionStateSupersededError{SessionID: session.ID, State: session.State}
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("load task for on_turn_start: %w", err)
	}
	if task != nil && task.State == v1.TaskStateCompleted && !models.IsCompletionFollowUpSession(session.Metadata) {
		if err := s.repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyCompletionFollowUp, true); err != nil {
			return nil, fmt.Errorf("mark completed task follow-up: %w", err)
		}
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata[models.SessionMetaKeyCompletionFollowUp] = true
	}
	// A fresh user message re-opens a step when its pending signal has not yet
	// triggered a transition.
	s.clearPendingStepSignal(ctx, session)
	return session, nil
}

func (s *Service) evaluateOnTurnStartWorkflow(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	strict bool,
) error {
	if strict {
		if _, err := s.processOnTurnStartViaEngineResult(ctx, taskID, session); err != nil {
			return fmt.Errorf("evaluate on_turn_start: %w", err)
		}
		return nil
	}
	s.processOnTurnStartViaEngine(ctx, taskID, session)
	return nil
}

func (s *Service) onTurnStartTaskAdmission(ctx context.Context, taskID string) (ProcessOnTurnStartResult, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		// Do not let a read race turn an unknown admission state into an
		// immediate prompt. The caller can retry after reconciliation.
		return ProcessOnTurnStartResult{Queued: true}, fmt.Errorf("load task admission after on_turn_start: %w", err)
	}
	return ProcessOnTurnStartResult{
		Queued: task != nil && !task.WIPAdmitted && task.QueuedForStepID != "",
	}, nil
}

// executeStepTransition moves a task/session from one step to another.
// If triggerOnEnter is true, on_enter actions (like auto_start_agent) are processed.
// If false, only the step change is applied (used for on_turn_start where the user is about to send a message).
func (s *Service) executeStepTransition(ctx context.Context, taskID, sessionID string, fromStep *wfmodels.WorkflowStep, toStepID string, triggerOnEnter bool) {
	settleFailedTransitionSession := func(transitionErr error) {
		recordWorkflowTransitionError(ctx, transitionErr)
		if triggerOnEnter {
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
			return
		}
		s.reportWorkflowTurnStartPreparationError(
			ctx,
			taskID,
			sessionID,
			s.prepareWorkflowTurnStartSessionState(ctx, taskID, sessionID),
		)
	}
	// Get the target step
	targetStep, err := s.workflowStepGetter.GetStep(ctx, toStepID)
	if err != nil {
		s.markStepCompletionBlocked(ctx, taskID, fromStep.ID, sessionID, models.StepCompletionReasonDestinationUnavailable)
		s.logger.Warn("failed to get target workflow step",
			zap.String("target_step_id", toStepID),
			zap.Error(err))
		settleFailedTransitionSession(err)
		return
	}

	// Get the task to update its workflow step
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to get task for workflow transition",
			zap.String("task_id", taskID),
			zap.Error(err))
		settleFailedTransitionSession(err)
		return
	}
	// Atomically admit the target step before exit side effects. A full target
	// is represented as a durable destination queue entry instead of a failed
	// transition.
	oldState := task.State
	task.WorkflowStepID = toStepID
	task.UpdatedAt = time.Now().UTC()
	// Capture the completion signal before admission and carry its handoff on
	// the same task snapshot. A queued destination can be promoted immediately
	// after this write, so a post-commit metadata write would leave a race where
	// the first prompt starts without its handoff.
	var consumedSignal *models.PendingStepCompletionSignal
	signalSession, signalErr := s.repo.GetTaskSession(ctx, sessionID)
	if signalErr != nil {
		s.logger.Warn("failed to load session for step handoff carry",
			zap.String("session_id", sessionID), zap.Error(signalErr))
	} else if triggerOnEnter && signalSession != nil {
		if signal, has := s.matchingStepCompletionSignal(ctx, taskID, fromStep.ID, signalSession); has {
			consumedSignal = signal
		}
		setStepHandoffCarryMetadata(task, toStepID, consumedSignal)
	}
	// executeStepTransition's two callers are always a genuine session turn:
	// on_turn_complete (triggerOnEnter=true) or on_turn_start (false).
	legacyTrigger := engine.TriggerOnTurnStart
	if triggerOnEnter {
		legacyTrigger = engine.TriggerOnTurnComplete
	}
	transitionCtx := engineTransitionAttribution(ctx, sessionID, legacyTrigger)
	fromStepID := ""
	if fromStep != nil {
		fromStepID = fromStep.ID
	}
	applied, err := s.updateTransitionTaskWithCapacityAndEffect(transitionCtx, task, fromStepID, targetStep)
	if err != nil {
		s.recordCompletionGateRefusal(ctx, taskID, fromStepID, sessionID, err)
		s.logger.Warn("workflow transition rejected or failed",
			zap.String("task_id", taskID),
			zap.String("from_step", fromStep.Name),
			zap.String("to_step", targetStep.Name),
			zap.Error(err))
		settleFailedTransitionSession(err)
		return
	}
	if !applied {
		if _, hasProof := models.WorkflowCompletionProofFromContext(transitionCtx, taskID, fromStepID); hasProof {
			s.markWorkflowCompletionProofStale(transitionCtx, taskID, fromStepID)
			recordWorkflowTransitionError(transitionCtx, errors.New("workflow completion proof became stale before admission"))
		}
		if models.WorkflowStepCompletionOwnsHandoff(transitionCtx, taskID, fromStepID) {
			if signalSession != nil && consumedSignal != nil {
				s.clearConsumedStepSignal(ctx, signalSession)
			}
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
		}
		return
	}
	s.supersedeWorkflowWaitsForDepartedStep(ctx, taskID, fromStepID)
	s.clearLowDiskResumeForTaskStep(ctx, taskID, fromStepID)
	s.recordWorkflowReviewOfferAfterTransition(ctx, taskID, fromStepID, toStepID, sessionID, consumedSignal)
	if !triggerOnEnter {
		markWorkflowTurnStartApplied(ctx, sessionID)
	}
	queued := task.QueuedForStepID != ""

	// Process on_exit only after the transition is durably admitted. Reload the
	// session so side effects use the same fresh snapshot as the old path; the
	// earlier signal snapshot was needed only to make carry part of admission.
	exitSession, exitErr := s.repo.GetTaskSession(ctx, sessionID)
	if exitErr != nil {
		s.logger.Warn("failed to load session for on_exit",
			zap.String("session_id", sessionID), zap.Error(exitErr))
	} else if exitSession != nil {
		s.processOnExit(ctx, taskID, exitSession, fromStep)
	}

	// Publish task updated event via the task service so the payload carries
	// the full context (session counts, primary session, repositories).
	s.publishTaskUpdated(ctx, task)
	if task.State == v1.TaskStateCompleted && task.State != oldState {
		s.publishTaskStateChanged(ctx, task, oldState)
		s.processParentChildrenCompletedForTaskState(ctx, taskID, task.State)
	}
	if !queued {
		s.processParentChildrenCompletedForTerminalStepMove(ctx, taskID, toStepID)
	}

	s.logger.Info("workflow transition completed",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("from_step", fromStep.Name),
		zap.String("to_step", targetStep.Name),
		zap.Bool("trigger_on_enter", triggerOnEnter))

	if s.workflowStore != nil {
		s.workflowStore.pullNextTaskOnVacate(ctx, fromStep.ID, taskID)
	}

	// A queued transition still commits: the task's step already changed
	// above, only entry into it is deferred until a queue promotion admits
	// the task. So the audit row and any handoff carry token are captured
	// here, before the queued check below returns — a later promotion
	// dispatches through StartSessionForWorkflowStep, which claims the token
	// itself and has no other way to learn one was ever written. Only the
	// triggerOnEnter=true (legacy on_turn_complete) branch could have
	// consumed a signal; the on_turn_start branch records with no signal
	// metadata and never touches the token.
	trigger := wfmodels.StepTransitionTriggerTurnStart
	if triggerOnEnter {
		trigger = wfmodels.StepTransitionTriggerAutoComplete
	}
	s.recordAutoStepTransition(ctx, sessionID, fromStep.ID, toStepID, consumedSignal, trigger)
	if queued {
		if triggerOnEnter {
			if signalSession != nil {
				s.clearConsumedStepSignal(ctx, signalSession)
			}
			s.setSessionWaitingForInput(ctx, taskID, sessionID)
		} else {
			s.reportWorkflowTurnStartPreparationError(
				ctx,
				taskID,
				sessionID,
				s.prepareWorkflowTurnStartSessionState(ctx, taskID, sessionID),
			)
		}
		return
	}

	if triggerOnEnter {
		// ADR 0015 — clear any pending completion-signal bag for the
		// step we just left. Only on_turn_complete transitions trigger
		// gating, so the triggerOnEnter=true branch is the only one
		// that could have consumed a signal; on_turn_start moves leave
		// the bag alone (it's still tied to an unsignaled step we have
		// not left). The session struct isn't used after this point,
		// so skip the extra GetTaskSession round-trip and write
		// straight to the DB by session_id.
		if signalSession != nil {
			s.clearConsumedStepSignal(ctx, signalSession)
		}
		// Automated transitions always clear review: the agent just completed
		// a turn, so any pending review from a prior step is stale regardless
		// of whether the new step has auto_start_agent. Match the engine path's
		// asynchronous on_enter dispatch: terminal-event handlers own the
		// session cancel guard through this transition, and inline auto-start
		// would re-enter that non-reentrant guard from PromptTask.
		go s.finalizeStepEnter(
			context.WithoutCancel(ctx),
			taskID,
			sessionID,
			targetStep,
			task.Description,
			true,
			fromStep,
		)
	} else {
		// on_turn_start transitions: user is about to send a message, no on_enter needed.
		// However, we still need to switch the agent profile if the target step requires
		// a different one — the user's prompt should go to the correct agent.
		currentSession, err := s.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			s.reportWorkflowTurnStartPreparationError(
				ctx,
				taskID,
				sessionID,
				fmt.Errorf("load session for workflow profile switch: %w", err),
			)
			return
		}
		if currentSession == nil {
			s.reportWorkflowTurnStartPreparationError(
				ctx,
				taskID,
				sessionID,
				fmt.Errorf("load session for workflow profile switch: session %q is nil", sessionID),
			)
			return
		}
		if currentSession.IsAdHoc() && targetStep.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
			s.launchProcessOnEnter(withoutWorkflowProfileSwitchGuard(context.WithoutCancel(ctx)), taskID, currentSession, targetStep, task.Description, task.WorkflowStepTransitionID, fromStep, nil)
			return
		}
		effectiveSession, _, prepareErr := s.prepareWorkflowStepSession(
			ctx, taskID, currentSession, targetStep, fromStep,
		)
		if prepareErr != nil {
			s.reportWorkflowTurnStartPreparationError(ctx, taskID, currentSession.ID, prepareErr)
			return
		}
		if effectiveSession == nil || effectiveSession.ID == "" {
			s.reportWorkflowTurnStartPreparationError(
				ctx,
				taskID,
				sessionID,
				fmt.Errorf("workflow profile preparation returned no turn-start recipient"),
			)
			return
		}
		if !currentSession.IsAdHoc() {
			markWorkflowTurnStartRecipient(ctx, effectiveSession.ID)
		}
		s.reportWorkflowTurnStartPreparationError(
			ctx,
			taskID,
			effectiveSession.ID,
			s.prepareWorkflowTurnStartSessionState(ctx, taskID, effectiveSession.ID),
		)
	}
}

func (s *Service) updateTransitionTaskWithCapacity(
	ctx context.Context,
	task *models.Task,
	fromStepID string,
	targetStep *wfmodels.WorkflowStep,
) error {
	_, err := s.updateTransitionTaskWithCapacityAndEffect(ctx, task, fromStepID, targetStep)
	return err
}

func (s *Service) updateTransitionTaskWithCapacityAndEffect(
	ctx context.Context,
	task *models.Task,
	fromStepID string,
	targetStep *wfmodels.WorkflowStep,
) (bool, error) {
	if _, guarded := models.WorkflowStepTransitionGuardFromContext(ctx, task.ID, fromStepID); guarded {
		return guardedStepCompletionMove(ctx, s.repo, task, fromStepID, targetStep)
	}

	if targetStep == nil {
		return true, s.repo.UpdateTaskPreservingDeferredLaunch(ctx, task)
	}
	if effect := workflowEffectFromContext(ctx); effect != nil {
		if effectRepo, ok := s.repo.(workflowMoveAdmissionEffectRepository); ok {
			_, applied, err := effectRepo.UpdateTaskWithWorkflowStepAdmissionAndEffect(
				ctx, task, fromStepID, targetStep.ID, targetStep.WIPLimit, effect,
			)
			return applied, err
		}
	}
	if appliedRepo, ok := s.repo.(workflowMoveAdmissionAppliedRepository); ok {
		_, applied, err := appliedRepo.UpdateTaskWithWorkflowStepAdmissionReportingApplied(ctx, task, fromStepID, targetStep.ID, targetStep.WIPLimit)
		return applied, err
	}
	admissionRepo, ok := s.repo.(workflowMoveAdmissionRepository)
	if !ok {
		return false, fmt.Errorf("workflow step admission repository unavailable for step %s", targetStep.ID)
	}
	_, err := admissionRepo.UpdateTaskWithWorkflowStepAdmission(ctx, task, fromStepID, targetStep.ID, targetStep.WIPLimit)
	return true, err
}

// engineTriggerIsSessionOriginated reports whether an engine.Trigger is
// caused by a session's own turn (or an on_exit/on_enter reached through
// one). Every other trigger — a children-completed rollup, a scheduled
// evaluation, or any future non-session trigger — is system-caused even when
// the call site had to resolve *a* session to satisfy the engine's
// MachineState API shape, as processOnChildrenCompleted does.
func engineTriggerIsSessionOriginated(trigger engine.Trigger) bool {
	switch trigger {
	case engine.TriggerOnTurnStart, engine.TriggerOnTurnComplete, engine.TriggerOnEnter, engine.TriggerOnExit:
		return true
	default:
		return false
	}
}

// engineTransitionAttribution wraps ctx with the engine_transition trigger.
// An engine_transition is agent when it came from a session's turn
// (on_turn_start, on_turn_complete, or an on_exit/on_enter reached through
// one — the sessionID this function receives) and system when it came from a
// non-session trigger such as a children-completed rollup or a scheduled
// evaluation. Actor kind is decided by the engine trigger itself, not by
// sessionID presence alone: on_children_completed always resolves a session
// (the parent's active one) purely to satisfy the engine's MachineState API
// shape, and that session did not cause the transition.
//
// Does not overwrite an attribution the caller already set explicitly (the
// same outermost-caller-wins rule ApplyTransition uses) — executeStepTransition's
// legacy on_turn_complete path pre-wraps ctx with cancellationTransitionAttribution
// when the completion was forced by a cancellation, and that must survive.
func engineTransitionAttribution(ctx context.Context, sessionID string, trigger engine.Trigger) context.Context {
	if steptelemetry.HasTrigger(ctx) {
		return ctx
	}
	attribution := steptelemetry.Attribution{Trigger: steptelemetry.TriggerEngineTransition, ActorKind: steptelemetry.ActorSystem}
	if sessionID != "" && engineTriggerIsSessionOriginated(trigger) {
		attribution.ActorKind = steptelemetry.ActorAgent
		attribution.ActorID = sessionID
		attribution.SessionID = sessionID
	}
	return steptelemetry.WithAttribution(ctx, attribution)
}

// cancellationTransitionAttribution wraps ctx with the user_cancellation
// trigger for an on_turn_complete that only ran because a caller force-closed
// the turn (turnCompletionCauseUserCancellation), rather than the turn
// completing on its own — reached through the same code path an
// engine_transition is, but not attributable to the session's agent. Actor
// kind follows the same identity-on-context rule as manual_move: human with
// the cancelling request's user ID when authenticated, system with no ID
// otherwise. Deliberately does not set SessionID — the session is where the
// cancellation landed, not who caused it.
func cancellationTransitionAttribution(ctx context.Context) context.Context {
	actorKind, actorID := steptelemetry.HumanOrSystemActor(ctx)
	return steptelemetry.WithAttribution(ctx, steptelemetry.Attribution{
		Trigger:   steptelemetry.TriggerUserCancellation,
		ActorKind: actorKind,
		ActorID:   actorID,
	})
}

// handleTaskMoved handles manual task step changes (drag-and-drop, stepper "Move here").
// It processes on_exit for the source step and on_enter for the target step,
// including auto_start_agent, enable_plan_mode, and reset_agent_context.
// When no session exists yet, it checks if the target step has auto_start_agent
// and creates a new session via StartTask if needed.
func (s *Service) handleTaskMoved(ctx context.Context, data watcher.TaskMovedEventData) {
	s.commandSessions.Range(func(key, value any) bool {
		id := key.(string)
		if value.(*commandSession).taskID.Load() == data.TaskID {
			s.refreshCommands(ctx, id, "move")
		}
		return true
	})
	if data.FromStepID == "" || data.ToStepID == "" {
		s.logger.Debug("task.moved: skipping (missing step IDs)",
			zap.String("task_id", data.TaskID))
		return
	}
	if s.workflowStepGetter == nil {
		return
	}
	task, err := s.repo.GetTask(ctx, data.TaskID)
	if err != nil || task == nil {
		return
	}
	queued := data.QueuedForStepID != "" && !data.WIPAdmitted
	manualBarrier := !queued && manualMoveLifecyclePending(task)
	prerequisites, ok := s.loadTaskMovedLifecyclePrerequisites(ctx, data, queued, manualBarrier)
	if !ok {
		return
	}
	if queued {
		if task.WorkflowStepID != data.ToStepID || task.QueuedForStepID != data.QueuedForStepID || task.WIPAdmitted {
			return
		}
		if !s.ensureQueuedMoveExitDescriptor(ctx, task, data.FromStepID) {
			return
		}
	} else if task.WorkflowStepID != data.ToStepID {
		// The move event is published after the task write. A replay for a
		// later move must not re-run the older destination lifecycle.
		return
	}
	if data.FromStepID != data.ToStepID {
		s.clearLowDiskResumeForTaskStep(ctx, data.TaskID, data.FromStepID)
	}
	preparedAwaitingStart := prerequisites != nil && prerequisites.session != nil &&
		s.isWorkspaceOnlyPreparedPrimary(ctx, prerequisites.session)
	if s.queuePromotionBlockedByDependencies(
		ctx, task, data, queued, manualBarrier, prerequisites, preparedAwaitingStart,
	) {
		return
	}
	queuePromotionToken := queuePromotionLifecycleToken(task)
	if data.QueuePromotion && !s.claimMovedPromotion(ctx, task, data.StepTransitionID) {
		return
	}

	if !queued {
		s.processParentChildrenCompletedForTerminalStepMove(ctx, data.TaskID, data.ToStepID)
	}

	sessionlessEntry := data.SessionID == "" ||
		(preparedAwaitingStart && models.HasStartWhenUnblockedIntent(task))
	// No session yet — check if we need to create one via auto-start. A
	// workspace-only prepared primary on a pending deferred start still awaits
	// its first start and follows the same deferred-launch route.
	if sessionlessEntry {
		s.handleTaskMovedWithoutLoadedSession(ctx, data, task, prerequisites, queued, manualBarrier)
		return
	}

	if prerequisites != nil && prerequisites.session != nil {
		// A direct move can carry one-shot entry options on the transient
		// marker. Overlay them onto the (pre-loaded) target step so the ordinary
		// on_enter path applies the reset, profile, and appended instructions to
		// the copy; the durable step is never mutated. Queued (not yet admitted)
		// entries defer consumption until promotion, so skip them here.
		targetStep := prerequisites.targetStep
		if !queued {
			if moveOptions := s.workflowMovePendingOptions(task); moveOptions != nil && targetStep != nil {
				targetStep = workflowmove.OverlayStep(targetStep, moveOptions)
				s.clearWorkflowMovePending(ctx, task.ID)
			}
		}
		s.handleTaskMovedWithLoadedSession(ctx, data, prerequisites.session, prerequisites.fromStep, targetStep, manualBarrier, queuePromotionToken)
		return
	}
	s.handleTaskMovedWithBarrier(ctx, data, manualBarrier, queuePromotionToken)
}

func (s *Service) handleTaskMovedWithoutLoadedSession(
	ctx context.Context,
	data watcher.TaskMovedEventData,
	task *models.Task,
	prerequisites *taskMovedLifecyclePrerequisites,
	queued, manualBarrier bool,
) {
	if queued {
		// A task without a session has no source-session side effect to
		// run. Persist the completed no-op so promotion is not blocked by
		// the queued-move barrier.
		if s.persistQueuedMoveExitCompletion(ctx, task.ID) {
			s.clearManualMoveLifecyclePending(ctx, task.ID)
			s.continueQueuedMoveLifecycle(ctx, task.ID, data.FromStepID)
		}
		return
	}
	if manualBarrier {
		if s.persistManualMoveLifecycleCompletion(ctx, task.ID) {
			if err := s.continueManualMoveLifecycle(ctx, task.ID); err != nil {
				s.logger.Warn("manual move lifecycle continuation failed",
					zap.String("task_id", task.ID), zap.Error(err))
			}
		}
		return
	}
	if prerequisites != nil && prerequisites.targetStep != nil {
		s.autoStartTaskForLoadedStep(ctx, task, prerequisites.targetStep, "task.moved", data.QueuePromotion, data.StepTransitionID, false)
		return
	}
	s.handleTaskMovedNoSession(ctx, data)
}

// queuePromotionBlockedByDependencies reports whether a move or feeder
// promotion into an agent-start step must wait for task dependencies. The
// gate runs before the promotion marker is claimed so a blocked or unreadable
// dependency read preserves admission, the promotion descriptor, and the
// deferred launch request for replay once resolution can proceed. A genuine
// block with no saved launch request settles the current entry without
// launching so a later lifecycle sweep cannot replay it into a start. Ordinary
// active sessions keep their existing routing; a workspace-only prepared
// primary still passes this gate before its first start.
func (s *Service) queuePromotionBlockedByDependencies(
	ctx context.Context,
	task *models.Task,
	data watcher.TaskMovedEventData,
	queued, manualBarrier bool,
	prerequisites *taskMovedLifecyclePrerequisites,
	preparedAwaitingStart bool,
) bool {
	if task == nil || queued || manualBarrier {
		return false
	}
	if data.QueuePromotion {
		if data.SessionID != "" && !preparedAwaitingStart {
			return false
		}
	} else if !preparedAwaitingStart {
		return false
	}
	if prerequisites == nil || prerequisites.targetStep == nil ||
		!workflowmove.ShouldAutoStartAgent(prerequisites.targetStep, nil) {
		return false
	}
	blocked, gateErrored := s.dependencyBlocksAutoStart(ctx, task.ID, events.TaskMoved)
	if !blocked {
		return false
	}
	if !gateErrored {
		s.settleBlockedQueuePromotionWithoutDeferredStart(ctx, task, data.StepTransitionID)
	}
	return true
}

func hasDeferredLaunchRequest(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	if models.HasStartWhenUnblockedIntent(task) {
		return true
	}
	record, ok := task.Metadata[models.MetaKeyDeferredLaunch].(map[string]interface{})
	if !ok {
		return false
	}
	profileID, _ := record["agent_profile_id"].(string)
	return profileID != ""
}

// queuePromotionIsFeeder reports whether a pending promotion marker describes
// a cross-step feeder promotion. Same-step promotions keep the marker source
// equal to the task's current step.
func queuePromotionIsFeeder(task *models.Task) bool {
	if task == nil {
		return false
	}
	sourceStepID := queuePromotionSourceStep(task)
	return sourceStepID != "" && sourceStepID != task.WorkflowStepID
}

// claimQueuePromotionMarker claims the one-shot promotion marker for the entry
// this delivery owns. Feeder promotions use the pinned transition identity so
// an older replay cannot consume a marker replaced by a newer move; same-step
// and legacy markers retain their existing key-only claim semantics.
func (s *Service) claimQueuePromotionMarker(ctx context.Context, task *models.Task, deliveredEntryID int64) bool {
	if !hasQueuePromotionPending(task) {
		return false
	}
	if queuePromotionIsFeeder(task) {
		entryID := queuePromotionStampedEntryID(queuePromotionLifecycleToken(task))
		if entryID == 0 {
			entryID = deliveredEntryID
		}
		return s.claimMovedPromotion(ctx, task, entryID)
	}
	return s.claimTaskEventMetadata(ctx, task, models.MetaKeyQueuePromotionPending)
}

// blockQueuePromotionForDependencies gates a sessionless promotion, or one
// whose only active session is a workspace-only prepared primary, before its
// marker is claimed. It returns the effective session and reports whether the
// promotion must stop here.
func (s *Service) blockQueuePromotionForDependencies(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	deliveredEntryID int64,
	autoStartOnCreateClaimed bool,
) (*models.TaskSession, bool) {
	preparedAwaitingStart := s.isWorkspaceOnlyPreparedPrimary(ctx, session)
	if preparedAwaitingStart && models.HasStartWhenUnblockedIntent(task) {
		// A workspace-only prepared primary has not started its first agent turn
		// yet. Treat it as sessionless so the pending deferred start gates before
		// claiming the promotion and reuses the prepared primary when eligible.
		session = nil
	}
	if session != nil && !preparedAwaitingStart {
		return session, false
	}
	blocked, gateErrored := s.dependencyBlocksAutoStart(ctx, task.ID, "task.queue_promoted")
	if !blocked {
		return session, false
	}
	// Promotion controls WIP admission, not dependency readiness. Keep the
	// promotion lifecycle token and deferred launch intent intact for a genuine
	// deferred start or an unreadable gate retry; a real block with no saved
	// request settles the entry without launching.
	if !gateErrored {
		s.settleBlockedQueuePromotionWithoutDeferredStart(ctx, task, deliveredEntryID)
	}
	if autoStartOnCreateClaimed {
		s.discardAutoStartOnCreate(ctx, task.ID, "task.queue_promoted")
	}
	return session, true
}

func (s *Service) settleBlockedQueuePromotionWithoutDeferredStart(
	ctx context.Context, task *models.Task, deliveredEntryID int64,
) {
	if task == nil || !hasQueuePromotionPending(task) || hasDeferredLaunchRequest(task) {
		return
	}
	if s.claimQueuePromotionMarker(ctx, task, deliveredEntryID) {
		// One-shot move options belong to the settled entry; leaving the marker
		// behind would reject the next optioned move after recovery has nothing
		// left to dispatch.
		s.clearWorkflowMovePending(ctx, task.ID)
		s.logger.Debug("blocked queue promotion settled without launch",
			zap.String("task_id", task.ID))
	}
}

func (s *Service) claimMovedPromotion(ctx context.Context, task *models.Task, entryID int64) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	if entryID < 0 {
		return false
	}
	if _, ok := task.Metadata[models.MetaKeyQueuePromotionPending]; !ok {
		return false
	}
	claimer, ok := s.repo.(interface {
		ClaimQueuePromotionEntry(context.Context, string, int64) (bool, error)
	})
	if !ok {
		if entryID == 0 {
			return s.claimTaskEventMetadata(ctx, task, models.MetaKeyQueuePromotionPending)
		}
		s.logger.Warn("task.moved: repository cannot claim a specific promotion entry", zap.String("task_id", task.ID))
		return false
	}
	claimed, err := claimer.ClaimQueuePromotionEntry(ctx, task.ID, entryID)
	if err != nil {
		s.logger.Warn("task.moved: failed to claim promotion entry", zap.String("task_id", task.ID), zap.Error(err))
	}
	return err == nil && claimed
}

// workflowMovePendingOptions decodes the one-shot entry options carried on a
// task's transient workflow_move_pending marker. It returns nil when no marker
// is present or the payload is empty or undecodable (an ordinary move).
func (s *Service) workflowMovePendingOptions(task *models.Task) *workflowmove.EntryOptions {
	if task == nil || task.Metadata == nil {
		return nil
	}
	raw, ok := task.Metadata[models.MetaKeyWorkflowMovePending]
	if !ok {
		return nil
	}
	marker, ok := raw.(map[string]interface{})
	if !ok {
		return nil
	}
	encoded, _ := marker[workflowMoveMarkerOptionsKey].(string)
	if encoded == "" {
		return nil
	}
	options, err := workflowmove.DecodeEntryOptionsJSON([]byte(encoded))
	if err != nil {
		s.logger.Warn("failed to decode workflow move options marker",
			zap.String("task_id", task.ID), zap.Error(err))
		return nil
	}
	return options
}

// consumeIdleWorkflowMove reads and clears a pending move marker that asks to
// land idle: skip_step_prompt with no instructions. It is the step-independent
// form of the suppression check, used when the destination step cannot be read.
func (s *Service) consumeIdleWorkflowMove(ctx context.Context, task *models.Task) bool {
	options := s.workflowMovePendingOptions(task)
	if options == nil || !options.SkipStepPrompt || strings.TrimSpace(options.Instructions) != "" {
		return false
	}
	s.clearWorkflowMovePending(ctx, task.ID)
	return true
}

// clearWorkflowMovePending removes the transient marker once the target entry
// has been dispatched. A missing marker is a no-op. The options are already
// captured by the caller (overlaid step or threaded value) before this runs.
func (s *Service) clearWorkflowMovePending(ctx context.Context, taskID string) {
	if _, err := s.repo.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyWorkflowMovePending); err != nil {
		s.logger.Warn("failed to clear workflow move pending marker",
			zap.String("task_id", taskID), zap.Error(err))
	}
}

func (s *Service) loadTaskMovedLifecyclePrerequisites(
	ctx context.Context,
	data watcher.TaskMovedEventData,
	queued bool,
	manualBarrier bool,
) (*taskMovedLifecyclePrerequisites, bool) {
	if !queued && !data.QueuePromotion && !manualBarrier {
		return nil, true
	}
	prerequisites := &taskMovedLifecyclePrerequisites{}
	if data.QueuePromotion || manualBarrier {
		targetStep, ok := s.loadTaskMovedPromotionTarget(ctx, data)
		if !ok {
			return nil, false
		}
		prerequisites.targetStep = targetStep
	}
	if data.SessionID == "" {
		return prerequisites, true
	}
	session, fromStep, ok := s.loadTaskMovedSessionPrerequisites(ctx, data)
	if !ok {
		return nil, false
	}
	prerequisites.session = session
	prerequisites.fromStep = fromStep
	return prerequisites, true
}

func (s *Service) loadTaskMovedPromotionTarget(ctx context.Context, data watcher.TaskMovedEventData) (*wfmodels.WorkflowStep, bool) {
	targetStep, err := s.workflowStepGetter.GetStep(ctx, data.ToStepID)
	if err != nil || targetStep == nil {
		s.logger.Warn("task.moved: failed to load promotion target step",
			zap.String("task_id", data.TaskID),
			zap.String("step_id", data.ToStepID),
			zap.Error(err))
		return nil, false
	}
	return targetStep, true
}

func (s *Service) loadTaskMovedSessionPrerequisites(
	ctx context.Context,
	data watcher.TaskMovedEventData,
) (*models.TaskSession, *wfmodels.WorkflowStep, bool) {
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil || session == nil {
		s.logger.Warn("task.moved: failed to load lifecycle session",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return nil, nil, false
	}
	fromStep, err := s.workflowStepGetter.GetStep(ctx, data.FromStepID)
	if err != nil || fromStep == nil {
		s.logger.Warn("task.moved: failed to load lifecycle source step",
			zap.String("task_id", data.TaskID),
			zap.String("step_id", data.FromStepID),
			zap.Error(err))
		return nil, nil, false
	}
	return session, fromStep, true
}

// handleTaskMovedNoSession handles the case where a task is moved but has no session.
// If the target step has auto_start_agent, it creates a session and starts the agent
// using agent/executor profile IDs from the task's metadata.
func (s *Service) handleTaskMovedNoSession(ctx context.Context, data watcher.TaskMovedEventData) {
	s.autoStartTaskForStep(ctx, data.TaskID, data.ToStepID, "task.moved", data.StepTransitionID, false)
}

func (s *Service) handleTaskQueuePromoted(ctx context.Context, data watcher.TaskEventData) {
	s.handleTaskQueuePromotedWithAutoStartOnCreateClaimed(ctx, data, false)
}

// loadQueuePromotedTaskAndTargetStep loads and validates the task and its
// current workflow step for a task.queue_promoted delivery, returning
// ok=false for every condition under which the event should be dropped
// (load failure, no longer queued/admitted, or a manual move still mid-flight).
func (s *Service) loadQueuePromotedTaskAndTargetStep(ctx context.Context, taskID string) (*models.Task, *wfmodels.WorkflowStep, bool) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("task.queue_promoted: failed to load task", zap.String("task_id", taskID), zap.Error(err))
		return nil, nil, false
	}
	if task.QueuedForStepID != "" || !task.WIPAdmitted {
		return nil, nil, false
	}
	if queuedMoveExitPending(task) || manualMoveLifecyclePending(task) {
		// A manual move has not finished its lifecycle yet.
		// Keep the promotion token durable; source-exit completion will trigger
		// queue reconciliation and retry destination entry.
		return nil, nil, false
	}
	if s.workflowStepGetter == nil {
		s.logger.Warn("task.queue_promoted: workflow step lookup unavailable",
			zap.String("task_id", task.ID), zap.String("step_id", task.WorkflowStepID))
		return nil, nil, false
	}
	targetStep, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil || targetStep == nil {
		s.logger.Warn("task.queue_promoted: failed to load target step",
			zap.String("task_id", task.ID), zap.String("step_id", task.WorkflowStepID), zap.Error(err))
		return nil, nil, false
	}
	return task, targetStep, true
}

// handleTaskQueuePromotedWithAutoStartOnCreateClaimed is handleTaskQueuePromoted's
// implementation, parameterized by whether the caller already claimed
// MetaKeyAutoStartOnCreate for this launch attempt (see
// claimAutoStartOnCreateForLaunch). autoStartTaskForStep's queue-promotion
// redirect calls this directly so a create-time opt-in that handleTaskCreated
// already claimed carries through promotion instead of being silently
// dropped; every other caller goes through handleTaskQueuePromoted and passes
// false.
//
//nolint:cyclop // queue promotion has independent task, dependency, session, and token recovery states
func (s *Service) handleTaskQueuePromotedWithAutoStartOnCreateClaimed(ctx context.Context, data watcher.TaskEventData, autoStartOnCreateClaimed bool) {
	restoreCreateIntent := func() {
		if autoStartOnCreateClaimed {
			s.restoreAutoStartOnCreate(ctx, data.TaskID, "task.queue_promoted")
		}
	}
	task, targetStep, ok := s.loadQueuePromotedTaskAndTargetStep(ctx, data.TaskID)
	if !ok {
		restoreCreateIntent()
		return
	}
	if err := s.syncTaskStateForQueuePromotion(ctx, task, targetStep); err != nil {
		s.logger.Warn("task.queue_promoted: failed to synchronize task state",
			zap.String("task_id", task.ID), zap.Error(err))
		restoreCreateIntent()
		return
	}
	session, sessionErr := s.activeWorkflowSession(ctx, task, queuePromotionSourceStep(task))
	if errors.Is(sessionErr, models.ErrTaskSessionNotFound) {
		// Queued tasks deliberately have no session until promotion. Continue
		// into the no-session destination-entry path so deferred auto-start can run.
		session = nil
		sessionErr = nil
	}
	if sessionErr != nil {
		s.logger.Warn("task.queue_promoted: failed to load active session",
			zap.String("task_id", task.ID), zap.Error(sessionErr))
		restoreCreateIntent()
		return
	}
	session, blocked := s.blockQueuePromotionForDependencies(
		ctx, task, session, data.StepTransitionID, autoStartOnCreateClaimed)
	if blocked {
		return
	}
	// Read the source descriptor before claiming the one-shot promotion token.
	// The claim removes the marker durably and a repository implementation may
	// return a freshly materialized task on a later read; source ownership must
	// be captured while this delivery still owns the descriptor.
	sourceStep, sourceErr := s.loadQueuePromotionSourceStep(ctx, task)
	if sourceErr != nil {
		s.logger.Warn("task.queue_promoted: failed to load source step",
			zap.String("task_id", task.ID), zap.Error(sourceErr))
		restoreCreateIntent()
		return
	}
	queuePromotionToken := queuePromotionLifecycleToken(task)
	if !s.claimQueuePromotionMarker(ctx, task, data.StepTransitionID) {
		restoreCreateIntent()
		return
	}
	if remover, ok := s.repo.(taskMetadataKeyRemover); ok {
		_, _ = remover.RemoveTaskMetadataKey(ctx, task.ID, models.MetaKeyQueuedMoveExitCompleted)
	}
	s.processParentChildrenCompletedForTerminalStepMove(ctx, task.ID, targetStep.ID)
	if session != nil {
		// A WIP-queued optioned move persists its one-shot options on the
		// transient marker during deferred admission for consumption here, once
		// admission clears. Overlay them onto a copy of the durable step so
		// the on_enter path applies the reset, profile, and appended
		// instructions; the durable step is never mutated. Clear the marker so
		// the options are applied exactly once and cannot strand and block a
		// later optioned move (task/service rejects a new optioned move while a
		// marker is present).
		entryStep := targetStep
		if moveOptions := s.workflowMovePendingOptions(task); moveOptions != nil {
			entryStep = workflowmove.OverlayStep(targetStep, moveOptions)
			s.clearWorkflowMovePending(ctx, task.ID)
		}
		entryID := s.queuePromotionEntryID(ctx, task.ID, data.StepTransitionID, queuePromotionToken)
		go func() {
			if err := s.finalizeStepEnter(context.WithoutCancel(ctx), task.ID, session.ID, entryStep, task.Description, entryStep.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent), sourceStep, entryID); err != nil {
				s.restoreTaskLifecycleToken(context.WithoutCancel(ctx), task.ID, models.MetaKeyQueuePromotionPending, queuePromotionToken, "task.queue_promoted")
				if autoStartOnCreateClaimed {
					s.restoreAutoStartOnCreate(context.WithoutCancel(ctx), task.ID, "task.queue_promoted")
				}
				return
			}
			if autoStartOnCreateClaimed {
				s.completeAutoStartOnCreate(context.WithoutCancel(ctx), task.ID, "task.queue_promoted")
			}
			if s.onTaskQueuePromotionEntryComplete != nil {
				s.onTaskQueuePromotionEntryComplete()
			}
		}()
		return
	}
	s.autoStartTaskForLoadedStep(ctx, task, targetStep, "task.queue_promoted", true, data.StepTransitionID, autoStartOnCreateClaimed)
}

// handleTaskCreated lets a task that is created directly onto a step whose
// on_enter carries auto_start_agent actually launch. Every other trigger
// that reaches autoStartTaskForStep represents a task ENTERING a step via a
// transition (task.moved, task.queue_promoted, dependency resolution); a
// freshly created task enters its start step too, but nothing evaluated
// on_enter for it before this handler existed.
//
// The guard is a POSITIVE opt-in (models.HasAutoStartOnCreateIntent), not an
// absence check. An earlier version launched unless the task carried
// MetaKeyDeferredLaunch, treating every other absence as "no launch opinion,
// please auto-start" — but REST/MCP/WS creates without start_agent or
// prepare_session never set that key either, so a task explicitly created
// without a launch request got auto-started anyway. Requiring an explicit
// MetaKeyAutoStartOnCreate marker means only a producer that actually wants
// create-time on_enter evaluation gets it (today: CreateOfficeTaskInWorkflow,
// for materialized heavy-routine runs); every other producer's silence is
// left exactly as before.
//
// Office tasks (task.IsFromOffice) are excluded even when opted in: the
// office subscriber's own task.created handler already queues a run for
// every office task using a different idempotency key than
// autoStartOfficeTaskForLoadedStep's, so both firing would double-queue the
// same task. No current opt-in producer creates office tasks — heavy
// routines are never IsFromOffice — but the exclusion is explicit rather
// than incidental on that non-overlap.
//
// No MetaKeyDeferredLaunch check is needed here: repository.CreateTask
// unconditionally clears that key (models.DropWIPDeferredLaunch) for any
// task admitted directly onto a step, which is every task this handler
// fires for — a fresh task lands here precisely because it wasn't queued.
// A task that IS queued (QueuedForStepID != "") keeps the key, but
// autoStartTaskForStep's own leading check already returns before doing
// anything with it. Either way the key can never change this handler's
// outcome, so checking it here would be dead code.
//
// The opt-in itself is claimed before launching, the same one-shot-token
// pattern used for MetaKeyQueuePromotionPending. The claim also writes a
// durable in-flight marker before removing the intent, so a process exit
// cannot erase the last recovery signal. Only the delivery that wins the
// local and database ownership hand-off proceeds.
func (s *Service) handleTaskCreated(ctx context.Context, data watcher.TaskEventData) {
	task, err := s.repo.GetTask(ctx, data.TaskID)
	if err != nil || task == nil {
		if err != nil {
			s.logger.Warn("task.created: failed to load task", zap.String("task_id", data.TaskID), zap.Error(err))
		}
		return
	}
	if !autoStartOnCreateActionable(task) {
		return
	}
	sessions, err := s.repo.ListTaskSessions(ctx, task.ID)
	if err != nil {
		s.logger.Warn("task.created: failed to check existing sessions", zap.String("task_id", task.ID), zap.Error(err))
		return
	}
	if len(sessions) > 0 {
		s.completeAutoStartOnCreate(ctx, task.ID, events.TaskCreated)
		return
	}
	if result := s.claimAutoStartOnCreateForLaunch(ctx, task, false); result != autoStartOnCreateClaimOwned {
		return
	}
	// Carry ownership into the launch attempt so a StartTask failure before a
	// durable session exists can restore the intent (see
	// handleAutoStartFailure).
	s.autoStartTaskForStep(ctx, task.ID, task.WorkflowStepID, events.TaskCreated, data.StepTransitionID, true)
}

func (s *Service) claimTaskEventMetadata(ctx context.Context, task *models.Task, key string) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	if _, marked := task.Metadata[key]; !marked {
		// One-shot lifecycle events use metadata removal as their claim. Its
		// absence means another delivery already claimed the event.
		return false
	}
	remover, ok := s.repo.(taskMetadataKeyRemover)
	if !ok {
		s.logger.Warn("task lifecycle event cannot be claimed: repository lacks metadata-key removal",
			zap.String("task_id", task.ID), zap.String("metadata_key", key))
		return false
	}
	claimed, err := remover.RemoveTaskMetadataKey(ctx, task.ID, key)
	if err != nil {
		s.logger.Warn("failed to claim task lifecycle event", zap.String("task_id", task.ID), zap.String("metadata_key", key), zap.Error(err))
		return false
	}
	return claimed
}

func (s *Service) restoreTaskLifecycleToken(ctx context.Context, taskID, key string, value interface{}, eventName string) {
	setter, ok := s.repo.(taskMetadataKeySetter)
	if !ok {
		s.logger.Warn(eventName+": repository cannot restore lifecycle token",
			zap.String("task_id", taskID), zap.String("metadata_key", key))
		return
	}
	if value == nil {
		value = true
	}
	if err := setter.SetTaskMetadataKey(ctx, taskID, key, value); err != nil {
		s.logger.Warn(eventName+": failed to restore lifecycle token",
			zap.String("task_id", taskID), zap.String("metadata_key", key), zap.Error(err))
	}
}

func queuePromotionLifecycleToken(task *models.Task) interface{} {
	if task != nil && task.Metadata != nil {
		if value, ok := task.Metadata[models.MetaKeyQueuePromotionPending]; ok {
			return value
		}
	}
	return true
}

// lifecycleSweepStuckWarningInterval controls how often
// reconcileTaskLifecycleTokens logs a "still recovering" warning while the
// sweep is still in flight. It is a var so tests can shorten it. This is a
// log-only signal: it never cancels an individual recovery, because the
// resume calls it drives run under context.WithoutCancel
// (task_operations.go), so cancellation would not work anyway.
var lifecycleSweepStuckWarningInterval = 60 * time.Second

// lifecycleSweepOverallDeadline bounds how long reconcileTaskLifecycleTokens
// waits for its worker pool before giving up and returning. It is a var so
// tests can shorten it.
//
// This deadline bounds admission and reporting, not an in-flight resume: the
// resume path a worker is waiting on runs under context.WithoutCancel
// (task_operations.go), so once a worker is inside waitForSessionReady this
// deadline cannot abort it. What it does bound is the sweep function itself
// returning, so a caller (Service.Stop, via stopLifecycleSweepAsync) is never
// left joining a goroutine for as long as the interactive
// constants.AgentLaunchTimeout budget allows. Workers still in flight when
// the deadline fires keep running detached in the background; their eventual
// completion is unreported.
var lifecycleSweepOverallDeadline = 5 * time.Minute

// lifecycleSweepInFlight tracks which task IDs a worker is currently
// recovering, so a stuck-sweep warning (or a deadline-exceeded log) can name
// them instead of reporting only a count.
type lifecycleSweepInFlight struct {
	mu  sync.Mutex
	ids map[string]struct{}
}

func newLifecycleSweepInFlight() *lifecycleSweepInFlight {
	return &lifecycleSweepInFlight{ids: make(map[string]struct{})}
}

func (f *lifecycleSweepInFlight) start(taskID string) {
	f.mu.Lock()
	f.ids[taskID] = struct{}{}
	f.mu.Unlock()
}

func (f *lifecycleSweepInFlight) finish(taskID string) {
	f.mu.Lock()
	delete(f.ids, taskID)
	f.mu.Unlock()
}

func (f *lifecycleSweepInFlight) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	ids := make([]string, 0, len(f.ids))
	for id := range f.ids {
		ids = append(ids, id)
	}
	return ids
}

// reconcileTaskLifecycleTokens scans durable lifecycle markers at startup.
// A small fixed worker pool and bounded per-task attempts prevent a corrupted
// or repeatedly failing row from creating an unbounded goroutine storm. Job
// dispatch and the worker pool run in their own goroutines so that even if
// every worker is parked on a single task's interactive resume budget, this
// function's own wait is still bounded by lifecycleSweepOverallDeadline
// (or ctx cancellation) rather than by however long the worker pool takes to
// drain every job.
func (s *Service) reconcileTaskLifecycleTokens(ctx context.Context) {
	lister, ok := s.repo.(lifecycleTaskMetadataLister)
	if !ok {
		return
	}
	pending, err := lister.ListTasksWithMetadataKey(ctx, models.MetaKeyQueuedMoveExitPending)
	if err != nil {
		s.logger.Warn("failed to list queued move exit tokens for recovery", zap.Error(err))
		return
	}
	promotions, err := lister.ListTasksWithMetadataKey(ctx, models.MetaKeyQueuePromotionPending)
	if err != nil {
		s.logger.Warn("failed to list queue promotion tokens for recovery", zap.Error(err))
		return
	}
	manualPending, err := lister.ListTasksWithMetadataKey(ctx, models.MetaKeyManualMoveLifecyclePending)
	if err != nil {
		s.logger.Warn("failed to list manual move lifecycle tokens for recovery", zap.Error(err))
		return
	}
	manualCompleted, err := lister.ListTasksWithMetadataKey(ctx, models.MetaKeyManualMoveLifecycleCompleted)
	if err != nil {
		s.logger.Warn("failed to list completed manual move lifecycle tokens for recovery", zap.Error(err))
		return
	}
	autoStarts, err := lister.ListTasksWithMetadataKey(ctx, models.MetaKeyAutoStartOnCreate)
	if err != nil {
		s.logger.Warn("failed to list auto-start-on-create tokens for recovery", zap.Error(err))
		return
	}
	autoStartsInFlight, err := lister.ListTasksWithMetadataKey(ctx, models.MetaKeyAutoStartOnCreateInFlight)
	if err != nil {
		s.logger.Warn("failed to list in-flight auto-start-on-create tokens for recovery", zap.Error(err))
		return
	}
	// The auto-start lists are raw, pre-filter lists; only entries that pass
	// autoStartOnCreateActionable below are added to jobs, so they are left out
	// of this capacity hint rather than causing routine over-allocation.
	jobs := make(map[string]struct{}, len(pending)+len(promotions)+len(manualPending)+len(manualCompleted))
	for _, task := range pending {
		if task != nil {
			jobs[task.ID] = struct{}{}
		}
	}
	for _, task := range promotions {
		if task != nil {
			jobs[task.ID] = struct{}{}
		}
	}
	for _, task := range manualPending {
		if task != nil {
			jobs[task.ID] = struct{}{}
		}
	}
	for _, task := range manualCompleted {
		if task != nil {
			jobs[task.ID] = struct{}{}
		}
	}
	for _, task := range append(autoStarts, autoStartsInFlight...) {
		// ListTasksWithMetadataKey matches key EXISTENCE, which is broader
		// than what handleTaskCreated will act on. Rows it refuses keep their
		// key forever, so admitting them would schedule work that can never
		// converge, on every single startup.
		if autoStartOnCreateActionable(task) {
			jobs[task.ID] = struct{}{}
		}
	}
	if len(jobs) == 0 {
		return
	}

	start := time.Now()
	taskCount := len(jobs)
	s.logger.Info("startup lifecycle sweep starting", zap.Int("task_count", taskCount))

	var processed atomic.Int64
	inFlight := newLifecycleSweepInFlight()
	sweepDone := make(chan struct{})
	warnDone := make(chan struct{})
	go func() {
		defer close(warnDone)
		s.warnIfLifecycleSweepStuck(taskCount, &processed, start, inFlight, sweepDone)
	}()

	// dispatchCtx is a locally cancellable child of ctx so the deadline branch
	// below can stop the dispatcher without waiting on ctx itself (owned by the
	// caller, not this function) to be cancelled. Accepted workers keep using
	// ctx: the deadline is an admission/reporting bound, not a cancellation of
	// work that already started.
	dispatchCtx, dispatchCancel := context.WithCancel(ctx)
	defer dispatchCancel()

	jobIDs := make(chan string)
	workerCount := 4
	if len(jobs) < workerCount {
		workerCount = len(jobs)
	}
	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for taskID := range jobIDs {
				inFlight.start(taskID)
				s.recoverTaskLifecycleToken(ctx, taskID)
				inFlight.finish(taskID)
				processed.Add(1)
			}
		}()
	}
	// Dispatch in its own goroutine: if every worker is parked on one task's
	// interactive resume budget, sending the remaining job IDs would block
	// this function on the same wait workersDone below is trying to bound.
	// The dispatchCtx.Done branch matters independently of that: without it,
	// once the deadline/cancel select case below fires and this function
	// returns, an undispatched send blocks forever on the unbuffered channel
	// — the dispatcher (and, transitively, the workers and the wg.Wait
	// goroutine) outlives both the sweep's own deadline and Stop().
	go func() {
		defer close(jobIDs)
		for taskID := range jobs {
			select {
			case jobIDs <- taskID:
			case <-dispatchCtx.Done():
				return
			}
		}
	}()

	workersDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(workersDone)
	}()

	select {
	case <-workersDone:
		close(sweepDone)
		<-warnDone
		s.logger.Info("startup lifecycle sweep finished",
			zap.Int("task_count", taskCount),
			zap.Int64("processed", processed.Load()),
			zap.Duration("elapsed", time.Since(start)))
	case <-ctx.Done():
		dispatchCancel()
		close(sweepDone)
		<-warnDone
		s.logger.Warn("startup lifecycle sweep cancelled; abandoning wait, in-flight tasks continue recovering in the background",
			zap.Int("task_count", taskCount),
			zap.Int64("processed", processed.Load()),
			zap.Strings("in_flight_task_ids", inFlight.snapshot()),
			zap.Duration("elapsed", time.Since(start)))
	case <-time.After(lifecycleSweepOverallDeadline):
		dispatchCancel()
		close(sweepDone)
		<-warnDone
		s.logger.Warn("startup lifecycle sweep exceeded its deadline; abandoning wait, in-flight tasks continue recovering in the background",
			zap.Int("task_count", taskCount),
			zap.Int64("processed", processed.Load()),
			zap.Strings("in_flight_task_ids", inFlight.snapshot()),
			zap.Duration("elapsed", time.Since(start)))
	}
}

// warnIfLifecycleSweepStuck logs a warning every lifecycleSweepStuckWarningInterval
// while the startup lifecycle sweep is still running, so a slow sweep is
// diagnosable from logs instead of requiring a goroutine dump. It is
// log-only: it never cancels the sweep, and it always exits once done closes.
func (s *Service) warnIfLifecycleSweepStuck(taskCount int, processed *atomic.Int64, start time.Time, inFlight *lifecycleSweepInFlight, done <-chan struct{}) {
	ticker := time.NewTicker(lifecycleSweepStuckWarningInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			s.logger.Warn("startup lifecycle sweep still running",
				zap.Int("task_count", taskCount),
				zap.Int64("processed", processed.Load()),
				zap.Strings("in_flight_task_ids", inFlight.snapshot()),
				zap.Duration("elapsed", time.Since(start)))
		}
	}
}

func (s *Service) recoverTaskLifecycleToken(ctx context.Context, taskID string) {
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if !s.recoverTaskLifecycleAttempt(ctx, taskID) {
			return
		}
		if attempt+1 == maxAttempts {
			return
		}
		if !waitForLifecycleRecovery(ctx) {
			return
		}
	}
}

func (s *Service) recoverTaskLifecycleAttempt(ctx context.Context, taskID string) bool {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false
	}
	if queuedMoveExitPending(task) {
		if !s.recoverQueuedMoveExit(ctx, task) {
			return false
		}
		task, err = s.repo.GetTask(ctx, taskID)
		if err != nil || task == nil {
			return false
		}
	}
	if manualMoveLifecyclePending(task) {
		if !s.recoverManualMoveLifecycle(ctx, task) {
			return false
		}
		task, err = s.repo.GetTask(ctx, taskID)
		if err != nil || task == nil {
			return false
		}
	}
	if manualMoveLifecycleCompleted(task) {
		completedAt := task.UpdatedAt
		if err := s.continueManualMoveLifecycle(ctx, taskID); err != nil {
			return true
		}
		// Clear both markers in one compare-and-clear operation. A new manual
		// move removes the old completed marker and writes its own pending
		// marker in one task update, so an unconditional pending-key remove here
		// could erase live recovery work. The update-generation predicate also
		// prevents an already-completed newer move from being cleared before its
		// feeder continuation runs.
		if _, err := s.clearManualMoveLifecycleMarkersIfCompleted(ctx, taskID, completedAt); err != nil {
			return true
		}
		task, err = s.repo.GetTask(ctx, taskID)
		if err != nil || task == nil {
			// A transient failure here only ends this attempt; it leaves any
			// surviving lifecycle marker untouched, so the next startup sweep
			// re-lists and retries the task.
			return false
		}
	}
	if _, pending := task.Metadata[models.MetaKeyQueuePromotionPending]; pending {
		s.handleTaskQueuePromoted(ctx, watcher.TaskEventData{TaskID: taskID})
		// handleTaskQueuePromoted's no-session branch schedules a launch via
		// autoStartTaskForLoadedStep, which synchronously claims
		// MetaKeyAutoStartOnCreate when the task still carries it (see
		// claimAutoStartOnCreateForLaunch) before this call returns. Re-fetch
		// so the actionability check below observes that claim instead of the
		// stale in-memory task, which would otherwise report the token as
		// still pending and schedule a second, redundant launch attempt.
		task, err = s.repo.GetTask(ctx, taskID)
		if err != nil || task == nil {
			// A transient failure here only ends this attempt; it leaves any
			// surviving lifecycle marker untouched, so the next startup sweep
			// re-lists and retries the task.
			return false
		}
	}
	if autoStartOnCreateActionable(task) {
		s.recoverAutoStartOnCreate(ctx, task)
	}
	latest, err := s.repo.GetTask(ctx, taskID)
	if err != nil || latest == nil {
		return false
	}
	return queuedMoveExitPending(latest) || manualMoveLifecyclePending(latest) ||
		manualMoveLifecycleCompleted(latest) || hasQueuePromotionPending(latest) ||
		autoStartOnCreateActionable(latest)
}

func (s *Service) recoverQueuedMoveExit(ctx context.Context, task *models.Task) bool {
	sourceStepID := queuedMoveExitSourceStep(task)
	session, err := s.activeWorkflowSession(ctx, task, sourceStepID)
	if sourceStepID == "" || err != nil || session == nil || s.workflowStepGetter == nil {
		return false
	}
	fromStep, err := s.workflowStepGetter.GetStep(ctx, sourceStepID)
	if err != nil || fromStep == nil {
		return false
	}
	// Startup recovery is already running in a bounded worker. Run this
	// serialized lifecycle operation directly so the next attempt observes
	// its durable completion instead of racing an unbounded detached goroutine.
	s.processQueuedMoveExit(ctx, task.ID, session, fromStep, sourceStepID)
	return true
}

func (s *Service) recoverManualMoveLifecycle(ctx context.Context, task *models.Task) bool {
	if task == nil || s.workflowStepGetter == nil {
		return false
	}
	sourceStepID := manualMoveLifecycleSourceStep(task)
	if sourceStepID == "" {
		return false
	}
	session, err := s.activeWorkflowSession(ctx, task, sourceStepID)
	if err != nil {
		return false
	}
	if session == nil {
		if !s.persistManualMoveLifecycleCompletion(ctx, task.ID) {
			return false
		}
		s.continueManualMoveLifecycle(ctx, task.ID)
		return true
	}
	fromStep, err := s.workflowStepGetter.GetStep(ctx, sourceStepID)
	if err != nil || fromStep == nil {
		return false
	}
	targetStep, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil || targetStep == nil {
		return false
	}
	// Startup recovery is already bounded by the caller's worker pool. Run the
	// lifecycle directly so the next attempt observes durable completion.
	s.processManualMoveLifecycleWithFeederBarrier(
		ctx, task.ID, session, fromStep, targetStep,
		sourceStepID, task.WorkflowStepID, task.Description,
	)
	return true
}

func hasQueuePromotionPending(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	_, pending := task.Metadata[models.MetaKeyQueuePromotionPending]
	return pending
}

func (s *Service) loadWorkflowStepForLifecycle(ctx context.Context, stepID, role string) (*wfmodels.WorkflowStep, error) {
	if stepID == "" {
		return nil, fmt.Errorf("%s workflow step ID is empty", role)
	}
	if s.workflowStepGetter == nil {
		return nil, fmt.Errorf("workflow step getter is unavailable for %s workflow step %q", role, stepID)
	}
	step, err := s.workflowStepGetter.GetStep(ctx, stepID)
	if err != nil {
		return nil, fmt.Errorf("load %s workflow step %q: %w", role, stepID, err)
	}
	if step == nil {
		return nil, fmt.Errorf("%s workflow step %q was not found", role, stepID)
	}
	return step, nil
}

func (s *Service) loadQueuePromotionSourceStep(ctx context.Context, task *models.Task) (*wfmodels.WorkflowStep, error) {
	sourceStepID := queuePromotionSourceStep(task)
	if sourceStepID == "" {
		return nil, nil
	}
	return s.loadWorkflowStepForLifecycle(ctx, sourceStepID, "queue promotion source")
}

func queuePromotionSourceStep(task *models.Task) string {
	if task == nil || task.Metadata == nil {
		return ""
	}
	value, ok := task.Metadata[models.MetaKeyQueuePromotionPending]
	if !ok {
		return ""
	}
	descriptor, ok := value.(map[string]interface{})
	if !ok {
		return ""
	}
	sourceStepID, _ := descriptor["from_step_id"].(string)
	return sourceStepID
}

// autoStartOnCreateActionable reports whether the startup sweep can still act
// on a task's create-time auto-start opt-in (models.MetaKeyAutoStartOnCreate).
//
// It must stay identical to handleTaskCreated's own guard, because the sweep
// both admits jobs and decides "retry" with it. ListTasksWithMetadataKey
// matches key existence, but handleTaskCreated requires a positive bool and
// skips office tasks, and it returns BEFORE claiming the key in either case.
// Treating existence alone as "pending" therefore produced a token no code
// path could clear: recovery saw it still present, reported retry, and burned
// the whole attempt budget on every startup, with the row re-listed on the
// next one indefinitely. Every other key in this sweep is cleared by its
// handler, and docs/specs/startup-listener-before-recovery/spec.md attributes
// a non-converging boot loop to lifecycle tokens that stay pending, so a token
// class the sweep cannot drain is a regression rather than a cosmetic mismatch.
func autoStartOnCreateActionable(task *models.Task) bool {
	if task == nil || task.IsFromOffice {
		return false
	}
	return models.HasAutoStartOnCreateIntent(task.Metadata) ||
		models.HasAutoStartOnCreateInFlight(task.Metadata)
}

// recoverAutoStartOnCreate replays a lost task.created delivery for a task that
// still carries an actionable create-time opt-in.
//
// The opt-in is NOT proof that no launch happened. A manual StartTask launches
// without ever touching this key, so an operator starting the task by hand
// after a lost delivery leaves the token behind. Every automated auto-start
// path (task.moved, dependency resolution, handleTaskQueuePromoted) now claims
// this key itself via claimAutoStartOnCreateForLaunch before it launches. The
// durable in-flight marker remains until a session or run is created, while
// the local ownership map prevents this process from reclaiming it during the
// detached launch. Replaying here without the session check would launch a
// second agent onto a task that is already running or already finished.
func (s *Service) recoverAutoStartOnCreate(ctx context.Context, task *models.Task) {
	sessions, err := s.repo.ListTaskSessions(ctx, task.ID)
	if err != nil {
		// Leave the token untouched. The caller's exit check still sees it as
		// actionable and spends one of its bounded attempts retrying.
		s.logger.Warn("failed to check existing sessions before auto-start-on-create recovery",
			zap.String("task_id", task.ID), zap.Error(err))
		return
	}
	if len(sessions) > 0 {
		// The task was started by one of those other paths, so both the
		// intent and any in-flight hand-off are spent. Clear them rather than
		// merely skipping, so the row converges instead of being re-scanned on
		// every future startup.
		s.completeAutoStartOnCreate(ctx, task.ID, "auto-start-on-create recovery")
		s.logger.Info("discarded spent auto-start-on-create token: task already has a session",
			zap.String("task_id", task.ID), zap.Int("session_count", len(sessions)))
		return
	}
	// Re-enter handleTaskCreated exactly like a live delivery would, so the
	// office/opt-in/claim guards run once, in one place.
	s.handleTaskCreated(ctx, watcher.TaskEventData{TaskID: task.ID})
}

func waitForLifecycleRecovery(ctx context.Context) bool {
	timer := time.NewTimer(25 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func queuedMoveExitSourceStep(task *models.Task) string {
	if task == nil || task.Metadata == nil {
		return ""
	}
	value, ok := task.Metadata[models.MetaKeyQueuedMoveExitPending]
	if !ok {
		return ""
	}
	if descriptor, ok := value.(map[string]interface{}); ok {
		source, _ := descriptor["from_step_id"].(string)
		return source
	}
	return ""
}

func (s *Service) syncTaskStateForQueuePromotion(ctx context.Context, task *models.Task, targetStep *wfmodels.WorkflowStep) error {
	if targetStep == nil {
		return nil
	}
	next, err := s.workflowStepGetter.GetNextStepByPosition(ctx, targetStep.WorkflowID, targetStep.Position)
	if err != nil {
		return fmt.Errorf("load next step after promoted step %s: %w", targetStep.ID, err)
	}
	oldState := task.State
	// Queue promotion derives lifecycle state from the completing-step policy.
	if wfmodels.CompletesTaskOnEnter(targetStep, next) {
		if !models.IsTerminalTaskState(task.State) {
			task.State = v1.TaskStateCompleted
		}
	} else if task.State == v1.TaskStateCompleted {
		task.State = v1.TaskStateTODO
	}
	if oldState == task.State {
		return nil
	}
	task.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateTaskPreservingDeferredLaunch(ctx, task); err != nil {
		return fmt.Errorf("persist promoted task state: %w", err)
	}
	s.publishTaskUpdated(ctx, task)
	s.publishTaskStateChanged(ctx, task, oldState)
	return nil
}

// autoStartTaskForStep evaluates a target step's on_enter auto-start action
// for a task with no session yet. autoStartOnCreateClaimed is true only when
// the caller (handleTaskCreated) already reserved the create-time launch
// marker before dispatching here. Every other caller passes false and lets
// autoStartTaskForLoadedStep claim the key itself if the task still carries
// it, so a concurrent launch attempt cannot observe the token as if nobody
// had scheduled a launch for it (see claimAutoStartOnCreateForLaunch).
//
//nolint:cyclop // the single auto-start chokepoint evaluates each lifecycle gate before dispatch
func (s *Service) autoStartTaskForStep(ctx context.Context, taskID, stepID, eventName string, stepTransitionID int64, autoStartOnCreateClaimed bool) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn(eventName+": failed to load task for auto-start",
			zap.String("task_id", taskID), zap.Error(err))
		if autoStartOnCreateClaimed {
			s.restoreAutoStartOnCreate(ctx, taskID, eventName)
		}
		return
	}
	if task == nil {
		if autoStartOnCreateClaimed {
			s.restoreAutoStartOnCreate(ctx, taskID, eventName)
		}
		return
	}
	if s.skipForkPRAutoStart(ctx, task, eventName, autoStartOnCreateClaimed) {
		return
	}
	if task.QueuedForStepID != "" {
		if autoStartOnCreateClaimed {
			s.restoreAutoStartOnCreate(ctx, taskID, eventName)
		}
		return
	}
	// Dependency gate for ordinary moves, watchers, and dependency resolution.
	// Sessionless auto-start promotions (feeder task.moved and same-step
	// task.queue_promoted) check the same gate before claiming their promotion
	// marker. This check stays before launchDeferredTask so a blocked task never
	// starts a session. A genuine block still consumes the caller's launch
	// intent: evaluateDependentAfterPredecessorChange and
	// reconcilePendingDependencyLaunches independently launch this task once
	// its dependency resolves. A blocked promotion with no saved request settles
	// its entry without launching. A failed dependency read has no such
	// fallback, so it restores the token instead of stranding it.
	if blocked, gateErrored := s.dependencyBlocksAutoStart(ctx, taskID, eventName); blocked {
		if !gateErrored {
			s.settleBlockedQueuePromotionWithoutDeferredStart(ctx, task, stepTransitionID)
		}
		if gateErrored && models.CanRecoverDependencyLaunch(task) {
			s.dependencyLaunchSweeper.enqueue(taskID)
		}
		if gateErrored && autoStartOnCreateClaimed {
			s.restoreAutoStartOnCreate(ctx, taskID, eventName)
		} else if autoStartOnCreateClaimed {
			s.discardAutoStartOnCreate(ctx, taskID, eventName)
		}
		return
	}
	if hasQueuePromotionPending(task) {
		// A dependency may resolve after same-step WIP promotion was admitted.
		// Resume through the promotion handler so destination-entry lifecycle is
		// claimed and its token participates in deferred-launch failure recovery.
		// autoStartOnCreateClaimed carries forward here: if handleTaskCreated
		// already claimed MetaKeyAutoStartOnCreate for this attempt, the
		// promotion path must inherit that ownership rather than starting a
		// fresh, unclaimed one (see claimAutoStartOnCreateForLaunch).
		s.handleTaskQueuePromotedWithAutoStartOnCreateClaimed(ctx, watcher.TaskEventData{
			TaskID: task.ID, StepTransitionID: stepTransitionID,
		}, autoStartOnCreateClaimed)
		return
	}
	if task != nil && s.shouldSkipTerminalPRAutoStart(ctx, task) {
		s.consumeIdleWorkflowMove(ctx, task)
		if autoStartOnCreateClaimed {
			s.discardAutoStartOnCreate(ctx, taskID, eventName)
		}
		return
	}
	// A step move decides about the deferred start only after it knows the
	// destination step (see autoStartTaskForLoadedStep). Other events keep
	// consuming it before the step read.
	if eventName != events.TaskMoved && s.launchDeferredTask(ctx, task, eventName, false, autoStartOnCreateClaimed) {
		return
	}

	// Load the target step to check auto-start and plan mode flags
	step, err := s.workflowStepGetter.GetStep(ctx, stepID)
	if err != nil {
		s.logger.Warn(eventName+": failed to load target step",
			zap.String("task_id", taskID),
			zap.String("to_step_id", stepID),
			zap.Error(err))
		// A failed read is no evidence that the destination cannot run an
		// agent, so a step move still gets its deferred start attempt — unless
		// the move itself asked to land idle. That one-shot suppression does
		// not need the destination step and must be honored before any launch.
		if eventName == events.TaskMoved {
			if s.consumeIdleWorkflowMove(ctx, task) {
				if autoStartOnCreateClaimed {
					s.discardAutoStartOnCreate(ctx, taskID, eventName)
				}
				return
			}
			if s.launchDeferredTask(ctx, task, eventName, false, autoStartOnCreateClaimed) {
				return
			}
		}
		if autoStartOnCreateClaimed {
			s.restoreAutoStartOnCreate(ctx, taskID, eventName)
		}
		return
	}
	s.autoStartTaskForLoadedStep(ctx, task, step, eventName, false, stepTransitionID, autoStartOnCreateClaimed)
}

// autoStartLaunchTokens carries the one-shot lifecycle tokens a launch
// attempt must restore if it fails before producing a durable session or
// run, so the next startup sweep retries instead of the task silently
// losing its opt-in.
type autoStartLaunchTokens struct {
	hasGuard                 bool
	restoreQueuePromotion    bool
	queuePromotionToken      interface{}
	restoreAutoStartOnCreate bool
}

type autoStartOnCreateClaimResult uint8

const (
	autoStartOnCreateNoIntent autoStartOnCreateClaimResult = iota
	autoStartOnCreateClaimOwned
	autoStartOnCreateClaimLost
	autoStartOnCreateClaimError
)

// claimAutoStartOnCreateForLaunch reserves the create-time launch intent
// before a detached launch starts. The original intent is removed only after
// the durable in-flight marker is written. A second caller therefore sees a
// lost claim, while a process restart can recover the in-flight marker.
//
//nolint:cyclop // durable claim/recovery ordering has separate stale, write, and ownership outcomes
func (s *Service) claimAutoStartOnCreateForLaunch(ctx context.Context, task *models.Task, alreadyClaimed bool) autoStartOnCreateClaimResult {
	if task == nil {
		return autoStartOnCreateClaimError
	}
	if alreadyClaimed {
		s.autoStartOnCreateMu.Lock()
		if s.autoStartOnCreateInFlight == nil {
			s.autoStartOnCreateInFlight = make(map[string]struct{})
		}
		s.autoStartOnCreateInFlight[task.ID] = struct{}{}
		s.autoStartOnCreateMu.Unlock()
		return autoStartOnCreateClaimOwned
	}

	s.autoStartOnCreateMu.Lock()
	defer s.autoStartOnCreateMu.Unlock()
	if s.autoStartOnCreateInFlight == nil {
		s.autoStartOnCreateInFlight = make(map[string]struct{})
	}
	if _, inFlight := s.autoStartOnCreateInFlight[task.ID]; inFlight {
		return autoStartOnCreateClaimLost
	}

	intent := models.HasAutoStartOnCreateIntent(task.Metadata)
	staleInFlight := models.HasAutoStartOnCreateInFlight(task.Metadata)
	if !intent && !staleInFlight {
		return autoStartOnCreateNoIntent
	}
	setter, setterOK := s.repo.(taskMetadataKeySetter)
	remover, removerOK := s.repo.(taskMetadataKeyRemover)
	if !setterOK || !removerOK {
		s.logger.Warn("auto-start-on-create claim unavailable: repository lacks metadata primitives",
			zap.String("task_id", task.ID))
		return autoStartOnCreateClaimError
	}
	if staleInFlight {
		// An in-flight marker without a local owner belongs to a previous
		// process, or to a claim that crashed between its two writes. Rebuild
		// the original intent before taking a fresh reservation.
		if !intent {
			if err := setter.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyAutoStartOnCreate, true); err != nil {
				s.logger.Warn("failed to restore stale auto-start-on-create intent",
					zap.String("task_id", task.ID), zap.Error(err))
				return autoStartOnCreateClaimError
			}
		}
		if _, err := remover.RemoveTaskMetadataKey(ctx, task.ID, models.MetaKeyAutoStartOnCreateInFlight); err != nil {
			s.logger.Warn("failed to clear stale auto-start-on-create marker",
				zap.String("task_id", task.ID), zap.Error(err))
			return autoStartOnCreateClaimError
		}
	}
	if err := setter.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyAutoStartOnCreateInFlight, true); err != nil {
		s.logger.Warn("failed to persist auto-start-on-create in-flight marker",
			zap.String("task_id", task.ID), zap.Error(err))
		return autoStartOnCreateClaimError
	}
	claimed, err := remover.RemoveTaskMetadataKey(ctx, task.ID, models.MetaKeyAutoStartOnCreate)
	if err != nil {
		s.logger.Warn("failed to claim auto-start-on-create intent",
			zap.String("task_id", task.ID), zap.Error(err))
		return autoStartOnCreateClaimError
	}
	if !claimed {
		_, _ = remover.RemoveTaskMetadataKey(ctx, task.ID, models.MetaKeyAutoStartOnCreateInFlight)
		return autoStartOnCreateClaimLost
	}
	s.autoStartOnCreateInFlight[task.ID] = struct{}{}
	return autoStartOnCreateClaimOwned
}

func (s *Service) clearAutoStartOnCreateInFlight(taskID string) {
	s.autoStartOnCreateMu.Lock()
	delete(s.autoStartOnCreateInFlight, taskID)
	s.autoStartOnCreateMu.Unlock()
}

func (s *Service) ownsAutoStartOnCreateInFlight(taskID string) bool {
	s.autoStartOnCreateMu.Lock()
	defer s.autoStartOnCreateMu.Unlock()
	_, owned := s.autoStartOnCreateInFlight[taskID]
	return owned
}

// restoreAutoStartOnCreate restores a failed reservation and leaves a
// durable intent for the next lifecycle sweep. The original intent is
// written before the in-flight marker is removed, so either write ordering
// still leaves recovery work after a process exit.
func (s *Service) restoreAutoStartOnCreate(ctx context.Context, taskID, eventName string) {
	setter, setterOK := s.repo.(taskMetadataKeySetter)
	remover, removerOK := s.repo.(taskMetadataKeyRemover)
	if !setterOK || !removerOK {
		s.logger.Warn(eventName+": repository cannot restore auto-start-on-create reservation",
			zap.String("task_id", taskID))
		s.clearAutoStartOnCreateInFlight(taskID)
		return
	}
	if err := setter.SetTaskMetadataKey(ctx, taskID, models.MetaKeyAutoStartOnCreate, true); err != nil {
		s.logger.Warn(eventName+": failed to restore auto-start-on-create intent",
			zap.String("task_id", taskID), zap.Error(err))
		s.clearAutoStartOnCreateInFlight(taskID)
		return
	}
	if _, err := remover.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyAutoStartOnCreateInFlight); err != nil {
		s.logger.Warn(eventName+": failed to clear auto-start-on-create in-flight marker",
			zap.String("task_id", taskID), zap.Error(err))
	}
	s.clearAutoStartOnCreateInFlight(taskID)
}

// discardAutoStartOnCreate consumes a reservation when the task no longer
// needs a create-time launch (for example, a terminal PR or a step without
// auto-start). It is intentionally separate from restoreAutoStartOnCreate.
func (s *Service) discardAutoStartOnCreate(ctx context.Context, taskID, eventName string) {
	if remover, ok := s.repo.(taskMetadataKeyRemover); ok {
		if _, err := remover.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyAutoStartOnCreateInFlight); err != nil {
			s.logger.Warn(eventName+": failed to clear auto-start-on-create in-flight marker",
				zap.String("task_id", taskID), zap.Error(err))
		}
	}
	s.clearAutoStartOnCreateInFlight(taskID)
}

// completeAutoStartOnCreate clears both lifecycle markers after a session or
// run is durable. A session-existence check in startup recovery also calls
// this helper, which makes cleanup idempotent after a process restart.
func (s *Service) completeAutoStartOnCreate(ctx context.Context, taskID, eventName string) {
	if remover, ok := s.repo.(taskMetadataKeyRemover); ok {
		for _, key := range []string{models.MetaKeyAutoStartOnCreate, models.MetaKeyAutoStartOnCreateInFlight} {
			if _, err := remover.RemoveTaskMetadataKey(ctx, taskID, key); err != nil {
				s.logger.Warn(eventName+": failed to clear auto-start-on-create marker",
					zap.String("task_id", taskID), zap.String("metadata_key", key), zap.Error(err))
			}
		}
	}
	s.clearAutoStartOnCreateInFlight(taskID)
}

//nolint:cyclop,gocognit,funlen // launch dispatch combines existing workflow gates with durable token ownership
func (s *Service) autoStartTaskForLoadedStep(ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep, eventName string, restoreQueuePromotion bool, stepTransitionID int64, autoStartOnCreateClaimed bool) {
	if task == nil || task.QueuedForStepID != "" || step == nil {
		if autoStartOnCreateClaimed && task != nil {
			s.restoreAutoStartOnCreate(ctx, task.ID, eventName)
		}
		return
	}
	// An automation-created task's initial start is owned by its automation
	// run. A feeder pull's task.moved (or any other workflow entry) must not
	// launch a second session for it; the automation dispatch or its ceiling
	// replay performs the single launch and binds the run. See
	// models.MetaKeyAutomationStartOwned.
	if models.AutomationStartOwned(task.Metadata) && s.reconcileAutomationStartOwnership(ctx, task) {
		delete(task.Metadata, models.MetaKeyAutomationStartOwned)
	}
	if models.AutomationStartOwned(task.Metadata) {
		s.logger.Info(eventName+": automation run owns this task's start; skipping workflow auto-start",
			zap.String("task_id", task.ID),
			zap.String("to_step_id", step.ID))
		if autoStartOnCreateClaimed {
			s.discardAutoStartOnCreate(ctx, task.ID, eventName)
		}
		return
	}
	if s.skipForkPRAutoStart(ctx, task, eventName, autoStartOnCreateClaimed) {
		return
	}
	if models.HasAutoStartOnCreateIntent(task.Metadata) || models.HasAutoStartOnCreateInFlight(task.Metadata) || autoStartOnCreateClaimed {
		sessions, err := s.repo.ListTaskSessions(ctx, task.ID)
		if err != nil {
			s.logger.Warn(eventName+": failed to check existing sessions before auto-start-on-create claim",
				zap.String("task_id", task.ID), zap.Error(err))
			if autoStartOnCreateClaimed {
				s.restoreAutoStartOnCreate(ctx, task.ID, eventName)
			}
			return
		}
		if models.HasWorkflowSession(sessions) {
			s.completeAutoStartOnCreate(ctx, task.ID, eventName)
			return
		}
	}
	if s.shouldSkipTerminalPRAutoStart(ctx, task) {
		s.consumeIdleWorkflowMove(ctx, task)
		if autoStartOnCreateClaimed {
			s.discardAutoStartOnCreate(ctx, task.ID, eventName)
		}
		return
	}
	// One-shot move options can suppress this entry. Read and consume the
	// transient marker before the deferred-launch check: otherwise an existing
	// deferred intent would launch the agent even though the move asked to
	// land idle. Retaining the deferred intent (not deleting it) keeps a later
	// eligible entry able to use it.
	moveOptions := s.workflowMovePendingOptions(task)
	if moveOptions != nil {
		s.clearWorkflowMovePending(ctx, task.ID)
	}
	suppressedByMove := moveOptions != nil && !workflowmove.ShouldAutoStartAgent(step, moveOptions)
	// A deferred start is task-level intent. A move into an agentless step
	// preserves the record for the next agent step. Other events retain their
	// existing deferred-launch eligibility.
	retainDeferredStart := suppressedByMove ||
		(eventName == events.TaskMoved && !workflowmove.ShouldAutoStartAgent(step, nil))
	if !retainDeferredStart && s.launchDeferredTask(ctx, task, eventName, restoreQueuePromotion, autoStartOnCreateClaimed) {
		return
	}
	if !workflowmove.ShouldAutoStartAgent(step, moveOptions) {
		s.logger.Debug(eventName+": target step has no auto-start",
			zap.String("task_id", task.ID),
			zap.String("to_step_id", step.ID))
		if autoStartOnCreateClaimed {
			s.discardAutoStartOnCreate(ctx, task.ID, eventName)
		}
		return
	}

	claimResult := s.claimAutoStartOnCreateForLaunch(ctx, task, autoStartOnCreateClaimed)
	if claimResult == autoStartOnCreateClaimLost || claimResult == autoStartOnCreateClaimError {
		s.logger.Debug(eventName+": auto-start-on-create claim did not win",
			zap.String("task_id", task.ID), zap.Uint8("claim_result", uint8(claimResult)))
		return
	}
	restoreAutoStartOnCreate := claimResult == autoStartOnCreateClaimOwned

	if s.isOfficeTask(ctx, task.ID) {
		s.autoStartOfficeTaskForLoadedStep(ctx, task, step, eventName, restoreQueuePromotion, stepTransitionID, moveOptions, restoreAutoStartOnCreate)
		return
	}

	workflowAgentProfileID, ruleErr := s.resolveStepAgentProfileForTask(ctx, task, step)
	if ruleErr == nil {
		ruleErr = s.checkRuleProfile(ctx, task, step, false)
	}
	if ruleErr != nil {
		s.logger.Error("cannot resolve step agent", zap.Error(ruleErr))
		s.handleAutoStartFailure(ctx, task.ID, eventName, autoStartLaunchTokens{restoreQueuePromotion: restoreQueuePromotion, queuePromotionToken: queuePromotionLifecycleToken(task), restoreAutoStartOnCreate: restoreAutoStartOnCreate})
		return
	}
	agentProfileID := workflowAgentProfileID
	if agentProfileID == "" {
		agentProfileID, _ = task.Metadata[models.MetaKeyAgentProfileID].(string)
	}
	executorID, _ := task.Metadata[models.MetaKeyExecutorID].(string)
	executorProfileID, _ := task.Metadata[models.MetaKeyExecutorProfileID].(string)
	planMode := step.HasOnEnterAction(wfmodels.OnEnterEnablePlanMode)
	queuePromotionToken := queuePromotionLifecycleToken(task)

	s.logger.Info(eventName+": starting task (no session, auto-start step)",
		zap.String("task_id", task.ID),
		zap.String("to_step_id", step.ID),
		zap.String("agent_profile_id", agentProfileID),
		zap.String("executor_id", executorID),
		zap.String("executor_profile_id", executorProfileID),
		zap.Bool("plan_mode", planMode))

	// Async: event bus delivers synchronously; blocking here → HTTP timeout (see handleTaskMovedWithSession doc).
	go func() {
		asyncCtx := context.WithoutCancel(ctx)

		// When the task has the permanent auto-start guard marker, it means
		// both this promotion path and the watcher's synchronous path (autoStartReviewTask)
		// can fire. Only the first atomic claim of MetaKeyAutoStartClaimed wins;
		// the loser skips launch because the winner will handle it.
		// Absent guard = ordinary (non-watcher) auto-start; proceed as before.
		_, hasGuard := task.Metadata[models.MetaKeyAutoStartGuard]
		if hasGuard {
			if !s.claimAutoStart(asyncCtx, task.ID, eventName) {
				s.logger.Debug(eventName+": auto-start claim lost; watcher path will launch",
					zap.String("task_id", task.ID))
				return
			}
		}

		startAgentProfileID := agentProfileID
		if workflowAgentProfileID != "" {
			startAgentProfileID = ""
		}
		_, err := s.startTask(asyncCtx, task.ID, startAgentProfileID, executorID, executorProfileID, "", task.Description, step.ID, planMode, true, nil, startTaskOptions{
			EntryOptions:    moveOptions,
			WorkflowEntryID: stepTransitionID,
		})
		if errors.Is(err, ErrCeilingLaunchDeferred) {
			// The sweep already persisted a replay record and owns retrying
			// this launch; restoring the claim tokens here (as the generic
			// failure path below does) would let a second auto-start attempt
			// race that replay into a double launch, and marking the task's
			// auto-start-failed marker would mislabel a queued launch as a
			// failed one.
			s.logger.Debug(eventName+": auto-start deferred by session ceiling; will replay once capacity frees up",
				zap.String("task_id", task.ID))
			if restoreAutoStartOnCreate {
				s.completeAutoStartOnCreate(asyncCtx, task.ID, eventName)
			}
			return
		}
		if err != nil {
			s.logger.Error(eventName+": failed to auto-start task",
				zap.String("task_id", task.ID),
				zap.Error(err))
			s.handleAutoStartFailure(asyncCtx, task.ID, eventName, autoStartLaunchTokens{
				hasGuard:                 hasGuard,
				restoreQueuePromotion:    restoreQueuePromotion,
				queuePromotionToken:      queuePromotionToken,
				restoreAutoStartOnCreate: restoreAutoStartOnCreate,
			})
			return
		}
		if restoreAutoStartOnCreate {
			s.completeAutoStartOnCreate(asyncCtx, task.ID, eventName)
		}
	}()
}

func taskRequiresManualForkPRStart(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	required, _ := task.Metadata[models.MetaKeyForkPRRequiresManualStart].(bool)
	return required
}

func (s *Service) skipForkPRAutoStart(ctx context.Context, task *models.Task, eventName string, autoStartOnCreateClaimed bool) bool {
	if !taskRequiresManualForkPRStart(task) {
		return false
	}
	s.logger.Info(eventName+": fork review task is waiting for a manual start",
		zap.String("task_id", task.ID))
	if autoStartOnCreateClaimed || models.HasAutoStartOnCreateIntent(task.Metadata) || models.HasAutoStartOnCreateInFlight(task.Metadata) {
		s.discardAutoStartOnCreate(ctx, task.ID, eventName)
	}
	return true
}

// autoStartOfficeTaskForLoadedStep is the Office-aware counterpart of the
// kanban launch path above. An Office task has no session-based launch route
// (see validateOfficeRuntimeEnv) — StartTask can never succeed for it, it
// just logs "office runtime context is incomplete" and starts nothing. Queue
// a run through the engine's Office adapters instead, the same mechanism the
// scheduler's recovery sweep and the "assign task" flow already use to start
// Office work (internal/office/service/scheduler_recovery.go).
func (s *Service) autoStartOfficeTaskForLoadedStep(ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep, eventName string, restoreQueuePromotion bool, stepTransitionID int64, moveOptions *workflowmove.EntryOptions, restoreAutoStartOnCreate bool) {
	queuePromotionToken := queuePromotionLifecycleToken(task)
	// Async for the same reason as the kanban path above: the event bus
	// delivers synchronously and blocking here would stall the HTTP handler
	// that published the move.
	go func() {
		asyncCtx := context.WithoutCancel(ctx)

		_, hasGuard := task.Metadata[models.MetaKeyAutoStartGuard]
		if hasGuard {
			if !s.claimAutoStart(asyncCtx, task.ID, eventName) {
				s.logger.Debug(eventName+": auto-start claim lost; watcher path will launch",
					zap.String("task_id", task.ID))
				return
			}
		}

		outcome, err := s.queueOfficeAutoStartRun(asyncCtx, task, step, stepTransitionID, moveOptions)
		if err != nil {
			s.logger.Error(eventName+": failed to queue office auto-start run",
				zap.String("task_id", task.ID),
				zap.Error(err))
			s.handleAutoStartFailure(asyncCtx, task.ID, eventName, autoStartLaunchTokens{
				hasGuard:                 hasGuard,
				restoreQueuePromotion:    restoreQueuePromotion,
				queuePromotionToken:      queuePromotionToken,
				restoreAutoStartOnCreate: restoreAutoStartOnCreate,
			})
			return
		}
		// Log the outcome only after the attempt actually resolves — the log
		// site this replaced ran before the goroutine below it, so it
		// asserted a queued run whether or not one was. QueueOutcomeQueued
		// is the only case that means a new runs row was actually inserted;
		// deduped/coalesced are logged at Debug so a re-entry that is
		// correctly suppressed within its own window does not read as a
		// launch failure.
		if outcome == engine.QueueOutcomeQueued {
			s.logger.Info(eventName+": queued office run (no session, auto-start step)",
				zap.String("task_id", task.ID),
				zap.String("to_step_id", step.ID))
			if restoreAutoStartOnCreate {
				s.completeAutoStartOnCreate(asyncCtx, task.ID, eventName)
			}
			return
		}
		s.logger.Debug(eventName+": office auto-start run not queued",
			zap.String("task_id", task.ID),
			zap.String("to_step_id", step.ID),
			zap.String("outcome", string(outcome)))
		if restoreAutoStartOnCreate {
			s.completeAutoStartOnCreate(asyncCtx, task.ID, eventName)
		}
	}()
}

// officeAutoStartRunReason mirrors office/service.RunReasonTaskAssigned
// ("task_assigned"). Kept as a literal rather than importing
// internal/office/service: the two packages intentionally avoid importing
// each other (see runsServiceEngineAdapter in backendapp/main.go), so a
// shared reason string is duplicated rather than pulled across the boundary.
const officeAutoStartRunReason = "task_assigned"

// officeRunPayloadOneTimeInstructionsKey names the run-payload field carrying a
// move's one-shot instructions into an office run. It must match the reader in
// office/service (officeservice.RunPayloadOneTimeInstructionsKey); the two
// packages intentionally avoid importing each other, so the key is duplicated
// as a literal rather than shared across the boundary (same rationale as
// officeAutoStartRunReason above).
const officeRunPayloadOneTimeInstructionsKey = "one_time_instructions"

// queueOfficeAutoStartRun makes auto_start_agent Office-aware: instead of
// StartTask (kanban-only), it resolves an agent the same way a "primary"
// queue_run target would — preferring the task's current runner participant,
// falling back to its assignee — and queues a run through engineRunQueue.
func (s *Service) queueOfficeAutoStartRun(ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep, stepTransitionID int64, moveOptions *workflowmove.EntryOptions) (engine.QueueOutcome, error) {
	if s.engineRunQueue == nil {
		return "", fmt.Errorf("office run queue is not wired")
	}
	agentProfileID := task.AssigneeAgentProfileID
	if s.enginePrimary != nil {
		resolved, err := s.enginePrimary.PrimaryAgentProfileID(ctx, step.ID, task.ID)
		if err != nil {
			return "", fmt.Errorf("resolve primary agent for office auto-start on task %s: %w", task.ID, err)
		}
		if resolved != "" {
			agentProfileID = resolved
		}
	}
	if agentProfileID == "" {
		return "", fmt.Errorf("no agent profile resolved for office auto-start on task %s", task.ID)
	}
	payload := map[string]any{metaKeyTaskID: task.ID}
	// An office run builds its prompt from a per-reason template, not the
	// durable step prompt, so a move's one-shot instructions ride on the run
	// payload and are appended by the office prompt builder (BuildPrompt reads
	// officeRunPayloadOneTimeInstructionsKey). reset_context is a no-op for a
	// fresh office run, and skip_step_prompt with no instructions was already
	// suppressed by the caller before this path was reached.
	if moveOptions != nil && moveOptions.Instructions != "" {
		payload[officeRunPayloadOneTimeInstructionsKey] = moveOptions.Instructions
	}
	req := engine.QueueRunRequest{
		AgentProfileID: agentProfileID,
		TaskID:         task.ID,
		CausingTaskID:  task.ID,
		WorkflowStepID: step.ID,
		Reason:         officeAutoStartRunReason,
		IdempotencyKey: officeAutoStartIdempotencyKey(task, agentProfileID, step.ID, stepTransitionID),
		Payload:        payload,
	}
	if stepTransitionID != 0 {
		req.CausingStepTransitionID = strconv.FormatInt(stepTransitionID, 10)
	}
	return s.engineRunQueue.QueueRun(ctx, req)
}

// officeAutoStartIdempotencyKey uses the immutable workflow-step transition
// row as the per-entry component. A zero stepTransitionID means the
// per-occurrence identity is unavailable, so the enqueue goes keyless rather
// than falling back to a time-derived key that would never suppress a
// redelivery.
func officeAutoStartIdempotencyKey(task *models.Task, agentProfileID, stepID string, stepTransitionID int64) string {
	if stepTransitionID == 0 {
		runsservice.ReportKeylessEnqueue(officeAutoStartRunReason, runsservice.KeylessCauseUnresolved, "zero_step_transition")
		return ""
	}
	entryID := strconv.FormatInt(stepTransitionID, 10)
	return fmt.Sprintf("%s:%s:%s:%s:%s",
		officeAutoStartRunReason, task.ID, agentProfileID, stepID, entryID)
}

// handleAutoStartFailure records a failed auto-start attempt. It restores the
// MetaKeyAutoStartClaimed token only when hasGuard is true: claimAutoStart is
// only ever called (and the token only ever taken) when the task carries
// MetaKeyAutoStartGuard, so restoring it unconditionally stamps
// auto_start_claimed onto tasks that never carried the guard, corrupting the
// invariant documented at MetaKeyAutoStartGuard. It also restores
// MetaKeyAutoStartOnCreate when this attempt claimed it, so a StartTask/queue
// failure before a durable session or run exists leaves the task retryable by
// the next startup sweep instead of stranded with no marker at all. It also
// stamps MetaKeyAutoStartFailed so the failure surfaces on the task card
// instead of only in backend logs.
func (s *Service) handleAutoStartFailure(ctx context.Context, taskID, eventName string, tokens autoStartLaunchTokens) {
	if tokens.hasGuard {
		s.restoreAutoStartClaim(ctx, taskID, eventName)
	}
	if tokens.restoreQueuePromotion {
		s.restoreTaskLifecycleToken(ctx, taskID, models.MetaKeyQueuePromotionPending, tokens.queuePromotionToken, eventName)
	}
	if tokens.restoreAutoStartOnCreate {
		s.restoreAutoStartOnCreate(ctx, taskID, eventName)
	}
	s.setTaskAutoStartFailedMarker(ctx, taskID, eventName)
}

//nolint:cyclop,gocognit,funlen // deferred launches coordinate two durable tokens and async success/failure cleanup
func (s *Service) launchDeferredTask(ctx context.Context, task *models.Task, eventName string, restoreQueuePromotion bool, autoStartOnCreateClaimed ...bool) bool {
	if task.Metadata == nil {
		return false
	}
	raw, ok := task.Metadata[models.MetaKeyDeferredLaunch]
	if !ok {
		return false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		if len(autoStartOnCreateClaimed) > 0 && autoStartOnCreateClaimed[0] {
			s.restoreAutoStartOnCreate(ctx, task.ID, eventName)
		}
		return false
	}
	var intent struct {
		Intent            string                 `json:"intent"`
		AgentProfileID    string                 `json:"agent_profile_id"`
		ExecutorID        string                 `json:"executor_id"`
		ExecutorProfileID string                 `json:"executor_profile_id"`
		UserID            string                 `json:"user_id"`
		RecordRecentUse   bool                   `json:"record_recent_use"`
		Prompt            string                 `json:"prompt"`
		PlanMode          bool                   `json:"plan_mode"`
		Attachments       []v1.MessageAttachment `json:"attachments"`
	}
	if err := json.Unmarshal(encoded, &intent); err != nil || intent.AgentProfileID == "" {
		s.logger.Warn(eventName+": invalid deferred launch intent", zap.String("task_id", task.ID), zap.Error(err))
		if len(autoStartOnCreateClaimed) > 0 && autoStartOnCreateClaimed[0] {
			s.restoreAutoStartOnCreate(ctx, task.ID, eventName)
		}
		return true
	}
	createClaimed := false
	requestedCreateClaim := len(autoStartOnCreateClaimed) > 0 && autoStartOnCreateClaimed[0]
	if requestedCreateClaim || models.HasAutoStartOnCreateIntent(task.Metadata) || models.HasAutoStartOnCreateInFlight(task.Metadata) {
		claimResult := s.claimAutoStartOnCreateForLaunch(ctx, task, requestedCreateClaim)
		switch claimResult {
		case autoStartOnCreateClaimOwned:
			createClaimed = true
		case autoStartOnCreateNoIntent:
			if requestedCreateClaim {
				return true
			}
		default:
			return true
		}
	}
	launchIntent := IntentStart
	if intent.Intent == "prepare" {
		launchIntent = IntentPrepare
	}
	go func() {
		launchCtx := context.WithoutCancel(ctx)
		wip, claimOK := s.claimDeferredLaunch(launchCtx, task.ID, eventName)
		if !claimOK {
			if createClaimed {
				s.restoreAutoStartOnCreate(launchCtx, task.ID, eventName)
			}
			return
		}
		launchResp, launchErr := s.LaunchSession(launchCtx, &LaunchSessionRequest{
			TaskID: task.ID, Intent: launchIntent, AgentProfileID: intent.AgentProfileID,
			reusePreparedPrimary: launchIntent == IntentStart && models.HasStartWhenUnblockedIntent(task),
			ExecutorID:           intent.ExecutorID, ExecutorProfileID: intent.ExecutorProfileID,
			WorkflowStepID: task.WorkflowStepID, Prompt: intent.Prompt,
			PlanMode: intent.PlanMode, Attachments: intent.Attachments, LaunchWorkspace: true,
		})
		if launchErr != nil || launchResp == nil || !launchResp.Success {
			if launchErr == nil {
				launchErr = errors.New("deferred launch returned an unsuccessful response")
			}
			s.logger.Error(eventName+": failed to launch deferred task", zap.String("task_id", task.ID), zap.Error(launchErr))
			if chain, _ := wip[models.DeferredLaunchStartWhenUnblockedKey].(bool); chain {
				wip[models.DeferredLaunchSkipDependencyRecoveryKey] = true
			}
			s.restoreDeferredLaunch(launchCtx, task.ID, wip, eventName)
			if restoreQueuePromotion {
				s.restoreTaskLifecycleToken(launchCtx, task.ID, models.MetaKeyQueuePromotionPending, queuePromotionLifecycleToken(task), eventName)
			}
			if createClaimed {
				s.restoreAutoStartOnCreate(launchCtx, task.ID, eventName)
			}
			return
		}
		if createClaimed {
			s.completeAutoStartOnCreate(launchCtx, task.ID, eventName)
		}
		if intent.RecordRecentUse {
			s.recordSuccessfulDeferredTaskProfileAsync(launchCtx, intent.UserID, launchResp.AgentProfileID)
		}
		// Publish the repository-backed task, not the pre-claim snapshot this
		// closure captured: a concurrent ceiling deferral can write a fresh
		// deferred_launch record while LaunchSession runs, and deleting the
		// key from the stale in-memory copy would both discard that
		// concurrent write and publish it as gone.
		current, err := s.repo.GetTask(launchCtx, task.ID)
		if err != nil {
			s.logger.Warn(eventName+": failed to reload task after deferred launch; publishing pre-launch snapshot",
				zap.String("task_id", task.ID), zap.Error(err))
			current = task
			delete(current.Metadata, models.MetaKeyDeferredLaunch)
			current.UpdatedAt = time.Now().UTC()
		}
		s.publishTaskUpdated(launchCtx, current)
	}()
	return true
}

// claimDeferredLaunch reserves the launch-intent keys of a task's shared
// deferred_launch record for the gate that is about to fire (WIP promotion or
// dependency resolution). It takes only the launch-intent keys and leaves any
// concurrently-written ceiling_* keys in place (AC-59a) — the same sub-key
// take/restore protocol claimDeferredLaunchForStart uses for the direct-start
// path, so the two consumers of the shared record can never clobber each
// other's half of it.
func (s *Service) claimDeferredLaunch(ctx context.Context, taskID, eventName string) (map[string]interface{}, bool) {
	wip, claimed, err := s.repo.TakeTaskDeferredLaunchWIPKeys(ctx, taskID)
	if err != nil {
		s.logger.Warn(eventName+": failed to claim deferred launch", zap.String("task_id", taskID), zap.Error(err))
		return nil, false
	}
	return wip, claimed
}

// restoreDeferredLaunch puts a failed launch's claimed keys back, merging
// into whatever the record holds now rather than replacing it — so a ceiling
// record written while the launch was in flight survives the restore.
func (s *Service) restoreDeferredLaunch(ctx context.Context, taskID string, wip map[string]interface{}, eventName string) {
	if len(wip) == 0 {
		return
	}
	if err := s.repo.RestoreTaskDeferredLaunchWIPKeys(ctx, taskID, wip); err != nil {
		s.logger.Warn(eventName+": failed to restore deferred launch intent", zap.String("task_id", taskID), zap.Error(err))
	}
}

// claimAutoStart atomically removes the MetaKeyAutoStartClaimed token from a
// task. It returns true only for the first caller that removes the key.
// Both Path A (event-driven autoStartTaskForStep) and Path B (watcher's
// synchronous autoStartReviewTask) must call this when the token is present;
// only the winner proceeds to StartTask. When the token is absent (ordinary
// non-watcher auto-start), the caller skips the claim and launches as before.
func (s *Service) claimAutoStart(ctx context.Context, taskID, eventName string) bool {
	remover, ok := s.repo.(taskMetadataKeyRemover)
	if !ok {
		return true // repo doesn't support atomic removal; allow launch
	}
	claimed, err := remover.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyAutoStartClaimed)
	if err != nil {
		s.logger.Warn(eventName+": failed to claim auto-start token",
			zap.String("task_id", taskID), zap.Error(err))
		return false
	}
	return claimed
}

// restoreAutoStartClaim puts the MetaKeyAutoStartClaimed token back when a
// launch fails so a later event trigger can retry. Mirrors restoreDeferredLaunch.
func (s *Service) restoreAutoStartClaim(ctx context.Context, taskID, eventName string) {
	setter, ok := s.repo.(interface {
		SetTaskMetadataKey(context.Context, string, string, interface{}) error
	})
	if !ok {
		return
	}
	if err := setter.SetTaskMetadataKey(ctx, taskID, models.MetaKeyAutoStartClaimed, true); err != nil {
		s.logger.Warn(eventName+": failed to restore auto-start claim",
			zap.String("task_id", taskID), zap.Error(err))
	}
}

// setTaskAutoStartFailedMarker stamps MetaKeyAutoStartFailed on a task and
// republishes task.updated so the failure surfaces on the card. Cleared by
// clearTaskAutoStartFailedMarker when a session for the task next reaches
// STARTING/RUNNING.
func (s *Service) setTaskAutoStartFailedMarker(ctx context.Context, taskID, eventName string) {
	setter, ok := s.repo.(taskMetadataKeySetterIfNoActiveSession)
	if !ok {
		s.logger.Warn(eventName+": repository cannot conditionally set auto-start-failed marker",
			zap.String("task_id", taskID))
		return
	}
	written, err := setter.SetTaskMetadataKeyIfNoActiveSession(ctx, taskID, models.MetaKeyAutoStartFailed, true)
	if err != nil {
		s.logger.Warn(eventName+": failed to set auto-start-failed marker",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if !written {
		s.logger.Debug(eventName+": skipped auto-start-failed marker because task work is active",
			zap.String("task_id", taskID))
		return
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		s.logger.Warn(eventName+": failed to load task for auto-start-failed publish",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	s.publishTaskUpdated(ctx, task)
}

// handleTaskMovedWithSession handles the case where a task with an existing session
// is moved between steps. It processes on_exit for the source step and on_enter
// for the target step.
//
// The on_exit/on_enter processing is launched asynchronously because this handler
// runs synchronously inside the in-memory event bus Publish call. If processOnEnter
// blocks (e.g., auto_start_agent waiting for the agent turn), the MoveTask HTTP
// handler that published the event also blocks, causing browser request timeouts.
func (s *Service) handleTaskMovedWithSession(ctx context.Context, data watcher.TaskMovedEventData) {
	s.handleTaskMovedWithBarrier(ctx, data, false, nil)
}

func (s *Service) handleTaskMovedWithBarrier(ctx context.Context, data watcher.TaskMovedEventData, manualBarrier bool, queuePromotionToken interface{}) {
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("task.moved: failed to load session",
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return
	}
	s.fromStepAndTargetForTaskMoved(ctx, data, session, nil, nil, manualBarrier, queuePromotionToken)
}

func (s *Service) handleTaskMovedWithLoadedSession(
	ctx context.Context,
	data watcher.TaskMovedEventData,
	session *models.TaskSession,
	fromStep, targetStep *wfmodels.WorkflowStep,
	manualBarrier bool,
	queuePromotionToken interface{},
) {
	s.fromStepAndTargetForTaskMoved(ctx, data, session, fromStep, targetStep, manualBarrier, queuePromotionToken)
}

func (s *Service) fromStepAndTargetForTaskMoved(
	ctx context.Context,
	data watcher.TaskMovedEventData,
	session *models.TaskSession,
	fromStep, targetStep *wfmodels.WorkflowStep,
	manualBarrier bool,
	queuePromotionToken interface{},
) {
	if session == nil {
		return
	}

	if data.QueuedForStepID != "" && !data.WIPAdmitted {
		go s.processQueuedMoveExit(
			context.WithoutCancel(ctx), data.TaskID, session, fromStep, data.FromStepID,
		)
		return
	}
	if manualBarrier {
		go s.processManualMoveLifecycleWithFeederBarrier(
			context.WithoutCancel(ctx), data.TaskID, session, fromStep, targetStep,
			data.FromStepID, data.ToStepID, data.TaskDescription, data.StepTransitionID,
		)
		return
	}
	go func() {
		if err := s.processStepExitAndEnterWithSteps(
			context.WithoutCancel(ctx), data.TaskID, session, fromStep, targetStep,
			data.FromStepID, data.ToStepID, data.TaskDescription, data.QueuePromotion, queuePromotionToken, data.StepTransitionID,
		); err != nil {
			s.logger.Warn("task.moved: step exit and enter lifecycle failed",
				zap.String("task_id", data.TaskID),
				zap.String("from_step_id", data.FromStepID),
				zap.String("to_step_id", data.ToStepID),
				zap.Error(err))
		}
	}()
}

func (s *Service) processStepExit(ctx context.Context, taskID string, session *models.TaskSession, fromStepID string) {
	fromStep, err := s.loadWorkflowStepForLifecycle(ctx, fromStepID, "queued move source")
	if err != nil {
		s.logger.Warn("failed to load from-step for queued move on_exit",
			zap.String("step_id", fromStepID), zap.Error(err))
		return
	}
	if err := s.processStepExitWithStep(ctx, taskID, session, fromStep, fromStepID); err != nil {
		s.logger.Warn("failed to process queued move on_exit",
			zap.String("task_id", taskID), zap.String("step_id", fromStepID), zap.Error(err))
	}
}

func (s *Service) processStepExitWithStep(ctx context.Context, taskID string, session *models.TaskSession, fromStep *wfmodels.WorkflowStep, fromStepID string) error {
	if fromStep == nil {
		var err error
		fromStep, err = s.loadWorkflowStepForLifecycle(ctx, fromStepID, "queued move source")
		if err != nil {
			return err
		}
	}
	s.processOnExit(ctx, taskID, session, fromStep)
	return nil
}

// ensureQueuedMoveExitDescriptor records the source step on the durable
// queued-move token. Older rows may contain only true; the event payload lets
// the first delivery upgrade those rows before the asynchronous side effect.
func (s *Service) ensureQueuedMoveExitDescriptor(ctx context.Context, task *models.Task, fromStepID string) bool {
	if task == nil || fromStepID == "" || task.Metadata == nil {
		return false
	}
	if _, completed := task.Metadata[models.MetaKeyQueuedMoveExitCompleted]; completed {
		return false
	}
	value, marked := task.Metadata[models.MetaKeyQueuedMoveExitPending]
	if !marked {
		return false
	}
	if descriptor, ok := value.(map[string]interface{}); ok {
		if source, _ := descriptor["from_step_id"].(string); source == fromStepID {
			return true
		}
	}
	setter, ok := s.repo.(taskMetadataKeySetter)
	if !ok {
		return false
	}
	if err := setter.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyQueuedMoveExitPending, map[string]interface{}{
		"from_step_id": fromStepID,
	}); err != nil {
		s.logger.Warn("failed to persist queued move source step",
			zap.String("task_id", task.ID), zap.Error(err))
		return false
	}
	return true
}

func queuedMoveExitCompleted(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	_, completed := task.Metadata[models.MetaKeyQueuedMoveExitCompleted]
	return completed
}

func manualMoveLifecyclePending(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	if _, pending := task.Metadata[models.MetaKeyManualMoveLifecyclePending]; !pending {
		return false
	}
	_, completed := task.Metadata[models.MetaKeyManualMoveLifecycleCompleted]
	return !completed
}

func manualMoveLifecycleCompleted(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	_, completed := task.Metadata[models.MetaKeyManualMoveLifecycleCompleted]
	return completed
}

func manualMoveLifecycleSourceStep(task *models.Task) string {
	if task == nil || task.Metadata == nil {
		return ""
	}
	value, ok := task.Metadata[models.MetaKeyManualMoveLifecyclePending]
	if !ok {
		return ""
	}
	if descriptor, ok := value.(map[string]interface{}); ok {
		source, _ := descriptor["from_step_id"].(string)
		return source
	}
	return ""
}

// processQueuedMoveExit runs the source-step side effect exactly once per
// task. The in-memory lock serializes duplicate event deliveries, while the
// pending/completed metadata pair makes the ordering recoverable after a
// process restart.
func (s *Service) processQueuedMoveExit(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	fromStep *wfmodels.WorkflowStep,
	fromStepID string,
) {
	lockValue, _ := s.queuedMoveLifecycleLocks.LoadOrStore(taskID, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || queuedMoveExitCompleted(task) {
		return
	}
	if _, pending := task.Metadata[models.MetaKeyQueuedMoveExitPending]; !pending {
		return
	}
	if sourceStepID := queuedMoveExitSourceStep(task); sourceStepID != "" && sourceStepID != fromStepID {
		// A stale delivery from an earlier move must not execute against the
		// marker for a newer queued move on the same task.
		return
	}
	if s.onQueuedMoveExitStart != nil {
		s.onQueuedMoveExitStart()
	}
	if err := s.processStepExitWithStep(ctx, taskID, session, fromStep, fromStepID); err != nil {
		s.logger.Warn("failed to process queued move on_exit",
			zap.String("task_id", taskID), zap.String("step_id", fromStepID), zap.Error(err))
		return
	}
	if !s.persistQueuedMoveExitCompletion(ctx, taskID) {
		return
	}
	s.clearManualMoveLifecyclePending(ctx, taskID)
	if s.onQueuedMoveExitComplete != nil {
		s.onQueuedMoveExitComplete()
	}
	s.continueQueuedMoveLifecycle(ctx, taskID, fromStepID)
}

func (s *Service) persistQueuedMoveExitCompletion(ctx context.Context, taskID string) bool {
	setter, ok := s.repo.(taskMetadataKeySetter)
	if !ok {
		s.logger.Warn("queued move source-exit completion cannot be persisted",
			zap.String("task_id", taskID))
		return false
	}
	if err := setter.SetTaskMetadataKey(ctx, taskID, models.MetaKeyQueuedMoveExitCompleted, true); err != nil {
		s.logger.Warn("failed to persist queued move source-exit completion",
			zap.String("task_id", taskID), zap.Error(err))
		return false
	}
	if remover, ok := s.repo.(taskMetadataKeyRemover); ok {
		if _, err := remover.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyQueuedMoveExitPending); err != nil {
			s.logger.Warn("failed to clear queued move source-exit token",
				zap.String("task_id", taskID), zap.Error(err))
		}
	}
	return true
}

func (s *Service) clearManualMoveLifecyclePending(ctx context.Context, taskID string) {
	remover, ok := s.repo.(taskMetadataKeyRemover)
	if !ok {
		return
	}
	if _, err := remover.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyManualMoveLifecyclePending); err != nil {
		s.logger.Warn("failed to clear manual move lifecycle token",
			zap.String("task_id", taskID), zap.Error(err))
	}
}

func (s *Service) persistManualMoveLifecycleCompletion(ctx context.Context, taskID string) bool {
	setter, ok := s.repo.(taskMetadataKeySetter)
	if !ok {
		s.logger.Warn("manual move lifecycle completion cannot be persisted",
			zap.String("task_id", taskID))
		return false
	}
	if err := setter.SetTaskMetadataKey(ctx, taskID, models.MetaKeyManualMoveLifecycleCompleted, true); err != nil {
		s.logger.Warn("failed to persist manual move lifecycle completion",
			zap.String("task_id", taskID), zap.Error(err))
		return false
	}
	s.clearManualMoveLifecyclePending(ctx, taskID)
	return true
}

func (s *Service) continueManualMoveLifecycle(ctx context.Context, taskID string) error {
	latest, err := s.repo.GetTask(ctx, taskID)
	if err != nil || latest == nil {
		if err != nil {
			return err
		}
		return errors.New("manual move lifecycle task not found")
	}
	if !manualMoveLifecycleCompleted(latest) {
		return nil
	}
	if s.feederPulls == nil {
		s.logger.Warn("manual move lifecycle has no feeder reconciler",
			zap.String("task_id", taskID))
		return errors.New("manual move lifecycle feeder reconciler is unavailable")
	}
	if err := s.feederPulls.ReconcileFeederPulls(ctx, latest.WorkflowID, latest.WorkflowStepID); err != nil {
		s.logger.Warn("manual move lifecycle feeder reconciliation failed",
			zap.String("task_id", taskID), zap.Error(err))
		return err
	}
	return nil
}

func (s *Service) clearManualMoveLifecycleMarkersIfCompleted(ctx context.Context, taskID string, completedAt time.Time) (bool, error) {
	cleaner, ok := s.repo.(manualMoveLifecycleMarkerCleaner)
	if !ok {
		return false, errors.New("repository cannot atomically clear manual move lifecycle markers")
	}
	cleared, err := cleaner.ClearManualMoveLifecycleMarkersIfCompleted(ctx, taskID, completedAt)
	if err != nil {
		s.logger.Warn("failed to clear manual move lifecycle markers",
			zap.String("task_id", taskID), zap.Error(err))
		return false, err
	}
	if cleared {
		if task, loadErr := s.repo.GetTask(ctx, taskID); loadErr == nil && task != nil {
			s.publishTaskUpdated(ctx, task)
		}
	}
	return cleared, nil
}

// processManualMoveLifecycleWithFeederBarrier runs the original move lifecycle
// before waking feeder pulls. The per-task lock and durable pending/completed
// markers make duplicate deliveries and restart recovery safe.
func (s *Service) processManualMoveLifecycleWithFeederBarrier(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	fromStep, targetStep *wfmodels.WorkflowStep,
	fromStepID, toStepID, taskDescription string,
	entryIDs ...int64,
) {
	lockValue, _ := s.queuedMoveLifecycleLocks.LoadOrStore(taskID, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || !manualMoveLifecyclePending(task) {
		return
	}
	if sourceStepID := manualMoveLifecycleSourceStep(task); sourceStepID != "" && sourceStepID != fromStepID {
		return
	}
	if task.WorkflowStepID != toStepID {
		return
	}
	if s.onManualMoveLifecycleStart != nil {
		s.onManualMoveLifecycleStart()
	}
	if err := s.processStepExitAndEnterWithSteps(
		ctx, taskID, session, fromStep, targetStep,
		fromStepID, toStepID, taskDescription, false, nil, entryIDs...,
	); err != nil {
		s.logger.Warn("manual move lifecycle stopped before completion",
			zap.String("task_id", taskID), zap.String("from_step_id", fromStepID),
			zap.String("to_step_id", toStepID), zap.Error(err))
		return
	}
	if !s.persistManualMoveLifecycleCompletion(ctx, taskID) {
		return
	}
	s.continueManualMoveLifecycle(ctx, taskID)
}

func (s *Service) continueQueuedMoveLifecycle(ctx context.Context, taskID, vacatedStepID string) {
	latest, err := s.repo.GetTask(ctx, taskID)
	if err != nil || latest == nil {
		return
	}
	if hasQueuePromotionPending(latest) {
		s.handleTaskQueuePromoted(ctx, watcher.TaskEventData{TaskID: taskID})
	} else if latest.QueuedForStepID != "" && s.workflowStore != nil && vacatedStepID != "" {
		s.workflowStore.pullNextTaskOnVacate(ctx, vacatedStepID, "")
	}
}

// processStepExitAndEnter runs the on_exit → clear review → reload session → on_enter
// sequence for a step transition. Used by handleTaskMovedWithSession (where MoveTask
// already persisted the step change in the DB).
func (s *Service) processStepExitAndEnter(ctx context.Context, taskID string, session *models.TaskSession, fromStepID, toStepID, taskDescription string) error {
	// Process on_exit for the step we're leaving
	if err := s.processStepExitAndEnterWithSteps(ctx, taskID, session, nil, nil, fromStepID, toStepID, taskDescription, false, nil); err != nil {
		s.logger.Warn("step exit and enter lifecycle failed",
			zap.String("task_id", taskID), zap.String("from_step_id", fromStepID),
			zap.String("to_step_id", toStepID), zap.Error(err))
		return err
	}
	return nil
}

func (s *Service) processStepExitAndEnterWithSteps(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	fromStep, targetStep *wfmodels.WorkflowStep,
	fromStepID, toStepID, taskDescription string, queuePromotion bool, queuePromotionToken interface{},
	entryIDs ...int64,
) error {
	if fromStep == nil {
		var err error
		fromStep, err = s.loadWorkflowStepForLifecycle(ctx, fromStepID, "transition source")
		if err != nil {
			if queuePromotion {
				s.restoreTaskLifecycleToken(ctx, taskID, models.MetaKeyQueuePromotionPending, queuePromotionToken, "task.moved source lookup")
			}
			return err
		}
	}
	s.processOnExit(ctx, taskID, session, fromStep)

	if targetStep == nil {
		var err error
		targetStep, err = s.loadWorkflowStepForLifecycle(ctx, toStepID, "transition target")
		if err != nil {
			if queuePromotion {
				s.restoreTaskLifecycleToken(ctx, taskID, models.MetaKeyQueuePromotionPending, queuePromotionToken, "task.moved target lookup")
			}
			return err
		}
	}

	clearReview := targetStep.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent)
	if err := s.finalizeStepEnter(ctx, taskID, session.ID, targetStep, taskDescription, clearReview, fromStep, entryIDs...); err != nil {
		if queuePromotion {
			s.restoreTaskLifecycleToken(ctx, taskID, models.MetaKeyQueuePromotionPending, queuePromotionToken, "task.moved")
		}
		return err
	}
	return nil
}

// finalizeStepEnter optionally clears review status, reloads the session, and
// processes on_enter actions for the target step. Shared by executeStepTransition
// and processStepExitAndEnter.
func (s *Service) finalizeStepEnter(ctx context.Context, taskID, sessionID string, targetStep *wfmodels.WorkflowStep, taskDescription string, clearReview bool, sourceStep *wfmodels.WorkflowStep, entryIDs ...int64) error {
	if clearReview {
		if err := s.repo.UpdateSessionReviewStatus(ctx, sessionID, ""); err != nil {
			s.logger.Warn("failed to clear session review status",
				zap.String("session_id", sessionID),
				zap.Error(err))
			return fmt.Errorf("clear session review status: %w", err)
		}
	}

	// Reload session after on_exit may have changed metadata
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to load session for on_enter",
			zap.String("session_id", sessionID), zap.Error(err))
		s.setSessionWaitingForInput(ctx, taskID, sessionID)
		return fmt.Errorf("load session for on_enter: %w", err)
	}

	// transitionID 0: this path (manual move / legacy on_turn_start/complete) does
	// not attach a step-entry ResultHolder before ApplyTransition, so no
	// entry was allocated for this step-entry. processOnEnter's engine-owned
	// action cases treat transitionID==0 as "not this Build round's dispatch
	// path" and skip with a log rather than executing — see
	// docs/specs/workflow-on-enter-action-dispatch/spec.md and the task
	// plan's scope note for why E2-E5 dispatch is deferred.
	var transitionID int64
	if len(entryIDs) > 0 {
		transitionID = entryIDs[0]
	}
	s.processOnEnter(ctx, taskID, session, targetStep, taskDescription, transitionID, sourceStep)
	return nil
}

// resolveStepPlanMode determines whether plan mode should be active for a step.
// Returns false for passthrough sessions, steps without enable_plan_mode, or when the agent
// doesn't support MCP. Plan mode is only cleared by explicit on_exit/on_turn_complete
// disable_plan_mode actions, not automatically when entering a non-plan-mode step.
// This preserves user-initiated plan mode across workflow transitions.
func (s *Service) resolveStepPlanMode(ctx context.Context, session *models.TaskSession, step *wfmodels.WorkflowStep, isPassthrough bool) bool {
	hasPlanMode := step.HasOnEnterAction(wfmodels.OnEnterEnablePlanMode)

	// Plan mode requires MCP support.
	if hasPlanMode && !s.resolveSessionMCPSupport(ctx, session) {
		s.logger.Warn("skipping plan mode for step: agent does not support MCP",
			zap.String("session_id", session.ID),
			zap.String("step_id", step.ID))
		hasPlanMode = false
	}

	return hasPlanMode
}

// resolveStepAgentProfile returns the effective agent profile ID for a step.
// Resolution order: step override -> workflow default -> empty (use current session's profile).
func (s *Service) resolveStepAgentProfile(ctx context.Context, step *wfmodels.WorkflowStep) string {
	if step == nil || step.SessionTarget != nil {
		return ""
	}
	if step.AgentProfileID != "" {
		return step.AgentProfileID
	}
	return s.workflowDefaultProfile(ctx, step)
}

// workflowDefaultProfile returns the default agent profile of the step's
// workflow, or "" when there is none or it cannot be read.
func (s *Service) workflowDefaultProfile(ctx context.Context, step *wfmodels.WorkflowStep) string {
	if s.workflowStepGetter == nil || step.WorkflowID == "" {
		return ""
	}
	meta, err := s.getWorkflowMeta(ctx, step.WorkflowID)
	if err != nil {
		s.logger.Warn("failed to resolve workflow agent profile, falling back to task defaults",
			zap.String("workflow_id", step.WorkflowID),
			zap.String("step_id", step.ID),
			zap.Error(err))
		return ""
	}
	return meta.AgentProfileID
}

// workflowProfileSnapshotForStep returns the task's pinned record when it routes
// the step. Steps with a session target never consult it.
func workflowProfileSnapshotForStep(task *models.Task, step *wfmodels.WorkflowStep) *models.WorkflowProfileSnapshot {
	if step == nil || step.SessionTarget != nil {
		return nil
	}
	return task.WorkflowProfileSnapshotFor(step.WorkflowID)
}

// stepProfileInputs returns the task's fixed-step replacement and the step's
// effective own agent profile. replaced reports whether the task carries a
// replacement for the step at all, which an empty replacement still settles.
// For a pinned task the own profile comes from the recorded step, or the live
// profile for a step added after capture.
func (s *Service) stepProfileInputs(task *models.Task, step *wfmodels.WorkflowStep) (replacement string, replaced bool, own string) {
	if task == nil || step == nil {
		return "", false, ""
	}
	if step.SessionTarget == nil && task.WorkflowID == step.WorkflowID {
		replacement, replaced = task.WorkflowAgentOverrides.ReplacementFor(task.WorkflowID, step.ID)
	}
	return replacement, replaced, workflowProfileSnapshotForStep(task, step).OwnStepProfile(step.ID, step.AgentProfileID)
}

// workflowDefaultProfileForTask resolves the workflow default for routing. A
// pinned task uses its recorded default instead of reading live settings for
// the steps present at capture; a new step still inherits the pinned default.
func (s *Service) workflowDefaultProfileForTask(ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep) string {
	if snapshot := workflowProfileSnapshotForStep(task, step); snapshot != nil {
		return strings.TrimSpace(snapshot.DefaultProfileID)
	}
	return s.workflowDefaultProfile(ctx, step)
}

// completingEntryKeepsCurrentSession reports whether entering a completing
// step carries no agent work of its own. Such an entry keeps the current
// session rather than following the workflow default profile, so completing a
// task cannot replace the conversation that finished the work. A finality
// lookup failure returns an error so routing never treats an unknown
// completing step as an ordinary profile-routed entry.
func (s *Service) completingEntryKeepsCurrentSession(
	ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep,
) (bool, error) {
	if task == nil || step == nil || !step.CompleteTaskOnEnter ||
		step.SessionTarget != nil || step.HasEntryEffects() {
		return false, nil
	}
	if id, err := s.ruleProfile(task, step); err != nil || id != "" {
		return false, err
	}
	if replacement, replaced, own := s.stepProfileInputs(task, step); replaced || own != "" || replacement != "" {
		return false, nil
	}
	return s.workflowStepCompletesTaskOnEnter(ctx, step)
}

// workflowStepCompletesTaskOnEnter reports whether step is final and completes
// its task on entry. Read failures return an error instead of an unknown
// result.
func (s *Service) workflowStepCompletesTaskOnEnter(
	ctx context.Context, step *wfmodels.WorkflowStep,
) (bool, error) {
	if step == nil || !step.CompleteTaskOnEnter {
		return false, nil
	}
	if s.workflowStepGetter == nil {
		return false, fmt.Errorf("workflow step getter unavailable while checking completing step %q", step.ID)
	}
	nextStep, err := s.workflowStepGetter.GetNextStepByPosition(ctx, step.WorkflowID, step.Position)
	if err != nil {
		return false, fmt.Errorf("load next workflow step for completing check: %w", err)
	}
	return wfmodels.CompletesTaskOnEnter(step, nextStep), nil
}

// Sources of a resolved step profile, reported in routing logs.
const (
	stepProfileSourceNone          = "none"
	stepProfileSourceChoice        = "choice"
	stepProfileSourceRule          = "rule"
	stepProfileSourceReplacement   = "replacement"
	stepProfileSourcePinnedStep    = "pinned_step"
	stepProfileSourcePinnedDefault = "pinned_default"
	stepProfileSourceLive          = "live"
)

// resolveStepAgentProfileForTask applies the single routing order shared by
// every task-aware path: the agent chosen in a move, the matching agent rule,
// the creation-time replacement, the pinned step or pinned default, then live
// settings for unpinned tasks and steps added after capture.
// Explicit session targets remain authoritative and never consult this order.
func (s *Service) resolveStepAgentProfileForTask(ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep) (string, error) {
	profileID, source, err := s.resolveStepAgentProfileForTaskWithSource(ctx, task, step)
	if err != nil {
		return "", err
	}
	if s.logger != nil && task != nil && step != nil {
		s.logger.Debug("resolved workflow step agent profile",
			zap.String("task_id", task.ID),
			zap.String("step_id", step.ID),
			zap.String("source", source))
	}
	return profileID, nil
}

func (s *Service) resolveStepAgentProfileForTaskWithSource(
	ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep,
) (string, string, error) {
	if step == nil || step.SessionTarget != nil {
		return "", stepProfileSourceNone, nil
	}
	if ruled, err := s.ruleProfile(task, step); err != nil || ruled != "" {
		return ruled, stepProfileSourceRule, err
	}
	if replacement, replaced, _ := s.stepProfileInputs(task, step); replaced {
		if chosenForStep(task, step) {
			return replacement, stepProfileSourceChoice, nil
		}
		return replacement, stepProfileSourceReplacement, nil
	}
	snapshot := workflowProfileSnapshotForStep(task, step)
	if snapshot == nil {
		return s.resolveStepAgentProfile(ctx, step), stepProfileSourceLive, nil
	}
	own := snapshot.OwnStepProfile(step.ID, step.AgentProfileID)
	if own == "" {
		return strings.TrimSpace(snapshot.DefaultProfileID), stepProfileSourcePinnedDefault, nil
	}
	if _, recorded := snapshot.StepProfile(step.ID); !recorded {
		return own, stepProfileSourceLive, nil
	}
	return own, stepProfileSourcePinnedStep, nil
}

func (s *Service) resolveStepAgentProfileForTaskID(ctx context.Context, taskID string, step *wfmodels.WorkflowStep) (string, error) {
	task, err := s.loadTaskForWorkflowProfile(ctx, taskID)
	if err != nil {
		return "", err
	}
	return s.resolveStepAgentProfileForTask(ctx, task, step)
}

// loadTaskForWorkflowProfile loads the task whose fixed-step replacements may
// affect workflow profile resolution. An empty task ID keeps the profile-only
// resolution path.
func (s *Service) loadTaskForWorkflowProfile(ctx context.Context, taskID string) (*models.Task, error) {
	if taskID == "" {
		return nil, nil
	}
	if s.repo == nil {
		return nil, fmt.Errorf("task repository unavailable while resolving workflow profile for task %q", taskID)
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("load task %q while resolving workflow profile: %w", taskID, err)
	}
	if task == nil {
		return nil, fmt.Errorf("task %q not found while resolving workflow profile", taskID)
	}
	return task, nil
}

// resolveWorkflowEntryProfile resolves the profile a task entry must follow.
// A completing entry without agent work resolves none so the current session
// stays the step's recipient.
func (s *Service) resolveWorkflowEntryProfile(ctx context.Context, taskID string, step *wfmodels.WorkflowStep) (string, error) {
	task, err := s.loadTaskForWorkflowProfile(ctx, taskID)
	if err != nil {
		return "", err
	}
	return s.resolveWorkflowStepProfileForTask(ctx, task, step)
}

// resolveWorkflowStepProfileForTask resolves the profile a step expects for
// this task. A completing entry without agent work imposes no profile
// constraint, so every entry and primary-selection reader agrees on the
// destination.
func (s *Service) resolveWorkflowStepProfileForTask(
	ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep,
) (string, error) {
	keepCurrent, err := s.completingEntryKeepsCurrentSession(ctx, task, step)
	if err != nil {
		return "", err
	}
	if keepCurrent {
		return "", nil
	}
	return s.resolveStepAgentProfileForTask(ctx, task, step)
}

// resolveStepProfileSessionStartPolicy returns the destination step's session
// start behavior. Invalid or absent values use the safe reuse default.
func (s *Service) resolveStepProfileSessionStartPolicy(step *wfmodels.WorkflowStep) models.WorkflowProfileSessionStartPolicy {
	if step == nil {
		return models.WorkflowProfileSessionStartPolicyReuse
	}
	return models.NormalizeWorkflowProfileSessionStartPolicy(string(step.ProfileSessionStartPolicy))
}

// shouldKeepCurrentWorkflowStepSession reports whether profile-only routing
// can keep the current session without applying replacement policy.
func shouldKeepCurrentWorkflowStepSession(
	effectiveProfile string,
	currentProfile string,
	startPolicy models.WorkflowProfileSessionStartPolicy,
) bool {
	return effectiveProfile == "" ||
		(effectiveProfile == currentProfile && startPolicy == models.WorkflowProfileSessionStartPolicyReuse)
}

// resolveStepProfileSessionEndPolicy returns the source step's session end
// behavior. Invalid or absent values use the conversation-preserving park default.
func (s *Service) resolveStepProfileSessionEndPolicy(step *wfmodels.WorkflowStep) models.WorkflowProfileSessionEndPolicy {
	if step == nil {
		return models.WorkflowProfileSessionEndPolicyPark
	}
	return models.NormalizeWorkflowProfileSessionEndPolicy(string(step.ProfileSessionEndPolicy))
}

// tagSessionAsWorkflowSwitched records that a session's profile came from a
// workflow step override rather than direct user selection. Uses the atomic
// SetSessionMetadataKey (json_set) so other metadata keys are preserved.
func (s *Service) tagSessionAsWorkflowSwitched(ctx context.Context, sessionID string) {
	s.persistWorkflowSwitchTag(ctx, sessionID, true)
}

// tagSessionAsWorkflowSwitchedForSnapshot records workflow ownership using the
// metadata observed by the caller. A workflow entry can run asynchronously
// with a stale session snapshot, so it must not clear a conversational
// follow-up marker written after that snapshot was loaded.
func (s *Service) tagSessionAsWorkflowSwitchedForSnapshot(ctx context.Context, session *models.TaskSession) {
	if session == nil {
		return
	}
	s.persistWorkflowSwitchTag(ctx, session.ID, models.IsCompletionFollowUpSession(session.Metadata))
}

func (s *Service) persistWorkflowSwitchTag(ctx context.Context, sessionID string, clearCompletionFollowUp bool) {
	if err := s.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyCreatedBy, models.SessionCreatedByWorkflowSwitch); err != nil {
		s.logger.Warn("failed to persist workflow-switch tag",
			zap.String("session_id", sessionID), zap.Error(err))
	}
	if !clearCompletionFollowUp {
		return
	}
	// A workflow step explicitly taking ownership of this session is the only
	// path that clears conversational-only follow-up ownership. Ordinary sends,
	// page activation, and automatic profile lookup must leave the marker set.
	if err := s.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyCompletionFollowUp, nil); err != nil {
		s.logger.Warn("failed to clear completed-conversation follow-up marker",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

// switchSessionForStep activates a session for the new agent profile.
// If a nonterminal session on this task already uses the target profile, it
// is reused (re-promoted to primary). Otherwise a new session is prepared —
// including when the only matching session is terminal (COMPLETED, FAILED,
// or CANCELLED): workflow re-entry never resumes a terminal session's ACP
// conversation, because prior-completion state in that conversation can
// mislead the agent into replaying stale routing intent (see
// findReusableSessionForProfile). In both cases the previous session is
// stopped and either marked COMPLETED or parked according to the source
// step's end policy.
func (s *Service) switchSessionForStep(ctx context.Context, taskID string, currentSession *models.TaskSession, newAgentProfileID string) (*models.TaskSession, error) {
	return s.switchSessionForStepWithPolicies(
		ctx,
		taskID,
		currentSession,
		newAgentProfileID,
		models.WorkflowProfileSessionStartPolicyReuse,
		models.WorkflowProfileSessionEndPolicyComplete,
	)
}

func (s *Service) switchSessionForStepWithPolicies(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	newAgentProfileID string,
	startPolicy models.WorkflowProfileSessionStartPolicy,
	endPolicy models.WorkflowProfileSessionEndPolicy,
) (*models.TaskSession, error) {
	return s.switchSessionForStepWithPoliciesAndCandidate(
		ctx, taskID, currentSession, newAgentProfileID, startPolicy, endPolicy, nil,
	)
}

func (s *Service) switchSessionForStepWithPoliciesAndCandidate(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	newAgentProfileID string,
	startPolicy models.WorkflowProfileSessionStartPolicy,
	endPolicy models.WorkflowProfileSessionEndPolicy,
	validatedExisting *models.TaskSession,
) (*models.TaskSession, error) {
	return s.switchSessionForStepWithPoliciesAndCandidateAndRoute(
		ctx, taskID, currentSession, newAgentProfileID, startPolicy, endPolicy, validatedExisting, nil,
	)
}

func (s *Service) resolveWorkflowSessionSwitchExisting(
	ctx context.Context,
	taskID, newAgentProfileID string,
	currentSession *models.TaskSession,
	startPolicy models.WorkflowProfileSessionStartPolicy,
	validatedExisting *models.TaskSession,
) *models.TaskSession {
	if startPolicy != models.WorkflowProfileSessionStartPolicyReuse {
		return nil
	}
	if validatedExisting != nil {
		return validatedExisting
	}
	existing, err := s.findReusableSessionForProfile(ctx, taskID, newAgentProfileID, currentSession.ID)
	if err != nil {
		s.logger.Warn("failed to look up reusable session, falling through to create new",
			zap.String("task_id", taskID),
			zap.String("agent_profile_id", newAgentProfileID),
			zap.Error(err))
		return nil
	}
	return existing
}

func (s *Service) switchSessionForStepWithPoliciesAndCandidateAndRoute(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	newAgentProfileID string,
	startPolicy models.WorkflowProfileSessionStartPolicy,
	endPolicy models.WorkflowProfileSessionEndPolicy,
	validatedExisting *models.TaskSession,
	workflowRoute *models.WorkflowSessionRoute,
) (result *models.TaskSession, switchErr error) {
	startPolicy = models.NormalizeWorkflowProfileSessionStartPolicy(string(startPolicy))
	endPolicy = models.NormalizeWorkflowProfileSessionEndPolicy(string(endPolicy))
	s.logger.Info("switching session for workflow step agent profile change",
		zap.String("task_id", taskID),
		zap.String("current_session", currentSession.ID),
		zap.String("current_profile", currentSession.AgentProfileID),
		zap.String("new_profile", newAgentProfileID),
		zap.String("profile_session_start_policy", string(startPolicy)),
		zap.String("profile_session_end_policy", string(endPolicy)))
	existing := s.resolveWorkflowSessionSwitchExisting(
		ctx, taskID, newAgentProfileID, currentSession, startPolicy, validatedExisting,
	)
	targetSession := currentSession
	if existing != nil {
		targetSession = existing
	}

	// Validate managed-credential repository bindings before mutating either
	// session's ownership. Reusing or replacing the current session only to
	// discover at launch that a repository binding is irreparable would leave
	// the task stuck on a doomed session with no recovery path back to the one
	// that was still working.
	dbTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to get task for session switch preflight: %w", err)
	}
	if dbTask == nil {
		return nil, fmt.Errorf("task %s not found for session switch preflight", taskID)
	}
	if err := s.executor.PreflightManagedGitCredentials(
		ctx, dbTask.WorkspaceID, taskID, targetSession.ExecutorID, targetSession.ExecutorProfileID,
	); err != nil {
		return nil, err
	}

	// Signal to the frontend that the task is preparing a new agent. A
	// terminal task keeps its state; only an active task shows preparation.
	// The write is conditional so a completion committed during preflight is
	// never overwritten by the stale state read above.
	priorTaskState := dbTask.State
	schedulingWritten := false
	if !models.IsTerminalTaskState(priorTaskState) {
		updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
			ctx, taskID, v1.TaskStateScheduling, []v1.TaskState{priorTaskState},
		)
		if err != nil {
			s.logger.Warn("failed to set task SCHEDULING during agent switch",
				zap.String("task_id", taskID), zap.Error(err))
		} else {
			schedulingWritten = updated
		}
	}
	defer func() {
		if switchErr != nil && schedulingWritten {
			s.restoreTaskStateAfterWorkflowSwitchFailure(ctx, taskID, priorTaskState)
		}
	}()

	if existing != nil {
		var reused *models.TaskSession
		var err error
		if workflowRoute != nil {
			route := *workflowRoute
			route.DestinationID = existing.ID
			route.Phase = workflowSessionRoutePrepared
			if err := s.persistWorkflowSessionRoute(ctx, taskID, route); err != nil {
				return nil, err
			}
			reused, err = s.reuseSessionForStepWithEndPolicy(ctx, taskID, currentSession, existing, endPolicy, &route)
		} else {
			reused, err = s.reuseSessionForStepWithEndPolicy(ctx, taskID, currentSession, existing, endPolicy)
		}
		if err == nil {
			return reused, nil
		}
		if !errors.Is(err, errReusableSessionNoLongerActive) {
			return nil, err
		}
		if workflowRoute != nil && s.workflowStepGetter != nil {
			step, loadErr := s.workflowStepGetter.GetStep(ctx, workflowRoute.DestinationStepID)
			if loadErr != nil {
				return nil, loadErr
			}
			if err := s.checkRuleProfile(ctx, dbTask, step, false); err != nil {
				return nil, err
			}
		}
		s.logger.Info("reusable session became terminal before workflow promotion; creating fresh session",
			zap.String("task_id", taskID),
			zap.String("session_id", existing.ID),
			zap.String("agent_profile_id", newAgentProfileID))
	}

	return s.createNewSessionForStepWithEndPolicyAndRoute(
		ctx, taskID, currentSession, newAgentProfileID, endPolicy, workflowRoute,
	)
}

func (s *Service) restoreTaskStateAfterWorkflowSwitchFailure(ctx context.Context, taskID string, priorState v1.TaskState) {
	restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
		restoreCtx, taskID, priorState, []v1.TaskState{v1.TaskStateScheduling},
	)
	if err != nil {
		s.logger.Warn("failed to restore task state after workflow session switch",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if updated {
		s.publishTaskUpdatedByID(restoreCtx, taskID)
	}
}

// findReusableSessionForProfile returns the most-recently-updated
// *nonterminal* session on this task that uses the target profile (and is
// not the session being switched away from), or nil if none exists.
//
// Terminal sessions (COMPLETED, FAILED, CANCELLED) are always excluded —
// they are historical endpoints, not workflow-reusable. A prior incident
// showed why: reviving a COMPLETED session lazily resumed its persisted ACP
// conversation, which still contained the agent's earlier completion state.
// Seeing the task routed back to that step, the agent reasonably inferred
// its prior completion had been cancelled and moved the task backward,
// re-arming the same cycle on the next re-entry. Terminal-profile re-entry
// always goes through createNewSessionForStep instead, which gets a fresh
// ACP conversation and the canonical current task/workflow context.
func (s *Service) findReusableSessionForProfile(ctx context.Context, taskID, profileID, excludeSessionID string) (*models.TaskSession, error) {
	if profileID == "" {
		return nil, nil
	}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	return selectReusableWorkflowSession(sessions, profileID, excludeSessionID), nil
}

// transferQueuedSessionState keeps queue rows and their claimed attachment
// bindings aligned when workflow session ownership changes.
func (s *Service) transferQueuedSessionState(ctx context.Context, taskID, oldSessionID, newSessionID string) error {
	if s.messageQueue == nil {
		return nil
	}
	transferErr := s.messageQueue.TransferSessionWithDurableAttachmentPreparation(
		ctx,
		taskID,
		oldSessionID,
		newSessionID,
		func(admittedCtx context.Context, attachmentIDs []string) error {
			if len(attachmentIDs) == 0 {
				return nil
			}
			if !sessionAttachmentTransfererAvailable(s.sessionAttachmentTransferer) {
				return errSessionAttachmentTransferUnavailable
			}
			return s.sessionAttachmentTransferer.TransferSessionMessageAttachments(
				admittedCtx, taskID, oldSessionID, newSessionID, attachmentIDs,
			)
		},
		func(rollbackCtx context.Context, attachmentIDs []string) error {
			if len(attachmentIDs) == 0 {
				return nil
			}
			if !sessionAttachmentTransfererAvailable(s.sessionAttachmentTransferer) {
				return errSessionAttachmentTransferUnavailable
			}
			return s.sessionAttachmentTransferer.TransferSessionMessageAttachments(
				rollbackCtx, taskID, newSessionID, oldSessionID, attachmentIDs,
			)
		},
	)
	if transferErr != nil {
		return fmt.Errorf("transfer queued state: %w", transferErr)
	}
	s.publishQueueStatusEvent(ctx, oldSessionID)
	s.publishQueueStatusEvent(ctx, newSessionID)
	return nil
}

func (s *Service) reconcileSessionTransferCompensationsOnStartup(ctx context.Context) error {
	if s.messageQueue == nil || !s.messageQueue.SessionTransferCompensationPersistenceAvailable() {
		return nil
	}
	compensations, err := s.messageQueue.ListSessionTransferCompensations(ctx)
	if err != nil {
		return fmt.Errorf("list session transfer compensations: %w", err)
	}
	if sessionTransferCompensationsNeedAttachmentTransfer(compensations) &&
		!sessionAttachmentTransfererAvailable(s.sessionAttachmentTransferer) {
		return errors.New("reconcile session transfer compensations: attachment transfer service is unavailable")
	}
	for _, compensation := range compensations {
		if err := s.reconcileSessionTransferCompensation(ctx, compensation); err != nil {
			return err
		}
	}

	return nil
}

func sessionTransferCompensationsNeedAttachmentTransfer(
	compensations []messagequeue.SessionTransferCompensation,
) bool {
	for _, compensation := range compensations {
		if len(compensation.AttachmentIDs) > 0 {
			return true
		}
	}
	return false
}

func (s *Service) reconcileSessionTransferCompensation(
	ctx context.Context,
	compensation messagequeue.SessionTransferCompensation,
) (resultErr error) {
	ownerID, err := s.messageQueue.ClaimSessionTransferCompensationRecovery(ctx, compensation)
	if err != nil {
		return fmt.Errorf("claim session transfer compensation recovery: %w", err)
	}
	transferCtx, cancelTransfer := context.WithCancel(ctx)
	defer cancelTransfer()
	operationCtx, stopLeaseRenewal := s.messageQueue.MaintainSessionTransferCompensationLeaseWithCancel(
		transferCtx, compensation, ownerID, cancelTransfer,
	)
	stopped := false
	defer func() {
		if stopped {
			return
		}
		if leaseErr := stopLeaseRenewal(); leaseErr != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("session transfer lease lost: %w", leaseErr))
		}
	}()
	targetSessionID, err := s.sessionTransferCompensationTarget(operationCtx, compensation)
	if err != nil {
		return err
	}
	fromSessionID, toSessionID := compensation.FromSessionID, compensation.ToSessionID
	if targetSessionID == compensation.FromSessionID {
		fromSessionID, toSessionID = compensation.ToSessionID, compensation.FromSessionID
	}
	var transferErr error
	if len(compensation.AttachmentIDs) > 0 {
		transferErr = s.sessionAttachmentTransferer.TransferSessionMessageAttachments(
			operationCtx,
			compensation.TaskID,
			fromSessionID,
			toSessionID,
			compensation.AttachmentIDs,
		)
	}
	leaseErr := stopLeaseRenewal()
	stopped = true
	if transferErr != nil {
		transferErr = fmt.Errorf("reconcile session transfer attachments: %w", transferErr)
		if leaseErr != nil {
			return errors.Join(transferErr, fmt.Errorf("session transfer lease lost: %w", leaseErr))
		}
		return transferErr
	}
	if leaseErr != nil {
		return fmt.Errorf("session transfer lease lost: %w", leaseErr)
	}
	if err := s.messageQueue.DeleteClaimedSessionTransferCompensation(
		context.WithoutCancel(ctx),
		compensation,
		ownerID,
	); err != nil {
		return fmt.Errorf("delete session transfer compensation: %w", err)
	}
	return nil
}

func (s *Service) pendingDispatchTransferCompensationTarget(
	ctx context.Context,
	compensation messagequeue.SessionTransferCompensation,
) (string, bool, error) {
	entryIDs := make(map[string]struct{}, len(compensation.EntryIDs))
	for _, entryID := range compensation.EntryIDs {
		entryIDs[entryID] = struct{}{}
	}
	dispatches, err := s.messageQueue.ListPendingQueueDispatches(ctx)
	if err != nil {
		return "", false, fmt.Errorf("list compensated queue dispatches: %w", err)
	}
	for _, dispatch := range dispatches {
		if _, ok := entryIDs[dispatch.Message.ID]; !ok {
			continue
		}
		sessionID := dispatch.Message.SessionID
		if sessionID != compensation.FromSessionID && sessionID != compensation.ToSessionID {
			return "", false, fmt.Errorf(
				"compensated queue dispatch %s belongs to unexpected session %s",
				dispatch.Message.ID,
				sessionID,
			)
		}
		return sessionID, true, nil
	}
	return "", false, nil
}

func (s *Service) sessionTransferCompensationTarget(
	ctx context.Context,
	compensation messagequeue.SessionTransferCompensation,
) (string, error) {
	for _, entryID := range compensation.EntryIDs {
		entry, err := s.messageQueue.FindEntryByID(ctx, entryID)
		if err == nil {
			if entry.SessionID != compensation.FromSessionID && entry.SessionID != compensation.ToSessionID {
				return "", fmt.Errorf(
					"compensated queue entry %s belongs to unexpected session %s",
					entryID,
					entry.SessionID,
				)
			}
			return entry.SessionID, nil
		}
		if !errors.Is(err, messagequeue.ErrEntryNotFound) {
			return "", fmt.Errorf("locate compensated queue entry %s: %w", entryID, err)
		}
	}
	if sessionID, found, err := s.pendingDispatchTransferCompensationTarget(
		ctx, compensation,
	); err != nil {
		return "", err
	} else if found {
		return sessionID, nil
	}
	for _, locator := range compensation.CleanupLocators {
		cleanup, err := s.messageQueue.GetAttachmentCleanup(
			ctx, locator.SessionID, locator.EntryID, locator.OperationID,
		)
		if err != nil {
			return "", fmt.Errorf("locate compensated attachment cleanup %s: %w", locator.EntryID, err)
		}
		if cleanup == nil {
			continue
		}
		currentSessionID := cleanup.CurrentSessionID
		if currentSessionID == "" {
			currentSessionID = cleanup.SessionID
		}
		if currentSessionID != compensation.FromSessionID && currentSessionID != compensation.ToSessionID {
			return "", fmt.Errorf(
				"compensated attachment cleanup %s belongs to unexpected session %s",
				locator.EntryID,
				currentSessionID,
			)
		}
		return currentSessionID, nil
	}
	return compensation.ToSessionID, nil
}

func (s *Service) reuseSessionForStepWithEndPolicy(
	ctx context.Context,
	taskID string,
	currentSession, existing *models.TaskSession,
	endPolicy models.WorkflowProfileSessionEndPolicy,
	routes ...*models.WorkflowSessionRoute,
) (*models.TaskSession, error) {
	endPolicy = models.NormalizeWorkflowProfileSessionEndPolicy(string(endPolicy))
	s.logger.Info("reusing existing session for profile",
		zap.String("task_id", taskID),
		zap.String("current_session", currentSession.ID),
		zap.String("reused_session", existing.ID),
		zap.String("reused_profile", existing.AgentProfileID),
		zap.String("reused_state", string(existing.State)))

	var promoted bool
	var err error
	var route *models.WorkflowSessionRoute
	if len(routes) > 0 {
		route = routes[0]
	}
	if route != nil {
		promoted, err = s.promoteWorkflowSessionRoute(ctx, taskID, existing, route)
	} else {
		promoted, err = s.setNonterminalSessionPrimary(ctx, existing.ID)
	}
	if err != nil {
		return nil, fmt.Errorf("conditional primary promotion: %w", err)
	}
	if !promoted {
		return nil, errReusableSessionNoLongerActive
	}
	if route == nil {
		if task, taskErr := s.repo.GetTask(ctx, taskID); taskErr != nil {
			s.logger.Warn("failed to load task after promoting reused session",
				zap.String("task_id", taskID), zap.Error(taskErr))
		} else if task != nil {
			s.publishTaskUpdated(ctx, task)
		}
	}

	// Parking can fail while persisting stop ownership. Do it before queue
	// transfer so that failure leaves both source and destination queues under
	// their original owners and needs no destructive reverse transfer.
	if endPolicy == models.WorkflowProfileSessionEndPolicyPark {
		if err := s.parkAndTransferReusedWorkflowSession(ctx, taskID, currentSession, existing.ID); err != nil {
			return nil, err
		}
		return existing, nil
	}
	s.tagSessionAsWorkflowSwitchedForSnapshot(ctx, existing)

	if err := s.transferWorkflowProfileSwitchQueue(ctx, currentSession.ID, existing.ID); err != nil {
		transferErr := fmt.Errorf("transfer queued state to reused session: %w", err)
		if restoreErr := s.restoreWorkflowProfileSwitchSourcePrimary(ctx, currentSession); restoreErr != nil {
			return nil, errors.Join(transferErr, restoreErr)
		}
		return nil, transferErr
	}
	if _, err := s.finishWorkflowProfileSwitchSource(ctx, taskID, currentSession, endPolicy); err != nil {
		return nil, err
	}
	return existing, nil
}
func (s *Service) parkAndTransferReusedWorkflowSession(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	destinationSessionID string,
) error {
	parked, err := s.finishWorkflowProfileSwitchSource(
		ctx,
		taskID,
		currentSession,
		models.WorkflowProfileSessionEndPolicyPark,
	)
	if err != nil {
		if parked || !currentSession.IsPrimary {
			return err
		}
		if restoreErr := s.restoreWorkflowProfileSwitchSourcePrimary(ctx, currentSession); restoreErr != nil {
			return errors.Join(err, restoreErr)
		}
		return err
	}
	if err := s.transferWorkflowProfileSwitchQueue(ctx, currentSession.ID, destinationSessionID); err == nil {
		return nil
	} else {
		transferErr := fmt.Errorf("transfer queued state to reused session: %w", err)
		if restoreErr := s.restoreWorkflowProfileSwitchSourcePrimary(ctx, currentSession); restoreErr != nil {
			return errors.Join(transferErr, restoreErr)
		}
		return transferErr
	}
}

// setNonterminalSessionPrimary promotes a workflow-reused session only when
// its persisted state is still nonterminal.
func (s *Service) setNonterminalSessionPrimary(ctx context.Context, sessionID string) (bool, error) {
	return s.repo.SetSessionPrimaryIfNonterminal(ctx, sessionID)
}

// createNewSessionForStep is the original switch-and-create-fresh-session path,
// used when there is no existing session for the target profile.
func (s *Service) createNewSessionForStep(ctx context.Context, taskID string, currentSession *models.TaskSession, newAgentProfileID string) (*models.TaskSession, error) {
	return s.createNewSessionForStepWithEndPolicy(
		ctx,
		taskID,
		currentSession,
		newAgentProfileID,
		models.WorkflowProfileSessionEndPolicyComplete,
	)
}

func (s *Service) createNewSessionForStepWithEndPolicy(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	newAgentProfileID string,
	endPolicy models.WorkflowProfileSessionEndPolicy,
) (*models.TaskSession, error) {
	return s.createNewSessionForStepWithEndPolicyAndRoute(ctx, taskID, currentSession, newAgentProfileID, endPolicy, nil)
}

func (s *Service) createNewSessionForStepWithEndPolicyAndRoute(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	newAgentProfileID string,
	endPolicy models.WorkflowProfileSessionEndPolicy,
	workflowRoute *models.WorkflowSessionRoute,
) (*models.TaskSession, error) {
	endPolicy = models.NormalizeWorkflowProfileSessionEndPolicy(string(endPolicy))
	// Prepare the new session BEFORE touching the old one.
	// If any step below fails, the old session remains active and the task stays recoverable.
	newSession, err := s.prepareWorkflowReplacementSession(ctx, taskID, currentSession, newAgentProfileID, workflowRoute)
	if err != nil {
		return nil, err
	}

	// Promote the new session to primary so it's loaded when navigating back to this task.
	// Use SetPrimarySession (not repo.SetSessionPrimary) to broadcast a task.updated WS
	// event — the frontend reads primarySessionId from the task to render the star icon.
	if workflowRoute != nil {
		promoted, promoteErr := s.promoteWorkflowSessionRoute(ctx, taskID, newSession, workflowRoute)
		if promoteErr != nil {
			return nil, fmt.Errorf("failed to promote new workflow session: %w", promoteErr)
		}
		if !promoted {
			return nil, errReusableSessionNoLongerActive
		}
	} else if err := s.SetPrimarySession(ctx, newSession.ID); err != nil {
		return nil, fmt.Errorf("failed to promote new workflow session: %w", err)
	}

	// Parking can still fail while recording stop ownership. Complete it before
	// moving queue state so rollback never has to reverse a whole destination.
	if endPolicy == models.WorkflowProfileSessionEndPolicyPark {
		parked, err := s.finishWorkflowProfileSwitchSource(ctx, taskID, currentSession, endPolicy)
		if err != nil {
			if parked {
				return nil, err
			}
			return nil, s.rollbackNewWorkflowProfileSwitch(ctx, taskID, currentSession, newSession, err)
		}
		if err := s.transferWorkflowProfileSwitchQueue(ctx, currentSession.ID, newSession.ID); err != nil {
			return nil, s.rollbackNewWorkflowProfileSwitch(ctx, taskID, currentSession, newSession, err)
		}
		return newSession, nil
	}

	if err := s.transferWorkflowProfileSwitchQueue(ctx, currentSession.ID, newSession.ID); err != nil {
		return nil, s.rollbackNewWorkflowProfileSwitch(ctx, taskID, currentSession, newSession, err)
	}
	if _, err := s.finishWorkflowProfileSwitchSource(ctx, taskID, currentSession, endPolicy); err != nil {
		return nil, err
	}
	return newSession, nil
}

func (s *Service) prepareWorkflowReplacementSession(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	newAgentProfileID string,
	workflowRoute *models.WorkflowSessionRoute,
) (*models.TaskSession, error) {
	if workflowRoute != nil {
		if err := s.workflowRouteMutationAllowed(ctx, taskID); err != nil {
			return nil, err
		}
	}
	task, err := s.scheduler.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to get task for session switch: %w", err)
	}
	if task == nil {
		return nil, fmt.Errorf("task %s not found for session switch", taskID)
	}
	dbTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to get db task for session switch: %w", err)
	}
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, newAgentProfileID); err != nil {
			return nil, fmt.Errorf("failed to validate workflow replacement profile: %w", err)
		}
	}

	// Create a new session with the new agent profile.
	// Reuse the same executor profile from the current session.
	var sessionID string
	if workflowRoute != nil {
		sessionID, err = s.executor.PrepareSessionForExistingEnvironmentWithWorkflowRoute(ctx, task, newAgentProfileID, currentSession.ExecutorID, currentSession.ExecutorProfileID, dbTask.WorkflowStepID, currentSession.TaskEnvironmentID, workflowRoute)
	} else {
		sessionID, err = s.executor.PrepareSessionForExistingEnvironment(ctx, task, newAgentProfileID, currentSession.ExecutorID, currentSession.ExecutorProfileID, dbTask.WorkflowStepID, currentSession.TaskEnvironmentID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to prepare new session: %w", err)
	}
	newSession, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get new session: %w", err)
	}
	launchProfileID, err := s.resolveDynamicLaunchExecution(ctx, newSession, newAgentProfileID, true)
	if err != nil {
		resolutionErr := fmt.Errorf("failed to resolve workflow replacement profile: %w", err)
		if deleteErr := s.deleteSessionAndPublishRemoval(ctx, taskID, sessionID); deleteErr != nil {
			s.logger.Warn("failed to delete workflow replacement after profile resolution failure",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(deleteErr))
			if terminalErr := s.repo.UpdateTaskSessionState(ctx, sessionID, models.TaskSessionStateFailed, resolutionErr.Error()); terminalErr != nil {
				s.logger.Warn("failed to terminalize workflow replacement after delete failure",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.Error(terminalErr))
			} else {
				s.releaseCeilingReservation(sessionID)
			}
		}
		return nil, resolutionErr
	}
	if _, err := s.executor.LaunchPreparedSession(ctx, task, sessionID, executor.LaunchOptions{
		AgentProfileID: launchProfileID,
		ExecutorID:     currentSession.ExecutorID,
		WorkflowStepID: dbTask.WorkflowStepID,
		StartAgent:     false,
	}); err != nil {
		settleErr := s.settleWorkflowReplacementAttachFailure(
			ctx, taskID, currentSession.ID, newSession, err,
		)
		return nil, errors.Join(
			fmt.Errorf("failed to attach workflow replacement workspace: %w", err),
			settleErr,
		)
	}

	newSession, err = s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get new session: %w", err)
	}

	return newSession, nil
}

func (s *Service) transferWorkflowProfileSwitchQueue(ctx context.Context, fromSessionID, toSessionID string) error {
	if s.messageQueue == nil {
		return nil
	}
	from, err := s.repo.GetTaskSession(ctx, fromSessionID)
	if err != nil {
		return fmt.Errorf("load source queue session: %w", err)
	}
	if from == nil {
		return fmt.Errorf("load source queue session %q: not found", fromSessionID)
	}
	if err := s.transferQueuedSessionState(ctx, from.TaskID, fromSessionID, toSessionID); err != nil {
		return fmt.Errorf("transfer queue to new workflow session: %w", err)
	}
	return nil
}

func (s *Service) rollbackNewWorkflowProfileSwitch(
	ctx context.Context,
	taskID string,
	source, destination *models.TaskSession,
	cause error,
) error {
	if err := s.restoreWorkflowProfileSwitchSourcePrimary(ctx, source); err != nil {
		return errors.Join(cause, err)
	}
	queueEmpty, inspectErr := s.workflowDestinationQueueEmpty(ctx, destination)
	if inspectErr != nil {
		retainErr := s.retainFailedWorkflowDestination(ctx, taskID, destination, inspectErr)
		return errors.Join(cause, inspectErr, retainErr)
	}
	if !queueEmpty {
		if err := s.retainFailedWorkflowDestination(ctx, taskID, destination, cause); err != nil {
			return errors.Join(cause, err)
		}
		return cause
	}
	if s.agentManager != nil {
		if err := s.agentManager.CleanupStaleExecutionBySessionID(ctx, destination.ID); err != nil {
			cleanupErr := fmt.Errorf("clean up failed workflow destination runtime: %w", err)
			if terminalErr := s.repo.UpdateTaskSessionState(
				ctx, destination.ID, models.TaskSessionStateFailed, cleanupErr.Error(),
			); terminalErr != nil {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("terminalize failed workflow destination: %w", terminalErr))
			} else {
				s.releaseCeilingReservation(destination.ID)
			}
			return errors.Join(cause, cleanupErr)
		}
	}
	if err := s.deleteSessionAndCleanAttachments(ctx, destination); err != nil {
		deleteErr := fmt.Errorf("delete failed workflow destination: %w", err)
		if terminalErr := s.repo.UpdateTaskSessionState(
			ctx, destination.ID, models.TaskSessionStateFailed, deleteErr.Error(),
		); terminalErr != nil {
			deleteErr = errors.Join(deleteErr, fmt.Errorf("terminalize failed workflow destination: %w", terminalErr))
		} else {
			s.releaseCeilingReservation(destination.ID)
		}
		return errors.Join(cause, deleteErr)
	}
	s.logger.Warn("rolled back workflow profile switch after queue transfer failure",
		zap.String("task_id", taskID),
		zap.String("source_session_id", source.ID),
		zap.String("destination_session_id", destination.ID),
		zap.Error(cause))
	return cause
}

func (s *Service) workflowDestinationQueueEmpty(
	ctx context.Context,
	destination *models.TaskSession,
) (bool, error) {
	if s.messageQueue == nil {
		return true, nil
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID:               destination.TaskID,
		SessionID:            destination.ID,
		SessionIncarnationID: destination.QueueIncarnationID,
	}
	if identity.SessionIncarnationID == "" {
		var err error
		identity, err = s.messageQueue.ResolveSessionIdentity(ctx, destination.TaskID, destination.ID)
		if err != nil {
			return false, fmt.Errorf("resolve failed workflow destination queue: %w", err)
		}
	}
	entries, pendingMove, err := s.messageQueue.SnapshotSessionForIdentity(ctx, identity)
	if err != nil {
		return false, fmt.Errorf("inspect failed workflow destination queue: %w", err)
	}
	return len(entries) == 0 && pendingMove == nil, nil
}

func (s *Service) retainFailedWorkflowDestination(
	ctx context.Context,
	taskID string,
	destination *models.TaskSession,
	cause error,
) error {
	if err := s.repo.UpdateTaskSessionState(
		ctx, destination.ID, models.TaskSessionStateFailed, cause.Error(),
	); err != nil {
		return fmt.Errorf("terminalize retained workflow destination: %w", err)
	}
	s.releaseCeilingReservation(destination.ID)
	s.logger.Warn("retained failed workflow destination for durable recovery",
		zap.String("task_id", taskID),
		zap.String("session_id", destination.ID),
		zap.Error(cause))
	return nil
}

func (s *Service) finishWorkflowProfileSwitchSource(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	endPolicy models.WorkflowProfileSessionEndPolicy,
) (bool, error) {
	if endPolicy == models.WorkflowProfileSessionEndPolicyPark {
		return s.parkSessionForProfileSwitch(ctx, taskID, session)
	}
	s.completeAndStopSession(ctx, taskID, session)
	return true, nil
}

func (s *Service) restoreWorkflowProfileSwitchSourcePrimary(ctx context.Context, session *models.TaskSession) error {
	if err := s.SetPrimarySession(ctx, session.ID); err != nil {
		s.logger.Warn("failed to restore source session after profile switch failure",
			zap.String("session_id", session.ID),
			zap.Error(err))
		return fmt.Errorf("restore source session primary: %w", err)
	}
	return nil
}

// completeAndStopSession stops the agent for a session and marks it COMPLETED.
// Used by both the reuse path and the create-new path to terminate the
// previous session in a uniform way. The state transition is the only session
// row write here: SetPrimarySession already cleared the old primary flag, and
// writing the caller's stale full row could resurrect a concurrently stopped
// session.
func (s *Service) completeAndStopSession(ctx context.Context, taskID string, session *models.TaskSession) {
	// Flip state to COMPLETED *before* stopping the agent. StopAgent fires an
	// agent.completed event, and handleAgentCompleted's terminal-state guard
	// only short-circuits when the session is already in a terminal state. If
	// we stopped first, the event would fire while state is still RUNNING (or
	// WAITING_FOR_INPUT for the deferred-move flow), the guard would miss it,
	// and processOnTurnCompleteViaEngine would evaluate the *new* (already
	// transitioned) step's on_turn_complete — re-firing the very transition we
	// just performed and ping-ponging the task between steps.
	s.updateTaskSessionState(ctx, taskID, session.ID, models.TaskSessionStateCompleted, "", false)

	if execID, err := s.agentManager.GetExecutionIDForSession(ctx, session.ID); err == nil && execID != "" {
		if stopErr := s.agentManager.StopAgent(ctx, execID, false); stopErr != nil {
			s.logger.Warn("failed to stop agent for session switch",
				zap.String("session_id", session.ID),
				zap.Error(stopErr))
		} else {
			s.settleBackgroundWork(ctx, session.ID, execID)
		}
	}
}

// prepareWorkflowStepSession resolves the session that must execute a workflow
// step before any on_enter action runs. Steps without an effective profile keep
// the current session. Profile changes delegate to the existing reuse/create
// lifecycle helpers regardless of the source session transport.
func (s *Service) prepareWorkflowStepSession(
	ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	sourceStep *wfmodels.WorkflowStep, entryIDs ...int64,
) (*models.TaskSession, bool, error) {
	if session == nil {
		return nil, false, fmt.Errorf("workflow step session is nil")
	}
	if step == nil {
		return nil, false, fmt.Errorf("workflow step is nil")
	}
	ctx = withWorkflowMetaCache(ctx)
	if session.IsAdHoc() {
		managed, err := s.workflowSessionForTrigger(ctx, taskID, sourceStep)
		if err != nil {
			return nil, false, err
		}
		if managed == nil {
			return nil, false, fmt.Errorf("no managed conversation available for step %s", step.ID)
		}
		session = managed
	}
	if step.SessionTarget != nil {
		return s.prepareExplicitWorkflowSession(ctx, taskID, session, step, sourceStep, entryIDs...)
	}
	task, err := s.loadTaskForWorkflowProfile(ctx, taskID)
	if err != nil {
		return nil, false, err
	}
	effectiveProfile, err := s.resolveWorkflowStepProfileForTask(ctx, task, step)
	if err != nil {
		return nil, false, err
	}
	startPolicy := s.resolveStepProfileSessionStartPolicy(step)
	profileRoute := workflowProfileSessionRoute(
		taskID,
		session,
		step,
		effectiveProfile,
		s.workflowEntryIdentity(ctx, taskID, entryIDs...),
		startPolicy,
	)
	if shouldKeepCurrentWorkflowStepSession(effectiveProfile, session.AgentProfileID, startPolicy) {
		requiresFreshSession, err := s.workflowEntryRequiresFreshExactModelSession(ctx, session, step, sourceStep, effectiveProfile)
		if err != nil {
			return nil, false, err
		}
		if err := s.checkRuleProfile(ctx, task, step, !requiresFreshSession); err != nil {
			return nil, false, err
		}
		if requiresFreshSession {
			if sourceStep == nil {
				return nil, false, fmt.Errorf("workflow profile switch source step is unavailable")
			}
			endPolicy := s.resolveStepProfileSessionEndPolicy(sourceStep)
			return s.replaceExactModelWorkflowStepSession(ctx, taskID, session, step, effectiveProfile, endPolicy, profileRoute, entryIDs...)
		}
		return s.keepCurrentWorkflowStepSession(ctx, taskID, session, step, profileRoute, entryIDs...)
	}
	if sourceStep == nil {
		return nil, false, fmt.Errorf("workflow profile switch source step is unavailable")
	}
	startPolicy, validatedExisting, err := s.exactModelWorkflowStartPolicy(ctx, taskID, session.ID, step, sourceStep, effectiveProfile, startPolicy)
	if err != nil {
		return nil, false, err
	}
	if err := s.checkRuleProfile(ctx, task, step, validatedExisting != nil); err != nil {
		return nil, false, err
	}
	endPolicy := s.resolveStepProfileSessionEndPolicy(sourceStep)
	if s.hasAgentRules(task, step) {
		initial, _ := models.LoadWorkflowInitialAgent(task.Metadata)
		s.logger.Debug("workflow rule profile switch", zap.String("task_id", taskID), zap.String("initial_agent", initial.AgentName), zap.String("new_profile", effectiveProfile))
	}
	newSession, err := s.switchSessionForStepWithPoliciesAndCandidateAndRoute(ctx, taskID, session, effectiveProfile, startPolicy, endPolicy, validatedExisting, profileRoute)
	if err != nil {
		return nil, false, err
	}
	if err := s.recordWorkflowSourceBinding(ctx, taskID, step, newSession, entryIDs...); err != nil {
		return nil, false, err
	}
	return newSession, true, nil
}

// replaceExactModelWorkflowStepSession creates a clean session for a step whose
// profile matches the current session but whose persisted runtime model drifted
// from the profile's configured model. It shares the switch path's source
// binding semantics so entry routing observes one uniform hand-off.
func (s *Service) replaceExactModelWorkflowStepSession(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	profileID string,
	endPolicy models.WorkflowProfileSessionEndPolicy,
	workflowRoute *models.WorkflowSessionRoute,
	entryIDs ...int64,
) (*models.TaskSession, bool, error) {
	newSession, err := s.createNewSessionForStepWithEndPolicyAndRoute(ctx, taskID, session, profileID, endPolicy, workflowRoute)
	if err != nil {
		return nil, false, err
	}
	if err := s.recordWorkflowSourceBinding(ctx, taskID, step, newSession, entryIDs...); err != nil {
		return nil, false, err
	}
	return newSession, true, nil
}

func (s *Service) exactModelWorkflowStartPolicy(
	ctx context.Context,
	taskID, currentSessionID string,
	step, sourceStep *wfmodels.WorkflowStep,
	profileID string,
	startPolicy models.WorkflowProfileSessionStartPolicy,
) (models.WorkflowProfileSessionStartPolicy, *models.TaskSession, error) {
	if startPolicy != models.WorkflowProfileSessionStartPolicyReuse {
		return startPolicy, nil, nil
	}
	existing, err := s.findReusableSessionForProfile(ctx, taskID, profileID, currentSessionID)
	if err != nil {
		s.logger.Warn("failed to inspect reusable session for exact model identity",
			zap.String("task_id", taskID),
			zap.String("agent_profile_id", profileID),
			zap.Error(err))
		return startPolicy, nil, fmt.Errorf("find reusable session for exact model identity: %w", err)
	}
	if existing == nil {
		// The lookup above is the validated candidate decision. Do not return
		// reuse with a nil candidate, because the switch path would perform a
		// second lookup against a potentially changed session set.
		return models.WorkflowProfileSessionStartPolicyNew, nil, nil
	}
	requiresFreshSession, err := s.workflowEntryRequiresFreshExactModelSession(ctx, existing, step, sourceStep, profileID)
	if err != nil {
		return startPolicy, nil, err
	}
	if requiresFreshSession {
		return models.WorkflowProfileSessionStartPolicyNew, nil, nil
	}
	return startPolicy, existing, nil
}

// workflowEntryRequiresFreshExactModelSession prevents a workflow lane from
// resuming a parked session whose persisted provider model disagrees with the
// profile's configured model policy. Explicit session overrides remain valid
// within a lane; this boundary applies only while entering a different workflow
// step. Only profiles with exactness explicitly enabled require a fresh session
// when the persisted effective model is unknown or different.
func (s *Service) workflowEntryRequiresFreshExactModelSession(
	ctx context.Context,
	session *models.TaskSession,
	step, sourceStep *wfmodels.WorkflowStep,
	profileID string,
) (bool, error) {
	if session == nil || step == nil || sourceStep == nil || sourceStep.ID == step.ID || profileID == "" {
		return false, nil
	}
	drifted, err := s.sessionHasUnauthorizedExactModelDrift(ctx, session, profileID)
	if err != nil || !drifted {
		return drifted, err
	}
	profile, err := s.agentManager.ResolveAgentProfile(ctx, profileID)
	if err != nil {
		return false, fmt.Errorf("resolve exact workflow profile %q: %w", profileID, err)
	}
	effective, _ := models.LoadEffectiveSessionRuntimeConfig(session)
	s.logger.Info("creating fresh workflow session for exact model identity",
		zap.String("session_id", session.ID),
		zap.String("profile_id", profileID),
		zap.String("source_step_id", sourceStep.ID),
		zap.String("target_step_id", step.ID),
		zap.String("configured_model", profile.Model),
		zap.String("persisted_model", effective.Model))
	return true, nil
}

func (s *Service) sessionHasUnauthorizedExactModelDrift(
	ctx context.Context,
	session *models.TaskSession,
	profileID string,
) (bool, error) {
	if session == nil || profileID == "" {
		return false, nil
	}
	profile, err := s.agentManager.ResolveAgentProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, agentruntime.ErrVirtualProfile) {
			return false, nil
		}
		return false, fmt.Errorf("resolve exact workflow profile %q: %w", profileID, err)
	}
	if profile == nil {
		return false, fmt.Errorf("resolve exact workflow profile %q: profile is unavailable", profileID)
	}
	if !profile.RequireExactModel || profile.Model == "" {
		return false, nil
	}
	effective, ok := models.LoadEffectiveSessionRuntimeConfig(session)
	if !ok || effective.Model == "" {
		return true, nil
	}
	return effective.Model != profile.Model, nil
}

func (s *Service) keepCurrentWorkflowStepSession(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	workflowRoute *models.WorkflowSessionRoute,
	entryIDs ...int64,
) (*models.TaskSession, bool, error) {
	s.tagSessionAsWorkflowSwitchedForSnapshot(ctx, session)
	if err := s.assignKeptWorkflowStepSession(ctx, taskID, session, step, workflowRoute); err != nil {
		return nil, false, err
	}
	if err := s.recordWorkflowSourceBinding(ctx, taskID, step, session, entryIDs...); err != nil {
		return nil, false, err
	}
	return session, false, nil
}

func (s *Service) promoteKeptWorkflowStepSession(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	workflowRoute *models.WorkflowSessionRoute,
	keepPrimary bool,
) error {
	preparedRoute := *workflowRoute
	preparedRoute.DestinationID = session.ID
	preparedRoute.Phase = workflowSessionRoutePrepared
	if err := s.persistWorkflowSessionRoute(ctx, taskID, preparedRoute); err != nil {
		return err
	}
	promoted, err := s.commitWorkflowSessionDestination(ctx, taskID, session, &preparedRoute, keepPrimary)
	if err != nil {
		return err
	}
	if !promoted {
		return errReusableSessionNoLongerActive
	}
	return nil
}

func (s *Service) preflightWorkflowStepCredentials(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	targetStep *wfmodels.WorkflowStep,
) error {
	return s.preflightWorkflowStepCredentialsWithCandidate(ctx, taskID, nil, currentSession, targetStep)
}

func (s *Service) preflightWorkflowStepCredentialsWithCandidate(
	ctx context.Context,
	taskID string,
	candidate *models.Task,
	currentSession *models.TaskSession,
	targetStep *wfmodels.WorkflowStep,
) error {
	if targetStep == nil {
		return nil
	}
	if candidate == nil && targetStep.SessionTarget == nil {
		task, err := s.loadTaskForWorkflowProfile(ctx, taskID)
		if err != nil {
			return err
		}
		candidate = task
	}
	if currentSession == nil {
		return s.checkRuleProfile(ctx, candidate, targetStep, false)
	}
	ctx = withWorkflowMetaCache(ctx)
	if targetStep.SessionTarget != nil {
		return s.preflightExplicitWorkflowStepCredentials(ctx, taskID, candidate, currentSession, targetStep)
	}
	effectiveProfile, err := s.resolveWorkflowMovePreflightProfile(ctx, taskID, candidate, targetStep)
	if err != nil {
		return err
	}
	return s.preflightFixedWorkflowStepCredentials(ctx, taskID, candidate, currentSession, targetStep, effectiveProfile)
}

func (s *Service) preflightExplicitWorkflowStepCredentials(
	ctx context.Context,
	taskID string,
	candidate *models.Task,
	currentSession *models.TaskSession,
	targetStep *wfmodels.WorkflowStep,
) error {
	var resolution workflowSessionTargetResolution
	var err error
	if candidate != nil {
		resolution, err = s.resolveWorkflowSessionTargetWithTask(ctx, taskID, targetStep, candidate)
	} else {
		resolution, err = s.resolveWorkflowSessionTarget(ctx, taskID, targetStep)
	}
	if err != nil {
		return err
	}
	startPolicy := s.resolveStepProfileSessionStartPolicy(targetStep)
	targetSession := currentSession
	if startPolicy == models.WorkflowProfileSessionStartPolicyReuse && resolution.session != nil {
		targetSession = resolution.session
		if targetSession.ID == currentSession.ID {
			return nil
		}
	}
	task, err := s.preflightTaskProjection(ctx, taskID, candidate)
	if err != nil {
		return fmt.Errorf("get task for explicit credential preflight: %w", err)
	}
	if err := s.preflightDestinationExecutorAdmission(ctx, task, targetSession); err != nil {
		return err
	}
	return s.executor.PreflightManagedGitCredentials(
		ctx, task.WorkspaceID, taskID, targetSession.ExecutorID, targetSession.ExecutorProfileID,
	)
}

func (s *Service) preflightFixedWorkflowStepCredentials(
	ctx context.Context,
	taskID string,
	candidate *models.Task,
	currentSession *models.TaskSession,
	targetStep *wfmodels.WorkflowStep,
	effectiveProfile string,
) error {
	startPolicy := s.resolveStepProfileSessionStartPolicy(targetStep)
	if shouldKeepCurrentWorkflowStepSession(effectiveProfile, currentSession.AgentProfileID, startPolicy) {
		if effectiveProfile == "" || startPolicy != models.WorkflowProfileSessionStartPolicyReuse {
			return nil
		}
		drifted, err := s.sessionHasUnauthorizedExactModelDrift(ctx, currentSession, effectiveProfile)
		if err != nil {
			return err
		}
		if !drifted {
			return s.checkRuleProfile(ctx, candidate, targetStep, true)
		}
	}
	targetSession := currentSession
	if startPolicy == models.WorkflowProfileSessionStartPolicyReuse {
		existing, err := s.findReusableSessionForProfile(ctx, taskID, effectiveProfile, currentSession.ID)
		if err != nil {
			return fmt.Errorf("find reusable session for credential preflight: %w", err)
		}
		if existing != nil && s.hasAgentRules(candidate, targetStep) {
			drifted, driftErr := s.sessionHasUnauthorizedExactModelDrift(ctx, existing, effectiveProfile)
			if driftErr != nil {
				return driftErr
			}
			if drifted {
				existing = nil
			}
		}
		if existing != nil {
			targetSession = existing
		}
	}
	if err := s.checkRuleProfile(ctx, candidate, targetStep, targetSession != currentSession); err != nil {
		return err
	}
	task, err := s.preflightTaskProjection(ctx, taskID, candidate)
	if err != nil {
		return fmt.Errorf("get task for credential preflight: %w", err)
	}
	if err := s.preflightDestinationExecutorAdmission(ctx, task, targetSession); err != nil {
		return err
	}
	return s.executor.PreflightManagedGitCredentials(
		ctx, task.WorkspaceID, taskID, targetSession.ExecutorID, targetSession.ExecutorProfileID,
	)
}

func (s *Service) preflightDestinationExecutorAdmission(
	ctx context.Context,
	task *models.Task,
	targetSession *models.TaskSession,
) error {
	if task == nil || targetSession == nil {
		return nil
	}
	err := s.executor.PreflightSessionExecutorAdmission(
		ctx,
		task.ToAPI(),
		targetSession.ExecutorID,
		targetSession.ExecutorProfileID,
		targetSession.TaskEnvironmentID,
	)
	if err == nil {
		return nil
	}
	if errors.Is(err, repoerrors.ErrExecutorProfileNotFound) ||
		errors.Is(err, models.ErrExecutorNotFound) ||
		errors.Is(err, models.ErrExecutorMutationDenied) ||
		errors.Is(err, models.ErrExecutorOwnershipInvalid) {
		return fmt.Errorf("%w: %w", workflowmove.ErrDestinationExecutorUnavailable, err)
	}
	return err
}

func (s *Service) preflightTaskProjection(ctx context.Context, taskID string, candidate *models.Task) (*models.Task, error) {
	if candidate != nil {
		return candidate, nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, fmt.Errorf("task %s not found for credential preflight", taskID)
	}
	return task, nil
}

func (s *Service) resolveWorkflowMovePreflightProfile(
	ctx context.Context,
	taskID string,
	candidate *models.Task,
	targetStep *wfmodels.WorkflowStep,
) (string, error) {
	if candidate == nil {
		return s.resolveWorkflowEntryProfile(ctx, taskID, targetStep)
	}
	return s.resolveWorkflowStepProfileForTask(ctx, candidate, targetStep)
}

// PreflightWorkflowStepMove exposes the destination lifecycle preflight to
// the task service, which must run it before committing a manual move.
func (s *Service) PreflightWorkflowStepMove(
	ctx context.Context,
	taskID string,
	currentSession *models.TaskSession,
	targetStep *wfmodels.WorkflowStep,
) error {
	return s.preflightWorkflowStepCredentials(ctx, taskID, currentSession, targetStep)
}

// PreflightWorkflowStepChange validates credentials against a candidate task
// carrying the form's normalized destination profile choices.
func (s *Service) PreflightWorkflowStepChange(
	ctx context.Context,
	candidate *models.Task,
	currentSession *models.TaskSession,
	targetStep *wfmodels.WorkflowStep,
) error {
	if candidate == nil {
		return fmt.Errorf("workflow change candidate is required")
	}
	return s.preflightWorkflowStepCredentialsWithCandidate(ctx, candidate.ID, candidate, currentSession, targetStep)
}

// maybySwitchSessionForProfile preserves the legacy processOnEnter failure
// handling while sharing the error-returning step-entry preflight with direct
// workflow-engine dispatch.
func (s *Service) maybySwitchSessionForProfile(
	ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	sourceStep *wfmodels.WorkflowStep, entryIDs ...int64,
) (*models.TaskSession, bool) {
	effective, _, err := s.prepareWorkflowStepSession(ctx, taskID, session, step, sourceStep, entryIDs...)
	if err != nil {
		s.logger.Error("failed to switch session for step agent profile",
			zap.String("task_id", taskID),
			zap.String("step_id", step.ID),
			zap.Error(err))
		if session != nil {
			s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		}
		return nil, false
	}
	return effective, true
}

// dispatchOnEnterActions runs each on_enter action declared on step, in
// order, and reports whether an auto_start_agent action was among them.
// Extracted from processOnEnter to keep that function's cognitive
// complexity within the repo's lint threshold.
//
// The ledger-owned kinds (clear_decisions, queue_run_for_each_participant,
// queue_run, run_code_review, ensure_participant_seat) are entirely absent
// from this loop's dispatch — engine.DispatchStepEntry owns all five,
// including the AC-OFFICE-STEP-ENTRY-DISPATCH-002.10 stop rule for the two
// marker-bearing ones. This function only ever runs the session-shaped
// kinds, none of which can abort the sequence, so it has no abort path of
// its own.
type onEnterDispatchResult struct {
	hasAutoStart bool
}

func (s *Service) dispatchOnEnterActions(ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep, isPassthrough, hasPlanMode bool) onEnterDispatchResult {
	result := onEnterDispatchResult{}
	for _, action := range step.Events.OnEnter {
		switch action.Type {
		case wfmodels.OnEnterEnablePlanMode:
			// Skip plan mode for passthrough — CLI manages its own state.
			// Also skip if agent doesn't support MCP (hasPlanMode is already false above).
			if !isPassthrough && hasPlanMode {
				s.setSessionPlanMode(ctx, session, true)
			}
		case wfmodels.OnEnterSetSessionMode:
			mode, _ := action.Config["mode"].(string)
			s.applyStepSessionMode(ctx, session, mode, isPassthrough)
		case wfmodels.OnEnterAutoStartAgent:
			result.hasAutoStart = true
		case wfmodels.OnEnterResetAgentContext, wfmodels.OnEnterConfigureSession, wfmodels.OnEnterSelectAgentProfile:
			// Already handled earlier in processOnEnter (context reset must run
			// before auto_start_agent; session config runs right after it).
		default:
			if stepentry.OwnedByLedger(string(action.Type)) {
				// engine.DispatchStepEntry (internal/workflow/engine/entrydispatch.go)
				// owns this kind and already dispatches it synchronously after
				// commit via every step-transition writer. Dispatching it here
				// too would run it twice, so this dispatcher skips it without
				// a warning or a marker. Debug-only (not Warn): this fires on
				// every normal entry through a step declaring a ledger-owned
				// kind, which is the shipped default — a Debug line still lets
				// a config author confirm the split without noising Warn-level
				// logs for the common case.
				s.logger.Debug("processOnEnter: skipping ledger-owned action kind (dispatched via DispatchStepEntry)",
					zap.String("task_id", taskID),
					zap.String("step_id", step.ID),
					zap.String("action_type", string(action.Type)),
				)
				continue
			}
			s.logger.Warn("processOnEnter: unrecognized on_enter action type",
				zap.String("task_id", taskID),
				zap.String("step_id", step.ID),
				zap.String("action_type", string(action.Type)),
			)
		}
	}
	return result
}

// processOnEnter processes the on_enter events for a step after transitioning
// to it. transitionID is the workflow-step transition ledger row allocated for this
// step-entry by the write site that persisted the transition (0 when no
// entry was allocated for this call path — see finalizeStepEnter's call
// site); it is retained on this signature for callers/tests, but this
// function no longer dispatches through it itself — every ledger-owned
// kind, marker-bearing or not, now runs exactly once via
// engine.DispatchStepEntry (Repository.dispatchStepEntry's call chain),
// entirely outside processOnEnter. See
// docs/specs/office/system-design/step-entry-dispatch-convergence.md.
func (s *Service) processOnEnter(
	ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	taskDescription string, transitionID int64, sourceStep *wfmodels.WorkflowStep,
) {
	s.processOnEnterWithCompletion(ctx, taskID, session, step, taskDescription, transitionID, sourceStep, nil)
}

func (s *Service) processOnEnterWithCompletion(
	ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	taskDescription string, transitionID int64, sourceStep *wfmodels.WorkflowStep,
	onComplete func(bool),
) {
	complete := func(delivered bool) {
		if onComplete != nil {
			onComplete(delivered)
		}
	}
	// The step transition is already durable before on_enter runs. Its effects
	// must finish even if the request or agent-event context that triggered the
	// transition is cancelled.
	ctx = context.WithoutCancel(ctx)
	// One GetWorkflowMeta read shared by profile resolution and prompt build.
	ctx = withWorkflowMetaCache(ctx)
	if session.IsAdHoc() {
		managed, err := s.workflowSessionForTrigger(ctx, taskID, sourceStep)
		if err != nil {
			s.logger.Warn("failed to resolve workflow recipient", zap.Error(err))
			complete(false)
			return
		}
		if managed == nil {
			task, loadErr := s.repo.GetTask(ctx, taskID)
			if loadErr != nil || task == nil || task.WorkflowStepID != step.ID || !s.workflowEntryDispatchIsCurrentForSession(ctx, taskID, "", step, transitionID) {
				complete(false)
				return
			}
			s.autoStartTaskForLoadedStep(ctx, task, step, events.TaskMoved, false, transitionID, false)
			complete(false)
			return
		}
		session = managed
	}
	if !s.workflowEntryDispatchIsCurrentForSession(ctx, taskID, session.ID, step, transitionID) {
		complete(false)
		return
	}
	// Switch session if this step requires a different agent profile.
	var ok bool
	prevSessionID := session.ID
	if session, ok = s.maybySwitchSessionForProfile(ctx, taskID, session, step, sourceStep, transitionID); !ok {
		complete(false)
		return
	}
	sessionSwitched := session.ID != prevSessionID
	sessionID := session.ID
	isPassthrough := s.agentManager.IsPassthroughSession(ctx, sessionID)

	// Stale session.State left over from a previous turn (e.g. the agent's
	// agent.ready fired before this goroutine resumed) would otherwise trick
	// queueAutoStartPromptIfRunning into queueing the auto-start prompt against
	// a session that's actually idle — and nothing would drain it because no
	// future agent.ready is pending. Flip to WAITING_FOR_INPUT when activeTurns
	// confirms no in-flight turn.
	//
	// This must run before the len(step.Events.OnEnter)==0 early-return below.
	// A stale-RUNNING session on a no-OnEnter step should still transition to
	// WAITING_FOR_INPUT and drain its queue; without the pre-flip it would
	// early-return unchanged, leaving session.State==RUNNING with no drain path.
	s.flipStaleRunningToWaiting(ctx, taskID, session, isPassthrough)

	hasPlanMode := s.resolveStepPlanMode(ctx, session, step, isPassthrough)

	if !step.HasEntryEffects() && !sessionSwitched {
		// Active-turn case (e.g. move_task_kandev mid-turn): the agent is still
		// running and will fire agent.ready when the turn ends. Don't flip state
		// to WAITING here — handleAgentReady's RUNNING/STARTING guard would then
		// silence the event and orphan the queue. handleAgentReady runs
		// on_turn_complete against the new step and drains the queue itself.
		if session.State == models.TaskSessionStateRunning || session.State == models.TaskSessionStateStarting {
			complete(true)
			return
		}
		s.queueMoveInstructionsForSession(ctx, taskID, sessionID, step)
		s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
		s.publishSessionWaitingEvent(ctx, taskID, sessionID, step.ID, session)
		// This step entry never reaches buildWorkflowEntryPrompt or
		// launchAfterOnEnterDispatch (no on_enter actions, no profile switch),
		// so a single-use claim helper covers it.
		s.drainQueuedMessageForPromptableSessionWithHandoff(ctx, taskID, sessionID, step.ID, newStepHandoffOnce())
		complete(true)
		return
	}

	// Process reset_agent_context FIRST — must complete before auto_start_agent.
	// Context reset works for both ACP and passthrough sessions.
	if step.HasOnEnterAction(wfmodels.OnEnterResetAgentContext) {
		// A CREATED session has no prior conversation, so resetAgentContext
		// skips the actual reset and no "Context reset" divider should show.
		// Capture this before the call, which may flip session.State.
		hadConversation := session.State != models.TaskSessionStateCreated
		_, resetErr := s.resetAgentContextWithError(ctx, taskID, session, step.Name, func(executionID string, err error) {
			s.persistWorkflowResetFailure(ctx, taskID, sessionID, step.ID, step.Name, executionID, err)
		})
		if resetErr != nil {
			complete(false)
			return
		}
		s.markIdleAfterReset(ctx, taskID, sessionID, session, step, isPassthrough)
		// Mirror the manual reset path so a workflow-driven reset (durable
		// reset_agent_context action or a one-time move override) shows the
		// same chat divider as the toolbar reset button.
		if hadConversation {
			s.createContextResetMessage(ctx, taskID, sessionID)
		}
	}

	// Conditional session configuration is applied after a context reset so the
	// new ACP session receives the workflow-selected settings before any
	// auto-start prompt is dispatched. It never switches or creates a tab.
	s.applyWorkflowSessionConfigOnEnter(ctx, taskID, session, step)

	dispatchResult := s.dispatchOnEnterActions(ctx, taskID, session, step, isPassthrough, hasPlanMode)

	s.launchAfterOnEnterDispatchWithCompletion(
		ctx, taskID, session, step, taskDescription, hasPlanMode, dispatchResult.hasAutoStart,
		sessionSwitched, complete, transitionID,
	)
}

func (s *Service) launchAfterOnEnterDispatch(
	ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	taskDescription string, hasPlanMode, hasAutoStart, sessionSwitched bool, entryIDs ...int64,
) {
	s.launchAfterOnEnterDispatchWithCompletion(
		ctx, taskID, session, step, taskDescription, hasPlanMode, hasAutoStart, sessionSwitched, nil, entryIDs...,
	)
}

// launchAfterOnEnterDispatchWithCompletion runs the auto-start decision that
// follows on_enter action dispatch: passthrough vs. ACP auto-start, the
// profile-switch fallback launch, and the plain wait-for-input path. Extracted
// from processOnEnter to keep that function's complexity within the repo's
// lint thresholds.
//
//nolint:cyclop,funlen,gocognit // profile-switch recovery has independent terminal and retry branches.
func (s *Service) launchAfterOnEnterDispatchWithCompletion(
	ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	taskDescription string, hasPlanMode, hasAutoStart, sessionSwitched bool,
	onComplete func(bool), entryIDs ...int64,
) {
	completed := false
	deferred := false
	complete := func(delivered bool) {
		if onComplete != nil {
			onComplete(delivered)
		}
	}
	defer func() {
		if !deferred {
			complete(completed)
		}
	}()
	if !s.workflowEntryDispatchIsCurrentForSession(ctx, taskID, session.ID, step, entryIDs...) {
		return
	}
	sessionID := session.ID
	if binding, bound := s.workflowEntryBindingForStep(ctx, taskID, step, sessionID, entryIDs...); bound {
		ctx = withCeilingEntryBinding(ctx, binding)
	}
	isPassthrough := s.agentManager.IsPassthroughSession(ctx, sessionID)
	// One claim for this whole step entry: every branch and replacement
	// launch below shares it, so a successful claim's text is reused rather
	// than silently lost to a second, always-empty DB attempt.
	handoffOnce := newStepHandoffOnce()
	var effectivePrompt, promptReferenceContext string
	if hasAutoStart || (sessionSwitched && step.Prompt != "") {
		var err error
		effectivePrompt, promptReferenceContext, err = s.buildWorkflowEntryPrompt(
			ctx, taskDescription, step, taskID, sessionID, session.QueueIncarnationID, isPassthrough,
		)
		if err != nil {
			s.handleWorkflowEntryPromptError(ctx, taskID, session, step, err)
			return
		}
	}

	switch {
	case hasAutoStart && isPassthrough && session.State != models.TaskSessionStateCreated:
		if s.initialCreatePromptPassthroughQueuePending(ctx, sessionID) {
			// Queue promotion enters the destination step before its queued
			// creation prompt is delivered. Let the guarded queue worker send
			// that prompt once; the destination's automatic prompt must not
			// create a competing passthrough turn.
			s.drainQueuedMessageForPromptableSessionWithHandoff(ctx, taskID, sessionID, step.ID, handoffOnce)
			completed = true
			return
		}
		// Started passthrough path: write prompt directly to PTY stdin.
		// By the time processOnEnter runs (from an on_turn_complete transition),
		// the agent has finished its previous turn and the PTY is waiting for input.
		if strings.TrimSpace(effectivePrompt) == "" {
			// The empty workflow prompt is suppressed for an already-prompted
			// session, but a queued handoff may still be the next user input.
			// Drain it through the normal executor path so passthrough attachments
			// are materialized and the handoff is not stranded in the queue. This
			// branch still DISPATCHES, so it carries the completion handoff too.
			s.drainQueuedMessageForPromptableSessionWithHandoff(ctx, taskID, sessionID, step.ID, handoffOnce)
			completed = true
			return
		}
		// Claimed after the actionability decision above (effectivePrompt was
		// non-blank), over content that excludes the handoff text.
		effectivePrompt = appendStepHandoffToPrompt(
			effectivePrompt, s.resolveStepHandoffText(ctx, handoffOnce, taskID, step.ID, true),
		)
		if err := s.autoStartPassthroughPrompt(ctx, taskID, session, step.Name, effectivePrompt); err != nil {
			s.logger.Error("failed to auto-start passthrough agent for step",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("step_name", step.Name),
				zap.Error(err))
			s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
			s.publishSessionWaitingEvent(ctx, taskID, sessionID, step.ID, session)
		} else {
			completed = true
		}

	case hasAutoStart:
		// ACP path: build prompt from step configuration.
		// When called from applyEngineTransition (on_turn_complete), processOnEnter
		// runs in a goroutine and the session is already WAITING_FOR_INPUT, so
		// autoStartStepPrompt sends the prompt directly via PromptTask. A session
		// kept mid-turn queues the prompt instead.
		queuesBehindTurn := sessionMidTurn(session)
		if hook := s.afterBusyAutoStartSessionRead; hook != nil && queuesBehindTurn {
			hook()
		}
		if err := s.autoStartStepPromptWithPromptContext(
			ctx, taskID, session, step, effectivePrompt, hasPlanMode, true, handoffOnce, promptReferenceContext,
		); err != nil {
			if errors.Is(err, errWorkflowAutoStartSessionTerminalized) {
				completed = s.replaceTerminalizedAutoStartSession(
					ctx, taskID, taskDescription, session, step, isPassthrough, hasPlanMode, handoffOnce, err,
				)
				return
			}
			s.logger.Error("failed to auto-start agent for step",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("step_name", step.Name),
				zap.Error(err))
			s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
			s.publishSessionWaitingEvent(ctx, taskID, sessionID, step.ID, session)
		} else {
			completed = true
			if queuesBehindTurn {
				s.drainIfTurnEnded(ctx, sessionID)
			}
		}

	default:
		// When the session was just switched (agent profile change) but the step
		// has no auto_start_agent, launch the agent anyway — the profile override
		// implies the user wants this agent to run on this step.
		if sessionSwitched && step.Prompt != "" {
			planMode := hasPlanMode
			stepID := step.ID
			s.logger.Info("auto-launching agent after profile switch (no explicit auto_start)",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("step_name", step.Name))
			// Launch asynchronously because processOnEnter may also be called
			// synchronously from finalizeStepEnter (manual task move). In that path,
			// autoStartStepPrompt would block the caller's goroutine.
			//
			// Before dispatching, reload the session under the cancel-in-flight guard
			// to atomically detect concurrent terminalization. If the session is
			// already terminal, create a replacement directly for automatic recovery states instead of attempting
			// an auto-start that will fail and lose the hand-off. An explicit cancellation remains terminal.
			deferred = true
			go func() {
				asyncCompleted := false
				defer func() { complete(asyncCompleted) }()
				asyncCtx := context.WithoutCancel(ctx)
				lock, release := s.acquireCancelInFlightGuard(sessionID)
				lock.Lock()
				fresh, reloadErr := s.repo.GetTaskSession(asyncCtx, sessionID)
				if reloadErr != nil || fresh == nil || isTerminalSessionState(fresh.State) {
					lock.Unlock()
					release()
					if reloadErr != nil {
						s.logger.Error("implicit profile switch: failed to reload session before dispatch",
							zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(reloadErr))
						return
					}
					if fresh != nil && fresh.State == models.TaskSessionStateCancelled {
						s.logger.Info("implicit profile switch cancelled before dispatch; not creating replacement",
							zap.String("task_id", taskID), zap.String("session_id", sessionID))
						return
					}
					s.logger.Info("implicit profile switch: reused session terminalized before dispatch, creating replacement",
						zap.String("task_id", taskID), zap.String("session_id", sessionID))
					replacementRoute := s.workflowReplacementRoute(asyncCtx, taskID, step.ID, sessionID)
					replacement, replacementErr := s.createNewSessionForStepWithEndPolicyAndRoute(
						asyncCtx, taskID, session, session.AgentProfileID,
						models.WorkflowProfileSessionEndPolicyComplete, replacementRoute,
					)
					if replacementErr != nil {
						s.logger.Error("failed to create replacement after terminalized profile switch",
							zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(replacementErr))
						return
					}
					replacementCtx := withCeilingEntryBindingForSession(asyncCtx, replacement.ID)
					replacementPrompt, replacementReferenceContext, promptErr := s.buildWorkflowEntryPrompt(
						replacementCtx, taskDescription, step, taskID, replacement.ID, replacement.QueueIncarnationID, isPassthrough,
					)
					if promptErr != nil {
						s.handleWorkflowEntryPromptError(replacementCtx, taskID, replacement, step, promptErr)
						return
					}
					if replacementErr = s.autoStartStepPromptWithPromptContext(
						replacementCtx, taskID, replacement, step, replacementPrompt, planMode, true, handoffOnce,
						replacementReferenceContext,
					); replacementErr != nil {
						s.logger.Error("failed to auto-start replacement after terminalized profile switch",
							zap.String("task_id", taskID), zap.String("session_id", replacement.ID), zap.Error(replacementErr))
						s.setSessionWaitingForInput(asyncCtx, taskID, replacement.ID, replacement)
						s.publishSessionWaitingEvent(asyncCtx, taskID, replacement.ID, stepID, replacement)
					} else {
						asyncCompleted = true
					}
					return
				}
				lock.Unlock()
				release()

				err := s.autoStartStepPromptWithPromptContext(
					asyncCtx, taskID, fresh, step, effectivePrompt, planMode, true, handoffOnce, promptReferenceContext,
				)
				if err != nil {
					if errors.Is(err, errWorkflowAutoStartSessionTerminalized) {
						if workflowAutoStartWasCancelled(err) {
							s.logger.Info("implicit profile switch cancelled during dispatch; not creating replacement",
								zap.String("task_id", taskID), zap.String("session_id", sessionID))
							return
						}
						s.logger.Info("implicit profile switch: reused session terminalized during dispatch, creating replacement",
							zap.String("task_id", taskID), zap.String("session_id", sessionID))
						replacementRoute := s.workflowReplacementRoute(asyncCtx, taskID, step.ID, sessionID)
						replacement, replacementErr := s.createNewSessionForStepWithEndPolicyAndRoute(
							asyncCtx, taskID, fresh, fresh.AgentProfileID,
							models.WorkflowProfileSessionEndPolicyComplete, replacementRoute,
						)
						if replacementErr != nil {
							s.logger.Error("failed to create replacement after terminalized dispatch",
								zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(replacementErr))
							return
						}
						replacementCtx := withCeilingEntryBindingForSession(asyncCtx, replacement.ID)
						replacementPrompt, replacementReferenceContext, promptErr := s.buildWorkflowEntryPrompt(
							replacementCtx, taskDescription, step, taskID, replacement.ID, replacement.QueueIncarnationID, isPassthrough,
						)
						if promptErr != nil {
							s.handleWorkflowEntryPromptError(replacementCtx, taskID, replacement, step, promptErr)
							return
						}
						if replacementErr = s.autoStartStepPromptWithPromptContext(
							replacementCtx, taskID, replacement, step, replacementPrompt, planMode, true, handoffOnce,
							replacementReferenceContext,
						); replacementErr != nil {
							s.logger.Error("failed to auto-start replacement after terminalized dispatch",
								zap.String("task_id", taskID), zap.String("session_id", replacement.ID), zap.Error(replacementErr))
							s.setSessionWaitingForInput(asyncCtx, taskID, replacement.ID, replacement)
							s.publishSessionWaitingEvent(asyncCtx, taskID, replacement.ID, stepID, replacement)
						} else {
							asyncCompleted = true
						}
						return
					}
					s.logger.Error("failed to launch agent after profile switch",
						zap.String("task_id", taskID),
						zap.String("session_id", sessionID),
						zap.Error(err))
					s.setSessionWaitingForInput(asyncCtx, taskID, sessionID, fresh)
					s.publishSessionWaitingEvent(asyncCtx, taskID, sessionID, stepID, fresh)
					s.drainQueuedMessageForPromptableSessionWithHandoff(asyncCtx, taskID, sessionID, stepID, handoffOnce)
					return
				}
				asyncCompleted = true
			}()
			return
		}
		if session.State == models.TaskSessionStateRunning || session.State == models.TaskSessionStateStarting {
			completed = true
			return
		}
		// An existing session that neither auto-starts nor switches profile would
		// never receive the overlaid step prompt: queue the one-shot move
		// instructions once so the agent's next turn picks them up.
		s.queueMoveInstructionsForSession(ctx, taskID, sessionID, step)
		s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
		s.publishSessionWaitingEvent(ctx, taskID, sessionID, step.ID, session)
		// handleAgentReady early-returns when a workflow transition occurs (#677),
		// so user-queued messages would otherwise stick forever on transitions to
		// steps without auto_start_agent (e.g. Review). Drain here to match the
		// pre-#677 behavior where handleAgentReady always drained after returning
		// from inline processOnEnter. This is the ordinary no-on_enter-actions
		// step shape, so it carries the completion handoff too.
		s.drainQueuedMessageForPromptableSessionWithHandoff(ctx, taskID, sessionID, step.ID, handoffOnce)
		completed = true
	}

}

// replaceTerminalizedAutoStartSession handles the ACP auto-start path's
// errWorkflowAutoStartSessionTerminalized outcome: an explicit cancellation
// stays terminal, otherwise a fresh replacement session is created and
// launched with the same shared handoffOnce so the completion handoff (if any
// was already claimed) is not silently dropped.
func (s *Service) replaceTerminalizedAutoStartSession(
	ctx context.Context, taskID, taskDescription string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	isPassthrough, hasPlanMode bool, handoffOnce *stepHandoffOnce, err error,
) bool {
	sessionID := session.ID
	if workflowAutoStartWasCancelled(err) {
		s.logger.Info("workflow auto-start cancelled before dispatch; not creating replacement",
			zap.String("task_id", taskID), zap.String("session_id", sessionID))
		return false
	}
	s.logger.Info("creating fresh workflow session after reused session terminalized",
		zap.String("task_id", taskID), zap.String("session_id", sessionID))
	replacementRoute := s.workflowReplacementRoute(ctx, taskID, step.ID, sessionID)
	replacement, replacementErr := s.createNewSessionForStepWithEndPolicyAndRoute(
		ctx, taskID, session, session.AgentProfileID,
		models.WorkflowProfileSessionEndPolicyComplete, replacementRoute,
	)
	if replacementErr != nil {
		s.logger.Error("failed to create replacement after reused session terminalized",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(replacementErr))
		return false
	}
	replacementCtx := withCeilingEntryBindingForSession(ctx, replacement.ID)
	replacementPrompt, replacementReferenceContext, promptErr := s.buildWorkflowEntryPrompt(
		replacementCtx, taskDescription, step, taskID, replacement.ID, replacement.QueueIncarnationID, isPassthrough,
	)
	if promptErr != nil {
		s.handleWorkflowEntryPromptError(replacementCtx, taskID, replacement, step, promptErr)
		return false
	}
	if replacementErr = s.autoStartStepPromptWithPromptContext(
		replacementCtx, taskID, replacement, step, replacementPrompt, hasPlanMode, true, handoffOnce,
		replacementReferenceContext,
	); replacementErr != nil {
		s.logger.Error("failed to auto-start replacement after reused session terminalized",
			zap.String("task_id", taskID), zap.String("session_id", replacement.ID), zap.Error(replacementErr))
		s.setSessionWaitingForInput(ctx, taskID, replacement.ID, replacement)
		s.publishSessionWaitingEvent(ctx, taskID, replacement.ID, step.ID, replacement)
		return false
	}
	return true
}

func (s *Service) handleWorkflowEntryPromptError(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	err error,
) {
	s.logger.Error("failed to build workflow entry prompt",
		zap.String("task_id", taskID),
		zap.String("session_id", session.ID),
		zap.String("step_name", step.Name),
		zap.Error(err))
	s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
	s.publishSessionWaitingEvent(ctx, taskID, session.ID, step.ID, session)
}

const metaKeyWorkflowMoveInstructions = "workflow_move_instructions"

// queueMoveInstructionsForSession delivers one-shot workflow-move instructions
// to an existing session that will not otherwise receive the overlaid step
// prompt (no auto-start, no profile switch). It is a no-op for ordinary steps
// (no sentinel) and when no message queue is configured.
func (s *Service) queueMoveInstructionsForSession(ctx context.Context, taskID, sessionID string, step *wfmodels.WorkflowStep) {
	if step == nil || s.messageQueue == nil {
		return
	}
	block := workflowmove.ExtractInstructions(step.Prompt)
	if block == "" {
		return
	}
	if _, err := s.messageQueue.QueueMessageWithMetadata(
		ctx, sessionID, taskID, block, "",
		messagequeue.QueuedByUser, false, nil, map[string]interface{}{metaKeyWorkflowMoveInstructions: true},
	); err != nil {
		s.logger.Warn("failed to queue one-shot workflow move instructions",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
	}
}

// ExecuteMarkerBearingStepEntryAction satisfies
// engine.MarkerBearingStepEntryExecutor — the ledger dispatcher's hook
// (Engine.DispatchStepEntry) for executing clear_decisions and
// queue_run_for_each_participant with marker CAS protection
// (AC-OFFICE-STEP-ENTRY-DISPATCH-002.3/.4). action and step are already
// engine-compiled by the time DispatchStepEntry's loop reaches this call, so
// unlike the pre-convergence marker dispatcher this needs no
// engine.CompileOnEnterAction step of its own.
func (s *Service) ExecuteMarkerBearingStepEntryAction(
	ctx context.Context, taskID string, step engine.StepSpec, action engine.Action, position int,
	stepTransitionID string, markerEntryID int64,
) (abandon bool, err error) {
	abandon, failed, cause := s.dispatchEngineOwnedOnEnterAction(ctx, taskID, step, action, position, stepTransitionID, markerEntryID)
	if failed {
		if cause == "" {
			cause = "step entry marker-bearing action failed"
		}
		return abandon, errors.New(cause)
	}
	return abandon, nil
}

// dispatchEngineOwnedOnEnterAction executes a marker-bearing on_enter action
// once for this step-entry. The marker CAS prevents duplicate execution.
func (s *Service) dispatchEngineOwnedOnEnterAction(
	ctx context.Context, taskID string, step engine.StepSpec, action engine.Action, position int,
	stepTransitionID string, entryID int64,
) (abandon, failed bool, cause string) {
	callback := s.engineOnEnterCallback(action.Kind)
	if callback == nil {
		return false, false, ""
	}
	operationID := fmt.Sprintf("step_entry:%d:%d", entryID, position)
	claimed, err := s.repo.ClaimStepEntryMarker(ctx, entryID, position, string(action.Kind), operationID, time.Now())
	if err != nil {
		s.logger.Error("DispatchStepEntry: claim step entry marker failed",
			zap.Error(err), zap.String("task_id", taskID), zap.String("step_id", step.ID),
			zap.Int64("entry_id", entryID), zap.Int("position", position))
		return false, true, err.Error()
	}
	if !claimed {
		priorState, priorCause, found, stateErr := s.repo.GetStepEntryMarkerState(ctx, entryID, position)
		if stateErr != nil || !found {
			return false, false, ""
		}
		switch priorState {
		case stepentry.MarkerFailed:
			return false, true, priorCause
		case stepentry.MarkerInProgress:
			return true, false, ""
		default:
			return false, false, ""
		}
	}

	if action.Kind == engine.ActionClearDecisions {
		if handled, atomicFailed, atomicCause := s.dispatchClearDecisionsAtomic(ctx, taskID, step.ID, entryID, position); handled {
			return false, atomicFailed, atomicCause
		}
	}

	in := engine.ActionInput{
		Trigger:                 engine.TriggerOnEnter,
		State:                   engine.MachineState{TaskID: taskID, CurrentStepID: step.ID, WorkflowID: step.WorkflowID},
		Step:                    step,
		Action:                  action,
		OperationID:             operationID,
		CausingStepTransitionID: stepTransitionID,
	}
	state, execCause := stepentry.MarkerDone, ""
	if _, execErr := callback.Execute(ctx, in); execErr != nil {
		state, execCause = stepentry.MarkerFailed, execErr.Error()
		s.logger.Error("DispatchStepEntry: marker-bearing on_enter action failed",
			zap.Error(execErr), zap.String("task_id", taskID), zap.String("step_id", step.ID),
			zap.String("action_kind", string(action.Kind)))
	}
	if err := s.repo.CompleteStepEntryMarker(ctx, entryID, position, state, execCause, time.Now()); err != nil {
		s.logger.Error("DispatchStepEntry: complete step entry marker failed",
			zap.Error(err), zap.String("task_id", taskID), zap.String("step_id", step.ID),
			zap.Int64("entry_id", entryID), zap.Int("position", position))
	}
	return false, state == stepentry.MarkerFailed, execCause
}

// dispatchClearDecisionsAtomic executes clear_decisions through
// Repository.ClearStepDecisionsAndCompleteMarker (AC-B6) when it is safe to
// do so: only when engineDecisions is confirmed to be
// *workflowadapters.DecisionAdapter, the type SetEngineDecisionStore is
// wired with at the one production construction site
// (backendapp/main.go:1501, NewDecisionAdapter(repos.Workflow) —
// repos.Workflow is always the real workflow repository, sharing s.repo's
// writer *sqlx.DB per backendapp/storage.go). Test doubles
// (fakeDecisionStore, failingDecisionStore in step_entry_dispatch_test.go)
// are not that type — no test constructs a DecisionAdapter — so handled is
// false for them and the caller falls back to the pre-existing, non-atomic
// callback.Execute + CompleteStepEntryMarker sequence, preserving every
// existing AC-C2/AC-D3/AC-D4 test's error-injection behavior unchanged.
//
// When handled is true, failed/cause report the outcome exactly like
// dispatchEngineOwnedOnEnterAction's own return values. On error, the
// transaction rolled back — neither the delete nor the marker update
// committed, so the marker is left in_progress, which is precisely AC-B6's
// invariant (in_progress proves the delete did not commit). No compensating
// write is attempted; returning failed=true is enough to trigger the
// AC-OFFICE-STEP-ENTRY-DISPATCH-002.10 stop rule in Engine.DispatchStepEntry.
func (s *Service) dispatchClearDecisionsAtomic(
	ctx context.Context, taskID, stepID string, entryID int64, position int,
) (handled, failed bool, cause string) {
	if _, ok := s.engineDecisions.(*workflowadapters.DecisionAdapter); !ok {
		s.logger.Debug("DispatchStepEntry: clear_decisions falling back to non-atomic path (decisions store is not DecisionAdapter)",
			zap.String("task_id", taskID), zap.String("step_id", stepID))
		return false, false, ""
	}
	if _, err := s.repo.ClearStepDecisionsAndCompleteMarker(ctx, taskID, stepID, entryID, position, time.Now()); err != nil {
		s.logger.Error("DispatchStepEntry: atomic clear_decisions failed",
			zap.Error(err), zap.String("task_id", taskID), zap.String("step_id", stepID),
			zap.Int64("entry_id", entryID), zap.Int("position", position))
		return true, true, err.Error()
	}
	return true, false, ""
}

// engineOnEnterCallback returns the Phase 2 callback for a marker-bearing
// on_enter action kind. The returned callback's Execute reports its own
// ErrActionNotYetWired when the required adapter isn't wired (kanban-only
// deployments) — that surfaces as a failed marker with a clear cause rather
// than a silent no-op, matching AC-A6's "never discard" intent.
func (s *Service) engineOnEnterCallback(kind engine.ActionKind) engine.ActionCallback {
	switch kind {
	case engine.ActionClearDecisions:
		return engine.ClearDecisionsCallback{Decisions: s.engineDecisions}
	case engine.ActionQueueRunForEachParticipant:
		return engine.QueueRunForEachParticipantCallback{
			Adapter:      s.engineRunQueue,
			Participants: s.engineParticipants,
			Decisions:    s.engineDecisions,
			Logger:       s.logger,
		}
	default:
		return nil
	}
}

// applyPendingMove applies a deferred move_task_kandev call now that the agent's
// turn has ended. Synchronous: updates the task's step in the DB, runs on_exit
// for the source step and on_enter for the target step. Bypasses
// task.Service.MoveTask (and the task.moved event) so the orchestrator's async
// task.moved handler doesn't run a second processStepExitAndEnter for the same
// transition. The move hand-off prompt is correlated by MoveID and removed
// only when the move is already complete or rejected; unrelated queued
// messages remain available for the normal drain path.
func (s *Service) applyPendingMove(ctx context.Context, taskID, sessionID string, session *models.TaskSession, move *messagequeue.PendingMove) {
	if move.SessionIncarnationID == "" && session != nil {
		move.SessionIncarnationID = session.QueueIncarnationID
	}

	if s.workflowStepGetter == nil || s.workflowStore == nil {
		s.logger.Warn("cannot apply pending move: workflow components missing",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		return
	}
	record := messagequeue.PendingMoveRecord{SessionID: sessionID, Move: *move}
	if move.MoveID == "" {
		move.MoveID = legacyPendingMoveID(sessionID, move)
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Error("failed to load task for pending move",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	currentStepID := task.WorkflowStepID
	// The recorded-source rule governs replay: the move applies only from the
	// step it was requested from. A legacy row without the recorded source
	// keeps the current-step behavior.
	fromStepID := currentStepID
	if move.FromStepID != "" {
		fromStepID = move.FromStepID
	}
	if currentStepID == move.WorkflowStepID {
		s.consumePendingMoveAtCurrentStep(ctx, taskID, sessionID, move, record, currentStepID)
		return
	}
	if s.pendingMoveSuperseded(ctx, taskID, currentStepID, move) {
		s.discardPendingMove(ctx, taskID, sessionID, move, record, "superseded")
		return
	}

	targetStep, err := s.workflowStepGetter.GetStep(ctx, move.WorkflowStepID)
	if err != nil || targetStep == nil {
		s.logger.Error("failed to load target step for pending move",
			zap.String("task_id", taskID),
			zap.String("target_step_id", move.WorkflowStepID),
			zap.Error(err))
		return
	}
	if targetStep.WorkflowID != move.WorkflowID {
		s.logger.Error("pending move target step belongs to a different workflow; dropping move",
			zap.String("task_id", taskID),
			zap.String("target_step_id", move.WorkflowStepID),
			zap.String("step_workflow_id", targetStep.WorkflowID),
			zap.String("move_workflow_id", move.WorkflowID))
		s.discardPendingMove(ctx, taskID, sessionID, move, record, "invalid")
		return
	}

	// Mark the session WAITING_FOR_INPUT before processOnEnter runs. The agent
	// just finished its turn; the active-turn guard in processOnEnter would
	// otherwise see RUNNING and skip the on_enter processing.
	s.setSessionWaitingForInput(ctx, taskID, sessionID, session)

	// sessionID is the target task's queue/execution session. It is not
	// necessarily the agent that called move_task_kandev (cross-task hand-offs
	// are supported), so use the sender persisted with the pending move.
	deferredMoveAttribution := steptelemetry.Attribution{
		Trigger:   steptelemetry.TriggerMCPDeferredMove,
		ActorKind: steptelemetry.ActorSystem,
	}
	if move.SenderSessionID != "" {
		deferredMoveAttribution.ActorKind = steptelemetry.ActorAgent
		deferredMoveAttribution.ActorID = move.SenderSessionID
		deferredMoveAttribution.SessionID = move.SenderSessionID
	}
	deferredMoveCtx := steptelemetry.WithAttribution(ctx, deferredMoveAttribution)
	var transitionErr error
	var transitionID int64
	if s.messageQueue.SupportsAtomicDeferredMoveTransition() {
		transitionID, transitionErr = s.workflowStore.ApplyDeferredMoveTransition(
			deferredMoveCtx, taskID, sessionID, fromStepID, move.WorkflowStepID, move.MoveID, record,
		)
	} else {
		transitionID, transitionErr = s.workflowStore.applyTransition(
			deferredMoveCtx, taskID, sessionID, fromStepID, move.WorkflowStepID,
			engine.TriggerOnEnter, move.MoveID, nil,
		)
		if transitionErr == nil {
			s.consumeUnfencedPendingMove(ctx, taskID, sessionID, record)
		}
	}
	if errors.Is(transitionErr, errDeferredMoveAlreadyApplied) {
		s.logger.Info("dropping already-applied pending move", zap.String("task_id", taskID), zap.String("move_id", move.MoveID))
		s.removePendingMoveHandoffPromptForSession(deferredMoveCtx, messagequeue.QueueSessionIdentity{
			TaskID: taskID, SessionID: sessionID, SessionIncarnationID: move.SessionIncarnationID,
		}, move.MoveID)
		return
	} else if errors.Is(transitionErr, errDeferredMoveSourceChanged) {
		// A rejected source check leaves the pending row armed for exact cleanup.
		s.discardPendingMove(deferredMoveCtx, taskID, sessionID, move, record, "superseded")
		return
	} else if transitionErr != nil {
		s.logger.Error("failed to apply pending move transition",
			zap.String("task_id", taskID),
			zap.Error(transitionErr))
		return
	}

	// ADR 0015 — record the audit row now that the transition is durably
	// persisted. This is the agent-initiated move_task_kandev path (the move
	// couldn't apply inline because the calling session was still
	// RUNNING/STARTING); the idle-session path records through
	// task/service.MoveTaskWithOptions instead.
	actor := wfmodels.StepTransitionActorAgent
	if move.Actor != "" {
		actor = wfmodels.StepTransitionActor(move.Actor)
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: move.SessionIncarnationID,
	}
	current, identityErr := s.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
	if identityErr != nil || current != identity {
		s.logger.Info("skipping deferred move session effects for replaced session",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.String("move_id", move.MoveID))
		return
	}
	freshSession, loadErr := s.repo.GetTaskSession(ctx, sessionID)
	if loadErr != nil || freshSession == nil || freshSession.QueueIncarnationID != identity.SessionIncarnationID {
		s.logger.Info("skipping deferred move session effects after identity changed",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.String("move_id", move.MoveID))
		return
	}
	s.recordManualStepTransition(ctx, sessionID, fromStepID, move.WorkflowStepID, actor)

	s.logger.Info("applying pending move",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("from_step_id", fromStepID),
		zap.String("to_step_id", move.WorkflowStepID))
	if stored, loadErr := s.repo.GetTask(ctx, taskID); loadErr == nil && stored != nil && stored.QueuedForStepID == move.WorkflowStepID && !stored.WIPAdmitted {
		// The repository persisted the one-shot marker in the same transaction
		// that admitted the queued destination and consumed PendingMove. The
		// source exit can now run without a second, lossy task write.
		go s.processStepExitForDeferredMove(context.WithoutCancel(ctx), identity, freshSession, fromStepID)
		return
	}

	s.syncTaskStateForPendingMove(ctx, taskID, fromStepID, move.WorkflowStepID)
	taskDescription := task.Description
	// READY still owns the source session guard here. The detached worker
	// must acquire its own guard when parking the source.
	s.deferredMoveDrains.Store(identity, move)
	workerCtx := withoutWorkflowProfileSwitchGuard(context.WithoutCancel(ctx))
	go func() {
		defer s.deferredMoveDrains.CompareAndDelete(identity, move)
		s.processStepExitAndEnterForDeferredMove(
			workerCtx, identity, freshSession,
			fromStepID, move.WorkflowStepID, taskDescription, move.EntryOptions, transitionID,
		)
	}()
}

// consumePendingMoveAtCurrentStep records a deferred move whose target equals
// the task's current step. There is no transition to run, but the row and its
// hand-off prompt must still be consumed and the session drained exactly as a
// landed move would.
func (s *Service) consumePendingMoveAtCurrentStep(
	ctx context.Context,
	taskID, sessionID string,
	move *messagequeue.PendingMove,
	record messagequeue.PendingMoveRecord,
	currentStepID string,
) {
	var applyErr error
	if s.messageQueue.SupportsAtomicDeferredMoveTransition() {
		applyErr = s.workflowStore.MarkDeferredMoveApplied(ctx, taskID, move.MoveID, record)
	} else {
		applyErr = s.workflowStore.markDeferredMoveAppliedUnfenced(ctx, taskID, move.MoveID)
	}
	if errors.Is(applyErr, errDeferredMoveAlreadyApplied) {
		s.logger.Info("dropping already-applied pending move at current target",
			zap.String("task_id", taskID), zap.String("move_id", move.MoveID))
	} else if applyErr != nil {
		s.logger.Error("failed to record pending move at current target",
			zap.String("task_id", taskID), zap.String("move_id", move.MoveID), zap.Error(applyErr))
		return
	}
	s.logger.Info("pending move target equals current step; skipping transition",
		zap.String("task_id", taskID),
		zap.String("step_id", currentStepID))
	identity := messagequeue.QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: move.SessionIncarnationID,
	}
	s.removePendingMoveHandoffPromptForSession(ctx, identity, move.MoveID)
	_, _ = s.drainQueuedMessageForPromptableSessionForIdentity(ctx, identity)
	if !s.messageQueue.SupportsAtomicDeferredMoveTransition() {
		s.consumeUnfencedPendingMove(ctx, taskID, sessionID, record)
	}
}

// pendingMoveSuperseded reports whether a later move has changed the task's
// step since the deferred move was requested. A step that differs from the
// recorded source is superseded. A task that is back on the source step is
// superseded when the transition ledger advanced, which tells "came back"
// apart from "never moved". An unreadable ledger keeps the move, so an
// uncertain check never drops a move that would otherwise apply.
func (s *Service) pendingMoveSuperseded(
	ctx context.Context,
	taskID, currentStepID string,
	move *messagequeue.PendingMove,
) bool {
	if move.FromStepID == "" {
		return false
	}
	if currentStepID != move.FromStepID {
		return true
	}
	if move.FromTransitionID == 0 {
		return false
	}
	reader, ok := s.repo.(workflowStepTransitionReader)
	if !ok {
		return false
	}
	latest, err := reader.GetLatestTaskStepTransitionID(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to read latest step transition for pending move; keeping move",
			zap.String("task_id", taskID), zap.String("move_id", move.MoveID), zap.Error(err))
		return false
	}
	return latest != move.FromTransitionID
}

// discardPendingMove removes a pending move that must not apply, together with
// its correlated hand-off prompt. The compare-and-delete leaves a row that a
// concurrent take or replace swapped out to its new owner.
func (s *Service) discardPendingMove(
	ctx context.Context,
	taskID, sessionID string,
	move *messagequeue.PendingMove,
	record messagequeue.PendingMoveRecord,
	reason string,
) {
	logFields := append(pendingMoveLogFields(sessionID, move, move.MoveID), zap.String("reason", reason))
	if !s.messageQueue.SupportsAtomicDeferredMoveTransition() {
		if !s.removePendingMoveHandoffPrompt(ctx, sessionID, taskID, move.MoveID) {
			return
		}
		removed, deleteErr := s.messageQueue.DeletePendingMoveIfMatch(ctx, record, "")
		if deleteErr != nil {
			s.logger.Warn("failed to discard pending move", append(logFields, zap.Error(deleteErr))...)
			return
		}
		if removed {
			s.logger.Info("discarded pending move", logFields...)
		}
		return
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: move.SessionIncarnationID,
	}
	entryID, listed := s.pendingMoveHandoffPromptIDForSession(ctx, identity, move.MoveID)
	if !listed {
		return
	}
	removed, deleteErr := s.messageQueue.DeletePendingMoveIfMatch(ctx, record, entryID)
	if deleteErr != nil {
		s.logger.Warn("failed to discard pending move", append(logFields, zap.Error(deleteErr))...)
		return
	}
	if !removed {
		return
	}
	s.logger.Info("discarded pending move", logFields...)
	if entryID != "" {
		s.publishQueueStatusEventForIdentity(ctx, identity)
	}
}

func (s *Service) consumeUnfencedPendingMove(
	ctx context.Context,
	taskID, sessionID string,
	record messagequeue.PendingMoveRecord,
) {
	removed, err := s.messageQueue.DeletePendingMoveIfMatch(ctx, record, "")
	if err != nil || removed {
		return
	}
	successor, exists, err := s.messageQueue.GetPendingMoveWithError(ctx, sessionID)
	if err != nil || !exists {
		return
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || task.WorkflowStepID != successor.WorkflowStepID {
		return
	}
	successorRecord := messagequeue.PendingMoveRecord{SessionID: sessionID, Move: *successor}
	moveID := normalizedPendingMoveID(sessionID, successor)
	if err := s.workflowStore.markDeferredMoveAppliedUnfenced(ctx, taskID, moveID); err != nil &&
		!errors.Is(err, errDeferredMoveAlreadyApplied) {
		return
	}
	_, _ = s.messageQueue.DeletePendingMoveIfMatch(ctx, successorRecord, "")
}

func (s *Service) processStepExitForDeferredMove(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	session *models.TaskSession,
	fromStepID string,
) {
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err != nil || current != identity || session.QueueIncarnationID != identity.SessionIncarnationID {
		return
	}
	s.processStepExit(ctx, identity.TaskID, session, fromStepID)
}

func (s *Service) processStepExitAndEnterForDeferredMove(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	session *models.TaskSession,
	fromStepID, toStepID, taskDescription string,
	entryOptions *workflowmove.EntryOptions,
	transitionID int64,
) {
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err != nil || current != identity || session.QueueIncarnationID != identity.SessionIncarnationID {
		return
	}
	fromStep, err := s.loadWorkflowStepForLifecycle(ctx, fromStepID, "deferred move source")
	if err != nil {
		return
	}
	s.processOnExit(ctx, identity.TaskID, session, fromStep)

	current, err = s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err != nil || current != identity {
		return
	}
	fresh, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil || fresh == nil || fresh.QueueIncarnationID != identity.SessionIncarnationID {
		return
	}
	targetStep, err := s.loadWorkflowStepForLifecycle(ctx, toStepID, "deferred move target")
	if err != nil {
		return
	}
	// Overlay one-shot move options onto a transient copy of the target step so
	// the ordinary on_enter path applies the reset and appended instructions;
	// the durable step is never mutated.
	entryStep := targetStep
	if entryOptions != nil {
		entryStep = workflowmove.OverlayStep(targetStep, entryOptions)
	}
	s.processOnEnter(ctx, identity.TaskID, fresh, entryStep, taskDescription, transitionID, fromStep)
}

func (s *Service) removePendingMoveHandoffPromptForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	moveID string,
) bool {
	if s.messageQueue == nil {
		return true
	}
	entryID, listed := s.pendingMoveHandoffPromptIDForSession(ctx, identity, moveID)
	if !listed {
		return false
	}
	if entryID == "" {
		return true
	}
	_, removed, err := s.messageQueue.TakeQueuedEntryForSession(ctx, identity, entryID)
	if err != nil {
		return false
	}
	if removed {
		s.publishQueueStatusEventForIdentity(ctx, identity)
	}
	return true
}

func (s *Service) pendingMoveHandoffPromptIDForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	moveID string,
) (string, bool) {
	entries, _, err := s.messageQueue.SnapshotSessionForIdentity(ctx, identity)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if entry.TaskID != identity.TaskID || entry.QueuedBy != messagequeue.QueuedByMoveTask {
			continue
		}
		entryMoveID, _ := entry.Metadata[messagequeue.MetadataDeferredMoveID].(string)
		if entryMoveID != moveID && (entryMoveID != "" || !strings.HasPrefix(moveID, "legacy-")) {
			continue
		}
		return entry.ID, true
	}
	return "", true
}

func legacyPendingMoveID(sessionID string, move *messagequeue.PendingMove) string {
	identity := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d\x00%s\x00%s\x00%s",
		sessionID, move.TaskID, move.WorkflowID, move.WorkflowStepID, move.Position,
		move.QueuedAt.UTC().Format(time.RFC3339Nano), move.Actor, move.SenderSessionID)
	sum := sha256.Sum256([]byte(identity))
	return fmt.Sprintf("legacy-%x", sum[:])
}

// removePendingMoveHandoffPrompt reports whether cleanup is complete. A false
// result means queue storage failed and a durable caller must preserve enough
// correlation state to retry.
func (s *Service) removePendingMoveHandoffPrompt(ctx context.Context, sessionID, taskID, moveID string) bool {
	if s.messageQueue == nil {
		return true
	}
	entryID, listed := s.pendingMoveHandoffPromptID(ctx, sessionID, taskID, moveID)
	if !listed {
		return false
	}
	if entryID == "" {
		return true
	}
	_, removed, err := s.messageQueue.TakeQueuedEntry(ctx, sessionID, entryID)
	if err != nil {
		s.logger.Warn("failed to remove pending-move hand-off prompt",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return false
	}
	if removed {
		s.pendingMoveHandoffPromptRemoved(ctx, sessionID, taskID, moveID, entryID)
	}
	return true
}

func (s *Service) pendingMoveHandoffPromptID(ctx context.Context, sessionID, taskID, moveID string) (string, bool) {
	entries, _, err := s.messageQueue.SnapshotSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to list pending-move hand-off prompts",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return "", false
	}
	for _, entry := range entries {
		if entry.TaskID != taskID || entry.QueuedBy != messagequeue.QueuedByMoveTask {
			continue
		}
		entryMoveID, _ := entry.Metadata[messagequeue.MetadataDeferredMoveID].(string)
		matches := entryMoveID == moveID
		if entryMoveID == "" && strings.HasPrefix(moveID, "legacy-") {
			matches = true
		}
		if !matches {
			continue
		}
		return entry.ID, true
	}
	return "", true
}

func (s *Service) pendingMoveHandoffPromptRemoved(
	ctx context.Context,
	sessionID, taskID, moveID, entryID string,
) {
	if entryID == "" {
		return
	}
	s.publishQueueStatusEvent(ctx, sessionID)
	s.logger.Warn("dropped pending-move hand-off prompt",
		zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.String("move_id", moveID))
}

func (s *Service) syncTaskStateForPendingMove(ctx context.Context, taskID, fromStepID, toStepID string) {
	if s.workflowStepIsTerminal(ctx, toStepID) {
		s.markTaskCompletedForTerminalStep(ctx, taskID, toStepID)
		return
	}
	if fromStepID == toStepID || !s.workflowStepIsTerminal(ctx, fromStepID) {
		return
	}

	s.taskRuntimeStateMu.Lock()
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.taskRuntimeStateMu.Unlock()
		s.logger.Warn("pending move state sync: failed to load task",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	if task.WorkflowStepID != toStepID || task.State != v1.TaskStateCompleted {
		s.taskRuntimeStateMu.Unlock()
		return
	}

	oldState := task.State
	task.State = v1.TaskStateTODO
	task.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateTaskPreservingDeferredLaunch(ctx, task); err != nil {
		s.taskRuntimeStateMu.Unlock()
		s.logger.Warn("pending move state sync: failed to reopen completed task",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	s.taskRuntimeStateMu.Unlock()
	s.publishTaskUpdated(ctx, task)
	s.publishTaskStateChanged(ctx, task, oldState)
}

// drainQueuedMessageForPromptableSession acquires sessionID's cancelInFlight
// guard and takes+dispatches the next queued message, blocking until any
// concurrent cancel/interrupt/drain for the same session finishes first —
// see the Service.cancelInFlight field doc comment for why every
// take-and-dispatch decision must serialize through this one guard rather
// than risk two callers racing to steal the same entry. Blocking (not
// skipping on contention) matters here because, unlike
// handleAgentReady/handleAgentBootReady's own take-decision (where a losing
// side can rely on the winning side's take-and-dispatch, or a future turn's
// own agent.ready, to eventually retry), callers of this function —
// workflow on_enter branches, manual drain requests, CI automation — have
// no other future trigger that would retry a skipped drain; skipping on
// contention here could strand an already-queued message.
//
// Callers must ensure the session is ready for input *before* calling this
// — exactly as before this was guarded — but must not have already claimed
// the guard themselves; use drainQueuedMessageForPromptableSessionLocked
// instead when the guard is already held (e.g. inside
// cancelAndTakeForPeerMessage, handleAgentReady, or applyPendingMove).
//
// Reloads the session and re-confirms promptability *after* acquiring the
// guard rather than trusting the caller's own earlier check: callers like
// processOnEnter typically call setSessionWaitingForInput and then this
// function without holding the guard across both, so a concurrent
// cancel/interrupt for the same session could land in between and this
// call would otherwise blindly take a message for a session that turned
// out to no longer be idle.
type queueDrainOutcome uint8

const (
	queueDrainSkipped queueDrainOutcome = iota
	queueDrainDispatched
	queueDrainPaused
	queueDrainTaskAdmissionReadFailed
)

func (s *Service) drainQueuedMessageForPromptableSession(ctx context.Context, sessionID string) bool {
	return s.drainQueuedMessageForPromptableSessionOutcome(ctx, sessionID) == queueDrainDispatched
}

func (s *Service) drainQueuedMessageForPromptableSessionOutcome(ctx context.Context, sessionID string) queueDrainOutcome {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	if err := lock.LockContext(ctx); err != nil {
		return queueDrainSkipped
	}
	defer lock.Unlock()
	if s.isCancelInFlight(sessionID) {
		s.logger.Debug("skipping drain while cancellation is in progress",
			zap.String("session_id", sessionID))
		return queueDrainSkipped
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to reload session before drain",
			zap.String("session_id", sessionID), zap.Error(err))
		return queueDrainSkipped
	}
	if session == nil {
		return queueDrainSkipped
	}
	if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
		s.logger.Info("skipping queue drain while session recovery is required",
			zap.String("session_id", sessionID), zap.Error(err))
		return queueDrainSkipped
	}
	if err := s.checkSessionPromptable(session.TaskID, sessionID, session.State); err != nil {
		s.logger.Debug("skipping drain: session is not promptable once the guard is held",
			zap.String("session_id", sessionID), zap.Error(err))
		return queueDrainSkipped
	}
	return s.drainQueuedMessageForPromptableSessionLockedOutcome(ctx, sessionID)
}

// drainQueuedMessageForPromptableSessionWithTaskAdmission is the enqueue-side
// drain. It rechecks WIP admission after taking the session guard and directly
// before reserving the queue head, so a stale pre-enqueue task snapshot cannot
// bypass a workflow capacity wait.
func (s *Service) drainQueuedMessageForPromptableSessionWithTaskAdmission(
	ctx context.Context,
	taskID, sessionID string,
) queueDrainOutcome {
	return s.drainQueuedMessageForPromptableSessionWithTaskAdmissionAndIdentity(
		ctx, taskID, sessionID, nil,
	)
}

func (s *Service) drainQueuedMessageForPromptableSessionWithTaskAdmissionAndIdentity(
	ctx context.Context,
	taskID, sessionID string,
	identity *messagequeue.QueueSessionIdentity,
) queueDrainOutcome {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if s.isCancelInFlight(sessionID) {
		return queueDrainSkipped
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to reload session before admission-gated drain",
			zap.String("session_id", sessionID), zap.Error(err))
		return queueDrainSkipped
	}
	if session == nil {
		return queueDrainSkipped
	}
	if session.TaskID != taskID {
		return queueDrainSkipped
	}
	if identity != nil && session.QueueIncarnationID != identity.SessionIncarnationID {
		return queueDrainSkipped
	}
	if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
		s.logger.Info("skipping admission-gated queue drain while session recovery is required",
			zap.String("session_id", sessionID), zap.Error(err))
		return queueDrainSkipped
	}
	if err := s.checkSessionPromptable(session.TaskID, sessionID, session.State); err != nil {
		return queueDrainSkipped
	}
	// QueueUserPrompt can race a live clarification between its enqueue-side
	// checks and this guarded drain. Re-read the clarification ownership while
	// the guard is held so a parent question or human clarification still owns
	// the turn when the queue head is reserved. Detached bundles are allowed by
	// sessionHasLiveClarification and can therefore make progress here.
	if s.sessionHasLiveClarification(ctx, sessionID) ||
		s.sessionHasLivePendingPermission(ctx, sessionID) {
		return queueDrainSkipped
	}
	return s.drainQueuedMessageForPromptableSessionLockedWithTaskAdmissionAndIdentity(
		ctx, taskID, sessionID, identity, nil,
	)
}

// drainQueuedMessageForPromptableSessionLocked takes the next queued
// message and dispatches it for execution. Callers must ensure the session
// is ready for input first, AND must already hold sessionID's
// cancelInFlight lock — this neither acquires nor releases it. Use the
// public drainQueuedMessageForPromptableSession instead when the guard is
// not already held.
//
// Backs off without taking anything when any queued dispatch is still settling
// for this session. This covers a different dispatch already handed off,
// or an admitted-but-not-yet-dispatched steer. Send Now uses the phase-specific
// helpers to supersede only a pending automatic FIFO reservation.
func (s *Service) drainQueuedMessageForPromptableSessionLocked(ctx context.Context, sessionID string) bool {
	return s.drainQueuedMessageForPromptableSessionLockedOutcome(ctx, sessionID) == queueDrainDispatched
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedOutcome(ctx context.Context, sessionID string) queueDrainOutcome {
	return s.drainQueuedMessageForPromptableSessionLockedWithTaskAdmission(ctx, "", sessionID)
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedAsExplicitRequest(
	ctx context.Context,
	sessionID string,
) bool {
	return s.drainQueuedMessageForPromptableSessionLockedWithWakeupHoldPolicy(
		ctx, "", sessionID, nil, nil, "", true,
	) == queueDrainDispatched
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedWithTaskAdmission(
	ctx context.Context,
	taskID, sessionID string,
) queueDrainOutcome {
	return s.drainQueuedMessageForPromptableSessionLockedWithTaskAdmissionAndIdentity(
		ctx, taskID, sessionID, nil, nil,
	)
}

func (s *Service) resolveQueueDrainIdentity(
	ctx context.Context,
	taskID, sessionID string,
	identity *messagequeue.QueueSessionIdentity,
) (messagequeue.QueueSessionIdentity, bool) {
	if identity != nil {
		if identity.TaskID != taskID || identity.SessionID != sessionID {
			return messagequeue.QueueSessionIdentity{}, false
		}
		return *identity, true
	}
	queueIdentity, err := s.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
	return queueIdentity, err == nil
}

func (s *Service) resolveQueueDrainTaskID(
	ctx context.Context,
	taskID, sessionID string,
) (string, bool) {
	if taskID != "" {
		return taskID, true
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return "", false
	}
	return session.TaskID, true
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedWithTaskAdmissionAndIdentity(
	ctx context.Context,
	taskID, sessionID string,
	identity *messagequeue.QueueSessionIdentity,
	completionEffect *models.AgentDeliveryEffect,
) queueDrainOutcome {
	return s.drainQueuedMessageForPromptableSessionLockedWithTaskAdmissionIdentityAndExecution(
		ctx, taskID, sessionID, identity, completionEffect, "",
	)
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedWithRequiredExecution(
	ctx context.Context,
	sessionID, requiredExecutionID string,
) queueDrainOutcome {
	return s.drainQueuedMessageForPromptableSessionLockedWithTaskAdmissionIdentityAndExecution(
		ctx, "", sessionID, nil, nil, requiredExecutionID,
	)
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedWithTaskAdmissionIdentityAndExecution(
	ctx context.Context,
	taskID, sessionID string,
	identity *messagequeue.QueueSessionIdentity,
	completionEffect *models.AgentDeliveryEffect,
	requiredExecutionID string,
) queueDrainOutcome {
	return s.drainQueuedMessageForPromptableSessionLockedWithWakeupHoldPolicy(
		ctx, taskID, sessionID, identity, completionEffect, requiredExecutionID, false,
	)
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedWithWakeupHoldPolicy(
	ctx context.Context,
	taskID, sessionID string,
	identity *messagequeue.QueueSessionIdentity,
	completionEffect *models.AgentDeliveryEffect,
	requiredExecutionID string,
	allowWakeupHold bool,
) queueDrainOutcome {
	if s.startupRound(sessionID) != nil {
		return queueDrainSkipped
	}
	if s.builtinApplicationBlocksQueue(ctx, sessionID) {
		return queueDrainPaused
	}
	if !allowWakeupHold {
		blocked, err := s.wakeupHoldBlocksAutomaticContinuation(ctx, sessionID)
		if err != nil {
			s.logger.Warn("pausing queued prompt drain because the wakeup hold could not be read",
				zap.String("session_id", sessionID), zap.Error(err))
			return queueDrainPaused
		}
		if blocked {
			return queueDrainPaused
		}
	}

	if s.messageQueue == nil || s.isCancelInFlight(sessionID) ||
		s.isQueuedDispatchInFlight(sessionID) {
		return queueDrainSkipped
	}
	if s.sessionHasLivePendingPermission(ctx, sessionID) {
		return queueDrainSkipped
	}
	resolvedTaskID, queueIdentity, outcome, ready := s.prepareQueueDrainDispatchIdentity(
		ctx, taskID, sessionID, identity,
	)
	if !ready {
		return outcome
	}
	return s.reserveAndDispatchQueuedMessage(
		ctx, resolvedTaskID, sessionID, queueIdentity, completionEffect, requiredExecutionID,
	)
}

func (s *Service) prepareQueueDrainDispatchIdentity(
	ctx context.Context,
	taskID, sessionID string,
	identity *messagequeue.QueueSessionIdentity,
) (string, messagequeue.QueueSessionIdentity, queueDrainOutcome, bool) {
	resolvedTaskID, ok := s.resolveQueueDrainTaskID(ctx, taskID, sessionID)
	if !ok {
		return "", messagequeue.QueueSessionIdentity{}, queueDrainSkipped, false
	}
	task, err := s.repo.GetTask(ctx, resolvedTaskID)
	if err != nil {
		s.logger.Warn("failed to reload task before admission-gated queue reservation",
			zap.String("task_id", resolvedTaskID), zap.String("session_id", sessionID), zap.Error(err))
		return "", messagequeue.QueueSessionIdentity{}, queueDrainTaskAdmissionReadFailed, false
	}
	if task == nil || (!task.WIPAdmitted && task.QueuedForStepID != "") {
		return "", messagequeue.QueueSessionIdentity{}, queueDrainSkipped, false
	}
	if managedConversationBlocksQueueDispatch(task) {
		return "", messagequeue.QueueSessionIdentity{}, queueDrainPaused, false
	}
	if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
		s.logger.Info("skipping admission-gated queue reservation while session recovery is required",
			zap.String("session_id", sessionID), zap.Error(err))
		return "", messagequeue.QueueSessionIdentity{}, queueDrainSkipped, false
	}
	if s.queueDrainBlockedByDynamicRoute(ctx, sessionID) {
		return "", messagequeue.QueueSessionIdentity{}, queueDrainSkipped, false
	}
	if s.queueDrainBlockedByFixedProfile(ctx, sessionID) {
		return "", messagequeue.QueueSessionIdentity{}, queueDrainPaused, false
	}
	queueIdentity, ok := s.resolveQueueDrainIdentity(ctx, resolvedTaskID, sessionID, identity)
	if !ok {
		return "", messagequeue.QueueSessionIdentity{}, queueDrainSkipped, false
	}
	if s.resumeAttemptStore().holdsInitialPromptForSession(sessionID) {
		return "", messagequeue.QueueSessionIdentity{}, queueDrainSkipped, false
	}
	return resolvedTaskID, queueIdentity, queueDrainSkipped, true
}

func (s *Service) reserveAndDispatchQueuedMessage(
	ctx context.Context,
	taskID, sessionID string,
	queueIdentity messagequeue.QueueSessionIdentity,
	completionEffect *models.AgentDeliveryEffect,
	requiredExecutionID string,
) queueDrainOutcome {
	if _, moving := s.deferredMoveDrains.Load(queueIdentity); moving {
		return queueDrainPaused
	}
	queuedMsg, ok, autoRun, err := s.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, queueIdentity)
	if err != nil {
		return queueDrainSkipped
	}
	if !autoRun {
		return queueDrainPaused
	}
	if ok && queuedMsg != nil && completionEffect != nil {
		hasInput, inputErr := s.queuedMessageHasDispatchInput(ctx, queuedMsg)
		if hasInput && inputErr == nil {
			settleCtx := withSettledDeliverySessionStateGuardHeld(ctx)
			if err := s.settleQueuedDeliveryPredecessor(settleCtx, taskID, sessionID, completionEffect); err != nil {
				s.logger.Warn("failed to settle delivery before queued successor",
					zap.String("session_id", sessionID), zap.Error(err))
				s.requeueMessageForReservation(ctx, &queuedDispatchReservation{identity: queueIdentity}, queuedMsg, queuedMsg.QueuedBy)
				return queueDrainSkipped
			}
		}
	}
	if s.dispatchTakenQueuedMessageForSessionWithRequiredExecution(
		ctx, queueIdentity, queuedMsg, ok, requiredExecutionID,
	) {
		return queueDrainDispatched
	}
	return queueDrainSkipped
}

func managedConversationBlocksQueueDispatch(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	retained, _ := task.Metadata[models.MetaKeyManagedRetained].(bool)
	if !retained {
		return false
	}
	paused, pausedOK := task.Metadata[models.MetaKeyManagedConversationPaused].(bool)
	detached, _ := task.Metadata[models.MetaKeyManagedConversationDetached].(bool)
	return !pausedOK || paused || detached
}

// dispatchTakenQueuedMessageForSession validates the captured session
// identity, publishes status, and dispatches a taken queue entry.
func (s *Service) dispatchTakenQueuedMessageForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	ok bool,
) bool {
	return s.dispatchTakenQueuedMessageForSessionWithRequiredExecution(ctx, identity, queuedMsg, ok, "")
}

func (s *Service) dispatchTakenQueuedMessageForSessionWithRequiredExecution(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	ok bool,
	requiredExecutionID string,
) bool {
	if !ok || queuedMsg == nil {
		return false
	}
	earlyStopStale, earlyStopErr := s.workflowEarlyStopPromptIsStale(ctx, identity, queuedMsg)
	if earlyStopErr != nil {
		s.logger.Warn("failed to verify queued workflow early-stop prompt", zap.Error(earlyStopErr))
		s.requeueMessageForReservation(context.WithoutCancel(ctx), &queuedDispatchReservation{identity: identity}, queuedMsg, queuedMsg.QueuedBy)
		return false
	}
	if earlyStopStale {
		s.acknowledgeLifecycleQueueEntryForSession(ctx, identity, queuedMsg)
		return false
	}
	stale, err := s.queuedWorkflowWaitWakeIsStale(ctx, identity, queuedMsg)
	if err != nil {
		s.logger.Warn("failed to verify queued workflow notice", zap.Error(err))
		s.requeueMessageForReservation(context.WithoutCancel(ctx), &queuedDispatchReservation{identity: identity}, queuedMsg, queuedMsg.QueuedBy)
		return false
	}
	if stale {
		s.acknowledgeLifecycleQueueEntryForSession(ctx, identity, queuedMsg)
		return false
	}
	if identity.SessionIncarnationID != "" {
		current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
		if err != nil || current != identity {
			s.discardLifecycleReservationForReplacedSession(ctx, queuedMsg, identity)
			return false
		}
	}
	hasInput, inputErr := s.queuedMessageHasDispatchInput(ctx, queuedMsg)
	if inputErr != nil {
		s.logger.Warn("failed to inspect queued message input; retaining reservation",
			zap.String("session_id", identity.SessionID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(inputErr))
		if identity.SessionIncarnationID != "" {
			s.requeueMessageForReservation(ctx, &queuedDispatchReservation{identity: identity}, queuedMsg, queuedMsg.QueuedBy)
		} else {
			s.requeueMessage(ctx, queuedMsg, queuedMsg.QueuedBy)
		}
		return false
	}
	if !hasInput {
		s.logger.Warn("skipping empty queued message after transition",
			zap.String("session_id", identity.SessionID),
			zap.String("queue_id", queuedMsg.ID))
		if queuedMsg.IsDurableLifecycle() {
			s.acknowledgeLifecycleQueueEntry(ctx, identity.SessionID, queuedMsg)
		} else {
			s.publishQueueStatusEventForIdentity(ctx, identity)
		}
		return false
	}
	// Reserve entryID before handing off to the async goroutine. The worker
	// transitions this reservation to accepted under the same guard used by
	// Send Now before it performs any visible prompt side effects.
	var reservation *queuedDispatchReservation
	if identity.SessionIncarnationID != "" {
		reservation = s.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, queuedMsg.ID, queuedMsg)
	} else {
		reservation = s.markQueuedDispatchInFlightWithSourceLocked(ctx, identity.SessionID, queuedMsg.ID, queuedMsg)
	}
	if reservation != nil {
		reservation.requiredExecutionID = requiredExecutionID
	}
	// Publish after the reservation so a synchronous subscriber never sees an
	// empty queue on a session that is about to start this prompt.
	s.publishQueueStatusEventForIdentity(ctx, identity)
	if s.agentManager != nil && s.agentManager.IsPassthroughSession(ctx, identity.SessionID) {
		go s.executeQueuedPassthroughMessageWithReservation(identity, queuedMsg, reservation)
		return true
	}
	go s.executeQueuedMessageWithReservation(identity.SessionID, queuedMsg, reservation)
	return true
}

// dispatchTakenQueuedMessage keeps the source-session reservation path used by
// older queue callers and focused tests. New lifecycle code should pass the
// captured session identity to dispatchTakenQueuedMessageForSession.
func (s *Service) dispatchTakenQueuedMessage(
	ctx context.Context,
	sessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	ok bool,
) bool {
	if !ok || queuedMsg == nil {
		return false
	}
	if queuedMsg.TaskID != "" {
		if identity, err := s.messageQueue.ResolveSessionIdentity(ctx, queuedMsg.TaskID, sessionID); err == nil {
			return s.dispatchTakenQueuedMessageForSession(ctx, identity, queuedMsg, ok)
		}
	}
	s.publishQueueStatusEvent(ctx, sessionID)
	hasInput, inputErr := s.queuedMessageHasDispatchInput(ctx, queuedMsg)
	if inputErr != nil {
		s.logger.Warn("failed to inspect queued message input; retaining reservation",
			zap.String("session_id", sessionID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(inputErr))
		s.requeueMessage(ctx, queuedMsg, queuedMsg.QueuedBy)
		return false
	}
	if !hasInput {
		s.logger.Warn("discarding empty queued message after transition",
			zap.String("session_id", sessionID),
			zap.String("queue_id", queuedMsg.ID))
		if queuedMsg.IsDurableLifecycle() {
			s.acknowledgeLifecycleQueueEntry(ctx, sessionID, queuedMsg)
		}
		return false
	}
	reservation := s.markQueuedDispatchInFlightWithSourceLocked(ctx, sessionID, queuedMsg.ID, queuedMsg)
	go s.executeQueuedMessageWithReservation(sessionID, queuedMsg, reservation)
	return true
}

type passthroughRunningPreparer interface {
	PreparePassthroughRunning(sessionID string) (func(), error)
}

// deliverPassthroughPrompt writes a prompt to PTY stdin and marks the session as running.
// Uses the per-agent PlanPassthroughStdinChunks so Claude's inter-chunk SubmitDelay is
// honored here too (queued / workflow-auto-start path); other agents stay on the single
// atomic write. Config resolution is required: an unknown agent contract must not fall
// back to one unframed write, because a long prompt can be silently truncated.
//
// Callers that already hold the per-session cancellation guard must use
// PreparePassthroughRunning + writePassthroughPrompt instead (see handleAgentReady); this
// function publishes agent.running synchronously and will re-enter the guard via the event
// subscriber. Remaining callers: autoStartPassthroughPrompt (workflow auto-start) and the
// legacy non-preparer fallback in handleAgentReady.
func (s *Service) deliverPassthroughPrompt(ctx context.Context, sessionID, content string) error {
	// Mark RUNNING before any writes so concurrent PromptTask / queued-message
	// delivery is blocked by checkSessionPromptable during the inter-chunk
	// SubmitDelay window (150ms for Claude). Mark error is non-fatal.
	if err := s.agentManager.MarkPassthroughRunning(sessionID); err != nil {
		s.logger.Warn("failed to mark passthrough as running before prompt",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
	return s.writePassthroughPrompt(ctx, sessionID, content)
}

// writePassthroughPrompt writes a prompt to PTY stdin without changing runtime
// state. The ready-event path uses this after preparing the running state so it
// can publish the captured event after releasing the session guard.
func (s *Service) writePassthroughPrompt(ctx context.Context, sessionID, content string) error {
	pt, cfgErr := s.agentManager.ResolvePassthroughConfig(ctx, sessionID)
	if cfgErr != nil {
		s.logger.Warn("failed to resolve passthrough config; refusing unsafe prompt write",
			zap.String("session_id", sessionID),
			zap.Error(cfgErr))
		return fmt.Errorf("resolve passthrough config: %w", cfgErr)
	}
	for _, chunk := range agents.PlanPassthroughStdinChunks(content, pt) {
		if chunk.DelayBefore > 0 {
			timer := time.NewTimer(chunk.DelayBefore)
			select {
			case <-ctx.Done():
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				return ctx.Err()
			case <-timer.C:
			}
		}
		if err := s.agentManager.WritePassthroughStdin(ctx, sessionID, chunk.Data); err != nil {
			return fmt.Errorf("write to passthrough stdin: %w", err)
		}
	}
	return nil
}

// autoStartPassthroughPrompt writes a workflow prompt to the PTY stdin of a
// passthrough session and marks it as running. TUI agents read stdin line-by-line;
// the idle timeout fires when output stops, triggering turn complete.
func (s *Service) autoStartPassthroughPrompt(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	stepName, prompt string,
) error {
	if err := s.authorizeTaskPrompt(ctx, taskID, session.ID); err != nil {
		return err
	}
	// Direct PTY delivery bypasses PromptTask. Stamp the turn before stdin can
	// trigger readiness so a fast completion belongs to this workflow entry.
	turnID, created, _, err := s.startTurnForSessionWithOwnershipChecked(ctx, session.ID, false, nil)
	if err != nil {
		return err
	}
	if err := s.deliverPassthroughPrompt(ctx, session.ID, prompt); err != nil {
		if created {
			s.completeTurnIfCurrent(context.WithoutCancel(ctx), session.ID, turnID)
		}
		return err
	}
	s.logger.Info("auto-start: wrote prompt to passthrough stdin",
		zap.String("task_id", taskID),
		zap.String("session_id", session.ID),
		zap.String("step_name", stepName))
	return nil
}

// metaKeyUserMessageRecorded marks a queued workflow auto-start message
// whose chat-history user row was already inserted by recordAutoStartMessage
// before the prompt was queued. executeQueuedMessage reads this flag to skip
// its own CreateUserMessage and avoid the duplicate observed when PromptTask
// failed transiently and the queue was later drained via boot_ready.
const metaKeyUserMessageRecorded = "user_message_recorded"

// metaKeyWorkflowDispatchInputPresent records that the original workflow
// dispatch had effective input, including mode-generated instructions. It is
// written with the raw queue form so a recovery drain does not need to infer
// actionability from mutable session metadata.
const metaKeyWorkflowDispatchInputPresent = "workflow_dispatch_input_present"

// metaKeyWorkflowConfigMode preserves the mode that contributed effective
// input to a deferred workflow launch. The queue keeps the prompt raw and the
// mode as metadata so recovery can apply the transform exactly once.
const metaKeyWorkflowConfigMode = "workflow_config_mode"

// metaKeyWorkflowAutoStart identifies a queue entry whose prompt was composed
// by workflow entry and must be re-resolved once when the queue drains.
const metaKeyWorkflowAutoStart = "workflow_auto_start"

// MetaKeyTurnStartAlreadyProcessed marks a queued prompt whose on_turn_start
// hook already ran synchronously before queuing (see
// task/handlers.queuePromptIfRuntimeUnavailable, which queues after
// wsAddMessage already called ProcessOnTurnStart for the same user message).
// executeQueuedMessageWithReservation reads this flag to skip its own
// processOnTurnStartViaEngine call and avoid firing on_turn_start twice for
// one prompt.
const MetaKeyTurnStartAlreadyProcessed = "turn_start_already_processed"

// MetaKeyInitialTaskBriefDispatchPending marks a queued user prompt that lost
// the atomic initial-task-brief admission race. Its enqueue path must wait for
// the admitted candidate to launch before attempting a fast-path drain.
const MetaKeyInitialTaskBriefDispatchPending = "initial_task_brief_dispatch_pending"

func turnStartAlreadyProcessed(metadata map[string]interface{}) bool {
	processed, _ := metadata[MetaKeyTurnStartAlreadyProcessed].(bool)
	return processed
}

type workflowMessageOrigin struct {
	StepID    string
	StepName  string
	StepColor string
}

func workflowOriginFromStep(step *wfmodels.WorkflowStep) workflowMessageOrigin {
	if step == nil {
		return workflowMessageOrigin{}
	}
	return workflowMessageOrigin{
		StepID:    step.ID,
		StepName:  step.Name,
		StepColor: step.Color,
	}
}

func workflowMessageMetadata(planMode bool, origin workflowMessageOrigin, references []v1.EntityReference) map[string]interface{} {
	meta := NewUserMessageMeta().
		WithPlanMode(planMode).
		WithAutoStart(true).
		WithWorkflowStep(origin.StepID, origin.StepName, origin.StepColor).
		WithEntityReferences(references).
		ToMap()
	if meta == nil {
		meta = make(map[string]interface{})
	}
	meta[metaKeyWorkflowAutoStart] = true
	return meta
}

func (s *Service) resolveAutoStartPromptContext(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) (bool, *models.Task, bool, bool, bool, error) {
	isOfficeTask, err := s.lookupOfficeTask(ctx, taskID)
	if err != nil {
		return false, nil, false, false, false, fmt.Errorf("resolve MCP mode for workflow auto-start: %w", err)
	}
	if isOfficeTask {
		return true, nil, false, false, false, nil
	}

	taskForPrompt, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return false, nil, false, false, false, fmt.Errorf("load task for autopilot prompt: %w", err)
	}
	configMode, _ := session.Metadata["config_mode"].(bool)
	includeCanvasGuidance := false
	includeHomeCardGuidance := false
	if !session.IsPassthrough && !configMode {
		includeCanvasGuidance, err = s.taskSessionCanvasGuidanceEnabled(ctx, taskID, session, true)
		if err != nil {
			return false, nil, false, false, false, fmt.Errorf("resolve canvas prompt capability for workflow auto-start: %w", err)
		}
		includeHomeCardGuidance, err = s.taskSessionHomeCardGuidanceEnabled(ctx, taskID, session, true)
		if err != nil {
			return false, nil, false, false, false, fmt.Errorf("resolve Home card prompt capability for workflow auto-start: %w", err)
		}
	}
	if session.State != models.TaskSessionStateCreated {
		return false, taskForPrompt, false, includeCanvasGuidance, includeHomeCardGuidance, nil
	}

	if configMode {
		return false, taskForPrompt, false, includeCanvasGuidance, includeHomeCardGuidance, nil
	}
	titleOwner, err := s.ClaimTaskTitleSession(ctx, taskID, session.ID)
	if err != nil {
		return false, nil, false, false, false, fmt.Errorf("claim task title for workflow auto-start: %w", err)
	}
	return false, taskForPrompt, titleOwner, includeCanvasGuidance, includeHomeCardGuidance, nil
}

// handleCreatedAutoStartLaunchFailure preserves a workflow prompt when the
// created-session launch loses a concurrent-start race. The prompt was already
// recorded in chat history, so queueing it is the only way to deliver it after
// the session becomes ready. If queueing is not applicable or fails, restore
// the hand-off message that was taken before the prompt was merged.
func (s *Service) handleCreatedAutoStartLaunchFailure(
	ctx context.Context,
	taskID, sessionID, stepName, prompt string,
	launchErr error,
	planMode, shouldQueueIfBusy, userMessageRecorded bool,
	attachments []v1.MessageAttachment,
	origin workflowMessageOrigin,
	references []v1.EntityReference,
	takenMsg *messagequeue.QueuedMessage,
	handoffText string,
	initialCreatePromptPassthrough bool,
) {
	queueCtx := ctx
	if initialCreatePromptPassthrough {
		queueCtx = withInitialCreatePromptPassthroughQueue(ctx)
	}
	promptQueued := false
	if isFixedProfileSuspendedError(launchErr) || (shouldQueueIfBusy && (isAgentAlreadyRunningError(launchErr) ||
		isSessionBusyError(launchErr) || isTransientPromptError(launchErr))) {
		if queueErr := s.queueAutoStartPrompt(
			queueCtx, taskID, sessionID, prompt, planMode,
			attachments, origin, userMessageRecorded, references, handoffText,
		); queueErr != nil {
			s.logger.Warn("failed to queue auto-start prompt after launch failure",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("step_name", stepName),
				zap.Error(queueErr))
		} else {
			promptQueued = true
		}
	}
	if !promptQueued && takenMsg != nil {
		s.requeueMessage(ctx, takenMsg, takenMsg.QueuedBy)
	}
}

// handoffOnce claims the completion-handoff carry token addressed to step,
// through the caller's shared per-step-entry stepHandoffOnce, so a
// replacement launch after this attempt reuses the same handoff text. Pass
// nil when the caller is not part of a step-entry dispatch (e.g. tests
// exercising this function directly) — resolveStepHandoffText treats a nil
// once as "never claim".
func (s *Service) autoStartStepPrompt(
	ctx context.Context,
	taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep, prompt string,
	planMode bool,
	shouldQueueIfBusy bool,
	handoffOnce *stepHandoffOnce,
) error {
	return s.autoStartStepPromptWithPromptContext(
		ctx, taskID, session, step, prompt, planMode, shouldQueueIfBusy, handoffOnce, "",
	)
}

type autoStartStepPromptState struct {
	ctx                            context.Context
	taskID                         string
	session                        *models.TaskSession
	sessionID                      string
	step                           *wfmodels.WorkflowStep
	stepName                       string
	cancellationFence              *promptCancellationFence
	prompt                         string
	agentPrompt                    string
	effectiveAgentPrompt           string
	recordedPrompt                 string
	dispatchPrompt                 string
	planMode                       bool
	shouldQueueIfBusy              bool
	origin                         workflowMessageOrigin
	takenMsg                       *messagequeue.QueuedMessage
	queuedHandoff                  string
	initialCreatePromptPassthrough bool
	queueCtx                       context.Context
	attachments                    []v1.MessageAttachment
	references                     []v1.EntityReference
	handoffForQueue                string
	promptReferenceContext         string
	dispatchInputPresent           bool
	userMessageRecorded            bool
	autoStartTurnID                string
	autoStartTurnCreated           bool
	createdAdmission               *workflowStartPromptAttempt
	createdHandoffRequeue          sync.Once
}

func (s *Service) autoStartStepPromptWithPromptContext(
	ctx context.Context,
	taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep, prompt string,
	planMode bool,
	shouldQueueIfBusy bool,
	handoffOnce *stepHandoffOnce,
	promptReferenceContext string,
) error {
	// A denied prompt must leave the queued handoff and step handoff unclaimed.
	if err := s.authorizeTaskPrompt(ctx, taskID, session.ID); err != nil {
		return err
	}
	state, actionable, err := s.prepareAutoStartStepPrompt(
		ctx, taskID, session, step, prompt, planMode, shouldQueueIfBusy, handoffOnce, promptReferenceContext,
	)
	if err != nil || !actionable {
		return err
	}
	return s.dispatchAutoStartStepPrompt(state)
}

func (s *Service) prepareAutoStartStepPrompt(
	ctx context.Context,
	taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep, prompt string,
	planMode, shouldQueueIfBusy bool,
	handoffOnce *stepHandoffOnce,
	promptReferenceContext string,
) (*autoStartStepPromptState, bool, error) {
	state := &autoStartStepPromptState{
		ctx: ctx, taskID: taskID, session: session, sessionID: session.ID, step: step, prompt: prompt,
		planMode: planMode, shouldQueueIfBusy: shouldQueueIfBusy, promptReferenceContext: promptReferenceContext,
		cancellationFence: s.captureAutoStartCancellationFence(ctx, taskID, session.ID),
		origin:            workflowOriginFromStep(step),
	}
	state.stepName = state.origin.StepName
	state.takenMsg, state.prompt, state.attachments, state.references, state.queuedHandoff =
		s.takeAndMergeHandoffMessage(ctx, state.sessionID, state.prompt)
	if state.takenMsg != nil {
		var intentErr error
		state.ctx, intentErr = s.prepareQueuedBuiltinIntent(state.ctx, state.takenMsg)
		if intentErr != nil {
			s.requeueAutoStartStepMessage(state)
			return nil, false, intentErr
		}
	}
	state.initialCreatePromptPassthrough = state.takenMsg != nil &&
		initialCreatePromptPassthroughQueued(state.takenMsg.Metadata)
	state.queueCtx = state.ctx
	if state.initialCreatePromptPassthrough {
		state.queueCtx = withInitialCreatePromptPassthroughQueue(state.ctx)
	}
	state.agentPrompt = AppendEntityReferenceContext(state.prompt, state.references)
	state.effectiveAgentPrompt = s.effectivePromptForSession(state.sessionID, state.agentPrompt, planMode, session)
	if strings.TrimSpace(state.effectiveAgentPrompt) == "" && len(state.attachments) == 0 &&
		state.queuedHandoff == "" && state.session.State != models.TaskSessionStateCreated {
		return state, false, nil
	}

	handoffText := s.resolveStepHandoffText(ctx, handoffOnce, taskID, step.ID, true)
	if state.queuedHandoff != "" {
		state.agentPrompt = appendStepHandoffToPrompt(state.agentPrompt, state.queuedHandoff)
		state.effectiveAgentPrompt = appendStepHandoffToPrompt(state.effectiveAgentPrompt, state.queuedHandoff)
	}
	state.agentPrompt = appendStepHandoffToPrompt(state.agentPrompt, handoffText)
	state.effectiveAgentPrompt = appendStepHandoffToPrompt(state.effectiveAgentPrompt, handoffText)
	state.handoffForQueue = joinStepHandoffText(state.queuedHandoff, handoffText)

	var err error
	state.recordedPrompt, state.dispatchPrompt, err = s.composeAutoStartStepPrompts(state)
	if err != nil {
		s.requeueAutoStartStepMessage(state)
		return nil, false, err
	}
	state.dispatchInputPresent = strings.TrimSpace(state.recordedPrompt) != "" ||
		strings.TrimSpace(state.dispatchPrompt) != "" || len(state.attachments) > 0
	return state, true, nil
}

func (s *Service) composeAutoStartStepPrompts(
	state *autoStartStepPromptState,
) (string, string, error) {
	recordedPrompt := state.effectiveAgentPrompt
	dispatchPrompt := state.agentPrompt
	titleOwner := false
	isOfficeTask := false
	includeCanvasGuidance := false
	includeHomeCardGuidance := false
	var taskForPrompt *models.Task
	needsRuntimeContext := state.session.State == models.TaskSessionStateCreated ||
		(state.step != nil && state.step.HasOnEnterAction(wfmodels.OnEnterResetAgentContext))
	if needsRuntimeContext {
		var contextErr error
		isOfficeTask, taskForPrompt, titleOwner, includeCanvasGuidance, includeHomeCardGuidance, contextErr =
			s.resolveAutoStartPromptContext(state.ctx, state.taskID, state.session)
		if contextErr != nil {
			return "", "", contextErr
		}
		state.ctx, contextErr = s.prepareBuiltinPromptContext(state.ctx, state.taskID, state.session)
		if contextErr != nil {
			return "", "", contextErr
		}
	}
	var pullRequestTargetContext string
	if needsRuntimeContext {
		recordedPrompt, pullRequestTargetContext = s.addTaskPullRequestTargetContext(
			state.ctx, state.taskID, recordedPrompt, state.session.IsPassthrough,
		)
		dispatchPrompt, _ = s.addTaskPullRequestTargetContext(
			state.ctx, state.taskID, dispatchPrompt, state.session.IsPassthrough,
		)
	}
	recordedPrompt, dispatchPrompt = s.injectAutoStartRuntimeContext(
		state, recordedPrompt, dispatchPrompt, isOfficeTask, taskForPrompt,
		titleOwner, includeCanvasGuidance, includeHomeCardGuidance, pullRequestTargetContext,
	)
	return recordedPrompt, dispatchPrompt, nil
}

func (s *Service) injectAutoStartRuntimeContext(
	state *autoStartStepPromptState,
	recordedPrompt, dispatchPrompt string,
	isOfficeTask bool,
	taskForPrompt *models.Task,
	titleOwner, includeCanvasGuidance, includeHomeCardGuidance bool,
	pullRequestTargetContext string,
) (string, string) {
	if state.step == nil || (state.session.State != models.TaskSessionStateCreated &&
		!state.step.HasOnEnterAction(wfmodels.OnEnterResetAgentContext)) ||
		state.session.IsPassthrough || (state.agentPrompt == "" && len(state.attachments) == 0) {
		return recordedPrompt, dispatchPrompt
	}
	configMode, _ := state.session.Metadata["config_mode"].(bool)
	referenceContext := EntityReferenceContext(state.references)
	if isOfficeTask {
		officeOptions := sysprompt.OfficeContextOptions{
			IncludePostMessageTool: s.postMessageGuidance(state.ctx, state.taskID, state.sessionID),
			BuiltinPackages:        preparedBuiltinPackages(state.ctx, state.taskID, state.sessionID),
		}
		return sysprompt.InjectOfficeContextWithPackages(
				state.taskID, state.sessionID, recordedPrompt, officeOptions,
				referenceContext, pullRequestTargetContext, state.promptReferenceContext,
			),
			sysprompt.InjectOfficeContextWithPackages(
				state.taskID, state.sessionID, dispatchPrompt, officeOptions,
				referenceContext, pullRequestTargetContext, state.promptReferenceContext,
			)
	}
	options := sysprompt.KandevContextOptions{
		BuiltinPackages:                  preparedBuiltinPackages(state.ctx, state.taskID, state.sessionID),
		IncludeCoordinatorTaskControls:   !configMode,
		IncludeTaskTitleTool:             !configMode && titleOwner,
		IncludeCanvasGuidance:            includeCanvasGuidance,
		IncludeHomeCardGuidance:          includeHomeCardGuidance,
		IncludeTaskChangeRequestGuidance: !configMode,
		IncludeWorktreeAdoption:          s.worktreeAdoptionGuidance(state.ctx, state.taskID, state.sessionID),
		Autopilot:                        taskForPrompt != nil && taskForPrompt.Autopilot,
		IncludeUserQuestionTool:          taskForPrompt == nil || !taskForPrompt.Autopilot,
		IncludeParentQuestionTool:        taskForPrompt != nil && taskForPrompt.Autopilot && taskForPrompt.ParentID != "",
		IncludePostMessageTool:           s.postMessageGuidance(state.ctx, state.taskID, state.sessionID),
	}
	if taskForPrompt != nil {
		options.WorkspaceID = taskForPrompt.WorkspaceID
	}
	return sysprompt.InjectKandevContextWithOptions(
			state.taskID, state.sessionID, recordedPrompt, options,
			referenceContext, pullRequestTargetContext, state.promptReferenceContext,
		),
		sysprompt.InjectKandevContextWithOptions(
			state.taskID, state.sessionID, dispatchPrompt, options,
			referenceContext, pullRequestTargetContext, state.promptReferenceContext,
		)
}

func (s *Service) dispatchAutoStartStepPrompt(state *autoStartStepPromptState) error {
	if state.shouldQueueIfBusy {
		queued, err := s.queueAutoStartPromptIfRunning(
			state.queueCtx, state.taskID, state.session, state.prompt, state.planMode,
			state.attachments, state.origin, false, state.references, state.handoffForQueue,
		)
		if err != nil {
			s.requeueAutoStartStepMessage(state)
			return err
		}
		if queued {
			return nil
		}
	}

	state.userMessageRecorded, state.autoStartTurnID, state.autoStartTurnCreated = s.recordAutoStartMessage(
		state.ctx, state.taskID, state.sessionID, state.recordedPrompt,
		state.planMode, state.origin, state.references, state.attachments,
	)
	if state.initialCreatePromptPassthrough && state.session.IsPassthrough &&
		state.session.State != models.TaskSessionStateCreated {
		s.armInitialCreatePromptPassthrough(
			state.ctx, state.session, s.initialCreatePromptCurrentTurnID(state.ctx, state.sessionID),
		)
	}
	if state.session.State == models.TaskSessionStateCreated {
		return s.launchCreatedAutoStartStepPrompt(state)
	}
	return s.retryAutoStartStepPrompt(state)
}

func (s *Service) launchCreatedAutoStartStepPrompt(state *autoStartStepPromptState) error {
	lock, release := s.acquireCancelInFlightGuard(state.sessionID)
	lock.Lock()
	fresh, reloadErr := s.repo.GetTaskSession(state.ctx, state.sessionID)
	if reloadErr != nil {
		lock.Unlock()
		release()
		s.requeueAutoStartStepMessage(state)
		return reloadErr
	}
	if fresh == nil || isTerminalSessionState(fresh.State) {
		lock.Unlock()
		release()
		s.requeueAutoStartStepMessage(state)
		return newWorkflowAutoStartSessionTerminalizedError(fresh)
	}
	if fresh.State != models.TaskSessionStateCreated {
		lock.Unlock()
		release()
		return s.continueAutoStartAfterCreatedStateLost(state, fresh)
	}
	var releaseOnce sync.Once
	heldRelease := func() {
		releaseOnce.Do(func() {
			lock.Unlock()
			release()
		})
	}
	defer heldRelease()

	s.logger.Info("auto-start: session is CREATED, launching agent via StartCreatedSession",
		zap.String("task_id", state.taskID),
		zap.String("session_id", state.sessionID),
		zap.String("step_name", state.stepName))
	queueIdentity, workflowEntry, workflowEntryRequired, captureErr :=
		s.captureWorkflowStartPromptAdmission(state.ctx, state.taskID, fresh)
	if captureErr != nil {
		s.requeueAutoStartStepMessage(state)
		return captureErr
	}
	workflowAttempt := newWorkflowStartPromptAttemptWithAdmission(
		state.taskID, state.sessionID, state.origin, state.prompt, state.planMode,
		state.attachments, state.references, state.handoffForQueue, state.userMessageRecorded,
		state.dispatchInputPresent, queueIdentity, workflowEntry, workflowEntryRequired,
	)
	workflowAttempt.workflowEntryRequired = workflowEntryRequired
	workflowAttempt.cancellationFence = state.cancellationFence
	state.createdAdmission = workflowAttempt
	workflowAttempt.configMode, _ = fresh.Metadata["config_mode"].(bool)
	launchCtx := withWorkflowStartPromptAttempt(
		withWorkflowRequiredSessionState(state.ctx, models.TaskSessionStateCreated), workflowAttempt,
	)
	execution, err := s.startCreatedSessionWithComposedPromptAndLifecycleOwnership(
		launchCtx, state.taskID, state.sessionID, state.session.AgentProfileID,
		state.recordedPrompt, state.agentPrompt, state.promptReferenceContext,
		true, state.planMode, true, state.initialCreatePromptPassthrough, state.attachments, state.references, false,
		s.handoffLaunchOptions(state.ctx, state.takenMsg, false),
	)
	if execution == nil {
		workflowAttempt.retire()
	}
	if isCreatedStateLostError(err) {
		workflowAttempt.retire()
		heldRelease()
		latest, reloadErr := s.repo.GetTaskSession(state.ctx, state.sessionID)
		if reloadErr != nil {
			s.requeueAutoStartStepMessage(state)
			return reloadErr
		}
		return s.continueAutoStartAfterCreatedStateLost(state, latest)
	}
	if err != nil {
		workflowAttempt.retire()
		if s.autoStartCancellationFenceChanged(state) {
			s.requeueAutoStartStepMessage(state)
			return nil
		}
		s.handleCreatedAutoStartLaunchFailure(
			state.ctx, state.taskID, state.sessionID, state.stepName, state.prompt, err,
			state.planMode, state.shouldQueueIfBusy, state.userMessageRecorded,
			state.attachments, state.origin, state.references, state.takenMsg,
			state.handoffForQueue, state.initialCreatePromptPassthrough,
		)
	}
	return err
}

// A merged handoff still belongs to the queue attempt that reserved it.
func (s *Service) handoffLaunchOptions(ctx context.Context, msg *messagequeue.QueuedMessage, lockHeld bool) startCreatedSessionOptions {
	options := startCreatedSessionOptions{lifecycleLockHeld: lockHeld}
	protocol, id, hash := msg.DeliverySubmission()
	if id == "" || msg.IsDurableDelivery() {
		return options
	}
	options.deliveryProtocol, options.deliverySubmissionID, options.deliveryPayloadHash = protocol, id, hash
	options.deliveryClaimUpdater = s.queueDeliveryUpdater(msg)
	options.onInitialPromptAdmissionFailed = func(error) {
		s.restoreQueuedMessage(ctx, msg)
	}
	options.onInitialPromptAccepted = func(string) {
		if mode, _, _ := msg.DeliverySubmission(); mode == messagequeue.DeliveryProtocolLegacy {
			s.acknowledgeOrdinaryQueueEntry(ctx, msg.SessionID, msg)
		}
	}
	return options
}

func (s *Service) autoStartPromptOptions(state *autoStartStepPromptState) promptTaskOptions {
	options := promptTaskOptions{
		requireNonterminalSession: true,
		promptAlreadyComposed:     true,
		fallbackLaunchPrompt:      state.recordedPrompt,
		fallbackRetryPrompt:       state.dispatchPrompt,
		promptReferenceContext:    state.promptReferenceContext,
		beforeDispatch:            autoStartStepPromptAdmissionFromContext(state.ctx),
		beforeProviderAdmission:   autoStartStepPromptAdmissionFromContext(state.ctx),
		expectedSessionIdentity:   createdAutoStartSessionIdentity(state),
		cancellationFence:         createdAutoStartCancellationFence(state),
	}
	if state.step != nil && state.step.AutoAdvanceRequiresSignal {
		options.workflowEndpointHold = func(ctx context.Context, reason string) error {
			return s.holdAutoStartPromptAtWorkflowEntry(ctx, state, reason)
		}
		if state.autoStartTurnCreated {
			options.workflowEndpointHoldTurnID = state.autoStartTurnID
		}
	}
	msg := state.takenMsg
	if protocol, id, hash := msg.DeliverySubmission(); id != "" && !msg.IsDurableDelivery() {
		options.deliveryProtocol, options.deliverySubmissionID, options.deliveryPayloadHash = protocol, id, hash
		options.deliveryClaimUpdater = s.queueDeliveryUpdater(msg)
		// The outer fallback retains the handoff and owns restoration on failure.
		options.disableDispatchRetry = true
		options.afterDispatch = s.queuedMessageAfterDispatch(state.ctx, msg, false)
	}
	return options
}

func (s *Service) retryAutoStartStepPrompt(state *autoStartStepPromptState) error {
	const maxRetryAttempts = 5
	for attempt := 1; attempt <= maxRetryAttempts; attempt++ {
		options := s.autoStartPromptOptions(state)
		_, err := s.promptTask(
			state.ctx, state.taskID, state.sessionID, state.dispatchPrompt, "",
			state.planMode, state.attachments, false, launchOriginAutomatic, options)
		var accepted *acceptedPromptDispatchError
		if options.deliveryClaimUpdater != nil && (err == nil || errors.As(err, &accepted)) {
			s.acknowledgeOrdinaryQueueEntry(state.ctx, state.sessionID, state.takenMsg)
			return err
		}
		stop, result := s.handleAutoStartPromptAttemptError(state, err)
		if stop {
			return result
		}
		if attempt == maxRetryAttempts {
			s.requeueAutoStartStepMessage(state)
			return err
		}
		delay := time.Duration(50*(1<<(attempt-1))) * time.Millisecond
		select {
		case <-state.ctx.Done():
			s.requeueAutoStartStepMessage(state)
			return fmt.Errorf("auto-start context canceled: %w", state.ctx.Err())
		case <-time.After(delay):
		}
	}
	return nil
}

func (s *Service) handleAutoStartPromptAttemptError(
	state *autoStartStepPromptState,
	err error,
) (bool, error) {
	if err == nil {
		return true, nil
	}
	if errors.Is(err, errWorkflowEndpointPromptHeld) {
		return true, nil
	}
	if s.autoStartCancellationFenceChanged(state) {
		s.requeueAutoStartStepMessage(state)
		return true, nil
	}
	if isCreatedAutoStartContinuationSuperseded(state.ctx, err) {
		s.requeueAutoStartStepMessage(state)
		return true, nil
	}
	if errors.Is(err, errWorkflowAutoStartSessionTerminalized) {
		s.requeueAutoStartStepMessage(state)
		return true, err
	}
	if _, id, _ := state.takenMsg.DeliverySubmission(); id != "" && !state.takenMsg.IsDurableDelivery() {
		refusal, seamRefused := isSeam3Refusal(err)
		if IsMessageTurnCapacityRefusal(err) || (seamRefused && !refusal.deferred) {
			return true, s.deferHandoffForCapacity(state)
		}
	}
	if isFixedProfileSuspendedError(err) {
		return true, s.queueOrRestoreAutoStartPrompt(state)
	}
	if refusal, ok := isSeam3Refusal(err); ok {
		if !refusal.deferred {
			s.requeueAutoStartStepMessage(state)
		}
		return true, err
	}
	if errors.Is(err, executor.ErrExecutionNotFound) {
		s.logger.Warn("auto-start: PromptTask hit missing execution; falling back to fresh launch",
			zap.String("task_id", state.taskID),
			zap.String("session_id", state.sessionID),
			zap.String("step_name", state.stepName))
		fallbackErr := s.fallbackFreshLaunchOnMissingExecution(
			state.ctx, state.taskID, state.sessionID, state.recordedPrompt, true,
			state.dispatchPrompt, state.planMode, state.promptReferenceContext,
			state.initialCreatePromptPassthrough, state.takenMsg, state.attachments, state.references, false,
		)
		if s.autoStartCancellationFenceChanged(state) {
			s.requeueAutoStartStepMessage(state)
			return true, nil
		}
		return true, fallbackErr
	}
	if isAgentAlreadyRunningError(err) && state.shouldQueueIfBusy {
		return true, s.queueOrRestoreAutoStartPrompt(state)
	}
	if !isSessionBusyError(err) && !isTransientPromptError(err) && !isSessionResetInProgressError(err) {
		s.requeueAutoStartStepMessage(state)
		return true, err
	}
	if state.shouldQueueIfBusy {
		return true, s.queueOrRestoreAutoStartPrompt(state)
	}
	return false, err
}

// Restore the merged input at the reserved FIFO position. The queue owns
// retry so there must be no independent prompt replay for this attempt.
func (s *Service) deferHandoffForCapacity(state *autoStartStepPromptState) error {
	msg := *state.takenMsg
	msg.Content, msg.PlanMode, msg.QueuedBy = state.prompt, state.planMode, messagequeue.QueuedByWorkflow
	msg.Attachments = toQueuedAttachments(state.attachments)
	meta, err := autoStartQueueMetadata(state.queueCtx, state.taskID, state.sessionID, state.planMode,
		state.origin, state.userMessageRecorded, state.references, state.handoffForQueue)
	if err != nil {
		s.requeueAutoStartStepMessage(state)
		return err
	}
	msg.Metadata = meta
	ctx := context.WithoutCancel(state.queueCtx)
	if err := s.retryQueuedRecoveryMutation(ctx, func(ctx context.Context) error {
		_, err := s.messageQueue.RestoreMessage(ctx, &msg)
		return err
	}); err != nil {
		return err
	}
	s.RegisterMessageCapacityWait(ctx, msg.TaskID, msg.SessionID, msg.ID)
	return nil
}

func (s *Service) queueOrRestoreAutoStartPrompt(state *autoStartStepPromptState) error {
	if autoStartStepPromptAdmissionFromContext(state.queueCtx) != nil {
		err := s.queueCreatedAutoStartContinuation(state)
		if err != nil {
			s.requeueAutoStartStepMessage(state)
			if isCreatedAutoStartContinuationSuperseded(state.ctx, err) {
				return nil
			}
		}
		return err
	}
	if err := s.queueAutoStartPrompt(
		state.queueCtx, state.taskID, state.sessionID, state.prompt, state.planMode,
		state.attachments, state.origin, state.userMessageRecorded, state.references, state.handoffForQueue,
	); err != nil {
		s.requeueAutoStartStepMessage(state)
		return err
	}
	return nil
}

func (s *Service) requeueAutoStartStepMessage(state *autoStartStepPromptState) {
	requeue := func() {
		if state.takenMsg != nil {
			s.requeueMessage(state.ctx, state.takenMsg, state.takenMsg.QueuedBy)
		}
	}
	if autoStartStepPromptAdmissionFromContext(state.ctx) != nil {
		state.createdHandoffRequeue.Do(requeue)
		return
	}
	requeue()
}

// fallbackFreshLaunchOnMissingExecution recovers from a PromptTask that returned
// ErrExecutionNotFound — the session's stored AgentExecutionID points at an
// execution the lifecycle manager doesn't have, so the resume path is dead.
// Clear the stale ID, flip state to CREATED, and relaunch with prompt.
// promptAlreadyComposed routes the relaunch through the composed-prompt seam
// (startCreatedSessionWithComposedPrompt, with retryPrompt as its raw dispatch
// value) instead of the public StartCreatedSession, so a caller that already
// composed prompt itself (e.g. appending a claimed step handoff) is not
// recomposed from the destination step's own template — which discards
// everything it was passed when that template lacks {{task_prompt}}. Callers
// that have not composed the prompt pass promptAlreadyComposed=false and an
// empty retryPrompt. On further failure, the queued message is restored so a
// manual retry recovers it.
func (s *Service) fallbackFreshLaunchOnMissingExecution(
	ctx context.Context,
	taskID, sessionID, prompt string,
	promptAlreadyComposed bool,
	retryPrompt string,
	planMode bool,
	promptReferenceContext string,
	initialCreatePromptPassthrough bool,
	takenMsg *messagequeue.QueuedMessage,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferencesPrepared bool,
) error {
	return s.fallbackFreshLaunchOnMissingExecutionWithLifecycleOwnership(
		ctx, taskID, sessionID, prompt, promptAlreadyComposed, retryPrompt, planMode,
		promptReferenceContext, initialCreatePromptPassthrough, takenMsg, attachments,
		references, promptReferencesPrepared, false, false,
	)
}

func (s *Service) fallbackFreshLaunchOnMissingExecutionWithLifecycleOwnership(
	ctx context.Context,
	taskID, sessionID, prompt string,
	promptAlreadyComposed bool,
	retryPrompt string,
	planMode bool,
	promptReferenceContext string,
	initialCreatePromptPassthrough bool,
	takenMsg *messagequeue.QueuedMessage,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferencesPrepared bool,
	lifecycleLockHeld bool,
	continuesConversation bool,
) error {
	requeue := func() {
		if restoreAutoStartStepPromptHandoff(ctx) {
			return
		}
		if takenMsg != nil {
			s.requeueMessage(ctx, takenMsg, takenMsg.QueuedBy)
		}
	}

	fresh, err := s.resetSessionForFreshFallbackWithAdmission(ctx, taskID, sessionID)
	if err != nil {
		requeue()
		return err
	}

	var launchErr error
	launchCtx := withWorkflowRequiredSessionState(ctx, models.TaskSessionStateCreated)
	launchOptions := s.handoffLaunchOptions(ctx, takenMsg, lifecycleLockHeld)
	launchOptions.continuesConversation = continuesConversation
	if promptAlreadyComposed {
		_, launchErr = s.startCreatedSessionWithComposedPromptAndLifecycleOwnership(
			launchCtx, taskID, sessionID, fresh.AgentProfileID,
			prompt, retryPrompt, promptReferenceContext,
			true, planMode, true, initialCreatePromptPassthrough, attachments, references,
			promptReferencesPrepared, launchOptions,
		)
	} else {
		_, launchErr = s.startCreatedSession(
			launchCtx, taskID, sessionID, fresh.AgentProfileID,
			prompt, true, planMode, true, attachments, references, promptReferenceContext, launchOptions,
		)
	}
	if launchErr != nil {
		s.logger.Error("auto-start fallback: fresh launch failed",
			zap.String("session_id", sessionID), zap.Error(launchErr))
		requeue()
		return launchErr
	}
	return nil
}

func (s *Service) resetSessionForFreshFallback(
	ctx context.Context,
	sessionID string,
) (*models.TaskSession, error) {
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	fresh, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Error("auto-start fallback: failed to load session",
			zap.String("session_id", sessionID), zap.Error(err))
		return nil, err
	}
	if fresh == nil {
		return nil, fmt.Errorf("auto-start fallback: session %q is nil", sessionID)
	}
	if isTerminalSessionState(fresh.State) {
		return nil, &executor.SessionStateSupersededError{
			SessionID: fresh.ID,
			State:     fresh.State,
		}
	}

	reset := *fresh
	reset.State = models.TaskSessionStateCreated
	reset.UpdatedAt = time.Now().UTC()
	if err := s.persistFullTaskSessionIfCurrent(ctx, &reset, fresh.State); err != nil {
		s.logger.Error("auto-start fallback: failed to reset session for fresh launch",
			zap.String("session_id", sessionID), zap.Error(err))
		return nil, err
	}

	// Drop the executors_running row only after the guarded state reset wins.
	// The next StartCreatedSession takes the full LaunchAgent path and creates a
	// fresh row via lifecycle.persistExecutorRunning.
	if delErr := s.repo.DeleteExecutorRunningBySessionID(ctx, sessionID); delErr != nil &&
		!errors.Is(delErr, models.ErrExecutorRunningNotFound) {
		s.logger.Warn("auto-start fallback: failed to clear executors_running for fresh launch",
			zap.String("session_id", sessionID), zap.Error(delErr))
	}
	return &reset, nil
}

// takeAndMergeHandoffMessage drains an Auto-run-enabled hand-off message for
// the session (set by handleMoveTask via move_task_kandev or by
// drainQueuedMessageForPromptableSession) and merges its content + attachments
// into the auto-start prompt. Paused queues keep the hand-off parked. Returns
// the original queued message (so terminal failure paths can re-queue it via
// requeueMessage), merged prompt, converted attachments, and structurally
// normalized references.
func (s *Service) takeAndMergeHandoffMessage(ctx context.Context, sessionID, basePrompt string) (*messagequeue.QueuedMessage, string, []v1.MessageAttachment, []v1.EntityReference, string) {
	if s.messageQueue == nil {
		return nil, basePrompt, nil, nil, ""
	}
	msg, ok := s.messageQueue.TakeQueuedIfAutoRun(ctx, sessionID)
	queuedHandoff := ""
	if msg != nil {
		queuedHandoff = stepHandoffFromQueuedMetadata(msg.Metadata)
	}
	if !ok || msg == nil {
		return nil, basePrompt, nil, nil, ""
	}
	if msg.Content == "" && len(msg.Attachments) == 0 && queuedHandoff == "" {
		s.logger.Warn("discarding empty hand-off queue entry",
			zap.String("session_id", sessionID),
			zap.String("queue_id", msg.ID))
		return nil, basePrompt, nil, nil, ""
	}
	prompt := basePrompt
	if msg.Content != "" {
		prompt = basePrompt + "\n\n" + msg.Content
	}
	var attachments []v1.MessageAttachment
	if len(msg.Attachments) > 0 {
		attachments = make([]v1.MessageAttachment, 0, len(msg.Attachments))
		for _, a := range msg.Attachments {
			attachments = append(attachments, v1.MessageAttachment{
				Type:      a.Type,
				CommentID: a.CommentID, AttachmentID: a.AttachmentID,
				Data:         a.Data,
				MimeType:     a.MimeType,
				Name:         a.Name,
				SizeBytes:    a.SizeBytes,
				DeliveryMode: a.DeliveryMode,
			})
		}
	}
	s.publishQueueStatusEvent(ctx, sessionID)
	references := entityrefs.NormalizePersisted(msg.Metadata[messagequeue.MetadataEntityReferences])
	return msg, prompt, attachments, references, queuedHandoff
}

// recordAutoStartMessage creates a user message for a workflow auto-start prompt
// so it appears in the chat history. The prompt content includes system-injected
// tags which are stripped when displayed to users via ToAPI().
// Returns true when the chat row was successfully inserted, false otherwise
// (messageCreator nil, no prompt or attachment, or DB write failure). Callers
// that queue the prompt after this call must pass the return value to
// queueAutoStartPrompt as userMessageRecorded, so the drain side only skips
// CreateUserMessage when the write actually succeeded.
func (s *Service) recordAutoStartMessage(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode bool,
	origin workflowMessageOrigin,
	references []v1.EntityReference,
	attachments []v1.MessageAttachment,
) (bool, string, bool) {
	if s.messageCreator == nil || (prompt == "" && len(attachments) == 0) {
		return false, "", false
	}
	turnID, createdTurn := s.turnForAutoStartMessage(ctx, sessionID)
	// auto_start tags this seed prompt as automation-originated so the
	// github cleanup filter (HasUserAuthoredMessage) skips it — without
	// this tag, a workflow auto-start fired on a PR-watch task makes the
	// task look user-authored and the cleanup loop preserves it on merge,
	// re-creating the exact pileup the cleanup_policy work fixes.
	// workflow_auto_start is the original tag this function set; preserved
	// for any consumer reading it directly.
	metaMap := workflowMessageMetadata(planMode, origin, references)
	if len(attachments) > 0 {
		metaMap["attachments"] = attachments
	}
	if err := s.messageCreator.CreateUserMessage(ctx, taskID, prompt, sessionID, turnID, metaMap); err != nil {
		s.logger.Error("failed to create auto-start user message",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false, turnID, createdTurn
	}
	return true, turnID, createdTurn
}

// turnForAutoStartMessage returns the session's turn and whether this call
// created it. getActiveTurnID also creates a missing turn but does not report it.
func (s *Service) turnForAutoStartMessage(ctx context.Context, sessionID string) (string, bool) {
	activeTurnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err == nil && activeTurnID == "" && s.reservedPromptTurnID(sessionID) == "" {
		if turnID, created := s.startTurnForSessionWithOwnership(ctx, sessionID); turnID != "" {
			return turnID, created
		}
	}
	return s.getActiveTurnID(sessionID), false
}

// queueAutoStartPromptIfRunning queues the workflow auto-start prompt only
// when the session is currently RUNNING/STARTING, returning queued=true on
// success. Callers must ensure session.State is fresh — a stale RUNNING flag
// (no in-flight turn) would queue a prompt that nothing drains. processOnEnter
// runs flipStaleRunningToWaiting before reaching this path; applyEngineTransition
// settles the session inline unless carryActiveTurnForAutoStart holds. New call
// sites must do the same.
func (s *Service) queueAutoStartPromptIfRunning(
	ctx context.Context,
	taskID string, session *models.TaskSession, prompt string,
	planMode bool,
	attachments []v1.MessageAttachment,
	origin workflowMessageOrigin,
	userMessageRecorded bool,
	references []v1.EntityReference,
	handoffText string,
) (bool, error) {
	if session.State != models.TaskSessionStateRunning && session.State != models.TaskSessionStateStarting {
		return false, nil
	}
	if err := s.queueAutoStartPrompt(ctx, taskID, session.ID, prompt, planMode, attachments, origin, userMessageRecorded, references, handoffText); err != nil {
		return false, err
	}
	return true, nil
}

func toQueuedAttachments(attachments []v1.MessageAttachment) []messagequeue.MessageAttachment {
	if len(attachments) == 0 {
		return nil
	}
	queued := make([]messagequeue.MessageAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		queued = append(queued, messagequeue.MessageAttachment{
			Type:      attachment.Type,
			CommentID: attachment.CommentID, AttachmentID: attachment.AttachmentID,
			Data:         attachment.Data,
			MimeType:     attachment.MimeType,
			Name:         attachment.Name,
			SizeBytes:    attachment.SizeBytes,
			DeliveryMode: attachment.DeliveryMode,
		})
	}
	return queued
}

// queueAutoStartPrompt persists a workflow auto-start prompt for later drain.
// userMessageRecorded must be the return value of recordAutoStartMessage: true
// only when CreateUserMessage actually succeeded. The flag is stamped onto the
// queue metadata so executeQueuedMessage skips its own CreateUserMessage and
// avoids the duplicate-user-message bug observed when PromptTask failed
// transiently and the queue drained on boot_ready. Passing false (failed write
// or pre-record queue path) lets the drain side record the message instead.
// Callers that queue BEFORE recordAutoStartMessage runs (e.g.
// queueAutoStartPromptIfRunning's early-busy path) must pass false. Prompt
// content stays raw here; references remain metadata until drain-time context
// is built, preventing duplicate system blocks across retries. handoffText, if
// non-empty, is a completion handoff already claimed for this step entry; it
// rides the same way, so a dispatch deferred through this queue still appends
// it last, after entity-reference expansion, at actual dispatch time.
func (s *Service) queueAutoStartPrompt(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode bool,
	attachments []v1.MessageAttachment,
	origin workflowMessageOrigin,
	userMessageRecorded bool,
	references []v1.EntityReference,
	handoffText string,
) error {
	queued, err := s.persistAutoStartPrompt(
		ctx, taskID, sessionID, prompt, planMode, attachments, origin,
		userMessageRecorded, references, handoffText,
	)
	if err != nil {
		return err
	}
	s.scheduleAutoResumeForWorkflowQueue(ctx, sessionID, queued.ID)
	return nil
}

// persistAutoStartPrompt writes a workflow auto-start prompt without starting
// a resume. Failure callbacks use this boundary so the original launch error
// remains the recovery signal and cleanup can finish before queue draining.
func (s *Service) persistAutoStartPrompt(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode bool,
	attachments []v1.MessageAttachment,
	origin workflowMessageOrigin,
	userMessageRecorded bool,
	references []v1.EntityReference,
	handoffText string,
) (*messagequeue.QueuedMessage, error) {
	snapshot := s.workflowStartPromptInputSnapshot(
		ctx, sessionID, prompt, planMode, attachments, references, handoffText,
	)
	var identity *messagequeue.QueueSessionIdentity
	if admission := workflowAutoStartAdmissionFromContext(ctx, taskID, sessionID); admission != nil {
		identity = &admission.identity
	}
	return s.persistAutoStartPromptWithAdmission(
		ctx, taskID, sessionID, prompt, planMode, attachments, origin,
		userMessageRecorded, references, handoffText,
		snapshot.dispatchInputPresentPtr(), snapshot.configModePtr(), identity, nil, "",
	)
}

func (s *Service) persistAutoStartPromptAtWorkflowEntry(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode bool,
	attachments []v1.MessageAttachment,
	origin workflowMessageOrigin,
	userMessageRecorded bool,
	references []v1.EntityReference,
	handoffText string,
	dispatchInputPresent bool,
	configMode bool,
	identity messagequeue.QueueSessionIdentity,
	entry messagequeue.WorkflowEntryIdentity,
	holdReason string,
) (*messagequeue.QueuedMessage, error) {
	inputPresent := dispatchInputPresent
	launchConfigMode := configMode
	return s.persistAutoStartPromptWithAdmission(
		ctx, taskID, sessionID, prompt, planMode, attachments, origin,
		userMessageRecorded, references, handoffText,
		&inputPresent, &launchConfigMode, &identity, &entry, holdReason,
	)
}

func autoStartQueueMetadata(
	ctx context.Context, taskID, sessionID string, planMode bool, origin workflowMessageOrigin,
	userMessageRecorded bool, references []v1.EntityReference, handoffText string,
) (map[string]interface{}, error) {
	meta := workflowMessageMetadata(planMode, origin, references)
	if err := retainBuiltinIntent(ctx, taskID, sessionID, meta); err != nil {
		return nil, err
	}
	if initialCreatePromptPassthroughQueueFromContext(ctx) {
		meta[metaKeyInitialCreatePromptPassthrough] = true
	}
	if userMessageRecorded {
		meta[metaKeyUserMessageRecorded] = true
	}
	if handoffText != "" {
		meta[messagequeue.MetadataStepHandoff] = handoffText
	}
	return meta, nil
}

func (s *Service) persistAutoStartPromptWithAdmission(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode bool,
	attachments []v1.MessageAttachment,
	origin workflowMessageOrigin,
	userMessageRecorded bool,
	references []v1.EntityReference,
	handoffText string,
	dispatchInputPresent *bool,
	configMode *bool,
	identity *messagequeue.QueueSessionIdentity,
	entry *messagequeue.WorkflowEntryIdentity,
	holdReason string,
) (*messagequeue.QueuedMessage, error) {
	if s.messageQueue == nil {
		return nil, fmt.Errorf("message queue is not configured")
	}
	meta, err := autoStartQueueMetadata(ctx, taskID, sessionID, planMode, origin, userMessageRecorded, references, handoffText)
	if err != nil {
		return nil, err
	}
	if dispatchInputPresent != nil {
		meta[metaKeyWorkflowDispatchInputPresent] = *dispatchInputPresent
	}
	if configMode != nil {
		meta[metaKeyWorkflowConfigMode] = *configMode
	}
	if entry != nil {
		meta[metaKeyWorkflowStartPromptEntry] = workflowStartPromptEntryMetadataValue(*entry)
	}
	if holdReason != "" {
		meta[messagequeue.MetadataWorkflowEndpointHeld] = true
		meta[metaKeyWorkflowEndpointUnattachedReason] = holdReason
	}
	var queued *messagequeue.QueuedMessage
	if identity != nil && entry != nil {
		queued, err = s.messageQueue.QueueMessageWithMetadataForSessionAtWorkflowEntry(
			ctx, *identity, *entry, prompt, "", messagequeue.QueuedByWorkflow,
			planMode, toQueuedAttachments(attachments), meta,
		)
	} else if identity != nil {
		queued, err = s.messageQueue.QueueMessageWithMetadataForSession(ctx, *identity, prompt, "", messagequeue.QueuedByWorkflow, planMode, toQueuedAttachments(attachments), meta)
	} else {
		queued, err = s.messageQueue.QueueMessageWithMetadata(
			ctx, sessionID, taskID, prompt, "", messagequeue.QueuedByWorkflow,
			planMode, toQueuedAttachments(attachments), meta,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to queue workflow auto-start prompt: %w", err)
	}
	s.publishQueueStatusEvent(ctx, sessionID)
	return queued, nil
}

// scheduleAutoResumeForWorkflowQueue kicks off a background resume when a
// workflow auto-start prompt was just queued but no live agent process exists
// to drain it. No-op when the agent is already running — handleAgentReady
// will drain on the next turn end. Uses the same tryEnsureExecution path as
// EnsureSession (office panels), which drives ResumeSession → agent.boot_ready
// → handleAgentBootReady → drainQueuedMessageAfterTransition.
//
// Covers the case where the execution is dead at queue time (e.g. agent
// crashed just before the on_enter transition). If the agent is alive when
// the queue is written but dies later, the queue is drained by the next
// handleAgentBootReady (manual or automatic resume).
func (s *Service) scheduleAutoResumeForWorkflowQueue(ctx context.Context, sessionID, queuedMessageID string) {
	if s.executor == nil {
		return
	}
	if exec, ok := s.executor.GetExecutionBySession(sessionID); ok && exec != nil {
		return
	}
	go s.tryEnsureExecution(context.WithoutCancel(ctx), sessionID, seam3CallShapeQueueDrain, launchOriginAutomatic, queuedMessageID)
}

// flipStaleRunningToWaiting flips the session to WAITING_FOR_INPUT when its
// state claims RUNNING/STARTING but the orchestrator's authoritative
// activeTurns map shows no in-flight turn. This catches the manual-move race
// where processOnEnter runs from the task.moved goroutine with a session
// pointer loaded *before* the previous turn's agent.ready fired (or after that
// agent.ready already completed but the DB hadn't propagated yet). Without
// this flip, queueAutoStartPromptIfRunning would queue the auto-start prompt
// against a session no longer mid-turn, and no future agent.ready would fire
// to drain it.
//
// Skip when:
//   - session.State is not RUNNING/STARTING (CREATED routes through
//     StartCreatedSession; terminal states are immutable);
//   - the session is passthrough (PTY-driven, manages its own RUNNING/idle
//     transitions via MarkPassthroughRunning);
//   - a context reset is in progress (resetAgentContext owns the state
//     machine until it completes and runs markIdleAfterReset);
//   - activeTurns has an entry for the session (a turn is genuinely in flight,
//     queueing is correct and agent.ready will drain).
//
// applyEngineTransition (engine-driven on_turn_complete path) already does
// this flip inline at the call site; that path stays untouched — the check
// here is idempotent, so even if both fired, the second is a no-op.
//
// Returns true when the flip happened (mostly useful for tests and logs).
func (s *Service) flipStaleRunningToWaiting(ctx context.Context, taskID string, session *models.TaskSession, isPassthrough bool) bool {
	if session.State != models.TaskSessionStateRunning &&
		session.State != models.TaskSessionStateStarting {
		return false
	}
	if isPassthrough {
		return false
	}
	// Guards against a concurrent goroutine running resetAgentContext for the
	// same session — not the sequential reset_agent_context OnEnter action that
	// may run later in processOnEnter after this function returns. If both
	// reset_agent_context and auto_start_agent appear in OnEnter, the flip here
	// is still correct: resetAgentContext runs after this returns, then
	// markIdleAfterReset sees WAITING_FOR_INPUT and no-ops (idempotent).
	if s.isSessionResetInProgress(session.ID) {
		return false
	}
	if _, hasActiveTurn := s.activeTurns.Load(session.ID); hasActiveTurn {
		return false
	}
	priorState := session.State
	s.updateTaskSessionState(ctx, taskID, session.ID, models.TaskSessionStateWaitingForInput, "", false, session)
	session.State = models.TaskSessionStateWaitingForInput
	s.logger.Info("flipped stale RUNNING session to WAITING_FOR_INPUT (no active turn registered)",
		zap.String("task_id", taskID),
		zap.String("session_id", session.ID),
		zap.String("prior_state", string(priorState)))
	return true
}

// markIdleAfterReset flips a freshly-reset session to WAITING_FOR_INPUT so a
// following auto_start_agent sends the prompt directly instead of queueing
// against a stale RUNNING state. processOnEnter runs from handleAgentReady,
// which loads the session before the turn finishes — the in-memory pointer
// still reads RUNNING even though the agent is now idle. Without this flip,
// queueAutoStartPromptIfRunning queues the message and PromptTask later
// rejects the drained queued send because the DB row also still reads RUNNING.
//
// Skip the flip when:
//   - state was not RUNNING/STARTING (e.g. CREATED, where resetAgentContext
//     early-returns true without restarting and autoStartStepPrompt routes
//     the prompt through StartCreatedSession);
//   - the session is passthrough AND auto_start_agent will write to PTY stdin
//     next (the agent is actively processing, not idle).
//
// Uses updateTaskSessionState directly rather than setSessionWaitingForInput
// because the helper would also flip the task to TaskStateReview, which would
// be wrong here — auto_start_agent runs next and should leave the task as
// IN_PROGRESS.
func (s *Service) markIdleAfterReset(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	isPassthrough bool,
) {
	if session.State != models.TaskSessionStateRunning &&
		session.State != models.TaskSessionStateStarting {
		return
	}
	if isPassthrough && step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
		return
	}
	s.updateTaskSessionState(ctx, taskID, sessionID, models.TaskSessionStateWaitingForInput, "", false, session)
	session.State = models.TaskSessionStateWaitingForInput
}

// resetAgentContext restarts the agent subprocess with a fresh ACP session, clearing
// the agent's conversation context. The workspace environment is preserved.
func (s *Service) resetAgentContext(ctx context.Context, taskID string, session *models.TaskSession, stepName string) bool {
	_, err := s.resetAgentContextWithError(ctx, taskID, session, stepName)
	return err == nil
}

type workflowResetFailureHandler func(executionID string, err error)

// resetAgentContextWithError performs a workflow context reset and retains the
// execution identity for callers that need to report a failed reset. The
// boolean wrapper above keeps manual and callback callers focused on the
// existing success contract.
//
//nolint:funlen // Reset settlement must keep provider, persistence, and guard stages together.
func (s *Service) resetAgentContextWithError(
	ctx context.Context, taskID string, session *models.TaskSession, stepName string,
	failureHandlers ...workflowResetFailureHandler,
) (string, error) {
	sessionID := session.ID
	settleFailure := func(executionID string, err error) (string, error) {
		if len(failureHandlers) > 0 && failureHandlers[0] != nil {
			failureHandlers[0](executionID, err)
		}
		return executionID, err
	}

	// A CREATED session has never been prompted, so there is no agent
	// conversation to clear. Its execution may still be workspace-only
	// (prepared, never started), in which case a "restart" here would *start*
	// the subprocess — and auto_start_agent, which reads State==CREATED as
	// "the agent was never started", would then start it a second time. The
	// second start is rejected by agentctl's running-process guard, failing
	// the task and dropping the step prompt. Leave the start to
	// autoStartStepPrompt: the process it launches begins on a fresh ACP
	// session regardless, so nothing is lost by skipping.
	if session.State == models.TaskSessionStateCreated {
		s.logger.Debug("session has no agent context to reset, skipping",
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName))
		return "", nil
	}

	releaseLifecycleLock := s.acquireSessionLifecycleLock(sessionID)
	defer releaseLifecycleLock()
	resetGuard := s.lockCancelInFlightGuard(sessionID)
	keepResetBlocked := s.isSessionResetInProgress(sessionID)
	s.setSessionResetInProgress(sessionID, true)
	defer func() {
		// Publish the end of reset while the same guard is still held. A prompt
		// that acquires the guard after this point observes a settled marker. A
		// refused identity commit keeps the marker set until a later reset repairs it.
		if !keepResetBlocked {
			s.setSessionResetInProgress(sessionID, false)
		}
		resetGuard.release()
	}()

	if err := s.quiesceActiveResetTurn(ctx, taskID, sessionID, stepName, resetGuard); err != nil {
		s.logger.Error("failed to quiesce active turn before context reset",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName),
			zap.Error(err))
		return settleFailure(session.AgentExecutionID, fmt.Errorf("quiesce active turn: %w", err))
	}

	executionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || executionID == "" {
		// No in-memory execution exists yet — most commonly a lazily-resumed
		// session whose process has not been relaunched since the last run.
		// The resume path (applyRunningRecordToResumeRequest) reads the ACP
		// resume token straight from the executors_running row, bypassing any
		// in-memory execution lookup entirely, so leaving that token in place
		// here would let the next lazy launch reconnect to the pre-reset
		// conversation and silently skip the reset. Clear the same persisted
		// state the live-execution path clears below so the reset survives
		// until the agent's first turn regardless of when the process starts.
		s.logger.Debug("no live agent execution for context reset, clearing persisted resume state",
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName))
		if err := s.clearResumeToken(ctx, sessionID); err != nil {
			s.logger.Error("failed to clear lazy resume token before context reset",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("step_name", stepName),
				zap.Error(err))
			return settleFailure("", fmt.Errorf("clear lazy resume token: %w", err))
		}
		s.clearPersistedResetState(ctx, sessionID, session)
		return "", nil
	}

	if reconciled, pendingErr := s.reconcilePendingResetReconciliation(
		ctx, taskID, session, executionID,
	); pendingErr != nil {
		s.logger.Error("failed to reconcile pending context reset",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName),
			zap.Error(pendingErr))
		return settleFailure(executionID, pendingErr)
	} else if reconciled {
		keepResetBlocked = false
		s.clearPersistedResetState(ctx, sessionID, session)
		return executionID, nil
	}

	s.logger.Info("resetting agent context for workflow step",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("step_name", stepName),
		zap.String("agent_execution_id", executionID))

	previousACPSessionID := s.currentACPSessionID(sessionID)
	// Pin both durable identities while the reset guard still fences event
	// writes. A resumed session can have a live and stored token that differs
	// from the committed generation; the provider call must not erase either.
	resetIdentity, identityErr := s.captureResetNativeIdentity(
		ctx, taskID, session, executionID, previousACPSessionID,
	)
	if identityErr != nil {
		s.logger.Error("refusing context reset with unverified native identity",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName),
			zap.Error(identityErr))
		return settleFailure(executionID, fmt.Errorf("verify native identity before context reset: %w", identityErr))
	}
	// The lifecycle manager synchronously republishes setup events that arrived
	// during session replacement. Those publications enter the orchestrator's
	// stream handler, which acquires this same guard. Keep reset admission fenced
	// by the reset marker and lifecycle lock, but yield the stream guard while the
	// provider operation and its event replay run; reacquire it before any result
	// reconciliation or failure settlement.
	resetGuard.unlock()
	resetErr := s.agentManager.ResetAgentContext(ctx, executionID)
	resetGuard.relock()
	if resetErr != nil {
		s.logger.Error("failed to reset agent context",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName),
			zap.Error(resetErr))
		reconciled, reconcileErr := s.reconcileFailedContextReset(
			ctx, taskID, session, executionID, previousACPSessionID, resetIdentity,
		)
		if reconcileErr != nil {
			s.logger.Error("failed to reconcile partial context reset",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("agent_execution_id", executionID),
				zap.Error(reconcileErr))
			if liveACPSessionID := s.currentACPSessionID(sessionID); liveACPSessionID != "" && liveACPSessionID != previousACPSessionID {
				keepResetBlocked = true
			}
			resetErr = errors.Join(resetErr, fmt.Errorf("reconcile partial context reset: %w", reconcileErr))
		} else if reconciled {
			keepResetBlocked = false
		}
		return settleFailure(executionID, fmt.Errorf("provider context reset: %w", resetErr))
	}

	if err := s.replaceResetResumeToken(ctx, taskID, session, executionID, resetIdentity); err != nil {
		s.logger.Error("failed to replace resume token after context reset",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName),
			zap.Error(err))
		if liveACPSessionID := s.currentACPSessionID(sessionID); liveACPSessionID != "" && liveACPSessionID != previousACPSessionID {
			keepResetBlocked = true
		}
		return settleFailure(executionID, err)
	}
	keepResetBlocked = false

	// Clear the remaining persisted state (ACP session metadata, context window)
	// after the provider reset succeeds. The token is handled explicitly above.
	s.clearPersistedResetState(ctx, sessionID, session)
	return executionID, nil
}

// persistWorkflowResetFailure settles the visible failure while the caller's
// session lifecycle lock and cancel guard still own reset admission. A queued
// successor or deletion therefore cannot observe the reset error midway
// through its metadata/state publication and overwrite the successor turn.
func (s *Service) persistWorkflowResetFailure(
	ctx context.Context,
	taskID, sessionID, stepID, stepName, executionID string,
	resetErr error,
) {
	failureCtx, cancelFailure := context.WithTimeout(
		context.WithoutCancel(ctx), workflowResetFailureCleanupTimeout,
	)
	defer cancelFailure()
	if executionID == "" {
		if session, err := s.repo.GetTaskSession(failureCtx, sessionID); err == nil && session != nil {
			executionID = session.AgentExecutionID
		}
	}
	failureData := watcher.AgentEventData{
		TaskID:           taskID,
		SessionID:        sessionID,
		AgentExecutionID: executionID,
		ErrorMessage:     workflowResetFailureMessage,
		FailureCode:      workflowResetFailureCode,
		FailureDetails:   fmt.Sprintf("workflow step %q: %s", stepName, resetErr),
	}
	if persistErr := s.persistLastAgentError(failureCtx, failureData); persistErr != nil {
		s.logger.Error("failed to persist workflow context reset failure",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("step_name", stepName),
			zap.Error(persistErr))
	}
	cancelFailure()
	settlementCtx, cancelSettlement := context.WithTimeout(
		context.WithoutCancel(ctx), workflowResetFailureCleanupTimeout,
	)
	defer cancelSettlement()
	// Do not pass the pre-reset session snapshot to either operation. The
	// metadata write above must be visible in the waiting-state projection.
	s.setSessionWaitingForInput(settlementCtx, taskID, sessionID)
	s.publishSessionWaitingEvent(settlementCtx, taskID, sessionID, stepID)
}

// quiesceActiveResetTurn stops an in-flight turn through the internal silent
// cancellation coordinator before the provider conversation is replaced. It
// deliberately does not call Service.CancelAgent: that path evaluates the
// user's configured cancellation completion and creates a visible message.
func (s *Service) quiesceActiveResetTurn(
	ctx context.Context,
	taskID, sessionID, stepName string,
	resetGuard *lockedCancelInFlightGuard,
) error {
	turnID, err := s.activeResetTurnID(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("inspect active turn for context reset: %w", err)
	}
	if turnID == "" {
		if s.currentCancellation(sessionID) != nil {
			return errContextResetCancellationConflict
		}
		return nil
	}
	if s.turnService == nil {
		// The in-memory cache is the only available identity when no durable
		// turn service is wired. The lifecycle capture then applies its own
		// best-effort cancellation behavior without an expected durable ID.
		turnID = ""
	}
	operation, _, err := s.cancelAgentSilentWithGuardActionKindExclusiveConflict(
		ctx, taskID, sessionID, resetGuard.unlock, resetGuard.relockWithContext,
		nil, cancellationKindInternal, turnID, errContextResetCancellationConflict,
	)
	if err != nil {
		return fmt.Errorf("cancel active turn for context reset at %s: %w", stepName, err)
	}
	providerErr, outcomeReady := s.cancellationProviderOutcomeSnapshot(operation)
	if !outcomeReady {
		return fmt.Errorf("cancel active turn for context reset at %s: provider outcome unavailable", stepName)
	}
	if errors.Is(providerErr, agentruntime.ErrCancelEscalated) {
		return fmt.Errorf("cancel active turn for context reset at %s: provider cancellation escalated: %w", stepName, providerErr)
	}
	return nil
}

// hasActiveResetTurn combines the in-memory admission records with the
// durable turn service. Either record is enough to fail closed before a
// provider context replacement; missing an active turn could let the old
// provider stream race the new conversation.
func (s *Service) hasActiveResetTurn(ctx context.Context, sessionID string) (bool, error) {
	turnID, err := s.activeResetTurnID(ctx, sessionID)
	return turnID != "", err
}

func (s *Service) activeResetTurnID(ctx context.Context, sessionID string) (string, error) {
	if s.turnService != nil {
		turnID, err := s.peekActiveTurnID(ctx, sessionID)
		if err != nil {
			return "", err
		}
		if turnID != "" {
			return turnID, nil
		}
	}
	if value, ok := s.activeTurns.Load(sessionID); ok {
		turnID, _ := value.(string)
		return turnID, nil
	}
	return s.reservedPromptTurnID(sessionID), nil
}

// reconcileFailedContextReset handles a reset that moved the live ACP session
// before a later reset step failed. The old cursor and context metadata belong
// to the previous ACP session and must not survive that partial transition.
func (s *Service) reconcileFailedContextReset(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	executionID string,
	previousACPSessionID string,
	identity *resetNativeIdentity,
) (bool, error) {
	liveACPSessionID := s.currentACPSessionID(session.ID)
	if liveACPSessionID == "" || liveACPSessionID == previousACPSessionID {
		return false, nil
	}

	running, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if err != nil {
		return false, fmt.Errorf("inspect execution after partial context reset: %w", err)
	}
	if running == nil || running.AgentExecutionID != executionID {
		return false, fmt.Errorf("execution changed during partial context reset")
	}

	if err := s.commitResetNativeIdentity(
		ctx, taskID, session, executionID, liveACPSessionID, identity,
	); err != nil {
		return false, fmt.Errorf("rebind resume identity after partial context reset: %w", err)
	}
	s.clearPersistedResetState(ctx, session.ID, session)
	return true, nil
}

// clearPersistedResetState clears the durable, DB-backed session state that a
// later lazy resume would otherwise pick back up: the stored ACP session ID
// in session metadata and the persisted context window. The resume token is
// cleared explicitly by resetAgentContext so a reset failure can retain it.
func (s *Service) clearPersistedResetState(ctx context.Context, sessionID string, session *models.TaskSession) {
	// Clear the stored ACP session ID using json_set to avoid clobbering other keys.
	if updateErr := s.repo.SetSessionMetadataKey(ctx, sessionID, "acp_session_id", ""); updateErr != nil {
		s.logger.Warn("failed to clear ACP session ID from session metadata",
			zap.String("session_id", sessionID),
			zap.Error(updateErr))
	}
	if updateErr := s.clearContextWindowForReset(ctx, sessionID); updateErr != nil {
		s.logger.Warn("failed to clear context window from session metadata",
			zap.String("session_id", sessionID),
			zap.Error(updateErr))
	}
	// Keep the in-memory event snapshot aligned with the new provider
	// conversation even when persistence fails; the initiating client clears
	// its cache after the provider reset succeeds and must not receive stale data
	// back through the final processOnEnter state event.
	clearInMemoryContextWindow(session)
}

// resolveSessionMCPSupport checks if the agent for a session supports MCP.
// Returns true by default when the profile cannot be resolved (e.g. no profile ID set)
// so that plan mode is not blocked unnecessarily.
func (s *Service) resolveSessionMCPSupport(ctx context.Context, session *models.TaskSession) bool {
	if session.AgentProfileID == "" {
		return true
	}
	profileInfo, err := s.agentManager.ResolveAgentProfile(ctx, session.AgentProfileID)
	if err != nil {
		s.logger.Warn("failed to resolve agent profile for MCP check",
			zap.String("session_id", session.ID),
			zap.String("profile_id", session.AgentProfileID),
			zap.Error(err))
		return true
	}
	return profileInfo.SupportsMCP
}

// processOnExit processes the on_exit events for a step when leaving it.
// This is called before transitioning to the next step. Only side-effect actions
// are supported (no transitions — those are decided by on_turn_complete).
func (s *Service) processOnExit(ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep) {
	if session.IsAdHoc() {
		managed, err := s.workflowSessionForTrigger(ctx, taskID, step)
		if err != nil || managed == nil {
			return
		}
		session = managed
	}
	if len(step.Events.OnExit) == 0 {
		return
	}

	// Skip plan mode management for passthrough sessions — the CLI manages its own state.
	isPassthrough := s.agentManager.IsPassthroughSession(ctx, session.ID)

	for _, action := range step.Events.OnExit {
		if action.Type == wfmodels.OnExitDisablePlanMode && !isPassthrough {
			s.clearSessionPlanMode(ctx, session)
			s.logger.Debug("on_exit: disabled plan mode",
				zap.String("task_id", taskID),
				zap.String("session_id", session.ID),
				zap.String("step_name", step.Name))
		}
	}
}

// clearSessionPlanMode clears plan mode from session metadata.
func (s *Service) clearSessionPlanMode(ctx context.Context, session *models.TaskSession) {
	s.setSessionPlanMode(ctx, session, false)
}

// SetSessionPlanModeByID looks up the session and writes plan_mode in its metadata.
// Skips passthrough sessions, which manage plan mode in the underlying CLI.
// Public entry point for client-driven plan-mode toggles (e.g. the "Implement plan"
// affordance) so the change is server-authoritative and survives page refresh.
func (s *Service) SetSessionPlanModeByID(ctx context.Context, sessionID string, enabled bool) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if s.agentManager.IsPassthroughSession(ctx, session.ID) {
		return nil
	}
	s.setSessionPlanMode(ctx, session, enabled)
	return nil
}

// setSessionPlanMode sets or clears plan mode in session metadata.
// Uses targeted metadata update to avoid overwriting other session fields.
func (s *Service) setSessionPlanMode(ctx context.Context, session *models.TaskSession, enabled bool) {
	// Update in-memory struct for callers that read session.Metadata.
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	if enabled {
		session.Metadata["plan_mode"] = true
	} else {
		delete(session.Metadata, "plan_mode")
	}
	// Persist using json_set to atomically set one key without clobbering others.
	if err := s.repo.SetSessionMetadataKey(ctx, session.ID, "plan_mode", enabled); err != nil {
		s.logger.Warn("failed to update session plan mode",
			zap.String("session_id", session.ID),
			zap.Bool("enabled", enabled),
			zap.Error(err))
	}
}

// applyStepSessionMode applies a workflow-declared session permission mode to a
// session entering a step (set_session_mode action, issue #1183). It persists the
// mode to metadata (durable + restored on reset) and best-effort applies it to a
// running agent via ACP session/set_mode. Passthrough sessions manage their own
// mode in the underlying CLI and are skipped, mirroring plan-mode handling.
func (s *Service) applyStepSessionMode(ctx context.Context, session *models.TaskSession, mode string, isPassthrough bool) {
	if mode == "" || isPassthrough {
		return
	}
	// Persist for durability (SSR / backend restart) and so Part 1's reset
	// re-apply has the right value. Mirror the in-memory struct for callers
	// that read session.Metadata afterwards.
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeySessionMode] = mode
	s.persistSessionMode(ctx, session.ID, mode)

	// Apply live when an agent is running. When none is (e.g. the step also
	// auto-starts the agent fresh), this is a no-op and the profile default
	// governs the new session — the declared mode stays persisted.
	if err := s.agentManager.SetSessionModeBySessionID(ctx, session.ID, mode); err != nil {
		// Warn, not Debug: a step that declared a mode and failed to apply it
		// leaves the session running under a different one, and the default
		// log level would hide that entirely.
		s.logger.Warn("set_session_mode: could not apply mode to a live agent (persisted for next launch/reset)",
			zap.String("session_id", session.ID),
			zap.String("mode", mode),
			zap.String("mode_source", "workflow_step"),
			zap.Error(err))
	}
}

// processTurnCompleteActions processes on_turn_complete actions for a step:
// it executes side-effect actions and returns the first eligible transition action.
func (s *Service) processTurnCompleteActions(ctx context.Context, session *models.TaskSession, step *wfmodels.WorkflowStep) *wfmodels.OnTurnCompleteAction {
	var transitionAction *wfmodels.OnTurnCompleteAction
	for i := range step.Events.OnTurnComplete {
		action := &step.Events.OnTurnComplete[i]
		switch action.Type {
		case wfmodels.OnTurnCompleteDisablePlanMode:
			s.clearSessionPlanMode(ctx, session)
		case wfmodels.OnTurnCompleteMoveToNext, wfmodels.OnTurnCompleteMoveToPrevious, wfmodels.OnTurnCompleteMoveToStep:
			if engine.ConfigRequiresApproval(action.Config) {
				continue
			}
			if transitionAction == nil {
				transitionAction = action
			}
		}
	}
	return transitionAction
}

// publishSessionWaitingEvent publishes a session state change event for WAITING_FOR_INPUT.
// An optional preloaded session avoids re-reading from DB (which can miss recent writes
// on the read-only WAL connection).
func (s *Service) publishSessionWaitingEvent(ctx context.Context, taskID, sessionID, stepID string, preloadedSession ...*models.TaskSession) {
	if s.eventBus == nil {
		return
	}
	eventData := map[string]interface{}{
		metaKeyTaskID:      taskID,
		metaKeySessionID:   sessionID,
		"workflow_step_id": stepID,
		metaKeyNewState:    string(models.TaskSessionStateWaitingForInput),
	}
	// Include agent_profile_id and session metadata so the frontend can
	// identify the agent (e.g. MCP support) without waiting for SSR hydration.
	var session *models.TaskSession
	if len(preloadedSession) > 0 && preloadedSession[0] != nil {
		session = preloadedSession[0]
	} else if s, err := s.repo.GetTaskSession(ctx, sessionID); err == nil {
		session = s
	}
	if session != nil {
		if !session.UpdatedAt.IsZero() {
			eventData[metaKeyUpdatedAt] = session.UpdatedAt.UTC().Format(time.RFC3339Nano)
		}
		if session.AgentProfileID != "" {
			eventData["agent_profile_id"] = session.AgentProfileID
		}
		if session.TaskEnvironmentID != "" {
			eventData["task_environment_id"] = session.TaskEnvironmentID
		}
		if len(session.Metadata) > 0 {
			eventData["session_metadata"] = session.Metadata
		}
	}
	_ = s.eventBus.Publish(ctx, events.TaskSessionStateChanged, bus.NewEvent(
		events.TaskSessionStateChanged,
		"orchestrator",
		eventData,
	))
}

// publishSessionCreatedEvent publishes a session state change event for CREATED.
// PrepareTaskSession only writes the row to the DB without going through
// updateTaskSessionState, so without this the frontend's per-task session list
// stays empty until a manual reload (e.g. the kanban preview "No agents yet"
// staleness bug). Mirrors publishSessionWaitingEvent's payload shape so the
// existing session.state_changed handler can upsert the new session into the
// store.
func (s *Service) publishSessionCreatedEvent(ctx context.Context, taskID, sessionID, stepID string) {
	if s.eventBus == nil {
		return
	}
	eventData := map[string]interface{}{
		metaKeyTaskID:    taskID,
		metaKeySessionID: sessionID,
		metaKeyNewState:  string(models.TaskSessionStateCreated),
	}
	if stepID != "" {
		eventData["workflow_step_id"] = stepID
	}
	if session, err := s.repo.GetTaskSession(ctx, sessionID); err == nil && session != nil {
		if !session.UpdatedAt.IsZero() {
			eventData[metaKeyUpdatedAt] = session.UpdatedAt.UTC().Format(time.RFC3339Nano)
		}
		if session.AgentProfileID != "" {
			eventData["agent_profile_id"] = session.AgentProfileID
		}
		if len(session.AgentProfileSnapshot) > 0 {
			eventData["agent_profile_snapshot"] = session.AgentProfileSnapshot
		}
		if session.TaskEnvironmentID != "" {
			eventData["task_environment_id"] = session.TaskEnvironmentID
		}
		if len(session.Metadata) > 0 {
			eventData["session_metadata"] = session.Metadata
		}
	}
	_ = s.eventBus.Publish(ctx, events.TaskSessionStateChanged, bus.NewEvent(
		events.TaskSessionStateChanged,
		"orchestrator",
		eventData,
	))
}

// resolveTurnStartTargetStep resolves the target step ID for an on_turn_start transition action.
// Returns the step ID and true if resolved; empty string and false if not resolvable.
func (s *Service) resolveTurnStartTargetStep(
	ctx context.Context,
	currentStep *wfmodels.WorkflowStep,
	action *wfmodels.OnTurnStartAction,
) (string, bool, error) {
	switch action.Type {
	case wfmodels.OnTurnStartMoveToNext:
		next, err := s.workflowStepGetter.GetNextStepByPosition(ctx, currentStep.WorkflowID, currentStep.Position)
		if err != nil {
			return "", false, fmt.Errorf("load next on_turn_start workflow step: %w", err)
		}
		if next == nil {
			return "", false, nil
		}
		return next.ID, true, nil
	case wfmodels.OnTurnStartMoveToPrevious:
		prev, err := s.workflowStepGetter.GetPreviousStepByPosition(ctx, currentStep.WorkflowID, currentStep.Position)
		if err != nil {
			return "", false, fmt.Errorf("load previous on_turn_start workflow step: %w", err)
		}
		if prev == nil {
			return "", false, nil
		}
		return prev.ID, true, nil
	case wfmodels.OnTurnStartMoveToStep:
		if action.Config != nil {
			if sid, ok := action.Config["step_id"].(string); ok && sid != "" {
				return sid, true, nil
			}
		}
		return "", false, nil
	}
	return "", false, nil
}

// ============================================================================
// Engine-driven workflow methods
// ============================================================================

// buildMachineState builds an engine.MachineState from pre-loaded session and task objects,
// avoiding redundant DB reads in the workflow engine.
func (s *Service) buildMachineState(ctx context.Context, task *models.Task, session *models.TaskSession) engine.MachineState {
	isPassthrough := s.agentManager.IsPassthroughSession(ctx, session.ID)
	return assembleMachineState(task, session, isPassthrough)
}

// assembleMachineState creates an engine.MachineState from pre-loaded models.
// Shared by Service.buildMachineState and workflowStore.LoadState to avoid duplication.
// assembleMachineState accepts a nil session for the AC-62/F38 case of a
// task with zero task_sessions rows (sessionID == ""): CurrentStepID is
// always derived from the task row, never the session, so SessionID and
// SessionState are left at their zero values and no workflow_data is
// available in that case.
func assembleMachineState(task *models.Task, session *models.TaskSession, isPassthrough bool) engine.MachineState {
	currentStepID := task.WorkflowStepID
	state := engine.MachineState{
		TaskID:          task.ID,
		WorkflowID:      task.WorkflowID,
		CurrentStepID:   currentStepID,
		TaskDescription: task.Description,
		IsPassthrough:   isPassthrough,
	}
	if session == nil {
		return state
	}
	state.SessionID = session.ID
	state.SessionState = string(session.State)
	state.AgentProfileID = session.AgentProfileID
	if session.Metadata != nil {
		if wd, ok := session.Metadata["workflow_data"].(map[string]any); ok {
			state.Data = wd
		}
	}
	return state
}

// processOnTurnCompleteViaEngine uses the workflow engine to evaluate on_turn_complete
// actions and drive step transitions. Falls back to the legacy method when the engine
// is not initialized. Returns true if a step transition occurred.
func (s *Service) processOnTurnCompleteViaEngine(ctx context.Context, taskID string, session *models.TaskSession) bool {
	return s.processOnTurnCompleteViaEngineWithCause(ctx, taskID, session, turnCompletionCauseAgentTurn)
}

func (s *Service) processOnTurnCompleteViaEngineWithCause(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	cause turnCompletionCause,
) bool {
	if session == nil {
		return false
	}
	ctx = models.WithWorkflowCompletionCause(ctx, taskID, string(cause))
	if s.settleCarriedTurn(ctx, taskID, session) {
		return false
	}
	effect := workflowEffectFromContext(ctx)
	if cause != turnCompletionCauseUserCancellation &&
		s.wakeupHoldSuppressesWorkflowCompletion(ctx, taskID, session) {
		return false
	}
	if s.suppressTurnCompletionForWorkflowWait(ctx, taskID, session) {
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}
	if effect != nil && agentDeliveryEffectCarriesDeliveryIdentity(effect) && !isBoundAgentDeliveryWorkflowEffect(effect) &&
		nativeAsyncStepCompletionTurnID(ctx) == "" {
		if owned, ok := ctx.Value(nativeAsyncNoActionKey{}).(string); ok && owned == effect.TurnID && effect.SessionID == session.ID && effect.TaskID == taskID {
			s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
			return false
		}
		if s.taskStepHasNoCompletionWork(ctx, taskID) {
			s.logger.Debug("no workflow completion to defer for delivery without complete identity",
				zap.String("task_id", taskID), zap.String("effect_key", effect.EffectKey))
		} else {
			s.logger.Warn("deferring workflow completion with incomplete delivery identity",
				zap.String("task_id", taskID), zap.String("effect_key", effect.EffectKey))
		}
		s.surfaceDeferredOfficeCompletion(ctx, taskID, session.ID)
		return false
	}
	if models.IsCompletionFollowUpSession(session.Metadata) {
		if err := s.recordNotRequiredDeliveryWorkflowOutcome(ctx, taskID, effect); err != nil {
			s.logger.Warn("failed to record non-workflow completion outcome",
				zap.String("task_id", taskID), zap.Error(err))
		}
		return false
	}
	if _, authorized := nativeAsyncStepCompletionAuthorizationFromContext(ctx); authorized &&
		s.beforeNativeAsyncStepCompletionEvaluation != nil {
		s.beforeNativeAsyncStepCompletionEvaluation()
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to load task for on_turn_complete",
			zap.String("task_id", taskID), zap.Error(err))
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}

	unlock, task, proceed := s.acquireTurnCompletionCriticalSection(ctx, taskID, session, task)
	defer unlock()
	if !proceed {
		return false
	}
	if authorization, authorized := nativeAsyncStepCompletionAuthorizationFromContext(ctx); authorized &&
		!s.nativeAsyncAuthorizationMatchesSource(ctx, authorization, taskID, session, task) {
		s.turnCompletionConsumedGeneration.CompareAndDelete(session.ID, session.UpdatedAt)
		s.logger.Warn("rejecting asynchronous completion whose source step, entry, or gate changed",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.String("expected_step_id", authorization.stepID),
			zap.String("current_step_id", task.WorkflowStepID))
		return false
	}
	if s.workflowEffectAlreadyApplied(ctx, workflowEffectFromContext(ctx)) {
		s.settleReplayedTurnWithoutSuccessor(ctx, taskID, session.ID)
		return false
	}
	if task.WorkflowStepID == "" || task.IsEphemeral {
		if !s.recordDeliveryWorkflowNoOp(ctx, task, effect, "not_required") {
			return false
		}
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}

	if task.IsFromOffice && task.State == v1.TaskStateBlocked {
		if !s.recordDeliveryWorkflowNoOp(ctx, task, effect, "no_automatic_transition") {
			return false
		}
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}

	if s.workflowEngine == nil {
		if isBoundAgentDeliveryWorkflowEffect(effect) {
			s.logger.Warn("leaving delivery terminal pending because workflow engine is unavailable",
				zap.String("task_id", taskID), zap.String("effect_key", effect.EffectKey))
			return false
		}
		return s.processOnTurnCompleteWithCause(ctx, task, session, cause)
	}

	currentStep, eligible, ctx := s.prepareEngineTurnCompletion(ctx, taskID, task, session, cause)
	if !eligible {
		if cause == turnCompletionCauseUserCancellation && currentStep != nil && !currentStep.CancelTriggersTurnComplete {
			if !s.recordDeliveryWorkflowNoOp(ctx, task, effect, "not_required") {
				return false
			}
		}
		return false
	}
	ctx = s.withStepCompletionEntryGuard(ctx, taskID, session, currentStep, cause)
	evaluationCtx := withWorkflowPolicy(ctx, task, currentStep.UpdatedAt)

	state := s.buildMachineState(evaluationCtx, task, session)
	result, err := s.workflowEngine.HandleTrigger(evaluationCtx, engine.HandleInput{
		TaskID:         taskID,
		SessionID:      session.ID,
		Trigger:        engine.TriggerOnTurnComplete,
		EvaluateOnly:   true,
		PreloadedState: &state,
	})
	if err != nil {
		s.releaseTurnCompletionGenerationForCompletion(ctx, taskID, currentStep.ID, session)
		s.logger.Error("workflow engine error on_turn_complete",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}

	if !result.Transitioned {
		if !s.recordDeliveryWorkflowNoOp(evaluationCtx, task, workflowEffectFromContext(evaluationCtx), "no_automatic_transition") {
			return false
		}
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}

	s.logger.Info("engine: on_turn_complete transition",
		zap.String("task_id", taskID),
		zap.String("session_id", session.ID),
		zap.String("from_step_id", result.FromStepID),
		zap.String("to_step_id", result.ToStepID))

	if authorization, authorized := nativeAsyncStepCompletionAuthorizationFromContext(ctx); authorized {
		currentTask, loadErr := s.repo.GetTask(ctx, taskID)
		if loadErr != nil || !s.nativeAsyncAuthorizationMatchesSource(ctx, authorization, taskID, session, currentTask) {
			s.releaseTurnCompletionGenerationForCompletion(ctx, taskID, authorization.stepID, session)
			s.logger.Warn("rejecting asynchronous completion whose source changed before apply",
				zap.String("task_id", taskID),
				zap.String("expected_step_id", authorization.stepID))
			return false
		}
		if result.FromStepID != authorization.stepID {
			s.releaseTurnCompletionGenerationForCompletion(ctx, taskID, authorization.stepID, session)
			s.logger.Warn("rejecting asynchronous completion whose engine source changed",
				zap.String("task_id", taskID),
				zap.String("expected_step_id", authorization.stepID),
				zap.String("engine_from_step_id", result.FromStepID))
			return false
		}
	}

	if cause == turnCompletionCauseUserCancellation {
		evaluationCtx = cancellationTransitionAttribution(evaluationCtx)
	}
	transitionCtx := withWorkflowOutcome(evaluationCtx, "applied")
	return s.applyEngineTransitionWithMode(transitionCtx, taskID, session, result, engine.TriggerOnTurnComplete, task.Description, transitionLifecycleWithOnEnter)
}

func (s *Service) settleReplayedTurnWithoutSuccessor(ctx context.Context, taskID, sessionID string) {
	if s.turnService == nil {
		return
	}
	activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to check active turn after replayed workflow effect",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if activeTurn != nil {
		return
	}

	currentSession, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to reload session after replayed workflow effect",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if currentSession == nil || currentSession.TaskID != taskID ||
		(currentSession.State != models.TaskSessionStateRunning && currentSession.State != models.TaskSessionStateStarting) {
		return
	}
	s.setSessionWaitingForInput(ctx, taskID, sessionID, currentSession)
}

// acquireTurnCompletionCriticalSection serializes on_turn_complete
// processing per session (see turnCompletionLocks' field comment for the
// double-allocation/double-dispatch race this closes) and detects a
// duplicate call that lost the race for the lock. proceed is false when
// this call must stop and treat itself as a redundant duplicate; the
// caller must still invoke unlock regardless of proceed. session == nil
// callers (none exist today, but the type allows it) skip locking
// entirely, matching pre-fix behavior.
//
// Two independent duplicate signals are checked, because neither alone
// covers every case:
//
//  1. Lock contention (acquireTurnCompletionLock's contended return).
//     Several independent event sources (normal agent turn completion,
//     agent-exit, step_complete_kandev's out-of-band signal, user
//     cancellation) can each call this for the same session; if this call
//     had to wait for another one already in flight for the same session,
//     that other call is processing (or has just finished processing) the
//     same physical turn, so this one backs off unconditionally — no DB
//     read is needed or even safe to reason from, since a call that lost
//     the lock race has no reliable way to tell whether the winner's
//     commit is what it would observe. This is the only signal that
//     reliably catches a duplicate whose entire pre-lock read happens
//     *after* the winner already committed: e.g. two concurrent normal
//     agent-turn-completion signals for the same physical turn (one via
//     the ready path, one via agent-exit), where the second caller's very
//     first DB read can already reflect the first caller's full commit,
//     making any comparison of "my early read" vs. "my read under the
//     lock" pass trivially even though the two calls are genuine
//     duplicates. Contention can only be true when two calls for the same
//     session truly overlap in time, so it never misfires against a
//     legitimate call that arrives well after a prior one has finished
//     (cancellation reconciliation, onStepCompletionSignaled's retry,
//     clarification-dismissal) — those find the lock free.
//  2. The WorkflowStepID comparison (observedTask vs. a fresh read taken
//     after acquiring the lock without contention). This catches a
//     duplicate whose pre-lock snapshot predates the winner's commit: the
//     step moved out from under it while it waited for the (uncontended,
//     from this call's perspective) lock.
//  3. The session-generation comparison (turnCompletionConsumedGeneration):
//     closes the one gap the first two leave open. When two calls for the
//     same session are fully sequential — no true overlap, so contention
//     never fires — the second caller's own pre-lock GetTask already
//     reflects the first caller's commit, so signal 2 also passes
//     trivially: current and observedTask agree, just both already at the
//     winner's destination. Nothing in either DB read distinguishes that
//     from a legitimate, later call that happens to arrive once the
//     session already sits at that step. What does distinguish them is
//     the caller-supplied session snapshot's UpdatedAt: a genuinely new
//     call only exists because something touched the session after the
//     winner's transition committed (a new turn starting, cancellation
//     reconciliation, ...), which bumps UpdatedAt past the generation the
//     winner recorded. A duplicate redelivery carries the same (or an
//     older) snapshot it was constructed from before that commit, so its
//     UpdatedAt is not strictly newer, and it is rejected here instead of
//     being evaluated against the step the winner already moved to.
func (s *Service) acquireTurnCompletionCriticalSection(
	ctx context.Context, taskID string, session *models.TaskSession, observedTask *models.Task,
) (unlock func(), fresh *models.Task, proceed bool) {
	if session == nil {
		return func() {}, observedTask, true
	}
	unlock, contended := s.acquireTurnCompletionLock(session.ID)
	if contended {
		return unlock, observedTask, false
	}
	if _, retrying := workflowCompletionRetryIntentFromContext(ctx); !retrying {
		if lastConsumed, ok := s.turnCompletionConsumedGeneration.Load(session.ID); ok {
			if !session.UpdatedAt.After(lastConsumed.(time.Time)) {
				return unlock, observedTask, false
			}
		}
	}
	current, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		// Best-effort re-check: fall back to the already-validated snapshot
		// rather than fail a call that succeeded its primary read.
		s.turnCompletionConsumedGeneration.Store(session.ID, session.UpdatedAt)
		return unlock, observedTask, true
	}
	if current.WorkflowStepID != observedTask.WorkflowStepID {
		return unlock, current, false
	}
	s.turnCompletionConsumedGeneration.Store(session.ID, session.UpdatedAt)
	return unlock, current, true
}

func (s *Service) releaseTurnCompletionGenerationForCompletion(ctx context.Context, taskID, stepID string, session *models.TaskSession) {
	if session == nil {
		return
	}
	if _, ok := models.WorkflowStepCompletionGuardFromContext(ctx, taskID, stepID); !ok {
		return
	}
	// Only rewind the generation this exact completion attempt consumed. A newer
	// session write keeps its own generation and remains deduplicated.
	s.turnCompletionConsumedGeneration.CompareAndDelete(session.ID, session.UpdatedAt)
}

func (s *Service) prepareEngineTurnCompletion(
	ctx context.Context,
	taskID string,
	task *models.Task,
	session *models.TaskSession,
	cause turnCompletionCause,
) (*wfmodels.WorkflowStep, bool, context.Context) {
	if s.shouldSkipEngineTurnCompletion(ctx, taskID, task, session, cause) {
		return nil, false, ctx
	}

	// ADR 0015 — explicit completion signal gating. Steps marked
	// `auto_advance_requires_signal=true` only transition when the agent
	// (or the manual fallback button) has written the pending bag entry.
	// On gate-fail we set the session to WAITING_FOR_INPUT and bail —
	// either the user replies (clearing the bag) or a later
	// step_complete_kandev call triggers the out-of-band subscriber.
	//
	// Fail closed on step-load errors: a missing/broken step record must
	// not silently bypass the gate (which would let a signal-required step
	// auto-advance whenever the loader hiccups). Block the transition and
	// let the next turn re-evaluate after the underlying error clears.
	currentStep, stepErr := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if stepErr != nil || currentStep == nil {
		s.logger.Warn("on_turn_complete: failed to load current step for signal gating, blocking transition",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.String("step_id", task.WorkflowStepID),
			zap.Error(stepErr))
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return nil, false, ctx
	}
	ctx, ownerAllowed := s.withWorkflowSessionOwnerGuardForCompletion(ctx, task, session, currentStep)
	if !ownerAllowed {
		if cause != turnCompletionCauseUserCancellation && s.workflowOwnerLacksSignal(ctx, task, session, currentStep) &&
			!s.sessionHasPendingClarification(ctx, session.ID) {
			s.recordMissingSignalOutcome(ctx, task, session, currentStep)
		}
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return currentStep, false, ctx
	}
	if s.turnCompleteBlockedByUserInput(ctx, taskID, session.ID, session) {
		return currentStep, false, ctx
	}
	if cause == turnCompletionCauseUserCancellation && !currentStep.CancelTriggersTurnComplete {
		s.logger.Debug("user cancellation completion is disabled for step",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.String("step_id", currentStep.ID))
		return currentStep, false, ctx
	}
	return currentStep, s.allowEngineSignalCompletion(ctx, taskID, task, session, currentStep, cause), ctx
}

func (s *Service) shouldSkipEngineTurnCompletion(
	ctx context.Context,
	taskID string,
	task *models.Task,
	session *models.TaskSession,
	cause turnCompletionCause,
) bool {
	if session == nil || session.ID == "" || s.workflowStepGetter == nil {
		return true
	}
	if task.WorkflowStepID == "" {
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return true
	}
	// Skip workflow step actions for ephemeral tasks (quick chat) - they have no workflow.
	// Explicit user cancellation also excludes Office and archived tasks: their
	// lifecycle is owned by their scheduler/archive path, not Kanban completion.
	if task.IsEphemeral || (cause == turnCompletionCauseUserCancellation && (task.IsFromOffice || taskArchived(task))) {
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return true
	}
	return false
}

func (s *Service) allowEngineSignalCompletion(
	ctx context.Context,
	taskID string,
	task *models.Task,
	session *models.TaskSession,
	currentStep *wfmodels.WorkflowStep,
	cause turnCompletionCause,
) bool {
	if cause == turnCompletionCauseUserCancellation || !currentStep.AutoAdvanceRequiresSignal {
		return true
	}
	signal, has := s.matchingStepCompletionSignal(ctx, taskID, currentStep.ID, session)
	if !has {
		s.logger.Debug("on_turn_complete gated on explicit signal (none received yet)",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.String("step_id", currentStep.ID))
		if signal != nil || !hasPendingStepSignal(session, currentStep.ID) {
			s.recordMissingSignalOutcome(ctx, task, session, currentStep)
		}
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}
	if s.workflowEntryPromptPendingForStep(ctx, task, currentStep.ID) {
		s.logger.Info("on_turn_complete gated on undelivered step-entry prompt",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.String("step_id", currentStep.ID))
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return false
	}
	s.logger.Info("on_turn_complete consuming explicit signal",
		zap.String("task_id", taskID),
		zap.String("session_id", session.ID),
		zap.String("step_id", currentStep.ID),
		zap.String("source", signal.Source))
	// Bag is consumed once the transition executes (in
	// applyEngineTransition's stamp + clear), so don't clear here —
	// otherwise a failed transition would lose the signal.
	return true
}

// workflowEntryPromptPendingForStep holds the signal gate while the current
// entry's prompt is valid, unavailable, or unreadable. Absent, unbound, and
// superseded prompts do not hold the gate.
func (s *Service) workflowEntryPromptPendingForStep(
	ctx context.Context,
	task *models.Task,
	stepID string,
) bool {
	if task == nil || stepID == "" || task.WorkflowStepID != stepID {
		return false
	}
	deferral, ok, deferralErr := s.pendingStepEntryDeferral(ctx, task)
	if deferralErr != nil {
		s.logger.Warn("on_turn_complete gated on unreadable step-entry prompt",
			zap.String("task_id", task.ID),
			zap.String("step_id", stepID),
			zap.Error(deferralErr))
		return true
	}
	if !ok || !isStepEntryPromptKind(deferral.Kind) {
		return false
	}
	targetsStep, bindingErr := stepEntryBindingTargetsStep(deferral, stepID)
	if bindingErr != nil {
		return true
	}
	if !targetsStep {
		return false
	}
	disposition, _, validationErr := s.validateCeilingEntry(ctx, task, deferral)
	if validationErr != nil {
		return true
	}
	return disposition == ceilingEntryValid || disposition == ceilingEntryUnavailable
}

// pendingStepEntryDeferral distinguishes an absent ceiling record from a
// failed read. The caller separately validates the launch kind and binding.
func (s *Service) pendingStepEntryDeferral(
	ctx context.Context,
	task *models.Task,
) (models.CeilingDeferral, bool, error) {
	raw, _, err := s.repo.GetTaskDeferredLaunch(ctx, task.ID)
	if err != nil {
		return models.CeilingDeferral{}, false, err
	}
	if raw == nil {
		return models.CeilingDeferral{}, false, nil
	}
	if ceilingFlag, hasCeilingFlag := raw[models.CeilingDeferredKey]; !hasCeilingFlag || ceilingFlag != true {
		return models.CeilingDeferral{}, false, nil
	}
	deferral, _ := models.ReadCeilingDeferral(raw)
	return deferral, true, nil
}

// isStepEntryPromptKind reports whether kind is one of the deferred launches
// that carries a workflow step's own entry prompt.
func isStepEntryPromptKind(kind models.CeilingLaunchKind) bool {
	return kind == models.CeilingLaunchPromptEnsure ||
		kind == models.CeilingLaunchWorkflowStepEnsure
}

// stepEntryBindingTargetsStep reports whether deferral carries a valid
// workflow-entry binding addressed to stepID.
func stepEntryBindingTargetsStep(deferral models.CeilingDeferral, stepID string) (bool, error) {
	binding, present, err := models.ReadCeilingWorkflowEntryBinding(deferral.Payload)
	if err != nil {
		return false, err
	}
	return present && binding.DestinationStepID == stepID, nil
}

// transitionLifecycleMode identifies the caller-owned part of a transition.
// Guarded decisions use a session-independent mode because the session passed
// by the engine is the decider's session, not the assignee's destination
// session. Keeping this distinction explicit prevents the on_turn_start
// lifecycle from being reused for quorum transitions by accident.
type transitionLifecycleMode uint8

const (
	transitionLifecycleWithOnEnter transitionLifecycleMode = iota
	transitionLifecycleOnTurnStart
	transitionLifecycleGuardedDecision
)

// applyGuardedTransitionLifecycle is the service-owned lifecycle bridge for
// quorum re-evaluation. The engine still selects the target and owns the CAS,
// but transition history and task-level terminal handling stay in the
// orchestrator path. The decider session is not changed.
//
// Session-shaped on_enter work is deliberately NOT triggered here:
// sessionID is the decider's session (reviewer/approver), not the task's
// assignee, so dispatching on_enter would hand auto_start_agent's session
// continuation that same decider session. Office's reactivity
// (office/dashboard.runReactivityForDecision) is what wakes the assignee.
// Engine-owned on_enter actions (clear_decisions, ensure_participant_seat,
// queue_run_for_each_participant) are unaffected — they run unconditionally
// via the CAS commit's dispatchStepEntry call below.
func (s *Service) applyGuardedTransitionLifecycle(
	ctx context.Context, taskID, sessionID, fromStepID, toStepID string, trigger engine.Trigger,
) (bool, error) {
	if s.workflowStore == nil {
		return false, errors.New("workflow store is not initialized")
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return false, fmt.Errorf("load task for guarded transition lifecycle: %w", err)
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("load session for guarded transition lifecycle: %w", err)
	}

	casAttempted := false
	casApplied := false
	var commitErr error
	lifecycleApplied := s.applyEngineTransitionWithCommitResultMode(
		ctx,
		taskID,
		session,
		engine.HandleResult{Transitioned: true, FromStepID: fromStepID, ToStepID: toStepID},
		trigger,
		task.Description,
		transitionLifecycleGuardedDecision,
		func(commitCtx context.Context) (workflowTransitionCommitResult, error) {
			casAttempted = true
			transitionCtx := commitCtx
			if !steptelemetry.HasTrigger(transitionCtx) {
				transitionCtx = engineTransitionAttribution(transitionCtx, sessionID, trigger)
			}
			committedTask, oldWorkflowID, oldState, applied, wipLimit, err := s.workflowStore.applyTransitionIfAtStepRaw(
				transitionCtx, taskID, fromStepID, toStepID,
			)
			if err != nil {
				commitErr = err
				return workflowTransitionCommitResult{}, err
			}
			if !applied {
				return workflowTransitionCommitResult{}, nil
			}
			casApplied = true
			s.clearLowDiskResumeForTaskStep(ctx, taskID, fromStepID)
			// The raw CAS commit intentionally has no side effects. The shared
			// lifecycle helper performs the remaining task-level work below.
			s.publishTaskUpdated(ctx, committedTask, oldWorkflowID)
			s.workflowStore.publishCommittedCompletion(ctx, committedTask, oldState)
			s.workflowStore.pullNextTaskOnVacate(ctx, fromStepID, taskID)
			return workflowTransitionCommitResult{
				Applied:        true,
				AdmissionKnown: true,
				WIPAdmitted:    committedTask.QueuedForStepID != toStepID || committedTask.WIPAdmitted,
				WIPLimit:       wipLimit,
			}, nil
		},
		nil,
	)
	if commitErr != nil {
		return false, fmt.Errorf("commit guarded transition: %w", commitErr)
	}
	if lifecycleApplied || casApplied {
		return true, nil
	}
	if casAttempted {
		// A false CAS is an expected concurrent re-evaluation outcome.
		return false, nil
	}
	return false, errors.New("guarded transition lifecycle did not apply")
}

// applyEngineTransition is the legacy wrapper for session-originated
// transitions. Guarded decisions must use applyEngineTransitionWithMode so
// they cannot be mistaken for an on_turn_start transition.
func (s *Service) applyEngineTransition(
	ctx context.Context, taskID string, session *models.TaskSession,
	result engine.HandleResult, trigger engine.Trigger, taskDescription string,
	triggerOnEnter bool,
) bool {
	mode := transitionLifecycleOnTurnStart
	if triggerOnEnter {
		mode = transitionLifecycleWithOnEnter
	}
	return s.applyEngineTransitionWithMode(ctx, taskID, session, result, trigger, taskDescription, mode)
}

// applyEngineTransitionWithCommit preserves the legacy helper contract for
// session-originated transitions. Guarded decisions use the explicit mode
// variant so they cannot be mistaken for on_turn_start.
func (s *Service) applyEngineTransitionWithCommit(
	ctx context.Context, taskID string, session *models.TaskSession,
	result engine.HandleResult, trigger engine.Trigger, taskDescription string,
	triggerOnEnter bool, commit func(context.Context) (bool, error),
) bool {
	mode := transitionLifecycleOnTurnStart
	if triggerOnEnter {
		mode = transitionLifecycleWithOnEnter
	}
	return s.applyEngineTransitionWithCommitMode(ctx, taskID, session, result, trigger, taskDescription, mode, commit)
}

// applyEngineTransitionWithMode applies an engine-evaluated transition with
// an explicit lifecycle mode: on_exit, DB transition, data patches, and
// optional on_enter processing. Returns true if the transition was applied.
func (s *Service) applyEngineTransitionWithMode(
	ctx context.Context, taskID string, session *models.TaskSession,
	result engine.HandleResult, trigger engine.Trigger, taskDescription string,
	mode transitionLifecycleMode,
) bool {
	return s.applyEngineTransitionWithModeAndOnEnterCompletion(
		ctx, taskID, session, result, trigger, taskDescription, mode, nil,
	)
}

func (s *Service) applyEngineTransitionWithModeAndOnEnterCompletion(
	ctx context.Context, taskID string, session *models.TaskSession,
	result engine.HandleResult, trigger engine.Trigger, taskDescription string,
	mode transitionLifecycleMode, onEnterComplete func(bool),
) bool {
	return s.applyEngineTransitionWithCommitResultMode(ctx, taskID, session, result, trigger, taskDescription, mode,
		func(commitCtx context.Context) (workflowTransitionCommitResult, error) {
			return s.workflowStore.applyTransitionReportingApplied(commitCtx, taskID, session.ID, result.FromStepID, result.ToStepID, trigger)
		}, onEnterComplete)
}

func (s *Service) recoverCompletedTurnAfterWorkflowPreflightFailure(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	result engine.HandleResult,
) {
	if session == nil || !result.Transitioned || s.turnService == nil ||
		!workflowProfileSwitchGuardIsHeld(ctx, session.ID) {
		return
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("could not verify workflow source after completion preflight failure",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return
	}
	if task == nil || task.WorkflowStepID != result.FromStepID {
		return
	}
	currentSession, err := s.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		s.logger.Warn("could not reload session after completion preflight failure",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return
	}
	if currentSession == nil || currentSession.TaskID != taskID ||
		currentSession.State != models.TaskSessionStateRunning {
		return
	}
	activeTurnID, err := s.peekActiveTurnID(ctx, currentSession.ID)
	if err != nil {
		s.logger.Warn("could not check active turn after completion preflight failure; skipping recovery",
			zap.String("task_id", taskID),
			zap.String("session_id", currentSession.ID),
			zap.Error(err))
		return
	}
	if activeTurnID != "" {
		return
	}
	s.setSessionWaitingForInput(ctx, taskID, currentSession.ID, currentSession)
	// Early settled-state convergence may already have moved the session to
	// WAITING, which makes the helper above a no-op. Reconcile REVIEW here so
	// the failed workflow preflight cannot leave an idle task IN_PROGRESS.
	s.writeTaskReviewState(ctx, taskID, currentSession.ID)
}

// applyEngineTransitionWithCommitMode adapts bool-only commit callbacks to the
// shared transition lifecycle.
func (s *Service) applyEngineTransitionWithCommitMode(
	ctx context.Context, taskID string, session *models.TaskSession,
	result engine.HandleResult, trigger engine.Trigger, taskDescription string,
	mode transitionLifecycleMode, commit func(context.Context) (bool, error),
) bool {
	return s.applyEngineTransitionWithCommitResultMode(ctx, taskID, session, result, trigger, taskDescription, mode,
		func(commitCtx context.Context) (workflowTransitionCommitResult, error) {
			applied, err := commit(commitCtx)
			return workflowTransitionCommitResult{Applied: applied}, err
		}, nil)
}

// applyEngineTransitionWithCommitResultMode gates destination lifecycle work
// with the admission decision returned by the committed transition.
//
//nolint:cyclop,gocognit,funlen // this coordinates independent transition lifecycle stages.
func (s *Service) applyEngineTransitionWithCommitResultMode(
	ctx context.Context, taskID string, session *models.TaskSession,
	result engine.HandleResult, trigger engine.Trigger, taskDescription string,
	mode transitionLifecycleMode, commit func(context.Context) (workflowTransitionCommitResult, error),
	onEnterComplete func(bool),
) bool {
	ctx = withWorkflowMetaCache(ctx)
	sessionLifecycle := mode != transitionLifecycleGuardedDecision
	settleFailedTransitionSession := func() {
		if !sessionLifecycle {
			return
		}
		if trigger == engine.TriggerOnTurnStart {
			s.reportWorkflowTurnStartPreparationError(
				ctx,
				taskID,
				session.ID,
				s.prepareWorkflowTurnStartSessionState(ctx, taskID, session.ID),
			)
			return
		}
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
	}
	// Validate the target step exists BEFORE persisting the transition.
	// This prevents the task from being moved to an invalid step_id
	// (e.g., a template-level alias like "review" that doesn't resolve to a real UUID).
	targetStep, err := s.workflowStepGetter.GetStep(ctx, result.ToStepID)
	if err != nil {
		s.markStepCompletionBlocked(ctx, taskID, result.FromStepID, session.ID, models.StepCompletionReasonDestinationUnavailable)
		recordWorkflowTransitionError(ctx, err)
		s.logger.Warn("target step not found, skipping transition",
			zap.String("step_id", result.ToStepID),
			zap.Error(err))
		settleFailedTransitionSession()
		return false
	}
	if sessionLifecycle {
		if err := s.preflightWorkflowStepCredentials(ctx, taskID, session, targetStep); err != nil {
			s.markStepCompletionBlocked(ctx, taskID, result.FromStepID, session.ID, models.StepCompletionReasonDestinationUnavailable)
			recordWorkflowTransitionError(ctx, err)
			s.logger.Warn("target profile credential preflight failed, skipping transition",
				zap.String("task_id", taskID),
				zap.String("step_id", result.ToStepID),
				zap.Error(err))
			if trigger == engine.TriggerOnTurnComplete {
				s.recoverCompletedTurnAfterWorkflowPreflightFailure(ctx, taskID, session, result)
			}
			return false
		}
	}

	terminalTarget := s.workflowStepIsTerminal(ctx, targetStep.ID)

	fromStep, err := s.loadWorkflowStepForLifecycle(ctx, result.FromStepID, "transition source")
	if err != nil {
		recordWorkflowTransitionError(ctx, err)
		s.logger.Warn("failed to load from-step for on_exit",
			zap.String("step_id", result.FromStepID),
			zap.Error(err))
		settleFailedTransitionSession()
		return false
	}
	if trigger == engine.TriggerOnTurnComplete && fromStep.CompletionConditions != nil {
		completionTask, taskErr := s.repo.GetTask(ctx, taskID)
		if taskErr != nil {
			recordWorkflowTransitionError(ctx, taskErr)
			settleFailedTransitionSession()
			return false
		}
		completionCtx, completionAllowed := s.verifyAutomaticWorkflowCompletion(ctx, taskID, completionTask, fromStep)
		if !completionAllowed {
			settleFailedTransitionSession()
			return false
		}
		ctx = completionCtx
	}
	if sessionLifecycle && !terminalTarget {
		s.processOnExit(ctx, taskID, session, fromStep)
	}

	// An independent Chat send stays on its own tab. If it moves the task
	// into an auto-start step, dispatch separately using the committed entry.
	independentStart := mode == transitionLifecycleOnTurnStart && session.IsAdHoc() && targetStep.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent)
	var stepEntry *stepentry.AllocationResult
	applyCtx := ctx
	if mode == transitionLifecycleWithOnEnter || independentStart {
		stepEntry = &stepentry.AllocationResult{}
		applyCtx = stepentry.WithResultHolder(applyCtx, stepEntry)
	}
	var consumedSignal *models.PendingStepCompletionSignal
	if sessionLifecycle && trigger == engine.TriggerOnTurnComplete {
		if signal, has := s.matchingStepCompletionSignal(ctx, taskID, result.FromStepID, session); has {
			consumedSignal = signal
		}
	}
	commitResult, err := commit(applyCtx)
	if err != nil {
		s.releaseTurnCompletionGenerationForCompletion(ctx, taskID, result.FromStepID, session)
		s.recordCompletionGateRefusal(ctx, taskID, result.FromStepID, session.ID, err)
		recordWorkflowTransitionError(ctx, err)
		s.logger.Error("failed to apply engine transition",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		settleFailedTransitionSession()
		return false
	}
	if !commitResult.Applied {
		s.markWorkflowCompletionProofStale(ctx, taskID, result.FromStepID)
		s.releaseTurnCompletionGenerationForCompletion(ctx, taskID, result.FromStepID, session)
		recordWorkflowTransitionError(ctx, errors.New("workflow transition commit was not applied"))
		return false
	}
	if sessionLifecycle {
		s.clearLowDiskResumeForTaskStep(ctx, taskID, result.FromStepID)
	}
	if mode == transitionLifecycleOnTurnStart {
		markWorkflowTurnStartApplied(ctx, session.ID)
	}
	s.recordWorkflowReviewOfferAfterTransition(ctx, taskID, result.FromStepID, result.ToStepID, session.ID, consumedSignal)

	if sessionLifecycle && terminalTarget {
		s.processOnExit(ctx, taskID, session, fromStep)
	}

	// ADR 0015 — record the audit row before the pending signal (if any) is
	// cleared. Only an on_turn_complete transition can have consumed a signal;
	// guarded decision transitions do not mutate the decider's signal bag.

	historyTrigger := wfmodels.StepTransitionTriggerAutoComplete
	switch trigger {
	case engine.TriggerOnTurnStart:
		historyTrigger = wfmodels.StepTransitionTriggerTurnStart
	case engine.TriggerOnChildrenCompleted:
		historyTrigger = wfmodels.StepTransitionTriggerChildrenCompleted
	case engine.TriggerOnAgentError:
		historyTrigger = wfmodels.StepTransitionTriggerAgentError
	case engine.TriggerOnPRMerged:
		historyTrigger = wfmodels.StepTransitionTriggerPRMerged
	case engine.TriggerOnPRClosed:
		historyTrigger = wfmodels.StepTransitionTriggerPRClosed
	}
	s.recordAutoStepTransition(ctx, session.ID, result.FromStepID, result.ToStepID, consumedSignal, historyTrigger)

	// ADR 0015 — a successful on_turn_complete transition consumes any
	// pending step-completion signal for the source step. The bag must be
	// cleared so the next step's gating starts from a clean slate. A guarded
	// decision must leave the decider session untouched.
	if sessionLifecycle && trigger == engine.TriggerOnTurnComplete {
		s.clearConsumedStepSignal(ctx, session)
	}

	if len(result.DataPatch) > 0 && sessionLifecycle {
		if err := s.workflowStore.PersistData(ctx, session.ID, result.DataPatch); err != nil {
			s.logger.Warn("failed to persist workflow data patch",
				zap.String("session_id", session.ID),
				zap.Error(err))
		}
	}

	commitResult, admissionKnown := s.workflowTransitionAdmissionResult(
		ctx, taskID, session.ID, result, targetStep, commitResult,
	)
	if !admissionKnown {
		settleFailedTransitionSession()
		return true
	}
	if !commitResult.WIPAdmitted {
		return s.deferWorkflowTransitionEntry(ctx, taskID, session, result, mode, sessionLifecycle, commitResult.WIPLimit)
	}

	if terminalTarget {
		s.markTaskCompletedForTerminalStep(ctx, taskID, targetStep.ID)
	}

	if mode == transitionLifecycleGuardedDecision {
		return true
	}
	if mode == transitionLifecycleOnTurnStart {
		if independentStart {
			s.launchProcessOnEnter(withoutWorkflowProfileSwitchGuard(context.WithoutCancel(ctx)), taskID, session, targetStep, taskDescription, stepEntry.TransitionID, fromStep, onEnterComplete)
			return true
		}
		// on_turn_start transitions: user is about to send a message, no
		// on_enter needed. We still need to switch the agent profile if the
		// target step requires a different one — the next prompt should go
		// to the correct agent.
		effectiveSession, _, prepareErr := s.prepareWorkflowStepSession(
			ctx, taskID, session, targetStep, fromStep,
		)
		if prepareErr != nil {
			s.reportWorkflowTurnStartPreparationError(ctx, taskID, session.ID, prepareErr)
			return false
		}
		if effectiveSession == nil || effectiveSession.ID == "" {
			err := errors.New("workflow on_turn_start session preparation returned no recipient")
			s.reportWorkflowTurnStartPreparationError(ctx, taskID, session.ID, err)
			return false
		}
		if !session.IsAdHoc() {
			markWorkflowTurnStartRecipient(ctx, effectiveSession.ID)
		}
		if err := s.prepareWorkflowTurnStartSessionState(ctx, taskID, effectiveSession.ID); err != nil {
			s.reportWorkflowTurnStartPreparationError(ctx, taskID, effectiveSession.ID, err)
			return false
		}
		return true
	}

	// An external trigger can move a task while its agent is still in a turn.
	// That session stays RUNNING so on_enter queues the step prompt.
	//
	// When triggered from on_turn_complete, the agent has finished its turn but
	// handleAgentReady returns early without setting WAITING_FOR_INPUT (because the
	// transition already occurred). The session is still RUNNING in the DB.
	// Flip to WAITING_FOR_INPUT so that autoStartStepPrompt in processOnEnter sends
	// the prompt directly instead of queueing it — the queue would never be drained
	// because handleAgentReady already returned.
	//
	// Mirror setSessionWaitingForInput's task-state side effect: write
	// tasks.state = REVIEW so the kanban card drops out of IN_PROGRESS. Without
	// this, an engine-driven on_turn_complete transition would persist the
	// new workflow step + flip the session but leave tasks.state stale at
	// IN_PROGRESS, leaving the spinner spinning in the new column even though
	// the agent has paused. If the target step's on_enter starts another agent,
	// setSessionRunning will flip tasks.state back to IN_PROGRESS — the
	// REVIEW write is a safe intermediate when no sibling session is already
	// working; otherwise the task should remain IN_PROGRESS until all active
	// agent work has paused.
	if sessionMidTurn(session) && !s.carryActiveTurnForAutoStart(ctx, trigger, session.ID, targetStep) {
		s.updateTaskSessionState(ctx, taskID, session.ID, models.TaskSessionStateWaitingForInput, "", false, session)
		session.State = models.TaskSessionStateWaitingForInput
		if !terminalTarget {
			s.writeTaskReviewState(ctx, taskID, session.ID)
		}
	}

	// Launch processOnEnter asynchronously to avoid blocking the stream reader goroutine.
	// When triggered from on_turn_complete, the entire call chain runs in the WebSocket
	// stream reader goroutine (G_reader). processOnEnter may call resetAgentContext →
	// ResetAgentContext → sendStreamRequest, which blocks G_reader waiting for a response
	// that can only be delivered by G_reader reading from the same WebSocket — a deadlock.
	// The DB transition is already persisted above, so it's safe to process on_enter async.
	var transitionID int64
	if stepEntry != nil {
		transitionID = stepEntry.TransitionID
	}
	// The caller may still hold the source session guard, but this work runs
	// asynchronously after that guard is released. Clear the synchronous
	// ownership marker so profile-switch parking acquires its own guard.
	s.launchProcessOnEnter(
		withoutWorkflowProfileSwitchGuard(context.WithoutCancel(ctx)), taskID, session, targetStep,
		taskDescription, transitionID, fromStep, onEnterComplete,
	)
	return true
}

// carryActiveTurnForAutoStart reports whether a move must leave the session
// mid-turn, and records that turn when it must: an external trigger fired during
// an ACP turn and the destination auto-starts the agent, so its prompt is queued
// until that turn ends.
func (s *Service) carryActiveTurnForAutoStart(
	ctx context.Context, trigger engine.Trigger, sessionID string, targetStep *wfmodels.WorkflowStep,
) bool {
	switch trigger {
	case engine.TriggerOnChildrenCompleted, engine.TriggerOnPRMerged, engine.TriggerOnPRClosed:
	default:
		return false
	}
	if !targetStep.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
		return false
	}
	turnID, active := s.activeTurns.Load(sessionID)
	if !active || s.agentManager.IsPassthroughSession(ctx, sessionID) {
		return false
	}
	s.carriedTurns.Store(sessionID, turnID)
	return true
}

// settleCarriedTurn settles the end of a turn that a move carried into another
// step, and reports whether this completion was that turn's.
func (s *Service) settleCarriedTurn(ctx context.Context, taskID string, session *models.TaskSession) bool {
	turnID := models.WorkflowCompletionTurnIDFromContext(ctx, taskID, session.ID)
	if turnID == "" || !s.carriedTurns.CompareAndDelete(session.ID, turnID) {
		return false
	}
	if err := s.recordNotRequiredDeliveryWorkflowOutcome(ctx, taskID, workflowEffectFromContext(ctx)); err != nil {
		s.logger.Warn("failed to record carried turn completion outcome",
			zap.String("task_id", taskID), zap.Error(err))
	}
	s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
	return true
}

func (s *Service) workflowTransitionAdmissionResult(
	ctx context.Context,
	taskID, sessionID string,
	result engine.HandleResult,
	targetStep *wfmodels.WorkflowStep,
	commitResult workflowTransitionCommitResult,
) (workflowTransitionCommitResult, bool) {
	if commitResult.AdmissionKnown {
		return commitResult, true
	}
	queuedTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to reload task after committed workflow transition",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("from_step_id", result.FromStepID),
			zap.String("to_step_id", result.ToStepID),
			zap.Error(err))
		return workflowTransitionCommitResult{}, false
	}
	if queuedTask == nil {
		s.logger.Warn("task reload returned no task after committed workflow transition",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("from_step_id", result.FromStepID),
			zap.String("to_step_id", result.ToStepID))
		return workflowTransitionCommitResult{}, false
	}
	commitResult.AdmissionKnown = true
	commitResult.WIPAdmitted = queuedTask.QueuedForStepID != result.ToStepID || queuedTask.WIPAdmitted
	if targetStep != nil {
		commitResult.WIPLimit = targetStep.WIPLimit
	}
	return commitResult, true
}

func (s *Service) deferWorkflowTransitionEntry(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	result engine.HandleResult,
	mode transitionLifecycleMode,
	sessionLifecycle bool,
	wipLimit int,
) bool {
	if !sessionLifecycle {
		return true
	}
	s.logger.Info("workflow on_enter deferred until destination step admits the task",
		zap.String("task_id", taskID),
		zap.String("session_id", session.ID),
		zap.String("from_step_id", result.FromStepID),
		zap.String("to_step_id", result.ToStepID),
		zap.Int("wip_limit", wipLimit),
		zap.String("reason", "wip_limit_reached"))
	if mode != transitionLifecycleOnTurnStart {
		s.setSessionWaitingForInput(ctx, taskID, session.ID, session)
		return true
	}
	if err := s.prepareWorkflowTurnStartSessionState(ctx, taskID, session.ID); err != nil {
		s.reportWorkflowTurnStartPreparationError(ctx, taskID, session.ID, err)
		return false
	}
	return true
}

func (s *Service) launchProcessOnEnter(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	targetStep *wfmodels.WorkflowStep,
	taskDescription string,
	transitionID int64,
	sourceStep *wfmodels.WorkflowStep,
	onComplete func(bool),
) {
	go func() {
		defer func() {
			if s.onProcessOnEnterComplete != nil {
				s.onProcessOnEnterComplete()
			}
		}()
		if s.beforeProcessOnEnter != nil {
			s.beforeProcessOnEnter()
		}
		s.processOnEnterWithCompletion(ctx, taskID, session, targetStep, taskDescription, transitionID, sourceStep, onComplete)
	}()
}

// processOnTurnStartViaEngine uses the workflow engine to evaluate on_turn_start
// actions. Falls back to the legacy method when the engine is not initialized.
// Returns true if a step transition occurred.
func (s *Service) processOnTurnStartViaEngine(ctx context.Context, taskID string, session *models.TaskSession) bool {
	transitioned, _ := s.processOnTurnStartViaEngineResult(ctx, taskID, session)
	return transitioned
}

func (s *Service) processOnTurnStartViaEngineResult(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) (bool, error) {
	return s.processOnTurnStartViaEngineResultWithBeforeTransition(ctx, taskID, session, nil)
}

func (s *Service) processOnTurnStartViaEngineResultWithBeforeTransition(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	beforeTransition func() error,
) (bool, error) {
	if session == nil || models.IsCompletionFollowUpSession(session.Metadata) {
		return false, nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to load task for on_turn_start",
			zap.String("task_id", taskID), zap.Error(err))
		return false, err
	}

	if s.workflowEngine == nil {
		return s.processOnTurnStartViaLegacyResult(ctx, task, session, beforeTransition)
	}

	return s.processOnTurnStartViaWorkflowEngine(ctx, taskID, task, session, beforeTransition)
}

func (s *Service) processOnTurnStartViaLegacyResult(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	beforeTransition func() error,
) (bool, error) {
	transitionCapture := &workflowTransitionErrorCapture{}
	transitionCtx := withWorkflowTransitionErrorCapture(ctx, transitionCapture)
	transitioned, err := s.processOnTurnStartWithBeforeTransition(
		transitionCtx, task, session, beforeTransition, beforeTransition != nil,
	)
	if err != nil {
		return false, err
	}
	if transitionCapture.err != nil {
		return false, transitionCapture.err
	}
	return transitioned, nil
}

func (s *Service) processOnTurnStartViaWorkflowEngine(
	ctx context.Context,
	taskID string,
	task *models.Task,
	session *models.TaskSession,
	beforeTransition func() error,
) (bool, error) {
	if session.ID == "" || s.workflowStepGetter == nil || task.WorkflowStepID == "" || task.IsEphemeral {
		return false, nil
	}

	state := s.buildMachineState(ctx, task, session)
	result, err := s.workflowEngine.HandleTrigger(ctx, engine.HandleInput{
		TaskID:         taskID,
		SessionID:      session.ID,
		Trigger:        engine.TriggerOnTurnStart,
		EvaluateOnly:   true,
		PreloadedState: &state,
	})
	if err != nil {
		s.logger.Error("workflow engine error on_turn_start",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return false, err
	}

	if !result.Transitioned {
		return false, nil
	}
	if beforeTransition != nil {
		if err := beforeTransition(); err != nil {
			return false, err
		}
	}
	return s.applyOnTurnStartWorkflowEngineTransition(ctx, taskID, task, session, result)
}

func (s *Service) applyOnTurnStartWorkflowEngineTransition(
	ctx context.Context,
	taskID string,
	task *models.Task,
	session *models.TaskSession,
	result engine.HandleResult,
) (bool, error) {
	s.logger.Info("engine: on_turn_start transition",
		zap.String("task_id", taskID),
		zap.String("session_id", session.ID),
		zap.String("from_step_id", result.FromStepID),
		zap.String("to_step_id", result.ToStepID))

	// on_turn_start does NOT trigger on_enter (user's message is the next prompt).
	transitionCapture := &workflowTransitionErrorCapture{}
	transitionCtx := withWorkflowTransitionErrorCapture(ctx, transitionCapture)
	transitioned := s.applyEngineTransitionWithMode(
		transitionCtx, taskID, session, result, engine.TriggerOnTurnStart, task.Description, transitionLifecycleOnTurnStart,
	)
	if transitionCapture.err != nil {
		return false, transitionCapture.err
	}
	if !transitioned {
		return false, errors.New("workflow on_turn_start transition was not applied")
	}
	return true, nil
}

func isServerWorkflowWaitWake(msg *messagequeue.QueuedMessage) bool {
	if msg == nil || msg.Metadata == nil || msg.QueuedBy != messagequeue.QueuedByServer {
		return false
	}
	waitID, _ := msg.Metadata["workflow_wait_id"].(string)
	return waitID != "" && msg.ID == "wfwait_wake_"+waitID
}

func (s *Service) queuedWorkflowWaitWakeIsStale(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
) (bool, error) {
	if queuedMsg == nil || queuedMsg.Metadata == nil {
		return false, nil
	}
	waitID, _ := queuedMsg.Metadata["workflow_wait_id"].(string)
	if waitID == "" || queuedMsg.QueuedBy != messagequeue.QueuedByServer {
		return false, nil
	}
	store, ok := s.workflowWaitStore()
	if !ok {
		return false, errors.New("workflow wait store unavailable")
	}
	wait, err := store.GetWorkflowWait(ctx, identity.TaskID, waitID)
	if err != nil {
		return false, err
	}
	if wait == nil || !isServerWorkflowWaitWake(queuedMsg) {
		return true, nil
	}
	current, err := s.workflowWaitVisitCurrent(ctx, wait)
	if err != nil {
		return false, err
	}
	return !current || wait.SessionID != identity.SessionID || wait.SessionIncarnationID != identity.SessionIncarnationID ||
		wait.SettlementID != queuedMsg.Metadata["workflow_wait_settlement_id"] || wait.QueueMessageID != queuedMsg.ID ||
		(wait.State != models.WorkflowWaitStateDispatched && wait.State != models.WorkflowWaitStateDispatching && wait.State != models.WorkflowWaitStateDelivered), nil
}
