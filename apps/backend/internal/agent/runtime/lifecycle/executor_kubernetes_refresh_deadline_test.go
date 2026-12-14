package lifecycle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
)

func TestKubernetesRefreshCachedProbe(t *testing.T) {
	t.Run("stalled probe is cancelled before reattachment", testKubernetesRefreshStalledCachedProbe)
	t.Run("delayed health keeps the cached connection", testKubernetesRefreshDelayedCachedProbe)
	t.Run("parent cancellation ends the probe", testKubernetesRefreshCancelledCachedProbe)
	t.Run("shorter parent keeps time for reattachment", testKubernetesRefreshShortParentCachedProbe)
}

func newKubernetesCachedProbeFixture(
	t *testing.T,
) (*taskPodFixture, *recordingKubernetesForwarder, *ExecutorInstance, *ExecutorInstance) {
	t.Helper()
	f := newTaskPodFixture(t)
	forwards := &recordingKubernetesForwarder{localPorts: map[uint16]uint16{
		uint16(kubeexecutor.DefaultAgentctlPort): f.port,
		41001:                                    f.port,
	}}
	f.runtime.clientFactory = func(kubeexecutor.ExecutorConfig) (*kubernetesRuntimeClient, error) {
		return &kubernetesRuntimeClient{
			resources: f.resources,
			streams:   kubeexecutor.NewStreamOperations(f.execs, forwards),
		}, nil
	}
	return f, forwards, f.launch(t, 1), f.launch(t, 2)
}

func installKubernetesCachedClient(
	t *testing.T,
	f *taskPodFixture,
	instance *ExecutorInstance,
	serverURL string,
) *agentctl.Client {
	t.Helper()
	client := newTestAgentctlClient(t, serverURL, f.runtime.logger)
	f.runtime.mu.Lock()
	f.runtime.sessions[instance.InstanceID].client = client
	f.runtime.mu.Unlock()
	t.Cleanup(client.Close)
	return client
}

func newStalledKubernetesHealthServer(t *testing.T) (*httptest.Server, <-chan struct{}, <-chan struct{}) {
	t.Helper()
	received := make(chan struct{})
	finished := make(chan struct{})
	var receivedOnce, finishedOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/health" {
			http.NotFound(w, request)
			return
		}
		receivedOnce.Do(func() { close(received) })
		<-request.Context().Done()
		finishedOnce.Do(func() { close(finished) })
	}))
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
	})
	return server, received, finished
}

func newDelayedKubernetesHealthServer(t *testing.T, delay time.Duration) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/health" {
			http.NotFound(w, request)
			return
		}
		select {
		case <-time.After(delay):
			w.WriteHeader(http.StatusOK)
		case <-request.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func testKubernetesRefreshStalledCachedProbe(t *testing.T) {
	f, forwards, a, b := newKubernetesCachedProbeFixture(t)
	server, received, finished := newStalledKubernetesHealthServer(t)
	stalledClient := installKubernetesCachedClient(t, f, a, server.URL)
	oldSession := f.runtime.currentKubernetesSession(a.InstanceID)
	require.NotNil(t, oldSession)
	oldForward, ok := oldSession.forward.(*fakeKubernetesForwardSession)
	require.True(t, ok)
	forwardCount := len(forwards.remotePorts())
	_, _, handshakesBefore := f.control.snapshot()

	ctx, cancel := context.WithTimeout(context.Background(), remoteStatusAttemptTimeout)
	defer cancel()
	refresh, err := f.runtime.RefreshRemoteInstance(
		ctx, kubernetesRefreshInstance(a, taskPodRequest(1).Metadata),
	)
	select {
	case <-received:
	default:
		t.Fatal("cached probe never reached the stalled health endpoint")
	}
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("stalled health request was not cancelled")
	}
	require.NoError(t, err)
	require.NotNil(t, refresh)
	require.NoError(t, ctx.Err(), "the probe must be bounded without exhausting the live parent")
	require.False(t, refresh.ProcessRestarted)
	require.Equal(t, a.InstanceID, refresh.Instance.InstanceID)
	require.Equal(t, a.SessionID, refresh.Instance.SessionID)
	require.Equal(t, a.Metadata[MetadataKeyKubernetesPodUID], refresh.Instance.Metadata[MetadataKeyKubernetesPodUID])
	require.NotSame(t, stalledClient, refresh.Instance.Client)
	require.Greater(t, len(forwards.remotePorts()), forwardCount)
	require.NoError(t, refresh.Commit(nil))

	installed := f.runtime.currentKubernetesSession(a.InstanceID)
	require.Same(t, refresh.Instance.Client, installed.client)
	require.True(t, oldForward.isClosed(), "commit must close the replaced forward")
	require.False(t, installed.forward.(*fakeKubernetesForwardSession).isClosed())
	require.NoError(t, b.Client.Health(context.Background()), "sibling access must survive the refresh")
	created, active, handshakesAfter := f.control.snapshot()
	require.Len(t, created, 2)
	require.Len(t, active, 2)
	require.Equal(t, handshakesBefore, handshakesAfter)
	require.Contains(t, active, b.InstanceID)
}

func testKubernetesRefreshDelayedCachedProbe(t *testing.T) {
	f, forwards, a, _ := newKubernetesCachedProbeFixture(t)
	server := newDelayedKubernetesHealthServer(t, time.Second)
	delayedClient := installKubernetesCachedClient(t, f, a, server.URL)
	session := f.runtime.currentKubernetesSession(a.InstanceID)
	require.NotNil(t, session)
	forwardCount := len(forwards.remotePorts())

	ctx, cancel := context.WithTimeout(context.Background(), remoteStatusAttemptTimeout)
	defer cancel()
	refresh, err := f.runtime.RefreshRemoteInstance(
		ctx, kubernetesRefreshInstance(a, taskPodRequest(1).Metadata),
	)

	require.NoError(t, err)
	require.Nil(t, refresh)
	require.NoError(t, ctx.Err())
	current := f.runtime.currentKubernetesSession(a.InstanceID)
	require.Same(t, delayedClient, current.client)
	require.Same(t, session.forward, current.forward)
	require.False(t, current.forward.(*fakeKubernetesForwardSession).isClosed())
	require.Equal(t, forwardCount, len(forwards.remotePorts()),
		"a healthy probe must not open a replacement forward")
}

func testKubernetesRefreshShortParentCachedProbe(t *testing.T) {
	t.Helper()
	f, _, a, _ := newKubernetesCachedProbeFixture(t)
	server, received, finished := newStalledKubernetesHealthServer(t)
	installKubernetesCachedClient(t, f, a, server.URL)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	refresh, err := f.runtime.RefreshRemoteInstance(
		ctx, kubernetesRefreshInstance(a, taskPodRequest(1).Metadata),
	)
	select {
	case <-received:
	default:
		t.Fatal("cached probe never reached the stalled health endpoint")
	}
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("stalled health request was not cancelled")
	}
	require.NoError(t, err)
	require.NotNil(t, refresh)
	require.NoError(t, ctx.Err(), "a two-second parent must survive the bounded probe")
	require.Equal(t, a.Metadata[MetadataKeyKubernetesPodUID],
		refresh.Instance.Metadata[MetadataKeyKubernetesPodUID])
	require.NoError(t, refresh.Commit(nil))
}

func testKubernetesRefreshCancelledCachedProbe(t *testing.T) {
	f, forwards, a, _ := newKubernetesCachedProbeFixture(t)
	server, received, _ := newStalledKubernetesHealthServer(t)
	installKubernetesCachedClient(t, f, a, server.URL)
	forwardCount := len(forwards.remotePorts())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refreshDone := make(chan error, 1)
	go func() {
		_, err := f.runtime.RefreshRemoteInstance(
			ctx, kubernetesRefreshInstance(a, taskPodRequest(1).Metadata),
		)
		refreshDone <- err
	}()
	select {
	case <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("cached probe never reached the stalled health endpoint")
	}
	cancel()
	select {
	case err := <-refreshDone:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not stop after the parent was cancelled")
	}
	require.Equal(t, forwardCount, len(forwards.remotePorts()),
		"cancellation during the probe must not open a fresh forward")
}
