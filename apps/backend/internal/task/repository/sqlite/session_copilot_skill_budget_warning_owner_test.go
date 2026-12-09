package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func TestCopilotSkillBudgetWarningProjectionRechecksOwner(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			testCopilotSkillBudgetWarningProjectionRechecksOwner(t, engine)
		})
	}
}

func testCopilotSkillBudgetWarningProjectionRechecksOwner(t *testing.T, engine string) {
	repo := newRetentionTestRepo(t, engine)
	ctx := context.Background()
	session := createRetentionBenchmarkSession(t, repo)
	prepareRetentionBenchmarkOwner(t, repo)
	base := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	repo.clockNow = func() time.Time { return base }

	old := ownedSkillBudgetEvent(t, session, "skill-old-stream", 1, 1, "retention-benchmark-execution", copilotSkillBudgetFirstText, base)
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, old, 1); err != nil || !inserted {
		t.Fatalf("receive old warning = %t, %v", inserted, err)
	}

	// A replacement execution advances the generation and the live owner.
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "retention-benchmark-running-2", SessionID: session.ID, TaskID: session.TaskID,
		ExecutorID: "retention-benchmark-executor", AgentExecutionID: "replacement-execution", Status: "running",
	}); err != nil {
		t.Fatalf("replace executor: %v", err)
	}
	now := base.Add(time.Minute)
	if stored, err := repo.CommitHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: session.ID, IncarnationID: session.QueueIncarnationID, Generation: 2,
		NativeSessionID: "native-replacement", CreationReason: "replacement",
		CreatedAt: now, CommittedAt: now,
	}, 1); err != nil || !stored {
		t.Fatalf("advance generation = %t, %v", stored, err)
	}
	replacement := ownedSkillBudgetEvent(t, session, "skill-new-stream", 1, 2, "replacement-execution", copilotSkillBudgetLaterText, now)
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, replacement, 1); err != nil || !inserted {
		t.Fatalf("receive replacement warning = %t, %v", inserted, err)
	}
	if projection, err := repo.ProjectCopilotSkillBudgetWarningEvent(
		ctx, replacement, copilotManagedPluginsDeliveryEffect(replacement),
	); err != nil || !projection.Changed {
		t.Fatalf("project replacement warning = %+v, %v", projection, err)
	}
	assertOwnedSkillBudgetSession(t, repo, session.ID, now, copilotSkillBudgetLaterText, 0)

	// The delayed old receipt must not overwrite the replacement value.
	projection, err := repo.ProjectCopilotSkillBudgetWarningEvent(
		ctx, old, copilotManagedPluginsDeliveryEffect(old),
	)
	if err != nil {
		t.Fatalf("project delayed old warning: %v", err)
	}
	if projection.Changed {
		t.Fatalf("stale owner projection changed the session: %+v", projection)
	}
	assertOwnedSkillBudgetSession(t, repo, session.ID, now, copilotSkillBudgetLaterText, 0)
	cursor, err := repo.GetAgentDeliveryCursor(ctx, old.StreamID)
	if err != nil {
		t.Fatalf("read stale owner cursor: %v", err)
	}
	if cursor.ProjectedSequence != 1 {
		t.Fatalf("stale receipt projected sequence = %d, want 1", cursor.ProjectedSequence)
	}

	// A stored receipt from the current generation still applies after the
	// runtime row disappears, so restart recovery keeps the committed value.
	recovered := ownedSkillBudgetEvent(t, session, "skill-new-stream", 2, 2, "replacement-execution", "5 of 5 skills exceeded the 900-character skill prompt budget.", now.Add(time.Minute))
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, recovered, 2); err != nil || !inserted {
		t.Fatalf("receive stored warning = %t, %v", inserted, err)
	}
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
		DELETE FROM executors_running WHERE session_id = ?`), session.ID); err != nil {
		t.Fatalf("drop runtime row: %v", err)
	}
	projection, err = repo.ProjectCopilotSkillBudgetWarningEvent(
		ctx, recovered, copilotManagedPluginsDeliveryEffect(recovered),
	)
	if err != nil {
		t.Fatalf("project recovered warning: %v", err)
	}
	if !projection.Changed {
		t.Fatalf("recovered warning did not commit: %+v", projection)
	}
	assertOwnedSkillBudgetSession(t, repo, session.ID, now, "5 of 5 skills exceeded the 900-character skill prompt budget.", 1)
}

func ownedSkillBudgetEvent(
	t *testing.T,
	session *models.TaskSession,
	streamID string,
	sequence, generation int64,
	executionID, text string,
	receivedAt time.Time,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(streams.AgentEvent{
		Type: streams.EventTypeCopilotSkillBudgetWarning,
		Data: map[string]any{
			streams.AgentEventDataCopilotSkillBudgetWarningText: text,
		},
	})
	if err != nil {
		t.Fatalf("encode warning delivery event: %v", err)
	}
	return &models.AgentDeliveryEvent{
		SessionID:         session.ID,
		IncarnationID:     session.QueueIncarnationID,
		HarnessGeneration: generation,
		TaskID:            session.TaskID,
		ExecutionID:       executionID,
		OwnerGeneration:   generation,
		ExpectedStreamID:  streamID,
		StreamID:          streamID,
		Sequence:          sequence,
		EventType:         streams.EventTypeCopilotSkillBudgetWarning,
		Payload:           payload,
		ReceivedAt:        receivedAt,
	}
}

func assertOwnedSkillBudgetSession(
	t *testing.T,
	repo *Repository,
	sessionID string,
	at time.Time,
	text string,
	revision int64,
) {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("read warning session: %v", err)
	}
	if session.CopilotSkillBudgetWarningAt == nil || !session.CopilotSkillBudgetWarningAt.Equal(at) ||
		session.CopilotSkillBudgetWarningText != text ||
		session.CopilotSkillBudgetWarningRevision != revision {
		t.Fatalf("session warning = (%v, %q, %d), want (%v, %q, %d)",
			session.CopilotSkillBudgetWarningAt, session.CopilotSkillBudgetWarningText,
			session.CopilotSkillBudgetWarningRevision, at, text, revision)
	}
}
