package backendapp

import (
	"os"
	"runtime"
	"strings"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

const (
	usageWorktreeExecutor = "worktree"
	usageHomeEnvKey       = "HOME"
	usageProfileEnvKey    = "USERPROFILE"
	usageWindowsOS        = "windows"
)

// claudeProviderSelectorKeys select a non-subscription Claude provider. A
// nonempty selector means the host subscription is not the profile's account.
var claudeProviderSelectorKeys = [...]string{
	"CLAUDE_CODE_USE_ANTHROPIC_AWS",
	"CLAUDE_CODE_USE_BEDROCK",
	"CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CODE_USE_MANTLE",
	"CLAUDE_CODE_USE_VERTEX",
}

// usageHostBinding reports a profile that runs on the host with the host's own
// credential locations: no command prefix, provider gateway, remote executor
// or relocated credential home.
func usageHostBinding(profile *settingsmodels.AgentProfile) bool {
	if profile.CommandPrefix != "" || profile.ProviderKind != "" {
		return false
	}
	switch strings.TrimSpace(profile.ExecutorPreference) {
	case "", hostSourceLocal, usageWorktreeExecutor, "standalone":
	default:
		return false
	}
	for _, env := range profile.EnvVars {
		switch usageEnvKey(env.Key) {
		case usageHomeEnvKey, usageProfileEnvKey, "XDG_DATA_HOME", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG_CONTENT":
			return false
		}
	}
	return true
}

// usageCredentialOverride reports a profile that brings its own key or base
// URL, so the host subscription is not its account.
func usageCredentialOverride(profile *settingsmodels.AgentProfile) bool {
	for _, env := range profile.EnvVars {
		switch usageEnvKey(env.Key) {
		case "ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "OPENAI_API_KEY", "OPENAI_BASE_URL", "USAGE_PROXY_VENDOR":
			return true
		}
	}
	return false
}

func usageEnvKey(key string) string {
	if runtime.GOOS == usageWindowsOS {
		return strings.ToUpper(key)
	}
	return key
}

// usageProcessOverride reports a backend process environment that relocates
// the agent's credentials, so the default host path is not proof of account.
func usageProcessOverride(agentName string) bool {
	var keys []string
	switch agentName {
	case claudeACPAgentID:
		keys = []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "CLAUDE_CONFIG_DIR"}
	case codexACPAgentID, codexAppServerAgentID:
		keys = []string{"CODEX_HOME", "OPENAI_API_KEY", "OPENAI_BASE_URL"}
	case openCodeAgentID:
		keys = []string{"OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG_CONTENT"}
	}
	for _, key := range keys {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return true
		}
	}
	return false
}

// claudeProviderUncertain reports a Claude provider selector in the backend
// process or the profile, which leaves the host subscription unproved.
func claudeProviderUncertain(profile *settingsmodels.AgentProfile) bool {
	for _, selector := range claudeProviderSelectorKeys {
		if os.Getenv(selector) != "" {
			return true
		}
		if profile == nil {
			continue
		}
		for _, entry := range profile.EnvVars {
			if usageEnvKey(entry.Key) == selector && (entry.SecretID != "" || entry.Value != "") {
				return true
			}
		}
	}
	return false
}
