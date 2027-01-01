package lifecycle

import (
	"errors"
	"github.com/kandev/kandev/internal/task/models"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
)

const thinkingStreamingEventType = "thinking_streaming"

func (e *AgentExecution) clearProtocolMessageCorrelationLocked() {
	e.protocolMessageIDs = nil
	e.protocolThinkingIDs = nil
}

func (e *AgentExecution) trackResponseAttemptMessageLocked(messageID string) {
	if messageID == "" {
		return
	}
	for _, trackedID := range e.responseAttemptMessageIDs {
		if trackedID == messageID {
			return
		}
	}
	e.responseAttemptMessageIDs = append(e.responseAttemptMessageIDs, messageID)
}

// trackCanonicalResponseAttemptMessage records the stable message ID before a
// projected stream chunk is published. Canonical chunks skip the legacy
// protocol correlation path, but an abandoned provider attempt still owns
// their first projected records and must retract them on reset.
func trackCanonicalResponseAttemptMessage(execution *AgentExecution, messageID string, isAppend bool) {
	if execution == nil || messageID == "" || isAppend {
		return
	}
	execution.messageMu.Lock()
	execution.trackResponseAttemptMessageLocked(messageID)
	execution.messageMu.Unlock()
}

func (e *AgentExecution) trackLastAssistantMessageLocked(messageID string, promptGeneration uint64) {
	if messageID == "" || promptGeneration == 0 {
		return
	}
	if e.lastAssistantMessageIDByGeneration == nil {
		e.lastAssistantMessageIDByGeneration = make(map[uint64]string)
	}
	e.lastAssistantMessageIDByGeneration[promptGeneration] = messageID
}

func (e *AgentExecution) commitResponseAttemptLocked() {
	e.responseAttemptMessageIDs = nil
}

func (e *AgentExecution) detachResponseAttemptLocked() []string {
	messageIDs := append([]string(nil), e.responseAttemptMessageIDs...)
	owned := make(map[string]struct{}, len(messageIDs))
	for _, messageID := range messageIDs {
		owned[messageID] = struct{}{}
	}
	for protocolID, messageID := range e.protocolMessageIDs {
		if _, ok := owned[messageID]; ok {
			delete(e.protocolMessageIDs, protocolID)
		}
	}
	for protocolID, messageID := range e.protocolThinkingIDs {
		if _, ok := owned[messageID]; ok {
			delete(e.protocolThinkingIDs, protocolID)
		}
	}
	if len(e.protocolMessageIDs) == 0 {
		e.protocolMessageIDs = nil
	}
	if len(e.protocolThinkingIDs) == 0 {
		e.protocolThinkingIDs = nil
	}
	e.messageBuffer.Reset()
	e.messageBufferParent = ""
	e.thinkingBuffer.Reset()
	e.thinkingBufferParent = ""
	e.assistantHistoryBuffer.Reset()
	e.currentMessageID = ""
	e.currentMessageParent = ""
	e.currentThinkingID = ""
	e.currentThinkingParent = ""
	e.commitResponseAttemptLocked()
	return messageIDs
}

func (m *Manager) streamCoalescer(execution *AgentExecution) *streamCoalescer {
	execution.streamMu.Lock()
	defer execution.streamMu.Unlock()
	if execution.stream == nil {
		execution.stream = newStreamCoalescer(defaultStreamCoalesceWindow, func(chunk coalescedStreamChunk) {
			if chunk.canonicalProjection {
				m.publishStreamingContentNowWithProjection(
					execution,
					chunk.eventType,
					chunk.messageID,
					chunk.content,
					chunk.isAppend,
					chunk.attemptID,
					true,
					chunk.diagnostic,
					chunk.promptGeneration,
					chunk.conversationReceipt,
					chunk.parentToolCallID,
				)
				return
			}
			m.publishStreamingContentNow(
				execution,
				chunk.eventType,
				chunk.messageID,
				chunk.content,
				chunk.isAppend,
				chunk.promptGeneration,
				chunk.attemptID,
				chunk.parentToolCallID,
			)
		})
	}
	return execution.stream
}

func (m *Manager) flushStreamCoalescer(execution *AgentExecution) {
	execution.streamMu.Lock()
	stream := execution.stream
	execution.streamMu.Unlock()
	if stream != nil {
		stream.flushBoundary()
	}
}

func (m *Manager) closeStreamCoalescer(execution *AgentExecution) {
	execution.streamMu.Lock()
	stream := execution.stream
	execution.stream = nil
	execution.streamMu.Unlock()
	if stream != nil {
		stream.close()
		stats := stream.stats()
		if stats.received > 0 {
			m.logger.Info("agent stream coalescer closed",
				zap.String("execution_id", execution.ID),
				zap.String("session_id", execution.SessionID),
				zap.Int("stream_chunks_received", stats.received),
				zap.Int("stream_chunks_coalesced", stats.coalesced),
				zap.Int("stream_segments_flushed", stats.flushed))
		}
	}
}

func (m *Manager) enqueueStreamingContent(
	execution *AgentExecution,
	eventType string,
	messageID string,
	content string,
	isAppend bool,
	promptGeneration uint64,
	attemptID string,
	parentToolCallID string,
) {
	if content == "" {
		return
	}
	m.streamCoalescer(execution).add(coalescedStreamChunk{
		eventType:        eventType,
		messageID:        messageID,
		parentToolCallID: parentToolCallID,
		attemptID:        attemptID,
		content:          content,
		isAppend:         isAppend,
		promptGeneration: promptGeneration,
	})
}

func (e *AgentExecution) resetStreamingStateLocked() {
	e.messageBuffer.Reset()
	e.messageBufferParent = ""
	e.thinkingBuffer.Reset()
	e.thinkingBufferParent = ""
	e.assistantHistoryBuffer.Reset()
	e.currentMessageID = ""
	e.currentMessageParent = ""
	e.currentThinkingID = ""
	e.currentThinkingParent = ""
	e.lastAssistantMessageIDByGeneration = nil
	e.clearProtocolMessageCorrelationLocked()
	e.commitResponseAttemptLocked()
}

func protocolMessageRecordKey(parentToolCallID, protocolMessageID string) string {
	if parentToolCallID == "" {
		return protocolMessageID
	}
	return "parent\x00" + parentToolCallID + "\x00" + protocolMessageID
}

func protocolRecordID(ids *map[string]string, parentToolCallID, protocolMessageID string) (string, bool) {
	if *ids == nil {
		*ids = make(map[string]string)
	}
	key := protocolMessageRecordKey(parentToolCallID, protocolMessageID)
	if messageID, ok := (*ids)[key]; ok {
		return messageID, true
	}
	messageID := uuid.New().String()
	(*ids)[key] = messageID
	return messageID, false
}

func (m *Manager) publishProtocolMessage(
	execution *AgentExecution,
	protocolMessageID string,
	content string,
	promptGeneration uint64,
	attemptID string,
) {
	m.publishProtocolMessageWithOwner(execution, protocolMessageID, content, promptGeneration, attemptID, "")
}

func (m *Manager) publishProtocolMessageWithOwner(
	execution *AgentExecution,
	protocolMessageID string,
	content string,
	promptGeneration uint64,
	attemptID string,
	parentToolCallID string,
) {
	execution.messageMu.Lock()
	messageID, isAppend := protocolRecordID(&execution.protocolMessageIDs, parentToolCallID, protocolMessageID)
	if !isAppend {
		execution.trackResponseAttemptMessageLocked(messageID)
	}
	if parentToolCallID == "" {
		execution.trackLastAssistantMessageLocked(messageID, promptGeneration)
	}
	execution.messageMu.Unlock()

	m.publishStreamingContent(execution, "message_streaming", messageID, content, isAppend, promptGeneration, attemptID, parentToolCallID)
}

func (m *Manager) appendAssistantHistoryChunk(execution *AgentExecution, content string) {
	execution.messageMu.Lock()
	execution.assistantHistoryBuffer.WriteString(content)
	execution.messageMu.Unlock()
}

// flushAssistantHistory persists the assistant text observed since the prior
// history boundary. It is independent from visible-stream flushing so a
// subagent tool can retain UI nesting while history still follows wire order.
func (m *Manager) flushAssistantHistory(execution *AgentExecution) {
	flushAssistantHistory(execution, m.historyManager, m.logger)
}

func (m *Manager) resetStreamingStateWithHistory(execution *AgentExecution) {
	resetStreamingStateWithHistory(execution, m.historyManager, m.logger)
}

// flushAssistantHistory drains the pending assistant segment exactly once.
// Draining also deliberately discards the segment when history recording is
// unavailable or disabled, so stale text cannot leak into a later prompt.
func flushAssistantHistory(
	execution *AgentExecution,
	historyManager *SessionHistoryManager,
	log *logger.Logger,
) {
	execution.messageMu.Lock()
	content := execution.detachAssistantHistoryLocked()
	execution.messageMu.Unlock()

	persistAssistantHistory(content, execution, historyManager, log)
}

// resetStreamingStateWithHistory atomically detaches the prior assistant
// transcript and resets every streaming buffer/correlation under messageMu.
// Persistence happens afterward so filesystem I/O never blocks incoming chunks.
func resetStreamingStateWithHistory(
	execution *AgentExecution,
	historyManager *SessionHistoryManager,
	log *logger.Logger,
) {
	flushStreamBoundary(execution)
	execution.messageMu.Lock()
	content := execution.detachAssistantHistoryLocked()
	execution.resetStreamingStateLocked()
	execution.messageMu.Unlock()

	persistAssistantHistory(content, execution, historyManager, log)
}

func flushStreamingStateWithHistory(
	execution *AgentExecution,
	historyManager *SessionHistoryManager,
	log *logger.Logger,
) {
	flushStreamBoundary(execution)
	execution.messageMu.Lock()
	content := execution.detachAssistantHistoryLocked()
	execution.messageMu.Unlock()

	persistAssistantHistory(content, execution, historyManager, log)
}

func flushStreamBoundary(execution *AgentExecution) {
	execution.streamMu.Lock()
	stream := execution.stream
	execution.streamMu.Unlock()
	if stream != nil {
		stream.flushBoundary()
	}
}

func (e *AgentExecution) detachAssistantHistoryLocked() string {
	content := e.assistantHistoryBuffer.String()
	e.assistantHistoryBuffer.Reset()
	return content
}

func persistAssistantHistory(
	content string,
	execution *AgentExecution,
	historyManager *SessionHistoryManager,
	log *logger.Logger,
) {
	if content == "" || historyManager == nil || !execution.historyEnabled || execution.SessionID == "" {
		return
	}
	if err := historyManager.AppendAgentMessage(execution.SessionID, content); err != nil {
		log.Warn("failed to store agent message to history", zap.Error(err))
	}
}

// flushPendingLegacyMessage closes only the ID-less assistant stream. It is
// used when an explicit protocol message begins so buffered legacy content is
// published first and a later ID-less chunk cannot append across that boundary.
func (m *Manager) flushPendingLegacyMessage(execution *AgentExecution, promptGeneration uint64, attemptID string) {
	execution.messageMu.Lock()
	content := execution.messageBuffer.String()
	bufferParent := execution.messageBufferParent
	execution.messageBuffer.Reset()
	execution.messageBufferParent = ""
	messageID := execution.currentMessageID
	parentToolCallID := execution.currentMessageParent
	if messageID == "" {
		parentToolCallID = bufferParent
	}
	execution.currentMessageID = ""
	execution.currentMessageParent = ""
	execution.messageMu.Unlock()

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return
	}
	if messageID != "" {
		// The final direct append must follow any coalesced legacy chunk that
		// was already emitted for this record.
		m.flushStreamCoalescer(execution)
		m.publishStreamingMessageFinal(execution, messageID, trimmed, promptGeneration, attemptID, parentToolCallID)
		return
	}
	m.publishStreamingMessageWithOwner(execution, trimmed, parentToolCallID, promptGeneration, attemptID)
	execution.messageMu.Lock()
	execution.currentMessageID = ""
	execution.currentMessageParent = ""
	execution.messageMu.Unlock()
}

// flushPendingLegacyThinking is the reasoning-stream counterpart of
// flushPendingLegacyMessage.
func (m *Manager) flushPendingLegacyThinking(execution *AgentExecution, promptGeneration uint64, attemptID string) {
	execution.messageMu.Lock()
	content := execution.thinkingBuffer.String()
	bufferParent := execution.thinkingBufferParent
	execution.thinkingBuffer.Reset()
	execution.thinkingBufferParent = ""
	messageID := execution.currentThinkingID
	parentToolCallID := execution.currentThinkingParent
	if messageID == "" {
		parentToolCallID = bufferParent
	}
	execution.currentThinkingID = ""
	execution.currentThinkingParent = ""
	execution.messageMu.Unlock()

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return
	}
	if messageID != "" {
		// The final direct append must follow any coalesced legacy chunk that
		// was already emitted for this record.
		m.flushStreamCoalescer(execution)
		m.publishStreamingThinkingFinal(execution, messageID, trimmed, promptGeneration, attemptID, parentToolCallID)
		return
	}
	m.publishStreamingThinkingWithOwner(execution, trimmed, parentToolCallID, promptGeneration, attemptID)
	execution.messageMu.Lock()
	execution.currentThinkingID = ""
	execution.currentThinkingParent = ""
	execution.messageMu.Unlock()
}

func (m *Manager) publishProtocolThinking(
	execution *AgentExecution,
	protocolMessageID string,
	content string,
	promptGeneration uint64,
	attemptID string,
) {
	m.publishProtocolThinkingWithOwner(execution, protocolMessageID, content, promptGeneration, attemptID, "")
}

func (m *Manager) publishProtocolThinkingWithOwner(
	execution *AgentExecution,
	protocolMessageID string,
	content string,
	promptGeneration uint64,
	attemptID string,
	parentToolCallID string,
) {
	execution.messageMu.Lock()
	messageID, isAppend := protocolRecordID(&execution.protocolThinkingIDs, parentToolCallID, protocolMessageID)
	if !isAppend {
		execution.trackResponseAttemptMessageLocked(messageID)
	}
	execution.messageMu.Unlock()

	m.enqueueStreamingContent(execution, thinkingStreamingEventType, messageID, content, isAppend, promptGeneration, attemptID, parentToolCallID)
}

func (m *Manager) publishStreamingContent(
	execution *AgentExecution,
	eventType string,
	messageID string,
	content string,
	isAppend bool,
	promptGeneration uint64,
	attemptID string,
	parentToolCallID string,
) {
	m.enqueueStreamingContent(execution, eventType, messageID, content, isAppend, promptGeneration, attemptID, parentToolCallID)
}

func (m *Manager) publishStreamingContentNow(
	execution *AgentExecution,
	eventType string,
	messageID string,
	content string,
	isAppend bool,
	promptGeneration uint64,
	attemptID string,
	parentToolCallID string,
) {
	if attemptID == "" {
		attemptID = execution.currentStartupAttemptID()
	}
	m.publishStreamingContentNowWithProjection(
		execution, eventType, messageID, content, isAppend, attemptID, false, false, promptGeneration, nil, parentToolCallID,
	)
}

func (m *Manager) publishCanonicalStreamingContent(
	execution *AgentExecution,
	eventType string,
	messageID string,
	content string,
	isAppend bool,
	diagnostic bool,
	receipt *models.ConversationMutationReceipt,
	parentToolCallID string,
) {
	if content == "" {
		return
	}
	m.streamCoalescer(execution).add(coalescedStreamChunk{
		eventType:           eventType,
		messageID:           messageID,
		parentToolCallID:    parentToolCallID,
		content:             content,
		isAppend:            isAppend,
		attemptID:           execution.currentStartupAttemptID(),
		canonicalProjection: true,
		conversationReceipt: receipt,
		diagnostic:          diagnostic,
		promptGeneration:    execution.promptGenerationSnapshot(),
	})
}

func (m *Manager) publishStreamingContentNowWithProjection(
	execution *AgentExecution,
	eventType string,
	messageID string,
	content string,
	isAppend bool,
	attemptID string,
	canonicalProjection bool,
	diagnostic bool,
	promptGeneration uint64,
	receipt *models.ConversationMutationReceipt,
	parentToolCallID string,
) {
	if attemptID == "" {
		attemptID = execution.currentStartupAttemptID()
	}
	event := AgentStreamEventData{
		Type:                        eventType,
		Text:                        content,
		MessageID:                   messageID,
		IsAppend:                    isAppend,
		ParentToolCallID:            parentToolCallID,
		ProviderDiagnosticCandidate: diagnostic,
		PromptGeneration:            promptGeneration,
		CanonicalProjection:         canonicalProjection,
		ConversationReceipt:         receipt,
	}
	if eventType == thinkingStreamingEventType {
		event.MessageType = "thinking"
	}

	payload := &AgentStreamEventPayload{
		Type:           "agent/event",
		Timestamp:      time.Now().UTC().Format(time.RFC3339Nano),
		AgentID:        execution.ID,
		ExecutionID:    execution.ID,
		AttemptID:      attemptID,
		OwnerKind:      executionOwnerKind(execution),
		WorkspaceID:    execution.WorkspaceID,
		RunID:          execution.RunID,
		RunSessionID:   execution.RunSessionID,
		RunAttempt:     execution.RunAttempt,
		AgentProfileID: execution.officeProfileID(),
		AgentType:      execution.AgentID,
		TaskID:         execution.TaskID,
		SessionID:      execution.SessionID,
		Data:           &event,
	}
	m.eventPublisher.PublishAgentStreamEventPayload(payload)
}

// publishStreamingMessage publishes a streaming message event for real-time text updates.
// It creates a new message on first call (currentMessageID empty) or appends to existing.
// The message ID is generated and set synchronously to avoid race conditions.
func (m *Manager) publishStreamingMessage(execution *AgentExecution, content string, promptGeneration uint64, attemptID string) {
	m.publishStreamingMessageWithOwner(execution, content, "", promptGeneration, attemptID)
}

func (m *Manager) publishStreamingMessageWithOwner(
	execution *AgentExecution,
	content, parentToolCallID string,
	promptGeneration uint64,
	attemptID string,
) {
	execution.messageMu.Lock()
	if execution.currentMessageID != "" && execution.currentMessageParent != parentToolCallID {
		execution.currentMessageID = ""
		execution.currentMessageParent = ""
	}
	isAppend := execution.currentMessageID != ""
	messageID := execution.currentMessageID

	// If this is the first chunk of a new message segment, generate the ID now
	if !isAppend {
		messageID = uuid.New().String()
		execution.currentMessageID = messageID
		execution.currentMessageParent = parentToolCallID
		execution.trackResponseAttemptMessageLocked(messageID)
	}
	if parentToolCallID == "" {
		execution.trackLastAssistantMessageLocked(messageID, promptGeneration)
	}
	execution.messageMu.Unlock()

	m.logger.Debug("publishing streaming message",
		zap.String("execution_id", execution.ID),
		zap.String("message_id", messageID),
		zap.Bool("is_append", isAppend),
		zap.Int("content_length", len(content)))

	m.enqueueStreamingContent(execution, "message_streaming", messageID, content, isAppend, promptGeneration, attemptID, parentToolCallID)
}

// flushMessageBuffer extracts any accumulated message from the buffer and returns it.
// This is called when a tool use starts or on complete to get the agent's response.
// It also clears the currentMessageID to start fresh for the next message segment.
// Additionally flushes any accumulated thinking content.
//
// promptGeneration must be the caller's already-known active generation, never
// a fresh execution.promptGenerationSnapshot() taken here: some callers (the
// terminal-completion path) already hold execution.promptLifecycleMu across
// this call, and that mutex is not reentrant.
func (m *Manager) flushMessageBuffer(execution *AgentExecution, promptGeneration uint64, attemptID string) string {
	m.flushStreamCoalescer(execution)
	execution.messageMu.Lock()
	agentMessage := execution.messageBuffer.String()
	thinkingContent := execution.thinkingBuffer.String()
	messageBufferParent := execution.messageBufferParent
	thinkingBufferParent := execution.thinkingBufferParent
	execution.messageBuffer.Reset()
	execution.messageBufferParent = ""
	execution.thinkingBuffer.Reset()
	execution.thinkingBufferParent = ""
	// Clear the streaming message IDs so next segment starts fresh
	currentMsgID := execution.currentMessageID
	currentMsgParent := execution.currentMessageParent
	if currentMsgID == "" {
		currentMsgParent = messageBufferParent
	}
	currentThinkingID := execution.currentThinkingID
	currentThinkingParent := execution.currentThinkingParent
	if currentThinkingID == "" {
		currentThinkingParent = thinkingBufferParent
	}
	execution.currentMessageID = ""
	execution.currentMessageParent = ""
	execution.currentThinkingID = ""
	execution.currentThinkingParent = ""
	execution.messageMu.Unlock()

	// If we have remaining thinking content, publish it
	trimmedThinking := strings.TrimSpace(thinkingContent)
	if trimmedThinking != "" {
		if currentThinkingID != "" {
			// Append to existing streaming thinking message
			m.publishStreamingThinkingFinal(execution, currentThinkingID, trimmedThinking, promptGeneration, attemptID, currentThinkingParent)
		} else {
			// No streaming thinking message exists yet - create one with all the content
			// This happens when thinking content has no newlines (never triggered streaming)
			m.publishStreamingThinkingWithOwner(execution, trimmedThinking, currentThinkingParent, promptGeneration, attemptID)
		}
		// Clear the thinking ID that publishStreamingThinking may have set as a side effect.
		// After a flush (tool call or complete), the next thinking segment must start a new message.
		execution.messageMu.Lock()
		execution.currentThinkingID = ""
		execution.currentThinkingParent = ""
		execution.messageMu.Unlock()
	}

	// If we have remaining message content, publish it
	trimmedMessage := strings.TrimSpace(agentMessage)
	if trimmedMessage != "" {
		if currentMsgID != "" {
			// Publish final append to the streaming message
			m.publishStreamingMessageFinal(execution, currentMsgID, trimmedMessage, promptGeneration, attemptID, currentMsgParent)
		} else {
			// No streaming message exists yet - create one with all the content
			// This happens when message content has no newlines (never triggered streaming)
			m.publishStreamingMessageWithOwner(execution, trimmedMessage, currentMsgParent, promptGeneration, attemptID)
		}
		// Clear the message ID that publishStreamingMessage may have set as a side effect.
		// After a flush (tool call or complete), the next text segment must start a new message.
		execution.messageMu.Lock()
		execution.currentMessageID = ""
		execution.currentMessageParent = ""
		execution.messageMu.Unlock()
		// Return empty since we've already handled it via streaming
		return ""
	}

	return ""
}

// publishStreamingMessageFinal publishes the final chunk of a streaming message.
// This is called during flush to append any remaining buffered content.
func (m *Manager) publishStreamingMessageFinal(
	execution *AgentExecution,
	messageID, content string,
	promptGeneration uint64,
	attemptID string,
	parentToolCallID string,
) {
	m.logger.Debug("publishing final streaming message chunk",
		zap.String("execution_id", execution.ID),
		zap.String("message_id", messageID),
		zap.Int("content_length", len(content)))

	m.publishStreamingContentNow(execution, "message_streaming", messageID, content, true, promptGeneration, attemptID, parentToolCallID)
}

// publishStreamingThinking publishes a streaming thinking event for real-time thinking updates.
// It creates a new thinking message on first call (currentThinkingID empty) or appends to existing.
// The message ID is generated and set synchronously to avoid race conditions.
func (m *Manager) publishStreamingThinking(execution *AgentExecution, content string, promptGeneration uint64, attemptID string) {
	m.publishStreamingThinkingWithOwner(execution, content, "", promptGeneration, attemptID)
}

func (m *Manager) publishStreamingThinkingWithOwner(
	execution *AgentExecution,
	content, parentToolCallID string,
	promptGeneration uint64,
	attemptID string,
) {
	execution.messageMu.Lock()
	if execution.currentThinkingID != "" && execution.currentThinkingParent != parentToolCallID {
		execution.currentThinkingID = ""
		execution.currentThinkingParent = ""
	}
	isAppend := execution.currentThinkingID != ""
	thinkingID := execution.currentThinkingID

	// If this is the first chunk of a new thinking segment, generate the ID now
	if !isAppend {
		thinkingID = uuid.New().String()
		execution.currentThinkingID = thinkingID
		execution.currentThinkingParent = parentToolCallID
		execution.trackResponseAttemptMessageLocked(thinkingID)
	}
	execution.messageMu.Unlock()

	// Reasoning text is transcript output and does not participate in provider
	// diagnostic classification.
	m.enqueueStreamingContent(execution, thinkingStreamingEventType, thinkingID, content, isAppend, promptGeneration, attemptID, parentToolCallID)
}

// publishStreamingThinkingFinal publishes the final chunk of a streaming thinking message.
// This is called during flush to append any remaining buffered thinking content.
func (m *Manager) publishStreamingThinkingFinal(
	execution *AgentExecution,
	thinkingID, content string,
	promptGeneration uint64,
	attemptID string,
	parentToolCallID string,
) {
	m.logger.Debug("publishing final streaming thinking chunk",
		zap.String("execution_id", execution.ID),
		zap.String("thinking_id", thinkingID),
		zap.Int("content_length", len(content)))

	m.publishStreamingContentNow(execution, thinkingStreamingEventType, thinkingID, content, true, promptGeneration, attemptID, parentToolCallID)
}

// updateExecutionError updates an execution with an error
func (m *Manager) updateExecutionError(executionID, errorMsg string) {
	_ = m.executionStore.WithLock(executionID, func(execution *AgentExecution) {
		if err := execution.deliveryStreamFailureSnapshot(); errors.Is(err, ErrAgentDeliveryHistoryGap) {
			execution.FailureCode = "delivery_history_gap"
			execution.FailureDetails = err.Error()
		}
	})
	m.executionStore.UpdateError(executionID, errorMsg)
}
