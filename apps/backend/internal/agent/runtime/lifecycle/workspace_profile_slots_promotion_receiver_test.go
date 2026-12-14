package lifecycle

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	agentctlclient "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/config"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/process"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
)

type promotionEnvironmentReceiver struct {
	*MockExecutor
	t        *testing.T
	observed *atomic.Value
	client   *agentctlclient.Client
	received int
}

func (receiver *promotionEnvironmentReceiver) CreateInstance(_ context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	require.FileExists(receiver.t, filepath.Join(req.WorkspacePath, "preserved.txt"))
	receiver.received++
	receiver.client = nativePromotionClient(receiver.t, req.WorkspacePath, req.Env, receiver.observed)
	return &ExecutorInstance{InstanceID: req.InstanceID, RuntimeName: agentruntime.RuntimeStandalone, WorkspacePath: req.WorkspacePath, Client: receiver.client}, nil
}

func nativePromotionClient(t *testing.T, workspace string, base map[string]string, observed *atomic.Value) *agentctlclient.Client {
	t.Helper()
	var entries []string
	for key, value := range base {
		entries = append(entries, key+"="+value)
	}
	native := process.NewManager(&config.InstanceConfig{WorkDir: workspace, AgentEnv: entries}, newTestLogger())
	t.Cleanup(func() { require.NoError(t, native.StopForTeardown(context.Background())) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/api/v1/agent/configure":
			var body struct {
				Env map[string]string `json:"env"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := native.Configure("true", []string{"/bin/sh", "-c", "true"}, true, body.Env, "", nil, false); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/api/v1/start":
			child, err := native.StartPipedProcess(process.PipedStartRequest{SessionID: "promotion-child", Command: "/bin/sh", Args: []string{"-c", `printf '%s:%s' "${TEAM_TOKEN+x}" "${TEAM_TOKEN-}"`}, WorkingDir: workspace})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_ = child.Stdin.Close()
			output, readErr := io.ReadAll(child.Stdout)
			if err := child.Wait(); err != nil || readErr != nil {
				http.Error(w, "child failed", http.StatusInternalServerError)
				return
			}
			observed.Store(string(output))
			_, _ = w.Write([]byte(`{"success":true,"command":"true"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return newTestAgentctlClient(t, server.URL, newTestLogger())
}

type promotionJoinContext struct {
	context.Context
	joined chan struct{}
	once   sync.Once
}

func (ctx *promotionJoinContext) Done() <-chan struct{} {
	ctx.once.Do(func() { close(ctx.joined) })
	return ctx.Context.Done()
}
