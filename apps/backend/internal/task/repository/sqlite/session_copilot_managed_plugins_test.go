package sqlite

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const copilotManagedPluginsWarningSessionID = "copilot-managed-plugins-warning-session"

func TestCopilotManagedPluginsWarningProjection(t *testing.T) {
	repositories := map[string]func(*testing.T) *Repository{
		"sqlite":   newRepoForSessionTests,
		"postgres": openPostgresRepo,
	}
	for name, open := range repositories {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := open(t)
			seedCopilotManagedPluginsWarningSession(t, repo)

			firstReceivedAt := time.Date(2026, 11, 30, 10, 0, 5, 0, time.UTC)
			first := copilotManagedPluginsDeliveryEvent(t, 1, firstReceivedAt)
			inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, first, 1)
			if err != nil || !inserted {
				t.Fatalf("receive first warning = %t, %v", inserted, err)
			}
			projection, err := repo.ProjectCopilotManagedPluginsWarningEvent(
				ctx, first, copilotManagedPluginsDeliveryEffect(first),
			)
			if err != nil {
				t.Fatalf("project first warning: %v", err)
			}
			if !projection.FirstRecorded || !projection.CommittedAt.Equal(firstReceivedAt) {
				t.Fatalf("first warning projection = %+v, want first at %v", projection, firstReceivedAt)
			}
			session := readCopilotManagedPluginsWarningSession(t, repo)
			if session.CopilotManagedPluginsWarningAt == nil ||
				!session.CopilotManagedPluginsWarningAt.Equal(firstReceivedAt) {
				t.Fatalf("warning timestamp = %v, want %v", session.CopilotManagedPluginsWarningAt, firstReceivedAt)
			}
			cursor, err := repo.GetAgentDeliveryCursor(ctx, first.StreamID)
			if err != nil {
				t.Fatalf("read warning cursor: %v", err)
			}
			if cursor.ReceivedSequence != 1 || cursor.ProjectedSequence != 1 {
				t.Fatalf("warning cursor = %+v, want sequence 1 committed", cursor)
			}

			second := copilotManagedPluginsDeliveryEvent(t, 2, firstReceivedAt.Add(time.Minute))
			if _, err := repo.ReceiveAgentDeliveryEvent(ctx, second, 2); err != nil {
				t.Fatalf("receive retry warning: %v", err)
			}
			projection, err = repo.ProjectCopilotManagedPluginsWarningEvent(
				ctx, second, copilotManagedPluginsDeliveryEffect(second),
			)
			if err != nil {
				t.Fatalf("project retry warning: %v", err)
			}
			if projection.FirstRecorded || !projection.CommittedAt.IsZero() {
				t.Fatalf("retry warning projection = %+v, want no first write", projection)
			}
			session = readCopilotManagedPluginsWarningSession(t, repo)
			if session.CopilotManagedPluginsWarningAt == nil ||
				!session.CopilotManagedPluginsWarningAt.Equal(firstReceivedAt) {
				t.Fatalf("retry changed warning timestamp to %v, want %v",
					session.CopilotManagedPluginsWarningAt, firstReceivedAt)
			}

			// A late legacy delivery must not replace the first value either.
			legacyAt := firstReceivedAt.Add(-time.Hour)
			committedAt, created, err := repo.RecordTaskSessionCopilotManagedPluginsWarning(
				ctx, copilotManagedPluginsWarningSessionID, legacyAt,
			)
			if err != nil {
				t.Fatalf("record legacy warning: %v", err)
			}
			if created || !committedAt.Equal(firstReceivedAt) {
				t.Fatalf("legacy warning = %v, created %t; want retained %v", committedAt, created, firstReceivedAt)
			}

			// Replaying the retained event stays idempotent and keeps one value.
			if _, err := repo.ReceiveAgentDeliveryEvent(ctx, first, 1); err != nil {
				t.Fatalf("replay first warning receipt: %v", err)
			}
			if _, err := repo.ProjectCopilotManagedPluginsWarningEvent(
				ctx, first, copilotManagedPluginsDeliveryEffect(first),
			); err != nil {
				t.Fatalf("replay first warning projection: %v", err)
			}
			session = readCopilotManagedPluginsWarningSession(t, repo)
			if session.CopilotManagedPluginsWarningAt == nil ||
				!session.CopilotManagedPluginsWarningAt.Equal(firstReceivedAt) {
				t.Fatalf("replay changed warning timestamp to %v", session.CopilotManagedPluginsWarningAt)
			}

			// The session marker survives retained-event payload pruning.
			if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
				UPDATE agent_delivery_inbox SET payload = '{}', payload_pruned_at = ?
				WHERE stream_id = ? AND sequence = 1`), repo.nowUTC(), first.StreamID); err != nil {
				t.Fatalf("prune retained warning payload: %v", err)
			}
			session = readCopilotManagedPluginsWarningSession(t, repo)
			if session.CopilotManagedPluginsWarningAt == nil ||
				!session.CopilotManagedPluginsWarningAt.Equal(firstReceivedAt) {
				t.Fatalf("payload pruning changed warning timestamp to %v", session.CopilotManagedPluginsWarningAt)
			}
		})
	}
}

func seedCopilotManagedPluginsWarningSession(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "copilot-managed-plugins-warning-task", Title: "Copilot plugin warning",
	}); err != nil {
		t.Fatalf("create warning task: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                 copilotManagedPluginsWarningSessionID,
		TaskID:             "copilot-managed-plugins-warning-task",
		QueueIncarnationID: "copilot-managed-plugins-warning-incarnation",
		State:              models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("create warning session: %v", err)
	}
}

func copilotManagedPluginsDeliveryEvent(
	t *testing.T,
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
		t.Fatalf("encode warning delivery event: %v", err)
	}
	return &models.AgentDeliveryEvent{
		SessionID:         copilotManagedPluginsWarningSessionID,
		IncarnationID:     "copilot-managed-plugins-warning-incarnation",
		HarnessGeneration: 1,
		StreamID:          "copilot-managed-plugins-warning-stream",
		Sequence:          sequence,
		EventType:         streams.EventTypeCopilotManagedPluginsWarning,
		Payload:           payload,
		ReceivedAt:        receivedAt,
	}
}

func copilotManagedPluginsDeliveryEffect(event *models.AgentDeliveryEvent) *models.AgentDeliveryEffect {
	now := event.ReceivedAt
	return &models.AgentDeliveryEffect{
		EffectKey: "agent_delivery.event:" + event.StreamID + ":" + strconv.FormatInt(event.Sequence, 10),
		StreamID:  event.StreamID, Sequence: event.Sequence, EffectType: "agent_delivery.event",
		State: models.DeliveryEffectCompleted, CreatedAt: now, CompletedAt: &now,
	}
}

func readCopilotManagedPluginsWarningSession(t *testing.T, repo *Repository) *models.TaskSession {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), copilotManagedPluginsWarningSessionID)
	if err != nil {
		t.Fatalf("read warning session: %v", err)
	}
	return session
}
