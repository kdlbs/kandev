package inbox

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

type authorizerStub struct{ err error }

func (a authorizerStub) AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error {
	return a.err
}

func TestRegisterRoutesGatesInboxAndHidesUnauthorizedWorkspace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, authorizerStub{}, NewService(&readerStub{}), false)
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/inbox/hidden?workspace_id=ws&kind=failed&key=task", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("disabled %s route status = %d, want 404", method, rec.Code)
		}
	}

	router = gin.New()
	RegisterRoutes(router, authorizerStub{err: errors.New("private workspace")}, NewService(&readerStub{}), true)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/inbox?workspace_id=ws", nil))
	if rec.Code != http.StatusNotFound || rec.Body.String() != "{\"error\":\"not found\"}" {
		t.Fatalf("unauthorized response = %d %q, want opaque 404", rec.Code, rec.Body.String())
	}
}

func TestHideItemSnoozeAndRestoreRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reader := &readerStub{interactions: []*models.Interaction{{
		ID: "permission", Kind: models.InteractionKindPermission, TaskID: "task", SessionID: "session", RequestID: "request",
	}}}
	store := &sidecarStub{}
	router := gin.New()
	RegisterRoutes(router, authorizerStub{}, NewService(reader, store), true)
	body := `{"workspace_id":"workspace","kind":"permission","key":"session:request","revision":"","state":"snoozed","duration":"1h"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/inbox/hidden", strings.NewReader(body)))
	if rec.Code != http.StatusNoContent || len(store.entries) != 1 {
		t.Fatalf("snooze response = %d %q, sidecars=%+v", rec.Code, rec.Body.String(), store.entries)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete,
		"/api/v1/inbox/hidden?workspace_id=workspace&kind=permission&key=session:request", nil))
	if rec.Code != http.StatusNoContent || len(store.entries) != 0 {
		t.Fatalf("restore response = %d %q, sidecars=%+v", rec.Code, rec.Body.String(), store.entries)
	}
}

func TestHideItemRejectsPermissionDismissalAndStaleRevision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	reader := &readerStub{
		interactions: []*models.Interaction{{
			ID: "permission", Kind: models.InteractionKindPermission, TaskID: "task", SessionID: "session", RequestID: "request",
		}},
		failed: &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{{TaskID: "failed", SessionID: "session-failed", FailureInstant: &now}}},
	}
	store := &sidecarStub{}
	router := gin.New()
	RegisterRoutes(router, authorizerStub{}, NewService(reader, store), true)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/inbox/hidden", strings.NewReader(
		`{"workspace_id":"workspace","kind":"permission","key":"session:request","revision":"","state":"dismissed"}`)))
	if rec.Code != http.StatusBadRequest || len(store.entries) != 0 {
		t.Fatalf("permission dismissal = %d %q, want rejected", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/inbox/hidden", strings.NewReader(
		`{"workspace_id":"workspace","kind":"failed","key":"failed","revision":"old-revision","state":"snoozed","duration":"4h"}`)))
	if rec.Code != http.StatusConflict || len(store.entries) != 0 {
		t.Fatalf("stale revision write = %d %q, want conflict", rec.Code, rec.Body.String())
	}
}

func TestListRejectsUnknownView(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, authorizerStub{}, NewService(&readerStub{}), true)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/inbox?workspace_id=ws&view=surprise", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown view status = %d, want 400", rec.Code)
	}
}

func TestUpdatesRoutesListAndMarkReadWithinAuthorizedWorkspace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	reader := &updateReaderStub{
		readerStub: &readerStub{tasks: []*models.Task{{ID: "task-1", WorkspaceID: "workspace"}}},
		candidates: []models.InboxUpdateCandidate{{TaskID: "task-1", TaskTitle: "Task", SessionID: "session-1", CompletedAt: now}},
		unread: map[string]statussummary.SessionUnreadState{
			"session-1": {Newest: statussummary.NewUnreadRank("message-1", now)},
		},
	}
	marker := &sessionReadMarkerStub{sessions: map[string]*models.TaskSession{
		"session-1": {ID: "session-1", TaskID: "task-1"},
	}}
	service := NewService(reader)
	service.SetSessionReadMarker(marker)
	router := gin.New()
	RegisterRoutes(router, authorizerStub{}, service, true)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/inbox?workspace_id=workspace&view=updates", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"message_id":"message-1"`) {
		t.Fatalf("updates list response = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/inbox/updates/read",
		strings.NewReader(`{"workspace_id":"workspace","updates":[{"session_id":"session-1","message_id":"message-1"}]}`)))
	if rec.Code != http.StatusNoContent || len(marker.marked) != 1 || marker.marked[0].MessageID != "message-1" {
		t.Fatalf("mark updates response = %d %q marked=%+v", rec.Code, rec.Body.String(), marker.marked)
	}
}

func TestUpdatesRoutesHideUnauthorizedWorkspace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	service := NewService(&readerStub{})
	RegisterRoutes(router, authorizerStub{err: errors.New("private workspace")}, service, true)
	for _, request := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/inbox?workspace_id=workspace&view=updates", ""},
		{http.MethodPost, "/api/v1/inbox/updates/read", `{"workspace_id":"workspace","updates":[]}`},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(request.method, request.path, strings.NewReader(request.body)))
		if rec.Code != http.StatusNotFound || rec.Body.String() != "{\"error\":\"not found\"}" {
			t.Fatalf("unauthorized %s %s response = %d %q", request.method, request.path, rec.Code, rec.Body.String())
		}
	}
}
