package dashboard_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestControlHistoryIsOptInOnTheActivityRoute(t *testing.T) {
	deps := newTestDeps(t)
	ensureControlDashboardTables(t, deps.db)
	insertTestTask(t, deps.db, "history-task", "workspace-a", "History task", "IN_PROGRESS", 2)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/office/workspaces/workspace-a/activity?view=control&window_hours=24", nil)
	deps.router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("control history status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		WorkspaceID string                     `json:"workspace_id"`
		Sources     map[string]json.RawMessage `json:"sources"`
		Events      []json.RawMessage          `json:"events"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode control history: %v", err)
	}
	if response.WorkspaceID != "workspace-a" || response.Events == nil || len(response.Sources) == 0 {
		t.Fatalf("control history response = %s", recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/v1/office/workspaces/workspace-a/activity?view=control&window_hours=12", nil)
	deps.router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unsupported window status = %d, want 400", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/v1/office/workspaces/workspace-a/activity", nil)
	deps.router.ServeHTTP(recorder, request)
	var legacy map[string]json.RawMessage
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &legacy) != nil {
		t.Fatalf("legacy activity status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if _, ok := legacy["activity"]; !ok {
		t.Fatalf("legacy activity changed shape: %s", recorder.Body.String())
	}
}
