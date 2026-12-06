package dynamic

import (
	"maps"
	"slices"
	"strings"
	"time"
)

type usageReadback struct {
	until   time.Time
	current func(time.Time) time.Time
}

// recordUsageReadback runs under the engine's route-selection lock. Usage is
// scoped to the concrete profile because models can share a refusal circuit.
func (e *Engine) recordUsageReadback(candidate Candidate, now, until time.Time) {
	if e.usageReadbacks == nil {
		e.usageReadbacks = make(map[string]usageReadback)
	}
	maps.DeleteFunc(e.usageReadbacks, func(_ string, observed usageReadback) bool {
		return !observed.until.After(now)
	})
	key := ResourceKey(ScopeProfile, candidate.ID)
	e.usageReadbacks[key] = usageReadback{until: until, current: candidate.ProviderUsageUntil}
}

func (e *Engine) withUsageReadback(snapshots []CircuitSnapshot) []CircuitSnapshot {
	e.mu.Lock()
	readbacks := maps.Clone(e.usageReadbacks)
	now := e.now()
	e.mu.Unlock()
	if len(readbacks) == 0 {
		return snapshots
	}
	byKey := make(map[string]CircuitSnapshot, len(snapshots)+len(readbacks))
	for _, snapshot := range snapshots {
		byKey[snapshot.Key] = snapshot
	}
	for key, observed := range readbacks {
		if !observed.until.After(now) {
			continue
		}
		until := observed.current(now)
		if observed.until.Before(until) {
			until = observed.until
		}
		if snapshot, active := usageCircuit(key, now, until); active {
			if _, refusal := e.circuits.ActiveSuspension(key, now); !refusal {
				snapshot.Failures = byKey[key].Failures
				byKey[key] = snapshot
			}
		}
	}
	return slices.SortedFunc(maps.Values(byKey), func(a, b CircuitSnapshot) int {
		return strings.Compare(a.Key, b.Key)
	})
}
