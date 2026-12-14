package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

// TestPostgresSessionStateLayoutPinFencesOnStartAttempt exercises the real
// PostgreSQL metadata expression used by the pin predicate. Skips unless
// KANDEV_TEST_POSTGRES_DSN is set.
func TestPostgresSessionStateLayoutPinFencesOnStartAttempt(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	ctx := context.Background()
	const taskID = "task-state-layout-pg"
	const sessionID = "session-state-layout-pg"
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, Title: "state layout pg"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	session := &models.TaskSession{
		ID:                sessionID,
		TaskID:            taskID,
		TaskEnvironmentID: "env-state-layout-pg",
		State:             models.TaskSessionStateCreated,
		Metadata:          map[string]interface{}{models.SessionMetaKeyAgentStartAttemptID: "attempt-pg"},
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	pin := models.TaskSessionStateLayoutPin{
		SessionID:      sessionID,
		Layout:         models.TaskSessionStateLayoutDurableStateV1,
		ExpectedState:  models.TaskSessionStateCreated,
		StartAttemptID: "attempt-pg",
		EnvironmentID:  session.TaskEnvironmentID,
		IncarnationID:  session.QueueIncarnationID,
	}
	if pinned, err := repo.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, pin); err != nil || !pinned {
		t.Fatalf("pin = %v, %v", pinned, err)
	}
	loaded, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if !loaded.StateLayoutKnown || loaded.StateLayout != models.TaskSessionStateLayoutDurableStateV1 {
		t.Fatalf("read-back layout = %q known=%v", loaded.StateLayout, loaded.StateLayoutKnown)
	}
	stale := pin
	stale.StartAttemptID = "attempt-replaced"
	if _, err := repo.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, stale); !errors.Is(err, models.ErrTaskSessionStateLayoutStale) {
		t.Fatalf("stale PostgreSQL pin error = %v", err)
	}
}
