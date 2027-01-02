package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHTTPArchivePreflight(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &authzWSRepo{}
	handlers := newAuthzWSHandlers(t, repo)
	handlers.service.SetWorktreeCleanup(authzDeleteCleanup{})
	router := gin.New()
	handlers.registerHTTP(router)

	t.Run("returns no-store details to an authorized user", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/task-b/archive-preflight", nil)
		req = req.WithContext(authzWSContext("user-b"))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
		}
		var body struct {
			Repositories    []json.RawMessage `json:"repositories"`
			BlockedSubtasks int               `json:"blocked_subtasks"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.Repositories == nil || len(body.Repositories) != 0 || body.BlockedSubtasks != 0 {
			t.Fatalf("response = %+v, want empty repositories and zero blocked subtasks", body)
		}
	})

	t.Run("hides a task from a user without access", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/task-b/archive-preflight", nil)
		req = req.WithContext(authzWSContext("user-a"))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusNotFound, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
		}
		if strings.Contains(rec.Body.String(), "workspace") || strings.Contains(rec.Body.String(), "path") {
			t.Fatalf("response exposes task details: %s", rec.Body.String())
		}
	})
}
