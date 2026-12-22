package models

import "time"

// DynamicAgentProfile stores the optimistic version for one dynamic profile's
// routing document. The parent agent_profiles row remains the profile's
// identity and display configuration.
type DynamicAgentProfile struct {
	ProfileID string `json:"profile_id"`
	Version   int64  `json:"version"`
	// MidTurnFailoverEnabled lets a task route driven by this profile try the
	// next candidate once after a classified provider-capacity failure that
	// happens after output or effects. Off by default.
	MidTurnFailoverEnabled bool `json:"midturn_failover_enabled"`
	// FailedRouteAutoRetryEnabled lets a task route driven by this profile
	// that a classified provider-capacity failure left in recovery retry
	// itself after its candidates' circuits recover. Off by default.
	// FailedRouteAutoRetryMax caps the automatic retries between successful
	// turns (1-3, default 1).
	FailedRouteAutoRetryEnabled bool `json:"failed_route_auto_retry_enabled"`
	FailedRouteAutoRetryMax     int  `json:"failed_route_auto_retry_max"`
	// TiersActivation records whether saved tier selection data may execute:
	// active, dormant (saved while the retired tiers toggle was off), unknown
	// (prior state could not be determined and requires review) or legacy (no
	// tier metadata).
	TiersActivation string    `json:"tiers_activation"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Bounds of DynamicAgentProfile.FailedRouteAutoRetryMax, the number of
// automatic retries of a failed dynamic route between successful turns.
const (
	DefaultFailedRouteAutoRetryMax = 1
	MinFailedRouteAutoRetryMax     = 1
	MaxFailedRouteAutoRetryMax     = 3
)

// ValidFailedRouteAutoRetryMax reports whether limit is an accepted
// automatic failed-route retry limit.
func ValidFailedRouteAutoRetryMax(limit int) bool {
	return limit >= MinFailedRouteAutoRetryMax && limit <= MaxFailedRouteAutoRetryMax
}

// FailedRouteAutoRetryLimit returns the profile's automatic failed-route
// retry limit when the opt-in is enabled, or zero when it is off. A stored
// value outside the accepted range falls back to the default.
func (p *DynamicAgentProfile) FailedRouteAutoRetryLimit() int {
	if p == nil || !p.FailedRouteAutoRetryEnabled {
		return 0
	}
	if !ValidFailedRouteAutoRetryMax(p.FailedRouteAutoRetryMax) {
		return DefaultFailedRouteAutoRetryMax
	}
	return p.FailedRouteAutoRetryMax
}

const (
	TiersActivationActive  = "active"
	TiersActivationDormant = "dormant"
	TiersActivationUnknown = "unknown"
	TiersActivationLegacy  = "legacy"
)

// NormalizeTiersActivation maps an empty persisted value to legacy or unknown.
func NormalizeTiersActivation(activation string, hasTierMetadata bool) string {
	switch activation {
	case TiersActivationActive, TiersActivationDormant, TiersActivationUnknown, TiersActivationLegacy:
		return activation
	default:
		if hasTierMetadata {
			return TiersActivationUnknown
		}
		return TiersActivationLegacy
	}
}

// DynamicAgentRoute is one ordered concrete candidate in a dynamic profile.
// RulesJSON is normalized by the dynamic-profile controller before persistence.
type DynamicAgentRoute struct {
	DynamicProfileID   string `json:"dynamic_profile_id"`
	Position           int    `json:"position"`
	ExecutionProfileID string `json:"execution_profile_id"`
	Enabled            bool   `json:"enabled"`
	RulesJSON          string `json:"rules_json"`
}

// DynamicProfileReference describes a live dynamic profile that still points
// at a concrete profile. Soft-deleted parents are excluded: their routes can
// never run, so they must not keep the candidate profile in use.
type DynamicProfileReference struct {
	ProfileID string `json:"profile_id"`
	Name      string `json:"name"`
}
