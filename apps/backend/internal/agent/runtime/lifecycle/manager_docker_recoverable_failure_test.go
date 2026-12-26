package lifecycle

import (
	"context"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/stretchr/testify/require"
)

// @covers AC-EXECUTORS-LOCAL-DOCKER-001.2
func TestDockerRecoverableFailureRetainsEstablishedContainer(t *testing.T) {
	for _, tc := range []struct {
		name     string
		reason   string
		attached bool
		force    bool
	}{
		{"recoverable failure", StopReasonRecoverableAgentFailure, false, false},
		{"attached bootstrap failure", StopReasonAgentBootstrapFailed, true, false},
		{"account switch", "dynamic route fallback", false, false},
		{"provider retry", "transient retry: relaunching agent", false, false},
		{"prompt readiness", "prompt readiness recovery", false, false},
		{"rejected grant", "copilot grant authentication rejected", false, false},
		{"cancel attached", "cancelled resume startup", true, false},
		{"cancel fresh", "cancelled resume startup", false, true},
		{"fresh bootstrap failure", StopReasonAgentBootstrapFailed, false, true},
		{"task deleted", StopReasonTaskDeleted, true, true},
		{"unspecified concrete stop", "", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := newTestRegistryLogger()
			registry := NewExecutorRegistry(log)
			backend := &stopTrackingExecutor{MockExecutor: MockExecutor{name: executor.NameDocker}}
			registry.Register(backend)
			mgr := NewManager(newTestRegistry(), &MockEventBus{}, registry, nil, nil, nil, ExecutorFallbackWarn, "", log)
			cleanupManagerStopCh(t, mgr)
			execution := &AgentExecution{
				ID: "execution", TaskID: "task", SessionID: "session",
				RuntimeName: executor.NameDocker, ContainerID: "container",
				attachedExistingCompute: tc.attached,
			}
			require.NoError(t, mgr.executionStore.Add(execution))
			require.NoError(t, mgr.StopAgentWithReason(context.Background(), execution.ID, tc.reason, true))
			require.Equal(t, []bool{tc.force}, backend.forces)
		})
	}
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-001.2
func TestDockerAttachedBootstrapFailurePreservesRealContainer(t *testing.T) {
	engine, server := newRecordingDockerEngine(t)
	dockerExec := newLocalDockerTestExecutor(t, server)
	mgr := newDockerLaunchRollbackManager(t, dockerExec)
	host, port := newAgentctlStatusServer(t, http.StatusOK)
	execution := newAttachedDockerExecution(t, "execution", "session")
	execution.agentctl = agentctl.NewClient(host, port, mgr.logger)
	require.NoError(t, mgr.executionStore.Add(execution))

	require.NoError(t, mgr.StopAgentWithReason(context.Background(), execution.ID, StopReasonAgentBootstrapFailed, true))
	require.Empty(t, engine.snapshot(), "a confirmed agent stop on attached compute must not touch the container")
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-001.2
func TestDockerUnconfirmedBootstrapStopRetainsTracking(t *testing.T) {
	engine, server := newRecordingDockerEngine(t)
	dockerExec := newLocalDockerTestExecutor(t, server)
	mgr := newDockerLaunchRollbackManager(t, dockerExec)
	host, port := newAgentctlStatusServer(t, http.StatusInternalServerError)
	execution := newAttachedDockerExecution(t, "execution", "session")
	execution.agentctl = agentctl.NewClient(host, port, mgr.logger)
	require.NoError(t, mgr.executionStore.Add(execution))

	err := mgr.StopAgentWithReason(context.Background(), execution.ID, StopReasonAgentBootstrapFailed, true)
	require.ErrorIs(t, err, errRecoverableStopUnconfirmed)
	require.Empty(t, engine.snapshot(), "an unconfirmed stop must not escalate to container teardown")
	current, tracked := mgr.executionStore.Get(execution.ID)
	require.True(t, tracked, "the failed stop keeps cleanup ownership for retry")
	require.Same(t, execution, current)
}
