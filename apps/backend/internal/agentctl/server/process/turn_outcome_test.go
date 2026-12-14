package process

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

// fakeTurnOutcomeRecorder captures RetainTurnOutcome calls for assertion,
// standing in for instance.Manager without importing it (process must not
// import instance, which already imports process).
type fakeTurnOutcomeRecorder struct {
	calls      []fakeTurnOutcomeCall
	clearCalls []fakeTurnOutcomeClearCall
}

type fakeTurnOutcomeCall struct {
	instanceID string
	event      adapter.AgentEvent
}

type fakeTurnOutcomeClearCall struct {
	instanceID       string
	promptGeneration uint64
}

func (f *fakeTurnOutcomeRecorder) RetainTurnOutcome(instanceID string, event adapter.AgentEvent) (int64, bool) {
	f.calls = append(f.calls, fakeTurnOutcomeCall{instanceID: instanceID, event: event})
	return int64(len(f.calls)), true
}

func (f *fakeTurnOutcomeRecorder) ClearTurnOutcome(instanceID string, promptGeneration uint64) {
	f.clearCalls = append(f.clearCalls, fakeTurnOutcomeClearCall{
		instanceID:       instanceID,
		promptGeneration: promptGeneration,
	})
}

func TestClearTurnOutcomeForwardsPromptGenerationToRecorder(t *testing.T) {
	recorder := &fakeTurnOutcomeRecorder{}
	m := &Manager{}
	m.SetTurnOutcomeRecorder("instance-1", recorder)

	m.ClearTurnOutcome(9)

	if len(recorder.clearCalls) != 1 {
		t.Fatalf("clear calls = %d, want 1", len(recorder.clearCalls))
	}
	call := recorder.clearCalls[0]
	if call.instanceID != "instance-1" || call.promptGeneration != 9 {
		t.Fatalf("clear call = %+v, want instance-1/generation-9", call)
	}
}

// TestRecordTerminalOutcomeRetainsCompleteAndErrorEvents pins
// AC-EXECUTORS-SURVIVAL-004.1: the two terminal event types must reach the
// wired recorder with the instance ID SetTurnOutcomeRecorder was given.
func TestRecordTerminalOutcomeRetainsCompleteAndErrorEvents(t *testing.T) {
	terminalTypes := []string{adapter.EventTypeComplete, adapter.EventTypeError}
	for _, eventType := range terminalTypes {
		t.Run(eventType, func(t *testing.T) {
			recorder := &fakeTurnOutcomeRecorder{}
			m := &Manager{}
			m.SetTurnOutcomeRecorder("instance-1", recorder)

			event := adapter.AgentEvent{Type: eventType}
			m.recordTerminalOutcome(&event)

			if len(recorder.calls) != 1 {
				t.Fatalf("recorder calls = %d, want 1", len(recorder.calls))
			}
			if recorder.calls[0].instanceID != "instance-1" {
				t.Fatalf("instanceID = %q, want instance-1", recorder.calls[0].instanceID)
			}
			if recorder.calls[0].event.Type != eventType {
				t.Fatalf("event type = %q, want %q", recorder.calls[0].event.Type, eventType)
			}
			if event.ControlTurnID != int64(len(recorder.calls)) {
				t.Fatalf("event.ControlTurnID = %d, want %d (stamped from RetainTurnOutcome's return)",
					event.ControlTurnID, len(recorder.calls))
			}
		})
	}
}

func TestRecordTerminalOutcomePreservesRetainedPromptFailureDisposition(t *testing.T) {
	recorder := &fakeTurnOutcomeRecorder{}
	m := &Manager{}
	m.SetTurnOutcomeRecorder("instance-1", recorder)
	event := adapter.AgentEvent{
		Type:                     adapter.EventTypeError,
		PromptFailureDisposition: streams.PromptFailureDispositionRetainRuntime,
	}
	m.recordTerminalOutcome(&event)
	if len(recorder.calls) != 1 {
		t.Fatalf("recorder calls = %d, want 1", len(recorder.calls))
	}
	if got := recorder.calls[0].event.PromptFailureDisposition; got != streams.PromptFailureDispositionRetainRuntime {
		t.Fatalf("retained disposition = %q, want retain_runtime", got)
	}
}

func TestRecordTerminalOutcomeCopiesCapacityContinuationSnapshot(t *testing.T) {
	recorder := &fakeTurnOutcomeRecorder{}
	m := &Manager{}
	m.SetTurnOutcomeRecorder("instance-1", recorder)
	snapshot := &streams.CapacityContinuationSnapshot{
		Support: streams.CapacityContinuationCodexLiveSessionV2, PromptGeneration: 7,
		EvidenceComplete: true, CompletedTools: 2, KnownFailedShellTools: 3,
	}
	event := adapter.AgentEvent{Type: adapter.EventTypeError, CapacityContinuation: snapshot}
	m.recordTerminalOutcome(&event)
	snapshot.CompletedTools = 99
	snapshot.KnownFailedShellTools = 99
	retained := recorder.calls[0].event.CapacityContinuation
	if retained.CompletedTools != 2 {
		t.Fatalf("retained completed tool count = %d, want immutable value 2", retained.CompletedTools)
	}
	if retained.KnownFailedShellTools != 3 {
		t.Fatalf("retained known failed shell count = %d, want immutable value 3", retained.KnownFailedShellTools)
	}
	if retained.Support != streams.CapacityContinuationCodexLiveSessionV2 {
		t.Fatalf("retained support = %q, want codex_live_session_v2", retained.Support)
	}
}

// TestRecordTerminalOutcomeIgnoresNonTerminalEvents pins that every other
// event type -- including the two excluded MCP-attachment sites' type and
// the permission lifecycle types -- must never reach the recorder. AC-004 is
// specifically "what happened to my last turn," not every lifecycle event.
func TestRecordTerminalOutcomeIgnoresNonTerminalEvents(t *testing.T) {
	nonTerminalTypes := []string{
		adapter.EventTypePermissionRequest,
		adapter.EventTypePermissionCancelled,
		streams.EventTypeMCPAttachment,
		"context_window",
		"session_models",
		"message_chunk",
	}
	for _, eventType := range nonTerminalTypes {
		t.Run(eventType, func(t *testing.T) {
			recorder := &fakeTurnOutcomeRecorder{}
			m := &Manager{}
			m.SetTurnOutcomeRecorder("instance-1", recorder)

			event := adapter.AgentEvent{Type: eventType}
			m.recordTerminalOutcome(&event)

			if len(recorder.calls) != 0 {
				t.Fatalf("recorder calls = %d for type %q, want 0", len(recorder.calls), eventType)
			}
		})
	}
}

// TestRecordTerminalOutcomeNoopWithoutRecorder pins that a Manager with no
// recorder wired (the common case: most tests, and the e2e harness) safely
// ignores terminal events instead of panicking.
func TestRecordTerminalOutcomeNoopWithoutRecorder(t *testing.T) {
	m := &Manager{}
	event := adapter.AgentEvent{Type: adapter.EventTypeComplete}
	m.recordTerminalOutcome(&event)
	if event.ControlTurnID != 0 {
		t.Fatalf("ControlTurnID = %d, want 0 with no recorder wired", event.ControlTurnID)
	}
}

// TestSendUpdateBlockingRecordsTerminalOutcomeOnDelivery pins that both the
// fast path (room available) and the parked path (room freed up later) of
// sendUpdateBlocking retain a terminal event on successful delivery.
func TestSendUpdateBlockingRecordsTerminalOutcomeOnDelivery(t *testing.T) {
	t.Run("fast path", func(t *testing.T) {
		recorder := &fakeTurnOutcomeRecorder{}
		m := &Manager{updatesCh: make(chan adapter.AgentEvent, 1)}
		m.SetTurnOutcomeRecorder("instance-1", recorder)

		if !m.sendUpdateBlocking(adapter.AgentEvent{Type: adapter.EventTypeError}) {
			t.Fatal("sendUpdateBlocking returned false with room available")
		}
		if len(recorder.calls) != 1 {
			t.Fatalf("recorder calls = %d, want 1", len(recorder.calls))
		}
	})

	t.Run("parked path", func(t *testing.T) {
		recorder := &fakeTurnOutcomeRecorder{}
		m := &Manager{updatesCh: make(chan adapter.AgentEvent, 1)}
		m.SetTurnOutcomeRecorder("instance-1", recorder)
		m.stopChSnapshot.Store(make(chan struct{}))
		m.updatesCh <- adapter.AgentEvent{Type: adapter.EventTypeComplete} // fill the buffer

		done := make(chan bool, 1)
		go func() { done <- m.sendUpdateBlocking(adapter.AgentEvent{Type: adapter.EventTypeError}) }()

		select {
		case <-done:
			t.Fatal("sendUpdateBlocking returned before the channel had room")
		case <-time.After(50 * time.Millisecond):
		}

		<-m.updatesCh // drain the pre-filled slot

		select {
		case ok := <-done:
			if !ok {
				t.Fatal("sendUpdateBlocking returned false after room freed up")
			}
		case <-time.After(time.Second):
			t.Fatal("sendUpdateBlocking did not return promptly after room freed up")
		}
		if len(recorder.calls) != 1 {
			t.Fatalf("recorder calls = %d, want 1", len(recorder.calls))
		}
	})
}

// TestForwardUpdatesRecordsTerminalOutcomeForAdapterOriginatedEvents pins
// that a terminal event emitted by the ACP adapter (session/prompt
// completion, protocol-level error) -- which never goes through
// sendUpdateBlocking, only through forwardUpdates's copy from the adapter's
// own channel -- is also retained. This is the coverage this manager cannot
// get any other way, since the adapter has no direct reference to the
// recorder.
func TestForwardUpdatesRecordsTerminalOutcomeForAdapterOriginatedEvents(t *testing.T) {
	recorder := &fakeTurnOutcomeRecorder{}
	stopCh := make(chan struct{})
	stub := newStubAdapter()
	m := &Manager{
		adapter:   stub,
		updatesCh: make(chan adapter.AgentEvent, 10),
		stopCh:    stopCh,
		logger:    newTestLogger(t),
	}
	m.SetTurnOutcomeRecorder("instance-1", recorder)
	m.wg.Add(1)
	go m.forwardUpdates(stub, stopCh)
	t.Cleanup(func() { close(stopCh) })

	stub.updatesCh <- adapter.AgentEvent{Type: adapter.EventTypeComplete}
	stub.updatesCh <- adapter.AgentEvent{Type: adapter.EventTypeMessageChunk}

	select {
	case <-m.updatesCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the complete event to be forwarded")
	}
	select {
	case <-m.updatesCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the message_chunk event to be forwarded")
	}

	if len(recorder.calls) != 1 {
		t.Fatalf("recorder calls = %d, want 1 (only the complete event)", len(recorder.calls))
	}
	if recorder.calls[0].event.Type != adapter.EventTypeComplete {
		t.Fatalf("retained event type = %q, want complete", recorder.calls[0].event.Type)
	}
}

// TestSendUpdateBlockingStampsControlTurnIDOnDeliveredCopy and
// TestForwardUpdatesStampsControlTurnIDOnDeliveredCopy pin
// AC-EXECUTORS-SURVIVAL-004.4: the control-server-assigned turn identifier
// must reach the copy actually delivered on m.updatesCh (the "delivered
// event" observation), not just the pre-stamp copy Retain stores (the
// "retained turn status" observation, which carries it via
// TurnOutcome.TurnID instead). Without this stamp a backend re-attaching
// after a restart has no way to recognize a live redelivery of the exact
// turn it already applied from GetTurnOutcome.
func TestSendUpdateBlockingStampsControlTurnIDOnDeliveredCopy(t *testing.T) {
	recorder := &fakeTurnOutcomeRecorder{}
	m := &Manager{updatesCh: make(chan adapter.AgentEvent, 1)}
	m.SetTurnOutcomeRecorder("instance-1", recorder)

	if !m.sendUpdateBlocking(adapter.AgentEvent{Type: adapter.EventTypeError}) {
		t.Fatal("sendUpdateBlocking returned false with room available")
	}

	delivered := <-m.updatesCh
	if delivered.ControlTurnID != 1 {
		t.Fatalf("delivered.ControlTurnID = %d, want 1", delivered.ControlTurnID)
	}
}

func TestForwardUpdatesStampsControlTurnIDOnDeliveredCopy(t *testing.T) {
	recorder := &fakeTurnOutcomeRecorder{}
	stopCh := make(chan struct{})
	stub := newStubAdapter()
	m := &Manager{
		adapter:   stub,
		updatesCh: make(chan adapter.AgentEvent, 10),
		stopCh:    stopCh,
		logger:    newTestLogger(t),
	}
	m.SetTurnOutcomeRecorder("instance-1", recorder)
	m.wg.Add(1)
	go m.forwardUpdates(stub, stopCh)
	t.Cleanup(func() { close(stopCh) })

	stub.updatesCh <- adapter.AgentEvent{Type: adapter.EventTypeComplete}

	select {
	case delivered := <-m.updatesCh:
		if delivered.ControlTurnID != 1 {
			t.Fatalf("delivered.ControlTurnID = %d, want 1", delivered.ControlTurnID)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the complete event to be forwarded")
	}
}

func TestTerminalOutcomeRecordingDoesNotWaitForLifecycleTeardownLock(t *testing.T) {
	m := &Manager{}
	recorder := &fakeTurnOutcomeRecorder{}
	m.SetTurnOutcomeRecorder("instance-1", recorder)
	m.mu.Lock()
	done := make(chan struct{})
	go func() {
		event := adapter.AgentEvent{Type: adapter.EventTypeError}
		m.recordTerminalOutcome(&event)
		close(done)
	}()
	select {
	case <-done:
		m.mu.Unlock()
	case <-time.After(time.Second):
		m.mu.Unlock()
		<-done
		t.Fatal("terminal outcome recording blocked behind lifecycle teardown")
	}
	if len(recorder.calls) != 1 {
		t.Fatalf("recorder calls = %d, want 1", len(recorder.calls))
	}
}

// Terminal publication must finish while shutdown owns the lifecycle lock.
// @covers AC-EXECUTORS-SURVIVAL-001.10, AC-EXECUTORS-SURVIVAL-004.1, AC-EXECUTORS-SURVIVAL-004.4
func TestSendUpdateBlockingDoesNotWaitForLifecycleLock(t *testing.T) {
	for _, name := range []string{"no_recorder", "with_recorder"} {
		t.Run(name, func(t *testing.T) {
			m := &Manager{updatesCh: make(chan adapter.AgentEvent, 1)}
			recorder := &fakeTurnOutcomeRecorder{}
			var wantTurnID int64
			if name == "with_recorder" {
				m.SetTurnOutcomeRecorder("instance-1", recorder)
				wantTurnID = 1
			}

			m.mu.Lock()
			done := make(chan struct{})
			var sent bool
			m.wg.Add(1)
			t.Cleanup(func() {
				m.mu.Unlock()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Error("terminal publisher did not join after lifecycle lock release")
				}
			})
			go func() {
				defer close(done)
				defer m.wg.Done()
				sent = m.sendUpdateBlocking(adapter.AgentEvent{
					Type: adapter.EventTypeError, Error: "Agent process exited with code 1",
				})
			}()

			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("terminal publication blocked behind lifecycle lock")
			}
			if !sent {
				t.Fatal("terminal publication did not deliver its event")
			}
			delivered := <-m.updatesCh
			if delivered.Type != adapter.EventTypeError || delivered.Error != "Agent process exited with code 1" || delivered.ControlTurnID != wantTurnID {
				t.Fatalf("delivered event = %+v, want exit error and turn ID %d", delivered, wantTurnID)
			}
			if wantTurnID != 0 {
				if len(recorder.calls) != 1 || recorder.calls[0].instanceID != "instance-1" || recorder.calls[0].event.ControlTurnID != 0 {
					t.Fatalf("retained calls = %+v, want instance-1 with an unstamped event", recorder.calls)
				}
			}
		})
	}
}
