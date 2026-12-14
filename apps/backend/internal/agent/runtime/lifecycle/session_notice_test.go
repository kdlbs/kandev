package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

type noticeDeliveryRepository struct {
	recordingAgentDeliveryRepository
	projection models.SessionNoticeProjection
	err        error
}

func (r *noticeDeliveryRepository) ProjectSessionNoticeEvent(
	_ context.Context, event *models.AgentDeliveryEvent, _ *models.AgentDeliveryEffect,
) (models.SessionNoticeProjection, error) {
	r.projected = append(r.projected, event)
	return r.projection, r.err
}

func TestSessionNoticePublishesCommittedRecoveryProjection(t *testing.T) {
	execution := &AgentExecution{ID: "execution-1", TaskID: "task-1", SessionID: "session-1"}
	execution.setPromptTurnID("turn-active")
	var published []models.SessionNotice
	manager := NewStreamManager(newTestLogger(), StreamCallbacks{
		OnAgentEvent: func(*AgentExecution, agentctl.AgentEvent) {
			t.Fatal("session notice reached a lifecycle callback")
		},
		OnSessionNotice: func(_ context.Context, owner *AgentExecution, notice models.SessionNotice) {
			require.Same(t, execution, owner)
			published = append(published, notice)
		},
	}, nil, nil)
	t.Cleanup(manager.Wait)
	event := agentctl.AgentEvent{
		Type: streams.EventTypeSessionNotice, DeliveryStreamID: "stream-1", DeliverySequence: 4,
		DeliverySubmissionID: "submission-1", SessionNotice: &streams.SessionNotice{
			AgentType: "claude-acp", Severity: streams.SessionNoticeWarning, Title: "Model fallback",
		},
	}
	prepared := preparedAgentEvent{event: event, durableEvent: durableAgentEvent(execution, event),
		skipCallback: true, skipAcknowledgement: true}
	require.Empty(t, prepared.durableEvent.SubmissionID)
	var payload agentctl.AgentEvent
	require.NoError(t, json.Unmarshal(prepared.durableEvent.Payload, &payload))
	require.Empty(t, payload.TurnID)
	require.Empty(t, payload.CanonicalMessageID)

	repository := &noticeDeliveryRepository{err: errors.New("projection rolled back")}
	manager.setAgentDeliveryRepository(repository)
	owner := &Manager{streamManager: manager}
	require.False(t, owner.sessionNoticeLaunchAllowed(""))
	require.True(t, owner.sessionNoticeLaunchAllowed("stream-1"))
	require.Error(t, manager.processPreparedAgentEvent(context.Background(), execution, nil, repository, prepared, 0))
	require.Empty(t, published)

	repository.err = nil
	repository.projection = models.SessionNoticeProjection{
		Changed: true, Notice: models.SessionNotice{Key: "receipt:stream-1:4", SessionNotice: *event.SessionNotice},
	}
	require.NoError(t, manager.processPreparedAgentEvent(context.Background(), execution, nil, repository, prepared, 0))
	repository.projection.Changed = false
	require.NoError(t, manager.processPreparedAgentEvent(context.Background(), execution, nil, repository, prepared, 0))
	require.Equal(t, []models.SessionNotice{repository.projection.Notice}, published)
}
