package lifecycle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const dockerLaunchedContainerID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func newLocalDockerTestExecutor(t *testing.T, server *httptest.Server) *DockerExecutor {
	t.Helper()
	exec := NewDockerExecutor(config.DockerConfig{
		Host: "tcp://" + strings.TrimPrefix(server.URL, "http://"),
	}, "", newTestDockerLogger())
	t.Cleanup(func() { require.NoError(t, exec.Close()) })
	return exec
}

func newDockerLaunchRollbackManager(t *testing.T, backend ExecutorBackend) *Manager {
	t.Helper()
	log := newTestRegistryLogger()
	registry := NewExecutorRegistry(log)
	registry.Register(backend)
	mgr := NewManager(newTestRegistry(), &MockEventBus{}, registry, nil, nil, nil, ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, mgr)
	return mgr
}

func newAttachedDockerExecution(t *testing.T, id, sessionID string) *AgentExecution {
	t.Helper()
	return &AgentExecution{
		ID:                      id,
		TaskID:                  "task-1",
		SessionID:               sessionID,
		RuntimeName:             executor.NameDocker,
		ExecutorType:            string(models.ExecutorTypeLocalDocker),
		ContainerID:             dockerLaunchedContainerID,
		attachedExistingCompute: true,
	}
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-001.1
// @covers AC-EXECUTORS-LOCAL-DOCKER-001.2
func TestDockerAttachedLaunchMCPPreparationFailureKeepsContainer(t *testing.T) {
	engine, server := newRecordingDockerEngine(t)
	dockerExec := newLocalDockerTestExecutor(t, server)
	mgr := newDockerLaunchRollbackManager(t, dockerExec)
	helper := newRemoteProjectMCPHelper(t, true)
	helper.mu.Lock()
	helper.prepareCode = http.StatusConflict
	helper.instanceID = "failed-child"
	helper.sessionID = "failed-child-session"
	helper.mu.Unlock()
	execution := newRemoteProjectMCPExecution(t, helper.client(t))
	execution.ID = "failed-child"
	execution.SessionID = "failed-child-session"
	execution.RuntimeName = executor.NameDocker
	execution.ExecutorType = string(models.ExecutorTypeLocalDocker)
	execution.ContainerID = dockerLaunchedContainerID
	execution.attachedExistingCompute = true
	parent := newAttachedDockerExecution(t, "live-parent", "live-parent-session")
	require.NoError(t, mgr.executionStore.Add(parent))

	agentConfig, ok := mgr.registry.Get("pi-acp")
	require.True(t, ok)
	prepareErr := mgr.materializeRuntimeProjectMCPWithPreparation(
		context.Background(), execution, agentConfig, nil, string(models.ExecutorTypeLocalDocker), nil,
	)
	require.ErrorIs(t, prepareErr, agentctl.ErrProjectMCPConflict,
		"the injected prepare failure must reach launch rollback")

	instance := &ExecutorInstance{
		InstanceID:      "failed-child",
		TaskID:          execution.TaskID,
		SessionID:       execution.SessionID,
		ContainerID:     dockerLaunchedContainerID,
		RuntimeName:     agentruntime.RuntimeDocker,
		ReusedWorkspace: true,
	}
	mgr.rollbackLaunchExecution(context.Background(), dockerExec, instance, execution, "project MCP materialization failed")

	require.Empty(t, engine.snapshot(), "an attached Local Docker container must receive no destroy request")
	require.Equal(t, StopReasonAgentBootstrapFailed, instance.StopReason)
	current, tracked := mgr.executionStore.Get(parent.ID)
	require.True(t, tracked, "the live parent execution remains tracked")
	require.Same(t, parent, current)
	require.Equal(t, dockerLaunchedContainerID, current.ContainerID)
}

type dockerLaunchRollbackCase struct {
	name           string
	instanceReason string
	execution      func(*testing.T) *AgentExecution
	run            func(*testing.T, *Manager, ExecutorBackend, *ExecutorInstance, *AgentExecution)
}

func dockerLaunchRollbackCases() []dockerLaunchRollbackCase {
	return []dockerLaunchRollbackCase{
		{
			name: "pre-build failure uses reused instance provenance",
			run: func(t *testing.T, m *Manager, backend ExecutorBackend, instance *ExecutorInstance, _ *AgentExecution) {
				require.NoError(t, m.stopLaunchRuntimeOnRollback(context.Background(), backend, instance, nil))
			},
		},
		{
			name: "duplicate registration race keeps the shared container",
			execution: func(t *testing.T) *AgentExecution {
				return newAttachedDockerExecution(t, "raced-child", "raced-child-session")
			},
			run: func(t *testing.T, m *Manager, backend ExecutorBackend, instance *ExecutorInstance, execution *AgentExecution) {
				m.rollbackRacedExecution(context.Background(), backend, instance, execution)
			},
		},
		{
			name:           "registered retry with a preset destructive reason",
			instanceReason: StopReasonLaunchRollback,
			execution: func(t *testing.T) *AgentExecution {
				return newAttachedDockerExecution(t, "registered-child", "registered-child-session")
			},
			run: func(t *testing.T, m *Manager, backend ExecutorBackend, instance *ExecutorInstance, execution *AgentExecution) {
				require.NoError(t, m.executionStore.Add(execution))
				m.rollbackRegisteredLaunchWithRetryMode(backend, instance, execution, false, true, "registered retry")
				_, tracked := m.executionStore.Get(execution.ID)
				require.False(t, tracked, "the failed attempt releases its in-memory slot")
			},
		},
		{
			name: "resume attaches to an existing container",
			execution: func(t *testing.T) *AgentExecution {
				execution := newAttachedDockerExecution(t, "resumed-child", "resumed-child-session")
				execution.isResumedSession = true
				return execution
			},
			run: func(t *testing.T, m *Manager, backend ExecutorBackend, instance *ExecutorInstance, execution *AgentExecution) {
				require.NoError(t, m.executionStore.Add(execution))
				require.NoError(t, m.stopRegisteredLaunchRuntime(backend, instance, execution))
			},
		},
	}
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-001.1
// @covers AC-EXECUTORS-LOCAL-DOCKER-001.2
func TestDockerAttachedLaunchRollback(t *testing.T) {
	for _, tc := range dockerLaunchRollbackCases() {
		t.Run(tc.name, func(t *testing.T) {
			engine, server := newRecordingDockerEngine(t)
			dockerExec := newLocalDockerTestExecutor(t, server)
			mgr := newDockerLaunchRollbackManager(t, dockerExec)
			instance := &ExecutorInstance{
				InstanceID:      "child-instance",
				TaskID:          "task-1",
				SessionID:       "child-session",
				ContainerID:     dockerLaunchedContainerID,
				RuntimeName:     agentruntime.RuntimeDocker,
				ReusedWorkspace: true,
				StopReason:      tc.instanceReason,
			}
			var execution *AgentExecution
			if tc.execution != nil {
				execution = tc.execution(t)
			}
			tc.run(t, mgr, dockerExec, instance, execution)
			require.Empty(t, engine.snapshot(), "a retained Local Docker container must receive no destroy request")
			require.Equal(t, StopReasonAgentBootstrapFailed, instance.StopReason,
				"a retained rollback must overwrite a destructive stop reason")
		})
	}
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-001.3
func TestDockerFreshLaunchRollbackRemainsDestructive(t *testing.T) {
	engine, server := newRecordingDockerEngine(t)
	dockerExec := newLocalDockerTestExecutor(t, server)
	mgr := newDockerLaunchRollbackManager(t, dockerExec)
	instance := &ExecutorInstance{
		InstanceID:  "fresh-instance",
		TaskID:      "task-1",
		SessionID:   "fresh-session",
		ContainerID: "fresh-container-1",
		RuntimeName: agentruntime.RuntimeDocker,
	}
	execution := &AgentExecution{
		ID: "fresh-execution", TaskID: "task-1", SessionID: "fresh-session",
		RuntimeName: executor.NameDocker, ContainerID: "fresh-container-1",
	}
	require.NoError(t, mgr.executionStore.Add(execution))

	require.NoError(t, mgr.stopRegisteredLaunchRuntime(dockerExec, instance, execution))

	requests := engine.snapshot()
	require.True(t, containsDockerRequest(requests, http.MethodPost, "/kill"), "requests = %v", requests)
	require.True(t, containsDockerRequest(requests, http.MethodDelete, "/containers/fresh-container-1"), "requests = %v", requests)
}
