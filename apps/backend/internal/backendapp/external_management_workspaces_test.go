package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

func TestExternalManagementWorkspaceAndWorkflowRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	grant := store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{f.workspace}},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces},
	}
	token, _ := f.tokenWithGrant(t, grant)
	workspacePath := "/api/v1/external/workspaces/" + f.workspace

	workspace := f.do(http.MethodGet, workspacePath, token, "")
	require.Equal(t, http.StatusOK, workspace.Code, workspace.Body.String())
	var workspaceBody map[string]any
	require.NoError(t, json.Unmarshal(workspace.Body.Bytes(), &workspaceBody))
	require.Equal(t, f.workspace, workspaceBody["id"])
	require.NotContains(t, workspaceBody, "owner_id")
	require.NotContains(t, workspaceBody, "unit_id")

	createdWorkflow := f.do(http.MethodPost, workspacePath+"/workflows", token,
		`{"name":"External flow","description":"Safe basic workflow"}`)
	require.Equal(t, http.StatusCreated, createdWorkflow.Code, createdWorkflow.Body.String())
	var workflowBody struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(createdWorkflow.Body.Bytes(), &workflowBody))
	require.NotEmpty(t, workflowBody.ID)
	workflowPath := workspacePath + "/workflows/" + workflowBody.ID
	workflowList := f.do(http.MethodGet, workspacePath+"/workflows", token, "")
	require.Equal(t, http.StatusOK, workflowList.Code, workflowList.Body.String())
	var listedWorkflows struct {
		Workflows []struct {
			ID string `json:"id"`
		} `json:"workflows"`
	}
	require.NoError(t, json.Unmarshal(workflowList.Body.Bytes(), &listedWorkflows))
	require.Contains(t, listedWorkflows.Workflows, struct {
		ID string `json:"id"`
	}{ID: workflowBody.ID})
	workflowRead := f.do(http.MethodGet, workflowPath, token, "")
	require.Equal(t, http.StatusOK, workflowRead.Code, workflowRead.Body.String())
	foreignWorkflow := f.do(http.MethodGet,
		workspacePath+"/workflows/"+f.otherWorkflow, token, "")
	require.Equal(t, http.StatusNotFound, foreignWorkflow.Code, foreignWorkflow.Body.String())

	createdStep := f.do(http.MethodPost, workflowPath+"/steps", token, `{"name":"Ready","color":"blue"}`)
	require.Equal(t, http.StatusCreated, createdStep.Code, createdStep.Body.String())
	var stepBody struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(createdStep.Body.Bytes(), &stepBody))
	require.NotEmpty(t, stepBody.ID)
	stepList := f.do(http.MethodGet, workflowPath+"/steps", token, "")
	require.Equal(t, http.StatusOK, stepList.Code, stepList.Body.String())
	stepRead := f.do(http.MethodGet, workflowPath+"/steps/"+stepBody.ID, token, "")
	require.Equal(t, http.StatusOK, stepRead.Code, stepRead.Body.String())

	updatedStep := f.do(http.MethodPatch, workflowPath+"/steps/"+stepBody.ID, token, `{"name":"Ready for work"}`)
	require.Equal(t, http.StatusOK, updatedStep.Code, updatedStep.Body.String())

	deniedDelete := f.do(http.MethodDelete, workflowPath+"/steps/"+stepBody.ID, token, "")
	require.Equal(t, http.StatusForbidden, deniedDelete.Code, deniedDelete.Body.String())
}

func TestExternalManagementWorkflowStepPatchPreservesHiddenEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	ctx := context.Background()
	require.NoError(t, f.harness.workflowSvc.CreateStep(ctx, &wfmodels.WorkflowStep{
		WorkflowID: f.otherWorkflow, Name: "Other start", IsStartStep: true,
	}))
	target := createExternalManagementTask(t, f, f.other, f.otherWorkflow, "Out-of-scope event task")
	events := wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{
		{Type: wfmodels.OnEnterQueueRun, Config: map[string]any{"task_id": target.ID}},
		{Type: wfmodels.OnEnterQueueRun, Config: map[string]any{"task_id": wfmodels.QueueRunTaskIDThis}},
	}}
	step := &wfmodels.WorkflowStep{WorkflowID: f.workflow, Name: "Stored events", Position: 1, Events: events}
	require.NoError(t, f.harness.workflowSvc.CreateStep(ctx, step))
	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{f.workspace},
		},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantConfigureExecution},
	})
	path := "/api/v1/external/workspaces/" + f.workspace + "/workflows/" + f.workflow + "/steps/" + step.ID

	read := f.do(http.MethodGet, path, token, "")
	require.Equal(t, http.StatusOK, read.Code, read.Body.String())
	require.NotContains(t, read.Body.String(), target.ID)
	var projection struct {
		Events wfmodels.StepEvents `json:"events"`
	}
	require.NoError(t, json.Unmarshal(read.Body.Bytes(), &projection))
	require.Equal(t, events.OnEnter[1:], projection.Events.OnEnter)

	for _, patch := range []string{
		`{"name":"Edited step"}`, externalManagementJSON(t, projection),
	} {
		update := f.do(http.MethodPatch, path, token, patch)
		require.Equal(t, http.StatusConflict, update.Code, update.Body.String())
		require.Contains(t, update.Body.String(), "workflow_step_events_unavailable")
		require.NotContains(t, update.Body.String(), target.ID)
	}
	stored, err := f.harness.workflowSvc.GetStep(ctx, step.ID)
	require.NoError(t, err)
	require.Equal(t, step.Name, stored.Name)
	require.Equal(t, events, stored.Events)
}

func TestExternalManagementWorkspaceCreateAndDiscoveryCombineOperationFamilies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	combined, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{f.workspace},
		},
		Access: store.ExternalAgentAccessManage,
		ManagementGrants: []string{
			store.ExternalAgentGrantTasks,
			store.ExternalAgentGrantSessions,
			store.ExternalAgentGrantWorkspaces,
			store.ExternalAgentGrantConfigureExecution,
			store.ExternalAgentGrantDelete,
		},
	})
	discovery := externalManagementCapabilitiesResponse(t, f, combined)
	for _, operation := range []string{"getWorkspace", "listWorkflows", "getWorkflow"} {
		require.Contains(t, discovery.Operations.Read, operation, "operation %s", operation)
	}
	for _, operation := range []string{
		"submitTask", "startTaskSession", "stopTaskSession", "createWorkflow",
		"updateWorkflow", "deleteWorkflow", "reorderWorkflowSteps",
	} {
		require.Contains(t, discovery.Operations.Write, operation, "operation %s", operation)
	}

	creator, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces},
	})
	created := f.do(http.MethodPost, "/api/v1/external/workspaces", creator,
		`{"name":"Created from API","description":"Personal workspace"}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var workspace struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &workspace))
	require.NotEmpty(t, workspace.ID)
	page := externalManagementListPage(t, f, creator, "")
	var found bool
	for _, item := range page.Workspaces {
		if item.ID == workspace.ID {
			found = true
		}
	}
	require.True(t, found, "created workspace must be discoverable through all-accessible reach")
}

func TestExternalManagementPatchVersionsAndExecutionOptIn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{f.workspace}},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces},
	})
	workspacePath := "/api/v1/external/workspaces/" + f.workspace
	stale := `"expected_updated_at":"2000-01-01T00:00:00Z"`

	staleWorkspace := f.do(http.MethodPatch, workspacePath, token,
		`{"name":"Stale workspace name",`+stale+`}`)
	require.Equal(t, http.StatusConflict, staleWorkspace.Code, staleWorkspace.Body.String())
	workspace, err := f.harness.taskSvc.GetWorkspace(f.userContext(t), f.workspace)
	require.NoError(t, err)
	require.Equal(t, "Homelab", workspace.Name)

	deniedFalseSetting := f.do(http.MethodPatch, workspacePath, token, `{"acp_idle_suspension_enabled":false}`)
	require.Equal(t, http.StatusForbidden, deniedFalseSetting.Code, deniedFalseSetting.Body.String())

	createdWorkflow := f.do(http.MethodPost, workspacePath+"/workflows", token, `{"name":"Versioned flow"}`)
	require.Equal(t, http.StatusCreated, createdWorkflow.Code, createdWorkflow.Body.String())
	var workflow struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(createdWorkflow.Body.Bytes(), &workflow))
	workflowPath := workspacePath + "/workflows/" + workflow.ID
	staleWorkflow := f.do(http.MethodPatch, workflowPath, token,
		`{"name":"Stale workflow name",`+stale+`}`)
	require.Equal(t, http.StatusConflict, staleWorkflow.Code, staleWorkflow.Body.String())
	readWorkflow := f.do(http.MethodGet, workflowPath, token, "")
	require.Equal(t, http.StatusOK, readWorkflow.Code, readWorkflow.Body.String())
	var workflowRead struct {
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(readWorkflow.Body.Bytes(), &workflowRead))
	require.Equal(t, "Versioned flow", workflowRead.Name)

	deniedEmptyPrompt := f.do(http.MethodPost, workspacePath+"/workflows", token,
		`{"name":"Prompt denied","prompt":""}`)
	require.Equal(t, http.StatusForbidden, deniedEmptyPrompt.Code, deniedEmptyPrompt.Body.String())
	deniedFalseStart := f.do(http.MethodPost, workflowPath+"/steps", token,
		`{"name":"Not a start step","color":"blue","is_start_step":false}`)
	require.Equal(t, http.StatusForbidden, deniedFalseStart.Code, deniedFalseStart.Body.String())
	unknownField := f.do(http.MethodPatch, workflowPath, token, `{"unknown":"ignored"}`)
	require.Equal(t, http.StatusBadRequest, unknownField.Code, unknownField.Body.String())
}

func TestExternalManagementWorkspaceCreateAndConfirmedDeleteAdmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	selected, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{f.workspace}},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantDelete},
	})
	selectedCreate := f.do(http.MethodPost, "/api/v1/external/workspaces", selected, `{"name":"Should not exist"}`)
	require.Equal(t, http.StatusForbidden, selectedCreate.Code, selectedCreate.Body.String())

	withoutDelete, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{f.workspace}},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces},
	})
	workspacePath := "/api/v1/external/workspaces/" + f.workspace
	deniedDelete := f.do(http.MethodDelete, workspacePath, withoutDelete, `{"confirm_name":"Homelab"}`)
	require.Equal(t, http.StatusForbidden, deniedDelete.Code, deniedDelete.Body.String())

	wrongName := f.do(http.MethodDelete, workspacePath, selected, `{"confirm_name":"Old name"}`)
	require.Equal(t, http.StatusConflict, wrongName.Code, wrongName.Body.String())
	deleted := f.do(http.MethodDelete, workspacePath, selected, `{"confirm_name":"Homelab"}`)
	require.Equal(t, http.StatusOK, deleted.Code, deleted.Body.String())
	missing := f.do(http.MethodGet, workspacePath, selected, "")
	require.Equal(t, http.StatusNotFound, missing.Code, missing.Body.String())
}
