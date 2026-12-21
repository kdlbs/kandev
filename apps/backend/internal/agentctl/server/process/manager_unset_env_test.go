package process

import (
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/opencode"
)

func configureWithUnset(t *testing.T, m *Manager, env map[string]string, unset []string) {
	t.Helper()
	if err := m.ConfigureRuntimeWithAuthPolicy("agent run", nil, false, env, "", nil, false, false, false,
		nil, nil, opencode.Runtime{}, launchwrapper.Spec{}, "", false, nil, nil, &types.AgentEnvironmentReload{UnsetEnv: unset}); err != nil {
		t.Fatalf("configure: %v", err)
	}
}

// A binding removed by configure stays absent from terminals and workspace
// processes even when agentctl inherited the key from its own environment.
func TestRemovedBindingIsFilteredFromInheritedShellAndProcessEnvironment(t *testing.T) {
	t.Setenv("QA_BAKED_TOKEN", "baked")
	log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	m := NewManager(&config.InstanceConfig{WorkDir: t.TempDir(), AgentEnv: config.CollectAgentEnvWithoutAdditional()}, log)

	configureWithUnset(t, m, nil, []string{"QA_BAKED_TOKEN"})

	cfg, err := m.buildShellConfigWithAgentEnv(m.agentEnvSnapshot())
	if err != nil {
		t.Fatalf("shell config: %v", err)
	}
	if !slices.Contains(cfg.UnsetEnv, "QA_BAKED_TOKEN") {
		t.Fatalf("agent shell unset = %v, want QA_BAKED_TOKEN", cfg.UnsetEnv)
	}
	req, err := m.buildProcessRequest(StartProcessRequest{Command: "true"})
	if err != nil {
		t.Fatalf("process request: %v", err)
	}
	if env := mergeEnvWithStrip(req.Env, req.UnsetEnv); slices.Contains(env, "QA_BAKED_TOKEN=baked") {
		t.Fatal("a new workspace process inherited the removed binding")
	}

	configureWithUnset(t, m, map[string]string{"QA_BAKED_TOKEN": "rebound"}, nil)
	cfg, _ = m.buildShellConfigWithAgentEnv(m.agentEnvSnapshot())
	if slices.Contains(cfg.UnsetEnv, "QA_BAKED_TOKEN") {
		t.Fatal("a rebound key must no longer be filtered")
	}
}
