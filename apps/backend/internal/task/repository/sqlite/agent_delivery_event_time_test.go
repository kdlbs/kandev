package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestCanonicalProjectionUsesEventTime(t *testing.T) {
	for _, database := range []string{"sqlite", "postgres"} {
		t.Run(database, func(t *testing.T) {
			repo := canonicalReceiptRepo(t, database)
			testCanonicalProjectionUsesEventTime(t, repo)
		})
	}
}

func testCanonicalProjectionUsesEventTime(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	const sessionID = "event-time-session"
	seedAgentDeliveryTestSession(t, repo, sessionID, "event-time-incarnation")
	now := time.Date(2026, 12, 31, 12, 0, 0, 123456000, time.UTC)
	repo.clockNow = func() time.Time { return now }
	textAt := now.Add(-3 * time.Hour)
	thinkingAt := now.Add(-2 * time.Hour)
	shellAt := now.Add(-time.Hour)
	richAt := now.Add(-45 * time.Minute)

	msgID := func(value string) (string, string) { return value, value }
	textBase, textID := msgID("event-time-text")
	thinkingBase, thinkingID := msgID("event-time-thinking")
	shellNormalized := streams.NewShellExec("echo hi", "/tmp", "", 0, false)
	richID := "rich-output-event-time"
	events := []*models.AgentDeliveryEvent{
		eventTimeDeliveryEvent(t, sessionID, 1, streams.EventTypeMessageChunk, textAt, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "delayed",
			CanonicalMessageBaseID: textBase, CanonicalMessageID: textID,
		}),
		eventTimeDeliveryEvent(t, sessionID, 2, streams.EventTypeReasoning, thinkingAt, streams.AgentEvent{
			Type: streams.EventTypeReasoning, ReasoningText: "thinking",
			CanonicalMessageBaseID: thinkingBase, CanonicalMessageID: thinkingID,
		}),
		eventTimeDeliveryEvent(t, sessionID, 3, streams.EventTypeToolCall, shellAt, streams.AgentEvent{
			Type: streams.EventTypeToolCall, ToolCallID: "shell-tool", ToolTitle: "echo hi", ToolStatus: "running",
			NormalizedPayload: shellNormalized,
		}),
		eventTimeDeliveryEvent(t, sessionID, 4, streams.EventTypeMessageChunk, richAt, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "Rich output",
			ProtocolMessageID: richID, CanonicalMessageBaseID: richID, CanonicalMessageID: richID,
			RichOutput: &streams.RichOutput{Input: map[string]any{
				"version": 2, "catalog_version": 1, "spec": map[string]any{"root": "preview"},
			}},
		}),
	}
	for _, event := range events {
		inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, event.Sequence)
		require.NoError(t, err)
		require.True(t, inserted)
	}
	results, err := repo.ProjectCanonicalAgentDeliveryEvents(
		ctx, events, make([]*models.AgentDeliveryEffect, len(events)),
	)
	require.NoError(t, err)
	require.Len(t, results, len(events))

	textMessage, err := repo.GetMessage(ctx, textID)
	require.NoError(t, err)
	assertTimeEqual(t, "text created_at", textMessage.CreatedAt, textAt)
	assertTimeEqual(t, "text updated_at", textMessage.UpdatedAt, now)

	thinkingMessage, err := repo.GetMessage(ctx, thinkingID)
	require.NoError(t, err)
	assertTimeEqual(t, "thinking created_at", thinkingMessage.CreatedAt, thinkingAt)
	assertTimeEqual(t, "thinking updated_at", thinkingMessage.UpdatedAt, now)

	shellMessage, err := repo.GetMessageByToolCallID(ctx, sessionID, "shell-tool")
	require.NoError(t, err)
	assertTimeEqual(t, "shell created_at", shellMessage.CreatedAt, shellAt)
	assertTimeEqual(t, "shell updated_at", shellMessage.UpdatedAt, now)

	richMessage, err := repo.GetMessage(ctx, richID)
	require.NoError(t, err)
	assertTimeEqual(t, "rich output created_at", richMessage.CreatedAt, richAt)
	assertTimeEqual(t, "rich output updated_at", richMessage.UpdatedAt, now)

	turns, err := repo.ListTurnsBySession(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, turns, 1)
	turn := turns[0]
	assertTimeEqual(t, "turn started_at", turn.StartedAt, textAt)
	assertTimeEqual(t, "turn created_at", turn.CreatedAt, textAt)
	assertTimeEqual(t, "turn updated_at", turn.UpdatedAt, now)

	completedAt := now.Add(-30 * time.Minute)
	_, err = repo.CompleteTurnWithConversationReceipt(
		models.WithDeliveryEventTime(ctx, completedAt), turn.ID,
	)
	require.NoError(t, err)
	completed, err := repo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.NotNil(t, completed.CompletedAt)
	assertTimeEqual(t, "turn completed_at", *completed.CompletedAt, completedAt)
	assertTimeEqual(t, "turn started_at after completion", completed.StartedAt, textAt)
	assertTimeEqual(t, "turn updated_at after completion", completed.UpdatedAt, now)

	clampTurn := &models.Turn{
		ID: "event-time-clamp-turn", TaskSessionID: sessionID,
		TaskID:    "delivery-fixture-task-" + sessionID,
		StartedAt: now.Add(-10 * time.Minute), CreatedAt: now.Add(-10 * time.Minute),
	}
	require.NoError(t, repo.CreateTurn(ctx, clampTurn))
	_, err = repo.CompleteTurnWithOutcome(
		models.WithDeliveryEventTime(ctx, now.Add(-time.Hour)),
		clampTurn.ID,
		models.TurnCompletionRequest{},
	)
	require.NoError(t, err)
	clamped, err := repo.GetTurn(ctx, clampTurn.ID)
	require.NoError(t, err)
	require.NotNil(t, clamped.CompletedAt)
	assertTimeEqual(t, "clamped completed_at", *clamped.CompletedAt, clampTurn.StartedAt)
	assertTimeEqual(t, "clamped updated_at", clamped.UpdatedAt, now)
}

func eventTimeDeliveryEvent(
	t *testing.T,
	sessionID string,
	sequence int64,
	eventType string,
	eventTime time.Time,
	agentEvent streams.AgentEvent,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(agentEvent)
	require.NoError(t, err)
	return &models.AgentDeliveryEvent{
		SessionID: sessionID, IncarnationID: "event-time-incarnation", HarnessGeneration: 1,
		StreamID: "event-time-stream", Sequence: sequence, EventType: eventType,
		Payload: payload, ReceivedAt: eventTime, EventTime: eventTime,
	}
}
