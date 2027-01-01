package lifecycle

import (
	"path/filepath"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestRecoveredExecutionUsesRecordedNativeWorkspace(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	for _, tc := range []struct {
		name, recorded, want string
		selected             bool
	}{
		{name: "task root", recorded: root, want: root, selected: true},
		{name: "first worktree", recorded: first, want: first, selected: true},
		{name: "no generation", recorded: root, want: first},
		{name: "unsupported recorded directory", recorded: filepath.Join(root, "later"), want: first},
		{name: "container", recorded: "/container/workspace", want: first},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := newTestManager(t)
			mgr.SetWorkspaceInfoProvider(&fakeTaskEnvironmentProvider{info: &WorkspaceInfo{
				TaskEnvironmentID: "env", WorkspacePath: tc.recorded, NativeWorkspaceSelected: tc.selected,
			}})
			execution := &AgentExecution{TaskID: "task", SessionID: "session", WorkspacePath: first}
			require.NoError(t, mgr.hydrateRecoveredTaskEnvironmentID(t.Context(), execution))
			require.Equal(t, tc.want, execution.WorkspacePath)
		})
	}
}

func TestRecoveredExecutionUsesRecordedNativeWorkspaceOnReset(t *testing.T) {
	mgr := newTestManager(t)
	root := t.TempDir()
	mgr.SetWorkspaceInfoProvider(&fakeTaskEnvironmentProvider{info: &WorkspaceInfo{
		TaskEnvironmentID: "env", WorkspacePath: root, NativeWorkspaceSelected: true,
	}})
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modelState = restartDefaultModelState()
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	require.NoError(t, client.StreamUpdates(t.Context(), func(event agentctl.AgentEvent) {}, nil, nil))
	execution := &AgentExecution{
		ID: "exec", TaskID: "task", SessionID: "session", AgentProfileID: "profile-1", AgentCommand: "auggie --model test",
		Status: v1.AgentStatusRunning, WorkspacePath: filepath.Join(root, "first"),
		sessionInitialized: true, agentctl: client, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setACPSessionID("old-session")
	require.NoError(t, mgr.hydrateRecoveredTaskEnvironmentID(t.Context(), execution))
	require.NoError(t, mgr.executionStore.Add(execution))
	require.NoError(t, mgr.ResetAgentContext(t.Context(), execution.ID))
	mock.mu.Lock()
	defer mock.mu.Unlock()
	require.Equal(t, root, mock.resetCWD)
}
