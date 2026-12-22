package service

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestCreateMessageStartsTurnWithDeliveryOrigin(t *testing.T) {
	svc, _, repo := newMessageTestService(t)
	ctx := context.Background()
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "sess-origin", TaskID: "task-msg", TaskEnvironmentID: "env-msg", State: models.TaskSessionStateCreated,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	message, err := svc.CreateMessage(ctx, &CreateMessageRequest{
		TaskSessionID:      "sess-origin",
		TaskID:             "task-msg",
		Content:            "Continue?",
		AuthorType:         "agent",
		Type:               "clarification_request",
		Metadata:           map[string]interface{}{"pending_id": "pending-form"},
		TurnOriginStreamID: "stream-form",
		TurnOriginSequence: 12,
	})
	if err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if message.TurnID == "" {
		t.Fatal("message has no turn ID")
	}
	turn, err := repo.GetTurn(ctx, message.TurnID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if got := models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]); got != "stream-form" {
		t.Fatalf("turn delivery stream = %q, want stream-form", got)
	}
	if got := models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliverySequenceAtStart]); got != "12" {
		t.Fatalf("turn delivery sequence = %q, want 12", got)
	}
}

func TestCreateMessageOriginDoesNotRestampExistingOrIncompleteTurns(t *testing.T) {
	svc, _, repo := newMessageTestService(t)
	ctx := context.Background()
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "sess-incomplete-origin", TaskID: "task-msg", TaskEnvironmentID: "env-msg", State: models.TaskSessionStateCreated,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}

	message, err := svc.CreateMessage(ctx, &CreateMessageRequest{
		TaskSessionID:      "sess-incomplete-origin",
		TaskID:             "task-msg",
		Content:            "Missing sequence",
		AuthorType:         "agent",
		TurnOriginStreamID: "stream-form",
		TurnOriginSequence: 0,
	})
	if err != nil {
		t.Fatalf("CreateMessage incomplete origin: %v", err)
	}
	turn, err := repo.GetTurn(ctx, message.TurnID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if _, ok := turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]; ok {
		t.Fatalf("incomplete origin stamped turn metadata: %+v", turn.Metadata)
	}

	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "sess-origin-existing", TaskID: "task-msg", TaskEnvironmentID: "env-msg", State: models.TaskSessionStateCreated,
	}); err != nil {
		t.Fatalf("create existing session: %v", err)
	}
	active, err := svc.StartTurn(ctx, "sess-origin-existing")
	if err != nil {
		t.Fatalf("StartTurn: %v", err)
	}
	message, err = svc.CreateMessage(ctx, &CreateMessageRequest{
		TaskSessionID:      "sess-origin-existing",
		TaskID:             "task-msg",
		Content:            "Follow-up",
		AuthorType:         "agent",
		TurnOriginStreamID: "stream-form",
		TurnOriginSequence: 9,
	})
	if err != nil {
		t.Fatalf("CreateMessage existing turn: %v", err)
	}
	if message.TurnID != active.ID {
		t.Fatalf("message turn = %q, want existing %q", message.TurnID, active.ID)
	}
	stored, err := repo.GetTurn(ctx, active.ID)
	if err != nil {
		t.Fatalf("GetTurn existing: %v", err)
	}
	if _, ok := stored.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]; ok {
		t.Fatalf("message origin restamped existing turn: %+v", stored.Metadata)
	}
}
