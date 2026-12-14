package lifecycle

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type blockingStartupEventBus struct {
	*MockEventBusWithTracking
	entered chan struct{}
	release chan struct{}
}

func TestSessionModelsPublishOnlySettledStartupState(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-1", "task-1", "session-1")
	execution.Status = v1.AgentStatusReady
	execution.beginStartupAttempt()
	execution.beginDeliveryStartupAttempt(t.Context())
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	publishModel := func(model, source string) {
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type:           streams.EventTypeSessionModels,
			CurrentModelID: model,
			Data: map[string]any{
				streams.ConfigOptionsSourceKey: source,
				"config_options_config_id":     "model",
			},
		})
	}
	publishModel("mock-fast", streams.ConfigOptionsSourceSessionSetup)
	if got := execution.GetModelState(); got == nil || got.CurrentModelID != "mock-fast" {
		t.Fatalf("startup model was not available to configuration setup: %+v", got)
	}
	if got := eventBus.getStreamEvents(); len(got) != 0 {
		t.Fatalf("provisional startup model was published: %+v", got)
	}

	execution.SettleConfigOptions("model", execution.GetModelState())
	execution.setSessionInitialized(true)
	publishModel("mock-fast", streams.ConfigOptionsSourceSessionSetup)
	if got := eventBus.getStreamEvents(); len(got) != 0 {
		t.Fatalf("startup default published while the config response was pending: %+v", got)
	}

	publishModel("mock-smart", "provider_response")
	got := eventBus.getStreamEvents()
	if len(got) != 1 || got[0].Data.CurrentModelID != "mock-smart" {
		t.Fatalf("settled startup model was not published: %+v", got)
	}

	publishModel("mock-fast", "provider_update")
	got = eventBus.getStreamEvents()
	if len(got) != 2 || got[1].Data.CurrentModelID != "mock-fast" {
		t.Fatalf("live model change was not published: %+v", got)
	}

	execution.setSessionInitialized(false)
	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:                  streams.EventTypeSessionModels,
		CurrentModelID:        "mock-smart",
		SessionSettingsPolicy: streams.SessionSettingsPolicyProviderRestored,
	})
	got = eventBus.getStreamEvents()
	if len(got) != 3 || got[2].Data.CurrentModelID != "mock-smart" {
		t.Fatalf("provider-restored startup model was not published: %+v", got)
	}
}

func (b *blockingStartupEventBus) Publish(ctx context.Context, subject string, event *bus.Event) error {
	if strings.HasPrefix(subject, events.AgentStream+".") || subject == events.AgentctlError {
		select {
		case <-b.entered:
		default:
			close(b.entered)
		}
		<-b.release
	}
	return b.MockEventBusWithTracking.Publish(ctx, subject, event)
}

func TestHandleCompleteEventMarkState_DefersUninitializedStartupFailure(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-1", "task-1", "session-1")
	execution.Status = v1.AgentStatusStarting
	execution.beginStartupAttempt()
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	callCompletionStateWithStartupLease(t, mgr, execution, &agentctl.AgentEvent{
		Type:  streams.EventTypeComplete,
		Error: "Agent process exited with code 1",
		Data:  map[string]any{"is_error": true},
	}, true, nil)

	got, _ := mgr.GetExecution(execution.ID)
	if got.Status != v1.AgentStatusStarting {
		t.Fatalf("status = %q, want %q while startup owns failure classification", got.Status, v1.AgentStatusStarting)
	}
	if containsSubject(publishedSubjects(eventBus), events.AgentFailed) {
		t.Fatal("startup process failure published agent.failed before lifecycle recovery classified it")
	}
}

func TestMarkCompleted_DefersUninitializedStartupFailure(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-1", "task-1", "session-1")
	execution.Status = v1.AgentStatusStarting
	execution.beginStartupAttempt()
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	if err := mgr.MarkCompleted(execution.ID, 1, "Agent process exited with code 1"); err != nil {
		t.Fatalf("MarkCompleted: %v", err)
	}

	got, _ := mgr.GetExecution(execution.ID)
	if got.Status != v1.AgentStatusStarting {
		t.Fatalf("status = %q, want %q while startup owns failure classification", got.Status, v1.AgentStatusStarting)
	}
	if containsSubject(publishedSubjects(eventBus), events.AgentFailed) {
		t.Fatal("startup process failure published agent.failed before lifecycle recovery classified it")
	}
}

func TestHandleAgentEvent_DefersUninitializedStartupFailure(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-1", "task-1", "session-1")
	execution.Status = v1.AgentStatusStarting
	execution.beginStartupAttempt()
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:  "error",
		Error: "Agent process exited with code 1",
		Data:  map[string]any{"is_error": true},
	})

	select {
	case <-execution.promptDoneCh:
		t.Fatal("startup process failure signaled prompt completion before startup recovery classified it")
	default:
	}
	if containsSubject(publishedSubjects(eventBus), events.AgentFailed) {
		t.Fatal("startup process failure published agent.failed before lifecycle recovery classified it")
	}
}

func TestStartupGenerationPublishesOriginatingAttemptIDOnReusedExecution(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-reused", "task-1", "session-1")
	execution.ResumeAttemptID = "legacy-execution-label"
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	oldGeneration := execution.beginStartupAttemptWithID("attempt-old")
	newGeneration := execution.beginStartupAttemptWithID("attempt-new")

	// The old stream callback is delivered after the same execution has been
	// reused for a replacement startup. Generation fencing drops it before it
	// can publish or mutate lifecycle state.
	mgr.handleAgentEventWithStartupGeneration(execution, agentctl.AgentEvent{
		Type:             "plan",
		PromptGeneration: 1,
	}, oldGeneration)
	if got := len(eventBus.getStreamEvents()); got != 0 {
		t.Fatalf("stale startup callback published %d stream events", got)
	}

	mgr.handleAgentEventWithStartupGeneration(execution, agentctl.AgentEvent{
		Type:             "plan",
		PromptGeneration: 1,
	}, newGeneration)
	streamEvents := eventBus.getStreamEvents()
	if len(streamEvents) != 1 {
		t.Fatalf("replacement startup published %d stream events, want 1", len(streamEvents))
	}
	if streamEvents[0].AttemptID != "attempt-new" {
		t.Fatalf("replacement stream attempt ID = %q, want attempt-new", streamEvents[0].AttemptID)
	}
	if streamEvents[0].SessionSettingsSourceGeneration != newGeneration {
		t.Fatalf("replacement stream source generation = %d, want %d",
			streamEvents[0].SessionSettingsSourceGeneration, newGeneration)
	}
}

func TestBindResumeAttemptCarriesIdentityAcrossAdoptedStartupCallbacks(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-adopted", "task-1", "session-1")
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	startupGeneration := execution.beginStartupAttempt()
	if err := mgr.BindResumeAttempt(context.Background(), execution.SessionID, "attempt-adopted"); err != nil {
		t.Fatalf("bind resume attempt: %v", err)
	}

	// The existing stream keeps its captured generation, but its events must be
	// attributed to the recovery attempt that adopted that generation.
	mgr.handleAgentEventWithStartupGeneration(execution, agentctl.AgentEvent{
		Type:             "plan",
		PromptGeneration: 1,
	}, startupGeneration)
	streamEvents := eventBus.getStreamEvents()
	if len(streamEvents) != 1 {
		t.Fatalf("adopted startup published %d stream events, want 1", len(streamEvents))
	}
	if streamEvents[0].AttemptID != "attempt-adopted" {
		t.Fatalf("adopted stream attempt ID = %q, want attempt-adopted", streamEvents[0].AttemptID)
	}

	mgr.eventPublisher.PublishAgentEvent(context.Background(), events.AgentBootReady, execution)
	var lifecycleEvent AgentEventPayload
	found := false
	eventBus.mu.Lock()
	for _, published := range eventBus.PublishedEvents {
		if published.Event.Type != events.AgentBootReady {
			continue
		}
		lifecycleEvent, found = published.Event.Data.(AgentEventPayload)
		break
	}
	eventBus.mu.Unlock()
	if !found {
		t.Fatal("adopted startup did not publish an agent.boot_ready payload")
	}
	if lifecycleEvent.AttemptID != "attempt-adopted" {
		t.Fatalf("adopted lifecycle attempt ID = %q, want attempt-adopted", lifecycleEvent.AttemptID)
	}
}

func TestMarkBootReadyRejectsStaleStartupGeneration(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-boot-stale", "task-1", "session-1")
	execution.Status = v1.AgentStatusStarting
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	oldGeneration := execution.beginStartupAttemptWithID("attempt-old")
	execution.beginStartupAttemptWithID("attempt-new")

	err := mgr.markBootReadyForStartup(context.Background(), execution.ID, oldGeneration)
	if err == nil {
		t.Fatal("stale boot-ready callback succeeded")
	}
	got, _ := mgr.GetExecution(execution.ID)
	if got.Status != v1.AgentStatusStarting {
		t.Fatalf("status after stale boot-ready = %q, want %q", got.Status, v1.AgentStatusStarting)
	}
	if containsSubject(publishedSubjects(eventBus), events.AgentBootReady) {
		t.Fatal("stale boot-ready callback published an event")
	}
}

func TestStartupCallbackLeasePreventsReplacementDuringMutation(t *testing.T) {
	mgr, tracked := createTestManagerWithTracking()
	blocking := &blockingStartupEventBus{
		MockEventBusWithTracking: tracked,
		entered:                  make(chan struct{}),
		release:                  make(chan struct{}),
	}
	mgr.eventPublisher = NewEventPublisher(blocking, newTestLogger())
	execution := createTestExecution("exec-lease", "task-1", "session-1")
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	oldGeneration := execution.beginStartupAttemptWithID("attempt-old")

	eventDone := make(chan struct{})
	go func() {
		mgr.handleAgentEventWithStartupGeneration(execution, agentctl.AgentEvent{Type: "plan"}, oldGeneration)
		close(eventDone)
	}()
	select {
	case <-blocking.entered:
	case <-time.After(time.Second):
		t.Fatal("startup callback did not reach its publication barrier")
	}

	replacementDone := make(chan struct{})
	go func() {
		execution.beginStartupAttemptWithID("attempt-new")
		close(replacementDone)
	}()
	select {
	case <-replacementDone:
		t.Fatal("replacement advanced startup generation while the old callback still held its lease")
	case <-time.After(50 * time.Millisecond):
	}

	close(blocking.release)
	select {
	case <-eventDone:
	case <-time.After(time.Second):
		t.Fatal("startup callback did not finish after its barrier was released")
	}
	select {
	case <-replacementDone:
	case <-time.After(time.Second):
		t.Fatal("replacement did not advance after the old callback completed")
	}
}

func TestStartupDisconnectLeasePreventsReplacementDuringMutation(t *testing.T) {
	mgr, tracked := createTestManagerWithTracking()
	blocking := &blockingStartupEventBus{
		MockEventBusWithTracking: tracked,
		entered:                  make(chan struct{}),
		release:                  make(chan struct{}),
	}
	mgr.eventPublisher = NewEventPublisher(blocking, newTestLogger())
	execution := createTestExecution("exec-disconnect-lease", "task-1", "session-1")
	execution.setSessionInitialized(true)
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	oldGeneration := execution.beginStartupAttemptWithID("attempt-old")

	disconnectDone := make(chan struct{})
	go func() {
		mgr.handleStreamDisconnectWithStartupGeneration(
			execution, errors.New("stream lost"), 0, oldGeneration,
		)
		close(disconnectDone)
	}()
	select {
	case <-blocking.entered:
	case <-time.After(time.Second):
		t.Fatal("startup disconnect did not reach its publication barrier")
	}

	replacementDone := make(chan struct{})
	go func() {
		execution.beginStartupAttemptWithID("attempt-new")
		close(replacementDone)
	}()
	select {
	case <-replacementDone:
		t.Fatal("replacement advanced startup generation while disconnect mutation was leased")
	case <-time.After(50 * time.Millisecond):
	}

	close(blocking.release)
	select {
	case <-disconnectDone:
	case <-time.After(time.Second):
		t.Fatal("startup disconnect did not finish after its barrier was released")
	}
	select {
	case <-replacementDone:
	case <-time.After(time.Second):
		t.Fatal("replacement did not advance after disconnect mutation completed")
	}
}

func TestStartupGenerationCapturesAttemptIDForReusedExecutionMessageChunk(t *testing.T) {
	mgr, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-message-reused", "task-1", "session-1")
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	oldGeneration := execution.beginStartupAttemptWithID("attempt-old")
	newGeneration := execution.beginStartupAttemptWithID("attempt-new")

	mgr.handleAgentEventWithStartupGeneration(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk,
		Text: "old\n",
	}, oldGeneration)
	if got := len(eventBus.getStreamEvents()); got != 0 {
		t.Fatalf("stale message callback published %d stream events", got)
	}

	mgr.handleAgentEventWithStartupGeneration(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk,
		Text: "replacement\n",
	}, newGeneration)
	streamEvents := eventBus.getStreamEvents()
	if len(streamEvents) != 2 {
		t.Fatalf("replacement message callback published %d stream events, want original evidence and transcript projection", len(streamEvents))
	}
	if streamEvents[0].Data.Type != streams.EventTypeMessageChunk || streamEvents[0].Data.Text != "replacement\n" {
		t.Fatalf("original evidence = %+v, want replacement message_chunk", streamEvents[0].Data)
	}
	if streamEvents[1].Data.Type != "message_streaming" {
		t.Fatalf("transcript projection = %+v, want message_streaming", streamEvents[1].Data)
	}
	for _, event := range streamEvents {
		if event.AttemptID != "attempt-new" {
			t.Fatalf("message stream attempt ID = %q, want attempt-new", event.AttemptID)
		}
	}
}

func TestReplayedStartupCompletionKeepsItsProcessGeneration(t *testing.T) {
	for _, tc := range []struct {
		name       string
		generation any
		stale      bool
	}{
		{name: "retired JSON process", generation: float64(1), stale: true},
		{name: "retired native process", generation: uint64(1), stale: true},
		{name: "current process", generation: uint64(2)},
		{name: "unknown process"},
		{name: "future process", generation: uint64(3)},
		{name: "malformed process", generation: "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newRestartMockAgentctlServer(t, false, false)
			t.Cleanup(mock.server.Close)
			client := createTestClient(t, mock.server.URL)
			t.Cleanup(client.Close)
			for range 2 {
				_, err := client.Start(context.Background())
				if err != nil {
					t.Fatal(err)
				}
			}
			if client.ProcessGeneration() != 2 {
				t.Fatalf("client process generation = %d, want actual replacement 2", client.ProcessGeneration())
			}
			mgr, eventBus := createTestManagerWithTracking()
			execution := createTestExecution("exec-retry", "task", "session")
			execution.agentctl = client
			execution.setSessionInitialized(true)
			execution.beginStartupAttempt()
			generation := execution.beginStartupAttempt()
			if err := mgr.executionStore.Add(execution); err != nil {
				t.Fatal(err)
			}
			mgr.handleAgentEventWithStartupGeneration(execution, agentctl.AgentEvent{
				Type: streams.EventTypeComplete, Error: "first child exited", Data: map[string]any{"is_error": true, "process_generation": tc.generation},
			}, generation)
			failed := containsSubject(publishedSubjects(eventBus), events.AgentFailed)
			if tc.stale {
				if execution.Status != v1.AgentStatusRunning || failed {
					t.Fatalf("retired process mutated replacement: status=%s failed=%t", execution.Status, failed)
				}
				select {
				case signal := <-execution.promptDoneCh:
					t.Fatalf("retired process signaled replacement prompt: %+v", signal)
				default:
				}
			} else if !failed {
				t.Fatal("a failure without proof of a retired process must retain its current handling")
			}
		})
	}
}
