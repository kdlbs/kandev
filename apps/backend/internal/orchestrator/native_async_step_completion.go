package orchestrator

import (
	"context"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

const canonicalDeliveryTurnIDPrefix = "agent-delivery-turn-"

type nativeAsyncStepCompletionContextKey struct{}

// nativeAsyncStepCompletionAuthorization pins the exact source that qualified
// an asynchronous completion. Evaluation and commit must still see this task,
// session, step, entry, signal, and closed turn.
type nativeAsyncStepCompletionAuthorization struct {
	taskID       string
	sessionID    string
	stepID       string
	entryID      int64
	signalID     string
	closedTurnID string
}

func withNativeAsyncStepCompletionAuthorization(
	ctx context.Context,
	authorization nativeAsyncStepCompletionAuthorization,
) context.Context {
	if authorization.closedTurnID == "" {
		return ctx
	}
	return context.WithValue(ctx, nativeAsyncStepCompletionContextKey{}, authorization)
}

func nativeAsyncStepCompletionAuthorizationFromContext(
	ctx context.Context,
) (nativeAsyncStepCompletionAuthorization, bool) {
	result, ok := ctx.Value(nativeAsyncStepCompletionContextKey{}).(nativeAsyncStepCompletionAuthorization)
	return result, ok && result.closedTurnID != ""
}

func nativeAsyncStepCompletionTurnID(ctx context.Context) string {
	result, _ := nativeAsyncStepCompletionAuthorizationFromContext(ctx)
	return result.closedTurnID
}

type nativeAsyncTerminalDisposition uint8

const (
	nativeAsyncTerminalNotApplicable nativeAsyncTerminalDisposition = iota
	nativeAsyncTerminalCanonical
	nativeAsyncTerminalOrdinary
	nativeAsyncTerminalStale
)

// nativeAsyncTerminalDisposition separates a delayed terminal from a valid
// terminal that cannot prove immediate workflow advancement. Only a canonical
// output turn may advance immediately; an ordinary turn still owns normal
// readiness settlement.
func (s *Service) nativeAsyncTerminalDisposition(
	ctx context.Context,
	data watcher.AgentEventData,
	turnID string,
) nativeAsyncTerminalDisposition {
	if !data.NativeAsyncCompletion {
		return nativeAsyncTerminalNotApplicable
	}
	if nativeAsyncCompletionMatchesTurn(data, turnID) {
		return nativeAsyncTerminalCanonical
	}
	if s.nativeAsyncOrdinaryTurnOwnsTerminal(ctx, data, turnID) {
		return nativeAsyncTerminalOrdinary
	}
	return nativeAsyncTerminalStale
}

// nativeAsyncCompletionMatchesTurn verifies that a live native idle terminal
// belongs to the canonical output turn it reports. The terminal must follow the
// turn's first output sequence on the same stream.
func nativeAsyncCompletionMatchesTurn(data watcher.AgentEventData, turnID string) bool {
	if !data.NativeAsyncCompletion || data.TurnID != "" ||
		data.PromptGeneration != 0 || data.DeliverySubmissionID != "" ||
		(data.DeliveryOutcome != "" && data.DeliveryOutcome != string(models.DeliverySubmissionCompleted)) ||
		data.DeliveryStreamID == "" || data.DeliverySequence == 0 {
		return false
	}
	return nativeAsyncCompletionIdentityMatches(turnID, data.DeliveryStreamID, data.DeliverySequence)
}

func nativeAsyncCompletionIdentityMatches(turnID, streamID string, sequence uint64) bool {
	if turnID == "" || streamID == "" || sequence == 0 {
		return false
	}
	turnStreamID, firstSequence, ok := parseCanonicalDeliveryTurnID(turnID)
	return ok && turnStreamID == streamID && sequence > firstSequence
}

func parseCanonicalDeliveryTurnID(turnID string) (string, uint64, bool) {
	rest, ok := strings.CutPrefix(turnID, canonicalDeliveryTurnIDPrefix)
	if !ok {
		return "", 0, false
	}
	separator := strings.LastIndex(rest, "-")
	if separator <= 0 || separator == len(rest)-1 {
		return "", 0, false
	}
	sequence, err := strconv.ParseUint(rest[separator+1:], 10, 64)
	if err != nil || sequence == 0 {
		return "", 0, false
	}
	return rest[:separator], sequence, true
}

func (s *Service) nativeAsyncOrdinaryTurnOwnsTerminal(
	ctx context.Context,
	data watcher.AgentEventData,
	turnID string,
) bool {
	if turnID == "" || strings.HasPrefix(turnID, canonicalDeliveryTurnIDPrefix) ||
		s.turnService == nil || data.PromptGeneration != 0 ||
		data.DeliverySubmissionID != "" ||
		(data.DeliveryOutcome != "" && data.DeliveryOutcome != string(models.DeliverySubmissionCompleted)) ||
		data.DeliveryStreamID == "" || data.DeliverySequence == 0 {
		return false
	}
	turn, err := s.turnService.GetTurn(ctx, turnID)
	if err != nil || turn == nil {
		return false
	}
	startStreamID := models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart])
	startSequence, err := strconv.ParseUint(
		models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliverySequenceAtStart]), 10, 64,
	)
	if startStreamID != "" || startSequence != 0 {
		return err == nil && startSequence > 0 && startStreamID == data.DeliveryStreamID &&
			data.DeliverySequence > startSequence
	}
	// A clarification or permission request persisted after the parent prompt
	// settled can lazily start its turn through message creation rather than a
	// stream frame. Only a turn with its own persisted request row may settle
	// from a request-only native idle terminal.
	return s.requestMessageOwnsTurn(ctx, data.SessionID, turnID)
}

func (s *Service) requestMessageOwnsTurn(ctx context.Context, sessionID, turnID string) bool {
	if s.repo == nil || sessionID == "" || turnID == "" {
		return false
	}
	messages, err := s.repo.ListMessages(ctx, sessionID)
	if err != nil {
		return false
	}
	for _, message := range messages {
		if message == nil || message.TurnID != turnID {
			continue
		}
		if message.Type == models.MessageTypePermissionRequest ||
			message.Type == models.MessageTypeClarificationRequest {
			return true
		}
	}
	return false
}

// nativeAsyncStepCompletionContext attaches the exact accepted-signal and
// closed-turn authorization once the asynchronous terminal has settled.
func (s *Service) nativeAsyncStepCompletionContext(
	ctx context.Context,
	data watcher.AgentEventData,
	closedTurnID string,
	session *models.TaskSession,
) (context.Context, bool) {
	if !s.nativeAsyncTerminalOwnsTurn(ctx, data, closedTurnID, session) {
		return ctx, false
	}
	stepID, entry, ok := s.nativeAsyncTurnSource(ctx, closedTurnID)
	if !ok || !s.nativeAsyncTaskEligible(ctx, data.TaskID, stepID, entry) {
		return ctx, false
	}
	signal, ok := s.nativeAsyncPendingSignal(ctx, data.SessionID, closedTurnID, stepID, entry)
	if !ok {
		return ctx, false
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyPendingStepCompletion] = signal
	authorization := nativeAsyncStepCompletionAuthorization{
		taskID: data.TaskID, sessionID: data.SessionID, stepID: stepID, entryID: entry,
		signalID: signal.SignalID, closedTurnID: closedTurnID,
	}
	return withNativeAsyncStepCompletionAuthorization(ctx, authorization), true
}

func (s *Service) nativeAsyncTurnSource(
	ctx context.Context,
	closedTurnID string,
) (string, int64, bool) {
	turn, err := s.turnService.GetTurn(ctx, closedTurnID)
	if err != nil || turn == nil {
		return "", 0, false
	}
	stepID := models.StringFromAny(turn.Metadata[models.TurnMetaKeyWorkflowStepIDAtStart])
	entry, validEntry := models.WorkflowEntryIDFromAny(turn.Metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart])
	if stepID == "" || !validEntry {
		return "", 0, false
	}
	return stepID, entry, true
}

func (s *Service) nativeAsyncTaskEligible(
	ctx context.Context,
	taskID, stepID string,
	entry int64,
) bool {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task.WorkflowStepID != stepID || task.IsFromOffice ||
		task.IsEphemeral || taskArchived(task) {
		return false
	}
	step, err := s.workflowStepGetter.GetStep(ctx, stepID)
	if err != nil || step == nil || !step.AutoAdvanceRequiresSignal {
		return false
	}
	reader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return false
	}
	_, currentStep, currentEntry, err := reader.GetTaskWorkflowStepEntry(ctx, taskID)
	return err == nil && currentStep == stepID && currentEntry == entry
}

func (s *Service) nativeAsyncTerminalOwnsTurn(
	ctx context.Context,
	data watcher.AgentEventData,
	closedTurnID string,
	session *models.TaskSession,
) bool {
	if session == nil || session.ID != data.SessionID || session.TaskID != data.TaskID ||
		s.turnService == nil || s.workflowStepGetter == nil ||
		!nativeAsyncCompletionMatchesTurn(data, closedTurnID) {
		return false
	}
	turn, err := s.turnService.GetTurn(ctx, closedTurnID)
	return err == nil && turn != nil && turn.CompletedAt != nil &&
		turn.TaskSessionID == session.ID && turn.TaskID == data.TaskID
}

func (s *Service) nativeAsyncPendingSignal(
	ctx context.Context,
	sessionID, closedTurnID, stepID string,
	entry int64,
) (models.PendingStepCompletionSignal, bool) {
	fresh, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || fresh == nil {
		return models.PendingStepCompletionSignal{}, false
	}
	signal, ok := models.LoadPendingStepSignal(fresh.Metadata)
	if !ok || signal.SignalID == "" || signal.SourceTurnID != closedTurnID ||
		!signal.MatchesWorkflowEntry(stepID, entry) {
		return models.PendingStepCompletionSignal{}, false
	}
	return signal, true
}

// nativeAsyncAuthorizationMatchesSource re-checks the pinned source after
// evaluation may have reloaded the task. A changed step, entry, or gate must
// not let the engine evaluate or apply a different source.
func (s *Service) nativeAsyncAuthorizationMatchesSource(
	ctx context.Context,
	authorization nativeAsyncStepCompletionAuthorization,
	taskID string,
	session *models.TaskSession,
	task *models.Task,
) bool {
	if authorization.taskID != taskID || session == nil || authorization.sessionID != session.ID ||
		task == nil || task.WorkflowStepID != authorization.stepID ||
		task.IsFromOffice || task.IsEphemeral || taskArchived(task) {
		return false
	}
	reader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return false
	}
	_, currentStep, currentEntry, err := reader.GetTaskWorkflowStepEntry(ctx, taskID)
	if err != nil || currentStep != authorization.stepID || currentEntry != authorization.entryID {
		return false
	}
	step, err := s.workflowStepGetter.GetStep(ctx, authorization.stepID)
	return err == nil && step != nil && step.AutoAdvanceRequiresSignal
}
