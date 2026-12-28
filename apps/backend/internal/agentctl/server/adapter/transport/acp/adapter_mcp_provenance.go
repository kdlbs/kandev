package acp

import (
	"strings"

	agentacpcompat "github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	p "github.com/kandev/kandev/internal/mcp/profile"
)

func trustedBuiltinMCPServers(servers []types.McpServer) map[string]struct{} {
	trusted := make(map[string]struct{})
	for _, server := range servers {
		if server.IsInjectedBuiltin() {
			trusted[server.Name] = struct{}{}
		}
	}
	return trusted
}

func cloneMCPServerNames(names map[string]struct{}) map[string]struct{} {
	if len(names) == 0 {
		return nil
	}
	cloned := make(map[string]struct{}, len(names))
	for name := range names {
		cloned[name] = struct{}{}
	}
	return cloned
}

// replaceSessionBuiltinMCPServers installs the host-owned server set for an
// ACP session and returns its previous value for failed restore rollback.
func (a *Adapter) replaceSessionBuiltinMCPServers(sessionID string, servers []types.McpServer) map[string]struct{} {
	if sessionID == "" {
		return nil
	}
	trusted := trustedBuiltinMCPServers(servers)
	a.mu.Lock()
	defer a.mu.Unlock()
	previous := cloneMCPServerNames(a.builtinMCPServersBySession[sessionID])
	if len(trusted) == 0 {
		delete(a.builtinMCPServersBySession, sessionID)
		return previous
	}
	if a.builtinMCPServersBySession == nil {
		a.builtinMCPServersBySession = make(map[string]map[string]struct{})
	}
	a.builtinMCPServersBySession[sessionID] = trusted
	return previous
}

func (a *Adapter) restoreSessionBuiltinMCPServers(sessionID string, previous map[string]struct{}) {
	if sessionID == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(previous) == 0 {
		delete(a.builtinMCPServersBySession, sessionID)
		return
	}
	if a.builtinMCPServersBySession == nil {
		a.builtinMCPServersBySession = make(map[string]map[string]struct{})
	}
	a.builtinMCPServersBySession[sessionID] = cloneMCPServerNames(previous)
}

func (a *Adapter) clearSessionBuiltinMCPServers(sessionID string) {
	if sessionID == "" {
		return
	}
	a.mu.Lock()
	delete(a.builtinMCPServersBySession, sessionID)
	a.mu.Unlock()
}

func (a *Adapter) mcpToolCallFrameTrusted(sessionID string, frame mcpToolCallFrame) bool {
	if a.agentID != agentacpcompat.AntigravityAgentID {
		return true
	}
	serverName, _, ok := strings.Cut(frame.name, "/")
	if !ok || p.BuiltinPackageForRuntimeName(serverName) == "" {
		return true
	}
	a.mu.Lock()
	_, trusted := a.builtinMCPServersBySession[sessionID][serverName]
	a.mu.Unlock()
	return trusted
}

// InterpretMCP applies the same provider-specific evidence rules to a merged
// ACP update as to a v1 opening frame. The transport owns session provenance.
func InterpretMCP(agentID, name string, meta, input map[string]any, output any, trusted map[string]struct{}) (*streams.NormalizedPayload, any) {
	d := newACPDialect(agentID)
	frame, ok := d.parseMCPToolCall(&name, meta, input)
	if !ok {
		return nil, output
	}
	server, _, _ := strings.Cut(frame.name, "/")
	if agentID == agentacpcompat.AntigravityAgentID && p.BuiltinPackageForRuntimeName(server) != "" {
		if _, ok := trusted[server]; !ok {
			return nil, output
		}
	}
	if result, ok := d.normalizeMCPToolResult(output); ok && result != nil {
		output = result
	}
	payload := streams.NewMCPTool(frame.name, frame.arguments)
	payload.SetToolName(frame.name)
	return payload, output
}
