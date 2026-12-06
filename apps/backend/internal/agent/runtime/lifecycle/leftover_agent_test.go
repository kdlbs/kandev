package lifecycle

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctlprocess "github.com/kandev/kandev/internal/agentctl/server/process"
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
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"success":false,"error":"` + agentctlprocess.ErrConfigureWhileRunning.Error() + `"}`))
			return
		}
		f.configureOK++
		_, _ = w.Write([]byte(`{"success":true}`))
	case "/api/v1/stop":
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
		"/api/v1/agent/configure", "/api/v1/stop", "/api/v1/status", "/api/v1/agent/configure", "/api/v1/start",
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
		if c == "/api/v1/stop" {
			stops++
		}
	}
	require.Equal(t, 1, stops)
	require.Equal(t, 0, fake.configureOK)
}

func TestIsConfigureWhileRunningMatchesAgentctlMessage(t *testing.T) {
	err := context.DeadlineExceeded
	require.False(t, agentctl.IsConfigureWhileRunning(err))
	require.True(t, agentctl.IsConfigureWhileRunning(
		errorString("configure failed: "+agentctlprocess.ErrConfigureWhileRunning.Error())))
}

type errorString string

func (e errorString) Error() string { return string(e) }
