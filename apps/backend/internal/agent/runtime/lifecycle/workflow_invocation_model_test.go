package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4
func TestSetWorkflowInvocationIDKeepsModelSelectedBeforeItsEvent(t *testing.T) {
	initialState := workflowModelState("acp-session-1", "default", 1)
	selectedState := workflowModelState("acp-session-1", "opus", 2)
	reboundState := workflowModelState("acp-session-1", "default", 3)
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsSessionResume = true
	mock.loadModelState = initialState
	mock.resumeModelState = reboundState
	mock.setModelResult = &streams.ConfigurationResult{
		Requested: "opus", Effective: "opus", Confirmed: true, ModelState: selectedState,
	}
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: "auggie", Model: "default",
	}}
	mgr.SetMCPSelectionStateRepository(newSessionMCPStateFake())
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	_, err := client.Initialize(ctx, "kandev", "1")
	require.NoError(t, err)

	execution := newSessionMCPExecution(client)
	execution.setSessionInitialized(true)
	execution.SetModelState(cachedModelStateFromStream(initialState))
	require.NoError(t, mgr.executionStore.Add(execution))
	_, err = client.LoadSessionWithResult(ctx, execution.ACPSessionID(), nil, streams.SessionSettingsPolicyStrict)
	require.NoError(t, err)
	result, err := client.SetModelWithResult(ctx, "opus")
	require.NoError(t, err)
	require.True(t, result.Confirmed)
	require.Equal(t, "default", execution.GetModelState().CurrentModelID, "the session_models event is still queued")

	require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-model"))
	require.Equal(t, []string{"opus", "opus"}, mock.getSetModelIDs())

	// The event queued before the first bind now replaces the newer cached state.
	execution.SetModelState(cachedModelStateFromStream(initialState))
	mock.mu.Lock()
	mock.setModelResult.ModelState = workflowModelState("acp-session-1", "opus", 6)
	mock.resumeModelState = workflowModelState("acp-session-1", "default", 5)
	mock.mu.Unlock()
	_, err = client.SetModelWithResult(ctx, "opus")
	require.NoError(t, err)
	require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-after-stale-event"))
	require.Equal(t, []string{"opus", "opus", "opus", "opus"}, mock.getSetModelIDs())
}

// @covers AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4
func TestSetWorkflowInvocationIDAfterReadoptionUsesReattachedModelCatalog(t *testing.T) {
	for _, tc := range []struct {
		name         string
		resume, load bool
	}{
		{name: "in place resume", resume: true},
		{name: "fresh process load", load: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := workflowModelState("acp-session-1", "default", 3)
			mock := newRestartMockAgentctlServer(t, false, false)
			mock.supportsSessionResume = tc.resume
			mock.supportsSessionLoad = tc.load
			mock.workflowEndpointConnected = true
			mock.resumeModelState = catalog
			mock.loadModelState = catalog
			mgr, execution, ctx := readyReadoptedExecution(t, mock, "auggie")
			mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
				ProfileID: "profile-1", AgentName: "auggie", Model: "opus",
			}}
			_, err := execution.currentAgentCtlClient().Initialize(ctx, "kandev", "1")
			require.NoError(t, err)

			eventBus := trackSessionWarnings(mgr)
			require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-readopted-model"))
			require.Equal(t, []string{"opus"}, mock.getSetModelIDs())
			requireNoModelSelectionWarning(t, eventBus)
			require.Equal(t, "turn-readopted-model", execution.workflowInvocationAttachedID())
		})
	}
}

// @covers AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4
func TestNewestSessionModelState(t *testing.T) {
	cache := workflowModelState("acp-session-1", "default", 5)
	for _, tc := range []struct {
		name        string
		clientState *streams.SessionModelState
		wantModelID string
	}{
		{name: "no client state", wantModelID: "default"},
		{name: "another native conversation", clientState: workflowModelState("other-session", "opus", 7), wantModelID: "default"},
		{name: "lower generation", clientState: workflowModelState("acp-session-1", "opus", 4), wantModelID: "default"},
		{name: "equal generation", clientState: workflowModelState("acp-session-1", "opus", 5), wantModelID: "default"},
		{name: "no generation", clientState: workflowModelState("acp-session-1", "opus", 0), wantModelID: "default"},
		{name: "higher generation", clientState: workflowModelState("acp-session-1", "opus", 6), wantModelID: "opus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newRestartMockAgentctlServer(t, false, false)
			mock.supportsSessionResume = true
			mock.loadModelState = tc.clientState
			mock.resumeModelState = workflowModelState("acp-session-1", "default", 10)
			mgr, execution, ctx := readyReadoptedExecution(t, mock, "auggie")
			mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
				ProfileID: "profile-1", AgentName: "auggie",
			}}
			_, err := execution.currentAgentCtlClient().Initialize(ctx, "kandev", "1")
			require.NoError(t, err)
			execution.SetModelState(cachedModelStateFromStream(cache))
			_, err = execution.currentAgentCtlClient().LoadSessionWithResult(
				ctx, execution.ACPSessionID(), nil, streams.SessionSettingsPolicyStrict,
			)
			require.NoError(t, err)

			require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-state-selection"))
			require.Equal(t, []string{tc.wantModelID}, mock.getSetModelIDs())
		})
	}
}

// @covers AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4
func TestSetWorkflowInvocationIDWithWaitingClientReplacement(t *testing.T) {
	associationStarted := make(chan struct{})
	releaseAssociation := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseAssociation) }) }
	defer release()
	mock := newRestartMockAgentctlServer(t, false, false, func(w http.ResponseWriter, r *http.Request) {
		close(associationStarted)
		select {
		case <-releaseAssociation:
		case <-r.Context().Done():
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"instance_id": "execution-1", "session_id": "session-1", "native_session_id": "acp-session-1",
			"agent_status": "running", "supports_session_resume": true, "supports_session_load": false,
		})
	})
	mock.resumeModelState = workflowModelState("acp-session-1", "default", 1)
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: "auggie", Model: "default",
	}}
	mgr.SetMCPSelectionStateRepository(newSessionMCPStateFake())
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	execution := newSessionMCPExecution(client)
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))

	bindDone := make(chan error, 1)
	go func() { bindDone <- mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-lock-order") }()
	select {
	case <-associationStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("workflow bind did not reach the held association read")
	}
	writerAcquired := make(chan struct{})
	go func() {
		execution.agentctlLifecycleMu.Lock()
		close(writerAcquired)
		execution.agentctlLifecycleMu.Unlock()
	}()
	writerQueuedDeadline := time.NewTimer(3 * time.Second)
	defer writerQueuedDeadline.Stop()
	for execution.agentctlLifecycleMu.TryRLock() {
		execution.agentctlLifecycleMu.RUnlock()
		select {
		case <-writerQueuedDeadline.C:
			t.Fatal("client replacement writer did not queue behind the bind")
		default:
			runtime.Gosched()
		}
	}
	release()
	select {
	case err := <-bindDone:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("workflow bind blocked while a client replacement waited")
	}
	select {
	case <-writerAcquired:
	case <-time.After(5 * time.Second):
		t.Fatal("client replacement writer did not acquire the released lease")
	}
	require.Equal(t, "turn-lock-order", execution.workflowInvocationAttachedID())
}

func trackSessionWarnings(mgr *Manager) *MockEventBusWithTracking {
	eventBus := &MockEventBusWithTracking{}
	mgr.sessionManager.eventPublisher = NewEventPublisher(eventBus, mgr.logger)
	return eventBus
}

func requireNoModelSelectionWarning(t *testing.T, eventBus *MockEventBusWithTracking) {
	t.Helper()
	for _, event := range eventBus.getStreamEvents() {
		require.NotEqual(t, streams.EventTypeSessionModelSelectionWarning, event.Data.Type)
	}
}

func workflowModelState(sessionID, modelID string, generation uint64) *streams.SessionModelState {
	return &streams.SessionModelState{
		SessionID: sessionID, CurrentModelID: modelID, SessionSettingsGeneration: generation,
		Models: []streams.SessionModelInfo{{ModelID: "default"}, {ModelID: "opus"}},
	}
}
