package lifecycle

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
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

func requireKubernetesRestoreHomeBeforeAuthEnv(t *testing.T, execs *recordingKubernetesExec, home string) {
	t.Helper()
	execs.mu.Lock()
	defer execs.mu.Unlock()
	homeIndex, authIndex := -1, -1
	for index, recorded := range execs.requests {
		command := strings.Join(recorded.request.Command, " ")
		if strings.Contains(command, home) && strings.Contains(command, "chmod 0700") {
			homeIndex = index
		}
		if strings.Contains(command, "destination='"+kubernetesAuthEnvPath+"'") {
			authIndex = index
		}
	}
	require.NotEqual(t, -1, homeIndex, "recovery must create managed HOME")
	require.NotEqual(t, -1, authIndex, "recovery must restore auth.env")
	require.Less(t, homeIndex, authIndex, "the worker must not start before managed HOME exists")
}

func requireKubernetesRecoveryDidNotRestoreAuthVolume(t *testing.T, execs *recordingKubernetesExec) {
	t.Helper()
	execs.mu.Lock()
	defer execs.mu.Unlock()
	for _, recorded := range execs.requests {
		command := strings.Join(recorded.request.Command, " ")
		require.NotContains(t, command, "destination='"+kubernetesAuthEnvPath+"'",
			"a healthy worker must not have its auth file rewritten")
		require.NotContains(t, command, "chmod 0700",
			"a healthy worker must not have its session home recreated")
	}
}

func requireKubernetesRemoteFileContains(t *testing.T, execs *recordingKubernetesExec, path, value string) {
	t.Helper()
	require.True(t, hasKubernetesRemoteFile(execs, path, value), "remote file %s with content %q was not written", path, value)
}

func requireKubernetesSessionAuthUploadCreatesHomeParents(t *testing.T, execs *recordingKubernetesExec, path, home string) {
	t.Helper()
	execs.mu.Lock()
	defer execs.mu.Unlock()
	for _, recorded := range execs.requests {
		command := strings.Join(recorded.request.Command, " ")
		if !strings.Contains(command, "destination="+shellQuote(path)) {
			continue
		}
		require.Contains(t, command, home)
		require.Contains(t, command, `mkdir "$current"`, "the auth uploader creates missing session-home parents")
		require.Contains(t, command, "chmod 0600")
		require.NotContains(t, command, "chmod 0700", "session credential preparation must not issue a separate home chmod")
		return
	}
	t.Fatalf("session auth upload was not issued; execs = %#v", execs.requests)
}

func hasKubernetesRemoteFile(execs *recordingKubernetesExec, path, value string) bool {
	execs.mu.Lock()
	defer execs.mu.Unlock()
	for _, recorded := range execs.requests {
		command := strings.Join(recorded.request.Command, " ")
		if strings.Contains(command, "destination="+shellQuote(path)) && strings.Contains(string(recorded.stdin), value) {
			return true
		}
	}
	return false
}

func requireKubernetesHomeNotRecreated(t *testing.T, execs *recordingKubernetesExec, home string) {
	t.Helper()
	execs.mu.Lock()
	defer execs.mu.Unlock()
	for _, recorded := range execs.requests {
		command := strings.Join(recorded.request.Command, " ")
		require.False(t, strings.Contains(command, home) && strings.Contains(command, "chmod 0700"),
			"an already-started sibling must not need a recovery home restore")
	}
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
	req := taskPodRequest(1)
	req.Metadata = cloneKubernetesMetadata(a.Metadata)
	requireKubernetesRestoreHomeBeforeAuthEnv(t, f.execs, kubernetesSessionHome(req))
	require.NoError(t, refreshed.Commit(nil))
}

func TestKubernetesTaskPodWaitingMarkerRestoresAuthWhenRestartCountIsUnchanged(t *testing.T) {
	f := newTaskPodFixture(t)
	a := f.launch(t, 1)
	f.control.reboot()
	resetKubernetesExecs(f.execs)
	markerPresent := true
	f.execs.execFunc = func(_ context.Context, request kubeexecutor.ExecRequest) error {
		command := strings.Join(request.Command, " ")
		if strings.Contains(command, "source='"+kubeexecutor.AuthVolumeWaitMarkerPath+"'") {
			marker := kubernetesRemoteFileMissingMarker
			if markerPresent {
				marker = kubernetesRemoteFilePresentMarker
			}
			_, err := io.WriteString(request.Stdout, marker)
			return err
		}
		if strings.Contains(command, "destination='"+kubernetesAuthEnvPath+"'") {
			markerPresent = false
		}
		return nil
	}

	refreshed, err := f.runtime.RefreshRemoteInstance(
		context.Background(), kubernetesRefreshInstance(a, taskPodRequest(1).Metadata),
	)

	require.NoError(t, err)
	require.NotNil(t, refreshed)
	require.Zero(t, kubernetesMainContainerRestartCount(f.resources.pod, "kandev-agent"))
	require.False(t, markerPresent, "the worker must stop advertising the wait after auth.env is restored")
	requireKubernetesRestoredAuthEnv(t, f.execs, a.BootstrapNonce)
	req := taskPodRequest(1)
	req.Metadata = cloneKubernetesMetadata(a.Metadata)
	requireKubernetesRestoreHomeBeforeAuthEnv(t, f.execs, kubernetesSessionHome(req))
	require.NoError(t, refreshed.Commit(nil))
}

func TestKubernetesAuthRecoverySkipsManagedHomeForExecutorAuth(t *testing.T) {
	execs := &recordingKubernetesExec{}
	forwarder := &recordingKubernetesForwarder{}
	executor := newFakeKubernetesExecutorWithForwarder(&fakeKubernetesResources{}, execs, forwarder)
	req := validKubernetesCreateRequest()
	req.BootstrapNonce = "recovery-nonce"
	req.Metadata[MetadataKeyAgentAuthMode] = "executor"
	runtime := &kubernetesRuntimeClient{streams: kubeexecutor.NewStreamOperations(execs, forwarder)}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "worker", Namespace: "kandev-agents"}}

	err := executor.restoreKubernetesAuthVolume(context.Background(), runtime, req, pod, "kandev-agent")

	require.NoError(t, err)
	execs.mu.Lock()
	defer execs.mu.Unlock()
	require.Len(t, execs.requests, 1, "executor-owned auth must only restore the auth file")
	command := strings.Join(execs.requests[0].request.Command, " ")
	require.NotContains(t, command, "chmod 0700")
	require.Contains(t, string(execs.requests[0].stdin), "AGENTCTL_BOOTSTRAP_NONCE='recovery-nonce'")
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
	requireKubernetesRestoreHomeBeforeAuthEnv(t, fixture.recoveryExecs, kubernetesAuthHomePath)
}
