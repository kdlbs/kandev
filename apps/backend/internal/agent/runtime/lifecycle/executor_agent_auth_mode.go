package lifecycle

import (
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/executors/authmode"
)

const (
	copilotAgentID = "copilot-acp"
	gitHubTokenKey = "GITHUB_TOKEN"
	ghTokenKey     = "GH_TOKEN"
)

// executorAgentAuthMode returns the resolved mode for a request, falling back
// to persisted recovery evidence carried in metadata.
func executorAgentAuthMode(req *ExecutorCreateRequest) authmode.Mode {
	if req == nil {
		return ""
	}
	if req.AgentAuthMode != "" {
		return req.AgentAuthMode
	}
	raw, _ := req.Metadata[MetadataKeyAgentAuthMode].(string)
	if raw == "" {
		return ""
	}
	mode, err := authmode.Parse(raw)
	if err != nil {
		return ""
	}
	return mode
}

// executorAgentAuthModeExplicit returns whether the resolved mode came from an
// explicit profile selection, falling back to persisted recovery evidence.
func executorAgentAuthModeExplicit(req *ExecutorCreateRequest) bool {
	if req == nil {
		return false
	}
	if req.AgentAuthModeExplicit {
		return true
	}
	explicit, _ := req.Metadata[MetadataKeyAgentAuthModeExplicit].(bool)
	return explicit
}

// executorOwnsAgentAuth reports whether the destination owns provider
// authentication for this request. LLM proxy sessions keep managed auth so
// durable state and the managed home remain available.
func executorOwnsAgentAuth(req *ExecutorCreateRequest) bool {
	return executorAgentAuthMode(req) == authmode.Executor
}

// suppressDirectProviderCredentials reports whether controller-delivered
// provider credentials must not be uploaded or injected. LLM proxy sessions
// suppress raw provider credentials without changing the agent auth mode.
func suppressDirectProviderCredentials(req *ExecutorCreateRequest) bool {
	return req != nil && (req.LLMProxy != nil || executorOwnsAgentAuth(req))
}

// agentProviderEnvKeysForChild returns the provider env keys governed by the
// child policy. Copilot also isolates Kandev-managed Git token aliases so its
// native gh can use the destination login.
func agentProviderEnvKeysForChild(req *ExecutorCreateRequest) []string {
	if req == nil {
		return nil
	}
	return agentProviderEnvKeysForAgent(req.AgentConfig, executorAgentAuthMode(req), req.AgentProviderEnvKeys)
}

func agentProviderEnvKeysForAgent(agentConfig agents.Agent, mode authmode.Mode, base []string) []string {
	keys := append([]string(nil), base...)
	if mode != authmode.Executor || agentConfig == nil {
		return keys
	}
	if len(keys) == 0 {
		keys = remoteauth.ProviderEnvKeys(agentConfig)
	}
	if agentConfig.ID() == copilotAgentID {
		keys = append(keys, ghTokenKey, gitHubTokenKey)
	}
	return keys
}

func agentProviderEnvKeyPrefixesForChild(req *ExecutorCreateRequest) []string {
	if req == nil {
		return nil
	}
	return providerEnvKeyPrefixesForMode(req.AgentConfig, executorAgentAuthMode(req), req.LLMProxy)
}

func providerEnvKeyPrefixesForMode(agentConfig agents.Agent, mode authmode.Mode, proxy *llmproxy.Intent) []string {
	if proxy != nil {
		mode = authmode.Executor
	}
	return providerEnvKeyPrefixesForAgent(agentConfig, mode)
}

func providerEnvKeyPrefixesForAgent(agentConfig agents.Agent, mode authmode.Mode) []string {
	if mode != authmode.Executor || agentConfig == nil {
		return nil
	}
	if agentConfig.ID() == "antigravity-acp" {
		return []string{"GOOGLE_CLOUD_"}
	}
	return nil
}

func applyAgentAuthPolicyToCreateRequest(target *agentctl.CreateInstanceRequest, source *ExecutorCreateRequest) {
	if target == nil || source == nil {
		return
	}
	target.AgentAuthMode = string(executorAgentAuthMode(source))
	target.AgentAuthModeExplicit = executorAgentAuthModeExplicit(source) || source.LLMProxy != nil
	target.AgentProviderEnvKeys = agentProviderEnvKeysForChild(source)
	target.AgentProviderEnvKeyPrefixes = agentProviderEnvKeyPrefixesForChild(source)
	target.LLMProxy = source.LLMProxy
}
