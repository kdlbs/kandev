package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/logger"
)

type workflowProcessServerFixture struct {
	mu        sync.Mutex
	instance  string
	sessionID string
	headers   []string
	status    int
}

func (f *workflowProcessServerFixture) start(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.headers = append(f.headers, r.Header.Get("X-Instance-ID"))
		instance, sessionID, status := f.instance, f.sessionID, f.status
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"process not found"}`))
			return
		}
		info := agentctlclient.ProcessInfo{
			ID: "proc-1", SessionID: sessionID, InstanceID: instance,
			Kind: agentctlclient.ProcessKind("custom"), ScriptName: "harmless-test",
			Status: agentctlclient.ProcessStatus("exited"), LogRef: "process:proc-1",
		}
		exit := 0
		info.ExitCode = &exit
		_ = json.NewEncoder(w).Encode(info)
	}))
	t.Cleanup(server.Close)
	return server
}

func newBoundProcessManager(t *testing.T, serverURL, sessionID, instanceID string, log *logger.Logger) *lifecycle.Manager {
	t.Helper()
	parsed, err := url.Parse(serverURL)
	require.NoError(t, err)
	port, err := strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	client := agentctlclient.NewClient(parsed.Hostname(), port, log, agentctlclient.WithExecutionID(instanceID))
	mgr := newLifecycleManager(t, log)
	exec := (&lifecycle.ExecutorInstance{
		InstanceID: instanceID, TaskID: "task-b", SessionID: sessionID, Client: client,
	}).ToAgentExecution(&lifecycle.ExecutorCreateRequest{
		InstanceID: instanceID, TaskID: "task-b", SessionID: sessionID,
		AgentProfileID: "profile-1", WorkspacePath: "/tmp/workspace",
	})
	addExecution(t, mgr, exec)
	return mgr
}

func TestWorkflowProcess(t *testing.T) {
	t.Run("process-1/session_route_uses_bound_instance_and_log_reference", func(t *testing.T) {
		log := newTestLogger(t)
		fixture := &workflowProcessServerFixture{instance: "exec-1", sessionID: "sess-b"}
		server := fixture.start(t)
		mgr := newBoundProcessManager(t, server.URL, "sess-b", "exec-1", log)
		h := newForeignProcessHandlers(t, mgr)

		c, rec := processRequestAs(t, "user-b", http.MethodGet, "/api/v1/task-sessions/sess-b/processes/proc-1", "")
		h.httpGetProcess(c)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var info agentctlclient.ProcessInfo
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &info))
		require.Equal(t, "exec-1", info.InstanceID)
		require.Equal(t, "process:proc-1", info.LogRef)
		fixture.mu.Lock()
		require.Equal(t, []string{"exec-1"}, fixture.headers, "the lifecycle client must send its exact instance header")
		fixture.mu.Unlock()
	})

	t.Run("process-1/recycled_or_missing_instance_identity_is_rejected", func(t *testing.T) {
		log := newTestLogger(t)
		for _, test := range []struct {
			name     string
			instance string
		}{
			{name: "recycled instance", instance: "other-instance"},
			{name: "missing identity", instance: ""},
		} {
			t.Run(test.name, func(t *testing.T) {
				fixture := &workflowProcessServerFixture{instance: test.instance, sessionID: "sess-b"}
				server := fixture.start(t)
				mgr := newBoundProcessManager(t, server.URL, "sess-b", "exec-1", log)
				h := newForeignProcessHandlers(t, mgr)
				c, rec := processRequestAs(t, "user-b", http.MethodGet, "/api/v1/task-sessions/sess-b/processes/proc-1", "")
				h.httpGetProcess(c)
				require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
				require.JSONEq(t, `{"error":"process not found"}`, rec.Body.String())
			})
		}
	})

	t.Run("process-1/optional_lock_observer_fake_and_unsupported_default", func(t *testing.T) {
		mgr := newLifecycleManager(t, newTestLogger(t))
		ticket := lifecycle.LockTicketRef{
			QueueID: "queue-1", TicketID: "ticket-1", IncarnationID: "instance-a", Cursor: "queued",
		}
		_, err := mgr.ObserveLockTicket(t.Context(), ticket)
		require.ErrorIs(t, err, lifecycle.ErrLockObservationUnsupported)
		require.Empty(t, lifecycle.LockObservationCapability(nil))

		observer := &fakeLockTicketObserver{
			observation: &lifecycle.LockObservation{
				State: lifecycle.LockObservationStateGranted, Cursor: "granted",
				ResultRef: "lock:granted", LogRef: "lock:ticket-1",
			},
		}
		mgr.SetLockTicketObserver(observer)
		require.Equal(t, "executor-lock-observation-v1", lifecycle.LockObservationCapability(observer))
		observation, err := mgr.ObserveLockTicket(t.Context(), ticket)
		require.NoError(t, err)
		require.Equal(t, lifecycle.LockObservationStateGranted, observation.State)
		require.Equal(t, ticket, observer.lastTicket)
		mgr.SetLockTicketObserver(nil)
		_, err = mgr.ObserveLockTicket(t.Context(), ticket)
		require.ErrorIs(t, err, lifecycle.ErrLockObservationUnsupported)
	})
}

type fakeLockTicketObserver struct {
	observation *lifecycle.LockObservation
	lastTicket  lifecycle.LockTicketRef
}

func (f *fakeLockTicketObserver) ObserveLockTicket(
	_ context.Context,
	ticket lifecycle.LockTicketRef,
) (*lifecycle.LockObservation, error) {
	f.lastTicket = ticket
	return f.observation, nil
}
