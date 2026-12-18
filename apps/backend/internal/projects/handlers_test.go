package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/task/models"
)

func TestHandlerWriteErrorMarksUnsupportedProfileAsCorrectable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)

	(&Handler{}).writeError(ctx, fmt.Errorf("validate project: %w: profile-1", ErrUnsupportedProjectAgentProfile))

	if recorder.Code != 422 {
		t.Fatalf("status = %d, want 422", recorder.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["error"] == "" {
		t.Fatal("expected actionable profile error")
	}
}

func TestProjectReportsDrainOnlyOnExplicitOpen(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	f.startTurn(worker.WorkerTaskID, session.ID, "turn-open")
	f.queue.manual = true
	result, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, WorkerReportRequest{
		SubmissionID: "sub-open", Summary: "Open should drain this report",
	})
	if err != nil {
		t.Fatalf("SubmitWorkerReport: %v", err)
	}
	if result.Delivery != ReportDeliveryQueued {
		t.Fatalf("report delivery = %q, want queued under manual hold", result.Delivery)
	}
	f.queue.manual = false

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/workspace-1/agent-projects/"+project.ID, nil)
	ctxGin, _ := gin.CreateTestContext(recorder)
	ctxGin.Request = request
	ctxGin.Params = gin.Params{{Key: "id", Value: "workspace-1"}, {Key: "projectID", Value: project.ID}}
	(&Handler{service: f.service}).get(ctxGin)

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET project status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	if len(f.queue.delivered) != 0 {
		t.Fatalf("read-only GET dispatched %v", f.queue.delivered)
	}
	router := gin.New()
	RegisterRoutes(router, f.service)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, request.URL.Path+"/open", nil))
	if recorder.Code != http.StatusOK || len(f.queue.delivered) != 1 {
		t.Fatalf("project open delivered %v, want the pending report once", f.queue.delivered)
	}
}
