package handlers

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestEnrichTaskWorkflowStepNames(t *testing.T) {
	tasks := []dto.TaskDTO{{WorkflowStepID: "step-review"}, {WorkflowStepID: "step-missing"}}
	steps := []*workflowmodels.WorkflowStep{{ID: "step-review", Name: "Review"}, nil}

	enrichTaskWorkflowStepNames(tasks, steps)

	require.Equal(t, "Review", tasks[0].WorkflowStepName)
	require.Empty(t, tasks[1].WorkflowStepName)
}

func TestHandleListTasksWorkflowStepNameFollowsWorkbench(t *testing.T) {
	svc, repo, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws-step-name", Name: "Step names", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf-step-name", WorkspaceID: "ws-step-name", Name: "Step names", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, workflowRepo.CreateStep(ctx, &workflowmodels.WorkflowStep{
		ID: "step-review", WorkflowID: "wf-step-name", Name: "Review", Position: 0,
	}))
	svc.SetWorkflowStepGetter(&staticWorkflowStepGetter{steps: map[string]*workflowmodels.WorkflowStep{
		"step-review": {ID: "step-review", WorkflowID: "wf-step-name", Name: "Review", Position: 0},
	}})
	_, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-step-name", WorkflowID: "wf-step-name", WorkflowStepID: "step-review", Title: "Review task",
	})
	require.NoError(t, err)

	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}
	for _, tc := range []struct {
		name    string
		enabled bool
		want    string
	}{
		{name: "off matches main", enabled: false, want: ""},
		{name: "on includes workflow step", enabled: true, want: "Review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc.SetWorkspaceAppsEnabled(tc.enabled)
			msg := makeWSMessage(t, ws.ActionMCPListTasks, map[string]any{"workflow_id": "wf-step-name"})
			resp, err := h.handleListTasks(ctx, msg)
			require.NoError(t, err)
			var payload dto.ListTasksResponse
			require.NoError(t, json.Unmarshal(resp.Payload, &payload))
			require.Len(t, payload.Tasks, 1)
			require.Equal(t, tc.want, payload.Tasks[0].WorkflowStepName)
		})
	}
}
