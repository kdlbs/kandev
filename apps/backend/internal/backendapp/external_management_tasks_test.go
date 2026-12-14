package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

func TestExternalManagementTaskUpdateMoveAndTransfer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	ctx := context.Background()
	moveStep := &wfmodels.WorkflowStep{WorkflowID: f.workflow, Name: "Doing", Position: 1}
	require.NoError(t, f.harness.workflowSvc.CreateStep(ctx, moveStep))
	destinationStep := &wfmodels.WorkflowStep{
		WorkflowID: f.otherWorkflow, Name: "Doing", Position: 1,
	}
	require.NoError(t, f.harness.workflowSvc.CreateStep(ctx, destinationStep))
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Managed task")
	token, tokenRecord := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace, f.other))

	path := externalManagementTaskPath(f.workspace, task.ID)
	patch := externalManagementJSON(t, map[string]any{
		"title": "Edited task", "expected_updated_at": task.UpdatedAt,
	})
	response := f.do(http.MethodPatch, path, token, patch)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var edited struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &edited))
	require.Equal(t, task.ID, edited.ID)
	require.Equal(t, "Edited task", edited.Title)

	current, err := f.harness.taskSvc.GetTask(ctx, task.ID)
	require.NoError(t, err)
	stalePatch := externalManagementJSON(t, map[string]any{
		"title": "Stale edit", "expected_updated_at": task.UpdatedAt,
	})
	response = f.do(http.MethodPatch, path, token, stalePatch)
	require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), "task_version_conflict")
	unchanged, err := f.harness.taskSvc.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, current.Title, unchanged.Title)

	response = f.do(http.MethodPatch, path, token, `{"title":"Version is optional"}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	move := externalManagementJSON(t, map[string]any{
		"workflow_id": f.workflow, "workflow_step_id": moveStep.ID, "position": 0,
	})
	response = f.do(http.MethodPost, path+"/move", token, move)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"task"`)
	current, err = f.harness.taskSvc.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, moveStep.ID, current.WorkflowStepID)

	transfer := map[string]any{
		"expected_source_workspace_id":     f.workspace,
		"expected_source_workflow_id":      current.WorkflowID,
		"expected_source_workflow_step_id": current.WorkflowStepID,
		"expected_task_updated_at":         current.UpdatedAt,
		"destination_workspace_id":         f.other,
		"destination_workflow_id":          f.otherWorkflow,
		"destination_workflow_step_id":     destinationStep.ID,
		"idempotency_key":                  "external-management-transfer-1",
	}
	narrowToken, _ := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace))
	transferBody := externalManagementJSON(t, transfer)
	response = f.do(http.MethodPost, path+"/transfer", narrowToken, transferBody)
	require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
	stillSource, err := f.harness.taskSvc.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, f.workspace, stillSource.WorkspaceID)

	transfer["idempotency_key"] = "external-management-transfer-2"
	transferBody = externalManagementJSON(t, transfer)
	response = f.do(http.MethodPost, path+"/transfer", token, transferBody)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var transferred struct {
		Receipt struct {
			TaskID                 string `json:"task_id"`
			SourceWorkspaceID      string `json:"source_workspace_id"`
			DestinationWorkspaceID string `json:"destination_workspace_id"`
		} `json:"receipt"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &transferred))
	require.Equal(t, task.ID, transferred.Receipt.TaskID)
	require.Equal(t, f.workspace, transferred.Receipt.SourceWorkspaceID)
	require.Equal(t, f.other, transferred.Receipt.DestinationWorkspaceID)
	transferAuditCount := externalTransferAuditCount(f, tokenRecord.ID)
	require.Equal(t, 1, transferAuditCount)
	var nativeAuditCount int
	require.NoError(t, f.harness.db.Get(&nativeAuditCount,
		`SELECT COUNT(*) FROM task_transfer_audit WHERE task_id = ?`, task.ID))

	response = f.do(http.MethodPost, path+"/transfer", token, transferBody)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var replay struct {
		Receipt struct {
			TaskID                 string `json:"task_id"`
			SourceWorkspaceID      string `json:"source_workspace_id"`
			DestinationWorkspaceID string `json:"destination_workspace_id"`
		} `json:"receipt"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &replay))
	require.Equal(t, transferred.Receipt, replay.Receipt)
	require.Equal(t, transferAuditCount, externalTransferAuditCount(f, tokenRecord.ID),
		"receipt replay must not record a second mutation")
	var nativeReplayAuditCount int
	require.NoError(t, f.harness.db.Get(&nativeReplayAuditCount,
		`SELECT COUNT(*) FROM task_transfer_audit WHERE task_id = ?`, task.ID))
	require.Equal(t, nativeAuditCount, nativeReplayAuditCount,
		"receipt lookup must not write a transfer attempt")

	transfer["idempotency_key"] = "external-management-transfer-stale-non-replay"
	response = f.do(http.MethodPost, path+"/transfer", token, externalManagementJSON(t, transfer))
	require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
	require.Equal(t, transferAuditCount, externalTransferAuditCount(f, tokenRecord.ID))
	require.NoError(t, f.harness.db.Get(&nativeReplayAuditCount,
		`SELECT COUNT(*) FROM task_transfer_audit WHERE task_id = ?`, task.ID))
	require.Equal(t, nativeAuditCount, nativeReplayAuditCount,
		"a stale non-replay must not reach native rejection audit")
	finalTask, err := f.harness.taskSvc.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, f.other, finalTask.WorkspaceID)
	require.Equal(t, destinationStep.ID, finalTask.WorkflowStepID)
}

func TestExternalManagementTaskMoveHidesForeignDestinations(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Move destination fixture")
	foreignStep := &wfmodels.WorkflowStep{WorkflowID: f.otherWorkflow, Name: "Other step", Position: 0}
	require.NoError(t, f.harness.workflowSvc.CreateStep(context.Background(), foreignStep))
	token, _ := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace))
	path := externalManagementTaskPath(f.workspace, task.ID) + "/move"

	cases := []struct{ name, workflow, step string }{
		{"missing destination", "missing-workflow", "missing-step"},
		{"other workspace", f.otherWorkflow, foreignStep.ID},
		{"step in another workflow", f.workflow, foreignStep.ID},
		{"missing step", f.workflow, "missing-step"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := externalManagementJSON(t, map[string]any{
				"workflow_id": c.workflow, "workflow_step_id": c.step, "position": 0,
			})
			response := f.do(http.MethodPost, path, token, body)
			require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
			require.JSONEq(t, `{"error":"task or destination not found"}`, response.Body.String())
		})
	}
}

func externalTransferAuditCount(f *externalAgentFixture, tokenID string) int {
	var count int
	for _, entry := range f.logs.FilterMessage("external_agent.task_management").All() {
		fields := entry.ContextMap()
		if fields["token_id"] == tokenID && fields["operation"] == "transferTask" {
			count++
		}
	}
	return count
}

func TestExternalManagementTaskLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Lifecycle task")
	token, tokenRecord := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace))

	capabilities := externalManagementCapabilitiesResponse(t, f, token)
	require.Contains(t, capabilities.Operations.Write, "archiveTask")
	require.Contains(t, capabilities.Operations.Write, "unarchiveTask")
	require.NotContains(t, capabilities.Operations.Write, "preflightTaskDelete")
	require.NotContains(t, capabilities.Operations.Write, "deleteTask")

	handoff := taskservice.NewHandoffService(f.harness.taskRepo, nil, nil, nil, nil, nil)
	handoff.SetTaskEventPublisher(f.harness.taskSvc)
	handoff.SetTaskResourceCleaner(f.harness.taskSvc)
	f.handler.SetHandoffService(handoff)

	path := externalManagementTaskPath(f.workspace, task.ID)
	response := f.do(http.MethodPost, path+"/archive", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	archived, err := f.harness.taskSvc.GetTask(context.Background(), task.ID)
	require.NoError(t, err)
	require.NotNil(t, archived.ArchivedAt)

	var list struct {
		Tasks []struct {
			ID string `json:"id"`
		} `json:"tasks"`
		Total int `json:"total"`
	}
	response = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.workspace+"/tasks?archive=archived", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &list))
	require.Equal(t, 1, list.Total)
	require.Equal(t, task.ID, list.Tasks[0].ID)

	response = f.do(http.MethodPost, path+"/unarchive", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	restored, err := f.harness.taskSvc.GetTask(context.Background(), task.ID)
	require.NoError(t, err)
	require.Nil(t, restored.ArchivedAt)

	entries := f.logs.FilterMessage("external_agent.task_management").All()
	var archiveEvents, restoreEvents int
	for _, entry := range entries {
		fields := entry.ContextMap()
		if fields["token_id"] != tokenRecord.ID {
			continue
		}
		switch fields["operation"] {
		case "archiveTask":
			archiveEvents++
			if fields["result"] != "archived" {
				t.Fatalf("archive result = %v", fields["result"])
			}
		case "unarchiveTask":
			restoreEvents++
			if fields["result"] != "restored" {
				t.Fatalf("restore result = %v", fields["result"])
			}
		}
	}
	require.Equal(t, 1, archiveEvents)
	require.Equal(t, 1, restoreEvents)
}

func TestExternalManagementTaskDelete(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Delete fixture")
	path := externalManagementTaskPath(f.workspace, task.ID)
	handoff := taskservice.NewHandoffService(f.harness.taskRepo, nil, nil, nil, nil, nil)
	handoff.SetTaskEventPublisher(f.harness.taskSvc)
	handoff.SetTaskResourceCleaner(f.harness.taskSvc)
	f.handler.SetHandoffService(handoff)
	tasksToken, _ := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace))
	f.harness.taskSvc.SetWorktreeCleanup(externalManagementEmptyWorktreeCleanup{})
	deleteRequest := `{}`

	response := f.do(http.MethodPost, path+"/delete-preflight", tasksToken, deleteRequest)
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	response = f.do(http.MethodDelete, path, tasksToken, "")
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	unchanged, err := f.harness.taskSvc.GetTask(context.Background(), task.ID)
	require.NoError(t, err)
	require.Nil(t, unchanged.ArchivedAt)

	grant := selectedTaskManagementGrant(f.workspace)
	grant.ManagementGrants = append(grant.ManagementGrants, store.ExternalAgentGrantDelete)
	token, _ := f.tokenWithGrant(t, grant)
	otherToken, _ := f.tokenWithGrant(t, grant)
	preview := externalManagementDeletePreview(t, f, path, token, deleteRequest)

	foreignResponse := externalManagementDelete(t, f, path, otherToken, preview.ConfirmationID)
	require.Equal(t, http.StatusConflict, foreignResponse.Code, foreignResponse.Body.String())
	stillPresent, err := f.harness.taskSvc.GetTask(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, task.ID, stillPresent.ID)

	changedTitle := "Changed after preview"
	_, err = f.harness.taskSvc.UpdateTask(context.Background(), task.ID, &taskservice.UpdateTaskRequest{
		Title: &changedTitle,
	})
	require.NoError(t, err)
	staleResponse := externalManagementDelete(t, f, path, token, preview.ConfirmationID)
	require.Equal(t, http.StatusConflict, staleResponse.Code, staleResponse.Body.String())
	stillPresent, err = f.harness.taskSvc.GetTask(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, changedTitle, stillPresent.Title)

	preview = externalManagementDeletePreview(t, f, path, token, deleteRequest)

	commit := externalManagementDelete(t, f, path, token, preview.ConfirmationID)
	require.Equal(t, http.StatusOK, commit.Code, commit.Body.String())
	var deleted struct {
		Success        bool     `json:"success"`
		DeletedTaskIDs []string `json:"deleted_task_ids"`
		Pending        bool     `json:"pending"`
	}
	require.NoError(t, json.Unmarshal(commit.Body.Bytes(), &deleted))
	require.True(t, deleted.Success)
	require.Equal(t, []string{task.ID}, deleted.DeletedTaskIDs)
	require.True(t, deleted.Pending, "the focused harness has no persistent cleanup-job inspector")

	replay := externalManagementDelete(t, f, path, token, preview.ConfirmationID)
	require.Equal(t, http.StatusNotFound, replay.Code, replay.Body.String())
	_, err = f.harness.taskSvc.GetTask(context.Background(), task.ID)
	require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)
}

func createExternalManagementTask(t *testing.T, f *externalAgentFixture, workspaceID, workflowID, title string) *taskmodels.Task {
	t.Helper()
	step := externalManagementStartStep(t, f, workflowID)
	created, err := f.harness.taskSvc.CreateTask(context.Background(), &taskservice.CreateTaskRequest{
		WorkspaceID: workspaceID, WorkflowID: workflowID, WorkflowStepID: step.ID, Title: title,
	})
	require.NoError(t, err)
	require.NotNil(t, created.Task)
	return created.Task
}

func externalManagementStartStep(t *testing.T, f *externalAgentFixture, workflowID string) *wfmodels.WorkflowStep {
	t.Helper()
	steps, err := f.harness.workflowSvc.ListStepsByWorkflow(context.Background(), workflowID)
	require.NoError(t, err)
	for _, step := range steps {
		if step != nil && step.IsStartStep {
			return step
		}
	}
	require.FailNow(t, "workflow has no start step", "workflow_id=%s", workflowID)
	return nil
}

func externalManagementJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return string(encoded)
}

func externalManagementTaskPath(workspaceID, taskID string) string {
	return "/api/v1/external/workspaces/" + workspaceID + "/tasks/" + taskID
}

func externalManagementDeletePreview(
	t *testing.T,
	f *externalAgentFixture,
	path, token, body string,
) struct {
	ConfirmationID string `json:"confirmation_id"`
} {
	t.Helper()
	response := f.do(http.MethodPost, path+"/delete-preflight", token, body)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var preview struct {
		ConfirmationID string `json:"confirmation_id"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &preview))
	require.NotEmpty(t, preview.ConfirmationID)
	return preview
}

func externalManagementDelete(
	t *testing.T,
	f *externalAgentFixture,
	path, token, confirmationID string,
) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodDelete, path, nil)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("X-Kandev-Task-Delete-Confirmation", confirmationID)
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	return response
}

type externalManagementEmptyWorktreeCleanup struct{}

func (externalManagementEmptyWorktreeCleanup) OnTaskDeleted(context.Context, string) error {
	return nil
}

func (externalManagementEmptyWorktreeCleanup) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return nil, nil
}

func (externalManagementEmptyWorktreeCleanup) InspectDirtyWorktrees(context.Context, []*worktree.Worktree) ([]worktree.DirtyWorktree, error) {
	return nil, nil
}
