package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type processCommandRecorder struct {
	mu       sync.Mutex
	requests []agentctl.StartProcessRequest
}

func (r *processCommandRecorder) add(req agentctl.StartProcessRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = append(r.requests, req)
}

func (r *processCommandRecorder) list() []agentctl.StartProcessRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]agentctl.StartProcessRequest(nil), r.requests...)
}

func newProcessCommandAgentctlClient(
	t *testing.T,
	log *logger.Logger,
	recorder *processCommandRecorder,
) *agentctl.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/processes/start":
			var req agentctl.StartProcessRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			recorder.add(req)
			output := "SETUP_SCRIPT_RAN\n" + agentctlExitMarker + "0\n"
			_ = json.NewEncoder(w).Encode(map[string]any{
				"process": map[string]any{
					"id":          "setup-process",
					"session_id":  req.SessionID,
					"kind":        req.Kind,
					"command":     req.Command,
					"working_dir": req.WorkingDir,
					"status":      "exited",
					"output": []map[string]any{{
						"stream": "stdout",
						"data":   output,
					}},
				},
			})
		case "/api/v1/processes/stop":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	require.NoError(t, err)
	host, portString, err := net.SplitHostPort(parsed.Host)
	require.NoError(t, err)
	port, err := strconv.Atoi(portString)
	require.NoError(t, err)
	return agentctl.NewClient(host, port, log)
}

func TestLaunch_WorkspaceOnlyPrepareRunsEnvironmentSetupWithoutAgentProfile(t *testing.T) {
	log := newTestLogger()
	recorder := &processCommandRecorder{}
	client := newProcessCommandAgentctlClient(t, log, recorder)
	execRegistry := NewExecutorRegistry(log)
	execRegistry.Register(&createInstanceExecutor{
		MockExecutor: MockExecutor{name: executor.NameStandalone},
		client:       client,
	})
	eventBus := &MockEventBusWithTracking{}
	mgr := NewManager(
		newTestRegistry(), eventBus, execRegistry,
		&MockCredentialsManager{}, &countingProfileResolver{err: errors.New("profile not found")}, nil,
		ExecutorFallbackWarn, "", log,
	)
	cleanupManagerStopCh(t, mgr)
	workspace := t.TempDir()

	execution, err := mgr.Launch(context.Background(), &LaunchRequest{
		TaskID:        "task-workspace-setup",
		SessionID:     "session-workspace-setup",
		ExecutorType:  string(models.ExecutorTypeMockRemote),
		WorkspacePath: workspace,
		IsEphemeral:   true,
		EnvironmentSetup: &EnvironmentSetupLaunch{
			RevisionID:        "rev-1",
			ExecutorProfileID: "profile-1",
			Kind:              "active",
			SharedScript:      "echo SETUP_SCRIPT_RAN",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, execution)
	require.Empty(t, execution.AgentProfileID)
	require.Empty(t, execution.AgentCommand)

	requests := recorder.list()
	require.Len(t, requests, 1)
	require.Equal(t, workspace, requests[0].WorkingDir)
	require.Contains(t, requests[0].Command, "echo SETUP_SCRIPT_RAN")

	completed := prepareCompletedPayloads(eventBus)
	require.Len(t, completed, 1)
	require.True(t, completed[0].Success)
	step := findEnvironmentSetupPrepareStep(completed[0].Steps, EnvironmentSetupStepKindShared)
	require.NotNil(t, step)
	require.Equal(t, PrepareStepCompleted, step.Status)
	require.Contains(t, step.Output, "SETUP_SCRIPT_RAN")
}

func findEnvironmentSetupPrepareStep(steps []PrepareStep, kind string) *PrepareStep {
	for index := range steps {
		if steps[index].EnvironmentSetupKind == kind {
			return &steps[index]
		}
	}
	return nil
}
