package lifecycle

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
)

func resetKubernetesExecs(execs *recordingKubernetesExec) {
	execs.mu.Lock()
	defer execs.mu.Unlock()
	execs.requests = nil
}

func requireKubernetesRestoredAuthEnv(t *testing.T, execs *recordingKubernetesExec, nonce string) {
	t.Helper()
	execs.mu.Lock()
	defer execs.mu.Unlock()
	for _, recorded := range execs.requests {
		command := strings.Join(recorded.request.Command, " ")
		if !strings.Contains(command, kubernetesAuthEnvPath) || len(recorded.stdin) == 0 {
			continue
		}
		if strings.Contains(string(recorded.stdin), nonce) {
			require.Contains(t, string(recorded.stdin), "AGENTCTL_BOOTSTRAP_NONCE=")
			return
		}
	}
	t.Fatalf("restored auth volume was not written; execs = %#v", execs.requests)
}

func requireKubernetesRestoredAuthHome(t *testing.T, execs *recordingKubernetesExec) {
	t.Helper()
	execs.mu.Lock()
	defer execs.mu.Unlock()
	for _, recorded := range execs.requests {
		command := strings.Join(recorded.request.Command, " ")
		if !strings.Contains(command, "mkdir -p") || !strings.Contains(command, "chmod 0700") {
			continue
		}
		// The Kubernetes exec subresource rejects requests that carry no
		// stream, so the home restore must wire stdout/stderr even when it
		// ignores their output.
		require.NotNil(t, recorded.request.Stdout,
			"home restore exec carries no stdout: kubernetes exec requires at least one stream")
		require.NotNil(t, recorded.request.Stderr,
			"home restore exec carries no stderr: kubernetes exec requires at least one stream")
		return
	}
	t.Fatalf("session home restore exec was not issued; execs = %#v", execs.requests)
}

func TestKubernetesTaskPodContainerRestartRestoresAuthVolume(t *testing.T) {
	f := newTaskPodFixture(t)
	a := f.launch(t, 1)
	f.control.reboot()
	f.resources.mu.Lock()
	f.resources.pod.Status.ContainerStatuses[0].RestartCount = 1
	f.resources.mu.Unlock()
	// A node restart empties the memory-backed auth volume with the control state.
	resetKubernetesExecs(f.execs)

	refreshed, err := f.runtime.RefreshRemoteInstance(
		context.Background(), kubernetesRefreshInstance(a, taskPodRequest(1).Metadata),
	)

	require.NoError(t, err)
	require.NotNil(t, refreshed)
	requireKubernetesRestoredAuthEnv(t, f.execs, a.BootstrapNonce)
	requireKubernetesRestoredAuthHome(t, f.execs)
	require.NoError(t, refreshed.Commit(nil))
}

func TestKubernetesRefreshRemoteInstanceRestoresAuthVolumeAfterRestart(t *testing.T) {
	initialControlPort := startKubernetesAgentctlServerWithToken(t, true, 41001, "initial-token")
	initialInstancePort := startKubernetesAgentctlServer(t, false, 0)
	resources := &fakeKubernetesResources{}
	forwards := &recordingKubernetesForwarder{localPorts: map[uint16]uint16{
		uint16(kubeexecutor.DefaultAgentctlPort): initialControlPort,
		41001:                                    initialInstancePort,
	}}
	execs := &recordingKubernetesExec{}
	executor := newFakeKubernetesExecutorWithForwarder(resources, execs, forwards)
	req := validKubernetesCreateRequest()
	created, err := executor.CreateInstance(context.Background(), req)
	require.NoError(t, err)

	restartedControlPort := startKubernetesAgentctlServerWithToken(t, true, 41002, "rotated-token")
	restartedInstancePort := startKubernetesAgentctlServer(t, false, 0)
	resources.mu.Lock()
	resources.pod.Status.ContainerStatuses[0].RestartCount = 1
	resources.mu.Unlock()
	forwards.mu.Lock()
	forwards.localPorts[uint16(kubeexecutor.DefaultAgentctlPort)] = restartedControlPort
	forwards.localPorts[41002] = restartedInstancePort
	forwards.mu.Unlock()
	resetKubernetesExecs(execs)

	refresh, err := executor.RefreshRemoteInstance(
		context.Background(), kubernetesRefreshInstance(created, req.Metadata),
	)

	require.NoError(t, err)
	require.NotNil(t, refresh)
	requireKubernetesRestoredAuthEnv(t, execs, created.BootstrapNonce)
	requireKubernetesRestoredAuthHome(t, execs)
}

func TestKubernetesRecoveryRestoresAuthVolumeAfterContainerRestart(t *testing.T) {
	fixture := newKubernetesRecoveryFixture(t, false)
	fixture.resources.mu.Lock()
	fixture.resources.pod.Status.ContainerStatuses[0].RestartCount = 1
	fixture.resources.mu.Unlock()

	instances, outcomes := recoverKubernetesCandidates(
		t, fixture.executor, context.Background(), fixture.row,
	)

	require.Len(t, instances, 1)
	require.Empty(t, outcomes)
	requireKubernetesRestoredAuthEnv(t, fixture.recoveryExecs, fixture.created.BootstrapNonce)
	requireKubernetesRestoredAuthHome(t, fixture.recoveryExecs)
}
