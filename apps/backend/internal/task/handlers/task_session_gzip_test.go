package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/common/httpmw"
	"github.com/kdlbs/kandev/apps/backend/internal/task/dto"
)

func TestTaskSessionConditionalResponseEmitsVaryFor200And304(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpmw.Gzip(httpmw.WithPathPredicate(func(path string) bool {
		return strings.HasPrefix(path, "/api/v1/")
	})))
	router.GET("/api/v1/task-sessions/:id", func(c *gin.Context) {
		writeConditionalTaskSessionResponse(c, dto.GetTaskSessionResponse{})
	})

	first := httptest.NewRecorder()
	router.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/api/v1/task-sessions/session-1", nil))
	require.Equal(t, http.StatusOK, first.Code)
	require.Contains(t, first.Header().Get("Vary"), "Accept-Encoding")
	etag := first.Header().Get("ETag")
	require.NotEmpty(t, etag)

	secondRequest := httptest.NewRequest(http.MethodGet, "/api/v1/task-sessions/session-1", nil)
	secondRequest.Header.Set("If-None-Match", etag)
	second := httptest.NewRecorder()
	router.ServeHTTP(second, secondRequest)
	require.Equal(t, http.StatusNotModified, second.Code)
	require.Contains(t, second.Header().Get("Vary"), "Accept-Encoding")
	require.Empty(t, second.Body.String())
}
