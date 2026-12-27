package remoteauth

import (
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/task/models"
)

const antigravityAgentID = "antigravity-acp"

// providerEnvAliases adds provider authentication keys that an agent consumes
// without declaring them as a RemoteAuth method. Endpoint selectors and
// provider tokens belong to the same managed-intent question because an
// inherited value would shadow the destination's own login.
var providerEnvAliases = map[string][]string{
	"claude-acp": {
		"ANTHROPIC_API_KEY",
		"ANTHROPIC_AUTH_TOKEN",
		"ANTHROPIC_BASE_URL",
		"CLAUDE_CODE_OAUTH_TOKEN",
	},
	"codex-acp": {
		"OPENAI_API_KEY",
		"OPENAI_BASE_URL",
	},
	"codex-app-server": {
		"OPENAI_API_KEY",
		"OPENAI_BASE_URL",
	},
	"copilot-acp": {
		"COPILOT_GITHUB_TOKEN",
	},
	"antigravity-acp": {
		"GEMINI_API_KEY",
		"GOOGLE_API_KEY",
		"GOOGLE_APPLICATION_CREDENTIALS",
	},
	"pi-acp": {
		"ANTHROPIC_API_KEY",
		"OPENAI_API_KEY",
		"GEMINI_API_KEY",
		"OPENROUTER_API_KEY",
	},
	"omp-acp": {
		"ANTHROPIC_API_KEY",
		"OPENAI_API_KEY",
		"GEMINI_API_KEY",
		"GOOGLE_API_KEY",
		"OPENROUTER_API_KEY",
		"XAI_API_KEY",
		"GROQ_API_KEY",
		"META_API_KEY",
		"ANTHROPIC_BASE_URL",
		"OPENAI_BASE_URL",
		"OPENROUTER_BASE_URL",
		"XAI_BASE_URL",
		"GROQ_BASE_URL",
		"GEMINI_BASE_URL",
		"GOOGLE_BASE_URL",
	},
	"opencode-acp": {
		"ANTHROPIC_API_KEY",
		"OPENAI_API_KEY",
		"OPENCODE_API_KEY",
		"ANTHROPIC_BASE_URL",
		"OPENAI_BASE_URL",
	},
}

// ProviderEnvKeys returns the sorted provider authentication environment keys
// the selected agent declares. It reads declarations only; it never probes the
// host filesystem or a native credential store.
func ProviderEnvKeys(agent agents.Agent) []string {
	if agent == nil {
		return nil
	}
	keys := make(map[string]struct{})
	if runtime := agent.Runtime(); runtime != nil {
		for _, key := range runtime.RequiredEnv {
			if key = strings.TrimSpace(key); key != "" {
				keys[key] = struct{}{}
			}
		}
	}
	if auth := agent.RemoteAuth(); auth != nil {
		for _, method := range auth.Methods {
			if method.Type != methodTypeEnv {
				continue
			}
			if key := strings.TrimSpace(method.EnvVar); key != "" {
				keys[key] = struct{}{}
			}
		}
	}
	for _, key := range providerEnvAliases[agent.ID()] {
		keys[key] = struct{}{}
	}
	out := make([]string, 0, len(keys))
	for key := range keys {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// DeclaresProviderEnv reports whether any supplied profile environment entry
// names a provider authentication key for the selected agent. Ordinary
// environment values, repository Git credentials, and the Sprite API token do
// not count as managed intent.
func DeclaresProviderEnv(agent agents.Agent, entries []models.ProfileEnvVar) bool {
	if agent == nil || len(entries) == 0 {
		return false
	}
	declared := make(map[string]struct{})
	for _, key := range ProviderEnvKeys(agent) {
		declared[key] = struct{}{}
	}
	for _, entry := range entries {
		key := strings.TrimSpace(entry.Key)
		if key == "" || (strings.TrimSpace(entry.Value) == "" && strings.TrimSpace(entry.SecretID) == "" && strings.TrimSpace(entry.WorkspaceSecretSlotID) == "") {
			continue
		}
		if _, ok := declared[key]; ok {
			return true
		}
		if agent.ID() == antigravityAgentID && strings.HasPrefix(key, "GOOGLE_CLOUD_") {
			return true
		}
	}
	return false
}

// DefaultProviderEnvKeys returns a conservative union of provider
// authentication keys for recovery paths where the concrete agent is not
// available. Filtering these keys fails closed rather than leaking a
// controller value into a destination-owned child.
func DefaultProviderEnvKeys() []string {
	keys := make(map[string]struct{})
	for _, aliases := range providerEnvAliases {
		for _, key := range aliases {
			keys[key] = struct{}{}
		}
	}
	for _, key := range []string{
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL",
		"OPENAI_API_KEY", "OPENAI_BASE_URL", "OPENCODE_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY",
		"GOOGLE_APPLICATION_CREDENTIALS", "OPENROUTER_API_KEY", "XAI_API_KEY",
		"GROQ_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "COPILOT_GITHUB_TOKEN",
		"AUGMENT_SESSION_AUTH", "CURSOR_API_KEY", "WINDSURF_API_KEY", "META_API_KEY",
		"OPENROUTER_BASE_URL", "XAI_BASE_URL", "GROQ_BASE_URL", "GEMINI_BASE_URL",
		"GOOGLE_BASE_URL",
	} {
		keys[key] = struct{}{}
	}
	out := make([]string, 0, len(keys))
	for key := range keys {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// ProviderEnvKeyPrefixes returns provider key prefixes declared by the agent.
func ProviderEnvKeyPrefixes(agent agents.Agent) []string {
	if agent != nil && agent.ID() == antigravityAgentID {
		return []string{"GOOGLE_CLOUD_"}
	}
	return nil
}

// IsProviderEnvKey reports whether one environment key belongs to the selected
// agent's provider authentication surface.
func IsProviderEnvKey(agent agents.Agent, key string) bool {
	if agent == nil {
		return false
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	for _, declared := range ProviderEnvKeys(agent) {
		if declared == key {
			return true
		}
	}
	return agent.ID() == antigravityAgentID && strings.HasPrefix(key, "GOOGLE_CLOUD_")
}
