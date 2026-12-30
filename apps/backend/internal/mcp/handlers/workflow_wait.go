package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

const (
	workflowWaitSourceTTL         = 24 * time.Hour
	workflowWaitKindProcess       = "process"
	workflowWaitKindReviewerReply = "reviewer_reply"
	workflowWaitStatusUnsupported = "unsupported"
)

type workflowWaitStore interface {
	RegisterWorkflowWait(context.Context, *models.WorkflowWait) (*models.WorkflowWait, bool, error)
	CancelWorkflowWait(context.Context, string, string, string, string, string, string, time.Time) (*models.WorkflowWait, bool, error)
	ClaimWorkflowWaitEvaluation(context.Context, string, time.Time, bool) (*models.WorkflowWait, bool, bool, error)
	ReleaseWorkflowWaitEvaluation(context.Context, string, int64) error
	RebaseWorkflowWaitCI(context.Context, string, int64, string) error
	ReleaseWorkflowWaitEventEvaluation(context.Context, string, int64) error
	SettleWorkflowWait(context.Context, string, int64, string, string, time.Time) (*models.WorkflowWait, bool, error)
	GetWorkflowWait(context.Context, string, string) (*models.WorkflowWait, error)
	UpsertWorkflowWaitSource(context.Context, *models.WorkflowWaitSource, time.Time) (*models.WorkflowWaitSource, error)
	GetWorkflowWaitSource(context.Context, string, string, string, string, time.Time) (*models.WorkflowWaitSource, error)
	ListWorkflowWaitSources(context.Context, string, string, string, string, time.Time) ([]*models.WorkflowWaitSource, error)
	ListWorkflowWaitsForSession(context.Context, string, string, string) ([]*models.WorkflowWait, error)
	ListWorkflowReviewCandidatesForSession(context.Context, string, string) ([]*models.WorkflowReviewCandidate, error)
	ListOpenWorkflowReviewFindings(context.Context, string, string) ([]*models.WorkflowReviewFinding, error)
}

// workflowWaitRegistrationEvaluator separates the registration read from the
// per-interval event refresh budget. Repositories without it retain the
// coalesced event claim path.
type workflowWaitRegistrationEvaluator interface {
	ClaimWorkflowWaitRegistrationEvaluation(context.Context, string, time.Time) (*models.WorkflowWait, bool, bool, error)
}

func claimWorkflowWaitRegistrationEvaluation(
	ctx context.Context,
	store workflowWaitStore,
	waitID string,
	now time.Time,
) (*models.WorkflowWait, bool, bool, error) {
	if evaluator, ok := store.(workflowWaitRegistrationEvaluator); ok {
		return evaluator.ClaimWorkflowWaitRegistrationEvaluation(ctx, waitID, now)
	}
	return store.ClaimWorkflowWaitEvaluation(ctx, waitID, now, true)
}

// WorkflowProcessObserver discovers and revalidates managed process handles
// for one authenticated task session.
type WorkflowProcessObserver interface {
	ListWorkflowProcesses(context.Context, string) ([]models.WorkflowProcessObservation, error)
	GetWorkflowProcess(context.Context, string, string) (models.WorkflowProcessObservation, error)
}

// SetWorkflowProcessObserver wires process observation for durable waits.
func (h *Handlers) SetWorkflowProcessObserver(observer WorkflowProcessObserver) {
	h.workflowProcessObserver = observer
}

type workflowWaitRequest struct {
	TaskID               string `json:"task_id"`
	SessionID            string `json:"session_id"`
	WorkflowInvocationID string `json:"workflow_invocation_id"`
	Operation            string `json:"operation"`
	OperationID          string `json:"operation_id"`
	Kind                 string `json:"kind"`
	SourceRef            string `json:"source_ref"`
	Deadline             string `json:"deadline"`
	Cursor               string `json:"cursor"`
	WaitID               string `json:"wait_id"`
}

func (h *Handlers) handleWorkflowWait(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req workflowWaitRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid workflow wait request", nil)
	}
	if response := h.validateSendOperationSender(ctx, msg, req.TaskID, req.SessionID); response != nil {
		return response, nil
	}
	store, ok := h.sessionRepo.(workflowWaitStore)
	if !ok || h.sessionRepo == nil || h.taskSvc == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "workflow wait storage is unavailable", nil)
	}
	task, session, response, err := h.loadWorkflowWaitOwner(ctx, msg, req.TaskID, req.SessionID)
	if response != nil || err != nil {
		return response, err
	}
	launch, response, err := h.currentWorkflowWaitLaunch(ctx, msg, req, task, session)
	if response != nil || err != nil {
		return response, err
	}
	switch strings.TrimSpace(req.Operation) {
	case "discover":
		return h.discoverWorkflowWaitSources(ctx, msg, req, task, session, store)
	case "register":
		return h.registerWorkflowWait(ctx, msg, req, task, session, launch, store)
	case "cancel":
		return h.cancelWorkflowWait(ctx, msg, req, session, store)
	default:
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "operation must be register, cancel, or discover", nil)
	}
}

func (h *Handlers) loadWorkflowWaitOwner(
	ctx context.Context,
	msg *ws.Message,
	taskID, sessionID string,
) (*models.Task, *models.TaskSession, *ws.Message, error) {
	session, err := h.sessionRepo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return workflowWaitOwnerError(msg, ws.ErrorCodeNotFound, "session not found")
	}
	if session.TaskID != taskID || session.QueueIncarnationID == "" {
		return workflowWaitOwnerError(msg, ws.ErrorCodeForbidden, "workflow wait session identity is stale")
	}
	task, err := h.taskSvc.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return workflowWaitOwnerError(msg, ws.ErrorCodeNotFound, "task not found")
	}
	return task, session, nil, nil
}

func (h *Handlers) currentWorkflowWaitLaunch(
	ctx context.Context,
	msg *ws.Message,
	req workflowWaitRequest,
	task *models.Task,
	session *models.TaskSession,
) (stepCompletionLaunch, *ws.Message, error) {
	if req.WorkflowInvocationID == "" {
		return workflowWaitLaunchError(msg, ws.ErrorCodeValidation,
			"workflow wait requires the current workflow invocation")
	}
	launch, err := h.stepCompletionLaunchStep(ctx, req.SessionID, task.WorkflowStepID, req.WorkflowInvocationID)
	if err != nil || !launch.InvocationBound || launch.StepID != task.WorkflowStepID {
		return stepCompletionLaunch{}, workflowWaitStaleResponse(msg), nil
	}
	if response, err := h.validateWorkflowWaitInvocation(ctx, msg, task, session, launch); response != nil || err != nil {
		return stepCompletionLaunch{}, response, err
	}
	if response, err := h.validateLatestWorkflowWaitTurn(ctx, msg, session.ID, launch.TurnID); response != nil || err != nil {
		return stepCompletionLaunch{}, response, err
	}
	return launch, nil, nil
}

func (h *Handlers) validateWorkflowWaitInvocation(
	ctx context.Context,
	msg *ws.Message,
	task *models.Task,
	session *models.TaskSession,
	launch stepCompletionLaunch,
) (*ws.Message, error) {
	reader, ok := h.sessionRepo.(stepCompletionInvocationTurnReader)
	if !ok {
		_, response, err := workflowWaitLaunchError(msg, ws.ErrorCodeInternalError,
			"workflow wait turn state is unavailable")
		return response, err
	}
	turn, err := reader.GetTurn(ctx, launch.TurnID)
	if err != nil || turn == nil || turn.TaskID != task.ID || turn.TaskSessionID != session.ID || turn.CompletedAt != nil {
		return workflowWaitStaleResponse(msg), nil
	}
	if turn.Metadata[models.TurnMetaKeyLifecycleOnly] == true {
		_, response, responseErr := workflowWaitLaunchError(
			msg, ws.ErrorCodeValidation, "a held workflow prompt turn cannot register a workflow wait",
		)
		return response, responseErr
	}
	return nil, nil
}

func (h *Handlers) validateLatestWorkflowWaitTurn(
	ctx context.Context,
	msg *ws.Message,
	sessionID, turnID string,
) (*ws.Message, error) {
	latestReader, ok := h.sessionRepo.(stepCompletionTurnReader)
	if !ok {
		_, response, err := workflowWaitLaunchError(msg, ws.ErrorCodeInternalError,
			"workflow wait turn order is unavailable")
		return response, err
	}
	turns, err := latestReader.ListTurnsBySession(ctx, sessionID)
	if err != nil {
		_, response, responseErr := workflowWaitLaunchError(msg, ws.ErrorCodeInternalError,
			"failed to verify current workflow wait turn")
		return response, responseErr
	}
	if latest := models.LatestAgentTurn(turns); latest == nil || latest.ID != turnID {
		return workflowWaitStaleResponse(msg), nil
	}
	return nil, nil
}

func (h *Handlers) reconcileRegisteredWorkflowWait(
	ctx context.Context,
	taskID string,
	wait *models.WorkflowWait,
	store workflowWaitStore,
) *models.WorkflowWait {
	switch wait.Kind {
	case workflowWaitKindProcess:
		return h.reconcileRegisteredProcessWait(ctx, taskID, wait.SessionID, wait, store)
	case workflowWaitKindReviewerReply:
		return wait
	case models.WorkflowWaitKindVerification:
		return h.reconcileRegisteredVerificationWait(ctx, taskID, wait, store)
	default:
		return h.reconcileRegisteredCIWorkflowWait(ctx, taskID, wait, store)
	}
}

func (h *Handlers) reconcileRegisteredCIWorkflowWait(
	ctx context.Context,
	taskID string,
	wait *models.WorkflowWait,
	store workflowWaitStore,
) *models.WorkflowWait {
	claimed, ok, exhausted, err := claimWorkflowWaitRegistrationEvaluation(ctx, store, wait.WaitID, time.Now().UTC())
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("failed to claim workflow wait registration reconciliation",
				zap.String("wait_id", wait.WaitID), zap.Error(err))
		}
		return wait
	}
	if exhausted {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, "ci:observation_budget_exhausted", claimed)
	}
	if !ok {
		return claimed
	}
	return h.reconcileClaimedCIWorkflowWait(ctx, taskID, wait, claimed, store)
}

func (h *Handlers) reconcileClaimedCIWorkflowWait(
	ctx context.Context,
	taskID string,
	wait *models.WorkflowWait,
	claimed *models.WorkflowWait,
	store workflowWaitStore,
) *models.WorkflowWait {
	if h.taskPRLister == nil {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, claimed.Version)
		return claimed
	}
	prs, err := h.taskPRLister.ListTaskPRsByTaskIDs(ctx, []string{taskID})
	if err != nil {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, claimed.Version)
		return claimed
	}
	current := workflowWaitPRByCandidate(prs[taskID], wait.CandidateRef)
	if current == nil || !workflowWaitPullRequestEligible(*current) ||
		strings.TrimSpace(current.HeadSHA) != wait.SourceGeneration {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateSuperseded, "ci:source_changed", claimed)
	}
	result, rebase := current.WorkflowWaitCI.Compare(claimed.SourceCursor)
	if result != "" {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, result, claimed)
	}
	if rebase {
		_ = store.RebaseWorkflowWaitCI(ctx, wait.WaitID, claimed.Version, current.WorkflowWaitCI.Cursor)
		return claimed
	}
	_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, claimed.Version)
	return claimed
}

func (h *Handlers) reconcileRegisteredProcessWait(
	ctx context.Context,
	taskID, sessionID string,
	wait *models.WorkflowWait,
	store workflowWaitStore,
) *models.WorkflowWait {
	claimed, ok, exhausted, err := claimWorkflowWaitRegistrationEvaluation(ctx, store, wait.WaitID, time.Now().UTC())
	if err != nil {
		return wait
	}
	if exhausted {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, "process:observation_budget_exhausted", claimed)
	}
	if !ok {
		return claimed
	}
	return h.reconcileClaimedProcessWorkflowWait(ctx, sessionID, wait, claimed, store, false)
}

func (h *Handlers) reconcileClaimedProcessWorkflowWait(
	ctx context.Context,
	sessionID string,
	wait *models.WorkflowWait,
	claimed *models.WorkflowWait,
	store workflowWaitStore,
	consumedEvent bool,
) *models.WorkflowWait {
	if h.workflowProcessObserver == nil {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, "process:unsupported", claimed)
	}
	observation, err := h.workflowProcessObserver.GetWorkflowProcess(ctx, sessionID, claimed.CandidateRef)
	if err != nil {
		if errors.Is(err, models.ErrWorkflowProcessUnsupported) {
			return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
				models.WorkflowWaitStateReady, "process:unsupported", claimed)
		}
		if errors.Is(err, models.ErrWorkflowProcessLost) {
			return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
				models.WorkflowWaitStateReady, "process:lost", claimed)
		}
		return h.releaseRegisteredProcessEvaluation(ctx, wait, claimed, store, consumedEvent)
	}
	if observation.ProcessID != claimed.CandidateRef || observation.SessionID != sessionID ||
		observation.InstanceID != claimed.SourceGeneration {
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, "process:lost", claimed)
	}
	if observation.Terminal() {
		resultRef := observation.ResultRef
		if resultRef == "" {
			resultRef = models.WorkflowProcessResultRef(observation)
		}
		return settleRegisteredWorkflowWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowWaitStateReady, resultRef, claimed)
	}
	return h.releaseRegisteredProcessEvaluation(ctx, wait, claimed, store, consumedEvent)
}

func (h *Handlers) releaseRegisteredProcessEvaluation(
	ctx context.Context,
	wait *models.WorkflowWait,
	claimed *models.WorkflowWait,
	store workflowWaitStore,
	consumedEvent bool,
) *models.WorkflowWait {
	if consumedEvent {
		_ = store.ReleaseWorkflowWaitEventEvaluation(ctx, wait.WaitID, claimed.Version)
	} else {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, claimed.Version)
	}
	if settled := h.retryPendingRegisteredProcessWait(ctx, wait.TaskID, wait.SessionID, wait.WaitID, store); settled != nil {
		return settled
	}
	return claimed
}

func (h *Handlers) retryPendingRegisteredProcessWait(
	ctx context.Context,
	taskID, sessionID, waitID string,
	store workflowWaitStore,
) *models.WorkflowWait {
	current, ok := pendingWorkflowWaitAfterLease(ctx, taskID, waitID, store)
	if !ok {
		return nil
	}
	claimed, acquired, exhausted, err := store.ClaimWorkflowWaitEvaluation(ctx, waitID, time.Now().UTC(), true)
	if err != nil {
		return nil
	}
	if exhausted {
		return settleRegisteredWorkflowWait(ctx, store, waitID, claimed.Version,
			models.WorkflowWaitStateReady, "process:observation_budget_exhausted", claimed)
	}
	if !acquired {
		return nil
	}
	return h.reconcileClaimedProcessWorkflowWait(ctx, sessionID, current, claimed, store, true)
}

func pendingWorkflowWaitAfterLease(
	ctx context.Context,
	taskID, waitID string,
	store workflowWaitStore,
) (*models.WorkflowWait, bool) {
	current, err := store.GetWorkflowWait(ctx, taskID, waitID)
	if err != nil || current == nil {
		return nil, false
	}
	now := time.Now().UTC()
	if (current.State != models.WorkflowWaitStateRegistered && current.State != models.WorkflowWaitStateWaiting) ||
		!current.Deadline.After(now) || current.NextAttemptAt.After(now) {
		return nil, false
	}
	return current, true
}

func settleRegisteredWorkflowWait(
	ctx context.Context,
	store workflowWaitStore,
	waitID string,
	version int64,
	state, resultRef string,
	fallback *models.WorkflowWait,
) *models.WorkflowWait {
	settled, changed, err := store.SettleWorkflowWait(ctx, waitID, version, state, resultRef, time.Now().UTC())
	if err == nil && changed {
		return settled
	}
	return fallback
}

func workflowWaitPRByCandidate(prs []TaskPRInfo, candidateID string) *TaskPRInfo {
	for index := range prs {
		if prs[index].CandidateID == candidateID {
			return &prs[index]
		}
	}
	return nil
}

func newWorkflowWaitRequest(
	req workflowWaitRequest,
	task *models.Task,
	session *models.TaskSession,
	launch stepCompletionLaunch,
	source *models.WorkflowWaitSource,
	deadline, now time.Time,
) *models.WorkflowWait {
	wait := &models.WorkflowWait{
		WaitID: "wait_" + uuid.NewString(), TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: *launch.Entry,
		OwnerEpoch: int64(launch.OwnerEpoch), CandidateRef: source.CandidateRef, Kind: source.Kind,
		SourceRef: source.SourceRef, SourceLabel: source.Label, SourceGeneration: source.SourceGeneration,
		SourceCursor: source.Cursor, OperationID: req.OperationID,
		PayloadDigest: workflowWaitRegistrationDigest(req, deadline), YieldTurnID: launch.TurnID,
		State: models.WorkflowWaitStateRegistered, Version: 1, Deadline: deadline,
		NextAttemptAt: now.Add(models.WorkflowWaitObservationInterval), CreatedAt: now, UpdatedAt: now,
	}
	return wait
}

func (h *Handlers) publishWorkflowWaitStatusChanged(ctx context.Context, taskID string) {
	if h == nil || h.eventBus == nil || strings.TrimSpace(taskID) == "" {
		return
	}
	event := bus.NewEvent(events.WorkflowCompletionUpdated, "mcp-handlers", map[string]string{"task_id": taskID})
	_ = h.eventBus.Publish(ctx, events.WorkflowCompletionUpdated, event)
}

func workflowWaitRegistrationDigest(req workflowWaitRequest, deadline time.Time) string {
	canonical, _ := json.Marshal(struct {
		Kind, SourceRef, Cursor, Deadline string
	}{strings.TrimSpace(req.Kind), strings.TrimSpace(req.SourceRef), req.Cursor, deadline.UTC().Format(time.RFC3339Nano)})
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:])
}

func workflowWaitRegistrationPayload(wait *models.WorkflowWait, inserted bool) map[string]any {
	status := "registered"
	switch wait.State {
	case models.WorkflowWaitStateCancelled:
		status = "cancelled"
	case models.WorkflowWaitStateReady, models.WorkflowWaitStateExpired,
		models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDispatched, models.WorkflowWaitStateDelivered, models.WorkflowWaitStateAbandoned:
		status = "already_settled"
	}
	payload := map[string]any{
		"status": status, "wait_id": wait.WaitID, "deadline": wait.Deadline.UTC().Format(time.RFC3339),
		"next_action": "end this turn without signaling workflow completion",
	}
	applyVerificationWaitPayload(payload, wait)
	applyProcessWaitPayload(payload, wait)
	_ = inserted
	return payload
}

func applyVerificationWaitPayload(payload map[string]any, wait *models.WorkflowWait) {
	if wait.Kind != models.WorkflowWaitKindVerification || !strings.HasPrefix(wait.ResultRef, "verification:") {
		return
	}
	switch strings.TrimPrefix(wait.ResultRef, "verification:") {
	case workflowWaitStatusUnsupported:
		payload["status"] = workflowWaitStatusUnsupported
		payload["kind"] = models.WorkflowWaitKindVerification
		payload["reason"] = "trusted verification observation is unavailable on this runtime"
		payload["next_action"] = "verify the criterion manually or enable trusted verification observation"
	case "observation_budget_exhausted":
		payload["reason"] = "the verification observer exhausted its bounded read budget"
		payload["next_action"] = "check the verification evidence manually"
	case "source_changed":
		payload["status"] = "stale"
		payload["reason"] = "the verification source changed after discovery"
		payload["next_action"] = "discover the current verification source"
	default:
		payload["status"] = "already_settled"
		payload["result"] = "verified"
	}
}

func applyProcessWaitPayload(payload map[string]any, wait *models.WorkflowWait) {
	if wait.Kind != workflowWaitKindProcess || !strings.HasPrefix(wait.ResultRef, workflowWaitKindProcess+":") {
		return
	}
	switch strings.TrimPrefix(wait.ResultRef, workflowWaitKindProcess+":") {
	case "lost":
		payload["status"] = "lost"
		payload["reason"] = "the process handle can no longer be observed on the exact execution instance"
		payload["next_action"] = "inspect the process output manually or start a new tracked command"
	case workflowWaitStatusUnsupported:
		payload["status"] = workflowWaitStatusUnsupported
		payload["kind"] = workflowWaitKindProcess
		payload["reason"] = "process observation is unavailable on this execution runtime"
		payload["next_action"] = "inspect the process manually or update the execution runtime"
	case "observation_budget_exhausted":
		payload["reason"] = "the process observer exhausted its bounded read budget"
		payload["next_action"] = "inspect the process output manually"
	default:
		payload["result"] = models.WorkflowProcessResultText(wait.ResultRef)
		if wait.CandidateRef != "" {
			payload["log_ref"] = workflowWaitKindProcess + ":" + wait.CandidateRef
		}
	}
}

func (h *Handlers) cancelWorkflowWait(
	ctx context.Context,
	msg *ws.Message,
	req workflowWaitRequest,
	session *models.TaskSession,
	store workflowWaitStore,
) (*ws.Message, error) {
	if err := validateSendOperationIDParam(req.OperationID); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
	}
	if req.WaitID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "wait_id is required", nil)
	}
	digest := workflowWaitCancellationDigest(req.WaitID)
	wait, _, err := store.CancelWorkflowWait(ctx, session.TaskID, session.ID, session.QueueIncarnationID,
		req.WaitID, req.OperationID, digest, time.Now().UTC())
	if errors.Is(err, taskrepo.ErrWorkflowWaitNotFound) {
		return workflowWaitStaleResponse(msg), nil
	}
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to cancel workflow wait", nil)
	}
	h.publishWorkflowWaitStatusChanged(ctx, session.TaskID)
	return workflowWaitResponse(msg, workflowWaitRegistrationPayload(wait, false))
}

func workflowWaitCancellationDigest(waitID string) string {
	digest := sha256.Sum256([]byte(strings.TrimSpace(waitID)))
	return hex.EncodeToString(digest[:])
}

func workflowWaitUnsupported(kind string) map[string]any {
	return map[string]any{
		"status": workflowWaitStatusUnsupported, "kind": kind,
		"reason":      "this source kind has no enabled authenticated observer",
		"next_action": "use an enabled source kind or inspect the source manually",
	}
}

func workflowWaitStaleResponse(msg *ws.Message) *ws.Message {
	response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
		"status": "stale", "reason": "workflow step, entry, owner, session incarnation, or turn changed",
		"next_action": "end this turn and resume the current workflow session before retrying",
	})
	return response
}

func workflowWaitResponse(msg *ws.Message, payload map[string]any) (*ws.Message, error) {
	return ws.NewResponse(msg.ID, msg.Action, payload)
}

func workflowWaitOwnerError(
	msg *ws.Message,
	code string,
	message string,
) (*models.Task, *models.TaskSession, *ws.Message, error) {
	response, err := ws.NewError(msg.ID, msg.Action, code, message, nil)
	return nil, nil, response, err
}

func workflowWaitLaunchError(msg *ws.Message, code string, message string) (stepCompletionLaunch, *ws.Message, error) {
	response, err := ws.NewError(msg.ID, msg.Action, code, message, nil)
	return stepCompletionLaunch{}, response, err
}
