package lifecycle

import (
	"context"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

type canonicalShellMessageReader interface {
	GetMessageByToolCallID(context.Context, string, string) (*models.Message, error)
	RehydrateMessagePayload(context.Context, *models.Message) error
}

type canonicalMessageByIDReader interface {
	GetMessage(context.Context, string) (*models.Message, error)
}

type canonicalTurnReader interface {
	GetTurn(context.Context, string) (*models.Turn, error)
}

func canonicalShellStartEvent(event agentctl.AgentEvent) bool {
	if event.Type != streams.EventTypeToolCall || event.Role == string(models.MessageAuthorUser) || event.ToolCallID == "" || event.NormalizedPayload == nil || event.NormalizedPayload.BackgroundWork() != nil {
		return false
	}
	shell := event.NormalizedPayload.ShellExec()
	return shell != nil && !shell.Background
}

func committedShellProjectionEvent(ctx context.Context, delivery AgentDeliveryRepository, event agentctl.AgentEvent, sessionID string) (agentctl.AgentEvent, error) {
	reader, ok := delivery.(canonicalShellMessageReader)
	if !ok {
		return event, ErrDeliveryRecoveryBlocked
	}
	message, err := reader.GetMessageByToolCallID(ctx, sessionID, event.ToolCallID)
	if err != nil {
		return event, err
	}
	if message == nil {
		return event, ErrDeliveryRecoveryBlocked
	}
	event.CanonicalMessageID = message.ID
	if event.Type == streams.EventTypeToolCall {
		return event, nil
	}
	shellOutputUpdate := event.Type == streams.EventTypeShellOutputUpdate || event.ShellOutput != nil
	event.Type = streams.EventTypeToolUpdate
	event.CanonicalMessageAppend = true
	if shellOutputUpdate {
		event.ToolOriginResolved = true
		event = applyToolMessageOrigin(ctx, reader, message, event)
	}
	if !isTerminalToolUpdate(event) || models.ToolPayloadRemoved(message.Metadata) {
		return event, nil
	}
	if err := reader.RehydrateMessagePayload(ctx, message); err != nil {
		return event, err
	}
	output, valid := models.ExtractShellExecOutput(message.Metadata)
	if !valid || event.NormalizedPayload == nil || event.NormalizedPayload.ShellExec() == nil {
		return event, ErrDeliveryRecoveryBlocked
	}
	event.NormalizedPayload = event.NormalizedPayload.Snapshot()
	event.NormalizedPayload.ShellExec().Output = &streams.ShellExecOutput{Stdout: output.Stdout, Stderr: output.Stderr, ExitCode: output.ExitCode, Truncated: output.Truncated}
	return event, nil
}

// toolMessageOriginTurn resolves the original canonical message turn only when
// the session, delivery binding, and any explicit wire turn agree. Absent proof
// or read errors keep the update eligible for normal activity handling.
func toolMessageOriginTurn(
	ctx context.Context,
	reader canonicalShellMessageReader,
	message *models.Message,
	event agentctl.AgentEvent,
) (*models.Turn, bool) {
	if message == nil || message.ID == "" || message.TurnID == "" {
		return nil, false
	}
	if event.TurnID != "" && event.TurnID != message.TurnID {
		return nil, false
	}
	turnReader, ok := reader.(canonicalTurnReader)
	if !ok {
		return nil, false
	}
	turn, err := turnReader.GetTurn(ctx, message.TurnID)
	if err != nil || turn == nil || turn.TaskSessionID != message.TaskSessionID {
		return nil, false
	}
	if !toolUpdateMatchesDeliveryBinding(message, turn, event) {
		return nil, false
	}
	return turn, true
}

// applyToolMessageOrigin keeps historical turn attribution stable across turn
// settlement and only marks the completed origin as settled. The resolved turn
// replaces missing wire attribution so a durable receipt hashes identically
// before and after settlement and never borrows a successor turn.
func applyToolMessageOrigin(
	ctx context.Context,
	reader canonicalShellMessageReader,
	message *models.Message,
	event agentctl.AgentEvent,
) agentctl.AgentEvent {
	turn, ok := toolMessageOriginTurn(ctx, reader, message, event)
	if !ok {
		return event
	}
	if event.TurnID == "" {
		event.TurnID = message.TurnID
	}
	if turn.CompletedAt != nil {
		event.SettledToolUpdate = true
	}
	return event
}

func toolUpdateMatchesDeliveryBinding(message *models.Message, turn *models.Turn, event agentctl.AgentEvent) bool {
	if event.DeliveryStreamID == "" {
		return true
	}
	if recorded, _ := message.Metadata["delivery_stream_id"].(string); recorded != "" && recorded != event.DeliveryStreamID {
		return false
	}
	if turn != nil && turn.Metadata != nil {
		if recorded := models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]); recorded != "" && recorded != event.DeliveryStreamID {
			return false
		}
	}
	return true
}

func eventMatchesExecutionDeliveryBinding(execution *AgentExecution, event agentctl.AgentEvent) bool {
	if execution == nil {
		return false
	}
	if event.DeliveryStreamID != "" && execution.DeliveryStreamID != "" && event.DeliveryStreamID != execution.DeliveryStreamID {
		return false
	}
	if event.DeliveryIncarnationID != "" && execution.DeliveryIncarnationID != "" && event.DeliveryIncarnationID != execution.DeliveryIncarnationID {
		return false
	}
	return event.DeliveryHarnessGeneration == 0 || execution.DeliveryHarnessGeneration == 0 ||
		event.DeliveryHarnessGeneration == execution.DeliveryHarnessGeneration
}

func eventTargetsCurrentPrompt(execution *AgentExecution, event agentctl.AgentEvent) bool {
	if execution == nil || event.PromptGeneration == 0 || !eventMatchesExecutionDeliveryBinding(execution, event) {
		return false
	}
	if event.PromptGeneration == execution.promptGenerationSnapshot() {
		return true
	}
	turnID := execution.promptTurnIDForGeneration(event.PromptGeneration)
	return turnID != "" && event.TurnID == turnID
}

func isToolOutputEventType(eventType string) bool {
	return eventType == streams.EventTypeToolUpdate || eventType == streams.EventTypeShellOutputUpdate
}

func loadToolOriginMessage(
	ctx context.Context,
	delivery AgentDeliveryRepository,
	reader canonicalShellMessageReader,
	sessionID string,
	event agentctl.AgentEvent,
) *models.Message {
	var message *models.Message
	var err error
	if event.CanonicalProjection && event.CanonicalMessageID != "" {
		if byID, ok := delivery.(canonicalMessageByIDReader); ok {
			message, err = byID.GetMessage(ctx, event.CanonicalMessageID)
		} else {
			message, err = reader.GetMessageByToolCallID(ctx, sessionID, event.ToolCallID)
		}
	} else if event.ToolCallID != "" {
		message, err = reader.GetMessageByToolCallID(ctx, sessionID, event.ToolCallID)
	}
	if err != nil {
		return nil
	}
	return message
}

// markSettledToolUpdate resolves ordinary tool updates against the canonical
// message and turn they describe. Only positively settled origin sets the
// historical marker; current-prompt work always stays live.
func markSettledToolUpdate(
	ctx context.Context,
	delivery AgentDeliveryRepository,
	execution *AgentExecution,
	event agentctl.AgentEvent,
) agentctl.AgentEvent {
	if event.ToolOriginResolved || !isToolOutputEventType(event.Type) {
		return event
	}
	event.ToolOriginResolved = true
	if eventTargetsCurrentPrompt(execution, event) || execution == nil || execution.SessionID == "" {
		return event
	}
	reader, ok := delivery.(canonicalShellMessageReader)
	if !ok {
		return event
	}
	message := loadToolOriginMessage(ctx, delivery, reader, execution.SessionID, event)
	if message == nil || message.TaskSessionID != execution.SessionID {
		return event
	}
	if event.CanonicalMessageID != "" && message.ID != event.CanonicalMessageID {
		return event
	}
	return applyToolMessageOrigin(ctx, reader, message, event)
}

// resolveSettledToolUpdate covers direct lifecycle event callers that did not
// pass through the committed delivery projector. The projector normally
// stamps the provenance before the callback runs.
func (m *Manager) resolveSettledToolUpdate(execution *AgentExecution, event agentctl.AgentEvent) agentctl.AgentEvent {
	if event.ToolOriginResolved || event.Type != streams.EventTypeToolUpdate || m.streamManager == nil {
		return event
	}
	delivery := m.streamManager.deliveryRepository()
	if delivery == nil {
		return event
	}
	return markSettledToolUpdate(context.Background(), delivery, execution, event)
}
