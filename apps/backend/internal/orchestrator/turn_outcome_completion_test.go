package orchestrator

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

type outcomeRecordingTurnService struct {
	TurnService
	turn    *models.Turn
	lookups int
	// openLookups is how many lookups still see the turn open; zero means one.
	openLookups      int
	gotDisposition   streams.ReplyDisposition
	gotResult        *streams.ConfigurationCommandResult
	completeTurnCall bool
}

func (s *outcomeRecordingTurnService) GetActiveTurn(context.Context, string) (*models.Turn, error) {
	s.lookups++
	if s.lookups <= max(1, s.openLookups) {
		return s.turn, nil
	}
	return nil, nil
}

func (s *outcomeRecordingTurnService) CompleteTurnWithOutcome(
	_ context.Context,
	_ string,
	result *streams.ConfigurationCommandResult,
	disposition streams.ReplyDisposition,
) error {
	s.gotResult = result
	s.gotDisposition = disposition
	return nil
}

func (s *outcomeRecordingTurnService) CompleteTurn(context.Context, string) error {
	s.completeTurnCall = true
	return nil
}

func TestCompleteExpectedTurnCarriesReplyDisposition(t *testing.T) {
	fake := &outcomeRecordingTurnService{turn: &models.Turn{ID: "turn-1"}}
	service := &Service{turnService: fake}
	result := &streams.ConfigurationCommandResult{
		Status: "applied", ConfigID: "model", Requested: "Mock Smart", Effective: "Mock Smart", Confirmed: true,
	}
	ctx := withConfigurationCommandResult(context.Background(), result)
	ctx = withReplyDisposition(ctx, streams.ReplyDispositionContentFiltered)

	if err := service.completeExpectedTurn(ctx, "session-1", "turn-1"); err != nil {
		t.Fatalf("completeExpectedTurn: %v", err)
	}
	if fake.completeTurnCall {
		t.Fatal("outcome-capable turn service fell back to the message-only completion path")
	}
	if fake.gotDisposition != streams.ReplyDispositionContentFiltered {
		t.Fatalf("disposition = %q, want content_filtered", fake.gotDisposition)
	}
	if fake.gotResult != result {
		t.Fatalf("configuration result = %#v, want the live receipt", fake.gotResult)
	}
}

func TestCompleteTurnIfCurrentExcludesReplyOutcome(t *testing.T) {
	fake := &outcomeRecordingTurnService{turn: &models.Turn{ID: "turn-rollback"}}
	service := &Service{turnService: fake}
	service.completeTurnIfCurrent(context.Background(), "session-1", "turn-rollback")
	if fake.completeTurnCall {
		t.Fatal("rollback cleanup fell back to the message-only completion path")
	}
	if fake.gotDisposition != streams.ReplyDispositionExcluded {
		t.Fatalf("disposition = %q, want excluded", fake.gotDisposition)
	}
}

func TestStreamCompletionKeepsReplyOutcomeWithEventTime(t *testing.T) {
	fake := &outcomeRecordingTurnService{turn: &models.Turn{ID: "turn-1"}, openLookups: 2}
	service := &Service{turnService: fake, logger: testLogger()}

	service.completeTurnForStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: "task-1", SessionID: "session-1",
		Data: &lifecycle.AgentStreamEventData{
			TurnID: "turn-1", EventTime: time.Now().Add(-time.Hour),
			ReplyDisposition: streams.ReplyDispositionContentFiltered,
		},
	}, "turn-1")

	require.Equal(t, streams.ReplyDispositionContentFiltered, fake.gotDisposition)
}

func TestPermissionRequestKeepsItsProductionTime(t *testing.T) {
	producedAt := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	wire, err := json.Marshal(lifecycle.PermissionRequestEventPayload{EventTime: producedAt})
	require.NoError(t, err)

	var data watcher.PermissionRequestData
	require.NoError(t, json.Unmarshal(wire, &data))

	require.True(t, data.EventTime.Equal(producedAt), "event_time = %v", data.EventTime)
}
