//go:build sprites_e2e

package lifecycle

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/managednpm"
)

func TestSpritesE2EAgentStartsInUntrustedMiseRepository(t *testing.T) {
	token := strings.TrimSpace(os.Getenv("SPRITES_API_TOKEN"))
	if token == "" {
		t.Skip("SPRITES_API_TOKEN not set, skipping Sprite 2 agent Node.js check")
	}
	require.NoError(t, validateRemoteContinuitySpritesCredential(token, os.Getenv(remoteContinuitySpritesDisposableOrgEnv)))

	log := newTestLogger()
	agentList := registry.NewRegistry(log)
	agentList.LoadDefaults()
	executor := NewSpritesExecutor(&noopSecretStore{}, agentList, NewAgentctlResolver(log), spritesAgentctlPort, log)
	codex, ok := agentList.Get("codex-acp")
	require.True(t, ok)
	claude, ok := agentList.Get("claude-acp")
	require.True(t, ok)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	request := func(id string, agent agents.Agent) *ExecutorCreateRequest {
		return &ExecutorCreateRequest{
			InstanceID: id, TaskID: "e2e-agent-node", SessionID: id, Protocol: "acp", AgentConfig: agent,
			Env: map[string]string{spriteAccountTokenEnv: token},
			Metadata: map[string]interface{}{
				"repository_clone_url": "https://github.com/kdlbs/kandev",
				"repository_branch":    "main",
				MetadataKeyBaseBranch:  "main",
			},
		}
	}
	firstRequest := request("e2e-node-"+randomSuffix(), codex)
	instance, err := executor.CreateInstance(ctx, firstRequest)
	require.NoError(t, err)
	name := getMetadataString(instance.Metadata, MetadataKeySpriteName)
	client := executor.newSpritesClient(token)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_ = executor.StopInstance(cleanupCtx, instance, true)
		if err := client.DeleteSprite(cleanupCtx, name); err != nil && !isSpritesNotFound(err) {
			t.Errorf("delete temporary Sprite %s: %v", name, safeSpriteProviderError(err))
		}
		_ = client.Close()
		http.DefaultClient.CloseIdleConnections()
	})
	sprite := client.Sprite(name)
	backend, err := executor.readSpriteBackend(ctx, token, name)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend, "the disposable org token must create a Sprite 2")

	sh := func(t *testing.T, script string) string {
		output, err := executor.runSpriteCommandCombined(ctx, token, sprite, backend, "bash", "-lc", script)
		require.NoError(t, err, "output: %s", output)
		return string(output)
	}

	start := func(t *testing.T, agent agents.Agent, pkg string) {
		id := "e2e-node-" + randomSuffix()
		req := request(id, agent)
		created, err := executor.createAgentInstance(ctx, token, sprite, backend, req)
		require.NoError(t, err)
		port, err := executor.setupPortForwarding(ctx, token, sprite, backend, name, id, created.Port)
		require.NoError(t, err)
		defer func() {
			executor.mu.Lock()
			proxy := executor.proxies[id]
			delete(executor.proxies, id)
			executor.mu.Unlock()
			executor.closeProxySession(proxy)
		}()
		control := agentctl.NewClient("127.0.0.1", port, log)
		defer control.Close()
		require.NoError(t, control.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
		command := []string{"npx", "--yes", "--prefer-offline", "--prefix", managednpm.NPMProjectPrefix, pkg}
		require.NoError(t, control.ConfigureAgent(ctx, strings.Join(command, " "), command, nil, "", nil))
		_, err = control.Start(ctx)
		require.NoError(t, err)
		info, err := control.Initialize(ctx, "kandev-e2e", "1")
		require.NoError(t, err)
		t.Logf("initialized %s %s", info.Name, info.Version)

		binary := strings.TrimPrefix(pkg[:strings.LastIndex(pkg, "@")], "@agentclientprotocol/")
		state := sh(t, fmt.Sprintf(`pid=$(pgrep -f '[n]ode_modules/@agentclientprotocol/%s/dist/index.js' | tail -n1)
tr '\0' ' ' </proc/$pid/cmdline; echo
agent_path=$(tr '\0' '\n' </proc/$pid/environ | sed -n 's/^PATH=//p')
cd /workspace && env PATH="$agent_path" sh -c 'command -v node'
kill $pid`, binary))
		lines := strings.Split(strings.TrimSpace(state), "\n")
		require.Len(t, lines, 2, state)
		t.Logf("agent argv: %s; node found by agent commands: %s", lines[0], lines[1])
		require.NotContains(t, lines[0], "shims")
		require.Contains(t, lines[1], "shims")
	}

	both := func(t *testing.T) {
		start(t, codex, "@agentclientprotocol/codex-acp@2.18.0")
		start(t, claude, "@agentclientprotocol/claude-agent-acp@0.120.1")
	}

	require.Contains(t, sh(t, "cd /workspace && (npx --version 2>&1 || true)"), "not trusted",
		"the premise of this check: npx in the workspace is refused")
	t.Run("untrusted mise.toml", both)
	require.Contains(t, sh(t, "cd /workspace && (mise trust --show 2>&1 || true)"), "untrusted",
		"Kandev must not trust the repository")
	sh(t, "cd /workspace && rm mise.toml && echo 'nodejs 14.21.3' > .tool-versions")
	t.Run("repository selects Node.js 14", both)
}
