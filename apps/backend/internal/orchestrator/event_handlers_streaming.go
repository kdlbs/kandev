package orchestrator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/sessionstate"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	sessionModelConfigKey   = "model"
	sessionModeConfigKey    = "mode"
	codexAppServerAgentType = "codex-app-server"
	usageLifecycleLive      = "live"
)

// usageEventIDNamespace seeds the deterministic UUID usageEventIDFor derives
// for a prompt-usage completion. Arbitrary but fixed — any stable value
// works since it only needs to be consistent across process restarts, never
// shared with another namespace.
var usageEventIDNamespace = uuid.MustParse("2f6a6f8c-6c1b-4b8a-9e3e-7a6d2c5b9f10")

// continuationActivityEventFrom copies the bounded stream fields the
// continuation-activity observer needs without leaking runtime payload types
// into the orchestrator's neutral activity record.
func continuationActivityEventFrom(data *lifecycle.AgentStreamEventData) continuationActivityEvent {
	if data == nil {
		return continuationActivityEvent{}
	}
	return continuationActivityEvent{
		Type:                        data.Type,
		PromptGeneration:            data.PromptGeneration,
		Text:                        data.Text,
		Role:                        data.Role,
		ProviderDiagnosticCandidate: data.ProviderDiagnosticCandidate,
		ToolCallID:                  data.ToolCallID,
		ParentToolCallID:            data.ParentToolCallID,
		Normalized:                  data.Normalized,
	}
}

func streamEventTime(payload *lifecycle.AgentStreamEventPayload) time.Time {
	if payload == nil || payload.Data == nil {
		return time.Time{}
	}
	return payload.Data.EventTime
}

func withStreamRowEventTime(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) context.Context {
	eventTime := streamEventTime(payload)
	if eventTime.IsZero() || !models.DeliveryEventTimeFromContext(ctx).IsZero() {
		return ctx
	}
	return models.WithDeliveryEventTime(ctx, eventTime)
}

func withCompletionEventTime(ctx context.Context, eventTime time.Time) context.Context {
	if eventTime.IsZero() {
		return ctx
	}
	return models.WithDeliveryEventTime(ctx, eventTime)
}

// handleAgentStreamEvent handles agent stream events (tool calls, message chunks, etc.)
func (s *Service) handleAgentStreamEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload == nil || payload.Data == nil {
		return
	}
	eventType := payload.Data.Type
	if eventType == streams.EventTypePromptUsage {
		if payload.Data.TurnID == "" {
			return
		}
		session, ok := s.loadCompleteEventSession(ctx, payload)
		if !ok {
			return
		}
		s.publishPromptUsage(ctx, payload, session, payload.Data.TurnID)
		return
	}
	var streamGuard *lockedCancelInFlightGuard
	if payload.SessionID != "" {
		// Serialize stream side effects with cancellation/interrupt decisions.
		// Checking the terminal-execution marker alone is insufficient: a stream
		// handler can pass that check, then block while persisting a message while
		// a coordinator stop marks the execution terminal. Holding the shared
		// per-session guard makes the check and its side effects one decision.
		streamGuard = s.lockCancelInFlightGuard(payload.SessionID)
		defer streamGuard.release()
	}
	// Cancellation owns the yielded interval between the guarded preparation
	// and lifecycle wait. Terminal frames from that captured execution/prompt
	// remain admissible so the lifecycle manager can drain them; frames from a
	// successor or stale execution must not mutate the session while the owner
	// is reconciling the cancelled turn.
	eventExecutionID := payload.ExecutionID
	if eventExecutionID == "" {
		eventExecutionID = payload.AgentID
	}
	if !s.resumeAttemptAllowsExecution(payload.SessionID, eventExecutionID, payload.AttemptID) {
		s.logger.Debug("ignoring stream event from a stale resume attempt",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.String("event_execution_id", eventExecutionID),
			zap.String("attempt_id", payload.AttemptID))
		return
	}
	fencedGeneration := payload.Data.PromptGeneration
	if eventType == streams.EventTypeBackgroundWorkUpdated {
		// Background work keeps the generation of the prompt that launched it,
		// which can be older than the prompt being cancelled.
		fencedGeneration = 0
	}
	if !s.cancellationOwnsStreamEvent(
		payload.SessionID,
		eventExecutionID,
		fencedGeneration,
	) {
		if eventType != streams.EventTypeMCPStartupWarning &&
			eventType != streams.EventTypeBackgroundWorkUpdated &&
			eventType != streams.EventTypeBackgroundWorkOutput &&
			eventType != streams.EventTypeWakeupHoldBlockFailed {
			s.cancelClarificationWatchdogsForSession(payload.SessionID, eventType, payload)
		}
		s.logger.Debug("ignoring stream event for execution outside cancellation identity",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.String("event_execution_id", eventExecutionID),
			zap.Uint64("event_prompt_generation", payload.Data.PromptGeneration))
		return
	}
	taskID := payload.TaskID
	sessionID := payload.SessionID
	if eventType == agentEventComplete && streams.IsOpencodeScheduledTurnData(payload.Data.Data) {
		// The scheduled AgentReady settlement owns terminal persistence and
		// queue release; the companion complete frame must not settle a turn a
		// second time or drain input after uncertainty.
		return
	}
	if eventType == agentEventComplete &&
		payload.Data.PromptFailureDisposition == streams.PromptFailureDispositionRetainRuntime {
		// The following AgentTurnFailed event owns this failed turn's durable
		// settlement. A complete stream frame must not park the session or clear
		// its prompt evidence before that synchronous owner callback can run.
		return
	}
	terminalCompleteStream := false
	var observedOutput, observedEffect bool

	if eventType == agentEventComplete {
		if marker, ok := s.terminalExecutionMarker(sessionID, payload.ExecutionID); ok {
			if !marker.allowCompleteStream {
				s.logger.Debug("ignoring complete stream event from terminal failed execution",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.String("agent_execution_id", payload.ExecutionID))
				return
			}
			terminalCompleteStream = true
		}
	} else if s.shouldDropCompletedExecutionStreamEvent(payload) {
		// Keep the message side suppressed for completed executions, but do not
		// discard a late subagent frame before its durable context is recorded.
		// This guard runs before the event-type switch below, so handler-level
		// recording alone would not cover the production dispatch path.
		if eventType == agentEventToolCall || eventType == agentEventToolUpdate || eventType == streams.EventTypeUsageObservation {
			s.recordSubagentContextFromFrame(ctx, payload, s.nonCreatingActiveTurnID(ctx, payload.SessionID))
		}
		if eventType != streams.EventTypeUsageObservation {
			return
		}
	}
	if eventType == streams.EventTypeCopilotManagedPluginsWarning {
		s.handleCopilotManagedPluginsWarning(
			ctx, payload.TaskID, payload.SessionID, payload.Timestamp, payload.Data.Data,
		)
		return
	}
	if eventType == streams.EventTypeCopilotInterruptionNotice {
		s.handleCopilotInterruptionStatus(ctx, payload)
		return
	}
	if eventType == streams.EventTypeMCPStartupWarning {
		s.handleCodexMCPStartupWarning(ctx, payload, eventExecutionID)
		return
	}
	if eventType == streams.EventTypeWakeupHoldBlockFailed {
		s.handleWakeupHoldBlockFailed(ctx, payload, eventExecutionID)
		return
	}
	if eventType == agentEventToolUpdate && s.settledToolUpdate(ctx, payload) {
		s.handleToolUpdateEvent(ctx, payload)
		return
	}
	isChildFrame := payload.Data.ParentToolCallID != ""
	switch eventType {
	case streams.EventTypeMessageChunk:
		if payload.Data.Role == "user" || isChildFrame {
			break
		}
		if payload.Data.ProviderDiagnosticCandidate {
			s.observeProviderDiagnostic(
				payload.SessionID,
				eventExecutionID,
				payload.Data.PromptGeneration,
				payload.AgentType,
				payload.Data.Text,
			)
		} else {
			observedOutput = strings.TrimSpace(payload.Data.Text) != ""
			s.observePromptAttempt(
				payload.SessionID,
				eventExecutionID,
				payload.Data.PromptGeneration,
				observedOutput,
				false,
			)
		}
	case streams.EventTypeReasoning:
		if isChildFrame {
			break
		}
		observedOutput = strings.TrimSpace(payload.Data.Text) != ""
		if observedOutput {
			s.observePromptReasoning(payload.SessionID, eventExecutionID, payload.Data.PromptGeneration)
		}
	case agentEventToolCall, agentEventToolUpdate:
		if isChildFrame {
			break
		}
		observedEffect = true
		s.observePromptAttempt(
			payload.SessionID,
			eventExecutionID,
			payload.Data.PromptGeneration,
			false,
			true,
		)
	}
	if eventType != agentEventToolCall {
		s.observeContinuationActivity(ctx, taskID, sessionID, eventExecutionID, continuationActivityEventFrom(payload.Data))
	}
	if (observedOutput && eventType != streams.EventTypeReasoning) || observedEffect {
		resetEvent := watcher.AgentEventData{
			TaskID: taskID, SessionID: sessionID, OwnerKind: string(payload.OwnerKind),
			AgentExecutionID: eventExecutionID, PromptGeneration: payload.Data.PromptGeneration,
		}
		s.markDynamicStreakResetPending(resetEvent)
		if eventType == agentEventToolCall {
			s.flushPendingDynamicStreakReset(ctx, sessionID, &resetEvent)
		}
	}
	if observedOutput && s.markForegroundGenerating(sessionID, eventExecutionID) {
		s.publishForegroundActivityChanged(ctx, taskID, sessionID)
	}
	if eventType == agentEventComplete {
		defer s.clearPromptAttemptEvidence(
			payload.SessionID,
			eventExecutionID,
			payload.Data.PromptGeneration,
		)
	}

	if !terminalCompleteStream &&
		eventType != streams.EventTypeBackgroundWorkUpdated &&
		eventType != streams.EventTypeBackgroundWorkOutput {
		// Live foreground activity means the agent resumed after clarification. A
		// background job can report while the agent is still waiting.
		// Cancel primary-path clarification watchdogs for this session. Late terminal
		// completes are excluded because they belong to an already-finished execution.
		s.cancelClarificationWatchdogsForSession(sessionID, eventType, payload)
	}

	s.logger.Debug("handling agent stream event",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("event_type", eventType))

	// Handle different event types
	switch eventType {
	case streams.EventTypeMessageChunk, streams.EventTypeReasoning:
		return

	case "message_streaming":
		s.handleMessageStreamingEvent(ctx, payload)

	case "thinking_streaming":
		s.handleThinkingStreamingEvent(ctx, payload)

	case streams.EventTypeResponseAttemptReset:
		if !s.responseAttemptResetOwnsCurrentPrompt(payload) {
			return
		}
		s.handleResponseAttemptReset(ctx, payload)

	case agentEventToolCall:
		rowCtx := withStreamRowEventTime(ctx, payload)
		s.saveAgentTextIfPresent(rowCtx, payload)
		s.handleToolCallEvent(rowCtx, payload)
		// Observe after the handler records the finalized tool ownership. This
		// prevents an unclassified or background call from confirming recovery.
		s.observeContinuationActivity(ctx, taskID, sessionID, eventExecutionID, continuationActivityEventFrom(payload.Data))

	case agentEventToolUpdate:
		s.handleToolUpdateEvent(ctx, payload)

	case agentEventComplete:
		s.handleCompleteStreamEventWithGuardRelease(ctx, payload, streamGuard)

	case agentEventError:
		s.handleAgentErrorEvent(ctx, payload)

	case "session_status":
		s.handleSessionStatusEvent(ctx, payload)

	case "available_commands":
		s.handleAvailableCommandsEvent(ctx, payload)

	case "session_mode":
		s.handleSessionModeEvent(ctx, payload)

	case "agent_capabilities":
		s.handleAgentCapabilitiesEvent(ctx, payload)

	case "session_models":
		s.handleSessionModelsEvent(ctx, payload)

	case "session_model_fallback":
		s.handleSessionModelFallbackEvent(ctx, payload)

	case streams.EventTypeSessionModelSelectionWarning:
		s.handleSessionModelSelectionWarningEvent(ctx, payload)

	case streams.EventTypeMCPAttachment:
		s.handleSessionMCPAttachmentEvent(ctx, payload)

	case streams.EventTypeSessionInfo:
		s.handleSessionInfoEvent(ctx, payload)
	case streams.EventTypePromptSuggestion:
		s.handlePromptSuggestionEvent(ctx, payload)
	case streams.EventTypeBackgroundWorkUpdated:
		s.handleBackgroundWorkUpdatedEvent(ctx, payload)

	case streams.EventTypeBackgroundWorkOutput:
		s.handleBackgroundWorkOutputEvent(ctx, payload)

	case streams.EventTypeScheduledTurnUncertain:
		s.handleScheduledTurnUncertainStreamEvent(ctx, payload)
		return

	case streams.EventTypeForegroundIdle:
		if !s.foregroundIdleOwnsCurrentPrompt(payload) {
			return
		}
		s.yieldForegroundAndPublish(ctx, taskID, sessionID, foregroundYieldProviderIdle)

	case streams.EventTypeBackgroundComplete:
		s.recordBackgroundWorkObservationFromToolPayload(ctx, payload)
		value := s.backgroundCompletionActivityValue(ctx, sessionID)
		if publication, changed := s.completeBackgroundWorkSnapshot(
			sessionID, payload.ExecutionID, payload.Data.ToolCallID, value,
		); changed {
			s.publishForegroundActivitySnapshot(ctx, taskID, sessionID, publication)
		}

	case streams.EventTypeUsageObservation:
		s.publishNativeUsageObservation(ctx, payload)

	case streams.EventTypeContextCompactionObservation:
		if payload != nil && payload.Data != nil {
			s.publishCommittedContextCompaction(
				ctx, payload.TaskID, payload.SessionID,
				payload.Data.CanonicalProjection, payload.Data.Data,
			)
		}

	case "plan":
		s.handleSessionTodosEvent(ctx, payload)

	case "agent_plan":
		s.handleAgentPlanEvent(ctx, payload)

	case "permission_cancelled":
		s.handlePermissionCancelledEvent(ctx, payload)

	case "log":
		s.handleAgentLogEvent(ctx, payload)

	case streams.EventTypeTurnStarted:
		if streams.IsOpencodeScheduledTurnData(payload.Data.Data) {
			if !s.scheduledTurnStartAllowed(payload.SessionID, payload.Data.OperationID) {
				s.logger.Debug("ignoring late scheduled turn start after completion",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.String("scheduled_turn_id", payload.Data.OperationID))
				return
			}
			s.setSessionRunningForExecution(ctx, taskID, sessionID, payload.ExecutionID)
		}
		s.persistNativeUsageBinding(ctx, payload)
		s.persistNativeCodexTurnID(ctx, payload)
		s.retireCountedEmptyTurn(sessionID)
		// D3: the single turn boundary for the whole feature. Clearing here,
		// on the same ordered stream consumer that applies the attestation
		// (handleToolCallEvent / trackBackgroundToolUpdate above), guarantees
		// a detached launch attested during turn N cannot leak into turn N+1.
		s.clearObservedDetachedLaunch(sessionID)
		// A ScheduleWakeup self-resume issues its synthetic prompt straight to
		// the agent subprocess (wakeup.go), never through
		// updateTaskSessionStateWithHook, so D8's session-state term never
		// fires when the resumed turn produces no tool call: the session
		// stays WAITING_FOR_INPUT throughout. Recompute the projection here
		// too, with the attestation already cleared above, so a still-parked
		// session clears the moment its next turn starts instead of waiting
		// on the next periodic probe (or never, when sampling is disabled).
		// Turn start expires the preceding turn's provider evidence even when
		// the persisted session state does not change.
		s.applyParkedTransition(ctx, taskID, sessionID, false, "", false, models.TaskSessionStateRunning)
	}
	if sessionID != "" && (eventType == agentEventComplete || eventType == agentEventError) {
		settlementCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if streamGuard != nil && streamGuard.locked {
			settlementCtx = withSettledDeliverySessionStateGuardHeld(settlementCtx)
		}
		if eventType == agentEventComplete {
			// The streaming completion path defers the running->waiting
			// decision to agent.ready. Changing it here would make that ready
			// event look stale and skip its workflow and queue work.
			settlementCtx = withSettledDeliverySessionStateConvergenceSkipped(settlementCtx)
		}
		if err := s.reconcileAgentDeliverySettlements(settlementCtx, sessionID); err != nil {
			s.logger.Warn("failed to finish durable delivery terminal settlement",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		cancel()
	}
}

func (s *Service) persistNativeCodexTurnID(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if !s.config.CodexAppServerEnabled || s.repo == nil || s.turnService == nil || payload == nil || payload.Data == nil {
		return
	}
	providerTurnID := strings.TrimSpace(payload.Data.OperationID)
	if providerTurnID == "" || payload.SessionID == "" {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil ||
		models.StringFromAny(session.AgentProfileSnapshot["agent_name"]) != codexAppServerAgentType {
		return
	}
	var turn *models.Turn
	if payload.Data.TurnID != "" {
		turn, err = s.turnService.GetTurn(ctx, payload.Data.TurnID)
	} else {
		turn, err = s.turnService.GetActiveTurn(ctx, payload.SessionID)
	}
	if err != nil {
		s.logger.Warn("failed to resolve active Kandev turn for native Codex turn",
			zap.String("session_id", payload.SessionID), zap.Error(err))
		return
	}
	if turn == nil || turn.TaskSessionID != payload.SessionID ||
		(payload.TaskID != "" && turn.TaskID != payload.TaskID) {
		return
	}
	if err := s.turnService.PatchTurnMetadata(ctx, payload.SessionID, turn.ID, map[string]interface{}{
		models.TurnMetaKeyCodexNativeTurnID: providerTurnID,
		"agent_type":                        codexAppServerAgentType,
	}); err != nil {
		s.logger.Warn("failed to persist native Codex turn identity",
			zap.String("session_id", payload.SessionID), zap.String("turn_id", turn.ID), zap.Error(err))
	}
}

func (s *Service) responseAttemptResetOwnsCurrentPrompt(
	payload *lifecycle.AgentStreamEventPayload,
) bool {
	if payload == nil || payload.Data == nil || payload.Data.PromptGeneration == 0 {
		return false
	}
	generationOwner, ok := s.agentManager.(interface {
		OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
	})
	if !ok {
		return false
	}
	executionID := payload.ExecutionID
	if executionID == "" {
		executionID = payload.AgentID
	}
	return generationOwner.OwnsPromptGeneration(
		payload.SessionID,
		executionID,
		payload.Data.PromptGeneration,
	)
}

func (s *Service) handleResponseAttemptReset(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) {
	if s.streamingRetractions == nil {
		return
	}
	for _, messageID := range payload.Data.RetractedMessageIDs {
		if messageID == "" {
			continue
		}
		if err := s.streamingRetractions.DeleteMessage(ctx, messageID); err != nil {
			s.logger.Warn("failed to retract abandoned response message",
				zap.String("task_id", payload.TaskID),
				zap.String("session_id", payload.SessionID),
				zap.String("execution_id", payload.ExecutionID),
				zap.String("message_id", messageID),
				zap.Error(err))
		}
	}
}

func (s *Service) backgroundCompletionActivityValue(ctx context.Context, sessionID string) interface{} {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err == nil && session != nil && session.State != models.TaskSessionStateRunning {
		// A settled foreground has no generating substate to fall back to after
		// its final detached child finishes. Explicit null is required because
		// partial client-store merges preserve an omitted/stale background value.
		return nil
	}
	return string(v1.ForegroundActivityGenerating)
}

func (s *Service) foregroundIdleOwnsCurrentPrompt(payload *lifecycle.AgentStreamEventPayload) bool {
	// Generation zero is the compatibility path for legacy and
	// generation-unaware providers. Those events retain their historical ordered-
	// delivery semantics and cannot be protected from stale cross-prompt delivery;
	// generation-bearing providers fail closed below.
	if payload == nil || payload.Data == nil || payload.Data.PromptGeneration == 0 {
		return true
	}
	generationOwner, ok := s.agentManager.(interface {
		OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
	})
	if ok && generationOwner.OwnsPromptGeneration(
		payload.SessionID, payload.ExecutionID, payload.Data.PromptGeneration,
	) {
		return true
	}
	s.logger.Debug("ignoring foreground idle for superseded prompt generation",
		zap.String("task_id", payload.TaskID),
		zap.String("session_id", payload.SessionID),
		zap.String("agent_execution_id", payload.ExecutionID),
		zap.Uint64("event_prompt_generation", payload.Data.PromptGeneration))
	return false
}

// streamEventIsStalePrompt proves that a generation-bearing stream event came
// from a prompt that no longer owns the execution. Generation-zero providers
// do not expose enough identity to make that determination, so their terminal
// events use the normal settlement path.
func (s *Service) streamEventIsStalePrompt(payload *lifecycle.AgentStreamEventPayload) bool {
	if payload == nil || payload.Data == nil || payload.Data.PromptGeneration == 0 {
		return false
	}
	generationOwner, ok := s.agentManager.(interface {
		OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
	})
	if !ok {
		return false
	}
	executionID := payload.ExecutionID
	if executionID == "" {
		executionID = payload.AgentID
	}
	return !generationOwner.OwnsPromptGeneration(
		payload.SessionID, executionID, payload.Data.PromptGeneration,
	)
}

func (s *Service) completeTurnForStreamEvent(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	capturedTurnIDs ...string,
) {
	if payload == nil {
		return
	}
	var capturedTurnID string
	if len(capturedTurnIDs) > 0 {
		capturedTurnID = capturedTurnIDs[0]
	}
	if capturedTurnID != "" && payload.Data != nil && payload.Data.TurnID == capturedTurnID {
		ctx = withConfigurationCommandResult(ctx, payload.Data.ConfigurationCommandResult)
	}
	if capturedTurnID != "" && payload.Data != nil {
		ctx = withReplyDisposition(ctx, payload.Data.ReplyDisposition)
	}
	completionCtx := withCompletionEventTime(ctx, streamEventTime(payload))
	s.reconcileCIAutoFixTurnBeforeCompletion(ctx, payload.TaskID, payload.SessionID, capturedTurnID)
	if capturedTurnID != "" {
		// A durable turn ID is authoritative. If the event is stale and an
		// accepted successor exists, preserve that successor while settling
		// the predecessor; otherwise close only the captured turn so a late
		// completion cannot sweep an unrelated active turn.
		stale := s.streamEventIsStalePrompt(payload)
		successorTurnID := s.acceptedDispatchSuccessorTurn(payload.SessionID)
		if successorTurnID != "" && successorTurnID != capturedTurnID {
			stale = true
		}
		if stale && s.acceptedDispatchInFlight(payload.SessionID) {
			s.completeTurnForTaskSessionWithSuccessorPolicy(completionCtx, payload.TaskID, payload.SessionID, true)
			return
		}
		fixedResourceKey := s.fixedResourceForCleanStreamCompletion(completionCtx, payload, capturedTurnID)
		settleAttempt := s.settleCleanFixedProfileAttempt(payload.SessionID, capturedTurnID, fixedResourceKey)
		if err := s.completeTurnForTaskSessionCheckedOwned(completionCtx, payload.TaskID, payload.SessionID, capturedTurnID); err != nil {
			settleAttempt(false)
			s.logger.Warn("failed to complete stream event's captured turn",
				zap.String("session_id", payload.SessionID),
				zap.String("turn_id", capturedTurnID),
				zap.Error(err))
		} else {
			settleAttempt(true)
			s.profileExecutionResolver.ResetFixedProfileCircuitFailures(ctx, fixedResourceKey)
		}
		if successorTurnID == capturedTurnID {
			s.clearAcceptedQueuedDispatch(payload.SessionID)
		}
		return
	}
	s.completeTurnForTaskSessionWithSuccessorPolicy(
		completionCtx,
		payload.TaskID,
		payload.SessionID,
		s.streamEventIsStalePrompt(payload),
	)
}

// handleAgentErrorEvent handles agentEventError events by creating an error message and completing the turn.
func (s *Service) handleAgentErrorEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	taskID := payload.TaskID
	sessionID := payload.SessionID
	executionID := payload.ExecutionID
	if executionID == "" {
		executionID = payload.AgentID
	}
	if sessionID != "" {
		// Stream AgentID is an execution identity; classification uses the transport type.
		agentType := payload.AgentType
		if agentType == "" {
			agentType = payload.AgentID
		}
		failure := watcher.AgentEventData{
			TaskID:             taskID,
			SessionID:          sessionID,
			OwnerKind:          string(payload.OwnerKind),
			AgentExecutionID:   executionID,
			AgentID:            agentType,
			AgentProfileID:     payload.AgentProfileID,
			ExecutionProfileID: payload.ExecutionProfileID,
			ResourceCircuitKey: payload.ResourceCircuitKey,
			PromptGeneration:   payload.Data.PromptGeneration,
			ErrorMessage:       payload.Data.Error,
			ProviderError:      payload.Data.ProviderError,
		}
		if failure.ErrorMessage == "" {
			failure.ErrorMessage = payload.Data.Text
		}
		failure = s.withPromptAttemptEvidence(failure)
		result := s.routeDynamicAgentFailureWithEvidence(
			ctx, failure, s.classifyKanbanFailure(failure), nil, true,
		)
		if result.handled && !result.manualRecovery {
			return
		}
	}
	if sessionID != "" && s.messageCreator != nil {
		errorMsg := payload.Data.Error
		if errorMsg == "" {
			errorMsg = payload.Data.Text
		}
		if errorMsg == "" {
			errorMsg = "An error occurred while processing your request"
		}
		metadata := map[string]interface{}{
			"provider":       "agent",
			"provider_agent": payload.AgentID,
		}
		if payload.Data.Data != nil {
			metadata["error_data"] = payload.Data.Data
		}
		if err := s.messageCreator.CreateSessionMessage(
			withStreamRowEventTime(ctx, payload), taskID, errorMsg, sessionID,
			string(v1.MessageTypeError), s.getActiveTurnID(sessionID), metadata, false,
		); err != nil {
			s.logger.Error("failed to create error message",
				zap.String("task_id", taskID),
				zap.Error(err))
		}
	}
	s.completeTurnForStreamEvent(ctx, payload)
}

// handleSessionStatusEvent handles session_status events by storing resume token and creating a status message.
func (s *Service) handleSessionStatusEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	taskID := payload.TaskID
	sessionID := payload.SessionID
	if sessionID != "" && payload.Data.ACPSessionID != "" {
		s.storeResumeTokenFromStreamEvent(
			ctx, taskID, sessionID, payload.ExecutionID, payload.AgentType, payload.Data.ACPSessionID, "", payload.AttemptID,
		)
	}
	if sessionID == "" || s.messageCreator == nil {
		return
	}
	statusMsg := "New session started"
	if payload.Data.SessionStatus == "resumed" {
		statusMsg = "Session resumed"
	}
	turnID := s.currentTurnIDForSession(ctx, sessionID)
	if turnID == "" {
		return
	}
	if err := s.messageCreator.CreateSessionMessage(
		withStreamRowEventTime(ctx, payload), taskID, statusMsg, sessionID,
		string(v1.MessageTypeStatus), turnID, nil, false,
	); err != nil {
		s.logger.Error("failed to create session status message",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// handleAgentLogEvent handles log events by storing agent log messages to the database.
func (s *Service) handleAgentLogEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	taskID := payload.TaskID
	sessionID := payload.SessionID
	if sessionID == "" || s.messageCreator == nil {
		return
	}
	dataMap, _ := payload.Data.Data.(map[string]interface{})
	logMsg := payload.Data.Text
	if logMsg == "" && dataMap != nil {
		if msg, ok := dataMap["message"].(string); ok {
			logMsg = msg
		}
	}
	if logMsg == "" {
		return
	}
	metadata := map[string]interface{}{
		"provider":       "agent",
		"provider_agent": payload.AgentID,
	}
	if dataMap != nil {
		if level, ok := dataMap["level"].(string); ok {
			metadata["level"] = level
		}
		for k, v := range dataMap {
			if k != "message" && k != "level" {
				metadata[k] = v
			}
		}
	}
	if err := s.messageCreator.CreateSessionMessage(
		withStreamRowEventTime(ctx, payload), taskID, logMsg, sessionID,
		string(v1.MessageTypeLog), s.getActiveTurnID(sessionID), metadata, false,
	); err != nil {
		s.logger.Error("failed to create log message",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	} else {
		level := "unknown"
		if l, ok := metadata["level"].(string); ok {
			level = l
		}
		s.logger.Debug("created log message",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("level", level))
	}
}

// handleToolCallEvent handles tool_call events and creates messages
func (s *Service) handleToolCallEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload.SessionID == "" {
		s.logger.Warn("missing session_id for tool_call",
			zap.String("task_id", payload.TaskID),
			zap.String("tool_call_id", payload.Data.ToolCallID))
		// A recognized subagent_task frame with no session id is exactly the
		// AC-2 identity-skip case (skipped_no_identity++): this guard predates
		// the subagent-context feature and exists to protect message
		// creation, so it must not silently swallow that counter too.
		s.recordSubagentContextFromFrame(ctx, payload, "")
		return
	}
	if s.shouldDropCompletedExecutionStreamEvent(payload) {
		// A late-arriving frame for an already-completed execution is
		// correctly dropped for message purposes (see the guard's own
		// contract), but it can be the ONLY frame that ever recognizes and
		// settles this subagent — dropping it here too would permanently
		// omit the row's status/token/duration data (AC-1, AC-11).
		s.recordSubagentContextFromFrame(ctx, payload, s.nonCreatingActiveTurnID(ctx, payload.SessionID))
		return
	}

	ownership := s.classifyToolCallOwnership(ctx, payload)
	originTurnID, originResolved := s.resolvedOriginForSubagentEvent(ctx, payload, ownership)
	s.persistToolCallEventMessage(ctx, payload, ownership, originTurnID, originResolved)
	// Recording a subagent-context observation must never itself start a
	// turn as a side effect (that would mutate durable state purely to label
	// a telemetry row) — use the non-creating lookup here even though
	// message creation above may have legitimately started one already.
	s.recordSubagentContextFromFrame(ctx, payload,
		s.toolCallContextTurnID(ctx, payload.SessionID, ownership, originTurnID, originResolved))
	s.recordBackgroundWorkObservationFromToolPayloadWithOrigin(ctx, payload, originTurnID, originResolved, ownership)

	s.recordToolOwnership(
		payload.SessionID,
		payload.Data.ToolCallID,
		payload.ExecutionID,
		ownership,
	)

	// A top-level spawned background task (subagent / run-in-background shell)
	// holds the turn open while the foreground goes idle. A tool_call that
	// already arrives terminal is not outstanding work — clearing is driven by
	// tool_update, so registering it would leak into the hold and never clear.
	if isTerminalToolStatus(payload.Data.ToolStatus) {
		s.clearToolOwnership(payload.SessionID, payload.Data.ToolCallID, payload.ExecutionID)
		return
	}
	switch ownership {
	case toolOwnershipBackground, toolOwnershipChild:
		// Register with the launching execution/work IDs up front: relying on the
		// later tool_update path to backfill them never happens, because
		// hasBackgroundTask short-circuits registration once the tool_call_id is
		// already tracked. Without the execution ID here,
		// retireExecutionActivitySnapshot can never match this entry on
		// execution teardown, orphaning it if the execution dies before a
		// terminal tool frame arrives. An explicitly unverified launch keeps
		// its transcript but adds no background hold.
		if payload.Data.Normalized == nil || !payload.Data.Normalized.IsVerifiedBackgroundWork() {
			return
		}
		kind := backgroundWorkKind(payload.Data.Normalized)
		if kind == "" {
			return
		}
		if s.registerBackgroundWorkKind(
			payload.SessionID,
			payload.Data.ToolCallID,
			payload.ExecutionID,
			backgroundWorkID(payload.Data.Normalized),
			kind,
		) && kind == streams.BackgroundWorkKindSubagent {
			s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
		}
	case toolOwnershipForeground:
		if s.markForegroundGenerating(payload.SessionID, payload.ExecutionID) {
			s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
		}
	}
}

func (s *Service) toolCallContextTurnID(
	ctx context.Context,
	sessionID string,
	ownership toolOwnership,
	originTurnID string,
	originResolved bool,
) string {
	if ownership == toolOwnershipChild || ownership == toolOwnershipBackground {
		if originResolved {
			return originTurnID
		}
		return ""
	}
	return s.nonCreatingActiveTurnID(ctx, sessionID)
}

func (s *Service) persistToolCallEventMessage(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	ownership toolOwnership,
	originTurnID string,
	originResolved bool,
) {
	if s.messageCreator == nil {
		return
	}
	turnID := ""
	if ownership == toolOwnershipForeground {
		turnID = s.getActiveTurnIDForStreamEvent(ctx, payload)
	} else if originResolved {
		turnID = originTurnID
	}
	if payload.Data.CanonicalProjection {
		s.publishCanonicalMessageEvent(ctx, payload)
	} else if ownership == toolOwnershipForeground || originResolved {
		if err := s.messageCreator.CreateToolCallMessage(
			withStreamRowEventTime(ctx, payload),
			payload.TaskID,
			payload.Data.ToolCallID,
			payload.Data.ParentToolCallID, // Pass parent for subagent nesting
			payload.Data.ToolTitle,
			payload.Data.ToolStatus,
			payload.SessionID,
			turnID,
			payload.Data.Normalized, // Pass normalized tool data for message metadata
		); err != nil {
			s.logger.Error("failed to create tool call message",
				zap.String("task_id", payload.TaskID),
				zap.String("tool_call_id", payload.Data.ToolCallID),
				zap.Error(err))
		} else {
			s.logger.Debug("created tool call message",
				zap.String("task_id", payload.TaskID),
				zap.String("tool_call_id", payload.Data.ToolCallID))
		}
	}
	// Only genuine foreground activity may restore running state. Child
	// frames and late background launch reconciliation remain history-only.
	if ownership == toolOwnershipForeground {
		// Allow tool calls to wake session from WAITING_FOR_INPUT.
		// Use setSessionRunning (not updateTaskSessionState) so the task is
		// flipped to IN_PROGRESS in lockstep — otherwise an out-of-turn tool
		// event (e.g. a Monitor watcher firing after on_turn_complete moved
		// the task to REVIEW) leaves session=RUNNING with task=REVIEW.
		s.setSessionRunningForExecution(ctx, payload.TaskID, payload.SessionID, payload.ExecutionID)
	}
}

// saveAgentTextIfPresent saves any accumulated agent text as an agent message
// and publishes an AgentTurnMessageSaved event so subscribers (e.g. the office
// comment bridge) can react without a direct dependency.
func (s *Service) saveAgentTextIfPresent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload.Data.Text == "" || payload.SessionID == "" {
		return
	}
	if payload.Data.ParentToolCallID != "" {
		turnID, resolved := s.resolvedOriginForSubagentEvent(ctx, payload, toolOwnershipChild)
		if !resolved {
			return
		}
		s.saveAgentTextForTurn(ctx, payload, turnID)
		return
	}
	turnID := s.getActiveTurnIDForStreamEvent(ctx, payload)
	s.saveAgentTextForTurn(ctx, payload, turnID)
}

// getActiveTurnIDForStreamEvent is getActiveTurnID for live stream frames. A
// turn created by this frame records its opening position exactly once; an
// adopted turn already owns its provenance.
func (s *Service) getActiveTurnIDForStreamEvent(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) string {
	startCtx := ctx
	if payload.Data != nil {
		startCtx = models.WithTurnDeliveryOrigin(ctx, models.TurnDeliveryOrigin{
			StreamID: payload.Data.DeliveryStreamID, Sequence: payload.Data.DeliverySequence,
			EventTime: payload.Data.EventTime,
		})
	}
	turnID, created := s.startTurnForSessionWithOwnership(startCtx, payload.SessionID)
	if created {
		s.stampTurnDeliveryOrigin(ctx, payload, turnID)
	}
	if payload != nil && payload.Data != nil &&
		streams.IsOpencodeScheduledTurnData(payload.Data.Data) {
		s.recordScheduledTurnTurnID(
			ctx, payload.SessionID, payload.Data.OperationID, turnID, created,
		)
	}
	return turnID
}

// getActiveTurnIDForPlanEvent is getActiveTurnID for plan frames. A turn the
// frame opens is created with its delivery origin.
func (s *Service) getActiveTurnIDForPlanEvent(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) string {
	turnID, _ := s.getActiveTurnIDForOrigin(ctx, payload.SessionID,
		payload.Data.DeliveryStreamID, payload.Data.DeliverySequence, payload.Data.EventTime)
	s.stampTurnDeliveryOrigin(ctx, payload, turnID)
	return turnID
}

// stampTurnDeliveryOrigin records the stream position that lazily created an
// ordinary turn. A later native idle terminal must follow that position.
func (s *Service) stampTurnDeliveryOrigin(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	turnID string,
) {
	if payload == nil || payload.Data == nil {
		return
	}
	_ = s.stampTurnDeliveryOriginValues(
		ctx, payload.SessionID, payload.Data.DeliveryStreamID,
		payload.Data.DeliverySequence, turnID,
	)
}

func (s *Service) stampTurnDeliveryOriginValues(
	ctx context.Context,
	sessionID, streamID string,
	sequence uint64,
	turnID string,
) error {
	if sessionID == "" || turnID == "" || s.turnService == nil ||
		streamID == "" || sequence == 0 ||
		strings.HasPrefix(turnID, canonicalDeliveryTurnIDPrefix) {
		return nil
	}
	updates := map[string]interface{}{
		models.TurnMetaKeyDeliveryStreamIDAtStart: streamID,
		models.TurnMetaKeyDeliverySequenceAtStart: fmt.Sprintf("%d", sequence),
	}
	if err := s.turnService.PatchTurnMetadata(ctx, sessionID, turnID, updates); err != nil {
		s.logger.Warn("failed to stamp turn delivery origin",
			zap.String("session_id", sessionID), zap.String("turn_id", turnID), zap.Error(err))
		return err
	}
	return nil
}

func (s *Service) saveAgentTextForTurn(ctx context.Context, payload *lifecycle.AgentStreamEventPayload, turnID string) {
	if payload.Data.Text == "" || payload.SessionID == "" {
		return
	}
	if turnID == "" {
		s.logger.Debug("skipping agent text without a target turn",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.String("agent_execution_id", payload.ExecutionID))
		return
	}

	if s.messageCreator != nil {
		if err := s.messageCreator.CreateAgentMessage(withStreamRowEventTime(ctx, payload), payload.TaskID, payload.Data.Text, payload.SessionID, turnID, payload.Data.ParentToolCallID); err != nil {
			s.logger.Error("failed to create agent message",
				zap.String("task_id", payload.TaskID),
				zap.Error(err))
		} else {
			s.logger.Debug("created agent message",
				zap.String("task_id", payload.TaskID),
				zap.Int("message_length", len(payload.Data.Text)))
		}
	}

}

// publishAgentTurnComplete publishes an event after an agent turn completes.
// The subscriber (office comment bridge) uses the task/session IDs to look up
// the agent's last message and auto-post it as a task comment.
func (s *Service) publishAgentTurnComplete(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	s.publishAgentTurnCompleteForTurn(ctx, payload, "")
}

func (s *Service) publishAgentTurnCompleteForTurn(ctx context.Context, payload *lifecycle.AgentStreamEventPayload, turnID string) {
	if s.eventBus == nil || payload.TaskID == "" || payload.SessionID == "" {
		return
	}

	// Include the text if available (non-streaming agents flush into Data.Text).
	// For streaming agents this will be empty — the subscriber falls back to
	// querying the last session message from the DB.
	data := map[string]interface{}{
		metaKeyTaskID:         payload.TaskID,
		metaKeySessionID:      payload.SessionID,
		"agent_text":          payload.Data.Text,
		metaKeyAgentID:        payload.AgentID,
		metaKeyAgentProfileID: payload.AgentProfileID,
		"turn_id":             turnID,
	}
	if payload.ExecutionID != "" {
		data["agent_execution_id"] = payload.ExecutionID
	}
	if payload.RunID != "" {
		data["run_id"] = payload.RunID
	}
	if payload.RunSessionID != "" {
		data["run_session_id"] = payload.RunSessionID
	}
	if payload.RunAttempt > 0 {
		data["run_attempt"] = payload.RunAttempt
	}
	event := bus.NewEvent(events.AgentTurnMessageSaved, "orchestrator", data)
	if err := s.eventBus.Publish(ctx, events.AgentTurnMessageSaved, event); err != nil {
		s.logger.Warn("publish agent_turn_message_saved failed",
			zap.String("task_id", payload.TaskID),
			zap.Error(err))
	}
}

// handleStreamingEventKind is the shared implementation for streaming message and thinking events.
// appendFn appends content to an existing message; createFn creates a new streaming message.
func (s *Service) handleStreamingEventKind(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	kind string,
	appendFn func(context.Context, string, string) error,
	createFn func(context.Context, string, string, string, string, string, string) error,
) {
	if payload.SessionID == "" {
		return
	}
	if payload.Data.CanonicalProjection {
		s.publishCanonicalMessageEvent(ctx, payload)
		return
	}
	if payload.Data.Text == "" || s.messageCreator == nil {
		return
	}
	messageID := payload.Data.MessageID
	if messageID == "" {
		s.logger.Warn("streaming "+kind+" event missing message ID",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID))
		return
	}
	if payload.Data.IsAppend {
		s.appendStreamingChunk(ctx, kind, messageID, payload.TaskID, payload.Data.Text, appendFn)
		return
	}
	turnID := ""
	if payload.Data.ParentToolCallID != "" {
		var resolved bool
		turnID, resolved = s.resolvedOriginForSubagentEvent(ctx, payload, toolOwnershipChild)
		if !resolved {
			return
		}
	} else {
		turnID = s.getActiveTurnIDForStreamEvent(ctx, payload)
	}
	s.createStreamingChunk(
		withStreamRowEventTime(ctx, payload), kind, messageID, payload.TaskID, payload.Data.Text, payload.SessionID,
		turnID, payload.Data.ParentToolCallID, createFn,
	)
}

type canonicalMessageEventPublisher interface {
	PublishMessageEvent(context.Context, string, *models.Message, ...*models.ConversationMutationReceipt) error
}

type canonicalMessageReader interface {
	GetMessage(context.Context, string) (*models.Message, error)
}

// publishCanonicalMessageEvent announces a message that was already persisted
// by the durable delivery projector. The projector owns the canonical write;
// this notification only keeps connected clients current without duplicating
// that write through the legacy streaming-message path.
func (s *Service) publishCanonicalMessageEvent(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) {
	if payload == nil || payload.Data == nil || payload.Data.MessageID == "" || s.repo == nil {
		return
	}
	publisher, ok := s.messageCreator.(canonicalMessageEventPublisher)
	if !ok {
		return
	}
	reader, ok := s.repo.(canonicalMessageReader)
	if !ok {
		s.logger.Debug("canonical message reader is unavailable",
			zap.String("session_id", payload.SessionID),
			zap.String("message_id", payload.Data.MessageID))
		return
	}
	message, receipt, err := canonicalMessageNotification(ctx, reader, payload)
	if err != nil || message == nil {
		s.logger.Warn("failed to load canonical message for notification",
			zap.String("session_id", payload.SessionID),
			zap.String("message_id", payload.Data.MessageID),
			zap.Error(err))
		return
	}
	eventType := events.MessageUpdated
	if !payload.Data.IsAppend {
		eventType = events.MessageAdded
	}
	// The canonical commit already advanced the saved-output cursor.
	if receipt != nil {
		s.publishRecoverySummary(ctx, payload.SessionID)
	}
	if err := publisher.PublishMessageEvent(ctx, eventType, message, receipt); err != nil {
		s.logger.Warn("failed to publish canonical message notification",
			zap.String("session_id", payload.SessionID),
			zap.String("message_id", payload.Data.MessageID),
			zap.String("event_type", eventType),
			zap.Error(err))
	}
}

// handleMessageStreamingEvent handles streaming message events for real-time text updates.
// It creates a new message on first chunk (IsAppend=false) or appends to existing (IsAppend=true).
func (s *Service) handleMessageStreamingEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if len(payload.Data.ContentBlocks) > 0 && !payload.Data.CanonicalProjection {
		s.persistImageMessage(ctx, payload)
		return
	}
	s.handleStreamingEventKind(ctx, payload, "message",
		s.messageCreator.AppendAgentMessage,
		s.messageCreator.CreateAgentMessageStreaming)
}

func (s *Service) handleCopilotInterruptionStatus(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) {
	if payload == nil || payload.Data == nil || s.messageCreator == nil || payload.TaskID == "" ||
		payload.SessionID == "" || payload.ExecutionID == "" || payload.Data.Text == "" {
		return
	}
	noticeType := streams.CopilotInterruptionNoticeType(payload.Data.Data)
	if noticeType == "" {
		return
	}
	turnID := payload.Data.TurnID
	if turnID == "" {
		payload.Data.Type = "message_streaming"
		payload.Data.MessageType = string(v1.MessageTypeMessage)
		if payload.Data.MessageID == "" {
			payload.Data.MessageID = copilotInterruptionMessageID(
				payload.SessionID, payload.ExecutionID, payload.Data.PromptGeneration,
			)
		}
		s.handleMessageStreamingEvent(ctx, payload)
		return
	}
	messageID := copilotInterruptionMessageID(payload.SessionID, payload.ExecutionID, payload.Data.PromptGeneration)
	metadata := map[string]interface{}{
		"variant": streams.EventTypeCopilotInterruptionNotice,
		streams.AgentEventDataCopilotInterruptionNotice: noticeType,
	}
	if err := s.messageCreator.CreateSessionMessageIdempotent(
		ctx, messageID, payload.TaskID, payload.Data.Text, payload.SessionID,
		string(v1.MessageTypeStatus), turnID, metadata, false,
	); err != nil {
		s.logger.Error("failed to persist Copilot interruption status",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.Error(err))
	}
}

func copilotInterruptionMessageID(sessionID, executionID string, promptGeneration uint64) string {
	identity := fmt.Sprintf("%s\x00%s\x00%d", sessionID, executionID, promptGeneration)
	digest := sha256.Sum256([]byte(identity))
	return "copilot-interruption-" + hex.EncodeToString(digest[:16])
}

// handleThinkingStreamingEvent handles streaming thinking events for real-time reasoning updates.
// It creates a new thinking message on first chunk (IsAppend=false) or appends to existing (IsAppend=true).
func (s *Service) handleThinkingStreamingEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	s.handleStreamingEventKind(ctx, payload, "thinking message",
		s.messageCreator.AppendThinkingMessage,
		s.messageCreator.CreateThinkingMessageStreaming)
}

// handleToolUpdateEvent handles tool_update events and updates messages
func (s *Service) handleToolUpdateEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload.SessionID == "" {
		s.logger.Warn("missing session_id for tool_update",
			zap.String("task_id", payload.TaskID),
			zap.String("tool_call_id", payload.Data.ToolCallID))
		// See the matching comment in handleToolCallEvent: this guard
		// predates the subagent-context feature and must not silently
		// swallow the AC-2 skipped_no_identity counter.
		s.recordSubagentContextFromFrame(ctx, payload, "")
		return
	}
	if s.shouldDropCompletedExecutionStreamEvent(payload) {
		// See the matching guard in handleToolCallEvent: a dropped update can
		// be the subagent's final terminal frame, and must still settle the
		// durable row even though the message side is correctly ignored.
		s.recordSubagentContextFromFrame(ctx, payload, s.nonCreatingActiveTurnID(ctx, payload.SessionID))
		return
	}
	ownership := toolOwnershipUnknown
	historical := s.settledToolUpdate(ctx, payload)
	if historical {
		s.handleHistoricalToolUpdate(ctx, payload)
	} else {
		ownership = s.resolveToolUpdateOwnership(ctx, payload)
		if isTerminalToolStatus(payload.Data.ToolStatus) || payload.Data.ToolStatus == toolUpdateStatusUnknown {
			defer s.clearToolOwnership(
				payload.SessionID,
				payload.Data.ToolCallID,
				payload.ExecutionID,
			)
		}
		// A terminal update from a foreground tool can be the last substantive frame
		// after the provider has already announced foreground-idle. Its output still
		// belongs to the current prompt and therefore temporarily restores foreground
		// precedence until turn completion. Ownership comes from the initial tool
		// call; missing parent metadata on an incremental update cannot promote a
		// child or unknown tool to foreground.
		if isTerminalToolStatus(payload.Data.ToolStatus) &&
			(len(payload.Data.ToolCallContents) > 0 || (payload.Data.CanonicalProjection && payload.Data.ShellOutputHasContent)) &&
			ownership == toolOwnershipForeground &&
			s.markForegroundGenerating(payload.SessionID, payload.ExecutionID) {
			s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
		}

		// Background-work bookkeeping runs regardless of message persistence so
		// accounting remains available even when no messageCreator is wired.
		s.trackBackgroundToolUpdate(ctx, payload, ownership)
		originTurnID, originResolved := "", false
		if ownership == toolOwnershipChild || ownership == toolOwnershipBackground {
			originTurnID, originResolved = s.resolvedOriginForSubagentEvent(ctx, payload, ownership)
		}
		s.recordBackgroundWorkObservationFromToolPayloadWithOrigin(ctx, payload, originTurnID, originResolved, ownership)
	}

	s.persistToolUpdateMessageWithOwnership(ctx, payload, ownership)
}

// handleHistoricalToolUpdate preserves history, workload evidence, and late
// subagent context for a settled turn without waking the foreground, register
// new work, or clearing a reused successor's ownership.
func (s *Service) handleHistoricalToolUpdate(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) {
	if isTerminalToolStatus(payload.Data.ToolStatus) {
		s.finishHistoricalToolUpdate(ctx, payload)
	}
	s.recordSubagentContextFromFrame(ctx, payload, payload.Data.TurnID)
	s.recordBackgroundWorkObservationFromToolPayload(ctx, payload)
}

func (s *Service) finishHistoricalToolUpdate(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) {
	workID, kind := settledToolWorkloadIdentity(payload)
	removeWorkload := !suppressSettledToolWorkloadCleanup(payload)
	if !s.completeSettledToolActivity(
		payload.SessionID,
		payload.Data.ToolCallID,
		payload.ExecutionID,
		workID,
		kind,
		removeWorkload,
	) {
		return
	}
	s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
}

// persistToolUpdateMessage handles the message-persistence half of a
// tool_update event: updating (or fallback-creating) the tool call message and
// waking the session for a terminal update that belongs to an active turn.
// Split out of handleToolUpdateEvent to keep that function within the
// package's function-length limits; no behavior change.
func (s *Service) persistToolUpdateMessage(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	ownership := s.resolveToolUpdateOwnership(ctx, payload)
	s.persistToolUpdateMessageWithOwnership(ctx, payload, ownership)
}

func (s *Service) persistToolUpdateMessageWithOwnership(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	ownership toolOwnership,
) {
	// Determine message type from normalized payload for fallback creation
	msgType := toolKindToMessageType(payload.Data.Normalized)
	status := payload.Data.ToolStatus
	if !validToolUpdateStatus(status) {
		return
	}
	terminal := isTerminalToolStatus(status)
	historical := s.settledToolUpdate(ctx, payload)
	target := s.resolveToolUpdateTarget(ctx, payload, ownership, terminal)

	// Message persistence is optional (see SetMessageCreator); turn-id
	// resolution and subagent-context recording below must not depend on it.
	if s.messageCreator != nil {
		fallbackMsgType := msgType
		if historical || !target.allowFallbackCreation || (terminal && target.turnID == "") {
			// A late terminal update can update its existing card, but must not
			// create a message (and implicitly a turn) after the turn settled.
			fallbackMsgType = ""
		}
		if payload.Data.CanonicalProjection {
			s.publishCanonicalMessageEvent(ctx, payload)
		} else if err := s.messageCreator.UpdateToolCallMessage(
			withStreamRowEventTime(ctx, payload),
			payload.TaskID,
			payload.Data.ToolCallID,
			payload.Data.ParentToolCallID, // Pass parent for subagent nesting
			status,
			"", // result - no longer used, tool results in NormalizedPayload
			payload.SessionID,
			payload.Data.ToolTitle,  // Include title from update event
			target.turnID,           // Turn ID for fallback creation
			fallbackMsgType,         // Empty for settled terminal reconciliations
			payload.Data.Normalized, // Pass normalized tool data for message metadata
		); err != nil {
			s.logger.Warn("failed to update tool call message",
				zap.String("task_id", payload.TaskID),
				zap.String("tool_call_id", payload.Data.ToolCallID),
				zap.Error(err))
		}
	}
	if historical {
		return
	}
	s.recordSubagentContextFromFrame(ctx, payload, target.contextTurnID)

	// Terminal updates only wake an async turn that was established by prior
	// substantive output. A standalone terminal reconciliation belongs to the
	// already-settled turn that created the tool call.
	if terminal && status != stopReasonCancelled && target.turnID != "" &&
		ownership != toolOwnershipChild && ownership != toolOwnershipBackground {
		s.setSessionRunningForExecution(ctx, payload.TaskID, payload.SessionID, payload.ExecutionID)
	}
}

const (
	toolUpdateStatusRunning    = statusRunning
	toolUpdateStatusSuccess    = ciAutomationCheckSuccess
	toolUpdateStatusPending    = "pending"
	toolUpdateStatusInProgress = "in_progress"
	toolUpdateStatusUnknown    = "unknown"
)

func validToolUpdateStatus(status string) bool {
	switch status {
	case toolUpdateStatusRunning, agentEventComplete, agentEventCompleted, toolUpdateStatusSuccess,
		agentEventError, agentEventFailed, stopReasonCancelled, toolUpdateStatusPending,
		toolUpdateStatusInProgress, toolUpdateStatusUnknown:
		return true
	default:
		return false
	}
}

type toolOriginMessageReader interface {
	GetMessage(context.Context, string) (*models.Message, error)
	GetMessageByToolCallID(context.Context, string, string) (*models.Message, error)
}

type promptGenerationOwner interface {
	OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
}

// settledToolUpdate positively attributes a tool update to a completed turn
// already recorded for its canonical message. Such an update may refresh old
// history but must not start a turn, wake the session, or disturb a successor
// that reuses the same provider-local tool ID.
func (s *Service) settledToolUpdate(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) bool {
	if payload == nil || payload.Data == nil ||
		(payload.Data.Type != "" && payload.Data.Type != streams.EventTypeToolUpdate) || payload.SessionID == "" {
		return false
	}
	if payload.Data.ToolOriginResolved {
		if payload.Data.SettledToolUpdate {
			s.populateSettledToolUpdateTurn(ctx, payload)
		}
		return payload.Data.SettledToolUpdate
	}
	settled := s.resolveSettledToolUpdate(ctx, payload)
	payload.Data.ToolOriginResolved = true
	payload.Data.SettledToolUpdate = settled
	if settled {
		s.populateSettledToolUpdateTurn(ctx, payload)
	}
	return settled
}

func (s *Service) populateSettledToolUpdateTurn(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) {
	if payload == nil || payload.Data == nil || payload.Data.TurnID != "" || s.repo == nil {
		return
	}
	reader, ok := s.repo.(toolOriginMessageReader)
	if !ok {
		return
	}
	message, ok := lookupToolOriginMessage(ctx, reader, payload)
	if !ok {
		return
	}
	payload.Data.TurnID = message.TurnID
}

func (s *Service) resolveSettledToolUpdate(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) bool {
	if payload.Data.SettledToolUpdate {
		return true
	}
	if s.toolUpdateOwnedByCurrentGeneration(payload) || s.repo == nil {
		return false
	}
	reader, ok := s.repo.(toolOriginMessageReader)
	if !ok {
		return false
	}
	message, ok := lookupToolOriginMessage(ctx, reader, payload)
	if !ok || !s.settledToolOrigin(ctx, message, payload) {
		return false
	}
	if payload.Data.TurnID == "" {
		payload.Data.TurnID = message.TurnID
	}
	return true
}

func (s *Service) toolUpdateOwnedByCurrentGeneration(payload *lifecycle.AgentStreamEventPayload) bool {
	if payload.Data.PromptGeneration == 0 {
		return false
	}
	owner, ok := s.agentManager.(promptGenerationOwner)
	return ok && owner.OwnsPromptGeneration(payload.SessionID, payload.ExecutionID, payload.Data.PromptGeneration)
}

func lookupToolOriginMessage(
	ctx context.Context,
	reader toolOriginMessageReader,
	payload *lifecycle.AgentStreamEventPayload,
) (*models.Message, bool) {
	var message *models.Message
	var err error
	switch {
	case payload.Data.MessageID != "":
		message, err = reader.GetMessage(ctx, payload.Data.MessageID)
	case payload.Data.ToolCallID != "":
		message, err = reader.GetMessageByToolCallID(ctx, payload.SessionID, payload.Data.ToolCallID)
	default:
		return nil, false
	}
	if err != nil || message == nil || message.TaskSessionID != payload.SessionID || message.TurnID == "" {
		return nil, false
	}
	if payload.Data.TurnID != "" && payload.Data.TurnID != message.TurnID {
		return nil, false
	}
	return message, true
}

func (s *Service) settledToolOrigin(
	ctx context.Context,
	message *models.Message,
	payload *lifecycle.AgentStreamEventPayload,
) bool {
	turn, err := s.durableOriginTurn(ctx, message.TurnID)
	if err != nil || turn == nil || turn.TaskSessionID != message.TaskSessionID || turn.CompletedAt == nil {
		return false
	}
	return toolUpdateMatchesDeliveryBinding(message, turn, payload.Data.DeliveryStreamID)
}

func toolUpdateMatchesDeliveryBinding(message *models.Message, turn *models.Turn, streamID string) bool {
	if streamID == "" {
		return true
	}
	if recorded, _ := message.Metadata["delivery_stream_id"].(string); recorded != "" && recorded != streamID {
		return false
	}
	if turn.Metadata == nil {
		return true
	}
	recorded := models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart])
	return recorded == "" || recorded == streamID
}

type toolUpdateTarget struct {
	turnID                string
	contextTurnID         string
	allowFallbackCreation bool
}

func (s *Service) resolveToolUpdateTarget(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	ownership toolOwnership,
	terminal bool,
) toolUpdateTarget {
	if s.settledToolUpdate(ctx, payload) {
		return toolUpdateTarget{}
	}
	nonForeground := ownership == toolOwnershipChild || ownership == toolOwnershipBackground
	originTurnID, originResolved := "", false
	if nonForeground {
		originTurnID, originResolved = s.resolvedOriginForSubagentEvent(ctx, payload, ownership)
	}
	if nonForeground {
		if !originResolved {
			return toolUpdateTarget{}
		}
		return toolUpdateTarget{
			turnID:                originTurnID,
			contextTurnID:         originTurnID,
			allowFallbackCreation: !terminal,
		}
	}
	if terminal {
		return s.resolveTerminalToolUpdateTarget(ctx, payload)
	}
	if payload.Data.CanonicalProjection {
		// The canonical projector already persisted any card and its turn.
		turnID := s.nonCreatingActiveTurnID(ctx, payload.SessionID)
		return toolUpdateTarget{turnID: turnID, contextTurnID: turnID, allowFallbackCreation: true}
	}
	turnID := s.nonCreatingActiveTurnID(ctx, payload.SessionID)
	if s.messageCreator != nil {
		// Only message creation needs a turn to attach a fallback-created
		// card to, which is why this branch alone may lazily start one.
		// Recording subagent context must never create a turn merely to
		// label a row — see nonCreatingActiveTurnID.
		turnID = s.getActiveTurnIDForStreamEvent(ctx, payload)
	}
	return toolUpdateTarget{turnID: turnID, contextTurnID: turnID, allowFallbackCreation: true}
}

func (s *Service) resolveTerminalToolUpdateTarget(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) toolUpdateTarget {
	if isMonitorPresentationOnlyToolUpdate(payload) {
		return toolUpdateTarget{allowFallbackCreation: true}
	}
	turnID, err := s.peekActiveTurnID(ctx, payload.SessionID)
	if err != nil {
		s.logger.Warn("failed to look up active turn for terminal tool update",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.String("tool_call_id", payload.Data.ToolCallID),
			zap.Error(err))
		// Fail closed: without a confirmed active turn, this must be an
		// update-only reconciliation and cannot wake a settled session.
		turnID = ""
	}
	return toolUpdateTarget{
		turnID:                turnID,
		contextTurnID:         turnID,
		allowFallbackCreation: turnID != "",
	}
}

// suppressSettledToolWorkloadCleanup keeps a historical launch-card or
// presentation update from retiring a background workload that is still
// running. Its ownership card may still retire through the same matching lock.
func suppressSettledToolWorkloadCleanup(payload *lifecycle.AgentStreamEventPayload) bool {
	if isSubagentPresentationUpdate(payload) {
		return true
	}
	if normalized := payload.Data.Normalized; normalized != nil &&
		normalized.IsDetachedBackgroundLaunch() && normalized.IsVerifiedBackgroundWork() {
		return true
	}
	return false
}

// settledToolWorkloadIdentity extracts the workload identity a historical
// terminal update positively describes. Monitor presentation-only frames still
// carry the normalized task identity used by SetMonitorIdentity and
// backgroundWorkID, so they must not be treated as kind-only matches.
func settledToolWorkloadIdentity(
	payload *lifecycle.AgentStreamEventPayload,
) (string, streams.BackgroundWorkKind) {
	if payload == nil || payload.Data == nil {
		return "", ""
	}
	if observation := payload.Data.BackgroundWork; observation != nil {
		return observation.WorkID, observedSettledToolWorkloadKind(observation, payload.Data.Normalized)
	}
	normalized := payload.Data.Normalized
	if normalized == nil {
		return "", ""
	}
	work := normalized.BackgroundWork()
	if work == nil {
		return "", ""
	}
	return work.WorkID, work.Kind
}

func observedSettledToolWorkloadKind(
	observation *streams.WorkloadRunObservation,
	normalized *streams.NormalizedPayload,
) streams.BackgroundWorkKind {
	if kind := observedBackgroundWorkKind(observation.Kind); kind != "" {
		return kind
	}
	if normalized == nil {
		return ""
	}
	if work := normalized.BackgroundWork(); work != nil {
		return work.Kind
	}
	return ""
}

func observedBackgroundWorkKind(kind streams.WorkloadKind) streams.BackgroundWorkKind {
	switch kind {
	case streams.WorkloadKindShell:
		return streams.BackgroundWorkKindShell
	case streams.WorkloadKindSubagent:
		return streams.BackgroundWorkKindSubagent
	case streams.WorkloadKindMonitor:
		return streams.BackgroundWorkKindMonitor
	default:
		return ""
	}
}

// trackBackgroundToolUpdate maintains best-effort background accounting from a
// top-level tool_call_update: a terminal status clears the hold and the first
// recognizable non-terminal frame registers it. Child tool calls
// (ParentToolCallID set) are a subagent's own internal work, not a new
// background task, so they never touch the hold.
func (s *Service) trackBackgroundToolUpdate(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	ownership toolOwnership,
) {
	if ownership == toolOwnershipUnknown {
		return
	}
	if ownership == toolOwnershipChild && !childBackgroundWorkUpdate(payload) {
		return
	}
	if payload.Data.ToolStatus == toolUpdateStatusUnknown {
		if s.completeBackgroundTaskForExecution(
			payload.SessionID, payload.Data.ToolCallID, payload.ExecutionID,
		) {
			s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
		}
		return
	}
	if isTerminalToolStatus(payload.Data.ToolStatus) {
		// A detached launch card is terminal as a tool invocation, but the
		// launched workload remains active until a provider background-complete
		// signal arrives. Monitor terminal payloads are no longer classified as
		// active, and synchronous subagents do not carry IsAsync.
		if normalizedIsDetachedLaunch(payload.Data.Normalized) {
			// Only the original async-launch result attests a new child.
			// Settlement and resume updates describe its card, not liveness.
			if isSubagentPresentationUpdate(payload) {
				return
			}
			kind := backgroundWorkKind(payload.Data.Normalized)
			// Only attest the parked projection for a workload whose provider
			// can confirm later liveness on this connection. An identified but
			// unverified launch stays inspectable without claiming to be live.
			if kind == streams.BackgroundWorkKindShell && payload.Data.Normalized.IsVerifiedBackgroundWork() {
				// Waiting-attribution spec (docs/specs/disambiguate-waiting):
				// this is the recognised condition for "a detached
				// background-shell launch happened during this turn" — the
				// same terminal, Detached=true shape stampBackgroundShellWork
				// stamps in agentctl. Subagent/monitor kinds are unrelated to
				// the parked projection.
				s.setObservedDetachedLaunch(payload.SessionID)
			}
			if !payload.Data.Normalized.IsVerifiedBackgroundWork() {
				if s.completeBackgroundTaskForExecution(
					payload.SessionID, payload.Data.ToolCallID, payload.ExecutionID,
				) {
					s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
				}
				return
			}
			if s.registerBackgroundWorkKind(
				payload.SessionID,
				payload.Data.ToolCallID,
				payload.ExecutionID,
				backgroundWorkID(payload.Data.Normalized),
				kind,
			) && kind == streams.BackgroundWorkKindSubagent {
				s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
			}
			return
		}
		// A finished top-level background task no longer holds the turn open.
		// Once none remain, the foreground is no longer "waiting on background".
		// Cleared by tool-call ID membership rather than by re-classifying the
		// terminal payload: adapters that rebuild Normalized per update (or drop
		// the Background flag on the terminal frame) would otherwise never match,
		// leaving the session permanently "not generating" for the rest of the
		// turn. completeBackgroundTask is a no-op for IDs that were never
		// registered, so this cannot clear a still-outstanding background task.
		if s.completeBackgroundTaskForExecution(
			payload.SessionID, payload.Data.ToolCallID, payload.ExecutionID,
		) {
			s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
		}
		return
	}
	if s.hasBackgroundTask(
		payload.SessionID,
		payload.Data.ToolCallID,
		payload.ExecutionID,
	) {
		return
	}
	if ownership == toolOwnershipForeground {
		if s.markForegroundGenerating(payload.SessionID, payload.ExecutionID) {
			s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
		}
		return
	}
	// Both of Claude's background shapes only become recognizable on a
	// tool_call_update — the run_in_background flag and command are streamed
	// after the initial (empty) tool_call, and the Monitor view is seeded on its
	// registration update — so a non-terminal update is the first frame where the
	// classifier can see them. Register only on that first recognition:
	// re-registering on later updates would re-set `yielded` and clobber a
	// foreground stream that meanwhile marked the turn generating again. An
	// explicitly unverified launch never registers a background hold.
	if payload.Data.Normalized == nil || !payload.Data.Normalized.IsVerifiedBackgroundWork() {
		return
	}
	kind := backgroundWorkKind(payload.Data.Normalized)
	if kind == "" {
		return
	}
	if s.registerBackgroundWorkKind(
		payload.SessionID,
		payload.Data.ToolCallID,
		payload.ExecutionID,
		backgroundWorkID(payload.Data.Normalized),
		kind,
	) && kind == streams.BackgroundWorkKindSubagent {
		s.publishForegroundActivityChanged(ctx, payload.TaskID, payload.SessionID)
	}
}

func childBackgroundWorkUpdate(payload *lifecycle.AgentStreamEventPayload) bool {
	if payload == nil || payload.Data == nil {
		return false
	}
	if payload.Data.BackgroundWork != nil {
		return true
	}
	return payload.Data.Normalized != nil && payload.Data.Normalized.BackgroundWork() != nil
}

// resolveToolUpdateOwnership preserves the ownership established by the
// initial tool_call. Some ACP providers temporarily omit parent metadata on
// incremental child updates; absence is not positive evidence of foreground
// work. A normalized background shape is explicit enough to reclassify an
// initially incomplete top-level call, and the durable subagent invocation
// binding recognizes a launch update by its own tool ID after volatile
// tracking has cleared, while a genuinely unknown update preserves the
// current activity.
func (s *Service) resolveToolUpdateOwnership(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) toolOwnership {
	if payload.Data.ParentToolCallID != "" {
		s.recordToolOwnership(
			payload.SessionID,
			payload.Data.ToolCallID,
			payload.ExecutionID,
			toolOwnershipChild,
		)
		return toolOwnershipChild
	}
	if normalizedIsBackgroundTask(payload.Data.Normalized) || terminalBackgroundWorkToolUpdate(payload) {
		s.recordToolOwnership(
			payload.SessionID,
			payload.Data.ToolCallID,
			payload.ExecutionID,
			toolOwnershipBackground,
		)
		return toolOwnershipBackground
	}
	if invocation, err := s.durableSubagentInvocation(ctx, payload, payload.Data.ToolCallID); err == nil && invocation != nil {
		s.recordToolOwnership(
			payload.SessionID,
			payload.Data.ToolCallID,
			payload.ExecutionID,
			toolOwnershipBackground,
		)
		return toolOwnershipBackground
	}
	return s.toolOwnership(payload.SessionID, payload.Data.ToolCallID, payload.ExecutionID)
}

func (s *Service) classifyToolCallOwnership(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) toolOwnership {
	if payload.Data.ParentToolCallID != "" {
		return toolOwnershipChild
	}
	if normalizedIsBackgroundTask(payload.Data.Normalized) || terminalBackgroundWorkToolUpdate(payload) {
		return toolOwnershipBackground
	}
	if invocation, err := s.durableSubagentInvocation(ctx, payload, payload.Data.ToolCallID); err == nil && invocation != nil {
		return toolOwnershipBackground
	}
	return toolOwnershipForeground
}

type durableSubagentContextReader interface {
	GetSubagentContextByCall(ctx context.Context, sessionID, executionID, toolCallID string) (*models.SubagentContext, error)
}

type turnByIDReader interface {
	GetTurn(ctx context.Context, id string) (*models.Turn, error)
}

func (s *Service) durableSubagentInvocation(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	toolCallID string,
) (*models.SubagentContext, error) {
	if s.repo == nil || payload == nil || payload.Data == nil ||
		payload.SessionID == "" || toolCallID == "" {
		return nil, nil
	}
	reader, ok := s.repo.(durableSubagentContextReader)
	if !ok {
		return nil, nil
	}
	invocation, err := reader.GetSubagentContextByCall(
		ctx, payload.SessionID, payload.ExecutionID, toolCallID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to load durable subagent invocation",
				zap.String("session_id", payload.SessionID),
				zap.String("execution_id", payload.ExecutionID),
				zap.String("tool_call_id", toolCallID),
				zap.Error(err))
		}
		return nil, err
	}
	return invocation, nil
}

// resolvedOriginForSubagentEvent resolves the original turn for a child or
// launch frame without borrowing the latest active turn. Missing, unbound, or
// conflicting durable bindings stay unresolved.
func (s *Service) resolvedOriginForSubagentEvent(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	ownership toolOwnership,
) (string, bool) {
	if payload == nil || payload.Data == nil || payload.SessionID == "" {
		return "", false
	}
	switch ownership {
	case toolOwnershipChild:
		invocation, err := s.durableSubagentInvocation(ctx, payload, payload.Data.ParentToolCallID)
		if err != nil || invocation == nil || invocation.TurnID == nil {
			return "", false
		}
		return s.validatedDurableOriginTurn(
			ctx, payload.SessionID, *invocation.TurnID, payload.Data.TurnID,
		)
	case toolOwnershipBackground:
		invocation, err := s.durableSubagentInvocation(ctx, payload, payload.Data.ToolCallID)
		if err != nil {
			return "", false
		}
		if invocation != nil {
			if invocation.TurnID == nil {
				return "", false
			}
			return s.validatedDurableOriginTurn(
				ctx, payload.SessionID, *invocation.TurnID, payload.Data.TurnID,
			)
		}
		activeTurnID := s.nonCreatingActiveTurnID(ctx, payload.SessionID)
		if activeTurnID == "" {
			return "", false
		}
		return s.validatedDurableOriginTurn(
			ctx, payload.SessionID, activeTurnID, payload.Data.TurnID,
		)
	default:
		return "", false
	}
}

func (s *Service) durableOriginTurn(ctx context.Context, turnID string) (*models.Turn, error) {
	if reader, ok := s.repo.(turnByIDReader); ok {
		return reader.GetTurn(ctx, turnID)
	}
	if s.turnService != nil {
		return s.turnService.GetTurn(ctx, turnID)
	}
	return nil, nil
}

func (s *Service) validatedDurableOriginTurn(
	ctx context.Context,
	sessionID, turnID, requestedTurnID string,
) (string, bool) {
	if turnID == "" || (requestedTurnID != "" && requestedTurnID != turnID) {
		return "", false
	}
	turn, err := s.durableOriginTurn(ctx, turnID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) && s.logger != nil {
			s.logger.Warn("failed to validate durable subagent origin turn",
				zap.String("session_id", sessionID),
				zap.String("turn_id", turnID),
				zap.Error(err))
		}
		return "", false
	}
	if turn == nil || turn.TaskSessionID != sessionID {
		return "", false
	}
	return turnID, true
}

// terminalBackgroundWorkToolUpdate reports whether a tool update carries a
// typed terminal workload observation for its own call. The launch tool's
// earlier terminal result clears ownership, so the later job-end frame needs
// this explicit evidence to reach the registration that still holds the turn
// open. The source-call check keeps a mismatched observation from retiring a
// different job.
func terminalBackgroundWorkToolUpdate(payload *lifecycle.AgentStreamEventPayload) bool {
	observation := payload.Data.BackgroundWork
	if observation == nil || !observation.State.IsTerminal() || payload.Data.ToolCallID == "" {
		return false
	}
	return observation.SourceCallID == "" || observation.SourceCallID == payload.Data.ToolCallID
}

func backgroundWorkID(payload *streams.NormalizedPayload) string {
	if payload == nil {
		return ""
	}
	if background := payload.BackgroundWork(); background != nil {
		return background.WorkID
	}
	if subagent := payload.SubagentTask(); subagent != nil {
		return subagent.AgentID
	}
	if monitor := payload.Monitor(); monitor != nil {
		return monitor.TaskID
	}
	return ""
}

func backgroundWorkKind(payload *streams.NormalizedPayload) streams.BackgroundWorkKind {
	if payload == nil || payload.BackgroundWork() == nil {
		return ""
	}
	return payload.BackgroundWork().Kind
}

// subagentStatusAsyncLaunched is the subagent status carried only by the
// original launch result of a detached Claude subagent.
const subagentStatusAsyncLaunched = "async_launched"

// isSubagentPresentationUpdate reports whether a terminal tool update only
// re-presents a detached subagent card (settlement or resume) rather than
// attesting its launch. Such updates must not record or publish background
// work, because they carry no tool title and describe an existing child.
func isSubagentPresentationUpdate(payload *lifecycle.AgentStreamEventPayload) bool {
	if !isTerminalToolStatus(payload.Data.ToolStatus) || !normalizedIsDetachedLaunch(payload.Data.Normalized) {
		return false
	}
	if backgroundWorkKind(payload.Data.Normalized) != streams.BackgroundWorkKindSubagent {
		return false
	}
	subagent := payload.Data.Normalized.SubagentTask()
	return subagent == nil || subagent.Status != subagentStatusAsyncLaunched
}

// isTerminalToolStatus reports whether a tool_update status marks the tool call
// as finished (successfully, in error, or cancelled).
func isTerminalToolStatus(status string) bool {
	switch status {
	case agentEventComplete, agentEventCompleted, "success", agentEventError, agentEventFailed, "cancelled":
		return true
	default:
		return false
	}
}

// recordSubagentContextFromFrame persists a durable relational record of a
// subagent (Task tool) invocation when this frame's normalized payload is a
// recognized subagent_task. No-op when subagentContexts is unwired, when the
// frame isn't a subagent_task, or when the normalizer hasn't yet attached the
// typed payload (the initial tool_call for Claude/OpenCode carries none —
// recognition happens on a later tool_call_update, see AC-1a). turnID is
// whatever the call site already resolved; this helper never re-derives one.
//
// payload.SessionID is the Kandev task session id despite the
// agentSessionID-shaped naming downstream: messageCreatorAdapter passes the
// same value into CreateMessageRequest.TaskSessionID
// (internal/backendapp/adapters.go:879).
func (s *Service) recordSubagentContextFromFrame(ctx context.Context, payload *lifecycle.AgentStreamEventPayload, turnID string) {
	if s.subagentContexts == nil || payload == nil || payload.Data == nil {
		return
	}
	normalized := payload.Data.Normalized
	if normalized == nil || normalized.Kind() != streams.ToolKindSubagentTask {
		return
	}
	subagentTask := normalized.SubagentTask()
	if subagentTask == nil {
		return
	}
	s.subagentContexts.RecordSubagentContext(ctx, taskservice.RecordSubagentContextRequest{
		TaskSessionID:    payload.SessionID,
		TaskID:           payload.TaskID,
		TurnID:           turnID,
		ToolCallID:       payload.Data.ToolCallID,
		ParentToolCallID: payload.Data.ParentToolCallID,
		ExecutionID:      payload.ExecutionID,
		ToolStatus:       payload.Data.ToolStatus,
		Payload:          subagentTask,
		ObservedAt:       time.Now().UTC(),
	})
}

// nonCreatingActiveTurnID resolves sessionID's active turn without ever
// starting one — unlike getActiveTurnID, whose doc comment explains it
// lazily starts a turn "even in edge cases like resumed sessions". Every
// caller here uses the result only to label a subagent-context row, never to
// attach a message, so recording an observation must never itself mutate
// state by creating a durable turn as a side effect. A lookup error is
// treated as "no turn known", matching the fail-closed pattern already used
// for terminal tool updates below.
func (s *Service) nonCreatingActiveTurnID(ctx context.Context, sessionID string) string {
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil {
		return ""
	}
	return turnID
}

func (s *Service) shouldDropCompletedExecutionStreamEvent(payload *lifecycle.AgentStreamEventPayload) bool {
	if payload == nil || payload.ExecutionID == "" || payload.SessionID == "" {
		return false
	}
	if !s.isExecutionCompleted(payload.SessionID, payload.ExecutionID) {
		return false
	}
	s.logger.Debug("ignoring stream event from completed execution",
		zap.String("task_id", payload.TaskID),
		zap.String("session_id", payload.SessionID),
		zap.String("agent_execution_id", payload.ExecutionID))
	return true
}

// updateTaskSessionState transitions a session to nextState with guard checks.
// When a preloadedSession is provided, its State is used for guard conditions (terminal-state
// check, same-state check). This is an optimistic fast-path: between load and check another
// goroutine may have changed the state in the DB. Production repositories use
// an expected-state compare-and-set so a delayed writer cannot revive a terminal session.
// Returns the session row after a successful write (refreshed from DB when possible); callers
// that need authoritative UpdatedAt should use the return value, not the preloaded input.
func (s *Service) updateTaskSessionState(ctx context.Context, taskID, sessionID string, nextState models.TaskSessionState, errorMessage string, allowWakeFromWaiting bool, preloadedSession ...*models.TaskSession) *models.TaskSession {
	updated, _ := s.updateTaskSessionStateWithHook(
		ctx, taskID, sessionID, nextState, errorMessage, allowWakeFromWaiting, nil, preloadedSession...,
	)
	return updated
}

// updateTaskSessionStateWithHook is updateTaskSessionState with an optional
// callback that runs only after the state CAS succeeds and before the state
// change is published. It lets a caller attach state-specific UI metadata
// without creating it when a concurrent terminal transition won the race.
func (s *Service) updateTaskSessionStateWithHook(
	ctx context.Context,
	taskID, sessionID string,
	nextState models.TaskSessionState,
	errorMessage string,
	allowWakeFromWaiting bool,
	onChanged func(),
	preloadedSession ...*models.TaskSession,
) (*models.TaskSession, bool) {
	if isTerminalSessionState(nextState) && s.messageQueue != nil {
		heldSessionID, _ := ctx.Value(sessionPromptAdmissionContextKey{}).(string)
		if heldSessionID != sessionID {
			var updated *models.TaskSession
			var changed bool
			err := s.withSessionPromptAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
				updated, changed = s.updateTaskSessionStateWithHook(
					admittedCtx,
					taskID,
					sessionID,
					nextState,
					errorMessage,
					allowWakeFromWaiting,
					onChanged,
				)
				return nil
			})
			if err != nil {
				return nil, false
			}
			return updated, changed
		}
	}
	var session *models.TaskSession
	if len(preloadedSession) > 0 && preloadedSession[0] != nil {
		session = preloadedSession[0]
	} else {
		var err error
		session, err = s.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return nil, false
		}
	}
	if session.State == models.TaskSessionStateWaitingForInput && nextState == models.TaskSessionStateRunning && !allowWakeFromWaiting {
		return session, false
	}
	oldState := session.State
	switch session.State {
	case models.TaskSessionStateCompleted, models.TaskSessionStateFailed, models.TaskSessionStateCancelled:
		return session, false
	}
	if session.State == nextState {
		return session, false
	}
	session, authoritativeUpdatedAt, changed := s.persistTaskSessionState(
		ctx, sessionID, session, nextState, errorMessage,
	)
	if !changed {
		return session, false
	}
	if onChanged != nil {
		onChanged()
	}
	if isTerminalSessionState(nextState) {
		s.resetMidTurnFailoverChain(sessionID)
		if err := s.expireTerminalClarificationWaiters(ctx, sessionID); err != nil {
			s.logger.Error("failed to expire clarification on terminal session; response claims remain quarantined",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}
	// Entering STARTING/RUNNING records a recovery attempt. The durable warning
	// remains until the session accepts a prompt.
	if nextState == models.TaskSessionStateStarting || nextState == models.TaskSessionStateRunning {
		s.clearTaskAutoStartFailedMarker(ctx, taskID)
	}
	if authoritativeUpdatedAt == nil {
		s.logger.Warn("skipping session state_changed publish; could not read authoritative updated_at",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("new_state", string(nextState)))
	} else {
		s.logger.Debug("task session state updated",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("old_state", string(oldState)),
			zap.String("new_state", string(nextState)))
		s.publishTaskSessionStateChanged(ctx, taskID, sessionID, oldState, nextState, errorMessage, authoritativeUpdatedAt, session)
	}

	s.republishTaskActivityOnSettle(ctx, taskID, oldState, nextState)

	// Parked-projection terms 1 and 3 (spec docs/specs/disambiguate-waiting/spec.md,
	// D2/D8): this is the single chokepoint every session-state transition
	// passes through, so it covers entering WAITING_FOR_INPUT (synchronous
	// first sample, AC-21) and leaving it (immediate clear, AC-68) regardless
	// of which of this function's many call sites drove the transition.
	s.onSessionStateChangedForParkedProjection(ctx, taskID, sessionID, oldState, nextState)
	if isTerminalSessionState(nextState) {
		s.settleOpenBackgroundWork(ctx, sessionID)
	}

	// Auto-promote another session to primary when the current primary enters a terminal state
	s.maybePromotePrimary(ctx, taskID, sessionID, nextState)
	return session, true
}

// republishTaskActivityOnSettle recomputes the task-level MOST-ACTIVE-WINS
// activity aggregate when a session leaves the generating-capable RUNNING state.
// On agent completion the turn-activity record is retired (detached) while the
// session is still RUNNING, then the session settles to WAITING_FOR_INPUT (or a
// terminal state) without a task-level republish. A detached record safely
// defaults to "generating" (turn_activity.go isForegroundTurnGenerating), so the
// last cached task aggregate stays "generating" and the sidebar/board spinner
// never clears. Republishing off the settled session list corrects the aggregate
// (the completed session is no longer RUNNING, so it drops out); the call is
// deduplicated by the task service and is a no-op when unchanged.
func (s *Service) republishTaskActivityOnSettle(
	ctx context.Context,
	taskID string,
	oldState, nextState models.TaskSessionState,
) {
	if oldState != models.TaskSessionStateRunning || nextState == models.TaskSessionStateRunning {
		return
	}
	s.publishTaskActivityIfChanged(ctx, taskID)
}

func (s *Service) persistTaskSessionState(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	nextState models.TaskSessionState,
	errorMessage string,
) (*models.TaskSession, *time.Time, bool) {
	priorState := session.State
	if updater, ok := s.repo.(conditionalTaskSessionStateUpdater); ok {
		changed, updatedAt, err := updater.UpdateTaskSessionStateIfCurrent(
			ctx, sessionID, session.State, nextState, errorMessage,
		)
		if err != nil {
			s.logTaskSessionStateWriteError(sessionID, nextState, err)
			return session, nil, false
		}
		if !changed {
			return s.refreshTaskSessionOr(ctx, sessionID, session), nil, false
		}
		persisted := taskSessionAfterStateWrite(session, nextState, errorMessage, updatedAt)
		persisted = s.refreshTaskSessionOr(ctx, sessionID, persisted)
		t := updatedAt.UTC()
		s.releaseCeilingIfLeftPopulation(sessionID, priorState, nextState)
		return persisted, &t, true
	}

	if err := s.repo.UpdateTaskSessionState(ctx, sessionID, nextState, errorMessage); err != nil {
		s.logTaskSessionStateWriteError(sessionID, nextState, err)
		return session, nil, false
	}
	refreshed := s.refreshTaskSessionOr(ctx, sessionID, session)
	s.releaseCeilingIfLeftPopulation(sessionID, priorState, nextState)
	if refreshed.UpdatedAt.IsZero() {
		return refreshed, nil, true
	}
	t := refreshed.UpdatedAt.UTC()
	return refreshed, &t, true
}

func (s *Service) refreshTaskSessionOr(
	ctx context.Context,
	sessionID string,
	fallback *models.TaskSession,
) *models.TaskSession {
	refreshed, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || refreshed == nil {
		return fallback
	}
	return refreshed
}

func (s *Service) logTaskSessionStateWriteError(
	sessionID string,
	nextState models.TaskSessionState,
	err error,
) {
	s.logger.Error("failed to update task session state",
		zap.String("session_id", sessionID),
		zap.String("state", string(nextState)),
		zap.Error(err))
}

// transitionTaskSessionState performs the strict state transition used by
// coordinator stop. It always reads current state, surfaces persistence/read
// failures, and publishes the accepted transition before returning.
func (s *Service) transitionTaskSessionState(
	ctx context.Context,
	taskID, sessionID string,
	expectedState *models.TaskSessionState,
	nextState models.TaskSessionState,
	errorMessage string,
	onChanged func(),
) (bool, models.TaskSessionState, error) {
	if isTerminalSessionState(nextState) && s.messageQueue != nil {
		heldSessionID, _ := ctx.Value(sessionPromptAdmissionContextKey{}).(string)
		if heldSessionID != sessionID {
			var changed bool
			var finalState models.TaskSessionState
			var err error
			err = s.withSessionPromptAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
				changed, finalState, err = s.transitionTaskSessionState(
					admittedCtx,
					taskID,
					sessionID,
					expectedState,
					nextState,
					errorMessage,
					onChanged,
				)
				return err
			})
			return changed, finalState, err
		}
	}
	launchFailureSession, hasLaunchFailureOwnership := executor.WorkflowLaunchFailureOwnershipFromContext(ctx)
	launchFailureTransition := nextState == models.TaskSessionStateFailed && hasLaunchFailureOwnership &&
		launchFailureSession.ID == sessionID
	ctx, releaseLaunchFailureGuard, ownsLaunchFailureGuard := s.lockLaunchFailureTransition(
		ctx, sessionID, launchFailureTransition,
	)
	defer releaseLaunchFailureGuard()
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, "", fmt.Errorf("get session before state transition: %w", err)
	}
	if session == nil {
		return false, "", fmt.Errorf("get session before state transition: session %q is nil", sessionID)
	}
	if launchFailureTransition {
		expectedState, err = launchFailureExpectedState(sessionID, launchFailureSession, session)
		if err != nil {
			return false, session.State, err
		}
	}
	if expectedState != nil && session.State != *expectedState {
		return false, session.State, nil
	}
	if isTerminalSessionState(session.State) || session.State == nextState {
		return false, session.State, nil
	}

	oldState := session.State
	var changed bool
	var refreshed *models.TaskSession
	var authoritativeUpdatedAt *time.Time
	if launchFailureTransition {
		changed, refreshed, authoritativeUpdatedAt, err = s.persistLaunchFailureTaskSessionState(
			ctx, taskID, sessionID, launchFailureSession, session, errorMessage,
		)
	} else {
		changed, refreshed, authoritativeUpdatedAt, err = s.persistStrictTaskSessionState(
			ctx, sessionID, session, nextState, errorMessage,
		)
	}
	releaseLaunchFailureGuard()
	if ownsLaunchFailureGuard {
		ctx = withoutWorkflowProfileSwitchGuard(ctx)
	}
	if err != nil {
		return false, oldState, err
	}
	if !changed {
		return false, refreshed.State, nil
	}
	if onChanged != nil {
		onChanged()
		// The hook may persist state-specific metadata after the state CAS. Read
		// the row again so the state event carries that metadata to projections.
		// Without this refresh, the event publishes the pre-hook snapshot and a
		// typed launch error can be durable but invisible in the task summary.
		refreshed = s.refreshTaskSessionOr(ctx, sessionID, refreshed)
	}
	s.publishAcceptedTaskSessionState(
		ctx,
		taskID,
		sessionID,
		oldState,
		nextState,
		errorMessage,
		authoritativeUpdatedAt,
		refreshed,
	)
	return true, nextState, nil
}

func (s *Service) lockLaunchFailureTransition(
	ctx context.Context,
	sessionID string,
	ownsLaunchFailure bool,
) (context.Context, func(), bool) {
	if !ownsLaunchFailure || workflowProfileSwitchGuardIsHeld(ctx, sessionID) ||
		executionReplacementStopOwnerGuardHeldForSession(ctx, sessionID) {
		return ctx, func() {}, false
	}
	guard, release := s.acquireCancelInFlightGuard(sessionID)
	guard.Lock()
	locked := true
	releaseGuard := func() {
		if !locked {
			return
		}
		locked = false
		guard.Unlock()
		release()
	}
	return withWorkflowProfileSwitchGuardHeld(ctx, sessionID, ""), releaseGuard, true
}

func launchFailureExpectedState(
	sessionID string,
	launchSession, currentSession *models.TaskSession,
) (*models.TaskSessionState, error) {
	if models.WorkflowParkingSupersedesLaunch(launchSession, currentSession, launchSession.State) {
		return nil, &executor.SessionStateSwitchedError{SessionID: sessionID, State: currentSession.State}
	}
	expected := launchSession.State
	return &expected, nil
}

type resumeStateAttemptUpdater interface {
	UpdateTaskSessionResumeStateIfCurrentAttempt(
		context.Context,
		string,
		string,
		string,
		models.TaskSessionState,
		models.TaskSessionState,
		string,
		bool,
		bool,
		bool,
		interface{},
	) (bool, time.Time, error)
}

// rollbackResumeFailureIfCurrentAttempt restores a failed resume only while
// its startup attempt still owns STARTING, then publishes that committed
// transition through the normal session event path.
func (s *Service) rollbackResumeFailureIfCurrentAttempt(
	ctx context.Context,
	request executor.ResumeFailureRollbackRequest,
) (bool, error) {
	if s.messageQueue != nil {
		heldSessionID, _ := ctx.Value(sessionPromptAdmissionContextKey{}).(string)
		if heldSessionID != request.SessionID {
			var changed bool
			var rollbackErr error
			err := s.withSessionPromptAdmission(ctx, request.SessionID, func(admittedCtx context.Context) error {
				changed, rollbackErr = s.rollbackResumeFailureIfCurrentAttempt(admittedCtx, request)
				return rollbackErr
			})
			if rollbackErr != nil {
				return changed, rollbackErr
			}
			return changed, err
		}
	}

	return s.rollbackResumeFailureAdmitted(ctx, request)
}

func (s *Service) rollbackResumeFailureAdmitted(
	ctx context.Context,
	request executor.ResumeFailureRollbackRequest,
) (bool, error) {
	current, err := s.repo.GetTaskSession(ctx, request.SessionID)
	if err != nil {
		return false, fmt.Errorf("get session before resume rollback: %w", err)
	}
	if current == nil {
		return false, fmt.Errorf("get session before resume rollback: session %q is nil", request.SessionID)
	}
	if current.State != request.ExpectedState {
		return false, nil
	}
	updater, ok := s.repo.(resumeStateAttemptUpdater)
	if !ok {
		return false, fmt.Errorf("session repository does not support attempt-fenced resume rollback")
	}
	var restore bool
	var snapshotPresent bool
	var snapshotValue interface{}
	if request.CredentialSnapshot != nil {
		restore = true
		snapshotPresent = request.CredentialSnapshot.Present
		snapshotValue = request.CredentialSnapshot.Value
	}
	changed, updatedAt, err := updater.UpdateTaskSessionResumeStateIfCurrentAttempt(
		ctx,
		request.TaskID,
		request.SessionID,
		request.AttemptID,
		request.ExpectedState,
		request.NextState,
		request.ErrorMessage,
		true,
		restore,
		snapshotPresent,
		snapshotValue,
	)
	if err != nil || !changed {
		return changed, err
	}
	s.releaseCeilingReservation(request.SessionID)
	updatedAt = updatedAt.UTC()
	fallback := taskSessionAfterStateWrite(current, request.NextState, request.ErrorMessage, updatedAt)
	if restore {
		fallback.Metadata = cloneSessionMetadata(current.Metadata)
		if snapshotPresent {
			fallback.Metadata[models.SessionMetaKeyGitCredentialSnapshot] = snapshotValue
		} else {
			delete(fallback.Metadata, models.SessionMetaKeyGitCredentialSnapshot)
		}
	}
	refreshed := s.refreshTaskSessionOr(ctx, request.SessionID, fallback)
	s.publishAcceptedTaskSessionState(
		ctx,
		request.TaskID,
		request.SessionID,
		request.ExpectedState,
		request.NextState,
		request.ErrorMessage,
		&updatedAt,
		refreshed,
	)
	return true, nil
}

func cloneSessionMetadata(metadata map[string]interface{}) map[string]interface{} {
	if metadata == nil {
		return make(map[string]interface{})
	}
	clone := make(map[string]interface{}, len(metadata))
	for key, value := range metadata {
		clone[key] = value
	}
	return clone
}

// transitionBootstrapFailure commits the typed error and FAILED state through
// the repository's execution-fenced boundary before publishing the accepted
// transition. The prompt admission guard serializes this terminal settlement
// with queued prompt dispatches just like the ordinary transition path.
func (s *Service) transitionBootstrapFailure(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	expectedState models.TaskSessionState,
	expectedStamp string,
	expectedStartAttemptID string,
	errorValue models.LastAgentError,
) (bool, models.TaskSessionState, error) {
	if s.messageQueue != nil {
		heldSessionID, _ := ctx.Value(sessionPromptAdmissionContextKey{}).(string)
		if heldSessionID != sessionID {
			var changed bool
			var finalState models.TaskSessionState
			var err error
			err = s.withSessionPromptAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
				changed, finalState, err = s.transitionBootstrapFailure(
					admittedCtx,
					taskID,
					sessionID,
					agentExecutionID,
					expectedState,
					expectedStamp,
					expectedStartAttemptID,
					errorValue,
				)
				return err
			})
			return changed, finalState, err
		}
	}
	if errorValue.TurnID == "" {
		errorValue.TurnID = bootstrapFailureTurnIDFromContext(ctx)
		if errorValue.TurnID == "" {
			turnID, err := s.peekActiveTurnID(ctx, sessionID)
			if err != nil {
				return false, expectedState, fmt.Errorf("look up failed bootstrap turn: %w", err)
			}
			errorValue.TurnID = turnID
		}
	}

	var changed bool
	var updatedAt time.Time
	var err error
	if expectedStartAttemptID != "" {
		committer, ok := s.repo.(bootstrapFailureAttemptCommitter)
		if !ok {
			return false, expectedState, fmt.Errorf(
				"bootstrap failure requires a startup-attempt-fenced repository commit",
			)
		}
		changed, updatedAt, err = committer.CommitBootstrapFailureIfCurrentAttempt(
			ctx, taskID, sessionID, agentExecutionID, expectedState, expectedStamp, expectedStartAttemptID, errorValue,
		)
	} else {
		committer, ok := s.repo.(bootstrapFailureCommitter)
		if !ok {
			return false, expectedState, fmt.Errorf(
				"bootstrap failure requires an execution-fenced repository commit",
			)
		}
		changed, updatedAt, err = committer.CommitBootstrapFailureIfCurrentExecution(
			ctx, taskID, sessionID, agentExecutionID, expectedState, expectedStamp, errorValue,
		)
	}
	if err != nil || !changed {
		return changed, expectedState, err
	}
	refreshed, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return true, models.TaskSessionStateFailed, fmt.Errorf("get session after bootstrap failure commit: %w", err)
	}
	if refreshed == nil {
		return true, models.TaskSessionStateFailed, fmt.Errorf("get session after bootstrap failure commit: session %q is nil", sessionID)
	}
	messageErr := s.persistBootstrapFailureMessage(ctx, taskID, sessionID, agentExecutionID, errorValue)
	authoritativeUpdatedAt := updatedAt.UTC()
	s.publishAcceptedTaskSessionState(
		ctx,
		taskID,
		sessionID,
		expectedState,
		models.TaskSessionStateFailed,
		errorValue.Message,
		&authoritativeUpdatedAt,
		refreshed,
	)
	if messageErr != nil {
		return true, models.TaskSessionStateFailed, fmt.Errorf("persist bootstrap failure history: %w", messageErr)
	}
	return true, models.TaskSessionStateFailed, nil
}

// persistBootstrapFailureMessage records the accepted bootstrap failure as a
// chronological session entry. Its stable message identity makes a retry
// after the state commit idempotent.
func (s *Service) persistBootstrapFailureMessage(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	errorValue models.LastAgentError,
) error {
	if s.messageCreator == nil {
		return fmt.Errorf("bootstrap failure message creator is unavailable")
	}
	messageID := recoveryStatusMessageID(sessionID, errorValue.Stamp())
	reader, canReadMessage := s.messageCreator.(bootstrapFailureMessageReader)
	if canReadMessage {
		message, err := reader.GetSessionMessage(ctx, messageID)
		if err != nil {
			return fmt.Errorf("look up persisted bootstrap failure message: %w", err)
		}
		if message != nil {
			if err := validateBootstrapFailureMessage(message, messageID, taskID, sessionID, errorValue.Stamp()); err != nil {
				return err
			}
			s.completeFailedLaunchTurnIfCurrent(ctx, sessionID, message.TurnID)
			return nil
		}
	}
	turnID, unowned, err := s.bootstrapFailureTurnID(ctx, sessionID, errorValue)
	if err != nil {
		return err
	}
	errorValue.TurnID = turnID
	if err := s.recordBootstrapFailureTurnID(ctx, sessionID, errorValue); err != nil {
		return err
	}
	data := watcher.AgentEventData{
		TaskID:                 taskID,
		SessionID:              sessionID,
		AgentExecutionID:       agentExecutionID,
		ErrorMessage:           errorValue.Message,
		FailureCode:            errorValue.Code,
		FailureDetails:         errorValue.Details,
		StartupFailureReason:   errorValue.StartupReason,
		StartupFailureAttempts: errorValue.StartupAttempts,
		StartupFailureNPMCode:  errorValue.StartupNPMCode,
		Phase:                  errorValue.Phase,
		AttemptID:              errorValue.AttemptID,
		ErrorStamp:             errorValue.Stamp(),
		Causes:                 errorValue.Causes,
		UnownedFailure:         unowned,
	}
	if err := s.createRecoveryStatusMessage(ctx, data, turnID); err != nil {
		return err
	}
	if canReadMessage {
		message, err := reader.GetSessionMessage(ctx, messageID)
		if err != nil {
			return fmt.Errorf("verify persisted bootstrap failure message: %w", err)
		}
		if message == nil {
			return fmt.Errorf("bootstrap failure message %q was not persisted", messageID)
		}
		if err := validateBootstrapFailureMessage(message, messageID, taskID, sessionID, errorValue.Stamp()); err != nil {
			return err
		}
		turnID = message.TurnID
	}
	if turnID != "" {
		s.completeFailedLaunchTurnIfCurrent(ctx, sessionID, turnID)
	}
	return nil
}

type bootstrapFailureMessageReader interface {
	GetSessionMessage(context.Context, string) (*models.Message, error)
}

type bootstrapFailureTurnRecorder interface {
	UpdateTaskSessionIfCurrentSnapshot(
		context.Context, *models.TaskSession, models.TaskSessionState, time.Time, map[string]interface{},
	) (bool, error)
}

func validateBootstrapFailureMessage(message *models.Message, messageID, taskID, sessionID, stamp string) error {
	if message == nil || message.ID != messageID || message.TaskID != taskID ||
		message.TaskSessionID != sessionID || message.AuthorType != models.MessageAuthorAgent ||
		message.Type != models.MessageTypeStatus || message.Metadata["error_stamp"] != stamp {
		return fmt.Errorf("bootstrap failure message %q does not match its failure stamp", messageID)
	}
	return nil
}

func (s *Service) bootstrapFailureTurnID(
	ctx context.Context,
	sessionID string,
	errorValue models.LastAgentError,
) (string, bool, error) {
	if errorValue.TurnID != "" {
		return errorValue.TurnID, false, nil
	}
	storedTurnID, stored, err := s.storedBootstrapFailureTurnID(ctx, sessionID, errorValue)
	if err != nil {
		return "", false, err
	}
	if stored {
		return storedTurnID, storedTurnID == "", nil
	}
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil {
		return "", false, fmt.Errorf("look up active turn for bootstrap failure: %w", err)
	}
	if turnID != "" || s.turnService == nil {
		return turnID, false, nil
	}
	turnID, err = s.getActiveTurnIDForOrigin(ctx, sessionID, "", 0, time.Time{})
	if err != nil {
		return "", false, fmt.Errorf("start turn for bootstrap failure: %w", err)
	}
	return turnID, false, nil
}

func (s *Service) storedBootstrapFailureTurnID(
	ctx context.Context,
	sessionID string,
	errorValue models.LastAgentError,
) (string, bool, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return "", false, fmt.Errorf("load failed bootstrap turn owner: %w", err)
	}
	if session == nil {
		return "", false, nil
	}
	stored, ok := models.LoadLastAgentError(session.Metadata)
	if !ok {
		return "", false, nil
	}
	if stored.Stamp() != errorValue.Stamp() {
		return "", false, fmt.Errorf("bootstrap failure %q was superseded before history repair", errorValue.Stamp())
	}
	if stored.TurnID != "" {
		return stored.TurnID, true, nil
	}
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil {
		return "", false, fmt.Errorf("look up active turn for unowned bootstrap failure: %w", err)
	}
	if turnID != "" {
		if stored.AgentExecutionID != "" && stored.AttemptID != "" {
			return "", true, nil
		}
		return "", false, fmt.Errorf(
			"bootstrap failure %q has no turn owner while turn %q is active",
			errorValue.Stamp(), turnID,
		)
	}
	return "", false, nil
}

const bootstrapFailureTurnRecordAttempts = 8

func (s *Service) recordBootstrapFailureTurnID(
	ctx context.Context,
	sessionID string,
	errorValue models.LastAgentError,
) error {
	if errorValue.TurnID == "" {
		return nil
	}
	updater, ok := s.repo.(bootstrapFailureTurnRecorder)
	if !ok {
		return nil
	}
	for attempt := 0; attempt < bootstrapFailureTurnRecordAttempts; attempt++ {
		session, err := s.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return fmt.Errorf("load failed bootstrap turn owner: %w", err)
		}
		if session == nil {
			return fmt.Errorf("load failed bootstrap turn owner: session %q is nil", sessionID)
		}
		current, found := models.LoadLastAgentError(session.Metadata)
		if !found || current.Stamp() != errorValue.Stamp() {
			return fmt.Errorf("bootstrap failure changed before its turn owner was recorded")
		}
		if current.TurnID != "" {
			if current.TurnID == errorValue.TurnID {
				return nil
			}
			return fmt.Errorf("bootstrap failure already belongs to turn %q", current.TurnID)
		}
		current.TurnID = errorValue.TurnID
		updated := *session
		updated.Metadata = cloneSessionMetadata(session.Metadata)
		updated.Metadata[models.SessionMetaKeyLastAgentError] = current
		changed, err := updater.UpdateTaskSessionIfCurrentSnapshot(
			ctx, &updated, session.State, session.UpdatedAt, updated.Metadata,
		)
		if err != nil {
			return fmt.Errorf("record failed bootstrap turn owner: %w", err)
		}
		if changed {
			return nil
		}
		if attempt+1 < bootstrapFailureTurnRecordAttempts {
			delay := min(time.Duration(1<<attempt)*5*time.Millisecond, 40*time.Millisecond)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return fmt.Errorf("record failed bootstrap turn owner: %w", ctx.Err())
			case <-timer.C:
			}
		}
	}
	return fmt.Errorf("bootstrap failure changed while recording its turn owner")
}

func (s *Service) publishAcceptedTaskSessionState(
	ctx context.Context,
	taskID, sessionID string,
	oldState, nextState models.TaskSessionState,
	errorMessage string,
	authoritativeUpdatedAt *time.Time,
	refreshed *models.TaskSession,
) {
	if isTerminalSessionState(nextState) {
		if err := s.expireTerminalClarificationWaiters(ctx, sessionID); err != nil {
			s.logger.Error("failed to expire clarification on strict terminal transition; response claims remain quarantined",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}
	s.publishTaskSessionStateChanged(
		ctx,
		taskID,
		sessionID,
		oldState,
		nextState,
		errorMessage,
		authoritativeUpdatedAt,
		refreshed,
	)
	s.republishTaskActivityOnSettle(ctx, taskID, oldState, nextState)
	s.maybePromotePrimary(ctx, taskID, sessionID, nextState)
}

// persistStrictTaskSessionState is transitionTaskSessionState's persistence
// funnel — a second, independent funnel from persistTaskSessionState (AC-51).
// It releases the ceiling reservation itself, after dispatching to whichever
// branch actually performed the write, so the release applies uniformly
// however the write was made.
func (s *Service) persistStrictTaskSessionState(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	nextState models.TaskSessionState,
	errorMessage string,
) (bool, *models.TaskSession, *time.Time, error) {
	priorState := session.State
	changed, refreshed, updatedAt, err := s.persistStrictTaskSessionStateDispatch(ctx, sessionID, session, nextState, errorMessage)
	if err == nil && changed {
		s.releaseCeilingIfLeftPopulation(sessionID, priorState, nextState)
	}
	return changed, refreshed, updatedAt, err
}

func (s *Service) persistStrictTaskSessionStateDispatch(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	nextState models.TaskSessionState,
	errorMessage string,
) (bool, *models.TaskSession, *time.Time, error) {
	if canceller, ok := s.repo.(activeTaskSessionCanceller); ok && nextState == models.TaskSessionStateCancelled {
		return s.cancelActiveTaskSessionState(ctx, canceller, sessionID, session, errorMessage)
	}
	if updater, ok := s.repo.(conditionalTaskSessionStateUpdater); ok {
		return s.persistConditionalTaskSessionState(ctx, updater, sessionID, session, nextState, errorMessage)
	}
	if err := s.repo.UpdateTaskSessionState(ctx, sessionID, nextState, errorMessage); err != nil {
		return false, session, nil, err
	}
	refreshed, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, session, nil, fmt.Errorf("get session after state transition: %w", err)
	}
	if refreshed == nil {
		return false, session, nil, fmt.Errorf("get session after state transition: session %q is nil", sessionID)
	}
	if refreshed.State != nextState {
		return false, refreshed, nil, nil
	}
	var authoritativeUpdatedAt *time.Time
	if !refreshed.UpdatedAt.IsZero() {
		t := refreshed.UpdatedAt.UTC()
		authoritativeUpdatedAt = &t
	}
	return true, refreshed, authoritativeUpdatedAt, nil
}

func (s *Service) persistConditionalTaskSessionState(
	ctx context.Context,
	updater conditionalTaskSessionStateUpdater,
	sessionID string,
	session *models.TaskSession,
	nextState models.TaskSessionState,
	errorMessage string,
) (bool, *models.TaskSession, *time.Time, error) {
	changed, updatedAt, err := updater.UpdateTaskSessionStateIfCurrent(
		ctx,
		sessionID,
		session.State,
		nextState,
		errorMessage,
	)
	if err != nil {
		return false, session, nil, err
	}
	if !changed {
		refreshed, readErr := s.repo.GetTaskSession(ctx, sessionID)
		if readErr != nil {
			return false, session, nil, fmt.Errorf("get session after rejected state transition: %w", readErr)
		}
		if refreshed == nil {
			return false, session, nil, fmt.Errorf("get session after rejected state transition: session %q is nil", sessionID)
		}
		return false, refreshed, nil, nil
	}
	persisted := taskSessionAfterStateWrite(session, nextState, errorMessage, updatedAt)
	persisted = s.refreshTaskSessionOr(ctx, sessionID, persisted)
	t := updatedAt.UTC()
	return true, persisted, &t, nil
}

func (s *Service) persistLaunchFailureTaskSessionState(
	ctx context.Context,
	taskID, sessionID string,
	launchSession, session *models.TaskSession,
	errorMessage string,
) (bool, *models.TaskSession, *time.Time, error) {
	attemptID := models.StringFromAny(launchSession.Metadata[models.SessionMetaKeyAgentStartAttemptID])
	if attemptID == "" {
		return false, session, nil, nil
	}
	updater, ok := s.repo.(launchFailureAttemptStateUpdater)
	if !ok {
		return false, session, nil, fmt.Errorf("session repository does not support start-attempt-fenced failure writes")
	}
	changed, updatedAt, err := updater.UpdateTaskSessionStateIfCurrentStartAttempt(
		ctx, taskID, sessionID, attemptID, launchSession.State, models.TaskSessionStateFailed, errorMessage,
	)
	if err != nil {
		return false, session, nil, err
	}
	if !changed {
		refreshed, readErr := s.repo.GetTaskSession(ctx, sessionID)
		if readErr != nil {
			return false, session, nil, fmt.Errorf("get session after rejected launch failure: %w", readErr)
		}
		if refreshed == nil {
			return false, session, nil, fmt.Errorf("get session after rejected launch failure: session %q is nil", sessionID)
		}
		return false, refreshed, nil, nil
	}
	persisted := taskSessionAfterStateWrite(session, models.TaskSessionStateFailed, errorMessage, updatedAt)
	persisted = s.refreshTaskSessionOr(ctx, sessionID, persisted)
	t := updatedAt.UTC()
	return true, persisted, &t, nil
}

func (s *Service) cancelActiveTaskSessionState(
	ctx context.Context,
	canceller activeTaskSessionCanceller,
	sessionID string,
	session *models.TaskSession,
	errorMessage string,
) (bool, *models.TaskSession, *time.Time, error) {
	changed, updatedAt, err := canceller.CancelActiveTaskSession(ctx, sessionID, errorMessage)
	if err != nil {
		return false, session, nil, err
	}
	if !changed {
		refreshed, readErr := s.repo.GetTaskSession(ctx, sessionID)
		if readErr != nil {
			return false, session, nil, fmt.Errorf("get session after rejected cancellation: %w", readErr)
		}
		if refreshed == nil {
			return false, session, nil, fmt.Errorf("get session after rejected cancellation: session %q is nil", sessionID)
		}
		return false, refreshed, nil, nil
	}
	refreshed := taskSessionAfterStateWrite(session, models.TaskSessionStateCancelled, errorMessage, updatedAt)
	refreshed = s.refreshTaskSessionOr(ctx, sessionID, refreshed)
	t := updatedAt.UTC()
	return true, refreshed, &t, nil
}

type activeTaskSessionCanceller interface {
	CancelActiveTaskSession(ctx context.Context, sessionID, reason string) (bool, time.Time, error)
}

type bootstrapFailureCommitter interface {
	CommitBootstrapFailureIfCurrentExecution(
		ctx context.Context,
		taskID, sessionID, agentExecutionID string,
		expectedState models.TaskSessionState,
		expectedStamp string,
		errorValue models.LastAgentError,
	) (changed bool, updatedAt time.Time, err error)
}

type bootstrapFailureAttemptCommitter interface {
	CommitBootstrapFailureIfCurrentAttempt(
		ctx context.Context,
		taskID, sessionID, agentExecutionID string,
		expectedState models.TaskSessionState,
		expectedStamp string,
		expectedStartAttemptID string,
		errorValue models.LastAgentError,
	) (changed bool, updatedAt time.Time, err error)
}

type conditionalTaskSessionStateUpdater interface {
	UpdateTaskSessionStateIfCurrent(
		ctx context.Context,
		sessionID string,
		expected, next models.TaskSessionState,
		errorMessage string,
	) (bool, time.Time, error)
}

type launchFailureAttemptStateUpdater interface {
	UpdateTaskSessionStateIfCurrentStartAttempt(
		context.Context,
		string,
		string,
		string,
		models.TaskSessionState,
		models.TaskSessionState,
		string,
	) (bool, time.Time, error)
}

func taskSessionAfterStateWrite(
	session *models.TaskSession,
	nextState models.TaskSessionState,
	errorMessage string,
	updatedAt time.Time,
) *models.TaskSession {
	updated := *session
	updated.State = nextState
	updated.ErrorMessage = errorMessage
	updated.UpdatedAt = updatedAt
	if isTerminalSessionState(nextState) {
		t := updatedAt
		updated.CompletedAt = &t
	} else {
		updated.CompletedAt = nil
	}
	return &updated
}

func (s *Service) publishTaskSessionStateChanged(
	ctx context.Context,
	taskID, sessionID string,
	oldState, nextState models.TaskSessionState,
	errorMessage string,
	stateUpdatedAt *time.Time,
	session *models.TaskSession,
) {
	if s.eventBus == nil || session == nil {
		return
	}
	var stateTask *models.Task
	if loadedTask, terr := s.repo.GetTask(ctx, taskID); terr == nil {
		stateTask = loadedTask
	}
	agentProfileID := session.AgentProfileID
	if agentProfileID == "" && stateTask != nil {
		agentProfileID = stateTask.AssigneeAgentProfileID
	}
	var foregroundActivity interface{}
	if nextState == models.TaskSessionStateRunning {
		foregroundActivity = string(s.ForegroundActivity(sessionID))
	} else if activity := s.ForegroundActivity(sessionID); activity == v1.ForegroundActivityBackground {
		// Only the enabled Claude experiment can return background here.
		// Preserve detached-work visibility as the coarse foreground settles.
		foregroundActivity = string(activity)
	}
	eventData := map[string]interface{}{
		metaKeyTaskID:               taskID,
		metaKeySessionID:            sessionID,
		"old_state":                 string(oldState),
		metaKeyNewState:             string(nextState),
		"error_message":             errorMessage,
		metaKeyAgentProfileID:       agentProfileID,
		"agent_profile_snapshot":    session.AgentProfileSnapshot,
		"execution_profile_id":      session.ExecutionProfileID,
		"route_generation":          session.RouteGeneration,
		"route_state":               session.RouteState,
		"route_reason":              session.RouteReason,
		"route_error_code":          session.RouteErrorCode,
		"route_error_class":         session.RouteErrorClass,
		"route_catalogue_version":   session.RouteCatalogueVersion,
		"route_retry_ordinal":       session.RouteRetryOrdinal,
		"route_deadline":            session.RouteDeadline,
		"route_pending_outcome":     session.RoutePendingOutcome,
		"downstream_acp_session_id": session.DownstreamACPSessionID,
		"is_passthrough":            session.IsPassthrough,
		"is_primary":                session.IsPrimary,
		// Carry activity only while the durable session is RUNNING. Every other
		// state gets an explicit null so partial client-store merges clear a
		// previously-live busy signal during settlement or teardown.
		"foreground_activity":   foregroundActivity,
		"active_subagent_count": s.ActiveSubagentCount(sessionID),
		"supports_steering":     s.SteerEligible(sessionID, nextState),
	}
	if stateUpdatedAt != nil && !stateUpdatedAt.IsZero() {
		eventData[metaKeyUpdatedAt] = stateUpdatedAt.Format(time.RFC3339Nano)
	}
	if session.ReviewStatus != models.ReviewStatusNone {
		eventData["review_status"] = string(session.ReviewStatus)
	}
	// Always included (even when empty) so a rename-to-clear propagates;
	// the frontend only applies the key when present.
	eventData["name"] = session.Name
	if len(session.Metadata) > 0 {
		eventData["session_metadata"] = session.Metadata
	}
	if nextState == models.TaskSessionStateFailed {
		if stateTask != nil && models.IsEnvironmentSetupOrigin(stateTask.Origin) {
			eventData["suppress_toast"] = true
		} else if failure, ok := models.LoadLastAgentError(session.Metadata); ok &&
			executor.SuppressesBootstrapFailureToast(ctx, failure.Stamp()) {
			eventData["suppress_toast"] = true
		}
	}
	if session.TaskEnvironmentID != "" {
		eventData["task_environment_id"] = session.TaskEnvironmentID
	}
	if reader, ok := s.repo.(dto.SessionRecoveryBlockProjectionReader); ok {
		projection := dto.TaskSessionDTO{}
		if err := dto.EnrichSessionRecoveryBlocks(ctx, &projection, session, reader); err == nil {
			eventData["session_recovery_blocks"] = projection.SessionRecoveryBlocks
		} else {
			s.logger.Warn("cannot project session recovery blocks", zap.String("session_id", sessionID), zap.Error(err))
		}
	}
	_ = s.eventBus.Publish(ctx, events.TaskSessionStateChanged, bus.NewEvent(events.TaskSessionStateChanged, "task-session", eventData))
	s.publishRecoverySummary(ctx, sessionID)
}

// maybePromotePrimary promotes the next best active session to primary when the
// current primary session enters a terminal state (COMPLETED, FAILED, CANCELLED),
// and promotes a newer session that becomes live over a dead primary.
func (s *Service) maybePromotePrimary(ctx context.Context, taskID, sessionID string, newState models.TaskSessionState) {
	if !isTerminalSessionState(newState) {
		s.maybePromoteNewerLiveSession(ctx, taskID, sessionID, newState)
		return
	}
	// A recovery round owns its final rollback after its last attempt exits.
	round := startupRoundFromContext(ctx)
	ownsRollback := round != nil && s.startupRound(sessionID) == round
	if newState == models.TaskSessionStateFailed && (ownsRollback || s.resumeAttemptInFlight(sessionID)) {
		s.logger.Info("kept primary session after resume rollback",
			zap.String("task_id", taskID), zap.String("session_id", sessionID))
		return
	}

	// Check whether the stopped session is actually the primary
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return
	}
	var stoppedIsPrimary bool
	for _, sess := range sessions {
		if sess.ID == sessionID && sess.IsPrimary {
			stoppedIsPrimary = true
			break
		}
	}
	if !stoppedIsPrimary {
		return
	}

	// Only an active session can inherit the role after a stop. The shared
	// selector prefers the current step's profile and ranks a parked session
	// last, but excludes sessions awaiting recovery. With no healthy active
	// candidate the stopped primary keeps the role for an operator decision.
	candidate, err := s.promotePrimaryFromRemainingSessions(ctx, taskID, sessionID, true, true)
	if err != nil {
		s.logger.Warn("failed to auto-promote primary session",
			zap.String("task_id", taskID), zap.Error(err))
	} else if candidate != "" {
		if s.config.TerminalPrimaryQueueHandoff {
			s.scheduleTerminalSessionQueueHandOff(taskID, sessionID)
		}
		s.logger.Info("auto-promoted primary session",
			zap.String("task_id", taskID),
			zap.String("old_primary", sessionID),
			zap.String("new_primary", candidate))
	}
}

// handOffTerminalSessionQueue moves messages still queued for a session that
// reached a terminal state to the session that now holds the primary role.
// A terminal session never becomes promptable again, so without the move the
// messages stay queued forever. The receiver keeps its own Auto-run setting
// and drains them only when that setting allows it.
//
// Promotion runs inside the stopping session's queue admission, and the
// transfer needs admission on both sessions, so the hand-off runs after the
// caller returns rather than inside it. The worker is detached from the
// request but bound to the service lifetime, so Stop cancels and joins it.
func (s *Service) scheduleTerminalSessionQueueHandOff(taskID, fromSessionID string) {
	s.parkedLoopMu.Lock()
	if s.parkedLoopStopped || s.parkedLoopCtx == nil {
		s.parkedLoopMu.Unlock()
		return
	}
	handOffCtx := messagequeue.WithoutSessionAdmission(s.parkedLoopCtx)
	// Add while parkedLoopMu is held so Stop cannot finish waiting before
	// this worker is registered.
	s.parkedLoopWorkers.Add(1)
	s.parkedLoopMu.Unlock()
	go func() {
		defer s.parkedLoopWorkers.Done()
		s.handOffTerminalSessionQueue(handOffCtx, taskID, fromSessionID)
	}()
}

// errTerminalQueueReceiverChanged aborts a hand-off transfer whose receiver
// lost the primary role before the transfer was admitted.
var errTerminalQueueReceiverChanged = errors.New("terminal queue hand-off receiver is no longer primary")

var (
	errTerminalQueueSourceNotRetired    = errors.New("terminal queue hand-off source is no longer retired")
	errTerminalQueueReceiverUnavailable = errors.New("terminal queue hand-off receiver awaits recovery")
)

// terminalQueueHandOffAttempts bounds re-resolving the receiver when the
// primary role keeps moving while a hand-off waits for admission.
const terminalQueueHandOffAttempts = 5

// handOffTerminalSessionQueue resolves the receiver when it runs instead of
// when it was scheduled. Hand-offs are serialized, so when successive
// promotions fail one primary after another, an earlier hand-off cannot move
// its messages onto a primary that already handed its own queue on. The
// transfer confirms the receiver is still primary inside its admission and
// resolves it again when the role moved, so a promotion that lands while the
// transfer waits cannot leave the messages on a session that lost the role.
func (s *Service) handOffTerminalSessionQueue(ctx context.Context, taskID, fromSessionID string) {
	if !s.config.TerminalPrimaryQueueHandoff || s.messageQueue == nil || fromSessionID == "" {
		return
	}
	s.terminalQueueHandOffMu.Lock()
	defer s.terminalQueueHandOffMu.Unlock()
	for attempt := 0; attempt < terminalQueueHandOffAttempts; attempt++ {
		if ctx.Err() != nil {
			return
		}
		toSessionID := s.currentPrimarySessionID(ctx, taskID)
		if toSessionID == "" || toSessionID == fromSessionID {
			return
		}
		pending, err := s.messageQueue.HasPendingForSession(ctx, fromSessionID)
		if err != nil || !pending {
			return
		}
		if s.beforeTerminalQueueTransfer != nil {
			s.beforeTerminalQueueTransfer(toSessionID)
		}
		err = s.transferTerminalSessionQueue(ctx, taskID, fromSessionID, toSessionID)
		if errors.Is(err, errTerminalQueueReceiverChanged) {
			continue
		}
		if err != nil {
			s.logger.Warn("failed to hand off queued messages from terminal session",
				zap.String("task_id", taskID),
				zap.String("from_session_id", fromSessionID),
				zap.String("to_session_id", toSessionID),
				zap.Error(err))
			return
		}
		if ctx.Err() != nil {
			return
		}
		if _, err := s.DrainQueuedMessageIfAutoRun(ctx, toSessionID); err != nil {
			s.logger.Debug("queued hand-off left for the next drain",
				zap.String("session_id", toSessionID), zap.Error(err))
		}
		return
	}
	s.logger.Warn("terminal queue hand-off gave up while the primary role kept moving",
		zap.String("task_id", taskID),
		zap.String("from_session_id", fromSessionID))
}

// transferTerminalSessionQueue moves a terminal session's queue to the
// primary. The receiver keeps its own Auto-run: the retired source's setting
// is not combined into it, and a change the user made before the transfer was
// admitted is kept. Inside the admission it confirms toSessionID still holds
// the primary role and keeps primary switches out until the transfer commits.
func (s *Service) transferTerminalSessionQueue(ctx context.Context, taskID, fromSessionID, toSessionID string) error {
	prepareAttachments, rollbackAttachments := s.queuedAttachmentTransferCallbacks(taskID, fromSessionID, toSessionID)
	fenced := false
	defer func() {
		if fenced {
			s.primarySwitchMu.RUnlock()
		}
	}()
	attachmentsPrepared := false
	transferErr := s.messageQueue.TransferRetiredSessionWithDurableAttachmentPreparation(
		ctx,
		taskID,
		fromSessionID,
		toSessionID,
		func(admittedCtx context.Context, attachmentIDs []string) error {
			if !fenced {
				s.primarySwitchMu.RLock()
				fenced = true
			}
			if s.currentPrimarySessionID(admittedCtx, taskID) != toSessionID {
				return errTerminalQueueReceiverChanged
			}
			if !s.terminalQueueSourceRetired(admittedCtx, fromSessionID) {
				return errTerminalQueueSourceNotRetired
			}
			if s.terminalQueueReceiverAwaitsRecovery(admittedCtx, toSessionID) {
				return errTerminalQueueReceiverUnavailable
			}
			attachmentsPrepared = true
			return prepareAttachments(admittedCtx, attachmentIDs)
		},
		func(rollbackCtx context.Context, attachmentIDs []string) error {
			if !attachmentsPrepared {
				return nil
			}
			return rollbackAttachments(rollbackCtx, attachmentIDs)
		},
	)
	if transferErr != nil {
		return fmt.Errorf("transfer queued state: %w", transferErr)
	}
	s.publishQueueStatusEvent(ctx, fromSessionID)
	s.publishQueueStatusEvent(ctx, toSessionID)
	return nil
}

func (s *Service) currentPrimarySessionID(ctx context.Context, taskID string) string {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return ""
	}
	for _, session := range sessions {
		if session.IsPrimary {
			return session.ID
		}
	}
	return ""
}

func (s *Service) terminalQueueSourceRetired(ctx context.Context, sessionID string) bool {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	return err == nil && session != nil && isTerminalSessionState(session.State) && !s.resumeAttemptInFlight(sessionID)
}

func (s *Service) terminalQueueReceiverAwaitsRecovery(ctx context.Context, sessionID string) bool {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	return err != nil || session == nil || s.sessionAwaitsRecoveryAction(ctx, session)
}

func isTerminalSessionState(s models.TaskSessionState) bool {
	return s == models.TaskSessionStateCompleted ||
		s == models.TaskSessionStateFailed ||
		s == models.TaskSessionStateCancelled
}

const completedExecutionRetention = 10 * time.Minute

type terminalExecutionMarker struct {
	expiresAt           time.Time
	allowCompleteStream bool
	turnID              string
}

func terminalExecutionKey(sessionID, executionID string) string {
	return sessionID + "\x00" + executionID
}

func (s *Service) markExecutionCompleted(sessionID, executionID string) {
	s.markTerminalExecution(sessionID, executionID, true)
}

func (s *Service) markExecutionFailed(sessionID, executionID string) {
	s.markTerminalExecution(sessionID, executionID, false)
}

func (s *Service) markTerminalExecution(sessionID, executionID string, allowCompleteStream bool) {
	if sessionID == "" || executionID == "" {
		return
	}
	key := terminalExecutionKey(sessionID, executionID)
	expiresAt := time.Now().Add(completedExecutionRetention)
	candidate := terminalExecutionMarker{
		expiresAt:           expiresAt,
		allowCompleteStream: allowCompleteStream,
		turnID:              s.currentTurnIDForSession(context.Background(), sessionID),
	}
	for {
		value, loaded := s.completedExecutions.LoadOrStore(key, candidate)
		if !loaded {
			break
		}
		current, ok := value.(terminalExecutionMarker)
		if !ok || time.Now().After(current.expiresAt) {
			s.completedExecutions.CompareAndDelete(key, value)
			continue
		}
		merged := candidate
		if current.allowCompleteStream {
			// Terminal stream permission is monotonic for an execution:
			// StopExecution may emit agent.stopped after agent.completed but
			// before the successful execution's buffered complete stream.
			merged.allowCompleteStream = true
			merged.turnID = current.turnID
		}
		if s.completedExecutions.CompareAndSwap(key, value, merged) {
			break
		}
	}
	time.AfterFunc(completedExecutionRetention, func() {
		s.deleteCompletedExecutionIfExpired(key, expiresAt)
	})
}

func (s *Service) isExecutionCompleted(sessionID, executionID string) bool {
	_, ok := s.terminalExecutionMarker(sessionID, executionID)
	return ok
}

func (s *Service) terminalCompleteStreamMarker(sessionID, executionID string) (terminalExecutionMarker, bool) {
	marker, ok := s.terminalExecutionMarker(sessionID, executionID)
	return marker, ok && marker.allowCompleteStream
}

func (s *Service) terminalExecutionMarker(sessionID, executionID string) (terminalExecutionMarker, bool) {
	if sessionID == "" || executionID == "" {
		return terminalExecutionMarker{}, false
	}
	key := terminalExecutionKey(sessionID, executionID)
	value, ok := s.completedExecutions.Load(key)
	if !ok {
		return terminalExecutionMarker{}, false
	}
	marker, ok := value.(terminalExecutionMarker)
	if !ok || time.Now().After(marker.expiresAt) {
		s.deleteCompletedExecutionIfExpired(key, marker.expiresAt)
		return terminalExecutionMarker{}, false
	}
	return marker, true
}

type readyTurnMark struct {
	turnID    string
	streamID  string
	sequence  uint64
	skip      bool
	expiresAt time.Time
}

func readyTurnKey(sessionID, executionID string, promptGeneration uint64) string {
	return fmt.Sprintf("%s\x00%s\x00%d", sessionID, executionID, promptGeneration)
}

// readyTurnZeroGenKey is deliberately generation-less: promptGeneration==0
// means the transport carries no generation tracking at all (see
// finishPromptCompletion / claimPromptCompletion's early return), so every
// completion on this (session, execution) shares the same identity and must
// be threaded through the FIFO queue in s.readyTurnMarksZeroGen instead of
// the single-slot s.readyTurnMarks map.
func readyTurnZeroGenKey(sessionID, executionID string) string {
	return fmt.Sprintf("%s\x00%s", sessionID, executionID)
}

// markReadyTurn records the turn ID handleAgentReady confirmed for
// (sessionID, executionID, promptGeneration), just before completeTurnForSession
// closes it and removes it from activeTurns. handleCompleteEventMarkState
// (lifecycle package) publishes agent.ready and closes the turn before the
// complete-stream frame for the same completion is published, on EVERY
// transport, including promptGeneration==0 (generation-less) completions —
// so this mark is required there too, not skippable. Because generation-less
// completions share one key per (session, execution) with no generation to
// disambiguate them, they queue FIFO in readyTurnMarksZeroGen instead of the
// single-slot readyTurnMarks map: ready and complete-stream for the same
// completion are published strictly in that order per execution, so pending
// marks and pending completions correlate 1:1 in arrival order.
//
// This ordering is airtight on the default in-memory event bus, where
// Publish delivers to a subject's subscriber synchronously before returning
// (see internal/events/bus/memory.go). It is best-effort, not guaranteed, on
// a NATS-backed bus (opt-in via cfg.NATS.URL): AgentReady and the
// agent.stream.* wildcard are different subjects, and this in-memory map is
// per-process. The durable TurnID on the completion payload closes that
// cross-subject/cross-instance gap; this mark remains a compatibility fallback
// for older producers and completion paths without a captured ID.
func (s *Service) markReadyTurn(sessionID, executionID string, promptGeneration uint64, turnID string) {
	s.markReadyTurnForTerminal(sessionID, executionID, promptGeneration, turnID, "", 0, false)
}

// markReadyTurnForTerminal binds the readiness decision to the terminal's
// durable stream identity. A rejection mark has skip=true so the companion
// complete frame cannot infer a different active turn.
func (s *Service) markReadyTurnForTerminal(
	sessionID, executionID string,
	promptGeneration uint64,
	turnID, streamID string,
	sequence uint64,
	skip bool,
) {
	if sessionID == "" || executionID == "" || (turnID == "" && !skip) {
		return
	}
	expiresAt := time.Now().Add(completedExecutionRetention)
	mark := readyTurnMark{
		turnID: turnID, streamID: streamID, sequence: sequence,
		skip: skip, expiresAt: expiresAt,
	}
	if promptGeneration == 0 {
		s.pushZeroGenReadyTurnMark(sessionID, executionID, mark)
		return
	}
	key := readyTurnKey(sessionID, executionID, promptGeneration)
	s.readyTurnMarks.Store(key, mark)
	time.AfterFunc(completedExecutionRetention, func() {
		s.deleteReadyTurnMarkIfExpired(key, expiresAt)
	})
}

// takeReadyTurnMark consumes (and removes) the turn ID markReadyTurn recorded
// for this completion, if any. A miss is expected whenever the completion
// never went through handleAgentReady's synchronous ready path (or the mark
// already expired); the caller falls back to a live lookup or a terminal-
// execution snapshot in that case.
func (s *Service) takeReadyTurnMark(sessionID, executionID string, promptGeneration uint64) (string, bool) {
	mark, ok := s.takeReadyTurnMarkForTerminal(sessionID, executionID, promptGeneration, "", 0)
	return mark.turnID, ok
}

// takeReadyTurnMarkForTerminal consumes the mark that matches the complete
// frame's stream identity. An old producer without identity still matches the
// FIFO compatibility path.
func (s *Service) takeReadyTurnMarkForTerminal(
	sessionID, executionID string,
	promptGeneration uint64,
	streamID string,
	sequence uint64,
) (readyTurnMark, bool) {
	if sessionID == "" || executionID == "" {
		return readyTurnMark{}, false
	}
	if promptGeneration == 0 {
		return s.popZeroGenReadyTurnMarkForTerminal(sessionID, executionID, streamID, sequence)
	}
	key := readyTurnKey(sessionID, executionID, promptGeneration)
	value, ok := s.readyTurnMarks.Load(key)
	if !ok {
		return readyTurnMark{}, false
	}
	mark, ok := value.(readyTurnMark)
	if !ok || time.Now().After(mark.expiresAt) {
		return readyTurnMark{}, false
	}
	if streamID != "" && mark.streamID != "" &&
		(mark.streamID != streamID || mark.sequence != sequence) {
		return readyTurnMark{}, false
	}
	if !s.readyTurnMarks.CompareAndDelete(key, value) {
		return readyTurnMark{}, false
	}
	return mark, true
}

func (s *Service) deleteReadyTurnMarkIfExpired(key string, expiresAt time.Time) {
	value, ok := s.readyTurnMarks.Load(key)
	if !ok {
		return
	}
	current, ok := value.(readyTurnMark)
	if !ok || !current.expiresAt.After(expiresAt) {
		s.readyTurnMarks.Delete(key)
	}
}

// pushZeroGenReadyTurnMark appends a generation-less ready-turn mark to the
// FIFO queue for (sessionID, executionID). Guarded by
// readyTurnMarksZeroGenMu: sync.Map has no atomic append, and multiple
// pending marks for the same key are the expected case here (unlike the
// generation-keyed map, where each key holds at most one).
func (s *Service) pushZeroGenReadyTurnMark(sessionID, executionID string, mark readyTurnMark) {
	key := readyTurnZeroGenKey(sessionID, executionID)
	s.readyTurnMarksZeroGenMu.Lock()
	if s.readyTurnMarksZeroGen == nil {
		s.readyTurnMarksZeroGen = make(map[string][]readyTurnMark)
	}
	s.readyTurnMarksZeroGen[key] = append(s.readyTurnMarksZeroGen[key], mark)
	s.readyTurnMarksZeroGenMu.Unlock()
	time.AfterFunc(completedExecutionRetention, func() {
		s.pruneExpiredZeroGenReadyTurnMarks(key)
	})
}

// popZeroGenReadyTurnMarkForTerminal consumes the oldest live mark queued for
// (sessionID, executionID). When the complete frame carries stream identity,
// a mark bound to a different terminal stays queued for its own companion.
func (s *Service) popZeroGenReadyTurnMarkForTerminal(
	sessionID, executionID, streamID string,
	sequence uint64,
) (readyTurnMark, bool) {
	key := readyTurnZeroGenKey(sessionID, executionID)
	s.readyTurnMarksZeroGenMu.Lock()
	defer s.readyTurnMarksZeroGenMu.Unlock()
	queue := s.readyTurnMarksZeroGen[key]
	now := time.Now()
	var matched readyTurnMark
	found := false
	kept := queue[:0]
	for _, mark := range queue {
		if now.After(mark.expiresAt) {
			continue
		}
		if !found && (streamID == "" || mark.streamID == "" ||
			(mark.streamID == streamID && mark.sequence == sequence)) {
			matched = mark
			found = true
			continue
		}
		kept = append(kept, mark)
	}
	if len(kept) == 0 {
		delete(s.readyTurnMarksZeroGen, key)
	} else {
		s.readyTurnMarksZeroGen[key] = kept
	}
	return matched, found
}

// pruneExpiredZeroGenReadyTurnMarks drops expired entries from the front of
// (sessionID+executionID)'s queue so an unconsumed mark cannot grow the map
// unbounded, mirroring completedExecutions' expiry pattern.
func (s *Service) pruneExpiredZeroGenReadyTurnMarks(key string) {
	s.readyTurnMarksZeroGenMu.Lock()
	defer s.readyTurnMarksZeroGenMu.Unlock()
	queue := s.readyTurnMarksZeroGen[key]
	if len(queue) == 0 {
		return
	}
	now := time.Now()
	kept := queue[:0]
	for _, mark := range queue {
		if now.Before(mark.expiresAt) {
			kept = append(kept, mark)
		}
	}
	if len(kept) == 0 {
		delete(s.readyTurnMarksZeroGen, key)
		return
	}
	s.readyTurnMarksZeroGen[key] = kept
}

func (s *Service) currentTurnIDForSession(ctx context.Context, sessionID string) string {
	if sessionID == "" {
		return ""
	}
	if turnIDVal, ok := s.activeTurns.Load(sessionID); ok {
		if turnID, ok := turnIDVal.(string); ok && turnID != "" {
			return turnID
		}
	}
	if s.turnService == nil {
		return ""
	}
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil || turn == nil {
		return ""
	}
	return turn.ID
}

func (s *Service) deleteCompletedExecutionIfExpired(key string, expiresAt time.Time) {
	value, ok := s.completedExecutions.Load(key)
	if !ok {
		return
	}
	current, ok := value.(terminalExecutionMarker)
	if !ok || !current.expiresAt.After(expiresAt) {
		s.completedExecutions.Delete(key)
	}
}

func allowsSessionStartingRecovery(
	nextState, expectedState, currentState models.TaskSessionState,
	promoteTask bool,
) bool {
	return allowsSessionStartingRecoveryWithPermission(
		nextState, expectedState, currentState, promoteTask, false,
	)
}

func allowsSessionStartingRecoveryWithPermission(
	nextState, expectedState, currentState models.TaskSessionState,
	promoteTask, allowCompletedResume bool,
) bool {
	return !promoteTask &&
		nextState == models.TaskSessionStateStarting &&
		currentState == expectedState &&
		(expectedState == models.TaskSessionStateFailed ||
			expectedState == models.TaskSessionStateCancelled ||
			(allowCompletedResume && expectedState == models.TaskSessionStateCompleted))
}

func (s *Service) setSessionStarting(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	expectedState models.TaskSessionState,
	promoteTask bool,
) error {
	return s.setSessionStartingWithOptions(
		ctx, taskID, session, expectedState, promoteTask, false,
	)
}

func (s *Service) setSessionStartingWithOptions(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	expectedState models.TaskSessionState,
	promoteTask, allowCompletedResume bool,
) error {
	if session == nil {
		return nil
	}

	var publishSession *models.TaskSession
	var stateUpdatedAt *time.Time
	var oldState models.TaskSessionState
	if err := func() error {
		s.taskRuntimeStateMu.Lock()
		defer s.taskRuntimeStateMu.Unlock()

		current, err := s.repo.GetTaskSession(ctx, session.ID)
		if err != nil {
			return err
		}
		allowedTerminalRecovery := allowsSessionStartingRecoveryWithPermission(
			session.State, expectedState, current.State, promoteTask, allowCompletedResume,
		)
		if isTerminalSessionState(current.State) && !allowedTerminalRecovery {
			return &executor.SessionStateSupersededError{SessionID: session.ID, State: current.State}
		}

		oldState = current.State
		if err := s.persistFullTaskSessionIfCurrent(ctx, session, expectedState); err != nil {
			return err
		}

		if oldState != session.State {
			if refreshed, err := s.repo.GetTaskSession(ctx, session.ID); err == nil && refreshed != nil {
				if !refreshed.UpdatedAt.IsZero() {
					t := refreshed.UpdatedAt.UTC()
					stateUpdatedAt = &t
				}
				publishSession = refreshed
			}
		}

		return nil
	}(); err != nil {
		return err
	}
	if promoteTask {
		s.writeTaskInProgressForRuntime(ctx, taskID, session.ID)
	}

	// The launch path moves a session to STARTING without going through
	// updateTaskSessionStateWithHook. It records an attempt only; the warning
	// remains until the session accepts a prompt.
	s.clearTaskAutoStartFailedMarker(ctx, taskID)

	if publishSession != nil {
		s.publishTaskSessionStateChanged(ctx, taskID, session.ID, oldState, session.State, session.ErrorMessage, stateUpdatedAt, publishSession)
	}
	return nil
}

// clearTaskAutoStartFailedMarker removes the auto-start-failure marker from a
// task and republishes task.updated when it was actually present, so open
// clients drop the failure badge. The interruption warning clears only after
// prompt acceptance.
// No-op when the marker is absent.
func (s *Service) clearTaskAutoStartFailedMarker(ctx context.Context, taskID string) {
	if taskID == "" {
		return
	}
	removed, err := s.repo.RemoveTaskMetadataKey(ctx, taskID, models.MetaKeyAutoStartFailed)
	if err != nil {
		s.logger.Warn("failed to clear auto-start-failed marker",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	if !removed {
		return
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		s.logger.Warn("failed to load task for auto-start-failed-clear publish",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	s.publishTaskUpdated(ctx, task)
}

func (s *Service) persistFullTaskSessionIfCurrent(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
) error {
	var changed bool
	var err error
	updater, ok := s.repo.(interface {
		UpdateTaskSessionIfCurrentStateForLaunch(
			context.Context,
			*models.TaskSession,
			models.TaskSessionState,
			string,
		) (bool, error)
	})
	if !ok {
		return fmt.Errorf("session start requires parking-aware repository writes")
	}
	attemptID := models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID])
	changed, err = updater.UpdateTaskSessionIfCurrentStateForLaunch(ctx, session, expected, attemptID)
	if err != nil {
		return err
	}
	if changed {
		return nil
	}
	latest, err := s.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		return err
	}
	if latest == nil {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, session.ID)
	}
	if isTerminalSessionState(latest.State) {
		return &executor.SessionStateSupersededError{SessionID: session.ID, State: latest.State}
	}
	if models.WorkflowParkingSupersedesLaunch(session, latest, expected) {
		return &executor.SessionStateSwitchedError{SessionID: session.ID, State: latest.State}
	}
	if latest.State == models.TaskSessionStateRunning {
		return fmt.Errorf(
			"session %s state advanced from %s to %s before full-row persistence: %w",
			session.ID,
			expected,
			latest.State,
			errors.Join(executor.ErrExecutionAlreadyRunning, executor.ErrSessionAdvancedToRunning),
		)
	}
	if latest.State == models.TaskSessionStateStarting {
		return fmt.Errorf(
			"session %s state changed from %s to %s before full-row persistence: %w",
			session.ID,
			expected,
			latest.State,
			executor.ErrExecutionAlreadyRunning,
		)
	}
	return fmt.Errorf(
		"session %s state changed from %s to %s before full-row persistence: %w",
		session.ID,
		expected,
		latest.State,
		executor.ErrSessionStateChangedBeforeStart,
	)
}

func (s *Service) setSessionWaitingForInput(ctx context.Context, taskID, sessionID string, preloadedSession ...*models.TaskSession) {
	s.setSessionWaitingForInputWithHook(ctx, taskID, sessionID, nil, preloadedSession...)
}

// setSessionWaitingForInputWithHook is the state transition path used by a
// stream completion that owns the RUNNING-to-WAITING decision. The callback
// runs after the CAS succeeds and before publication, so the caller can
// release its per-session stream guard before the parked probe and repository
// read run.
func (s *Service) setSessionWaitingForInputWithHook(
	ctx context.Context,
	taskID, sessionID string,
	onChanged func(),
	preloadedSession ...*models.TaskSession,
) {
	// Resolve session up front so we can skip the redundant task-state write
	// when the session was already WAITING_FOR_INPUT. Without this guard, every
	// caller (workflow on_turn_complete + handleCompleteStreamEvent + other
	// terminal paths) writes tasks.state=REVIEW on every turn even though the
	// state hasn't changed, producing duplicate "task moved to REVIEW" logs and
	// unnecessary DB churn.
	var session *models.TaskSession
	if len(preloadedSession) > 0 && preloadedSession[0] != nil {
		session = preloadedSession[0]
	} else {
		var err error
		session, err = s.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			// Fall back to legacy behavior — still attempt the task-state
			// write so a transient lookup failure doesn't drop a needed
			// REVIEW transition.
			s.updateTaskSessionStateWithHook(
				ctx,
				taskID,
				sessionID,
				models.TaskSessionStateWaitingForInput,
				"",
				false,
				onChanged,
			)
			s.writeTaskReviewState(ctx, taskID, sessionID)
			return
		}
	}

	wasAlreadyWaiting := session.State == models.TaskSessionStateWaitingForInput
	if updatedSession, _ := s.updateTaskSessionStateWithHook(
		ctx,
		taskID,
		sessionID,
		models.TaskSessionStateWaitingForInput,
		"",
		false,
		onChanged,
		session,
	); updatedSession != nil {
		if len(preloadedSession) > 0 && preloadedSession[0] != nil && preloadedSession[0] != updatedSession {
			*preloadedSession[0] = *updatedSession
		}
	}

	if wasAlreadyWaiting {
		return
	}

	s.writeTaskReviewState(ctx, taskID, sessionID)
}

// Child terminal receipts use the task's parent relationship and durable
// clarification projection to preserve existing failure/cancellation cleanup.
// Successful completion is independent from conversation access, so a
// completed child remains WAITING_FOR_INPUT and can receive a follow-up.
func (s *Service) setSessionWaitingForInputIfRequested(
	ctx context.Context,
	taskID, sessionID string,
	preloadedSession ...*models.TaskSession,
) {
	s.setSessionWaitingForInputIfRequestedWithHook(ctx, taskID, sessionID, nil, preloadedSession...)
}

func (s *Service) setSessionWaitingForInputIfRequestedWithHook(
	ctx context.Context,
	taskID, sessionID string,
	onChanged func(),
	preloadedSession ...*models.TaskSession,
) {
	task, taskErr := s.repo.GetTask(ctx, taskID)
	if taskErr != nil || task == nil {
		// A task lookup failure is not evidence that a child reached a terminal
		// state. Preserve the promptable session instead of leaving it RUNNING.
		s.logger.Warn("failed to load task before terminal receipt; preserving WAITING state",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(taskErr))
		s.setSessionWaitingForInputWithHook(ctx, taskID, sessionID, onChanged, preloadedSession...)
		return
	}
	if task.ParentID == "" {
		s.setSessionWaitingForInputWithHook(ctx, taskID, sessionID, onChanged, preloadedSession...)
		return
	}
	activeClarifications, err := s.repo.FindActiveClarificationMessagesBySessionID(ctx, sessionID)
	if err != nil {
		// A transient reader error is not evidence that the child completed.
		// Preserve the promptable state and avoid leaving the session RUNNING.
		s.logger.Warn("failed to read active clarifications; preserving WAITING state",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		s.setSessionWaitingForInputWithHook(ctx, taskID, sessionID, onChanged, preloadedSession...)
		return
	}
	failedOrCancelled := task.State == v1.TaskStateFailed || task.State == v1.TaskStateCancelled
	if len(activeClarifications) == 0 && failedOrCancelled {
		s.logger.Debug("subtask failed or cancelled: skipping WAITING write; collapsing session to COMPLETED",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		s.updateTaskSessionState(ctx, taskID, sessionID, models.TaskSessionStateCompleted, "", false)
		// The child has no further use for the provider-runtime reservation.
		// reclaimIdleSession is fail-closed (only proceeds when there is no
		// live agent and no active turn) and best-effort: a reclaim failure
		// logs and returns without affecting the terminal collapse.
		if err := s.reclaimIdleSession(ctx, sessionID); err != nil {
			s.logger.Warn("subtask terminal: reclaim failed; row preserved",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return
	}
	if len(activeClarifications) == 0 {
		s.logger.Debug("subtask turn completed before terminal task state; preserving WAITING state",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("task_state", string(task.State)))
	}
	s.setSessionWaitingForInputWithHook(ctx, taskID, sessionID, onChanged, preloadedSession...)
}

// taskArchived reports whether a task row has been archived. Runtime-state
// writes (IN_PROGRESS on session start, REVIEW on turn completion/cancel/
// startup reconciliation) must never resurrect an archived task's state —
// once archived_at is set the row is frozen from the kanban's perspective,
// so every write site here has to skip it instead of reviving stale runtime
// state that raced the archive.
func taskArchived(task *models.Task) bool {
	return task != nil && task.ArchivedAt != nil
}

func (s *Service) writeTaskReviewState(ctx context.Context, taskID, completedSessionID string) {
	// Task lookup errors fail closed so office/archived guards cannot be bypassed
	// by a transient repository failure.
	dbTask, err := s.repo.GetTask(ctx, taskID)
	switch {
	case err != nil:
		s.logger.Warn("failed to load task before REVIEW state reconcile",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	case dbTask != nil && dbTask.IsFromOffice:
		s.logger.Debug("skipping REVIEW transition for office task",
			zap.String("task_id", taskID))
		return
	case taskArchived(dbTask):
		s.logger.Debug("skipping REVIEW transition for archived task",
			zap.String("task_id", taskID))
		return
	}

	ctx, releaseCeilingEntry := s.lockCeilingEntryAdmission(ctx, taskID)
	defer releaseCeilingEntry()
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	if completedSessionID != "" {
		if session, err := s.repo.GetTaskSession(ctx, completedSessionID); err == nil && session != nil && isWorkingSessionState(session.State) {
			s.logger.Debug("skipping task REVIEW state because completed session is active again",
				zap.String("task_id", taskID),
				zap.String("session_id", completedSessionID),
				zap.String("session_state", string(session.State)))
			return
		}
	}

	blockingSessionID, sessionsReadable := s.otherWorkingSessionID(ctx, taskID, completedSessionID)
	if !sessionsReadable {
		return
	}
	if blockingSessionID != "" {
		s.logger.Debug("skipping task REVIEW state while another session is working",
			zap.String("task_id", taskID),
			zap.String("completed_session_id", completedSessionID),
			zap.String("blocking_session_id", blockingSessionID))
		return
	}
	targetState := v1.TaskStateReview
	allowedStates := []v1.TaskState{v1.TaskStateInProgress, v1.TaskStateScheduling}
	observedDeferral, queued, queueErr := s.readValidCeilingDeferredLaunch(ctx, dbTask)
	if queueErr != nil {
		s.logger.Warn("skipping task REVIEW state reconcile while deferred launch ownership is uncertain",
			zap.String("task_id", taskID), zap.Error(queueErr))
		return
	}
	// The queue row and task route can change independently of the task-state
	// CAS. Re-read both at the final boundary. A replacement entry is not ours
	// to reconcile from this completion callback; its own admission/sweep path
	// will publish the correct projection.
	latestTask, latestTaskErr := s.repo.GetTask(ctx, taskID)
	if latestTaskErr != nil || latestTask == nil || latestTask.IsFromOffice || taskArchived(latestTask) {
		return
	}
	latestDeferral, latestQueued, latestQueueErr := s.readValidCeilingDeferredLaunch(ctx, latestTask)
	if latestQueueErr != nil {
		s.logger.Warn("skipping task REVIEW state reconcile while final deferred launch ownership is uncertain",
			zap.String("task_id", taskID), zap.Error(latestQueueErr))
		return
	}
	if queued && latestQueued {
		equivalent, compareErr := sameCeilingDeferralIdentity(observedDeferral, latestDeferral)
		if compareErr != nil || !equivalent {
			return
		}
	}
	queued = latestQueued
	if queued {
		// A sibling session can finish while the destination launch is waiting
		// for capacity. Keep the task in Scheduling so the queued destination is
		// not hidden behind a false Review state.
		targetState = v1.TaskStateScheduling
		allowedStates = append(allowedStates, v1.TaskStateReview)
	}
	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
		ctx,
		taskID,
		targetState,
		allowedStates,
	)
	if err != nil {
		s.logger.Error("failed to reconcile task runtime state",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	if !updated {
		return
	}
	s.logger.Info("task runtime state reconciled",
		zap.String("task_id", taskID))
}

//nolint:cyclop,nestif // Queue reconciliation validates independent task, record, destination, and workflow-entry state.
func (s *Service) readValidCeilingDeferredLaunch(
	ctx context.Context,
	task *models.Task,
) (models.CeilingDeferral, bool, error) {
	if task == nil || task.ArchivedAt != nil || task.State == v1.TaskStateCancelled {
		return models.CeilingDeferral{}, false, nil
	}
	raw, _, err := s.repo.GetTaskDeferredLaunch(ctx, task.ID)
	if err != nil {
		return models.CeilingDeferral{}, false, err
	}
	if raw == nil {
		return models.CeilingDeferral{}, false, nil
	}
	ceilingFlag, hasCeilingFlag := raw[models.CeilingDeferredKey]
	if !hasCeilingFlag || ceilingFlag != true {
		return models.CeilingDeferral{}, false, nil
	}
	deferral, err := models.ReadCeilingDeferral(raw)
	if err != nil {
		return models.CeilingDeferral{}, false, err
	}
	if sessionID := models.CeilingDeferralSessionID(task, deferral); sessionID != "" {
		if !models.CeilingDeferralTargetsSession(task, deferral, sessionID) {
			return models.CeilingDeferral{}, false, nil
		}
		session, sessionErr := s.repo.GetTaskSession(ctx, sessionID)
		if sessionErr != nil {
			if errors.Is(sessionErr, models.ErrTaskSessionNotFound) {
				return models.CeilingDeferral{}, false, nil
			}
			return models.CeilingDeferral{}, false, sessionErr
		}
		if session == nil || session.TaskID != task.ID || isTerminalSessionState(session.State) {
			return models.CeilingDeferral{}, false, nil
		}
		if session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning {
			return models.CeilingDeferral{}, false, nil
		}
	}
	disposition, detail, validationErr := s.validateCeilingEntry(ctx, task, deferral)
	if validationErr != nil {
		return models.CeilingDeferral{}, false, validationErr
	}
	if disposition == ceilingEntryUnavailable {
		return models.CeilingDeferral{}, false, fmt.Errorf("deferred launch ownership is unavailable: %s", detail)
	}
	return deferral, disposition == ceilingEntryValid, nil
}

func isWorkingSessionState(state models.TaskSessionState) bool {
	return sessionstate.IsWorking(state)
}

func (s *Service) otherWorkingSessionID(ctx context.Context, taskID, currentSessionID string) (string, bool) {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to list task sessions before REVIEW state reconcile",
			zap.String("task_id", taskID),
			zap.String("session_id", currentSessionID),
			zap.Error(err))
		return "", false
	}
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if currentSessionID != "" && session.ID == currentSessionID {
			continue
		}
		if isWorkingSessionState(session.State) {
			return session.ID, true
		}
	}
	return "", true
}

// writeTaskReviewStateOnCancel clears the kanban "actively working" task
// states when the user cancels a turn mid-flight by landing the task in
// REVIEW — the same bucket a normal turn completion uses, so the sidebar
// shows the green check rather than the yellow "needs input" question icon.
// Office task status reflects workflow position, not runtime cancel, so those
// tasks are left alone. Only actively-working tasks are reconciled; tasks
// already past IN_PROGRESS / SCHEDULING keep their state.
func (s *Service) writeTaskReviewStateOnCancel(ctx context.Context, taskID, sessionID string) {
	dbTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil || dbTask == nil {
		if err != nil {
			s.logger.Warn("failed to load task for cancel state reconcile",
				zap.String("task_id", taskID),
				zap.Error(err))
		}
		return
	}
	if dbTask.IsFromOffice {
		return
	}
	if taskArchived(dbTask) {
		s.logger.Debug("skipping REVIEW transition after cancel for archived task",
			zap.String("task_id", taskID))
		return
	}

	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	if sessionID != "" {
		if session, err := s.repo.GetTaskSession(ctx, sessionID); err == nil && session != nil && isWorkingSessionState(session.State) {
			s.logger.Debug("skipping task REVIEW state after cancel because session is active again",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("session_state", string(session.State)))
			return
		}
	}

	if blockingSessionID, ok := s.otherWorkingSessionID(ctx, taskID, sessionID); !ok {
		return
	} else if blockingSessionID != "" {
		s.logger.Debug("skipping task REVIEW state after cancel while another session is working",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("blocking_session_id", blockingSessionID))
		return
	}

	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
		ctx,
		taskID,
		v1.TaskStateReview,
		[]v1.TaskState{v1.TaskStateInProgress, v1.TaskStateScheduling},
	)
	if err != nil {
		s.logger.Error("failed to update task state to REVIEW",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	if !updated {
		return
	}
	s.logger.Info("task moved to REVIEW state after turn cancel",
		zap.String("task_id", taskID))
}

func (s *Service) setQueuedSessionRunningForIdentity(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	session *models.TaskSession,
) error {
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()
	oldState := session.State
	changed, updatedAt, err := s.repo.UpdateTaskSessionStateIfCurrentIdentity(
		ctx,
		identity.TaskID,
		identity.SessionID,
		identity.SessionIncarnationID,
		oldState,
		models.TaskSessionStateRunning,
		"",
	)
	if err != nil {
		return err
	}
	if !changed {
		return messagequeue.ErrSessionIdentityMismatch
	}
	session.State = models.TaskSessionStateRunning
	session.ErrorMessage = ""
	session.CompletedAt = nil
	session.UpdatedAt = updatedAt
	if oldState != models.TaskSessionStateRunning {
		s.reconcileRunningTaskStateLocked(ctx, identity.TaskID, identity.SessionID)
		s.clearTaskAutoStartFailedMarker(ctx, identity.TaskID)
		s.publishTaskSessionStateChanged(
			ctx,
			identity.TaskID,
			identity.SessionID,
			oldState,
			models.TaskSessionStateRunning,
			"",
			&updatedAt,
			session,
		)
		s.republishTaskActivityOnSettle(
			ctx, identity.TaskID, oldState, models.TaskSessionStateRunning,
		)
	}
	return nil
}

func (s *Service) setSessionRunning(ctx context.Context, taskID, sessionID string, preloadedSession ...*models.TaskSession) {
	s.setSessionRunningForExecution(ctx, taskID, sessionID, "", preloadedSession...)
}

func (s *Service) setSessionRunningForExecution(ctx context.Context, taskID, sessionID, executionID string, preloadedSession ...*models.TaskSession) {
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	// Resolve session up front so we can guard the task write against terminal
	// states. updateTaskSessionState silently no-ops for terminal sessions, so
	// without this guard a buffered tool event arriving after a CANCELLED /
	// FAILED / COMPLETED session would still clobber tasks.state to IN_PROGRESS.
	var session *models.TaskSession
	if len(preloadedSession) > 0 && preloadedSession[0] != nil {
		session = preloadedSession[0]
	} else {
		var err error
		session, err = s.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return
		}
	}
	if isTerminalSessionState(session.State) {
		return
	}
	if session.State == models.TaskSessionStateWaitingForInput &&
		!s.isExecutionCompleted(sessionID, executionID) &&
		s.sessionHasLiveClarification(ctx, sessionID) {
		// Tool-stream events from the execution that opened a clarification can
		// arrive while the MCP request is still blocked. Keep the durable input
		// barrier visible until the user answers; the clarification handler owns
		// the transition back to RUNNING.
		s.logger.Debug("ignoring stream event while clarification is pending",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", executionID))
		return
	}
	if session.State == models.TaskSessionStateWaitingForInput && s.isExecutionCompleted(sessionID, executionID) {
		s.logger.Debug("ignoring stream event for completed execution",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", executionID))
		return
	}

	// Skip the redundant task-state write when the session is already RUNNING.
	// Tool calls fire many events per turn and each was triggering an
	// UpdateTaskState(IN_PROGRESS) write that produced no actual state change
	// (2,000+ redundant writes observed on long-running turns).
	wasAlreadyRunning := session.State == models.TaskSessionStateRunning

	if updatedSession, _ := s.updateTaskSessionStateWithHook(
		ctx,
		taskID,
		sessionID,
		models.TaskSessionStateRunning,
		"",
		true,
		func() {
			s.reconcileRunningTaskStateLocked(ctx, taskID, sessionID)
		},
		session,
	); updatedSession != nil {
		if len(preloadedSession) > 0 && preloadedSession[0] != nil && preloadedSession[0] != updatedSession {
			*preloadedSession[0] = *updatedSession
		}
	}

	if wasAlreadyRunning {
		return
	}
}

// reconcileRunningTaskStateLocked requires taskRuntimeStateMu to be held.
func (s *Service) reconcileRunningTaskStateLocked(ctx context.Context, taskID, sessionID string) {
	if err := s.reconcileTaskStateForRuntimeLocked(
		ctx,
		taskID,
		sessionID,
		v1.TaskStateInProgress,
	); err != nil {
		s.logger.Error("failed to update task state to IN_PROGRESS",
			zap.String("task_id", taskID),
			zap.Error(err))
	}
}

func (s *Service) writeTaskInProgressForRuntime(ctx context.Context, taskID, sessionID string) {
	err := s.reconcileTaskStateForRuntime(ctx, taskID, sessionID, v1.TaskStateInProgress)
	if err != nil {
		s.logger.Error("failed to update task state to IN_PROGRESS",
			zap.String("task_id", taskID),
			zap.Error(err))
	}
}

func (s *Service) reconcileTaskStateForRuntime(
	ctx context.Context,
	taskID, sessionID string,
	state v1.TaskState,
) error {
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()
	return s.reconcileTaskStateForRuntimeLocked(ctx, taskID, sessionID, state)
}

func (s *Service) reconcileTaskStateForRuntimeLocked(
	ctx context.Context,
	taskID, sessionID string,
	state v1.TaskState,
) error {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if taskArchived(task) {
		return nil
	}
	if state == v1.TaskStateInProgress && task != nil && task.IsFromOffice {
		return nil
	}
	if (state == v1.TaskStateInProgress || state == v1.TaskStateFailed) &&
		task != nil && task.State == v1.TaskStateCompleted {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if state == v1.TaskStateInProgress && models.IsCompletionFollowUpSession(session.Metadata) {
		return nil
	}
	if !runtimeSessionOwnsTaskState(session, state) {
		return nil
	}
	updated, err := s.taskRepo.UpdateTaskStateIfSessionState(ctx, taskID, sessionID, session.State, state)
	if err != nil {
		return err
	}
	if updated {
		s.logger.Info("task state reconciled from active runtime",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("state", string(state)))
	}
	return nil
}

func runtimeSessionOwnsTaskState(session *models.TaskSession, state v1.TaskState) bool {
	if session == nil {
		return false
	}
	switch state {
	case v1.TaskStateInProgress:
		return sessionstate.IsWorking(session.State)
	case v1.TaskStateFailed:
		return session.State == models.TaskSessionStateFailed
	default:
		return false
	}
}

// handleCompleteStreamEvent handles the agentEventComplete stream event.
func (s *Service) handleCompleteStreamEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	s.handleCompleteStreamEventWithGuardRelease(ctx, payload, nil)
}

func (s *Service) loadCompleteEventSession(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) (*models.TaskSession, bool) {
	if payload.SessionID == "" {
		return nil, true
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil {
		s.logger.Warn("skipping complete-event processing; session lookup failed",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.Error(err))
		return nil, false
	}
	return session, true
}

// handleCompleteStreamEventWithGuardRelease processes a completion. When the
// stream handler owns a per-session guard, guardRelease unlocks it immediately
// after the session CAS and before the parked projection performs I/O.
func (s *Service) handleCompleteStreamEventWithGuardRelease(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	streamGuard *lockedCancelInFlightGuard,
) {
	s.logger.Debug("handling complete stream event",
		zap.String("task_id", payload.TaskID),
		zap.String("session_id", payload.SessionID))
	terminalMarker, terminalCompleteStream := s.terminalCompleteStreamMarker(payload.SessionID, payload.ExecutionID)

	// Load session once up front — used by storeResumeToken, state check, and setSessionWaitingForInput.
	session, ok := s.loadCompleteEventSession(ctx, payload)
	if !ok {
		return
	}

	// Update resume token with latest ACP session ID and message UUID on every turn.
	s.storeCompleteEventResumeToken(ctx, payload)

	// The lifecycle completion payload carries the durable turn captured before
	// AgentReady can admit a successor prompt. Older producers do not include
	// it, so retain the generation-keyed (or generation-less FIFO) ready mark as
	// a compatibility fallback. A miss also means this completion never went
	// through handleAgentReady's ready path (e.g. an error/interrupt that
	// completed the execution directly), so fall back to whichever snapshot the
	// branch has: terminalMarker.turnID (captured by markTerminalExecution at
	// agent.completed) for terminal completions, or a live active-turn lookup
	// for non-terminal ones.
	completionTurnID, skipTurnCompletion := s.resolveCompleteEventTurnID(ctx, payload, terminalCompleteStream, terminalMarker)
	if skipTurnCompletion {
		s.logger.Debug("ignoring native idle completion without a verified ready turn",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.String("delivery_stream_id", payload.Data.DeliveryStreamID),
			zap.Uint64("delivery_sequence", payload.Data.DeliverySequence))
		return
	}
	if session != nil {
		s.observeStreamBackgroundActivity(ctx, payload, session.State)
	}
	s.publishPromptUsage(ctx, payload, session, completionTurnID)

	if terminalCompleteStream {
		s.flushTerminalCompleteStream(ctx, payload, session, terminalMarker)
		return
	}

	completion := emptyTurnCompletionFromPayload(payload)
	if completion.completeOutput {
		s.observePromptAttempt(completion.data.SessionID, completion.data.AgentExecutionID,
			completion.data.PromptGeneration, true, false)
		s.markDynamicStreakResetPending(completion.data)
		s.flushPendingDynamicStreakReset(ctx, completion.data.SessionID, &completion.data)
	}
	// A launched successor owns the turn, as on the error path.
	if s.routeDynamicEmptyTurn(ctx, completion, session, streamGuard) {
		return
	}

	s.persistCompleteStreamOutput(ctx, payload, session, completionTurnID)
	s.completeTurnForStreamEvent(ctx, payload, completionTurnID)

	// Publish agent turn message event so the office comment bridge can
	// auto-post the agent's response as a task comment. Published here
	// (not in saveAgentTextIfPresent) because for streaming agents the
	// text is drained by message_chunk events and Data.Text is empty at
	// complete time.
	s.publishAgentTurnCompleteForTurn(ctx, payload, completionTurnID)

	// Detach any pending clarifications so WaitForResponse unblocks while the
	// overlay stays interactive for a deferred answer via the event fallback path.
	s.detachClarificationWaiters(ctx, payload.SessionID)

	// Capture a fresh git status snapshot on every turn completion so the sidebar
	// diff badge stays current even when the agent remains running (the
	// agent_completed path only fires on process exit). This also makes the
	// badge resilient to backend restarts that kill the agent process before
	// it can publish a completion event.
	//
	// We must use captureGitStatusSnapshotFresh (not the cached version) because
	// the cached workspace tracker status may predate the agent's last commit.
	// After turn completion the poll mode can drop to slow (30s) if the user
	// navigates away, so the cached value could stay stale for a long time.
	//
	// Ordinary chats release prompt admission after guarded settlement, then
	// capture synchronously before returning. Office and automation capture
	// before settlement can tear down the runtime. Every path captures even
	// when READY owns the state transition; retries cover transient Git locks.
	if s.completeEventRetainsRuntime(ctx, payload.TaskID) {
		defer func() {
			streamGuard.unlock()
			s.captureCompleteEventGitStatus(ctx, payload.SessionID)
		}()
	} else {
		s.captureCompleteEventGitStatus(ctx, payload.SessionID)
	}

	// Office sessions park at IDLE between scheduler runs; cancelled turns skip that path so the session stays promptable.
	if s.reconcileCompleteEventRuntime(ctx, payload, session, completionTurnID) {
		return
	}

	// READY events own workflow transitions and queued prompt execution.
	// If we're still RUNNING here, avoid racing READY by forcing WAITING/REVIEW.
	if s.deferCompleteEventStateTransition(payload, session) {
		return
	}

	// Positive path: this complete event owns the running→WAITING_FOR_INPUT
	// transition (no READY race). Pairs with the frontend [session:state] line
	// under the same task_id.
	s.logger.Debug("complete-event clearing running->waiting (this event owns the transition)",
		zap.String("task_id", payload.TaskID),
		zap.String("session_id", payload.SessionID),
		zap.String("prev_state", sessionStateString(session)))
	// Terminal-receipt path. Only flip the session to WAITING_FOR_INPUT
	// when the most recent agent-authored message actually asked the
	// user for input. Sibling sessions (root task, ParentID empty) keep
	// the original affordance so a finishing session on a multi-session
	// task still flips to WAITING — only subtasks (ParentID non-empty)
	// get the guard.
	s.setSessionWaitingForInputAfterComplete(ctx, payload, session, streamGuard)
}

func (s *Service) storeCompleteEventResumeToken(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload.SessionID == "" || payload.Data.ACPSessionID == "" {
		return
	}
	var lastMsgUUID string
	if data, ok := payload.Data.Data.(map[string]interface{}); ok {
		if uuid, ok := data["last_message_uuid"].(string); ok {
			lastMsgUUID = uuid
		}
	}
	s.storeResumeTokenFromStreamEvent(
		ctx, payload.TaskID, payload.SessionID, payload.ExecutionID, payload.AgentType,
		payload.Data.ACPSessionID, lastMsgUUID, payload.AttemptID,
	)
}

func (s *Service) resolveCompleteEventTurnID(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	terminalCompleteStream bool,
	terminalMarker terminalExecutionMarker,
) (string, bool) {
	if payload.Data.TurnID != "" {
		return payload.Data.TurnID, false
	}
	if mark, ok := s.takeReadyTurnMarkForTerminal(
		payload.SessionID, payload.ExecutionID, payload.Data.PromptGeneration,
		payload.Data.DeliveryStreamID, payload.Data.DeliverySequence,
	); ok {
		return mark.turnID, mark.skip
	}
	if terminalCompleteStream {
		return terminalMarker.turnID, false
	}
	if payload.Data.PromptGeneration == 0 && payload.Data.DeliverySubmissionID == "" &&
		streams.IsSyntheticAsyncTurnIdle(payload.Data.Data) {
		if turnID := s.nativeAsyncStreamTerminalTurn(ctx, payload); turnID != "" {
			return turnID, false
		}
		// No owned turn can be proven without the readiness mark; never infer a
		// successor, but keep the frame out of turn settlement.
		return "", true
	}
	return s.currentTurnIDForSession(ctx, payload.SessionID), false
}

// nativeAsyncStreamTerminalTurn resolves a native idle terminal's owner from
// stored turn state when the local readiness mark is absent (NATS reordering or
// another backend instance).
func (s *Service) nativeAsyncStreamTerminalTurn(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) string {
	turnID := s.currentTurnIDForSession(ctx, payload.SessionID)
	data := watcher.AgentEventData{
		TaskID: payload.TaskID, SessionID: payload.SessionID,
		DeliveryStreamID: payload.Data.DeliveryStreamID, DeliverySequence: payload.Data.DeliverySequence,
		PromptGeneration:      payload.Data.PromptGeneration,
		DeliverySubmissionID:  payload.Data.DeliverySubmissionID,
		NativeAsyncCompletion: true,
	}
	if s.nativeAsyncTerminalDisposition(ctx, data, turnID) == nativeAsyncTerminalStale {
		return ""
	}
	return turnID
}

func (s *Service) flushTerminalCompleteStream(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
	terminalMarker terminalExecutionMarker,
) {
	terminalTurnID := terminalMarker.turnID
	if payload.Data.TurnID != "" {
		terminalTurnID = payload.Data.TurnID
	}
	rowCtx := withStreamRowEventTime(ctx, payload)
	s.saveAgentTextForTurn(rowCtx, payload, terminalTurnID)
	s.publishAgentPlanForTurn(rowCtx, payload, terminalTurnID, false)
	s.persistTurnPromptMetadataForTurn(ctx, payload, session, terminalTurnID)
	if terminalTurnID != "" {
		s.publishAgentTurnCompleteForTurn(ctx, payload, terminalTurnID)
	}
	s.detachClarificationWaiters(ctx, payload.SessionID)
	s.logger.Debug("complete stream from terminal execution flushed final data; skipping active turn and runtime reconciliation",
		zap.String("task_id", payload.TaskID),
		zap.String("session_id", payload.SessionID),
		zap.String("agent_execution_id", payload.ExecutionID),
		zap.String("turn_id", terminalTurnID))
}

func (s *Service) persistCompleteStreamOutput(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
	completionTurnID string,
) {
	rowCtx := withStreamRowEventTime(ctx, payload)
	if completionTurnID != "" {
		s.saveAgentTextForTurn(rowCtx, payload, completionTurnID)
		s.publishAgentPlanForTurn(rowCtx, payload, completionTurnID, false)
		s.persistTurnPromptMetadataForTurn(ctx, payload, session, completionTurnID)
		return
	}
	s.saveAgentTextIfPresent(rowCtx, payload)
	s.publishAgentPlanIfPresent(rowCtx, payload)
	s.persistTurnPromptMetadata(ctx, payload, session)
}

func (s *Service) captureCompleteEventGitStatus(ctx context.Context, sessionID string) {
	if sessionID != "" {
		s.captureGitStatusSnapshotWithRetry(ctx, sessionID)
	}
}

func (s *Service) completeEventRetainsRuntime(ctx context.Context, taskID string) bool {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false
	}
	return !task.IsFromOffice && task.Origin != models.TaskOriginAutomationTask && task.Origin != models.TaskOriginAutomationRun
}

func (s *Service) reconcileCompleteEventRuntime(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
	completionTurnID string,
) bool {
	if session == nil {
		return false
	}
	stopReason := extractStopReason(payload)
	if !extractCompleteIsError(payload) && extractCompleteErrorMessage(payload) == "" &&
		s.handleOfficeTurnComplete(ctx, payload.TaskID, payload.SessionID, session, stopReason, completionTurnID) {
		return true
	}
	if payload.Data.TurnID != "" && payload.Data.TurnID == completionTurnID {
		if !s.observeAutomationRetryTurnTerminal(ctx, payload.TaskID, payload.SessionID, completionTurnID, payload.ExecutionID) {
			return false
		}
	}

	return s.handleAutomationTurnCompleteForTurn(
		ctx,
		payload.TaskID,
		payload.SessionID,
		session,
		completionTurnID,
		stopReason,
		extractCompleteIsError(payload),
		extractCompleteErrorMessage(payload),
	)
}

func (s *Service) deferCompleteEventStateTransition(
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
) bool {
	if session == nil || session.State != models.TaskSessionStateRunning {
		return false
	}
	// Deferring the running→waiting transition to a READY event. If no READY
	// follows, the session stays RUNNING and the chat UI keeps showing the
	// agent as working even though the turn already completed. This is the
	// backend half of the frontend [session:state] trace — filter both by the
	// same task_id to see whether a clear ever lands.
	s.logger.Debug("complete-event deferring running->waiting to READY (turn done, state not yet cleared)",
		zap.String("task_id", payload.TaskID),
		zap.String("session_id", payload.SessionID))
	return true
}

func (s *Service) setSessionWaitingForInputAfterComplete(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
	streamGuard *lockedCancelInFlightGuard,
) {
	var releaseBeforeProbe func()
	if streamGuard != nil {
		releaseBeforeProbe = streamGuard.unlock
	}
	s.setSessionWaitingForInputIfRequestedWithHook(
		ctx,
		payload.TaskID,
		payload.SessionID,
		releaseBeforeProbe,
		session,
	)
}

func (s *Service) detachClarificationWaiters(ctx context.Context, sessionID string) {
	if s.clarificationCanceller == nil || sessionID == "" {
		return
	}
	n, err := s.clarificationCanceller.DetachSessionAndNotify(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to detach pending clarifications on turn complete",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if n > 0 {
		s.logger.Info("detached pending clarifications on turn complete",
			zap.String("session_id", sessionID),
			zap.Int("count", n))
	}
}

func (s *Service) expireClarificationWaiters(ctx context.Context, sessionID string) error {
	if s.clarificationCanceller == nil || sessionID == "" {
		return nil
	}
	n, err := s.clarificationCanceller.ExpireSessionAndNotify(ctx, sessionID)
	if n > 0 {
		s.logger.Info("expired pending clarifications on terminal session",
			zap.String("session_id", sessionID),
			zap.Int("count", n))
	}
	return err
}

const terminalClarificationExpiryTimeout = 10 * time.Second

func (s *Service) expireTerminalClarificationWaiters(ctx context.Context, sessionID string) error {
	expireCtx, cancel := context.WithTimeout(ctx, terminalClarificationExpiryTimeout)
	defer cancel()
	return s.expireClarificationWaiters(expireCtx, sessionID)
}

// sessionStateString renders a session's state for logging, returning "" when
// the session is nil (e.g. a complete event with no session ID). Kept tiny so
// state-transition trace logs don't add branching to their hot-path callers.
func sessionStateString(session *models.TaskSession) string {
	if session == nil {
		return ""
	}
	return string(session.State)
}

func emptyTurnCompletionFromPayload(payload *lifecycle.AgentStreamEventPayload) emptyTurnCompletion {
	executionID := payload.ExecutionID
	if executionID == "" {
		executionID = payload.AgentID
	}
	return emptyTurnCompletion{
		data: watcher.AgentEventData{
			TaskID:             payload.TaskID,
			SessionID:          payload.SessionID,
			OwnerKind:          string(payload.OwnerKind),
			AgentExecutionID:   executionID,
			AgentProfileID:     payload.AgentProfileID,
			ExecutionProfileID: payload.ExecutionProfileID,
			PromptGeneration:   payload.Data.PromptGeneration,
		},
		stopReason:                 extractStopReason(payload),
		isError:                    extractCompleteIsError(payload),
		completeOutput:             completeFrameCarriesOutput(payload),
		configurationCommandResult: payload.Data.ConfigurationCommandResult,
	}
}

// completeFrameCarriesOutput reports whether a completion frame itself carries
// assistant output: message text (persisted by saveAgentTextForTurn) or plan
// content (persisted by publishAgentPlanForTurn). Output present only here, and
// not in earlier stream events, still means the turn produced content.
func completeFrameCarriesOutput(payload *lifecycle.AgentStreamEventPayload) bool {
	if payload == nil || payload.Data == nil {
		return false
	}
	if strings.TrimSpace(payload.Data.Text) != "" {
		return true
	}
	if data, ok := payload.Data.Data.(map[string]interface{}); ok {
		if planContent, ok := data["plan_content"].(string); ok && strings.TrimSpace(planContent) != "" {
			return true
		}
	}
	return false
}

// Mirrors the same read in lifecycle/manager_events.go.
func extractStopReason(payload *lifecycle.AgentStreamEventPayload) string {
	if payload == nil || payload.Data == nil {
		return ""
	}
	data, ok := payload.Data.Data.(map[string]interface{})
	if !ok {
		return ""
	}
	sr, _ := data["stop_reason"].(string)
	return sr
}

func extractCompleteIsError(payload *lifecycle.AgentStreamEventPayload) bool {
	if payload == nil || payload.Data == nil {
		return false
	}
	data, ok := payload.Data.Data.(map[string]interface{})
	if !ok {
		return false
	}
	isError, _ := data["is_error"].(bool)
	return isError
}

func extractCompleteErrorMessage(payload *lifecycle.AgentStreamEventPayload) string {
	if payload == nil || payload.Data == nil {
		return ""
	}
	if payload.Data.Error != "" {
		return payload.Data.Error
	}
	// Complete-event text is user-facing agent output; only structured error
	// fields should become AutomationRun.error_message.
	data, ok := payload.Data.Data.(map[string]interface{})
	if !ok {
		return ""
	}
	if message, ok := data["error"].(string); ok {
		return message
	}
	if message, ok := data["message"].(string); ok {
		return message
	}
	return ""
}

// Mirrors the "cancelled" literal in lifecycle/manager_events.go — not extracted to avoid cross-package coupling.
const stopReasonCancelled = "cancelled"

// Returns true when handled as office (state→IDLE + StopAgent); stopReason "cancelled" returns false to keep the session promptable.
func (s *Service) handleOfficeTurnComplete(
	ctx context.Context, taskID, sessionID string, session *models.TaskSession, stopReason, completionTurnID string,
) bool {
	if session == nil || session.AgentProfileID == "" {
		return false
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || !task.IsFromOffice {
		return false
	}

	if stopReason == stopReasonCancelled {
		s.publishOfficeTurnSettlement(ctx, taskID, sessionID, session, completionTurnID)
		s.logger.Info("office turn cancelled by user — skipping IDLE flip, deferring to cancel handler",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("stop_reason", stopReason))
		return false
	}

	settlementSnapshot := *session
	teardown := func() {
		if s.teardownOfficeTurn(ctx, taskID, sessionID, session, completionTurnID) {
			s.publishOfficeTurnSettlement(ctx, taskID, sessionID, &settlementSnapshot, completionTurnID)
		}
	}
	// The relaunch that this teardown must not stop takes the executor's
	// per-session launch/stop lock. Running the ownership decision and the
	// teardown inside that same lock serializes them.
	if s.executor != nil {
		s.executor.WithSessionOwnership(sessionID, teardown)
	} else {
		teardown()
	}
	return true
}

// teardownOfficeTurn flips a completed Office turn's session to IDLE and stops
// the execution that turn owned. It runs while the executor's per-session
// launch/stop lock is held, so a successor relaunch cannot start between the
// ownership read and the stop; a relaunch that already holds the lock is
// observed here and keeps its execution.
func (s *Service) teardownOfficeTurn(
	ctx context.Context, taskID, sessionID string, session *models.TaskSession, completionTurnID string,
) bool {
	if s.officeSessionRelaunchedSince(ctx, taskID, sessionID, session, completionTurnID) {
		return true
	}
	if session.AgentExecutionID != "" && s.agentManager == nil {
		return false
	}

	s.logger.Info("office turn complete — IDLE + tearing down execution",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("agent_profile_id", session.AgentProfileID))

	// State flip first so the workflow handler doesn't ping-pong on the
	// AgentStopped → handleAgentCompleted path. The flip is a compare-and-set
	// against the completion snapshot's state: a successor that moved the
	// session out of that state wins, and this stale completion stops here.
	// An already-IDLE session is this turn's own earlier teardown, so the
	// execution stop below still runs.
	if _, changed := s.updateTaskSessionStateWithHook(
		ctx, taskID, sessionID, models.TaskSessionStateIdle, "", false, nil, session,
	); !changed {
		current, err := s.repo.GetTaskSession(ctx, sessionID)
		if err != nil || current == nil || current.State != models.TaskSessionStateIdle {
			s.logger.Info("office turn complete — session moved on, skipping stale teardown",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID))
			return false
		}
	}

	if s.agentManager != nil && session.AgentExecutionID != "" {
		// Tears down the agent subprocess + executor backend + agentctl
		// connection. The session's acp_session_id stays on the row for the
		// next session/load on the next run.
		if err := s.agentManager.StopAgent(ctx, session.AgentExecutionID, false); err != nil {
			s.logger.Warn("failed to stop office agent on turn complete",
				zap.String("session_id", sessionID),
				zap.String("agent_execution_id", session.AgentExecutionID),
				zap.Error(err))
			return false
		}
	}
	return true
}

// officeSessionRelaunchedSince reloads the session right before the Office
// teardown. The teardown runs after a synchronous git-status capture, so the
// session may already serve the next run on the same live execution; flipping
// it IDLE and stopping that execution would fail the new run.
func (s *Service) officeSessionRelaunchedSince(
	ctx context.Context, taskID, sessionID string, snapshot *models.TaskSession, completionTurnID string,
) bool {
	current, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || current == nil {
		return false
	}
	relaunched := current.State == models.TaskSessionStateStarting ||
		(current.State == models.TaskSessionStateRunning && snapshot.State != models.TaskSessionStateRunning) ||
		(current.AgentExecutionID != "" && snapshot.AgentExecutionID != "" &&
			current.AgentExecutionID != snapshot.AgentExecutionID) ||
		s.sessionTurnAdvancedSince(ctx, sessionID, completionTurnID)
	if !relaunched {
		return false
	}
	s.logger.Info("office turn complete — session relaunched, skipping stale teardown",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("snapshot_state", string(snapshot.State)),
		zap.String("current_state", string(current.State)),
		zap.String("snapshot_execution_id", snapshot.AgentExecutionID),
		zap.String("current_execution_id", current.AgentExecutionID),
		zap.String("completion_turn_id", completionTurnID))
	return true
}

// sessionTurnAdvancedSince reports whether the session is running a turn other
// than the one that just completed. A relaunched session reuses the same live
// execution, so the execution id is unchanged; the new turn is the signal that
// distinguishes it from the completing turn.
func (s *Service) sessionTurnAdvancedSince(ctx context.Context, sessionID, completionTurnID string) bool {
	if completionTurnID == "" {
		return false
	}
	currentTurnID := s.currentTurnIDForSession(ctx, sessionID)
	return currentTurnID != "" && currentTurnID != completionTurnID
}

// handleAgentPlanEvent handles agent_plan events from tool calls (e.g. ExitPlanMode).
func (s *Service) handleAgentPlanEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload.SessionID == "" || payload.Data.PlanContent == "" || s.messageCreator == nil {
		return
	}
	sessionID := payload.SessionID
	turnID := s.getActiveTurnIDForPlanEvent(ctx, payload)
	rowCtx := withStreamRowEventTime(ctx, payload)
	if payload.Data.ToolCallID == "" {
		if err := s.messageCreator.CreateSessionMessage(
			rowCtx, payload.TaskID, payload.Data.PlanContent, sessionID,
			string(models.MessageTypeAgentPlan), turnID, nil, false,
		); err != nil {
			s.logger.Error("failed to create uncorrelated agent plan message",
				zap.String("task_id", payload.TaskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return
	}
	if err := s.messageCreator.UpsertAgentPlanMessage(
		rowCtx, payload.TaskID, payload.Data.ToolCallID, sessionID, payload.Data.PlanContent, turnID,
	); err != nil {
		s.logger.Error("failed to upsert agent plan message",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// publishAgentPlanIfPresent extracts plan_content from a complete event and creates
// a dedicated agent_plan message in the session.
func (s *Service) publishAgentPlanIfPresent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	s.publishAgentPlanForTurn(ctx, payload, "", true)
}

func (s *Service) publishAgentPlanForTurn(ctx context.Context, payload *lifecycle.AgentStreamEventPayload, turnID string, allowLazyTurn bool) {
	if payload.SessionID == "" || payload.Data.Data == nil || s.messageCreator == nil {
		return
	}
	dataMap, ok := payload.Data.Data.(map[string]interface{})
	if !ok {
		return
	}
	planContent, ok := dataMap["plan_content"].(string)
	if !ok || planContent == "" {
		return
	}

	sessionID := payload.SessionID
	if turnID == "" && allowLazyTurn {
		turnID = s.getActiveTurnIDForPlanEvent(ctx, payload)
	}
	if turnID == "" {
		return
	}
	if err := s.messageCreator.CreateSessionMessage(
		withStreamRowEventTime(ctx, payload), payload.TaskID, planContent, sessionID,
		string(models.MessageTypeAgentPlan), turnID, nil, false,
	); err != nil {
		s.logger.Error("failed to create agent plan message",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// usageEventIDFor derives the office cost subscriber's idempotency key from
// immutable upstream identity — session, execution, and prompt generation —
// instead of minting a fresh random value on every call. A minted-per-call
// key can only dedup literal redelivery of the identical *bus.Event object,
// which neither event bus provides (see internal/events/bus/{memory,nats}.go
// — the memory bus delivers once synchronously with no retry, and the NATS
// bus is plain core pub/sub, not JetStream). The real duplicate source is
// the SAME underlying completion frame reaching publishPromptUsage twice —
// e.g. a reconnecting WS client replaying a buffered stream event.
//
// promptGeneration==0 means this completion carries no generation tracking
// at all (see claimPromptCompletion's early return in the lifecycle
// package); deriving a key from (session, execution, 0) there would collide
// across genuinely distinct turns on a generation-less transport and
// silently under-count cost, which is worse than the duplicate-row bug this
// fixes. Fall back to a random id in that narrow case — unchanged from
// prior behavior there.
func usageEventIDFor(sessionID, executionID string, promptGeneration uint64) string {
	if sessionID == "" || executionID == "" || promptGeneration == 0 {
		return uuid.New().String()
	}
	name := fmt.Sprintf("%s\x00%s\x00%d", sessionID, executionID, promptGeneration)
	return uuid.NewSHA1(usageEventIDNamespace, []byte(name)).String()
}

func nativeUsageEventIDFor(sessionID string, observation *streams.NativeUsageObservation) string {
	if sessionID == "" || observation == nil || observation.ProviderThreadID == "" || observation.ProviderTurnID == "" {
		return uuid.New().String()
	}
	identity := observation.ProviderResponseID
	if identity == "" {
		identity = observation.Source
	}
	name := fmt.Sprintf("native\x00%s\x00%s\x00%s\x00%s", sessionID, observation.ProviderThreadID, observation.ProviderTurnID, identity)
	return uuid.NewSHA1(usageEventIDNamespace, []byte(name)).String()
}

// publishPromptUsage broadcasts prompt token usage to the WebSocket for the
// frontend and to the office cost subscriber. Model and agent type (CLI
// engine slug) come from payload first; when absent (which is the common
// case — CurrentModelID only travels on session_models frames) we fall back
// to the session's AgentProfileSnapshot, populated at session creation and
// refreshed by persistSessionModel on ACP model updates.
// AgentProfileID always comes from the persistent task session. It must not
// be resolved from the mutable workflow runner projection after publication.
//
// turnID is supplied by the caller from captured turn identity; this function
// never falls back to the active turn. usageEventID is derived here, once, at
// the single publish site by usageEventIDFor — that is what makes it a stable
// idempotency key across a republished frame; a downstream consumer deriving
// its own would defeat the point.
func (s *Service) publishPromptUsage(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
	turnID string,
) {
	sessionID := payload.SessionID
	if sessionID == "" || s.eventBus == nil || payload.Data.Usage == nil {
		return
	}

	model, agentType := resolvePromptUsageLabels(payload, session)
	agentProfileID := ""
	if session != nil {
		agentProfileID = session.AgentProfileID
	}

	usage := *payload.Data.Usage
	if usage.UsageTransport == "" {
		usage.UsageTransport = "acp"
	}
	if usage.UsageLifecycle == "" {
		usage.UsageLifecycle = usageLifecycleLive
	}
	eventPayload := lifecycle.SessionPromptUsageEventPayload{
		TaskID:         payload.TaskID,
		SessionID:      sessionID,
		AgentID:        payload.AgentID,
		AgentProfileID: agentProfileID,
		AgentType:      agentType,
		Model:          model,
		Usage:          &usage,
		Timestamp:      time.Now().UTC().Format(time.RFC3339),
		TurnID:         turnID,
		UsageBindingID: s.usageBindingIDForTurn(ctx, sessionID, turnID),
		UsageEventID: usageEventIDFor(
			sessionID, payload.ExecutionID, payload.Data.PromptGeneration,
		),
	}
	var publishErr error
	for attempt := 0; attempt < 3; attempt++ {
		publishErr = s.admitAndPublishUsage(ctx, eventPayload)
		if publishErr == nil {
			break
		}
		select {
		case <-ctx.Done():
			attempt = 3
		case <-time.After(time.Duration(attempt+1) * 10 * time.Millisecond):
		}
	}
	if publishErr != nil {
		if s.logger != nil {
			s.logger.Warn("prompt usage was not admitted",
				zap.String("stage", "admission"), zap.String("outcome", "gap"),
				zap.String("correlation_id", usage.CorrelationID), zap.Error(publishErr))
		}
		s.recordPromptUsageAdmissionLoss(ctx, payload, session, turnID, &usage)
	}
}

func (s *Service) recordPromptUsageAdmissionLoss(ctx context.Context, payload *lifecycle.AgentStreamEventPayload, session *models.TaskSession, turnID string, usage *streams.PromptUsage) {
	if s == nil || payload == nil || usage == nil {
		return
	}
	eventID := usageEventIDFor(payload.SessionID, payload.ExecutionID, payload.Data.PromptGeneration)
	event := &models.TaskUsageEvent{
		UsageEventID: eventID, TaskID: payload.TaskID, SessionID: payload.SessionID, TurnID: turnID,
		Transport: usage.UsageTransport, Lifecycle: usage.UsageLifecycle,
		CorrelationID: usage.CorrelationID, OccurredAt: time.Now().UTC(),
	}
	if event.Transport == "" {
		event.Transport = "acp"
	}
	if event.CorrelationID == "" {
		sum := sha256.Sum256([]byte("usage-admission:" + eventID))
		event.CorrelationID = "usage-" + hex.EncodeToString(sum[:8])
	}
	if model, agentType := resolvePromptUsageLabels(payload, session); model != "" || agentType != "" {
		event.Model, event.AgentType = model, agentType
	}
	if usage.ProviderReportedCostCumulativePresent || usage.CounterGapReason == "missing_counter_endpoint" {
		event.CounterMode = "cumulative"
		event.CounterKey = usage.CounterKey
		event.CounterCurrency = usage.CostCurrency
		event.CounterEpoch = usage.CounterEpoch
	}
	if usage.ProviderReportedCostCumulativePresent {
		amount := usage.ProviderReportedCostCumulativeSubcents
		event.CumulativeCostCents = &amount
	}
	s.recordUsageAdmissionLoss(ctx, event, models.UsageGapAdmissionFailed)
}

func nativeUsageFrameFromPayload(payload *lifecycle.AgentStreamEventPayload) *nativeUsageStreamFrame {
	if payload == nil {
		return nil
	}
	frame := &nativeUsageStreamFrame{
		TaskID: payload.TaskID, SessionID: payload.SessionID,
		ExecutionID: payload.ExecutionID, AgentID: payload.AgentID, AgentType: payload.AgentType,
	}
	if payload.Data != nil {
		frame.Data = &nativeUsageStreamData{
			ACPSessionID: payload.Data.ACPSessionID, OperationID: payload.Data.OperationID,
			TurnID: payload.Data.TurnID, CurrentModelID: payload.Data.CurrentModelID,
			ParentToolCallID: payload.Data.ParentToolCallID,
			PromptGeneration: payload.Data.PromptGeneration,
			Usage:            payload.Data.Usage,
			UsageObservation: payload.Data.UsageObservation,
		}
	}
	return frame
}

func (s *Service) persistNativeUsageBinding(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	s.persistNativeUsageBindingFrame(ctx, nativeUsageFrameFromPayload(payload))
}

func (s *Service) publishNativeUsageObservation(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) {
	s.publishNativeUsageObservationFrame(ctx, nativeUsageFrameFromPayload(payload))
}

func (s *Service) publishNativeUsageObservationResolvedFrame(
	ctx context.Context,
	frame *nativeUsageStreamFrame,
) (bool, error) {
	if !nativeUsageObservationReadyFrame(s, frame) {
		return false, nil
	}
	observation := frame.Data.UsageObservation
	turnID, session, agentType, binding, ok := s.resolveNativeUsageObservationBindingFrame(ctx, frame)
	if !ok {
		return false, nil
	}
	usage := *frame.Data.Usage
	usage.PriceSuppressed = usage.PriceSuppressed || observation.PriceSuppressed
	model := observation.Model
	if model == "" && binding != nil && binding.Model != "" {
		model = binding.Model
	}
	if model == "" && observation.Scope != "child" {
		model = frame.Data.CurrentModelID
	}
	eventPayload := lifecycle.SessionPromptUsageEventPayload{
		TaskID:           frame.TaskID,
		SessionID:        frame.SessionID,
		AgentID:          frame.AgentID,
		AgentProfileID:   session.AgentProfileID,
		AgentType:        agentType,
		Model:            model,
		Usage:            &usage,
		UsageObservation: observation,
		Timestamp:        frame.OccurredAt.UTC().Format(time.RFC3339Nano),
		TurnID:           turnID,
		UsageBindingID:   s.usageBindingIDForTurn(ctx, frame.SessionID, turnID),
		UsageEventID:     nativeUsageEventIDFor(frame.SessionID, observation),
	}
	if err := s.admitAndPublishUsage(ctx, eventPayload); err != nil {
		if s.logger != nil {
			s.logger.Warn("native usage admission pending", zap.String("stage", "admission"), zap.Error(err))
		}
		return false, err
	}
	return true, nil
}

func (s *Service) admitAndPublishUsage(ctx context.Context, payload lifecycle.SessionPromptUsageEventPayload) error {
	event := bus.NewEvent(events.SessionPromptUsageUpdated, "orchestrator", payload)
	if s.usageAdmission != nil {
		if err := s.usageAdmission(ctx, event); err != nil {
			return err
		}
		event.Source = events.SessionPromptUsageAdmittedSource
	}
	subject := events.BuildSessionPromptUsageSubject(payload.SessionID)
	err := s.eventBus.Publish(ctx, subject, event)
	if err == nil || s.usageAdmission == nil {
		return err
	}
	if s.logger != nil {
		s.logger.Warn("failed to notify subscribers of admitted usage", zap.String("stage", "publish"), zap.Error(err))
	}
	return nil
}

func (s *Service) usageBindingIDForTurn(ctx context.Context, sessionID, turnID string) string {
	if s.turnService == nil || sessionID == "" || turnID == "" {
		return ""
	}
	turn, err := s.turnService.GetTurn(ctx, turnID)
	if err != nil || turn == nil || turn.TaskSessionID != sessionID {
		return ""
	}
	return turn.UsageBindingID
}

func resolvePromptUsageLabels(
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
) (string, string) {
	model := ""
	if payload != nil && payload.Data != nil {
		model = payload.Data.CurrentModelID
	}
	agentType := ""
	if session != nil && session.AgentProfileSnapshot != nil {
		if model == "" {
			if m, ok := session.AgentProfileSnapshot[sessionModelConfigKey].(string); ok {
				model = m
			}
		}
		if t, ok := session.AgentProfileSnapshot["agent_name"].(string); ok {
			agentType = t
		}
	}
	return model, agentType
}

func (s *Service) persistTurnPromptMetadata(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
) {
	if payload == nil || payload.Data == nil || payload.SessionID == "" || payload.Data.Usage == nil || s.turnService == nil {
		return
	}
	turn, err := s.turnService.GetActiveTurn(ctx, payload.SessionID)
	if err != nil {
		s.logger.Warn("failed to get active turn for prompt usage metadata",
			zap.String("session_id", payload.SessionID),
			zap.Error(err))
		return
	}
	if turn == nil {
		return
	}
	s.persistPromptMetadataOnTurn(ctx, payload, session, turn)
}

func (s *Service) persistTurnPromptMetadataForTurn(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
	turnID string,
) {
	if payload == nil || payload.Data == nil || payload.SessionID == "" || payload.Data.Usage == nil || s.turnService == nil || turnID == "" {
		return
	}
	turn, err := s.turnService.GetTurn(ctx, turnID)
	if err != nil {
		s.logger.Warn("failed to get terminal turn for prompt usage metadata",
			zap.String("turn_id", turnID),
			zap.String("session_id", payload.SessionID),
			zap.Error(err))
		return
	}
	if turn == nil {
		return
	}
	s.persistPromptMetadataOnTurn(ctx, payload, session, turn)
}

func (s *Service) persistPromptMetadataOnTurn(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
	session *models.TaskSession,
	turn *models.Turn,
) {
	model, agentType := resolvePromptUsageLabels(payload, session)
	updates := map[string]interface{}{
		"prompt_usage": promptUsageMetadata(payload.Data.Usage),
	}
	if model != "" {
		updates[sessionModelConfigKey] = model
	}
	if agentType != "" {
		updates["agent_type"] = agentType
	}
	if payload.AgentID != "" {
		updates["agent_id"] = payload.AgentID
	}
	if err := s.turnService.PatchTurnMetadata(ctx, turn.TaskSessionID, turn.ID, updates); err != nil {
		s.logger.Warn("failed to persist prompt usage metadata on turn",
			zap.String("turn_id", turn.ID),
			zap.String("session_id", payload.SessionID),
			zap.Error(err))
	}
}

func promptUsageMetadata(usage *streams.PromptUsage) map[string]interface{} {
	if usage == nil {
		return nil
	}
	return map[string]interface{}{
		"input_tokens":                    usage.InputTokens,
		"output_tokens":                   usage.OutputTokens,
		"output_tokens_present":           usage.OutputTokensPresent,
		"cached_read_tokens":              usage.CachedReadTokens,
		"cached_write_tokens":             usage.CachedWriteTokens,
		"thought_tokens":                  usage.ThoughtTokens,
		"total_tokens":                    usage.TotalTokens,
		"provider_reported_cost_subcents": usage.ProviderReportedCostSubcents,
		"provider_reported_cost_present":  usage.ProviderReportedCostPresent,
		"estimated":                       usage.Estimated,
	}
}

func (s *Service) handleSessionInfoEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload == nil || payload.Data == nil || payload.SessionID == "" || s.repo == nil {
		return
	}
	if !s.resumeAttemptAllowsExecution(payload.SessionID, payload.ExecutionID, payload.AttemptID) {
		return
	}
	if currentACPSessionID := s.currentACPSessionID(payload.SessionID); currentACPSessionID != "" &&
		payload.Data.ACPSessionID != "" && payload.Data.ACPSessionID != currentACPSessionID {
		s.logger.Info("dropping session info from stale ACP session generation",
			zap.String("session_id", payload.SessionID),
			zap.String("acp_session_id", payload.Data.ACPSessionID),
			zap.String("current_acp_session_id", currentACPSessionID))
		return
	}
	if payload.Data != nil {
		s.adoptNativeTaskTitle(ctx, payload.TaskID, payload.SessionID, payload.Data.SessionTitle, payload.Data.TaskTitleCandidate)
	}
	info, err := s.mergedACPSessionInfo(ctx, payload.SessionID, payload.Data)
	if err != nil {
		s.logger.Warn("failed to read existing ACP session info",
			zap.String("session_id", payload.SessionID),
			zap.String("acp_session_id", payload.Data.ACPSessionID),
			zap.Error(err))
		return
	}
	if err := s.repo.SetSessionMetadataKey(ctx, payload.SessionID, "acp", info); err != nil {
		s.logger.Warn("failed to persist ACP session info",
			zap.String("session_id", payload.SessionID),
			zap.String("acp_session_id", payload.Data.ACPSessionID),
			zap.Error(err))
		return
	}
	if s.eventBus == nil {
		return
	}
	eventPayload := lifecycle.SessionInfoEventPayload{
		TaskID:           payload.TaskID,
		SessionID:        payload.SessionID,
		AgentID:          payload.AgentID,
		ACPSessionID:     stringFromMap(info, "session_id"),
		SessionTitle:     stringFromMap(info, "title"),
		SessionUpdatedAt: stringFromMap(info, "updated_at"),
		SessionMeta:      mapFromMap(info, "meta"),
		Timestamp:        time.Now().UTC().Format(time.RFC3339),
	}
	subject := events.BuildSessionInfoSubject(payload.SessionID)
	if err := s.eventBus.Publish(ctx, subject, bus.NewEvent(events.SessionInfoUpdated, "orchestrator", eventPayload)); err != nil {
		s.logger.Warn("failed to publish ACP session info",
			zap.String("session_id", payload.SessionID),
			zap.String("acp_session_id", eventPayload.ACPSessionID),
			zap.Error(err))
	}
}

func (s *Service) mergedACPSessionInfo(
	ctx context.Context,
	sessionID string,
	data *lifecycle.AgentStreamEventData,
) (map[string]interface{}, error) {
	info := map[string]interface{}{
		"session_id": "",
		"title":      "",
		"updated_at": "",
		"meta":       map[string]any{},
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session != nil {
		if existing, ok := session.Metadata["acp"].(map[string]interface{}); ok {
			for key, value := range existing {
				info[key] = value
			}
		}
	}
	existingACPSessionID := stringFromMap(info, "session_id")
	if data.ACPSessionID != "" {
		info["session_id"] = data.ACPSessionID
	}
	if data.SessionTitle != "" {
		info["title"] = data.SessionTitle
	}
	if data.SessionUpdatedAt != "" {
		info["updated_at"] = data.SessionUpdatedAt
	}
	attachmentChanged := data.ACPSessionID != "" &&
		existingACPSessionID != "" &&
		data.ACPSessionID != existingACPSessionID
	if data.SessionMeta != nil || attachmentChanged {
		existingMeta, _ := info["meta"].(map[string]any)
		incomingMeta := data.SessionMeta
		if incomingMeta == nil {
			incomingMeta = map[string]any{}
		}
		mergedMeta, clearWatermark := mergeACPGoalMetaWithClearWatermark(
			existingMeta,
			incomingMeta,
			attachmentChanged,
			info[goalClearWatermarkInfoKey],
		)
		info["meta"] = mergedMeta
		if clearWatermark == nil {
			delete(info, goalClearWatermarkInfoKey)
		} else {
			info[goalClearWatermarkInfoKey] = clearWatermark
		}
	}
	return info, nil
}

func stringFromMap(values map[string]interface{}, key string) string {
	value, _ := values[key].(string)
	return value
}

func mapFromMap(values map[string]interface{}, key string) map[string]any {
	value, _ := values[key].(map[string]any)
	return value
}

// handleAvailableCommandsEvent broadcasts available_commands events to the WebSocket for the frontend.
func (s *Service) handleAvailableCommandsEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	sessionID := payload.SessionID
	if sessionID == "" || s.eventBus == nil || len(payload.Data.AvailableCommands) == 0 {
		return
	}
	eventPayload := lifecycle.AvailableCommandsEventPayload{
		TaskID:            payload.TaskID,
		SessionID:         sessionID,
		AgentID:           payload.AgentID,
		AvailableCommands: payload.Data.AvailableCommands,
	}
	subject := events.BuildAvailableCommandsSubject(sessionID)
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(events.AvailableCommandsUpdated, "orchestrator", eventPayload))
}

// handleSessionModeEvent broadcasts session_mode events to the WebSocket for the frontend.
// An empty CurrentModeID means the agent has exited its special mode (e.g. plan mode ended).
func (s *Service) handleSessionModeEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	sessionID := payload.SessionID
	if sessionID == "" || s.eventBus == nil {
		return
	}
	settingsLock := s.sessionSettingsSnapshotLock(sessionID)
	settingsLock.Lock()
	defer settingsLock.Unlock()
	identity := sessionSettingsEventIdentity{
		AttemptID: payload.AttemptID, ExecutionID: payload.ExecutionID,
		ExecutionProfileID: payload.ExecutionProfileID,
		SourceGeneration:   payload.SessionSettingsSourceGeneration,
		SettingsGeneration: payload.Data.SessionSettingsGeneration,
	}
	if sessionSettingsEventIsStale(ctx, s.repo, sessionID, identity, true) {
		return
	}
	// Persist the agent-reported mode to session metadata so the user's chosen
	// permission mode survives a backend restart / SSR reload, mirroring how the
	// current model is persisted. Only non-empty modes are stored — an empty
	// CurrentModeID means the agent left a special mode, with nothing sticky to keep.
	if mode := payload.Data.CurrentModeID; mode != "" {
		if payload.Data.SessionSettingsPolicy == streams.SessionSettingsPolicyProviderRestored {
			// Keep provider-effective state in the selector projection without
			// replacing the mode that ordinary launches must still enforce.
			s.persistProviderRestoredSessionModeSnapshot(ctx, sessionID, identity, mode)
		} else {
			s.persistSessionMode(ctx, sessionID, mode)
			s.persistSessionModeSnapshot(ctx, sessionID, identity, mode)
		}
	} else if payload.Data.SessionSettingsPolicy == streams.SessionSettingsPolicyProviderRestored {
		// Empty means the restored effective mode is unknown. Clear a snapshot
		// from an older recovery attempt rather than presenting it as current.
		s.persistProviderRestoredSessionModeSnapshot(ctx, sessionID, identity, "")
	}

	eventPayload := lifecycle.SessionModeEventPayload{
		TaskID:                payload.TaskID,
		SessionID:             sessionID,
		AgentID:               payload.AgentID,
		CurrentModeID:         payload.Data.CurrentModeID,
		SessionSettingsPolicy: s.sessionSettingsProjectionPolicy(ctx, sessionID, identity, payload.Data.SessionSettingsPolicy),
		AvailableModes:        payload.Data.AvailableModes,
		RequestedModeID:       payload.Data.RequestedModeID,
		Timestamp:             time.Now().UTC().Format(time.RFC3339),
	}
	subject := events.BuildSessionModeSubject(sessionID)
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(events.SessionModeChanged, "orchestrator", eventPayload))
}

// persistSessionMode stores the agent-reported session permission mode in the
// session metadata using a targeted json_set, so other metadata keys (plan_mode,
// acp_session_id, …) are preserved. See issue #1183.
func (s *Service) persistSessionMode(ctx context.Context, sessionID, modeID string) {
	if s.repo == nil {
		return
	}
	if err := s.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeySessionMode, modeID); err != nil {
		s.logger.Warn("failed to persist session mode to metadata",
			zap.String("session_id", sessionID),
			zap.String("mode", modeID),
			zap.Error(err))
	}
	s.persistSessionRuntimeConfig(ctx, sessionID, "", modeID, nil)
}

// handleAgentCapabilitiesEvent broadcasts agent_capabilities events to the WebSocket.
func (s *Service) handleAgentCapabilitiesEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	sessionID := payload.SessionID
	if sessionID == "" {
		return
	}
	// A capability event from an obsolete execution or resume attempt must not
	// restore a native suggestion source. The stream dispatcher filters this
	// too; the check stays here because recording is admission state, not only
	// a broadcast.
	if !s.resumeAttemptAllowsExecution(sessionID, payload.ExecutionID, payload.AttemptID) {
		s.logger.Debug("ignoring agent capabilities from a stale resume attempt",
			zap.String("session_id", sessionID),
			zap.String("execution_id", payload.ExecutionID),
			zap.String("attempt_id", payload.AttemptID))
		return
	}
	// Record the negotiated prompt-queueing advertisement before the event-bus
	// guard. It gates prompt handoff and mid-turn steering, so it must land as
	// soon as the agent advertises it — recording is admission state, whereas the
	// bus below is only broadcast. Skipping it when no bus is configured would
	// silently make a capable agent ineligible.
	s.recordSessionPromptQueueing(sessionID, payload.Data.SupportsPromptQueueing)
	s.recordPromptSuggestionSource(ctx, sessionID, payload.Data.SupportsPromptSuggestions)
	if s.eventBus == nil {
		return
	}
	eventPayload := lifecycle.AgentCapabilitiesEventPayload{
		TaskID:                           payload.TaskID,
		SessionID:                        sessionID,
		AgentID:                          payload.AgentID,
		SupportsImage:                    payload.Data.SupportsImage,
		SupportsAudio:                    payload.Data.SupportsAudio,
		SupportsEmbeddedContext:          payload.Data.SupportsEmbeddedContext,
		SupportsPromptQueueing:           payload.Data.SupportsPromptQueueing,
		SupportsPromptSuggestions:        payload.Data.SupportsPromptSuggestions,
		NativePromptSuggestionsSupported: payload.Data.NativePromptSuggestionsSupported,
		AuthMethods:                      payload.Data.AuthMethods,
		Timestamp:                        time.Now().UTC().Format(time.RFC3339),
	}
	subject := events.BuildAgentCapabilitiesSubject(sessionID)
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(events.AgentCapabilitiesUpdated, "orchestrator", eventPayload))
}

// handleSessionModelsEvent broadcasts session_models events to the WebSocket
// and persists the current model to the session snapshot so the model
// selector survives a page refresh without a flash.
func (s *Service) handleSessionModelsEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	sessionID := payload.SessionID
	if sessionID == "" || s.eventBus == nil {
		return
	}
	settingsLock := s.sessionSettingsSnapshotLock(sessionID)
	settingsLock.Lock()
	defer settingsLock.Unlock()
	identity := sessionSettingsEventIdentity{
		AttemptID: payload.AttemptID, ExecutionID: payload.ExecutionID,
		ExecutionProfileID: payload.ExecutionProfileID,
		SourceGeneration:   payload.SessionSettingsSourceGeneration,
		SettingsGeneration: payload.Data.SessionSettingsGeneration,
	}
	if settings, present := unavailableLaunchSettings(payload.Data.Data); present {
		s.handleUnavailableLaunchSettingsEvent(ctx, payload, settings)
		return
	}
	s.retryPendingUnavailableLaunchSettingsNotices(ctx, payload)
	if sessionSettingsEventIsStale(ctx, s.repo, sessionID, identity, false) {
		return
	}
	if failures := workflowSessionConfigFailures(payload.Data.Data); len(failures) > 0 {
		stepID := ""
		if s.repo != nil && payload.TaskID != "" {
			if task, err := s.repo.GetTask(ctx, payload.TaskID); err == nil && task != nil {
				stepID = task.WorkflowStepID
			}
		}
		family := "the active session"
		if s.repo != nil {
			if session, err := s.repo.GetTaskSession(ctx, sessionID); err == nil && session != nil {
				if detected := sessionAgentFamily(session); detected != "" {
					family = detected
				}
			}
		}
		s.warnWorkflowSessionConfig(ctx, payload.TaskID, sessionID, stepID,
			fmt.Sprintf("Some session settings for %s could not be applied at startup: %s. Failed fields kept their previous values.", family, strings.Join(failures, ", ")))
		return
	}
	providerRestored := payload.Data.SessionSettingsPolicy == streams.SessionSettingsPolicyProviderRestored
	if !providerRestored {
		if _, err := s.captureStartingSessionConfiguration(ctx, payload); err != nil {
			s.logger.Warn("failed to persist original effective session configuration",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	} else {
		s.retireStartingConfigCapture(ctx, sessionID, false)
	}
	settled := configOptionsSettled(payload.Data.Data)
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to load session before session model persistence",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if !providerRestored && shouldDeferUnsettledStartupModelsEvent(session, settled) {
		// The session state read is optimistic. A concurrent transition out of
		// STARTING can cause a conservative defer, and the next live model event
		// corrects the client state without introducing a lock-order dependency.
		s.logger.Debug("deferring unsettled startup session_models event",
			zap.String("session_id", sessionID),
			zap.String("current_model_id", payload.Data.CurrentModelID))
		return
	}

	// Store the write-once baseline before the mutable selector snapshot so a
	// concurrent task-detail boot cannot observe the new state without its
	// comparison values.
	var configBaseline map[string]string
	if providerRestored {
		configBaseline = s.loadSessionACPConfigBaseline(ctx, sessionID)
	} else {
		configBaseline, err = s.sessionACPConfigBaselineForEvent(ctx, sessionID, payload.Data)
		if err != nil {
			s.logger.Warn("failed to persist ACP config baseline",
				zap.String("session_id", sessionID),
				zap.Error(err))
			return
		}
	}
	configOptionsSource := ""
	if data, ok := payload.Data.Data.(map[string]interface{}); ok {
		configOptionsSource = stringFromMap(data, "config_options_source")
	}
	if providerRestored {
		s.persistProviderRestoredSessionModelsSnapshot(
			ctx, sessionID, identity,
			payload.Data.CurrentModelID, payload.Data.SessionModels, payload.Data.ConfigOptions, settled,
		)
	} else if !s.persistSessionModelAndRuntimeConfigWithSettlementAndAttempt(
		ctx, sessionID, payload.Data.CurrentModelID, "", payload.Data.SessionModels, payload.Data.ConfigOptions, settled,
		identity, runtimeOptionsFromModelEvent(payload, configOptionsSource),
	) {
		return
	}

	eventPayload := lifecycle.SessionModelsEventPayload{
		TaskID:                payload.TaskID,
		SessionID:             sessionID,
		AgentID:               payload.AgentID,
		AgentExecutionID:      payload.ExecutionID,
		CurrentModelID:        payload.Data.CurrentModelID,
		SessionSettingsPolicy: s.sessionSettingsProjectionPolicy(ctx, sessionID, identity, payload.Data.SessionSettingsPolicy),
		Models:                payload.Data.SessionModels,
		ConfigOptions:         payload.Data.ConfigOptions,
		ConfigOptionsSource:   configOptionsSource,
		ConfigOptionsSettled:  settled,
		ConfigBaseline:        configBaseline,
		Timestamp:             time.Now().UTC().Format(time.RFC3339),
	}
	s.logger.Info("publishing session_models event to WS",
		zap.String("session_id", sessionID),
		zap.String("current_model_id", payload.Data.CurrentModelID),
		zap.Int("models_count", len(payload.Data.SessionModels)),
	)
	subject := events.BuildSessionModelsSubject(sessionID)
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(events.SessionModelsUpdated, "orchestrator", eventPayload))
}

type sessionSettingsEventIdentity struct {
	AttemptID          string
	ExecutionID        string
	ExecutionProfileID string
	SourceGeneration   uint64
	SettingsGeneration uint64
}

func (s *Service) sessionSettingsProjectionPolicy(
	ctx context.Context,
	sessionID string,
	identity sessionSettingsEventIdentity,
	sourcePolicy streams.SessionSettingsPolicy,
) streams.SessionSettingsPolicy {
	if s.repo == nil {
		return defaultSessionSettingsProjectionPolicy(sourcePolicy)
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return defaultSessionSettingsProjectionPolicy(sourcePolicy)
	}
	snapshot, ok := lifecycle.LoadSessionModelsSnapshot(session.Metadata[models.SessionMetaKeyACPModelState])
	if !ok {
		return defaultSessionSettingsProjectionPolicy(sourcePolicy)
	}
	if !sessionSettingsSnapshotMatchesSource(snapshot, identity.ExecutionID, identity.SourceGeneration) {
		return streams.SessionSettingsPolicyStrict
	}
	if snapshot.SettingsAttemptID == identity.AttemptID {
		if snapshot.SettingsPolicy == streams.SessionSettingsPolicyProviderRestored {
			return streams.SessionSettingsPolicyProviderRestored
		}
		return streams.SessionSettingsPolicyStrict
	}
	if identity.AttemptID != "" && snapshot.SettingsAttemptID != "" {
		return streams.SessionSettingsPolicyStrict
	}
	return defaultSessionSettingsProjectionPolicy(sourcePolicy)
}

func defaultSessionSettingsProjectionPolicy(sourcePolicy streams.SessionSettingsPolicy) streams.SessionSettingsPolicy {
	if sourcePolicy == streams.SessionSettingsPolicyProviderRestored {
		return streams.SessionSettingsPolicyProviderRestored
	}
	return streams.SessionSettingsPolicyStrict
}

func sessionSettingsEventIsStale(
	ctx context.Context,
	repo interface {
		GetTaskSession(context.Context, string) (*models.TaskSession, error)
	},
	sessionID string,
	identity sessionSettingsEventIdentity,
	mode bool,
) bool {
	if repo == nil || sessionID == "" {
		return false
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false
	}
	// A dynamic session that switched concrete candidates must not accept
	// settings reported by the previous candidate's execution.
	if identity.ExecutionProfileID != "" && session.ExecutionProfileID != "" &&
		identity.ExecutionProfileID != session.ExecutionProfileID {
		return true
	}
	snapshot, ok := lifecycle.LoadSessionModelsSnapshot(session.Metadata[models.SessionMetaKeyACPModelState])
	if !ok {
		return false
	}
	sourceStale, sameSource := sessionSettingsSourceEventIsStale(snapshot, session.AgentExecutionID, identity)
	if sourceStale {
		return true
	}
	if !sameSource {
		return false
	}
	if identity.SourceGeneration == 0 && identity.AttemptID == "" {
		return false
	}
	if snapshot.SettingsAttemptID != identity.AttemptID || identity.SettingsGeneration == 0 {
		return false
	}
	if mode {
		return identity.SettingsGeneration <= snapshot.CurrentModeGeneration
	}
	return identity.SettingsGeneration <= snapshot.CurrentModelGeneration
}

func sessionSettingsSourceEventIsStale(
	snapshot lifecycle.SessionModelsSnapshot,
	currentExecutionID string,
	identity sessionSettingsEventIdentity,
) (stale bool, sameSource bool) {
	if snapshot.SettingsSourceGeneration == 0 {
		return false, identity.SourceGeneration == 0
	}
	if identity.SourceGeneration == 0 {
		return true, false
	}
	if snapshot.SettingsSourceExecutionID != identity.ExecutionID {
		return identity.ExecutionID == "" || currentExecutionID != identity.ExecutionID, false
	}
	if identity.SourceGeneration < snapshot.SettingsSourceGeneration {
		return true, false
	}
	if identity.SourceGeneration > snapshot.SettingsSourceGeneration {
		return false, false
	}
	return false, true
}

func sessionSettingsSnapshotMatchesSource(
	snapshot lifecycle.SessionModelsSnapshot,
	executionID string,
	sourceGeneration uint64,
) bool {
	if sourceGeneration == 0 {
		return snapshot.SettingsSourceGeneration == 0 && snapshot.SettingsSourceExecutionID == ""
	}
	return snapshot.SettingsSourceGeneration == sourceGeneration &&
		snapshot.SettingsSourceExecutionID == executionID
}

func newSessionSettingsSnapshot(
	identity sessionSettingsEventIdentity,
	policy streams.SessionSettingsPolicy,
) lifecycle.SessionModelsSnapshot {
	snapshot := lifecycle.SessionModelsSnapshot{
		SettingsAttemptID: identity.AttemptID,
		SettingsPolicy:    policy,
	}
	setSessionSettingsSnapshotSource(&snapshot, identity)
	return snapshot
}

func setSessionSettingsSnapshotSource(
	snapshot *lifecycle.SessionModelsSnapshot,
	identity sessionSettingsEventIdentity,
) {
	if identity.SourceGeneration == 0 {
		snapshot.SettingsSourceExecutionID = ""
		snapshot.SettingsSourceGeneration = 0
		return
	}
	snapshot.SettingsSourceExecutionID = identity.ExecutionID
	snapshot.SettingsSourceGeneration = identity.SourceGeneration
}

// handleSessionModelFallbackEvent broadcasts session_model_fallback events to
// the WebSocket so the UI can surface why the session is not on the
// configured start model (the profile's fallback was applied because the
// start model is unavailable).
func (s *Service) handleSessionModelFallbackEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	sessionID := payload.SessionID
	// The fallback event fires during session init, before the execution's
	// task-session id is always linked. Resolve it from the task when the
	// payload carries no session id so the note is not dropped.
	if sessionID == "" && payload.TaskID != "" && s.repo != nil {
		if sess, err := s.repo.GetActiveTaskSessionByTaskID(ctx, payload.TaskID); err == nil && sess != nil {
			sessionID = sess.ID
		}
	}
	if sessionID == "" || s.eventBus == nil || payload.Data == nil {
		return
	}
	eventPayload := lifecycle.SessionModelFallbackEventPayload{
		TaskID:        payload.TaskID,
		SessionID:     sessionID,
		AgentID:       payload.AgentID,
		FallbackModel: payload.Data.FallbackModel,
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
	}
	s.logger.Info("publishing session_model_fallback event to WS",
		zap.String("session_id", sessionID),
		zap.String("fallback_model", eventPayload.FallbackModel))
	subject := events.BuildSessionModelFallbackSubject(sessionID)
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(events.SessionModelFallbackUpdated, "orchestrator", eventPayload))
}

// handleSessionModelSelectionWarningEvent persists one structured status
// message for an executor-authoritative model decision and publishes the same
// data to live WebSocket subscribers. Persistence is best-effort and never
// blocks the task launch.
func (s *Service) handleSessionModelSelectionWarningEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	warning, sessionID, ok := s.modelSelectionWarningEvent(ctx, payload)
	if !ok {
		return
	}
	var releaseClaim func()
	if s.messageCreator != nil {
		var claimed bool
		releaseClaim, claimed = s.claimModelSelectionWarning(ctx, sessionID, warning.DecisionID)
		if !claimed {
			return
		}
	}
	if err := s.persistModelSelectionWarningMessage(ctx, payload.TaskID, sessionID, warning); err != nil {
		releaseClaim()
	}
	s.publishModelSelectionWarning(ctx, payload.TaskID, sessionID, warning)
}

func (s *Service) modelSelectionWarningEvent(
	ctx context.Context,
	payload *lifecycle.AgentStreamEventPayload,
) (streams.ModelSelectionWarning, string, bool) {
	if payload == nil || payload.Data == nil || payload.Data.ModelSelectionWarning == nil {
		return streams.ModelSelectionWarning{}, "", false
	}
	sessionID := payload.SessionID
	if sessionID == "" && payload.TaskID != "" && s.repo != nil {
		if sess, err := s.repo.GetActiveTaskSessionByTaskID(ctx, payload.TaskID); err == nil && sess != nil {
			sessionID = sess.ID
		}
	}
	if sessionID == "" {
		return streams.ModelSelectionWarning{}, "", false
	}
	return *payload.Data.ModelSelectionWarning, sessionID, true
}

func (s *Service) claimModelSelectionWarning(ctx context.Context, sessionID, decisionID string) (func(), bool) {
	if s.repo == nil || decisionID == "" {
		return func() {}, true
	}
	// A decision ID is created by lifecycle and is stable across event replay.
	// Use the structured metadata key as an atomic claim so two deliveries cannot
	// create duplicate status messages after a reconnect or restart.
	claimCtx := context.WithoutCancel(ctx)
	key := "model_selection_warning:" + decisionID
	if claimer, ok := s.repo.(failedSessionMetadataClaimer); ok {
		return s.claimModelSelectionWarningWithState(claimCtx, sessionID, key, claimer)
	}
	claimed, err := s.repo.SetSessionMetadataKeyIfAbsent(claimCtx, sessionID, key, true)
	if err != nil {
		s.logger.Warn("failed to claim model selection warning persistence",
			zap.String("session_id", sessionID), zap.Error(err))
		return func() {}, false
	}
	return func() {}, claimed
}

func (s *Service) claimModelSelectionWarningWithState(
	ctx context.Context,
	sessionID, key string,
	claimer failedSessionMetadataClaimer,
) (func(), bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		s.logger.Warn("failed to load session for model selection warning claim",
			zap.String("session_id", sessionID), zap.Error(err))
		return func() {}, false
	}
	claimed, err := claimer.SetSessionMetadataKeyIfAbsentIfState(ctx, sessionID, key, true, session.State)
	if err != nil {
		s.logger.Warn("failed to claim model selection warning persistence",
			zap.String("session_id", sessionID), zap.Error(err))
		return func() {}, false
	}
	if !claimed {
		return func() {}, false
	}
	return func() {
		s.releaseModelSelectionWarningClaim(ctx, sessionID, key, session.State)
	}, true
}

func (s *Service) releaseModelSelectionWarningClaim(
	ctx context.Context,
	sessionID, key string,
	expectedState models.TaskSessionState,
) {
	releaser, ok := s.repo.(failedSessionMetadataClaimReleaser)
	if !ok {
		s.logger.Warn("session repository cannot release model selection warning claim",
			zap.String("session_id", sessionID))
		return
	}
	if _, err := releaser.RemoveSessionMetadataKeyIfState(ctx, sessionID, key, expectedState); err != nil {
		s.logger.Warn("failed to release model selection warning claim",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

func modelSelectionWarningMetadata(warning streams.ModelSelectionWarning) map[string]interface{} {
	metadata := map[string]interface{}{
		"variant":             "warning",
		"kind":                warning.Kind,
		"reason":              warning.Reason,
		"requested_model":     warning.RequestedModel,
		"effective_model":     warning.EffectiveModel,
		"agent_id":            warning.AgentID,
		"executor_type":       warning.ExecutorType,
		"executor_profile_id": warning.ExecutorProfileID,
		"decision_id":         warning.DecisionID,
		"remediation":         []string{"executor_credentials", "copied_agent_configuration", "agent_version"},
	}
	if warning.FallbackModel != "" {
		metadata["fallback_model"] = warning.FallbackModel
	}
	return metadata
}

func (s *Service) persistModelSelectionWarningMessage(
	ctx context.Context,
	taskID, sessionID string,
	warning streams.ModelSelectionWarning,
) error {
	if s.messageCreator == nil {
		return nil
	}
	if err := s.messageCreator.CreateSessionMessage(
		ctx,
		taskID,
		"The executor could not use the saved model selection.",
		sessionID,
		string(v1.MessageTypeStatus),
		s.getActiveTurnID(sessionID),
		modelSelectionWarningMetadata(warning),
		false,
	); err != nil {
		s.logger.Warn("failed to persist model selection warning",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID), zap.Error(err))
		return err
	}
	return nil
}

func (s *Service) publishModelSelectionWarning(
	ctx context.Context,
	taskID, sessionID string,
	warning streams.ModelSelectionWarning,
) {
	if s.eventBus == nil {
		return
	}
	eventPayload := lifecycle.SessionModelSelectionWarningEventPayload{
		TaskID:    taskID,
		SessionID: sessionID,
		AgentID:   warning.AgentID,
		Warning:   warning,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	subject := events.BuildSessionModelSelectionWarningSubject(sessionID)
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(
		events.SessionModelSelectionWarningUpdated, "orchestrator", eventPayload,
	))
}

func workflowSessionConfigFailures(raw any) []string {
	data, ok := raw.(map[string]any)
	if !ok || data == nil {
		return nil
	}
	switch values := data["workflow_session_config_failures"].(type) {
	case []string:
		return values
	case []any:
		failures := make([]string, 0, len(values))
		for _, value := range values {
			if failure, ok := value.(string); ok && failure != "" {
				failures = append(failures, failure)
			}
		}
		return failures
	default:
		return nil
	}
}

func (s *Service) persistOriginalSessionConfiguration(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	config models.SessionOriginalEffectiveConfiguration,
) (*models.SessionOriginalEffectiveConfiguration, error) {
	writeCtx := context.WithoutCancel(ctx)
	stored, err := s.repo.SetSessionMetadataKeyIfAbsent(
		writeCtx, sessionID, models.SessionMetaKeyOriginalEffectiveConfig, config,
	)
	if err != nil {
		return nil, err
	}
	if stored {
		return &config, nil
	}
	return s.originalSessionConfigurationAfterRace(writeCtx, sessionID, session, config)
}

func (s *Service) originalSessionConfigurationAfterRace(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	config models.SessionOriginalEffectiveConfiguration,
) (*models.SessionOriginalEffectiveConfiguration, error) {
	if existing, ok := models.LoadOriginalSessionEffectiveConfiguration(session.Metadata); ok {
		return &existing, nil
	}
	fresh, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if fresh == nil {
		return &config, nil
	}
	if existing, ok := models.LoadOriginalSessionEffectiveConfiguration(fresh.Metadata); ok {
		return &existing, nil
	}
	return &config, nil
}

// handleSessionMCPAttachmentEvent reduces safe attachment observations into
// bounded session metadata and broadcasts the resulting report. A failed
// diagnostic write is intentionally isolated from task and agent state.
func (s *Service) handleSessionMCPAttachmentEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	if payload == nil || payload.Data == nil || payload.SessionID == "" || s.repo == nil {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil {
		if err != nil {
			s.logger.Warn("failed to load session for MCP attachment evidence", zap.String("session_id", payload.SessionID), zap.Error(err))
		}
		return
	}
	if staleMCPAttachmentAttempt(payload) {
		s.logger.Warn("dropping stale MCP attachment attempt in orchestrator",
			zap.String("attempt_execution_id", payload.Data.MCPAttachmentAttempt.ExecutionID),
			zap.String("event_execution_id", payload.ExecutionID))
		return
	}
	history, _ := lifecycle.LoadMCPAttachmentHistory(session.Metadata[models.SessionMetaKeyMCPAttachmentState])
	changed := reduceMCPAttachmentHistory(&history, payload.Data)
	if !changed || !history.Valid() {
		return
	}
	writeCtx := context.WithoutCancel(ctx)
	if err := s.repo.SetSessionMetadataKey(writeCtx, payload.SessionID, models.SessionMetaKeyMCPAttachmentState, history); err != nil {
		s.logger.Warn("failed to persist MCP attachment status", zap.String("session_id", payload.SessionID), zap.Error(err))
		return
	}
	eventPayload := lifecycle.SessionMCPStatusEventPayload{
		TaskID: payload.TaskID, SessionID: payload.SessionID, History: history,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if s.eventBus != nil {
		_ = s.eventBus.Publish(writeCtx, events.BuildSessionMCPStatusSubject(payload.SessionID), bus.NewEvent(events.SessionMCPStatusUpdated, "orchestrator", eventPayload))
	}
}

func staleMCPAttachmentAttempt(payload *lifecycle.AgentStreamEventPayload) bool {
	attempt := payload.Data.MCPAttachmentAttempt
	return attempt != nil && attempt.ExecutionID != "" && attempt.ExecutionID != payload.ExecutionID
}

func reduceMCPAttachmentHistory(history *streams.MCPAttachmentHistory, data *lifecycle.AgentStreamEventData) bool {
	changed := false
	if attempt := data.MCPAttachmentAttempt; attempt != nil {
		history.StartAttempt(*attempt)
		changed = true
	}
	if evidence := data.MCPAttachment; evidence != nil {
		changed = history.Apply(*evidence) || changed
	}
	return changed
}

func (s *Service) sessionACPConfigBaselineForEvent(
	ctx context.Context,
	sessionID string,
	data *lifecycle.AgentStreamEventData,
) (map[string]string, error) {
	baseline := s.loadSessionACPConfigBaseline(ctx, sessionID)
	if len(baseline) > 0 || data == nil || !configOptionsSettled(data.Data) {
		return baseline, nil
	}
	options := data.ConfigBaselineCandidate
	if len(options) == 0 {
		options = data.ConfigOptions
	}
	values := configOptionValues(options)
	if len(values) == 0 {
		return nil, nil
	}
	writeCtx := context.WithoutCancel(ctx)
	stored, err := s.repo.SetSessionMetadataKeyIfAbsent(
		writeCtx, sessionID, models.SessionMetaKeyACPConfigBaseline, values,
	)
	if err != nil {
		return nil, err
	}
	if stored {
		return values, nil
	}
	return s.loadSessionACPConfigBaseline(writeCtx, sessionID), nil
}

func configOptionValues(options []streams.ConfigOption) map[string]string {
	values := make(map[string]string, len(options))
	for _, option := range options {
		if option.ID != "" {
			values[option.ID] = option.CurrentValue
		}
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

func configOptionValuesWithoutModel(options []streams.ConfigOption) map[string]string {
	values := configOptionValues(options)
	for key, option := range optionsByID(options) {
		// The immutable restore snapshot contains only selectable ACP options.
		// Toggle/boolean values are provider state, not model configuration, and
		// may be invalid when replayed after a model switch.
		if (option.Type != "" && option.Type != "select") ||
			key == sessionModelConfigKey || key == sessionModeConfigKey ||
			option.Category == sessionModelConfigKey || option.Category == sessionModeConfigKey {
			delete(values, key)
		}
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

func optionsByID(options []streams.ConfigOption) map[string]streams.ConfigOption {
	result := make(map[string]streams.ConfigOption, len(options))
	for _, option := range options {
		if option.ID != "" {
			result[option.ID] = option
		}
	}
	return result
}

func configOptionsSettled(data any) bool {
	metadata, _ := data.(map[string]any)
	result, _ := metadata["config_options_settled"].(bool)
	return result
}

func shouldDeferUnsettledStartupModelsEvent(session *models.TaskSession, settled bool) bool {
	return !settled && session != nil && session.State == models.TaskSessionStateStarting
}

func originalConfigSettled(data any) bool {
	metadata, _ := data.(map[string]any)
	result, _ := metadata["original_config_settled"].(bool)
	return result
}

func (s *Service) loadSessionACPConfigBaseline(ctx context.Context, sessionID string) map[string]string {
	if s.repo == nil {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return nil
	}
	baseline, _ := models.LoadSessionACPConfigBaseline(session.Metadata)
	return baseline
}

// persistSessionModel writes the agent-reported current model to the session's
// AgentProfileSnapshot under the `model` key so SSR can render the model
// selector trigger with the right value on a page reload without a flash.
//
// We intentionally only persist the model (not the full set of dynamic config
// options) and intentionally do NOT replay this on backend-restart resume:
// agents that support session/load preserve the value themselves, and replay
// would issue redundant SetModel / SetConfigOption RPCs that cycle the session
// through STARTING / RUNNING and flicker the task into the sidebar's Running
// bucket (see session-resume-keeps-review-state.spec.ts and
// effectiveSessionMode's sibling note in lifecycle/manager_profile.go).
func (s *Service) persistSessionModel(ctx context.Context, sessionID, model string) {
	if model == "" {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return
	}
	s.persistSessionModelOnSession(ctx, sessionID, session, model)
}

func (s *Service) persistSessionModelAndRuntimeConfig(
	ctx context.Context,
	sessionID, model, mode string,
	availableModels []streams.SessionModelInfo,
	options []streams.ConfigOption,
) {
	s.persistSessionModelAndRuntimeConfigWithSettlement(
		ctx, sessionID, model, mode, availableModels, options, false,
	)
}

func (s *Service) persistSessionModelAndRuntimeConfigWithSettlement(
	ctx context.Context,
	sessionID, model, mode string,
	availableModels []streams.SessionModelInfo,
	options []streams.ConfigOption,
	configOptionsSettled bool,
) {
	s.persistSessionModelAndRuntimeConfigWithSettlementAndAttempt(
		ctx, sessionID, model, mode, availableModels, options, configOptionsSettled, sessionSettingsEventIdentity{},
		runtimeConfigOptionsUpdate{options: options},
	)
}

func (s *Service) persistSessionModelAndRuntimeConfigWithSettlementAndAttempt(
	ctx context.Context,
	sessionID, model, mode string,
	availableModels []streams.SessionModelInfo,
	options []streams.ConfigOption,
	configOptionsSettled bool,
	identity sessionSettingsEventIdentity,
	runtimeOptions runtimeConfigOptionsUpdate,
) bool {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to load session for session model persistence",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false
	}
	if session == nil {
		return false
	}
	if model != "" {
		s.persistSessionModelOnSession(ctx, sessionID, session, model)
	}
	persisted := s.persistSessionRuntimeConfigOnSession(ctx, session, model, mode, runtimeOptions)
	if !persisted && (identity.SettingsGeneration > 0 || runtimeOptions.complete) {
		return false
	}
	s.persistSessionModelsSnapshot(ctx, sessionID, session, model, availableModels, options, configOptionsSettled, identity, "")
	return true
}

func (s *Service) persistProviderRestoredSessionModelsSnapshot(
	ctx context.Context,
	sessionID string,
	identity sessionSettingsEventIdentity,
	model string,
	availableModels []streams.SessionModelInfo,
	options []streams.ConfigOption,
	configOptionsSettled bool,
) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to load session for provider-restored settings snapshot",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if session == nil {
		return
	}
	s.persistSessionModelsSnapshot(
		ctx, sessionID, session, model, availableModels, options, configOptionsSettled, identity,
		streams.SessionSettingsPolicyProviderRestored,
	)
}

func (s *Service) persistProviderRestoredSessionModeSnapshot(
	ctx context.Context,
	sessionID string,
	identity sessionSettingsEventIdentity,
	mode string,
) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to load session for provider-restored mode snapshot",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if session == nil {
		return
	}
	snapshot, _ := lifecycle.LoadSessionModelsSnapshot(session.Metadata[models.SessionMetaKeyACPModelState])
	if snapshot.SettingsAttemptID != identity.AttemptID ||
		!sessionSettingsSnapshotMatchesSource(snapshot, identity.ExecutionID, identity.SourceGeneration) {
		snapshot = newSessionSettingsSnapshot(identity, streams.SessionSettingsPolicyProviderRestored)
	}
	snapshot.SettingsPolicy = streams.SessionSettingsPolicyProviderRestored
	if identity.SettingsGeneration > 0 && identity.SettingsGeneration <= snapshot.CurrentModeGeneration {
		return
	}
	snapshot.CurrentModeID = mode
	if identity.SettingsGeneration > 0 {
		snapshot.CurrentModeGeneration = identity.SettingsGeneration
	}
	writeCtx := context.WithoutCancel(ctx)
	if err := s.repo.SetSessionMetadataKey(writeCtx, sessionID, models.SessionMetaKeyACPModelState, snapshot); err != nil {
		s.logger.Warn("failed to persist provider-restored ACP mode state",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

func (s *Service) persistSessionModeSnapshot(ctx context.Context, sessionID string, identity sessionSettingsEventIdentity, mode string) {
	if s.repo == nil {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return
	}
	snapshot, _ := lifecycle.LoadSessionModelsSnapshot(session.Metadata[models.SessionMetaKeyACPModelState])
	if snapshot.SettingsAttemptID != identity.AttemptID ||
		!sessionSettingsSnapshotMatchesSource(snapshot, identity.ExecutionID, identity.SourceGeneration) {
		snapshot = newSessionSettingsSnapshot(identity, "")
	}
	if identity.SettingsGeneration > 0 && identity.SettingsGeneration <= snapshot.CurrentModeGeneration {
		return
	}
	snapshot.CurrentModeID = mode
	if identity.SettingsGeneration > 0 {
		snapshot.CurrentModeGeneration = identity.SettingsGeneration
	}
	writeCtx := context.WithoutCancel(ctx)
	if err := s.repo.SetSessionMetadataKey(writeCtx, sessionID, models.SessionMetaKeyACPModelState, snapshot); err != nil {
		s.logger.Warn("failed to persist ACP mode selector state",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

func (s *Service) persistSessionModelsSnapshot(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	currentModelID string,
	availableModels []streams.SessionModelInfo,
	options []streams.ConfigOption,
	configOptionsSettled bool,
	identity sessionSettingsEventIdentity,
	settingsPolicy streams.SessionSettingsPolicy,
) {
	modelsForBoot := make([]streams.SessionModelInfo, 0, len(availableModels))
	for _, model := range availableModels {
		modelsForBoot = append(modelsForBoot, streams.SessionModelInfo{
			ModelID:         model.ModelID,
			Name:            model.Name,
			Description:     model.Description,
			UsageMultiplier: model.UsageMultiplier,
		})
	}
	snapshot := lifecycle.SessionModelsSnapshot{
		CurrentModelID:       currentModelID,
		CurrentModeID:        "",
		SettingsPolicy:       settingsPolicy,
		Models:               modelsForBoot,
		ConfigOptions:        options,
		ConfigOptionsSettled: configOptionsSettled,
	}
	setSessionSettingsSnapshotSource(&snapshot, identity)
	if previous, ok := lifecycle.LoadSessionModelsSnapshot(session.Metadata[models.SessionMetaKeyACPModelState]); ok {
		sameOwner := previous.SettingsAttemptID == identity.AttemptID &&
			sessionSettingsSnapshotMatchesSource(previous, identity.ExecutionID, identity.SourceGeneration)
		if sameOwner {
			snapshot.ConfigOptionsSettled = snapshot.ConfigOptionsSettled || previous.ConfigOptionsSettled
			snapshot.CurrentModeID = previous.CurrentModeID
			snapshot.CurrentModeGeneration = previous.CurrentModeGeneration
			snapshot.CurrentModelGeneration = previous.CurrentModelGeneration
			snapshot.SettingsAttemptID = previous.SettingsAttemptID
			snapshot.SettingsSourceExecutionID = previous.SettingsSourceExecutionID
			snapshot.SettingsSourceGeneration = previous.SettingsSourceGeneration
			if settingsPolicy == "" {
				snapshot.SettingsPolicy = previous.SettingsPolicy
			}
		}
		if !sameOwner {
			snapshot = newSessionSettingsSnapshot(identity, settingsPolicy)
			snapshot.CurrentModelID = currentModelID
			snapshot.Models = modelsForBoot
			snapshot.ConfigOptions = options
			snapshot.ConfigOptionsSettled = configOptionsSettled
		}
	}
	if identity.AttemptID != "" {
		snapshot.SettingsAttemptID = identity.AttemptID
	}
	if identity.AttemptID != "" && snapshot.CurrentModelID == "" {
		if previous, ok := lifecycle.LoadSessionModelsSnapshot(session.Metadata[models.SessionMetaKeyACPModelState]); ok &&
			previous.SettingsAttemptID == identity.AttemptID &&
			sessionSettingsSnapshotMatchesSource(previous, identity.ExecutionID, identity.SourceGeneration) {
			snapshot.CurrentModelID = previous.CurrentModelID
		}
	}
	if identity.SettingsGeneration > 0 && identity.SettingsGeneration <= snapshot.CurrentModelGeneration {
		return
	}
	if identity.SettingsGeneration > 0 {
		snapshot.CurrentModelGeneration = identity.SettingsGeneration
	}
	writeCtx := context.WithoutCancel(ctx)
	if err := s.repo.SetSessionMetadataKey(
		writeCtx, sessionID, models.SessionMetaKeyACPModelState, snapshot,
	); err != nil {
		s.logger.Warn("failed to persist ACP model selector state",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

func (s *Service) persistSessionRuntimeConfig(ctx context.Context, sessionID, model, mode string, options []streams.ConfigOption) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to load session for runtime config persistence",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if session == nil {
		return
	}
	s.persistSessionRuntimeConfigOnSession(ctx, session, model, mode, runtimeConfigOptionsUpdate{options: options})
}

func (s *Service) persistSessionRuntimeConfigOnSession(ctx context.Context, session *models.TaskSession, model, mode string, options runtimeConfigOptionsUpdate) bool {
	sessionID := session.ID
	writeCtx := context.WithoutCancel(ctx)
	cfg, previousModel, err := repository.UpdateSessionRuntimeConfig(writeCtx, s.repo, session, func(config *models.SessionRuntimeConfig) {
		applySessionRuntimeConfigUpdate(config, model, mode, options)
	})
	if err != nil {
		s.logger.Warn("failed to persist session runtime config",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false
	}
	if cfg.Model != "" {
		s.runtimeModelBySession.Store(sessionID, cfg.Model)
	}
	if cfg.Model != "" && cfg.Model != previousModel {
		if err := s.clearContextWindowForReset(writeCtx, sessionID); err != nil {
			s.logger.Warn("failed to clear stale context window after runtime model change",
				zap.String("session_id", sessionID),
				zap.String("previous_model", previousModel),
				zap.String(sessionModelConfigKey, cfg.Model),
				zap.Error(err))
		}
	}
	return true
}

func (s *Service) persistSessionModelOnSession(ctx context.Context, sessionID string, session *models.TaskSession, model string) {
	if session.AgentProfileSnapshot == nil {
		session.AgentProfileSnapshot = make(map[string]interface{})
	}
	if existing, _ := session.AgentProfileSnapshot[sessionModelConfigKey].(string); existing == model {
		return
	}
	session.AgentProfileSnapshot[sessionModelConfigKey] = model
	if updater, ok := s.repo.(taskSessionAgentProfileSnapshotUpdater); ok {
		_ = updater.UpdateTaskSessionAgentProfileSnapshot(ctx, sessionID, session.AgentProfileSnapshot)
	} else {
		_ = s.repo.UpdateTaskSession(ctx, session)
	}
	// Invalidate the message creator's model cache so subsequent messages use the new model.
	if s.messageCreator != nil {
		s.messageCreator.InvalidateModelCache(sessionID)
	}
}

type taskSessionAgentProfileSnapshotUpdater interface {
	UpdateTaskSessionAgentProfileSnapshot(
		ctx context.Context,
		sessionID string,
		snapshot map[string]interface{},
	) error
}

func applySessionRuntimeConfigUpdate(cfg *models.SessionRuntimeConfig, model, mode string, update runtimeConfigOptionsUpdate) {
	if model != "" {
		cfg.Model = model
	}
	if mode != "" {
		cfg.Mode = mode
	}
	previous := cfg.ConfigOptions
	if update.complete {
		cfg.ConfigOptions = make(map[string]string, len(update.options))
	}
	for _, option := range update.options {
		if option.ID == "" {
			continue
		}
		value := option.CurrentValue
		if value == "" && update.complete {
			value = previous[option.ID]
		}
		if value == "" {
			continue
		}
		if cfg.ConfigOptions == nil {
			cfg.ConfigOptions = make(map[string]string)
		}
		cfg.ConfigOptions[option.ID] = value
		if option.ID == sessionModelConfigKey || option.Category == sessionModelConfigKey {
			cfg.Model = value
		}
	}
}

// handleSessionTodosEvent broadcasts plan/todo entries to the WebSocket and persists
// them as a chat message so they survive page refresh and appear in the chat timeline.
func (s *Service) handleSessionTodosEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	sessionID := payload.SessionID
	if sessionID == "" || s.eventBus == nil {
		return
	}
	entries := payload.Data.PlanEntries

	// Broadcast real-time update via event bus (updates the store's sessionTodos)
	eventPayload := lifecycle.SessionTodosEventPayload{
		TaskID:    payload.TaskID,
		SessionID: sessionID,
		AgentID:   payload.AgentID,
		Entries:   entries,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	subject := events.BuildSessionTodosSubject(sessionID)
	_ = s.eventBus.Publish(ctx, subject, bus.NewEvent(events.SessionTodosUpdated, "orchestrator", eventPayload))

	// Persist as a chat message so todos appear in the timeline and survive refresh
	s.persistTodoMessage(withStreamRowEventTime(ctx, payload), payload.TaskID, sessionID, entries)
}

// persistTodoMessage creates a "todo" message with the todo entries as metadata.
// Empty entries are persisted too — they represent the agent clearing all todos.
//
// Todo reports never start a conversational turn. Inside an active or reserved
// prompt turn the message attaches to that turn; outside one it is stored in an
// already-completed lifecycle-only turn, so the latest list remains durable
// without leaving a turn for a later prompt to adopt.
func (s *Service) persistTodoMessage(ctx context.Context, taskID, sessionID string, entries []streams.PlanEntry) {
	if s.messageCreator == nil {
		return
	}
	turnID := s.reservedPromptTurnID(sessionID)
	lifecycleOnly := false
	if turnID == "" {
		if s.turnService == nil {
			return
		}
		var err error
		turnID, err = s.peekActiveTurnID(ctx, sessionID)
		if err != nil {
			s.logger.Warn("failed to inspect active turn for todo message",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
			return
		}
		lifecycleOnly = turnID == ""
	}
	todos := make([]map[string]interface{}, len(entries))
	for i, e := range entries {
		todos[i] = map[string]interface{}{
			"text":   e.Description,
			"status": e.Status,
			"done":   e.Status == agentEventCompleted,
		}
	}
	metadata := map[string]interface{}{"todos": todos}
	content := "Updated Todos"
	messageType := string(models.MessageTypeTodo)
	var err error
	if lifecycleOnly {
		err = s.messageCreator.CreateLifecycleSessionMessage(ctx, taskID, content, sessionID, messageType, metadata)
	} else {
		err = s.messageCreator.CreateSessionMessage(ctx, taskID, content, sessionID, messageType, turnID, metadata, false)
	}
	if err != nil {
		s.logger.Warn("failed to create todo message",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// handlePermissionCancelledEvent marks the pending permission message as expired.
//
// The update is qualified by RequestID as well as PendingID: a provider may
// reuse pending_id for a later, unrelated request once the original is
// resolved, and this event can arrive after that happens (agentctl's
// ctx.Done() cancellation path races the handler goroutine's own teardown).
// Matching RequestID too keeps a delayed cancellation from expiring the new
// request's message.
func (s *Service) handlePermissionCancelledEvent(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
	sessionID := payload.SessionID
	defer s.refreshCommands(ctx, sessionID, "input")
	if sessionID == "" || payload.Data.PendingID == "" || s.messageCreator == nil {
		return
	}
	if err := s.messageCreator.UpdatePermissionMessage(ctx, payload.TaskID, sessionID, payload.Data.RequestID, payload.Data.PendingID, models.PermissionStatusExpired); err != nil {
		s.logger.Warn("failed to mark permission as expired",
			zap.String("session_id", sessionID),
			zap.String("request_id", payload.Data.RequestID),
			zap.String("pending_id", payload.Data.PendingID),
			zap.Error(err))
	}
}

// appendStreamingChunk appends a text chunk to an existing streaming message.
func (s *Service) appendStreamingChunk(ctx context.Context, kind, messageID, taskID, text string, appendFn func(context.Context, string, string) error) {
	if err := appendFn(ctx, messageID, text); err != nil {
		s.logger.Error("failed to append to streaming "+kind,
			zap.String("task_id", taskID),
			zap.String("message_id", messageID),
			zap.Error(err))
		return
	}
	s.logger.Debug("appended to streaming "+kind,
		zap.String("task_id", taskID),
		zap.String("message_id", messageID),
		zap.Int("content_length", len(text)))
}

// createStreamingChunk creates a new streaming message for the first chunk.
func (s *Service) createStreamingChunk(ctx context.Context, kind, messageID, taskID, text, sessionID, turnID, parentToolCallID string, createFn func(context.Context, string, string, string, string, string, string) error) {
	if err := createFn(ctx, messageID, taskID, text, sessionID, turnID, parentToolCallID); err != nil {
		s.logger.Error("failed to create streaming "+kind,
			zap.String("task_id", taskID),
			zap.String("message_id", messageID),
			zap.Error(err))
		return
	}
	s.logger.Debug("created streaming "+kind,
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("message_id", messageID),
		zap.Int("content_length", len(text)))
}
