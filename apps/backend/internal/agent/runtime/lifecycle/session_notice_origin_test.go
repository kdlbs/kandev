package lifecycle

import (
	"encoding/json"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestStartupModelNoticeOriginBindsOnlyTheCurrentWindow(t *testing.T) {
	execution := &AgentExecution{
		ID: "execution-1", SessionID: "session-1", ResumeAttemptID: "attempt-1",
	}
	first := execution.beginStartupModelNoticeWindow("model-a")
	second := execution.beginStartupModelNoticeWindow("model-b")

	execution.acceptStartupModelNoticeOrigin(first, "attachment-old")
	execution.startupNoticeMu.Lock()
	require.Empty(t, execution.startupNotice.attachmentAttemptID, "a stale token must not bind")
	require.Contains(t, execution.startupNoticeRetiredOrigins, "attachment-old")
	execution.startupNoticeMu.Unlock()

	execution.acceptStartupModelNoticeOrigin(second, "attachment-2")
	execution.startupNoticeMu.Lock()
	require.Equal(t, "attachment-2", execution.startupNotice.attachmentAttemptID)
	execution.startupNoticeMu.Unlock()

	third := execution.beginStartupModelNoticeWindow("model-c")
	execution.startupNoticeMu.Lock()
	require.Contains(t, execution.startupNoticeRetiredOrigins, "attachment-2",
		"a replaced accepted operation is retired")
	execution.startupNoticeMu.Unlock()
	execution.acceptStartupModelNoticeOrigin(third, "attachment-3")
	execution.startupNoticeMu.Lock()
	require.Equal(t, "attachment-3", execution.startupNotice.attachmentAttemptID)
	execution.startupNoticeMu.Unlock()

	execution.beginStartupModelNoticeWindow("model-d")
	execution.startupNoticeMu.Lock()
	require.Contains(t, execution.startupNoticeRetiredOrigins, "attachment-3")
	execution.startupNoticeMu.Unlock()
}

// @covers AC-AGENTS-ACP-SESSION-EVENTS-003.12
func TestStartupModelNoticeOriginSurvivesDurablePayload(t *testing.T) {
	execution := &AgentExecution{
		ID: "execution-1", TaskID: "task-1", SessionID: "session-1",
		DeliveryMode: DurableDeliveryV1, DeliveryStreamID: "stream-1",
	}
	event := agentctl.AgentEvent{
		Type: streams.EventTypeSessionNotice, SessionID: "session-1",
		OperationID: "attachment-7", DeliveryStreamID: "stream-1", DeliverySequence: 4,
		SessionNotice: &streams.SessionNotice{
			AgentType: "codex-acp", Severity: streams.SessionNoticeWarning,
			Title: codexStartupWarningTitle("model-a", "model-b"),
			StartupModel: &streams.SessionNoticeStartupModel{
				RecordedModel: "model-a", StartingModel: "model-b",
			},
		},
	}
	durable := durableAgentEvent(execution, event)
	require.NotNil(t, durable)

	var decoded agentctl.AgentEvent
	require.NoError(t, json.Unmarshal(durable.Payload, &decoded))
	require.Equal(t, "attachment-7", decoded.OperationID)
	require.Equal(t, streams.SessionNoticeStartupModel{
		RecordedModel: "model-a", StartingModel: "model-b",
	}, *decoded.SessionNotice.StartupModel)
}
