package lifecycle

import (
	"strconv"
	"strings"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
)

const scheduledOperationPrefix = "opencode-scheduled:"

// restoreRecoveredScheduledTurn rebuilds scheduled ownership from authenticated
// durable operation evidence before the recovered stream is replayed. It never
// takes ownership from an active foreground prompt or reopens a terminal that
// the backend already projected.
func (m *Manager) restoreRecoveredScheduledTurn(
	execution *AgentExecution, status *agentctl.DeliveryStatus,
) {
	if execution == nil || status == nil || len(status.ScheduledOperations) == 0 {
		return
	}
	candidate, ok := recoveredScheduledOperation(execution, status.ScheduledOperations)
	if !ok {
		return
	}
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	if execution.scheduledTurnID != "" {
		return
	}
	if m.scheduledForegroundPromptActiveLocked(execution) ||
		execution.deliverySubmissionIDSnapshot() != "" {
		if m.logger != nil {
			m.logger.Debug("preserving foreground prompt over recovered scheduled turn",
				zap.String("execution_id", execution.ID),
				zap.String("scheduled_turn_id", candidate.OperationID))
		}
		return
	}
	execution.scheduledTurnID = candidate.OperationID
	execution.scheduledTurnUncertain = candidate.Uncertain
	execution.scheduledTurnReason = candidate.UncertainReason
	execution.scheduledTurnRelease = newScheduledTurnRelease()
	execution.scheduledTurnPublishing = false
}

func recoveredScheduledOperation(
	execution *AgentExecution, operations []journal.ScheduledOperationSummary,
) (journal.ScheduledOperationSummary, bool) {
	var selected journal.ScheduledOperationSummary
	found := false
	nativeSession := execution.ACPSessionID()
	for _, operation := range operations {
		if !operation.Started || !validScheduledOperationID(operation.OperationID) {
			continue
		}
		if operation.NativeSessionID != "" && nativeSession != "" &&
			operation.NativeSessionID != nativeSession {
			continue
		}
		if operation.Terminal &&
			(operation.LastSequence == 0 || operation.LastSequence <= execution.DeliveryReplayCursor) {
			continue
		}
		if found {
			return journal.ScheduledOperationSummary{}, false
		}
		selected = operation
		found = true
	}
	return selected, found
}

func validScheduledOperationID(operationID string) bool {
	rest, ok := strings.CutPrefix(operationID, scheduledOperationPrefix)
	if !ok || rest == "" {
		return false
	}
	separator := strings.LastIndex(rest, ":")
	if separator <= 0 || separator == len(rest)-1 {
		return false
	}
	run, err := strconv.ParseInt(rest[separator+1:], 10, 64)
	return err == nil && run > 0
}
