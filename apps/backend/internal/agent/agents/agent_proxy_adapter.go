package agents

import (
	"context"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

// AgentProxyAdapterRuntimeSpec describes one qualified runtime family for an
// adapter. OpenCode V1 and V2 are independent families with their own package
// and inclusive floor.
type AgentProxyAdapterRuntimeSpec struct {
	Family            string
	RuntimePackage    string
	MinRuntimeVersion string
	Qualified         bool
}

// AgentProxyRuntimeEvidence is the effective runtime identity presented to
// proxy admission. Package is empty for a native binary. Native evidence must
// identify the binary the executor will actually launch.
type AgentProxyRuntimeEvidence struct {
	Package string
	Version string
	Family  string
	Native  bool
}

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
	// RuntimeVariants declares independent runtime families under one adapter
	// ID. When set, admission selects the family from the effective launch and
	// applies that family's own package and floor.
	RuntimeVariants []AgentProxyAdapterRuntimeSpec
	// BinaryOverrideEnvVar disqualifies a launch that selects another binary.
	BinaryOverrideEnvVar string
}

// RuntimeVariantFor returns the runtime declaration for one effective family.
// A single-family spec accepts an empty family; a multi-family spec requires a
// declared family and fails closed for unknown or absent identity.
func (s *AgentProxyAdapterSpec) RuntimeVariantFor(family string) (AgentProxyAdapterRuntimeSpec, bool) {
	if s == nil {
		return AgentProxyAdapterRuntimeSpec{}, false
	}
	family = strings.TrimSpace(family)
	if len(s.RuntimeVariants) == 0 {
		if family != "" {
			return AgentProxyAdapterRuntimeSpec{}, false
		}
		return AgentProxyAdapterRuntimeSpec{
			RuntimePackage:    s.RuntimePackage,
			MinRuntimeVersion: s.MinRuntimeVersion,
			Qualified:         s.Qualified,
		}, true
	}
	for _, variant := range s.RuntimeVariants {
		if variant.Family == family {
			return variant, true
		}
	}
	return AgentProxyAdapterRuntimeSpec{}, false
}

// AnyQualified reports whether at least one runtime family is qualified. It is
// used for ID-only consumers that need to know whether a qualified runtime
// exists before the effective family is known.
func (s *AgentProxyAdapterSpec) AnyQualified() bool {
	if s == nil {
		return false
	}
	if s.Qualified {
		return true
	}
	for _, variant := range s.RuntimeVariants {
		if variant.Qualified {
			return true
		}
	}
	return false
}

// AgentProxyAdapter is implemented by agents that can render a typed proxy
// adapter inside agentctl.
type AgentProxyAdapter interface {
	ProxyAdapter() *AgentProxyAdapterSpec
}

// NativeRuntimeVersionAgent is implemented by agents that launch a native
// binary and can report its exact version with a credential-free command. The
// lifecycle probes it only where the binary runs on the controller host.
type NativeRuntimeVersionAgent interface {
	ProbeNativeRuntimeVersion(ctx context.Context) (string, error)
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
		spec := (&OpenCodeACP{}).ProxyAdapter()
		// ID-only consumers only need to know whether a qualified runtime
		// exists; launch validation still selects the family.
		spec.Qualified = spec.AnyQualified()
		return spec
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
	return versionAtLeast(observedVersion, spec.MinRuntimeVersion)
}

// ProxyAdapterRuntimeEligibleFor proves the effective runtime family, package
// or native identity, and inclusive floor together. Mismatched or missing
// evidence fails closed.
func ProxyAdapterRuntimeEligibleFor(spec *AgentProxyAdapterSpec, evidence AgentProxyRuntimeEvidence) bool {
	if spec == nil {
		return false
	}
	variant, ok := spec.RuntimeVariantFor(evidence.Family)
	if !ok || !variant.Qualified || variant.MinRuntimeVersion == "" ||
		strings.TrimSpace(evidence.Version) == "" {
		return false
	}
	if variant.RuntimePackage == "" {
		if !evidence.Native {
			return false
		}
	} else if evidence.Native || strings.TrimSpace(evidence.Package) != variant.RuntimePackage {
		return false
	}
	return versionAtLeast(evidence.Version, variant.MinRuntimeVersion)
}

func versionAtLeast(observedVersion, minimum string) bool {
	floor, err := semver.NewVersion(strings.TrimSpace(strings.TrimPrefix(minimum, "v")))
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
		Qualified:            true,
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
		Qualified:         true,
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
		// Both families are enabled independently. ID-only qualification is
		// derived from these entries; launch admission requires the selected
		// family's own package and floor.
		RuntimeVariants: []AgentProxyAdapterRuntimeSpec{
			{
				Family:            string(managedruntime.OpenCodeFamilyV1),
				RuntimePackage:    opencodeACPPackage,
				MinRuntimeVersion: opencodeACPV1ProxyMinRuntimeVersion,
				Qualified:         true,
			},
			{
				Family:            string(managedruntime.OpenCodeFamilyV2),
				RuntimePackage:    managedruntime.OpenCodeV2Package,
				MinRuntimeVersion: opencodeACPV2ProxyMinRuntimeVersion,
				Qualified:         true,
			},
		},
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
		// The real-CLI run established a standalone floor only. Durable-state
		// executors launch a different worker binary, so the delivery remains
		// gated until that runtime supplies equivalent evidence.
		Qualified:         false,
		MinRuntimeVersion: ompProxyMinRuntimeVersion,
	}
}
