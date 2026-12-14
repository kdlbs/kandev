package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type primarySessionWorkspaceProvider struct {
	*mockWorkspaceInfoProvider
	sessions []*models.TaskSession
	// promoted becomes the primary on the second session-list read.
	promoted        *models.TaskSession
	reads           atomic.Int32
	onWorkspaceInfo func()
}

func TestGetOrEnsureExecutionForTaskEnvironmentWithoutPrimarySession(t *testing.T) {
	child := &models.TaskSession{ID: "session-child", TaskID: "task-child", TaskEnvironmentID: "env-shared"}
	mgr, _ := newSharedEnvironmentOwnerManager(t, child)

	got, err := mgr.GetOrEnsureExecutionForTaskEnvironment(context.Background(), child.TaskID, child.TaskEnvironmentID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.SessionID != child.ID || got.TaskID != child.TaskID || got.TaskEnvironmentID != child.TaskEnvironmentID {
		t.Fatalf("execution = %v, want the terminal owner's matching session", got)
	}
}

func TestExistingTerminalClientFindsOnlyLiveTaskOwner(t *testing.T) {
	child := &models.TaskSession{ID: "session-child", TaskID: "task-child", TaskEnvironmentID: "env-shared"}
	mgr, backend := newSharedEnvironmentOwnerManager(t, child)
	ctx := context.Background()
	scope := types.ShellTerminalScope{TaskID: child.TaskID, EnvironmentID: child.TaskEnvironmentID}
	id, acquire := mgr.ExistingTerminalClient(ctx, scope)
	require.Empty(t, id)
	require.Nil(t, acquire)
	require.Zero(t, backend.createCount.Load())

	client := newReadyAgentctlClient(t, newTestLogger())
	require.NoError(t, mgr.executionStore.Add(&AgentExecution{
		ID: "exec-child", SessionID: child.ID, TaskID: child.TaskID, TaskEnvironmentID: child.TaskEnvironmentID,
		RuntimeName: executor.NamePluginRemote, Status: v1.AgentStatusRunning, agentctl: client,
	}))
	id, acquire = mgr.ExistingTerminalClient(ctx, scope)
	require.Equal(t, "exec-child", id)
	require.NotNil(t, acquire)
	got, release := acquire()
	defer release()
	require.Same(t, client, got)
	require.Zero(t, backend.createCount.Load())
}

func (p *primarySessionWorkspaceProvider) ListTaskSessions(_ context.Context, taskID string) ([]*models.TaskSession, error) {
	promoted := p.reads.Add(1) > 1 && p.promoted != nil && p.promoted.TaskID == taskID
	var sessions []*models.TaskSession
	for _, session := range p.sessions {
		if session != nil && session.TaskID == taskID {
			snapshot := *session
			snapshot.IsPrimary = snapshot.IsPrimary && !promoted
			sessions = append(sessions, &snapshot)
		}
	}
	if promoted {
		sessions = append(sessions, p.promoted)
	}
	return sessions, nil
}

func (p *primarySessionWorkspaceProvider) GetWorkspaceInfoForSession(ctx context.Context, taskID, sessionID string) (*WorkspaceInfo, error) {
	if p.onWorkspaceInfo != nil {
		update := p.onWorkspaceInfo
		p.onWorkspaceInfo = nil
		update()
	}
	return p.mockWorkspaceInfoProvider.GetWorkspaceInfoForSession(ctx, taskID, sessionID)
}

func newSharedEnvironmentOwnerManager(t *testing.T, child *models.TaskSession) (*Manager, *createInstanceExecutor) {
	t.Helper()
	provider := &primarySessionWorkspaceProvider{
		mockWorkspaceInfoProvider: &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{
			child.ID: {
				TaskID: child.TaskID, SessionID: child.ID, TaskEnvironmentID: "env-shared",
				WorkspacePath: "/workspace/shared", AgentID: "auggie",
			},
		}},
		sessions: []*models.TaskSession{child},
	}
	mgr, backend := newEnvironmentExecutionTestManager(t, provider)
	mgr.executorProfileReader = &fakeExecutorProfileReader{
		session: child,
		env: &models.TaskEnvironment{
			ID: "env-shared", TaskID: "task-parent", Status: models.TaskEnvironmentStatusReady,
		},
	}
	parent := &AgentExecution{
		ID: "exec-parent", TaskID: "task-parent", SessionID: "session-parent",
		TaskEnvironmentID: "env-shared", Status: v1.AgentStatusRunning,
		agentctl: newReadyAgentctlClient(t, newTestLogger()),
	}
	if err := mgr.executionStore.Add(parent); err != nil {
		t.Fatalf("add parent execution: %v", err)
	}
	return mgr, backend
}

func TestGetOrEnsureExecutionForTaskEnvironmentUsesMatchingNonPrimarySession(t *testing.T) {
	child := &models.TaskSession{ID: "session-child", TaskID: "task-child", TaskEnvironmentID: "env-shared"}
	mgr, backend := newSharedEnvironmentOwnerManager(t, child)
	provider := mgr.workspaceInfoProvider.(*primarySessionWorkspaceProvider)
	primary := &models.TaskSession{ID: "session-primary", TaskID: "task-child", TaskEnvironmentID: "env-other", IsPrimary: true}
	provider.sessions = []*models.TaskSession{primary, child}

	got, err := mgr.GetOrEnsureExecutionForTaskEnvironment(context.Background(), "task-child", "env-shared")
	if err != nil {
		t.Fatalf("GetOrEnsureExecutionForTaskEnvironment: %v", err)
	}
	if got.TaskID != "task-child" || got.SessionID != child.ID || got.TaskEnvironmentID != "env-shared" {
		t.Fatalf("execution owner = %s/%s/%s, want task-child/%s/env-shared", got.TaskID, got.SessionID, got.TaskEnvironmentID, child.ID)
	}
	if backend.createCount.Load() != 1 {
		t.Fatalf("CreateInstance calls = %d, want 1 for the matching non-primary session", backend.createCount.Load())
	}
}

func TestGetOrEnsureExecutionForTaskEnvironmentRejectsBindingChangeBeforeAdmission(t *testing.T) {
	child := &models.TaskSession{ID: "session-child", TaskID: "task-child", TaskEnvironmentID: "env-shared"}
	mgr, backend := newSharedEnvironmentOwnerManager(t, child)
	provider := mgr.workspaceInfoProvider.(*primarySessionWorkspaceProvider)
	profileReader := mgr.executorProfileReader.(*fakeExecutorProfileReader)
	provider.onWorkspaceInfo = func() {
		child.TaskEnvironmentID = "env-new"
		provider.infos[child.ID].TaskEnvironmentID = "env-new"
		profileReader.env = &models.TaskEnvironment{
			ID: "env-new", TaskID: "task-child", Status: models.TaskEnvironmentStatusReady,
		}
	}

	got, err := mgr.GetOrEnsureExecutionForTaskEnvironment(context.Background(), "task-child", "env-shared")
	if !errors.Is(err, ErrSessionWorkspaceNotReady) {
		t.Fatalf("error = %v (execution returned: %t), want ErrSessionWorkspaceNotReady", err, got != nil)
	}
	if got != nil {
		t.Fatalf("execution = %s/%s/%s, want none after the environment binding changed", got.TaskID, got.SessionID, got.TaskEnvironmentID)
	}
	if backend.createCount.Load() != 0 {
		t.Fatalf("CreateInstance calls = %d, want 0 after the environment binding changed", backend.createCount.Load())
	}
}

func TestGetOrEnsureExecutionForTaskEnvironmentDoesNotBorrowSiblingExecution(t *testing.T) {
	child := &models.TaskSession{ID: "session-child", TaskID: "task-child", TaskEnvironmentID: "env-shared"}
	mgr, backend := newSharedEnvironmentOwnerManager(t, child)

	got, err := mgr.GetOrEnsureExecutionForTaskEnvironment(context.Background(), "task-child", "env-shared")
	if err != nil {
		t.Fatalf("GetOrEnsureExecutionForTaskEnvironment: %v", err)
	}
	if got.TaskID != "task-child" || got.SessionID != "session-child" || got.TaskEnvironmentID != "env-shared" {
		t.Fatalf("execution owner = %s/%s/%s, want task-child/session-child/env-shared",
			got.TaskID, got.SessionID, got.TaskEnvironmentID)
	}
	if backend.createCount.Load() != 1 {
		t.Fatalf("CreateInstance calls = %d, want 1 for the owner session", backend.createCount.Load())
	}

	again, err := mgr.GetOrEnsureExecutionForTaskEnvironment(context.Background(), "task-child", "env-shared")
	if err != nil {
		t.Fatalf("second GetOrEnsureExecutionForTaskEnvironment: %v", err)
	}
	if again.ID != got.ID || backend.createCount.Load() != 1 {
		t.Fatalf("reopen execution = %s (creates %d), want cached %s", again.ID, backend.createCount.Load(), got.ID)
	}
}

// A primary-session change while the owner execution restores must not hand
// the terminal the previous primary's execution.
func TestGetOrEnsureExecutionForTaskEnvironmentRejectsPrimaryChangeDuringRestore(t *testing.T) {
	child := &models.TaskSession{ID: "session-child", TaskID: "task-child", TaskEnvironmentID: "env-shared", IsPrimary: true}
	mgr, _ := newSharedEnvironmentOwnerManager(t, child)
	provider := mgr.workspaceInfoProvider.(*primarySessionWorkspaceProvider)
	provider.promoted = &models.TaskSession{ID: "session-child-2", TaskID: "task-child", TaskEnvironmentID: "env-shared", IsPrimary: true}

	got, err := mgr.GetOrEnsureExecutionForTaskEnvironment(context.Background(), "task-child", "env-shared")
	if !errors.Is(err, ErrSessionWorkspaceNotReady) {
		t.Fatalf("error = %v (execution returned: %t), want ErrSessionWorkspaceNotReady", err, got != nil)
	}
	if got != nil {
		t.Fatalf("execution = %s/%s, want none after the primary changed", got.TaskID, got.SessionID)
	}
	if provider.reads.Load() < 2 {
		t.Fatalf("session list reads = %d, want the post-restore re-read", provider.reads.Load())
	}
}
