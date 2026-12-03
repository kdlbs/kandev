package backendapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	agentusage "github.com/kandev/kandev/internal/agent/usage"
)

const (
	codexACPAgentID       = "codex-acp"
	codexAppServerAgentID = "codex-app-server"
	antigravityAgentID    = "antigravity-acp"

	accountPrefixAnthropic   = "anthropic"
	accountPrefixOpenAI      = "openai"
	accountPrefixOpenCodeZen = "opencode-zen"
	accountPrefixOpenCodeGo  = "opencode-go"
	accountPrefixOpenRouter  = "openrouter"
	accountPrefixLLMGateway  = "llmgateway"
	accountPrefixProfile     = "profile"

	accountKindUnknown    = "unknown"
	accountKindAnthropic  = "anthropic"
	accountKindOpenAI     = "openai"
	accountKindOpenCode   = "opencode_zen"
	accountKindOpenCodeGo = "opencode_go"
	accountKindOpenRouter = "openrouter"
	accountKindLLMGateway = "llmgateway"
	accountKindProfile    = "profile"
)

// usageBinding is the account reader for one concrete profile: which client
// reads the account and the key that lets profiles on the same account share
// one configuration and one read.
type usageBinding struct {
	client     agentusage.ProviderUsageClient
	cacheKey   string
	accountKey string
}

// accountIdentity is the client-safe name of one provider account. The account
// key names a credential file, so only this derived identity leaves the backend.
type accountIdentity struct {
	ID   string
	Kind string
}

// accountIdentityFor names an account key without exposing the credential it
// points at.
func accountIdentityFor(accountKey string) accountIdentity {
	prefix, _, _ := strings.Cut(accountKey, ":")
	switch prefix {
	case accountPrefixAnthropic:
		return accountIdentity{ID: accountPrefixAnthropic, Kind: accountKindAnthropic}
	case accountPrefixOpenAI:
		return accountIdentity{ID: accountPrefixOpenAI, Kind: accountKindOpenAI}
	case accountPrefixOpenCodeZen:
		return accountIdentity{ID: accountPrefixOpenCodeZen, Kind: accountKindOpenCode}
	case accountPrefixOpenCodeGo:
		return accountIdentity{ID: accountPrefixOpenCodeGo, Kind: accountKindOpenCodeGo}
	case accountPrefixOpenRouter:
		return accountIdentity{ID: accountPrefixOpenRouter, Kind: accountKindOpenRouter}
	case accountPrefixLLMGateway:
		return accountIdentity{ID: accountPrefixLLMGateway, Kind: accountKindLLMGateway}
	case accountPrefixProfile:
		return accountIdentity{ID: accountKey, Kind: accountKindProfile}
	}
	if prefix != "" {
		return accountIdentity{ID: prefix, Kind: accountKindUnknown}
	}
	return accountIdentity{Kind: accountKindUnknown}
}

// loadProfile resolves one concrete profile and its agent type.
func (a *usageProviderAdapter) loadProfile(ctx context.Context, profileID string) (*settingsmodels.AgentProfile, string, bool) {
	profile, err := a.settingsStore.GetAgentProfile(ctx, profileID)
	if err != nil || profile == nil || profile.DeletedAt != nil {
		return nil, "", false
	}
	agentType := ""
	if agent, err := a.settingsStore.GetAgent(ctx, profile.AgentID); err == nil && agent != nil {
		agentType = agent.Name
	}
	return profile, agentType, true
}

// bindingFor maps a profile to its own account. It only names credentials a
// host-run agent of that type actually uses. A provider without a readable
// counter still gets a stable account identity so its owner-entered and learned
// allowances can be stored and shown. An unproved host binding has none.
func (a *usageProviderAdapter) bindingFor(profile *settingsmodels.AgentProfile, agentType string) (usageBinding, bool) {
	if profile == nil || !hostUsageBindingProved(profile, agentType) {
		return usageBinding{}, false
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return usageBinding{accountKey: accountPrefixProfile + ":" + profile.ID}, true
	}
	switch agentType {
	case claudeACPAgentID:
		path := filepath.Join(home, ".claude", ".credentials.json")
		return usageBinding{
			client: agentusage.NewClaudeUsageClientWithPath(path), cacheKey: agentusage.CacheKey(accountPrefixAnthropic, path),
			accountKey: accountPrefixAnthropic + ":" + path,
		}, true
	case codexACPAgentID, codexAppServerAgentID:
		path := filepath.Join(home, ".codex", "auth.json")
		return usageBinding{
			client: agentusage.NewCodexUsageClientWithPath(path), cacheKey: agentusage.CacheKey(accountPrefixOpenAI, path),
			accountKey: accountPrefixOpenAI + ":" + path,
		}, true
	case openCodeAgentID:
		return openCodeUsageBinding(agentusage.OpenCodeAuthPath(home), profile.Model), true
	}
	return usageBinding{accountKey: accountPrefixProfile + ":" + profile.ID}, true
}

// openCodeUsageBinding keys an OpenCode profile by the provider of its model.
// OpenCode Go and Zen share one credential file but are separate accounts.
// Only the Go subscription's paid models read the Go usage windows.
func openCodeUsageBinding(path, model string) usageBinding {
	provider := dynamicruntime.NormalizeProvider(dynamicruntime.ProviderOf(model))
	prefix := provider
	switch provider {
	case "", accountPrefixOpenCodeZen, "opencode":
		prefix = accountPrefixOpenCodeZen
	}
	binding := usageBinding{accountKey: prefix + ":" + path}
	switch {
	case prefix == accountPrefixOpenRouter:
		binding.client = agentusage.NewOpenRouterUsageClient(path)
		binding.cacheKey = agentusage.CacheKey(accountPrefixOpenRouter, path)
	case prefix == accountPrefixOpenCodeGo && !dynamicruntime.IsFreeModel(model):
		binding.client = agentusage.NewOpenCodeGoUsageClient(path)
		binding.cacheKey = agentusage.CacheKey(accountPrefixOpenCodeGo, path)
	}
	return binding
}

// hostUsageBindingProved reports whether a host-run profile provably uses the
// host account's own credentials, so the host account's usage is its usage.
func hostUsageBindingProved(profile *settingsmodels.AgentProfile, agentType string) bool {
	if agentType == claudeACPAgentID && claudeProviderUncertain(profile) {
		return false
	}
	return usageHostBinding(profile) && !usageCredentialOverride(profile) && !usageProcessOverride(agentType)
}

// boundProfile is one concrete profile with its agent type and account binding.
type boundProfile struct {
	profile   *settingsmodels.AgentProfile
	agentType string
	binding   usageBinding
}

// boundProfiles resolves every live concrete profile to its account.
func (a *usageProviderAdapter) boundProfiles(ctx context.Context) ([]boundProfile, error) {
	agents, err := a.settingsStore.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	bound := make([]boundProfile, 0, 16)
	for _, agent := range agents {
		if agent == nil {
			continue
		}
		profiles, err := a.settingsStore.ListAgentProfiles(ctx, agent.ID)
		if err != nil {
			return nil, err
		}
		for _, profile := range profiles {
			if profile == nil || profile.DeletedAt != nil {
				continue
			}
			binding, ok := a.bindingFor(profile, agent.Name)
			if !ok {
				continue
			}
			bound = append(bound, boundProfile{profile: profile, agentType: agent.Name, binding: binding})
		}
	}
	return bound, nil
}

// boundUsage reads the account bound to one profile while limits are enabled.
// A profile without a proved binding or a usage client has no reading.
func (a *usageProviderAdapter) boundUsage(ctx context.Context, profileID string) (*agentusage.ProviderUsage, error) {
	profile, agentType, ok := a.loadProfile(ctx, profileID)
	if !ok {
		return nil, nil
	}
	binding, ok := a.bindingFor(profile, agentType)
	if !ok || binding.client == nil || binding.cacheKey == "" {
		return nil, nil
	}
	a.svc.Register(profileID, binding.client, binding.cacheKey)
	return a.svc.GetUsage(ctx, profileID)
}
