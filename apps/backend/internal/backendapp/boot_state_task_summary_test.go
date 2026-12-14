package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	taskdto "github.com/kdlbs/kandev/apps/backend/internal/task/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/webapp"
	workflowmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

func bootSummaryTaskFixture(t *testing.T) (bootStateTestHarness, *models.Workflow, *workflowmodels.WorkflowStep, *models.Task) {
	t.Helper()
	harness := newBootStateTestHarness(t)
	workspaces, err := harness.taskSvc.ListWorkspaces(t.Context())
	require.NoError(t, err)
	require.NotEmpty(t, workspaces)
	workflows, err := harness.taskSvc.ListWorkflows(t.Context(), workspaces[0].ID, true)
	require.NoError(t, err)
	require.NotEmpty(t, workflows)
	workflow := workflows[0]
	steps, err := harness.workflowSvc.ListStepsByWorkflow(t.Context(), workflow.ID)
	require.NoError(t, err)
	require.NotEmpty(t, steps)
	longDescription := strings.Repeat("é", taskdto.MaxListDescriptionRunes+200)
	active := &models.Task{
		ID:             "active-task",
		WorkspaceID:    workflow.WorkspaceID,
		WorkflowID:     workflow.ID,
		WorkflowStepID: steps[0].ID,
		Title:          "Active task",
		Description:    longDescription,
		Metadata: map[string]interface{}{
			"agent_profile_id": "profile-1",
			"unknown_blob":     map[string]interface{}{"secret": "private"},
		},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, harness.taskRepo.CreateTask(t.Context(), active))
	sidebar := &models.Task{
		ID:             "sidebar-task",
		WorkspaceID:    workflow.WorkspaceID,
		WorkflowID:     workflow.ID,
		WorkflowStepID: steps[0].ID,
		Title:          "Sidebar task",
		Description:    longDescription,
		Metadata: map[string]interface{}{
			"agent_profile_id": "profile-2",
		},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, harness.taskRepo.CreateTask(t.Context(), sidebar))
	return harness, workflow, steps[0], active
}

func TestBootStateTaskSummarySerializedRoundTripWithActiveTaskInSidebar(t *testing.T) {
	harness, _, _, _ := bootSummaryTaskFixture(t)
	req := httptest.NewRequest(http.MethodGet, "/t/active-task", nil)
	payload := bootPayload(context.Background(), req, routeParams{
		taskSvc:  harness.taskSvc,
		services: &Services{Workflow: harness.workflowSvc},
	}, webapp.ClassifyRoute("/t/active-task"), webapp.BootPayloadOptions{TaskSummary: true})
	require.NotNil(t, payload.Entities)

	// Serialize and decode the normalized entity graph exactly as the browser
	// receives it, rather than inspecting the pre-normalization builder maps.
	wire, err := json.Marshal(payload)
	require.NoError(t, err)
	var decoded struct {
		Entities struct {
			Tasks map[string]map[string]any `json:"tasks"`
		} `json:"entities"`
		RouteData struct {
			TaskDetail struct {
				SidebarTaskPage struct {
					Entries []struct {
						TaskID string `json:"task_id"`
					} `json:"entries"`
				} `json:"sidebarTaskPage"`
			} `json:"taskDetail"`
		} `json:"routeData"`
	}
	require.NoError(t, json.Unmarshal(wire, &decoded))
	activeRow := decoded.Entities.Tasks["active-task"]
	require.NotNil(t, activeRow)
	require.Equal(t, strings.Repeat("é", taskdto.MaxListDescriptionRunes+200), activeRow["description"])
	require.NotContains(t, activeRow, "projection")
	sidebarRow := decoded.Entities.Tasks["sidebar-task"]
	require.NotNil(t, sidebarRow)
	require.Equal(t, taskdto.TaskProjectionSummary, sidebarRow["projection"])
	require.Equal(t, true, sidebarRow["description_truncated"])
	require.Len(t, []rune(sidebarRow["description"].(string)), taskdto.MaxListDescriptionRunes)
	require.NotEmpty(t, decoded.RouteData.TaskDetail.SidebarTaskPage.Entries)
}

func TestBootStateTaskSummaryCompatibilityUnnegotiatedAppStateAndLegacyHTML(t *testing.T) {
	harness, workflow, _, _ := bootSummaryTaskFixture(t)
	legacyHTML := []byte(`<html><head></head><body></body></html>`)
	require.False(t, webapp.HTMLSupportsTaskSummary(legacyHTML))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	payload := bootPayload(context.Background(), req, routeParams{
		taskSvc:  harness.taskSvc,
		services: &Services{Workflow: harness.workflowSvc},
	}, webapp.ClassifyRoute("/"))
	require.NotNil(t, payload.Entities)
	activeRow, ok := payload.Entities.Tasks["active-task"].(map[string]any)
	require.True(t, ok)
	require.NotContains(t, activeRow, "projection")
	require.Equal(t, strings.Repeat("é", taskdto.MaxListDescriptionRunes+200), activeRow["description"])
	require.Contains(t, payload.Entities.Tasks, "sidebar-task")
	require.NotEmpty(t, workflow.ID)
}
