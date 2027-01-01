package lifecycle

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestPromptAdmissionCaptureRunsBeforeProviderDispatch(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	promptAccepted := make(chan struct{}, 1)
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			promptAccepted <- struct{}{}
		}
		return mock.defaultHandler(msg)
	}
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, client.StreamUpdates(streamCtx, func(_ agentctl.AgentEvent) {}, nil, nil))
	waitForWSConnected(t, mock)

	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-turn-capture-admission", TaskID: "task-turn-capture-admission",
		SessionID: "session-turn-capture-admission", TaskEnvironmentID: "env-turn-capture-admission",
		Status: v1.AgentStatusRunning, agentctl: client, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setPromptTurnID("turn-capture-admission")
	require.NoError(t, manager.executionStore.Add(execution))
	execution.promptLifecycleMu.Lock()
	beginTurnChangeCaptureLocked(execution, 1)
	execution.promptLifecycleMu.Unlock()
	handler := &turnChangeCaptureBarrierHandler{
		admitted: make(chan TurnChangeAdmission, 1), releaseAdmission: make(chan struct{}),
	}
	manager.SetTurnChangeCaptureHandler(handler)

	promptDone := make(chan error, 1)
	go func() {
		_, err := manager.PromptAgent(context.Background(), execution.ID, "prompt", nil, true)
		promptDone <- err
	}()
	select {
	case err := <-promptDone:
		t.Fatalf("successor rejected while predecessor capture was pending: %v", err)
	case <-handler.admitted:
		t.Fatal("successor admission crossed predecessor capture fence")
	case <-time.After(50 * time.Millisecond):
	}
	execution.promptLifecycleMu.Lock()
	finishTurnChangeCaptureLocked(execution, 1)
	execution.promptLifecycleMu.Unlock()
	var admission TurnChangeAdmission
	select {
	case admission = <-handler.admitted:
	case <-time.After(time.Second):
		t.Fatal("admitted-turn capture hook did not run")
	}
	require.Equal(t, "turn-capture-admission", admission.TurnID)
	require.NotZero(t, admission.PromptGeneration)
	select {
	case <-promptAccepted:
		t.Fatal("provider dispatch crossed the blocked start checkpoint")
	default:
	}

	close(handler.releaseAdmission)
	select {
	case <-promptAccepted:
	case <-time.After(time.Second):
		t.Fatal("provider dispatch did not continue after start checkpoint")
	}
	select {
	case err := <-promptDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("prompt did not finish dispatch")
	}
}

func TestLaunchTurnChangeCheckoutsUseTaskEnvironmentManifest(t *testing.T) {
	manager := newTestManager(t)
	provider := &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{
		"session-launch-checkouts": {
			TaskID: "task-launch-checkouts", SessionID: "session-launch-checkouts",
			TaskEnvironmentID: "environment-launch-checkouts",
			WorkspaceRepositories: []WorkspaceRepositorySpec{{
				TaskEnvironmentRepoID:  "environment-repo-launch-checkouts",
				TaskRepositoryID:       "task-repo-launch-checkouts",
				RepositoryID:           "repository-launch-checkouts",
				WorktreeID:             "worktree-launch-checkouts",
				RepoName:               "service",
				RepositorySubpath:      "service",
				RepositorySubpathKnown: true,
			}},
		},
	}}
	manager.SetWorkspaceInfoProvider(provider)
	execution := &AgentExecution{
		ID: "execution-launch-checkouts", TaskID: "task-launch-checkouts",
		SessionID: "session-launch-checkouts", TaskEnvironmentID: "environment-launch-checkouts",
	}

	manager.populateLaunchTurnChangeCheckouts(context.Background(), execution)

	require.Equal(t, []TurnChangeCheckout{{
		ID: "environment-repo-launch-checkouts", EnvironmentRepoID: "environment-repo-launch-checkouts",
		TaskRepositoryID: "task-repo-launch-checkouts", RepositoryID: "repository-launch-checkouts",
		WorktreeID: "worktree-launch-checkouts", DisplayName: "service",
		RepositorySubpath: "service", RepositorySubpathKnown: true,
	}}, execution.TurnChangeCheckouts)
	require.Equal(t, 1, provider.sessionCalls)
}

func TestRemoteRecoveryRestoresTurnChangeCheckouts(t *testing.T) {
	const taskID = "task-remote-turn-checkouts"
	const sessionID = "session-remote-turn-checkouts"
	const environmentID = "environment-remote-turn-checkouts"
	const executionID = "execution-remote-turn-checkouts"
	const profileID = "profile-remote-turn-checkouts"

	manifest := &WorkspaceInfo{
		TaskID: taskID, SessionID: sessionID, TaskEnvironmentID: environmentID,
		WorkspaceRepositories: []WorkspaceRepositorySpec{
			{
				TaskEnvironmentRepoID: "environment-repo-a", TaskRepositoryID: "task-repo-a",
				RepositoryID: "repository-a", WorktreeID: "worktree-a", RepoName: "service-a",
				RepositorySubpath: "service-a", RepositorySubpathKnown: true,
			},
			{
				TaskEnvironmentRepoID: "environment-repo-b", TaskRepositoryID: "task-repo-b",
				RepositoryID: "repository-b", WorktreeID: "worktree-b", RepoName: "service-b",
				RepositorySubpath: "service-b", RepositorySubpathKnown: true,
			},
		},
	}

	for _, test := range []struct {
		name string
		info *WorkspaceInfo
		want []TurnChangeCheckout
	}{
		{name: "matching multi-repository manifest", info: manifest, want: []TurnChangeCheckout{
			{
				ID: "environment-repo-a", EnvironmentRepoID: "environment-repo-a",
				TaskRepositoryID: "task-repo-a", RepositoryID: "repository-a",
				WorktreeID: "worktree-a", DisplayName: "service-a",
				RepositorySubpath: "service-a", RepositorySubpathKnown: true,
			},
			{
				ID: "environment-repo-b", EnvironmentRepoID: "environment-repo-b",
				TaskRepositoryID: "task-repo-b", RepositoryID: "repository-b",
				WorktreeID: "worktree-b", DisplayName: "service-b",
				RepositorySubpath: "service-b", RepositorySubpathKnown: true,
			},
		}},
		{name: "missing manifest"},
		{name: "mismatched environment manifest", info: &WorkspaceInfo{
			TaskID: taskID, SessionID: sessionID, TaskEnvironmentID: "different-environment",
			WorkspaceRepositories: manifest.WorkspaceRepositories,
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := newTestManager(t)
			provider := &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{sessionID: test.info}}
			manager.SetWorkspaceInfoProvider(provider)

			record := &models.ExecutorRunning{
				TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID,
				ExecutionProfileID: profileID, Runtime: agentruntime.RuntimeSSH,
			}
			snapshot := &RemoteRecoverySnapshot{
				TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID,
				Runtime: string(agentruntime.RuntimeSSH), TaskWorkspaceID: "workspace-remote-turn-checkouts",
				TaskEnvironmentID: environmentID,
			}
			instance := &ExecutorInstance{
				TaskID: taskID, SessionID: sessionID, RuntimeName: agentruntime.RuntimeSSH,
				AgentProfileID: profileID, WorkspacePath: "/workspace/remote-turn-checkouts",
			}

			recovered, err := manager.prepareRemoteExecution(context.Background(), record, snapshot, instance, false)
			require.NoError(t, err)
			require.Equal(t, test.want, recovered.TurnChangeCheckouts)
			require.Equal(t, 1, provider.sessionCalls)
		})
	}
}

func TestPromptAdmissionRefreshesTurnChangeCheckouts(t *testing.T) {
	manager := newTestManager(t)
	provider := &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{
		"session-admission-checkouts": {
			TaskID: "task-admission-checkouts", SessionID: "session-admission-checkouts",
			TaskEnvironmentID: "environment-admission-checkouts",
		},
	}}
	manager.SetWorkspaceInfoProvider(provider)
	execution := &AgentExecution{
		ID: "execution-admission-checkouts", TaskID: "task-admission-checkouts",
		SessionID: "session-admission-checkouts", TaskEnvironmentID: "environment-admission-checkouts",
		promptGeneration: 1, promptTurnIDs: map[uint64]string{1: "turn-admission-checkouts"},
	}
	execution.TurnChangeCheckouts = []TurnChangeCheckout{{ID: "stale-checkout"}}
	require.NoError(t, manager.executionStore.Add(execution))
	handler := &turnChangeCaptureBarrierHandler{admitted: make(chan TurnChangeAdmission, 1)}
	manager.SetTurnChangeCaptureHandler(handler)
	provider.infos[execution.SessionID].WorkspaceRepositories = []WorkspaceRepositorySpec{{
		TaskEnvironmentRepoID: "environment-repo-admission-checkouts",
		TaskRepositoryID:      "task-repo-admission-checkouts", RepositoryID: "repository-admission-checkouts",
		RepositorySubpath: "service", RepositorySubpathKnown: true,
	}}

	require.NoError(t, manager.admitTurnChangeCapture(context.Background(), execution, 1))
	select {
	case admission := <-handler.admitted:
		require.Equal(t, "environment-repo-admission-checkouts", admission.Checkouts[0].ID)
		require.Equal(t, "repository-admission-checkouts", admission.Checkouts[0].RepositoryID)
	case <-time.After(time.Second):
		t.Fatal("turn-change admission was not observed")
	}
	require.Equal(t, 1, provider.sessionCalls)
}

func TestTerminalCaptureFenceBlocksSuccessorAdmission(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-turn-capture-terminal", TaskID: "task-turn-capture-terminal",
		SessionID: "session-turn-capture-terminal", TaskEnvironmentID: "env-turn-capture-terminal",
		Status: v1.AgentStatusRunning, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setPromptTurnID("turn-capture-terminal")
	require.NoError(t, manager.executionStore.Add(execution))
	generation, err := manager.BeginPrompt(execution.ID)
	require.NoError(t, err)
	handler := &turnChangeCaptureBarrierHandler{
		terminalEntered: make(chan TurnChangeTerminal, 1), releaseTerminal: make(chan struct{}),
	}
	manager.SetTurnChangeCaptureHandler(handler)
	eventDone := make(chan bool, 1)
	go func() {
		eventDone <- manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
			Type: "complete", SessionID: execution.SessionID,
			TurnID: "turn-capture-terminal", PromptGeneration: generation,
		})
	}()
	select {
	case terminal := <-handler.terminalEntered:
		require.Equal(t, generation, terminal.PromptGeneration)
	case <-time.After(time.Second):
		t.Fatal("accepted completion did not enter terminal capture")
	}
	if _, err := manager.BeginPrompt(execution.ID); err != ErrPromptSettlementPending {
		t.Fatalf("successor admission error = %v, want capture-fence rejection", err)
	}
	close(handler.releaseTerminal)
	select {
	case handled := <-eventDone:
		require.True(t, handled)
	case <-time.After(time.Second):
		t.Fatal("terminal handler did not release completion")
	}
	require.Eventually(t, func() bool {
		execution.promptLifecycleMu.Lock()
		defer execution.promptLifecycleMu.Unlock()
		return execution.turnChangeCaptureGeneration == 0
	}, time.Second, 10*time.Millisecond, "successful capture did not release the generation fence")
	if _, err := manager.BeginPrompt(execution.ID); err != nil {
		t.Fatalf("successor remained fenced after terminal capture: %v", err)
	}
}

func TestTerminalCaptureKeepsCompletionResponsiveAndFencesSuccessor(t *testing.T) {
	for _, outcome := range []string{"end_turn", "cancelled"} {
		t.Run(outcome, func(t *testing.T) {
			manager := newTestManager(t)
			execution := &AgentExecution{
				ID: "execution-terminal-budget-" + outcome, TaskID: "task-terminal-budget",
				SessionID: "session-terminal-budget", TaskEnvironmentID: "env-terminal-budget",
				Status: v1.AgentStatusRunning, promptDoneCh: make(chan PromptCompletionSignal, 1),
			}
			execution.setPromptTurnID("turn-terminal-budget-" + outcome)
			require.NoError(t, manager.executionStore.Add(execution))
			generation, err := manager.BeginPrompt(execution.ID)
			require.NoError(t, err)
			handler := &turnChangeCaptureCompletionBudgetHandler{
				firstDeadline: make(chan time.Time, 1), retryEntered: make(chan struct{}),
				releaseFirst: make(chan struct{}), releaseRetry: make(chan struct{}),
				firstReturned: make(chan struct{}),
			}
			var releaseOnce sync.Once
			var releaseFirstOnce sync.Once
			releaseRetry := func() {
				releaseOnce.Do(func() { close(handler.releaseRetry) })
				releaseFirstOnce.Do(func() { close(handler.releaseFirst) })
			}
			t.Cleanup(releaseRetry)
			manager.SetTurnChangeCaptureHandler(handler)

			started := time.Now()
			eventDone := make(chan bool, 1)
			go func() {
				eventDone <- manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
					Type: "complete", SessionID: execution.SessionID,
					TurnID: "turn-terminal-budget-" + outcome, PromptGeneration: generation,
					Data: map[string]any{"stop_reason": outcome},
				})
			}()
			<-handler.firstDeadline
			var handled bool
			select {
			case handled = <-eventDone:
			case <-time.After(turnChangeTerminalCompletionBudget):
				t.Fatal("terminal capture delayed completion signal")
			}
			completedAt := time.Now()
			require.True(t, handled)
			select {
			case <-handler.firstReturned:
				t.Fatal("terminal capture completed before publishing completion")
			default:
			}
			require.LessOrEqual(t, completedAt.Sub(started), turnChangeTerminalCompletionBudget)
			releaseFirstOnce.Do(func() { close(handler.releaseFirst) })
			select {
			case <-handler.retryEntered:
			case <-time.After(turnChangeTerminalCompletionBudget + time.Second):
				t.Fatal("failed terminal attempt was not retried")
			}
			require.Equal(t, v1.AgentStatusReady, execution.Status)
			if _, err := manager.BeginPrompt(execution.ID); !errors.Is(err, ErrPromptSettlementPending) {
				t.Fatalf("successor admission error = %v, want capture-fence rejection", err)
			}
			releaseRetry()
			require.Eventually(t, func() bool {
				execution.promptLifecycleMu.Lock()
				defer execution.promptLifecycleMu.Unlock()
				return execution.turnChangeCaptureGeneration == 0
			}, 2*time.Second, 10*time.Millisecond, "successful retry did not release the generation fence")
		})
	}
}

func TestStopWaitsForRetriedTerminalCaptureBeforeReturning(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-stop-terminal-retry", TaskID: "task-stop-terminal-retry",
		SessionID: "session-stop-terminal-retry", TaskEnvironmentID: "env-stop-terminal-retry",
		Status: v1.AgentStatusRunning, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setPromptTurnID("turn-stop-terminal-retry")
	require.NoError(t, manager.executionStore.Add(execution))
	_, err := manager.BeginPrompt(execution.ID)
	require.NoError(t, err)
	handler := &turnChangeCaptureCompletionBudgetHandler{
		firstDeadline: make(chan time.Time, 1), retryEntered: make(chan struct{}),
		releaseRetry: make(chan struct{}),
	}
	manager.SetTurnChangeCaptureHandler(handler)
	var releaseOnce sync.Once
	releaseRetry := func() { releaseOnce.Do(func() { close(handler.releaseRetry) }) }
	t.Cleanup(releaseRetry)
	stopDone := make(chan error, 1)
	go func() {
		stopDone <- manager.preserveTurnChangesBeforeStop(context.Background(), execution, "")
	}()
	<-handler.firstDeadline
	select {
	case <-handler.retryEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("failed terminal capture was not retried before executor stop")
	}
	select {
	case <-stopDone:
		t.Fatal("executor stop returned while terminal capture retry was pending")
	default:
	}
	releaseRetry()
	select {
	case err := <-stopDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("executor stop did not continue after terminal capture settled")
	}
}

func TestTerminalCaptureReleasesFenceBeforeSummaryProcessing(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-terminal-summary", TaskID: "task-terminal-summary",
		SessionID: "session-terminal-summary", TaskEnvironmentID: "env-terminal-summary",
		Status: v1.AgentStatusRunning, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setPromptTurnID("turn-terminal-summary")
	require.NoError(t, manager.executionStore.Add(execution))
	generation, err := manager.BeginPrompt(execution.ID)
	require.NoError(t, err)
	handler := &turnChangeCapturePhasedHandler{
		captureEntered: make(chan struct{}), releaseCapture: make(chan struct{}),
		processingEntered: make(chan struct{}), releaseProcessing: make(chan struct{}),
	}
	manager.SetTurnChangeCaptureHandler(handler)
	var captureReleaseOnce sync.Once
	var processingReleaseOnce sync.Once
	release := func() {
		captureReleaseOnce.Do(func() { close(handler.releaseCapture) })
		processingReleaseOnce.Do(func() { close(handler.releaseProcessing) })
	}
	t.Cleanup(release)

	eventDone := make(chan bool, 1)
	go func() {
		eventDone <- manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
			Type: "complete", SessionID: execution.SessionID,
			TurnID: "turn-terminal-summary", PromptGeneration: generation,
		})
	}()
	select {
	case <-handler.captureEntered:
	case <-time.After(time.Second):
		t.Fatal("terminal endpoint capture did not start")
	}
	select {
	case handled := <-eventDone:
		require.True(t, handled)
	case <-time.After(time.Second):
		t.Fatal("completion publication waited for terminal endpoint capture")
	}
	if _, err := manager.BeginPrompt(execution.ID); !errors.Is(err, ErrPromptSettlementPending) {
		t.Fatalf("successor admission before endpoint acceptance = %v, want capture-fence rejection", err)
	}
	captureReleaseOnce.Do(func() { close(handler.releaseCapture) })
	select {
	case <-handler.processingEntered:
	case <-time.After(time.Second):
		t.Fatal("summary processing did not start after endpoint acceptance")
	}
	require.Eventually(t, func() bool {
		execution.promptLifecycleMu.Lock()
		defer execution.promptLifecycleMu.Unlock()
		return execution.turnChangeCaptureGeneration == 0
	}, time.Second, 10*time.Millisecond, "accepted endpoint did not release the generation fence")
	if _, err := manager.BeginPrompt(execution.ID); err != nil {
		t.Fatalf("successor admission waited for summary processing: %v", err)
	}
}

func TestSummarySettlementReleasesAgentctlLeaseBeforeConcurrentStop(t *testing.T) {
	manager := newTestManager(t)
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	execution := &AgentExecution{ID: "execution-summary-stop-race", agentctl: client}
	handler := &turnChangeSummaryStopRaceHandler{
		processing: make(chan struct{}), release: make(chan struct{}), settled: make(chan struct{}),
	}
	manager.SetTurnChangeCaptureHandler(handler)

	processingDone := make(chan struct{})
	go func() {
		manager.processTurnChangeSummaryBeforeTeardown(execution, TurnChangeTerminal{})
		close(processingDone)
	}()
	select {
	case <-handler.processing:
	case <-time.After(time.Second):
		t.Fatal("summary processing did not start")
	}

	stopDone := make(chan struct{})
	go func() {
		manager.stopExecutionAgentctl(context.Background(), execution.ID, execution, false)
		close(stopDone)
	}()
	deadline := time.Now().Add(time.Second)
	for execution.agentctlLifecycleMu.TryRLock() {
		execution.agentctlLifecycleMu.RUnlock()
		if time.Now().After(deadline) {
			t.Fatal("stop did not wait for the active agentctl read lease")
		}
		runtime.Gosched()
	}

	close(handler.release)
	select {
	case <-handler.settled:
	case <-time.After(time.Second):
		t.Fatal("summary settlement deadlocked behind the waiting stop")
	}
	select {
	case <-processingDone:
	case <-time.After(time.Second):
		t.Fatal("summary processing did not finish after settlement")
	}
	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("stop did not finish after the summary released its lease")
	}
}

func TestStreamDisconnectFinishesAdmittedTurnBeforeErrorPublication(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-turn-capture-disconnect", TaskID: "task-turn-capture-disconnect",
		SessionID: "session-turn-capture-disconnect", TaskEnvironmentID: "env-turn-capture-disconnect",
		Status: v1.AgentStatusRunning, promptGeneration: 1, promptDoneCh: make(chan PromptCompletionSignal, 1),
		promptTurnIDs: map[uint64]string{1: "turn-capture-disconnect"},
	}
	require.NoError(t, manager.executionStore.Add(execution))
	handler := &turnChangeCaptureBarrierHandler{
		terminalEntered: make(chan TurnChangeTerminal, 1), releaseTerminal: make(chan struct{}),
	}
	manager.SetTurnChangeCaptureHandler(handler)
	disconnectDone := make(chan struct{})
	go func() {
		manager.handleStreamDisconnectWithAttempt(execution, errors.New("stream closed"), 1, "", nil)
		close(disconnectDone)
	}()
	select {
	case terminal := <-handler.terminalEntered:
		require.Equal(t, "turn-capture-disconnect", terminal.TurnID)
	case <-time.After(time.Second):
		t.Fatal("stream disconnect did not capture its admitted turn")
	}
	for _, event := range manager.eventBus.(*MockEventBus).PublishedEvents {
		require.NotEqual(t, "agentctl.error", event.Type, "disconnect publication must wait for turn capture")
	}
	close(handler.releaseTerminal)
	select {
	case <-disconnectDone:
	case <-time.After(time.Second):
		t.Fatal("stream disconnect did not finish after terminal capture")
	}
	require.Zero(t, execution.turnChangeCaptureGeneration)
}

func TestStopPreservesActiveTurnBeforeExecutorCleanup(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-turn-capture-stop", TaskID: "task-turn-capture-stop",
		SessionID: "session-turn-capture-stop", TaskEnvironmentID: "env-turn-capture-stop",
		Status: v1.AgentStatusRunning, promptGeneration: 2, promptDoneCh: make(chan PromptCompletionSignal, 1),
		promptTurnIDs: map[uint64]string{2: "turn-capture-stop"},
	}
	require.NoError(t, manager.executionStore.Add(execution))
	handler := &turnChangeCaptureBarrierHandler{
		terminalEntered: make(chan TurnChangeTerminal, 1), releaseTerminal: make(chan struct{}),
	}
	manager.SetTurnChangeCaptureHandler(handler)
	stopDone := make(chan error, 1)
	go func() {
		stopDone <- manager.preserveTurnChangesBeforeStop(context.Background(), execution, "")
	}()
	select {
	case terminal := <-handler.terminalEntered:
		require.Equal(t, "turn-capture-stop", terminal.TurnID)
		require.Equal(t, "stopped", terminal.Outcome)
		require.Empty(t, terminal.FinalAssistantMessageID)
	case <-time.After(time.Second):
		t.Fatal("executor stop did not preserve the active turn")
	}
	close(handler.releaseTerminal)
	select {
	case err := <-stopDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("executor stop remained blocked after terminal capture")
	}
	require.Zero(t, execution.turnChangeCaptureGeneration)
}

func TestTerminalCaptureRetainsLastAssistantMessageAcrossFlushAndProtocolReset(t *testing.T) {
	for _, test := range []struct {
		name   string
		before func(*Manager, *AgentExecution, uint64)
	}{
		{
			name: "last of multiple legacy replies",
			before: func(manager *Manager, execution *AgentExecution, generation uint64) {
				manager.publishStreamingMessage(execution, "first", generation, "")
				manager.flushMessageBuffer(execution, generation, "")
				manager.publishStreamingMessage(execution, "final", generation, "")
			},
		},
		{
			name: "protocol-correlated final reply",
			before: func(manager *Manager, execution *AgentExecution, generation uint64) {
				manager.publishProtocolMessage(execution, "protocol-1", "first", generation, "")
				manager.publishProtocolMessage(execution, "protocol-2", "final", generation, "")
			},
		},
		{
			name: "reply created by no-newline completion flush",
			before: func(_ *Manager, execution *AgentExecution, _ uint64) {
				execution.messageMu.Lock()
				execution.messageBuffer.WriteString("final without newline")
				execution.messageMu.Unlock()
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := newTestManager(t)
			execution := &AgentExecution{
				ID: "execution-final-anchor-" + test.name, TaskID: "task-final-anchor",
				SessionID: "session-final-anchor", TaskEnvironmentID: "env-final-anchor",
				Status: v1.AgentStatusRunning, promptDoneCh: make(chan PromptCompletionSignal, 1),
			}
			execution.setPromptTurnID("turn-final-anchor")
			require.NoError(t, manager.executionStore.Add(execution))
			generation, err := manager.BeginPrompt(execution.ID)
			require.NoError(t, err)
			test.before(manager, execution, generation)
			execution.messageMu.Lock()
			expectedMessageID := execution.lastAssistantMessageIDByGeneration[generation]
			execution.messageMu.Unlock()
			handler := &turnChangeCaptureBarrierHandler{terminalEntered: make(chan TurnChangeTerminal, 1)}
			manager.SetTurnChangeCaptureHandler(handler)

			require.True(t, manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
				Type: "complete", SessionID: execution.SessionID, TurnID: "turn-final-anchor", PromptGeneration: generation,
			}))
			select {
			case terminal := <-handler.terminalEntered:
				require.NotEmpty(t, terminal.FinalAssistantMessageID)
				if expectedMessageID != "" {
					require.Equal(t, expectedMessageID, terminal.FinalAssistantMessageID)
				}
			case <-time.After(time.Second):
				t.Fatal("terminal capture did not receive the assistant reply anchor")
			}
		})
	}
}

func TestTerminalCaptureRetriesPersistenceAndReleasesFence(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-terminal-anchor-retry", TaskID: "task-terminal-anchor-retry",
		SessionID: "session-terminal-anchor-retry", TaskEnvironmentID: "env-terminal-anchor-retry",
		Status: v1.AgentStatusRunning, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setPromptTurnID("turn-terminal-anchor-retry")
	require.NoError(t, manager.executionStore.Add(execution))
	generation, err := manager.BeginPrompt(execution.ID)
	require.NoError(t, err)
	manager.publishStreamingMessage(execution, "final reply", generation, "")
	execution.messageMu.Lock()
	messageID := execution.lastAssistantMessageIDByGeneration[generation]
	execution.messageMu.Unlock()
	handler := &turnChangeCaptureRetryHandler{terminals: make(chan TurnChangeTerminal, 2)}
	manager.SetTurnChangeCaptureHandler(handler)

	require.True(t, manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type: "complete", SessionID: execution.SessionID, TurnID: "turn-terminal-anchor-retry", PromptGeneration: generation,
	}))
	firstTerminal := <-handler.terminals
	require.Equal(t, messageID, firstTerminal.FinalAssistantMessageID)
	select {
	case retryTerminal := <-handler.terminals:
		require.Equal(t, firstTerminal, retryTerminal)
	case <-time.After(2 * time.Second):
		t.Fatal("terminal persistence was not retried")
	}
	require.Eventually(t, func() bool {
		execution.promptLifecycleMu.Lock()
		defer execution.promptLifecycleMu.Unlock()
		return execution.turnChangeCaptureGeneration == 0
	}, 2*time.Second, 10*time.Millisecond, "successful retry did not release the generation fence")
	execution.messageMu.Lock()
	_, anchorRetained := execution.lastAssistantMessageIDByGeneration[generation]
	execution.messageMu.Unlock()
	require.False(t, anchorRetained)
	execution.promptLifecycleMu.Lock()
	require.Zero(t, execution.turnChangeCaptureGeneration)
	execution.promptLifecycleMu.Unlock()
	nextGeneration, err := manager.BeginPrompt(execution.ID)
	require.NoError(t, err)
	require.Equal(t, generation+1, nextGeneration)
}

func TestSummaryExhaustionContinuesDurableSettlement(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-summary-settlement", TaskID: "task-summary-settlement",
		SessionID: "session-summary-settlement", TaskEnvironmentID: "env-summary-settlement",
		Status: v1.AgentStatusRunning, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setPromptTurnID("turn-summary-settlement")
	require.NoError(t, manager.executionStore.Add(execution))
	handler := &turnChangeSummarySettlementHandler{
		abandonFailures: 1, settled: make(chan struct{}), publishErr: errors.New("event bus unavailable"),
	}
	manager.SetTurnChangeCaptureHandler(handler)
	terminal := turnChangeTerminalForEvent(execution, &agentctl.AgentEvent{
		PromptGeneration: 1, TurnID: "turn-summary-settlement",
	}, false, "completed")

	manager.scheduleTurnChangeSummary(execution, terminal, 0)

	select {
	case <-handler.settled:
	case <-time.After(5 * time.Second):
		t.Fatal("summary exhaustion did not continue durable settlement")
	}
	manager.wg.Wait()
	handler.mu.Lock()
	defer handler.mu.Unlock()
	require.Equal(t, turnChangeMaximumAttempts, handler.summaryCalls)
	require.Equal(t, 2, handler.abandonCalls)
	require.Equal(t, 1, handler.publishCalls)
	require.Zero(t, handler.captureCalls)
	require.Zero(t, execution.turnChangeCaptureGeneration, "publication failure must not retain the capture fence")
}

type turnChangeSummarySettlementHandler struct {
	mu              sync.Mutex
	summaryCalls    int
	captureCalls    int
	abandonCalls    int
	abandonFailures int
	settled         chan struct{}
	publishErr      error
	publishCalls    int
}

func (h *turnChangeSummarySettlementHandler) AdmitTurnChanges(context.Context, TurnChangeAdmission, TurnChangeCheckpointClient) error {
	return nil
}

func (h *turnChangeSummarySettlementHandler) FinishTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.captureCalls++
	return nil
}

func (h *turnChangeSummarySettlementHandler) ProcessTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.summaryCalls++
	return errors.New("summary storage unavailable")
}

func (h *turnChangeSummarySettlementHandler) AbandonTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	h.mu.Lock()
	h.abandonCalls++
	attempt := h.abandonCalls
	h.mu.Unlock()
	if attempt <= h.abandonFailures {
		return errors.New("settlement storage unavailable")
	}
	close(h.settled)
	return nil
}

func (h *turnChangeSummarySettlementHandler) PublishTurnChangeSummary(context.Context, TurnChangeTerminal) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.publishCalls++
	return h.publishErr
}

type turnChangeSummaryStopRaceHandler struct {
	processing chan struct{}
	release    chan struct{}
	settled    chan struct{}
	once       sync.Once
}

func (*turnChangeSummaryStopRaceHandler) AdmitTurnChanges(context.Context, TurnChangeAdmission, TurnChangeCheckpointClient) error {
	return nil
}

func (*turnChangeSummaryStopRaceHandler) FinishTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	return nil
}

func (h *turnChangeSummaryStopRaceHandler) ProcessTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	close(h.processing)
	<-h.release
	return repoerrors.ErrTurnChangeRelationship
}

func (h *turnChangeSummaryStopRaceHandler) AbandonTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	h.once.Do(func() { close(h.settled) })
	return nil
}

type turnChangeCaptureRetryHandler struct {
	mu        sync.Mutex
	attempts  int
	terminals chan TurnChangeTerminal
}

type turnChangeCaptureCompletionBudgetHandler struct {
	mu            sync.Mutex
	attempts      int
	firstDeadline chan time.Time
	releaseFirst  chan struct{}
	firstReturned chan struct{}
	retryEntered  chan struct{}
	releaseRetry  chan struct{}
}

type turnChangeCapturePhasedHandler struct {
	captureEntered    chan struct{}
	releaseCapture    chan struct{}
	processingEntered chan struct{}
	releaseProcessing chan struct{}
}

func (h *turnChangeCapturePhasedHandler) AdmitTurnChanges(context.Context, TurnChangeAdmission, TurnChangeCheckpointClient) error {
	return nil
}

func (h *turnChangeCapturePhasedHandler) FinishTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	close(h.captureEntered)
	<-h.releaseCapture
	return nil
}

func (h *turnChangeCapturePhasedHandler) ProcessTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	close(h.processingEntered)
	<-h.releaseProcessing
	return nil
}

func (h *turnChangeCaptureCompletionBudgetHandler) AdmitTurnChanges(context.Context, TurnChangeAdmission, TurnChangeCheckpointClient) error {
	return nil
}

func (h *turnChangeCaptureCompletionBudgetHandler) FinishTurnChanges(ctx context.Context, _ TurnChangeTerminal, _ TurnChangeCheckpointClient) error {
	h.mu.Lock()
	h.attempts++
	attempt := h.attempts
	h.mu.Unlock()
	if attempt == 1 {
		deadline, _ := ctx.Deadline()
		h.firstDeadline <- deadline
		if h.releaseFirst != nil {
			select {
			case <-ctx.Done():
				close(h.firstReturned)
				return ctx.Err()
			case <-h.releaseFirst:
				close(h.firstReturned)
				return errors.New("transient terminal capture failure")
			}
		}
		timer := time.NewTimer(1500 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			if h.firstReturned != nil {
				close(h.firstReturned)
			}
			return ctx.Err()
		case <-timer.C:
			if h.firstReturned != nil {
				close(h.firstReturned)
			}
			return context.DeadlineExceeded
		}
	}
	close(h.retryEntered)
	<-h.releaseRetry
	return nil
}

func (h *turnChangeCaptureRetryHandler) AdmitTurnChanges(context.Context, TurnChangeAdmission, TurnChangeCheckpointClient) error {
	return nil
}

func (h *turnChangeCaptureRetryHandler) FinishTurnChanges(_ context.Context, terminal TurnChangeTerminal, _ TurnChangeCheckpointClient) error {
	h.mu.Lock()
	h.attempts++
	attempt := h.attempts
	h.mu.Unlock()
	h.terminals <- terminal
	if attempt == 1 {
		return errors.New("terminal persistence unavailable")
	}
	return nil
}

var _ TurnChangeCaptureHandler = (*turnChangeCaptureRetryHandler)(nil)

type turnChangeCaptureBarrierHandler struct {
	admitted         chan TurnChangeAdmission
	releaseAdmission chan struct{}
	terminalEntered  chan TurnChangeTerminal
	releaseTerminal  chan struct{}
	finishErr        error
}

func (h *turnChangeCaptureBarrierHandler) AdmitTurnChanges(_ context.Context, admission TurnChangeAdmission, _ TurnChangeCheckpointClient) error {
	if h.admitted != nil {
		h.admitted <- admission
	}
	if h.releaseAdmission != nil {
		<-h.releaseAdmission
	}
	return nil
}

func (h *turnChangeCaptureBarrierHandler) FinishTurnChanges(_ context.Context, terminal TurnChangeTerminal, _ TurnChangeCheckpointClient) error {
	if h.terminalEntered != nil {
		h.terminalEntered <- terminal
	}
	if h.releaseTerminal != nil {
		<-h.releaseTerminal
	}
	return h.finishErr
}

var _ TurnChangeCaptureHandler = (*turnChangeCaptureBarrierHandler)(nil)

func TestTurnChangeRestoreInProgressRequiresStartingExecutionWithoutClient(t *testing.T) {
	manager := newTestManager(t)
	require.False(t, manager.TurnChangeRestoreInProgress("missing"))

	execution := &AgentExecution{
		ID: "execution-restore", SessionID: "session-restore", Status: v1.AgentStatusStarting,
	}
	require.NoError(t, manager.executionStore.Add(execution))
	require.True(t, manager.TurnChangeRestoreInProgress("session-restore"))

	execution.Status = v1.AgentStatusReady
	require.False(t, manager.TurnChangeRestoreInProgress("session-restore"))

	execution.Status = v1.AgentStatusStarting
	execution.agentctl = agentctl.NewClient("127.0.0.1", 1, newTestLogger())
	require.False(t, manager.TurnChangeRestoreInProgress("session-restore"))
}
