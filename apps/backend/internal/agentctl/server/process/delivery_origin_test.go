package process

import (
	"context"
	"strings"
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

// forwardingFenceAdapter queues a delivery fence on the adapter update stream
// and reports the forwarding consumer's verdict to the fence owner.
type forwardingFenceAdapter struct {
	*stubAdapter
}

func (a *forwardingFenceAdapter) WithDeliveryFence(ctx context.Context, capture func()) error {
	done := make(chan error, 1)
	fence := adapter.AgentEvent{DeliveryFence: func(certifyErr error) {
		if certifyErr != nil {
			done <- certifyErr
			return
		}
		capture()
		done <- nil
	}}
	select {
	case a.updatesCh <- fence:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-done:
		return err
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
	updates <- adapter.AgentEvent{DeliveryFence: func(err error) { called = err == nil }}
	close(updates)
	manager.drainDeliveryUpdates(updates, nil)
	require.True(t, called)
	stream, err := manager.deliveryJournal.GetStream(t.Context(), "stream")
	require.ErrorIs(t, err, journal.ErrStreamNotFound)
	require.Zero(t, stream.HighWater)
}

func TestDeliveryOriginFailsClosedDuringDeliveryFailureDrain(t *testing.T) {
	manager := newAllToolManager(t, 1024)
	seedDispatchingSubmission(t, manager.deliveryJournal, "submission-1")
	manager.TrackDeliverySubmission("submission-1", 1)
	manager.deliveryFailureDrain = 5 * time.Second
	updates := make(chan adapter.AgentEvent, 8)
	adpt := &forwardingFenceAdapter{stubAdapter: &stubAdapter{updatesCh: updates}}
	manager.adapter = adpt
	done := make(chan struct{})
	manager.wg.Add(1)
	go func() {
		defer close(done)
		manager.forwardUpdates(adpt, make(chan struct{}))
	}()

	updates <- adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "committed before failure"}
	require.Eventually(t, func() bool {
		stream, err := manager.deliveryJournal.GetStream(t.Context(), "stream")
		return err == nil && stream.HighWater == 1
	}, 2*time.Second, 10*time.Millisecond)
	updates <- adapter.AgentEvent{
		Type: adapter.EventTypeMessageChunk, PromptGeneration: 1, Text: strings.Repeat("x", 4096),
	}
	waitForDeliveryFailure(t, manager)

	started := time.Now()
	streamID, sequence, ok := manager.DeliveryOrigin(t.Context())
	require.False(t, ok, "a fence during the failure drain must fail closed")
	require.Empty(t, streamID)
	require.Zero(t, sequence)
	require.Less(t, time.Since(started), time.Second, "the failure drain must reject the fence promptly")

	close(updates)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("forwarding did not finish after closing updates")
	}
}

func TestDeliveryOriginFailsClosedAfterDeliveryFailureDrainTimeout(t *testing.T) {
	manager := newAllToolManager(t, 1024)
	seedDispatchingSubmission(t, manager.deliveryJournal, "submission-1")
	manager.TrackDeliverySubmission("submission-1", 1)
	manager.deliveryFailureDrain = 30 * time.Millisecond
	updates := make(chan adapter.AgentEvent, 8)
	adpt := &forwardingFenceAdapter{stubAdapter: &stubAdapter{updatesCh: updates}}
	manager.adapter = adpt
	done := make(chan struct{})
	manager.wg.Add(1)
	go func() {
		defer close(done)
		manager.forwardUpdates(adpt, make(chan struct{}))
	}()

	updates <- adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "committed before failure"}
	require.Eventually(t, func() bool {
		stream, err := manager.deliveryJournal.GetStream(t.Context(), "stream")
		return err == nil && stream.HighWater == 1
	}, 2*time.Second, 10*time.Millisecond)
	updates <- adapter.AgentEvent{
		Type: adapter.EventTypeMessageChunk, PromptGeneration: 1, Text: strings.Repeat("x", 4096),
	}
	waitForDeliveryFailure(t, manager)
	time.Sleep(80 * time.Millisecond)

	streamID, sequence, ok := manager.deliveryOriginCommitted(t.Context())
	require.True(t, ok, "the journal still holds the earlier committed origin")
	require.Equal(t, "stream", streamID)
	require.EqualValues(t, 1, sequence)

	streamID, sequence, ok = manager.DeliveryOrigin(t.Context())
	require.False(t, ok, "a fence after a failed write must not certify older committed output")
	require.Empty(t, streamID)
	require.Zero(t, sequence)
	require.NotNil(t, manager.DeliveryHealth().Failure)

	manager.TrackDeliverySubmission("submission-2", 2)
	seedDispatchingSubmission(t, manager.deliveryJournal, "submission-2")
	updates <- adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, PromptGeneration: 2, Text: "successor"}
	updates <- adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 2}
	require.Eventually(t, func() bool {
		stream, err := manager.deliveryJournal.GetStream(t.Context(), "stream")
		return err == nil && stream.HighWater >= 3
	}, 2*time.Second, 10*time.Millisecond)
	_, _, ok = manager.DeliveryOrigin(t.Context())
	require.False(t, ok, "a later committed successor cannot certify updates dropped after the failure")

	close(updates)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("forwarding did not finish after closing updates")
	}
}

func TestDeliveryOriginFailsClosedForSuccessorTerminalDuringFailureDrain(t *testing.T) {
	manager := newAllToolManager(t, 1024)
	seedDispatchingSubmission(t, manager.deliveryJournal, "submission-1")
	manager.TrackDeliverySubmission("submission-1", 1)
	manager.deliveryFailureDrain = 5 * time.Second
	updates := make(chan adapter.AgentEvent)
	adpt := &forwardingFenceAdapter{stubAdapter: &stubAdapter{updatesCh: updates}}
	manager.adapter = adpt
	done := make(chan struct{})
	manager.wg.Add(1)
	go func() {
		defer close(done)
		manager.forwardUpdates(adpt, make(chan struct{}))
	}()

	updates <- adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "committed before failure"}
	require.Eventually(t, func() bool {
		stream, err := manager.deliveryJournal.GetStream(t.Context(), "stream")
		return err == nil && stream.HighWater == 1
	}, 2*time.Second, 10*time.Millisecond)
	updates <- adapter.AgentEvent{
		Type: adapter.EventTypeMessageChunk, PromptGeneration: 1, Text: strings.Repeat("x", 4096),
	}
	waitForDeliveryFailure(t, manager)

	seedDispatchingSubmission(t, manager.deliveryJournal, "submission-2")
	manager.TrackDeliverySubmission("submission-2", 2)
	updates <- adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 2}
	require.Eventually(t, func() bool {
		stream, err := manager.deliveryJournal.GetStream(t.Context(), "stream")
		return err == nil && stream.HighWater == 2
	}, 2*time.Second, 10*time.Millisecond)

	_, _, ok := manager.DeliveryOrigin(t.Context())
	require.False(t, ok, "a successor terminal cannot certify the failed submission's missing updates")

	close(updates)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("forwarding did not finish after closing updates")
	}
}

func TestDeliveryOriginCertifiesCommittedFenceThroughForwardingConsumer(t *testing.T) {
	manager := newAllToolManager(t, 1024*1024)
	updates := make(chan adapter.AgentEvent, 8)
	adpt := &forwardingFenceAdapter{stubAdapter: &stubAdapter{updatesCh: updates}}
	manager.adapter = adpt
	done := make(chan struct{})
	manager.wg.Add(1)
	go func() {
		defer close(done)
		manager.forwardUpdates(adpt, make(chan struct{}))
	}()

	updates <- adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "committed"}
	streamID, sequence, ok := manager.DeliveryOrigin(t.Context())
	require.True(t, ok)
	require.Equal(t, "stream", streamID)
	require.EqualValues(t, 1, sequence)

	close(updates)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("forwarding did not finish after closing updates")
	}
}
