package mcpconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types"
)

// IsolatedWorktreeStrategy marks a strategy that may only write into a worktree
// the runtime has verified as exclusively owned by the launching session.
type IsolatedWorktreeStrategy interface {
	PassthroughMCPStrategy
	RequiresIsolatedWorktree()
}

const grokEnvPrefix = "KANDEV_GROK_MCP"

// GrokStrategy writes a new project-local .grok/config.toml. Every URL,
// argument, environment value and header is an environment reference that Grok
// expands at load time, so no value reaches disk. Grok loads project servers
// only after the user trusts the folder.
type GrokStrategy struct{}

// RequiresIsolatedWorktree implements IsolatedWorktreeStrategy.
func (GrokStrategy) RequiresIsolatedWorktree() {}

// Describe implements PassthroughMCPStrategy.
func (GrokStrategy) Describe() string {
	return "a new .grok/config.toml in a local worktree, loaded after you trust the folder in Grok"
}

// BuildPassthroughMCP implements PassthroughMCPStrategy.
func (GrokStrategy) BuildPassthroughMCP(servers []types.McpServer, paths PassthroughPaths) (PassthroughArtifacts, error) {
	if len(servers) == 0 {
		return PassthroughArtifacts{}, nil
	}
	if paths.IsolatedRoot == "" || paths.IsolatedRoot != paths.WorkspaceDir {
		return PassthroughArtifacts{}, errors.New("grok terminal tools need a verified local worktree; use chat")
	}
	config := &grokConfig{env: map[string]string{}}
	config.body.WriteString("# Written by Kandev for one terminal session.\n")
	seen := map[string]bool{}
	for index, server := range servers {
		if server.Name == "" {
			continue
		}
		if seen[server.Name] {
			return PassthroughArtifacts{}, fmt.Errorf("duplicate MCP server %q; rename it or use chat", server.Name)
		}
		seen[server.Name] = true
		if err := config.add(index, server); err != nil {
			return PassthroughArtifacts{}, err
		}
	}
	return PassthroughArtifacts{
		Files: []PassthroughConfigFile{{
			Path:      paths.projectPath(".grok", "config.toml"),
			Content:   []byte(config.body.String()),
			Exclusive: true,
		}},
		Env: config.env,
	}, nil
}

type grokConfig struct {
	body strings.Builder
	env  map[string]string
}

func (c *grokConfig) add(index int, server types.McpServer) error {
	fmt.Fprintf(&c.body, "\n[mcp_servers.%s]\n", codexKeyName(server.Name))
	prefix := fmt.Sprintf("%s_%d", grokEnvPrefix, index)
	if isStdioServer(server) {
		args := make([]string, len(server.Args))
		for i, arg := range server.Args {
			args[i] = tomlString(c.reference(fmt.Sprintf("%s_ARG_%d", prefix, i), arg))
		}
		fmt.Fprintf(&c.body, "command = %s\nargs = [%s]\n", tomlString(server.Command), strings.Join(args, ", "))
		c.addTable("env", prefix+"_ENV", server.Env)
		return nil
	}
	switch ServerType(server.Type) {
	case "", ServerTypeHTTP, ServerTypeStreamableHTTP:
	default:
		return fmt.Errorf("grok terminal does not support the %s transport of MCP server %q; use chat", server.Type, server.Name)
	}
	fmt.Fprintf(&c.body, "url = %s\n", tomlString(c.reference(prefix+"_URL", server.URL)))
	c.addTable("headers", prefix+"_HEADER", server.Headers)
	return nil
}

func (c *grokConfig) addTable(key, prefix string, values map[string]string) {
	if len(values) == 0 {
		return
	}
	entries := make([]string, 0, len(values))
	for i, name := range slices.Sorted(maps.Keys(values)) {
		reference := c.reference(fmt.Sprintf("%s_%d", prefix, i), values[name])
		entries = append(entries, tomlString(name)+" = "+tomlString(reference))
	}
	fmt.Fprintf(&c.body, "%s = { %s }\n", key, strings.Join(entries, ", "))
}

// reference delivers value through the process environment under name.
func (c *grokConfig) reference(name, value string) string {
	c.env[name] = value
	return "${" + name + "}"
}

// tomlString renders a TOML basic string; JSON string escapes are a subset.
func tomlString(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(encoded)
}
