package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// placementCheckingWriter applies the store's registration rule for a task that
// moved while its workspace execution was being created.
type placementCheckingWriter struct {
	launchRegistrationWriter
	taskWorkspaceID string
	// moveDuringCreation lets a stale creation past admission, as an expired
	// reservation would.
	moveDuringCreation bool
	admitted           int
}

func (w *placementCheckingWriter) UpsertExecutorRunning(_ context.Context, running *models.ExecutorRunning) error {
	if running.ExpectedWorkspaceID != w.taskWorkspaceID {
		return fmt.Errorf("%w: prepared for %q", repoerrors.ErrTaskRepositoryPlacementChanged, running.ExpectedWorkspaceID)
	}
	return nil
}

func (w *placementCheckingWriter) AdmitRuntimeCreation(
	ctx context.Context, _, _, expectedWorkspaceID string,
) (context.Context, func(context.Context) error, error) {
	if !w.moveDuringCreation && expectedWorkspaceID != w.taskWorkspaceID {
		return nil, nil, fmt.Errorf("%w: prepared for %q", repoerrors.ErrTaskRepositoryPlacementChanged, expectedWorkspaceID)
	}
	w.admitted++
	return ctx, func(context.Context) error { w.admitted--; return nil }, nil
}

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8
func TestTransferRepositoryFenceStopsWorkspaceExecutionPreparedForSource(t *testing.T) {
	for _, tc := range []struct {
		name, taskWorkspaceID string
		duringCreation, stale bool
	}{
		{"task moved before creation", "ws-destination", false, true},
		{"task moved during creation", "ws-destination", true, true},
		{"task still in place", "ws-source", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr, backend := newEnvironmentExecutionTestManager(t, &mockWorkspaceInfoProvider{
				infos: map[string]*WorkspaceInfo{"session": {
					TaskID: "task", SessionID: "session", TaskEnvironmentID: "env", WorkspaceID: "ws-source",
					WorkspacePath: "/workspace/task", AgentID: "auggie",
				}},
			})
			mgr.SetExecutorProfileReader(&fakeExecutorProfileReader{
				session: &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateWaitingForInput},
				env:     &models.TaskEnvironment{ID: "env", TaskID: "task", Status: models.TaskEnvironmentStatusStopped},
			})
			writer := &placementCheckingWriter{taskWorkspaceID: tc.taskWorkspaceID, moveDuringCreation: tc.duringCreation}
			mgr.SetExecutorRunningWriter(writer)

			_, err := mgr.GetOrEnsureExecution(context.Background(), "session")
			if errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) != tc.stale {
				t.Fatalf("GetOrEnsureExecution error = %v, stale = %v", err, tc.stale)
			}
			_, registered := mgr.executionStore.GetBySessionID("session")
			if stopped := backend.stopCount.Load() == 1; stopped != tc.duringCreation || registered == tc.stale {
				t.Fatalf("instance stopped = %v, registered = %v; want %+v", stopped, registered, tc)
			}
			if created := backend.createCount.Load() > 0; created == (tc.stale && !tc.duringCreation) {
				t.Fatalf("instance created = %v; want %+v", created, tc)
			}
			if writer.admitted != 0 {
				t.Fatalf("%d runtime creations were not released", writer.admitted)
			}
		})
	}
}

// The task moves after the access check, before its workspace is read.
func TestWorkspaceExecutionChecksAccessUnderItsReservation(t *testing.T) {
	mgr, backend := newEnvironmentExecutionTestManager(t, &mockWorkspaceInfoProvider{
		infos: map[string]*WorkspaceInfo{"session": {
			TaskID: "task", SessionID: "session", TaskEnvironmentID: "env", WorkspaceID: "ws-destination",
			WorkspacePath: "/workspace/task", AgentID: "auggie",
		}},
	})
	mgr.SetExecutorProfileReader(&fakeExecutorProfileReader{
		session: &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateWaitingForInput},
		env:     &models.TaskEnvironment{ID: "env", TaskID: "task", Status: models.TaskEnvironmentStatusStopped},
	})
	writer := &placementCheckingWriter{taskWorkspaceID: "ws-destination"}
	mgr.SetExecutorRunningWriter(writer)
	denied := errors.New("no access to the destination")
	mgr.sessionExecCheck = func(context.Context, string) error {
		if writer.admitted > 0 {
			return denied
		}
		return nil
	}
	if _, err := mgr.GetOrEnsureExecution(context.Background(), "session"); !errors.Is(err, denied) {
		t.Fatalf("GetOrEnsureExecution = %v, want the refused access", err)
	}
	if backend.createCount.Load() != 0 || writer.admitted != 0 {
		t.Fatalf("created %d instances, %d reservations left", backend.createCount.Load(), writer.admitted)
	}
}
