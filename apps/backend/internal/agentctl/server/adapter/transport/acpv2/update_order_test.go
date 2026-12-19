package acpv2

import (
	"context"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

	require.NoError(t, reader.gateLine([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":"invalid"}}`)))
	require.EqualValues(t, 0, order.read, "a rejected notification must not create unmatched work")

	require.NoError(t, reader.gateLine([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"state_update","state":"idle"}}}`)))
	require.EqualValues(t, 1, order.read)

	require.NoError(t, reader.gateLine([]byte(`{"jsonrpc":"2.0","id":null,"method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"state_update","state":"idle"}}}`)))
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
				event.DeliveryFence()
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
