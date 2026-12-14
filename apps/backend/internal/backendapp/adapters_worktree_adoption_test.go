package backendapp

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	executorpkg "github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	taskhandlers "github.com/kdlbs/kandev/apps/backend/internal/task/handlers"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

const worktreeAdoptionSectionMarker = "WORKTREE ADOPTION:"

type worktreeAdoptionLaunch struct {
	prompt string
}

// worktreeAdoptionLaunchRecorder embeds the production wrapper so the message
// handler resolves the worktree capability through the registered adapter.
// Only the launch boundary is captured.
type worktreeAdoptionLaunchRecorder struct {
	orchestratorWrapper
	launches chan worktreeAdoptionLaunch
}

func (r *worktreeAdoptionLaunchRecorder) StartCreatedSessionWithDeliverySubmission(
	_ context.Context,
	_, _, _, prompt string,
	_ orchestrator.DirectPromptStartOptions,
) (*executorpkg.TaskExecution, error) {
	r.launches <- worktreeAdoptionLaunch{prompt: prompt}
	return &executorpkg.TaskExecution{}, nil
}

// @covers AC-TASKS-AGENT-WORKTREE-ADOPTION-006.1
// @covers AC-TASKS-AGENT-WORKTREE-ADOPTION-006.2
func TestWSAddMessage_WorktreeAdoptionGuidance(t *testing.T) {
	cases := []struct {
		name            string
		executorType    string
		withEnvironment bool
		wantGuidance    bool
	}{
		{
			name:            "host worktree includes guidance",
			executorType:    string(models.ExecutorTypeWorktree),
			withEnvironment: true,
			wantGuidance:    true,
		},
		{
			name:            "host local includes guidance",
			executorType:    string(models.ExecutorTypeLocal),
			withEnvironment: true,
			wantGuidance:    true,
		},
		{
			name:            "legacy host local includes guidance",
			executorType:    "local_pc",
			withEnvironment: true,
			wantGuidance:    true,
		},
		{
			name:            "local docker omits guidance",
			executorType:    string(models.ExecutorTypeLocalDocker),
			withEnvironment: true,
			wantGuidance:    false,
		},
		{
			name:            "unresolved environment omits guidance",
			withEnvironment: false,
			wantGuidance:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			harness := newBootStateTestHarness(t)
			ctx := context.Background()
			task, session := createWorktreeAdoptionSession(t, harness, tc.executorType, tc.withEnvironment)

			log := logger.Default()
			service := orchestrator.NewService(
				orchestrator.DefaultServiceConfig(), bus.NewMemoryEventBus(log), nil,
				&taskRepositoryAdapter{repo: harness.taskRepo, svc: harness.taskSvc},
				harness.taskRepo, nil, nil, nil, log,
			)
			recorder := &worktreeAdoptionLaunchRecorder{
				orchestratorWrapper: orchestratorWrapper{svc: service},
				launches:            make(chan worktreeAdoptionLaunch, 1),
			}
			dispatcher := ws.NewDispatcher()
			taskhandlers.RegisterMessageRoutes(gin.New(), dispatcher, harness.taskSvc, recorder, log)

			request, err := ws.NewRequest("worktree-adoption-message", ws.ActionMessageAdd, map[string]interface{}{
				"task_id": task.ID, "session_id": session.ID, "content": "add the requested feature",
			})
			require.NoError(t, err)
			response, err := dispatcher.Dispatch(ctx, request)
			require.NoError(t, err)
			require.Equal(t, ws.MessageTypeResponse, response.Type, string(response.Payload))

			messages, err := harness.taskRepo.ListMessages(ctx, session.ID)
			require.NoError(t, err)
			require.Len(t, messages, 1)

			var launch worktreeAdoptionLaunch
			select {
			case launch = <-recorder.launches:
			case <-time.After(5 * time.Second):
				t.Fatal("created-session launch was not captured")
			}
			require.Equal(t, messages[0].Content, launch.prompt,
				"the saved first-turn prompt must match the launch payload")
			if tc.wantGuidance {
				require.Equal(t, 1, strings.Count(launch.prompt, worktreeAdoptionSectionMarker),
					"supported executors receive the guidance exactly once")
				require.Contains(t, launch.prompt, "add_branch_to_task_kandev with worktree_path")
			} else {
				require.NotContains(t, launch.prompt, worktreeAdoptionSectionMarker)
			}
		})
	}
}

func createWorktreeAdoptionSession(
	t *testing.T,
	harness bootStateTestHarness,
	executorType string,
	withEnvironment bool,
) (*models.Task, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	workspaces, err := harness.taskSvc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, workspaces)
	workflows, err := harness.taskSvc.ListWorkflows(ctx, workspaces[0].ID, true)
	require.NoError(t, err)
	require.NotEmpty(t, workflows)
	steps, err := harness.workflowSvc.ListStepsByWorkflow(ctx, workflows[0].ID)
	require.NoError(t, err)
	require.NotEmpty(t, steps)

	created, err := harness.taskSvc.CreateTask(ctx, &taskservice.CreateTaskRequest{
		WorkspaceID:    workspaces[0].ID,
		WorkflowID:     workflows[0].ID,
		WorkflowStepID: steps[0].ID,
		Title:          "Worktree adoption guidance",
	})
	require.NoError(t, err)

	now := time.Now().UTC()
	session := &models.TaskSession{
		ID:        "worktree-adoption-session",
		TaskID:    created.Task.ID,
		State:     models.TaskSessionStateCreated,
		IsPrimary: true,
		StartedAt: now,
		UpdatedAt: now,
	}
	if withEnvironment {
		environment := &models.TaskEnvironment{
			ID:            "worktree-adoption-environment",
			TaskID:        created.Task.ID,
			ExecutorType:  executorType,
			Status:        models.TaskEnvironmentStatusReady,
			WorkspacePath: t.TempDir(),
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		require.NoError(t, harness.taskRepo.CreateTaskEnvironment(ctx, environment))
		session.TaskEnvironmentID = environment.ID
	}
	require.NoError(t, harness.taskRepo.CreateTaskSession(ctx, session))
	return created.Task, session
}
