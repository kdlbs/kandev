package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-WAKEUP-HOLD-001.2
func TestWakeupHold_BuffersRetiringWakeupWithoutPublishing(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-held-wakeup", "task-held-wakeup", "session-held-wakeup")
	execution.Status = v1.AgentStatusReady
	execution.wakeupHold = &models.WakeupHold{
		Revision: "hold-1",
		State:    models.WakeupHoldStateHeld,
	}
	execution.wakeupHoldLoaded = true
	execution.wakeupHoldRetiring = true
	require.NoError(t, manager.executionStore.Add(execution))

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:      streams.EventTypeMessageChunk,
		SessionID: execution.SessionID,
		Text:      "unexpected wakeup",
	})

	require.Equal(t, v1.AgentStatusReady, execution.Status)
	require.Empty(t, eventBus.getStreamEvents())
	require.Len(t, execution.wakeupHoldEvents, 1)
	require.Equal(t, "unexpected wakeup", execution.wakeupHoldEvents[0].event.Text)
}

func TestWakeupHold_PermissionParentDoesNotAffectGuard(t *testing.T) {
	manager, _ := createTestManagerWithTracking()
	guard := func(parent string) [2]bool {
		execution := createTestExecution("exec-held-permission", "task-held-permission", "session-held-permission")
		execution.wakeupHold = &models.WakeupHold{Revision: "hold-permission", State: models.WakeupHoldStateHeld}
		execution.wakeupHoldLoaded = true
		execution.wakeupHoldRetiring = true
		blocked, historyOnly := manager.guardHeldWakeup(execution, agentctl.AgentEvent{
			Type: streams.EventTypePermissionRequest, PermissionParentToolCallID: parent,
		}, true, "")
		return [2]bool{blocked, historyOnly}
	}

	withoutParent := guard("")
	withParent := guard("parent-tool")
	require.Equal(t, withoutParent, withParent)
}

type wakeupHoldCanonicalDeliveryRepository struct {
	recordingAgentDeliveryRepository
	canonicalCalls int
	combinedCalls  int
}

func (r *wakeupHoldCanonicalDeliveryRepository) ProjectCanonicalAgentDeliveryEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ *models.AgentDeliveryEffect,
) (models.CanonicalAgentDeliveryProjectionResult, error) {
	r.canonicalCalls++
	r.projected = append(r.projected, event)
	return models.CanonicalAgentDeliveryProjectionResult{CanonicalMessageID: "canonical-message"}, nil
}

func (r *wakeupHoldCanonicalDeliveryRepository) ReceiveAndProjectCanonicalAgentDeliveryEvents(
	_ context.Context,
	events []*models.AgentDeliveryEvent,
	_ []*models.AgentDeliveryEffect,
	_ int64,
) ([]models.CanonicalAgentDeliveryProjectionResult, error) {
	r.combinedCalls++
	r.canonicalCalls++
	r.projected = append(r.projected, events...)
	results := make([]models.CanonicalAgentDeliveryProjectionResult, len(events))
	for index := range results {
		results[index] = models.CanonicalAgentDeliveryProjectionResult{CanonicalMessageID: "canonical-message"}
	}
	return results, nil
}

func TestWakeupHold_SuppressesCanonicalProjectionBeforePersistingHeldEvent(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-held-canonical-event", "task-held-canonical-event", "session-held-canonical-event")
	execution.Status = v1.AgentStatusReady
	execution.DeliveryMode = DurableDeliveryV1
	execution.DeliveryStreamID = "held-stream"
	execution.DeliveryIncarnationID = "held-incarnation"
	execution.DeliveryHarnessGeneration = 1
	execution.wakeupHold = &models.WakeupHold{Revision: "hold-canonical", State: models.WakeupHoldStateHeld}
	execution.wakeupHoldLoaded = true
	execution.wakeupHoldRetiring = true
	require.NoError(t, manager.executionStore.Add(execution))

	repository := &wakeupHoldCanonicalDeliveryRepository{}
	manager.SetAgentDeliveryRepository(repository)

	event := agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "blocked wakeup",
		PromptGeneration: 7, DeliveryStreamID: execution.DeliveryStreamID,
		DeliveryIncarnationID: execution.DeliveryIncarnationID, DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration,
		DeliverySequence: 1,
	}
	durable := durableAgentEvent(execution, event)
	err := manager.streamManager.commitPreparedAgentEvents(context.Background(), execution,
		[]preparedAgentEvent{{event: event, durableEvent: durable, receiptDeferred: true}},
		repository, nil, execution.startupAttemptSnapshot(), nil)
	require.NoError(t, err)

	require.Equal(t, 0, repository.canonicalCalls, "held output must not create a transcript turn")
	require.Zero(t, repository.combinedCalls, "held output must bypass combined canonical projection")
	require.Len(t, repository.received, 1, "the durable inbox event must be admitted")
	require.Len(t, repository.projected, 1, "the durable inbox event must still advance")
	require.Len(t, execution.wakeupHoldEvents, 1)
	require.Empty(t, eventBus.getStreamEvents(), "blocked text must not be published")

	manager.replayWakeupHoldRetirement(execution)
	events := eventBus.getStreamEvents()
	require.Len(t, events, 1, "an unconfirmed retirement must replay the buffered output")
	require.Equal(t, "blocked wakeup", events[0].Data.Text)
}

func TestWakeupHold_SuppressesCanonicalProjectionForRetiredRuntime(t *testing.T) {
	owner, retiredBinding, _ := replaceTestRuntime(t)
	manager, eventBus := createTestManagerWithTracking()
	manager.SetRuntimeOwner(owner)
	execution := createTestExecution("exec-retired-canonical-event", "task-retired-canonical-event", "session-retired-canonical-event")
	execution.Status = v1.AgentStatusReady
	execution.runtimeEpoch = retiredBinding.Epoch()
	execution.DeliveryMode = DurableDeliveryV1
	execution.DeliveryStreamID = "retired-stream:g1"
	execution.DeliveryIncarnationID = "retired-incarnation"
	execution.DeliveryHarnessGeneration = 1
	execution.wakeupHold = &models.WakeupHold{Revision: "hold-retired", State: models.WakeupHoldStateHeld}
	execution.wakeupHoldLoaded = true
	require.NoError(t, manager.executionStore.Add(execution))

	repository := &wakeupHoldCanonicalDeliveryRepository{}
	manager.SetAgentDeliveryRepository(repository)
	event := agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "late retired-runtime output",
		DeliveryStreamID: execution.DeliveryStreamID, DeliveryIncarnationID: execution.DeliveryIncarnationID,
		DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration, DeliverySequence: 1,
	}
	durable := durableAgentEvent(execution, event)
	err := manager.streamManager.commitPreparedAgentEvents(context.Background(), execution,
		[]preparedAgentEvent{{event: event, durableEvent: durable, receiptDeferred: true}},
		repository, nil, execution.startupAttemptSnapshot(), nil)
	require.NoError(t, err)

	require.Zero(t, repository.canonicalCalls, "retired-runtime output must not create a transcript turn")
	require.Zero(t, repository.combinedCalls, "retired-runtime output must bypass combined canonical projection")
	require.Len(t, repository.projected, 1, "the durable inbox event must still advance")
	require.Empty(t, eventBus.getStreamEvents(), "retired-runtime output must not be published")
}

func TestWakeupHold_SuppressesCanonicalProjectionFromRetiredStartupAttempt(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution(
		"exec-retired-startup-event", "task-retired-startup-event", "session-retired-startup-event",
	)
	execution.Status = v1.AgentStatusReady
	execution.DeliveryMode = DurableDeliveryV1
	execution.DeliveryStreamID = "retired-startup-stream"
	execution.DeliveryIncarnationID = "retired-startup-incarnation"
	execution.DeliveryHarnessGeneration = 1
	execution.wakeupHold = &models.WakeupHold{
		Revision: "hold-retired-startup", State: models.WakeupHoldStateBlocked,
	}
	execution.wakeupHoldLoaded = true
	retiredStartupGeneration := execution.beginStartupAttempt()
	execution.beginStartupAttempt()
	require.NoError(t, manager.executionStore.Add(execution))

	repository := &wakeupHoldCanonicalDeliveryRepository{}
	manager.SetAgentDeliveryRepository(repository)
	event := agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID,
		Text: "late output from a retired startup", PromptGeneration: 1,
		DeliveryStreamID:          execution.DeliveryStreamID,
		DeliveryIncarnationID:     execution.DeliveryIncarnationID,
		DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration,
		DeliverySequence:          1,
	}
	durable := durableAgentEvent(execution, event)
	err := manager.streamManager.commitPreparedAgentEvents(context.Background(), execution,
		[]preparedAgentEvent{{event: event, durableEvent: durable, receiptDeferred: true}},
		repository, nil, retiredStartupGeneration, nil)
	require.NoError(t, err)

	require.Zero(t, repository.canonicalCalls, "retired startup output must not create a transcript turn")
	require.Zero(t, repository.combinedCalls, "retired startup output must bypass canonical batch projection")
	require.Len(t, repository.projected, 1, "the durable inbox event must still advance")
	require.Empty(t, eventBus.getStreamEvents(), "retired startup output must not be published")
}

func TestCanonicalProjectionWithoutWakeupHoldPreservesRetainedOutput(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "retired runtime epoch"},
		{name: "retired process"},
		{name: "stale startup attempt"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			manager, _ := createTestManagerWithTracking()
			execution := createTestExecution(
				"exec-no-hold-retained",
				"task-no-hold-retained", "session-no-hold-retained",
			)
			execution.Status = v1.AgentStatusReady
			execution.DeliveryMode = DurableDeliveryV1
			execution.DeliveryStreamID = "no-hold-retained-stream"
			execution.DeliveryIncarnationID = "no-hold-retained-incarnation"
			execution.DeliveryHarnessGeneration = 1
			var startupGeneration uint64
			var eventData map[string]any
			switch testCase.name {
			case "retired runtime epoch":
				owner, retiredBinding, _ := replaceTestRuntime(t)
				manager.SetRuntimeOwner(owner)
				execution.runtimeEpoch = retiredBinding.Epoch()
			case "retired process":
				eventData = map[string]any{"process_manager_id": "retired-manager"}
			case "stale startup attempt":
				startupGeneration = execution.beginStartupAttempt()
				execution.beginStartupAttempt()
			}
			require.NoError(t, manager.executionStore.Add(execution))
			repository := &wakeupHoldCanonicalDeliveryRepository{}
			manager.SetAgentDeliveryRepository(repository)
			event := agentctl.AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID,
				Text: "retained output remains visible without a hold", PromptGeneration: 1,
				Data: eventData, DeliveryStreamID: execution.DeliveryStreamID,
				DeliveryIncarnationID:     execution.DeliveryIncarnationID,
				DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration, DeliverySequence: 1,
			}
			durable := durableAgentEvent(execution, event)
			if startupGeneration == 0 {
				startupGeneration = execution.startupAttemptSnapshot()
			}
			require.NoError(t, manager.streamManager.commitPreparedAgentEvents(
				context.Background(), execution,
				[]preparedAgentEvent{{event: event, durableEvent: durable, receiptDeferred: true}},
				repository, nil, startupGeneration, nil,
			))
			require.Equal(t, 1, repository.canonicalCalls, "retained output without a hold stays in transcript history")
			require.Equal(t, 1, repository.combinedCalls)
			require.Len(t, repository.projected, 1)
		})
	}
}

func TestWakeupHold_BlocksCanonicalProjectionForUnownedWakeup(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-held-history-event", "task-held-history-event", "session-held-history-event")
	execution.Status = v1.AgentStatusRunning
	execution.DeliveryMode = DurableDeliveryV1
	execution.DeliveryStreamID = "held-history-stream"
	execution.DeliveryIncarnationID = "held-history-incarnation"
	execution.DeliveryHarnessGeneration = 1
	execution.wakeupHold = &models.WakeupHold{Revision: "hold-unowned-wakeup", State: models.WakeupHoldStateBlocked}
	execution.wakeupHoldLoaded = true
	require.NoError(t, manager.executionStore.Add(execution))

	repository := &wakeupHoldCanonicalDeliveryRepository{}
	manager.SetAgentDeliveryRepository(repository)
	event := agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "blocked wakeup",
		PromptGeneration: 0, DeliveryStreamID: execution.DeliveryStreamID,
		DeliveryIncarnationID: execution.DeliveryIncarnationID, DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration,
		DeliverySequence: 1,
	}
	durable := durableAgentEvent(execution, event)
	err := manager.streamManager.commitPreparedAgentEvents(context.Background(), execution,
		[]preparedAgentEvent{{event: event, durableEvent: durable, receiptDeferred: true}},
		repository, nil, execution.startupAttemptSnapshot(), nil)
	require.NoError(t, err)

	require.Zero(t, repository.canonicalCalls, "an unowned wakeup must not create a transcript turn")
	require.Zero(t, repository.combinedCalls, "an unowned wakeup must bypass combined canonical projection")
	require.Len(t, repository.received, 1, "the durable inbox event must be admitted")
	require.Len(t, repository.projected, 1, "the durable inbox event must still advance")
	require.Empty(t, eventBus.getStreamEvents(), "blocked text must not be published")
}

// @covers AC-AGENTS-WAKEUP-HOLD-001.6
func TestWakeupHold_PublishesLateOutputAsHistoryWhileAgentIsRunning(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-held-wakeup-running", "task-held-wakeup-running", "session-held-wakeup-running")
	execution.Status = v1.AgentStatusRunning
	execution.wakeupHold = &models.WakeupHold{
		Revision: "hold-arming-running",
		State:    models.WakeupHoldStateArming,
	}
	execution.wakeupHoldLoaded = true
	require.NoError(t, manager.executionStore.Add(execution))
	_, _, epochBefore, lastActivityBefore, err := manager.GetPromptActivityForSession(
		context.Background(), execution.SessionID,
	)
	require.NoError(t, err)

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "late stopped-turn output",
	})

	events := eventBus.getStreamEvents()
	require.Len(t, events, 1)
	require.Equal(t, streams.EventTypeMessageChunk, events[0].Data.Type)
	require.Equal(t, "late stopped-turn output", events[0].Data.Text)
	require.Equal(t, v1.AgentStatusRunning, execution.Status)
	_, _, epochAfter, lastActivityAfter, err := manager.GetPromptActivityForSession(
		context.Background(), execution.SessionID,
	)
	require.NoError(t, err)
	require.Equal(t, epochBefore, epochAfter)
	require.Equal(t, lastActivityBefore, lastActivityAfter)
}

type wakeupHoldStoreStub struct {
	mu               sync.Mutex
	session          *models.TaskSession
	latestManualStop string
	casError         error
	casStarted       chan struct{}
	casRelease       chan struct{}
	casOnce          sync.Once
	casCalls         int
}

func (s *wakeupHoldStoreStub) GetTaskSession(_ context.Context, sessionID string) (*models.TaskSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil || s.session.ID != sessionID {
		return nil, nil
	}
	copySession := *s.session
	copySession.Metadata = make(map[string]interface{}, len(s.session.Metadata))
	for key, value := range s.session.Metadata {
		copySession.Metadata[key] = value
	}
	return &copySession, nil
}

func (s *wakeupHoldStoreStub) SetSessionMetadataKeyIfAbsent(
	_ context.Context, sessionID, key string, value any,
) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil || s.session.ID != sessionID {
		return false, nil
	}
	if _, exists := s.session.Metadata[key]; exists {
		return false, nil
	}
	s.session.Metadata[key] = value
	return true, nil
}

func (s *wakeupHoldStoreStub) SetSessionMetadataKeyIfJSONValue(
	_ context.Context, sessionID, key string, expected, value any,
) (bool, error) {
	if s.casStarted != nil {
		s.casOnce.Do(func() { close(s.casStarted) })
		<-s.casRelease
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.casCalls++
	if s.casError != nil {
		return false, s.casError
	}
	if s.session == nil || s.session.ID != sessionID {
		return false, nil
	}
	actualJSON, actualErr := json.Marshal(s.session.Metadata[key])
	expectedJSON, expectedErr := json.Marshal(expected)
	if actualErr != nil || expectedErr != nil || string(actualJSON) != string(expectedJSON) {
		return false, nil
	}
	if value == nil {
		delete(s.session.Metadata, key)
	} else {
		s.session.Metadata[key] = value
	}
	return true, nil
}

func (s *wakeupHoldStoreStub) casCallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.casCalls
}

func (s *wakeupHoldStoreStub) hold() *models.WakeupHold {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, exists := s.session.Metadata[models.SessionMetaKeyWakeupHold]
	if !exists || raw == nil {
		return nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var hold models.WakeupHold
	if err := json.Unmarshal(encoded, &hold); err != nil {
		return nil
	}
	return &hold
}

func (s *wakeupHoldStoreStub) LatestManualStop(context.Context, string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latestManualStop, nil
}

func TestWakeupHold_ReconcilesArmingStateOnRestart(t *testing.T) {
	for _, testCase := range []struct {
		name         string
		sessionState models.TaskSessionState
		wantHold     bool
	}{
		{name: "Stop settled", sessionState: models.TaskSessionStateWaitingForInput, wantHold: true},
		{name: "Stop did not settle", sessionState: models.TaskSessionStateRunning, wantHold: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			manager, _ := createTestManagerWithTracking()
			execution := createTestExecution("exec-recover-hold", "task-recover-hold", "session-recover-hold")
			require.NoError(t, manager.executionStore.Add(execution))
			hold := &models.WakeupHold{
				Revision: "hold-recovery", State: models.WakeupHoldStateArming, TurnStartedAt: time.Now().UTC(),
			}
			store := &wakeupHoldStoreStub{session: &models.TaskSession{
				ID: execution.SessionID, TaskID: execution.TaskID, State: testCase.sessionState,
				Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
			}}
			manager.SetWakeupHoldStore(store)
			manager.ensureWakeupHoldLoaded(execution)

			persisted := store.hold()
			if testCase.wantHold {
				require.NotNil(t, persisted)
				require.Equal(t, models.WakeupHoldStateHeld, persisted.State)
				require.Equal(t, models.WakeupHoldStateHeld, execution.wakeupHold.State)
				return
			}
			require.Nil(t, persisted)
			require.Nil(t, execution.wakeupHold)
		})
	}
}

func TestWakeupHold_MigratesLatestLegacyOpenCodePause(t *testing.T) {
	manager, _ := createTestManagerWithTracking()
	execution := createTestExecution("exec-legacy-hold", "task-legacy-hold", "session-legacy-hold")
	require.NoError(t, manager.executionStore.Add(execution))
	store := &wakeupHoldStoreStub{
		latestManualStop: "stop-legacy",
		session: &models.TaskSession{
			ID: execution.SessionID, TaskID: execution.TaskID, State: models.TaskSessionStateWaitingForInput,
			Metadata: map[string]interface{}{
				models.OpenCodeWakeupMetadataKey: map[string]interface{}{
					"stop": "stop-legacy", "mode": "paused",
				},
			},
		},
	}
	manager.SetWakeupHoldStore(store)
	manager.ensureWakeupHoldLoaded(execution)

	persisted := store.hold()
	require.NotNil(t, persisted)
	require.Equal(t, "legacy-stop-legacy", persisted.Revision)
	require.Equal(t, models.WakeupHoldStateHeld, persisted.State)
}

func TestWakeupHold_BlocksAndPersistsUnexpectedWakeup(t *testing.T) {
	manager, eventBus, mock, execution := newWakeupHoldRetirementFixture(t)
	store := &wakeupHoldStoreStub{session: &models.TaskSession{
		ID: "session-held-wakeup", TaskID: "task-held-wakeup",
		State: models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyWakeupHold: &models.WakeupHold{
				Revision: "hold-wakeup", State: models.WakeupHoldStateHeld, TurnStartedAt: time.Now().Add(-time.Minute),
			},
		},
	}}
	manager.SetWakeupHoldStore(store)
	manager.ensureWakeupHoldLoaded(execution)

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "unexpected wakeup",
	})

	blocked := false
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		hold := store.hold()
		if hold != nil && hold.State == models.WakeupHoldStateBlocked {
			blocked = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !blocked {
		execution.wakeupHoldMu.Lock()
		liveHold := cloneWakeupHold(execution.wakeupHold)
		retiring := execution.wakeupHoldRetiring
		buffered := len(execution.wakeupHoldEvents)
		execution.wakeupHoldMu.Unlock()
		t.Fatalf("wakeup was not blocked: stored=%#v live=%#v retiring=%t buffered=%d stop=%v",
			store.hold(), liveHold, retiring, buffered, mockHTTPLog(t, mock))
	}
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop")
	require.Equal(t, v1.AgentStatusReady, execution.Status)
	require.Empty(t, eventBus.getStreamEvents())
	require.NotNil(t, store.hold().Blocked)
	execution.wakeupHoldMu.Lock()
	bufferedEvents := len(execution.wakeupHoldEvents)
	execution.wakeupHoldMu.Unlock()
	require.Zero(t, bufferedEvents)
}

func TestWakeupHold_ConfirmedExitRemainsRetiredAfterBlockedWriteFailure(t *testing.T) {
	for _, mode := range []string{"write error", "Allow wins compare-and-set"} {
		t.Run(mode, func(t *testing.T) {
			manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusReady, nil)
			manager.profileResolver = agentStartedProfileResolver{nativeResume: true}
			mockHTTPStopState(t, mock, "running")

			hold := &models.WakeupHold{
				Revision: "hold-write-failure", State: models.WakeupHoldStateHeld,
				TurnStartedAt: time.Now().Add(-time.Minute),
			}
			store := &wakeupHoldStoreStub{
				session: &models.TaskSession{
					ID: execution.SessionID, TaskID: execution.TaskID,
					State:    models.TaskSessionStateWaitingForInput,
					Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
				},
				casStarted: make(chan struct{}),
				casRelease: make(chan struct{}),
			}
			if mode == "write error" {
				store.casError = errors.New("metadata store unavailable")
				close(store.casRelease)
			}
			manager.SetWakeupHoldStore(store)
			execution.wakeupHold = cloneWakeupHold(hold)
			execution.wakeupHoldLoaded = true

			manager.handleAgentEvent(execution, agentctl.AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "blocked output",
			})

			select {
			case <-store.casStarted:
			case <-time.After(time.Second):
				t.Fatal("blocked-wakeup metadata write did not start")
			}
			if mode == "Allow wins compare-and-set" {
				store.mu.Lock()
				delete(store.session.Metadata, models.SessionMetaKeyWakeupHold)
				store.mu.Unlock()
				manager.SetWakeupHold(execution.SessionID, nil)
				close(store.casRelease)
			}

			retirementFinished := func() bool {
				execution.wakeupHoldMu.Lock()
				defer execution.wakeupHoldMu.Unlock()
				return !execution.wakeupHoldRetiring
			}
			require.Eventually(t, func() bool {
				return store.casCallCount() > 0 && retirementFinished()
			}, time.Second, time.Millisecond)
			require.Contains(t, mockHTTPLog(t, mock), "agent-stop")
			require.True(t, execution.agentStartedTurnRetired.Load(),
				"confirmed process exit must remain recorded after metadata failure")
			if mode == "write error" {
				store.mu.Lock()
				store.casError = nil
				store.mu.Unlock()
				manager.SetWakeupHold(execution.SessionID, hold)
				require.Eventually(t, func() bool {
					persisted := store.hold()
					return persisted != nil && persisted.State == models.WakeupHoldStateBlocked
				}, time.Second, time.Millisecond, "a later hold update must retry the blocked-state write")
				require.True(t, execution.agentStartedTurnRetired.Load(),
					"retrying blocked metadata must not clear retired process state")
			}

			result, err := manager.PromptAgent(context.Background(), execution.ID, "continue", nil, true)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.False(t, execution.agentStartedTurnRetired.Load(),
				"successful resume clears retired state")
			count := func(values []string, expected string) int {
				total := 0
				for _, value := range values {
					if value == expected {
						total++
					}
				}
				return total
			}
			require.Equal(t, 1, count(mockHTTPLog(t, mock), "start"))
			require.Equal(t, 1, count(mockActionLog(t, mock), "agent.prompt"))
		})
	}
}

// @covers AC-AGENTS-WAKEUP-HOLD-002.1
func TestWakeupHold_BlocksLateOutputFromCompletedPromptGeneration(t *testing.T) {
	manager, eventBus, mock, execution := newWakeupHoldRetirementFixture(t)
	require.NoError(t, manager.executionStore.WithPromptLifecycleLock(execution.ID, func(current *AgentExecution) {
		current.promptGeneration = 1
		current.dispatchedPromptGeneration = 1
		current.promptCompletionGeneration = 1
	}))
	hold := &models.WakeupHold{
		Revision: "hold-completed-generation", State: models.WakeupHoldStateHeld,
		TurnStartedAt: time.Now().Add(-time.Minute),
	}
	store := &wakeupHoldStoreStub{session: &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID,
		State:    models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
	}}
	manager.SetWakeupHoldStore(store)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID,
		PromptGeneration: 1, Text: "late output from the stopped turn",
	})

	require.Eventually(t, func() bool {
		persisted := store.hold()
		return persisted != nil && persisted.State == models.WakeupHoldStateBlocked
	}, time.Second, time.Millisecond)
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop")
	require.Empty(t, eventBus.getStreamEvents())
}

func TestWakeupHold_AllowBeforeRetirementReplaysBufferedOutput(t *testing.T) {
	manager, eventBus, mock, execution := newWakeupHoldRetirementFixture(t)
	hold := &models.WakeupHold{
		Revision: "hold-allow-before-retirement", State: models.WakeupHoldStateHeld,
		TurnStartedAt: time.Now().Add(-time.Minute),
	}
	store := &wakeupHoldStoreStub{session: &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID,
		State:    models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
	}}
	manager.SetWakeupHoldStore(store)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true
	execution.remoteInstanceLifecycleMu.Lock()

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "allowed wakeup output",
	})
	updated, err := store.SetSessionMetadataKeyIfJSONValue(
		context.Background(), execution.SessionID, models.SessionMetaKeyWakeupHold, hold, nil,
	)
	require.NoError(t, err)
	require.True(t, updated)
	manager.SetWakeupHold(execution.SessionID, nil)
	execution.remoteInstanceLifecycleMu.Unlock()

	require.Eventually(t, func() bool {
		for _, event := range eventBus.getStreamEvents() {
			if event.Data.Type == streams.EventTypeMessageChunk && event.Data.Text == "allowed wakeup output" {
				return true
			}
		}
		return false
	}, time.Second, time.Millisecond, "released wakeup output should be replayed")
	require.False(t, execution.agentStartedTurnRetired.Load())
	execution.wakeupHoldMu.Lock()
	require.False(t, execution.wakeupHoldRetiring)
	execution.wakeupHoldMu.Unlock()
	require.NotContains(t, mockHTTPLog(t, mock), "agent-stop")
}

func TestWakeupHold_AllowDuringFailedRetirementReplaysBufferedOutput(t *testing.T) {
	manager, eventBus, mock, execution := newWakeupHoldRetirementFixture(t)
	hold := &models.WakeupHold{
		Revision: "hold-allow-during-retirement", State: models.WakeupHoldStateHeld,
		TurnStartedAt: time.Now().Add(-time.Minute),
	}
	store := &wakeupHoldStoreStub{session: &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID,
		State:    models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
	}}
	manager.SetWakeupHoldStore(store)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true
	mockHTTPStopFailure(t, mock)
	stopStarted := make(chan struct{})
	stopGate := make(chan struct{})
	mock.mu.Lock()
	mock.stopAgentProcessStarted = stopStarted
	mock.stopAgentProcessGate = stopGate
	mock.mu.Unlock()

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "first allowed chunk",
	})
	select {
	case <-stopStarted:
	case <-time.After(time.Second):
		t.Fatal("agent stop did not start")
	}
	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "second allowed chunk",
	})
	updated, err := store.SetSessionMetadataKeyIfJSONValue(
		context.Background(), execution.SessionID, models.SessionMetaKeyWakeupHold, hold, nil,
	)
	require.NoError(t, err)
	require.True(t, updated)
	manager.SetWakeupHold(execution.SessionID, nil)
	close(stopGate)

	require.Eventually(t, func() bool {
		var messages []string
		for _, event := range eventBus.getStreamEvents() {
			if event.Data.Type == streams.EventTypeMessageChunk {
				messages = append(messages, event.Data.Text)
			}
		}
		return len(messages) == 2 &&
			messages[0] == "first allowed chunk" &&
			messages[1] == "second allowed chunk"
	}, time.Second, time.Millisecond, "failed retirement should replay output after Allow")
	require.False(t, execution.agentStartedTurnRetired.Load())
	execution.wakeupHoldMu.Lock()
	require.False(t, execution.wakeupHoldRetiring)
	execution.wakeupHoldMu.Unlock()
}

// @covers AC-AGENTS-WAKEUP-HOLD-002.5
func TestWakeupHold_UnconfirmedExitReplaysOutputAndReportsFailure(t *testing.T) {
	manager, eventBus, mock, execution := newWakeupHoldRetirementFixture(t)
	hold := &models.WakeupHold{
		Revision: "hold-unconfirmed", State: models.WakeupHoldStateHeld, TurnStartedAt: time.Now().Add(-time.Minute),
	}
	store := &wakeupHoldStoreStub{session: &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID,
		State:    models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
	}}
	manager.SetWakeupHoldStore(store)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true
	mockHTTPStopFailure(t, mock)

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID, Text: "unconfirmed output",
	})

	require.Eventually(t, func() bool {
		if store.hold() != nil {
			return false
		}
		var status v1.AgentStatus
		if err := manager.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			status = current.Status
		}); err != nil {
			return false
		}
		return status == v1.AgentStatusRunning
	}, time.Second, time.Millisecond)
	require.Eventually(t, func() bool {
		return len(eventBus.getStreamEvents()) > 0
	}, time.Second, time.Millisecond)

	events := eventBus.getStreamEvents()
	require.NotEmpty(t, events)
	require.Equal(t, streams.EventTypeMessageChunk, events[0].Data.Type)
	require.Equal(t, "unconfirmed output", events[0].Data.Text)
	require.Equal(t, streams.EventTypeWakeupHoldBlockFailed, events[len(events)-1].Data.Type)
	require.Equal(t, map[string]interface{}{"revision": hold.Revision}, events[len(events)-1].Data.Data)
}

func TestWakeupHold_RecordsNativeScheduledWakeupWithoutTurn(t *testing.T) {
	manager, eventBus, mock, execution := newWakeupHoldRetirementFixture(t)
	hold := &models.WakeupHold{
		Revision: "hold-schedule", State: models.WakeupHoldStateHeld, TurnStartedAt: time.Now().Add(-time.Minute),
	}
	store := &wakeupHoldStoreStub{session: &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID,
		State:    models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
	}}
	manager.SetWakeupHoldStore(store)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true

	event := agentctl.AgentEvent{Type: streams.EventTypeWakeupHoldBlocked, SessionID: execution.SessionID}
	manager.handleAgentEvent(execution, event)
	manager.handleAgentEvent(execution, event)

	persisted := store.hold()
	require.NotNil(t, persisted)
	require.Equal(t, models.WakeupHoldStateBlocked, persisted.State)
	require.NotNil(t, persisted.Blocked)
	require.Equal(t, "scheduled_prompt", persisted.Blocked.Cause)
	require.Empty(t, persisted.Blocked.Title)
	require.Empty(t, persisted.Blocked.WorkID)
	require.Empty(t, mockHTTPLog(t, mock))
	require.Empty(t, eventBus.getStreamEvents())
	require.Equal(t, v1.AgentStatusReady, execution.Status)
}

func newWakeupHoldRetirementFixture(t *testing.T) (*Manager, *MockEventBusWithTracking, *mockAgentServer, *AgentExecution) {
	t.Helper()
	manager, eventBus := createTestManagerWithTracking()
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	mockHTTPStopState(t, mock, "running")
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil))
	waitForWSConnected(t, mock)
	execution := createTestExecution("exec-held-wakeup", "task-held-wakeup", "session-held-wakeup")
	execution.AgentID = "custom-acp"
	execution.Status = v1.AgentStatusReady
	execution.agentctl = client
	execution.setACPSessionID("native-held-wakeup")
	execution.setSessionInitialized(true)
	execution.beginStartupAttempt()
	require.NoError(t, manager.executionStore.Add(execution))
	return manager, eventBus, mock, execution
}
