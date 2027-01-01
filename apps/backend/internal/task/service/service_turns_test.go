package service

import (
	"context"
	"database/sql"
	"errors"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/stretchr/testify/require"
	"slices"
	"strings"
	"testing"
	"time"
)

type nilTaskSessionRepo struct {
	repository.SessionRepository
}

type failGetExecutorRunningRepository struct {
	repository.ExecutorRepository
	err error
}

func (r failGetExecutorRunningRepository) GetExecutorRunningBySessionID(
	context.Context,
	string,
) (*models.ExecutorRunning, error) {
	return nil, r.err
}

type failGetAfterPublishMetadataRepo struct {
	repository.TurnRepository
	activeMetadataUpdates int
}

type failTurnStartedEventBus struct {
	*MockEventBus
	err error
}

func (b *failTurnStartedEventBus) Publish(ctx context.Context, subject string, event *bus.Event) error {
	if subject == events.TurnStarted {
		return b.err
	}
	return b.MockEventBus.Publish(ctx, subject, event)
}

type completeTurnOnStartedEventBus struct {
	*MockEventBus
	complete func(context.Context) error
}

func (b *completeTurnOnStartedEventBus) Publish(ctx context.Context, subject string, event *bus.Event) error {
	if err := b.MockEventBus.Publish(ctx, subject, event); err != nil {
		return err
	}
	if subject == events.TurnStarted {
		return b.complete(ctx)
	}
	return nil
}

func (r *failGetAfterPublishMetadataRepo) UpdateActiveTurnMetadata(
	ctx context.Context,
	sessionID, turnID string,
	updates map[string]interface{},
	removeKeys []string,
) (bool, map[string]interface{}, time.Time, error) {
	updated, metadata, updatedAt, err := r.TurnRepository.UpdateActiveTurnMetadata(
		ctx, sessionID, turnID, updates, removeKeys,
	)
	if err == nil && updated {
		r.activeMetadataUpdates++
	}
	return updated, metadata, updatedAt, err
}

func (r *failGetAfterPublishMetadataRepo) GetTurn(ctx context.Context, turnID string) (*models.Turn, error) {
	if r.activeMetadataUpdates >= 2 {
		return nil, errors.New("transient post-commit read failure")
	}
	return r.TurnRepository.GetTurn(ctx, turnID)
}

func TestReconcileUnpublishedPromptTurnsRequiresTurnRepository(t *testing.T) {
	svc := &Service{}

	reconciled, err := svc.ReconcileUnpublishedPromptTurns(context.Background())
	if err == nil {
		t.Fatalf("ReconcileUnpublishedPromptTurns = %d, nil; want repository error", reconciled)
	}
}

func TestReconcileUnpublishedPromptTurnsReplaysStartBeforeClearingRecovery(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)
	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	eventBus.ClearEvents()

	if _, err := svc.ReconcileUnpublishedPromptTurns(ctx); err != nil {
		t.Fatalf("ReconcileUnpublishedPromptTurns: %v", err)
	}
	started := 0
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted {
			started++
		}
	}
	if started != 1 {
		t.Fatalf("replayed turn.started events = %d, want 1", started)
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if _, pending := persisted.Metadata[models.TurnMetaKeyPromptDispatchStartEventPending]; pending {
		t.Fatalf("replayed turn retained start-event marker: %#v", persisted.Metadata)
	}
}

func TestReconcileUnpublishedPromptTurnsRetainsStartMarkerWhenReplayFails(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)
	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	svc.eventBus = &failTurnStartedEventBus{MockEventBus: eventBus, err: errors.New("nats unavailable")}

	if _, err := svc.ReconcileUnpublishedPromptTurns(ctx); err == nil {
		t.Fatal("ReconcileUnpublishedPromptTurns error = nil, want replay failure")
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn(failed replay): %v", err)
	}
	if pending, _ := persisted.Metadata[models.TurnMetaKeyPromptDispatchStartEventPending].(bool); !pending {
		t.Fatalf("failed replay lost start-event marker: %#v", persisted.Metadata)
	}

	eventBus.ClearEvents()
	svc.eventBus = eventBus
	if _, err := svc.ReconcileUnpublishedPromptTurns(ctx); err != nil {
		t.Fatalf("ReconcileUnpublishedPromptTurns(retry): %v", err)
	}
	persisted, err = repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn(replayed): %v", err)
	}
	if _, pending := persisted.Metadata[models.TurnMetaKeyPromptDispatchStartEventPending]; pending {
		t.Fatalf("successful replay retained start-event marker: %#v", persisted.Metadata)
	}
}

func TestReconcileUnpublishedPromptTurnsReplaysCompletedTurnInOrder(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)
	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	if err := repo.CompleteTurn(ctx, turn.ID); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}
	eventBus.ClearEvents()

	if _, err := svc.ReconcileUnpublishedPromptTurns(ctx); err != nil {
		t.Fatalf("ReconcileUnpublishedPromptTurns: %v", err)
	}
	var turnEvents []string
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted || event.Type == events.TurnCompleted {
			turnEvents = append(turnEvents, event.Type)
		}
	}
	want := []string{events.TurnStarted, events.TurnCompleted}
	if !slices.Equal(turnEvents, want) {
		t.Fatalf("replayed turn events = %v, want %v", turnEvents, want)
	}
}

func TestReserveTurnRejectsNilSessionResult(t *testing.T) {
	svc := &Service{sessions: nilTaskSessionRepo{}}

	turn, err := svc.ReserveTurn(context.Background(), "missing-session", nil)
	if err == nil {
		t.Fatalf("ReserveTurn = %#v, nil; want missing-session error", turn)
	}
}

func TestReservedTurnPublishesOnlyAfterAcceptanceAndRollsBackWhenEmpty(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	recovery := &models.PromptDispatchRecovery{
		PendingID: "pending-reserved", TurnID: "turn-clarification",
		MessageIDs: []string{"message-clarification"},
	}
	rejected, err := svc.ReserveTurn(ctx, sessionID, recovery)
	if err != nil {
		t.Fatalf("ReserveTurn(rejected): %v", err)
	}
	if pending, _ := rejected.Metadata[models.TurnMetaKeyPromptDispatchPending].(bool); !pending {
		t.Fatalf("reserved turn metadata = %#v, want dispatch-pending marker", rejected.Metadata)
	}
	if rejected.Metadata[models.TurnMetaKeyPromptDispatchClarificationPendingID] != recovery.PendingID {
		t.Fatalf("reserved turn recovery metadata = %#v", rejected.Metadata)
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted {
			t.Fatal("reserved turn published before dispatch acceptance")
		}
	}
	if err := svc.PublishReservedTurn(ctx, rejected); err == nil {
		t.Fatal("PublishReservedTurn(unattempted) error = nil, want rejection")
	}
	rolledBack, err := svc.RollbackReservedTurn(ctx, sessionID, rejected.ID)
	if err != nil || !rolledBack {
		t.Fatalf("RollbackReservedTurn: rolledBack=%v err=%v", rolledBack, err)
	}
	if _, err := repo.GetTurn(ctx, rejected.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetTurn(rolled back) error = %v, want sql.ErrNoRows", err)
	}
	removedEvents := eventBus.GetPublishedEvents()
	if len(removedEvents) != 1 || removedEvents[0].Type != events.TurnRemoved {
		t.Fatalf("rollback events = %#v, want one turn.removed event", removedEvents)
	}

	accepted, err := svc.ReserveTurn(ctx, sessionID, recovery)
	if err != nil {
		t.Fatalf("ReserveTurn(accepted): %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, accepted); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	marked, err := repo.GetTurn(ctx, accepted.ID)
	if err != nil {
		t.Fatalf("GetTurn(marked accepted): %v", err)
	}
	if durable, _ := marked.Metadata[models.TurnMetaKeyPromptDispatchAttempted].(bool); !durable {
		t.Fatalf("attempted turn metadata = %#v, want durable dispatch marker", marked.Metadata)
	}
	if err := svc.PublishReservedTurn(ctx, accepted); err != nil {
		t.Fatalf("PublishReservedTurn: %v", err)
	}
	persisted, err := repo.GetTurn(ctx, accepted.ID)
	if err != nil {
		t.Fatalf("GetTurn(accepted): %v", err)
	}
	if _, pending := persisted.Metadata[models.TurnMetaKeyPromptDispatchPending]; pending {
		t.Fatalf("published turn retained dispatch-pending marker: %#v", persisted.Metadata)
	}
	if _, attempted := persisted.Metadata[models.TurnMetaKeyPromptDispatchAttempted]; attempted {
		t.Fatalf("published turn retained dispatch-attempt marker: %#v", persisted.Metadata)
	}
	if _, pending := persisted.Metadata[models.TurnMetaKeyPromptDispatchClarificationPendingID]; pending {
		t.Fatalf("published turn retained recovery metadata: %#v", persisted.Metadata)
	}
	started := 0
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted {
			started++
			data, _ := event.Data.(map[string]interface{})
			metadata, _ := data["metadata"].(map[string]interface{})
			if _, pending := metadata[models.TurnMetaKeyPromptDispatchPending]; pending {
				t.Fatalf("turn.started exposed recovery metadata: %#v", metadata)
			}
		}
	}
	if started != 1 {
		t.Fatalf("turn.started events = %d, want 1 after acceptance", started)
	}
}

func TestReservedTurnMetadataUpdatesPreserveConcurrentFields(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn(reserved): %v", err)
	}
	persisted.Metadata["concurrent_before_attempt"] = "keep"
	if err := repo.UpdateTurn(ctx, persisted); err != nil {
		t.Fatalf("add concurrent metadata before attempt: %v", err)
	}

	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	marked, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn(marked): %v", err)
	}
	if marked.Metadata["concurrent_before_attempt"] != "keep" {
		t.Fatalf("attempt update dropped concurrent metadata: %#v", marked.Metadata)
	}
	marked.Metadata["concurrent_before_publish"] = "keep"
	if err := repo.UpdateTurn(ctx, marked); err != nil {
		t.Fatalf("add concurrent metadata before publish: %v", err)
	}

	if err := svc.PublishReservedTurn(ctx, turn); err != nil {
		t.Fatalf("PublishReservedTurn: %v", err)
	}
	published, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn(published): %v", err)
	}
	for _, key := range []string{"concurrent_before_attempt", "concurrent_before_publish"} {
		if published.Metadata[key] != "keep" {
			t.Fatalf("publish update dropped %s: %#v", key, published.Metadata)
		}
	}
	if _, pending := published.Metadata[models.TurnMetaKeyPromptDispatchPending]; pending {
		t.Fatalf("published turn retained dispatch metadata: %#v", published.Metadata)
	}
	if _, attempted := published.Metadata[models.TurnMetaKeyPromptDispatchAttempted]; attempted {
		t.Fatalf("published turn retained dispatch-attempt metadata: %#v", published.Metadata)
	}
}

func TestPublishReservedTurnEmitsStartWithoutPostCommitRead(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	svc.turns = &failGetAfterPublishMetadataRepo{TurnRepository: repo}
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	eventBus.ClearEvents()

	if err := svc.PublishReservedTurn(ctx, turn); err != nil {
		t.Fatalf("PublishReservedTurn: %v", err)
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted {
			return
		}
	}
	t.Fatal("committed turn did not publish turn.started")
}

func TestPublishReservedTurnRetainsRecoveryStateWhenStartEventFails(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	failingBus := &failTurnStartedEventBus{MockEventBus: eventBus, err: errors.New("nats unavailable")}
	svc.eventBus = failingBus
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{
		PendingID:  "pending-recovery",
		TurnID:     "source-turn",
		MessageIDs: []string{"clarification-message"},
	})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}

	if err := svc.PublishReservedTurn(ctx, turn); err == nil {
		t.Fatal("PublishReservedTurn error = nil, want event publication failure")
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	for _, key := range []string{
		models.TurnMetaKeyPromptDispatchPending,
		models.TurnMetaKeyPromptDispatchAttempted,
		models.TurnMetaKeyPromptDispatchClarificationPendingID,
		models.TurnMetaKeyPromptDispatchClarificationTurnID,
		models.TurnMetaKeyPromptDispatchClarificationMessageIDs,
	} {
		if _, exists := persisted.Metadata[key]; !exists {
			t.Fatalf("failed publication removed recovery key %q: %#v", key, persisted.Metadata)
		}
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted {
			t.Fatal("failed publication recorded turn.started")
		}
	}
}

func TestPublishReservedTurnClearsRecoveryStateAfterConcurrentCompletion(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	svc.eventBus = &completeTurnOnStartedEventBus{
		MockEventBus: eventBus,
		complete: func(ctx context.Context) error {
			return svc.CompleteTurn(ctx, turn.ID)
		},
	}

	if err := svc.PublishReservedTurn(ctx, turn); err != nil {
		t.Fatalf("PublishReservedTurn: %v", err)
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if persisted.CompletedAt == nil {
		t.Fatal("publication metadata cleanup reopened concurrently completed turn")
	}
	for _, key := range []string{
		models.TurnMetaKeyPromptDispatchPending,
		models.TurnMetaKeyPromptDispatchAttempted,
	} {
		if _, exists := persisted.Metadata[key]; exists {
			t.Fatalf("completed published turn retained recovery key %q: %#v", key, persisted.Metadata)
		}
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type != events.TurnCompleted {
			continue
		}
		data, _ := event.Data.(map[string]interface{})
		metadata, _ := data["metadata"].(map[string]interface{})
		for key := range metadata {
			if strings.HasPrefix(key, "prompt_dispatch_") {
				t.Fatalf("turn.completed exposed recovery metadata: %#v", metadata)
			}
		}
		return
	}
	t.Fatal("concurrent completion did not publish turn.completed")
}

func TestPatchTurnMetadataMergesAfterReservedTurnPublication(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)
	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	if err := svc.PublishReservedTurn(ctx, turn); err != nil {
		t.Fatalf("PublishReservedTurn: %v", err)
	}
	if err := repo.CompleteTurn(ctx, turn.ID); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}

	usage := map[string]interface{}{"input_tokens": float64(7)}
	if err := svc.PatchTurnMetadata(ctx, sessionID, turn.ID, map[string]interface{}{
		"prompt_usage": usage,
		"agent_id":     "exec-fast",
	}); err != nil {
		t.Fatalf("PatchTurnMetadata: %v", err)
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	gotUsage, ok := persisted.Metadata["prompt_usage"].(map[string]interface{})
	if !ok || gotUsage["input_tokens"] != float64(7) || persisted.Metadata["agent_id"] != "exec-fast" {
		t.Fatalf("patched metadata = %#v, want usage and agent identity", persisted.Metadata)
	}
	if _, pending := persisted.Metadata[models.TurnMetaKeyPromptDispatchPending]; pending {
		t.Fatalf("late metadata patch restored dispatch marker: %#v", persisted.Metadata)
	}
}

func TestPublishReservedTurnDoesNotReopenCompletedReservation(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	if err := repo.CompleteTurn(ctx, turn.ID); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}
	eventBus.ClearEvents()

	if err := svc.PublishReservedTurn(ctx, turn); err != nil {
		t.Fatalf("PublishReservedTurn(completed): %v", err)
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if persisted.CompletedAt == nil {
		t.Fatal("PublishReservedTurn reopened completed reservation")
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted {
			t.Fatal("completed reservation published turn.started")
		}
	}
}

func TestPublishReservedTurnRejectsMissingReservationWithoutEvent(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err != nil {
		t.Fatalf("MarkReservedTurnDispatchAttempted: %v", err)
	}
	deleted, err := repo.DeleteTurnIfUnreferenced(ctx, sessionID, turn.ID)
	if err != nil || !deleted {
		t.Fatalf("DeleteTurnIfUnreferenced: deleted=%v err=%v", deleted, err)
	}
	eventBus.ClearEvents()

	if err := svc.PublishReservedTurn(ctx, turn); err == nil {
		t.Fatal("PublishReservedTurn(missing) error = nil")
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type == events.TurnStarted {
			t.Fatal("missing reservation published turn.started")
		}
	}
}

func TestMarkReservedTurnDispatchAttemptedRejectsCompletedReservation(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn, err := svc.ReserveTurn(ctx, sessionID, &models.PromptDispatchRecovery{})
	if err != nil {
		t.Fatalf("ReserveTurn: %v", err)
	}
	if err := repo.CompleteTurn(ctx, turn.ID); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}
	if err := svc.MarkReservedTurnDispatchAttempted(ctx, turn); err == nil {
		t.Fatal("MarkReservedTurnDispatchAttempted(completed) error = nil")
	}
	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if persisted.CompletedAt == nil {
		t.Fatal("attempt marker reopened completed reservation")
	}
}

func TestStartTurnPersistsImmutableEffectiveRuntimeConfigSnapshot(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()

	options := []streams.ConfigOption{
		{
			Type: "select", ID: "collaboration_mode", Name: "Collaboration mode", CurrentValue: "default",
			Options: []streams.ConfigOptionValue{{Value: "default", Name: "Default"}},
		},
		{
			Type: "select", ID: "reasoning_effort", Name: "Reasoning effort", CurrentValue: "medium",
			Options: []streams.ConfigOptionValue{
				{Value: "medium", Name: "Medium"},
				{Value: "high", Name: "High"},
				{Value: "low", Name: "Low"},
			},
		},
	}
	session := &models.TaskSession{
		ID:        "session-turn-config",
		TaskID:    "task-123",
		State:     models.TaskSessionStateRunning,
		StartedAt: now,
		UpdatedAt: now,
		AgentProfileSnapshot: map[string]interface{}{
			"model": "profile-model",
			"mode":  "default",
		},
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{
				Model: "gpt-5.6-sol", Mode: "agent",
				ConfigOptions: map[string]string{
					"collaboration_mode": "default",
					"reasoning_effort":   "medium",
				},
			},
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				ConfigOptions: map[string]string{"reasoning_effort": "high"},
			},
			models.SessionMetaKeyACPConfigBaseline: map[string]string{
				"collaboration_mode": "default",
				"reasoning_effort":   "medium",
			},
			models.SessionMetaKeyACPModelState: lifecycle.SessionModelsSnapshot{
				CurrentModelID: "gpt-5.6-sol",
				ConfigOptions:  options,
			},
		},
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}

	first, err := svc.StartTurn(ctx, session.ID)
	if err != nil {
		t.Fatalf("StartTurn first: %v", err)
	}
	if err := svc.CompleteTurn(ctx, first.ID); err != nil {
		t.Fatalf("CompleteTurn first: %v", err)
	}
	owner := runtimeConfigOwnerForTest(t, repo, session.ID)
	if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "reasoning_effort", "low", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOption: %v", err)
	}
	second, err := svc.StartTurn(ctx, session.ID)
	if err != nil {
		t.Fatalf("StartTurn second: %v", err)
	}

	storedFirst, err := repo.GetTurn(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetTurn first: %v", err)
	}
	storedSecond, err := repo.GetTurn(ctx, second.ID)
	if err != nil {
		t.Fatalf("GetTurn second: %v", err)
	}
	firstSnapshot, ok := models.LoadTurnRuntimeConfigSnapshot(storedFirst.Metadata)
	if !ok {
		t.Fatal("first turn metadata does not contain a runtime config snapshot")
	}
	secondSnapshot, ok := models.LoadTurnRuntimeConfigSnapshot(storedSecond.Metadata)
	if !ok {
		t.Fatal("second turn metadata does not contain a runtime config snapshot")
	}

	if firstSnapshot.Model != "gpt-5.6-sol" || firstSnapshot.Mode != "agent" {
		t.Fatalf("first model/mode = %q/%q", firstSnapshot.Model, firstSnapshot.Mode)
	}
	wantFirstOptions := []models.TurnRuntimeConfigOption{
		{ID: "collaboration_mode", Name: "Collaboration mode", Value: "default", ValueName: "Default"},
		{ID: "reasoning_effort", Name: "Reasoning effort", Value: "high", ValueName: "High"},
	}
	require.Equal(t, wantFirstOptions, firstSnapshot.ConfigOptions, "first turn config options")
	if firstSnapshot.ConfigBaseline["reasoning_effort"] != "medium" {
		t.Fatalf("first baseline = %#v", firstSnapshot.ConfigBaseline)
	}
	if secondSnapshot.ConfigOptions[1].Value != "low" || secondSnapshot.ConfigOptions[1].ValueName != "Low" {
		t.Fatalf("second reasoning option = %#v", secondSnapshot.ConfigOptions[1])
	}
	if firstSnapshot.ConfigOptions[1].Value != "high" {
		t.Fatalf("first turn was relabeled after later override: %#v", firstSnapshot.ConfigOptions[1])
	}
}

func TestBuildTurnRuntimeConfigSnapshotFallsBackToSelectorModel(t *testing.T) {
	snapshot := buildTurnRuntimeConfigSnapshot(&models.TaskSession{
		Metadata: map[string]interface{}{
			models.SessionMetaKeyACPModelState: lifecycle.SessionModelsSnapshot{
				CurrentModelID: "selector-model",
			},
		},
	})

	if snapshot.Model != "selector-model" {
		t.Fatalf("snapshot model = %q, want selector-model", snapshot.Model)
	}
}

func TestBuildTurnRuntimeConfigSnapshotUsesSessionModeOverRuntimeMode(t *testing.T) {
	snapshot := buildTurnRuntimeConfigSnapshot(&models.TaskSession{
		AgentProfileSnapshot: map[string]interface{}{
			"model": "profile-model",
			"mode":  "profile-mode",
			"config_options": map[string]string{
				"reasoning_effort": "medium",
			},
		},
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{
				Model: "runtime-model",
				Mode:  "runtime-mode",
				ConfigOptions: map[string]string{
					"reasoning_effort":   "high",
					"collaboration_mode": "default",
				},
			},
			models.SessionMetaKeySessionMode: "acceptEdits",
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				ConfigOptions: map[string]string{"reasoning_effort": "low"},
			},
		},
	})

	if snapshot.Model != "runtime-model" || snapshot.Mode != "acceptEdits" {
		t.Fatalf("snapshot model/mode = %q/%q", snapshot.Model, snapshot.Mode)
	}
	options := make(map[string]string, len(snapshot.ConfigOptions))
	for _, option := range snapshot.ConfigOptions {
		options[option.ID] = option.Value
	}
	require.Equal(t, "low", options["reasoning_effort"])
	require.Equal(t, "default", options["collaboration_mode"])
}

func TestStringConfigOptionsCompatibility(t *testing.T) {
	typed := stringConfigOptions(map[string]string{"effort": "high"})
	if typed["effort"] != "high" {
		t.Fatalf("typed options = %#v", typed)
	}

	loose := stringConfigOptions(map[string]interface{}{"effort": "low", "ignored": 42})
	if loose["effort"] != "low" {
		t.Fatalf("loose options = %#v", loose)
	}
	if _, ok := loose["ignored"]; ok {
		t.Fatalf("loose options retained non-string value: %#v", loose)
	}

	if got := stringConfigOptions(nil); got != nil {
		t.Fatalf("nil options = %#v, want nil", got)
	}
}

func (nilTaskSessionRepo) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	return nil, nil
}
