package types

// AgentUnsetEnvCapability advertises that /agent/configure accepts unset_env:
// keys removed from the accumulated agent environment before the overlay is
// applied.
const AgentUnsetEnvCapability = "agent-unset-env-v1"
