package agents

import "strings"

// StatePolicy describes whether an agent may use an executor's private durable
// state plane for its native conversation state.
type StatePolicy string

const (
	StatePolicyEphemeralHomeOnly StatePolicy = "ephemeral_home_only"
	StatePolicyDurableStateRoot  StatePolicy = "durable_state_root"
)

// Credential delivery identifiers used by AgentStateSpec.DurableSafeDeliveries.
// They describe how a session authenticates, not which provider issued the
// credential.
const (
	StateDeliveryAPIKey   = "api_key"
	StateDeliveryGateway  = "gateway"
	StateDeliveryLLMProxy = "llm_proxy"
)

// AgentStateRuntimeSpec declares one runtime family that may qualify durable
// state. Package is empty for a native binary.
type AgentStateRuntimeSpec struct {
	Family            string
	RuntimePackage    string
	MinRuntimeVersion string
	Qualified         bool
}

// AgentStateSpec declares an agent's native durable state directory and the
// credential deliveries that are qualified not to write upstream master
// credentials into it. Agents without a spec stay on ephemeral home storage.
type AgentStateSpec struct {
	// StateSubdir is the directory below the executor state root, for example
	// "codex" in /var/lib/kandev/sessions/<hash>/codex.
	StateSubdir string
	// StateEnvVar points the CLI at StateSubdir, for example CODEX_HOME.
	StateEnvVar string
	// DurableSafeDeliveries lists credential deliveries that were qualified
	// against the minimum CLI version.
	DurableSafeDeliveries []string
	// CredentialEnvVars lists environment variables whose presence proves a
	// direct API-key delivery for this agent. Empty means the agent has no
	// env-key route.
	CredentialEnvVars []string
	// ConflictingEnvVars lists routes that write credentials into the native
	// state directory (OAuth setup scripts, stored login). Any one present
	// disqualifies durable state even when a direct key is also set.
	ConflictingEnvVars []string
	// Qualified records that a credentialed turn, filesystem audit, and
	// process-replacement resume established this declaration. Declarations
	// without it stay ineligible.
	Qualified bool
	// StateConfigRelPath is the configuration file below StateSubdir that
	// EphemeralStoreConfig updates, for example "config.toml". Empty disables
	// the config overlay.
	StateConfigRelPath string
	// StateConfigKey and StateConfigValue name the single setting the overlay
	// enforces. They let a shell materializer merge into a retained file.
	StateConfigKey   string
	StateConfigValue string
	// EphemeralStoreConfig applies the CLI-specific setting that keeps
	// credentials out of the durable directory. It receives the existing
	// configuration bytes, which may be empty, and must fail cleanly when they
	// are malformed.
	EphemeralStoreConfig func(existing []byte) ([]byte, error)
	// RuntimePackage and MinRuntimeVersion pin the inclusive runtime floor used
	// for qualification. A non-empty package must select that managed npm
	// package; an empty package qualifies the native binary observed in
	// ExecutorCreateRequest.NativeRuntimeVersion. An empty minimum never
	// qualifies: declarations without verified runtime evidence stay ineligible.
	RuntimePackage    string
	MinRuntimeVersion string
	// RuntimeVariants declares independent runtime families under one state
	// declaration. When set, the effective launch family selects its own
	// package and floor.
	RuntimeVariants []AgentStateRuntimeSpec
	// BinaryOverrideEnvVar names an environment variable that makes the adapter
	// use an external CLI binary instead of the qualified packaged runtime.
	BinaryOverrideEnvVar string
}

// RuntimeVariantFor returns the runtime declaration for one effective family.
// A single-family spec accepts an empty family; a multi-family spec requires a
// declared family and fails closed for unknown or absent identity.
func (s *AgentStateSpec) RuntimeVariantFor(family string) (AgentStateRuntimeSpec, bool) {
	if s == nil {
		return AgentStateRuntimeSpec{}, false
	}
	family = strings.TrimSpace(family)
	if len(s.RuntimeVariants) == 0 {
		if family != "" {
			return AgentStateRuntimeSpec{}, false
		}
		return AgentStateRuntimeSpec{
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
	return AgentStateRuntimeSpec{}, false
}

// AnyRuntimeQualified reports whether at least one runtime family is qualified.
func (s *AgentStateSpec) AnyRuntimeQualified() bool {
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

// CredentialDelivery classifies the effective credential route from the
// resolved launch environment. A gateway takes precedence because it replaces
// any provider key with a per-process nonce. File deliveries never reach this
// helper: callers reject them before asking for a state plan.
func (s *AgentStateSpec) CredentialDelivery(env map[string]string, gateway bool) (string, bool) {
	if s == nil {
		return "", false
	}
	if gateway {
		return StateDeliveryGateway, true
	}
	for _, key := range s.CredentialEnvVars {
		if strings.TrimSpace(env[key]) != "" {
			return StateDeliveryAPIKey, true
		}
	}
	return "", false
}

// DurableSafe reports whether the delivery was qualified for this state spec.
func (s *AgentStateSpec) DurableSafe(delivery string) bool {
	if s == nil {
		return false
	}
	for _, candidate := range s.DurableSafeDeliveries {
		if candidate == delivery {
			return true
		}
	}
	return false
}

// StateSpecAgent is implemented by agents whose native state may live on an
// executor's durable state plane after minimum-version qualification.
type StateSpecAgent interface {
	Agent
	StateSpec() *AgentStateSpec
}

// StateSpecFor returns the agent's declared state spec, or nil when the agent
// defaults to ephemeral home storage.
func StateSpecFor(agent Agent) *AgentStateSpec {
	specAgent, ok := agent.(StateSpecAgent)
	if !ok || specAgent == nil {
		return nil
	}
	return specAgent.StateSpec()
}
