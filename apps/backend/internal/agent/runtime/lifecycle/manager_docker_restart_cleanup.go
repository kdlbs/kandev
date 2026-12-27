package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/runtime/activity"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// persistedDockerCleanupStore reads the inventory and the environment
// ownership needed to remove a container no execution tracks.
type persistedDockerCleanupStore interface {
	ListExecutorsRunning(ctx context.Context) ([]*models.ExecutorRunning, error)
	GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error)
	HasActiveTaskSessionsByTaskEnvironmentExcludingTask(ctx context.Context, environmentID, taskID string) (bool, error)
}

// stopPersistedDockerExecution removes the Local Docker container named by an
// active executors_running row whose execution is not tracked, as left behind
// when the backend ends without its shutdown path.
//
// It acts only when the whole task is removed and that task alone uses the
// container. Otherwise the stop stays unconfirmed. The task cleanup caller
// deletes the row.
func (m *Manager) stopPersistedDockerExecution(
	ctx context.Context,
	executionID string,
	reason string,
	force bool,
	stopWatch *stopWaitWatch,
) (bool, error) {
	store, ok := m.runningWriter.(persistedDockerCleanupStore)
	if !ok || !removesOwnedTaskState(reason) {
		return false, nil
	}
	rows, err := store.ListExecutorsRunning(ctx)
	if err != nil {
		return true, fmt.Errorf("load persisted Docker runtime inventory: %w", err)
	}
	row, err := uniquePersistedSSHExecution(rows, executionID)
	if err != nil {
		return true, err
	}
	if row == nil || row.Runtime != agentruntime.RuntimeDocker || row.ContainerID == "" ||
		isTerminalExecutorRunningStatus(row.Status) || !m.taskAloneUsesContainer(ctx, store, row) {
		return false, nil
	}

	stopWatch.advance(stopWaitActivity)
	activityLease, err := m.acquireActivity(ctx, activity.KindExecutionStopping)
	if err != nil {
		return true, err
	}
	defer activityLease.Release()

	if m.executorRegistry == nil {
		return true, errors.New("docker runtime registry is unavailable")
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameDocker)
	if err != nil {
		return true, fmt.Errorf("get Docker runtime: %w", err)
	}
	stopWatch.advance(stopWaitRuntime)
	if err := m.stopWorkspaceRuntime(ctx, backend, &ExecutorInstance{
		InstanceID:  row.AgentExecutionID,
		TaskID:      row.TaskID,
		SessionID:   row.SessionID,
		RuntimeName: agentruntime.RuntimeDocker,
		ContainerID: row.ContainerID,
		Metadata:    row.Metadata,
		StopReason:  reason,
	}, force); err != nil {
		return true, fmt.Errorf("stop persisted Docker runtime: %w", err)
	}
	m.clearRemoteStatus(row.SessionID)
	return true, nil
}

// taskAloneUsesContainer reports whether removing the row's task may remove its
// container. Any inconclusive answer resolves to false.
func (m *Manager) taskAloneUsesContainer(
	ctx context.Context,
	store persistedDockerCleanupStore,
	row *models.ExecutorRunning,
) bool {
	environmentID := getMetadataString(row.Metadata, MetadataKeyTaskEnvironmentID)
	if environmentID == "" {
		return false
	}
	environment, err := store.GetTaskEnvironment(ctx, environmentID)
	switch {
	case errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound):
		// The row cascades with its owner, so the removed task owned it.
	case err != nil:
		m.logger.Warn("cannot determine Docker environment owner",
			zap.String("execution_id", row.AgentExecutionID), zap.Error(err))
		return false
	case environment == nil || environment.TaskID != row.TaskID:
		return false
	}
	borrowed, err := store.HasActiveTaskSessionsByTaskEnvironmentExcludingTask(ctx, environmentID, row.TaskID)
	if err != nil {
		m.logger.Warn("cannot determine Docker environment borrowers",
			zap.String("execution_id", row.AgentExecutionID), zap.Error(err))
		return false
	}
	return !borrowed
}
