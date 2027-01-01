package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

const noticeVisibilitySessionID = "startup-model-notice-session"

func TestSessionNoticeVisibility(t *testing.T) {
	for name, open := range map[string]func(*testing.T) *Repository{
		"sqlite": newRepoForSessionTests, "postgres": openPostgresRepo,
	} {
		t.Run(name, func(t *testing.T) {
			repo := open(t)
			seedNoticeVisibilitySession(t, repo)
			ctx := context.Background()
			at := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

			ordinary := projectNoticeVisibilityEvent(t, repo, 1, at, "Provider advisory",
				models.SessionNoticeVisibilityDecision{})
			require.True(t, ordinary.Changed)
			require.False(t, ordinary.Withheld)
			assertVisibleNoticeTitles(t, repo, []string{"Provider advisory"})

			pending := projectNoticeVisibilityEvent(t, repo, 2, at.Add(time.Second),
				"Recorded with another model", models.SessionNoticeVisibilityDecision{
					Pending: true, AttemptKey: "attempt-1", RecordedModel: "gpt-6.2-sol",
				})
			require.True(t, pending.Withheld)
			require.False(t, pending.Changed)
			assertVisibleNoticeTitles(t, repo, []string{"Provider advisory"})
			require.True(t, deliveryNoticeKeyStored(t, repo, "startup-model-notice-stream", 2),
				"pending rows must keep their retention proof")

			// Another attempt cannot resolve this occurrence.
			exposed, err := repo.ResolveSessionNoticeAttempt(ctx, noticeVisibilitySessionID,
				"attempt-other", "gpt-6.2-sol", "gpt-6.2-sol")
			require.NoError(t, err)
			require.Empty(t, exposed)
			assertVisibleNoticeTitles(t, repo, []string{"Provider advisory"})

			// Matching confirmation suppresses the occurrence without rewriting
			// its receipt.
			exposed, err = repo.ResolveSessionNoticeAttempt(ctx, noticeVisibilitySessionID,
				"attempt-1", "gpt-6.2-sol", "gpt-6.2-sol")
			require.NoError(t, err)
			require.Empty(t, exposed)
			assertVisibleNoticeTitles(t, repo, []string{"Provider advisory"})
			assertNoticeReceiptPreserved(t, repo, pending.Notice.Key, pending.Notice.FirstAt)

			// Idempotent re-resolution keeps the decision.
			exposed, err = repo.ResolveSessionNoticeAttempt(ctx, noticeVisibilitySessionID,
				"attempt-1", "gpt-6.2-sol", "gpt-6.2-sol")
			require.NoError(t, err)
			require.Empty(t, exposed)
			assertVisibleNoticeTitles(t, repo, []string{"Provider advisory"})

			// A different recorded model cannot borrow another attempt's proof.
			different := projectNoticeVisibilityEvent(t, repo, 3, at.Add(2*time.Second),
				"Recorded with another model", models.SessionNoticeVisibilityDecision{
					Pending: true, AttemptKey: "attempt-2", RecordedModel: "gpt-6.1-sol",
				})
			exposed, err = repo.ResolveSessionNoticeAttempt(ctx, noticeVisibilitySessionID,
				"attempt-2", "gpt-6.2-sol", "gpt-6.2-sol")
			require.NoError(t, err)
			require.Len(t, exposed, 1)
			require.Equal(t, different.Notice.Key, exposed[0].Key)
			assertVisibleNoticeTitles(t, repo, []string{"Provider advisory", "Recorded with another model"})

			// Equal-text occurrences stay independent: one suppressed and one
			// exposed.
			hidden := projectNoticeVisibilityEvent(t, repo, 4, at.Add(3*time.Second),
				"Same text", models.SessionNoticeVisibilityDecision{
					Pending: true, AttemptKey: "attempt-3", RecordedModel: "gpt-6.2-sol",
				})
			visible := projectNoticeVisibilityEvent(t, repo, 5, at.Add(4*time.Second),
				"Same text", models.SessionNoticeVisibilityDecision{
					Pending: true, AttemptKey: "attempt-4", RecordedModel: "gpt-6.2-sol",
				})
			_, err = repo.ResolveSessionNoticeAttempt(ctx, noticeVisibilitySessionID,
				"attempt-3", "gpt-6.2-sol", "gpt-6.2-sol")
			require.NoError(t, err)
			exposed, err = repo.ResolveSessionNoticeAttempt(ctx, noticeVisibilitySessionID,
				"attempt-4", "gpt-6.1-sol", "gpt-6.1-sol")
			require.NoError(t, err)
			require.Len(t, exposed, 1)
			require.Equal(t, visible.Notice.Key, exposed[0].Key)
			require.NotEqual(t, hidden.Notice.Key, visible.Notice.Key)

			// Abandoned pending rows become visible once for the surviving
			// session.
			abandoned := projectNoticeVisibilityEvent(t, repo, 6, at.Add(5*time.Second),
				"Unresolved startup", models.SessionNoticeVisibilityDecision{
					Pending: true, AttemptKey: "attempt-5", RecordedModel: "gpt-6.2-sol",
				})
			require.True(t, abandoned.Withheld)
			require.NoError(t, repo.recoverPendingSessionNotices())
			assertVisibleNoticeTitles(t, repo, []string{
				"Provider advisory", "Recorded with another model", "Same text", "Unresolved startup",
			})

			// Session deletion removes suppressed and visible rows with it.
			require.NoError(t, repo.DeleteTaskSession(ctx, &models.TaskSession{
				ID: noticeVisibilitySessionID, TaskID: "startup-model-notice-task",
				QueueIncarnationID: "startup-model-notice-incarnation",
			}))
			notices, err := repo.ListTaskSessionNotices(ctx, noticeVisibilitySessionID)
			require.NoError(t, err)
			require.Empty(t, notices)
		})
	}
}

func TestSessionNoticeVisibilityUpgradeKeepsLegacyRows(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedNoticeVisibilitySession(t, repo)
	ctx := context.Background()
	at := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	_, err := repo.ReceiveAgentDeliveryEvent(ctx,
		noticeVisibilityEvent(t, 1, at, "Legacy advisory"), 1)
	require.NoError(t, err)

	// Simulate the pre-visibility schema with an already committed row.
	for _, column := range []string{"visibility", "pending_attempt", "pending_recorded_model"} {
		_, err := repo.db.ExecContext(ctx,
			`ALTER TABLE task_session_notices DROP COLUMN `+column)
		require.NoError(t, err)
	}
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`
		INSERT INTO task_session_notices(session_id, `+sessionNoticeColumns+`)
		VALUES (?, 'receipt:startup-model-notice-stream:0000000000000000001',
		        'codex-acp', '', 'warning', 'Legacy advisory', '', ?, 0)`),
		noticeVisibilitySessionID, at)
	require.NoError(t, err)

	require.NoError(t, repo.initSessionNoticeSchema())
	assertVisibleNoticeTitles(t, repo, []string{"Legacy advisory"})
}

func TestSessionNoticeVisibilityRollbackKeepsPendingWithheld(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedNoticeVisibilitySession(t, repo)
	ctx := context.Background()
	at := time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)
	event := noticeVisibilityEvent(t, 1, at, "Startup model warning")
	_, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 1)
	require.NoError(t, err)
	repo.agentDeliveryWarningProjectionFailpoint = func(string) error {
		return fmt.Errorf("injected notice projection failure")
	}
	_, err = repo.ProjectSessionNoticeEventWithVisibility(ctx, event,
		noticeVisibilityDeliveryEffect(event), models.SessionNoticeVisibilityDecision{
			Pending: true, AttemptKey: "attempt-1", RecordedModel: "gpt-6.2-sol",
		})
	require.Error(t, err)
	assertVisibleNoticeTitles(t, repo, nil)
	cursor, err := repo.GetAgentDeliveryCursor(ctx, event.StreamID)
	require.NoError(t, err)
	require.Zero(t, cursor.ProjectedSequence)

	repo.agentDeliveryWarningProjectionFailpoint = nil
	projection, err := repo.ProjectSessionNoticeEventWithVisibility(ctx, event,
		noticeVisibilityDeliveryEffect(event), models.SessionNoticeVisibilityDecision{
			Pending: true, AttemptKey: "attempt-1", RecordedModel: "gpt-6.2-sol",
		})
	require.NoError(t, err)
	require.True(t, projection.Withheld)
	require.False(t, projection.Changed)
}

func TestChildSessionNoticeSurvivesParentStartupSettlementAndReplay(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedNoticeVisibilitySession(t, repo)
	ctx := context.Background()
	at := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	const title = "Recorded with another model"

	root := noticeVisibilityEvent(t, 1, at, title)
	_, err := repo.ReceiveAgentDeliveryEvent(ctx, root, root.Sequence)
	require.NoError(t, err)
	rootProjection, err := repo.ProjectSessionNoticeEventWithVisibility(ctx, root,
		noticeVisibilityDeliveryEffect(root), models.SessionNoticeVisibilityDecision{
			Pending: true, AttemptKey: "root-attempt", RecordedModel: "gpt-6.3-astra",
		})
	require.NoError(t, err)
	require.True(t, rootProjection.Withheld)

	child := noticeVisibilityEvent(t, 2, at.Add(time.Second), title)
	var childEvent streams.AgentEvent
	require.NoError(t, json.Unmarshal(child.Payload, &childEvent))
	childEvent.ParentToolCallID = `"native-session":child-launch`
	childEvent.SessionNotice.StartupModel = &streams.SessionNoticeStartupModel{
		RecordedModel: "gpt-6.3-astra", StartingModel: "gpt-6.1-sol",
	}
	child.Payload, err = json.Marshal(childEvent)
	require.NoError(t, err)
	_, err = repo.ReceiveAgentDeliveryEvent(ctx, child, child.Sequence)
	require.NoError(t, err)
	childProjection, err := repo.ProjectSessionNoticeEvent(ctx, child, noticeVisibilityDeliveryEffect(child))
	require.NoError(t, err)
	require.True(t, childProjection.Changed)
	require.False(t, childProjection.Withheld)
	require.True(t, deliveryNoticeKeyStored(t, repo, child.StreamID, child.Sequence))
	assertVisibleNoticeTitles(t, repo, []string{title})

	var persistedPayload []byte
	require.NoError(t, repo.db.GetContext(ctx, &persistedPayload, repo.db.Rebind(`
		SELECT payload FROM agent_delivery_inbox WHERE stream_id = ? AND sequence = ?`),
		child.StreamID, child.Sequence))
	var persistedChild streams.AgentEvent
	require.NoError(t, json.Unmarshal(persistedPayload, &persistedChild))
	require.Equal(t, childEvent.ParentToolCallID, persistedChild.ParentToolCallID)
	require.Empty(t, persistedChild.OperationID)
	require.Equal(t, childEvent.SessionNotice.StartupModel, persistedChild.SessionNotice.StartupModel)

	exposed, err := repo.ResolveSessionNoticeAttempt(ctx, noticeVisibilitySessionID,
		"root-attempt", "gpt-6.3-astra", "gpt-6.3-astra")
	require.NoError(t, err)
	require.Empty(t, exposed, "the confirmed root warning stays hidden")
	assertVisibleNoticeTitles(t, repo, []string{title})

	_, err = repo.ReceiveAgentDeliveryEvent(ctx, child, child.Sequence)
	require.NoError(t, err)
	replayed, err := repo.ProjectSessionNoticeEvent(ctx, child, noticeVisibilityDeliveryEffect(child))
	require.NoError(t, err)
	require.False(t, replayed.Changed, "replaying the child receipt must not add another row")
	assertVisibleNoticeTitles(t, repo, []string{title})
}

func seedNoticeVisibilitySession(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "startup-model-notice-task", Title: "Startup model notices",
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                 noticeVisibilitySessionID,
		TaskID:             "startup-model-notice-task",
		QueueIncarnationID: "startup-model-notice-incarnation",
		State:              models.TaskSessionStateWaitingForInput,
	}))
}

func noticeVisibilityEvent(
	t *testing.T,
	sequence int64,
	at time.Time,
	title string,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(streams.AgentEvent{
		Type: streams.EventTypeSessionNotice,
		SessionNotice: &streams.SessionNotice{
			AgentType: "codex-acp", Severity: streams.SessionNoticeWarning, Title: title,
		},
	})
	require.NoError(t, err)
	return &models.AgentDeliveryEvent{
		SessionID:         noticeVisibilitySessionID,
		IncarnationID:     "startup-model-notice-incarnation",
		HarnessGeneration: 1,
		StreamID:          "startup-model-notice-stream",
		Sequence:          sequence,
		EventType:         streams.EventTypeSessionNotice,
		Payload:           payload,
		ReceivedAt:        at,
	}
}

func projectNoticeVisibilityEvent(
	t *testing.T,
	repo *Repository,
	sequence int64,
	at time.Time,
	title string,
	decision models.SessionNoticeVisibilityDecision,
) models.SessionNoticeProjection {
	t.Helper()
	ctx := context.Background()
	event := noticeVisibilityEvent(t, sequence, at, title)
	_, err := repo.ReceiveAgentDeliveryEvent(ctx, event, sequence)
	require.NoError(t, err)
	projection, err := repo.ProjectSessionNoticeEventWithVisibility(ctx, event,
		noticeVisibilityDeliveryEffect(event), decision)
	require.NoError(t, err)
	return projection
}

func noticeVisibilityDeliveryEffect(event *models.AgentDeliveryEvent) *models.AgentDeliveryEffect {
	return &models.AgentDeliveryEffect{
		EffectKey: "agent_delivery.event:" + event.StreamID + ":" +
			fmt.Sprintf("%019d", event.Sequence),
		StreamID: event.StreamID, Sequence: event.Sequence, EffectType: "agent_delivery.event",
		State: models.DeliveryEffectCompleted, CreatedAt: event.ReceivedAt, CompletedAt: &event.ReceivedAt,
	}
}

func assertVisibleNoticeTitles(t *testing.T, repo *Repository, want []string) {
	t.Helper()
	notices, err := repo.ListTaskSessionNotices(context.Background(), noticeVisibilitySessionID)
	require.NoError(t, err)
	bySession, err := repo.ListTaskSessionNoticesBySession(context.Background(),
		[]string{noticeVisibilitySessionID})
	require.NoError(t, err)
	actual := make([]string, 0, len(notices))
	for _, notice := range notices {
		actual = append(actual, notice.Title)
	}
	require.ElementsMatch(t, want, actual)
	require.Equal(t, notices, bySession[noticeVisibilitySessionID])
	if want == nil {
		require.NotContains(t, bySession, noticeVisibilitySessionID)
	}
}

func deliveryNoticeKeyStored(t *testing.T, repo *Repository, streamID string, sequence int64) bool {
	t.Helper()
	var key string
	err := repo.db.GetContext(context.Background(), &key, repo.db.Rebind(`
		SELECT session_notice_key FROM agent_delivery_inbox
		WHERE stream_id = ? AND sequence = ?`), streamID, sequence)
	require.NoError(t, err)
	return key != "" && key != sessionNoticeSkippedKey
}

func assertNoticeReceiptPreserved(t *testing.T, repo *Repository, key string, at time.Time) {
	t.Helper()
	var firstAt time.Time
	var title string
	err := repo.db.QueryRowxContext(context.Background(), repo.db.Rebind(`
		SELECT first_at, title FROM task_session_notices
		WHERE session_id = ? AND notice_key = ?`), noticeVisibilitySessionID, key).Scan(&firstAt, &title)
	require.NoError(t, err)
	require.True(t, firstAt.Equal(at))
	require.Equal(t, "Recorded with another model", title)
}
