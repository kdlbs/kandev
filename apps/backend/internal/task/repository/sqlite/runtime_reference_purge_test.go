package sqlite

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
)

type runtimeRefGuard struct {
	released []string
}

func (g *runtimeRefGuard) BindExecutorIn(context.Context, *sqlx.Tx, string, string, map[string]string) error {
	return nil
}

func (g *runtimeRefGuard) ReleaseRuntimeIn(_ context.Context, _ *sqlx.Tx, sessionID string) error {
	g.released = append(g.released, sessionID)
	return nil
}

func seedRuntimeReferenceFixture(t *testing.T, taskID, sessionID string, withRunning bool) (*Repository, *models.TaskSession, *runtimeRefGuard) {
	t.Helper()
	repo := newRepoForArchiveTests(t, taskID)
	ctx := context.Background()
	seedLiveSessionForQueue(t, repo, sessionID, taskID)
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if withRunning {
		if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
			SessionID: sessionID, TaskID: taskID, ExecutorID: "executor-runtime-ref",
			Runtime: "ssh", AgentExecutionID: "execution-runtime-ref",
		}); err != nil {
			t.Fatalf("UpsertExecutorRunning: %v", err)
		}
	}
	guard := &runtimeRefGuard{}
	repo.SetExecutorBindingGuard(guard)
	return repo, session, guard
}

// @covers AC-SSH-TASKDIR-RECLAMATION-005.5
func TestDeleteTaskKeepsRuntimeReferenceWhileExecutorRunningRowExists(t *testing.T) {
	const taskID = "task-runtime-ref"
	const sessionID = "session-runtime-ref"
	repo, _, guard := seedRuntimeReferenceFixture(t, taskID, sessionID, true)
	ctx := context.Background()

	if err := repo.DeleteTask(ctx, taskID); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	if len(guard.released) != 0 {
		t.Fatalf("DeleteTask released runtime reference(s) %v while executors_running row still exists", guard.released)
	}
	if _, err := repo.GetExecutorRunningBySessionID(ctx, sessionID); err != nil {
		t.Fatalf("DeleteTask removed the retained executors_running row: %v", err)
	}

	// The durable cleanup job deletes the retained executor row only after the
	// remote stop succeeds; deleting the row must release the runtime reference.
	if err := repo.DeleteExecutorRunningBySessionID(ctx, sessionID); err != nil {
		t.Fatalf("DeleteExecutorRunningBySessionID: %v", err)
	}
	if len(guard.released) != 1 || guard.released[0] != sessionID {
		t.Fatalf("released after row deletion = %v, want [%s]", guard.released, sessionID)
	}
}

// @covers AC-SSH-TASKDIR-RECLAMATION-005.5
func TestDeleteTaskReleasesRuntimeReferenceWithoutExecutorRunningRow(t *testing.T) {
	const taskID = "task-runtime-ref-no-row"
	const sessionID = "session-runtime-ref-no-row"
	repo, _, guard := seedRuntimeReferenceFixture(t, taskID, sessionID, false)
	ctx := context.Background()

	if err := repo.DeleteTask(ctx, taskID); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	if len(guard.released) != 1 || guard.released[0] != sessionID {
		t.Fatalf("released without retained row = %v, want [%s]", guard.released, sessionID)
	}
}

// @covers AC-SSH-TASKDIR-RECLAMATION-005.5
func TestDeleteTaskSessionKeepsRuntimeReferenceWhileExecutorRunningRowExists(t *testing.T) {
	const taskID = "task-runtime-ref-session"
	const sessionID = "session-runtime-ref-session"
	repo, session, guard := seedRuntimeReferenceFixture(t, taskID, sessionID, true)
	ctx := context.Background()

	if err := repo.DeleteTaskSession(ctx, session); err != nil {
		t.Fatalf("DeleteTaskSession: %v", err)
	}
	if len(guard.released) != 0 {
		t.Fatalf("DeleteTaskSession released runtime reference(s) %v while executors_running row still exists", guard.released)
	}
	if _, err := repo.GetExecutorRunningBySessionID(ctx, sessionID); err != nil {
		t.Fatalf("DeleteTaskSession removed the retained executors_running row: %v", err)
	}
	if err := repo.DeleteExecutorRunningBySessionID(ctx, sessionID); err != nil {
		t.Fatalf("DeleteExecutorRunningBySessionID: %v", err)
	}
	if len(guard.released) != 1 || guard.released[0] != sessionID {
		t.Fatalf("released after row deletion = %v, want [%s]", guard.released, sessionID)
	}
}
