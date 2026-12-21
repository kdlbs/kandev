package process

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/passthroughconfig"
	p "github.com/kandev/kandev/internal/mcp/profile"
)

const (
	cursorProjectAgent         = "cursor-acp"
	coreProjectServer          = "kandev"
	projectServerURLKey        = "url"
	projectAuthorizationHeader = "Authorization"
	piProjectTransport         = "streamable-http"
	piProjectLifecycle         = "eager"
	projectServersKey          = "mcpServers"
)

type providerProjectEntries map[string]json.RawMessage

type providerProjectChange struct {
	before, after providerProjectEntries
	rolledBack    bool
}

type piProjectBaseline struct {
	original []byte
	entries  providerProjectEntries
}

func projectProvider(agent string) bool {
	return agent == types.ProjectMCPDeliveryAgentPi || agent == cursorProjectAgent
}

func projectCredentialName(provider *config.ProviderMCPConfig) string {
	return "KANDEV_PROVIDER_MCP_" + passthroughconfig.Fingerprint([]byte(provider.Scope.BindingID))[:24]
}

// Only the child environment contains the credential. The reference differs
// across bindings, so an older reader cannot attach to the new generation.
func providerProjectEntriesFor(agent string, auth *config.ProviderMCPConfig, servers []config.McpServerConfig) (providerProjectEntries, error) {
	entries := make(providerProjectEntries)
	for _, server := range servers {
		if server.Type != managedMCPHTTPTransport || !p.ReservedBuiltinRuntimeName(server.Name) {
			continue
		}
		entry := map[string]any{projectServerURLKey: server.URL}
		if agent == types.ProjectMCPDeliveryAgentPi {
			entry["transport"] = piProjectTransport
			entry["lifecycle"] = piProjectLifecycle
		}
		if auth != nil {
			key := projectCredentialName(auth)
			if agent == cursorProjectAgent {
				key = "env:" + key
			}
			entry["headers"] = map[string]string{projectAuthorizationHeader: "Bearer ${" + key + "}"}
		}
		raw, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		entries[server.Name] = raw
	}
	if entries[coreProjectServer] == nil {
		return nil, passthroughconfig.ErrOwnershipConflict
	}
	return entries, nil
}

func (m *Manager) currentProjectEntries() (providerProjectEntries, error) {
	cfg := m.cfg
	if change := m.providerProject; change != nil && change.rolledBack {
		return change.before, nil
	}
	if cfg.McpProfile == nil || cfg.McpProfile.BuiltinPackages == nil {
		return nil, passthroughconfig.ErrOwnershipConflict
	}
	servers := cfg.McpServers
	if cfg.ProviderMCP == nil {
		var err error
		servers, err = config.BuiltinMCPServersForInstance(cfg.McpProfile.BuiltinPackages, cfg.MCPHost, cfg.Port, cfg.InstanceID, cfg.ScopedMCPRoutes)
		if err != nil {
			return nil, err
		}
	}
	return providerProjectEntriesFor(cfg.AgentType, cfg.ProviderMCP, servers)
}

// CheckProviderProject runs before retirement and again after the named
// restore. Never infer ownership from a reserved server name alone.
func (m *Manager) CheckProviderProject(ctx context.Context) error {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	if !projectProvider(m.cfg.AgentType) {
		return nil
	}
	current, err := m.currentProjectEntries()
	if err != nil {
		return err
	}
	return m.editProviderProject(ctx, current, nil)
}

func (m *Manager) replaceProviderProject(ctx context.Context, profile p.Context, auth *config.ProviderMCPConfig, servers []config.McpServerConfig) (*types.ProjectMCPDelivery, error) {
	cfg := m.cfg
	if !projectProvider(cfg.AgentType) {
		return nil, nil
	}
	before, err := m.currentProjectEntries()
	if err != nil {
		return nil, err
	}
	after, err := providerProjectEntriesFor(cfg.AgentType, auth, servers)
	if err != nil {
		return nil, err
	}
	var delivery *types.ProjectMCPDelivery
	if cfg.AgentType == types.ProjectMCPDeliveryAgentPi {
		delivery, err = piProjectDelivery(cfg, profile, after)
		if err != nil {
			return nil, err
		}
	}
	if err := m.editProviderProject(ctx, before, after); err != nil {
		return nil, err
	}
	m.providerProject = &providerProjectChange{before: before, after: after}
	return delivery, nil
}

func piProjectDelivery(cfg *config.InstanceConfig, profile p.Context, entries providerProjectEntries) (*types.ProjectMCPDelivery, error) {
	digest, err := p.BuiltinBindingDigest(profile)
	if err != nil {
		return nil, err
	}
	workspace, err := projectMCPDeliveryWorkspace(cfg.WorkDir)
	if err != nil {
		return nil, err
	}
	delivery := &types.ProjectMCPDelivery{Version: types.ProjectMCPDeliveryVersion, Strategy: types.ProjectMCPDeliveryStrategyPi, Workspace: workspace, TaskID: cfg.TaskID, InstanceID: cfg.InstanceID, BindingDigest: digest}
	for name := range entries {
		delivery.Packages = append(delivery.Packages, string(p.BuiltinPackageForRuntimeName(name)))
	}
	if len(delivery.Packages) != len(profile.BuiltinPackages.Packages) {
		return nil, errors.New("incomplete Pi MCP delivery")
	}
	candidate := *cfg
	candidate.McpProfile = &profile
	return validateProjectMCPDelivery(&candidate, delivery)
}

func (m *Manager) CommitProviderProject() {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.providerProject = nil
}

func (m *Manager) UndoProviderProject(ctx context.Context) error {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	change := m.providerProject
	if change == nil || change.rolledBack {
		return nil
	}
	if err := m.editProviderProject(ctx, change.after, change.before); err != nil {
		return err
	}
	change.rolledBack = true
	return nil
}

func (m *Manager) editProviderProject(ctx context.Context, before, after providerProjectEntries) error {
	paths := []string{filepath.Join(".pi", "mcp.json")}
	if m.cfg.AgentType == cursorProjectAgent {
		paths = []string{filepath.Join(".cursor", "mcp.json"), filepath.Join(".cursor", ".kandev-mcp-imports.json")}
	}
	var baseline *piProjectBaseline
	err := passthroughconfig.ReplaceOwned(ctx, m.cfg.WorkDir, m.projectMCP.owner(), paths, func(path string, data []byte) ([]byte, error) {
		if len(data) > maxProjectMCPFileBytes {
			return nil, ErrProjectMCPInvalid
		}
		if m.cfg.AgentType == types.ProjectMCPDeliveryAgentPi && after != nil && m.piBaseline == nil {
			baseline = &piProjectBaseline{original: data, entries: before}
		}
		key := projectServersKey
		if path != paths[0] {
			key = "imported"
		}
		return updateProviderEntries(data, key, before, after)
	})
	if err == nil && baseline != nil {
		m.piBaseline = baseline
	}
	return err
}

// The local file owner cleans up by exact fingerprint. Restore those bytes
// only if the generated file is unchanged. Another writer always wins.
func (m *Manager) restorePiProject(ctx context.Context) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	baseline := m.piBaseline
	if baseline == nil {
		return
	}
	current, err := m.currentProjectEntries()
	if err != nil {
		return
	}
	expected, err := updateProviderEntries(baseline.original, projectServersKey, baseline.entries, current)
	if err != nil {
		return
	}
	paths := []string{filepath.Join(".pi", "mcp.json")}
	_ = passthroughconfig.ReplaceOwned(ctx, m.cfg.WorkDir, m.projectMCP.owner(), paths, func(_ string, data []byte) ([]byte, error) {
		if !bytes.Equal(data, expected) {
			return data, nil
		}
		return baseline.original, nil
	})
}

func updateProviderEntries(data []byte, key string, before, after providerProjectEntries) ([]byte, error) {
	var doc map[string]json.RawMessage
	var entries map[string]json.RawMessage
	if json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc[key], &entries) != nil || entries == nil {
		return nil, passthroughconfig.ErrOwnershipConflict
	}
	if key == "imported" {
		if string(doc["version"]) != "1" {
			return nil, passthroughconfig.ErrOwnershipConflict
		}
		before = before.fingerprints()
		if after != nil {
			after = after.fingerprints()
		}
	}
	if !before.matches(entries) {
		return nil, passthroughconfig.ErrOwnershipConflict
	}
	if after == nil {
		return data, nil
	}
	for name := range before {
		delete(entries, name)
	}
	for name, entry := range after {
		entries[name] = entry
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	doc[key] = encoded
	return json.MarshalIndent(doc, "", "  ")
}

func (entries providerProjectEntries) fingerprints() providerProjectEntries {
	result := make(providerProjectEntries)
	for name, raw := range entries {
		if name != coreProjectServer {
			result[strings.ToLower(name)], _ = json.Marshal(passthroughconfig.Fingerprint(raw))
		}
	}
	return result
}

func (entries providerProjectEntries) matches(actual map[string]json.RawMessage) bool {
	count := 0
	for name, raw := range actual {
		if !p.ReservedBuiltinRuntimeName(strings.ToLower(name)) {
			continue
		}
		var entry any
		if json.Unmarshal(raw, &entry) != nil {
			return false
		}
		canonical, err := json.Marshal(entry)
		if err != nil || string(canonical) != string(entries[name]) {
			return false
		}
		count++
	}
	return count == len(entries)
}
