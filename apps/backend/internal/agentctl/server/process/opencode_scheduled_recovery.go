package process

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

const scheduledOperationPrefix = "opencode-scheduled:"

func scheduledRecoveryEventID(sessionID, automationID string, run int64) string {
	key := fmt.Sprintf("%s:%d:%s:%s:%d:turn:uncertain",
		opencodeplugin.BehaviorScheduledTurns, opencodeplugin.ScheduledTurnsVersion,
		sessionID, automationID, run)
	return fmt.Sprintf("%s:%d:%s",
		opencodeplugin.BehaviorScheduledTurns, opencodeplugin.ScheduledTurnsVersion, key)
}

func (m *Manager) deliveryJournalHandle() (*journal.Journal, bool) {
	if m == nil {
		return nil, false
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	if m.cfg == nil || m.cfg.DurableJournalPath == "" ||
		m.deliveryJournal == nil || m.deliveryJournalErr != nil {
		return nil, false
	}
	return m.deliveryJournal, true
}

// recoveredScheduledRuns reconstructs durable open runs into bounded behavior
// snapshots. The journal is the only admission evidence for binding recovery;
// no native event or unverified terminal can create recovered authority.
func (m *Manager) recoveredScheduledRuns(
	ctx context.Context, binding opencodeplugin.ScheduledTurnBinding,
) []opencodeplugin.ScheduledRecoveredRun {
	deliveryJournal, ok := m.deliveryJournalHandle()
	if !ok {
		return nil
	}
	operations, err := deliveryJournal.OpenOperations(ctx, m.DeliveryStreamID())
	if err != nil {
		return nil
	}
	var recovered []opencodeplugin.ScheduledRecoveredRun
	for _, operation := range operations {
		if len(recovered) >= opencodeplugin.MaxScheduledRecoveredRuns {
			break
		}
		if operation.NativeSessionID != "" &&
			operation.NativeSessionID != binding.NativeSessionID {
			continue
		}
		snapshot, ok := recoveredScheduledRunFromEvidence(operation)
		if !ok {
			continue
		}
		recovered = append(recovered, snapshot)
	}
	return recovered
}

func parseScheduledOperationID(operationID string) (string, int64, bool) {
	if !strings.HasPrefix(operationID, scheduledOperationPrefix) {
		return "", 0, false
	}
	rest := strings.TrimPrefix(operationID, scheduledOperationPrefix)
	separator := strings.LastIndex(rest, ":")
	if separator <= 0 || separator == len(rest)-1 {
		return "", 0, false
	}
	run, err := strconv.ParseInt(rest[separator+1:], 10, 64)
	if err != nil || run <= 0 {
		return "", 0, false
	}
	return rest[:separator], run, true
}

func recoveredScheduledRunFromEvidence(
	operation journal.OperationEvidence,
) (opencodeplugin.ScheduledRecoveredRun, bool) {
	if !operation.Started || operation.Terminal {
		return opencodeplugin.ScheduledRecoveredRun{}, false
	}
	automationID, run := operation.AutomationID, operation.Run
	if automationID == "" || run <= 0 {
		automationID, run, _ = parseScheduledOperationID(operation.OperationID)
	}
	if automationID == "" || run <= 0 {
		return opencodeplugin.ScheduledRecoveredRun{}, false
	}
	snapshot := opencodeplugin.ScheduledRecoveredRun{
		AutomationID: automationID,
		Run:          run,
		TextBytes:    operation.TextBytes,
	}
	if len(operation.TextOffsets) > 0 {
		snapshot.TextOffsets = make(map[string]int, len(operation.TextOffsets))
		for part, offset := range operation.TextOffsets {
			snapshot.TextOffsets[part] = offset
		}
	}
	snapshot.Tools = recoveredScheduledToolsFromEvidence(operation.Tools)
	if operation.Uncertain && operation.UncertainReason != "" &&
		operation.UncertainReason != scheduledLostOwnershipReason {
		snapshot.Uncertain = true
		snapshot.UncertainReason = operation.UncertainReason
	}
	return snapshot, true
}

func recoveredScheduledToolsFromEvidence(
	tools []journal.OperationToolState,
) []opencodeplugin.ScheduledRecoveredTool {
	if len(tools) == 0 {
		return nil
	}
	converted := make([]opencodeplugin.ScheduledRecoveredTool, 0, len(tools))
	for _, tool := range tools {
		item := opencodeplugin.ScheduledRecoveredTool{
			ToolCallID: tool.ToolCallID,
			Name:       tool.Name,
			Title:      tool.Title,
			Status:     tool.Status,
			Input:      append([]byte(nil), tool.Input...),
		}
		if item.Name == "" {
			item.Name = scheduledToolFallbackName
		}
		if item.Title == "" {
			item.Title = item.Name
		}
		if item.Status == "" {
			item.Status = scheduledToolStatusOpenKind
		}
		converted = append(converted, item)
	}
	sort.Slice(converted, func(i, k int) bool {
		return converted[i].ToolCallID < converted[k].ToolCallID
	})
	return converted
}

// signalRecoveredScheduledUncertainty records one deterministic uncertainty
// observation for a durable open run even when no native event arrives. The
// identity matches the plugin behavior's stable uncertainty observation so a
// config-driven plugin signal deduplicates at the journal.
func (m *Manager) signalRecoveredScheduledUncertainty(
	ctx context.Context, binding opencodeplugin.ScheduledTurnBinding,
	run opencodeplugin.ScheduledRecoveredRun,
) error {
	evidence, ok := m.scheduledRunEvidenceForIdentity(
		ctx, scheduledRunIdentity(run.AutomationID, run.Run),
	)
	if ok && (evidence.Terminal || evidence.Uncertain) {
		return nil
	}
	admission := opencodeplugin.Admission{
		EventID: scheduledRecoveryEventID(
			binding.NativeSessionID, run.AutomationID, run.Run,
		),
		BehaviorID:       opencodeplugin.BehaviorScheduledTurns,
		NativeSessionID:  binding.NativeSessionID,
		NativeGeneration: binding.NativeGeneration,
		ClaimKey:         fmt.Sprintf("%s:%d", run.AutomationID, run.Run),
		Scheduled: &opencodeplugin.ScheduledTurnPayload{
			Kind:         opencodeplugin.ScheduledTurnKindUncertain,
			AutomationID: run.AutomationID,
			Run:          run.Run,
			Reason:       scheduledLostOwnershipReason,
		},
	}
	event := buildScheduledTurnAgentEvent(admission)
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if err != nil {
		return err
	}
	m.sendUpdateBlockingRecorded(persisted)
	return nil
}

func (m *Manager) scheduledRunEvidenceForIdentity(
	ctx context.Context, operationID string,
) (journal.OperationEvidence, bool) {
	deliveryJournal, ok := m.deliveryJournalHandle()
	if !ok {
		return journal.OperationEvidence{}, false
	}
	evidence, err := deliveryJournal.OperationEvidence(
		ctx, m.DeliveryStreamID(), operationID,
	)
	if err != nil {
		return journal.OperationEvidence{}, false
	}
	return evidence, true
}

func (m *Manager) commitRecoveredScheduledUncertainty(
	ctx context.Context, admission opencodeplugin.Admission,
) (func(), error) {
	evidence, ok := m.scheduledRunEvidence(ctx, admission)
	if !ok || !evidence.Started || evidence.Terminal {
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	event := buildScheduledTurnAgentEvent(admission)
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if err != nil {
		return nil, err
	}
	return func() { m.sendUpdateBlockingRecorded(persisted) }, nil
}
