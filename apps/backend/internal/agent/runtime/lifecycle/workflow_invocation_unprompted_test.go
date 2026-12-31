package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type unpromptedBindFixture struct {
	mgr       *Manager
	execution *AgentExecution
	mock      *restartMockAgentctlServer
	ctx       context.Context
}

// newUnpromptedBindFixture builds a ready execution on an agent that needs a
// fresh process to reattach: codex-acp resumes, auggie only loads.
func newUnpromptedBindFixture(t *testing.T, agentName, loadError string) unpromptedBindFixture {
	t.Helper()
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: agentName, Model: restartDefaultModelState().CurrentModelID,
	}}
	mgr.SetMCPSelectionStateRepository(newSessionMCPStateFake())
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsSessionLoad = true
	mock.supportsSessionResume = agentName == "codex-acp"
	mock.workflowEndpointConnected = true
	mock.sessionLoadError = loadError
	mock.newModelState = restartDefaultModelState()
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	_, err := client.Initialize(ctx, "kandev", "1")
	require.NoError(t, err)

	execution := newSessionMCPExecution(client)
	execution.AgentCommand = agentName
	execution.AgentArgs = []string{"acp"}
	execution.Status = v1.AgentStatusReady
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))
	return unpromptedBindFixture{mgr: mgr, execution: execution, mock: mock, ctx: ctx}
}

// @covers AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3
// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestSetWorkflowInvocationIDReplacesUnpromptedConversation(t *testing.T) {
	for _, agentName := range []string{"codex-acp", "auggie"} {
		t.Run(agentName, func(t *testing.T) {
			f := newUnpromptedBindFixture(t, agentName, "no rollout found")
			require.NoError(t, f.mgr.ResetAgentContext(f.ctx, f.execution.ID))
			modelsBefore := len(f.mock.getSetModelIDs())

			ctx := WithUnpromptedConversationReplacement(f.ctx)
			require.NoError(t, f.mgr.SetWorkflowInvocationID(ctx, f.execution.ID, "turn-review"))

			require.Equal(t, "new-session-123", f.execution.ACPSessionID())
			require.Equal(t, "turn-review", f.execution.workflowInvocationAttachedID())
			require.Equal(t, v1.AgentStatusReady, f.execution.Status)
			require.Equal(t, []string{"agent-stop", "configure", "start"}, f.mock.getHTTPActions())
			require.Equal(t, []string{"turn-review"}, f.mock.getSessionNewInvocationIDs())
			require.Empty(t, f.mock.getSessionLoadRequests())
			wantHandshakes := 0
			if agentName == "auggie" {
				wantHandshakes = 1
			}
			require.Equal(t, wantHandshakes, f.mock.getSessionNewHandshakes())
			require.Greater(t, len(f.mock.getSetModelIDs()), modelsBefore, "saved model must be restored")
		})
	}

	t.Run("load-only endpoint that never connects stays unattached", func(t *testing.T) {
		f := newUnpromptedBindFixture(t, "auggie", "")
		require.NoError(t, f.mgr.ResetAgentContext(f.ctx, f.execution.ID))
		f.mock.workflowEndpointConnected = false
		modelsBefore := len(f.mock.getSetModelIDs())

		ctx := WithUnpromptedConversationReplacement(f.ctx)
		err := f.mgr.SetWorkflowInvocationID(ctx, f.execution.ID, "turn-review")

		var unattached *WorkflowEndpointUnattachedError
		require.ErrorAs(t, err, &unattached)
		require.Equal(t, models.WorkflowEndpointReasonUnverified, unattached.Reason)
		require.Empty(t, f.execution.workflowInvocationAttachedID())
		require.Equal(t, "new-session-123", f.execution.ACPSessionID())
		require.Equal(t, 1, f.mock.getSessionNewHandshakes())
		require.Greater(t, len(f.mock.getSetModelIDs()), modelsBefore, "saved model must be restored")
	})

	t.Run("refused without permission", func(t *testing.T) {
		f := newUnpromptedBindFixture(t, "codex-acp", "")
		require.NoError(t, f.mgr.ResetAgentContext(f.ctx, f.execution.ID))

		err := f.mgr.SetWorkflowInvocationID(f.ctx, f.execution.ID, "turn-review")

		require.Error(t, err)
		require.Empty(t, f.mock.getHTTPActions(), "refusal must happen before the process stops")
		require.Equal(t, "reset-session-456", f.execution.ACPSessionID())
		require.Equal(t, v1.AgentStatusReady, f.execution.Status)
	})
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestSetWorkflowInvocationIDKeepsPromptedConversation(t *testing.T) {
	reset := func(t *testing.T, f unpromptedBindFixture) {
		t.Helper()
		require.NoError(t, f.mgr.ResetAgentContext(f.ctx, f.execution.ID))
	}
	prompt := func(ctx context.Context, f unpromptedBindFixture) error {
		return f.mgr.sessionManager.callAgentctlPrompt(ctx, f.execution, "hello", nil, 1, false, "")
	}
	for _, tc := range []struct {
		name    string
		arrange func(*testing.T, unpromptedBindFixture)
	}{
		{name: "prompted after a reset", arrange: func(t *testing.T, f unpromptedBindFixture) {
			reset(t, f)
			require.NoError(t, prompt(f.ctx, f))
		}},
		{name: "prompt outcome unknown", arrange: func(t *testing.T, f unpromptedBindFixture) {
			reset(t, f)
			cancelled, cancel := context.WithCancel(f.ctx)
			cancel()
			require.Error(t, prompt(cancelled, f))
		}},
		{name: "re-adopted with unknown history", arrange: func(*testing.T, unpromptedBindFixture) {}},
		{name: "loaded at startup", arrange: func(t *testing.T, f unpromptedBindFixture) {
			startSession(t, f, "acp-session-1")
			require.Len(t, f.mock.getSessionLoadRequests(), 1)
		}},
	} {
		for _, loadError := range []string{"", "no rollout found"} {
			t.Run(tc.name+"/"+loadError, func(t *testing.T) {
				f := newUnpromptedBindFixture(t, "codex-acp", loadError)
				f.mock.setSessionLoadError("")
				tc.arrange(t, f)
				f.mock.setSessionLoadError(loadError)
				nativeID := f.execution.ACPSessionID()
				loadsBefore := len(f.mock.getSessionLoadRequests())

				ctx := WithUnpromptedConversationReplacement(f.ctx)
				err := f.mgr.SetWorkflowInvocationID(ctx, f.execution.ID, "turn-review")

				if loadError == "" {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, "session restore blocked")
				}
				require.Equal(t, nativeID, f.execution.ACPSessionID())
				loads := f.mock.getSessionLoadRequests()[loadsBefore:]
				require.Len(t, loads, 1)
				require.Equal(t, nativeID, loads[0].SessionID)
				require.Empty(t, f.mock.getSessionNewInvocationIDs())
			})
		}
	}
}

// startSession runs the real startup path without a first prompt. An empty
// nativeID creates a conversation, any other value loads it.
func startSession(t *testing.T, f unpromptedBindFixture, nativeID string) {
	t.Helper()
	agentConfig, ok := f.mgr.registry.Get(f.execution.AgentCommand)
	require.True(t, ok)
	f.execution.setACPSessionID(nativeID)
	f.execution.setSessionInitialized(false)
	require.NoError(t, f.mgr.sessionManager.InitializeAndPrompt(
		f.ctx, f.execution, agentConfig, "", nil, nil,
		func(string) error { return nil }, StartModelPolicy{}, "", nil,
	))
	f.execution.setSessionInitialized(true)
	f.execution.Status = v1.AgentStatusReady
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestSetWorkflowInvocationIDReplacesConversationCreatedAtStartup(t *testing.T) {
	f := newUnpromptedBindFixture(t, "codex-acp", "no rollout found")
	startSession(t, f, "")
	require.Equal(t, "new-session-123", f.execution.ACPSessionID())

	ctx := WithUnpromptedConversationReplacement(f.ctx)
	require.NoError(t, f.mgr.SetWorkflowInvocationID(ctx, f.execution.ID, "turn-review"))

	require.Empty(t, f.mock.getSessionLoadRequests())
	require.Contains(t, f.mock.getSessionNewInvocationIDs(), "turn-review")
}

func (m *restartMockAgentctlServer) getSessionNewHandshakes() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessionNewHandshakes
}

func (m *restartMockAgentctlServer) setSessionLoadError(message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessionLoadError = message
}
