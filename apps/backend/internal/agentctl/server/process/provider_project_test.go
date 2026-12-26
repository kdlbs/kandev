package process

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementAttachment(t *testing.T) {
	for _, agent := range []string{"pi-acp", "cursor-acp"} {
		t.Run(agent, func(t *testing.T) {
			m, path := newProviderProjectFixture(t, agent)
			cfg := m.cfg
			profile := *cfg.McpProfile
			next := profile
			next.BuiltinPackages = profile.BuiltinPackages.Clone()
			next.BuiltinPackages.Packages = append(next.BuiltinPackages.Packages, p.PackageConfiguration)
			next.BuiltinPackages.Origins[p.PackageConfiguration] = "task"
			for i, desired := range []p.Context{next, profile} {
				digest, err := p.BuiltinBindingDigest(desired)
				require.NoError(t, err)
				auth := &config.ProviderMCPConfig{Scope: p.ProviderMCPScope{BindingID: []string{"first", "second"}[i], ExecutionID: cfg.InstanceID, HelperID: "helper", ProcessGeneration: uint64(i + 2), HarnessGeneration: 1, ProfileDigest: digest}, Credential: strings.Repeat("x", 64)}
				servers, err := config.ProviderBuiltinMCPServers(desired, *auth, cfg.MCPHost, cfg.Port)
				require.NoError(t, err)
				delivery, err := m.replaceProviderProject(t.Context(), desired, auth, servers)
				require.NoError(t, err)
				if agent == types.ProjectMCPDeliveryAgentPi {
					require.NotNil(t, delivery)
					require.Equal(t, digest, delivery.BindingDigest)
					require.Len(t, delivery.Packages, len(desired.BuiltinPackages.Packages))
				}
				raw, err := os.ReadFile(path)
				require.NoError(t, err)
				require.NotContains(t, string(raw), auth.Credential)
				require.Contains(t, string(raw), "manual")
				require.Contains(t, string(raw), "setting")
				require.Contains(t, string(raw), "/mcp/generations/"+auth.Scope.BindingID)
				require.Equal(t, i == 0, strings.Contains(string(raw), "kandev-configuration"))
				m.cfg.ProviderMCP = auth
				m.cfg.McpProfile = &desired
				m.cfg.McpServers = servers
				require.NoError(t, m.CheckProviderProject(t.Context()))
				if i == 0 {
					m.CommitProviderProject()
				}
			}
			updated, err := os.ReadFile(path)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(updated), "manual", "changed-by-user", 1)), 0600))
			require.NoError(t, m.UndoProviderProject(t.Context()))
			restored, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Contains(t, string(restored), "kandev-configuration")
			require.Contains(t, string(restored), "generations/first")
			require.Contains(t, string(restored), "changed-by-user")
			require.NoError(t, os.WriteFile(path, []byte(`{"mcpServers":{"kandev":{"url":"http://other-session"}}}`), 0600))
			require.Error(t, m.CheckProviderProject(t.Context()))
		})
	}
}

func newProviderProjectFixture(t *testing.T, agent string) (*Manager, string) {
	t.Helper()
	cfg := persistentRestartConfig(t.TempDir())
	cfg.AgentType = agent
	cfg.InstanceID = "execution"
	cfg.TaskID = "task"
	cfg.SessionID = "session"
	cfg.Port = 12345
	cfg.MCPHost = "127.0.0.1"
	profile := p.New(p.SurfaceKanbanTask, nil, nil)
	profile.BuiltinPackages = &p.BuiltinManifest{Version: 1, CatalogVersion: 1, WorkspaceID: "workspace", TaskID: "task", Surface: profile.Surface, Packages: []p.PackageID{p.PackageCore}, Origins: map[p.PackageID]string{p.PackageCore: "required"}}
	cfg.McpProfile = &profile
	m := newRestartManager(t, cfg)
	dir := filepath.Join(cfg.WorkDir, "."+strings.TrimSuffix(agent, "-acp"))
	require.NoError(t, os.MkdirAll(dir, 0700))
	path := filepath.Join(dir, "mcp.json")
	core := map[string]any{"url": "http://127.0.0.1:12345/mcp"}
	if agent == "pi-acp" {
		core["transport"] = "streamable-http"
		core["lifecycle"] = "eager"
	}
	original, _ := json.Marshal(map[string]any{"setting": true, "mcpServers": map[string]any{"kandev": core, "user": map[string]string{"command": "manual"}}})
	require.NoError(t, os.WriteFile(path, original, 0600))
	ownership := filepath.Join(dir, ".kandev-mcp-imports.json")
	if agent == "cursor-acp" {
		require.NoError(t, os.WriteFile(ownership, []byte(`{"version":1,"imported":{"other":"kept"}}`), 0600))
	}
	require.NoError(t, m.CheckProviderProject(t.Context()))
	return m, path
}

func TestProviderReplacementAttachmentPiCleanup(t *testing.T) {
	m, path := newProviderProjectFixture(t, types.ProjectMCPDeliveryAgentPi)
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	before, err := m.currentProjectEntries()
	require.NoError(t, err)
	auth := &config.ProviderMCPConfig{Scope: p.ProviderMCPScope{BindingID: "first"}}
	servers := []config.McpServerConfig{{Name: "kandev", Type: "http", URL: "http://127.0.0.1:12345/mcp/generations/first"}}
	after, err := providerProjectEntriesFor(m.cfg.AgentType, auth, servers)
	require.NoError(t, err)
	require.NoError(t, m.editProviderProject(t.Context(), before, after))
	m.cfg.ProviderMCP = auth
	m.cfg.McpServers = servers
	m.CommitProviderProject()
	generated, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NotEqual(t, original, generated)
	edited := []byte(string(generated) + "\n")
	require.NoError(t, os.WriteFile(path, edited, 0600))
	m.restorePiProject(t.Context())
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, edited, data)
	require.NoError(t, os.WriteFile(path, generated, 0600))
	m.restorePiProject(t.Context())
	data, err = os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, original, data)
}
