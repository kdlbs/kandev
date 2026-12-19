package process

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

type blockedFenceAdapter struct {
	*stubAdapter
	entered chan struct{}
	once    sync.Once
}

func newBlockedFenceAdapter() *blockedFenceAdapter {
	return &blockedFenceAdapter{stubAdapter: newStubAdapter(), entered: make(chan struct{})}
}

func (a *blockedFenceAdapter) WithDeliveryFence(ctx context.Context, _ func()) error {
	a.once.Do(func() { close(a.entered) })
	<-ctx.Done()
	return ctx.Err()
}

type lateCaptureFenceAdapter struct {
	*stubAdapter
	returned chan struct{}
}

func newLateCaptureFenceAdapter() *lateCaptureFenceAdapter {
	return &lateCaptureFenceAdapter{stubAdapter: newStubAdapter(), returned: make(chan struct{})}
}

func (a *lateCaptureFenceAdapter) WithDeliveryFence(ctx context.Context, capture func()) error {
	<-ctx.Done()
	go func() {
		capture()
		close(a.returned)
	}()
	return ctx.Err()
}

type synchronousFenceAdapter struct {
	*stubAdapter
}

func (a *synchronousFenceAdapter) WithDeliveryFence(ctx context.Context, capture func()) error {
	done := make(chan struct{})
	go func() {
		capture()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestDeliveryOriginReadsCommittedHighWaterThroughFence(t *testing.T) {
	manager := newAllToolManager(t, 1024*1024)
	forwardAllToolUpdates(manager,
		adapter.AgentEvent{Type: streams.EventTypeMessageChunk, Text: "first"},
		adapter.AgentEvent{Type: streams.EventTypeMessageChunk, Text: "second"},
	)
	manager.adapter = &synchronousFenceAdapter{stubAdapter: newStubAdapter()}
	streamID, sequence, ok := manager.DeliveryOrigin(t.Context())
	require.True(t, ok)
	require.Equal(t, "stream", streamID)
	require.EqualValues(t, 2, sequence)
}

func TestDeliveryOriginFailsClosedWhenFenceAdmissionTimesOut(t *testing.T) {
	manager := newAllToolManager(t, 1024*1024)
	forwardAllToolUpdates(manager,
		adapter.AgentEvent{Type: streams.EventTypeMessageChunk, Text: "first"},
	)
	blocked := newBlockedFenceAdapter()
	manager.adapter = blocked
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	started := time.Now()
	streamID, sequence, ok := manager.DeliveryOrigin(ctx)
	require.False(t, ok)
	require.Empty(t, streamID)
	require.Zero(t, sequence)
	require.Less(t, time.Since(started), 300*time.Millisecond,
		"fence admission must honor the caller deadline")
	select {
	case <-blocked.entered:
	case <-time.After(time.Second):
		t.Fatal("manager did not attempt the delivery fence")
	}
}

func TestDeliveryOriginCommittedHonorsCancelledContext(t *testing.T) {
	manager := newAllToolManager(t, 1024*1024)
	forwardAllToolUpdates(manager,
		adapter.AgentEvent{Type: streams.EventTypeMessageChunk, Text: "first"},
		adapter.AgentEvent{Type: streams.EventTypeMessageChunk, Text: "second"},
	)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	streamID, sequence, ok := manager.deliveryOriginCommitted(cancelled)
	require.False(t, ok)
	require.Empty(t, streamID)
	require.Zero(t, sequence)

	streamID, sequence, ok = manager.deliveryOriginCommitted(t.Context())
	require.True(t, ok)
	require.Equal(t, "stream", streamID)
	require.EqualValues(t, 2, sequence)
}

func TestDeliveryOriginLateCaptureAfterTimeoutReturns(t *testing.T) {
	manager := newAllToolManager(t, 1024*1024)
	forwardAllToolUpdates(manager,
		adapter.AgentEvent{Type: streams.EventTypeMessageChunk, Text: "first"},
	)
	late := newLateCaptureFenceAdapter()
	manager.adapter = late
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	streamID, sequence, ok := manager.DeliveryOrigin(ctx)
	require.False(t, ok)
	require.Empty(t, streamID)
	require.Zero(t, sequence)
	select {
	case <-late.returned:
	case <-time.After(time.Second):
		t.Fatal("late fence callback blocked after the caller timed out")
	}
}

func TestDrainDeliveryUpdatesInvokesFenceCallbackWithoutPersisting(t *testing.T) {
	manager := newAllToolManager(t, 1024*1024)
	updates := make(chan adapter.AgentEvent, 1)
	called := false
	updates <- adapter.AgentEvent{DeliveryFence: func() { called = true }}
	close(updates)
	manager.drainDeliveryUpdates(updates)
	require.True(t, called)
	stream, err := manager.deliveryJournal.GetStream(t.Context(), "stream")
	require.ErrorIs(t, err, journal.ErrStreamNotFound)
	require.Zero(t, stream.HighWater)
}
