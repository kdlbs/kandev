package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	copilotSkillBudgetSessionID = "copilot-skill-budget-session"
	copilotSkillBudgetFirstText = "4 of 4 skills exceeded the 100-character skill prompt budget."
	copilotSkillBudgetLaterText = "3 of 4 skills exceeded the 450-character skill prompt budget."
)

func TestCopilotSkillBudgetWarningProjection(t *testing.T) {
	repositories := map[string]func(*testing.T) *Repository{
		"sqlite":   newRepoForSessionTests,
		"postgres": openPostgresRepo,
	}
	for name, open := range repositories {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := open(t)
			seedCopilotSkillBudgetSession(t, repo)

			firstReceivedAt := time.Date(2026, 12, 9, 10, 0, 5, 0, time.UTC)
			first := copilotSkillBudgetDeliveryEvent(t, 1, firstReceivedAt, copilotSkillBudgetFirstText)
			if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, first, 1); err != nil || !inserted {
				t.Fatalf("receive first warning = %t, %v", inserted, err)
			}
			projection, err := repo.ProjectCopilotSkillBudgetWarningEvent(
				ctx, first, copilotManagedPluginsDeliveryEffect(first),
			)
			if err != nil {
				t.Fatalf("project first warning: %v", err)
			}
			assertSkillBudgetProjection(t, projection, true, firstReceivedAt, copilotSkillBudgetFirstText, 0)
			assertSkillBudgetSession(t, repo, firstReceivedAt, copilotSkillBudgetFirstText, 0)

			// An identical report keeps the value and advances only the cursor.
			second := copilotSkillBudgetDeliveryEvent(t, 2, firstReceivedAt.Add(time.Minute), copilotSkillBudgetFirstText)
			if _, err := repo.ReceiveAgentDeliveryEvent(ctx, second, 2); err != nil {
				t.Fatalf("receive repeat warning: %v", err)
			}
			projection, err = repo.ProjectCopilotSkillBudgetWarningEvent(
				ctx, second, copilotManagedPluginsDeliveryEffect(second),
			)
			if err != nil {
				t.Fatalf("project repeat warning: %v", err)
			}
			if projection.Changed {
				t.Fatalf("repeat projection = %+v, want no change", projection)
			}
			assertSkillBudgetSession(t, repo, firstReceivedAt, copilotSkillBudgetFirstText, 0)
			cursor, err := repo.GetAgentDeliveryCursor(ctx, first.StreamID)
			if err != nil {
				t.Fatalf("read warning cursor: %v", err)
			}
			if cursor.ReceivedSequence != 2 || cursor.ProjectedSequence != 2 {
				t.Fatalf("warning cursor = %+v, want sequence 2 committed", cursor)
			}

			// Different details replace the text and advance the revision while
			// the first receipt time stays fixed.
			third := copilotSkillBudgetDeliveryEvent(t, 3, firstReceivedAt.Add(time.Hour), copilotSkillBudgetLaterText)
			if _, err := repo.ReceiveAgentDeliveryEvent(ctx, third, 3); err != nil {
				t.Fatalf("receive changed warning: %v", err)
			}
			projection, err = repo.ProjectCopilotSkillBudgetWarningEvent(
				ctx, third, copilotManagedPluginsDeliveryEffect(third),
			)
			if err != nil {
				t.Fatalf("project changed warning: %v", err)
			}
			assertSkillBudgetProjection(t, projection, true, firstReceivedAt, copilotSkillBudgetLaterText, 1)
			assertSkillBudgetSession(t, repo, firstReceivedAt, copilotSkillBudgetLaterText, 1)

			// A legacy delivery of the same details is idempotent.
			legacy, err := repo.RecordTaskSessionCopilotSkillBudgetWarning(
				ctx, copilotSkillBudgetSessionID, firstReceivedAt.Add(-time.Hour), copilotSkillBudgetLaterText,
			)
			if err != nil {
				t.Fatalf("record legacy warning: %v", err)
			}
			if legacy.Changed || legacy.Revision != 1 || !legacy.CommittedAt.Equal(firstReceivedAt) {
				t.Fatalf("legacy warning = %+v, want retained value", legacy)
			}

			// Replaying the retained event keeps the committed snapshot.
			if _, err := repo.ReceiveAgentDeliveryEvent(ctx, first, 1); err != nil {
				t.Fatalf("replay first warning receipt: %v", err)
			}
			projection, err = repo.ProjectCopilotSkillBudgetWarningEvent(
				ctx, first, copilotManagedPluginsDeliveryEffect(first),
			)
			if err != nil {
				t.Fatalf("replay first warning projection: %v", err)
			}
			if projection.Changed {
				t.Fatalf("replay projection = %+v, want no change", projection)
			}
			assertSkillBudgetSession(t, repo, firstReceivedAt, copilotSkillBudgetLaterText, 1)

			// The committed value survives retained-payload pruning.
			if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
				UPDATE agent_delivery_inbox SET payload = '{}', payload_pruned_at = ?
				WHERE stream_id = ? AND sequence = 3`), repo.nowUTC(), third.StreamID); err != nil {
				t.Fatalf("prune retained warning payload: %v", err)
			}
			assertSkillBudgetSession(t, repo, firstReceivedAt, copilotSkillBudgetLaterText, 1)
		})
	}
}

func assertSkillBudgetProjection(
	t *testing.T,
	projection models.CopilotSkillBudgetWarningProjection,
	changed bool,
	at time.Time,
	text string,
	revision int64,
) {
	t.Helper()
	if projection.Changed != changed || !projection.CommittedAt.Equal(at) ||
		projection.Text != text || projection.Revision != revision {
		t.Fatalf("projection = %+v, want changed=%t at=%v text=%q revision=%d",
			projection, changed, at, text, revision)
	}
}

func assertSkillBudgetSession(
	t *testing.T,
	repo *Repository,
	at time.Time,
	text string,
	revision int64,
) {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), copilotSkillBudgetSessionID)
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

func seedCopilotSkillBudgetSession(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "copilot-skill-budget-task", Title: "Copilot skill budget warning",
	}); err != nil {
		t.Fatalf("create warning task: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                 copilotSkillBudgetSessionID,
		TaskID:             "copilot-skill-budget-task",
		QueueIncarnationID: "copilot-skill-budget-incarnation",
		State:              models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("create warning session: %v", err)
	}
}

func copilotSkillBudgetDeliveryEvent(
	t *testing.T,
	sequence int64,
	receivedAt time.Time,
	text string,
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
		SessionID:         copilotSkillBudgetSessionID,
		IncarnationID:     "copilot-skill-budget-incarnation",
		HarnessGeneration: 1,
		StreamID:          "copilot-skill-budget-stream",
		Sequence:          sequence,
		EventType:         streams.EventTypeCopilotSkillBudgetWarning,
		Payload:           payload,
		ReceivedAt:        receivedAt,
	}
}

func TestCopilotSkillBudgetWarningProjectionRollbackRetries(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedCopilotSkillBudgetSession(t, repo)
	ctx := context.Background()
	receivedAt := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	event := copilotSkillBudgetDeliveryEvent(t, 1, receivedAt, copilotSkillBudgetFirstText)
	if inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 1); err != nil || !inserted {
		t.Fatalf("receive warning = %t, %v", inserted, err)
	}

	repo.agentDeliveryWarningProjectionFailpoint = func(point string) error {
		if point != "after_skill_budget_warning" {
			t.Fatalf("unexpected projection failpoint %q", point)
		}
		return errors.New("injected warning projection failure")
	}
	if _, err := repo.ProjectCopilotSkillBudgetWarningEvent(
		ctx, event, copilotManagedPluginsDeliveryEffect(event),
	); err == nil {
		t.Fatal("injected projection failure unexpectedly committed")
	}
	session, err := repo.GetTaskSession(ctx, copilotSkillBudgetSessionID)
	if err != nil {
		t.Fatalf("read session after rollback: %v", err)
	}
	if session.CopilotSkillBudgetWarningAt != nil || session.CopilotSkillBudgetWarningText != "" {
		t.Fatalf("rollback retained warning value: %+v", session)
	}
	cursor, err := repo.GetAgentDeliveryCursor(ctx, event.StreamID)
	if err != nil {
		t.Fatalf("read cursor after rollback: %v", err)
	}
	if cursor.ProjectedSequence != 0 {
		t.Fatalf("rollback advanced projected cursor to %d", cursor.ProjectedSequence)
	}

	repo.agentDeliveryWarningProjectionFailpoint = nil
	projection, err := repo.ProjectCopilotSkillBudgetWarningEvent(
		ctx, event, copilotManagedPluginsDeliveryEffect(event),
	)
	if err != nil {
		t.Fatalf("retry projection: %v", err)
	}
	assertSkillBudgetProjection(t, projection, true, receivedAt, copilotSkillBudgetFirstText, 0)
	assertSkillBudgetSession(t, repo, receivedAt, copilotSkillBudgetFirstText, 0)
	cursor, err = repo.GetAgentDeliveryCursor(ctx, event.StreamID)
	if err != nil {
		t.Fatalf("read cursor after retry: %v", err)
	}
	if cursor.ProjectedSequence != 1 {
		t.Fatalf("retry cursor projected sequence = %d, want 1", cursor.ProjectedSequence)
	}
}
