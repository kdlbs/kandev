package process

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// resolveCancelledPromptEnd handles an agent that ends a prompt after its
// cancelled outcome was stored. The journal keeps one terminal per submission, so
// the event becomes an unattributed end that closes only a turn which late output
// reopened. It reports true when a newer submission is active, and the caller must
// then drop the event. Every other terminal is returned unchanged.
func (m *Manager) resolveCancelledPromptEnd(
	ctx context.Context, store *journal.Journal, update adapter.AgentEvent,
) (_ adapter.AgentEvent, drop bool) {
	submissionID := update.DeliverySubmissionID
	if submissionID == "" || !isTerminalDeliveryEvent(update) {
		return update, false
	}
	submission, err := store.GetSubmission(ctx, submissionID)
	if err != nil || submission.State != journal.SubmissionCancelled || !submission.TerminalEventRetained {
		return update, false
	}
	fields := []zap.Field{
		zap.String("submission_id", submissionID),
		zap.String("event_type", update.Type),
		zap.String("event_error", update.Error),
	}
	if m.newerDeliverySubmissionActive(submissionID) {
		m.logger.Info("dropped the late end of a cancelled prompt while a newer prompt is active", fields...)
		return adapter.AgentEvent{}, true
	}
	m.logger.Info("recording the late end of a cancelled prompt", fields...)
	return adapter.AgentEvent{
		Type:      adapter.EventTypeComplete,
		SessionID: update.SessionID,
		Data: map[string]any{
			"stop_reason":                         stopReasonCancelled,
			streams.AgentEventDataSynthetic:       true,
			streams.AgentEventDataSyntheticReason: streams.SyntheticReasonCancelledPromptEnd,
		},
	}, false
}

// newerDeliverySubmissionActive reports whether a submission other than id is
// dispatching or still owns the current prompt generation. Some adapters return
// from dispatch before their turn ends.
func (m *Manager) newerDeliverySubmissionActive(id string) bool {
	if active := m.activeDeliverySubmissionID(); active != "" && active != id {
		return true
	}
	m.deliveryPromptMu.Lock()
	defer m.deliveryPromptMu.Unlock()
	for _, current := range m.deliveryPromptByGeneration {
		if current != id {
			return true
		}
	}
	return false
}
