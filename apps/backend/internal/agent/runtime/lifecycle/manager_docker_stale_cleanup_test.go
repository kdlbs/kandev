package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type staleDockerInspectEngine struct {
	mu       sync.Mutex
	requests []string
}

func (e *staleDockerInspectEngine) record(method, path string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.requests = append(e.requests, method+" "+path)
}

func (e *staleDockerInspectEngine) snapshot() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.requests...)
}

func (e *staleDockerInspectEngine) mutations() []string {
	var mutations []string
	for _, request := range e.snapshot() {
		fields := strings.Fields(request)
		if len(fields) == 2 && fields[0] != http.MethodGet && fields[0] != http.MethodHead {
			mutations = append(mutations, request)
		}
	}
	return mutations
}

func newStaleDockerInspectEngine(
	t *testing.T, status int, state string, delay ...time.Duration,
) (*staleDockerInspectEngine, *httptest.Server) {
	t.Helper()
	engine := &staleDockerInspectEngine{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		engine.record(r.Method, r.URL.Path)
		switch {
		case strings.HasSuffix(r.URL.Path, "/version"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.41", "Arch": "amd64"})
		case strings.HasSuffix(r.URL.Path, "/containers/"+dockerLaunchedContainerID+"/json"):
			if len(delay) > 0 && delay[0] > 0 {
				time.Sleep(delay[0])
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if status == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"Id": dockerLaunchedContainerID,
					"State": map[string]any{
						"Status":  state,
						"Running": state == "running",
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "injected inspect failure"})
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return engine, server
}

type staleDockerFixture struct {
	manager   *Manager
	engine    *staleDockerInspectEngine
	execution *AgentExecution
	repo      *tasksqlite.Repository
}

func newStaleDockerFixture(
	t *testing.T, inspectStatus int, runtimeName executor.Name, state string, inspectDelay ...time.Duration,
) *staleDockerFixture {
	t.Helper()
	engine, server := newStaleDockerInspectEngine(t, inspectStatus, state, inspectDelay...)
	dockerExec := newLocalDockerTestExecutor(t, server)
	mgr := newDockerLaunchRollbackManager(t, dockerExec)
	repo, _ := runOwnerTestRepository(t)
	mgr.SetExecutorRunningWriter(repo)
	helper := newRemoteProjectMCPHelper(t, true)
	helper.mu.Lock()
	helper.instanceID = "stale-execution"
	helper.sessionID = "stale-session"
	helper.mu.Unlock()
	execution := newRemoteProjectMCPExecution(t, helper.client(t))
	execution.ID = "stale-execution"
	execution.SessionID = "stale-session"
	execution.RuntimeName = runtimeName
	execution.ExecutorType = string(models.ExecutorTypeLocalDocker)
	execution.ContainerID = dockerLaunchedContainerID
	execution.Status = v1.AgentStatusFailed
	require.NoError(t, mgr.executionStore.Add(execution))
	require.NoError(t, mgr.persistExecutorRunningResult(t.Context(), execution))
	agentConfig, ok := mgr.registry.Get("pi-acp")
	require.True(t, ok)
	require.NoError(t, mgr.materializeRuntimeProjectMCPWithPreparation(
		t.Context(), execution, agentConfig, nil, string(models.ExecutorTypeLocalDocker), nil,
	))
	helper.server.Close()
	return &staleDockerFixture{
		manager: mgr, engine: engine, execution: execution, repo: repo,
	}
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-002.1
func TestDockerStaleProjectMCPCleanup(t *testing.T) {
	t.Run("confirmed absence retires the stale execution", func(t *testing.T) {
		fixture := newStaleDockerFixture(t, http.StatusNotFound, executor.NameDocker, "running")
		checkpoints := 0
		require.NoError(t, fixture.manager.cleanupStaleExecutionWithCheckpoint(
			t.Context(), fixture.execution,
			func(context.Context) error { checkpoints++; return nil },
		))

		require.Equal(t, 1, checkpoints)
		_, tracked := fixture.manager.executionStore.Get(fixture.execution.ID)
		require.False(t, tracked)
		_, rowErr := fixture.repo.GetExecutorRunningBySessionID(t.Context(), fixture.execution.SessionID)
		require.ErrorIs(t, rowErr, models.ErrExecutorRunningNotFound)
		requests := fixture.engine.snapshot()
		require.True(t, containsDockerRequest(requests, http.MethodGet, "/containers/"+dockerLaunchedContainerID+"/json"), "requests = %v", requests)
		require.Empty(t, fixture.engine.mutations(), "confirmed absence must not mutate Docker")
	})

	t.Run("failed checkpoint preserves retry state until a successful retry", func(t *testing.T) {
		fixture := newStaleDockerFixture(t, http.StatusNotFound, executor.NameDocker, "running")
		failed := errors.New("injected checkpoint failure")
		err := fixture.manager.cleanupStaleExecutionWithCheckpoint(
			t.Context(), fixture.execution, func(context.Context) error { return failed },
		)
		require.ErrorIs(t, err, failed)
		_, tracked := fixture.manager.executionStore.Get(fixture.execution.ID)
		require.True(t, tracked, "a failed checkpoint leaves the execution retryable")
		_, rowErr := fixture.repo.GetExecutorRunningBySessionID(t.Context(), fixture.execution.SessionID)
		require.NoError(t, rowErr, "a failed checkpoint must retain the persisted row")

		require.NoError(t, fixture.manager.cleanupStaleExecutionWithCheckpoint(t.Context(), fixture.execution, nil))
		_, tracked = fixture.manager.executionStore.Get(fixture.execution.ID)
		require.False(t, tracked)
		require.Empty(t, fixture.engine.mutations())
	})

	t.Run("live sibling and rotated successor inventory survive", func(t *testing.T) {
		fixture := newStaleDockerFixture(t, http.StatusNotFound, executor.NameDocker, "running")
		sibling := newAttachedDockerExecution(t, "live-sibling", "live-sibling-session")
		require.NoError(t, fixture.manager.executionStore.Add(sibling))

		row, err := fixture.repo.GetExecutorRunningBySessionID(t.Context(), fixture.execution.SessionID)
		require.NoError(t, err)
		row.AgentExecutionID = "successor-execution"
		require.NoError(t, fixture.repo.UpsertExecutorRunning(t.Context(), row))

		require.NoError(t, fixture.manager.CleanupStaleExecutionBySessionID(t.Context(), fixture.execution.SessionID))
		_, tracked := fixture.manager.executionStore.Get(sibling.ID)
		require.True(t, tracked, "an unrelated live session must remain tracked")
		current, rowErr := fixture.repo.GetExecutorRunningBySessionID(t.Context(), fixture.execution.SessionID)
		require.NoError(t, rowErr)
		require.Equal(t, "successor-execution", current.AgentExecutionID,
			"a rotated inventory row belongs to its successor")
		require.Empty(t, fixture.engine.mutations())

		require.NoError(t, fixture.manager.CleanupStaleExecutionBySessionID(t.Context(), fixture.execution.SessionID),
			"repeated cleanup is idempotent")
	})
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-002.1
func TestDockerStaleCleanupKeepsContainerSharedWithLiveSibling(t *testing.T) {
	engine, server := newRecordingDockerEngine(t)
	dockerExec := newLocalDockerTestExecutor(t, server)
	mgr := newDockerLaunchRollbackManager(t, dockerExec)
	stale := newAttachedDockerExecution(t, "stale-execution", "stale-session")
	stale.Status = v1.AgentStatusFailed
	sibling := newAttachedDockerExecution(t, "live-sibling", "live-sibling-session")
	sibling.Status = v1.AgentStatusRunning
	require.NoError(t, mgr.executionStore.Add(stale))
	require.NoError(t, mgr.executionStore.Add(sibling))

	err := mgr.CleanupStaleExecutionBySessionID(t.Context(), stale.SessionID)
	require.ErrorIs(t, err, errSharedLocalDockerContainer,
		"stale cleanup must not stop a container another execution still uses")
	_, staleTracked := mgr.executionStore.Get(stale.ID)
	require.True(t, staleTracked, "a shared-container block stays retryable")
	_, siblingTracked := mgr.executionStore.Get(sibling.ID)
	require.True(t, siblingTracked, "the live sibling keeps its execution and container")
	require.Empty(t, engine.snapshot(), "the shared container must receive no Docker request")
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-002.2
func TestDockerStaleCleanupRejectsNonCanonicalContainerReferences(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reference string
	}{
		{"empty", ""},
		{"docker name", "shared-container"},
		{"short id", "0123456789ab"},
		{"truncated id", strings.Repeat("a", 63)},
		{"oversized id", strings.Repeat("a", 65)},
		{"non-hex id", strings.Repeat("g", 64)},
		{"uppercase id", strings.ToUpper(strings.Repeat("a", 64))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newStaleDockerFixture(t, http.StatusNotFound, executor.NameDocker, "running")
			fixture.execution.ContainerID = tc.reference

			err := fixture.manager.CleanupStaleExecutionBySessionID(t.Context(), fixture.execution.SessionID)
			require.Error(t, err, "an uncertain reference cannot prove absence")
			require.Contains(t, err.Error(), "release stale project MCP files")
			_, tracked := fixture.manager.executionStore.Get(fixture.execution.ID)
			require.True(t, tracked, "an uncertain reference keeps the execution tracked")
			require.Empty(t, fixture.engine.snapshot(), "a noncanonical reference must not reach Docker inspect")
		})
	}
}

// @covers AC-EXECUTORS-LOCAL-DOCKER-002.2
func TestDockerStaleCleanupUncertaintyRetainsFailure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		state     string
		runtime   executor.Name
		wantProbe bool
	}{
		{"running container", http.StatusOK, "running", executor.NameDocker, true},
		{"stopped container", http.StatusOK, "exited", executor.NameDocker, true},
		{"daemon forbids inspect with an error message", http.StatusForbidden, "running", executor.NameDocker, true},
		{"daemon fails inspect with the same error message", http.StatusInternalServerError, "running", executor.NameDocker, true},
		{"non-Docker execution has no absence fallback", http.StatusNotFound, "running", executor.NameKubernetes, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newStaleDockerFixture(t, tc.status, tc.runtime, tc.state)
			err := fixture.manager.CleanupStaleExecutionBySessionID(t.Context(), fixture.execution.SessionID)
			require.Error(t, err, "only typed inspect absence permits retirement after helper failure")
			require.Contains(t, err.Error(), "release stale project MCP files")
			require.NotContains(t, err.Error(), "injected inspect failure")
			_, tracked := fixture.manager.executionStore.Get(fixture.execution.ID)
			require.True(t, tracked, "an uncertain container identity keeps tracking")
			require.Empty(t, fixture.engine.mutations(), "retry must not mutate Docker")
			if !tc.wantProbe {
				require.Empty(t, fixture.engine.snapshot(), "other runtimes must not inspect Local Docker")
			}
		})
	}

	t.Run("daemon inspect timeout is uncertainty", func(t *testing.T) {
		fixture := newStaleDockerFixture(
			t, http.StatusNotFound, executor.NameDocker, "running", dockerContainerAbsenceProbeTimeout+time.Second,
		)
		err := fixture.manager.CleanupStaleExecutionBySessionID(t.Context(), fixture.execution.SessionID)
		require.Error(t, err, "a timed-out inspection is not proof of absence")
		require.Contains(t, err.Error(), "release stale project MCP files")
		_, tracked := fixture.manager.executionStore.Get(fixture.execution.ID)
		require.True(t, tracked)
		require.Empty(t, fixture.engine.mutations())
	})

	t.Run("unavailable daemon is uncertainty", func(t *testing.T) {
		engine, server := newStaleDockerInspectEngine(t, http.StatusNotFound, "running")
		dockerExec := newLocalDockerTestExecutor(t, server)
		mgr := newDockerLaunchRollbackManager(t, dockerExec)
		helper := newRemoteProjectMCPHelper(t, true)
		helper.mu.Lock()
		helper.instanceID = "stale-execution"
		helper.sessionID = "stale-session"
		helper.mu.Unlock()
		execution := newRemoteProjectMCPExecution(t, helper.client(t))
		execution.ID = "stale-execution"
		execution.SessionID = "stale-session"
		execution.RuntimeName = executor.NameDocker
		execution.ExecutorType = string(models.ExecutorTypeLocalDocker)
		execution.ContainerID = dockerLaunchedContainerID
		require.NoError(t, mgr.executionStore.Add(execution))
		agentConfig, ok := mgr.registry.Get("pi-acp")
		require.True(t, ok)
		require.NoError(t, mgr.materializeRuntimeProjectMCPWithPreparation(
			t.Context(), execution, agentConfig, nil, string(models.ExecutorTypeLocalDocker), nil,
		))
		server.Close()
		helper.server.Close()

		err := mgr.CleanupStaleExecutionBySessionID(t.Context(), execution.SessionID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "release stale project MCP files")
		_, tracked := mgr.executionStore.Get(execution.ID)
		require.True(t, tracked)
		require.Empty(t, engine.mutations(), "an unavailable daemon is not proof of absence")
	})
}
