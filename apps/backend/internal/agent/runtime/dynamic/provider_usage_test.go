package dynamic

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/stretchr/testify/require"
)

func TestProviderUsageCircuitPreservesRefusal(t *testing.T) {
	now := time.Now()
	observedUntil := now.Add(time.Minute)
	registry := NewCircuitRegistry(WithCircuitClock(func() time.Time { return now }))
	engine := NewEngine(WithCircuitRegistry(registry))
	candidate := Candidate{
		ID: "primary", Enabled: true, BindingKey: "credential:primary",
		ProviderUsageUntil: func(time.Time) time.Time { return observedUntil },
	}
	refusalUntil := now.Add(2 * time.Minute)
	suspension, ok := engine.CandidateSuspension(candidate, now)
	require.True(t, ok)
	require.Equal(t, routingerr.CodeQuotaLimited, suspension.Code)
	require.Equal(t, observedUntil, suspension.Until)
	require.False(t, engine.candidateSelectable(candidate, "session", 1, "", "", false, now))
	snapshots := engine.CircuitSnapshots()
	require.Len(t, snapshots, 1)
	require.Equal(t, "profile:primary", snapshots[0].Key)
	require.Equal(t, routingerr.CodeQuotaLimited, snapshots[0].Code)
	require.Equal(t, observedUntil, snapshots[0].Until)
	require.Empty(t, registry.Snapshots())

	registry.Open(candidate.BindingKey, refusalUntil, routingerr.CodeRateLimited)
	observedUntil = time.Time{}
	require.False(t, engine.candidateSelectable(candidate, "session", 1, "", "", false, now))
	suspension, ok = engine.CandidateSuspension(candidate, now)
	require.True(t, ok)
	require.Equal(t, routingerr.CodeRateLimited, suspension.Code)
	snapshots = engine.CircuitSnapshots()
	require.Len(t, snapshots, 1)
	require.Equal(t, routingerr.CodeRateLimited, snapshots[0].Code)
}
