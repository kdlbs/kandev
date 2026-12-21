package instance

import (
	"context"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/pkg/agent"
)

func TestCreateInstancePropagatesWorkspaceOwnerIntoConfig(t *testing.T) {
	base := bindablePortRange(t, 1)
	mgr := NewManager(&config.Config{
		HomeDir:  t.TempDir(),
		Ports:    config.PortConfig{Base: base, Max: base},
		Defaults: config.InstanceDefaults{Protocol: agent.ProtocolACP, AgentCommand: "cat", WorkDir: t.TempDir()},
	}, newTestLogger(t))
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	var captured *config.InstanceConfig
	mgr.SetServerFactory(func(cfg *config.InstanceConfig, _ *process.Manager, _ *logger.Logger) http.Handler {
		captured = cfg
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	})
	created, err := mgr.CreateInstance(context.Background(), &CreateRequest{
		ID: "host-workspace-instance", WorkspaceID: "ws-owner-host", AgentType: "opencode-acp",
		WorkspacePath: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	if captured == nil || captured.WorkspaceID != "ws-owner-host" {
		t.Fatalf("instance config workspace = %#v, want ws-owner-host", captured)
	}
	if err := mgr.StopInstance(context.Background(), created.ID); err != nil {
		t.Fatalf("StopInstance: %v", err)
	}
}
