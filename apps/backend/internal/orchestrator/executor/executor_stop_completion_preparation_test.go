package executor

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSessionShutdownPrepareStopRefusesBusySessionLock(t *testing.T) {
	repo := newMockRepository()
	session := &models.TaskSession{
		ID: "session-stop-busy", TaskID: "task-stop-busy",
		State: models.TaskSessionStateRunning,
	}
	repo.sessions[session.ID] = session
	var transitions atomic.Int32
	repo.updateTaskSessionStateFunc = func(context.Context, string, models.TaskSessionState, string) error {
		transitions.Add(1)
		return nil
	}
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-stop-busy", nil
		},
	}
	exec := newTestExecutor(t, manager, repo)
	sessionLock := exec.getSessionLock(session.ID)
	sessionLock.Lock()
	defer sessionLock.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	plan, err := exec.PrepareSessionStopWithIdentity(ctx, session.ID, "busy stop", true, nil)
	if time.Since(started) > time.Second {
		t.Fatal("stop preparation blocked after the request budget expired")
	}
	if plan != nil {
		t.Fatalf("stop plan while lock unavailable = %+v, want nil", plan)
	}
	if !errors.Is(err, ErrSessionStopBusy) || !errors.Is(err, context.Canceled) {
		t.Fatalf("stop preparation error = %v, want ErrSessionStopBusy wrapping context canceled", err)
	}
	if transitions.Load() != 0 {
		t.Fatalf("state transitions while lock unavailable = %d, want 0", transitions.Load())
	}
}

func TestSessionShutdownPrepareStopReleasesOwnedClaimOnTransitionFailure(t *testing.T) {
	repo := newMockRepository()
	session := &models.TaskSession{
		ID: "session-stop-rollback", TaskID: "task-stop-rollback",
		State: models.TaskSessionStateRunning,
	}
	repo.sessions[session.ID] = session
	writeErr := errors.New("cancel state write failed")
	repo.updateTaskSessionStateFunc = func(context.Context, string, models.TaskSessionState, string) error {
		return writeErr
	}
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-stop-rollback", nil
		},
	}
	exec := newTestExecutor(t, manager, repo)
	var rollbacks atomic.Int32
	exec.SetOnExecutionStopOwnerRegistration(func(sessionID, executionID string, force bool) func() {
		if sessionID != session.ID || executionID != "execution-stop-rollback" || !force {
			t.Fatalf("stop owner registration = (%q, %q, %v)", sessionID, executionID, force)
		}
		return func() { rollbacks.Add(1) }
	})

	plan, err := exec.PrepareSessionStopWithIdentity(
		context.Background(), session.ID, "failed stop", true, nil,
	)
	if plan != nil {
		t.Fatalf("stop plan after state failure = %+v, want nil", plan)
	}
	if !errors.Is(err, writeErr) {
		t.Fatalf("stop preparation error = %v, want %v", err, writeErr)
	}
	if rollbacks.Load() != 1 {
		t.Fatalf("stop-owner rollback calls = %d, want 1", rollbacks.Load())
	}
}
