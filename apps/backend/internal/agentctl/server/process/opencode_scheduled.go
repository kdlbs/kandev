package process

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	scheduledLostOwnershipReason = opencodeplugin.ScheduledLostOwnershipReason
	scheduledTurnStartedKind     = "scheduled.turn.started"
	scheduledTurnCompletedKind   = "scheduled.turn.completed"
	scheduledTurnFailedKind      = "scheduled.turn.failed"
	scheduledTurnInterruptedKind = "scheduled.turn.interrupted"
	scheduledTextDeltaKind       = "scheduled.text.delta"
	scheduledStopReasonEndTurn   = "end_turn"
	scheduledToolFallbackName    = "tool"
	scheduledToolStatusOpenKind  = "open"
	scheduledToolStatusComplete  = "completed"
	scheduledToolStatusFailed    = "failed"
)

func (m *Manager) commitScheduledTurnObservation(
	ctx context.Context, admission opencodeplugin.Admission,
) (func(), error) {
	if admission.Scheduled == nil || strings.TrimSpace(admission.EventID) == "" {
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	if _, durable := m.deliveryJournalHandle(); !durable {
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	if _, found := m.deliveryEventIdentityType(ctx, admission.EventID); found {
		return m.commitReplayedScheduledTurn(ctx, admission)
	}
	if isScheduledStartPayload(admission.Scheduled.Kind) {
		if evidence, ok := m.scheduledRunEvidence(ctx, admission); ok && evidence.Terminal {
			return nil, opencodeplugin.ErrAdmissionRevoked
		}
	}
	if admission.Scheduled.Kind == opencodeplugin.ScheduledTurnKindUncertain ||
		isScheduledTerminalPayload(admission.Scheduled.Kind) {
		evidence, ok := m.scheduledRunEvidence(ctx, admission)
		if !ok || !evidence.Started || evidence.Terminal {
			return nil, opencodeplugin.ErrAdmissionRevoked
		}
	}
	if guard := m.openCodePluginScheduledAdmissionGuard(); guard != nil {
		return m.commitGuardedScheduledTurn(ctx, admission, guard)
	}
	return m.commitUnguardedScheduledTurn(ctx, admission)
}

func (m *Manager) commitReplayedScheduledTurn(
	ctx context.Context, admission opencodeplugin.Admission,
) (func(), error) {
	event := buildScheduledTurnAgentEvent(admission)
	if isScheduledStartPayload(admission.Scheduled.Kind) {
		if publish, restored := m.restoreReplayedScheduledStart(ctx, admission, event); restored {
			return publish, nil
		}
	}
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if err != nil {
		return nil, err
	}
	return func() { m.sendUpdateBlockingRecorded(persisted) }, nil
}

// restoreReplayedScheduledStart reacquires live ownership only when durable
// evidence shows the started run is still open and the guard confirms the live
// native binding with no foreground successor holding admission.
func (m *Manager) restoreReplayedScheduledStart(
	ctx context.Context, admission opencodeplugin.Admission, event adapter.AgentEvent,
) (func(), bool) {
	guard := m.openCodePluginScheduledAdmissionGuard()
	if guard == nil {
		return nil, false
	}
	evidence, ok := m.scheduledRunEvidence(ctx, admission)
	if !ok || !evidence.Started || evidence.Terminal {
		return nil, false
	}
	onCommit, onAbort, onPublished, err := guard.BeginOpenCodePluginScheduledObservation(admission)
	if err != nil {
		return nil, false
	}
	if admission.Check != nil && !admission.Check() {
		onAbort()
		return nil, false
	}
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if err != nil {
		onAbort()
		return nil, false
	}
	onCommit()
	return func() {
		m.sendUpdateBlockingRecorded(persisted)
		onPublished()
	}, true
}

func (m *Manager) commitGuardedScheduledTurn(
	ctx context.Context, admission opencodeplugin.Admission,
	guard openCodePluginScheduledAdmissionGuard,
) (func(), error) {
	admission = m.withDurableScheduledUncertainty(ctx, admission)
	event := buildScheduledTurnAgentEvent(admission)
	onCommit, onAbort, onPublished, err := guard.BeginOpenCodePluginScheduledObservation(admission)
	if err == nil {
		return m.persistGuardedScheduledTurn(ctx, event, admission, onCommit, onAbort, onPublished)
	}
	if admission.Scheduled.Kind == opencodeplugin.ScheduledTurnKindUncertain {
		return m.commitRecoveredScheduledUncertainty(ctx, admission)
	}
	if isScheduledStartPayload(admission.Scheduled.Kind) {
		return nil, err
	}
	markerPublish, recovered, recoverErr := m.recoverLostScheduledTurn(ctx, admission, guard)
	if recoverErr != nil {
		return nil, recoverErr
	}
	if !recovered {
		return nil, err
	}
	if isScheduledTerminalPayload(admission.Scheduled.Kind) && !admission.Uncertain {
		admission.Uncertain = true
		admission.UncertainReason = scheduledLostOwnershipReason
	}
	event = buildScheduledTurnAgentEvent(admission)
	onCommit, onAbort, onPublished, beginErr := guard.BeginOpenCodePluginScheduledObservation(admission)
	if beginErr != nil {
		return nil, beginErr
	}
	publish, commitErr := m.persistGuardedScheduledTurn(ctx, event, admission, onCommit, onAbort, onPublished)
	if commitErr != nil {
		return nil, commitErr
	}
	return func() {
		if markerPublish != nil {
			markerPublish()
		}
		publish()
	}, nil
}

func (m *Manager) persistGuardedScheduledTurn(
	ctx context.Context, event adapter.AgentEvent, admission opencodeplugin.Admission,
	onCommit, onAbort, onPublished func(),
) (func(), error) {
	if admission.Check != nil && !admission.Check() {
		onAbort()
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if err != nil {
		onAbort()
		return nil, err
	}
	onCommit()
	return func() {
		m.sendUpdateBlockingRecorded(persisted)
		onPublished()
	}, nil
}

func (m *Manager) commitUnguardedScheduledTurn(
	ctx context.Context, admission opencodeplugin.Admission,
) (func(), error) {
	admission = m.withDurableScheduledUncertainty(ctx, admission)
	event := buildScheduledTurnAgentEvent(admission)
	release, err := m.beginOpenCodePluginAdmission(admission)
	if err != nil {
		return nil, err
	}
	if admission.Check != nil && !admission.Check() {
		if release != nil {
			release()
		}
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if release != nil {
		release()
	}
	if err != nil {
		return nil, err
	}
	return func() { m.sendUpdateBlockingRecorded(persisted) }, nil
}

// recoverLostScheduledTurn handles a suffix after restart when the plugin did
// not replay its committed start. Durable open-run evidence plus a valid live
// binding restores ownership, records explicit uncertainty once, and lets the
// suffix commit as uncertain rather than silently dropping the terminal.
func (m *Manager) recoverLostScheduledTurn(
	ctx context.Context, admission opencodeplugin.Admission,
	guard openCodePluginScheduledAdmissionGuard,
) (func(), bool, error) {
	evidence, ok := m.scheduledRunEvidence(ctx, admission)
	if !ok || !evidence.Started || evidence.Terminal {
		return nil, false, nil
	}
	startAdmission := admission
	startPayload := *admission.Scheduled
	startPayload.Kind = scheduledTurnStartedKind
	startAdmission.Scheduled = &startPayload
	onCommit, onAbort, _, err := guard.BeginOpenCodePluginScheduledObservation(startAdmission)
	if err != nil {
		return nil, false, nil
	}
	if startAdmission.Check != nil && !startAdmission.Check() {
		onAbort()
		return nil, false, nil
	}
	onCommit()
	if evidence.Uncertain {
		return nil, true, nil
	}
	markerAdmission := scheduledLostOwnershipAdmission(admission)
	markerEvent := buildScheduledTurnAgentEvent(markerAdmission)
	markerCommit, markerAbort, markerPublished, err := guard.BeginOpenCodePluginScheduledObservation(markerAdmission)
	if err != nil {
		return nil, false, err
	}
	markerPublish, err := m.persistGuardedScheduledTurn(
		ctx, markerEvent, markerAdmission, markerCommit, markerAbort, markerPublished,
	)
	if err != nil {
		return nil, false, err
	}
	return markerPublish, true, nil
}

func scheduledLostOwnershipAdmission(admission opencodeplugin.Admission) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID: scheduledRecoveryEventID(
			admission.NativeSessionID,
			admission.Scheduled.AutomationID, admission.Scheduled.Run,
		),
		BehaviorID:       admission.BehaviorID,
		NativeSessionID:  admission.NativeSessionID,
		NativeGeneration: admission.NativeGeneration,
		ClaimKey:         admission.ClaimKey,
		Scheduled: &opencodeplugin.ScheduledTurnPayload{
			Kind:         opencodeplugin.ScheduledTurnKindUncertain,
			AutomationID: admission.Scheduled.AutomationID,
			Run:          admission.Scheduled.Run,
			Reason:       scheduledLostOwnershipReason,
		},
	}
}

func (m *Manager) withDurableScheduledUncertainty(
	ctx context.Context, admission opencodeplugin.Admission,
) opencodeplugin.Admission {
	if admission.Scheduled == nil || admission.Uncertain ||
		!isScheduledTerminalPayload(admission.Scheduled.Kind) {
		return admission
	}
	evidence, ok := m.scheduledRunEvidence(ctx, admission)
	if !ok || !evidence.Uncertain {
		return admission
	}
	admission.Uncertain = true
	admission.UncertainReason = evidence.UncertainReason
	if admission.UncertainReason == "" {
		admission.UncertainReason = scheduledLostOwnershipReason
	}
	return admission
}

func (m *Manager) scheduledRunEvidence(
	ctx context.Context, admission opencodeplugin.Admission,
) (journal.OperationEvidence, bool) {
	if admission.Scheduled == nil {
		return journal.OperationEvidence{}, false
	}
	m.deliveryJournalMu.RLock()
	deliveryJournal := m.deliveryJournal
	configured := m.cfg != nil && m.cfg.DurableJournalPath != ""
	journalErr := m.deliveryJournalErr
	m.deliveryJournalMu.RUnlock()
	if !configured || deliveryJournal == nil || journalErr != nil {
		return journal.OperationEvidence{}, false
	}
	evidence, err := deliveryJournal.OperationEvidence(
		ctx, m.DeliveryStreamID(),
		scheduledRunIdentity(admission.Scheduled.AutomationID, admission.Scheduled.Run),
	)
	if err != nil {
		return journal.OperationEvidence{}, false
	}
	return evidence, true
}

func isScheduledStartPayload(kind string) bool {
	return kind == scheduledTurnStartedKind
}

func isScheduledTerminalPayload(kind string) bool {
	switch kind {
	case scheduledTurnCompletedKind, scheduledTurnFailedKind, scheduledTurnInterruptedKind:
		return true
	default:
		return false
	}
}

func (m *Manager) deliveryEventIdentityType(ctx context.Context, identity string) (string, bool) {
	if m == nil || identity == "" {
		return "", false
	}
	m.deliveryJournalMu.RLock()
	deliveryJournal := m.deliveryJournal
	configured := m.cfg != nil && m.cfg.DurableJournalPath != ""
	journalErr := m.deliveryJournalErr
	m.deliveryJournalMu.RUnlock()
	if !configured || deliveryJournal == nil || journalErr != nil {
		return "", false
	}
	eventType, found, err := deliveryJournal.EventIdentityType(ctx, identity)
	if err != nil {
		return "", false
	}
	return eventType, found
}

func buildScheduledTurnAgentEvent(admission opencodeplugin.Admission) adapter.AgentEvent {
	payload := admission.Scheduled
	event := adapter.AgentEvent{
		SessionID:        admission.NativeSessionID,
		DeliveryEventID:  admission.EventID,
		OperationID:      scheduledRunIdentity(payload.AutomationID, payload.Run),
		PromptGeneration: 0,
		Data:             scheduledTurnEventData(payload, admission),
	}
	switch payload.Kind {
	case scheduledTurnStartedKind:
		event.Type = streams.EventTypeTurnStarted
	case opencodeplugin.ScheduledTurnKindUncertain:
		event.Type = streams.EventTypeScheduledTurnUncertain
	case scheduledTextDeltaKind:
		event.Type = streams.EventTypeMessageChunk
		event.Text = payload.Delta
		event.ProtocolMessageID = payload.AssistantMessageID
	case "scheduled.tool.started":
		event.Type = streams.EventTypeToolCall
		event.ToolCallID = payload.ToolCallID
		event.ToolName = payload.ToolName
		event.ToolTitle = scheduledToolTitle(payload)
		event.ToolStatus = "running"
		event.NormalizedPayload = scheduledToolNormalizedPayload(payload, "")
	case "scheduled.tool.completed", "scheduled.tool.failed":
		event.Type = streams.EventTypeToolUpdate
		event.ToolCallID = payload.ToolCallID
		event.ToolName = payload.ToolName
		event.ToolTitle = scheduledToolTitle(payload)
		event.ToolStatus = payload.Status
		output := payload.Output
		if output == "" {
			output = payload.Error
		}
		event.NormalizedPayload = scheduledToolNormalizedPayload(payload, output)
	case scheduledTurnCompletedKind, scheduledTurnFailedKind, scheduledTurnInterruptedKind:
		event.Type = streams.EventTypeComplete
	}
	return event
}

func scheduledRunIdentity(automationID string, run int64) string {
	return fmt.Sprintf("opencode-scheduled:%s:%d", automationID, run)
}

func scheduledTurnEventData(
	payload *opencodeplugin.ScheduledTurnPayload, admission opencodeplugin.Admission,
) map[string]any {
	data := map[string]any{
		streams.AgentEventDataSynthetic:       true,
		streams.AgentEventDataSyntheticReason: streams.SyntheticReasonOpencodeScheduledTurn,
		streams.AgentEventDataScheduledTurn:   true,
		"automation_id":                       payload.AutomationID,
		"automation_run":                      payload.Run,
	}
	switch payload.Kind {
	case scheduledTurnStartedKind:
		data["inbox_id"] = payload.InboxID
	case opencodeplugin.ScheduledTurnKindUncertain:
		data[streams.AgentEventDataScheduledTurnUncertain] = true
		data[streams.AgentEventDataScheduledTurnReason] = payload.Reason
		data["reason"] = payload.Reason
	case scheduledTextDeltaKind:
		data["assistant_message_id"] = payload.AssistantMessageID
		data["assistant_ordinal"] = payload.Ordinal
		data["text_offset"] = payload.Offset
	case scheduledTurnCompletedKind, scheduledTurnFailedKind, scheduledTurnInterruptedKind:
		stopReason := payload.StopReason
		if stopReason == "" {
			stopReason = scheduledStopReasonEndTurn
		}
		data["stop_reason"] = stopReason
		if payload.Error != "" {
			data["error"] = payload.Error
		}
		if payload.Reason != "" {
			data["reason"] = payload.Reason
		}
		if admission.Uncertain {
			data[streams.AgentEventDataScheduledTurnUncertain] = true
			if admission.UncertainReason != "" {
				data[streams.AgentEventDataScheduledTurnUncertainReason] = admission.UncertainReason
			}
		}
	}
	return data
}

func scheduledToolTitle(payload *opencodeplugin.ScheduledTurnPayload) string {
	if payload.ToolTitle != "" {
		return payload.ToolTitle
	}
	if payload.ToolName != "" {
		return payload.ToolName
	}
	return scheduledToolFallbackName
}

func scheduledToolNormalizedPayload(
	payload *opencodeplugin.ScheduledTurnPayload, output string,
) *streams.NormalizedPayload {
	input := decodeScheduledToolInput(payload.Input)
	normalized := streams.NewGeneric(payload.ToolName, input)
	if generic := normalized.Generic(); generic != nil {
		if output != "" {
			generic.Output = output
		}
		if payload.ToolName == "" {
			generic.Name = scheduledToolFallbackName
		}
	}
	return normalized
}

func decodeScheduledToolInput(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	return value
}
