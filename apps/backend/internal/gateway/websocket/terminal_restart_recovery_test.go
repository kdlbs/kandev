package websocket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	gorillaws "github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/registry"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// restartedStandalone stands in for the host runtime after a backend restart.
type restartedStandalone struct {
	lifecycle.ExecutorBackend
	runner    *process.InteractiveRunner
	client    *agentctl.Client
	recovered []*lifecycle.ExecutorInstance
	created   int
}

func (*restartedStandalone) Name() executor.Name               { return executor.NameStandalone }
func (*restartedStandalone) HealthCheck(context.Context) error { return nil }
func (*restartedStandalone) RequiresCloneURL() bool            { return false }
func (*restartedStandalone) ShouldApplyPreferredShell() bool   { return false }
func (*restartedStandalone) IsAlwaysResumable() bool           { return false }
func (e *restartedStandalone) GetInteractiveRunner() *process.InteractiveRunner {
	return e.runner
}
func (*restartedStandalone) StopInstance(context.Context, *lifecycle.ExecutorInstance, bool) error {
	return nil
}
func (e *restartedStandalone) RecoverInstances(context.Context, []*models.ExecutorRunning) ([]*lifecycle.ExecutorInstance, error) {
	return e.recovered, nil
}
func (e *restartedStandalone) CreateInstance(_ context.Context, req *lifecycle.ExecutorCreateRequest) (*lifecycle.ExecutorInstance, error) {
	e.created++
	return &lifecycle.ExecutorInstance{
		InstanceID: req.InstanceID, TaskID: req.TaskID, SessionID: req.SessionID,
		RuntimeName: executor.NameStandalone, Client: e.client,
		WorkspacePath: req.WorkspacePath, Env: map[string]string{},
	}, nil
}

type mockAgentProfile struct{}

func (mockAgentProfile) ResolveProfile(_ context.Context, profileID string) (*lifecycle.AgentProfileInfo, error) {
	return &lifecycle.AgentProfileInfo{ProfileID: profileID, AgentID: "mock-agent", AgentName: "mock-agent"}, nil
}

type readyWorkspace struct{ info lifecycle.WorkspaceInfo }

func (p readyWorkspace) GetWorkspaceInfoForSession(context.Context, string, string) (*lifecycle.WorkspaceInfo, error) {
	info := p.info
	return &info, nil
}

func (p readyWorkspace) GetWorkspaceInfoForEnvironment(context.Context, string) (*lifecycle.WorkspaceInfo, error) {
	info := p.info
	return &info, nil
}

type testShellPreference string

func (s testShellPreference) PreferredShell(context.Context) (string, error) {
	return string(s), nil
}

func TestUserShellOpensForReadyEnvironmentAfterRestart(t *testing.T) {
	for _, tc := range []struct {
		name        string
		readopted   bool
		wantCreated int
	}{
		{name: "agent re-adopted without a recorded worktree", readopted: true},
		{name: "no live execution", wantCreated: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
			require.NoError(t, err)
			workspace, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			}))
			t.Cleanup(agent.Close)
			target, err := url.Parse(agent.URL)
			require.NoError(t, err)
			port, err := strconv.Atoi(target.Port())
			require.NoError(t, err)

			backend := &restartedStandalone{
				runner: process.NewInteractiveRunner(nil, log, 0),
				client: agentctl.NewClient(target.Hostname(), port, log),
			}
			if tc.readopted {
				backend.recovered = []*lifecycle.ExecutorInstance{{
					InstanceID: "exec-1", TaskID: "task-1", SessionID: "session-1", AgentProfileID: "profile-1",
					RuntimeName: executor.NameStandalone, Client: backend.client, Env: map[string]string{},
				}}
			}
			agents := registry.NewRegistry(log)
			agents.LoadDefaults()
			executors := lifecycle.NewExecutorRegistry(log)
			executors.Register(backend)
			manager := lifecycle.NewManager(agents, &mockEventBus{}, executors, &mockCredsMgr{}, mockAgentProfile{}, nil,
				lifecycle.ExecutorFallbackDeny, t.TempDir(), log)
			manager.SetWorkspaceInfoProvider(readyWorkspace{info: lifecycle.WorkspaceInfo{
				TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "env-1",
				WorkspacePath: workspace, ExecutorType: string(models.ExecutorTypeLocal), AgentID: "mock-agent",
			}})
			require.NoError(t, manager.Start(context.Background()))
			t.Cleanup(func() { _ = manager.Stop() })
			t.Cleanup(func() { _ = backend.runner.StopUserShell(context.Background(), "env-1", "shell-1") })

			router := gin.New()
			router.GET("/terminal/*target", NewTerminalHandler(manager, testShellPreference("/bin/sh"), nil, log).HandleTerminalWS)
			server := httptest.NewServer(router)
			t.Cleanup(server.Close)
			conn, response, err := gorillaws.DefaultDialer.Dial(
				"ws"+strings.TrimPrefix(server.URL, "http")+"/terminal/environment/env-1?terminalId=shell-1", nil)
			if err != nil && response != nil {
				t.Fatalf("terminal open: status %d: %v", response.StatusCode, err)
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = conn.Close() })
			require.Equal(t, tc.wantCreated, backend.created)

			// The first resize starts the PTY; pwd proves which directory it uses.
			require.NoError(t, conn.WriteMessage(gorillaws.BinaryMessage, append([]byte{0x01}, []byte(`{"cols":200,"rows":24}`)...)))
			require.NoError(t, conn.WriteMessage(gorillaws.BinaryMessage, []byte("pwd\n")))
			require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
			var output strings.Builder
			for !strings.Contains(output.String(), workspace) {
				_, data, err := conn.ReadMessage()
				require.NoError(t, err, "output so far: %q", output.String())
				output.Write(data)
			}
		})
	}
}
