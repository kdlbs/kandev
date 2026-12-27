package lifecycle

import (
	"context"
	"encoding/json"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-ACP-SESSION-EVENTS-003.11 AC-AGENTS-ACP-SESSION-EVENTS-003.12
func TestChildStartupModelNoticeDoesNotBorrowRootSettlement(t *testing.T) {
	const recordedModel = "gpt-6.3-astra"
	const startingModel = "gpt-6.1-sol"
	const rootOperationID = "attachment-resume"

	cases := []struct {
		name              string
		settleBeforeChild bool
		closeBeforeChild  bool
		replayChild       bool
	}{
		{name: "before root settlement"},
		{name: "after root settlement before close", settleBeforeChild: true},
		{name: "after root close", settleBeforeChild: true, closeBeforeChild: true},
		{name: "replay after root settlement", settleBeforeChild: true, replayChild: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			execution, manager, repo, published, token := newStartupNoticeHarness(t, recordedModel)
			execution.acceptStartupModelNoticeOrigin(token, rootOperationID)

			root := startupNoticePrepared(t, recordedModel)
			root.event.OperationID = rootOperationID
			root.durableEvent.StreamID = "root-stream"
			require.NoError(t, manager.streamManager.processSessionNotice(
				context.Background(), execution, nil, repo, root,
			))
			require.Equal(t, []models.SessionNoticeVisibilityDecision{{
				Pending: true, Token: token, AttemptKey: "attempt-1", RecordedModel: recordedModel,
			}}, repo.decisions)

			if testCase.settleBeforeChild {
				manager.settleStartupModelNotices(
					context.Background(), execution, token, startupProof(recordedModel),
				)
			}
			if testCase.closeBeforeChild {
				manager.closeStartupModelNotices(context.Background(), execution, token)
			}

			child := childStartupNoticePrepared(t, recordedModel, startingModel, testCase.replayChild)
			require.NotEmpty(t, child.event.ParentToolCallID)
			require.Empty(t, child.event.OperationID)
			require.NoError(t, manager.streamManager.processSessionNotice(
				context.Background(), execution, nil, repo, child,
			))
			require.Len(t, published.snapshot(), 1, "the child warning keeps ordinary delivery")
			require.Len(t, repo.ordinaryEvents, 1, "the child event takes the ordinary projector")
			var durableChild agentctl.AgentEvent
			require.NoError(t, json.Unmarshal(repo.ordinaryEvents[0].Payload, &durableChild))
			require.Equal(t, child.event.ParentToolCallID, durableChild.ParentToolCallID)
			require.Empty(t, durableChild.OperationID)
			require.Equal(t, &streams.SessionNoticeStartupModel{
				RecordedModel: recordedModel, StartingModel: startingModel,
			}, durableChild.SessionNotice.StartupModel)
			require.Len(t, repo.decisions, 1, "the child must not join root settlement")

			if !testCase.settleBeforeChild {
				manager.settleStartupModelNotices(
					context.Background(), execution, token, startupProof(recordedModel),
				)
			}
			if !testCase.closeBeforeChild {
				manager.closeStartupModelNotices(context.Background(), execution, token)
			}
			require.Equal(t, []startupNoticeResolution{{
				sessionID: "session-1", attemptKey: "attempt-1",
				requestedModel: recordedModel, confirmedModel: recordedModel,
			}}, repo.resolved)
			require.Len(t, published.snapshot(), 1, "root confirmation hides only its root warning")
		})
	}
}

func childStartupNoticePrepared(
	t *testing.T,
	recordedModel string,
	startingModel string,
	recovered bool,
) preparedAgentEvent {
	t.Helper()
	event := agentctl.AgentEvent{
		Type:             streams.EventTypeSessionNotice,
		SessionID:        "native-session",
		ParentToolCallID: `"native-session":child-launch`,
		SessionNotice: &streams.SessionNotice{
			AgentType: "codex-acp", Severity: streams.SessionNoticeWarning,
			Title: codexStartupWarningTitle(recordedModel, startingModel),
			StartupModel: &streams.SessionNoticeStartupModel{
				RecordedModel: recordedModel, StartingModel: startingModel,
			},
		},
		Recovered: recovered,
	}
	if recovered {
		event.AttemptID = "attempt-1"
	}
	payload, err := json.Marshal(event)
	require.NoError(t, err)
	return preparedAgentEvent{
		event: event,
		durableEvent: &models.AgentDeliveryEvent{
			SessionID: "session-1", StreamID: "child-stream", Sequence: 2,
			EventType: streams.EventTypeSessionNotice, Payload: payload,
		},
		skipAcknowledgement: true,
	}
}
