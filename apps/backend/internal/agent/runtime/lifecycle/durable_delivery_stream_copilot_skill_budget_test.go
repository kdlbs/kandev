package lifecycle

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

type skillBudgetProjectionDeliveryRepository struct {
	recordingAgentDeliveryRepository
	projection models.CopilotSkillBudgetWarningProjection
	calls      int
}

func (r *skillBudgetProjectionDeliveryRepository) ProjectCopilotSkillBudgetWarningEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ *models.AgentDeliveryEffect,
) (models.CopilotSkillBudgetWarningProjection, error) {
	r.calls++
	r.projected = append(r.projected, event)
	return r.projection, nil
}

func TestDurableCopilotSkillBudgetWarningStaysSessionScoped(t *testing.T) {
	execution := &AgentExecution{ID: "execution-1", SessionID: "session-1"}
	execution.setPromptTurnID("turn-active")
	event := agentctl.AgentEvent{
		Type:                 streams.EventTypeCopilotSkillBudgetWarning,
		PromptGeneration:     7,
		DeliverySubmissionID: "prompt-submission",
		DeliveryStreamID:     "stream-1",
		DeliverySequence:     1,
		Data: map[string]any{
			streams.AgentEventDataCopilotSkillBudgetWarningText: "4 of 4 skills exceeded the budget.",
		},
	}
	durable := durableAgentEvent(execution, event)
	var payload streams.AgentEvent
	if err := json.Unmarshal(durable.Payload, &payload); err != nil {
		t.Fatalf("decode durable warning payload: %v", err)
	}
	if payload.TurnID != "" || payload.CanonicalMessageID != "" || payload.CanonicalMessageBaseID != "" {
		t.Fatalf("durable warning inherited turn identity: %+v", payload)
	}
	if payload.DeliverySubmissionID != "" || durable.SubmissionID != "" {
		t.Fatalf("durable warning submission = %q, want empty", durable.SubmissionID)
	}
}

func TestCopilotSkillBudgetWarningCarriesCommittedProjection(t *testing.T) {
	at := time.Date(2026, 12, 9, 10, 0, 5, 0, time.UTC)
	repository := &skillBudgetProjectionDeliveryRepository{
		projection: models.CopilotSkillBudgetWarningProjection{
			Changed: true, CommittedAt: at,
			Text: "4 of 4 skills exceeded the 100-character budget.", Revision: 0,
		},
	}
	var published []agentctl.AgentEvent
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{
		OnAgentEvent: func(_ *AgentExecution, event agentctl.AgentEvent) {
			published = append(published, event)
		},
	}, nil, nil)
	execution := &AgentExecution{ID: "execution-1", SessionID: "session-1"}
	warning := func(sequence uint64) agentctl.AgentEvent {
		return agentctl.AgentEvent{
			Type:                 streams.EventTypeCopilotSkillBudgetWarning,
			PromptGeneration:     7,
			DeliverySubmissionID: "prompt-submission",
			DeliveryStreamID:     "stream-1",
			DeliverySequence:     sequence,
			Data: map[string]any{
				streams.AgentEventDataCopilotSkillBudgetWarningText: "4 of 4 skills exceeded the 100-character budget.",
			},
		}
	}
	for _, sequence := range []uint64{1, 2} {
		event := warning(sequence)
		if sequence == 2 {
			repository.projection = models.CopilotSkillBudgetWarningProjection{
				CommittedAt: at, Text: "4 of 4 skills exceeded the 100-character budget.",
			}
		}
		if err := sm.processPreparedAgentEvent(context.Background(), execution, nil, repository,
			preparedAgentEvent{
				event:               event,
				durableEvent:        durableAgentEvent(execution, event),
				skipAcknowledgement: true,
			}, 0); err != nil {
			t.Fatalf("process warning sequence %d: %v", sequence, err)
		}
	}
	if repository.calls != 2 || len(published) != 2 {
		t.Fatalf("projection calls = %d, published = %d", repository.calls, len(published))
	}
	first := published[0]
	if first.PromptGeneration != 0 || first.DeliverySubmissionID != "" {
		t.Fatalf("published warning retained prompt identity: %+v", first)
	}
	if projected, _ := first.Data[streams.AgentEventDataCopilotSkillBudgetWarningProjected].(bool); !projected {
		t.Fatal("published warning was not marked as projected")
	}
	if changed, _ := first.Data[streams.AgentEventDataCopilotSkillBudgetWarningChanged].(bool); !changed {
		t.Fatal("first warning was not marked as changed")
	}
	if got, _ := first.Data[streams.AgentEventDataCopilotSkillBudgetWarningAt].(string); got != at.Format(time.RFC3339Nano) {
		t.Fatalf("first warning timestamp = %q", got)
	}
	if got, _ := first.Data[streams.AgentEventDataCopilotSkillBudgetWarningRevision].(int64); got != 0 {
		t.Fatalf("first warning revision = %d, want 0", got)
	}
	if changed, _ := published[1].Data[streams.AgentEventDataCopilotSkillBudgetWarningChanged].(bool); changed {
		t.Fatal("unchanged repeat was marked as changed")
	}
}
