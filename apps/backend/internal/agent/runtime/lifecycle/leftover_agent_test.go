package lifecycle

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	agentctlprocess "github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/process"
)

type leftoverAgentctl struct {
	mu          sync.Mutex
	running     bool
	stopFails   bool
	neverExits  bool
	calls       []string
	configureOK int
}

func (f *leftoverAgentctl) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.URL.Path)
	switch r.URL.Path {
	case "/api/v1/agent/configure":
		if f.running {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"success":false,"error":"` + agentctlprocess.ErrConfigureWhileRunning.Error() + `","error_code":"agent_running"}`))
			return
		}
		f.configureOK++
		_, _ = w.Write([]byte(`{"success":true}`))
	case "/api/v1/agent/stop":
		if f.stopFails {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"success":false,"error":"boom"}`))
			return
		}
		f.running = f.neverExits
		_, _ = w.Write([]byte(`{"success":true}`))
	case "/api/v1/status":
		status := "stopped"
		if f.running {
			status = "running"
		}
		_, _ = w.Write([]byte(`{"agent_status":"` + status + `"}`))
	case "/api/v1/start":
		_, _ = w.Write([]byte(`{"success":true,"command":"runner"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newLeftoverExecution(t *testing.T, fake *leftoverAgentctl) *AgentExecution {
	t.Helper()
	client := ackTestClient(t, fake.handler)
	return &AgentExecution{
		ID: "exec-new", TaskID: "task", SessionID: "session", AgentCommand: "runner",
		WorkspacePath: t.TempDir(), metadata: map[string]interface{}{}, agentctl: client,
	}
}

func TestConfigureAndStartStopsLeftoverAgentThenStarts(t *testing.T) {
	fake := &leftoverAgentctl{running: true}
	execution := newLeftoverExecution(t, fake)
	_, err := newTestManager(t).configureAndStartAgent(context.Background(), execution)
	require.NoError(t, err)
	require.Equal(t, 1, fake.configureOK)
	require.Equal(t, []string{
		"/api/v1/agent/configure", "/api/v1/agent/stop", "/api/v1/status", "/api/v1/agent/configure", "/api/v1/start",
	}, fake.requestPaths())
}

func TestConfigureAndStartDoesNotStopWhenNothingRunning(t *testing.T) {
	fake := &leftoverAgentctl{}
	_, err := newTestManager(t).configureAndStartAgent(context.Background(), newLeftoverExecution(t, fake))
	require.NoError(t, err)
	require.NotContains(t, fake.requestPaths(), "/api/v1/stop")
}

func TestConfigureAndStartReportsSpecificErrorWhenLeftoverStopFails(t *testing.T) {
	fake := &leftoverAgentctl{running: true, stopFails: true}
	_, err := newTestManager(t).configureAndStartAgent(context.Background(), newLeftoverExecution(t, fake))
	require.ErrorIs(t, err, errLeftoverAgentStopFailed)
	require.Equal(t, 0, fake.configureOK)
	failure := bootstrapFailureFor(nil, err)
	require.Contains(t, failure.SafeDetail(), "previous agent process is still running")
}

func (f *leftoverAgentctl) requestPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func shortenLeftoverWait(t *testing.T) {
	t.Helper()
	prevPoll, prevExit := leftoverAgentPollInterval, leftoverAgentExitTimeout
	leftoverAgentPollInterval, leftoverAgentExitTimeout = time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { leftoverAgentPollInterval, leftoverAgentExitTimeout = prevPoll, prevExit })
}

func TestConfigureAndStartDoesNotLoopWhenLeftoverNeverExits(t *testing.T) {
	shortenLeftoverWait(t)
	fake := &leftoverAgentctl{running: true, neverExits: true}
	_, err := newTestManager(t).configureAndStartAgent(context.Background(), newLeftoverExecution(t, fake))
	require.ErrorIs(t, err, errLeftoverAgentStopFailed)
	stops := 0
	for _, c := range fake.requestPaths() {
		if c == "/api/v1/agent/stop" {
			stops++
		}
	}
	require.Equal(t, 1, stops)
	require.Equal(t, 0, fake.configureOK)
}

func TestConfigureAndStartClosesOldUpdatesStreamBeforeStoppingAgent(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	streamClosed := make(chan struct{})
	var closeStreamOnce sync.Once
	var mu sync.Mutex
	configureCount := 0
	streamCount := 0
	var client *agentctl.Client
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agent/stream":
			mu.Lock()
			streamCount++
			currentStream := streamCount
			mu.Unlock()
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			if currentStream == 2 {
				if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"complete"}`)); err != nil {
					return
				}
			}
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					if currentStream == 1 {
						closeStreamOnce.Do(func() { close(streamClosed) })
					}
					return
				}
			}
		case "/api/v1/agent/configure":
			mu.Lock()
			configureCount++
			count := configureCount
			mu.Unlock()
			if count == 1 {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"success":false,"error":"cannot configure while agent is running","error_code":"agent_running"}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/api/v1/agent/stop":
			if client == nil || client.HasAgentStream() {
				http.Error(w, "updates stream is still open", http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/api/v1/status":
			_, _ = w.Write([]byte(`{"agent_status":"stopped"}`))
		case "/api/v1/start":
			_, _ = fmt.Fprint(w, `{"success":true,"command":"runner"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	require.NoError(t, err)
	host, portText, err := net.SplitHostPort(parsed.Host)
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	client = agentctl.NewClient(host, port, newTestLogger())
	t.Cleanup(client.Close)
	require.NoError(t, client.StreamUpdates(context.Background(), func(agentctl.AgentEvent) {}, nil, nil))
	execution := &AgentExecution{
		ID: "exec-new", TaskID: "task", SessionID: "session", AgentCommand: "runner",
		WorkspacePath: t.TempDir(), metadata: map[string]interface{}{}, agentctl: client,
	}
	_, err = newTestManager(t).configureAndStartAgent(context.Background(), execution)
	require.NoError(t, err)
	select {
	case <-streamClosed:
	case <-time.After(2 * time.Second):
		t.Fatal("agentctl did not observe the closed old updates stream")
	}
	completion := make(chan agentctl.AgentEvent, 1)
	require.NoError(t, client.StreamUpdates(context.Background(), func(event agentctl.AgentEvent) {
		completion <- event
	}, nil, nil))
	select {
	case event := <-completion:
		require.Equal(t, "complete", event.Type)
	case <-time.After(2 * time.Second):
		t.Fatal("replacement updates reader did not receive completion")
	}
}

func TestIsConfigureWhileRunningMatchesAgentctlMessage(t *testing.T) {
	err := context.DeadlineExceeded
	require.False(t, agentctl.IsConfigureWhileRunning(err))
	require.True(t, agentctl.IsConfigureWhileRunning(
		errorString("configure failed: "+agentctlprocess.ErrConfigureWhileRunning.Error())))
}

type errorString string

func (e errorString) Error() string { return string(e) }
