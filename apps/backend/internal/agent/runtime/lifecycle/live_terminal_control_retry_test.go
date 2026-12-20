package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type failTerminalRepairOnce struct {
	*tasksqlite.Repository
	mu       sync.Mutex
	failures int
}

func TestTerminalRuntimeConfirmationDoesNotProbeSuccessorEpoch(t *testing.T) {
	oldServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(oldServer.Close)
	oldHost, oldPortText, err := net.SplitHostPort(oldServer.Listener.Addr().String())
	require.NoError(t, err)
	oldPort, err := strconv.Atoi(oldPortText)
	require.NoError(t, err)

	var successorReads atomic.Int32
	successorServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			successorReads.Add(1)
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"instance not found"}`))
	}))
	t.Cleanup(successorServer.Close)
	successorHost, successorPortText, err := net.SplitHostPort(successorServer.Listener.Addr().String())
	require.NoError(t, err)
	successorPort, err := strconv.Atoi(successorPortText)
	require.NoError(t, err)

	owner := agentctl.NewRuntimeOwner(nil, newTestLogger(), "terminal-successor")
	t.Cleanup(owner.Stop)
	old, err := owner.PrepareBinding()
	require.NoError(t, err)
	require.NoError(t, old.Configure(oldHost, oldPort, "old-secret", 1, nil))
	require.NoError(t, old.Commit())
	manager := newTestManager(t)
	manager.SetRuntimeOwner(owner)
	execution := &AgentExecution{
		ID: "stale-execution", SessionID: "terminal-session", TaskID: "terminal-task",
		RuntimeName: executor.NameStandalone, standaloneInstanceID: "stale-instance", runtimeEpoch: old.Epoch(),
	}
	require.True(t, owner.MarkUnavailableEpoch(old.Epoch(), agentctl.AvailabilityReasonAgentctlExited))
	successor, err := owner.PrepareBinding()
	require.NoError(t, err)
	require.NoError(t, successor.Configure(successorHost, successorPort, "successor-secret", 2, nil))
	require.NoError(t, successor.Commit())

	unavailable, err := manager.confirmStandaloneInstanceUnavailable(t.Context(), execution)
	require.NoError(t, err)
	require.False(t, unavailable)
	require.Zero(t, successorReads.Load(), "confirmation must not inspect a successor with a different epoch")
}

func TestTerminalRuntimeConfirmationKeepsRunningOrMismatchedOwners(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    string
		sessionID string
		taskID    string
	}{
		{name: "running owner", status: "running", sessionID: "terminal-session", taskID: "terminal-task"},
		{name: "wrong session", status: "stopping", sessionID: "other-session", taskID: "terminal-task"},
		{name: "missing session identity", status: "stopping", taskID: "terminal-task"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer control-secret" {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(agentctl.InstanceInfo{
					ID: "standalone-exec", SessionID: tc.sessionID, TaskID: tc.taskID, Status: tc.status,
				})
			}))
			t.Cleanup(server.Close)
			host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
			require.NoError(t, err)
			port, err := strconv.Atoi(portText)
			require.NoError(t, err)
			owner := agentctl.NewRuntimeOwner(nil, newTestLogger(), "terminal-owner")
			t.Cleanup(owner.Stop)
			binding, err := owner.PrepareBinding()
			require.NoError(t, err)
			require.NoError(t, binding.Configure(host, port, "control-secret", 1, nil))
			require.NoError(t, binding.Commit())
			manager := &Manager{runtimeOwner: owner, logger: newTestLogger()}
			execution := &AgentExecution{
				ID: "standalone-exec", SessionID: "terminal-session", TaskID: "terminal-task",
				RuntimeName: executor.NameStandalone, standaloneInstanceID: "standalone-exec", runtimeEpoch: binding.Epoch(),
			}

			unavailable, err := manager.confirmStandaloneInstanceUnavailable(t.Context(), execution)
			require.NoError(t, err)
			require.False(t, unavailable)
		})
	}
}

func (r *failTerminalRepairOnce) RepairExecutorRunningDeadIfCurrent(
	ctx context.Context,
	sessionID, executionID string,
	updatedAt time.Time,
) error {
	r.mu.Lock()
	if r.failures > 0 {
		r.failures--
		r.mu.Unlock()
		return errors.New("injected terminal checkpoint failure")
	}
	r.mu.Unlock()
	return r.Repository.RepairExecutorRunningDeadIfCurrent(ctx, sessionID, executionID, updatedAt)
}

func TestCleanupLiveExecutionRetriesThroughControlAfterDataPlaneCloses(t *testing.T) {
	for _, mode := range []string{"lost reclaim response", "checkpoint failure"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			dataServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("[]"))
			}))
			dataHost, dataPortText, err := net.SplitHostPort(dataServer.Listener.Addr().String())
			require.NoError(t, err)
			dataPort, err := strconv.Atoi(dataPortText)
			require.NoError(t, err)
			dataServer.Close()

			controlState := struct {
				sync.Mutex
				exists        bool
				reclaims      int
				loseFirstPost bool
			}{exists: true, loseFirstPost: mode == "lost reclaim response"}
			controlServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer control-secret" {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				controlState.Lock()
				defer controlState.Unlock()
				if r.Method == http.MethodGet && r.URL.Path == "/api/v1/instances/standalone-exec" {
					if !controlState.exists {
						w.WriteHeader(http.StatusNotFound)
						_, _ = w.Write([]byte(`{"error":"instance not found"}`))
						return
					}
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(agentctl.InstanceInfo{
						ID: "standalone-exec", SessionID: "terminal-session", TaskID: "terminal-task", Status: "stopping",
					})
					return
				}
				if r.Method != http.MethodPost || r.URL.Path != "/api/v1/instances/standalone-exec/reclaim-owner" {
					http.NotFound(w, r)
					return
				}
				var owner map[string]string
				if json.NewDecoder(r.Body).Decode(&owner) != nil || owner["session_id"] != "terminal-session" || owner["task_id"] != "terminal-task" {
					http.Error(w, "incorrect owner", http.StatusConflict)
					return
				}
				if !controlState.exists {
					http.NotFound(w, r)
					return
				}
				controlState.reclaims++
				controlState.exists = false
				if controlState.loseFirstPost && controlState.reclaims == 1 {
					conn, _, hijackErr := w.(http.Hijacker).Hijack()
					if hijackErr == nil {
						_ = conn.Close()
					}
					return
				}
				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(controlServer.Close)
			controlHost, controlPortText, err := net.SplitHostPort(controlServer.Listener.Addr().String())
			require.NoError(t, err)
			controlPort, err := strconv.Atoi(controlPortText)
			require.NoError(t, err)

			owner := agentctl.NewRuntimeOwner(nil, newTestLogger(), "terminal-retry")
			t.Cleanup(owner.Stop)
			candidate, err := owner.PrepareBinding()
			require.NoError(t, err)
			require.NoError(t, candidate.Configure(controlHost, controlPort, "control-secret", 1, nil))
			require.NoError(t, candidate.Commit())
			lease, err := owner.Acquire(ctx)
			require.NoError(t, err)
			dataClient := lease.NewInstanceClient(dataHost, dataPort, newTestLogger())
			t.Cleanup(lease.Close)

			repo, _ := runOwnerTestRepository(t)
			writer := &failTerminalRepairOnce{Repository: repo}
			if mode == "checkpoint failure" {
				writer.failures = 1
			}
			mgr := newTestManager(t)
			mgr.SetExecutorRunningWriter(writer)
			mgr.SetRuntimeOwner(owner)
			registry := NewExecutorRegistry(mgr.logger)
			standalone := NewStandaloneExecutor(nil, "", 0, mgr.logger)
			standalone.SetRuntimeOwner(owner)
			registry.Register(standalone)
			mgr.executorRegistry = registry
			execution := &AgentExecution{
				ID: "standalone-exec", SessionID: "terminal-session", TaskID: "terminal-task",
				Status: v1.AgentStatusReady, RuntimeName: executor.NameStandalone,
				standaloneInstanceID: "standalone-exec", standalonePort: dataPort,
				runtimeEpoch: candidate.Epoch(), agentctl: dataClient,
			}
			require.NoError(t, mgr.executionStore.Add(execution))
			require.NoError(t, mgr.persistExecutorRunningResult(ctx, execution))
			require.NoError(t, repo.UpdateResumeToken(ctx, execution.SessionID, execution.ID, "resume-token", ""))
			row, err := repo.GetExecutorRunningBySessionID(ctx, execution.SessionID)
			require.NoError(t, err)

			confirmed, firstErr := mgr.CleanupLiveExecutionIfCurrent(ctx, execution.SessionID, execution.ID, row.UpdatedAt)
			require.Error(t, firstErr)
			require.False(t, confirmed)
			_, retained := mgr.executionStore.Get(execution.ID)
			require.True(t, retained, "uncertain cleanup must retain its execution for retry")
			persisted, err := repo.GetExecutorRunningBySessionID(ctx, execution.SessionID)
			require.NoError(t, err)
			require.Equal(t, row.Status, persisted.Status)
			require.Equal(t, "resume-token", persisted.ResumeToken)

			confirmed, err = mgr.CleanupLiveExecutionIfCurrent(ctx, execution.SessionID, execution.ID, row.UpdatedAt)
			require.NoError(t, err)
			require.True(t, confirmed)
			_, retained = mgr.executionStore.Get(execution.ID)
			require.False(t, retained)
			persisted, err = repo.GetExecutorRunningBySessionID(ctx, execution.SessionID)
			require.NoError(t, err)
			require.Equal(t, models.ExecutorRunningStatusStopped, persisted.Status)
			require.Equal(t, "resume-token", persisted.ResumeToken)
			controlState.Lock()
			reclaims := controlState.reclaims
			controlState.Unlock()
			require.Equal(t, 1, reclaims, "retry must only reclaim the original owner once")
		})
	}
}
