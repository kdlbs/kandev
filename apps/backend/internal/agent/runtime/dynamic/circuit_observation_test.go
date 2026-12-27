package dynamic

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloseTimedCircuitRequiresObservation(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	registry := NewCircuitRegistry(WithCircuitClock(func() time.Time { return now }))
	until := now.Add(time.Hour)

	registry.Open("credential:one", until, routingerr.CodeQuotaLimited)
	first, ok := registry.ActiveSuspension("credential:one", now)
	require.True(t, ok)
	registry.Open("credential:one", until, routingerr.CodeQuotaLimited)
	second, ok := registry.ActiveSuspension("credential:one", now)
	require.True(t, ok)
	require.NotEqual(t, first.Observation, second.Observation, "two openings at one clock value differ")

	assert.False(t, registry.CloseTimed("credential:one", first.Observation), "a stale proof must not close")
	assert.True(t, registry.IsOpen("credential:one", now))
	assert.True(t, registry.CloseTimed("credential:one", second.Observation))
	assert.False(t, registry.IsOpen("credential:one", now))
	assert.False(t, registry.CloseTimed("credential:one", second.Observation))
}

func TestCloseTimedCircuitLeavesHoldAndLiveProbe(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	clock := now
	registry := NewCircuitRegistry(WithCircuitClock(func() time.Time { return clock }))
	_, err := registry.Hold("account_block:one", routingerr.CodeAccountBlocked)
	require.NoError(t, err)
	held, ok := registry.ActiveSuspension("account_block:one", now)
	require.True(t, ok)
	assert.False(t, registry.CloseTimed("account_block:one", held.Observation))

	registry.Open("credential:two", now.Add(time.Minute), routingerr.CodeQuotaLimited)
	open, ok := registry.ActiveSuspension("credential:two", now)
	require.True(t, ok)
	clock = now.Add(2 * time.Minute)
	_, acquired := registry.AcquireProbe("credential:two", time.Minute)
	require.True(t, acquired)
	assert.False(t, registry.CloseTimed("credential:two", open.Observation), "a live probe settles itself")
}

func TestCloseTimedCircuitAfterFailedProbeRequiresNewObservation(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	clock := now
	registry := NewCircuitRegistry(WithCircuitClock(func() time.Time { return clock }))
	registry.Open("credential:probe", now.Add(time.Minute), routingerr.CodeQuotaLimited)
	first, ok := registry.ActiveSuspension("credential:probe", now)
	require.True(t, ok)
	clock = now.Add(2 * time.Minute)
	lease, ok := registry.AcquireProbe("credential:probe", time.Minute)
	require.True(t, ok)
	registry.ReleaseProbe(lease, false, time.Minute)

	assert.False(t, registry.CloseTimed("credential:probe", first.Observation))
	assert.True(t, registry.IsOpen("credential:probe", clock))
}
