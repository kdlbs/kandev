package dynamic

import (
	"time"
)

const tierModeRoundRobin = "round_robin"

type rankedTierRow struct {
	candidate Candidate
	entry     tierRankEntry
}

// tierRankEntry is one candidate's ranking facts inside its tier. It is
// internal: only the selection log projects a bounded subset of it.
type tierRankEntry struct {
	CandidateID           string
	Tier                  int
	Mode                  string
	Eligible              bool
	Reason                string
	UsageKnown            bool
	RemainingPct          *float64
	ConsumptionRateKnown  bool
	ConsumptionPctPerHour *float64
	// resetAt is the proved reset behind the remaining reading.
	resetAt      time.Time
	resetAtKnown bool
}

// tierEligibilityReason is pure: disabled, health and chain exclusions are
// decided before any ranking. It never probes a provider.
func tierEligibilityReason(candidate Candidate, excluded map[string]bool, preferred string, unavailable map[string]string) string {
	switch {
	case !candidate.Enabled:
		return "disabled"
	case excluded[candidate.ID] && candidate.ID != preferred:
		return "tried"
	case preferred != "" && candidate.ID != preferred:
		return "not_requested"
	default:
		return unavailable[candidate.ID]
	}
}

func tierHasEligibleRows(tier orderedTier, excluded map[string]bool, preferred string, unavailable map[string]string) bool {
	for _, candidate := range tier.rows {
		if tierEligibilityReason(candidate, excluded, preferred, unavailable) == "" {
			return true
		}
	}
	return false
}

func rankTierRows(tier orderedTier, number int, excluded map[string]bool, preferred string, unavailable map[string]string, history map[string]int64, now time.Time) []rankedTierRow {
	rows := make([]rankedTierRow, 0, len(tier.rows))
	for _, candidate := range tier.rows {
		reason := tierEligibilityReason(candidate, excluded, preferred, unavailable)
		rows = append(rows, rankedTierRow{candidate: candidate, entry: tierRankEntry{
			CandidateID: candidate.ID, Tier: number, Mode: tier.mode, Eligible: reason == "", Reason: reason,
		}})
	}
	applyTierUsage(rows, now)
	if tier.mode == tierModeRoundRobin {
		rows = rotateRoundRobinRows(rows, history)
	}
	return rankUsageRows(rows, tier.mode, now)
}

// selectionAvailability is an observation, including whether an expired circuit
// can be probed. Only candidateSelectable may actually acquire that probe.
func (r *CircuitRegistry) selectionAvailability(candidate Candidate, now time.Time) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.circuits[accountBlockKey(candidate.ID)].held() {
		return "account_blocked"
	}
	keys := append([]string{candidate.BindingKey}, keywordCircuitKeys(candidate)...)
	if candidate.KeywordContextEnabled && candidate.KeywordAccountID != "" {
		keys = append(keys, keywordAccountCircuitKey(candidate.KeywordAccountID))
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		entry := r.circuits[key]
		if entry.state == CircuitClosed {
			continue
		}
		// Match IsOpen before observing whether an exclusive probe is available.
		if entry.state != CircuitHalfOpen && !entry.held() && (entry.state != CircuitOpen || entry.until.IsZero()) {
			continue
		}
		if entry.held() || now.Before(entry.until) {
			return "circuit_open"
		}
		if now.Before(entry.probeUntil) {
			return "circuit_probing"
		}
	}
	return ""
}

func (e *Engine) tierAvailability(tiers []orderedTier, now time.Time) map[string]string {
	result := make(map[string]string)
	for _, tier := range tiers {
		for _, candidate := range tier.rows {
			if tier.mode == tierModePace && normalizedCandidateUsage(candidate.Usage, now).Limited {
				result[candidate.ID] = "usage_limited"
				continue
			}
			result[candidate.ID] = e.circuits.selectionAvailability(candidate, now)
		}
	}
	return result
}
