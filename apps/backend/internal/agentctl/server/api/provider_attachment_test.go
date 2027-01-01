package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Use an isolated pi-acp and Pi installation. A local model records what Pi
// exposes after each named load, without using developer credentials.
func TestProviderReplacementAttachmentPi(t *testing.T) {
	bin := os.Getenv("KANDEV_PI_MCP_CONFORMANCE_BIN")
	if bin == "" {
		t.Skip("requires pi and pi-acp in the isolated bin directory")
	}
	home := t.TempDir()
	type request struct {
		System   json.RawMessage
		Messages json.RawMessage
		Stream   bool
	}
	calls := make(chan request, 10)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body request
		if !strings.HasSuffix(r.URL.Path, "/messages") || json.NewDecoder(r.Body).Decode(&body) != nil {
			http.NotFound(w, r)
			return
		}
		calls <- body
		writeClaudeResponse(w, body.Stream)
	}))
	defer model.Close()
	var native string
	s, _ := newNativeProviderFixture(t, func(cfg *config.InstanceConfig) {
		configurePiFixture(t, cfg, bin, home, model.URL)
	}, func(ctx context.Context, provider adapter.AgentAdapter, servers []types.McpServer) {
		var err error
		native, err = provider.NewSession(ctx, servers)
		require.NoError(t, err)
		require.NotEmpty(t, native)
		require.NoError(t, provider.Prompt(ctx, "Which servers are available?", nil, 1))
	})
	after := awaitConformanceTurn(t, s, 0)
	require.Len(t, calls, 1)
	require.Contains(t, string((<-calls).System), "mcp__kandev_diagnostics")
	for i, pkg := range []p.PackageID{p.PackageConfiguration, p.PackageDiagnostics} {
		source, err := s.procMgr.ProviderReplacementSource()
		require.NoError(t, err)
		require.Equal(t, native, source.NativeSessionID)
		require.EventuallyWithT(t, func(c *assert.CollectT) { assert.NoError(c, s.verifyProviderReplacementSource(t.Context(), source)) }, 8*time.Second, 250*time.Millisecond)
		exclude := p.PackageDiagnostics
		if i > 0 {
			exclude = p.PackageConfiguration
		}
		replaceConformancePackages(t, s, source, string(pkg), pkg, exclude)
		require.Equal(t, native, s.procMgr.GetSessionID())
		require.Empty(t, calls)
		require.NoError(t, s.procMgr.GetAdapter().Prompt(t.Context(), fmt.Sprintf("List servers again %d", i), nil, uint64(i+2)))
		after = awaitConformanceTurn(t, s, after)
		require.Len(t, calls, 1)
		body := <-calls
		require.Contains(t, string(body.System), "mcp__kandev_"+string(pkg))
		require.NotContains(t, string(body.System), "mcp__kandev_"+string(exclude))
		require.Equal(t, 1, strings.Count(string(body.Messages), "Which servers are available?"))
	}
}

func configurePiFixture(t *testing.T, cfg *config.InstanceConfig, bin, home, modelURL string) {
	t.Helper()
	dir := filepath.Join(home, ".pi", "agent")
	require.NoError(t, os.MkdirAll(dir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"defaultProvider":"fixture","defaultModel":"model"}`), 0600))
	trust, err := json.Marshal(map[string]bool{cfg.WorkDir: true})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "trust.json"), trust, 0600))
	models := fmt.Sprintf(`{"providers":{"fixture":{"baseUrl":%q,"api":"anthropic-messages","apiKey":"test","models":[{"id":"model","name":"model"}]}}}`, modelURL)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "models.json"), []byte(models), 0600))
	cfg.AgentType = types.ProjectMCPDeliveryAgentPi
	cfg.Protocol = "acp"
	cfg.AgentArgs = []string{filepath.Join(bin, "pi-acp")}
	cfg.AgentEnv = []string{"HOME=" + home, "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "PI_CODING_AGENT_DIR=" + dir, "PI_SKIP_VERSION_CHECK=1"}
	var servers []types.McpServer
	for _, server := range cfg.McpServers {
		if server.Type == "http" {
			servers = append(servers, types.McpServer{Name: server.Name, URL: server.URL, Type: server.Type})
		}
	}
	files, err := (mcpconfig.PiStrategy{}).BuildPassthroughMCP(servers, mcpconfig.PassthroughPaths{WorkspaceDir: cfg.WorkDir})
	require.NoError(t, err)
	require.Len(t, files.Files, 1)
	file := files.Files[0]
	require.NoError(t, os.MkdirAll(filepath.Dir(file.Path), 0700))
	require.NoError(t, os.WriteFile(file.Path, file.Content, 0600))
	digest, err := p.BuiltinBindingDigest(*cfg.McpProfile)
	require.NoError(t, err)
	cfg.ProjectMCPDelivery = &types.ProjectMCPDelivery{Version: 1, Strategy: types.ProjectMCPDeliveryStrategyPi, TaskID: cfg.TaskID, InstanceID: cfg.InstanceID, Workspace: cfg.WorkDir, BindingDigest: digest, Packages: []string{"core", "diagnostics"}}
}
