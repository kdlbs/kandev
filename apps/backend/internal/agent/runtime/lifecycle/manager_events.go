package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpcompat"
	"github.com/kandev/kandev/internal/events"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	toolStatusComplete         = "complete"
	toolStatusFailed           = "failed"
	toolStatusError            = "error"
	agentEventReasoning        = "reasoning"
	agentEventMessageStreaming = "message_streaming"
	messageRoleUser            = "user"
)

// handleMessageChunkEvent handles a "message_chunk" agent event, accumulating and flushing on newlines.
//
// ACP message chunks do not carry the lifecycle prompt generation, so each
// publish below resolves its own execution.promptGenerationSnapshot()
// immediately before publishing, rather than reusing one value captured at
// function entry across every publish in the call. This handler never runs
// while execution.promptLifecycleMu is held, so each snapshot is safe; a new
// generation cannot begin on this execution until waitForPendingDispatchedPrompt
// observes the prior generation's completion signal, which itself only fires
// after this handler's own event stream has finished flushing that prior
// generation — so no concurrent generation reset can interleave with a single
// invocation of this handler in the ordinary dispatch flow.
func (m *Manager) handleMessageChunkEvent(execution *AgentExecution, event agentctl.AgentEvent) {
	if event.Role == messageRoleUser {
		return
	}
	if len(event.ContentBlocks) > 0 {
		m.handleImageMessageEvent(execution, event)
		return
	}
	if event.Text == "" && !event.ReplaceMessageContent {
		return
	}
	if event.RichOutput != nil {
		if event.CanonicalProjection {
			m.flushStreamCoalescer(execution)
			m.publishCanonicalStreamingContent(execution, "message_streaming", event.CanonicalMessageID, event.Text, false, false, decodeCanonicalConversationReceipt(event.CanonicalConversationReceipt), "")
			m.flushStreamCoalescer(execution)
		}
		return
	}
	m.publishStreamEvidence(execution, event)
	if m.publishCanonicalMessageSnapshot(execution, event, "message_streaming", event.Text) {
		return
	}
	m.appendAssistantHistoryChunk(execution, event.Text)
	if event.CanonicalProjection {
		trackCanonicalResponseAttemptMessage(execution, event.CanonicalMessageID, event.CanonicalMessageAppend)
		m.publishCanonicalStreamingContent(
			execution,
			"message_streaming",
			event.CanonicalMessageID,
			event.Text,
			event.CanonicalMessageAppend,
			false,
			decodeCanonicalConversationReceipt(event.CanonicalConversationReceipt),
			event.ParentToolCallID,
		)
		return
	}
	if event.ProtocolMessageID != "" {
		promptGeneration := execution.promptGenerationSnapshot()
		if streams.IsOpencodeScheduledTurnData(event.Data) {
			promptGeneration = 0
		}
		m.flushPendingLegacyMessage(execution, promptGeneration, event.AttemptID)
		m.publishProtocolMessageWithOwner(execution, event.ProtocolMessageID, event.Text, promptGeneration, event.AttemptID, event.ParentToolCallID)
		return
	}
	if legacyMessageOwnerChanged(execution, event.ParentToolCallID) {
		m.flushPendingLegacyMessage(execution, execution.promptGenerationSnapshot(), event.AttemptID)
	}

	execution.messageMu.Lock()
	if execution.messageBuffer.Len() == 0 {
		execution.messageBufferParent = event.ParentToolCallID
	}
	execution.messageBuffer.WriteString(event.Text)
	bufferLenAfterWrite := execution.messageBuffer.Len()
	m.logger.Debug("message_chunk written to buffer",
		zap.String("execution_id", execution.ID),
		zap.String("operation_id", event.OperationID),
		zap.Int("text_length", len(event.Text)),
		zap.Int("buffer_length_after", bufferLenAfterWrite))

	bufContent := execution.messageBuffer.String()
	lastNewline := strings.LastIndex(bufContent, "\n")
	if lastNewline == -1 {
		execution.messageMu.Unlock()
		return
	}
	toFlush := bufContent[:lastNewline+1]
	remainder := bufContent[lastNewline+1:]
	parentToolCallID := execution.messageBufferParent
	execution.messageBuffer.Reset()
	if remainder != "" {
		execution.messageBuffer.WriteString(remainder)
		execution.messageBufferParent = parentToolCallID
	} else {
		execution.messageBufferParent = ""
	}
	execution.messageMu.Unlock()

	if strings.TrimSpace(toFlush) != "" {
		m.publishStreamingMessageWithOwner(execution, toFlush, parentToolCallID, execution.promptGenerationSnapshot(), event.AttemptID)
	}
}

func legacyMessageOwnerChanged(execution *AgentExecution, parentToolCallID string) bool {
	execution.messageMu.Lock()
	defer execution.messageMu.Unlock()
	if execution.messageBuffer.Len() > 0 && execution.messageBufferParent != parentToolCallID {
		return true
	}
	return execution.currentMessageID != "" && execution.currentMessageParent != parentToolCallID
}

func legacyThinkingOwnerChanged(execution *AgentExecution, parentToolCallID string) bool {
	execution.messageMu.Lock()
	defer execution.messageMu.Unlock()
	if execution.thinkingBuffer.Len() > 0 && execution.thinkingBufferParent != parentToolCallID {
		return true
	}
	return execution.currentThinkingID != "" && execution.currentThinkingParent != parentToolCallID
}

// publishStreamEvidence keeps source diagnostic observations separate from
// the already-persisted transcript notification.
func (m *Manager) publishStreamEvidence(execution *AgentExecution, event agentctl.AgentEvent) {
	if event.PromptGeneration == 0 && !streams.IsOpencodeScheduledTurnData(event.Data) {
		event.PromptGeneration = execution.promptGenerationSnapshot()
	}
	if event.Type == agentEventReasoning {
		event.Text = event.ReasoningText
	}
	event.CanonicalProjection = false
	event.CanonicalConversationReceipt = nil
	event.CanonicalMessageID = ""
	event.CanonicalMessageAppend = false
	m.eventPublisher.PublishAgentStreamEvent(execution, event)
}

// handleReasoningEvent handles a "reasoning" agent event, accumulating and
// flushing on newlines. See handleMessageChunkEvent for why each publish
// below resolves its own fresh promptGenerationSnapshot() rather than reusing
// one value across the call.
func (m *Manager) handleReasoningEvent(execution *AgentExecution, event agentctl.AgentEvent) {
	if event.ReasoningText == "" && !event.ReplaceMessageContent {
		return
	}
	m.publishStreamEvidence(execution, event)
	if m.publishCanonicalMessageSnapshot(execution, event, thinkingStreamingEventType, event.ReasoningText) {
		return
	}
	if event.CanonicalProjection {
		trackCanonicalResponseAttemptMessage(execution, event.CanonicalMessageID, event.CanonicalMessageAppend)
		m.publishCanonicalStreamingContent(
			execution,
			thinkingStreamingEventType,
			event.CanonicalMessageID,
			event.ReasoningText,
			event.CanonicalMessageAppend,
			false,
			decodeCanonicalConversationReceipt(event.CanonicalConversationReceipt),
			event.ParentToolCallID,
		)
		return
	}
	if event.ProtocolMessageID != "" {
		promptGeneration := execution.promptGenerationSnapshot()
		m.flushPendingLegacyThinking(execution, promptGeneration, event.AttemptID)
		m.publishProtocolThinkingWithOwner(execution, event.ProtocolMessageID, event.ReasoningText, promptGeneration, event.AttemptID, event.ParentToolCallID)
		return
	}
	if legacyThinkingOwnerChanged(execution, event.ParentToolCallID) {
		m.flushPendingLegacyThinking(execution, execution.promptGenerationSnapshot(), event.AttemptID)
	}
	execution.messageMu.Lock()
	if execution.thinkingBuffer.Len() == 0 {
		execution.thinkingBufferParent = event.ParentToolCallID
	}
	execution.thinkingBuffer.WriteString(event.ReasoningText)

	bufContent := execution.thinkingBuffer.String()
	lastNewline := strings.LastIndex(bufContent, "\n")
	if lastNewline == -1 {
		execution.messageMu.Unlock()
		return
	}
	toFlush := bufContent[:lastNewline+1]
	remainder := bufContent[lastNewline+1:]
	parentToolCallID := execution.thinkingBufferParent
	execution.thinkingBuffer.Reset()
	if remainder != "" {
		execution.thinkingBuffer.WriteString(remainder)
		execution.thinkingBufferParent = parentToolCallID
	} else {
		execution.thinkingBufferParent = ""
	}
	execution.messageMu.Unlock()

	if strings.TrimSpace(toFlush) != "" {
		m.publishStreamingThinkingWithOwner(execution, toFlush, parentToolCallID, execution.promptGenerationSnapshot(), event.AttemptID)
	}
}

func (m *Manager) publishCanonicalMessageSnapshot(execution *AgentExecution, event agentctl.AgentEvent, eventType, text string) bool {
	if !event.CanonicalProjection || !event.ReplaceMessageContent {
		return false
	}
	m.flushStreamCoalescer(execution)
	trackCanonicalResponseAttemptMessage(execution, event.CanonicalMessageID, event.CanonicalMessageAppend)
	if event.PromptGeneration == 0 && !streams.IsOpencodeScheduledTurnData(event.Data) {
		event.PromptGeneration = execution.promptGenerationSnapshot()
	}
	m.publishStreamingContentNowWithProjection(
		execution, eventType, event.CanonicalMessageID, text, event.CanonicalMessageAppend,
		event.AttemptID, true, false, event.PromptGeneration, decodeCanonicalConversationReceipt(event.CanonicalConversationReceipt),
		event.ParentToolCallID,
	)
	return true
}

// extractErrorMessage returns the best error message from an agent event.
// Priority: Error field > Text field > default message.
func extractErrorMessage(event *agentctl.AgentEvent) string {
	if event.Error != "" {
		return event.Error
	}
	if event.Text != "" {
		return event.Text
	}
	return "agent error completion"
}

func isUninitializedStartupExecution(execution *AgentExecution) bool {
	if execution == nil || execution.startupAttemptSnapshot() == 0 || execution.isSessionInitialized() {
		return false
	}
	return execution.Status == v1.AgentStatusStarting || execution.Status == v1.AgentStatusRunning
}

func isUninitializedStartupFailure(execution *AgentExecution, event *agentctl.AgentEvent) bool {
	return event != nil && event.PromptGeneration == 0 && isUninitializedStartupExecution(execution)
}

// handleCompleteEventMarkState marks the execution state after a complete event.
// Its success path runs under the event's startup callback lease and must keep
// using lease-free helpers through readiness publication.
func (m *Manager) handleCompleteEventMarkState(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
	failureEvidence *PromptAttemptEvidence,
) {
	if isError {
		// A process can exit while the startup owner is still waiting for ACP
		// initialization. Leave that failure non-terminal so the startup path can
		// classify it and perform its bounded managed-runtime recovery, if any.
		if isUninitializedStartupFailure(execution, event) {
			m.logger.Debug("deferring uninitialized startup failure to startup owner",
				zap.String("execution_id", execution.ID))
			return
		}
		errorMsg := extractErrorMessage(event)
		// A turn aborted by backend graceful shutdown is not an agent failure.
		// Redirect it to a benign stop so the session stays resumable and the UI
		// shows no red error banner. MarkCompleted applies the same guard, but
		// routing here keeps the misleading "marking as failed" WARN out of logs.
		if m.IsShuttingDown() {
			_ = m.markStoppedDuringShutdownForEvent(execution, 1, errorMsg, event)
			return
		}
		m.logger.Warn("error completion received, marking execution as failed",
			zap.String("execution_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("error", errorMsg),
			zap.String("event_error", event.Error),
			zap.String("event_text", event.Text),
			zap.Any("event_data", event.Data),
			zap.String("agent_command", execution.AgentCommand),
			zap.String("acp_session_id", execution.ACPSessionID()))
		if err := m.markCompletedWithTurnIDAndAttempt(
			execution.ID, 1, errorMsg, event.TurnID, failureEvidence, event.AttemptID, event,
		); err != nil {
			m.logger.Error("failed to mark execution as failed after error completion",
				zap.String("execution_id", execution.ID),
				zap.Error(err))
		}
		return
	}
	// Empty wakeup turn fallback: if the wakeup-driven turn produced no
	// turn-content events (no message_chunk/tool_call/etc), recordActivity
	// won't have flipped Ready → Running. MarkReady would then early-return
	// on the Ready guard and silently drop AgentReady — same suppression
	// the wakeup fix is designed to prevent.
	//
	// Publishing AgentReady alone is not enough: the orchestrator's
	// handleAgentReady (`event_handlers_agent.go:205`) ignores AgentReady
	// when session.State is not Running/Starting, and after the previous
	// turn ended the session is WaitingForInput. We mirror what
	// recordActivity does for the non-empty case — flip Ready → Running
	// and publish AgentRunning first, so the orchestrator's session state
	// catches up — then let MarkReady do its normal Running → Ready
	// transition and publish AgentReady.
	if execution.Status == v1.AgentStatusReady {
		m.logger.Info("flipping Ready→Running for empty wakeup turn before publishing AgentReady",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID))
		if err := m.UpdateStatus(execution.ID, v1.AgentStatusRunning); err != nil {
			m.logger.Warn("failed to persist empty wakeup turn running status",
				zap.String("execution_id", execution.ID),
				zap.Error(err))
		}
		m.eventPublisher.PublishAgentEvent(context.Background(), events.AgentRunning, execution)
	}
	if err := m.markReadyEventForExecution(
		context.Background(), execution, events.AgentReady, false, event.AttemptID, event,
	); err != nil {
		m.logger.Error("failed to mark execution as ready after complete",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
	}
}

func handleCompleteEventSignalLeased(execution *AgentExecution, event *agentctl.AgentEvent, isError bool) {
	stopReason := "end_turn"
	errorMsg := ""
	if isError {
		stopReason = toolStatusError
		errorMsg = extractErrorMessage(event)
	} else if event.Data != nil {
		if sr, ok := event.Data["stop_reason"].(string); ok && sr != "" {
			stopReason = sr
		}
	}
	execution.signalPromptCompletionForStartupGenerationLeased(
		execution.startupAttemptSnapshot(),
		PromptCompletionSignal{
			StopReason:               stopReason,
			IsError:                  isError,
			Error:                    errorMsg,
			PromptFailureDisposition: event.PromptFailureDisposition,
			PromptGeneration:         event.PromptGeneration,
		},
	)
}

type promptCompletionClaim struct {
	execution      *AgentExecution
	readyPayload   AgentEventPayload
	runningPayload AgentEventPayload
	publishRunning bool
	locked         bool
}

// validReplyDisposition keeps only recognized transport evidence; an absent or
// malformed value cannot establish an outcome for the prompt.
func validReplyDisposition(disposition streams.ReplyDisposition) streams.ReplyDisposition {
	if disposition.Valid() {
		return disposition
	}
	return ""
}

func (m *Manager) claimPromptCompletion(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
) (promptCompletionClaim, bool) {
	return m.claimPromptCompletionWithInitialPromptReservation(execution, event, isError, 0)
}

func (m *Manager) claimPromptCompletionWithInitialPromptReservation(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
	initialPromptReservation uint64,
) (promptCompletionClaim, bool) {
	if event.PromptGeneration == 0 && event.DeliverySubmissionID == "" {
		return m.claimUnnumberedPromptCompletion(execution, event, isError, initialPromptReservation)
	}
	return m.claimNumberedPromptCompletion(execution, event, isError)
}

func (m *Manager) claimUnnumberedPromptCompletion(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
	initialPromptReservation uint64,
) (promptCompletionClaim, bool) {
	execution.promptLifecycleMu.Lock()
	if event.ReplayPromptGeneration != 0 && event.ReplayPromptGeneration != execution.promptGeneration {
		execution.promptLifecycleMu.Unlock()
		return promptCompletionClaim{}, false
	}
	if unnumberedPromptCompletionBlocked(execution, isError, initialPromptReservation) {
		_ = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			if current == execution {
				m.rejectIdleReportLocked(current, event, isError)
			}
		})
		execution.promptLifecycleMu.Unlock()
		m.logger.Debug("ignoring unnumbered completion while a foreground prompt is pending",
			zap.String("execution_id", execution.ID))
		return promptCompletionClaim{}, false
	}
	if !isError && m.beforeUnnumberedCompletionStoreLock != nil {
		m.beforeUnnumberedCompletionStoreLock()
	}
	claim, completionAllowed, err := m.claimUnnumberedCompletionUnderStoreLock(execution, event, isError)
	if err != nil || !completionAllowed {
		execution.promptLifecycleMu.Unlock()
		return promptCompletionClaim{}, false
	}
	if isError {
		execution.promptLifecycleMu.Unlock()
	}
	return claim, true
}

func unnumberedPromptCompletionBlocked(
	execution *AgentExecution,
	isError bool,
	initialPromptReservation uint64,
) bool {
	initialPromptFailure := isError && initialPromptReservation != 0 &&
		execution.initialPromptPending && execution.initialPromptReservation == initialPromptReservation
	return execution.dispatchedPromptPending.Load() ||
		(execution.initialPromptPending && !initialPromptFailure) ||
		(isError && initialPromptReservation != 0 && !initialPromptFailure)
}

func (e *AgentExecution) observeGenerationZeroDeliverySequence(event agentctl.AgentEvent) {
	if e == nil || event.DeliveryStreamID == "" || event.DeliverySequence == 0 {
		return
	}
	e.deliveryOwnershipMu.Lock()
	if e.generationZeroSequences == nil {
		e.generationZeroSequences = make(map[string]uint64)
	}
	if last := e.generationZeroSequences[event.DeliveryStreamID]; event.DeliverySequence > last {
		e.generationZeroSequences[event.DeliveryStreamID] = event.DeliverySequence
	}
	e.deliveryOwnershipMu.Unlock()
}

func (e *AgentExecution) generationZeroCompletionAllowed(event *agentctl.AgentEvent) bool {
	if event == nil || event.DeliveryStreamID == "" || event.DeliverySequence == 0 {
		return true
	}
	e.deliveryOwnershipMu.Lock()
	defer e.deliveryOwnershipMu.Unlock()
	if last := e.generationZeroSequences[event.DeliveryStreamID]; last >= event.DeliverySequence {
		return false
	}
	return e.completedAsyncSequences[event.DeliveryStreamID] < event.DeliverySequence
}

func (e *AgentExecution) markGenerationZeroCompletion(event *agentctl.AgentEvent) {
	if e == nil || event == nil || event.DeliveryStreamID == "" || event.DeliverySequence == 0 {
		return
	}
	e.deliveryOwnershipMu.Lock()
	if e.completedAsyncSequences == nil {
		e.completedAsyncSequences = make(map[string]uint64)
	}
	if last := e.completedAsyncSequences[event.DeliveryStreamID]; event.DeliverySequence > last {
		e.completedAsyncSequences[event.DeliveryStreamID] = event.DeliverySequence
	}
	e.deliveryOwnershipMu.Unlock()
}

func (e *AgentExecution) generationZeroNativeSessionMatches(event *agentctl.AgentEvent) bool {
	if e == nil || event == nil || event.SessionID == "" {
		return true
	}
	binding := e.ACPSessionID()
	return binding == "" || binding == event.SessionID
}

func (m *Manager) claimUnnumberedCompletionUnderStoreLock(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
) (promptCompletionClaim, bool, error) {
	var claim promptCompletionClaim
	completionAllowed := false
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		if current != execution || isTerminalStatus(current.Status) {
			return
		}
		if !unnumberedGenerationAllowsCompletion(current, event, isError) {
			m.rejectIdleReportLocked(current, event, isError)
			return
		}
		if !current.generationZeroCompletionAllowed(event) {
			m.logger.Debug("discarding stale generation-zero completion sequence",
				zap.String("execution_id", execution.ID),
				zap.String("session_id", execution.SessionID),
				zap.String("delivery_stream_id", event.DeliveryStreamID),
				zap.Uint64("delivery_sequence", event.DeliverySequence))
			return
		}
		if !current.generationZeroNativeSessionMatches(event) {
			m.logger.Debug("discarding generation-zero completion for a replaced native session",
				zap.String("execution_id", execution.ID),
				zap.String("session_id", execution.SessionID),
				zap.String("event_session_id", event.SessionID),
				zap.String("native_session_id", current.ACPSessionID()))
			return
		}
		completionAllowed = true
		if isError {
			current.markGenerationZeroCompletion(event)
		} else {
			claim = claimUnnumberedCompletionState(current, event)
		}
	})
	return claim, completionAllowed, err
}

func unnumberedGenerationAllowsCompletion(current *AgentExecution, event *agentctl.AgentEvent, isError bool) bool {
	if current.promptGeneration == 0 || current.promptCompletionGeneration == current.promptGeneration {
		return true
	}
	// The provider session is the source of truth: its idle report wins over a
	// prompt it never acknowledged and that nothing is still sending.
	if !isError && isNativeAsyncIdleCompletion(event) &&
		current.dispatchedPromptGeneration != current.promptGeneration &&
		current.promptHandoffGeneration != current.promptGeneration {
		return true
	}
	return !isError && current.cancelEscalatedPromptGeneration.Load() == current.promptGeneration &&
		current.deliverySubmissionIDSnapshot() == ""
}

func claimUnnumberedCompletionState(current *AgentExecution, event *agentctl.AgentEvent) promptCompletionClaim {
	claim := promptCompletionClaim{execution: current, locked: true}
	if current.Status == v1.AgentStatusReady {
		claim.publishRunning = true
		current.Status = v1.AgentStatusRunning
		claim.runningPayload = newAgentEventPayloadWithTurnID(current, event.TurnID)
		claim.runningPayload.AttemptID = event.AttemptID
		claim.runningPayload.PromptGeneration = 0
	}
	current.Status = v1.AgentStatusReady
	claim.readyPayload = newAgentEventPayloadWithTurnID(current, event.TurnID)
	claim.readyPayload.AttemptID = event.AttemptID
	claim.readyPayload.PromptGeneration = 0
	copyDeliveryTerminalIdentity(&claim.readyPayload, event, current)
	nativeAsyncCompletion := isNativeAsyncIdleCompletion(event)
	claim.readyPayload.NativeAsyncCompletion = nativeAsyncCompletion
	claim.readyPayload.MaintenanceOnlyCompletion = nativeAsyncCompletion &&
		streams.IsMaintenanceOnlyCompletion(event.Data)
	claim.readyPayload.CancelledPromptEnd = streams.IsCancelledPromptEnd(event.Data)
	if streams.IsOpencodeScheduledTurnData(event.Data) {
		claim.readyPayload.ScheduledTurnCompletion = true
		claim.readyPayload.ScheduledTurnID = event.OperationID
		claim.readyPayload.ScheduledTurnError = scheduledTurnErrorMessage(event)
		claim.readyPayload.ScheduledTurnReason = scheduledTurnReason(event)
		claim.readyPayload.ScheduledTurnUncertain = scheduledTurnUncertain(event)
	}
	claim.readyPayload.ReplyDisposition = validReplyDisposition(event.ReplyDisposition)
	current.markGenerationZeroCompletion(event)
	return claim
}

func scheduledTurnErrorMessage(event *agentctl.AgentEvent) string {
	if event == nil {
		return ""
	}
	if event.Error != "" {
		return event.Error
	}
	if data, ok := event.Data["error"].(string); ok {
		return data
	}
	return ""
}

func scheduledTurnReason(event *agentctl.AgentEvent) string {
	if event == nil {
		return ""
	}
	if data, ok := event.Data["reason"].(string); ok {
		return data
	}
	if data, ok := event.Data[streams.AgentEventDataScheduledTurnReason].(string); ok {
		return data
	}
	return ""
}

func scheduledTurnUncertain(event *agentctl.AgentEvent) bool {
	if event == nil {
		return false
	}
	uncertain, _ := event.Data[streams.AgentEventDataScheduledTurnUncertain].(bool)
	return uncertain
}

func scheduledTurnEventID(event *agentctl.AgentEvent) string {
	if event == nil {
		return ""
	}
	if event.OperationID != "" {
		return event.OperationID
	}
	automationID, _ := event.Data["automation_id"].(string)
	run, _ := event.Data["automation_run"].(int64)
	if automationID == "" || run <= 0 {
		if value, ok := event.Data["automation_run"].(int); ok {
			run = int64(value)
		} else if value, ok := event.Data["automation_run"].(float64); ok {
			run = int64(value)
		}
	}
	if automationID == "" || run <= 0 {
		return ""
	}
	return fmt.Sprintf("opencode-scheduled:%s:%d", automationID, run)
}

func (m *Manager) scheduledForegroundPromptActiveLocked(execution *AgentExecution) bool {
	if execution == nil || execution.promptGeneration == 0 ||
		execution.promptCompletionGeneration == execution.promptGeneration {
		return false
	}
	return execution.dispatchedPromptGeneration == execution.promptGeneration ||
		execution.dispatchedPromptPending.Load()
}

type scheduledTurnRelease struct {
	done   chan struct{}
	err    error
	closed bool
}

func newScheduledTurnRelease() *scheduledTurnRelease {
	return &scheduledTurnRelease{done: make(chan struct{})}
}

func closeScheduledTurnRelease(release *scheduledTurnRelease, err error) {
	if release == nil || release.closed {
		return
	}
	release.err = err
	release.closed = true
	close(release.done)
}

func resetScheduledTurnOwnershipLocked(execution *AgentExecution) {
	execution.scheduledTurnID = ""
	execution.scheduledTurnUncertain = false
	execution.scheduledTurnReason = ""
}

func clearScheduledTurnLocked(execution *AgentExecution) {
	resetScheduledTurnOwnershipLocked(execution)
	release := execution.scheduledTurnRelease
	execution.scheduledTurnRelease = nil
	execution.scheduledTurnPublishing = false
	closeScheduledTurnRelease(release, nil)
}

func beginScheduledTurnLocked(execution *AgentExecution, id string) {
	clearScheduledTurnLocked(execution)
	execution.scheduledTurnID = id
	execution.scheduledTurnRelease = newScheduledTurnRelease()
}

func (m *Manager) releaseExecutionScheduledTurn(execution *AgentExecution, err error) {
	if execution == nil {
		return
	}
	if !execution.promptLifecycleMu.TryLock() {
		// Stop and removal must not wait behind a prompt lifecycle operation.
		go func() {
			execution.promptLifecycleMu.Lock()
			releaseScheduledTurnOwnershipLocked(execution, err)
			execution.promptLifecycleMu.Unlock()
		}()
		return
	}
	releaseScheduledTurnOwnershipLocked(execution, err)
	execution.promptLifecycleMu.Unlock()
}

func releaseScheduledTurnOwnershipLocked(execution *AgentExecution, err error) {
	resetScheduledTurnOwnershipLocked(execution)
	release := execution.scheduledTurnRelease
	execution.scheduledTurnRelease = nil
	execution.scheduledTurnPublishing = false
	closeScheduledTurnRelease(release, err)
}

func (m *Manager) noteForegroundTurnStarted(execution *AgentExecution) {
	if execution == nil {
		return
	}
	execution.promptLifecycleMu.Lock()
	if execution.scheduledTurnID != "" {
		m.logger.Debug("fencing scheduled turn after foreground prompt started",
			zap.String("execution_id", execution.ID),
			zap.String("scheduled_turn_id", execution.scheduledTurnID))
		clearScheduledTurnLocked(execution)
	}
	execution.promptLifecycleMu.Unlock()
}

func (sm *SessionManager) waitForScheduledTurnRelease(
	ctx context.Context, execution *AgentExecution, promptGeneration uint64,
) error {
	if execution == nil {
		return nil
	}
	execution.promptLifecycleMu.Lock()
	if execution.scheduledTurnID == "" && !execution.scheduledTurnPublishing {
		execution.promptLifecycleMu.Unlock()
		// The adapter can refuse admission before its scheduled start event
		// reaches lifecycle and creates the release channel. Wait briefly before
		// retrying so rejection cannot spin ahead of the RUNNING projection.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
			return nil
		}
	}
	release := execution.scheduledTurnRelease
	if release == nil {
		release = newScheduledTurnRelease()
		execution.scheduledTurnRelease = release
	}
	execution.promptLifecycleMu.Unlock()
	for {
		select {
		case <-release.done:
			return release.err
		case <-ctx.Done():
			return ctx.Err()
		case signal := <-execution.promptDoneCh:
			if err, handled := scheduledWaitSignalError(signal, promptGeneration); handled {
				return err
			}
		}
	}
}

func scheduledWaitSignalError(
	signal PromptCompletionSignal, promptGeneration uint64,
) (error, bool) {
	if signal.PromptGeneration != promptGeneration || (!signal.IsError && signal.Error == "") {
		return nil, false
	}
	if signal.Error == "" {
		return ErrCancelEscalated, true
	}
	if isCancelReleaseError(signal.Error) {
		return errors.Join(ErrCancelEscalated, errors.New(signal.Error)), true
	}
	return errors.New(signal.Error), true
}

// admitScheduledTurnEvent claims or validates ownership for one scheduled
// stream event. It never claims a prompt generation: a pending foreground
// prompt waits on agentctl admission while the automatic run owns the turn.
func (m *Manager) admitScheduledTurnEvent(execution *AgentExecution, event *agentctl.AgentEvent) bool {
	if execution == nil || event == nil {
		return false
	}
	id := scheduledTurnEventID(event)
	if id == "" {
		return false
	}
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	if event.Type == streams.EventTypeTurnStarted {
		if execution.scheduledTurnID != "" || execution.scheduledTurnPublishing ||
			m.scheduledForegroundPromptActiveLocked(execution) {
			m.logger.Debug("ignoring overlapping scheduled turn start",
				zap.String("execution_id", execution.ID),
				zap.String("scheduled_turn_id", id))
			return false
		}
		beginScheduledTurnLocked(execution, id)
		return true
	}
	if execution.scheduledTurnID == "" || execution.scheduledTurnID != id {
		m.logger.Debug("ignoring stale scheduled observation",
			zap.String("execution_id", execution.ID),
			zap.String("scheduled_turn_id", id),
			zap.String("active_scheduled_turn_id", execution.scheduledTurnID))
		return false
	}
	if event.Type == streams.EventTypeScheduledTurnUncertain {
		execution.scheduledTurnUncertain = true
		execution.scheduledTurnReason = scheduledTurnReason(event)
	}
	return true
}

type scheduledTerminalPublication struct {
	ready          AgentEventPayload
	running        AgentEventPayload
	publishRunning bool
	statusUpdated  bool
}

// handleScheduledTurnComplete settles the owning scheduled run without
// touching any pending foreground prompt generation. A terminal from a run
// superseded by a successor prompt is fenced and has no effect.
func (m *Manager) handleScheduledTurnComplete(
	execution *AgentExecution, event agentctl.AgentEvent, attemptID string,
) bool {
	if execution == nil {
		return false
	}
	id := scheduledTurnEventID(&event)
	if id == "" {
		return false
	}
	execution.promptLifecycleMu.Lock()
	if m.fenceScheduledTerminalLocked(execution, id) {
		execution.promptLifecycleMu.Unlock()
		return false
	}
	uncertain := scheduledTurnUncertain(&event) || execution.scheduledTurnUncertain
	reason := scheduledTurnReason(&event)
	if reason == "" {
		reason = execution.scheduledTurnReason
	}
	// A prompt generation that has not been accepted by agentctl yet remains
	// independent and keeps its Running status for its eventual dispatch.
	pendingPrompt := scheduledTurnPendingPrompt(execution)
	release := execution.scheduledTurnRelease
	if release == nil {
		release = newScheduledTurnRelease()
		execution.scheduledTurnRelease = release
	}
	resetScheduledTurnOwnershipLocked(execution)
	execution.scheduledTurnPublishing = true
	publication, err := m.settleScheduledTerminalLocked(
		execution, &event, attemptID, id, reason, uncertain, pendingPrompt,
	)
	execution.promptLifecycleMu.Unlock()
	published := false
	if err == nil && publication.ready.AgentExecutionID != "" {
		m.publishScheduledTerminal(execution, event, attemptID, publication)
		published = true
	}
	releaseErr := err
	if releaseErr == nil && !published {
		releaseErr = ErrExecutionNotFound
	}
	execution.promptLifecycleMu.Lock()
	if execution.scheduledTurnRelease == release {
		execution.scheduledTurnPublishing = false
		execution.scheduledTurnRelease = nil
	}
	closeScheduledTurnRelease(release, releaseErr)
	execution.promptLifecycleMu.Unlock()
	return true
}

func (m *Manager) fenceScheduledTerminalLocked(execution *AgentExecution, id string) bool {
	if execution.scheduledTurnID != "" && execution.scheduledTurnID == id &&
		!m.scheduledForegroundPromptActiveLocked(execution) {
		return false
	}
	m.logger.Debug("fencing scheduled turn terminal without current ownership",
		zap.String("execution_id", execution.ID),
		zap.String("scheduled_turn_id", id),
		zap.String("active_scheduled_turn_id", execution.scheduledTurnID))
	if execution.scheduledTurnID == id {
		clearScheduledTurnLocked(execution)
	}
	return true
}

func scheduledTurnPendingPrompt(execution *AgentExecution) bool {
	return execution.promptGeneration > 0 &&
		execution.promptCompletionGeneration != execution.promptGeneration &&
		execution.dispatchedPromptGeneration != execution.promptGeneration &&
		!execution.dispatchedPromptPending.Load()
}

func (m *Manager) settleScheduledTerminalLocked(
	execution *AgentExecution, event *agentctl.AgentEvent, attemptID, id, reason string,
	uncertain, pendingPrompt bool,
) (scheduledTerminalPublication, error) {
	var publication scheduledTerminalPublication
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		if current != execution || current.scheduledTurnID != "" {
			return
		}
		if !pendingPrompt {
			if current.Status == v1.AgentStatusReady {
				publication.publishRunning = true
				publication.running = newAgentEventPayloadWithTurnID(current, event.TurnID)
				publication.running.AttemptID = attemptID
				publication.running.PromptGeneration = 0
			}
			current.Status = v1.AgentStatusReady
			publication.statusUpdated = true
		}
		publication.ready = newAgentEventPayloadWithTurnID(current, event.TurnID)
		publication.ready.AttemptID = attemptID
		publication.ready.PromptGeneration = 0
		copyDeliveryTerminalIdentity(&publication.ready, event, current)
		publication.ready.ScheduledTurnCompletion = true
		publication.ready.ScheduledTurnID = id
		publication.ready.ScheduledTurnError = scheduledTurnErrorMessage(event)
		publication.ready.ScheduledTurnReason = reason
		publication.ready.ScheduledTurnUncertain = uncertain
	})
	return publication, err
}

func (m *Manager) publishScheduledTerminal(
	execution *AgentExecution, event agentctl.AgentEvent, attemptID string,
	publication scheduledTerminalPublication,
) {
	if publication.statusUpdated {
		m.persistExecutorRunning(context.Background(), execution)
	}
	if publication.publishRunning {
		m.publishScheduledAgentEvent(events.AgentRunning, publication.running)
	}
	m.publishScheduledAgentEvent(events.AgentReady, publication.ready)
	m.requestBackgroundSessionMCPReconfiguration(context.Background(), execution.SessionID)
	m.eventPublisher.publishAgentStreamEventWithAttempt(execution, event, attemptID)
}

func (m *Manager) publishScheduledAgentEvent(eventType string, payload AgentEventPayload) {
	if err := m.eventPublisher.publishAgentEventPayload(context.Background(), eventType, payload); err != nil {
		m.logger.Warn("failed to publish scheduled turn event",
			zap.String("event_type", eventType),
			zap.String("execution_id", payload.AgentExecutionID),
			zap.Error(err))
	}
}

func (m *Manager) handleScheduledOwnedEvent(
	execution *AgentExecution, event *agentctl.AgentEvent, attemptID string,
) bool {
	if event.Type == streams.EventTypeComplete {
		m.handleScheduledTurnComplete(execution, *event, attemptID)
		return true
	}
	return !m.admitScheduledTurnEvent(execution, event)
}

// isNativeAsyncIdleCompletion identifies the live idle terminal emitted when
// an asynchronous native output turn ends, successfully or with an error.
// Recovered terminals and dispatched completions keep the submission-bound
// workflow path. Journal-less legacy terminals carry no delivery stream identity
// and deliberately keep the subscriber/watchdog recovery path instead of
// immediate settlement.
func isNativeAsyncIdleCompletion(event *agentctl.AgentEvent) bool {
	if event == nil || event.Recovered || event.PromptGeneration != 0 ||
		event.DeliverySubmissionID != "" || event.DeliveryStreamID == "" || event.DeliverySequence == 0 {
		return false
	}
	return streams.IsSyntheticAsyncTurnIdle(event.Data)
}

func (m *Manager) claimNumberedPromptCompletion(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
) (promptCompletionClaim, bool) {
	claim := promptCompletionClaim{}
	if deliverySubmissionIdentityMismatch(execution, event.DeliverySubmissionID) {
		m.logger.Debug("ignoring completion for superseded prompt submission",
			zap.String("execution_id", execution.ID),
			zap.String("event_submission_id", event.DeliverySubmissionID),
			zap.String("current_submission_id", currentDeliverySubmissionID(execution)))
		return claim, false
	}

	execution.promptLifecycleMu.Lock()
	claimed := false
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		claim, claimed = claimNumberedPromptCompletionState(current, execution, event, isError)
	})
	if err == nil && claimed {
		if m.turnChangeCaptureHandler != nil && eligibleTurnChangeExecution(execution) && event.TurnID != "" {
			beginTurnChangeCaptureLocked(execution, event.PromptGeneration)
		}
		return claim, true
	}

	execution.promptLifecycleMu.Unlock()
	m.logger.Debug("ignoring completion for superseded prompt generation",
		zap.String("execution_id", execution.ID),
		zap.Uint64("event_prompt_generation", event.PromptGeneration))
	return promptCompletionClaim{}, false
}

func claimNumberedPromptCompletionState(
	current, execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
) (promptCompletionClaim, bool) {
	if current != execution {
		return promptCompletionClaim{}, false
	}
	if event.PromptGeneration == 0 && event.DeliverySubmissionID != "" {
		if current.deliverySubmissionIDSnapshot() != event.DeliverySubmissionID {
			return promptCompletionClaim{}, false
		}
		event.PromptGeneration = current.promptGeneration
	}
	if current.recoveredPromptGenerationPending.CompareAndSwap(true, false) {
		current.promptGeneration = event.PromptGeneration
		if event.TurnID != "" {
			if current.promptTurnIDs == nil {
				current.promptTurnIDs = make(map[uint64]string)
			}
			current.promptTurnIDs[event.PromptGeneration] = event.TurnID
		}
	}
	if current.promptGeneration != event.PromptGeneration ||
		current.promptCompletionGeneration == event.PromptGeneration {
		return promptCompletionClaim{}, false
	}
	current.promptCompletionGeneration = event.PromptGeneration
	claim := promptCompletionClaim{execution: current, locked: true}
	if isError {
		return claim, true
	}
	if current.Status != v1.AgentStatusReady {
		current.firstActivityOnce.Do(func() {
			claim.publishRunning = true
			claim.runningPayload = newAgentEventPayloadWithTurnID(current, event.TurnID)
			claim.runningPayload.AttemptID = event.AttemptID
		})
	}
	current.Status = v1.AgentStatusReady
	claim.readyPayload = newAgentEventPayloadWithTurnID(current, event.TurnID)
	claim.readyPayload.AttemptID = event.AttemptID
	copyDeliveryTerminalIdentity(&claim.readyPayload, event, current)
	if isCurrentConfigurationCompletion(current, event) {
		result := *event.ConfigurationCommandResult
		claim.readyPayload.ConfigurationCommandResult = &result
	}
	claim.readyPayload.ReplyDisposition = validReplyDisposition(event.ReplyDisposition)
	// The Office cause belongs to the launch's first turn. Preserve it on
	// that completion event, then clear it so later user turns on this
	// session cannot inherit stale run causation.
	current.setOfficeRunIDsLocked("", current.TerminalCausingRunID)
	return claim, true
}

func isCurrentConfigurationCompletion(current *AgentExecution, event *agentctl.AgentEvent) bool {
	return !event.Recovered && event.TurnID != "" && event.PromptGeneration != 0 &&
		event.PromptGeneration == current.promptGeneration && event.ConfigurationCommandResult != nil
}

func completeEventResult(event *agentctl.AgentEvent) (bool, string) {
	isError := false
	if event.Data != nil {
		isError, _ = event.Data["is_error"].(bool)
	}
	if isError {
		return true, toolStatusError
	}
	if event.Data != nil {
		if stopReason, ok := event.Data["stop_reason"].(string); ok && stopReason != "" {
			return false, stopReason
		}
	}
	return false, "end_turn"
}

func failedTerminalPromptUsage(event agentctl.AgentEvent) (agentctl.AgentEvent, bool) {
	if event.Usage == nil {
		return agentctl.AgentEvent{}, false
	}
	isError := event.Type == streams.EventTypeError
	if event.Type == streams.EventTypeComplete {
		isError, _ = completeEventResult(&event)
	}
	if !isError {
		return agentctl.AgentEvent{}, false
	}
	return agentctl.AgentEvent{
		Type:             streams.EventTypePromptUsage,
		SessionID:        event.SessionID,
		PromptGeneration: event.PromptGeneration,
		TurnID:           event.TurnID,
		AttemptID:        event.AttemptID,
		CurrentModelID:   event.CurrentModelID,
		Usage:            event.Usage,
	}, true
}

func (m *Manager) publishFailedTerminalUsage(
	execution *AgentExecution,
	event agentctl.AgentEvent,
) error {
	usageEvent, ok := failedTerminalPromptUsage(event)
	if !ok || usageEvent.TurnID == "" {
		return nil
	}
	if m.eventPublisher == nil {
		return fmt.Errorf("publish failed terminal usage: event publisher is unavailable")
	}
	return m.eventPublisher.PublishAgentStreamEvent(execution, usageEvent)
}

func (m *Manager) finishPromptCompletion(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
	claim promptCompletionClaim,
	failureEvidence *PromptAttemptEvidence,
) {
	if claim.locked && event.PromptGeneration != 0 && isError {
		setProviderError(execution, event.ProviderError)
		if payload, retained := m.retainPromptFailureRuntime(execution, event, failureEvidence); retained {
			finishTurnChangeCaptureLocked(execution, event.PromptGeneration)
			// Keep the prompt generation fenced through durable owner settlement,
			// but do not hold the lifecycle lock across publication: explicit
			// cancellation reads this generation while it owns the session guard.
			m.persistExecutorRunning(context.Background(), execution)
			execution.promptLifecycleMu.Unlock()
			publishErr := m.eventPublisher.publishAgentEventPayload(context.Background(), events.AgentTurnFailed, payload)
			execution.promptLifecycleMu.Lock()
			ownsSettlement := execution.promptSettlementGeneration == event.PromptGeneration &&
				execution.promptGeneration == event.PromptGeneration
			var terminalPublication *promptErrorCompletionPublication
			if publishErr != nil {
				// A failed publication has no durable owner. Fall back to the
				// established terminal path so the caller does not mistake an
				// unsettled turn for a retained, acknowledged failure.
				event.PromptFailureDisposition = ""
				if ownsSettlement {
					var terminalErr error
					terminalPublication, terminalErr = m.preparePromptErrorCompletion(execution, event, failureEvidence)
					if terminalErr != nil {
						m.logger.Error("failed to apply terminal fallback after turn-failure publication error",
							zap.String("execution_id", execution.ID), zap.Error(terminalErr))
					} else if terminalPublication != nil {
						execution.promptSettlementGeneration = 0
						execution.promptSettlementAcknowledgedGeneration = 0
						execution.promptSettlementWaiterReleasedGeneration = 0
					}
				}
			}
			handleCompleteEventSignalLeased(execution, event, isError)
			if ownsSettlement {
				if terminalPublication == nil {
					execution.promptSettlementWaiterReleasedGeneration = event.PromptGeneration
					if execution.promptSettlementAcknowledgedGeneration == event.PromptGeneration {
						execution.promptSettlementGeneration = 0
						execution.promptSettlementAcknowledgedGeneration = 0
						execution.promptSettlementWaiterReleasedGeneration = 0
					}
				}
				execution.dispatchedPromptPending.Store(false)
			}
			execution.promptLifecycleMu.Unlock()
			if terminalPublication != nil {
				m.finishPromptErrorCompletion(terminalPublication)
			}
			return
		}
		m.finishTurnChangeCapture(execution, event, isError, toolStatusError)
		publication, err := m.preparePromptErrorCompletion(execution, event, failureEvidence)
		if err != nil {
			m.logger.Error("failed to mark execution as failed after error completion",
				zap.String("execution_id", execution.ID),
				zap.Error(err))
		}

		// Publish the terminal state before waking a waiter or releasing the
		// dispatch barrier. Admission must observe FAILED/STOPPED after this
		// generation's completion signal.
		handleCompleteEventSignalLeased(execution, event, isError)
		execution.dispatchedPromptPending.Store(false)
		execution.promptLifecycleMu.Unlock()
		if publication != nil {
			m.finishPromptErrorCompletion(publication)
		}
		return
	}

	m.startTurnChangeCapture(execution, event, isError, completeEventStopReason(event))
	handleCompleteEventSignalLeased(execution, event, isError)
	if claim.locked && event.PromptGeneration != 0 {
		// Finalization and signal delivery are complete, so a later prompt can
		// pass the dispatch barrier after this lifecycle lease ends.
		execution.dispatchedPromptPending.Store(false)
	}
	if !claim.locked || isError {
		if isError {
			setProviderError(execution, event.ProviderError)
		}
		m.handleCompleteEventMarkState(execution, event, isError, failureEvidence)
		if claim.locked {
			execution.promptLifecycleMu.Unlock()
		}
		return
	}

	m.persistExecutorRunning(context.Background(), claim.execution)
	execution.promptLifecycleMu.Unlock()
	if claim.publishRunning {
		m.eventPublisher.publishAgentEventPayload(context.Background(), events.AgentRunning, claim.runningPayload)
	}
	m.eventPublisher.publishAgentEventPayload(context.Background(), events.AgentReady, claim.readyPayload)
	// A session MCP selection may have arrived while this turn was active. The
	// completion path transitions to Ready directly instead of going through
	// MarkReady, so explicitly retry any deferred idle-session reconfiguration.
	m.requestBackgroundSessionMCPReconfiguration(context.Background(), claim.execution.SessionID)
}

func completeEventStopReason(event *agentctl.AgentEvent) string {
	if event == nil {
		return "end_turn"
	}
	_, reason := completeEventResult(event)
	return reason
}

const claudeACPAgentID = "claude-acp"
const codexACPAgentID = "codex-acp"
const openCodeACPAgentID = "opencode-acp"

func (m *Manager) retainPromptFailureRuntime(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	failureEvidence *PromptAttemptEvidence,
) (AgentEventPayload, bool) {
	if !validRetainedPromptFailureEvent(event) || m.IsShuttingDown() ||
		!retainedPromptFailureExecutionEligible(execution) {
		return AgentEventPayload{}, false
	}

	var payload AgentEventPayload
	retained := false
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		if !retainedPromptFailureExecutionMatches(current, execution, event.PromptGeneration) {
			return
		}

		current.Status = v1.AgentStatusReady
		current.ErrorMessage = ""
		current.promptSettlementGeneration = event.PromptGeneration
		payload = newAgentEventPayloadWithTurnIDAndEvidence(current, event.TurnID, failureEvidence)
		copyDeliveryTerminalIdentity(&payload, event, current)
		payload.ErrorMessage = extractErrorMessage(event)
		payload.PromptFailureDisposition = event.PromptFailureDisposition
		if event.AttemptID != "" {
			payload.AttemptID = event.AttemptID
		}
		retained = true
	})
	if err != nil || !retained {
		return AgentEventPayload{}, false
	}
	return payload, true
}

func validRetainedPromptFailureEvent(event *agentctl.AgentEvent) bool {
	return event != nil && event.PromptGeneration != 0 &&
		event.PromptFailureDisposition == streams.PromptFailureDispositionRetainRuntime &&
		event.PromptFailureDisposition.Valid()
}

func retainedPromptFailureExecutionEligible(execution *AgentExecution) bool {
	if execution == nil {
		return false
	}
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		return false
	}
	defer release()
	return execution.isSessionInitialized() && client.HasAgentStream() &&
		execution.TaskScope == TaskLaunchScopeTask &&
		!execution.IsPassthrough && execution.TaskID != "" && execution.SessionID != "" &&
		execution.AgentProfileID != "" && retainedTurnTaskOwnerMatches(execution)
}

func retainedPromptFailureExecutionMatches(
	current, expected *AgentExecution,
	promptGeneration uint64,
) bool {
	if current == nil || current != expected || current.Status != v1.AgentStatusRunning ||
		current.promptGeneration != promptGeneration || current.promptCompletionGeneration != promptGeneration {
		return false
	}
	return retainedPromptFailureOwnerMatches(current, expected)
}

func retainedPromptFailureOwnerMatches(current, expected *AgentExecution) bool {
	return current != nil && expected != nil && retainedTurnTaskOwnerMatches(current) &&
		current.TaskScope == TaskLaunchScopeTask && current.TaskID == expected.TaskID &&
		current.SessionID == expected.SessionID && current.AgentProfileID != "" &&
		!current.IsPassthrough && current.ExitCode == nil && current.FinishedAt == nil
}

func retainedTurnTaskOwnerMatches(execution *AgentExecution) bool {
	if execution == nil || executionOwnerKind(execution) != ExecutionOwnerTask ||
		execution.Owner.Kind == ExecutionOwnerRun ||
		(execution.Owner.Kind != "" && execution.Owner.Kind != ExecutionOwnerTask) {
		return false
	}
	return (execution.Owner.TaskID == "" || execution.Owner.TaskID == execution.TaskID) &&
		(execution.Owner.SessionID == "" || execution.Owner.SessionID == execution.SessionID)
}

func setProviderError(execution *AgentExecution, providerError *streams.ProviderError) {
	if execution == nil || providerError == nil || !providerError.Valid() {
		return
	}
	copy := *providerError
	if providerError.ResetAt != nil {
		resetAt := *providerError.ResetAt
		copy.ResetAt = &resetAt
	}
	execution.ProviderError = &copy
}

// handleCompleteEvent handles a "complete" agent event: flushes buffers, marks state, and signals SendPrompt.
func (m *Manager) handleCompleteEvent(execution *AgentExecution, event *agentctl.AgentEvent) bool {
	startupGeneration := execution.startupAttemptSnapshot()
	handled := false
	accepted := execution.withStartupAttempt(startupGeneration, func(attemptID string) {
		event.AttemptID = attemptID
		handled = m.handleCompleteEventLeased(execution, event)
	})
	return accepted && handled
}

// handleCompleteEventLeased processes a completion while its startup callback
// lease is held by the event dispatcher. Direct test and legacy callers use
// handleCompleteEvent, which acquires that lease before entering here.
func (m *Manager) handleCompleteEventLeased(execution *AgentExecution, event *agentctl.AgentEvent) bool {
	return m.handleCompleteEventLeasedWithInitialPromptReservation(execution, event, 0)
}

func (m *Manager) handleCompleteEventLeasedWithInitialPromptReservation(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	initialPromptReservation uint64,
) bool {
	if event.TurnID == "" {
		// Snapshot before publishing AgentReady. A queued successor may bind a
		// new turn while the complete stream frame is still crossing the bus.
		event.TurnID = execution.promptTurnIDForEvent(*event)
	}
	isError, stopReason := completeEventResult(event)
	if isError && isUninitializedStartupFailure(execution, event) {
		// The startup owner is waiting for this failed process to classify its
		// stderr. Do not release startup activity or signal prompt completion;
		// the closed child stream will return the ACP request error to that owner.
		m.logger.Debug("deferring uninitialized startup error event to startup owner",
			zap.String("execution_id", execution.ID))
		return true
	}
	claim, claimed := m.claimPromptCompletionWithInitialPromptReservation(
		execution, event, isError, initialPromptReservation,
	)
	if !claimed {
		return false
	}
	if isError && event.Usage != nil && event.TurnID != "" {
		if claim.locked && event.PromptGeneration != 0 {
			// Stream publication can synchronously enter the orchestrator, which
			// may be waiting for this lock while holding the session cancel guard.
			execution.promptLifecycleMu.Unlock()
		}
		publishErr := m.eventPublisher.PublishAgentStreamEvent(execution, agentctl.AgentEvent{
			Type:             streams.EventTypePromptUsage,
			SessionID:        event.SessionID,
			PromptGeneration: event.PromptGeneration,
			TurnID:           event.TurnID,
			AttemptID:        event.AttemptID,
			CurrentModelID:   event.CurrentModelID,
			Usage:            event.Usage,
		})
		if claim.locked && event.PromptGeneration != 0 {
			execution.promptLifecycleMu.Lock()
		}
		if publishErr != nil {
			m.logger.Warn("failed to publish usage for failed prompt",
				zap.String("execution_id", execution.ID),
				zap.String("turn_id", event.TurnID),
				zap.Error(publishErr))
		}
	}
	if event.DeliverySubmissionID != "" {
		execution.clearDeliverySubmissionID(event.DeliverySubmissionID)
		clearInitialDeliverySubmissionID(execution, event.DeliverySubmissionID)
	}
	failureEvidence := promptAttemptFailureEvidence(execution, event, isError)
	m.finishExecutionWorkspaceActivity(execution, "turn_complete")

	if event.Recovered {
		execution.markRecoveredAgentActivity(event.RecoveredActivityAt)
	} else {
		execution.markAgentActivity()
	}

	// Check buffer content BEFORE any processing
	execution.messageMu.Lock()
	bufferContentBeforeFlush := execution.messageBuffer.String()
	currentMsgID := execution.currentMessageID
	execution.messageMu.Unlock()

	bufferPreview := bufferContentBeforeFlush
	if len(bufferPreview) > 100 {
		bufferPreview = bufferPreview[:100] + "..."
	}

	// Create a turn_end span on the session trace
	_, turnSpan := tracing.TraceTurnEnd(execution.SessionTraceContext(), execution.ID, execution.SessionID)
	turnSpan.SetAttributes(
		attribute.String("stop_reason", stopReason),
		attribute.Bool("is_error", isError),
	)
	turnSpan.End()

	m.logger.Info("agent turn complete",
		zap.String("execution_id", execution.ID),
		zap.String("operation_id", event.OperationID),
		zap.String("session_id", event.SessionID),
		zap.String("current_msg_id", currentMsgID),
		zap.Int("buffer_length", len(bufferContentBeforeFlush)),
		zap.String("buffer_preview", bufferPreview),
		zap.Bool("is_error", isError))

	// Flush the message buffer to publish any remaining content as a streaming message.
	// event.PromptGeneration is already the validated active generation from
	// claimPromptCompletion (or 0 when unclaimed): reuse it here rather than
	// calling execution.promptGenerationSnapshot(), which would deadlock
	// against the promptLifecycleMu this function already holds when claimed.
	flushedText := m.flushMessageBuffer(execution, event.PromptGeneration, event.AttemptID)
	execution.messageMu.Lock()
	execution.clearProtocolMessageCorrelationLocked()
	execution.commitResponseAttemptLocked()
	execution.messageMu.Unlock()
	if flushedText != "" {
		event.Text = flushedText
	}
	m.flushAssistantHistory(execution)

	m.logger.Info("complete event processed",
		zap.String("execution_id", execution.ID),
		zap.String("operation_id", event.OperationID))

	// Signal promptDoneCh BEFORE publishing agent.ready via MarkReady.
	// MarkReady publishes agent.ready synchronously, which triggers handleAgentReady
	// in the orchestrator. If handleAgentReady launches a follow-up prompt (queued
	// message), the new SendPrompt drains promptDoneCh. If we signal AFTER MarkReady,
	// the drain races with the first SendPrompt's receive and can steal the signal,
	// leaving the first SendPrompt hung and the second prompt's completion event
	// never reaching the event bus.
	// Record turn-end evidence first: publication runs subscribers synchronously,
	// and one may be waiting for a cancellation that needs this evidence.
	m.recordProviderTurnEndEvidence(execution, *event)
	m.finishPromptCompletion(execution, event, isError, claim, failureEvidence)
	return true
}

func promptAttemptFailureEvidence(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	isError bool,
) *PromptAttemptEvidence {
	if !isError {
		return nil
	}
	evidence := execution.promptAttemptEvidenceSnapshot()
	if event.ContinuationSafety != nil && event.ContinuationSafety.PromptGeneration == event.PromptGeneration {
		snapshot := *event.ContinuationSafety
		evidence.ContinuationSafety = &snapshot
	}
	if event.PromptGeneration != 0 && event.CapacityContinuation != nil &&
		event.CapacityContinuation.PromptGeneration == event.PromptGeneration {
		snapshot := *event.CapacityContinuation
		evidence.CapacityContinuation = &snapshot
	}
	return &evidence
}

// handleToolCallEvent processes the "tool_call" agent event: flushes the message buffer
// and stores the tool call in session history.
// Returns the (possibly updated) event.
//
// Subagent-internal tool calls (ParentToolCallID set) stream on the same session
// concurrently with the parent agent's own text, so they must NOT flush the
// buffer — flushing would split the parent's in-flight streaming message into
// separate DB rows mid-sentence, breaking markdown that spans the boundary.
func (m *Manager) handleToolCallEvent(execution *AgentExecution, event agentctl.AgentEvent, promptGeneration uint64) agentctl.AgentEvent {
	if event.ParentToolCallID == "" {
		execution.setActiveTool(activeTopLevelTool{
			ToolCallID: event.ToolCallID,
			Name:       event.ToolName,
			Title:      event.ToolTitle,
			Status:     event.ToolStatus,
		})
		// flushMessageBuffer publishes any remaining buffered content through
		// the streaming path itself and always returns "".
		m.flushMessageBuffer(execution, promptGeneration, event.AttemptID)
		execution.messageMu.Lock()
		execution.commitResponseAttemptLocked()
		execution.messageMu.Unlock()
	}
	m.flushAssistantHistory(execution)
	if m.historyManager != nil && execution.historyEnabled && execution.SessionID != "" {
		if err := m.historyManager.AppendToolCall(execution.SessionID, event); err != nil {
			m.logger.Warn("failed to store tool call to history", zap.Error(err))
		}
	}
	m.logger.Debug("tool call started",
		zap.String("execution_id", execution.ID),
		zap.String("tool_call_id", event.ToolCallID),
		zap.String("tool_name", event.ToolName))
	return event
}

// handleToolUpdateEvent stores completed tool results in session history.
func (m *Manager) handleToolUpdateEvent(execution *AgentExecution, event agentctl.AgentEvent) {
	if event.SettledToolUpdate {
		return
	}
	if event.ParentToolCallID == "" && isTerminalToolUpdate(event) {
		m.flushStreamCoalescer(execution)
		execution.clearActiveTool(event.ToolCallID)
	}
	if m.historyManager != nil && execution.historyEnabled && execution.SessionID != "" && event.ToolStatus == toolStatusComplete {
		m.flushAssistantHistory(execution)
		if err := m.historyManager.AppendToolResult(execution.SessionID, event); err != nil {
			m.logger.Warn("failed to store tool result to history", zap.Error(err))
		}
	}
}

// handleErrorEvent processes a raw "error" as an error completion so generation
// ownership remains held across validation, buffer flushing, and state mutation.
// The raw error event is not published to the frontend stream; the agent failure
// path (handleAgentFailed) sets session FAILED with the error message.
func (m *Manager) handleErrorEvent(execution *AgentExecution, event agentctl.AgentEvent) bool {
	return m.handleErrorEventWithInitialPromptReservation(execution, event, 0)
}

func (m *Manager) handleErrorEventWithInitialPromptReservation(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	initialPromptReservation uint64,
) bool {
	data := make(map[string]any, len(event.Data)+1)
	for key, value := range event.Data {
		data[key] = value
	}
	data["is_error"] = true
	event.Data = data
	return m.handleCompleteEventLeasedWithInitialPromptReservation(
		execution, &event, initialPromptReservation,
	)
}

// handleContextWindowEvent processes the "context_window" agent event: logs and publishes it.
// Returns true because no further stream publishing is needed.
func (m *Manager) handleContextWindowEvent(execution *AgentExecution, event agentctl.AgentEvent) {
	m.logger.Debug("context window update received",
		zap.String("execution_id", execution.ID),
		zap.Int64("size", event.ContextWindowSize),
		zap.Int64("used", event.ContextWindowUsed),
		zap.Float64("efficiency", event.ContextEfficiency))
	if event.ContextWindowPlugin {
		m.eventPublisher.PublishPluginContextWindow(
			execution,
			event.ContextWindowSize,
			event.ContextWindowUsed,
			event.ContextWindowRemaining,
			event.ContextEfficiency,
		)
		return
	}
	if event.ContextWindowState != "" {
		m.eventPublisher.PublishContextWindowWithState(
			execution,
			event.ContextWindowSize,
			event.ContextWindowUsed,
			event.ContextWindowRemaining,
			event.ContextEfficiency,
			event.ContextWindowState,
		)
		return
	}
	m.eventPublisher.PublishContextWindow(
		execution,
		event.ContextWindowSize,
		event.ContextWindowUsed,
		event.ContextWindowRemaining,
		event.ContextEfficiency,
	)
}

// handleAvailableCommandsEvent processes the "available_commands" agent event.
func (m *Manager) handleAvailableCommandsEvent(execution *AgentExecution, event agentctl.AgentEvent) {
	if len(event.AvailableCommands) == 0 {
		return
	}
	execution.SetAvailableCommands(event.AvailableCommands)
	m.logger.Debug("stored available commands",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.Int("command_count", len(event.AvailableCommands)))
	m.eventPublisher.PublishAvailableCommands(execution, event.AvailableCommands)
}

// turnContentEventTypes is the set of agent event types that can represent
// turn activity. Boot/metadata events
// (agent_capabilities, available_commands, session_mode/models/status,
// context_window, etc.) can arrive *after* MarkBootReady has put the
// execution into Ready (e.g. claude-agent-acp emits available_commands
// asynchronously ~50ms after session/new, well after dispatchInitialPrompt
// has fired MarkBootReady for a no-prompt task) and are not turn activity.
// Terminal events (complete/error) are excluded too —
// they own their own status transitions via handleCompleteEvent and a
// dedicated empty-turn fallback in handleCompleteEventMarkState.
var turnContentEventTypes = map[string]struct{}{
	"message_chunk":      {},
	agentEventReasoning:  {},
	"tool_call":          {},
	"tool_update":        {},
	"plan":               {},
	"agent_plan":         {},
	"permission_request": {},
}

// startsMainAgentTurn allows READY to reopen only for main-agent turn activity.
func startsMainAgentTurn(event agentctl.AgentEvent) bool {
	if event.ParentToolCallID != "" || event.ProviderDiagnosticCandidate {
		return false
	}
	switch event.Type {
	case streams.EventTypeMessageChunk, agentEventReasoning, streams.EventTypeToolCall,
		streams.EventTypePlan, streams.EventTypeAgentPlan:
		return true
	case streams.EventTypePermissionRequest:
		return !event.PermissionBackground && event.PermissionParentToolCallID == ""
	case streams.EventTypeToolUpdate:
		return startsMainAgentToolUpdate(event)
	default:
		return false
	}
}

func startsMainAgentToolUpdate(event agentctl.AgentEvent) bool {
	if isTerminalToolUpdate(event) || isStatuslessToolUpdate(event) {
		return false
	}
	payload := event.NormalizedPayload
	return payload == nil || (!payload.IsActiveBackgroundWork() && payload.Kind() != streams.ToolKindSubagentTask)
}

func isTerminalToolUpdate(event agentctl.AgentEvent) bool {
	if event.Type != "tool_update" {
		return false
	}
	switch event.ToolStatus {
	case toolStatusComplete, "completed", "success", toolStatusError, toolStatusFailed, "cancelled":
		return true
	default:
		return false
	}
}

// isStatuslessToolUpdate reports a tool_update whose ACP wire status was
// missing. The adapter synthesizes in_progress for an update with a title,
// input, content, or recognized shell output, so real progress still reaches
// the finalizer. The lifecycle boundary must use the same evidence as the
// finalizer, which ignores ToolStatusMissing updates: an empty or missing
// status may not start a turn the finalizer will never close.
func isStatuslessToolUpdate(event agentctl.AgentEvent) bool {
	return event.Type == "tool_update" &&
		(event.ToolStatus == "" || event.ToolStatusMissing)
}

// recordActivity updates the last-activity timestamp and, on the very first
// event from an execution, publishes AgentRunning to transition STARTING → RUNNING.
//
// Wakeup-driven turns also flip Ready → Running here. The adapter's wakeup
// scheduler fires synthetic prompts directly via Adapter.Prompt, bypassing
// SessionManager.SendPrompt — so nothing on the lifecycle side flips the
// execution back to Running for those turns. Without that flip, MarkReady's
// duplicate-suppression guard (manager_interaction.go:896 — early-returns
// when execution.Status is already Ready) silently drops the wakeup turn's
// AgentReady event, the orchestrator never calls completeTurnForSession,
// and workflow on_turn_complete + queued-message dispatch silently break.
//
// The flip is gated on main-agent turn content so background activity and
// post-boot metadata cannot re-arm a READY execution as Running.
func (m *Manager) recordActivity(execution *AgentExecution, event agentctl.AgentEvent) {
	if event.SettledToolUpdate {
		return
	}
	promptLifecycleLocked := false
	unlockPromptLifecycle := func() {
		if promptLifecycleLocked {
			execution.promptLifecycleMu.Unlock()
			promptLifecycleLocked = false
		}
	}
	if event.PromptGeneration != 0 {
		// A retained event can arrive after its prompt has completed. Keep it
		// from reviving the execution or refreshing its activity timestamp.
		execution.promptLifecycleMu.Lock()
		promptLifecycleLocked = true
		if execution.promptGeneration != event.PromptGeneration ||
			execution.promptCompletionGeneration == event.PromptGeneration {
			unlockPromptLifecycle()
			return
		}
	}
	payload := m.recordActivityState(execution, event)
	unlockPromptLifecycle()
	if payload != nil {
		_ = m.eventPublisher.publishAgentEventPayload(context.Background(), events.AgentRunning, *payload)
	}
}

func (m *Manager) recordActivityState(execution *AgentExecution, event agentctl.AgentEvent) *AgentEventPayload {
	_, isTurnContent := turnContentEventTypes[event.Type]
	isProviderDiagnostic := event.Type == "message_chunk" && event.ProviderDiagnosticCandidate
	if isTurnContent {
		execution.lastActivityAtMu.Lock()
		if event.Recovered {
			execution.setRecoveredActivityAtLocked(event.RecoveredActivityAt)
		} else {
			execution.lastActivityAt = time.Now()
			execution.lastLiveActivityAt = execution.lastActivityAt
		}
		if isProviderDiagnostic {
			execution.providerDiagnosticCandidate = true
			if text := streams.SanitizeProviderMessage(event.Text); text != "" && execution.providerDiagnosticText == "" {
				execution.providerDiagnosticText = text
			}
		} else {
			execution.agentEventSincePrompt = true
			execution.promptActivityEpoch++
		}
		execution.lastActivityAtMu.Unlock()
	}
	// Snapshot status and event fields together. Ready executions ignore delayed
	// metadata, while fresh turn content can resume a wakeup-driven execution.
	ready, payload := m.captureRunningActivity(execution, true)
	if ready && m.executionStore != nil && startsMainAgentTurn(event) {
		payload = m.resumeRunningActivity(execution, event.Type)
	}
	return payload
}

// captureRunningActivity reads status and event fields from the same store snapshot.
func (m *Manager) captureRunningActivity(execution *AgentExecution, firstOnly bool) (bool, *AgentEventPayload) {
	var ready bool
	var payload *AgentEventPayload
	capture := func(current *AgentExecution) {
		if current.Status == v1.AgentStatusReady {
			ready = true
			return
		}
		if firstOnly {
			current.firstActivityOnce.Do(func() {
				event := newAgentEventPayloadPromptLocked(current)
				payload = &event
			})
		} else if current.Status == v1.AgentStatusRunning {
			event := newAgentEventPayloadPromptLocked(current)
			payload = &event
		}
	}
	if m.executionStore == nil {
		capture(execution)
		return ready, payload
	}
	_ = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		if current != execution {
			return
		}
		capture(current)
	})
	return ready, payload
}

func (m *Manager) resumeRunningActivity(execution *AgentExecution, eventType string) *AgentEventPayload {
	if err := m.UpdateStatus(execution.ID, v1.AgentStatusRunning); err != nil {
		m.logger.Warn("failed to persist wakeup-driven running status",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
		return nil
	}
	m.logger.Info("wakeup-driven turn detected; flipping execution back to Running",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.String("trigger_event_type", eventType))
	_, payload := m.captureRunningActivity(execution, false)
	return payload
}

func (m *Manager) streamDisconnectExecutionIsCurrent(execution *AgentExecution) bool {
	if execution == nil || m.executionStore == nil {
		return false
	}
	current, exists := m.executionStore.Get(execution.ID)
	return exists && current == execution
}

// handleStreamDisconnect handles unexpected updates stream disconnections.
// It proactively updates execution status and publishes an error event so the
// orchestrator can transition the session state without waiting for a future prompt.
func (m *Manager) handleStreamDisconnect(
	execution *AgentExecution,
	err error,
	promptGeneration uint64,
) {
	m.handleStreamDisconnectWithAttempt(execution, err, promptGeneration, "", nil)
}

func (m *Manager) streamDisconnectIdleExecution(execution *AgentExecution, promptGeneration uint64) bool {
	if execution == nil || currentDeliverySubmissionID(execution) != "" {
		return false
	}
	idle := false
	err := m.executionStore.WithPromptLifecycleLock(execution.ID, func(current *AgentExecution) {
		if current != execution || current.Status != v1.AgentStatusReady {
			return
		}
		if promptGeneration != 0 &&
			(current.promptCompletionGeneration != promptGeneration || current.promptSettlementGeneration != 0) {
			return
		}
		idle = true
	})
	return err == nil && idle
}

func (m *Manager) handleStreamDisconnectWithAttempt(
	execution *AgentExecution,
	err error,
	promptGeneration uint64,
	attemptID string,
	startupGeneration *uint64,
) {
	if execution == nil {
		m.logger.Debug("ignoring stream disconnect without an execution")
		return
	}
	if !m.streamDisconnectExecutionIsCurrent(execution) {
		m.logger.Debug("ignoring stream disconnect from a removed execution",
			zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID))
		return
	}
	if !m.runtimeExecutionCurrent(execution) && !errors.Is(err, agentctl.ErrRuntimeLeaseRetired) {
		m.logger.Debug("ignoring stream disconnect from a retired local runtime generation",
			zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID),
			zap.Uint64("runtime_epoch", execution.runtimeEpoch))
		return
	}
	ignoreRebindDisconnect := func() bool {
		return startupGeneration != nil && execution.recordExpectedWorkspaceRebindDisconnect(*startupGeneration)
	}
	if ignoreRebindDisconnect() {
		m.logger.Debug("ignoring expected workspace rebind stream disconnect",
			zap.String("execution_id", execution.ID),
			zap.Uint64("startup_generation", *startupGeneration))
		return
	}
	disconnectFields := []zap.Field{
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.Uint64("prompt_generation", promptGeneration),
		zap.Error(err),
	}
	// A disconnect during graceful shutdown is expected: StopAllAgents stops the
	// agent process, which drops the agentctl WebSocket. Logging it at WARN turns
	// routine teardown into noise, so downgrade to DEBUG while shutting down. The
	// failed-status/error-event handling below is unchanged either way.
	if m.IsShuttingDown() {
		m.logger.Debug("agent updates stream disconnected during shutdown", disconnectFields...)
	} else {
		m.logger.Warn("agent updates stream disconnected", disconnectFields...)
	}
	if errors.Is(err, errStreamTransportRetriesExhausted) &&
		m.streamDisconnectIdleExecution(execution, promptGeneration) {
		m.logger.Debug("keeping idle execution available after stream reattach exhaustion", disconnectFields...)
		return
	}
	if promptGeneration == 0 && currentDeliverySubmissionID(execution) != "" {
		m.recordUncertainPromptFailure(execution, promptGeneration, currentDeliverySubmissionID(execution))
		m.publishStreamDisconnectErrorWithAttempt(execution, errors.Join(ErrUncertainPromptDelivery, err), attemptID)
		return
	}

	if promptGeneration != 0 {
		execution.promptLifecycleMu.Lock()
		if ignoreRebindDisconnect() {
			m.logger.Debug("ignoring expected workspace rebind stream disconnect",
				zap.String("execution_id", execution.ID),
				zap.Uint64("startup_generation", *startupGeneration))
			execution.promptLifecycleMu.Unlock()
			return
		}

		var claimed bool
		var cancelEscalation bool
		uncertainSubmissionID := currentDeliverySubmissionID(execution)
		uncertain := uncertainSubmissionID != "" || errors.Is(err, ErrUncertainPromptDelivery)
		statusErr := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			if current != execution || current.promptGeneration != promptGeneration {
				return
			}
			// A delayed transport close cannot replace a settled turn outcome.
			// Unsettled durable submissions still require reconciliation.
			if current.Status == v1.AgentStatusReady &&
				current.promptCompletionGeneration == promptGeneration &&
				current.promptSettlementGeneration == 0 && uncertainSubmissionID == "" &&
				!errors.Is(err, errStreamRecoveryBlocked) {
				return
			}
			if current.cancelEscalatedPromptGeneration.Load() == promptGeneration {
				cancelEscalation = true
				claimed = true
				return
			}
			if current.Status == v1.AgentStatusFailed && current.FailureCode == durableDeliveryUncertainFailureCode {
				return
			}
			if uncertain {
				current.FailureCode = durableDeliveryUncertainFailureCode
				current.FailureDetails = uncertainSubmissionID
			}
			claimed = true
		})
		if statusErr != nil {
			execution.promptLifecycleMu.Unlock()
			if errors.Is(statusErr, ErrExecutionNotFound) {
				m.logger.Debug("ignoring stream disconnect after execution removal",
					zap.String("execution_id", execution.ID))
				return
			}
			m.logger.Warn("failed to persist stream disconnect failed status",
				zap.String("execution_id", execution.ID),
				zap.Error(statusErr))
			return
		}
		if !claimed {
			execution.promptLifecycleMu.Unlock()
			m.logger.Debug("ignoring stream disconnect for superseded prompt generation",
				zap.String("execution_id", execution.ID),
				zap.Uint64("disconnect_prompt_generation", promptGeneration))
			return
		}

		m.flushMessageBuffer(execution, promptGeneration, attemptID)
		m.flushAssistantHistory(execution)
		if cancelEscalation {
			execution.promptLifecycleMu.Unlock()
			m.logger.Debug("preserving execution after expected cancel disconnect",
				zap.String("execution_id", execution.ID),
				zap.Uint64("prompt_generation", promptGeneration))
			return
		}
		if uncertain {
			execution.promptLifecycleMu.Unlock()
			m.publishStreamDisconnectErrorWithAttempt(execution, errors.Join(ErrUncertainPromptDelivery, err), attemptID)
			return
		}
		var terminal *agentctl.AgentEvent
		turnID := execution.promptTurnIDs[promptGeneration]
		if turnID != "" && execution.promptCompletionGeneration != promptGeneration &&
			m.turnChangeCaptureHandler != nil && eligibleTurnChangeExecution(execution) {
			execution.promptCompletionGeneration = promptGeneration
			beginTurnChangeCaptureLocked(execution, promptGeneration)
			terminal = &agentctl.AgentEvent{PromptGeneration: promptGeneration, TurnID: turnID}
		}
		if terminal != nil {
			m.finishTurnChangeCapture(execution, terminal, true, "stream_disconnected")
		}
		execution.promptLifecycleMu.Unlock()
		if completionErr := m.markCompletedWithTurnIDAndAttempt(
			execution.ID,
			1,
			err.Error(),
			execution.promptTurnIDSnapshot(),
			nil,
			attemptID,
		); completionErr != nil {
			m.logger.Warn("failed to publish terminal stream disconnect outcome",
				zap.String("execution_id", execution.ID), zap.Error(completionErr))
		}
		m.publishStreamDisconnectErrorWithAttempt(execution, err, attemptID)
		return
	}
	// The stream callback may race with the caller starting another prompt
	// after promptDoneCh is signaled. Drain the partial assistant transcript
	// here as well as at prompt setup; the shared buffer lock makes either
	// path the single owner and prevents a later reset from dropping it.
	m.flushMessageBuffer(execution, execution.promptGenerationSnapshot(), attemptID)
	m.flushAssistantHistory(execution)

	if statusErr := m.UpdateStatus(execution.ID, v1.AgentStatusFailed); statusErr != nil {
		if errors.Is(statusErr, ErrExecutionNotFound) {
			m.logger.Debug("ignoring stream disconnect after execution removal",
				zap.String("execution_id", execution.ID))
			return
		}
		m.logger.Warn("failed to persist stream disconnect failed status",
			zap.String("execution_id", execution.ID),
			zap.Error(statusErr))
	}

	m.publishStreamDisconnectErrorWithAttempt(execution, err, attemptID)
}

func (m *Manager) handleStreamDisconnectWithStartupGeneration(
	execution *AgentExecution,
	err error,
	promptGeneration uint64,
	startupGeneration uint64,
) {
	if execution == nil {
		m.logger.Debug("ignoring stream disconnect without an execution")
		return
	}
	if !m.streamDisconnectExecutionIsCurrent(execution) {
		m.logger.Debug("ignoring stream disconnect from a removed execution",
			zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID))
		return
	}
	if !m.runtimeExecutionCurrent(execution) && !errors.Is(err, agentctl.ErrRuntimeLeaseRetired) {
		m.logger.Debug("ignoring stream disconnect from a retired local runtime generation",
			zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID),
			zap.Uint64("runtime_epoch", execution.runtimeEpoch))
		return
	}
	var retiredRecoveryIdentity DeliveryReconciliationIdentity
	recordRetiredRecovery := false
	accepted := execution.withStartupAttempt(startupGeneration, func(attemptID string) {
		if execution.recordExpectedWorkspaceRebindDisconnect(startupGeneration) {
			m.logger.Debug("ignoring expected workspace rebind stream disconnect",
				zap.String("execution_id", execution.ID),
				zap.Uint64("startup_generation", startupGeneration))
			return
		}
		uncertainSubmissionID := currentDeliverySubmissionID(execution)
		uncertain := uncertainSubmissionID != "" || errors.Is(err, ErrUncertainPromptDelivery)
		if uncertain {
			m.recordUncertainPromptFailure(execution, promptGeneration, uncertainSubmissionID)
		}
		signalError := "agent stream disconnected: " + err.Error()
		if uncertain {
			signalError = fmt.Sprintf(
				"%s: %s; reconcile submission %q before retrying",
				ErrUncertainPromptDelivery,
				err,
				uncertainSubmissionID,
			)
		}
		if !execution.signalPromptCompletionForStartupGenerationLeased(
			startupGeneration,
			PromptCompletionSignal{
				IsError:          true,
				Uncertain:        uncertain,
				Error:            signalError,
				PromptGeneration: promptGeneration,
			},
		) {
			return
		}
		// A startup stream can disconnect before ACP session initialization. The
		// startup caller owns that failure and may still perform the bounded npm
		// recovery, so do not publish an intermediate failed state here.
		if promptGeneration == 0 && !execution.isSessionInitialized() &&
			!errors.Is(err, agentctl.ErrRuntimeLeaseRetired) {
			m.logger.Debug("ignoring startup stream disconnect before ACP initialization",
				zap.String("execution_id", execution.ID),
				zap.Uint64("startup_generation", startupGeneration),
				zap.Error(err))
			return
		}
		if uncertain && promptGeneration > 0 && execution.DeliveryMode == DurableDeliveryV1 &&
			errors.Is(err, agentctl.ErrRuntimeLeaseRetired) {
			identity, identityErr := captureDeliveryReconciliationIdentity(execution)
			if identityErr == nil && identity.SubmissionID == uncertainSubmissionID &&
				identity.PromptGeneration == promptGeneration && identity.StartupGeneration == startupGeneration {
				retiredRecoveryIdentity = identity
				recordRetiredRecovery = true
			}
		}
		m.handleStreamDisconnectWithAttempt(execution, err, promptGeneration, attemptID, &startupGeneration)
	})
	if !accepted {
		m.logger.Debug("ignoring stale managed-runtime stream disconnect",
			zap.String("execution_id", execution.ID),
			zap.Uint64("stream_startup_generation", startupGeneration),
			zap.Uint64("current_startup_generation", execution.startupAttemptSnapshot()))
		return
	}
	if recordRetiredRecovery {
		m.recordRetiredRuntimeDeliveryRecoveryForIdentity(execution, retiredRecoveryIdentity)
	}
}

func (m *Manager) recordUncertainPromptFailure(
	execution *AgentExecution,
	promptGeneration uint64,
	submissionID string,
) {
	matched := false
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		if current != execution || (promptGeneration != 0 && current.promptGeneration != promptGeneration) {
			return
		}
		if current.FailureCode != "" && current.FailureCode != durableDeliveryUncertainFailureCode &&
			(current.FailureCode != durableDeliveryReconnectingFailureCode || current.FailureDetails != submissionID) {
			return
		}
		current.FailureCode = durableDeliveryUncertainFailureCode
		current.FailureDetails = submissionID
		matched = true
	})
	if err != nil {
		m.logger.Warn("failed to persist uncertain prompt outcome before completion signal",
			zap.String("execution_id", execution.ID), zap.Error(err))
		return
	}
	if !matched {
		m.logger.Debug("ignoring uncertain prompt outcome for superseded prompt generation",
			zap.String("execution_id", execution.ID),
			zap.Uint64("prompt_generation", promptGeneration))
	}
}

func (m *Manager) recordDeliveryReconciliationPhase(
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	phase DeliveryReconciliationPhase,
) {
	m.recordDeliveryReconciliationPhaseWithRuntimeDisposition(execution, identity, phase, false)
}

func (m *Manager) recordDeliveryReconciliationPhaseWithRetiredRuntime(
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	phase DeliveryReconciliationPhase,
) {
	if !m.isRetiredLocalExecution(execution) {
		return
	}
	m.recordDeliveryReconciliationPhaseWithRuntimeDisposition(execution, identity, phase, true)
}

func (m *Manager) recordDeliveryReconciliationPhaseWithRuntimeDisposition(
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	phase DeliveryReconciliationPhase,
	allowRetiredRuntime bool,
) {
	if execution == nil || execution.ID != identity.ExecutionID || identity.SubmissionID == "" {
		return
	}
	code := deliveryReconciliationFailureCode(phase)
	if code == "" && phase != DeliveryReconciliationPhaseRecovered {
		return
	}
	if !allowRetiredRuntime && !m.runtimeExecutionCurrent(execution) {
		return
	}
	execution.startupCallbackMu.RLock()
	execution.promptLifecycleMu.Lock()
	submissionID := currentDeliverySubmissionID(execution)
	matched := false
	err := m.executionStore.WithLock(identity.ExecutionID, func(current *AgentExecution) {
		matched = applyDeliveryReconciliationPhase(current, execution, identity, submissionID, phase, code)
	})
	execution.promptLifecycleMu.Unlock()
	execution.startupCallbackMu.RUnlock()
	if err != nil || !matched {
		m.logger.Debug("delivery reconciliation phase no longer matches the current execution",
			zap.String("execution_id", identity.ExecutionID),
			zap.String("session_id", identity.SessionID),
			zap.String("submission_id", identity.SubmissionID),
			zap.String("phase", string(phase)),
			zap.Error(err))
		return
	}
	m.eventPublisher.PublishAgentctlDeliveryRecovery(context.Background(), execution, identity, phase)
}

func applyDeliveryReconciliationPhase(
	current, expected *AgentExecution,
	identity DeliveryReconciliationIdentity,
	submissionID string,
	phase DeliveryReconciliationPhase,
	code string,
) bool {
	if !matchesDeliveryReconciliationExecution(current, expected, identity, submissionID) {
		return false
	}
	if phase == DeliveryReconciliationPhaseRecovered {
		if current.FailureDetails != "" && current.FailureDetails != identity.SubmissionID {
			return false
		}
		if current.FailureCode != "" && current.FailureCode != durableDeliveryReconnectingFailureCode &&
			current.FailureCode != durableDeliveryUncertainFailureCode {
			return false
		}
		current.FailureCode = ""
		current.FailureDetails = ""
		return true
	}
	if !canUpdateDeliveryReconciliationFailure(current, code, identity.SubmissionID) {
		return false
	}
	current.FailureCode = code
	current.FailureDetails = identity.SubmissionID
	return true
}

func deliveryReconciliationFailureCode(phase DeliveryReconciliationPhase) string {
	switch phase {
	case DeliveryReconciliationPhaseReconnecting:
		return durableDeliveryReconnectingFailureCode
	case DeliveryReconciliationPhaseUncertain:
		return durableDeliveryUncertainFailureCode
	default:
		return ""
	}
}

func matchesDeliveryReconciliationExecution(
	current, expected *AgentExecution,
	identity DeliveryReconciliationIdentity,
	submissionID string,
) bool {
	return current == expected && current.SessionID == identity.SessionID && current.Owner == identity.Owner &&
		current.DeliveryIncarnationID == identity.IncarnationID &&
		current.DeliveryHarnessGeneration == identity.HarnessGeneration && current.DeliveryStreamID == identity.StreamID &&
		submissionID == identity.SubmissionID && current.runtimeEpoch == identity.RuntimeEpoch &&
		current.startupAttemptGeneration == identity.StartupGeneration && current.promptGeneration == identity.PromptGeneration
}

func canUpdateDeliveryReconciliationFailure(
	current *AgentExecution,
	code, submissionID string,
) bool {
	if current.FailureCode == "" {
		return true
	}
	switch current.FailureCode {
	case durableDeliveryReconnectingFailureCode:
		return current.FailureDetails == submissionID
	case durableDeliveryUncertainFailureCode:
		return code == durableDeliveryUncertainFailureCode && current.FailureDetails == submissionID
	default:
		return false
	}
}

func (m *Manager) publishStreamDisconnectErrorWithAttempt(
	execution *AgentExecution,
	err error,
	attemptID string,
) {
	message := "agent stream disconnected: " + err.Error()
	if submissionID := currentDeliverySubmissionID(execution); submissionID != "" || errors.Is(err, ErrUncertainPromptDelivery) {
		message = fmt.Sprintf(
			"%s: agent stream disconnected; reconcile submission %q before retrying",
			ErrUncertainPromptDelivery,
			submissionID,
		)
	}
	m.eventPublisher.PublishAgentctlEvent(
		WithResumeAttemptID(context.Background(), attemptID), events.AgentctlError, execution,
		message,
	)
}

// handlePromptHandoffEvent finalizes lifecycle's shared streaming-buffer and
// completion-wait ownership at the same generation-bearing boundary where the
// ACP adapter made one human successor eligible to inherit prompt ownership.
// It does not mark the execution Ready: foreground/background activity and
// coarse turn completion remain separate orchestrator/provider concerns.
func (m *Manager) handlePromptHandoffEvent(
	execution *AgentExecution,
	event agentctl.AgentEvent,
) {
	handoff, _ := event.Data[streams.AgentEventDataPromptHandoff].(bool)
	if !handoff || event.PromptGeneration == 0 {
		return
	}

	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()

	ownsGeneration := false
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		ownsGeneration = current == execution &&
			current.promptGeneration == event.PromptGeneration
	})
	if err != nil || !ownsGeneration {
		m.logger.Debug("ignoring prompt handoff for superseded generation",
			zap.String("execution_id", execution.ID),
			zap.Uint64("event_prompt_generation", event.PromptGeneration))
		return
	}

	m.flushMessageBuffer(execution, event.PromptGeneration, event.AttemptID)
	execution.messageMu.Lock()
	execution.clearProtocolMessageCorrelationLocked()
	execution.commitResponseAttemptLocked()
	execution.messageMu.Unlock()
	m.flushAssistantHistory(execution)

	execution.signalPromptCompletionForStartupGenerationLeased(
		execution.startupAttemptSnapshot(),
		PromptCompletionSignal{
			StopReason:       streams.EventTypeForegroundIdle,
			PromptGeneration: event.PromptGeneration,
		},
	)
}

// handleAgentEvent processes incoming agent events from the agent
func (m *Manager) handleAgentEvent(execution *AgentExecution, event agentctl.AgentEvent) {
	startupGeneration := execution.startupAttemptSnapshot()
	execution.withStartupAttempt(startupGeneration, func(attemptID string) {
		event.SessionSettingsSourceGeneration = startupGeneration
		m.handleAgentEventWithAttempt(execution, event, attemptID)
	})
}

func (m *Manager) handleAgentEventWithAttempt(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	attemptID string,
) {
	if event.SessionSettingsSourceGeneration == 0 {
		event.SessionSettingsSourceGeneration = execution.startupAttemptSnapshot()
	}
	m.handleAgentEventAtContextResetBoundary(execution, event, true, attemptID)
}

// handleAgentEventAfterContextReset replays accepted reset events after the
// lifecycle manager commits the replacement session while the exclusive reset
// lease is held. The event has already crossed the reset boundary and must not
// be buffered again.
func (m *Manager) handleAgentEventAfterContextReset(execution *AgentExecution, event agentctl.AgentEvent) {
	startupGeneration := execution.startupAttemptSnapshot()
	execution.withStartupAttempt(startupGeneration, func(attemptID string) {
		if event.SessionSettingsSourceGeneration == 0 {
			event.SessionSettingsSourceGeneration = startupGeneration
		}
		m.handleAgentEventAtContextResetBoundary(execution, event, false, attemptID)
	})
}

func (m *Manager) handleAgentEventAtContextResetBoundary(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
) {
	if event.SessionSettingsSourceGeneration == 0 {
		event.SessionSettingsSourceGeneration = execution.startupAttemptSnapshot()
	}
	m.handleAgentEventAtContextResetBoundaryInternal(execution, event, enforceResetBoundary, attemptID, false)
}

func (m *Manager) handleAgentEventAtContextResetBoundaryWithIdleSuspensionReplay(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
) {
	if event.SessionSettingsSourceGeneration == 0 {
		event.SessionSettingsSourceGeneration = execution.startupAttemptSnapshot()
	}
	m.handleAgentEventAtContextResetBoundaryInternal(execution, event, enforceResetBoundary, attemptID, true)
}

//nolint:cyclop,funlen // ACP event types share lifecycle bookkeeping before publication.
func (m *Manager) handleAgentEventAtContextResetBoundaryInternal(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
	idleSuspensionReplay bool,
) {
	if !m.runtimeExecutionCurrent(execution) {
		m.logger.Debug("ignoring agent event from a retired local runtime generation",
			zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID),
			zap.String("event_type", event.Type), zap.Uint64("runtime_epoch", execution.runtimeEpoch))
		return
	}
	m.ensureWakeupHoldLoaded(execution)
	if event.Type == streams.EventTypeWakeupHoldBlocked {
		m.handleNativeWakeupHoldBlocked(execution)
		return
	}
	m.observeWakeupHoldWork(execution, event)
	if execution.providerMCPEffectsClosed() && m.executionStore.ActivePromptGeneration(execution.ID) == 0 && (event.Type == streams.EventTypeError || event.Type == streams.EventTypeComplete) {
		return
	}
	event.AttemptID = attemptID
	if !idleSuspensionReplay && execution.bufferIdleSuspensionEvent(idleSuspensionEvent{
		event: event, enforceResetBoundary: enforceResetBoundary, attemptID: attemptID,
	}) {
		m.logger.Debug("buffering agent event during idle suspension",
			zap.String("execution_id", execution.ID),
			zap.String("event_type", event.Type))
		return
	}
	if !idleSuspensionReplay && execution.idleSuspensionAgentStopped.Load() {
		m.logger.Debug("ignoring agent event after idle process stop",
			zap.String("execution_id", execution.ID),
			zap.String("event_type", event.Type))
		return
	}
	// A terminal event that was already applied from a retained turn outcome
	// can be redelivered when the live stream attaches. Drop that exact event
	// instead of applying the completion a second time.
	if execution.isRecoveryDuplicateEvent(&event) {
		m.logger.Debug("dropping live event: already applied via retained turn outcome",
			zap.String("execution_id", execution.ID),
			zap.Int64("control_turn_id", event.ControlTurnID))
		return
	}
	if enforceResetBoundary && execution.bufferOrDropContextResetEvent(event) {
		m.logger.Debug("ignoring agent event at context reset boundary",
			zap.String("execution_id", execution.ID),
			zap.String("event_type", event.Type),
			zap.String("session_id", event.SessionID))
		return
	}
	if m.handleMCPAttachmentEvent(execution, &event, attemptID) {
		return
	}
	if m.handleCodexMCPStartupWarningEvent(execution, &event, attemptID) {
		return
	}
	if m.handleCopilotManagedPluginsWarningEvent(execution, event, attemptID) {
		return
	}
	if streams.CopilotInterruptionNoticeType(event.Data) != "" {
		if event.TurnID == "" && event.PromptGeneration != 0 {
			event.TurnID = execution.promptTurnIDForGeneration(event.PromptGeneration)
		}
		if event.TurnID != "" {
			m.handleCopilotInterruptionNoticeEvent(execution, event, attemptID)
			return
		}
		event.Data = withoutCopilotInterruptionNotice(event.Data)
	}
	blockedWakeup, historyOnlyWakeup := event.WakeupHoldBlocked, event.WakeupHoldHistoryOnly
	if !event.WakeupHoldGuarded {
		blockedWakeup, historyOnlyWakeup = m.guardHeldWakeup(execution, event, enforceResetBoundary, attemptID)
	}
	if blockedWakeup && !historyOnlyWakeup {
		return
	}
	if streams.IsOpencodeScheduledTurnData(event.Data) {
		if m.handleScheduledOwnedEvent(execution, &event, attemptID) {
			return
		}
	} else if event.Type == streams.EventTypeTurnStarted {
		m.noteForegroundTurnStarted(execution)
	}
	event = m.resolveSettledToolUpdate(execution, event)
	m.acceptInitialPromptWorkIfObserved(execution, event, attemptID)
	if event.PromptGeneration == 0 && event.Type != toolStatusComplete && event.Type != toolStatusError && !event.SettledToolUpdate {
		execution.observeGenerationZeroDeliverySequence(event)
	}
	if !event.SettledToolUpdate && (event.PromptGeneration == 0 || (event.Type != toolStatusComplete && event.Type != toolStatusError)) {
		// A replayed report was recorded when it first arrived.
		if !historyOnlyWakeup && event.ReplayPromptGeneration == 0 {
			m.recordActivity(execution, event)
		}
	}

	m.logger.Debug("handleAgentEvent entry",
		zap.String("execution_id", execution.ID),
		zap.String("event_type", event.Type),
		zap.String("operation_id", event.OperationID),
		zap.Int("text_length", len(event.Text)))

	if m.handleAgentEventWithoutPublication(execution, &event) {
		return
	}

	event = m.handleAgentEventState(execution, event)
	if event.Type != streams.EventTypeComplete && event.Type != streams.EventTypeError {
		m.recordProviderTurnEndEvidence(execution, event)
	}
	if shouldDeferStartupSessionModels(execution, event) {
		return
	}
	m.eventPublisher.publishAgentStreamEventWithAttempt(execution, event, attemptID)
}

func (m *Manager) recordProviderTurnEndEvidence(execution *AgentExecution, event agentctl.AgentEvent) {
	if !event.ProviderTurnEndEvidence || event.PromptGeneration != 0 ||
		event.SessionID == "" || event.SessionID != execution.ACPSessionID() {
		return
	}
	switch event.Type {
	case streams.EventTypeComplete, streams.EventTypeError,
		streams.EventTypeForegroundIdle, streams.EventTypeBackgroundComplete:
		execution.providerTurnEndSequence.Add(1)
	}
}

func (m *Manager) acceptInitialPromptWorkIfObserved(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	attemptID string,
) {
	if !isInitialPromptWorkEvidence(event) {
		return
	}
	promptGeneration := event.PromptGeneration
	if promptGeneration == 0 {
		promptGeneration = execution.promptGenerationSnapshot()
	}
	if promptGeneration == 0 {
		return
	}
	execution.acceptInitialPromptWork(
		promptGeneration, event.SessionSettingsSourceGeneration, attemptID,
	)
}

func isInitialPromptWorkEvidence(event agentctl.AgentEvent) bool {
	if event.Recovered || event.SettledToolUpdate || event.ReplayPromptGeneration != 0 ||
		streams.IsOpencodeScheduledTurnData(event.Data) {
		return false
	}
	switch event.Type {
	case streams.EventTypeMessageChunk:
		return initialPromptMessageHasContent(event)
	case streams.EventTypeReasoning:
		return initialPromptReasoningHasContent(event)
	case streams.EventTypeToolCall:
		return initialPromptToolCallHasEffect(event)
	case streams.EventTypeToolUpdate:
		return initialPromptToolUpdateHasEffect(event)
	case streams.EventTypePlan, streams.EventTypeAgentPlan:
		return event.Text != "" || len(event.Data) > 0
	case streams.EventTypePermissionRequest:
		return event.PendingID != "" || event.RequestID != "" || event.PermissionTitle != ""
	default:
		return false
	}
}

func initialPromptMessageHasContent(event agentctl.AgentEvent) bool {
	return event.Role != messageRoleUser && !event.ProviderDiagnosticCandidate &&
		(event.Text != "" || event.ReplaceMessageContent)
}

func initialPromptReasoningHasContent(event agentctl.AgentEvent) bool {
	return !event.ProviderDiagnosticCandidate && (event.ReasoningText != "" || event.ReplaceMessageContent)
}

func initialPromptToolCallHasEffect(event agentctl.AgentEvent) bool {
	return event.ToolCallID != "" || event.ToolName != "" || event.ToolTitle != "" || len(event.ToolCallContents) > 0
}

func initialPromptToolUpdateHasEffect(event agentctl.AgentEvent) bool {
	return !event.ToolStatusMissing && event.ToolCallID != "" && event.ToolStatus != ""
}

func (m *Manager) handleCopilotInterruptionNoticeEvent(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	attemptID string,
) {
	if event.CanonicalProjection {
		m.publishCanonicalStreamingContent(
			execution,
			"message_streaming",
			event.CanonicalMessageID,
			event.Text,
			event.CanonicalMessageAppend,
			false,
			decodeCanonicalConversationReceipt(event.CanonicalConversationReceipt),
			event.ParentToolCallID,
		)
		return
	}
	event.Type = streams.EventTypeCopilotInterruptionNotice
	m.eventPublisher.publishAgentStreamEventWithAttempt(execution, event, attemptID)
}

func shouldDeferStartupSessionModels(execution *AgentExecution, event agentctl.AgentEvent) bool {
	if event.Type != streams.EventTypeSessionModels ||
		event.SessionSettingsPolicy == streams.SessionSettingsPolicyProviderRestored ||
		execution.deliveryStartupSnapshot() == nil {
		return false
	}
	if settled, _ := event.Data["config_options_settled"].(bool); settled {
		return false
	}
	// The stream can deliver a setup snapshot after the execution becomes ready.
	return !execution.isSessionInitialized() ||
		agentEventDataString(event.Data, streams.ConfigOptionsSourceKey) == streams.ConfigOptionsSourceSessionSetup
}

func (m *Manager) handleCodexMCPStartupWarningEvent(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	attemptID string,
) bool {
	if event.Type != streams.EventTypeMCPStartupWarning && !isCodexMCPStartupToolCall(execution, *event) {
		return false
	}

	event.Type = streams.EventTypeMCPStartupWarning
	event.PromptGeneration = 0
	event.DeliverySubmissionID = ""
	event.Text = codexMCPStartupWarningText(*event)
	event.ToolName = ""
	event.ToolTitle = ""
	event.ToolStatus = ""
	event.ToolStatusMissing = false
	event.ToolCallContents = nil
	m.eventPublisher.publishAgentStreamEventWithAttempt(execution, *event, attemptID)
	return true
}

// handleCopilotManagedPluginsWarningEvent routes the verified Copilot
// managed-plugin refresh warning outside turn, activity, and assistant message
// handling. The durable projection already committed the session timestamp;
// this only publishes the event so the backend can announce the first value.
func (m *Manager) handleCopilotManagedPluginsWarningEvent(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	attemptID string,
) bool {
	if event.Type != streams.EventTypeCopilotManagedPluginsWarning {
		return false
	}
	event.PromptGeneration = 0
	event.TurnID = ""
	event.DeliverySubmissionID = ""
	event.ProtocolMessageID = ""
	event.Text = ""
	event.Role = ""
	event.CanonicalMessageID = ""
	event.CanonicalMessageBaseID = ""
	event.CanonicalMessageAppend = false
	event.CanonicalProjection = false
	event.ToolName = ""
	event.ToolTitle = ""
	event.ToolStatus = ""
	event.ToolStatusMissing = false
	event.ToolCallContents = nil
	m.eventPublisher.publishAgentStreamEventWithAttempt(execution, event, attemptID)
	return true
}

func isCodexMCPStartupToolCall(execution *AgentExecution, event agentctl.AgentEvent) bool {
	return execution != nil && event.Type == streams.EventTypeToolCall && acpcompat.IsCodexMCPStartupReport(
		execution.AgentID,
		event.ToolCallID,
		event.ToolTitle,
		event.ToolName,
		event.ToolStatus,
	)
}

func codexMCPStartupWarningText(event agentctl.AgentEvent) string {
	message := strings.TrimSpace(event.Text)
	if message == "" {
		var details []string
		for _, item := range event.ToolCallContents {
			if item.Content != nil && item.Content.Type == "text" {
				details = append(details, item.Content.Text)
			}
		}
		message = strings.Join(details, "\n")
	}
	message = streams.SanitizeProviderMessage(message)
	if message != "" {
		return message
	}
	return streams.SanitizeProviderMessage(event.ToolTitle)
}

func (m *Manager) handleMCPAttachmentEvent(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	attemptID string,
) bool {
	if event.Type != streams.EventTypeMCPAttachment {
		return false
	}
	if event.MCPAttachmentAttempt != nil {
		if event.MCPAttachmentAttempt.ExecutionID != "" && event.MCPAttachmentAttempt.ExecutionID != execution.ID {
			m.logger.Warn("dropping stale MCP attachment attempt",
				zap.String("event_execution_id", event.MCPAttachmentAttempt.ExecutionID),
				zap.String("live_execution_id", execution.ID))
			return true
		}
		attempt := *event.MCPAttachmentAttempt
		attempt.TaskID = execution.TaskID
		attempt.SessionID = execution.SessionID
		attempt.ExecutionID = execution.ID
		attempt.AgentID = execution.AgentID
		attempt.BuiltinPackages = execution.builtinMCPManifestSnapshot()
		event.MCPAttachmentAttempt = &attempt
	}
	// Attachment diagnostics must not count as model activity or alter turn
	// ownership. They flow directly to the orchestrator for persistence.
	m.eventPublisher.publishAgentStreamEventWithAttempt(execution, *event, attemptID)
	return true
}

func withoutCopilotInterruptionNotice(data map[string]any) map[string]any {
	if len(data) <= 1 {
		return nil
	}
	clean := make(map[string]any, len(data)-1)
	for key, value := range data {
		if key != streams.AgentEventDataCopilotInterruptionNotice {
			clean[key] = value
		}
	}
	return clean
}

func (m *Manager) handleAgentEventWithoutPublication(execution *AgentExecution, event *agentctl.AgentEvent) bool {
	switch event.Type {
	case "message_chunk":
		m.handleMessageChunkEvent(execution, *event)
		return true
	case agentEventReasoning:
		m.handleReasoningEvent(execution, *event)
		return true
	case streams.EventTypeResponseAttemptReset:
		return !m.handleResponseAttemptReset(execution, event)
	case toolStatusError:
		m.handleErrorEvent(execution, *event)
		return true
	case toolStatusComplete:
		return !m.handleCompleteEventLeased(execution, event)
	case "permission_request":
		m.logger.Debug("permission request received",
			zap.String("execution_id", execution.ID),
			zap.String("pending_id", event.PendingID),
			zap.String("title", event.PermissionTitle))
		m.eventPublisher.PublishPermissionRequest(execution, *event)
		return true
	case "context_window":
		m.handleContextWindowEvent(execution, *event)
		return true
	case "available_commands":
		m.handleAvailableCommandsEvent(execution, *event)
		return true
	default:
		return false
	}
}

func (m *Manager) handleAgentEventState(execution *AgentExecution, event agentctl.AgentEvent) agentctl.AgentEvent {
	if streams.IsOpencodeScheduledTurnData(event.Data) {
		return event
	}
	switch event.Type {
	case streams.EventTypePromptSuggestion:
		// Bound only to its originating prompt; an unknown origin gets no turn.
		if event.TurnID == "" {
			event.TurnID = execution.promptTurnIDForGeneration(event.PromptGeneration)
		}
	case streams.EventTypeUsageObservation:
		if event.TurnID == "" {
			// A delayed observation without a generation is resolved by its
			// durable provider binding in the orchestrator.
			event.TurnID = execution.promptTurnIDForGeneration(event.PromptGeneration)
		}
	case streams.EventTypeTurnStarted:
		if event.TurnID == "" {
			if event.PromptGeneration != 0 {
				event.TurnID = execution.promptTurnIDForGeneration(event.PromptGeneration)
			} else {
				event.TurnID = execution.promptTurnIDForEvent(event)
			}
		}
	case streams.EventTypeBackgroundWorkUpdated:
		if event.BackgroundWork != nil && event.BackgroundWork.OriginTurnID == "" {
			event.BackgroundWork.OriginTurnID = execution.promptTurnIDForGeneration(event.PromptGeneration)
		}
	case "tool_call":
		// ACP tool_call events do not carry the lifecycle prompt generation
		// either (same gap as message_chunk/reasoning). Neither this dispatch
		// nor handleToolCallEvent holds execution.promptLifecycleMu, so a
		// fresh snapshot is safe and is reused for the published event below.
		promptGeneration := execution.promptGenerationSnapshot()
		if event.PromptGeneration == 0 {
			event.PromptGeneration = promptGeneration
		}
		return m.handleToolCallEvent(execution, event, promptGeneration)
	case "tool_update":
		if !event.SettledToolUpdate && event.PromptGeneration == 0 {
			event.PromptGeneration = execution.promptGenerationSnapshot()
		}
		m.handleToolUpdateEvent(execution, event)
	case "plan":
		m.logger.Debug("agent plan update", zap.String("execution_id", execution.ID))
	case "agent_capabilities":
		if len(event.AuthMethods) > 0 {
			execution.SetAuthMethods(event.AuthMethods)
		}
	case "session_mode":
		execution.SetModeState(&CachedModeState{
			CurrentModeID:  event.CurrentModeID,
			AvailableModes: event.AvailableModes,
		})
	case "session_models":
		complete, _ := event.Data[streams.ConfigOptionsCompleteKey].(bool)
		displayOnly, _ := event.Data[streams.ConfigOptionsDisplayOnlyKey].(bool)
		baselineCandidate, settled := execution.SetModelStateApplyingSettlement(&CachedModelState{
			CurrentModelID:            event.CurrentModelID,
			Models:                    event.SessionModels,
			ConfigOptions:             event.ConfigOptions,
			ConfigSource:              agentEventDataString(event.Data, streams.ConfigOptionsSourceKey),
			ConfigID:                  agentEventDataString(event.Data, streams.ConfigOptionsConfigIDKey),
			SessionSettingsGeneration: event.SessionSettingsGeneration,
			ConfigOptionsComplete:     complete,
			ConfigOptionsDisplayOnly:  displayOnly,
			VerifiedConfigOptionIDs:   event.VerifiedConfigOptionIDs,
		})
		if settled {
			event.ConfigBaselineCandidate = baselineCandidate.ConfigOptions
			if event.Data == nil {
				event.Data = make(map[string]any)
			}
			event.Data["config_options_settled"] = true
			if execution.startupModelNoticeAttemptCurrent(
				event.AttemptID, event.SessionSettingsSourceGeneration,
			) {
				m.settleStartupModelNotices(execution,
					startupModelProofFromState(execution.GetModelState(), 0))
			}
		}
	case streams.EventTypeForegroundIdle:
		m.handlePromptHandoffEvent(execution, event)
	}
	return event
}

func (m *Manager) handleResponseAttemptReset(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
) bool {
	if event.PromptGeneration == 0 {
		return false
	}
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()

	if !m.executionStore.ownsActivePromptGeneration(
		execution.SessionID,
		execution.ID,
		event.PromptGeneration,
	) {
		return false
	}
	m.flushStreamCoalescer(execution)
	execution.messageMu.Lock()
	event.RetractedMessageIDs = execution.detachResponseAttemptLocked()
	execution.messageMu.Unlock()
	return true
}

func (m *Manager) handleAgentEventWithStartupGeneration(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	startupGeneration uint64,
) {
	accepted := execution.withStartupAttempt(startupGeneration, func(attemptID string) {
		if agentEventBelongsToRetiredProcess(execution, event) {
			return
		}
		event.AttemptID = attemptID
		event.SessionSettingsSourceGeneration = startupGeneration
		if !execution.isSessionInitialized() && event.PromptGeneration == 0 && event.Type == toolStatusComplete {
			m.logger.Debug("ignoring startup completion before ACP initialization",
				zap.String("execution_id", execution.ID),
				zap.Uint64("startup_generation", startupGeneration))
			return
		}
		m.handleAgentEventWithAttempt(execution, event, attemptID)
	})
	if !accepted {
		m.logger.Debug("ignoring stale managed-runtime agent event",
			zap.String("execution_id", execution.ID),
			zap.String("event_type", event.Type),
			zap.Uint64("event_startup_generation", startupGeneration),
			zap.Uint64("current_startup_generation", execution.startupAttemptSnapshot()))
	}
}

func agentEventDataString(data map[string]any, key string) string {
	value, _ := data[key].(string)
	return value
}

// handleGitStatusUpdate processes git status updates from the workspace tracker
func (m *Manager) handleGitStatusUpdate(execution *AgentExecution, update *agentctl.GitStatusUpdate) {
	if execution == nil || update == nil || execution.SessionID == "" {
		return
	}
	current, exists := m.executionStore.GetBySessionID(execution.SessionID)
	if !exists || current != execution {
		m.logger.Debug("dropping git status from retired execution",
			zap.String("session_id", execution.SessionID),
			zap.String("execution_id", execution.ID))
		return
	}
	if !m.runtimeExecutionCurrent(execution) {
		return
	}
	// Publish git status update to event bus for WebSocket streaming and persistence
	m.eventPublisher.PublishGitStatus(execution, update)
}

// handleGitCommitCreated processes git commit events from the workspace tracker
func (m *Manager) handleGitCommitCreated(execution *AgentExecution, commit *agentctl.GitCommitNotification) {
	if !m.runtimeExecutionCurrent(execution) {
		return
	}
	// Publish commit event to event bus for WebSocket streaming and orchestrator handling
	m.eventPublisher.PublishGitCommit(execution, commit)
}

// handleGitResetDetected processes git reset events from the workspace tracker
func (m *Manager) handleGitResetDetected(execution *AgentExecution, reset *agentctl.GitResetNotification) {
	if !m.runtimeExecutionCurrent(execution) {
		return
	}
	// Publish reset event to event bus for orchestrator handling (commit sync)
	m.eventPublisher.PublishGitReset(execution, reset)
}

// handleBranchSwitch processes branch switch events from the workspace tracker
func (m *Manager) handleBranchSwitch(execution *AgentExecution, branchSwitch *agentctl.GitBranchSwitchNotification) {
	if !m.runtimeExecutionCurrent(execution) {
		return
	}
	// Publish branch switch event to event bus for orchestrator handling (base commit update)
	m.eventPublisher.PublishBranchSwitch(execution, branchSwitch)
}

// handleFileChangeNotification processes file change notifications from the workspace tracker
func (m *Manager) handleFileChangeNotification(execution *AgentExecution, notification *agentctl.FileChangeNotification) {
	if !m.runtimeExecutionCurrent(execution) {
		return
	}
	m.eventPublisher.PublishFileChange(execution, notification)
}

// handleWorktreeInventory publishes a linked-worktree snapshot from a live,
// current execution. Detection never starts, resumes, or prompts an agent.
func (m *Manager) handleWorktreeInventory(execution *AgentExecution, inventory *agentctl.WorktreeInventory) {
	if execution == nil || inventory == nil || !m.runtimeExecutionCurrent(execution) {
		return
	}
	m.eventPublisher.PublishWorktreeInventory(execution, inventory)
}

// handleShellOutput processes shell output from the workspace stream
func (m *Manager) handleShellOutput(execution *AgentExecution, data string) {
	if !m.runtimeExecutionCurrent(execution) {
		return
	}
	m.eventPublisher.PublishShellOutput(execution, data)
}

// handleProcessOutput processes script process output from the workspace stream
func (m *Manager) handleProcessOutput(execution *AgentExecution, output *agentctl.ProcessOutput) {
	if output == nil || !m.runtimeExecutionCurrent(execution) {
		return
	}
	m.logger.Debug("lifecycle received process output",
		zap.String("session_id", output.SessionID),
		zap.String("process_id", output.ProcessID),
		zap.String("kind", string(output.Kind)),
		zap.String("stream", output.Stream),
		zap.Int("bytes", len(output.Data)),
	)
	m.eventPublisher.PublishProcessOutput(execution, output)
}

// handleProcessStatus processes script process status updates from the workspace stream
func (m *Manager) handleProcessStatus(execution *AgentExecution, status *agentctl.ProcessStatusUpdate) {
	if status == nil || !m.runtimeExecutionCurrent(execution) {
		return
	}
	m.logger.Debug("lifecycle received process status",
		zap.String("session_id", status.SessionID),
		zap.String("process_id", status.ProcessID),
		zap.String("status", string(status.Status)),
	)
	m.eventPublisher.PublishProcessStatus(execution, status)
	m.releaseTerminalProcessActivity(status)
}

// handleShellExit processes shell exit events from the workspace stream
func (m *Manager) handleShellExit(execution *AgentExecution, code int) {
	if !m.runtimeExecutionCurrent(execution) {
		return
	}
	m.eventPublisher.PublishShellExit(execution, code)
}
