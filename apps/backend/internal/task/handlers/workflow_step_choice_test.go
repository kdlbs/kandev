package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type stepChoiceProfileReader map[string]*settingsmodels.AgentProfile

func (r stepChoiceProfileReader) GetAgentProfile(_ context.Context, id string) (*settingsmodels.AgentProfile, error) {
	if profile, ok := r[id]; ok {
		return profile, nil
	}
	return nil, errors.New("profile not found")
}

type stepChoiceProfileValidator struct{}

func (stepChoiceProfileValidator) ValidateAgentProfileForExecutor(
	context.Context, *settingsmodels.AgentProfile, *models.Executor, *models.ExecutorProfile,
) error {
	return nil
}

type stepChoicePreviewRepo struct {
	*moveTaskConflictRepo
	workspace *models.Workspace
}

func (r *stepChoicePreviewRepo) GetWorkspace(_ context.Context, id string) (*models.Workspace, error) {
	if r.workspace != nil && r.workspace.ID == id {
		return r.workspace, nil
	}
	return nil, nil
}

func newStepChoicePreviewFixture(t *testing.T) (*TaskHandlers, *moveTaskConflictRepo, *captureWorkflowMovePreviewer) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	task := &models.Task{
		ID: "task-preview-choice", WorkspaceID: "workspace-1",
		WorkflowID: "wf-source", WorkflowStepID: "step-source", Title: "Task",
	}
	base := &moveTaskConflictRepo{
		mockRepository: mockRepository{
			executors: map[string]*models.Executor{
				"exec-default": {ID: "exec-default", Type: models.ExecutorTypeLocal, Status: models.ExecutorStatusActive},
			},
		},
		task: task,
		workflows: map[string]*models.Workflow{
			"wf-source": {ID: "wf-source", WorkspaceID: task.WorkspaceID, AgentProfileID: "profile-a"},
		},
	}
	repo := &stepChoicePreviewRepo{
		moveTaskConflictRepo: base,
		workspace:            &models.Workspace{ID: task.WorkspaceID, Name: "Workspace", DefaultExecutorID: stringPtrForStepChoice("exec-default")},
	}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
		AgentProfiles: stepChoiceProfileReader{
			"profile-a": {ID: "profile-a", Enabled: true},
			"profile-b": {ID: "profile-b", Enabled: true},
		},
		AgentProfileExecutorValidator: stepChoiceProfileValidator{},
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(&reorderHandlerStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		"step-target": {ID: "step-target", WorkflowID: "wf-source", Name: "Target", Position: 1, AgentProfileID: "profile-a"},
	}})
	previewer := &captureWorkflowMovePreviewer{
		result: &orchestrator.WorkflowMovePreview{
			TaskID:         task.ID,
			WorkflowStepID: "step-target",
			Outcome:        orchestrator.WorkflowMovePreviewOutcomeReuseCurrent,
			StepAgent: &orchestrator.WorkflowMovePreviewStepAgent{
				Mode:               orchestrator.WorkflowStepAgentModeChoice,
				EffectiveProfileID: "profile-b",
				BaselineProfileID:  "profile-a",
				BaselineSource:     orchestrator.WorkflowStepAgentBaselineStep,
			},
		},
	}
	h := &TaskHandlers{service: svc, movePreviewer: previewer, logger: log}
	return h, base, previewer
}

func stringPtrForStepChoice(value string) *string { return &value }

func TestHTTPMoveTaskPreviewForwardsStepAgentChoiceStates(t *testing.T) {
	tests := []struct {
		name            string
		field           string
		wantNil         bool
		wantChoice      string
		wantApplied     bool
		wantCandidateID string
	}{
		{name: "omitted", field: "", wantNil: true},
		{name: "selected", field: `"step_agent_profile_id":"profile-b"`, wantChoice: "profile-b", wantApplied: true, wantCandidateID: "profile-b"},
		{name: "cleared", field: `"step_agent_profile_id":""`, wantChoice: "", wantApplied: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, repo, previewer := newStepChoicePreviewFixture(t)
			payload := `{"workflow_id":"wf-source","workflow_step_id":"step-target"`
			if tc.field != "" {
				payload += "," + tc.field
			}
			payload += "}"
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/"+repo.task.ID+"/move-preview", strings.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			router := gin.New()
			router.POST("/api/v1/tasks/:id/move-preview", h.httpMoveTaskPreview)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
			require.Equal(t, 1, previewer.calls)
			if tc.wantNil {
				assert.Nil(t, previewer.request.StepAgentProfileID)
			} else {
				require.NotNil(t, previewer.request.StepAgentProfileID)
				assert.Equal(t, tc.wantChoice, *previewer.request.StepAgentProfileID)
			}
			assert.Equal(t, tc.wantApplied, previewer.request.StepChoiceApplied)
			if tc.wantCandidateID != "" {
				replacement, ok := previewer.request.CandidateStepOverrides.ReplacementFor("wf-source", "step-target")
				assert.True(t, ok)
				assert.Equal(t, tc.wantCandidateID, replacement)
			} else {
				assert.Nil(t, previewer.request.CandidateStepOverrides)
			}
			assert.Equal(t, taskStepFromPreviewRepo(t, repo), "step-source")
			assert.Nil(t, repo.task.WorkflowAgentOverrides)
			var body orchestrator.WorkflowMovePreview
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			require.NotNil(t, body.StepAgent)
			assert.Equal(t, orchestrator.WorkflowStepAgentModeChoice, body.StepAgent.Mode)
		})
	}
}

func taskStepFromPreviewRepo(t *testing.T, repo *moveTaskConflictRepo) string {
	t.Helper()
	return repo.task.WorkflowStepID
}

func newStepChoiceMoveHandler(t *testing.T) (*TaskHandlers, *moveTaskConflictRepo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	task := &models.Task{
		ID: "task-move-choice", WorkspaceID: "workspace-1",
		WorkflowID: "wf-source", WorkflowStepID: "step-source", Title: "Task",
	}
	repo := &moveTaskConflictRepo{task: task}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	return &TaskHandlers{service: svc, logger: log}, repo
}

func TestMoveTaskRejectsInvalidStepAgentChoiceOnHTTPAndWS(t *testing.T) {
	h, repo := newStepChoiceMoveHandler(t)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: repo.task.ID}}
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks/"+repo.task.ID+"/move", strings.NewReader(`{
		"workflow_id":"wf-source",
		"workflow_step_id":"step-source",
		"step_agent_profile_id":"profile-b"
	}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.httpMoveTask(c)

	require.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
	var httpBody map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &httpBody))
	assert.Equal(t, service.WorkflowChangeErrorInvalid, httpBody["code"])
	assert.Equal(t, "wf-source", repo.task.WorkflowID)
	assert.Equal(t, "step-source", repo.task.WorkflowStepID)
	assert.Nil(t, repo.task.WorkflowAgentOverrides)

	request, err := ws.NewRequest("move-choice-invalid", ws.ActionTaskMove, map[string]any{
		"id": repo.task.ID, "workflow_id": "wf-source", "workflow_step_id": "step-source",
		"step_agent_profile_id": "profile-b",
	})
	require.NoError(t, err)
	response, err := h.wsMoveTask(context.Background(), request)
	require.NoError(t, err)
	payload := wsWorkflowError(t, response)
	assert.Equal(t, ws.ErrorCodeValidation, payload.Code)
	assert.Equal(t, service.WorkflowChangeErrorInvalid, payload.Message)
	assert.Equal(t, "step-source", repo.task.WorkflowStepID)
}

func TestMoveErrorMapsStepChoiceRoutingConflictOnHTTPAndWS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	handleSelectedMoveError(c, log, errors.Join(errors.New("move failed"), service.ErrWorkflowStepChoiceConflict))
	require.Equal(t, http.StatusConflict, rec.Code, "body: %s", rec.Body.String())
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "workflow_step_routing_conflict", body["code"])

	code, message, ok := moveEntryOptionsWSError(service.ErrWorkflowStepChoiceConflict)
	assert.True(t, ok)
	assert.Equal(t, ws.ErrorCodeConflict, code)
	assert.Equal(t, "workflow_step_routing_conflict", message)
}

func TestMoveRequestBodiesDistinguishOmittedEmptyAndSelectedStepAgentChoice(t *testing.T) {
	for _, raw := range []struct {
		body string
		want *string
	}{
		{body: `{"workflow_id":"wf","workflow_step_id":"step"}`, want: nil},
		{body: `{"workflow_id":"wf","workflow_step_id":"step","step_agent_profile_id":""}`, want: stringPtrForStepChoice("")},
		{body: `{"workflow_id":"wf","workflow_step_id":"step","step_agent_profile_id":"profile-b"}`, want: stringPtrForStepChoice("profile-b")},
	} {
		var httpReq httpMoveTaskRequest
		require.NoError(t, json.Unmarshal([]byte(raw.body), &httpReq))
		assert.Equal(t, raw.want, httpReq.StepAgentProfileID)
		var wsReq wsMoveTaskRequest
		require.NoError(t, json.Unmarshal([]byte(raw.body), &wsReq))
		assert.Equal(t, raw.want, wsReq.StepAgentProfileID)
	}
}
