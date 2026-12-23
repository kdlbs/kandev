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
}

func (w *placementCheckingWriter) UpsertExecutorRunning(_ context.Context, running *models.ExecutorRunning) error {
	if running.ExpectedWorkspaceID != w.taskWorkspaceID {
		return fmt.Errorf("%w: prepared for %q", repoerrors.ErrTaskRepositoryPlacementChanged, running.ExpectedWorkspaceID)
	}
	return nil
}

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8
func TestTransferRepositoryFenceStopsWorkspaceExecutionPreparedForSource(t *testing.T) {
	for _, tc := range []struct {
		name, taskWorkspaceID string
		stale                 bool
	}{
		{"task moved during creation", "ws-destination", true},
		{"task still in place", "ws-source", false},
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
			mgr.SetExecutorRunningWriter(&placementCheckingWriter{taskWorkspaceID: tc.taskWorkspaceID})

			_, err := mgr.GetOrEnsureExecution(context.Background(), "session")
			if errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) != tc.stale {
				t.Fatalf("GetOrEnsureExecution error = %v, stale = %v", err, tc.stale)
			}
			_, registered := mgr.executionStore.GetBySessionID("session")
			if stopped := backend.stopCount.Load() == 1; stopped != tc.stale || registered == tc.stale {
				t.Fatalf("instance stopped = %v, registered = %v; want stale = %v", stopped, registered, tc.stale)
			}
		})
	}
}
