package backendapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/inbox"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func newInboxServiceRepository(t *testing.T) (*sqlite.Repository, *sqlx.DB) {
	t.Helper()
	connection, err := db.OpenSQLite(filepath.Join(t.TempDir(), "inbox.sqlite"))
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	sqliteDB := sqlx.NewDb(connection, "sqlite3")
	repo, err := sqlite.NewWithDB(sqliteDB, sqliteDB, nil)
	if err != nil {
		t.Fatalf("create task repository: %v", err)
	}
	t.Cleanup(func() { _ = sqliteDB.Close() })
	return repo, sqliteDB
}

func createInboxTaskSessionTurn(t *testing.T, repo *sqlite.Repository, taskID, sessionID, workspaceID, turnID string, sessionState models.TaskSessionState, at time.Time) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, Title: taskID, WorkspaceID: workspaceID}); err != nil {
		t.Fatalf("create task %s: %v", taskID, err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID, State: sessionState}); err != nil {
		t.Fatalf("create session %s: %v", sessionID, err)
	}
	if err := repo.CreateTurn(ctx, &models.Turn{ID: turnID, TaskID: taskID, TaskSessionID: sessionID, StartedAt: at, CreatedAt: at}); err != nil {
		t.Fatalf("create turn %s: %v", turnID, err)
	}
}

func createInboxMessage(t *testing.T, repo *sqlite.Repository, id, taskID, sessionID, turnID string, kind models.MessageType, metadata map[string]interface{}, at time.Time) {
	t.Helper()
	if err := repo.CreateMessage(context.Background(), &models.Message{
		ID: id, TaskID: taskID, TaskSessionID: sessionID, TurnID: turnID,
		AuthorType: models.MessageAuthorAgent, Type: kind, Metadata: metadata, Content: id, CreatedAt: at,
	}); err != nil {
		t.Fatalf("create message %s: %v", id, err)
	}
}

type inboxRepositoryAdapter struct{ *sqlite.Repository }

func (a inboxRepositoryAdapter) ListPendingInteractions(ctx context.Context, filter models.PendingInteractionFilter) ([]*models.Interaction, error) {
	messages, err := a.Repository.ListPendingInteractions(ctx, filter)
	if err != nil {
		return nil, err
	}
	interactions := make([]*models.Interaction, 0, len(messages))
	for _, message := range messages {
		pendingID, _ := message.Metadata["pending_id"].(string)
		requestID, _ := message.Metadata["request_id"].(string)
		interactions = append(interactions, &models.Interaction{
			ID: pendingID, Kind: models.InteractionKindPermission, TaskID: message.TaskID,
			SessionID: message.TaskSessionID, RequestID: requestID, CreatedAt: message.CreatedAt,
		})
	}
	return interactions, nil
}

func TestInboxServiceUsesSQLiteSourcesAndExcludesArchivedAndBlockedFailures(t *testing.T) {
	repo, sqlDB := newInboxServiceRepository(t)
	ctx := context.Background()
	base := time.Now().UTC().Add(-2 * time.Hour)
	for _, id := range []string{"workspace-inbox", "workspace-other"} {
		if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: id, Name: id}); err != nil {
			t.Fatalf("create workspace %s: %v", id, err)
		}
	}

	createInboxTaskSessionTurn(t, repo, "task-question", "session-question", "workspace-inbox", "turn-question", models.TaskSessionStateWaitingForInput, base.Add(time.Minute))
	createInboxMessage(t, repo, "message-question", "task-question", "session-question", "turn-question", models.MessageTypeClarificationRequest,
		map[string]interface{}{"pending_id": "pending-question", "question_id": "q1", "status": "pending"}, base.Add(time.Minute))
	createInboxMessage(t, repo, "message-question-hidden", "task-question", "session-question", "turn-question", models.MessageTypeClarificationRequest,
		map[string]interface{}{"pending_id": "pending-question-hidden", "question_id": "q1", "status": "pending"}, base.Add(time.Minute))
	createInboxMessage(t, repo, "message-parent-question", "task-question", "session-question", "turn-question", models.MessageTypeClarificationRequest,
		map[string]interface{}{"pending_id": "pending-parent-question", "question_id": "q1", "status": "pending", "parent_question": true}, base.Add(time.Minute))
	snoozeUntil := time.Now().Add(time.Hour)
	if err := repo.UpsertClarificationInboxSidecar(ctx, "operator", "pending-question-hidden", models.ClarificationSidecarSnoozed, &snoozeUntil, base); err != nil {
		t.Fatalf("snooze question before Inbox read: %v", err)
	}

	if err := repo.CreateTask(ctx, &models.Task{ID: "task-failed-blocked", Title: "task-failed-blocked", WorkspaceID: "workspace-inbox", State: v1.TaskStateFailed}); err != nil {
		t.Fatalf("create failed permission task: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-permission", TaskID: "task-failed-blocked", State: models.TaskSessionStateWaitingForInput}); err != nil {
		t.Fatalf("create permission session: %v", err)
	}
	if err := repo.CreateTurn(ctx, &models.Turn{ID: "turn-permission", TaskID: "task-failed-blocked", TaskSessionID: "session-permission", StartedAt: base.Add(2 * time.Minute), CreatedAt: base.Add(2 * time.Minute)}); err != nil {
		t.Fatalf("create permission turn: %v", err)
	}
	createInboxMessage(t, repo, "message-permission", "task-failed-blocked", "session-permission", "turn-permission", models.MessageTypePermissionRequest,
		map[string]interface{}{"pending_id": "pending-permission", "request_id": "request-permission"}, base.Add(2*time.Minute))
	failureAt := base.Add(3 * time.Minute)
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-failed-blocked", TaskID: "task-failed-blocked", IsPrimary: true,
		State: models.TaskSessionStateFailed, StartedAt: base, CompletedAt: &failureAt, ErrorMessage: "worker failed",
	}); err != nil {
		t.Fatalf("create blocked failure session: %v", err)
	}

	createInboxTaskSessionTurn(t, repo, "task-recovery", "session-recovery", "workspace-inbox", "turn-recovery", models.TaskSessionStateWaitingForInput, base)
	var incarnation string
	if err := sqlDB.GetContext(ctx, &incarnation, sqlDB.Rebind(`SELECT COALESCE(NULLIF(queue_incarnation_id, ''), id) FROM task_sessions WHERE id = ?`), "session-recovery"); err != nil {
		t.Fatalf("read recovery incarnation: %v", err)
	}
	for generation := int64(1); generation <= 2; generation++ {
		if _, err := sqlDB.ExecContext(ctx, sqlDB.Rebind(`
			INSERT INTO harness_session_generations (session_id, incarnation_id, generation, native_session_id, created_at, committed_at)
			VALUES (?, ?, ?, 'native', ?, ?)`), "session-recovery", incarnation, generation, base, base); err != nil {
			t.Fatalf("insert recovery generation %d: %v", generation, err)
		}
	}
	if _, err := sqlDB.ExecContext(ctx, sqlDB.Rebind(`
		INSERT INTO session_recovery_blocks (id, session_id, incarnation_id, expected_generation, reason, state, created_at, updated_at)
		VALUES ('block-recovery', 'session-recovery', ?, 2, 'restart', ?, ?, ?)`), incarnation, models.RecoveryBlockOpen, base, base); err != nil {
		t.Fatalf("insert recovery block: %v", err)
	}

	if err := repo.CreateTask(ctx, &models.Task{ID: "task-failed", Title: "task-failed", WorkspaceID: "workspace-inbox", State: v1.TaskStateFailed}); err != nil {
		t.Fatalf("create failed task: %v", err)
	}
	failureAt = base.Add(4 * time.Minute)
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-failed", TaskID: "task-failed", IsPrimary: true, State: models.TaskSessionStateFailed,
		StartedAt: base, CompletedAt: &failureAt, ErrorMessage: "worker failed",
	}); err != nil {
		t.Fatalf("create failure session: %v", err)
	}

	createInboxTaskSessionTurn(t, repo, "task-unanswered", "session-unanswered", "workspace-inbox", "turn-question-old", models.TaskSessionStateWaitingForInput, base.Add(5*time.Minute))
	createInboxMessage(t, repo, "message-unanswered", "task-unanswered", "session-unanswered", "turn-question-old", models.MessageTypeClarificationRequest,
		map[string]interface{}{"pending_id": "pending-unanswered", "question_id": "q1", "status": "pending"}, base.Add(5*time.Minute))
	if err := repo.CreateTurn(ctx, &models.Turn{ID: "turn-question-new", TaskID: "task-unanswered", TaskSessionID: "session-unanswered", StartedAt: base.Add(6 * time.Minute), CreatedAt: base.Add(6 * time.Minute)}); err != nil {
		t.Fatalf("create newer unanswered turn: %v", err)
	}
	createInboxMessage(t, repo, "message-unanswered-new", "task-unanswered", "session-unanswered", "turn-question-new", models.MessageTypeMessage, nil, base.Add(6*time.Minute))

	createInboxTaskSessionTurn(t, repo, "task-archived", "session-archived", "workspace-inbox", "turn-archived", models.TaskSessionStateWaitingForInput, base.Add(-time.Minute))
	if err := repo.ArchiveTask(ctx, "task-archived"); err != nil {
		t.Fatalf("archive task: %v", err)
	}
	createInboxTaskSessionTurn(t, repo, "task-archived-recovery", "session-archived-recovery", "workspace-inbox", "turn-archived-recovery", models.TaskSessionStateWaitingForInput, base.Add(-2*time.Minute))
	if err := repo.ArchiveTask(ctx, "task-archived-recovery"); err != nil {
		t.Fatalf("archive recovery task: %v", err)
	}
	var archivedIncarnation string
	if err := sqlDB.GetContext(ctx, &archivedIncarnation, sqlDB.Rebind(`SELECT COALESCE(NULLIF(queue_incarnation_id, ''), id) FROM task_sessions WHERE id = ?`), "session-archived-recovery"); err != nil {
		t.Fatalf("read archived recovery incarnation: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, sqlDB.Rebind(`
		INSERT INTO harness_session_generations (session_id, incarnation_id, generation, native_session_id, created_at, committed_at)
		VALUES (?, ?, 1, 'native', ?, ?)`), "session-archived-recovery", archivedIncarnation, base, base); err != nil {
		t.Fatalf("insert archived recovery generation: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, sqlDB.Rebind(`
		INSERT INTO session_recovery_blocks (id, session_id, incarnation_id, expected_generation, reason, state, created_at, updated_at)
		VALUES ('block-archived-recovery', 'session-archived-recovery', ?, 1, 'restart', ?, ?, ?)`), archivedIncarnation, models.RecoveryBlockOpen, base, base); err != nil {
		t.Fatalf("insert archived recovery block: %v", err)
	}
	createInboxTaskSessionTurn(t, repo, "task-other-workspace", "session-other", "workspace-other", "turn-other", models.TaskSessionStateWaitingForInput, base)
	createInboxMessage(t, repo, "message-other", "task-other-workspace", "session-other", "turn-other", models.MessageTypeClarificationRequest,
		map[string]interface{}{"pending_id": "pending-other", "question_id": "q1", "status": "pending"}, base)

	reader := inboxRepositoryAdapter{Repository: repo}
	service := inbox.NewService(reader, reader)
	got := service.List(ctx, "workspace-inbox", "operator")
	for _, source := range []string{"questions", "permissions", "recovery", "failed", "unanswered"} {
		if got.Sources[source].Status != "ok" {
			t.Fatalf("source %q = %+v, want available", source, got.Sources[source])
		}
	}
	want := []struct{ kind, key string }{
		{"recovery", "block-recovery"},
		{"question", "pending-question"},
		{"permission", "session-permission:request-permission"},
		{"failed", "task-failed"},
		{"unanswered", "pending-unanswered"},
	}
	if len(got.Items) != len(want) {
		t.Fatalf("items = %+v, want one item from every source with one blocked/archived item excluded", got.Items)
	}
	if got.HiddenTotal != 1 || got.NextWakeAt == nil || !got.NextWakeAt.Equal(snoozeUntil) {
		t.Fatalf("hidden total / next wake = %d / %v, want one snoozed question and its wake time", got.HiddenTotal, got.NextWakeAt)
	}
	for i, item := range got.Items {
		if item.Kind != want[i].kind || item.Key != want[i].key {
			t.Fatalf("item %d = (%s, %s), want (%s, %s); items = %+v", i, item.Kind, item.Key, want[i].kind, want[i].key, got.Items)
		}
		if item.Key == "pending-question-hidden" || item.Key == "pending-parent-question" || item.Key == "block-archived-recovery" {
			t.Fatalf("Inbox included hidden, parent-question, or archived recovery item: %+v", item)
		}
	}

	now := time.Now().UTC()
	if err := service.HideItem(ctx, "operator", "workspace-inbox", "question", "pending-question", "", "dismissed", "", now); err != nil {
		t.Fatalf("dismiss question through unified Inbox service: %v", err)
	}
	states, err := repo.GetClarificationInboxSidecarStates(ctx, "operator", []string{"pending-question"})
	if err != nil || states["pending-question"].State != models.ClarificationSidecarDismissed {
		t.Fatalf("legacy question sidecar state = %+v, err=%v; want persisted dismissal", states, err)
	}
	if err := service.HideItem(ctx, "operator", "workspace-inbox", "unanswered", "pending-unanswered", "", "snoozed", "1h", now); err != nil {
		t.Fatalf("snooze unanswered question through unified Inbox service: %v", err)
	}
	states, err = repo.GetClarificationInboxSidecarStates(ctx, "operator", []string{"pending-question", "pending-unanswered"})
	if err != nil || states["pending-unanswered"].State != models.ClarificationSidecarSnoozed {
		t.Fatalf("legacy unanswered sidecar state = %+v, err=%v; want persisted snooze", states, err)
	}
	if err := service.RestoreItem(ctx, "operator", "workspace-inbox", "question", "pending-question"); err != nil {
		t.Fatalf("restore dismissed question: %v", err)
	}
	states, err = repo.GetClarificationInboxSidecarStates(ctx, "operator", []string{"pending-question"})
	if err != nil || len(states) != 0 {
		t.Fatalf("legacy question sidecar after restore = %+v, err=%v; want no row", states, err)
	}
}
