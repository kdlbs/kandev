package dynamic

import (
	"math"
	"sort"
	"time"
)

// tierModePace ranks a tier by observed provider usage. Candidates without a
// usage observation stay unknown and keep their saved order.
const tierModePace = "pace"

// UsageBucket contains existing, proved provider/account/window references.
// Empty Model identifies a shared account window, not a per-model allowance.
type UsageBucket struct{ Provider, OrganizationRef, AccountRef, Window, Model string }

// CandidateUsage is an internal observation projection. Profile IDs, circuit
// fingerprints and host cache keys cannot establish its account identity.
type CandidateUsage struct {
	Bucket                UsageBucket
	FetchedAt             time.Time
	Limited               bool
	Known                 bool
	RemainingPct          float64
	ConsumptionRateKnown  bool
	ConsumptionPctPerHour float64
	// ResetAt is the proved provider reset of the same window the remaining
	// reading came from. It never implies a window start or span.
	ResetAt      time.Time
	ResetAtKnown bool
}

func finiteUsageValue(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

// maxTierUsageAge bounds how old a usage reading may be and still rank a
// candidate. The shared subscription usage cache serves a reading for up to
// five minutes, and the refresher reads it every minute, so ten minutes keeps a
// steadily refreshed reading known while an abandoned one becomes unknown.
const maxTierUsageAge = 10 * time.Minute

func usageReadingExpired(value CandidateUsage, now time.Time) bool {
	if value.Bucket.Provider == "" || value.Bucket.AccountRef == "" || value.Bucket.Window == "" {
		return true
	}
	if value.FetchedAt.IsZero() || value.FetchedAt.After(now) || now.Sub(value.FetchedAt) > maxTierUsageAge {
		return true
	}
	// Once a proved reset deadline has passed, the allowance window has ended;
	// treat the reading as unknown (including clearing Limited) so an exhausted
	// candidate is not held out until the next refresh or age-out.
	return value.ResetAtKnown && !value.ResetAt.IsZero() && !value.ResetAt.After(now)
}

func normalizedCandidateUsage(value CandidateUsage, now time.Time) CandidateUsage {
	if usageReadingExpired(value, now) {
		return CandidateUsage{}
	}
	value.Known = value.Known && finiteUsageValue(value.RemainingPct) && value.RemainingPct <= 100
	value.ConsumptionRateKnown = value.Known && value.ConsumptionRateKnown && finiteUsageValue(value.ConsumptionPctPerHour)
	value.ResetAtKnown = value.Known && value.ResetAtKnown && !value.ResetAt.IsZero() && value.ResetAt.After(now)
	return value
}

func sharedUsage(left, right CandidateUsage) CandidateUsage {
	left.Known = left.Known && right.Known && left.RemainingPct == right.RemainingPct
	left.ConsumptionRateKnown = left.Known && left.ConsumptionRateKnown && right.ConsumptionRateKnown && left.ConsumptionPctPerHour == right.ConsumptionPctPerHour
	// Two projections of one bucket that disagree about the reset cannot claim
	// either deadline, but the readings they agree on stay usable.
	left.ResetAtKnown = left.Known && left.ResetAtKnown && right.ResetAtKnown && left.ResetAt.Equal(right.ResetAt)
	return left
}

// A shared bucket is one observation. Conflicting projections become unknown
// rather than giving one of its profiles an artificial ranking advantage.
func applyTierUsage(rows []rankedTierRow, now time.Time) {
	groups := make(map[UsageBucket]CandidateUsage)
	for index := range rows {
		value := normalizedCandidateUsage(rows[index].candidate.Usage, now)
		if prior, exists := groups[value.Bucket]; exists {
			value = sharedUsage(prior, value)
		}
		groups[value.Bucket] = value
	}
	for index := range rows {
		value := groups[normalizedCandidateUsage(rows[index].candidate.Usage, now).Bucket]
		entry := &rows[index].entry
		entry.UsageKnown, entry.ConsumptionRateKnown = value.Known, value.ConsumptionRateKnown
		if value.Known {
			remaining := value.RemainingPct
			entry.RemainingPct = &remaining
		}
		if value.ConsumptionRateKnown {
			rate := value.ConsumptionPctPerHour
			entry.ConsumptionPctPerHour = &rate
		}
		if value.ResetAtKnown {
			entry.resetAt, entry.resetAtKnown = value.ResetAt, true
		}
	}
}

const (
	usageGroupAvailable = iota
	usageGroupUnknown
	usageGroupExhausted
)

// usageGroupOf separates capacity that is known to remain from capacity that is
// merely unmeasured and from a measured allowance that is already used up. An
// unknown reading is not worse than an exhausted one: the unknown candidate may
// still have room, while the exhausted candidate is known not to.
func usageGroupOf(entry tierRankEntry) int {
	if !entry.UsageKnown || entry.RemainingPct == nil {
		return usageGroupUnknown
	}
	if *entry.RemainingPct <= 0 {
		return usageGroupExhausted
	}
	return usageGroupAvailable
}

// hasComparablePace reports whether entry has a positive measured burn rate
// and a proved future reset so its runway ratio is well-defined.
func hasComparablePace(entry tierRankEntry, now time.Time) bool {
	return entry.UsageKnown && entry.RemainingPct != nil &&
		entry.ConsumptionRateKnown && entry.ConsumptionPctPerHour != nil &&
		*entry.ConsumptionPctPerHour > 0 &&
		entry.resetAtKnown && entry.resetAt.After(now)
}

// usageScore computes the pace runway ratio (remaining / expected burn until
// reset) when a comparable rate and proved reset exist, or falls back to
// remaining percentage otherwise. Callers must not compare ratios against raw
// percentages across different candidates.
func usageScore(entry tierRankEntry, now time.Time) float64 {
	remaining := *entry.RemainingPct
	if !hasComparablePace(entry, now) {
		return remaining
	}
	burn := *entry.ConsumptionPctPerHour * entry.resetAt.Sub(now).Hours()
	if burn <= 0 {
		return remaining
	}
	return remaining / burn
}

// tierHasComparablePace reports whether every available candidate in rows has a
// comparable pace ratio so ratios are never compared against raw percentages.
func tierHasComparablePace(rows []rankedTierRow, now time.Time) bool {
	available := 0
	for _, row := range rows {
		if !row.entry.Eligible || usageGroupOf(row.entry) != usageGroupAvailable {
			continue
		}
		available++
		if !hasComparablePace(row.entry, now) {
			return false
		}
	}
	return available > 0
}

func usageRowLess(left, right tierRankEntry, usePace bool, now time.Time) bool {
	if left.Eligible != right.Eligible {
		return left.Eligible
	}
	if !left.Eligible {
		return false
	}
	leftGroup, rightGroup := usageGroupOf(left), usageGroupOf(right)
	if leftGroup != rightGroup {
		return leftGroup < rightGroup
	}
	if leftGroup != usageGroupAvailable {
		return false
	}
	if usePace {
		leftScore, rightScore := usageScore(left, now), usageScore(right, now)
		if leftScore != rightScore {
			return leftScore > rightScore
		}
		return false
	}
	if *left.RemainingPct != *right.RemainingPct {
		return *left.RemainingPct > *right.RemainingPct
	}
	return false
}

func rankUsageRows(rows []rankedTierRow, mode string, now time.Time) []rankedTierRow {
	if mode != tierModePace {
		return rows
	}
	usePace := tierHasComparablePace(rows, now)
	sort.SliceStable(rows, func(i, j int) bool {
		return usageRowLess(rows[i].entry, rows[j].entry, usePace, now)
	})
	return rows
}
