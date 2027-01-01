package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
)

func TestWorkflowCommit(t *testing.T) {
	t.Run("commit-2", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		svc, handlers, repo := newQueuedTaskDTOBuilder(t)
		ctx := context.Background()
		require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "completion-wf", WorkspaceID: "ws-1", Name: "Review"}))
		policyUpdatedAt := time.Now().UTC().Truncate(time.Microsecond)
		_, err := repo.DB().Exec(`INSERT INTO workflow_steps
			(id, workflow_id, name, position, created_at, updated_at, completion_conditions)
			VALUES (?, ?, ?, 0, ?, ?, ?)`, "completion-step", "completion-wf", "Review", policyUpdatedAt, policyUpdatedAt,
			`{"version":1,"state":"ready","required_ci":true}`)
		require.NoError(t, err)
		task := &models.Task{ID: "workflow-completion-task", WorkspaceID: "ws-1", WorkflowID: "completion-wf", WorkflowStepID: "completion-step", Title: "Review"}
		require.NoError(t, repo.CreateTask(ctx, task))
		_, err = repo.DB().Exec(`CREATE TABLE github_task_prs (
			id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL, owner TEXT NOT NULL,
			repo TEXT NOT NULL, pr_number INTEGER NOT NULL, pr_url TEXT NOT NULL, state TEXT NOT NULL,
			detached_at TIMESTAMP)`)
		require.NoError(t, err)
		_, err = repo.DB().Exec(`INSERT INTO github_task_prs
			(id, workspace_id, task_id, owner, repo, pr_number, pr_url, state)
			VALUES ('linked-change-1', 'ws-1', ?, 'kandev', 'backend', 41, 'https://github.com/kandev/backend/pull/41', 'open')`, task.ID)
		require.NoError(t, err)
		_, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, &models.WorkflowCompletionEvaluation{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID,
			State: models.WorkflowCompletionStateBlocked, Reason: "candidate_ambiguous", Action: "select_change_request",
			EntryID: 1, PolicyUpdatedAt: policyUpdatedAt,
		}, 0)
		require.NoError(t, err)
		require.True(t, applied)

		router := gin.New()
		router.GET("/tasks/:id/workflow-completion", handlers.httpGetWorkflowCompletionRecovery)
		router.POST("/tasks/:id/workflow-completion/retry", handlers.httpRetryWorkflowCompletion)
		router.POST("/tasks/:id/workflow-completion/selection", handlers.httpSelectWorkflowCompletionLink)
		getResponse := httptest.NewRecorder()
		router.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/tasks/"+task.ID+"/workflow-completion", nil))
		require.Equal(t, http.StatusOK, getResponse.Code)
		var snapshot struct {
			Version string                                `json:"version"`
			Actions []string                              `json:"actions"`
			Links   []models.WorkflowCompletionLinkChoice `json:"links"`
		}
		require.NoError(t, json.Unmarshal(getResponse.Body.Bytes(), &snapshot))
		require.Equal(t, "v1", snapshot.Version)
		require.Equal(t, []string{"retry", "selection"}, snapshot.Actions)
		require.Equal(t, []models.WorkflowCompletionLinkChoice{{ID: "linked-change-1", Label: "kandev/backend#41"}}, snapshot.Links)

		body := `{"version":"v1","operation_id":"90000000-0000-4000-8000-000000000021","link_id":"linked-change-1"}`
		selectResponse := httptest.NewRecorder()
		router.ServeHTTP(selectResponse, httptest.NewRequest(http.MethodPost, "/tasks/"+task.ID+"/workflow-completion/selection", strings.NewReader(body)))
		require.Equal(t, http.StatusAccepted, selectResponse.Code)

		replayResponse := httptest.NewRecorder()
		router.ServeHTTP(replayResponse, httptest.NewRequest(http.MethodPost, "/tasks/"+task.ID+"/workflow-completion/selection", strings.NewReader(body)))
		require.Equal(t, http.StatusAccepted, replayResponse.Code)
		var replay struct {
			AlreadyApplied bool   `json:"already_applied"`
			Version        string `json:"version"`
		}
		require.NoError(t, json.Unmarshal(replayResponse.Body.Bytes(), &replay))
		require.True(t, replay.AlreadyApplied)
		require.Equal(t, "v2", replay.Version)

		current, err := repo.GetWorkflowCompletionEvaluation(ctx, task.ID)
		require.NoError(t, err)
		require.Equal(t, "linked-change-1", current.SelectedCandidateID)
		require.Equal(t, models.WorkflowCompletionStateReserved, current.State)
		current.State = models.WorkflowCompletionStateBlocked
		current.Reason = "provider_read_failed"
		current.Action = "refresh_evidence"
		_, applied, err = repo.SaveWorkflowCompletionEvaluation(ctx, current, current.Version)
		require.NoError(t, err)
		require.True(t, applied)

		retryBody := `{"version":"v3","operation_id":"90000000-0000-4000-8000-000000000022"}`
		retryResponse := httptest.NewRecorder()
		router.ServeHTTP(retryResponse, httptest.NewRequest(http.MethodPost, "/tasks/"+task.ID+"/workflow-completion/retry", strings.NewReader(retryBody)))
		require.Equal(t, http.StatusAccepted, retryResponse.Code)
		retryReplay := httptest.NewRecorder()
		router.ServeHTTP(retryReplay, httptest.NewRequest(http.MethodPost, "/tasks/"+task.ID+"/workflow-completion/retry", strings.NewReader(retryBody)))
		require.Equal(t, http.StatusAccepted, retryReplay.Code)
		require.NoError(t, json.Unmarshal(retryReplay.Body.Bytes(), &replay))
		require.True(t, replay.AlreadyApplied)
		require.Equal(t, "v4", replay.Version)
		require.NotNil(t, svc)

		t.Run("manual move retires completion status", func(t *testing.T) {
			_, err := repo.DB().Exec(`INSERT INTO workflow_steps
				(id, workflow_id, name, position, created_at, updated_at)
				VALUES ('next-step', 'completion-wf', 'Next', 1, ?, ?)`, policyUpdatedAt, policyUpdatedAt)
			require.NoError(t, err)
			moved, err := repo.GetTask(ctx, task.ID)
			require.NoError(t, err)
			moved.WorkflowStepID = "next-step"
			require.NoError(t, repo.UpdateTask(ctx, moved))

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/tasks/"+task.ID+"/workflow-completion", nil))
			require.Equal(t, http.StatusOK, response.Code)
			require.JSONEq(t, `{"version":"","actions":[],"links":[]}`, response.Body.String())

			stale := `{"version":"v4","operation_id":"90000000-0000-4000-8000-000000000023"}`
			retry := httptest.NewRecorder()
			router.ServeHTTP(retry, httptest.NewRequest(http.MethodPost, "/tasks/"+task.ID+"/workflow-completion/retry", strings.NewReader(stale)))
			require.Equal(t, http.StatusConflict, retry.Code)
		})

		t.Run("retry rejects malformed requests", func(t *testing.T) {
			malformedBodies := []string{
				`{"version":"v1","operation_id":"90000000-0000-4000-8000-000000000031"} {}`,
				`{"version":"v1","operation_id":"90000000-0000-4000-8000-000000000032","link_id":"linked-change-1"}`,
			}
			for _, body := range malformedBodies {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/tasks/missing/workflow-completion/retry", strings.NewReader(body)))
				require.Equal(t, http.StatusBadRequest, response.Code)
			}
		})
		t.Run("forbidden recovery stays visible", func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			handlers.writeWorkflowCompletionRecoveryError(c, service.ErrForbidden)
			require.Equal(t, http.StatusForbidden, response.Code)
		})
	})
}
