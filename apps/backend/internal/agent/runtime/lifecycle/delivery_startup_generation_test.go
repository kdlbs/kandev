package lifecycle

import (
	"context"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"

	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func retainSuccessfulDeliveryStartup(execution *AgentExecution) *deliveryStartupAttempt {
	attempt := execution.beginDeliveryStartupAttempt(context.Background())
	attempt.finishNegotiation(nil)
	attempt.finishNative(nil)
	return attempt
}

func TestDeliveryStreamStartupSnapshotUsesCurrentGenerationAfterSuccessfulAttempt(t *testing.T) {
	execution := &AgentExecution{ID: "exec-retained-startup"}
	execution.beginStartupAttempt()
	retainSuccessfulDeliveryStartup(execution)
	replacementGeneration := execution.beginStartupAttempt()

	generation, attempt := execution.deliveryStreamStartupSnapshot()
	require.Equal(t, replacementGeneration, generation)
	require.Nil(t, attempt, "a successful attempt from a retired generation must not own the replacement stream")
}

func TestDeliveryStreamStartupSnapshotPairsReplacementAttemptWithGeneration(t *testing.T) {
	execution := &AgentExecution{ID: "exec-replacement-startup"}
	execution.beginStartupAttempt()
	retainSuccessfulDeliveryStartup(execution)
	execution.beginStartupAttempt()
	replacement := execution.beginDeliveryStartupAttempt(context.Background())

	generation, attempt := execution.deliveryStreamStartupSnapshot()
	require.Equal(t, replacement.startupGeneration, generation)
	require.Same(t, replacement, attempt)
}

func TestDeliveryStreamStartupSnapshotRefusesUnfinishedOlderAttempt(t *testing.T) {
	execution := &AgentExecution{ID: "exec-running-startup"}
	execution.beginStartupAttempt()
	unfinished := execution.beginDeliveryStartupAttempt(context.Background())
	replacementGeneration := execution.beginStartupAttempt()

	generation, attempt := execution.deliveryStreamStartupSnapshot()
	require.Equal(t, unfinished.startupGeneration, generation)
	require.Same(t, unfinished, attempt)
	require.Less(t, generation, replacementGeneration)

	err := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil).dialUpdatesStream(
		execution, nil, updatesStreamDialOptions{startupGeneration: replacementGeneration},
	)
	require.ErrorIs(t, err, errUpdatesStreamReattachSuperseded,
		"an unfinished older attempt must still be refused as superseded")
}

func TestContextResetReconnectsAfterRetainedSuccessfulStartup(t *testing.T) {
	mgr := newTestManager(t)
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.failSessionReset = true
	mock.newModelState = restartDefaultModelState()

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := &AgentExecution{
		ID:             "exec-startup-generation-reset",
		TaskID:         "task-1",
		SessionID:      "session-1",
		AgentProfileID: "profile-1",
		AgentCommand:   "auggie --model test",
		Status:         v1.AgentStatusRunning,
		WorkspacePath:  "/workspace",
		agentctl:       client,
		promptDoneCh:   make(chan PromptCompletionSignal, 1),
	}
	exec.setACPSessionID("old-session")
	exec.setSessionInitialized(true)
	exec.beginStartupAttempt()
	retainSuccessfulDeliveryStartup(exec)
	require.NoError(t, mgr.executionStore.Add(exec))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, mgr.ResetAgentContext(ctx, exec.ID),
		"a retained successful startup attempt must not block the reset stream")
	require.Equal(t, "new-session-123", exec.ACPSessionID())
	require.Equal(t, v1.AgentStatusReady, exec.Status)
	require.Contains(t, mock.getWSActions(), "agent.session.reset")
	require.Contains(t, mock.getHTTPActions(), "start")
}
