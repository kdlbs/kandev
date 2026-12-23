package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

type outcomeRecordingTurnService struct {
	TurnService
	turn             *models.Turn
	lookups          int
	gotDisposition   streams.ReplyDisposition
	gotResult        *streams.ConfigurationCommandResult
	completeTurnCall bool
}

func (s *outcomeRecordingTurnService) GetActiveTurn(context.Context, string) (*models.Turn, error) {
	s.lookups++
	if s.lookups == 1 {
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
