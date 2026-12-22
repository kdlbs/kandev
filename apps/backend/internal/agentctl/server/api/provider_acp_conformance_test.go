package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementClaude(t *testing.T) {
	for _, protocol := range []string{"v1", "v2"} {
		t.Run(protocol, func(t *testing.T) { checkClaudeReplacement(t, protocol) })
	}
}

func checkClaudeReplacement(t *testing.T, protocol string) {
	cache := os.Getenv("KANDEV_CLAUDE_MCP_CONFORMANCE_CACHE")
	if runtime.GOOS != "linux" || cache == "" {
		t.Skip("requires isolated npm cache with pinned Claude ACP on Linux")
	}
	home := t.TempDir()
	var calls, diagnostics, configuration atomic.Int32
	var continued atomic.Bool
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/messages") {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Tools    []struct{ Name string }
			Stream   bool
			Messages json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		calls.Add(1)
		if strings.Contains(string(body.Messages), "What tools are available now?") && strings.Count(string(body.Messages), "What tools are available?") == 1 && strings.Count(string(body.Messages), "Is Configuration available?") == 1 {
			continued.Store(true)
		}
		for _, tool := range body.Tools {
			if strings.HasPrefix(tool.Name, "mcp__kandev-diagnostics__") {
				diagnostics.Add(1)
			}
			if strings.HasPrefix(tool.Name, "mcp__kandev-configuration__") {
				configuration.Add(1)
			}
		}
		writeClaudeResponse(w, body.Stream)
	}))
	defer model.Close()
	var native string
	s, _ := newNativeProviderFixture(t, func(cfg *config.InstanceConfig) {
		cfg.AgentType = "claude-acp"
		cfg.Protocol = "acp"
		cfg.PreferACPV2 = protocol == "v2"
		cfg.AgentArgs = managedruntime.ManagedNPMCommand("@agentclientprotocol/claude-agent-acp@0.109.0", false)
		cfg.AgentEnv = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "CLAUDE_CONFIG_DIR=" + filepath.Join(home, ".claude"), "npm_config_cache=" + cache, "npm_config_offline=true", "ANTHROPIC_API_KEY=fixture", "ANTHROPIC_BASE_URL=" + model.URL, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1", "ENABLE_TOOL_SEARCH=false", "CLAUDE_AGENT_ACP_PROTOCOL=" + protocol}
	}, func(ctx context.Context, provider adapter.AgentAdapter, servers []types.McpServer) {
		var err error
		native, err = provider.NewSession(ctx, servers)
		require.NoError(t, err)
		require.NotEmpty(t, native)
		require.NoError(t, provider.Prompt(ctx, "What tools are available?", nil, 1))
	})
	require.Equal(t, "v"+fmt.Sprint(s.procMgr.ACPProtocolVersion()), protocol)
	after := awaitConformanceTurn(t, s, 0)
	before := calls.Load()
	require.Positive(t, before)
	require.Positive(t, diagnostics.Swap(0))
	forkClaudeDecoy(t, cache, home, s.cfg.WorkDir, native)
	for _, pkg := range []p.PackageID{p.PackageConfiguration, p.PackageRichOutput, p.PackageDiagnostics} {
		source, err := s.procMgr.ProviderReplacementSource()
		require.NoError(t, err)
		require.Equal(t, native, source.NativeSessionID)
		require.EventuallyWithT(t, func(c *assert.CollectT) { assert.NoError(c, s.verifyProviderReplacementSource(t.Context(), source)) }, 8*time.Second, 250*time.Millisecond)
		exclude := p.PackageDiagnostics
		if pkg != p.PackageConfiguration {
			exclude = p.PackageConfiguration
		}
		replaceConformancePackages(t, s, source, string(pkg), pkg, exclude)
		require.Equal(t, native, s.procMgr.GetSessionID())
		require.Equal(t, before, calls.Load())
		if pkg == p.PackageConfiguration {
			require.NoError(t, s.procMgr.GetAdapter().Prompt(t.Context(), "Is Configuration available?", nil, 2))
			after = awaitConformanceTurn(t, s, after)
			require.Positive(t, configuration.Swap(0))
			require.Zero(t, diagnostics.Load())
			before = calls.Load()
		}
	}
	require.NoError(t, s.procMgr.GetAdapter().Prompt(t.Context(), "What tools are available now?", nil, 3))
	awaitConformanceTurn(t, s, after)
	require.Positive(t, diagnostics.Load())
	require.Zero(t, configuration.Load())
	require.True(t, continued.Load(), "the follow-up should contain the original question exactly once")
}

func writeClaudeResponse(w http.ResponseWriter, stream bool) {
	const msg = `{"id":"msg_demo","model":"claude-opus-4-6","role":"assistant","type":"message","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":15,"output_tokens":1}}`
	if !stream {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, strings.Replace(strings.Replace(msg, "[]", `[{"type":"text","text":"hello"}]`, 1), "null", `"end_turn"`, 1))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, data := range []string{
		`{"type":"message_start","message":` + msg + `}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":1}}`,
		`{"type":"message_stop"}`,
	} {
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", strings.Split(data, "\"")[3], data)
	}
}

// A later transcript in the same project makes a "resume latest" error observable.
func forkClaudeDecoy(t *testing.T, cache, home, workDir, id string) {
	t.Helper()
	modules, err := filepath.Glob(filepath.Join(cache, "_npx", "*", "node_modules", "@anthropic-ai", "claude-agent-sdk", "sdk.mjs"))
	require.NoError(t, err)
	require.Len(t, modules, 1)
	script := `const {forkSession} = await import(process.argv[1]);
 const fork = await forkSession(process.argv[2],{dir:process.cwd()});
 process.stdout.write(fork.sessionId);`
	cmd := exec.CommandContext(t.Context(), "node", "--input-type=module", "--eval", script, modules[0], id)
	cmd.Dir = workDir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "CLAUDE_CONFIG_DIR=" + filepath.Join(home, ".claude")}
	other, err := cmd.CombinedOutput()
	require.NoError(t, err, string(other))
	require.NotEmpty(t, other)
	require.NotEqual(t, id, string(other))
}
