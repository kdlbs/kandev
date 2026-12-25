package lifecycle

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestManager_ResetAgentContext_ResetRequestTimeout(t *testing.T) {
	mgr := newTestManager(t)
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.suppressSessionResetResponse = true
	resetReceived := make(chan struct{})
	mock.onReset = func() { close(resetReceived) }

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := &AgentExecution{
		ID:                 "exec-reset-timeout",
		TaskID:             "task-reset-timeout",
		SessionID:          "session-reset-timeout",
		AgentProfileID:     "profile-reset-timeout",
		AgentCommand:       "auggie --model test",
		Status:             v1.AgentStatusRunning,
		WorkspacePath:      "/workspace",
		sessionInitialized: true,
		agentctl:           client,
	}
	exec.setACPSessionID("old-session")
	require.NoError(t, mgr.executionStore.Add(exec))

	requestCtx, requestCancel := context.WithCancel(context.Background())
	t.Cleanup(requestCancel)
	result := make(chan error, 1)
	go func() { result <- mgr.ResetAgentContext(requestCtx, exec.ID) }()

	select {
	case <-resetReceived:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the provider to receive the reset request")
	}

	// A terminal stop is the lifecycle operation used by session deletion. Start
	// it while the reset request is still outstanding so the assertion proves
	// the reset lock is released when the provider deadline expires.
	stopResult := make(chan error, 1)
	go func() {
		stopResult <- mgr.StopAgentWithReason(context.Background(), exec.ID, StopReasonTaskDeleted, true)
	}()
	select {
	case err := <-stopResult:
		t.Fatalf("terminal stop completed before reset cleanup returned: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("ResetAgentContext error = %v, want caller deadline", err)
		}
	case <-time.After(11 * time.Second):
		requestCancel()
		err := <-result
		t.Fatalf("ResetAgentContext did not return from its bounded request wait; outer cancellation returned %v", err)
	}

	require.Equal(t, []string{"agent.session.reset"}, mock.getWSActions())
	require.Empty(t, mock.getHTTPActions(), "a cancelled reset request must not enter restart fallback")

	select {
	case err := <-stopResult:
		require.NoError(t, err, "terminal stop must acquire the released reset lock")
	case <-time.After(time.Second):
		t.Fatal("terminal stop remained blocked after the reset request deadline")
	}
	if _, exists := mgr.executionStore.Get(exec.ID); exists {
		t.Fatal("terminal stop did not remove the execution after reset cleanup")
	}
	assertResetDidNotPublishSuccessEvents(t, mgr)
}

func TestManager_ResetAgentContext_CallerDeadlinePrecedesRequestTimeout(t *testing.T) {
	mgr := newTestManager(t)
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.suppressSessionResetResponse = true
	resetReceived := make(chan struct{})
	mock.onReset = func() { close(resetReceived) }

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := &AgentExecution{
		ID:                 "exec-reset-caller-deadline",
		TaskID:             "task-reset-caller-deadline",
		SessionID:          "session-reset-caller-deadline",
		AgentProfileID:     "profile-reset-caller-deadline",
		AgentCommand:       "auggie --model test",
		Status:             v1.AgentStatusRunning,
		WorkspacePath:      "/workspace",
		sessionInitialized: true,
		agentctl:           client,
	}
	exec.setACPSessionID("old-session")
	require.NoError(t, mgr.executionStore.Add(exec))

	requestCtx, requestCancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	t.Cleanup(requestCancel)
	result := make(chan error, 1)
	started := time.Now()
	go func() { result <- mgr.ResetAgentContext(requestCtx, exec.ID) }()

	select {
	case <-resetReceived:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the provider to receive the reset request")
	}

	select {
	case err := <-result:
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Less(t, time.Since(started), time.Second, "caller deadline should beat the internal request timeout")
	case <-time.After(time.Second):
		t.Fatal("ResetAgentContext did not honor the caller deadline")
	}

	require.Equal(t, []string{"agent.session.reset"}, mock.getWSActions())
	require.Empty(t, mock.getHTTPActions(), "a cancelled reset request must not enter restart fallback")
	assertResetDidNotPublishSuccessEvents(t, mgr)
}

func TestManager_ResetAgentContext_DelayedProviderSessionIsFenced(t *testing.T) {
	mgr := newTestManager(t)
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.resetResponseDelay = 250 * time.Millisecond
	mock.resetLateEventSent = make(chan struct{})
	mock.resetLateEvent = &agentctl.AgentEvent{
		Type:           streams.EventTypeSessionModels,
		SessionID:      "late-session",
		CurrentModelID: "late-model",
		SessionModels:  []streams.SessionModelInfo{{ModelID: "late-model"}},
	}

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	lateEventReceived := make(chan struct{})
	receivedOnce := sync.Once{}
	exec := &AgentExecution{
		ID:                 "exec-reset-delayed",
		TaskID:             "task-reset-delayed",
		SessionID:          "session-reset-delayed",
		AgentProfileID:     "profile-reset-delayed",
		AgentCommand:       "auggie --model test",
		Status:             v1.AgentStatusRunning,
		WorkspacePath:      "/workspace",
		sessionInitialized: true,
		agentctl:           client,
	}
	exec.setACPSessionID("old-session")
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "old-model",
		Models:         []streams.SessionModelInfo{{ModelID: "old-model"}},
	})
	require.NoError(t, mgr.executionStore.Add(exec))
	require.NoError(t, client.StreamUpdates(streamCtx, func(event agentctl.AgentEvent) {
		receivedOnce.Do(func() { close(lateEventReceived) })
		mgr.handleAgentEvent(exec, event)
	}, nil, nil))

	requestCtx, requestCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer requestCancel()
	result := make(chan error, 1)
	go func() { result <- mgr.ResetAgentContext(requestCtx, exec.ID) }()

	select {
	case err := <-result:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(time.Second):
		t.Fatal("ResetAgentContext did not honor the caller deadline")
	}
	require.ErrorIs(t, exec.contextResetAdmissionError(), ErrContextResetFenced)

	select {
	case <-mock.resetLateEventSent:
	case <-time.After(time.Second):
		t.Fatal("mock provider did not emit the delayed replacement-session event")
	}
	select {
	case <-lateEventReceived:
	case <-time.After(time.Second):
		t.Fatal("lifecycle stream did not receive the delayed replacement-session event")
	}

	state := exec.GetModelState()
	require.Nil(t, state, "late setup events must not repopulate the discarded reset catalog")
	require.Equal(t, "old-session", exec.ACPSessionID())
	_, err := mgr.PromptAgent(context.Background(), exec.ID, "late prompt", nil, true)
	require.ErrorIs(t, err, ErrContextResetFenced)
}

func newJobReportResetExecution(t *testing.T) (*Manager, *restartMockAgentctlServer, *AgentExecution) {
	t.Helper()
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = runtimeConfigResetWorkspaceInfo()
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modelState = runtimeConfigResetModelState()
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	execution := runtimeConfigResetExecution(client, true)
	require.NoError(t, mgr.executionStore.Add(execution))
	require.NoError(t, client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {
		mgr.handleAgentEvent(execution, event)
	}, nil, nil))
	return mgr, mock, execution
}

// The held reports are published once the new session is bound. A later failure
// of the reset does not take them back.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestManager_ResetAgentContext_KeepsAJobResultWhenSettingsAreRejected(t *testing.T) {
	mgr, mock, execution := newJobReportResetExecution(t)
	mock.failConfigOptionID = "alpha"
	mock.onReset = func() {
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: streams.EventTypeBackgroundWorkUpdated, SessionID: "old-session",
			BackgroundWork: &streams.WorkloadRunObservation{
				Kind: streams.WorkloadKindShell, WorkID: "job", RunID: "job",
				State: streams.RunStateCompleted, SourceCallID: "launch", Output: "result",
			},
		})
	}
	var outputs []string
	mgr.eventBus.(*MockEventBus).OnPublish = func(_ string, event *bus.Event) {
		if payload, ok := event.Data.(AgentStreamEventPayload); ok && payload.Data.BackgroundWork != nil {
			outputs = append(outputs, payload.Data.BackgroundWork.Output)
		}
	}

	require.Error(t, mgr.ResetAgentContext(context.Background(), execution.ID))
	require.ErrorIs(t, execution.contextResetAdmissionError(), ErrContextResetFenced)
	require.Equal(t, []string{"result"}, outputs)
}

// The provider may send a job report only once. One that arrives while the reset
// publishes the reports it held must not be dropped.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestManager_ResetAgentContext_KeepsJobReportsThatArriveDuringReplay(t *testing.T) {
	mgr, _, execution := newJobReportResetExecution(t)

	const oldSession = "old-session"
	report := func(session, work, run string, state streams.RunState) {
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: streams.EventTypeBackgroundWorkUpdated, SessionID: session,
			BackgroundWork: &streams.WorkloadRunObservation{
				Kind: streams.WorkloadKindSubagent, WorkID: work, RunID: run, State: state, SourceCallID: "launch",
			},
		})
	}
	var published []string
	mgr.eventBus.(*MockEventBus).OnPublish = func(_ string, event *bus.Event) {
		if event.Type == events.AgentBootReady {
			report(oldSession, "held", "run", streams.RunStateCompleted)
			return
		}
		payload, ok := event.Data.(AgentStreamEventPayload)
		if !ok || payload.Data.BackgroundWork == nil {
			return
		}
		work := payload.Data.BackgroundWork
		published = append(published, work.WorkID+" "+string(work.State))
		if work.WorkID != "held" {
			return
		}
		// ACP v2 reports work without a run ID.
		report(oldSession, "old-delisted", "", streams.RunStateUnknown)
		report(oldSession, "old-live", "run", streams.RunStateRunning)
		report(execution.ACPSessionID(), "new-delisted", "", streams.RunStateUnknown)
		report(execution.ACPSessionID(), "new-live", "run", streams.RunStateRunning)
	}

	require.NoError(t, mgr.ResetAgentContext(context.Background(), execution.ID))
	require.NotEqual(t, oldSession, execution.ACPSessionID())
	require.Equal(t, []string{
		"held completed", "old-delisted unknown", "old-live running", "new-delisted unknown", "new-live running",
	}, published)
}

func assertResetDidNotPublishSuccessEvents(t *testing.T, mgr *Manager) {
	t.Helper()
	managerEvents := mgr.eventBus.(*MockEventBus).PublishedEvents
	for _, event := range managerEvents {
		require.NotEqual(t, events.AgentContextReset, event.Type)
		require.NotEqual(t, events.AgentBootReady, event.Type)
	}
}
