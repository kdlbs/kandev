package backendapp

import (
	"context"
	"sync"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	agentusage "github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
	"go.uber.org/zap"
)

const (
	tierUsageRateWindow = 10 * time.Minute
	// tierUsageRefreshInterval is how often the background refresher reads
	// the shared subscription usage cache. The cache itself bounds provider
	// requests to one per credential per cache TTL.
	tierUsageRefreshInterval = time.Minute
	// tierUsageRequestRetention drops a profile from the refresh set once no
	// pace tier has asked for it for this long.
	tierUsageRequestRetention = 30 * time.Minute
	tierUsageReadTimeout      = 15 * time.Second
)

// tierUsageSource is the existing subscription usage read used by Office's
// utilization endpoint. A nil reading means the profile has no usage API.
type tierUsageSource interface {
	GetUsage(ctx context.Context, profileID string) (*agentusage.ProviderUsage, error)
}

// tierUsageSnapshot holds the last provider-usage reading per concrete profile
// for pace-ranked tiers. Lookup never performs I/O: it records the profile as
// requested and returns the last observation. A background refresher reads
// only requested profiles, so a profile that was never asked for is never
// polled, and an unobserved profile stays unknown (saved order).
type tierUsageSnapshot struct {
	mu        sync.RWMutex
	byProfile map[string]dynamic.CandidateUsage
	requested map[string]time.Time
	source    tierUsageSource
	now       func() time.Time
}

func newTierUsageSnapshot(source tierUsageSource) *tierUsageSnapshot {
	return &tierUsageSnapshot{
		byProfile: map[string]dynamic.CandidateUsage{},
		requested: map[string]time.Time{},
		source:    source,
		now:       time.Now,
	}
}

// Lookup is the resolver's read-only candidate usage hook.
func (s *tierUsageSnapshot) Lookup(profileID string) dynamic.CandidateUsage {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requested[profileID] = s.now()
	return s.byProfile[profileID]
}

// Run refreshes requested profiles until ctx ends.
func (s *tierUsageSnapshot) Run(ctx context.Context, log *zap.Logger) {
	ticker := time.NewTicker(tierUsageRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.refresh(ctx, log)
		}
	}
}

func (s *tierUsageSnapshot) requestedProfiles() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := s.now().Add(-tierUsageRequestRetention)
	ids := make([]string, 0, len(s.requested))
	for id, at := range s.requested {
		if at.Before(cutoff) {
			delete(s.requested, id)
			delete(s.byProfile, id)
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func (s *tierUsageSnapshot) refresh(ctx context.Context, log *zap.Logger) {
	for _, profileID := range s.requestedProfiles() {
		readCtx, cancel := context.WithTimeout(ctx, tierUsageReadTimeout)
		usage, err := s.source.GetUsage(readCtx, profileID)
		cancel()
		if err != nil && log != nil {
			log.Debug("tier usage read failed", zap.String("profile_id", profileID), zap.Error(err))
		}
		s.Observe(profileID, usage)
	}
}

// Observe records one reading. A missing, failed or stale reading forgets the
// profile's previous observation, so it ranks as unknown instead of old.
func (s *tierUsageSnapshot) Observe(profileID string, usage *agentusage.ProviderUsage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := candidateUsageFromProvider(profileID, usage)
	if !ok {
		delete(s.byProfile, profileID)
		return
	}
	if prior, exists := s.byProfile[profileID]; exists {
		current = withTierConsumptionRate(prior, current)
	}
	s.byProfile[profileID] = current
}

// candidateUsageFromProvider keeps the most constraining observed window. The
// account reference is the concrete profile: the shared usage cache does not
// expose a credential identity, so two profiles are never claimed to share one
// allowance.
func candidateUsageFromProvider(profileID string, usage *agentusage.ProviderUsage) (dynamic.CandidateUsage, bool) {
	if usage == nil || usage.Stale || usage.FetchedAt.IsZero() || usage.Provider == "" || profileID == "" {
		return dynamic.CandidateUsage{}, false
	}
	window, ok := constrainingWindow(usage.Windows, usage.FetchedAt)
	if !ok {
		return dynamic.CandidateUsage{}, false
	}
	remaining := 100 - window.UtilizationPct
	if remaining < 0 {
		remaining = 0
	}
	if remaining > 100 {
		remaining = 100
	}
	result := dynamic.CandidateUsage{
		Bucket: dynamic.UsageBucket{
			Provider: usage.Provider, AccountRef: profileID, Window: window.Label,
		},
		FetchedAt:    usage.FetchedAt,
		Known:        true,
		RemainingPct: remaining,
		Limited:      remaining <= 0,
	}
	if !window.ResetAtSynthetic && !window.ResetAt.IsZero() {
		result.ResetAt = window.ResetAt
		result.ResetAtKnown = true
	}
	return result, true
}

func constrainingWindow(windows []agentusage.UtilizationWindow, fetchedAt time.Time) (agentusage.UtilizationWindow, bool) {
	best := -1
	for index, window := range windows {
		ended := !window.ResetAtSynthetic && !window.ResetAt.IsZero() && !window.ResetAt.After(fetchedAt)
		if window.Label == "" || ended {
			continue
		}
		if best < 0 || window.UtilizationPct > windows[best].UtilizationPct ||
			(window.UtilizationPct == windows[best].UtilizationPct && window.Label < windows[best].Label) {
			best = index
		}
	}
	if best < 0 {
		return agentusage.UtilizationWindow{}, false
	}
	return windows[best], true
}

// withTierConsumptionRate derives a burn rate only from two comparable reads of
// the same provider/account/window with an unchanged proved reset. A reset,
// account change, non-increasing timestamp or unresolved window stays unknown.
func withTierConsumptionRate(prior, current dynamic.CandidateUsage) dynamic.CandidateUsage {
	if !prior.Known || !current.Known || prior.Bucket != current.Bucket {
		return current
	}
	if current.FetchedAt.Equal(prior.FetchedAt) {
		// The same cached reading observed twice keeps the earlier rate.
		current.ConsumptionRateKnown = prior.ConsumptionRateKnown
		current.ConsumptionPctPerHour = prior.ConsumptionPctPerHour
		return current
	}
	interval := current.FetchedAt.Sub(prior.FetchedAt)
	if interval <= 0 || interval > tierUsageRateWindow {
		return current
	}
	if prior.RemainingPct < current.RemainingPct {
		return current
	}
	// A rate needs two proved, unchanged resets. A missing reset on either
	// sample cannot establish that the two readings cover the same window.
	if !prior.ResetAtKnown || !current.ResetAtKnown || !prior.ResetAt.Equal(current.ResetAt) {
		return current
	}
	current.ConsumptionRateKnown = true
	current.ConsumptionPctPerHour = (prior.RemainingPct - current.RemainingPct) / interval.Hours()
	return current
}
