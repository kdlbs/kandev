package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

const recoveredScheduledOperationID = "opencode-scheduled:aut_1:1"

func restoredScheduledStatus(operation journal.ScheduledOperationSummary) *agentctl.DeliveryStatus {
	status := durableAdoptionStatus()
	status.ScheduledOperations = []journal.ScheduledOperationSummary{operation}
	return status
}

func openScheduledOperation(uncertain bool, reason string) journal.ScheduledOperationSummary {
	return journal.ScheduledOperationSummary{
		OperationID: recoveredScheduledOperationID, NativeSessionID: "native-1",
		Started: true, Uncertain: uncertain, UncertainReason: reason, LastSequence: 2,
	}
}

func TestDurableAdoptionRestoresScheduledTurnOwnerFromDescriptor(t *testing.T) {
	manager := newAdoptionManager(durableAdoptionRepository())
	execution := &AgentExecution{ID: "execution", TaskID: "task", SessionID: "session-1"}
	execution.setACPSessionID("native-1")
	status := restoredScheduledStatus(openScheduledOperation(false, ""))
	if err := manager.restoreRecoveredDelivery(context.Background(), execution, &ExecutorInstance{DeliveryStatus: status}); err != nil {
		t.Fatalf("restoreRecoveredDelivery: %v", err)
	}
	if execution.scheduledTurnID != recoveredScheduledOperationID {
		t.Fatalf("scheduled turn ID = %q, want %q", execution.scheduledTurnID, recoveredScheduledOperationID)
	}
	if execution.scheduledTurnRelease == nil {
		t.Fatal("restored scheduled turn has no release channel")
	}
}

func TestRestoredScheduledTurnAdmitsRecoveredActivityAndSettlesUncertain(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-scheduled-recovery", "task-scheduled", "session-scheduled")
	execution.setACPSessionID("native-1")
	execution.DeliveryReplayCursor = 2
	mgr.restoreRecoveredScheduledTurn(execution, restoredScheduledStatus(
		openScheduledOperation(true, "recovered uncertainty"),
	))
	require.Equal(t, recoveredScheduledOperationID, execution.scheduledTurnID)
	require.NoError(t, mgr.executionStore.Add(execution))

	data := map[string]any{
		streams.AgentEventDataSynthetic:       true,
		streams.AgentEventDataSyntheticReason: streams.SyntheticReasonOpencodeScheduledTurn,
		streams.AgentEventDataScheduledTurn:   true,
		"automation_id":                       "aut_1",
		"automation_run":                      int64(1),
	}
	mgr.HandleAgentEventForTesting(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: "native-1",
		OperationID: recoveredScheduledOperationID, Text: "recovered answer",
		ProtocolMessageID: "assistant-1", Data: data,
	})
	mgr.HandleAgentEventForTesting(execution, agentctl.AgentEvent{
		Type: streams.EventTypeComplete, SessionID: "native-1",
		OperationID: recoveredScheduledOperationID, Data: data,
	})
	require.Empty(t, execution.scheduledTurnID)
	ready := scheduledReadyPayload(t, eventBus, recoveredScheduledOperationID)
	require.True(t, ready.ScheduledTurnCompletion)
	require.True(t, ready.ScheduledTurnUncertain)
	require.Equal(t, "recovered uncertainty", ready.ScheduledTurnReason)
	streamed := false
	for _, event := range eventBus.getStreamEvents() {
		if event.Data != nil && event.Data.Type == streams.EventTypeMessageChunk &&
			event.Data.Text == "recovered answer" {
			streamed = true
		}
	}
	require.True(t, streamed, "restored owner must admit recovered activity")
}

func TestRestoredScheduledTurnAdmitsUnprojectedTerminalEvidence(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-scheduled-terminal", "task-scheduled", "session-scheduled")
	execution.setACPSessionID("native-1")
	execution.DeliveryReplayCursor = 2
	terminalOperation := openScheduledOperation(true, "recovered uncertainty")
	terminalOperation.Terminal = true
	terminalOperation.LastSequence = 3
	mgr.restoreRecoveredScheduledTurn(execution, restoredScheduledStatus(terminalOperation))
	require.Equal(t, recoveredScheduledOperationID, execution.scheduledTurnID)
	require.NoError(t, mgr.executionStore.Add(execution))
	mgr.HandleAgentEventForTesting(execution, agentctl.AgentEvent{
		Type: streams.EventTypeComplete, SessionID: "native-1",
		OperationID: recoveredScheduledOperationID,
		Data: map[string]any{
			streams.AgentEventDataSynthetic:       true,
			streams.AgentEventDataSyntheticReason: streams.SyntheticReasonOpencodeScheduledTurn,
			streams.AgentEventDataScheduledTurn:   true,
			"automation_id":                       "aut_1",
			"automation_run":                      int64(1),
			"stop_reason":                         "end_turn",
		},
	})
	require.Empty(t, execution.scheduledTurnID)
	ready := scheduledReadyPayload(t, eventBus, recoveredScheduledOperationID)
	require.True(t, ready.ScheduledTurnUncertain)
}

func TestRecoveredScheduledOwnerKeepsForegroundAndProjectedFences(t *testing.T) {
	tests := []struct {
		name      string
		operation journal.ScheduledOperationSummary
		prepare   func(*AgentExecution)
		wantID    string
	}{
		{
			name:      "open run",
			operation: openScheduledOperation(false, ""),
			wantID:    recoveredScheduledOperationID,
		},
		{
			name:      "foreground prompt active",
			operation: openScheduledOperation(false, ""),
			prepare: func(execution *AgentExecution) {
				execution.promptGeneration = 4
				execution.dispatchedPromptGeneration = 4
			},
			wantID: "",
		},
		{
			name:      "foreground prompt pending dispatch",
			operation: openScheduledOperation(false, ""),
			prepare: func(execution *AgentExecution) {
				execution.promptGeneration = 4
				execution.dispatchedPromptPending.Store(true)
			},
			wantID: "",
		},
		{
			name:      "foreground submission active",
			operation: openScheduledOperation(false, ""),
			prepare: func(execution *AgentExecution) {
				execution.setDeliverySubmissionID("prompt:foreground")
			},
			wantID: "",
		},
		{
			name: "terminal already projected",
			operation: func() journal.ScheduledOperationSummary {
				operation := openScheduledOperation(true, "old uncertainty")
				operation.Terminal = true
				operation.LastSequence = 2
				return operation
			}(),
			wantID: "",
		},
		{
			name: "unprojected terminal",
			operation: func() journal.ScheduledOperationSummary {
				operation := openScheduledOperation(true, "pending uncertainty")
				operation.Terminal = true
				operation.LastSequence = 3
				return operation
			}(),
			wantID: recoveredScheduledOperationID,
		},
		{
			name: "foreign native session",
			operation: func() journal.ScheduledOperationSummary {
				operation := openScheduledOperation(false, "")
				operation.NativeSessionID = "native-foreign"
				return operation
			}(),
			wantID: "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := newAdoptionManager(durableAdoptionRepository())
			execution := &AgentExecution{ID: "execution", TaskID: "task", SessionID: "session-1"}
			execution.setACPSessionID("native-1")
			execution.DeliveryReplayCursor = 2
			if test.prepare != nil {
				test.prepare(execution)
			}
			manager.restoreRecoveredScheduledTurn(execution, restoredScheduledStatus(test.operation))
			require.Equal(t, test.wantID, execution.scheduledTurnID)
		})
	}

	t.Run("ambiguous operations fail closed", func(t *testing.T) {
		manager := newAdoptionManager(durableAdoptionRepository())
		execution := &AgentExecution{ID: "execution", TaskID: "task", SessionID: "session-1"}
		execution.setACPSessionID("native-1")
		status := durableAdoptionStatus()
		second := openScheduledOperation(false, "")
		second.OperationID = "opencode-scheduled:aut_2:1"
		status.ScheduledOperations = []journal.ScheduledOperationSummary{
			openScheduledOperation(false, ""), second,
		}
		manager.restoreRecoveredScheduledTurn(execution, status)
		require.Empty(t, execution.scheduledTurnID)
	})
}

func TestScheduledTurnWaitReleasesOnStopAndCancellationEscalation(t *testing.T) {
	t.Run("execution removal", func(t *testing.T) {
		manager := newTestManager(t)
		execution := createTestExecution("exec-scheduled-stop-wait", "task", "session")
		execution.promptDoneCh = make(chan PromptCompletionSignal, 1)
		require.NoError(t, manager.executionStore.Add(execution))
		execution.promptLifecycleMu.Lock()
		beginScheduledTurnLocked(execution, recoveredScheduledOperationID)
		execution.promptLifecycleMu.Unlock()
		sm := NewSessionManager(newTestLogger(), nil)
		result := make(chan error, 1)
		go func() {
			result <- sm.waitForScheduledTurnRelease(context.Background(), execution, 7)
		}()
		select {
		case <-time.After(20 * time.Millisecond):
		case err := <-result:
			t.Fatalf("wait returned early: %v", err)
		}
		manager.RemoveExecution(execution.ID)
		select {
		case err := <-result:
			require.ErrorIs(t, err, ErrExecutionNotFound)
		case <-time.After(2 * time.Second):
			t.Fatal("scheduled wait did not release after execution removal")
		}
	})

	t.Run("cancellation escalation", func(t *testing.T) {
		execution := &AgentExecution{promptDoneCh: make(chan PromptCompletionSignal, 1)}
		execution.promptLifecycleMu.Lock()
		beginScheduledTurnLocked(execution, recoveredScheduledOperationID)
		execution.promptLifecycleMu.Unlock()
		sm := NewSessionManager(newTestLogger(), nil)
		result := make(chan error, 1)
		go func() {
			result <- sm.waitForScheduledTurnRelease(context.Background(), execution, 7)
		}()
		execution.promptDoneCh <- PromptCompletionSignal{
			IsError: true, Error: "stale cancellation", PromptGeneration: 6,
		}
		select {
		case err := <-result:
			t.Fatalf("wait returned for stale prompt generation: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
		execution.promptDoneCh <- PromptCompletionSignal{
			IsError: true, Error: "cancel escalated", PromptGeneration: 7,
		}
		select {
		case err := <-result:
			require.ErrorIs(t, err, ErrCancelEscalated)
		case <-time.After(2 * time.Second):
			t.Fatal("scheduled wait did not observe cancellation escalation")
		}
	})

	t.Run("context cancellation", func(t *testing.T) {
		execution := &AgentExecution{promptDoneCh: make(chan PromptCompletionSignal, 1)}
		execution.promptLifecycleMu.Lock()
		beginScheduledTurnLocked(execution, recoveredScheduledOperationID)
		execution.promptLifecycleMu.Unlock()
		sm := NewSessionManager(newTestLogger(), nil)
		ctx, cancel := context.WithCancel(context.Background())
		result := make(chan error, 1)
		go func() {
			result <- sm.waitForScheduledTurnRelease(ctx, execution, 7)
		}()
		cancel()
		select {
		case err := <-result:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(2 * time.Second):
			t.Fatal("scheduled wait did not observe context cancellation")
		}
	})
}

func TestScheduledTurnWaitReleasesAfterReadyPublication(t *testing.T) {
	manager := newTestManager(t)
	execution := createTestExecution("exec-scheduled-ready-order", "task", "session")
	execution.promptDoneCh = make(chan PromptCompletionSignal, 1)
	require.NoError(t, manager.executionStore.Add(execution))
	execution.promptLifecycleMu.Lock()
	beginScheduledTurnLocked(execution, recoveredScheduledOperationID)
	execution.promptLifecycleMu.Unlock()
	eventBus, ok := manager.eventPublisher.eventBus.(*MockEventBus)
	require.True(t, ok)
	releasedDuringReady := false
	eventBus.OnPublish = func(subject string, _ *bus.Event) {
		if subject != events.AgentReady {
			return
		}
		execution.promptLifecycleMu.Lock()
		release := execution.scheduledTurnRelease
		releasedDuringReady = release == nil || release.closed
		execution.promptLifecycleMu.Unlock()
	}
	sm := NewSessionManager(newTestLogger(), nil)
	waitResult := make(chan error, 1)
	go func() {
		waitResult <- sm.waitForScheduledTurnRelease(context.Background(), execution, 7)
	}()
	time.Sleep(20 * time.Millisecond)
	manager.HandleAgentEventForTesting(execution, agentctl.AgentEvent{
		Type: streams.EventTypeComplete, SessionID: "native-1",
		OperationID: recoveredScheduledOperationID,
		Data: map[string]any{
			streams.AgentEventDataSynthetic:       true,
			streams.AgentEventDataSyntheticReason: streams.SyntheticReasonOpencodeScheduledTurn,
			streams.AgentEventDataScheduledTurn:   true,
			"automation_id":                       "aut_1",
			"automation_run":                      int64(1),
			"stop_reason":                         "end_turn",
		},
	})
	require.NoError(t, <-waitResult)
	require.False(t, releasedDuringReady, "foreground retry must remain fenced until scheduled ready is published")
}

func scheduledReadyPayload(
	t *testing.T, eventBus *MockEventBusWithTracking, operationID string,
) AgentEventPayload {
	t.Helper()
	eventBus.mu.Lock()
	defer eventBus.mu.Unlock()
	for _, tracked := range eventBus.PublishedEvents {
		if tracked.Event == nil || tracked.Event.Type != events.AgentReady {
			continue
		}
		payload, ok := tracked.Event.Data.(AgentEventPayload)
		if !ok || payload.ScheduledTurnID != operationID {
			continue
		}
		return payload
	}
	t.Fatalf("no scheduled ready payload for %q", operationID)
	return AgentEventPayload{}
}
