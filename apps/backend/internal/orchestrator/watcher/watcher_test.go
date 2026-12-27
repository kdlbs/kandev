package watcher

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// mockSubscription implements bus.Subscription for testing
type mockSubscription struct {
	valid        bool
	mu           sync.Mutex
	unsubscribed bool
}

func TestAgentLifecycleSettingsPolicyReachesWatcher(t *testing.T) {
	w := &Watcher{}
	payload := lifecycle.AgentEventPayload{
		TaskID:                    "task-1",
		SessionID:                 "session-1",
		AgentExecutionID:          "execution-1",
		AttemptID:                 "resume-3",
		Status:                    string(v1.AgentStatusReady),
		SessionSettingsPolicy:     streams.SessionSettingsPolicyProviderRestored,
		RecoveredAvailabilityOnly: true,
		ReplyDisposition:          streams.ReplyDispositionContentFiltered,
		MaintenanceOnlyCompletion: true,
	}
	var got AgentEventData
	if err := w.parseEventData(payload, &got); err != nil {
		t.Fatalf("parse lifecycle event: %v", err)
	}
	if got.SessionSettingsPolicy != streams.SessionSettingsPolicyProviderRestored {
		t.Fatalf("settings policy = %q, want provider_restored", got.SessionSettingsPolicy)
	}
	if got.ReplyDisposition != streams.ReplyDispositionContentFiltered {
		t.Fatalf("reply disposition = %q, want content_filtered", got.ReplyDisposition)
	}
	if !got.RecoveredAvailabilityOnly {
		t.Fatal("recovered availability marker was lost while decoding lifecycle event")
	}
	if !got.MaintenanceOnlyCompletion {
		t.Fatal("maintenance completion marker was lost while decoding lifecycle event")
	}
	if got.Status != string(v1.AgentStatusReady) {
		t.Fatalf("agent status = %q, want ready", got.Status)
	}
	if got.AttemptID != payload.AttemptID || got.AgentExecutionID != payload.AgentExecutionID {
		t.Fatalf("attempt/execution identity changed in watcher: %#v", got)
	}
}

func TestAgentTurnFailedEventReachesHandlerWithFailureIdentity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	eventBus := newMockEventBus()
	received := make(chan AgentEventData, 1)
	w := NewWatcher(eventBus, EventHandlers{
		OnAgentTurnFailed: func(_ context.Context, data AgentEventData) { received <- data },
	}, "turn-failure-test", createTestLogger())
	if err := w.Start(ctx); err != nil {
		t.Fatalf("start watcher: %v", err)
	}
	t.Cleanup(func() { _ = w.Stop() })

	payload := lifecycle.AgentEventPayload{
		TaskID: "task-1", SessionID: "session-1", AgentExecutionID: "execution-1",
		TurnID: "turn-1", PromptGeneration: 9, ErrorMessage: "capacity",
		PromptFailureDisposition: streams.PromptFailureDispositionRetainRuntime,
		CapacityContinuation: &streams.CapacityContinuationSnapshot{
			Support: streams.CapacityContinuationCodexLiveSessionV1, PromptGeneration: 9,
			EvidenceComplete: true, CompletedTools: 1,
		},
	}
	if err := eventBus.Publish(ctx, events.AgentTurnFailed, bus.NewEvent(events.AgentTurnFailed, "test", payload)); err != nil {
		t.Fatalf("publish retained failure: %v", err)
	}
	select {
	case got := <-received:
		if got.PromptFailureDisposition != streams.PromptFailureDispositionRetainRuntime ||
			got.PromptGeneration != 9 || got.TurnID != "turn-1" || got.ErrorMessage != "capacity" {
			t.Fatalf("watcher changed retained failure identity: %+v", got)
		}
		if got.CapacityContinuation == nil || got.CapacityContinuation.PromptGeneration != 9 || got.CapacityContinuation.CompletedTools != 1 {
			t.Fatalf("watcher changed capacity continuation evidence: %+v", got.CapacityContinuation)
		}
	case <-time.After(time.Second):
		t.Fatal("watcher did not dispatch agent.turn_failed")
	}
}

func (s *mockSubscription) Unsubscribe() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.valid = false
	s.unsubscribed = true
	return nil
}

func (s *mockSubscription) IsValid() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.valid
}

// mockEventBus implements bus.EventBus for testing
type mockEventBus struct {
	subscriptions     map[string][]bus.EventHandler
	queuedSubs        map[string]map[string][]bus.EventHandler
	mu                sync.RWMutex
	connected         bool
	subscribeErr      error
	queueSubscribeErr error
}

func newMockEventBus() *mockEventBus {
	return &mockEventBus{
		subscriptions: make(map[string][]bus.EventHandler),
		queuedSubs:    make(map[string]map[string][]bus.EventHandler),
		connected:     true,
	}
}

func (b *mockEventBus) Publish(ctx context.Context, subject string, event *bus.Event) error {
	b.mu.RLock()
	defer b.mu.RUnlock()

	// Call handlers for matching subjects
	if handlers, ok := b.subscriptions[subject]; ok {
		for _, handler := range handlers {
			go func(handler bus.EventHandler) {
				_ = handler(ctx, event)
			}(handler)
		}
	}

	// Check queue subscriptions
	for _, queueGroup := range b.queuedSubs {
		if handlers, ok := queueGroup[subject]; ok && len(handlers) > 0 {
			// Deliver to first handler (simplified)
			go func(handler bus.EventHandler) {
				_ = handler(ctx, event)
			}(handlers[0])
		}
	}

	return nil
}

func (b *mockEventBus) Subscribe(subject string, handler bus.EventHandler) (bus.Subscription, error) {
	if b.subscribeErr != nil {
		return nil, b.subscribeErr
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.subscriptions[subject] = append(b.subscriptions[subject], handler)
	return &mockSubscription{valid: true}, nil
}

func (b *mockEventBus) QueueSubscribe(subject, queue string, handler bus.EventHandler) (bus.Subscription, error) {
	if b.queueSubscribeErr != nil {
		return nil, b.queueSubscribeErr
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.queuedSubs[queue] == nil {
		b.queuedSubs[queue] = make(map[string][]bus.EventHandler)
	}
	b.queuedSubs[queue][subject] = append(b.queuedSubs[queue][subject], handler)

	return &mockSubscription{valid: true}, nil
}

func (b *mockEventBus) Request(ctx context.Context, subject string, event *bus.Event, timeout time.Duration) (*bus.Event, error) {
	return nil, nil
}

func (b *mockEventBus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.connected = false
}

func (b *mockEventBus) IsConnected() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.connected
}

func createTestLogger() *logger.Logger {
	log, _ := logger.NewLogger(logger.LoggingConfig{
		Level:  "error", // Suppress logs during tests
		Format: "console",
	})
	return log
}

func TestNewWatcher(t *testing.T) {
	eventBus := newMockEventBus()
	handlers := EventHandlers{}
	log := createTestLogger()

	w := NewWatcher(eventBus, handlers, "orchestrator-test", log)
	if w == nil {
		t.Fatal("NewWatcher returned nil")
	} else if w.running {
		t.Error("watcher should not be running initially")
	}
}

func TestStartStop(t *testing.T) {
	eventBus := newMockEventBus()
	handlers := EventHandlers{
		OnTaskCreated: func(ctx context.Context, data TaskEventData) {},
	}
	log := createTestLogger()

	w := NewWatcher(eventBus, handlers, "orchestrator-test", log)

	err := w.Start(context.Background())
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if !w.IsRunning() {
		t.Error("watcher should be running after Start")
	}

	err = w.Stop()
	if err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if w.IsRunning() {
		t.Error("watcher should not be running after Stop")
	}
}

func TestStartAlreadyRunning(t *testing.T) {
	eventBus := newMockEventBus()
	handlers := EventHandlers{}
	log := createTestLogger()

	w := NewWatcher(eventBus, handlers, "orchestrator-test", log)

	_ = w.Start(context.Background())
	err := w.Start(context.Background())

	// Starting an already running watcher should be a no-op (no error)
	if err != nil {
		t.Errorf("starting already running watcher should not error: %v", err)
	}

	_ = w.Stop()
}

func TestStopNotRunning(t *testing.T) {
	eventBus := newMockEventBus()
	handlers := EventHandlers{}
	log := createTestLogger()

	w := NewWatcher(eventBus, handlers, "orchestrator-test", log)

	err := w.Stop()
	// Stopping a not running watcher should be a no-op (no error)
	if err != nil {
		t.Errorf("stopping not running watcher should not error: %v", err)
	}
}

func TestTaskEventHandling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := newMockEventBus()

		var receivedData TaskEventData
		var received bool
		var mu sync.Mutex

		handlers := EventHandlers{
			OnTaskStateChanged: func(ctx context.Context, data TaskEventData) {
				mu.Lock()
				receivedData = data
				received = true
				mu.Unlock()
			},
		}
		log := createTestLogger()

		w := NewWatcher(eventBus, handlers, "orchestrator-test", log)
		_ = w.Start(context.Background())
		defer func() {
			_ = w.Stop()
		}()

		// Simulate publishing a task state changed event
		oldState := v1.TaskStateTODO
		newState := v1.TaskStateInProgress
		event := bus.NewEvent(events.TaskStateChanged, "test", map[string]interface{}{
			"task_id":   "task-123",
			"old_state": string(oldState),
			"new_state": string(newState),
		})

		_ = eventBus.Publish(context.Background(), events.TaskStateChanged, event)

		// Wait for goroutines in mock event bus to settle
		synctest.Wait()

		mu.Lock()
		defer mu.Unlock()
		if !received {
			t.Error("OnTaskStateChanged handler was not called")
		}
		if receivedData.TaskID != "task-123" {
			t.Errorf("expected task_id = 'task-123', got %s", receivedData.TaskID)
		}
	})
}

func TestAgentEventHandling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := newMockEventBus()

		var receivedData AgentEventData
		var received bool
		var mu sync.Mutex

		handlers := EventHandlers{
			OnAgentCompleted: func(ctx context.Context, data AgentEventData) {
				mu.Lock()
				receivedData = data
				received = true
				mu.Unlock()
			},
		}
		log := createTestLogger()

		w := NewWatcher(eventBus, handlers, "orchestrator-test", log)
		_ = w.Start(context.Background())
		defer func() {
			_ = w.Stop()
		}()

		// Simulate publishing an agent completed event
		exitCode := 0
		event := bus.NewEvent(events.AgentCompleted, "test", map[string]interface{}{
			"task_id":                     "task-123",
			"agent_execution_id":          "agent-456",
			"agent_type":                  "test-agent",
			"exit_code":                   exitCode,
			"turn_id":                     "turn-123",
			"delivery_stream_id":          "stream-123",
			"delivery_incarnation_id":     "incarnation-123",
			"delivery_harness_generation": uint64(7),
			"delivery_sequence":           uint64(11),
			"delivery_submission_id":      "submission-123",
			"native_async_completion":     true,
			"owner_kind":                  string(lifecycle.ExecutionOwnerTask),
			"causing_run_id":              "run-cause-123",
			"terminal_causing_run_id":     "run-cause-123",
		})

		_ = eventBus.Publish(context.Background(), events.AgentCompleted, event)

		// Wait for goroutines in mock event bus to settle
		synctest.Wait()

		mu.Lock()
		defer mu.Unlock()
		if !received {
			t.Error("OnAgentCompleted handler was not called")
		}
		if receivedData.TaskID != "task-123" {
			t.Errorf("expected task_id = 'task-123', got %s", receivedData.TaskID)
		}
		if receivedData.AgentExecutionID != "agent-456" {
			t.Errorf("expected agent_execution_id = 'agent-456', got %s", receivedData.AgentExecutionID)
		}
		if receivedData.OwnerKind != string(lifecycle.ExecutionOwnerTask) {
			t.Errorf("owner_kind = %q, want %q", receivedData.OwnerKind, lifecycle.ExecutionOwnerTask)
		}
		if receivedData.CausingRunID != "run-cause-123" {
			t.Errorf("causing_run_id = %q, want run-cause-123", receivedData.CausingRunID)
		}
		if receivedData.TerminalCausingRunID != "run-cause-123" {
			t.Errorf("terminal_causing_run_id = %q, want run-cause-123", receivedData.TerminalCausingRunID)
		}
		if receivedData.TurnID != "turn-123" || receivedData.DeliveryStreamID != "stream-123" ||
			receivedData.DeliveryIncarnationID != "incarnation-123" || receivedData.DeliveryHarnessGeneration != 7 ||
			receivedData.DeliverySequence != 11 || receivedData.DeliverySubmissionID != "submission-123" ||
			!receivedData.NativeAsyncCompletion {
			t.Errorf("agent event lost durable terminal identity: %+v", receivedData)
		}
	})
}

func TestAgentctlErrorRecoveryEventIsRoutedWithImmutableIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := newMockEventBus()
		var received lifecycle.AgentctlEventPayload
		handled := false
		watch := NewWatcher(eventBus, EventHandlers{
			OnAgentctlError: func(_ context.Context, payload lifecycle.AgentctlEventPayload) {
				received = payload
				handled = true
			},
		}, "orchestrator-test", createTestLogger())
		if err := watch.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = watch.Stop() }()

		payload := lifecycle.AgentctlEventPayload{
			TaskID: "task-1", SessionID: "session-1", AgentExecutionID: "exec-1",
			DeliveryRecoveryPhase: "uncertain", DeliverySubmissionID: "submission-1",
			DeliveryStreamID: "stream-1", DeliveryIncarnationID: "inc-1",
			DeliveryHarnessGeneration: 3, PromptGeneration: 8,
		}
		if err := eventBus.Publish(context.Background(), events.AgentctlError,
			bus.NewEvent(events.AgentctlError, "test", payload)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if !handled {
			t.Fatal("agentctl error event was not routed")
		}
		if received.DeliveryRecoveryPhase != payload.DeliveryRecoveryPhase ||
			received.DeliverySubmissionID != payload.DeliverySubmissionID ||
			received.DeliveryStreamID != payload.DeliveryStreamID ||
			received.DeliveryIncarnationID != payload.DeliveryIncarnationID ||
			received.DeliveryHarnessGeneration != payload.DeliveryHarnessGeneration ||
			received.PromptGeneration != payload.PromptGeneration {
			t.Fatalf("received recovery identity = %+v, want %+v", received, payload)
		}
	})
}

func TestWatcherDispatchesAgentStalled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := newMockEventBus()
		var received lifecycle.AgentStalledPayload
		var handled bool
		var mu sync.Mutex
		w := NewWatcher(eventBus, EventHandlers{
			OnAgentStalled: func(_ context.Context, payload lifecycle.AgentStalledPayload) {
				mu.Lock()
				received = payload
				handled = true
				mu.Unlock()
			},
		}, "orchestrator-test", createTestLogger())
		if err := w.Start(context.Background()); err != nil {
			t.Fatalf("start watcher: %v", err)
		}
		t.Cleanup(func() { _ = w.Stop() })

		event := bus.NewEvent(events.AgentStalled, "test", map[string]interface{}{
			"agent_execution_id": "agent-456",
			"task_id":            "task-123",
			"session_id":         "session-789",
			"prompt_generation":  7,
			"tool_title":         "Start dev server",
		})
		if err := eventBus.Publish(context.Background(), events.AgentStalled, event); err != nil {
			t.Fatalf("publish stalled event: %v", err)
		}
		synctest.Wait()

		mu.Lock()
		defer mu.Unlock()
		if !handled {
			t.Fatal("OnAgentStalled handler was not called")
		}
		if received.SessionID != "session-789" || received.ToolTitle != "Start dev server" {
			t.Fatalf("received stalled payload = %#v", received)
		}
	})
}

func TestAgentStreamEventHandling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := newMockEventBus()

		var receivedPayload *lifecycle.AgentStreamEventPayload
		var received bool
		var mu sync.Mutex

		handlers := EventHandlers{
			OnAgentStreamEvent: func(ctx context.Context, payload *lifecycle.AgentStreamEventPayload) {
				mu.Lock()
				receivedPayload = payload
				received = true
				mu.Unlock()
			},
		}
		log := createTestLogger()

		w := NewWatcher(eventBus, handlers, "orchestrator-test", log)
		_ = w.Start(context.Background())
		defer func() {
			_ = w.Stop()
		}()

		// Simulate publishing an agent stream event
		event := bus.NewEvent(events.BuildAgentStreamSubject("session-789"), "test", map[string]interface{}{
			"type":       "agent/event",
			"task_id":    "task-789",
			"session_id": "session-789",
			"agent_id":   "agent-123",
			"timestamp":  time.Now().Format(time.RFC3339),
			"data": map[string]interface{}{
				"type":         "tool_call",
				"tool_call_id": "tc-1",
				"tool_name":    "view",
				"tool_title":   "View file",
				"tool_status":  "running",
			},
		})

		_ = eventBus.Publish(context.Background(), events.BuildAgentStreamWildcardSubject(), event)

		// Wait for goroutines in mock event bus to settle
		synctest.Wait()

		mu.Lock()
		defer mu.Unlock()
		if !received {
			t.Error("OnAgentStreamEvent handler was not called")
		}
		if receivedPayload == nil {
			t.Error("received payload should not be nil")
		}
		if receivedPayload.TaskID != "task-789" {
			t.Errorf("expected task_id = 'task-789', got %s", receivedPayload.TaskID)
		}
	})
}

func TestNoHandlersRegistered(t *testing.T) {
	eventBus := newMockEventBus()
	handlers := EventHandlers{} // No handlers registered
	log := createTestLogger()

	w := NewWatcher(eventBus, handlers, "orchestrator-test", log)
	err := w.Start(context.Background())

	if err != nil {
		t.Fatalf("Start with no handlers should not error: %v", err)
	}

	// Should have no subscriptions since no handlers
	if len(w.subscriptions) != 0 {
		t.Errorf("expected 0 subscriptions with no handlers, got %d", len(w.subscriptions))
	}

	_ = w.Stop()
}

func TestPartialHandlers(t *testing.T) {
	eventBus := newMockEventBus()
	handlers := EventHandlers{
		OnTaskCreated: func(ctx context.Context, data TaskEventData) {},
		OnAgentFailed: func(ctx context.Context, data AgentEventData) {},
	}
	log := createTestLogger()

	w := NewWatcher(eventBus, handlers, "orchestrator-test", log)
	err := w.Start(context.Background())

	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Should only subscribe to the handlers that were provided
	if len(w.subscriptions) != 2 {
		t.Errorf("expected 2 subscriptions, got %d", len(w.subscriptions))
	}

	_ = w.Stop()
}

func TestIsRunning(t *testing.T) {
	eventBus := newMockEventBus()
	handlers := EventHandlers{}
	log := createTestLogger()

	w := NewWatcher(eventBus, handlers, "orchestrator-test", log)

	if w.IsRunning() {
		t.Error("watcher should not be running before Start")
	}

	_ = w.Start(context.Background())
	if !w.IsRunning() {
		t.Error("watcher should be running after Start")
	}

	_ = w.Stop()
	if w.IsRunning() {
		t.Error("watcher should not be running after Stop")
	}
}
