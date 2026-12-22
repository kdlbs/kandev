package acp

import (
	"strings"

	agentacpcompat "github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types"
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
