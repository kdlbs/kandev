package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type instanceTrackingExecutor struct {
	MockExecutor
	stopped []*ExecutorInstance
	err     error
}

func (e *instanceTrackingExecutor) StopInstance(_ context.Context, instance *ExecutorInstance, _ bool) error {
	e.stopped = append(e.stopped, instance)
	return e.err
}

type restartDockerStore struct {
	restartSSHInventoryStore
	owner       string
	envErr      error
	borrowed    bool
	borrowedErr error
}

func (s *restartDockerStore) GetTaskEnvironment(_ context.Context, id string) (*models.TaskEnvironment, error) {
	if s.envErr != nil {
		return nil, s.envErr
	}
	return &models.TaskEnvironment{ID: id, TaskID: s.owner}, nil
}

func (s *restartDockerStore) HasActiveTaskSessionsByTaskEnvironmentExcludingTask(
	context.Context, string, string,
) (bool, error) {
	return s.borrowed, s.borrowedErr
}

// A backend that ended without its shutdown path leaves an active row for a
// container no execution tracks.
//
// @covers AC-EXECUTORS-LOCAL-DOCKER-003.1
// @covers AC-EXECUTORS-LOCAL-DOCKER-003.2
// @covers AC-EXECUTORS-LOCAL-DOCKER-003.3
func TestStopAgentWithReasonForPersistedDockerRow(t *testing.T) {
	providerErr := errors.New("daemon unavailable")
	queryErr := errors.New("database locked")
	for _, tc := range []struct {
		name     string
		reason   string
		mutate   func(*restartDockerStore, *models.ExecutorRunning)
		stopErr  error
		wantStop bool
		wantErr  error
	}{
		{name: "task deleted", wantStop: true},
		{name: "task archived", reason: StopReasonTaskArchived, wantStop: true},
		{name: "starting row", wantStop: true, mutate: func(_ *restartDockerStore, r *models.ExecutorRunning) {
			r.Status = models.ExecutorRunningStatusStarting
		}},
		{name: "environment already deleted with its owner", wantStop: true,
			mutate: func(s *restartDockerStore, _ *models.ExecutorRunning) {
				s.envErr = repoerrors.ErrTaskEnvironmentNotFound
			}},
		{name: "removal fails", stopErr: providerErr, wantStop: true, wantErr: providerErr},
		{name: "owned by another task", wantErr: ErrExecutionAbsenceUnconfirmed,
			mutate: func(s *restartDockerStore, _ *models.ExecutorRunning) { s.owner = "parent" }},
		{name: "active borrower", wantErr: ErrExecutionAbsenceUnconfirmed,
			mutate: func(s *restartDockerStore, _ *models.ExecutorRunning) { s.borrowed = true }},
		{name: "environment lookup fails", wantErr: ErrExecutionAbsenceUnconfirmed,
			mutate: func(s *restartDockerStore, _ *models.ExecutorRunning) { s.envErr = queryErr }},
		{name: "borrower lookup fails", wantErr: ErrExecutionAbsenceUnconfirmed,
			mutate: func(s *restartDockerStore, _ *models.ExecutorRunning) { s.borrowedErr = queryErr }},
		{name: "no environment ID", wantErr: ErrExecutionAbsenceUnconfirmed,
			mutate: func(_ *restartDockerStore, r *models.ExecutorRunning) { r.Metadata = nil }},
		{name: "plain stop", reason: "stopped by user", wantErr: ErrExecutionAbsenceUnconfirmed},
		{name: "remote container", wantErr: ErrExecutionAbsenceUnconfirmed,
			mutate: func(_ *restartDockerStore, r *models.ExecutorRunning) {
				r.Runtime = agentruntime.RuntimeRemoteDocker
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := newTestRegistryLogger()
			registry := NewExecutorRegistry(log)
			backend := &instanceTrackingExecutor{MockExecutor: MockExecutor{name: executor.NameDocker}, err: tc.stopErr}
			registry.Register(backend)
			mgr := NewManager(nil, &MockEventBus{}, registry, nil, nil, nil, ExecutorFallbackWarn, "", log)
			cleanupManagerStopCh(t, mgr)
			row := &models.ExecutorRunning{
				SessionID: "session", TaskID: "task", AgentExecutionID: "execution",
				Runtime: agentruntime.RuntimeDocker, Status: models.ExecutorRunningStatusReady,
				ContainerID: "container",
				Metadata:    map[string]interface{}{MetadataKeyTaskEnvironmentID: "environment"},
			}
			store := &restartDockerStore{owner: "task"}
			store.rows = []*models.ExecutorRunning{row}
			if tc.mutate != nil {
				tc.mutate(store, row)
			}
			mgr.SetExecutorRunningWriter(store)
			reason := tc.reason
			if reason == "" {
				reason = StopReasonTaskDeleted
			}

			err := mgr.StopAgentWithReason(context.Background(), "execution", reason, true)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			if !tc.wantStop {
				require.Empty(t, backend.stopped)
				return
			}
			require.Len(t, backend.stopped, 1)
			require.Equal(t, "container", backend.stopped[0].ContainerID)
			require.Equal(t, reason, backend.stopped[0].StopReason)
		})
	}
}
