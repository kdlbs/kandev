package handlers

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/common/httpmw"
	"github.com/kdlbs/kandev/apps/backend/internal/task/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestTaskListSummaryProjectionOptInMixedVersionAndInvalidView(t *testing.T) {
	repo := workflowFixture()
	repo.snapshotTasks = []*models.Task{{
		ID:          "task-1",
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Long task",
		Description: strings.Repeat("d", 700),
		Metadata: map[string]interface{}{
			"agent_profile_id": "profile-1",
			"unknown_blob":     map[string]interface{}{"secret": "x"},
			models.MetaKeyInitialSessionRuntimeConfig: map[string]interface{}{"model": "one"},
			models.MetaKeyWorkflowSessionRoute:        map[string]interface{}{"operation_id": "op", "phase": "prepared"},
			"issue_number":                            42,
			"last_launch_error":                       map[string]interface{}{"message": "private"},
		},
	}}
	steps := &stubStepLister{}
	h := newWorkflowHandlers(t, repo, steps)

	fullContext, fullRecorder := newWorkflowRequest(t, http.MethodGet, "/api/v1/workflows/wf-1/snapshot", "")
	fullContext.Params = gin.Params{{Key: "id", Value: "wf-1"}}
	h.httpGetWorkflowSnapshot(fullContext)
	require.Equal(t, http.StatusOK, fullRecorder.Code)
	full := decodeWorkflowSnapshot(t, fullRecorder.Body.Bytes())
	require.Len(t, full.Tasks, 1)
	require.Empty(t, full.Tasks[0].Projection)
	require.False(t, full.Tasks[0].DescriptionTruncated)
	require.Len(t, full.Tasks[0].Description, 700)

	summaryContext, summaryRecorder := newWorkflowRequest(t, http.MethodGet, "/api/v1/workflows/wf-1/snapshot?view=summary", "")
	summaryContext.Params = gin.Params{{Key: "id", Value: "wf-1"}}
	h.httpGetWorkflowSnapshot(summaryContext)
	require.Equal(t, http.StatusOK, summaryRecorder.Code)
	summary := decodeWorkflowSnapshot(t, summaryRecorder.Body.Bytes())
	require.Len(t, summary.Tasks, 1)
	require.Equal(t, dto.TaskProjectionSummary, summary.Tasks[0].Projection)
	require.True(t, summary.Tasks[0].DescriptionTruncated)
	require.Len(t, []rune(summary.Tasks[0].Description), dto.MaxListDescriptionRunes)
	require.Equal(t, "profile-1", summary.Tasks[0].Metadata["agent_profile_id"])
	require.NotContains(t, summary.Tasks[0].Metadata, "unknown_blob")
	require.NotContains(t, summary.Tasks[0].Metadata, "last_launch_error")
	require.Contains(t, summary.Tasks[0].Metadata, "initial_session_runtime_config_digest")

	invalidContext, invalidRecorder := newWorkflowRequest(t, http.MethodGet, "/api/v1/workflows/wf-1/snapshot?view=bogus", "")
	invalidContext.Params = gin.Params{{Key: "id", Value: "wf-1"}}
	h.httpGetWorkflowSnapshot(invalidContext)
	require.Equal(t, http.StatusBadRequest, invalidRecorder.Code)
}

func TestTaskListSummaryProjection400TaskRealHandlerReduction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := workflowFixture()
	now := time.Now().UTC()
	tasks := make([]*models.Task, 0, 400)
	for index := 0; index < 400; index++ {
		tasks = append(tasks, &models.Task{
			ID:          fmt.Sprintf("task-%03d", index),
			WorkspaceID: "ws-1",
			WorkflowID:  "wf-1",
			Title:       fmt.Sprintf("Task %03d", index),
			Description: strings.Repeat("d", 30*1024),
			Metadata: map[string]interface{}{
				"agent_profile_id":                          "profile-1",
				"initial_session_runtime_config_profile_id": "profile-1",
				"unknown_blob": map[string]interface{}{
					"blob": strings.Repeat("x", 512),
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	repo.snapshotTasks = tasks
	h := newWorkflowHandlers(t, repo, &stubStepLister{})

	router := gin.New()
	router.Use(httpmw.Gzip(httpmw.WithPathPredicate(func(path string) bool {
		return strings.HasPrefix(path, "/api/v1/")
	})))
	router.GET("/api/v1/workflows/:id/snapshot", h.httpGetWorkflowSnapshot)

	fullWire, _ := performSnapshotRequest(t, router, "")
	summaryWire, _ := performSnapshotRequest(t, router, "?view=summary")
	compressedWire, _ := performSnapshotRequest(t, router, "?view=summary", "gzip")

	require.LessOrEqual(t, summaryWire, fullWire*20/100,
		"summary identity = %d bytes, full = %d; want at least 80%% smaller", summaryWire, fullWire)
	require.LessOrEqual(t, compressedWire, fullWire*5/100,
		"summary gzip = %d bytes, full = %d; want at least 95%% smaller", compressedWire, fullWire)
}

func performSnapshotRequest(
	t *testing.T,
	router *gin.Engine,
	targetSuffix string,
	acceptEncoding ...string,
) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/workflows/wf-1/snapshot"+targetSuffix, nil)
	if len(acceptEncoding) > 0 {
		req.Header.Set("Accept-Encoding", acceptEncoding[0])
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	wire := recorder.Body.Len()
	if recorder.Header().Get("Content-Encoding") != "gzip" {
		return wire, recorder.Body.Bytes()
	}
	reader, err := gzip.NewReader(bytes.NewReader(recorder.Body.Bytes()))
	require.NoError(t, err)
	defer func() {
		_ = reader.Close()
	}()
	decoded, err := io.ReadAll(reader)
	require.NoError(t, err)
	var response map[string]any
	require.NoError(t, json.Unmarshal(decoded, &response))
	return wire, decoded
}

func TestTaskListSummaryProjectionHTTPListAndWorkspaceSnapshotRoutes(t *testing.T) {
	repo := workflowFixture()
	repo.snapshotTasks = []*models.Task{{
		ID:          "task-1",
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Long task",
		Description: strings.Repeat("d", 700),
	}}
	steps := &stubStepLister{}
	h := newWorkflowHandlers(t, repo, steps)

	listContext, listRecorder := newWorkflowRequest(t, http.MethodGet, "/api/v1/workflows/wf-1/tasks?view=summary", "")
	listContext.Params = gin.Params{{Key: "id", Value: "wf-1"}}
	// httpListTasks lives on TaskHandlers; build one over the same service.
	taskHandlers := &TaskHandlers{service: h.service, logger: h.logger}
	taskHandlers.httpListTasks(listContext)
	require.Equal(t, http.StatusOK, listRecorder.Code)
	var listResponse dto.ListTasksResponse
	require.NoError(t, json.Unmarshal(listRecorder.Body.Bytes(), &listResponse))
	require.Len(t, listResponse.Tasks, 1)
	require.Equal(t, dto.TaskProjectionSummary, listResponse.Tasks[0].Projection)
	require.True(t, listResponse.Tasks[0].DescriptionTruncated)
	require.Len(t, []rune(listResponse.Tasks[0].Description), dto.MaxListDescriptionRunes)

	snapshotContext, snapshotRecorder := newWorkflowRequest(
		t, http.MethodGet, "/api/v1/workspaces/ws-1/snapshot?workflow_id=wf-1&view=summary", "",
	)
	snapshotContext.Params = gin.Params{{Key: "id", Value: "ws-1"}}
	h.httpGetWorkspaceSnapshot(snapshotContext)
	require.Equal(t, http.StatusOK, snapshotRecorder.Code)
	snapshot := decodeWorkflowSnapshot(t, snapshotRecorder.Body.Bytes())
	require.Len(t, snapshot.Tasks, 1)
	require.Equal(t, dto.TaskProjectionSummary, snapshot.Tasks[0].Projection)

	invalidContext, invalidRecorder := newWorkflowRequest(t, http.MethodGet, "/api/v1/workflows/wf-1/tasks?view=bogus", "")
	invalidContext.Params = gin.Params{{Key: "id", Value: "wf-1"}}
	taskHandlers.httpListTasks(invalidContext)
	require.Equal(t, http.StatusBadRequest, invalidRecorder.Code)
}

func TestTaskListSummaryProjectionWorkspaceListRoute(t *testing.T) {
	longTask := &models.Task{
		ID:          "task-1",
		WorkspaceID: "ws-b",
		WorkflowID:  "wf-1",
		Title:       "Long task",
		Description: strings.Repeat("d", 700),
	}
	repo := &httpTaskRepo{listTasks: []*models.Task{longTask}, listTotal: 1}
	h := newHTTPTaskHandlers(t, repo)
	c, recorder := taskRequestAs(
		t, "", http.MethodGet, "/api/v1/workspaces/ws-b/tasks?view=summary", "ws-b",
	)
	h.httpListTasksByWorkspace(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response dto.ListTasksResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Len(t, response.Tasks, 1)
	require.Equal(t, dto.TaskProjectionSummary, response.Tasks[0].Projection)
	require.True(t, response.Tasks[0].DescriptionTruncated)
}

func TestTaskListSummaryProjectionSidebarQueryMixedVersionAndInvalidView(t *testing.T) {
	longDescription := strings.Repeat("d", 700)
	repo := &httpTaskRepo{
		sidebarPage: &models.SidebarTaskPageResult{
			QueryKey: "key", Page: 1, PageSize: 100, TotalTasks: 1, TotalVisibleTasks: 1,
			Entries: []models.SidebarTaskPageEntry{{Kind: "task", TaskID: "task-b"}},
			Tasks: []*models.Task{{
				ID: "task-b", WorkspaceID: "ws-b", Title: "Mine", Description: longDescription,
			}},
		},
	}
	h := newHTTPTaskHandlers(t, repo)

	summaryContext, summaryRecorder := taskRequestAs(
		t, "", http.MethodPost, "/api/v1/workspaces/ws-b/sidebar/query?view=summary", "ws-b",
	)
	summaryContext.Request.Body = io.NopCloser(strings.NewReader(`{"filters":[],"locale":"en"}`))
	h.httpQuerySidebarTasks(summaryContext)
	require.Equal(t, http.StatusOK, summaryRecorder.Code)
	var summary struct {
		Entries []struct {
			Task *dto.TaskDTO `json:"task"`
		} `json:"entries"`
	}
	require.NoError(t, json.Unmarshal(summaryRecorder.Body.Bytes(), &summary))
	require.Len(t, summary.Entries, 1)
	require.NotNil(t, summary.Entries[0].Task)
	require.Equal(t, dto.TaskProjectionSummary, summary.Entries[0].Task.Projection)
	require.True(t, summary.Entries[0].Task.DescriptionTruncated)

	fullContext, fullRecorder := taskRequestAs(
		t, "", http.MethodPost, "/api/v1/workspaces/ws-b/sidebar/query", "ws-b",
	)
	fullContext.Request.Body = io.NopCloser(strings.NewReader(`{"filters":[],"locale":"en"}`))
	h.httpQuerySidebarTasks(fullContext)
	require.Equal(t, http.StatusOK, fullRecorder.Code)
	var full struct {
		Entries []struct {
			Task *dto.TaskDTO `json:"task"`
		} `json:"entries"`
	}
	require.NoError(t, json.Unmarshal(fullRecorder.Body.Bytes(), &full))
	require.NotNil(t, full.Entries[0].Task)
	require.Empty(t, full.Entries[0].Task.Projection)
	require.Len(t, []rune(full.Entries[0].Task.Description), 700)

	invalidContext, invalidRecorder := taskRequestAs(
		t, "", http.MethodPost, "/api/v1/workspaces/ws-b/sidebar/query?view=bogus", "ws-b",
	)
	invalidContext.Request.Body = io.NopCloser(strings.NewReader(`{"filters":[],"locale":"en"}`))
	h.httpQuerySidebarTasks(invalidContext)
	require.Equal(t, http.StatusBadRequest, invalidRecorder.Code)
}
