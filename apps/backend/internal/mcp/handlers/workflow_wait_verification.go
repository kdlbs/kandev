package handlers

import (
	"context"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// WorkflowCompletionGateReader exposes the task-owned trusted verification
// criteria used as a discoverable wait source.
type WorkflowCompletionGateReader interface {
	GetTaskCompletionGate(context.Context, string) (*models.TaskCompletionGateSnapshot, error)
}

// SetWorkflowCompletionGateReader wires trusted external verification waits.
func (h *Handlers) SetWorkflowCompletionGateReader(reader WorkflowCompletionGateReader) {
	h.workflowCompletionGateReader = reader
}

func (h *Handlers) discoverRequestedVerificationWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	kind string,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (map[string]map[string]any, *ws.Message, error) {
	if kind != "" && kind != models.WorkflowWaitKindVerification {
		return nil, nil, nil
	}
	gate, problem, response, err := h.readWorkflowVerificationGate(ctx, msg, task.ID)
	if err != nil || response != nil {
		return nil, response, err
	}
	if problem != nil {
		if kind == models.WorkflowWaitKindVerification {
			response, responseErr := workflowWaitResponse(msg, workflowWaitProblemPayload(*problem))
			return nil, response, responseErr
		}
		return nil, nil, nil
	}
	for _, criterion := range gate.Criteria {
		criterion = normalizeWorkflowVerificationCriterion(criterion)
		if strings.TrimSpace(criterion.ID) == "" {
			continue
		}
		source := workflowWaitSourceForVerification(task, session, gate.Revision, criterion, now)
		if _, upsertErr := store.UpsertWorkflowWaitSource(ctx, source, now); upsertErr != nil {
			response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to persist verification wait source", nil)
			return nil, response, responseErr
		}
	}
	return map[string]map[string]any{}, nil, nil
}

func (h *Handlers) readWorkflowVerificationGate(
	ctx context.Context,
	msg *ws.Message,
	taskID string,
) (*models.TaskCompletionGateSnapshot, *workflowWaitSourceProblem, *ws.Message, error) {
	if h.workflowCompletionGateReader == nil {
		return nil, &workflowWaitSourceProblem{
			Status: "unsupported", Reason: "trusted verification observation is unavailable on this runtime",
			NextAction: "verify the criterion manually or enable trusted verification observation",
		}, nil, nil
	}
	gate, err := h.workflowCompletionGateReader.GetTaskCompletionGate(ctx, taskID)
	if err != nil {
		response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read trusted verification criteria", nil)
		return nil, nil, response, responseErr
	}
	if gate == nil {
		return &models.TaskCompletionGateSnapshot{TaskID: taskID}, nil, nil, nil
	}
	return gate, nil, nil, nil
}

func normalizeWorkflowVerificationCriterion(criterion models.TaskCompletionCriterion) models.TaskCompletionCriterion {
	criterion.ID = strings.TrimSpace(criterion.ID)
	criterion.Description = strings.TrimSpace(criterion.Description)
	criterion.EvidenceSubject.Kind = strings.TrimSpace(criterion.EvidenceSubject.Kind)
	criterion.EvidenceSubject.ID = strings.TrimSpace(criterion.EvidenceSubject.ID)
	return criterion
}

func workflowWaitSourceForVerification(
	task *models.Task,
	session *models.TaskSession,
	gateRevision int64,
	criterion models.TaskCompletionCriterion,
	now time.Time,
) *models.WorkflowWaitSource {
	return &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: models.WorkflowWaitKindVerification,
		CandidateRef:     criterion.ID,
		SourceGeneration: models.WorkflowVerificationSourceGeneration(task.ID, criterion),
		Label:            models.WorkflowVerificationSourceLabel(criterion),
		Cursor:           models.WorkflowVerificationWaitCursor(gateRevision, criterion),
		ExpiresAt:        now.Add(workflowWaitSourceTTL),
	}
}

func findWorkflowVerificationCriterion(
	gate *models.TaskCompletionGateSnapshot,
	criterionID string,
) (models.TaskCompletionCriterion, bool) {
	if gate == nil {
		return models.TaskCompletionCriterion{}, false
	}
	for _, criterion := range gate.Criteria {
		criterion = normalizeWorkflowVerificationCriterion(criterion)
		if criterion.ID == criterionID {
			return criterion, true
		}
	}
	return models.TaskCompletionCriterion{}, false
}

func (h *Handlers) revalidateWorkflowVerificationSource(
	ctx context.Context,
	taskID string,
	source *models.WorkflowWaitSource,
) *workflowWaitSourceProblem {
	if h.workflowCompletionGateReader == nil {
		return &workflowWaitSourceProblem{
			Status: "unsupported", Reason: "trusted verification observation is unavailable on this runtime",
			NextAction: "verify the criterion manually or enable trusted verification observation",
		}
	}
	gate, err := h.workflowCompletionGateReader.GetTaskCompletionGate(ctx, taskID)
	if err != nil {
		return &workflowWaitSourceProblem{Status: "stale", Reason: "trusted verification criteria are unavailable"}
	}
	criterion, found := findWorkflowVerificationCriterion(gate, source.CandidateRef)
	if !found {
		return &workflowWaitSourceProblem{
			Status: "stale", Reason: "verification criterion is no longer present",
			NextAction: "discover the current verification source",
		}
	}
	if models.WorkflowVerificationSourceGeneration(taskID, criterion) != source.SourceGeneration {
		return &workflowWaitSourceProblem{
			Status: "stale", Reason: "verification criterion changed after discovery",
			NextAction: "discover the current verification source",
		}
	}
	currentCursor := models.WorkflowVerificationWaitCursor(gate.Revision, criterion)
	if currentCursor != source.Cursor && !models.WorkflowCompletionCriterionVerified(&criterion) {
		return &workflowWaitSourceProblem{
			Status: "stale", Reason: "verification gate revision changed after discovery",
			NextAction: "discover the current verification source",
		}
	}
	return nil
}

func (h *Handlers) reconcileRegisteredVerificationWait(
	ctx context.Context,
	taskID string,
	wait *models.WorkflowWait,
	store workflowWaitStore,
) *models.WorkflowWait {
	claimed, ok, exhausted, err := claimWorkflowWaitRegistrationEvaluation(ctx, store, wait.WaitID, time.Now().UTC())
	if err != nil {
		return wait
	}
	if exhausted {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, "verification:observation_budget_exhausted", claimed)
	}
	if !ok {
		return claimed
	}
	if h.workflowCompletionGateReader == nil {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, "verification:unsupported", claimed)
	}
	gate, err := h.workflowCompletionGateReader.GetTaskCompletionGate(ctx, taskID)
	if err != nil {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, claimed.Version)
		if settled := h.retryPendingRegisteredVerificationWait(ctx, wait.TaskID, wait.WaitID, store); settled != nil {
			return settled
		}
		return claimed
	}
	return h.settleRegisteredVerificationOrRetry(ctx, wait.TaskID, store, claimed, gate)
}

func (h *Handlers) settleRegisteredVerificationOrRetry(
	ctx context.Context,
	taskID string,
	store workflowWaitStore,
	claimed *models.WorkflowWait,
	gate *models.TaskCompletionGateSnapshot,
) *models.WorkflowWait {
	settled, needsRetry := settleWorkflowVerificationWaitIfChanged(ctx, store, claimed, gate, false)
	if settled != nil {
		return settled
	}
	if needsRetry {
		if retried := h.retryPendingRegisteredVerificationWait(ctx, taskID, claimed.WaitID, store); retried != nil {
			return retried
		}
	}
	return claimed
}

func (h *Handlers) retryPendingRegisteredVerificationWait(
	ctx context.Context,
	taskID, waitID string,
	store workflowWaitStore,
) *models.WorkflowWait {
	if h.workflowCompletionGateReader == nil {
		return nil
	}
	if _, ok := pendingWorkflowWaitAfterLease(ctx, taskID, waitID, store); !ok {
		return nil
	}
	claimed, acquired, exhausted, err := store.ClaimWorkflowWaitEvaluation(ctx, waitID, time.Now().UTC(), true)
	if err != nil {
		return nil
	}
	if exhausted {
		return settleRegisteredWorkflowWait(ctx, store, waitID, claimed.Version,
			models.WorkflowWaitStateReady, "verification:observation_budget_exhausted", claimed)
	}
	if !acquired {
		return nil
	}
	gate, err := h.workflowCompletionGateReader.GetTaskCompletionGate(ctx, taskID)
	if err != nil {
		_ = store.ReleaseWorkflowWaitEventEvaluation(ctx, waitID, claimed.Version)
		if retried := h.retryPendingRegisteredVerificationWait(ctx, taskID, waitID, store); retried != nil {
			return retried
		}
		return claimed
	}
	settled, _ := settleWorkflowVerificationWaitIfChanged(ctx, store, claimed, gate, true)
	if settled == nil {
		if retried := h.retryPendingRegisteredVerificationWait(ctx, taskID, waitID, store); retried != nil {
			return retried
		}
		return claimed
	}
	return settled
}

func settleWorkflowVerificationWaitIfChanged(
	ctx context.Context,
	store workflowWaitStore,
	claimed *models.WorkflowWait,
	gate *models.TaskCompletionGateSnapshot,
	consumedEvent bool,
) (*models.WorkflowWait, bool) {
	criterion, found := findWorkflowVerificationCriterion(gate, claimed.CandidateRef)
	if !found ||
		models.WorkflowVerificationSourceGeneration(claimed.TaskID, criterion) != claimed.SourceGeneration {
		return settleRegisteredWorkflowWait(ctx, store, claimed.WaitID, claimed.Version,
			models.WorkflowWaitStateSuperseded, "verification:source_changed", claimed), false
	}
	if models.WorkflowCompletionCriterionVerified(&criterion) {
		return settleRegisteredWorkflowWait(ctx, store, claimed.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, models.WorkflowVerificationResultRef(criterion.ID), claimed), false
	}
	currentCursor := models.WorkflowVerificationWaitCursor(gate.Revision, criterion)
	if currentCursor == claimed.SourceCursor {
		if consumedEvent {
			_ = store.ReleaseWorkflowWaitEventEvaluation(ctx, claimed.WaitID, claimed.Version)
		} else {
			_ = store.ReleaseWorkflowWaitEvaluation(ctx, claimed.WaitID, claimed.Version)
		}
		return nil, !consumedEvent
	}
	return settleRegisteredWorkflowWait(ctx, store, claimed.WaitID, claimed.Version,
		models.WorkflowWaitStateSuperseded, "verification:source_changed", claimed), false
}
