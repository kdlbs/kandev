package lifecycle

import (
	"context"
	"fmt"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

type sessionNoticeProjector interface {
	ProjectSessionNoticeEvent(context.Context, *models.AgentDeliveryEvent, *models.AgentDeliveryEffect) (models.SessionNoticeProjection, error)
}

// A provider may stop emitting its text fallback once notice support is
// advertised. Require the journal and the committed session projection.
func (m *Manager) sessionNoticeLaunchAllowed(streamID string) bool {
	if streamID == "" || m == nil || m.streamManager == nil {
		return false
	}
	_, ready := m.streamManager.deliveryRepository().(sessionNoticeProjector)
	return ready
}

func (sm *StreamManager) processSessionNotice(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	projector sessionNoticeProjector,
	prepared preparedAgentEvent,
) error {
	projection, err := projector.ProjectSessionNoticeEvent(ctx, prepared.durableEvent, prepared.deliveryEffect)
	if err != nil {
		return fmt.Errorf("project session notice: %w", err)
	}
	if projection.Changed && sm.callbacks.OnSessionNotice != nil {
		sm.callbacks.OnSessionNotice(ctx, execution, projection.Notice)
	}
	if !prepared.skipAcknowledgement {
		sm.scheduleDurableDeliveryAck(execution, client, prepared.event)
	}
	return nil
}

func (m *Manager) publishSessionNotice(ctx context.Context, execution *AgentExecution, notice models.SessionNotice) {
	if m.eventBus == nil || execution.TaskID == "" || execution.SessionID == "" {
		return
	}
	payload := map[string]any{
		"task_id": execution.TaskID, "session_id": execution.SessionID, "notice": notice,
	}
	subject := events.BuildSessionNoticeSubject(execution.SessionID)
	if err := m.eventBus.Publish(ctx, subject, bus.NewEvent(events.SessionNoticeChanged, "agent-lifecycle", payload)); err != nil {
		m.logger.Warn("failed to publish session notice", zap.String("session_id", execution.SessionID), zap.Error(err))
	}
}
