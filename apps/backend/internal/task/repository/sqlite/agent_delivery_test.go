package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

func TestInboxAckAfterCommitDeduplicatesMessages(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedAgentDeliveryTestSession(t, repo, "session-1", "incarnation-1")
	event := &models.AgentDeliveryEvent{
		SessionID:         "session-1",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 2,
		StreamID:          "stream-1",
		Sequence:          1,
		EventType:         "assistant_message",
		Payload:           []byte("hello"),
	}
	inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 1)
	if err != nil || !inserted {
		t.Fatalf("first inbox insert = %v, err=%v", inserted, err)
	}
	inserted, err = repo.ReceiveAgentDeliveryEvent(ctx, event, 1)
	if err != nil || inserted {
		t.Fatalf("duplicate inbox insert = %v, err=%v", inserted, err)
	}
	cursor, err := repo.GetAgentDeliveryCursor(ctx, event.StreamID)
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ReceivedSequence != 1 || cursor.ProjectedSequence != 0 {
		t.Fatalf("cursor before projection = %+v", cursor)
	}
	if _, err := repo.ProjectAgentDeliveryEvent(ctx, event, &models.AgentDeliveryEffect{
		EffectKey:  "message:stream-1:1",
		StreamID:   event.StreamID,
		Sequence:   event.Sequence,
		EffectType: "message",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ProjectAgentDeliveryEvent(ctx, event, &models.AgentDeliveryEffect{
		EffectKey:  "message:stream-1:1",
		StreamID:   event.StreamID,
		Sequence:   event.Sequence,
		EffectType: "message",
	}); err != nil {
		t.Fatal(err)
	}
	cursor, err = repo.GetAgentDeliveryCursor(ctx, event.StreamID)
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ProjectedSequence != 1 {
		t.Fatalf("cursor after projection = %+v", cursor)
	}
	events, err := repo.ListUnprojectedAgentDeliveryEvents(ctx, event.StreamID, 10)
	if err != nil || len(events) != 0 {
		t.Fatalf("unprojected events = %#v, err=%v", events, err)
	}
}

func TestInboxRejectsConflictingDuplicateSequence(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedAgentDeliveryTestSession(t, repo, "session-conflict", "incarnation-1")
	event := &models.AgentDeliveryEvent{
		SessionID:         "session-conflict",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 1,
		StreamID:          "stream-conflict",
		Sequence:          1,
		SubmissionID:      "submission-1",
		EventType:         "assistant_message",
		Payload:           []byte("first"),
	}
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 1); err != nil || !inserted {
		t.Fatalf("first inbox insert = %v, err=%v", inserted, err)
	}
	conflict := *event
	conflict.Payload = []byte("different")
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, &conflict, 1); !errors.Is(err, repoerrors.ErrAgentDeliveryEventConflict) || inserted {
		t.Fatalf("conflicting inbox insert = %v, err=%v", inserted, err)
	}
	events, err := repo.ListUnprojectedAgentDeliveryEvents(ctx, event.StreamID, 10)
	if err != nil || len(events) != 1 || string(events[0].Payload) != "first" {
		t.Fatalf("stored event after conflict = %#v, err=%v", events, err)
	}
}

func TestInboxAcceptsReplayWithReconstructedLifecycleFields(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-replay", "session-replay", "turn-original")
	seedAgentDeliveryTestSession(t, repo, "session-replay", "incarnation-replay")

	originalPayload, err := json.Marshal(streams.AgentEvent{
		Type:               streams.EventTypeMessageChunk,
		Text:               "hello",
		ControlTurnID:      7,
		PromptGeneration:   1,
		TurnID:             "turn-original",
		CanonicalMessageID: "message-original",
	})
	if err != nil {
		t.Fatal(err)
	}
	event := &models.AgentDeliveryEvent{
		SessionID:         "session-replay",
		IncarnationID:     "incarnation-replay",
		HarnessGeneration: 1,
		StreamID:          "stream-replay",
		Sequence:          1,
		EventType:         streams.EventTypeMessageChunk,
		Payload:           originalPayload,
	}
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 1); err != nil || !inserted {
		t.Fatalf("first inbox insert = %v, err=%v", inserted, err)
	}

	replayedPayload, err := json.Marshal(streams.AgentEvent{
		Type:                   streams.EventTypeMessageChunk,
		Text:                   "hello",
		ControlTurnID:          0,
		PromptGeneration:       1,
		TurnID:                 "turn-reconstructed",
		CanonicalMessageID:     "message-reconstructed",
		CanonicalProjection:    true,
		CanonicalMessageAppend: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	replayed := *event
	replayed.Payload = replayedPayload
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, &replayed, 1); err != nil || inserted {
		t.Fatalf("replayed inbox insert = %v, err=%v", inserted, err)
	}
	if _, err := repo.ProjectCanonicalAgentDeliveryEvent(ctx, &replayed, &models.AgentDeliveryEffect{
		EffectKey:  "replay-projection",
		StreamID:   replayed.StreamID,
		Sequence:   replayed.Sequence,
		EffectType: "agent_delivery.event",
	}); err != nil {
		t.Fatalf("project replayed event: %v", err)
	}

	message, err := repo.GetMessage(ctx, "message-original")
	if err != nil {
		t.Fatalf("get original canonical message: %v", err)
	}
	if message.Content != "hello" || message.TurnID != "turn-original" {
		t.Fatalf("canonical message = %+v, want original lifecycle identity", message)
	}
}

func TestProjectionRejectsMismatchedEventIdentity(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedAgentDeliveryTestSession(t, repo, "session-projection", "incarnation-1")
	event := &models.AgentDeliveryEvent{
		SessionID:         "session-projection",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 2,
		StreamID:          "stream-projection",
		Sequence:          1,
		EventType:         "assistant_message",
		Payload:           []byte("authoritative"),
	}
	if _, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 1); err != nil {
		t.Fatal(err)
	}
	mismatched := *event
	mismatched.HarnessGeneration = 3
	if projected, err := repo.ProjectAgentDeliveryEvent(ctx, &mismatched, &models.AgentDeliveryEffect{
		EffectKey: "effect-projection-conflict", StreamID: event.StreamID, Sequence: event.Sequence, EffectType: "message",
	}); !errors.Is(err, repoerrors.ErrAgentDeliveryEventConflict) || projected {
		t.Fatalf("mismatched projection = %v, err=%v", projected, err)
	}
	cursor, err := repo.GetAgentDeliveryCursor(ctx, event.StreamID)
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ProjectedSequence != 0 {
		t.Fatalf("projected cursor after conflict = %+v", cursor)
	}
}

func TestCanonicalAgentDeliveryProjectionPersistsNewlineFreeChunksExactlyOnce(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-canonical", "session-canonical", "turn-canonical")
	seedAgentDeliveryTestSession(t, repo, "session-canonical", "incarnation-canonical")

	for sequence, text := range []string{"hello", " world"} {
		sequenceNumber := int64(sequence + 1)
		wire := streams.AgentEvent{
			Type:               streams.EventTypeMessageChunk,
			Text:               text,
			TurnID:             "turn-canonical",
			CanonicalMessageID: "canonical-message-1",
		}
		payload, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		event := &models.AgentDeliveryEvent{
			SessionID:         "session-canonical",
			IncarnationID:     "incarnation-canonical",
			HarnessGeneration: 1,
			StreamID:          "stream-canonical",
			Sequence:          sequenceNumber,
			EventType:         streams.EventTypeMessageChunk,
			Payload:           payload,
		}
		if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, sequenceNumber); err != nil || !inserted {
			t.Fatalf("receive sequence %d = %v, err=%v", sequenceNumber, inserted, err)
		}
		appended, err := repo.ProjectCanonicalAgentDeliveryEvent(ctx, event, &models.AgentDeliveryEffect{
			EffectKey:  "canonical:" + string(rune('0'+sequence)),
			StreamID:   event.StreamID,
			Sequence:   sequenceNumber,
			EffectType: "agent_delivery.event",
		})
		if err != nil {
			t.Fatalf("project sequence %d: %v", sequenceNumber, err)
		}
		if appended.Appended != (sequence == 1) {
			t.Fatalf("sequence %d appended=%v", sequenceNumber, appended.Appended)
		}
	}

	message, err := repo.GetMessage(ctx, "canonical-message-1")
	if err != nil {
		t.Fatalf("get canonical message: %v", err)
	}
	if message.Content != "hello world" {
		t.Fatalf("canonical content = %q, want %q", message.Content, "hello world")
	}
	var count int
	if err := repo.db.Get(&count, repo.db.Rebind(`
		SELECT COUNT(*) FROM task_session_messages WHERE id = ?`), "canonical-message-1"); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("canonical message rows = %d, want 1", count)
	}
	cursor, err := repo.GetAgentDeliveryCursor(ctx, "stream-canonical")
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ProjectedSequence != 2 {
		t.Fatalf("projected cursor = %d, want 2", cursor.ProjectedSequence)
	}
}

func TestCanonicalAgentDeliveryProjectionBatchesCompatibleChunks(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-canonical-batch", "session-canonical-batch", "turn-canonical-batch")
	seedAgentDeliveryTestSession(t, repo, "session-canonical-batch", "incarnation-canonical-batch")

	events := make([]*models.AgentDeliveryEvent, 0, 3)
	effects := make([]*models.AgentDeliveryEffect, 0, 3)
	for sequence, text := range []string{"a", "b", "c"} {
		sequenceNumber := int64(sequence + 1)
		payload, err := json.Marshal(streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: text,
			TurnID: "turn-canonical-batch", CanonicalMessageID: "canonical-batch-1",
		})
		if err != nil {
			t.Fatal(err)
		}
		event := &models.AgentDeliveryEvent{
			SessionID: "session-canonical-batch", IncarnationID: "incarnation-canonical-batch",
			HarnessGeneration: 1, StreamID: "stream-canonical-batch", Sequence: sequenceNumber,
			EventType: streams.EventTypeMessageChunk, Payload: payload,
		}
		if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 3); err != nil || !inserted {
			t.Fatalf("receive sequence %d = %v, err=%v", sequenceNumber, inserted, err)
		}
		events = append(events, event)
		effects = append(effects, &models.AgentDeliveryEffect{
			EffectKey: fmt.Sprintf("canonical-batch:%d", sequenceNumber), StreamID: event.StreamID,
			Sequence: sequenceNumber, EffectType: "agent_delivery.event",
		})
	}

	appended, err := repo.ProjectCanonicalAgentDeliveryEvents(ctx, events, effects)
	if err != nil {
		t.Fatalf("project canonical batch: %v", err)
	}
	if len(appended) != 3 || appended[0].Appended || !appended[1].Appended || !appended[2].Appended {
		t.Fatalf("batch append results = %v, want [false true true]", appended)
	}
	message, err := repo.GetMessage(ctx, "canonical-batch-1")
	if err != nil {
		t.Fatal(err)
	}
	if message.Content != "abc" {
		t.Fatalf("batched canonical content = %q, want %q", message.Content, "abc")
	}
	revision, err := repo.ReadConversationRevision(ctx, "session-canonical-batch")
	if err != nil {
		t.Fatalf("read canonical conversation revision: %v", err)
	}
	if revision.Revision != 2 {
		t.Fatalf("batched canonical conversation revision = %d, want 2", revision.Revision)
	}
	cursor, err := repo.GetAgentDeliveryCursor(ctx, "stream-canonical-batch")
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ProjectedSequence != 3 {
		t.Fatalf("batched projected cursor = %d, want 3", cursor.ProjectedSequence)
	}
}

func TestCanonicalAgentDeliveryProjectionPersistsThinkingInMetadata(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-canonical-thinking", "session-canonical-thinking", "turn-canonical-thinking")
	seedAgentDeliveryTestSession(t, repo, "session-canonical-thinking", "incarnation-canonical-thinking")

	for sequence, reasoning := range []string{"inspect the repository", " and compare the changes"} {
		sequenceNumber := int64(sequence + 1)
		wire := streams.AgentEvent{
			Type:               streams.EventTypeReasoning,
			ReasoningText:      reasoning,
			TurnID:             "turn-canonical-thinking",
			CanonicalMessageID: "canonical-thinking-1",
		}
		payload, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		event := &models.AgentDeliveryEvent{
			SessionID:         "session-canonical-thinking",
			IncarnationID:     "incarnation-canonical-thinking",
			HarnessGeneration: 1,
			StreamID:          "stream-canonical-thinking",
			Sequence:          sequenceNumber,
			EventType:         streams.EventTypeReasoning,
			Payload:           payload,
		}
		if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, sequenceNumber); err != nil || !inserted {
			t.Fatalf("receive reasoning sequence %d = %v, err=%v", sequenceNumber, inserted, err)
		}
		if _, err := repo.ProjectCanonicalAgentDeliveryEvent(ctx, event, &models.AgentDeliveryEffect{
			EffectKey:  "canonical-thinking:" + fmt.Sprint(sequence),
			StreamID:   event.StreamID,
			Sequence:   sequenceNumber,
			EffectType: "agent_delivery.event",
		}); err != nil {
			t.Fatalf("project reasoning sequence %d: %v", sequenceNumber, err)
		}
	}

	message, err := repo.GetMessage(ctx, "canonical-thinking-1")
	if err != nil {
		t.Fatalf("get canonical thinking message: %v", err)
	}
	if message.Content != "" {
		t.Fatalf("canonical thinking content = %q, want empty content column", message.Content)
	}
	thinking, ok := message.Metadata["thinking"].(string)
	if !ok {
		t.Fatalf("canonical thinking metadata = %#v, missing thinking string", message.Metadata)
	}
	if thinking != "inspect the repository and compare the changes" {
		t.Fatalf("canonical thinking metadata = %q, want concatenated reasoning", thinking)
	}
}

func TestCanonicalAgentDeliveryProjectionLeavesOutOfOrderEventsForReplay(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-canonical-gap", "session-canonical-gap", "turn-canonical-gap")
	seedAgentDeliveryTestSession(t, repo, "session-canonical-gap", "incarnation-canonical-gap")

	makeEvent := func(sequence int64, text string) *models.AgentDeliveryEvent {
		payload, err := json.Marshal(streams.AgentEvent{
			Type:               streams.EventTypeMessageChunk,
			Text:               text,
			TurnID:             "turn-canonical-gap",
			CanonicalMessageID: "canonical-message-gap",
		})
		if err != nil {
			t.Fatal(err)
		}
		return &models.AgentDeliveryEvent{
			SessionID:         "session-canonical-gap",
			IncarnationID:     "incarnation-canonical-gap",
			HarnessGeneration: 1,
			StreamID:          "stream-canonical-gap",
			Sequence:          sequence,
			EventType:         streams.EventTypeMessageChunk,
			Payload:           payload,
		}
	}
	project := func(event *models.AgentDeliveryEvent) error {
		_, err := repo.ProjectCanonicalAgentDeliveryEvent(ctx, event, &models.AgentDeliveryEffect{
			EffectKey:  "canonical-gap:" + fmt.Sprint(event.Sequence),
			StreamID:   event.StreamID,
			Sequence:   event.Sequence,
			EffectType: "agent_delivery.event",
		})
		return err
	}

	second := makeEvent(2, " world")
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, second, 2); err != nil || !inserted {
		t.Fatalf("receive out-of-order sequence = %v, err=%v", inserted, err)
	}
	if err := project(second); err == nil {
		t.Fatal("out-of-order canonical projection unexpectedly succeeded")
	}
	if _, err := repo.GetMessage(ctx, "canonical-message-gap"); err == nil {
		t.Fatal("out-of-order canonical event created a message before its predecessor")
	}
	cursor, err := repo.GetAgentDeliveryCursor(ctx, second.StreamID)
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ProjectedSequence != 0 {
		t.Fatalf("projected cursor after gap = %d, want 0", cursor.ProjectedSequence)
	}

	first := makeEvent(1, "hello")
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, first, 2); err != nil || !inserted {
		t.Fatalf("receive predecessor = %v, err=%v", inserted, err)
	}
	if err := project(first); err != nil {
		t.Fatalf("project predecessor: %v", err)
	}
	if err := project(second); err != nil {
		t.Fatalf("replay out-of-order event: %v", err)
	}
	message, err := repo.GetMessage(ctx, "canonical-message-gap")
	if err != nil {
		t.Fatal(err)
	}
	if message.Content != "hello world" {
		t.Fatalf("replayed canonical content = %q, want %q", message.Content, "hello world")
	}
}

func TestEffectRejectsConflictingDuplicateKey(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	effect := &models.AgentDeliveryEffect{
		EffectKey:  "effect-conflict",
		StreamID:   "stream-1",
		Sequence:   1,
		EffectType: "message",
	}
	if inserted, err := repo.PutAgentDeliveryEffect(ctx, effect); err != nil || !inserted {
		t.Fatalf("first effect insert = %v, err=%v", inserted, err)
	}
	conflict := *effect
	conflict.Sequence = 2
	if inserted, err := repo.PutAgentDeliveryEffect(ctx, &conflict); !errors.Is(err, repoerrors.ErrAgentDeliveryEffectConflict) || inserted {
		t.Fatalf("conflicting effect insert = %v, err=%v", inserted, err)
	}
}

func TestWorkflowTransitionEffectIsAtomicAndIdempotent(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-delivery-effect")
	if err := repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "workflow-delivery-effect", WorkspaceID: "workspace-delivery-effect", Name: "Workflow",
	}); err != nil {
		t.Fatal(err)
	}
	seedCASWorkflowStep(t, repo, "workflow-delivery-effect", "step-effect-source", 0)
	seedCASWorkflowStep(t, repo, "workflow-delivery-effect", "step-effect-target", 1)
	task := &models.Task{
		ID: "task-delivery-effect", WorkspaceID: "workspace-delivery-effect", WorkflowID: "workflow-delivery-effect",
		WorkflowStepID: "step-effect-source", Title: "Effect candidate", WIPAdmitted: true,
	}
	if err := repo.CreateTask(ctx, task); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	effect := &models.AgentDeliveryEffect{
		EffectKey:  "workflow.on_turn_complete:turn-delivery-effect",
		EffectType: "workflow.on_turn_complete",
		State:      "completed",
	}

	admitted, applied, err := repo.UpdateTaskWithWorkflowStepAdmissionAndEffect(
		ctx, task, "step-effect-source", "step-effect-target", 0, effect,
	)
	if err != nil {
		t.Fatalf("first transition: %v", err)
	}
	if !admitted || !applied {
		t.Fatalf("first transition = admitted %v, applied %v; want both true", admitted, applied)
	}

	duplicate, duplicateApplied, err := repo.UpdateTaskWithWorkflowStepAdmissionAndEffect(
		ctx, task, "step-effect-source", "step-effect-target", 0, effect,
	)
	if err != nil {
		t.Fatalf("duplicate transition: %v", err)
	}
	if duplicate || duplicateApplied {
		t.Fatalf("duplicate transition = admitted %v, applied %v; want both false", duplicate, duplicateApplied)
	}

	updated, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if updated.WorkflowStepID != "step-effect-target" {
		t.Fatalf("workflow step = %q, want step-effect-target", updated.WorkflowStepID)
	}
	stored, err := repo.GetAgentDeliveryEffect(ctx, effect.EffectKey)
	if err != nil {
		t.Fatalf("GetAgentDeliveryEffect: %v", err)
	}
	if stored.State != "completed" {
		t.Fatalf("effect state = %q, want completed", stored.State)
	}
}

func TestAgentDeliveryProjectionRetainsOrderAcrossGaps(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedAgentDeliveryTestSession(t, repo, "session-2", "incarnation-1")
	for sequence := int64(2); sequence >= 1; sequence-- {
		if _, err := repo.ReceiveAgentDeliveryEvent(ctx, &models.AgentDeliveryEvent{
			SessionID:         "session-2",
			IncarnationID:     "incarnation-1",
			HarnessGeneration: 1,
			StreamID:          "stream-2",
			Sequence:          sequence,
			EventType:         "message",
			Payload:           []byte{byte(sequence)},
		}, 2); err != nil {
			t.Fatal(err)
		}
	}
	events, err := repo.ListUnprojectedAgentDeliveryEvents(ctx, "stream-2", 10)
	if err != nil || len(events) != 2 || events[0].Sequence != 1 || events[1].Sequence != 2 {
		t.Fatalf("events before projection = %#v, err=%v", events, err)
	}
	if _, err := repo.ProjectAgentDeliveryEvent(ctx, events[1], &models.AgentDeliveryEffect{
		EffectKey: "effect-2", StreamID: "stream-2", Sequence: 2, EffectType: "message",
	}); err != nil {
		t.Fatal(err)
	}
	cursor, err := repo.GetAgentDeliveryCursor(ctx, "stream-2")
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ProjectedSequence != 0 {
		t.Fatalf("projected cursor crossed a gap: %+v", cursor)
	}
	if _, err := repo.ProjectAgentDeliveryEvent(ctx, events[0], &models.AgentDeliveryEffect{
		EffectKey: "effect-1", StreamID: "stream-2", Sequence: 1, EffectType: "message",
	}); err != nil {
		t.Fatal(err)
	}
	cursor, err = repo.GetAgentDeliveryCursor(ctx, "stream-2")
	if err != nil {
		t.Fatal(err)
	}
	if cursor.ProjectedSequence != 2 {
		t.Fatalf("projected cursor after gap repair: %+v", cursor)
	}
}

func TestAgentDeliverySubmissionHashConflictBeforeDispatch(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedAgentDeliveryTestSession(t, repo, "session-1", "incarnation-1")
	submission := &models.AgentDeliverySubmission{
		ID:                "submission-1",
		SessionID:         "session-1",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 1,
		OwnerGeneration:   3,
		PayloadHash:       "hash-1",
		Payload:           []byte("prompt"),
	}
	created, err := repo.PrepareAgentDeliverySubmission(ctx, submission)
	if err != nil || !created {
		t.Fatalf("prepare = %v, err=%v", created, err)
	}
	created, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{ID: submission.ID, SessionID: submission.SessionID, IncarnationID: submission.IncarnationID, PayloadHash: submission.PayloadHash})
	if err != nil || created {
		t.Fatalf("idempotent prepare = %v, err=%v", created, err)
	}
	if _, err := repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{ID: submission.ID, SessionID: submission.SessionID, IncarnationID: submission.IncarnationID, PayloadHash: "hash-2"}); !errors.Is(err, repoerrors.ErrAgentDeliverySubmissionConflict) {
		t.Fatalf("hash conflict = %v", err)
	}
	changed, err := repo.TransitionAgentDeliverySubmission(ctx, submission.ID, models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted, "", time.Now().UTC())
	if err != nil || !changed {
		t.Fatalf("accepted transition = %v, err=%v", changed, err)
	}
	changed, err = repo.TransitionAgentDeliverySubmission(ctx, submission.ID, models.DeliverySubmissionPrepared, models.DeliverySubmissionDispatching, "", time.Now().UTC())
	if err != nil || changed {
		t.Fatalf("stale transition = %v, err=%v", changed, err)
	}
}
