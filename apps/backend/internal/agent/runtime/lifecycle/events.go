// Package lifecycle manages agent instance lifecycles including tracking,
// state transitions, and cleanup.
package lifecycle

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

// EventPublisher handles publishing agent lifecycle and session events to the event bus.
type EventPublisher struct {
	eventBus bus.EventBus
	logger   *logger.Logger
}

// NewEventPublisher creates a new EventPublisher with the given event bus and logger.
func NewEventPublisher(eventBus bus.EventBus, log *logger.Logger) *EventPublisher {
	return &EventPublisher{
		eventBus: eventBus,
		logger:   log.WithFields(zap.String("component", "event-publisher")),
	}
}

// PublishAgentEvent publishes an agent lifecycle event (started, stopped, ready, completed, failed).
func (p *EventPublisher) PublishAgentEvent(ctx context.Context, eventType string, execution *AgentExecution) {
	payload := newAgentEventPayload(execution)
	if attemptID := ResumeAttemptIDFromContext(ctx); attemptID != "" {
		payload.AttemptID = attemptID
	}
	p.publishAgentEventPayload(ctx, eventType, payload)
}

// publishAgentProcessReplaced stamps the time the old process was gone, which
// bounds the work that ended with it.
func (p *EventPublisher) publishAgentProcessReplaced(ctx context.Context, execution *AgentExecution) {
	payload := newAgentEventPayload(execution)
	payload.EventTime = time.Now().UTC()
	_ = p.publishAgentEventPayload(ctx, events.AgentProcessReplaced, payload)
}

// publishAgentEventWithTurnID publishes a lifecycle event with a turn captured
// by the completion handler. It avoids reading prompt state while that handler
// still holds the prompt lifecycle lock.
func (p *EventPublisher) publishAgentEventWithTurnID(
	ctx context.Context, eventType string, execution *AgentExecution, turnID string,
) {
	p.publishAgentEventWithTurnIDAndEvidence(ctx, eventType, execution, turnID, nil)
}

func (p *EventPublisher) publishAgentEventWithTurnIDAndTime(
	ctx context.Context, eventType string, execution *AgentExecution, turnID string, eventTime time.Time,
) {
	payload := newAgentEventPayloadWithTurnIDAndEvidence(execution, turnID, nil)
	if !eventTime.IsZero() {
		payload.EventTime = eventTime
	}
	if attemptID := ResumeAttemptIDFromContext(ctx); attemptID != "" {
		payload.AttemptID = attemptID
	}
	_ = p.publishAgentEventPayload(ctx, eventType, payload)
}

func (p *EventPublisher) publishAgentEventWithTurnIDAndEvidence(
	ctx context.Context,
	eventType string,
	execution *AgentExecution,
	turnID string,
	evidence *PromptAttemptEvidence,
) {
	payload := newAgentEventPayloadWithTurnIDAndEvidence(execution, turnID, evidence)
	if attemptID := ResumeAttemptIDFromContext(ctx); attemptID != "" {
		payload.AttemptID = attemptID
	}
	p.publishAgentEventPayload(ctx, eventType, payload)
}

func (p *EventPublisher) publishAgentEventWithTerminalEvent(
	ctx context.Context,
	eventType string,
	execution *AgentExecution,
	terminal *streams.AgentEvent,
	evidence *PromptAttemptEvidence,
) {
	if terminal == nil {
		p.publishAgentEventWithTurnIDAndEvidence(ctx, eventType, execution, execution.promptTurnIDSnapshot(), evidence)
		return
	}
	payload := newAgentEventPayloadWithTurnIDAndEvidence(execution, terminal.TurnID, evidence)
	copyDeliveryTerminalIdentity(&payload, terminal, execution)
	if attemptID := ResumeAttemptIDFromContext(ctx); attemptID != "" {
		payload.AttemptID = attemptID
	}
	_ = p.publishAgentEventPayload(ctx, eventType, payload)
}

func copyDeliveryTerminalIdentity(
	payload *AgentEventPayload,
	terminal *streams.AgentEvent,
	execution *AgentExecution,
) {
	if payload == nil || terminal == nil {
		return
	}
	payload.BackgroundActivity, _ = terminal.Data[streams.BackgroundActivityMetadata].(string)
	payload.DeliveryStreamID = terminal.DeliveryStreamID
	payload.DeliveryIncarnationID = terminal.DeliveryIncarnationID
	payload.DeliveryHarnessGeneration = terminal.DeliveryHarnessGeneration
	payload.DeliverySequence = terminal.DeliverySequence
	payload.DeliverySubmissionID = terminal.DeliverySubmissionID
	payload.EventTime = terminal.EventTime
	payload.DetachedAtCommit = terminal.DetachedAtCommit
	payload.CommittedAt = terminal.CommittedAt
	payload.CancelCause = terminal.CancelCause
	payload.CancelDecidedAt = terminal.CancelDecidedAt
	copyTerminalStorageIdentity(payload, terminal, execution)
	payload.DeliveryOutcome = string(models.DeliverySubmissionCompleted)
	if isError, _ := terminal.Data["is_error"].(bool); isError {
		payload.DeliveryOutcome = string(models.DeliverySubmissionFailed)
		payload.NativeAsyncFailure = isNativeAsyncIdleCompletion(terminal) &&
			!streams.IsMaintenanceOnlyCompletion(terminal.Data)
	} else if terminal.Data["stop_reason"] == string(models.DeliverySubmissionCancelled) {
		payload.DeliveryOutcome = string(models.DeliverySubmissionCancelled)
	}
}

// PublishAgentStalled publishes one inactivity signal for a prompt.
// Acceptance and output are independent. The activity epoch lets the consumer
// reject a stale snapshot before writing an advisory notice.
func (p *EventPublisher) PublishAgentStalled(
	ctx context.Context,
	execution *AgentExecution,
	promptGeneration uint64,
	lastActivityAt time.Time,
	stalledFor time.Duration,
	activityEpoch uint64,
	neverStarted bool,
	accepted bool,
) {
	if p.eventBus == nil {
		return
	}
	payload := AgentStalledPayload{
		AgentExecutionID: execution.ID,
		TaskID:           execution.TaskID,
		SessionID:        execution.SessionID,
		PromptGeneration: promptGeneration,
		ActivityEpoch:    activityEpoch,
		LastActivityAt:   lastActivityAt,
		StalledFor:       stalledFor,
		NeverStarted:     neverStarted,
		PromptAccepted:   accepted,
		OutputObserved:   !neverStarted,
	}
	if tool := execution.activeToolSnapshot(); tool != nil {
		payload.ToolCallID = tool.ToolCallID
		payload.ToolName = tool.Name
		payload.ToolTitle = tool.Title
		payload.ToolStatus = tool.Status
	}
	event := bus.NewEvent(events.AgentStalled, "agent-manager", payload)
	if err := p.eventBus.Publish(ctx, events.AgentStalled, event); err != nil {
		p.logger.Error("failed to publish stalled agent event",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
	}
}

// publishAgentEventPayload publishes an immutable agent lifecycle snapshot.
func (p *EventPublisher) publishAgentEventPayload(ctx context.Context, eventType string, payload AgentEventPayload) error {
	if p.eventBus == nil {
		return fmt.Errorf("event bus is unavailable")
	}

	event := bus.NewEvent(eventType, "agent-manager", payload)

	if err := p.eventBus.Publish(ctx, eventType, event); err != nil {
		p.logger.Error("failed to publish event",
			zap.String("event_type", eventType),
			zap.String("instance_id", payload.AgentExecutionID),
			zap.Error(err))
		return err
	} else {
		p.logger.Debug("published agent event",
			zap.String("event_type", eventType),
			zap.String("instance_id", payload.AgentExecutionID))
	}
	return nil
}

// newAgentEventPayload takes execution.promptLifecycleMu to snapshot the turn.
// Never call it while the execution store lock is held; use
// ExecutionStore.WithPromptLifecycleLock with newAgentEventPayloadPromptLocked.
func newAgentEventPayload(execution *AgentExecution) AgentEventPayload {
	return newAgentEventPayloadWithTurnID(execution, execution.promptTurnIDSnapshot())
}

// newAgentEventPayloadPromptLocked is newAgentEventPayload for callers that
// already hold execution.promptLifecycleMu.
func newAgentEventPayloadPromptLocked(execution *AgentExecution) AgentEventPayload {
	return newAgentEventPayloadWithTurnID(execution, execution.promptTurnID)
}

func newAgentEventPayloadWithTurnID(execution *AgentExecution, turnID string) AgentEventPayload {
	return newAgentEventPayloadWithTurnIDAndEvidence(execution, turnID, nil)
}

func newAgentEventPayloadWithTurnIDAndEvidence(
	execution *AgentExecution,
	turnID string,
	evidence *PromptAttemptEvidence,
) AgentEventPayload {
	startupFailure := execution.startupFailureMetadataSnapshot()
	deliverySubmissionID := uncertainFailureSubmissionID(execution)
	runID, terminalRunID := execution.officeRunIDs()
	payload := AgentEventPayload{
		AgentExecutionID:       execution.ID,
		AttemptID:              execution.currentStartupAttemptID(),
		OwnerKind:              executionOwnerKind(execution),
		WorkspaceID:            execution.WorkspaceID,
		RunID:                  execution.RunID,
		CausingRunID:           runID,
		TerminalCausingRunID:   terminalRunID,
		RunSessionID:           execution.RunSessionID,
		RunAttempt:             execution.RunAttempt,
		TaskID:                 execution.TaskID,
		SessionID:              execution.SessionID,
		TaskEnvironmentID:      execution.TaskEnvironmentID,
		TurnID:                 turnID,
		AgentID:                execution.AgentID,
		AgentProfileID:         execution.officeProfileID(),
		ExecutionProfileID:     execution.AgentProfileID,
		ResourceCircuitKey:     execution.resourceCircuitKey(),
		ContainerID:            execution.ContainerID,
		Status:                 string(execution.Status),
		StartedAt:              execution.StartedAt,
		FinishedAt:             execution.FinishedAt,
		ErrorMessage:           execution.ErrorMessage,
		FailureCode:            execution.FailureCode,
		FailureDetails:         execution.FailureDetails,
		DeliverySubmissionID:   deliverySubmissionID,
		StartupFailureReason:   startupFailure.reason,
		StartupFailureAttempts: startupFailure.attempts,
		StartupFailureNPMCode:  startupFailure.npmCode,
		ProviderError:          execution.ProviderError,
		SessionSettingsPolicy:  sessionSettingsProjectionPolicy(execution.sessionSettingsProjectionPolicy()),
		ExitCode:               execution.ExitCode,
		PromptGeneration:       execution.promptGeneration,
	}
	if evidence != nil {
		payload.EvidenceKnown = evidence.EvidenceKnown
		payload.OutputObserved = evidence.OutputObserved
		payload.EffectObserved = evidence.EffectObserved
		if evidence.ContinuationSafety != nil {
			snapshot := *evidence.ContinuationSafety
			payload.ContinuationSafety = &snapshot
		}
		if evidence.CapacityContinuation != nil {
			snapshot := *evidence.CapacityContinuation
			payload.CapacityContinuation = &snapshot
		}
		payload.ProviderDiagnosticCandidate = evidence.ProviderDiagnosticCandidate
		payload.ProviderDiagnosticText = evidence.ProviderDiagnosticText
	}
	return payload
}

func uncertainFailureSubmissionID(execution *AgentExecution) string {
	if execution == nil || execution.FailureCode != durableDeliveryUncertainFailureCode || execution.FailureDetails == "" {
		return ""
	}
	if currentDeliverySubmissionID(execution) != execution.FailureDetails {
		return ""
	}
	return execution.FailureDetails
}

// PublishAgentctlEvent publishes an agentctl lifecycle event (starting, ready, error).
func (p *EventPublisher) PublishAgentctlEvent(ctx context.Context, eventType string, execution *AgentExecution, errMsg string) {
	if p.eventBus == nil {
		return
	}
	payload := p.agentctlEventPayload(ctx, execution, errMsg)
	// Only a ready event confirms the launched execution workspace. A starting
	// event can carry a prepared path that has not been validated yet.
	if eventType == events.AgentctlReady {
		payload.AgentWorkspacePath = execution.WorkspacePath
	}
	p.publishAgentctlEventPayload(ctx, eventType, payload)
}

// PublishAgentctlDeliveryRecovery publishes an immutable reconciliation state
// captured by the reconciliation owner.
func (p *EventPublisher) PublishAgentctlDeliveryRecovery(
	ctx context.Context,
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	phase DeliveryReconciliationPhase,
) {
	if p.eventBus == nil || execution == nil {
		return
	}
	message := "reconnecting to the agent delivery stream"
	switch phase {
	case DeliveryReconciliationPhaseUncertain:
		message = ErrUncertainPromptDelivery.Error()
	case DeliveryReconciliationPhaseRecovered:
		message = "the original agent delivery stream is reattached"
	}
	payload := p.agentctlEventPayload(ctx, execution, message)
	payload.OriginalRuntime = identity.OriginalRuntime
	payload.DeliveryRecoveryPhase = string(phase)
	payload.DeliverySubmissionID = identity.SubmissionID
	payload.DeliveryStreamID = identity.StreamID
	payload.DeliveryIncarnationID = identity.IncarnationID
	payload.DeliveryHarnessGeneration = identity.HarnessGeneration
	payload.PromptGeneration = identity.PromptGeneration
	payload.FailureCode = deliveryReconciliationFailureCode(phase)
	payload.FailureDetails = identity.SubmissionID
	p.publishAgentctlEventPayload(ctx, events.AgentctlError, payload)
}

func (p *EventPublisher) agentctlEventPayload(
	ctx context.Context,
	execution *AgentExecution,
	errMsg string,
) AgentctlEventPayload {

	var worktreeID string
	var worktreeBranch string
	if id, ok := execution.metadataValue(MetadataKeyWorktreeID); ok {
		worktreeID, _ = id.(string)
	}
	if branch, ok := execution.metadataValue(MetadataKeyWorktreeBranch); ok {
		worktreeBranch, _ = branch.(string)
	}

	startupFailure := execution.startupFailureMetadataSnapshot()
	payload := AgentctlEventPayload{
		OwnerKind:              executionOwnerKind(execution),
		WorkspaceID:            execution.WorkspaceID,
		RunID:                  execution.RunID,
		RunSessionID:           execution.RunSessionID,
		RunAttempt:             execution.RunAttempt,
		TaskID:                 execution.TaskID,
		SessionID:              execution.SessionID,
		TaskEnvironmentID:      execution.TaskEnvironmentID,
		AgentExecutionID:       execution.ID,
		AttemptID:              execution.currentStartupAttemptID(),
		ErrorMessage:           errMsg,
		FailureCode:            execution.FailureCode,
		FailureDetails:         execution.FailureDetails,
		StartupFailureReason:   startupFailure.reason,
		StartupFailureAttempts: startupFailure.attempts,
		StartupFailureNPMCode:  startupFailure.npmCode,
		WorktreeID:             worktreeID,
		WorktreePath:           execution.WorkspacePath,
		WorktreeBranch:         worktreeBranch,
	}
	if attemptID := ResumeAttemptIDFromContext(ctx); attemptID != "" {
		payload.AttemptID = attemptID
	}
	return payload
}

func (p *EventPublisher) publishAgentctlEventPayload(ctx context.Context, eventType string, payload AgentctlEventPayload) {
	event := bus.NewEvent(eventType, "agent-manager", payload)
	if err := p.eventBus.Publish(ctx, eventType, event); err != nil {
		p.logger.Error("failed to publish agentctl event",
			zap.String("event_type", eventType),
			zap.String("instance_id", payload.AgentExecutionID),
			zap.Error(err))
	}
}

// PublishACPSessionCreated publishes an event when an ACP session is created.
func (p *EventPublisher) PublishACPSessionCreated(execution *AgentExecution, sessionID string) {
	p.PublishACPSessionCreatedWithAttempt(execution, sessionID, "")
}

// PublishACPSessionCreatedWithAttempt publishes an ACP session-created event
// with the startup invocation's identity. This context-aware variant keeps a
// reused execution from relabelling a delayed callback with a replacement
// attempt's mutable execution field.
func (p *EventPublisher) PublishACPSessionCreatedWithAttempt(execution *AgentExecution, sessionID, attemptID string) {
	if p.eventBus == nil || sessionID == "" {
		return
	}
	if attemptID == "" {
		attemptID = execution.currentStartupAttemptID()
	}

	payload := newACPSessionCreatedPayload(execution, sessionID, attemptID)
	event := bus.NewEvent(events.AgentACPSessionCreated, "agent-manager", payload)
	if err := p.eventBus.Publish(context.Background(), events.AgentACPSessionCreated, event); err != nil {
		p.logger.Error("failed to publish ACP session event",
			zap.String("event_type", events.AgentACPSessionCreated),
			zap.String("instance_id", execution.ID),
			zap.Error(err))
	}
}

func newACPSessionCreatedPayload(execution *AgentExecution, sessionID, attemptID string) ACPSessionCreatedPayload {
	return ACPSessionCreatedPayload{
		TaskID:                             execution.TaskID,
		SessionID:                          execution.SessionID,
		AgentProfileID:                     execution.ID,
		AgentExecutionID:                   execution.ID,
		AttemptID:                          attemptID,
		ACPSessionID:                       sessionID,
		DeliveryStreamID:                   execution.DeliveryStreamID,
		DeliveryIncarnationID:              execution.DeliveryIncarnationID,
		DeliveryHarnessGeneration:          execution.DeliveryHarnessGeneration,
		AdapterVersion:                     adapterVersionForExecution(execution),
		DeliveryReplacesNativeConversation: execution.ReplacesNativeConversation,
	}
}

func adapterVersionForExecution(execution *AgentExecution) string {
	if execution == nil || execution.AuthPolicy == nil {
		return ""
	}
	return execution.AuthPolicy.AdapterVersion
}

// PublishAgentStreamEvent publishes an agent stream event to the event bus for WebSocket streaming.
// This is different from PublishAgentEvent which publishes lifecycle events (started, stopped, etc.).
func (p *EventPublisher) PublishAgentStreamEvent(execution *AgentExecution, event agentctl.AgentEvent) error {
	if p.eventBus == nil {
		return fmt.Errorf("publish agent stream event: event bus is unavailable")
	}
	if event.SessionSettingsSourceGeneration == 0 {
		event.SessionSettingsSourceGeneration = execution.startupAttemptSnapshot()
	}
	return p.publishAgentStreamEventWithAttempt(execution, event, event.AttemptID)
}

func (p *EventPublisher) publishAgentStreamEventWithAttempt(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	attemptID string,
) error {
	if p.eventBus == nil {
		return fmt.Errorf("publish agent stream event: event bus is unavailable")
	}
	if attemptID == "" {
		attemptID = event.AttemptID
	}
	if attemptID == "" {
		attemptID = execution.currentStartupAttemptID()
	}

	// event.SessionID is the ACP session ID (internal agent protocol session)
	eventData := buildAgentStreamEventData(event)

	// Build agent event message payload
	// session_id is the task session ID (execution.SessionID)
	// acp_session_id in eventData is the internal agent protocol session
	payload := AgentStreamEventPayload{
		Type:                            "agent/event",
		Timestamp:                       time.Now().UTC().Format(time.RFC3339Nano),
		AgentID:                         execution.ID,
		ExecutionID:                     execution.ID,
		AttemptID:                       attemptID,
		SessionSettingsSourceGeneration: event.SessionSettingsSourceGeneration,
		OwnerKind:                       executionOwnerKind(execution),
		WorkspaceID:                     execution.WorkspaceID,
		RunID:                           execution.RunID,
		RunSessionID:                    execution.RunSessionID,
		RunAttempt:                      execution.RunAttempt,
		AgentProfileID:                  execution.officeProfileID(),
		ExecutionProfileID:              execution.AgentProfileID,
		ResourceCircuitKey:              execution.resourceCircuitKey(),
		AgentType:                       execution.AgentID,
		TaskID:                          execution.TaskID,
		SessionID:                       execution.SessionID,
		Data:                            eventData,
	}

	busEvent := bus.NewEvent(events.AgentStream, "agent-manager", payload)
	subject := events.BuildAgentStreamSubject(agentStreamSubjectID(
		executionOwnerKind(execution), execution.SessionID, execution.RunSessionID,
	))

	if err := p.eventBus.Publish(context.Background(), subject, busEvent); err != nil {
		p.logger.Error("failed to publish agent stream event",
			zap.String("instance_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", execution.SessionID),
			zap.Error(err))
		return err
	}
	return nil
}

func buildAgentStreamEventData(event agentctl.AgentEvent) *AgentStreamEventData {
	configurationResult := event.ConfigurationCommandResult
	if event.Recovered {
		configurationResult = nil
	}
	return &AgentStreamEventData{
		Type:                             event.Type,
		ACPSessionID:                     event.SessionID,
		EventTime:                        event.EventTime,
		OperationID:                      event.OperationID,
		ProtocolMessageID:                event.ProtocolMessageID,
		Text:                             event.Text,
		ProviderDiagnosticCandidate:      event.ProviderDiagnosticCandidate,
		ToolCallID:                       event.ToolCallID,
		ParentToolCallID:                 event.ParentToolCallID,
		PendingID:                        event.PendingID,
		RequestID:                        event.RequestID,
		ToolName:                         event.ToolName,
		ToolTitle:                        event.ToolTitle,
		ToolStatus:                       event.ToolStatus,
		Error:                            event.Error,
		PromptFailureDisposition:         event.PromptFailureDisposition,
		ReplyDisposition:                 event.ReplyDisposition,
		ProviderError:                    event.ProviderError,
		SessionStatus:                    event.SessionStatus,
		SessionSettingsPolicy:            event.SessionSettingsPolicy,
		SessionSettingsGeneration:        event.SessionSettingsGeneration,
		PromptGeneration:                 event.PromptGeneration,
		DeliveryStreamID:                 event.DeliveryStreamID,
		DeliveryIncarnationID:            event.DeliveryIncarnationID,
		DeliveryHarnessGeneration:        event.DeliveryHarnessGeneration,
		DeliverySequence:                 event.DeliverySequence,
		DeliverySubmissionID:             event.DeliverySubmissionID,
		ConfigurationCommandResult:       configurationResult,
		RetractedMessageIDs:              append([]string(nil), event.RetractedMessageIDs...),
		TurnID:                           event.TurnID,
		Data:                             event.Data,
		CanonicalProjection:              event.CanonicalProjection,
		ConversationReceipt:              decodeCanonicalConversationReceipt(event.CanonicalConversationReceipt),
		ShellOutputHasContent:            event.ShellOutputHasContent,
		SettledToolUpdate:                event.SettledToolUpdate,
		ToolOriginResolved:               event.ToolOriginResolved,
		MessageID:                        event.CanonicalMessageID,
		IsAppend:                         event.CanonicalMessageAppend,
		MessageType:                      canonicalMessageType(event),
		Normalized:                       event.NormalizedPayload,
		AvailableCommands:                event.AvailableCommands,
		ToolCallContents:                 event.ToolCallContents,
		ContentBlocks:                    event.ContentBlocks,
		Role:                             event.Role,
		CurrentModeID:                    event.CurrentModeID,
		RequestedModeID:                  event.RequestedModeID,
		AvailableModes:                   event.AvailableModes,
		SupportsImage:                    event.SupportsImage,
		SupportsAudio:                    event.SupportsAudio,
		SupportsEmbeddedContext:          event.SupportsEmbeddedContext,
		SupportsPromptQueueing:           event.SupportsPromptQueueing,
		SupportsPromptSuggestions:        event.SupportsPromptSuggestions,
		NativePromptSuggestionsSupported: event.NativePromptSuggestionsSupported,
		AuthMethods:                      event.AuthMethods,
		CurrentModelID:                   event.CurrentModelID,
		FallbackModel:                    event.FallbackModel,
		ModelSelectionWarning:            event.ModelSelectionWarning,
		SessionModels:                    event.SessionModels,
		ConfigOptions:                    event.ConfigOptions,
		VerifiedConfigOptionIDs:          event.VerifiedConfigOptionIDs,
		ConfigBaselineCandidate:          event.ConfigBaselineCandidate,
		OriginalConfigCandidate:          event.OriginalConfigCandidate,
		SessionTitle:                     event.SessionTitle,
		TaskTitleCandidate:               event.TaskTitleCandidate,
		SessionUpdatedAt:                 event.SessionUpdatedAt,
		SessionMeta:                      event.SessionMeta,
		Usage:                            event.Usage,
		UsageObservation:                 event.UsageObservation,
		PlanEntries:                      event.PlanEntries,
		PlanContent:                      event.PlanContent,
		MCPAttachment:                    event.MCPAttachment,
		MCPAttachmentAttempt:             event.MCPAttachmentAttempt,
		ContextCompaction:                event.ContextCompaction,
		BackgroundWork:                   event.BackgroundWork,
		ReplayShellExits:                 event.ReplayShellExits,
		BackgroundWorkOutput:             event.BackgroundWorkOutput,
	}
}

// PublishAgentStreamEventPayload publishes a pre-built agent stream event payload.
// This is used for streaming message events where the payload is constructed by the caller.
func (p *EventPublisher) PublishAgentStreamEventPayload(payload *AgentStreamEventPayload) {
	if p.eventBus == nil {
		return
	}

	busEvent := bus.NewEvent(events.AgentStream, "agent-manager", *payload)
	subject := events.BuildAgentStreamSubject(agentStreamSubjectID(
		payload.OwnerKind, payload.SessionID, payload.RunSessionID,
	))

	if err := p.eventBus.Publish(context.Background(), subject, busEvent); err != nil {
		p.logger.Error("failed to publish agent stream event payload",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.Error(err))
	}
}

func agentStreamSubjectID(ownerKind ExecutionOwnerKind, sessionID, runSessionID string) string {
	if ownerKind == ExecutionOwnerRun && runSessionID != "" {
		return runSessionID
	}
	return sessionID
}

// PublishWorktreeInventory publishes one filtered linked-worktree snapshot.
// Identity comes from the execution, never from the agentctl payload.
func (p *EventPublisher) PublishWorktreeInventory(execution *AgentExecution, inventory *agentctl.WorktreeInventory) {
	if p.eventBus == nil || execution == nil || inventory == nil {
		return
	}
	entries := make([]WorktreeInventoryEntryData, 0, len(inventory.Entries))
	for _, entry := range inventory.Entries {
		entries = append(entries, WorktreeInventoryEntryData{
			Path:    entry.Path,
			Branch:  entry.Branch,
			HeadSHA: entry.HeadSHA,
		})
	}
	observedAt := inventory.ObservedAt
	if observedAt.IsZero() {
		observedAt = time.Now().UTC()
	}
	payload := &WorktreeInventoryData{
		TaskID:            execution.TaskID,
		SessionID:         execution.SessionID,
		TaskEnvironmentID: execution.TaskEnvironmentID,
		ExecutorType:      execution.ExecutorType,
		RepositoryName:    inventory.RepositoryName,
		CommonDir:         inventory.CommonDir,
		Entries:           entries,
		ObservedAt:        observedAt.Format(time.RFC3339Nano),
	}
	event := bus.NewEvent(events.WorkspaceWorktreesObserved, "lifecycle", payload)
	subject := events.BuildWorkspaceWorktreesSubject(execution.SessionID)
	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish worktree inventory",
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", execution.SessionID),
			zap.Error(err))
	}
}

// PublishGitEvent publishes a unified git event to the event bus.
func (p *EventPublisher) PublishGitEvent(payload *GitEventPayload) {
	if p.eventBus == nil {
		return
	}

	if payload.Timestamp == "" {
		payload.Timestamp = time.Now().Format(time.RFC3339Nano)
	}

	event := bus.NewEvent(events.GitEvent, "lifecycle", payload)
	subject := events.BuildGitEventSubject(payload.SessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish git event",
			zap.String("session_id", payload.SessionID),
			zap.String("type", string(payload.Type)),
			zap.Error(err))
	}
}

// PublishGitStatus publishes a git status update event.
func (p *EventPublisher) PublishGitStatus(execution *AgentExecution, update *agentctl.GitStatusUpdate) {
	p.PublishGitEvent(&GitEventPayload{
		Type:              GitEventTypeStatusUpdate,
		TaskID:            execution.TaskID,
		SessionID:         execution.SessionID,
		TaskEnvironmentID: execution.TaskEnvironmentID,
		AgentID:           execution.ID,
		Timestamp:         update.Timestamp.Format(time.RFC3339Nano),
		Status: &GitStatusData{
			StatusState:         update.StatusState,
			FilesComplete:       update.FilesComplete,
			DetailState:         update.DetailState,
			ErrorCode:           update.ErrorCode,
			TrackerID:           update.TrackerID,
			TrackerEpoch:        update.TrackerEpoch,
			SnapshotRevision:    update.SnapshotRevision,
			Branch:              update.Branch,
			RemoteBranch:        update.RemoteBranch,
			HeadCommit:          update.HeadCommit,
			BaseCommit:          update.BaseCommit,
			ComparisonTarget:    update.ComparisonTarget,
			ComparisonStatus:    update.ComparisonStatus,
			ComparisonErrorCode: update.ComparisonErrorCode,
			Modified:            update.Modified,
			Added:               update.Added,
			Deleted:             update.Deleted,
			Untracked:           update.Untracked,
			Renamed:             update.Renamed,
			Ahead:               update.Ahead,
			Behind:              update.Behind,
			RemoteAhead:         update.RemoteAhead,
			RemoteBehind:        update.RemoteBehind,
			RemoteHeadCommit:    update.RemoteHeadCommit,
			Files:               update.Files,
			BranchAdditions:     update.BranchAdditions,
			BranchDeletions:     update.BranchDeletions,
			RepositoryName:      update.RepositoryName,
			IsSubmodule:         update.IsSubmodule,
		},
	})
}

// PublishGitCommit publishes a git commit created event.
func (p *EventPublisher) PublishGitCommit(execution *AgentExecution, commit *agentctl.GitCommitNotification) {
	p.PublishGitEvent(&GitEventPayload{
		Type:      GitEventTypeCommitCreated,
		TaskID:    execution.TaskID,
		SessionID: execution.SessionID,
		AgentID:   execution.ID,
		Timestamp: time.Now().Format(time.RFC3339Nano),
		Commit: &GitCommitData{
			CommitSHA:      commit.CommitSHA,
			ParentSHA:      commit.ParentSHA,
			Message:        commit.Message,
			AuthorName:     commit.AuthorName,
			AuthorEmail:    commit.AuthorEmail,
			FilesChanged:   commit.FilesChanged,
			Insertions:     commit.Insertions,
			Deletions:      commit.Deletions,
			CommittedAt:    commit.CommittedAt.Format(time.RFC3339),
			RepositoryName: commit.RepositoryName,
		},
	})
}

// PublishGitReset publishes a git reset event (HEAD moved backward).
func (p *EventPublisher) PublishGitReset(execution *AgentExecution, reset *agentctl.GitResetNotification) {
	p.PublishGitEvent(&GitEventPayload{
		Type:      GitEventTypeCommitsReset,
		TaskID:    execution.TaskID,
		SessionID: execution.SessionID,
		AgentID:   execution.ID,
		Timestamp: reset.Timestamp.Format(time.RFC3339Nano),
		Reset: &GitResetData{
			PreviousHead:   reset.PreviousHead,
			CurrentHead:    reset.CurrentHead,
			RepositoryName: reset.RepositoryName,
		},
	})
}

// PublishBranchSwitch publishes a branch switch event.
func (p *EventPublisher) PublishBranchSwitch(execution *AgentExecution, branchSwitch *agentctl.GitBranchSwitchNotification) {
	p.PublishGitEvent(&GitEventPayload{
		Type:      GitEventTypeBranchSwitched,
		TaskID:    execution.TaskID,
		SessionID: execution.SessionID,
		AgentID:   execution.ID,
		Timestamp: branchSwitch.Timestamp.Format(time.RFC3339Nano),
		BranchSwitch: &GitBranchSwitchData{
			PreviousBranch: branchSwitch.PreviousBranch,
			CurrentBranch:  branchSwitch.CurrentBranch,
			CurrentHead:    branchSwitch.CurrentHead,
			BaseCommit:     branchSwitch.BaseCommit,
			RepositoryName: branchSwitch.RepositoryName,
		},
	})
}

// PublishFileChange publishes a file change notification to the event bus.
func (p *EventPublisher) PublishFileChange(execution *AgentExecution, notification *agentctl.FileChangeNotification) {
	if p.eventBus == nil {
		return
	}

	sessionID := execution.SessionID

	payload := FileChangeEventPayload{
		TaskID:         execution.TaskID,
		SessionID:      sessionID,
		AgentID:        execution.ID,
		Path:           notification.Path,
		Operation:      notification.Operation,
		Timestamp:      notification.Timestamp.Format(time.RFC3339Nano),
		RepositoryName: notification.RepositoryName,
	}

	event := bus.NewEvent(events.FileChangeNotified, "agent-manager", payload)
	subject := events.BuildFileChangeSubject(sessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish file change event",
			zap.String("instance_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// PublishPermissionRequest publishes a permission request event to the event bus.
func (p *EventPublisher) PublishPermissionRequest(execution *AgentExecution, event agentctl.AgentEvent) error {
	if p.eventBus == nil {
		if event.AutoApprovedOptionID != "" {
			err := fmt.Errorf("event bus unavailable for automatic permission decision")
			p.logger.Error("failed to publish permission_request event",
				permissionRequestLogFields(execution, event, err)...)
			return err
		}
		return nil
	}

	// Convert options to typed format
	options := make([]PermissionOption, len(event.PermissionOptions))
	for i, opt := range event.PermissionOptions {
		options[i] = PermissionOption{
			OptionID: opt.OptionID,
			Name:     opt.Name,
			Kind:     string(opt.Kind),
		}
	}

	payload := PermissionRequestEventPayload{
		Type:             "permission_request",
		Timestamp:        time.Now().UTC().Format(time.RFC3339Nano),
		AgentID:          execution.ID,
		TaskID:           execution.TaskID,
		SessionID:        execution.SessionID,
		RequestID:        event.RequestID,
		PendingID:        event.PendingID,
		ToolCallID:       event.ToolCallID,
		ParentToolCallID: event.PermissionParentToolCallID,
		Title:            event.PermissionTitle,
		Options:          options,
		HumanInput:       event.PermissionHumanInput,
		Background:       event.PermissionBackground,
		ActionType:       event.ActionType,
		ActionDetails:    event.ActionDetails,

		AgentExecutionID: execution.ID,
		OwnerKind:        executionOwnerKind(execution),
		WorkspaceID:      execution.WorkspaceID,
		RunID:            execution.RunID,
		RunSessionID:     execution.RunSessionID,
		RunAttempt:       execution.RunAttempt,
		AgentProfileID:   execution.officeProfileID(),
		DeliveryStreamID: event.DeliveryStreamID,
		DeliverySequence: event.DeliverySequence,
		EventTime:        event.EventTime,

		AutoApprovedOptionID:   event.AutoApprovedOptionID,
		AutoApprovalPending:    event.AutoApprovalPending,
		AutoApprovedOptionKind: event.AutoApprovedOptionKind,
		AutoApprovalSource:     event.AutoApprovalSource,
	}

	busEvent := bus.NewEvent(events.PermissionRequestReceived, "agent-manager", payload)
	subject := events.BuildPermissionRequestSubject(agentStreamSubjectID(
		payload.OwnerKind, execution.SessionID, execution.RunSessionID,
	))

	const maxAttempts = 3
	var publishErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		publishErr = p.eventBus.Publish(context.Background(), subject, busEvent)
		if publishErr == nil {
			p.logger.Debug("published permission_request event",
				zap.String("task_id", execution.TaskID),
				zap.String("session_id", execution.SessionID),
				zap.String("pending_id", event.PendingID),
				zap.String("title", event.PermissionTitle),
				zap.Int("attempt", attempt))
			return nil
		}
		if attempt < maxAttempts {
			timer := time.NewTimer(time.Duration(attempt) * 50 * time.Millisecond)
			<-timer.C
		}
	}
	fields := permissionRequestLogFields(execution, event, publishErr)
	fields = append(fields, zap.Int("attempts", maxAttempts))
	p.logger.Error("failed to publish permission_request event", fields...)
	return publishErr
}

func permissionRequestLogFields(execution *AgentExecution, event agentctl.AgentEvent, err error) []zap.Field {
	fields := []zap.Field{
		zap.String("instance_id", execution.ID),
		zap.String("task_id", execution.TaskID),
		zap.String("session_id", execution.SessionID),
		zap.String("request_id", event.RequestID),
		zap.String("pending_id", event.PendingID),
		zap.Error(err),
	}
	if event.AutoApprovedOptionID != "" {
		fields = append(fields,
			zap.String("auto_approved_option_id", event.AutoApprovedOptionID),
			zap.String("auto_approved_option_kind", event.AutoApprovedOptionKind),
			zap.String("auto_approval_source", event.AutoApprovalSource),
		)
	}
	return fields
}

// PublishShellOutput publishes a shell output event to the event bus.
func (p *EventPublisher) PublishShellOutput(execution *AgentExecution, data string) {
	if p.eventBus == nil {
		return
	}

	sessionID := execution.SessionID

	payload := ShellOutputEventPayload{
		TaskID:    execution.TaskID,
		SessionID: sessionID,
		AgentID:   execution.ID,
		Type:      "output",
		Data:      data,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	}

	event := bus.NewEvent(events.ShellOutput, "agent-manager", payload)
	subject := events.BuildShellOutputSubject(sessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish shell output event",
			zap.String("instance_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// PublishShellExit publishes a shell exit event to the event bus.
func (p *EventPublisher) PublishShellExit(execution *AgentExecution, exitCode int) {
	if p.eventBus == nil {
		return
	}

	sessionID := execution.SessionID

	payload := ShellExitEventPayload{
		TaskID:    execution.TaskID,
		SessionID: sessionID,
		AgentID:   execution.ID,
		Type:      "exit",
		Code:      exitCode,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	}

	event := bus.NewEvent(events.ShellExit, "agent-manager", payload)
	subject := events.BuildShellExitSubject(sessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish shell exit event",
			zap.String("instance_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// PublishProcessOutput publishes a process output event to the event bus. The event keeps
// the capture time, because clients match live output with retained chunks by that time.
func (p *EventPublisher) PublishProcessOutput(execution *AgentExecution, output *agentctl.ProcessOutput) {
	if p.eventBus == nil || output == nil {
		return
	}
	capturedAt := output.Timestamp
	if capturedAt.IsZero() {
		capturedAt = time.Now()
	}

	payload := ProcessOutputEventPayload{
		TaskID:    execution.TaskID,
		SessionID: output.SessionID,
		ProcessID: output.ProcessID,
		Kind:      string(output.Kind),
		Stream:    output.Stream,
		Data:      output.Data,
		Timestamp: capturedAt.UTC().Format(time.RFC3339Nano),
	}

	event := bus.NewEvent(events.ProcessOutput, "agent-manager", payload)
	subject := events.BuildProcessOutputSubject(output.SessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish process output event",
			zap.String("instance_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", output.SessionID),
			zap.Error(err))
	}
}

// PublishProcessStatus publishes a process status event to the event bus.
func (p *EventPublisher) PublishProcessStatus(execution *AgentExecution, status *agentctl.ProcessStatusUpdate) {
	if p.eventBus == nil || status == nil {
		return
	}

	payload := ProcessStatusEventPayload{
		SessionID:  status.SessionID,
		ProcessID:  status.ProcessID,
		InstanceID: execution.ID,
		Kind:       string(status.Kind),
		ScriptName: status.ScriptName,
		Status:     string(status.Status),
		Command:    status.Command,
		WorkingDir: status.WorkingDir,
		ExitCode:   status.ExitCode,
		Timestamp:  time.Now().UTC().Format(time.RFC3339Nano),
	}

	event := bus.NewEvent(events.ProcessStatus, "agent-manager", payload)
	subject := events.BuildProcessStatusSubject(status.SessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish process status event",
			zap.String("session_id", status.SessionID),
			zap.Error(err))
	}
}

// PublishContextWindow publishes a native context window update event.
func (p *EventPublisher) PublishContextWindow(execution *AgentExecution, size, used, remaining int64, efficiency float64) {
	p.publishContextWindow(execution, size, used, remaining, efficiency, false, "")
}

// PublishContextWindowWithState publishes an explicit ACP measurement with its
// presence state (known, used_unknown or size_unknown).
func (p *EventPublisher) PublishContextWindowWithState(
	execution *AgentExecution, size, used, remaining int64, efficiency float64, state string,
) {
	p.publishContextWindow(execution, size, used, remaining, efficiency, false, state)
}

// PublishPluginContextWindow publishes a plugin observation through the same
// context projection while marking it as ineligible for compaction inference.
func (p *EventPublisher) PublishPluginContextWindow(execution *AgentExecution, size, used, remaining int64, efficiency float64) {
	p.publishContextWindow(execution, size, used, remaining, efficiency, true, "")
}

func (p *EventPublisher) publishContextWindow(
	execution *AgentExecution, size, used, remaining int64, efficiency float64, pluginObservation bool, state string,
) {
	if p.eventBus == nil {
		return
	}

	sessionID := execution.SessionID

	payload := ContextWindowEventPayload{
		TaskID:                      execution.TaskID,
		SessionID:                   sessionID,
		AgentID:                     execution.ID,
		ContextWindowSize:           size,
		ContextWindowUsed:           used,
		ContextWindowRemaining:      remaining,
		ContextEfficiency:           efficiency,
		ContextWindowState:          state,
		CompactionInferenceDisabled: compactionInferenceDisabledForProvider(execution.AgentID),
		CopilotNativeSessionEvents:  execution.CopilotNativeSessionEvents,
		PluginObservation:           pluginObservation,
		Timestamp:                   time.Now().UTC().Format(time.RFC3339Nano),
	}

	event := bus.NewEvent(events.ContextWindowUpdated, "agent-manager", payload)
	subject := events.BuildContextWindowSubject(sessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish context window event",
			zap.String("instance_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// compactionInferenceDisabledForProvider reports whether usage drops from this
// provider cannot distinguish a compaction from a switch between mixed agent
// contexts.
func compactionInferenceDisabledForProvider(agentID string) bool {
	return agentID == agents.CopilotACPAgentID
}

// PublishAvailableCommands publishes an available commands update event to the event bus.
func (p *EventPublisher) PublishAvailableCommands(execution *AgentExecution, commands []streams.AvailableCommand) {
	if p.eventBus == nil {
		return
	}

	sessionID := execution.SessionID

	payload := AvailableCommandsEventPayload{
		TaskID:            execution.TaskID,
		SessionID:         sessionID,
		AgentID:           execution.ID,
		AvailableCommands: commands,
		Timestamp:         time.Now().UTC().Format(time.RFC3339Nano),
	}

	event := bus.NewEvent(events.AvailableCommandsUpdated, "agent-manager", payload)
	subject := events.BuildAvailableCommandsSubject(sessionID)

	if err := p.eventBus.Publish(context.Background(), subject, event); err != nil {
		p.logger.Error("failed to publish available commands event",
			zap.String("instance_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// PublishPrepareProgress publishes an environment preparation progress event.
func (p *EventPublisher) PublishPrepareProgress(sessionID string, payload *PrepareProgressEventPayload) {
	if p.eventBus == nil {
		return
	}
	if payload.Timestamp == "" {
		payload.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	event := bus.NewEvent(events.ExecutorPrepareProgress, "lifecycle", payload)
	if err := p.eventBus.Publish(context.Background(), events.ExecutorPrepareProgress, event); err != nil {
		p.logger.Error("failed to publish prepare progress event",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// PublishPrepareCompleted publishes an environment preparation completed event.
func (p *EventPublisher) PublishPrepareCompleted(sessionID string, payload *PrepareCompletedEventPayload) {
	if p.eventBus == nil {
		return
	}
	if payload.Timestamp == "" {
		payload.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	event := bus.NewEvent(events.ExecutorPrepareCompleted, "lifecycle", payload)
	if err := p.eventBus.Publish(context.Background(), events.ExecutorPrepareCompleted, event); err != nil {
		p.logger.Error("failed to publish prepare completed event",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}
