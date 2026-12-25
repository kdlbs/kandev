package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1: every session override survives
// the HTTP decode with its normalized value, including explicit false.
func TestHTTPMoveTaskPreviewCarriesSessionOverrides(t *testing.T) {
	gin.SetMode(gin.TestMode)
	task := &models.Task{ID: "task-overrides", WorkspaceID: "workspace-1", WorkflowID: "wf-source", WorkflowStepID: "step-source"}
	repo := &moveTaskConflictRepo{task: task, workflows: map[string]*models.Workflow{
		"wf-target": {ID: "wf-target", WorkspaceID: task.WorkspaceID},
	}}
	previewer := &captureWorkflowMovePreviewer{result: &orchestrator.WorkflowMovePreview{TaskID: task.ID}}
	h := newMovePreviewHandler(t, repo, previewer, newTestLogger(t))
	router := gin.New()
	router.POST("/api/v1/tasks/:id/move-preview", h.httpMoveTaskPreview)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/"+task.ID+"/move-preview", strings.NewReader(`{
		"workflow_id": "wf-target",
		"workflow_step_id": "step-target",
		"entry_options": {
			"agent_profile_id": " profile-qa ",
			"model": " mock-smart ",
			"config_options": {"effort": " high "},
			"session_mode": " plan ",
			"plan_mode": false,
			"auto_start": false
		}
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	options := previewer.request.EntryOptions
	require.NotNil(t, options)
	assert.Equal(t, "profile-qa", options.AgentProfileID)
	assert.Equal(t, "mock-smart", options.Model)
	assert.Equal(t, map[string]string{"effort": "high"}, options.ConfigOptions)
	assert.Equal(t, "plan", options.SessionMode)
	require.NotNil(t, options.PlanMode)
	assert.False(t, *options.PlanMode)
	require.NotNil(t, options.AutoStart)
	assert.False(t, *options.AutoStart)
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1: an unknown entry option is
// rejected instead of ignored.
func TestHTTPMoveTaskPreviewRejectsUnknownEntryOption(t *testing.T) {
	gin.SetMode(gin.TestMode)
	task := &models.Task{ID: "task-unknown", WorkspaceID: "workspace-1", WorkflowID: "wf-source", WorkflowStepID: "step-source"}
	repo := &moveTaskConflictRepo{task: task, workflows: map[string]*models.Workflow{
		"wf-target": {ID: "wf-target", WorkspaceID: task.WorkspaceID},
	}}
	previewer := &captureWorkflowMovePreviewer{result: &orchestrator.WorkflowMovePreview{TaskID: task.ID}}
	h := newMovePreviewHandler(t, repo, previewer, newTestLogger(t))
	router := gin.New()
	router.POST("/api/v1/tasks/:id/move-preview", h.httpMoveTaskPreview)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/"+task.ID+"/move-preview", strings.NewReader(`{
		"workflow_id": "wf-target", "workflow_step_id": "step-target",
		"entry_options": {"set_as_original": true}
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, 0, previewer.calls)
}
