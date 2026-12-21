package types

// AgentUnsetEnvCapability advertises that /agent/configure accepts unset_env:
// keys removed from the accumulated agent environment before the overlay is
// applied.
const AgentUnsetEnvCapability = "agent-unset-env-v1"

// AgentEnvironmentReload marks a configure call that reloads the session
// environment. The helper applies the overlay and UnsetEnv to the agent
// environment and to the environment it gives new terminals and workspace
// processes, including one a provider-only MCP refresh retained.
type AgentEnvironmentReload struct {
	UnsetEnv []string
}

// Unset returns the keys the reload removes. A nil reload removes nothing.
func (r *AgentEnvironmentReload) Unset() []string {
	if r == nil {
		return nil
	}
	return r.UnsetEnv
}
