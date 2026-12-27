package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestHTTPUpdateRepositoryHonorsExpectedUpdatedAt(t *testing.T) {
	router, repo := newRepositoryHTTPTestRouter(t)
	if err := repo.CreateRepository(context.Background(), &models.Repository{
		ID: "repo-1", WorkspaceID: "ws-1", Name: "api", SourceType: "local", LocalPath: t.TempDir(),
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	current, err := repo.GetRepository(context.Background(), "repo-1")
	if err != nil {
		t.Fatalf("GetRepository: %v", err)
	}
	patch := func(expected time.Time) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"dev_script": "echo dev", "expected_updated_at": expected})
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/repositories/repo-1", strings.NewReader(string(body)))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}

	stale := patch(current.UpdatedAt.Add(-time.Minute))
	if stale.Code != http.StatusConflict || !strings.Contains(stale.Body.String(), repositoryVersionConflictCode) {
		t.Fatalf("stale precondition: status = %d body = %s", stale.Code, stale.Body.String())
	}
	if unchanged, _ := repo.GetRepository(context.Background(), "repo-1"); unchanged.DevScript != "" {
		t.Fatalf("stale update was applied: %q", unchanged.DevScript)
	}
	if fresh := patch(current.UpdatedAt); fresh.Code != http.StatusOK {
		t.Fatalf("matching precondition: status = %d body = %s", fresh.Code, fresh.Body.String())
	}
}
