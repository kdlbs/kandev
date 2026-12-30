package handlers

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// stepCompletionLaunch identifies the immutable source captured at backend
// admission: the turn that launched, its step, and its workflow entry.
type stepCompletionLaunch struct {
	StepID              string
	Entry               *int64
	OwnerEpoch          uint64
	TurnID              string
	InvocationBound     bool
	InvocationConnected bool
}

type stepCompletionInvocationTurnReader interface {
	GetTurn(context.Context, string) (*models.Turn, error)
}

const (
	stepCompletionOwnerRequiredMessage    = "Only the conversation selected for this workflow step can complete it. Send your findings to that conversation and end this turn."
	stepCompletionOwnerUnavailableMessage = "This workflow entry has no verified completion owner yet. End this turn and ask the user to retry routing or move the task manually."
	stepCompletionEndpointUnsupported     = "This conversation cannot signal workflow completion. Move the task manually or continue in a new conversation."
	stepCompletionEndpointBackgroundWork  = "This conversation is doing background work and cannot signal workflow completion yet. Wait for the work to finish or continue in a new conversation."
	stepCompletionEndpointUnverified      = "The workflow completion connection for this conversation could not be confirmed. End this turn and ask the user to prompt again or move the task manually."
)

func (h *Handlers) stepCompletionOwnerMessage(ctx context.Context, task *models.Task, sessionID string, launch stepCompletionLaunch) string {
	if task == nil || task.WorkflowStepID == "" {
		return stepCompletionOwnerUnavailableMessage
	}
	route, routed := models.LoadWorkflowSessionRoute(task.Metadata)
	if routed && route.DestinationStepID == task.WorkflowStepID {
		return h.stepCompletionRoutedOwnerMessage(ctx, task, sessionID, launch, route)
	}
	if h.workflowStepRequiresSessionOwner(ctx, task) {
		return stepCompletionOwnerUnavailableMessage
	}
	return ""
}

func (h *Handlers) stepCompletionRoutedOwnerMessage(
	ctx context.Context,
	task *models.Task,
	sessionID string,
	launch stepCompletionLaunch,
	route models.WorkflowSessionRoute,
) string {
	entryID, entryKnown := h.currentWorkflowEntryID(ctx, task)
	if route.Phase != "committed" || route.OwnerEpoch == 0 || route.DestinationID == "" ||
		!entryKnown || !route.OwnerEntryIDSet || route.OwnerEntryID != entryID ||
		launch.Entry == nil || *launch.Entry != entryID || launch.OwnerEpoch != route.OwnerEpoch ||
		launch.TurnID == "" || !launch.InvocationBound {
		return stepCompletionOwnerUnavailableMessage
	}
	if route.DestinationID != sessionID {
		return stepCompletionOwnerRequiredMessage
	}
	if message := h.workflowEndpointUnattachedMessage(ctx, task, sessionID, launch); message != "" {
		return message
	}
	if !h.workflowOwnerInvocationIsCurrent(ctx, sessionID, launch.TurnID) {
		return stepCompletionOwnerUnavailableMessage
	}
	return ""
}

// workflowEndpointUnattachedMessage explains why the committed owner cannot
// signal when its latest turn was sent without a completion endpoint. An
// unattached conversation still calls through an older turn's route, so the
// reason comes from the latest turn and not from the caller's turn.
func (h *Handlers) workflowEndpointUnattachedMessage(
	ctx context.Context,
	task *models.Task,
	sessionID string,
	launch stepCompletionLaunch,
) string {
	latest := h.latestCurrentOwnerTurn(ctx, task, sessionID)
	if latest == nil {
		return ""
	}
	switch models.StringFromAny(latest.Metadata[models.TurnMetaKeyWorkflowEndpointUnattachedReason]) {
	case "":
		return ""
	case models.WorkflowEndpointReasonUnsupported:
		return stepCompletionEndpointUnsupported
	case models.WorkflowEndpointReasonBackgroundWork:
		return stepCompletionEndpointBackgroundWork
	case models.WorkflowEndpointReasonUnverified:
		if launch.TurnID == latest.ID && launch.InvocationBound && launch.InvocationConnected {
			return ""
		}
		return stepCompletionEndpointUnverified
	default:
		return stepCompletionOwnerUnavailableMessage
	}
}

// latestCurrentOwnerTurn returns the session's latest agent turn when the
// session is the committed owner and that turn belongs to the current entry.
func (h *Handlers) latestCurrentOwnerTurn(ctx context.Context, task *models.Task, sessionID string) *models.Turn {
	if task == nil || task.WorkflowStepID == "" {
		return nil
	}
	route, routed := models.LoadWorkflowSessionRoute(task.Metadata)
	if !routed || route.Phase != "committed" || route.DestinationStepID != task.WorkflowStepID ||
		route.DestinationID != sessionID || !route.OwnerEntryIDSet {
		return nil
	}
	latest := h.latestAgentTurn(ctx, sessionID)
	if latest == nil {
		return nil
	}
	launch, err := stepCompletionLaunchFromTurn(latest, "", true)
	if err != nil || launch.StepID != task.WorkflowStepID || launch.Entry == nil ||
		*launch.Entry != route.OwnerEntryID || launch.OwnerEpoch != route.OwnerEpoch {
		return nil
	}
	return latest
}

func (h *Handlers) workflowOwnerInvocationIsCurrent(ctx context.Context, sessionID, turnID string) bool {
	if turnID == "" {
		return false
	}
	latest := h.latestAgentTurn(ctx, sessionID)
	return latest != nil && latest.ID == turnID
}

// latestAgentTurn returns nil when the turns cannot be read.
func (h *Handlers) latestAgentTurn(ctx context.Context, sessionID string) *models.Turn {
	reader, ok := h.sessionRepo.(stepCompletionTurnReader)
	if !ok {
		return nil
	}
	turns, err := reader.ListTurnsBySession(ctx, sessionID)
	if err != nil {
		return nil
	}
	return models.LatestAgentTurn(turns)
}

func (h *Handlers) currentWorkflowEntryID(ctx context.Context, task *models.Task) (int64, bool) {
	if task == nil {
		return 0, false
	}
	if reader, ok := h.sessionRepo.(stepCompletionSnapshotReader); ok {
		snapshot, err := reader.GetTaskCompletionSnapshot(ctx, task.ID)
		if err != nil || snapshot.StepID != task.WorkflowStepID {
			return 0, false
		}
		return snapshot.EntryID, true
	}
	if reader, ok := h.sessionRepo.(stepCompletionStepEntryReader); ok {
		_, stepID, entryID, err := reader.GetTaskWorkflowStepEntry(ctx, task.ID)
		if err != nil || stepID != task.WorkflowStepID {
			return 0, false
		}
		return entryID, true
	}
	if task.WorkflowStepTransitionID > 0 {
		return task.WorkflowStepTransitionID, true
	}
	return 0, !task.CreatedAt.IsZero()
}

func (h *Handlers) workflowStepRequiresSessionOwner(ctx context.Context, task *models.Task) bool {
	if h.workflowCtrl == nil || task == nil || task.WorkflowStepID == "" || task.WorkflowID == "" {
		return false
	}
	response, err := h.workflowCtrl.GetStep(ctx, task.WorkflowStepID)
	if err != nil || response == nil || response.Step == nil {
		return true
	}
	if response.Step.AgentProfileID != "" || response.Step.SessionTarget != nil {
		return true
	}
	// Agent rules select nothing on the step where the first agent ran, so that
	// step keeps the default conversation and has no routed owner.
	initial, known := models.LoadWorkflowInitialAgent(task.Metadata)
	return known && initial.WorkflowStepID != task.WorkflowStepID && response.Step.HasOnEnterAction("select_agent_profile")
}

func (h *Handlers) stepCompletionLaunchStep(
	ctx context.Context,
	sessionID, fallback, workflowInvocationID string,
) (stepCompletionLaunch, error) {
	if workflowInvocationID != "" {
		return h.stepCompletionInvocationLaunch(ctx, sessionID, fallback, workflowInvocationID)
	}
	return h.stepCompletionLatestLaunch(ctx, sessionID, fallback)
}

func (h *Handlers) stepCompletionInvocationLaunch(
	ctx context.Context,
	sessionID, fallback, workflowInvocationID string,
) (stepCompletionLaunch, error) {
	reader, ok := h.sessionRepo.(stepCompletionInvocationTurnReader)
	if !ok {
		return stepCompletionLaunch{}, errors.New("workflow invocation turn reader is unavailable")
	}
	turn, err := reader.GetTurn(ctx, workflowInvocationID)
	if err != nil {
		return stepCompletionLaunch{}, err
	}
	if turn == nil || turn.ID != workflowInvocationID || turn.TaskSessionID != sessionID {
		return stepCompletionLaunch{}, errors.New("workflow invocation does not belong to this session")
	}
	turn, err = h.continuedInvocationTurn(ctx, turn)
	if err != nil {
		return stepCompletionLaunch{}, err
	}
	return stepCompletionLaunchFromTurn(turn, fallback, true)
}

// continuedInvocationTurn returns the latest turn when it is a self-started
// continuation of the bound one. Any other bound turn is returned unchanged for
// the owner guard to judge.
func (h *Handlers) continuedInvocationTurn(ctx context.Context, bound *models.Turn) (*models.Turn, error) {
	reader, ok := h.sessionRepo.(stepCompletionTurnReader)
	if !ok {
		return bound, nil
	}
	turns, err := reader.ListTurnsBySession(ctx, bound.TaskSessionID)
	if err != nil {
		return nil, err
	}
	latest := models.LatestAgentTurn(turns)
	if latest == nil {
		return bound, nil
	}
	if models.StringFromAny(latest.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID]) != bound.ID ||
		!models.SameWorkflowOwnerVisit(bound.Metadata, latest.Metadata) {
		return bound, nil
	}
	return latest, nil
}

// turnContinuesInvocation reports whether a session's turn records invocationID
// as the prompted turn it continues.
func (h *Handlers) turnContinuesInvocation(ctx context.Context, sessionID, turnID, invocationID string) bool {
	reader, ok := h.sessionRepo.(stepCompletionInvocationTurnReader)
	if !ok || turnID == "" || turnID == invocationID {
		return false
	}
	turn, err := reader.GetTurn(ctx, turnID)
	return err == nil && turn != nil && turn.TaskSessionID == sessionID &&
		models.StringFromAny(turn.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID]) == invocationID
}

func (h *Handlers) stepCompletionLatestLaunch(
	ctx context.Context,
	sessionID, fallback string,
) (stepCompletionLaunch, error) {
	reader, ok := h.sessionRepo.(stepCompletionTurnReader)
	if !ok {
		return stepCompletionLaunch{StepID: fallback}, nil
	}
	turns, err := reader.ListTurnsBySession(ctx, sessionID)
	if err != nil {
		return stepCompletionLaunch{}, err
	}
	latest := models.LatestAgentTurn(turns)
	if latest == nil {
		return stepCompletionLaunch{StepID: fallback}, nil
	}
	return stepCompletionLaunchFromTurn(latest, fallback, false)
}

func stepCompletionLaunchFromTurn(turn *models.Turn, fallback string, invocationBound bool) (stepCompletionLaunch, error) {
	stepID := models.StringFromAny(turn.Metadata[models.TurnMetaKeyWorkflowStepIDAtStart])
	if stepID == "" {
		if invocationBound {
			return stepCompletionLaunch{StepID: fallback, TurnID: turn.ID, InvocationBound: true}, nil
		}
		return stepCompletionLaunch{}, errors.New("latest turn has no workflow-step stamp")
	}
	entry, ownerEpoch, err := stepCompletionEntryStamp(turn, invocationBound)
	if err != nil {
		return stepCompletionLaunch{}, err
	}
	return stepCompletionLaunch{
		StepID: stepID, Entry: &entry, OwnerEpoch: ownerEpoch, TurnID: turn.ID, InvocationBound: invocationBound,
	}, nil
}

func stepCompletionEntryStamp(turn *models.Turn, invocationBound bool) (int64, uint64, error) {
	entry := int64(0)
	if raw, present := turn.Metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart]; present {
		var valid bool
		entry, valid = models.WorkflowEntryIDFromAny(raw)
		if !valid {
			if invocationBound {
				return 0, 0, errors.New("workflow invocation has an invalid workflow-entry stamp")
			}
			return 0, 0, errors.New("latest turn has an invalid workflow-entry stamp")
		}
	}
	ownerEpoch := uint64(0)
	if raw, present := turn.Metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart]; present {
		var valid bool
		ownerEpoch, valid = models.WorkflowSessionOwnerEpochFromAny(raw)
		if !valid {
			if invocationBound {
				return 0, 0, errors.New("workflow invocation has an invalid session-owner epoch")
			}
			return 0, 0, errors.New("latest turn has an invalid session-owner epoch")
		}
	}
	return entry, ownerEpoch, nil
}

type stepCompletionEntryClaimer interface {
	ClaimStepCompletionSignal(context.Context, string, string, models.PendingStepCompletionSignal) (models.PendingStepCompletionSignal, bool, error)
}

func (h *Handlers) claimStepCompletionSignal(ctx context.Context, taskID, sessionID, stepID string, signal models.PendingStepCompletionSignal) (models.PendingStepCompletionSignal, bool, error) {
	if claimer, ok := h.sessionRepo.(stepCompletionEntryClaimer); ok {
		return claimer.ClaimStepCompletionSignal(ctx, taskID, sessionID, signal)
	}
	if signal.WorkflowStepTransitionID != nil {
		return signal, false, errors.New("entry-aware completion claim is unavailable")
	}
	if claimer, ok := h.sessionRepo.(stepCompletionSignalClaimer); ok {
		stored, err := claimer.SetSessionMetadataKeyIfAbsentOrDifferentStepIfTaskAtStep(ctx, taskID, sessionID, models.SessionMetaKeyPendingStepCompletion, stepID, signal)
		return signal, stored, err
	}
	stored, err := h.sessionRepo.SetSessionMetadataKeyIfAbsentOrDifferentStep(ctx, sessionID, models.SessionMetaKeyPendingStepCompletion, stepID, signal)
	return signal, stored, err
}

func (h *Handlers) handleDuplicateStepComplete(
	ctx context.Context,
	msg *ws.Message,
	taskID, sessionID, stepID string,
	session *models.TaskSession,
	claimed models.PendingStepCompletionSignal,
) (*ws.Message, error) {
	// If the initial snapshot already contained this source's signal, this is a
	// retry after a possible publish failure and the event must be re-published
	// while the session waits. If the initial snapshot was empty, another
	// concurrent request won the claim and will publish the event itself.
	existing, ok := models.LoadPendingStepSignal(session.Metadata)
	if ok && existing.StepID == stepID && sameCompletionSource(existing, claimed) && session.State == models.TaskSessionStateWaitingForInput {
		if errMsg, err := h.publishStepCompletionEvent(ctx, msg, taskID, sessionID, stepID, existing); errMsg != nil {
			return errMsg, err
		}
	}
	receipt, pending := h.stepCompletionReceiptForClaim(ctx, sessionID, claimed)
	response := map[string]interface{}{
		"accepted":    false,
		mcpReasonKey:  "already_signaled",
		"step_id":     claimed.StepID,
		"signaled_at": claimed.SignaledAt,
		"signal_id":   claimed.SignalID,
		"source":      stepCompletionSignalSource(sessionID, claimed),
		"outcome":     stepCompletionReceiptOutcome(receipt, pending),
	}
	if transition := stepCompletionTransitionProof(receipt); transition != nil {
		response["transition"] = transition
	}
	if current := h.stepCompletionCurrent(ctx, taskID, nil); current != nil {
		response["current"] = current
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}

func (h *Handlers) handleHistoricalStepCompletionReceipt(
	ctx context.Context,
	msg *ws.Message,
	taskID, sessionID string,
	receipt models.StepCompletionReceipt,
) (*ws.Message, error) {
	claimed := models.SignalFromReceipt(receipt)
	stored, pending := h.stepCompletionReceiptForClaim(ctx, sessionID, claimed)
	response := map[string]interface{}{
		"accepted":    false,
		mcpReasonKey:  "already_signaled",
		"step_id":     claimed.StepID,
		"signaled_at": claimed.SignaledAt,
		"signal_id":   claimed.SignalID,
		"source":      stepCompletionSignalSource(sessionID, claimed),
		"outcome":     stepCompletionReceiptOutcome(stored, pending),
	}
	if transition := stepCompletionTransitionProof(stored); transition != nil {
		response["transition"] = transition
	}
	if current := h.stepCompletionCurrent(ctx, taskID, nil); current != nil {
		response["current"] = current
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}

// sameCompletionSource preserves entry-only deduplication for legacy signals
// while requiring exact identity once either side minted a signal ID.
func sameCompletionSource(a, b models.PendingStepCompletionSignal) bool {
	if a.SignalID != "" && b.SignalID != "" {
		return a.SignalID == b.SignalID
	}
	return sameCompletionEntry(a, b) && a.SourceTurnID == b.SourceTurnID
}

func sameCompletionEntry(a, b models.PendingStepCompletionSignal) bool {
	if a.WorkflowStepTransitionID == nil || b.WorkflowStepTransitionID == nil {
		return a.WorkflowStepTransitionID == nil && b.WorkflowStepTransitionID == nil
	}
	return *a.WorkflowStepTransitionID == *b.WorkflowStepTransitionID
}
