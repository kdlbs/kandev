package sqlite

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func TestCopilotSkillBudgetWarningUsesMetadataRetention(t *testing.T) {
	if !retentionEventPayloadSupported(streams.EventTypeCopilotSkillBudgetWarning, false) {
		t.Fatal("Copilot skill budget warning is not retained as session metadata")
	}
	if retentionEventPayloadSupported(streams.EventTypeCopilotSkillBudgetWarning, true) {
		t.Fatal("Copilot skill budget warning was classified as a terminal delivery event")
	}
}

func TestCopilotSkillBudgetWarningRetentionRequiresSessionMarker(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			ctx := t.Context()
			base := time.Date(2026, 12, 9, 10, 0, 5, 0, time.UTC)
			repo.clockNow = func() time.Time { return base }
			seedAgentDeliveryTestSession(t, repo, "skill-marker-session", "skill-marker-incarnation")
			seedAgentDeliveryTestSession(t, repo, "skill-missing-session", "skill-missing-incarnation")

			markerStream := "skill-marker-stream"
			missingStream := "skill-missing-stream"
			markerWarning := copilotSkillBudgetRetentionEvent(
				t, "skill-marker-session", "skill-marker-incarnation", markerStream, 1, base,
			)
			if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, markerWarning, 1); err != nil || !inserted {
				t.Fatalf("receive marker warning = %t, %v", inserted, err)
			}
			if projection, err := repo.ProjectCopilotSkillBudgetWarningEvent(
				ctx, markerWarning, copilotManagedPluginsDeliveryEffect(markerWarning),
			); err != nil || !projection.Changed {
				t.Fatalf("project marker warning = %+v, %v", projection, err)
			}
			markerOrdinary := copilotOrdinaryRetentionEvent(
				t, "skill-marker-session", "skill-marker-incarnation", markerStream, 2, base,
			)
			if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, markerOrdinary, 2); err != nil || !inserted {
				t.Fatalf("receive ordinary event = %t, %v", inserted, err)
			}
			if _, err := repo.ProjectAgentDeliveryEvent(
				ctx, markerOrdinary, copilotManagedPluginsDeliveryEffect(markerOrdinary),
			); err != nil {
				t.Fatalf("project ordinary event after warning: %v", err)
			}

			missingWarning := copilotSkillBudgetRetentionEvent(
				t, "skill-missing-session", "skill-missing-incarnation", missingStream, 1, base,
			)
			if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, missingWarning, 1); err != nil || !inserted {
				t.Fatalf("receive missing-marker warning = %t, %v", inserted, err)
			}
			if projection, err := repo.ProjectCopilotSkillBudgetWarningEvent(
				ctx, missingWarning, copilotManagedPluginsDeliveryEffect(missingWarning),
			); err != nil || !projection.Changed {
				t.Fatalf("project missing-marker warning = %+v, %v", projection, err)
			}
			if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
				DELETE FROM task_session_notices WHERE session_id = ?`),
				"skill-missing-session"); err != nil {
				t.Fatalf("clear missing marker: %v", err)
			}

			repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
			if _, err := repo.RunAgentDeliveryRetentionBatch(ctx, models.AgentDeliveryRetentionBatchOptions{}); err != nil {
				t.Fatalf("run warning retention: %v", err)
			}

			if got := countCombinedDeliveryRows(t, repo,
				`SELECT COUNT(*) FROM agent_delivery_inbox WHERE stream_id = ?`, markerStream); got != 0 {
				t.Fatalf("eligible warning stream retained %d receipt rows, want 0", got)
			}
			if got := countCombinedDeliveryRows(t, repo,
				`SELECT COUNT(*) FROM agent_delivery_inbox WHERE stream_id = ?`, missingStream); got != 1 {
				t.Fatalf("missing-marker warning retained %d receipt rows, want 1", got)
			}
			var pruned sql.NullTime
			if err := repo.db.QueryRowxContext(ctx, repo.db.Rebind(`
				SELECT payload_pruned_at FROM agent_delivery_inbox
				WHERE stream_id = ? AND sequence = 1`), missingStream).Scan(&pruned); err != nil {
				t.Fatalf("read missing-marker warning: %v", err)
			}
			if pruned.Valid {
				t.Fatal("missing-marker warning was compacted before the session marker committed")
			}
		})
	}
}

func copilotSkillBudgetRetentionEvent(
	t *testing.T,
	sessionID, incarnationID, streamID string,
	sequence int64,
	receivedAt time.Time,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(streams.AgentEvent{
		Type: streams.EventTypeCopilotSkillBudgetWarning,
		Data: map[string]any{
			streams.AgentEventDataCopilotSkillBudgetWarningText: copilotSkillBudgetFirstText,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &models.AgentDeliveryEvent{
		SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 1,
		StreamID: streamID, Sequence: sequence, EventType: streams.EventTypeCopilotSkillBudgetWarning,
		Payload: payload, ReceivedAt: receivedAt,
	}
}

func TestCopilotSkillBudgetSkippedWarningCanRetire(t *testing.T) {
	repo := newRetentionTestRepo(t, "SQLite")
	ctx := t.Context()
	base := time.Date(2026, 12, 10, 10, 0, 5, 0, time.UTC)
	repo.clockNow = func() time.Time { return base }
	session := createRetentionBenchmarkSession(t, repo)
	prepareRetentionBenchmarkOwner(t, repo)
	streamID := "skill-skipped-stream"
	event := ownedSkillBudgetEvent(
		t, session, streamID, 1, 1, "retention-benchmark-execution", copilotSkillBudgetFirstText, base,
	)
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 1); err != nil || !inserted {
		t.Fatalf("receive skipped warning = %t, %v", inserted, err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "retention-benchmark-running-3", SessionID: session.ID, TaskID: session.TaskID,
		ExecutorID: "retention-benchmark-executor", AgentExecutionID: "replacement-execution", Status: "running",
	}); err != nil {
		t.Fatalf("replace executor: %v", err)
	}
	now := base.Add(time.Minute)
	if stored, err := repo.CommitHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: session.ID, IncarnationID: session.QueueIncarnationID, Generation: 2,
		NativeSessionID: "native-skipped-replacement", CreationReason: "replacement",
		CreatedAt: now, CommittedAt: now,
	}, 1); err != nil || !stored {
		t.Fatalf("advance generation = %t, %v", stored, err)
	}
	projection, err := repo.ProjectCopilotSkillBudgetWarningEvent(
		ctx, event, copilotManagedPluginsDeliveryEffect(event),
	)
	if err != nil {
		t.Fatalf("project skipped warning: %v", err)
	}
	if !projection.Skipped || projection.Changed {
		t.Fatalf("skipped projection = %+v, want skipped without a session change", projection)
	}
	current, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("read skipped session: %v", err)
	}
	if current.CopilotSkillBudgetWarningAt != nil {
		t.Fatal("skipped warning wrote a session marker")
	}
	var skipped string
	if err := repo.db.QueryRowxContext(ctx, repo.db.Rebind(`
		SELECT session_notice_key FROM agent_delivery_inbox
		WHERE stream_id = ? AND sequence = 1`), streamID).Scan(&skipped); err != nil {
		t.Fatalf("read skipped marker: %v", err)
	}
	if skipped != sessionNoticeSkippedKey {
		t.Fatalf("skipped marker = %q, want %q", skipped, sessionNoticeSkippedKey)
	}

	repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
	if _, err := repo.RunAgentDeliveryRetentionBatch(ctx, models.AgentDeliveryRetentionBatchOptions{}); err != nil {
		t.Fatalf("run skipped warning retention: %v", err)
	}
	if got := countCombinedDeliveryRows(t, repo,
		`SELECT COUNT(*) FROM agent_delivery_inbox WHERE stream_id = ?`, streamID); got != 0 {
		t.Fatalf("skipped warning retained %d receipt rows, want 0", got)
	}
}
