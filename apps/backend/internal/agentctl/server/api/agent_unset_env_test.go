package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

func TestHandleAgentConfigureUnsetsKeysBeforeApplyingOverlay(t *testing.T) {
	log := newTestLogger()
	cfg := &config.InstanceConfig{Port: 0, WorkDir: t.TempDir(), AgentEnv: []string{
		"PATH=/usr/bin", "OLD_TOKEN=baked", "KEEP=1", "ROTATED=old",
	}}
	server := NewServer(cfg, process.NewManager(cfg, log), nil, nil, log)

	body := `{"command":"agent run","env":{"ROTATED":"new"},"unset_env":["OLD_TOKEN","ROTATED"]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/configure", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("configure status = %d: %s", resp.Code, resp.Body.String())
	}
	env := slices.Clone(cfg.AgentEnv)
	slices.Sort(env)
	want := []string{"KEEP=1", "PATH=/usr/bin", "ROTATED=new"}
	if !slices.Equal(env, want) {
		t.Fatalf("AgentEnv = %q, want %q", env, want)
	}
	if !slices.Contains(SurvivalCapabilities, agentctltypes.AgentUnsetEnvCapability) {
		t.Fatalf("capability %q is not advertised", agentctltypes.AgentUnsetEnvCapability)
	}
}
