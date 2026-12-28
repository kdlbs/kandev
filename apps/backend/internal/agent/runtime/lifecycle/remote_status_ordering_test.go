package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/stretchr/testify/require"
)

// delayedInspect answers the first container inspect only once released, so a
// later poll can publish while an earlier one is still waiting on the host.
type delayedInspect struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (d *delayedInspect) server(t *testing.T, code int, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/containers/container-1/json") {
			_, _ = w.Write([]byte(`{"ApiVersion":"1.41","Arch":"amd64"}`))
			return
		}
		if d.calls.Add(1) == 1 {
			close(d.entered)
			<-d.release
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func waitForSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the delayed poll")
	}
}

func TestRemoteDockerStatusDiscardsObservationFromSupersededSession(t *testing.T) {
	const running = `{"Id":"container-1","State":{"Status":"running"}}`
	const exited = `{"Id":"container-1","State":{"Status":"exited"}}`
	for _, outcome := range []struct {
		name, body string
		code       int
	}{
		{name: "older running response", code: http.StatusOK, body: running},
		{name: "inspect error", code: http.StatusInternalServerError, body: `{"message":"broken"}`},
	} {
		for _, replaced := range []bool{false, true} {
			name, wantState := outcome.name+" after session loss", remoteDockerStatusDisconnected
			if replaced {
				name, wantState = outcome.name+" after session replacement", "exited"
			}
			t.Run(name, func(t *testing.T) {
				delayed := &delayedInspect{entered: make(chan struct{}), release: make(chan struct{})}
				exec := newRemoteDockerTestExecutor(t, delayed.server(t, outcome.code, outcome.body))
				exec.targets["instance-1"] = map[string]interface{}{MetadataKeySSHHost: "build-box"}
				release := sync.OnceFunc(func() { close(delayed.release) })
				// Runs before the server's Close, which waits for the held handler.
				defer release()
				mgr := newRemoteStatusManager(t, exec)
				execution := &AgentExecution{
					ID: "instance-1", TaskID: "task-1", SessionID: "session-1",
					RuntimeName: agentruntime.RuntimeRemoteDocker, ContainerID: "container-1",
				}

				first := make(chan struct{})
				go func() {
					defer close(first)
					mgr.pollOneRemoteStatus(context.Background(), execution)
				}()
				waitForSignal(t, delayed.entered)

				exec.takeSession("instance-1", nil)
				if replaced {
					next := &delayedInspect{entered: make(chan struct{}), release: make(chan struct{})}
					close(next.release)
					replacement := newRemoteDockerTestExecutor(t, next.server(t, http.StatusOK, exited))
					exec.mu.Lock()
					exec.sessions["instance-1"] = replacement.sessions["instance-1"]
					exec.mu.Unlock()
				}

				status, err := exec.GetRemoteStatus(context.Background(), &ExecutorInstance{
					InstanceID: "instance-1", ContainerID: "container-1",
				})
				require.NoError(t, err)
				require.Equal(t, wantState, status.State)

				release()
				waitForSignal(t, first)
				_, published := mgr.GetRemoteStatusBySession("session-1")
				require.False(t, published, "an observation of a session that is gone must not be published")
			})
		}
	}
}

// delayedStatusProvider holds its first call until released and answers later
// calls immediately with a newer state.
type delayedStatusProvider struct {
	MockExecutor
	delayedInspect
	firstStatus *RemoteStatus
	firstErr    error
}

func (p *delayedStatusProvider) GetRemoteStatus(context.Context, *ExecutorInstance) (*RemoteStatus, error) {
	if p.calls.Add(1) == 1 {
		close(p.entered)
		<-p.release
		return p.firstStatus, p.firstErr
	}
	return &RemoteStatus{State: remoteDockerStatusDisconnected}, nil
}

func TestRemoteStatusCacheRejectsOutOfOrderPolls(t *testing.T) {
	execution := &AgentExecution{
		ID: "exec-1", TaskID: "task-1", SessionID: "session-1", RuntimeName: agentruntime.RuntimeSprites,
	}
	records := []RemoteStatusPollRecord{{SessionID: "session-1", Runtime: agentruntime.RuntimeSprites}}
	polls := map[string]func(*Manager){
		"live poll":   func(m *Manager) { m.pollOneRemoteStatus(context.Background(), execution) },
		"record poll": func(m *Manager) { m.PollRemoteStatusForRecords(context.Background(), records) },
		"current read": func(m *Manager) {
			m.readCurrentSpriteStatus(context.Background(), &ExecutorInstance{SessionID: "session-1"})
		},
	}
	outcomes := map[string]error{"older success": nil, "older error": errors.New("inspect failed")}
	for pollName, poll := range polls {
		for outcome, firstErr := range outcomes {
			t.Run(pollName+" "+outcome, func(t *testing.T) {
				provider := &delayedStatusProvider{
					MockExecutor:   MockExecutor{name: executor.NameSprites},
					delayedInspect: delayedInspect{entered: make(chan struct{}), release: make(chan struct{})},
					firstStatus:    &RemoteStatus{State: "running"},
					firstErr:       firstErr,
				}
				mgr := newRemoteStatusManager(t, provider)
				release := sync.OnceFunc(func() { close(provider.release) })
				defer release()

				first := make(chan struct{})
				go func() {
					defer close(first)
					poll(mgr)
				}()
				waitForSignal(t, provider.entered)
				poll(mgr)
				release()
				waitForSignal(t, first)

				status, ok := mgr.GetRemoteStatusBySession("session-1")
				require.True(t, ok)
				require.Equal(t, remoteDockerStatusDisconnected, status.State)
				require.Empty(t, status.ErrorMessage)
			})
		}
	}
}

func TestRemoteStatusCacheRejectsPollsStartedBeforeClear(t *testing.T) {
	execution := &AgentExecution{
		ID: "exec-1", TaskID: "task-1", SessionID: "session-1", RuntimeName: agentruntime.RuntimeSprites,
	}
	for name, publishLater := range map[string]bool{"after a later poll": true, "before any publication": false} {
		for outcome, firstErr := range map[string]error{"success": nil, "error": errors.New("inspect failed")} {
			t.Run(name+" "+outcome, func(t *testing.T) {
				provider := &delayedStatusProvider{
					MockExecutor:   MockExecutor{name: executor.NameSprites},
					delayedInspect: delayedInspect{entered: make(chan struct{}), release: make(chan struct{})},
					firstStatus:    &RemoteStatus{State: "running"},
					firstErr:       firstErr,
				}
				mgr := newRemoteStatusManager(t, provider)
				release := sync.OnceFunc(func() { close(provider.release) })
				defer release()

				first := make(chan struct{})
				go func() {
					defer close(first)
					mgr.pollOneRemoteStatus(context.Background(), execution)
				}()
				waitForSignal(t, provider.entered)
				if publishLater {
					mgr.pollOneRemoteStatus(context.Background(), execution)
				}
				mgr.clearRemoteStatus("session-1")
				release()
				waitForSignal(t, first)

				_, ok := mgr.GetRemoteStatusBySession("session-1")
				require.False(t, ok, "a cleared status must stay cleared")
			})
		}
	}
}

// A result read through a connection that ends before publication must not be
// cached, even when no later observation has published yet.
func TestRemoteStatusCacheDropsObservationWhoseConnectionEnded(t *testing.T) {
	mgr := newRemoteStatusManager(t, &statusProviderExecutor{MockExecutor: MockExecutor{name: executor.NameSprites}})
	ended := &RemoteStatus{State: "running", connectionCurrent: func() bool { return false }}
	mgr.storeRemoteStatus("session-1", mgr.beginRemoteStatusObservation("session-1"), ended)
	_, ok := mgr.GetRemoteStatusBySession("session-1")
	require.False(t, ok, "a result whose connection ended before publication must not be cached")

	held := &RemoteStatus{State: "running", connectionCurrent: func() bool { return true }}
	mgr.storeRemoteStatus("session-1", mgr.beginRemoteStatusObservation("session-1"), held)
	status, ok := mgr.GetRemoteStatusBySession("session-1")
	require.True(t, ok)
	require.Equal(t, "running", status.State)
	require.Nil(t, status.connectionCurrent, "the cached copy does not keep the connection check")
}

func TestRemoteDockerStatusReportsOnlyWhileItsConnectionIsHeld(t *testing.T) {
	exec := remoteDockerStatusExecutor(t, http.StatusOK,
		`{"Id":"container-1","Name":"/kandev-agent-1","State":{"Status":"running"}}`)
	status, err := exec.GetRemoteStatus(context.Background(), &ExecutorInstance{
		InstanceID: "instance-1", ContainerID: "container-1",
	})
	require.NoError(t, err)
	require.Equal(t, "running", status.State)
	require.NotNil(t, status.connectionCurrent)
	require.True(t, status.connectionCurrent())

	exec.takeSession("instance-1", nil)
	require.False(t, status.connectionCurrent(),
		"a connection dropped after the inspect must not keep its result publishable")
}
