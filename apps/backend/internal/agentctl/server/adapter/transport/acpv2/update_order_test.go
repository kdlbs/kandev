package acpv2

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func TestUpdateSequencerWaitHandledTimeout(t *testing.T) {
	order := newUpdateSequencer()
	order.timeout = 25 * time.Millisecond
	order.noteRead()

	started := time.Now()
	require.ErrorIs(t, order.waitHandled(), errUpdateOrderTimeout)
	require.Less(t, time.Since(started), time.Second)
}

func TestUpdateSequencerWaitHandledUnblocksOnClose(t *testing.T) {
	order := newUpdateSequencer()
	order.noteRead()
	done := make(chan error, 1)
	go func() { done <- order.waitHandled() }()

	order.close()
	select {
	case err := <-done:
		require.ErrorIs(t, err, errUpdateOrderClosed)
	case <-time.After(time.Second):
		t.Fatal("waitHandled did not unblock on close")
	}
}

func TestUpdateSequencerWaitHandledResumesAfterNotification(t *testing.T) {
	order := newUpdateSequencer()
	order.noteRead()
	done := make(chan error, 1)
	go func() { done <- order.waitHandled() }()

	order.noteHandled()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("waitHandled did not resume after notification")
	}
}

func TestUpdateOrderingReaderRejectsOversizedLine(t *testing.T) {
	order := newUpdateSequencer()
	reader := newUpdateOrderingReader(strings.NewReader(strings.Repeat("x", 128)), order)
	ordered := reader.(*updateOrderingReader)
	ordered.maxLineBytes = 64

	_, err := io.ReadAll(reader)
	require.ErrorIs(t, err, errUpdateOrderLineSize)
}

func TestUpdateOrderingGateCountsOnlyDispatchableNotifications(t *testing.T) {
	order := newUpdateSequencer()
	reader := newUpdateOrderingReader(strings.NewReader(""), order).(*updateOrderingReader)

	assertForwarded := func(line string) {
		t.Helper()
		consumed, err := reader.gateLine([]byte(line))
		require.NoError(t, err)
		require.False(t, consumed)
	}
	assertForwarded(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":"invalid"}}`)
	require.EqualValues(t, 0, order.read, "a rejected notification must not create unmatched work")

	assertForwarded(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"state_update","state":"idle"}}}`)
	require.EqualValues(t, 1, order.read)

	assertForwarded(`{"jsonrpc":"2.0","id":null,"method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"state_update","state":"idle"}}}`)
	require.EqualValues(t, 2, order.read, "id:null notifications are dispatched by the SDK")
}

func TestWireRejectedUpdateDoesNotBlockLaterRequests(t *testing.T) {
	for _, tc := range []struct {
		name string
		bad  bool
		kind string
	}{
		{name: "permission control"},
		{name: "permission after rejected update", bad: true, kind: "permission"},
		{name: "form control"},
		{name: "form after rejected update", bad: true, kind: "form"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newWireFixture(t)
			fixture.initialize()
			fixture.newSession(fixtureSession)
			if tc.bad {
				fixture.send(map[string]any{
					"method": "session/update",
					"params": map[string]any{"sessionId": fixtureSession, "update": "invalid"},
				})
			}
			fixture.state("running", "")
			if tc.kind == "form" {
				fixture.send(elicitationFrame("wake-form", fixtureSession, "Choose?", choiceSchema()))
				require.NoError(t, fixture.peer.SetReadDeadline(time.Now().Add(time.Second)))
				reply := fixture.read("")
				require.JSONEq(t, `"wake-form"`, string(reply.ID))
				require.NotEmpty(t, reply.Result)
			} else {
				fixture.send(permissionFrame("wake-permission", fixtureSession, "Read", "tool-1"))
				require.NoError(t, fixture.peer.SetReadDeadline(time.Now().Add(time.Second)))
				reply := fixture.read("")
				require.JSONEq(t, `"wake-permission"`, string(reply.ID))
				require.NotEmpty(t, reply.Result)
			}

			// The same connection must keep accepting valid updates and later
			// requests after a rejected frame.
			fixture.state("requires_action", "")
			fixture.send(permissionFrame("later-permission", fixtureSession, "Read later", "tool-2"))
			require.NoError(t, fixture.peer.SetReadDeadline(time.Now().Add(time.Second)))
			reply := fixture.read("")
			require.JSONEq(t, `"later-permission"`, string(reply.ID))
			require.NotEmpty(t, reply.Result)
		})
	}
}

func TestWireUpdateOrderingCompletesBeforeRequestCallback(t *testing.T) {
	fixture := newWireFixture(t)
	handled := make(chan string, 1)
	fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
		select {
		case event := <-fixture.adapter.Updates():
			handled <- event.Type
		default:
			handled <- ""
		}
		return &types.PermissionResponse{OptionID: "allow"}, nil
	})
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.state("requires_action", "")
	fixture.send(map[string]any{"method": "session/update", "params": map[string]any{
		"sessionId": fixtureSession,
		"update": map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "ordered-tool",
			"title": "Read log", "status": "in_progress",
		},
	}})
	fixture.send(permissionFrame("ordered-permission", fixtureSession, "Read ordered", "ordered-tool"))
	require.NoError(t, fixture.peer.SetReadDeadline(time.Now().Add(time.Second)))
	reply := fixture.read("")
	require.JSONEq(t, `"ordered-permission"`, string(reply.ID))
	require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"allow"}}`, string(reply.Result))

	select {
	case eventType := <-handled:
		require.Equal(t, streams.EventTypeToolCall, eventType,
			"update projection must complete before the request callback runs")
	case <-time.After(time.Second):
		t.Fatal("permission callback did not run")
	}
}

func TestUpdateSequencerWaitHandledRejectsClosedConnections(t *testing.T) {
	order := newUpdateSequencer()
	order.close()
	require.ErrorIs(t, order.waitHandled(), errUpdateOrderClosed)
}

func TestWithDeliveryFenceOrdersPriorAndLaterEmits(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	var processed atomic.Int32
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		for event := range adapter.Updates() {
			if event.DeliveryFence != nil {
				event.DeliveryFence(nil)
				continue
			}
			processed.Add(1)
		}
	}()

	adapter.emit(streams.AgentEvent{Type: "first"})
	adapter.emit(streams.AgentEvent{Type: "second"})
	captureEntered := make(chan struct{})
	releaseCapture := make(chan struct{})
	var captured int32
	fenceDone := make(chan error, 1)
	go func() {
		fenceDone <- adapter.WithDeliveryFence(t.Context(), func() {
			close(captureEntered)
			<-releaseCapture
			captured = processed.Load()
		})
	}()
	select {
	case <-captureEntered:
	case <-time.After(time.Second):
		t.Fatal("delivery fence did not reach the update consumer")
	}
	emitDone := make(chan struct{})
	go func() {
		adapter.emit(streams.AgentEvent{Type: "third"})
		close(emitDone)
	}()
	select {
	case <-emitDone:
		t.Fatal("a later event overtook the active delivery fence")
	case <-time.After(25 * time.Millisecond):
	}
	close(releaseCapture)
	require.NoError(t, <-fenceDone)
	select {
	case <-emitDone:
	case <-time.After(time.Second):
		t.Fatal("later event did not emit after fence release")
	}
	require.EqualValues(t, 2, captured, "fence must snapshot exactly the preceding events")
	require.NoError(t, adapter.Close())
	<-consumerDone
}

func waitForBlockedEmitter(t *testing.T, adapter *Adapter) {
	t.Helper()
	require.Eventually(t, func() bool {
		if adapter.emitMu.TryLock() {
			adapter.emitMu.Unlock()
			return false
		}
		return true
	}, time.Second, time.Millisecond, "emitter did not block on a full update queue")
}

func TestWithDeliveryFenceBoundsBlockedAdmission(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	t.Cleanup(func() { require.NoError(t, adapter.Close()) })
	for range cap(adapter.updates) {
		adapter.emit(streams.AgentEvent{Type: "filler"})
	}
	emitDone := make(chan struct{})
	go func() {
		adapter.emit(streams.AgentEvent{Type: "backpressure"})
		close(emitDone)
	}()
	waitForBlockedEmitter(t, adapter)

	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	result := make(chan error, 1)
	var captured atomic.Int32
	go func() {
		result <- adapter.WithDeliveryFence(ctx, func() { captured.Add(1) })
	}()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(300 * time.Millisecond):
		t.Fatal("fence admission ignored the caller deadline while an emitter was blocked")
	}
	require.Zero(t, captured.Load())

	<-adapter.updates
	select {
	case <-emitDone:
	case <-time.After(time.Second):
		t.Fatal("blocked emitter did not resume after the queue drained")
	}
}

func TestWithDeliveryFenceCloseUnblocksBlockedAdmission(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	for range cap(adapter.updates) {
		adapter.emit(streams.AgentEvent{Type: "filler"})
	}
	emitDone := make(chan struct{})
	go func() {
		adapter.emit(streams.AgentEvent{Type: "backpressure"})
		close(emitDone)
	}()
	waitForBlockedEmitter(t, adapter)

	result := make(chan error, 1)
	go func() {
		result <- adapter.WithDeliveryFence(t.Context(), func() {})
	}()
	select {
	case err := <-result:
		t.Fatalf("fence returned before close: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	require.NoError(t, adapter.Close())
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("close did not release a fence waiting for admission")
	}
	select {
	case <-emitDone:
	case <-time.After(time.Second):
		t.Fatal("close did not release the blocked emitter")
	}
}

func TestWithDeliveryFenceSkipsLateCallbackAfterTimeout(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	t.Cleanup(func() { require.NoError(t, adapter.Close()) })
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	var captured atomic.Int32
	result := make(chan error, 1)
	go func() {
		result <- adapter.WithDeliveryFence(ctx, func() { captured.Add(1) })
	}()
	require.Eventually(t, func() bool { return len(adapter.updates) == 1 }, time.Second, time.Millisecond,
		"fence event was not queued")
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(time.Second):
		t.Fatal("fence did not time out")
	}

	fence := <-adapter.updates
	require.NotNil(t, fence.DeliveryFence)
	fence.DeliveryFence(nil)
	require.Zero(t, captured.Load(), "a late fence callback must not run capture after abandonment")

	adapter.emit(streams.AgentEvent{Type: "after-timeout"})
	event := <-adapter.updates
	require.Equal(t, "after-timeout", event.Type)
}

func TestWithDeliveryFenceBoundsWaitingForCapture(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	entered := make(chan struct{})
	release := make(chan struct{})
	callbackDone := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- adapter.WithDeliveryFence(ctx, func() {
			close(entered)
			<-release
		})
	}()
	fence := <-adapter.updates
	go func() {
		fence.DeliveryFence(nil)
		close(callbackDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("fence callback did not start")
	}
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(300 * time.Millisecond):
		t.Fatal("fence wait ignored the caller deadline while capture was blocked")
	}
	close(release)
	select {
	case <-callbackDone:
	case <-time.After(time.Second):
		t.Fatal("active callback did not finish after release")
	}
	require.NoError(t, adapter.Close())
}

func TestWithDeliveryFenceCloseUnblocksWaitingCallback(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	entered := make(chan struct{})
	release := make(chan struct{})
	callbackDone := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- adapter.WithDeliveryFence(t.Context(), func() {
			close(entered)
			<-release
		})
	}()
	fence := <-adapter.updates
	go func() {
		fence.DeliveryFence(nil)
		close(callbackDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("fence callback did not start")
	}
	require.NoError(t, adapter.Close())
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("close did not release a fence waiting for capture")
	}
	close(release)
	select {
	case <-callbackDone:
	case <-time.After(time.Second):
		t.Fatal("late callback did not finish")
	}
}

func TestWithDeliveryFencePropagatesConsumerRejection(t *testing.T) {
	adapter := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir()}, logger.Default())
	t.Cleanup(func() { require.NoError(t, adapter.Close()) })
	rejected := errors.New("delivery position cannot be certified")
	result := make(chan error, 1)
	var captured atomic.Int32
	go func() {
		result <- adapter.WithDeliveryFence(t.Context(), func() { captured.Add(1) })
	}()
	fence := <-adapter.updates
	require.NotNil(t, fence.DeliveryFence)
	fence.DeliveryFence(rejected)
	select {
	case err := <-result:
		require.ErrorIs(t, err, rejected)
	case <-time.After(time.Second):
		t.Fatal("fence consumer rejection did not reach the fence owner")
	}
	require.Zero(t, captured.Load(), "a rejected fence must not run capture")
}

// @covers AC-AGENTS-SESSION-AUTHENTICATION-001.5
func TestWireAuthStatusAdvisory(t *testing.T) {
	const advisory = `{"jsonrpc":"2.0","method":"auth/status_update","params":{"state":"unauthenticated"}}`
	const update = `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"state_update","state":"idle"}}}`
	var logs, replies bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError})))
	defer slog.SetDefault(old)
	order := newUpdateSequencer()
	frames := []string{strings.Replace(advisory, "auth/", "_auth/", 1), advisory, update, advisory}
	reader := newUpdateOrderingReader(strings.NewReader(strings.Join(frames, "\n")), order)
	var sessions []string
	client := wire.NewClientSideConnection(wire.ClientHandlers{
		SessionUpdate: func(_ context.Context, n wire.UpdateSessionNotification) error {
			sessions = append(sessions, string(n.SessionID))
			order.noteHandled()
			return nil
		},
	}, &replies, reader)
	select {
	case <-client.NotificationsDone():
	case <-time.After(5 * time.Second):
		t.Fatal("notification queue stalled")
	}
	require.Equal(t, []string{"s"}, sessions)
	require.Empty(t, replies.String())
	require.NotContains(t, logs.String(), "failed to handle notification")
}

func TestWireAuthStatusRequest(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.send(map[string]any{"method": "auth/status_update", "id": 1, "params": map[string]any{}})
	require.NoError(t, f.peer.SetReadDeadline(time.Now().Add(5*time.Second)))
	var response struct {
		ID    int `json:"id"`
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, f.decoder.Decode(&response))
	require.Equal(t, 1, response.ID)
	require.Equal(t, -32601, response.Error.Code)
}

func TestAuthStatusPreservesOtherFrames(t *testing.T) {
	const frames = `{"jsonrpc":"2.0","id":1,"method":"auth/status_update","params":{}}
{"jsonrpc":"2.0","method":"auth/status_updated"}
{"jsonrpc":"2.0","id":2,"error":{"code":-32000,"message":"unauthenticated"}}
{"jsonrpc":"2.0","method":"auth/status_update","result":null}
{"jsonrpc":"2.0","method":"auth/status_update"`
	got, err := io.ReadAll(newUpdateOrderingReader(strings.NewReader(frames), newUpdateSequencer()))
	require.NoError(t, err)
	require.Equal(t, frames, string(got))
}

// @covers AC-AGENTS-SESSION-AUTHENTICATION-001.5
func TestWireQuotaStatusAdvisory(t *testing.T) {
	const advisory = `{"jsonrpc":"2.0","method":"quota/status_update","params":{"pools":[{"poolId":"plan"}]}}`
	const update = `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"state_update","state":"idle"}}}`
	var logs, replies bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError})))
	defer slog.SetDefault(old)
	order := newUpdateSequencer()
	reader := newUpdateOrderingReader(strings.NewReader(strings.Join([]string{advisory, update, advisory}, "\n")), order)
	var sessions []string
	client := wire.NewClientSideConnection(wire.ClientHandlers{
		SessionUpdate: func(_ context.Context, n wire.UpdateSessionNotification) error {
			sessions = append(sessions, string(n.SessionID))
			order.noteHandled()
			return nil
		},
	}, &replies, reader)
	select {
	case <-client.NotificationsDone():
	case <-time.After(5 * time.Second):
		t.Fatal("notification queue stalled")
	}
	require.Equal(t, []string{"s"}, sessions)
	require.NoError(t, order.waitHandled())
	require.Empty(t, replies.String())
	require.NotContains(t, logs.String(), "failed to handle notification")
}

// @covers AC-AGENTS-SESSION-AUTHENTICATION-001.5
func TestQuotaStatusPreservesOtherFrames(t *testing.T) {
	const frames = `{"jsonrpc":"2.0","id":1,"method":"quota/status_update","params":{}}
{"jsonrpc":"2.0","id":null,"method":"quota/status_update","params":{}}
{"jsonrpc":"2.0","method":"quota/status_updated"}
{"jsonrpc":"1.0","method":"quota/status_update"}
{"jsonrpc":"2.0","method":"quota/status_update","result":null}
{"jsonrpc":"2.0","method":"quota/status_update","error":{"code":-32003,"message":"quota"}}
{"jsonrpc":"2.0","method":"quota/status_update"`
	got, err := io.ReadAll(newUpdateOrderingReader(strings.NewReader(frames), newUpdateSequencer()))
	require.NoError(t, err)
	require.Equal(t, frames, string(got))
}
