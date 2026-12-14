package lifecycle

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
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
// llmProxyStripKeys is the complete provider-key set removed from a proxy
// launch. It merges the request's existing keys, agent-declared provider keys,
// and adapter-specific credential and base-URL keys.
func llmProxyStripKeys(agentConfig agents.Agent, base []string) []string {
	return agentProviderEnvKeysForPolicy(agentConfig, authmode.Executor, &llmproxy.Intent{}, base)
}

func proxyLaunchStripKeys(req *LaunchRequest, agentConfig agents.Agent) []string {
	if req == nil || req.LLMProxy == nil {
		return nil
	}
	return agentProviderEnvKeysForPolicy(
		agentConfig, req.AgentAuthMode, req.LLMProxy, nil)
}

func agentProviderEnvKeysForChild(req *ExecutorCreateRequest) []string {
	if req == nil {
		return nil
	}
	return agentProviderEnvKeysForPolicy(
		req.AgentConfig, executorAgentAuthMode(req), req.LLMProxy, req.AgentProviderEnvKeys)
}

func agentProviderEnvKeysForPolicy(
	agentConfig agents.Agent,
	mode authmode.Mode,
	proxy *llmproxy.Intent,
	base []string,
) []string {
	keys := agentProviderEnvKeysForAgent(agentConfig, mode, base)
	if proxy == nil {
		return keys
	}
	keys = mergeEnvironmentKeys(keys, remoteauth.ProviderEnvKeys(agentConfig))
	if agentConfig == nil {
		keys = mergeEnvironmentKeys(keys, remoteauth.DefaultProviderEnvKeys())
	}
	if spec := agents.ProxyAdapterFor(agentConfig); spec != nil {
		keys = mergeEnvironmentKeys(keys, spec.CredentialEnvKeys)
		keys = mergeEnvironmentKeys(keys, spec.BaseURLEnvKeys)
	}
	return keys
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

func mergeEnvironmentKeys(left, right []string) []string {
	if len(right) == 0 {
		return left
	}
	seen := make(map[string]struct{}, len(left)+len(right))
	for _, key := range left {
		seen[key] = struct{}{}
	}
	for _, key := range right {
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		left = append(left, key)
	}
	return left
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
