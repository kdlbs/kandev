package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	workflowWaitKindProcess      = "process"
	workflowResultUnsupported    = "unsupported"
	workflowProcessStatusExited  = "exited"
	workflowProcessStatusStopped = "stopped"
)

// WorkflowProcessObserver revalidates managed process handles for a task
// session against the exact lifecycle instance.
type WorkflowProcessObserver interface {
	ListWorkflowProcesses(context.Context, string) ([]models.WorkflowProcessObservation, error)
	GetWorkflowProcess(context.Context, string, string) (models.WorkflowProcessObservation, error)
}

// SetWorkflowProcessObserver wires managed process observation for waits.
func (s *Service) SetWorkflowProcessObserver(observer WorkflowProcessObserver) {
	s.workflowProcessObserver = observer
}

func (s *Service) subscribeWorkflowProcessEvents() {
	if s.eventBus == nil {
		return
	}
	if _, err := s.eventBus.Subscribe(events.BuildProcessStatusWildcardSubject(), s.handleWorkflowProcessStatusEvent); err != nil {
		s.logger.Error("failed to subscribe to process status events", zap.Error(err))
	}
}

type workflowProcessStatusEvent struct {
	SessionID  string `json:"session_id"`
	ProcessID  string `json:"process_id"`
	InstanceID string `json:"instance_id"`
	Status     string `json:"status"`
	ExitCode   *int   `json:"exit_code"`
	HintKey    string `json:"-"`
}

func (s *Service) handleWorkflowProcessStatusEvent(ctx context.Context, event *bus.Event) error {
	status, ok := decodeWorkflowProcessStatusEvent(event)
	if !ok {
		return nil
	}
	status.HintKey = workflowHintKey(event, workflowWaitKindProcess)
	session, ok := s.workflowProcessEventSession(ctx, status.SessionID)
	if !ok {
		return nil
	}
	store, ok := s.workflowWaitStore()
	if !ok {
		return nil
	}
	waits, err := store.ListActiveWorkflowWaitsForSessionCandidate(ctx,
		session.TaskID, session.ID, session.QueueIncarnationID, workflowWaitKindProcess, status.ProcessID)
	if err != nil {
		return nil
	}
	s.reconcileMatchingWorkflowProcessWaits(ctx, store, waits, status)
	return nil
}

func decodeWorkflowProcessStatusEvent(event *bus.Event) (workflowProcessStatusEvent, bool) {
	var status workflowProcessStatusEvent
	if event == nil || event.Data == nil {
		return status, false
	}
	encoded, err := json.Marshal(event.Data)
	if err != nil {
		return status, false
	}
	if err := json.Unmarshal(encoded, &status); err != nil || status.SessionID == "" || status.ProcessID == "" {
		return status, false
	}
	return status, true
}

func (s *Service) workflowProcessEventSession(
	ctx context.Context,
	sessionID string,
) (*models.TaskSession, bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.QueueIncarnationID == "" {
		return nil, false
	}
	return session, true
}

func workflowProcessStatusIsTerminal(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case workflowProcessStatusExited, agentEventFailed, workflowProcessStatusStopped:
		return true
	default:
		return false
	}
}

func (s *Service) reconcileMatchingWorkflowProcessWaits(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	waits []*models.WorkflowWait,
	status workflowProcessStatusEvent,
) {
	for _, wait := range waits {
		if wait == nil || wait.Kind != workflowWaitKindProcess || wait.CandidateRef != status.ProcessID ||
			status.InstanceID == "" || wait.SourceGeneration != status.InstanceID {
			continue
		}
		mode := workflowWaitClaimProbe
		if workflowProcessStatusIsTerminal(status.Status) {
			mode = workflowWaitClaimEvent
		}
		if mode == workflowWaitClaimEvent {
			if settled := s.reconcileWorkflowProcessHintEvent(ctx, store, wait, status.HintKey); settled != nil {
				s.relayWorkflowWait(ctx, store, settled)
			}
			continue
		}
		if settled := s.reconcileWorkflowProcessWait(ctx, store, wait, mode); settled != nil {
			s.relayWorkflowWait(ctx, store, settled)
		}
	}
}

func (s *Service) reconcileWorkflowProcessHintEvent(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	hintKey string,
) *models.WorkflowWait {
	now := time.Now().UTC()
	totalAttempts := wait.EvaluationBudget() - 1
	if totalAttempts < 1 {
		totalAttempts = 1
	}
	claimed, acquired, err := store.ClaimWorkflowWaitHintObservation(ctx, wait.WaitID, now, hintKey, 1, totalAttempts)
	if err != nil {
		return nil
	}
	if !acquired {
		steptelemetry.RecordWorkflowDuplicateRequest("provider", "coalesced")
		return nil
	}
	release := func() {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, claimed.WaitID, claimed.Version)
	}
	if s.workflowProcessObserver == nil {
		release()
		return s.reconcilePrecheckedWorkflowProcessEvent(ctx, store, wait, "process:unsupported")
	}
	observation, observationErr := s.workflowProcessObserver.GetWorkflowProcess(ctx, claimed.SessionID, claimed.CandidateRef)
	if observationErr != nil {
		release()
		if errors.Is(observationErr, models.ErrWorkflowProcessUnsupported) {
			return s.reconcilePrecheckedWorkflowProcessEvent(ctx, store, wait, "process:unsupported")
		}
		if errors.Is(observationErr, models.ErrWorkflowProcessLost) {
			return s.reconcilePrecheckedWorkflowProcessEvent(ctx, store, wait, "process:lost")
		}
		_, _ = store.MarkWorkflowWaitEventPending(ctx, claimed.WaitID, now)
		return nil
	}
	if observation.ProcessID != wait.CandidateRef || observation.SessionID != wait.SessionID ||
		observation.InstanceID != wait.SourceGeneration {
		release()
		return s.reconcilePrecheckedWorkflowProcessEvent(ctx, store, wait, "process:lost")
	}
	if !observation.Terminal() {
		release()
		return nil
	}
	resultRef := observation.ResultRef
	if resultRef == "" {
		resultRef = models.WorkflowProcessResultRef(observation)
	}
	release()
	return s.reconcilePrecheckedWorkflowProcessEvent(ctx, store, wait, resultRef)
}

func (s *Service) reconcilePrecheckedWorkflowWaitEvent(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	resultRef, exhaustedResult string,
	settle func(context.Context, workflowWaitRecoveryStore, string, int64, string) *models.WorkflowWait,
	retry func(context.Context, workflowWaitRecoveryStore, *models.WorkflowWait) *models.WorkflowWait,
) *models.WorkflowWait {
	now := time.Now().UTC()
	claimed, acquired, exhausted, err := claimWorkflowWaitForMode(ctx, store, wait.WaitID, now, workflowWaitClaimEvent)
	if err != nil {
		return nil
	}
	if exhausted {
		if strings.TrimSpace(resultRef) == "" {
			resultRef = exhaustedResult
		}
		return settle(ctx, store, wait.WaitID, claimed.Version, resultRef)
	}
	if !acquired {
		return s.retryWorkflowWaitEventPending(ctx, store, wait.WaitID, claimed, now, retry)
	}
	return settle(ctx, store, wait.WaitID, claimed.Version, resultRef)
}

func (s *Service) reconcilePrecheckedWorkflowProcessEvent(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	resultRef string,
) *models.WorkflowWait {
	return s.reconcilePrecheckedWorkflowWaitEvent(ctx, store, wait, resultRef,
		"process:observation_budget_exhausted", settleWorkflowProcessWait,
		func(ctx context.Context, store workflowWaitRecoveryStore, current *models.WorkflowWait) *models.WorkflowWait {
			return s.reconcileWorkflowProcessWait(ctx, store, current, workflowWaitClaimEvent)
		})
}

func (s *Service) reconcileWorkflowProcessWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	mode workflowWaitClaimMode,
) *models.WorkflowWait {
	if wait == nil || wait.Kind != workflowWaitKindProcess {
		return nil
	}
	now := time.Now().UTC()
	claimed, acquired, exhausted, err := claimWorkflowWaitForMode(ctx, store, wait.WaitID, now, mode)
	if err != nil {
		return nil
	}
	if exhausted {
		return settleWorkflowProcessWait(ctx, store, wait.WaitID, claimed.Version, "process:observation_budget_exhausted")
	}
	if !acquired {
		if mode == workflowWaitClaimEvent {
			if settled := s.retryWorkflowWaitEventPending(ctx, store, wait.WaitID, claimed, now,
				func(ctx context.Context, store workflowWaitRecoveryStore, current *models.WorkflowWait) *models.WorkflowWait {
					return s.reconcileWorkflowProcessWait(ctx, store, current, workflowWaitClaimEvent)
				}); settled != nil {
				return settled
			}
		}
		steptelemetry.RecordWorkflowDuplicateRequest("provider", "coalesced")
		return nil
	}
	return s.reconcileClaimedWorkflowProcessWait(ctx, store, claimed, mode == workflowWaitClaimEvent)
}

func (s *Service) retryPendingWorkflowProcessWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	claimed *models.WorkflowWait,
) *models.WorkflowWait {
	return s.retryPendingWorkflowWaitRecheck(ctx, store, claimed,
		func(ctx context.Context, store workflowWaitRecoveryStore, wait *models.WorkflowWait) *models.WorkflowWait {
			return s.reconcileWorkflowProcessWait(ctx, store, wait, workflowWaitClaimEvent)
		})
}

func (s *Service) reconcileClaimedWorkflowProcessWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	claimed *models.WorkflowWait,
	consumedEvent bool,
) *models.WorkflowWait {
	if s.workflowProcessObserver == nil {
		steptelemetry.RecordWorkflowWake(workflowWaitKindProcess, "observer_unsupported")
		return settleWorkflowProcessWait(ctx, store, claimed.WaitID, claimed.Version, "process:unsupported")
	}
	observation, err := s.workflowProcessObserver.GetWorkflowProcess(ctx, claimed.SessionID, claimed.CandidateRef)
	if err != nil {
		return s.reconcileWorkflowProcessObservationError(ctx, store, claimed, err, consumedEvent)
	}
	if observation.ProcessID != claimed.CandidateRef || observation.SessionID != claimed.SessionID ||
		observation.InstanceID != claimed.SourceGeneration {
		return settleWorkflowProcessWait(ctx, store, claimed.WaitID, claimed.Version, "process:lost")
	}
	if !observation.Terminal() {
		releaseWorkflowWaitEvaluation(ctx, store, claimed.WaitID, claimed.Version, consumedEvent)
		return s.retryPendingWorkflowProcessWait(ctx, store, claimed)
	}
	resultRef := observation.ResultRef
	if resultRef == "" {
		resultRef = models.WorkflowProcessResultRef(observation)
	}
	return settleWorkflowProcessWait(ctx, store, claimed.WaitID, claimed.Version, resultRef)
}

func (s *Service) reconcileWorkflowProcessObservationError(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	claimed *models.WorkflowWait,
	err error,
	consumedEvent bool,
) *models.WorkflowWait {
	if errors.Is(err, models.ErrWorkflowProcessUnsupported) {
		steptelemetry.RecordWorkflowWake(workflowWaitKindProcess, "observer_unsupported")
		return settleWorkflowProcessWait(ctx, store, claimed.WaitID, claimed.Version, "process:unsupported")
	}
	if errors.Is(err, models.ErrWorkflowProcessLost) {
		steptelemetry.RecordWorkflowWake(workflowWaitKindProcess, "observer_lost")
		return settleWorkflowProcessWait(ctx, store, claimed.WaitID, claimed.Version, "process:lost")
	}
	releaseWorkflowWaitEvaluation(ctx, store, claimed.WaitID, claimed.Version, consumedEvent)
	return s.retryPendingWorkflowProcessWait(ctx, store, claimed)
}

func settleWorkflowProcessWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	waitID string,
	version int64,
	resultRef string,
) *models.WorkflowWait {
	settled, changed, err := store.SettleWorkflowWait(ctx, waitID, version,
		models.WorkflowWaitStateReady, resultRef, time.Now().UTC())
	if err == nil && changed {
		return settled
	}
	return nil
}

func (s *Service) reconcileActiveWorkflowProcessWaits(ctx context.Context, store workflowWaitRecoveryStore) {
	waits, err := store.ListActiveWorkflowWaitsByKind(ctx, workflowWaitKindProcess, 128)
	if err != nil {
		s.logger.Warn("failed to list active process waits", zap.Error(err))
		return
	}
	for _, wait := range waits {
		if ctx.Err() != nil {
			return
		}
		if wait == nil {
			continue
		}
		if !wait.Deadline.After(time.Now().UTC()) {
			s.settleWorkflowWaitAndRelay(ctx, store, wait, models.WorkflowWaitStateExpired, "timeout", time.Now().UTC())
			continue
		}
		mode := workflowWaitClaimRestart
		if wait.PendingTerminalRefresh {
			mode = workflowWaitClaimEvent
		}
		if settled := s.reconcileWorkflowProcessWait(ctx, store, wait, mode); settled != nil {
			s.relayWorkflowWait(ctx, store, settled)
		}
	}
}

func (s *Service) reconcileScheduledWorkflowProcessWaits(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	now time.Time,
) {
	waits, err := store.ListDueWorkflowWaitsByKind(ctx, workflowWaitKindProcess, now, 128)
	if err != nil {
		s.logger.Warn("failed to list due process waits", zap.Error(err))
		return
	}
	for _, wait := range waits {
		if ctx.Err() != nil {
			return
		}
		if wait == nil {
			continue
		}
		mode := workflowWaitClaimScheduled
		if wait.PendingTerminalRefresh {
			mode = workflowWaitClaimEvent
		}
		if settled := s.reconcileWorkflowProcessWait(ctx, store, wait, mode); settled != nil {
			s.relayWorkflowWait(ctx, store, settled)
		}
	}
}

func processWorkflowWaitWakeMessage(wait *models.WorkflowWait) string {
	label := strings.TrimSpace(wait.SourceLabel)
	if label == "" {
		label = "the subscribed managed process"
	}
	ref := strings.TrimSpace(wait.ResultRef)
	suffix := " This event does not complete the workflow step."
	switch strings.TrimPrefix(ref, "process:") {
	case "lost":
		return label + " can no longer be observed on its exact execution instance. Inspect its last output manually and start a new tracked command if needed; nothing was relaunched." + suffix
	case workflowResultUnsupported:
		return label + " cannot be observed because this execution runtime does not support process observation. Inspect the process manually or update the runtime." + suffix
	case "observation_budget_exhausted":
		return label + " could not be observed within its bounded read budget. Inspect the process output manually." + suffix
	default:
		result := models.WorkflowProcessResultText(ref)
		return label + " finished with result: " + result + ". Read the bounded log reference process:" +
			wait.CandidateRef + " in this task session before taking action." + suffix
	}
}
