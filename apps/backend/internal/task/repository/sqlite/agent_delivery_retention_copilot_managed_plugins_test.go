package sqlite

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func TestCopilotManagedPluginsWarningUsesMetadataRetention(t *testing.T) {
	if !retentionEventPayloadSupported(streams.EventTypeCopilotManagedPluginsWarning, false) {
		t.Fatal("Copilot managed plugin warning is not retained as session metadata")
	}
	if retentionEventPayloadSupported(streams.EventTypeCopilotManagedPluginsWarning, true) {
		t.Fatal("Copilot managed plugin warning was classified as a terminal delivery event")
	}
}

func TestCopilotManagedPluginsWarningRetentionRequiresSessionMarker(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			ctx := t.Context()
			base := time.Date(2026, 11, 30, 10, 0, 5, 0, time.UTC)
			repo.clockNow = func() time.Time { return base }
			seedAgentDeliveryTestSession(t, repo, "warning-marker-session", "warning-marker-incarnation")
			seedAgentDeliveryTestSession(t, repo, "warning-missing-session", "warning-missing-incarnation")

			markerStream := "warning-marker-stream"
			missingStream := "warning-missing-stream"
			markerWarning := copilotManagedPluginsRetentionEvent(
				t, "warning-marker-session", "warning-marker-incarnation", markerStream, 1, base,
			)
			if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, markerWarning, 1); err != nil || !inserted {
				t.Fatalf("receive marker warning = %t, %v", inserted, err)
			}
			if projection, err := repo.ProjectCopilotManagedPluginsWarningEvent(
				ctx, markerWarning, copilotManagedPluginsDeliveryEffect(markerWarning),
			); err != nil || !projection.FirstRecorded {
				t.Fatalf("project marker warning = %+v, %v", projection, err)
			}
			markerOrdinary := copilotOrdinaryRetentionEvent(
				t, "warning-marker-session", "warning-marker-incarnation", markerStream, 2, base,
			)
			if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, markerOrdinary, 2); err != nil || !inserted {
				t.Fatalf("receive ordinary event = %t, %v", inserted, err)
			}
			if _, err := repo.ProjectAgentDeliveryEvent(
				ctx, markerOrdinary, copilotManagedPluginsDeliveryEffect(markerOrdinary),
			); err != nil {
				t.Fatalf("project ordinary event after warning: %v", err)
			}

			missingWarning := copilotManagedPluginsRetentionEvent(
				t, "warning-missing-session", "warning-missing-incarnation", missingStream, 1, base,
			)
			if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, missingWarning, 1); err != nil || !inserted {
				t.Fatalf("receive missing-marker warning = %t, %v", inserted, err)
			}
			if projection, err := repo.ProjectCopilotManagedPluginsWarningEvent(
				ctx, missingWarning, copilotManagedPluginsDeliveryEffect(missingWarning),
			); err != nil || !projection.FirstRecorded {
				t.Fatalf("project missing-marker warning = %+v, %v", projection, err)
			}
			if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
				UPDATE task_sessions SET copilot_managed_plugins_warning_at = NULL WHERE id = ?`),
				"warning-missing-session"); err != nil {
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

func copilotManagedPluginsRetentionEvent(
	t *testing.T,
	sessionID, incarnationID, streamID string,
	sequence int64,
	receivedAt time.Time,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(streams.AgentEvent{
		Type: streams.EventTypeCopilotManagedPluginsWarning,
		Data: map[string]any{
			streams.AgentEventDataCopilotManagedPluginsWarning: streams.CopilotManagedPluginsWarningType,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	event := &models.AgentDeliveryEvent{
		SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 1,
		StreamID: streamID, Sequence: sequence, EventType: streams.EventTypeCopilotManagedPluginsWarning,
		Payload: payload, ReceivedAt: receivedAt,
	}
	return event
}

func copilotOrdinaryRetentionEvent(
	t *testing.T,
	sessionID, incarnationID, streamID string,
	sequence int64,
	receivedAt time.Time,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(streams.AgentEvent{Type: streams.EventTypeSessionStatus})
	if err != nil {
		t.Fatal(err)
	}
	return &models.AgentDeliveryEvent{
		SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 1,
		StreamID: streamID, Sequence: sequence, EventType: streams.EventTypeSessionStatus,
		Payload: payload, ReceivedAt: receivedAt,
	}
}
