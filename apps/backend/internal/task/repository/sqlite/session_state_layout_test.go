package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func createStateLayoutTestSession(t *testing.T, repo *Repository, sessionID string) *models.TaskSession {
	t.Helper()
	ctx := context.Background()
	taskID := "task-" + sessionID
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, Title: "state layout"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	session := &models.TaskSession{
		ID:                sessionID,
		TaskID:            taskID,
		TaskEnvironmentID: "env-" + sessionID,
		State:             models.TaskSessionStateCreated,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyAgentStartAttemptID: "attempt-" + sessionID,
		},
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	return session
}

func TestSessionStateLayoutHistoricalRowsStayNullAndNewRowsStayEmpty(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	session := createStateLayoutTestSession(t, repo, "session-layout-empty")

	var stored interface{}
	if err := repo.db.QueryRowContext(ctx,
		repo.db.Rebind(`SELECT state_layout FROM task_sessions WHERE id = ?`), session.ID,
	).Scan(&stored); err != nil {
		t.Fatalf("read state_layout: %v", err)
	}
	if stored != "" {
		t.Fatalf("new unpinned state_layout = %#v, want explicit empty", stored)
	}

	loaded, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if !loaded.StateLayoutKnown || loaded.StateLayout != "" {
		t.Fatalf("loaded layout = %q known=%v", loaded.StateLayout, loaded.StateLayoutKnown)
	}

	if _, err := repo.db.ExecContext(ctx,
		repo.db.Rebind(`UPDATE task_sessions SET state_layout = NULL WHERE id = ?`), session.ID,
	); err != nil {
		t.Fatalf("clear state_layout: %v", err)
	}
	historical, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession historical: %v", err)
	}
	if historical.StateLayoutKnown {
		t.Fatal("NULL state_layout was reported as known")
	}
}

func TestSessionStateLayoutPinIsConditionalAndRepeatable(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	session := createStateLayoutTestSession(t, repo, "session-layout-pin")
	pin := models.TaskSessionStateLayoutPin{
		SessionID:      session.ID,
		Layout:         models.TaskSessionStateLayoutDurableStateV1,
		ExpectedState:  models.TaskSessionStateCreated,
		StartAttemptID: session.Metadata[models.SessionMetaKeyAgentStartAttemptID].(string),
		EnvironmentID:  session.TaskEnvironmentID,
		IncarnationID:  session.QueueIncarnationID,
	}

	pinned, err := repo.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, pin)
	if err != nil || !pinned {
		t.Fatalf("first pin = %v, %v", pinned, err)
	}
	pinned, err = repo.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, pin)
	if err != nil || !pinned {
		t.Fatalf("repeated pin = %v, %v", pinned, err)
	}

	conflict := pin
	conflict.Layout = models.TaskSessionStateLayoutEphemeralHomeOnly
	if _, err := repo.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, conflict); !errors.Is(err, models.ErrTaskSessionStateLayoutConflict) {
		t.Fatalf("conflicting pin error = %v", err)
	}

	stale := pin
	stale.StartAttemptID = "attempt-replaced"
	if _, err := repo.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, stale); !errors.Is(err, models.ErrTaskSessionStateLayoutStale) {
		t.Fatalf("stale pin error = %v", err)
	}

	loaded, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if !loaded.StateLayoutKnown || loaded.StateLayout != models.TaskSessionStateLayoutDurableStateV1 {
		t.Fatalf("persisted layout = %q known=%v", loaded.StateLayout, loaded.StateLayoutKnown)
	}
}

func TestSessionStateLayoutGenericUpdateKeepsEstablishedPin(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	session := createStateLayoutTestSession(t, repo, "session-layout-update")
	if _, err := repo.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, models.TaskSessionStateLayoutPin{
		SessionID:      session.ID,
		Layout:         models.TaskSessionStateLayoutDurableStateV1,
		ExpectedState:  models.TaskSessionStateCreated,
		StartAttemptID: session.Metadata[models.SessionMetaKeyAgentStartAttemptID].(string),
		EnvironmentID:  session.TaskEnvironmentID,
		IncarnationID:  session.QueueIncarnationID,
	}); err != nil {
		t.Fatalf("pin: %v", err)
	}

	stale, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	// A stale snapshot that was read before the pin carries the explicit
	// known-empty value a fresh row starts with.
	stale.StateLayout = ""
	stale.StateLayoutKnown = true
	stale.ErrorMessage = "updated"
	if err := repo.UpdateTaskSession(ctx, stale); err != nil {
		t.Fatalf("UpdateTaskSession: %v", err)
	}
	loaded, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession after update: %v", err)
	}
	if loaded.StateLayout != models.TaskSessionStateLayoutDurableStateV1 {
		t.Fatalf("generic update clobbered pin: %q", loaded.StateLayout)
	}
}
