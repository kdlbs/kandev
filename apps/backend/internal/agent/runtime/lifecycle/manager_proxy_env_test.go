package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

func TestOpenCodeConfigIsStrippedOnlyForProxyLaunches(t *testing.T) {
	t.Parallel()

	agent := agents.NewOpenCodeACP()
	nonProxy := agentProviderEnvKeysForPolicy(agent, authmode.Executor, nil, nil)
	require.NotContains(t, nonProxy, "OPENCODE_CONFIG")
	require.NotContains(t, nonProxy, "OPENCODE_CONFIG_CONTENT")

	env := map[string]string{
		"OPENCODE_CONFIG":         "/home/user/opencode.json",
		"OPENCODE_CONFIG_CONTENT": `{"theme":"user"}`,
		"KEEP_ME":                 "yes",
	}
	filterProviderEnvByKeys(env, nonProxy, nil)
	require.Equal(t, "/home/user/opencode.json", env["OPENCODE_CONFIG"])
	require.Equal(t, `{"theme":"user"}`, env["OPENCODE_CONFIG_CONTENT"])
	require.Equal(t, "yes", env["KEEP_ME"])

	proxyKeys := proxyLaunchStripKeys(
		&LaunchRequest{LLMProxy: &llmproxy.Intent{}}, agent)
	require.Contains(t, proxyKeys, "OPENCODE_CONFIG")
	require.Contains(t, proxyKeys, "OPENCODE_CONFIG_CONTENT")
	filterProviderEnvByKeys(env, proxyKeys, nil)
	require.NotContains(t, env, "OPENCODE_CONFIG")
	require.NotContains(t, env, "OPENCODE_CONFIG_CONTENT")
	require.Equal(t, "yes", env["KEEP_ME"])
}

func TestBuildPassthroughEnvExecutorModeKeepsUserOpenCodeConfig(t *testing.T) {
	t.Parallel()

	mgr := newTestManager(t)
	execution := &AgentExecution{
		ID:                   "exec-1",
		TaskID:               "task-1",
		SessionID:            "session-1",
		AgentAuthMode:        authmode.Executor,
		AgentProviderEnvKeys: remoteauth.ProviderEnvKeys(agents.NewOpenCodeACP()),
	}
	execution.setRuntimeEnvironment(map[string]string{
		"OPENCODE_CONFIG":         "/home/user/opencode.json",
		"OPENCODE_CONFIG_CONTENT": `{"theme":"user"}`,
		"OPENAI_API_KEY":          "ambient",
		"KEEP_ME":                 "yes",
	})

	env, err := mgr.buildPassthroughEnv(context.Background(), execution, nil)
	require.NoError(t, err)
	require.Equal(t, "/home/user/opencode.json", env["OPENCODE_CONFIG"])
	require.Equal(t, `{"theme":"user"}`, env["OPENCODE_CONFIG_CONTENT"])
	require.NotContains(t, env, "OPENAI_API_KEY")
	require.Equal(t, "yes", env["KEEP_ME"])
}
