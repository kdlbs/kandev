package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/mcpmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

// fakeMcpModeTaskRepo overrides only GetTask so resolveWorkspaceInfoMcpMode
// can be tested against read outcomes that don't correspond to a real row
// (BUILD DECISION F14, docs/specs/coordinator/system-design/copilot.md#fail-closed).
type fakeMcpModeTaskRepo struct {
	taskrepo.TaskRepository
	task *models.Task
	err  error
}

func (r *fakeMcpModeTaskRepo) GetTask(context.Context, string) (*models.Task, error) {
	return r.task, r.err
}

func createMcpModeTestService(
	t *testing.T,
	task *models.Task,
	err error,
) (*Service, *MockEventBus, *sqliterepo.Repository) {
	t.Helper()
	return createTestServiceWithTaskAndSessionRepos(
		t,
		func(repo *sqliterepo.Repository) taskrepo.TaskRepository {
			return &fakeMcpModeTaskRepo{TaskRepository: repo, task: task, err: err}
		},
		func(repo *sqliterepo.Repository) taskrepo.SessionRepository {
			return repo
		},
	)
}

func TestResolveWorkspaceInfoMcpMode_EmptyTaskID(t *testing.T) {
	svc, _, _ := createTestService(t)
	mode, err := svc.resolveWorkspaceInfoMcpMode(context.Background(), "")
	require.NoError(t, err)
	require.Empty(t, mode)
}

func TestResolveWorkspaceInfoMcpMode_NilTaskIsEmptyWithNoError(t *testing.T) {
	svc, _, _ := createMcpModeTestService(t, nil, nil)
	mode, err := svc.resolveWorkspaceInfoMcpMode(context.Background(), "task-missing")
	require.NoError(t, err)
	require.Empty(t, mode)
}

func TestResolveWorkspaceInfoMcpMode_NotFoundIsEmptyWithNoError(t *testing.T) {
	svc, _, _ := createMcpModeTestService(t, nil, fmt.Errorf("get task: %w", taskrepo.ErrTaskNotFound))
	mode, err := svc.resolveWorkspaceInfoMcpMode(context.Background(), "task-missing")
	require.NoError(t, err)
	require.Empty(t, mode)
}

func TestResolveWorkspaceInfoMcpMode_OtherReadErrorFails(t *testing.T) {
	readErr := errors.New("boom")
	svc, _, _ := createMcpModeTestService(t, nil, readErr)
	_, err := svc.resolveWorkspaceInfoMcpMode(context.Background(), "task-123")
	require.Error(t, err)
	require.ErrorIs(t, err, readErr)
}

func TestResolveWorkspaceInfoMcpMode_CoordinatorOriginTask(t *testing.T) {
	svc, _, _ := createMcpModeTestService(t, &models.Task{ID: "task-coordinator", Origin: models.TaskOriginCoordinator}, nil)
	mode, err := svc.resolveWorkspaceInfoMcpMode(context.Background(), "task-coordinator")
	require.NoError(t, err)
	require.Equal(t, mcpmode.Coordinator, mode)
}

func TestResolveWorkspaceInfoMcpMode_KanbanOriginIsEmpty(t *testing.T) {
	svc, _, _ := createMcpModeTestService(t, &models.Task{ID: "task-kanban"}, nil)
	mode, err := svc.resolveWorkspaceInfoMcpMode(context.Background(), "task-kanban")
	require.NoError(t, err)
	require.Empty(t, mode)
}

// TestGetWorkspaceInfoForSession_CoordinatorOriginTaskSetsMcpMode is the
// integration-level companion: a conversation-task session for a
// coordinator-origin task must surface McpMode on the full WorkspaceInfo.
func TestGetWorkspaceInfoForSession_CoordinatorOriginTaskSetsMcpMode(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-123", WorkspaceID: "ws-1", Name: "Workflow"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "task-coordinator-convo", WorkspaceID: "ws-1", WorkflowID: "wf-123", WorkflowStepID: "step-123",
		Title: "Coordinator conversation", Priority: "medium", Origin: models.TaskOriginCoordinator,
	}))
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-coordinator-convo", TaskID: "task-coordinator-convo", AgentProfileID: "profile-1",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}))

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-coordinator-convo", "session-coordinator-convo")
	require.NoError(t, err)
	require.Equal(t, mcpmode.Coordinator, info.McpMode)
}

// TestGetWorkspaceInfoForSession_KanbanTaskLeavesMcpModeEmpty pins the
// unchanged default: an ordinary Kanban-origin task never claims the
// coordinator MCP mode.
func TestGetWorkspaceInfoForSession_KanbanTaskLeavesMcpModeEmpty(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-kanban-mcp-mode", TaskID: "task-123", AgentProfileID: "profile-1",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}))

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-kanban-mcp-mode")
	require.NoError(t, err)
	require.Empty(t, info.McpMode)
}

// TestGetWorkspaceInfoForSession_ConfiguredServiceStillFailsOnMissingTask
// pins populateWorkspaceRepositorySpecs's pre-existing behavior (BUILD
// DECISION F14): with taskRepos/repoEntities configured, a task read that
// fails with ErrTaskNotFound must still fail GetWorkspaceInfoForSession, and
// must never reach the new McpMode derivation. The session's task row is
// created for real (the FK constraint requires it); only the task lookup
// itself is swapped to observe a not-found read, mirroring a benign
// delete/lookup race rather than a schema violation.
func TestGetWorkspaceInfoForSession_ConfiguredServiceStillFailsOnMissingTask(t *testing.T) {
	svc, _, repo := createMcpModeTestService(t, nil, fmt.Errorf("get task: %w", taskrepo.ErrTaskNotFound))
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-orphan-task", TaskID: "task-123", AgentProfileID: "profile-1",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}))
	_, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-orphan-task")
	require.Error(t, err)
	require.ErrorIs(t, err, taskrepo.ErrTaskNotFound)
}
