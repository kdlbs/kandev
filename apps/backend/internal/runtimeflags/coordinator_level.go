package runtimeflags

import (
	"strings"

	"github.com/kandev/kandev/internal/common/config"
)

// CoordinatorLevel is the single operator-facing coordinator capability
// ceiling. The four coordinator feature-flag identities remain persisted as a
// compatibility encoding of one level: a cumulative prefix of true bits from
// coordinator through coordinatorPhase31.
type CoordinatorLevel string

const (
	CoordinatorLevelDisabled  CoordinatorLevel = "disabled"
	CoordinatorLevelProposals CoordinatorLevel = "proposals"
	CoordinatorLevelControl   CoordinatorLevel = "control"
	CoordinatorLevelAutonomy  CoordinatorLevel = "autonomy"
	CoordinatorLevelMeasured  CoordinatorLevel = "measured"
)

var coordinatorLevelOrder = []CoordinatorLevel{
	CoordinatorLevelDisabled,
	CoordinatorLevelProposals,
	CoordinatorLevelControl,
	CoordinatorLevelAutonomy,
	CoordinatorLevelMeasured,
}

// coordinatorFlagKeys is the compatibility bit order. Keep this order stable:
// the first missing prerequisite disables every higher level.
var coordinatorFlagKeys = []string{
	"features.coordinator",
	"features.coordinatorPhase2",
	"features.coordinatorPhase3",
	"features.coordinatorPhase31",
}

// CoordinatorFlagKeys returns the compatibility keys in bit order.
func CoordinatorFlagKeys() []string {
	return append([]string(nil), coordinatorFlagKeys...)
}

// CoordinatorCapabilities is the cumulative permission set derived from one
// coordinator level. The booleans are the compatibility values written to the
// legacy feature flags and gates.
type CoordinatorCapabilities struct {
	Level       CoordinatorLevel
	Coordinator bool
	Phase2      bool
	Phase3      bool
	Phase31     bool
}

// CoordinatorLevels returns all recognized levels in ascending order.
func CoordinatorLevels() []CoordinatorLevel {
	return append([]CoordinatorLevel(nil), coordinatorLevelOrder...)
}

// ParseCoordinatorLevel accepts the API token for a coordinator level. An
// unknown token fails closed.
func ParseCoordinatorLevel(token string) (CoordinatorLevel, bool) {
	normalized := CoordinatorLevel(strings.ToLower(strings.TrimSpace(token)))
	for _, level := range coordinatorLevelOrder {
		if level == normalized {
			return level, true
		}
	}
	return CoordinatorLevelDisabled, false
}

// CapabilitiesForLevel maps one level to its cumulative compatibility bits.
// An unknown level fails closed to disabled.
func CapabilitiesForLevel(level CoordinatorLevel) CoordinatorCapabilities {
	return CoordinatorCapabilities{
		Level: level,
		Coordinator: level == CoordinatorLevelProposals || level == CoordinatorLevelControl ||
			level == CoordinatorLevelAutonomy || level == CoordinatorLevelMeasured,
		Phase2: level == CoordinatorLevelControl || level == CoordinatorLevelAutonomy ||
			level == CoordinatorLevelMeasured,
		Phase3:  level == CoordinatorLevelAutonomy || level == CoordinatorLevelMeasured,
		Phase31: level == CoordinatorLevelMeasured,
	}
}

// CoordinatorLevelOf resolves the compatibility bits to their level by
// counting the consecutive true prefix from the coordinator bit. A mixed mask
// such as 1011 resolves to proposals, so a missing prerequisite disables every
// higher level.
func CoordinatorLevelOf(coordinator, phase2, phase3, phase31 bool) CoordinatorLevel {
	bits := [4]bool{coordinator, phase2, phase3, phase31}
	count := 0
	for _, enabled := range bits {
		if !enabled {
			break
		}
		count++
	}
	return coordinatorLevelOrder[count]
}

// CoordinatorCapabilitiesFor resolves the prefix level and its cumulative
// permission set from compatibility bits.
func CoordinatorCapabilitiesFor(coordinator, phase2, phase3, phase31 bool) CoordinatorCapabilities {
	return CapabilitiesForLevel(CoordinatorLevelOf(coordinator, phase2, phase3, phase31))
}

// NormalizeCoordinatorFeatures replaces the four raw compatibility bits with
// the cumulative permissions of their single resolved level. Backend
// composition calls this once on the startup snapshot so service options,
// route registration, tools, jobs and feature boot data all read the same
// effective level, even when persisted compatibility bits are mixed.
func NormalizeCoordinatorFeatures(features *config.FeaturesConfig) CoordinatorCapabilities {
	if features == nil {
		return CapabilitiesForLevel(CoordinatorLevelDisabled)
	}
	capabilities := CoordinatorCapabilitiesFor(
		features.Coordinator,
		features.CoordinatorPhase2,
		features.CoordinatorPhase3,
		features.CoordinatorPhase31,
	)
	features.Coordinator = capabilities.Coordinator
	features.CoordinatorPhase2 = capabilities.Phase2
	features.CoordinatorPhase3 = capabilities.Phase3
	features.CoordinatorPhase31 = capabilities.Phase31
	return capabilities
}

// CoordinatorLevelState is the single coordinator-level view returned beside
// the compatibility flag states. Running is resolved from the startup
// snapshot; Requested is resolved separately from the persisted/environment
// state so the two snapshots are never mixed.
type CoordinatorLevelState struct {
	Running                CoordinatorLevel `json:"running"`
	Requested              CoordinatorLevel `json:"requested"`
	EnvLocked              bool             `json:"env_locked"`
	LockingEnvVars         []string         `json:"locking_env_vars,omitempty"`
	RequiresRestartToApply bool             `json:"requires_restart_to_apply"`
}

func coordinatorBitsFromStates(states []RuntimeFlagState) ([4]bool, bool, bool, []string) {
	byKey := make(map[string]RuntimeFlagState, len(coordinatorFlagKeys))
	for _, state := range states {
		byKey[state.Key] = state
	}
	var bits [4]bool
	locked := false
	var locking []string
	complete := true
	for i, key := range coordinatorFlagKeys {
		state, ok := byKey[key]
		if !ok {
			complete = false
			continue
		}
		bits[i] = state.EffectiveValue
		if state.EnvLocked {
			locked = true
			if state.EnvVar != "" {
				locking = append(locking, state.EnvVar)
			}
		}
	}
	return bits, complete, locked, sortUniqueStrings(locking)
}

func sortUniqueStrings(values []string) []string {
	if len(values) < 2 {
		return values
	}
	seen := make(map[string]struct{}, len(values))
	out := values[:0]
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
