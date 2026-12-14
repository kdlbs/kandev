package acp

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"golang.org/x/sync/semaphore"
)

// Regression coverage for issue #5597: agentctl heaps grew past 42 GiB because
// provider notifications were retained before tool-report preparation with only
// count limits. These tests drive the real SDK connection and the adapter
// hand-off with small byte budgets and a stalled consumer.

const (
	inboundMemorySessionID = "inbound-memory-session"
	inboundMemoryBudget    = int64(32 << 10)
	inboundMemoryPayload   = 16 << 10
	inboundMemoryTotal     = 256

	// inboundMemoryHeldLines covers bytes that are written but not yet bounded
	// by either byte budget: one notification waiting for SDK admission, one
	// held by the stalled worker, and one read into the SDK's bufio.Reader.
	// That buffer is filled from an unbuffered io.Pipe one write at a time, so
	// its read-ahead is one line, never the 1 MiB allocation.
	inboundMemoryHeldLines = 4
)

// inboundMemoryToolUpdateLine builds a session/update tool_call_update with an
// object rawOutput payload, the allocation shape that dominated the heap
// profile in issue #5597.
func inboundMemoryToolUpdateLine(seq, payloadBytes int) []byte {
	toolCallID := fmt.Sprintf("tool-%03d", seq)
	return []byte(fmt.Sprintf(
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":%q,"update":{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":"in_progress","rawOutput":{"stdout":%q}}}}`+"\n",
		inboundMemorySessionID,
		toolCallID,
		strings.Repeat("x", payloadBytes),
	))
}

// newInboundMemoryAdapter builds an adapter with small byte budgets and a
// one-slot update channel so an unread consumer stalls the update worker.
func newInboundMemoryAdapter(t *testing.T) *Adapter {
	t.Helper()

	a := newTestAdapter()
	a.mu.Lock()
	a.notifBytes = semaphore.NewWeighted(inboundMemoryBudget)
	a.notifBudgetBytes = inboundMemoryBudget
	a.updatesCh = make(chan AgentEvent, 1)
	a.mu.Unlock()
	return a
}

// enqueueTestUpdate posts a notification with no byte charge. Tests that
// exercise ordering rather than byte budgeting use it.
func enqueueTestUpdate(a *Adapter, n acp.SessionNotification) {
	a.enqueueACPUpdate(n, 0)
}

func drainAdapterUpdates(a *Adapter) {
	for {
		select {
		case <-a.Updates():
		default:
			return
		}
	}
}

// awaitCompletedWrites consumes completed peer writes until they cover want
// bytes. The writer reports every finished Write on the channel, so the test
// never polls shared state.
func awaitCompletedWrites(t *testing.T, written <-chan int, wrote int, want int) int {
	t.Helper()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for wrote < want {
		select {
		case n := <-written:
			wrote += n
		case <-timer.C:
			t.Fatalf("peer wrote %d bytes, want at least %d", wrote, want)
		}
	}
	return wrote
}

// drainCompletedWrites folds already-completed writes into wrote without
// blocking.
func drainCompletedWrites(written <-chan int, wrote int) int {
drain:
	for {
		select {
		case n := <-written:
			wrote += n
		default:
			break drain
		}
	}
	return wrote
}

// TestACPInboundMemoryBoundedWhileConsumerStalled fails before the byte bounds:
// the peer completes the whole burst while updatesCh has no reader. After the
// fix, peer writes block near the combined budget and draining delivers every
// update in order on a live session.
func TestACPInboundMemoryBoundedWhileConsumerStalled(t *testing.T) {
	lines := make([][]byte, inboundMemoryTotal)
	totalBytes := 0
	maxLineBytes := 0
	for i := range lines {
		lines[i] = inboundMemoryToolUpdateLine(i, inboundMemoryPayload)
		totalBytes += len(lines[i])
		maxLineBytes = max(maxLineBytes, len(lines[i]))
	}
	// Both pre-preparation queues use inboundMemoryBudget. A stalled consumer
	// leaves at most that budget charged in each, plus the unbudgeted lines
	// defined above.
	pauseBound := 2*inboundMemoryBudget + int64(inboundMemoryHeldLines*maxLineBytes)
	if int64(totalBytes) <= pauseBound {
		t.Fatalf("burst of %d bytes must exceed the pause bound %d", totalBytes, pauseBound)
	}

	clientToAgentReader, clientToAgentWriter := io.Pipe()
	agentToClientReader, agentToClientWriter := io.Pipe()
	a := newInboundMemoryAdapter(t)
	t.Cleanup(func() {
		_ = a.Close()
		_ = clientToAgentReader.Close()
		_ = clientToAgentWriter.Close()
		_ = agentToClientReader.Close()
		_ = agentToClientWriter.Close()
	})

	if err := a.Connect(clientToAgentWriter, agentToClientReader); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	// The agent peer answers the handshake and then stays idle; the burst is
	// written directly to the same pipe so the test can count encoded bytes.
	_ = acp.NewAgentSideConnection(burstAgent{}, agentToClientWriter, clientToAgentReader)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	drainAdapterUpdates(a)

	written := make(chan int, len(lines))
	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		for _, line := range lines {
			n, err := agentToClientWriter.Write(line)
			if err != nil {
				return
			}
			written <- n
		}
	}()

	wrote := awaitCompletedWrites(t, written, 0, int(inboundMemoryBudget))

	// The consumer is stalled, so the peer cannot finish the burst: the SDK
	// reader and the adapter hand-off both stop at their budget. This bounded
	// window proves absence of progress; the assertion below is an upper bound,
	// so slow scheduling can never turn it into a false failure.
	select {
	case <-writeDone:
		t.Fatalf("peer wrote all %d bytes while updatesCh had no reader", totalBytes)
	case <-time.After(100 * time.Millisecond):
	}
	wrote = drainCompletedWrites(written, wrote)
	if wrote > int(pauseBound) {
		t.Fatalf("peer wrote %d bytes while the consumer was stalled, want at most %d "+
			"(two %d-byte budgets + %d lines of %d bytes)",
			wrote, pauseBound, inboundMemoryBudget, inboundMemoryHeldLines, maxLineBytes)
	}
	if wrote >= totalBytes {
		t.Fatalf("peer wrote %d of %d bytes while the consumer was stalled", wrote, totalBytes)
	}

	delivered := make([]string, 0, inboundMemoryTotal)
	deadline := time.After(10 * time.Second)
	for len(delivered) < inboundMemoryTotal {
		select {
		case event := <-a.Updates():
			if event.Type == streams.EventTypeToolUpdate && strings.HasPrefix(event.ToolCallID, "tool-") {
				delivered = append(delivered, event.ToolCallID)
			}
		case <-deadline:
			t.Fatalf("delivered %d of %d updates after draining", len(delivered), inboundMemoryTotal)
		}
	}

	for i, toolCallID := range delivered {
		if want := fmt.Sprintf("tool-%03d", i); toolCallID != want {
			t.Fatalf("update %d delivered as %q, want %q", i, toolCallID, want)
		}
	}

	select {
	case <-writeDone:
	case <-time.After(10 * time.Second):
		t.Fatal("peer writes did not resume after the consumer drained")
	}

	// The session must still be connected: one more notification is accepted
	// and delivered.
	if _, err := agentToClientWriter.Write(inboundMemoryToolUpdateLine(999, 1024)); err != nil {
		t.Fatalf("write follow-up notification: %v", err)
	}
	select {
	case event := <-a.Updates():
		if event.ToolCallID != "tool-999" {
			t.Fatalf("follow-up event tool call = %q, want tool-999", event.ToolCallID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("session did not deliver a follow-up notification after the burst")
	}
}

// TestEnqueueACPUpdateReleasedOnClose proves Close returns while an enqueue is
// paused on the byte budget and releases both waits.
func TestEnqueueACPUpdateReleasedOnClose(t *testing.T) {
	a := newInboundMemoryAdapter(t)
	t.Cleanup(func() { _ = a.Close() })

	// Stall the update worker on its first send.
	a.updatesCh <- AgentEvent{Type: streams.EventTypeMessageChunk}

	// A message chunk always converts to an event, so the worker reaches the
	// stalled send and keeps the byte charge.
	stalling := acp.SessionNotification{
		SessionId: inboundMemorySessionID,
		Update: acp.SessionUpdate{
			AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{Content: acp.TextBlock("paused")},
		},
	}

	// The hook signals the exact moment admission waits for budget, so the test
	// never polls adapter state.
	paused := make(chan struct{})
	a.onNotificationBytePause = func() { close(paused) }

	// This call charges the whole budget and returns after queueing; the worker
	// holds the charge while it is stalled in sendUpdate.
	a.enqueueACPUpdate(stalling, int(inboundMemoryBudget))

	secondDone := make(chan struct{})
	go func() {
		defer close(secondDone)
		a.enqueueACPUpdate(stalling, int(inboundMemoryBudget))
	}()

	select {
	case <-paused:
	case <-time.After(5 * time.Second):
		t.Fatal("the second enqueue did not wait for the byte budget")
	}

	closeDone := make(chan struct{})
	go func() {
		defer close(closeDone)
		_ = a.Close()
	}()

	select {
	case <-closeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return while an enqueue was paused on the byte budget")
	}
	select {
	case <-secondDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the paused enqueue did not return after Close")
	}
}
