package agents

import (
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
)

// AgentProxyAdapterSpec declares how one agent consumes the agentctl loopback
// LLM proxy. The backend uses RouteIDs and AllowGateway for profile validation;
// agentctl uses CredentialEnvKeys and BaseURLKeys to strip inherited provider
// settings before it injects the local nonce.
type AgentProxyAdapterSpec struct {
	ID                llmproxy.AdapterID
	RouteIDs          []string
	AllowGateway      bool
	CredentialEnvKeys []string
	BaseURLEnvKeys    []string
	// Qualified records that a credentialed real-CLI turn, filesystem audit,
	// and replacement resume established this adapter and its effective
	// runtime floor. Unqualified declarations never activate a proxy launch.
	Qualified bool
	// RuntimePackage selects the managed npm package whose observed runtime is
	// checked. Empty checks the native runtime version instead.
	RuntimePackage string
	// MinRuntimeVersion is the inclusive observed-runtime floor.
	MinRuntimeVersion string
	// BinaryOverrideEnvVar disqualifies a launch that selects another binary.
	BinaryOverrideEnvVar string
}

// AgentProxyAdapter is implemented by agents that can render a typed proxy
// adapter inside agentctl.
type AgentProxyAdapter interface {
	ProxyAdapter() *AgentProxyAdapterSpec
}

// ProxyAdapterFor returns the agent's proxy adapter declaration, or nil when
// the agent has no qualified adapter.
func ProxyAdapterFor(agent Agent) *AgentProxyAdapterSpec {
	adapter, ok := agent.(AgentProxyAdapter)
	if !ok || adapter == nil {
		return nil
	}
	spec := adapter.ProxyAdapter()
	if spec == nil || !spec.ID.Valid() {
		return nil
	}
	return spec
}

// ProxyAdapterSpecForID returns the declaration for a concrete agent ID. It
// lets agentctl validate a typed intent without constructing the full agent.
func ProxyAdapterSpecForID(agentID string) *AgentProxyAdapterSpec {
	switch agentID {
	case "codex-acp":
		return (&CodexACP{}).ProxyAdapter()
	case "codex-app-server":
		return (&CodexAppServer{}).ProxyAdapter()
	case "claude-acp":
		return (&ClaudeACP{}).ProxyAdapter()
	case "opencode-acp":
		return (&OpenCodeACP{}).ProxyAdapter()
	case "omp-acp":
		return (&OmpACP{}).ProxyAdapter()
	default:
		return nil
	}
}

// ProxyAdapterRuntimeEligible reports whether observed runtime evidence meets
// the adapter's independent qualification floor. A missing version, an
// unqualified declaration, or a version below the inclusive floor fails.
func ProxyAdapterRuntimeEligible(spec *AgentProxyAdapterSpec, observedVersion string) bool {
	if spec == nil || !spec.Qualified || spec.MinRuntimeVersion == "" ||
		strings.TrimSpace(observedVersion) == "" {
		return false
	}
	floor, err := semver.NewVersion(spec.MinRuntimeVersion)
	if err != nil {
		return false
	}
	observed, err := semver.NewVersion(strings.TrimSpace(strings.TrimPrefix(observedVersion, "v")))
	if err != nil {
		return false
	}
	return !observed.LessThan(floor)
}

// ProxyAdapterSupportsRoute reports whether the adapter accepts one concrete
// route ID. Gateway routes are accepted only when the adapter allows them.
func ProxyAdapterSupportsRoute(spec *AgentProxyAdapterSpec, routeID string) bool {
	if spec == nil {
		return false
	}
	routeID = strings.TrimSpace(routeID)
	if strings.HasPrefix(routeID, "/gateway/") {
		return spec.AllowGateway && llmproxy.ValidateRouteID(routeID) == nil
	}
	for _, allowed := range spec.RouteIDs {
		if routeID == allowed {
			return true
		}
	}
	return false
}

func (a *CodexACP) ProxyAdapter() *AgentProxyAdapterSpec {
	return &AgentProxyAdapterSpec{
		ID:                   llmproxy.AdapterCodexACP,
		RouteIDs:             []string{"/openai"},
		AllowGateway:         true,
		CredentialEnvKeys:    []string{"OPENAI_API_KEY", "CODEX_API_KEY"},
		BaseURLEnvKeys:       []string{"OPENAI_BASE_URL"},
		RuntimePackage:       codexACPPackage,
		MinRuntimeVersion:    codexACPMinRuntimeVersion,
		BinaryOverrideEnvVar: "CODEX_PATH",
	}
}

func (a *CodexAppServer) ProxyAdapter() *AgentProxyAdapterSpec {
	return &AgentProxyAdapterSpec{
		ID:                llmproxy.AdapterCodexAppServe,
		RouteIDs:          []string{"/openai"},
		AllowGateway:      true,
		CredentialEnvKeys: []string{"OPENAI_API_KEY", "CODEX_API_KEY"},
		BaseURLEnvKeys:    []string{"OPENAI_BASE_URL"},
		RuntimePackage:    codexAppServerPackage,
		MinRuntimeVersion: codexAppServerMinRuntimeVersion,
	}
}

func (a *ClaudeACP) ProxyAdapter() *AgentProxyAdapterSpec {
	return &AgentProxyAdapterSpec{
		ID:                llmproxy.AdapterClaude,
		RouteIDs:          []string{"/anthropic"},
		CredentialEnvKeys: []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"},
		BaseURLEnvKeys:    []string{"ANTHROPIC_BASE_URL"},
		RuntimePackage:    claudeACPPackage,
		MinRuntimeVersion: claudeACPMinRuntimeVersion,
	}
}

func (a *OpenCodeACP) ProxyAdapter() *AgentProxyAdapterSpec {
	return &AgentProxyAdapterSpec{
		ID:                llmproxy.AdapterOpenCode,
		RouteIDs:          []string{"/opencode/openai", "/opencode/anthropic"},
		CredentialEnvKeys: []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "OPENCODE_CONFIG_CONTENT"},
		BaseURLEnvKeys:    []string{"OPENAI_BASE_URL", "ANTHROPIC_BASE_URL", "OPENCODE_CONFIG"},
		RuntimePackage:    opencodeACPPackage,
		MinRuntimeVersion: "1.19.6",
	}
}

func (a *OmpACP) ProxyAdapter() *AgentProxyAdapterSpec {
	return &AgentProxyAdapterSpec{
		ID:           llmproxy.AdapterOMP,
		RouteIDs:     []string{"/openai", "/anthropic"},
		AllowGateway: true,
		CredentialEnvKeys: []string{
			"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY",
			"OPENROUTER_API_KEY", "XAI_API_KEY", "META_API_KEY", "GROQ_API_KEY",
		},
		BaseURLEnvKeys: []string{
			"ANTHROPIC_BASE_URL", "OPENAI_BASE_URL", "OPENROUTER_BASE_URL", "XAI_BASE_URL",
			"GROQ_BASE_URL", "GEMINI_BASE_URL", "GOOGLE_BASE_URL",
		},
	}
}
