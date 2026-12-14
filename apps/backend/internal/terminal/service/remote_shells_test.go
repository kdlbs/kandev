package service

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestRemoteShellListParkAndDestroy(t *testing.T) {
	svc, _ := setupService(t)
	ctx := context.Background()
	const envID = "env-shared"
	owner := types.ShellTerminalScope{TaskID: "task-a", EnvironmentID: envID}
	environment := types.ShellTerminalScope{EnvironmentID: envID}
	term, err := svc.Create(ctx, owner.TaskID, envID, "")
	require.NoError(t, err)
	var lists, deletes atomic.Int32
	var denyStop atomic.Bool
	client := terminalTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			lists.Add(1)
			_ = json.NewEncoder(w).Encode([]types.ShellTerminalState{
				{TerminalID: term.ID, Scope: owner, Running: true},
				{TerminalID: "script-1", Scope: environment, Running: true},
				{TerminalID: "script-foreign", Scope: types.ShellTerminalScope{EnvironmentID: "env-other"}, Running: true},
			})
		case http.MethodDelete:
			deletes.Add(1)
			if r.URL.Query().Get("task_id") != owner.TaskID || r.URL.Query().Get("environment_id") != envID ||
				!strings.HasSuffix(r.URL.Path, "/"+term.ID) || denyStop.Load() {
				w.WriteHeader(http.StatusBadGateway)
			}
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	svc.SetRemoteShellResolver(func(_ context.Context, scope types.ShellTerminalScope) (string, func() (*agentctl.Client, func())) {
		if scope == owner || scope == environment {
			return "exec-a", func() (*agentctl.Client, func()) { return client, func() {} }
		}
		return "", nil
	})
	require.NoError(t, svc.Park(ctx, owner.TaskID, term.ID))
	rows, scripts, err := svc.ListInEnvironment(ctx, owner.TaskID, envID, true)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, PTYStatusRunning, rows[0].PTYStatus)
	require.Equal(t, map[string]bool{"script-1": true}, scripts)
	require.EqualValues(t, 1, lists.Load())
	require.Zero(t, deletes.Load())

	require.ErrorIs(t, svc.DestroyInEnvironment(ctx, "task-b", envID, term.ID), ErrTaskMismatch)
	require.Zero(t, deletes.Load())
	denyStop.Store(true)
	require.Error(t, svc.DestroyInEnvironment(ctx, owner.TaskID, envID, term.ID))
	require.EqualValues(t, 1, deletes.Load())
	_, err = svc.OwnerForTerminal(ctx, envID, term.ID)
	require.NoError(t, err)
	denyStop.Store(false)
	require.NoError(t, svc.DestroyInEnvironment(ctx, owner.TaskID, envID, term.ID))
	require.EqualValues(t, 2, deletes.Load())
}

func terminalTestClient(t *testing.T, handler http.HandlerFunc) *agentctl.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	host, portText, err := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	log, err := logger.NewFromZap(zap.NewNop())
	require.NoError(t, err)
	client := agentctl.NewClient(host, port, log)
	t.Cleanup(client.Close)
	return client
}
