package process

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/config"
	llmproxytypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func newLLMProxyAdapterManager(t *testing.T, agentType string, routes ...string) *Manager {
	t.Helper()
	log := newTestLogger(t)
	homeDir := t.TempDir()
	cfg := &config.InstanceConfig{
		WorkDir:   t.TempDir(),
		HomeDir:   homeDir,
		AgentType: agentType,
		AgentEnv: []string{
			"HOME=" + homeDir,
			"OPENAI_API_KEY=ambient",
			"ANTHROPIC_API_KEY=ambient",
			"UNRELATED=1",
		},
	}
	manager := NewManager(cfg, log)
	proxy := llmproxy.New(llmproxy.Config{Logger: log})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	manager.SetLLMProxy(proxy)
	intentRoutes := make([]llmproxytypes.Route, 0, len(routes))
	for _, route := range routes {
		intentRoutes = append(intentRoutes, llmproxytypes.Route{
			ID: route, Provider: llmproxytypes.ProviderForRouteID(route),
		})
	}
	manager.cfg.LLMProxy = &llmproxytypes.Intent{
		Mode:    llmproxytypes.ModeA1Static,
		Adapter: llmProxyAdapterForTest(t, agentType),
		Owner:   llmproxytypes.Owner{SessionID: "session-1", ExecutionID: "execution-1", HarnessGeneration: 1},
		Routes:  intentRoutes,
	}
	return manager
}

func llmProxyAdapterForTest(t *testing.T, agentType string) llmproxytypes.AdapterID {
	t.Helper()
	switch agentType {
	case "codex-acp":
		return llmproxytypes.AdapterCodexACP
	case "codex-app-server":
		return llmproxytypes.AdapterCodexAppServe
	case "claude-acp":
		return llmproxytypes.AdapterClaude
	case "opencode-acp":
		return llmproxytypes.AdapterOpenCode
	case "omp-acp":
		return llmproxytypes.AdapterOMP
	default:
		t.Fatalf("no test adapter for %s", agentType)
		return ""
	}
}

func TestLLMProxyLegacyCoreIntentKeepsGenericEnv(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "codex-acp", "/openai")
	manager.cfg.LLMProxy.Adapter = ""
	require.NoError(t, manager.prepareLLMProxyAdapter())
	joined := strings.Join(manager.llmProxyEnv, "\n")
	require.Contains(t, joined, llmproxy.EnvBaseURL+"=")
	require.Contains(t, joined, llmproxy.EnvToken+"=")
	require.Nil(t, manager.cfg.ProviderGatewayAuth)
	require.Contains(t, strings.Join(manager.cfg.AgentEnv, "\n"), "OPENAI_API_KEY=ambient")
}

func TestLLMProxyCodexACPAdapter(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "codex-acp", "/openai")
	require.NoError(t, manager.prepareLLMProxyAdapter())
	require.NotNil(t, manager.cfg.ProviderGatewayAuth)
	require.Equal(t, "gateway", manager.cfg.ProviderGatewayAuth.MethodID)
	gateway := manager.cfg.ProviderGatewayAuth.Meta["gateway"].(map[string]any)
	require.Equal(t, manager.llmProxyPendingNonce,
		strings.TrimPrefix(gateway["headers"].(map[string]any)["Authorization"].(string), "Bearer "))
	require.True(t, strings.HasSuffix(gateway["baseUrl"].(string), "/openai"))
	require.NotContains(t, strings.Join(manager.cfg.AgentEnv, "\n"), "OPENAI_API_KEY")
	require.Contains(t, strings.Join(manager.cfg.AgentEnv, "\n"), "UNRELATED=1")
	require.Contains(t, manager.cfg.StripEnv, "OPENAI_API_KEY")
	require.NotContains(t, strings.Join(manager.trackerGitEnvironment(), "\n"), "OPENAI_API_KEY")
	require.NotContains(t, strings.Join(manager.llmProxyEnv, "\n"), llmProxyNonceEnv+"=")
}

func TestLLMProxyCodexAppServerAdapter(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "codex-app-server", "/openai")
	require.NoError(t, manager.prepareLLMProxyAdapter())
	joined := strings.Join(manager.llmProxyEnv, "\n")
	require.Contains(t, joined, "OPENAI_API_KEY="+manager.llmProxyPendingNonce)
	require.Contains(t, joined, "OPENAI_BASE_URL=http://127.0.0.1:")
	require.Contains(t, joined, "/openai")
	require.NotContains(t, joined, "ambient")
}

func TestLLMProxyClaudeAdapter(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "claude-acp", "/anthropic")
	require.NoError(t, manager.prepareLLMProxyAdapter())
	joined := strings.Join(manager.llmProxyEnv, "\n")
	require.Contains(t, joined, "ANTHROPIC_AUTH_TOKEN="+manager.llmProxyPendingNonce)
	require.Contains(t, joined, "ANTHROPIC_BASE_URL=http://127.0.0.1:")
	require.Contains(t, joined, "/anthropic")
	require.NotContains(t, joined, "ambient")
}

func TestLLMProxyOpenCodeAdapter(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "opencode-acp", "/opencode/openai", "/opencode/anthropic")
	require.NoError(t, manager.prepareLLMProxyAdapter())
	path := processEnvValue(manager.llmProxyEnv, "OPENCODE_CONFIG")
	require.NotEmpty(t, path)
	require.NotContains(t, filepath.Base(filepath.Dir(path)), manager.llmProxyPendingNonce[:12],
		"proxy overlay names must not expose a nonce prefix")
	info, err := os.Stat(path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	contents, err := os.ReadFile(path)
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(contents, &document))
	providers := document["provider"].(map[string]any)
	openai := providers["openai"].(map[string]any)["options"].(map[string]any)
	require.Equal(t, "{env:KANDEV_LLM_PROXY_NONCE}", openai["apiKey"])
	require.Contains(t, openai["baseURL"], "/opencode/openai")
	require.ElementsMatch(t, []any{"openai", "anthropic"}, document["enabled_providers"])
	require.NotContains(t, string(contents), "ambient")
	require.Contains(t, processEnvValue(manager.cfg.AgentEnv, "OPENCODE_CONFIG_CONTENT"),
		`"enabled_providers"`)

	nonce := manager.llmProxyPendingNonce
	manager.bindLLMProxyGeneration(7)
	manager.endLLMProxyGeneration(7)
	_, statErr := os.Stat(path)
	require.True(t, os.IsNotExist(statErr))
	require.NotEmpty(t, nonce)
}

func TestLLMProxyOMPAdapter(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "omp-acp", "/openai", "/anthropic")
	home := processEnvValue(manager.cfg.AgentEnv, "HOME")
	stateDir := filepath.Join(home, ".state", "omp")
	manager.cfg.AgentEnv = append(manager.cfg.AgentEnv, "PI_CODING_AGENT_DIR="+stateDir)
	require.NoError(t, manager.prepareLLMProxyAdapter())
	configName := processEnvValue(manager.llmProxyEnv, "PI_CONFIG_DIR")
	require.NotEmpty(t, configName)
	require.NotContains(t, configName, manager.llmProxyPendingNonce[:12],
		"proxy overlay names must not expose a nonce prefix")
	require.False(t, filepath.IsAbs(configName))
	require.NotEmpty(t, home)
	contents, err := os.ReadFile(filepath.Join(home, configName, "agent", "models.yml"))
	require.NoError(t, err)
	require.Contains(t, string(contents), "apiKey: KANDEV_LLM_PROXY_NONCE")
	require.NotContains(t, string(contents), "ambient")
	require.Contains(t, string(contents), "baseUrl:")
	require.Empty(t, processEnvValue(manager.cfg.AgentEnv, "PI_CODING_AGENT_DIR"))
	require.Equal(t, filepath.Dir(stateDir), processEnvValue(manager.llmProxyEnv, "XDG_DATA_HOME"))

	// A replacement preparation no longer sees PI_CODING_AGENT_DIR in AgentEnv
	// but must retain the accepted state location.
	manager.clearPendingLLMProxyNonce()
	require.NoError(t, manager.prepareLLMProxyAdapter())
	require.Equal(t, filepath.Dir(stateDir), processEnvValue(manager.llmProxyEnv, "XDG_DATA_HOME"))

	nonce := manager.llmProxyPendingNonce
	manager.bindLLMProxyGeneration(11)
	manager.endLLMProxyGeneration(11)
	_, statErr := os.Stat(filepath.Join(home, configName))
	require.True(t, os.IsNotExist(statErr))
	require.NotEmpty(t, nonce)
}

func TestLLMProxyOpenCodeV2AdapterPolicy(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "opencode-acp", "/opencode/openai")
	manager.cfg.OpenCodeRuntime.Family = "v2"
	require.NoError(t, manager.prepareLLMProxyAdapter())
	contents := processEnvValue(manager.cfg.AgentEnv, "OPENCODE_CONFIG_CONTENT")
	require.NotEmpty(t, contents)
	var document map[string]any
	require.NoError(t, json.Unmarshal([]byte(contents), &document))
	require.ElementsMatch(t, []any{"openai"}, document["enabled_providers"])
	provider := document["provider"].(map[string]any)
	require.ElementsMatch(t, []any{"openai"}, provider["use"])
	settings := document["providers"].(map[string]any)["openai"].(map[string]any)["settings"].(map[string]any)
	require.Equal(t, "{env:KANDEV_LLM_PROXY_NONCE}", settings["apiKey"])
}

func TestProcessRunnerStripEnvRemovesAmbientProvider(t *testing.T) {
	t.Setenv("KANDEV_TEST_AMBIENT_PROVIDER", "ambient")
	merged := mergeEnvWithStrip(map[string]string{"KANDEV_TEST_OVERRIDE": "child"}, []string{"KANDEV_TEST_AMBIENT_PROVIDER"})
	joined := strings.Join(merged, "\n")
	require.Contains(t, joined, "KANDEV_TEST_OVERRIDE=child")
	require.NotContains(t, joined, "KANDEV_TEST_AMBIENT_PROVIDER")
}

func TestLLMProxyOpenCodeRejectsProjectProviderConfig(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "opencode-acp", "/opencode/openai")
	require.NoError(t, os.WriteFile(filepath.Join(manager.cfg.WorkDir, "opencode.json"), []byte(`{"provider":{}}`), 0o600))
	require.ErrorContains(t, manager.prepareLLMProxyAdapter(), "project provider configuration")
}

func TestLLMProxyOMPAdapterExplicitStateClear(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "omp-acp", "/openai")
	home := processEnvValue(manager.cfg.AgentEnv, "HOME")
	stateDir := filepath.Join(home, ".state", "omp")
	manager.cfg.AgentEnv = append(manager.cfg.AgentEnv, "PI_CODING_AGENT_DIR="+stateDir)
	require.NoError(t, manager.prepareLLMProxyAdapter())
	require.Equal(t, filepath.Dir(stateDir), processEnvValue(manager.llmProxyEnv, "XDG_DATA_HOME"))

	manager.cfg.AgentEnv = append(manager.cfg.AgentEnv, "PI_CODING_AGENT_DIR=")
	manager.clearPendingLLMProxyNonce()
	require.NoError(t, manager.prepareLLMProxyAdapter())
	require.Empty(t, processEnvValue(manager.llmProxyEnv, "XDG_DATA_HOME"),
		"an explicitly cleared state directory must not reuse the retained value")
}

func TestLLMProxyRejectsDuplicateOpenAISlot(t *testing.T) {
	for _, agentType := range []string{"codex-acp", "codex-app-server", "omp-acp"} {
		agentType := agentType
		t.Run(agentType+" duplicate", func(t *testing.T) {
			manager := newLLMProxyAdapterManager(t, agentType, "/openai", "/gateway/team")
			require.ErrorContains(t, manager.prepareLLMProxyAdapter(), "openai route")
		})
		t.Run(agentType+" gateway only", func(t *testing.T) {
			manager := newLLMProxyAdapterManager(t, agentType, "/gateway/team")
			require.NoError(t, manager.prepareLLMProxyAdapter())
		})
	}
}

func TestLLMProxyTypedAdaptersStripBinaryOverrides(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "codex-acp", "/openai")
	manager.cfg.AgentEnv = append(manager.cfg.AgentEnv, "CODEX_PATH=/opt/unqualified/codex")
	require.NoError(t, manager.prepareLLMProxyAdapter())
	require.Empty(t, processEnvValue(manager.cfg.AgentEnv, "CODEX_PATH"))
	require.Empty(t, processEnvValue(manager.llmProxyEnv, "CODEX_PATH"))
	require.Contains(t, strings.Join(manager.cfg.StripEnv, "\n"), "CODEX_PATH")
}

func TestLLMProxyCodexPolicyUsesChildHomeWhenCodexHomeIsUnset(t *testing.T) {
	manager := newLLMProxyAdapterManager(t, "codex-acp", "/openai")
	childHome := t.TempDir()
	manager.cfg.AgentEnv = removeEnvKeys(manager.cfg.AgentEnv, []string{"CODEX_HOME", "HOME"})
	manager.cfg.AgentEnv = append(manager.cfg.AgentEnv, "HOME="+childHome)
	require.NoError(t, manager.prepareLLMProxyAdapter())
	if _, err := os.Stat(filepath.Join(childHome, ".codex", "config.toml")); err != nil {
		t.Fatalf("Codex child config was not written to HOME/.codex: %v", err)
	}
}
