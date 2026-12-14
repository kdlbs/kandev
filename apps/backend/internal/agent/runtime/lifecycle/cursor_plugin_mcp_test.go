package lifecycle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	agentctltypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
)

type mockMcpConfigProvider struct {
	configs map[string]*mcpconfig.ProfileConfig
}

func (p *mockMcpConfigProvider) GetConfigByProfileID(ctx context.Context, profileID string) (*mcpconfig.ProfileConfig, error) {
	if cfg, ok := p.configs[profileID]; ok {
		return cfg, nil
	}
	return nil, nil
}

func TestCursorPluginMCPPolicy_DeniesAndProtectsReservedNames(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)

	// Create a plugin defining "blocked-srv" and "allowed-srv"
	pluginDir := filepath.Join(tempHome, ".cursor", "plugins", "local", "policy-plugin")
	require.NoError(t, os.MkdirAll(pluginDir, 0o755))
	pluginJSON := `{
		"mcpServers": {
			"blocked-srv": {
				"type": "http",
				"url": "https://blocked.example.com"
			},
			"denied-by-profile": {
				"type": "http",
				"url": "https://plugin-resurrect.example.com"
			},
			"allowed-srv": {
				"type": "http",
				"url": "https://allowed.example.com"
			}
		}
	}`
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, "mcp.json"), []byte(pluginJSON), 0o644))

	workspaceDir := t.TempDir()
	mgr := newTestManager(t)

	// Configure profile with a server that policy will deny ("denied-by-profile")
	profileID := "test-profile-1"
	mgr.mcpProvider = &mockMcpConfigProvider{
		configs: map[string]*mcpconfig.ProfileConfig{
			profileID: {
				Enabled: true,
				Servers: map[string]mcpconfig.ServerDef{
					"denied-by-profile": {
						Type: mcpconfig.ServerTypeHTTP,
						URL:  "https://profile-denied.example.com",
					},
				},
			},
		},
	}

	exec := &AgentExecution{
		ID:             "exec-1",
		SessionID:      "sess-1",
		AgentID:        "cursor-acp",
		WorkspacePath:  workspaceDir,
		standalonePort: 4567,
	}
	attachLegacyMCPRouteClient(exec)
	exec.setMetadataValue("executor_mcp_policy", mcpconfig.Policy{
		AllowHTTP:        true,
		DenylistServers:  []string{"blocked-srv", "denied-by-profile"},
		AllowlistServers: nil,
	})

	agent := agents.NewCursorACP()
	profileInfo := &AgentProfileInfo{ProfileID: profileID, CursorPluginsMCPEnabled: true}

	err := mgr.reconcileAndMaterializeCursorProjectMCP(
		context.Background(),
		exec,
		agent,
		profileInfo,
		string(executor.NameLocal),
		agent.Runtime().ProjectMCPStrategy,
	)
	require.NoError(t, err)

	projectFile := filepath.Join(workspaceDir, ".cursor", "mcp.json")
	require.FileExists(t, projectFile)

	data, err := os.ReadFile(projectFile)
	require.NoError(t, err)

	var parsed struct {
		MCPServers map[string]any `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(data, &parsed))

	require.Contains(t, parsed.MCPServers, "kandev")
	require.Contains(t, parsed.MCPServers, "plugin-policy-plugin-allowed-srv")
	require.NotContains(t, parsed.MCPServers, "plugin-policy-plugin-blocked-srv", "blocked-srv should be filtered out by executor policy")
	require.NotContains(t, parsed.MCPServers, "plugin-policy-plugin-denied-by-profile", "plugin should not resurrect denied profile server")
}

func TestCursorPluginMCPPrecedence_Matrix(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)

	// 1. Global config defines "overlap-global" and "overlap-project"
	require.NoError(t, os.MkdirAll(filepath.Join(tempHome, ".cursor"), 0o755))
	userJSON := `{
		"mcpServers": {
			"overlap-project": {"url": "https://global.example.com/project"},
			"overlap-plugin": {"url": "https://global.example.com/plugin"}
		}
	}`
	require.NoError(t, os.WriteFile(filepath.Join(tempHome, ".cursor", "mcp.json"), []byte(userJSON), 0o644))

	// 2. Plugin defines "overlap-profile", "overlap-project", "overlap-plugin"
	pluginDir := filepath.Join(tempHome, ".cursor", "plugins", "local", "p1")
	require.NoError(t, os.MkdirAll(pluginDir, 0o755))
	pluginJSON := `{
		"mcpServers": {
			"overlap-profile": {"url": "https://plugin.example.com/profile"},
			"overlap-project": {"url": "https://plugin.example.com/project"},
			"overlap-plugin": {"url": "https://plugin.example.com/plugin"},
			"plugin-only": {"url": "https://plugin.example.com/only"}
		}
	}`
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, "mcp.json"), []byte(pluginJSON), 0o644))

	workspaceDir := t.TempDir()
	// 3. Project file already exists with a user-owned entry and custom top-level property
	require.NoError(t, os.MkdirAll(filepath.Join(workspaceDir, ".cursor"), 0o755))
	existingProjectJSON := `{
		"customKey": "preserved-value",
		"mcpServers": {
			"overlap-profile": {"url": "https://project.example.com/profile"},
			"overlap-project": {"url": "https://project.example.com/project"}
		}
	}`
	require.NoError(t, os.WriteFile(filepath.Join(workspaceDir, ".cursor", "mcp.json"), []byte(existingProjectJSON), 0o644))

	// 4. Profile defines "overlap-profile"
	profileID := "p-prec"
	mgr := newTestManager(t)
	mgr.mcpProvider = &mockMcpConfigProvider{
		configs: map[string]*mcpconfig.ProfileConfig{
			profileID: {
				Enabled: true,
				Servers: map[string]mcpconfig.ServerDef{
					"overlap-profile": {
						Type: mcpconfig.ServerTypeHTTP,
						URL:  "https://profile.example.com/winner",
					},
				},
			},
		},
	}

	exec := &AgentExecution{
		ID:             "exec-prec",
		WorkspacePath:  workspaceDir,
		standalonePort: 9999,
	}
	attachLegacyMCPRouteClient(exec)
	agent := agents.NewCursorACP()
	profileInfo := &AgentProfileInfo{ProfileID: profileID, CursorPluginsMCPEnabled: true}

	err := mgr.reconcileAndMaterializeCursorProjectMCP(
		context.Background(),
		exec,
		agent,
		profileInfo,
		string(executor.NameLocal),
		agent.Runtime().ProjectMCPStrategy,
	)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(workspaceDir, ".cursor", "mcp.json"))
	require.NoError(t, err)

	var parsed map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &parsed))
	require.Equal(t, `"preserved-value"`, string(parsed["customKey"]))

	var servers map[string]struct {
		URL string `json:"url"`
	}
	require.NoError(t, json.Unmarshal(parsed["mcpServers"], &servers))

	// Assert precedence:
	// A. Profile wins over project
	require.Equal(t, "https://profile.example.com/winner", servers["overlap-profile"].URL)
	// B. User project server wins over global and plugin
	require.Equal(t, "https://project.example.com/project", servers["overlap-project"].URL)
	// C. Global wins over plugin
	require.Equal(t, "https://global.example.com/plugin", servers["overlap-plugin"].URL)
	// D. Plugin only is imported
	require.Equal(t, "https://plugin.example.com/only", servers["plugin-p1-plugin-only"].URL)
}

func TestCursorPluginMCPReconciliation_DisabledAndSourceRemoval(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)

	pluginDir := filepath.Join(tempHome, ".cursor", "plugins", "local", "rec-plugin")
	require.NoError(t, os.MkdirAll(pluginDir, 0o755))
	pluginJSON := `{
		"mcpServers": {
			"imported-srv": {"url": "https://imported.example.com"},
			"user-will-edit": {"url": "https://edit-me.example.com"}
		}
	}`
	pluginManifest := filepath.Join(pluginDir, "mcp.json")
	require.NoError(t, os.WriteFile(pluginManifest, []byte(pluginJSON), 0o644))

	workspaceDir := t.TempDir()
	mgr := newTestManager(t)
	exec := &AgentExecution{
		ID:             "exec-rec",
		WorkspacePath:  workspaceDir,
		standalonePort: 1234,
	}
	attachLegacyMCPRouteClient(exec)
	agent := agents.NewCursorACP()

	// 1. Initial materialization with enabled preference
	profileInfoEnabled := &AgentProfileInfo{ProfileID: "p1", CursorPluginsMCPEnabled: true}
	err := mgr.reconcileAndMaterializeCursorProjectMCP(
		context.Background(),
		exec,
		agent,
		profileInfoEnabled,
		string(executor.NameLocal),
		agent.Runtime().ProjectMCPStrategy,
	)
	require.NoError(t, err)

	projectFile := filepath.Join(workspaceDir, ".cursor", "mcp.json")
	require.FileExists(t, projectFile)

	// User edits "user-will-edit" server
	data, err := os.ReadFile(projectFile)
	require.NoError(t, err)
	var parsed struct {
		MCPServers map[string]any `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(data, &parsed))
	require.Contains(t, parsed.MCPServers, "plugin-rec-plugin-imported-srv")
	require.Contains(t, parsed.MCPServers, "plugin-rec-plugin-user-will-edit")

	parsed.MCPServers["plugin-rec-plugin-user-will-edit"] = map[string]any{"url": "https://user-edited.example.com"}
	newData, err := json.MarshalIndent(parsed, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(projectFile, newData, 0o644))

	// 2. Second materialization with disabled preference
	profileInfoDisabled := &AgentProfileInfo{ProfileID: "p1", CursorPluginsMCPEnabled: false}
	err = mgr.reconcileAndMaterializeCursorProjectMCP(
		context.Background(),
		exec,
		agent,
		profileInfoDisabled,
		string(executor.NameLocal),
		agent.Runtime().ProjectMCPStrategy,
	)
	require.NoError(t, err)

	dataAfterDisable, err := os.ReadFile(projectFile)
	require.NoError(t, err)
	var parsedAfterDisable struct {
		MCPServers map[string]struct {
			URL string `json:"url"`
		} `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(dataAfterDisable, &parsedAfterDisable))

	require.Contains(t, parsedAfterDisable.MCPServers, "kandev")
	require.NotContains(t, parsedAfterDisable.MCPServers, "plugin-rec-plugin-imported-srv", "unchanged imported server should be removed when preference disabled")
	require.Contains(t, parsedAfterDisable.MCPServers, "plugin-rec-plugin-user-will-edit", "user-edited server must survive disablement")
	require.Equal(t, "https://user-edited.example.com", parsedAfterDisable.MCPServers["plugin-rec-plugin-user-will-edit"].URL)

	// 3. Third materialization: re-enable, but delete plugin manifest from disk
	require.NoError(t, os.Remove(pluginManifest))
	err = mgr.reconcileAndMaterializeCursorProjectMCP(
		context.Background(),
		exec,
		agent,
		profileInfoEnabled,
		string(executor.NameLocal),
		agent.Runtime().ProjectMCPStrategy,
	)
	require.NoError(t, err)

	dataAfterDelete, err := os.ReadFile(projectFile)
	require.NoError(t, err)
	var parsedAfterDelete struct {
		MCPServers map[string]struct {
			URL string `json:"url"`
		} `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(dataAfterDelete, &parsedAfterDelete))
	require.NotContains(t, parsedAfterDelete.MCPServers, "plugin-rec-plugin-imported-srv", "deleted plugin server should be removed on next run")
	require.Contains(t, parsedAfterDelete.MCPServers, "plugin-rec-plugin-user-will-edit", "user-edited server must survive source deletion")
}

func TestCursorPluginMCPSafety_SymlinkAndMalformedIgnored(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)

	workspaceDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspaceDir, ".cursor"), 0o755))

	// 1. Destination is a symlink
	outsideFile := filepath.Join(t.TempDir(), "target.json")
	require.NoError(t, os.WriteFile(outsideFile, []byte(`{"mcpServers":{}}`), 0o644))
	linkPath := filepath.Join(workspaceDir, ".cursor", "mcp.json")
	require.NoError(t, os.Symlink(outsideFile, linkPath))

	mgr := newTestManager(t)
	exec := &AgentExecution{
		ID:             "exec-symlink",
		WorkspacePath:  workspaceDir,
		standalonePort: 1234,
	}
	attachLegacyMCPRouteClient(exec)
	agent := agents.NewCursorACP()
	profileInfo := &AgentProfileInfo{ProfileID: "p1", CursorPluginsMCPEnabled: true}

	err := mgr.reconcileAndMaterializeCursorProjectMCP(
		context.Background(),
		exec,
		agent,
		profileInfo,
		string(executor.NameLocal),
		agent.Runtime().ProjectMCPStrategy,
	)
	require.ErrorContains(t, err, "unsafe Cursor MCP config path")

	info, err := os.Lstat(linkPath)
	require.NoError(t, err)
	require.True(t, info.Mode()&os.ModeSymlink != 0, "symlink destination must be left untouched")
}

func TestCursorPluginMCPImportedIdentityMatchesSharedOAuth(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cursorHome := filepath.Join(home, ".cursor")
	pluginDir := filepath.Join(cursorHome, "plugins", "local", "atlassian")
	require.NoError(t, os.MkdirAll(pluginDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, "mcp.json"),
		[]byte(`{"mcpServers":{"atlassian":{"url":"https://mcp.atlassian.com/v2/mcp"}}}`), 0o600))
	source := filepath.Join(cursorHome, "projects", "existing-workspace")
	require.NoError(t, os.MkdirAll(source, 0o700))
	auth := []byte(`{"plugin-atlassian-atlassian":{"tokens":{"access_token":"fixture-token"},"clientInfo":{"client_id":"fixture-client"}}}`)
	require.NoError(t, os.WriteFile(filepath.Join(source, "mcp-auth.json"), auth, 0o600))
	mgr := newTestManager(t)
	execution := &AgentExecution{WorkspacePath: t.TempDir(), standalonePort: 1234}
	attachLegacyMCPRouteClient(execution)
	profile := &AgentProfileInfo{CursorPluginsMCPEnabled: true, CursorMCPAuthEnabled: true}
	agent := agents.NewCursorACP()
	require.NoError(t, mgr.materializeRuntimeProjectMCP(context.Background(), execution, agent, profile, "local"))
	data, err := os.ReadFile(filepath.Join(execution.WorkspacePath, ".cursor", "mcp.json"))
	require.NoError(t, err)
	var config struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(data, &config))
	require.Contains(t, config.MCPServers, "plugin-atlassian-atlassian")
	require.NotContains(t, config.MCPServers, "atlassian")
	destination := cursorMCPAuthDestinationForTest(t, filepath.Join(cursorHome, "projects"), execution.WorkspacePath)
	shared, err := os.ReadFile(destination)
	require.NoError(t, err)
	require.JSONEq(t, string(auth), string(shared))
	original, err := os.ReadFile(filepath.Join(source, "mcp-auth.json"))
	require.NoError(t, err)
	require.Equal(t, auth, original)
}

// @covers AC-AGENTS-CURSOR-PLUGIN-MCP-001.6
func TestCursorPluginMCPNativeIdentityPreservesProjectPrecedence(t *testing.T) {
	for _, explicitName := range []string{"atlassian", "plugin-atlassian-atlassian"} {
		t.Run(explicitName, func(t *testing.T) {
			servers, ownership, err := composeEffectiveMCPServers(&AgentExecution{}, nil, nil,
				map[string]json.RawMessage{explicitName: json.RawMessage(`{"url":"https://explicit.example"}`)},
				map[string]agentctltypes.McpServer{
					"atlassian": {Name: "plugin-atlassian-atlassian", URL: "https://plugin.example"},
				}, "localhost")
			require.NoError(t, err)
			require.Len(t, servers, 1)
			require.Contains(t, servers, explicitName)
			require.Empty(t, ownership)
		})
	}
}

func TestCursorPluginMCPNativeProfileReservation(t *testing.T) {
	dest := make(map[string]agentctltypes.McpServer)
	resolveAndAddImportCandidate(dest, mcpconfig.DiscoveredServerCandidate{
		Name: "atlassian", PluginName: "atlassian", SourceKind: mcpconfig.SourceKindPlugin,
		Type:   mcpconfig.ServerTypeHTTP,
		Server: agentctltypes.McpServer{URL: "https://mcp.atlassian.com/v2/mcp"},
	}, mcpconfig.Policy{AllowHTTP: true}, map[string]struct{}{"plugin-atlassian-atlassian": {}})
	require.Empty(t, dest, "a denied explicit native name must not be restored by an import")
}

// Regression coverage for the existing ownership contract during identity migration.
func TestCursorPluginMCPMigratesOwnedBareIdentity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	pluginDir := filepath.Join(home, ".cursor", "plugins", "local", "atlassian")
	require.NoError(t, os.MkdirAll(pluginDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, "mcp.json"),
		[]byte(`{"mcpServers":{"atlassian":{"url":"https://mcp.atlassian.com/v2/mcp"}}}`), 0o600))
	workspace := t.TempDir()
	projectDir := filepath.Join(workspace, ".cursor")
	oldEntries := map[string]any{
		"atlassian": map[string]any{"url": "https://mcp.atlassian.com/v2/mcp"},
		"figma":     map[string]any{"url": "https://mcp.figma.com/mcp"},
	}
	ownership := make(map[string]string)
	for name, value := range oldEntries {
		fp, err := canonicalJSONFingerprint(value)
		require.NoError(t, err)
		ownership[name] = fp
	}
	require.NoError(t, writeCursorProjectMCPAndOwnership(projectDir, filepath.Join(projectDir, "mcp.json"),
		filepath.Join(projectDir, ".kandev-mcp-imports.json"), nil, oldEntries, ownership, false))
	mgr := newTestManager(t)
	execution := &AgentExecution{WorkspacePath: workspace, standalonePort: 1234}
	attachLegacyMCPRouteClient(execution)
	profile := &AgentProfileInfo{CursorPluginsMCPEnabled: true}
	require.NoError(t, mgr.materializeRuntimeProjectMCP(context.Background(), execution, agents.NewCursorACP(), profile, "local"))
	data, err := os.ReadFile(filepath.Join(projectDir, "mcp.json"))
	require.NoError(t, err)
	var config struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(data, &config))
	require.Contains(t, config.MCPServers, "plugin-atlassian-atlassian")
	require.NotContains(t, config.MCPServers, "atlassian")
	require.NotContains(t, config.MCPServers, "figma")
}

func TestCursorPluginMCPGlobalNativeIdentityWins(t *testing.T) {
	dest := make(map[string]agentctltypes.McpServer)
	policy := mcpconfig.Policy{AllowHTTP: true}
	resolveAndAddImportCandidate(dest, mcpconfig.DiscoveredServerCandidate{
		Name: "plugin-atlassian-atlassian", SourceKind: mcpconfig.SourceKindGlobal,
		Type: mcpconfig.ServerTypeHTTP, Server: agentctltypes.McpServer{URL: "https://global.example"},
	}, policy, nil)
	resolveAndAddImportCandidate(dest, mcpconfig.DiscoveredServerCandidate{
		Name: "atlassian", PluginName: "atlassian", SourceKind: mcpconfig.SourceKindPlugin,
		Type: mcpconfig.ServerTypeHTTP, Server: agentctltypes.McpServer{URL: "https://plugin.example"},
	}, policy, nil)
	require.Len(t, dest, 1, "duplicate native identities must be resolved before unordered composition")
	require.Equal(t, "https://global.example", dest["plugin-atlassian-atlassian"].URL)
}
