package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/pkg/api/v1"
)

func TestHTTPGetTaskSessionConditional(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc, _ := newSessionHandlerService(t, &models.TaskSession{
		ID:     "sess-conditional",
		TaskID: "task-1",
		State:  models.TaskSessionStateRunning,
	})
	activity := &orchestratorWithActivity{value: v1.ForegroundActivityGenerating}
	h := &TaskHandlers{service: svc, foregroundActivity: activity, logger: newTestLogger(t)}

	first := getConditionalTaskSessionRecorder(t, h, "sess-conditional", "")
	require.Equal(t, http.StatusOK, first.Code)
	require.Contains(t, first.Body.String(), `"foreground_activity":"generating"`)
	etag := first.Header().Get("ETag")
	require.True(t, ifNoneMatch([]string{etag}, etag))
	require.NotEmpty(t, etag)
	require.Regexp(t, `^W/"[a-f0-9]{64}"$`, etag)
	require.Equal(t, "private, no-cache", first.Header().Get("Cache-Control"))

	different := getConditionalTaskSessionRecorder(t, h, "sess-conditional", `"another-session-version"`)
	require.Equal(t, http.StatusOK, different.Code)
	require.Contains(t, different.Body.String(), `"foreground_activity":"generating"`)
	require.Equal(t, etag, different.Header().Get("ETag"))

	unchanged := getConditionalTaskSessionRecorder(t, h, "sess-conditional", etag)
	require.Equal(t, http.StatusNotModified, unchanged.Code)
	require.Empty(t, unchanged.Body.Bytes())
	require.Equal(t, etag, unchanged.Header().Get("ETag"))

	activity.value = v1.ForegroundActivityBackground
	changed := getConditionalTaskSessionRecorder(t, h, "sess-conditional", etag)
	require.Equal(t, http.StatusOK, changed.Code)
	require.Contains(t, changed.Body.String(), `"foreground_activity":"background"`)
	require.NotEqual(t, etag, changed.Header().Get("ETag"))
}

type storageHealthStub struct{ health dto.RuntimeStorageHealthDTO }

func (s *storageHealthStub) RuntimeStorageHealth(string) *dto.RuntimeStorageHealthDTO {
	health := s.health
	return &health
}

// @covers AC-UI-SESSION-REFRESH-EFFICIENCY-001.1
func TestHTTPGetTaskSessionStorageReceiptAndValidator(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name          string
		state         string
		writePressure bool
		wantStatus    int
	}{
		{"no advisory keeps the validator", dto.RuntimeStorageStateNormal, false, http.StatusNotModified},
		{"capacity warning publishes a new receipt", dto.RuntimeStorageStateWarning, false, http.StatusOK},
		{"write pressure publishes a new receipt", dto.RuntimeStorageStateNormal, true, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newSessionHandlerService(t, &models.TaskSession{
				ID: "sess-storage", TaskID: "task-1", State: models.TaskSessionStateRunning,
			})
			storage := &storageHealthStub{health: dto.RuntimeStorageHealthDTO{
				State: tt.state, WritePressure: tt.writePressure,
			}}
			observe := func(second int) {
				at := time.Date(2026, 12, 30, 12, 0, second, 0, time.UTC)
				age := int64(second)
				storage.health.ObservedAt, storage.health.PressureObservedAt = &at, &at
				storage.health.AgeSeconds, storage.health.PressureAgeSeconds = age, &age
			}
			h := &TaskHandlers{service: svc, runtimeStorageHealth: storage, logger: newTestLogger(t)}

			observe(1)
			first := getConditionalTaskSessionRecorder(t, h, "sess-storage", "")
			require.Contains(t, first.Body.String(), `"pressure_age_seconds":1`)
			observe(2)
			second := getConditionalTaskSessionRecorder(t, h, "sess-storage", first.Header().Get("ETag"))
			require.Equal(t, tt.wantStatus, second.Code)

			storage.health.State = dto.RuntimeStorageStateUnavailable
			changed := getConditionalTaskSessionRecorder(t, h, "sess-storage", first.Header().Get("ETag"))
			require.Equal(t, http.StatusOK, changed.Code)
		})
	}
}

func TestHTTPGetTaskSessionConditionalAuthorizesBeforeMatching(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newForeignSessionHandlers(t)
	initial := getTaskSessionRecorderAs(t, h, "user-b", "sess-b", "")
	require.Equal(t, http.StatusOK, initial.Code, "owner must reach the session response")
	etag := initial.Header().Get("ETag")
	require.NotEmpty(t, etag)

	matchingOwner := getTaskSessionRecorderAs(t, h, "user-b", "sess-b", etag)
	require.Equal(t, http.StatusNotModified, matchingOwner.Code, "fixture must exercise a matching validator")
	require.Empty(t, matchingOwner.Body.Bytes())

	ctx, rec := newTaskSessionRequest(t, "user-a", "sess-b", etag)

	h.httpGetTaskSession(ctx)

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.NotEqual(t, http.StatusNotModified, rec.Code)
	require.Empty(t, rec.Header().Get("ETag"))
	require.Contains(t, rec.Body.String(), `"task session not found"`)
}

type sessionNoticeDetailRepo struct {
	handlerRepo
	notices []models.SessionNotice
	reads   int
}

func (r *sessionNoticeDetailRepo) ListTaskSessionNotices(_ context.Context, _ string) ([]models.SessionNotice, error) {
	r.reads++
	return r.notices, nil
}

func TestSessionNoticeDetailAuthorizesAndInvalidatesETag(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newForeignSessionHandlers(t)
	repo := &sessionNoticeDetailRepo{}
	h.repo = repo
	first := getTaskSessionRecorderAs(t, h, "user-b", "sess-b", "")
	require.Equal(t, http.StatusOK, first.Code)
	etag := first.Header().Get("ETag")
	require.NotEmpty(t, etag)

	repo.notices = []models.SessionNotice{{
		Key: "receipt:stream-1:1", FirstAt: time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC),
		SessionNotice: streams.SessionNotice{AgentType: "claude-acp", Severity: "warning", Title: "Model fallback"},
	}}
	denied := getTaskSessionRecorderAs(t, h, "user-a", "sess-b", etag)
	require.Equal(t, http.StatusNotFound, denied.Code)
	require.Equal(t, 1, repo.reads)

	changed := getTaskSessionRecorderAs(t, h, "user-b", "sess-b", etag)
	require.Equal(t, http.StatusOK, changed.Code)
	require.NotEqual(t, etag, changed.Header().Get("ETag"))
	require.Contains(t, changed.Body.String(), `"session_notices"`)
	require.Contains(t, changed.Body.String(), "Model fallback")
}

func getTaskSessionRecorderAs(t *testing.T, h *TaskHandlers, userID, id, etag string) *httptest.ResponseRecorder {
	t.Helper()
	ctx, rec := newTaskSessionRequest(t, userID, id, etag)
	h.httpGetTaskSession(ctx)
	return rec
}

func newTaskSessionRequest(t *testing.T, userID, id, etag string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/task-sessions/"+id, nil)
	request = request.WithContext(authn.WithIdentity(
		request.Context(), authn.Identity{UserID: userID, Role: authn.RoleMember},
	))
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}
	ctx.Request = request
	ctx.Params = gin.Params{{Key: "id", Value: id}}
	return ctx, rec
}

func getConditionalTaskSessionRecorder(t *testing.T, h *TaskHandlers, id, etag string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/task-sessions/"+id, nil).WithContext(context.Background())
	if etag != "" {
		c.Request.Header.Set("If-None-Match", etag)
	}
	c.Params = gin.Params{{Key: "id", Value: id}}
	h.httpGetTaskSession(c)
	return rec
}
