package backendapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kdlbs/kandev/apps/backend/internal/common/httpmw"
)

func TestBackendGzipAuditedScopeAndExclusions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpmw.Gzip(httpmw.WithPathPredicate(isCompressibleAPIPath)))
	body := strings.Repeat(`{"data":"compress me"}`, 200)
	router.GET("/api/v1/data", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(body))
	})
	router.GET("/api/v1/app-state", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store, no-transform")
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(body))
	})
	router.GET("/api/v1/stream", func(c *gin.Context) {
		c.Header("Content-Type", "application/x-ndjson")
		_, _ = c.Writer.Write([]byte(body))
	})
	router.GET("/health", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(body))
	})
	router.NoRoute(func(c *gin.Context) {
		c.Header("Content-Type", "text/html")
		_, _ = c.Writer.Write([]byte(body))
	})

	for _, testCase := range []struct {
		path string
		want string
	}{
		{path: "/api/v1/data", want: "gzip"},
		{path: "/api/v1/app-state", want: ""},
		{path: "/api/v1/stream", want: ""},
		{path: "/health", want: ""},
		{path: "/some-spa-route", want: ""},
		{path: "/src/main.tsx", want: ""},
	} {
		req := httptest.NewRequest(http.MethodGet, testCase.path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		if got := recorder.Header().Get("Content-Encoding"); got != testCase.want {
			t.Errorf("%s Content-Encoding = %q, want %q", testCase.path, got, testCase.want)
		}
	}

	// Vary must be emitted on the identity variant of an audited route too.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/data", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	if got := recorder.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("identity Vary = %q, want Accept-Encoding", got)
	}
}

func TestBackendGzipRecordsCompressedWireBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	observed := -1
	router.Use(func(c *gin.Context) {
		c.Next()
		observed = c.Writer.Size()
	})
	router.Use(httpmw.Gzip(httpmw.WithPathPredicate(isCompressibleAPIPath)))
	body := strings.Repeat(`{"data":"compress me"}`, 200)
	router.GET("/api/v1/data", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(body))
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/data", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if got := recorder.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if observed != recorder.Body.Len() {
		t.Fatalf("outer middleware observed %d wire bytes, recorder has %d", observed, recorder.Body.Len())
	}
}

func TestBackendGzipDoesNotCommitHeadersDuringStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpmw.Gzip(httpmw.WithPathPredicate(isCompressibleAPIPath)))
	router.GET("/api/v1/conditional", func(c *gin.Context) {
		c.Status(http.StatusNotModified)
		c.Header("ETag", `"late"`)
		c.Header("Cache-Control", "private, no-cache")
		c.Writer.WriteHeaderNow()
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/conditional", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", recorder.Code)
	}
	if got := recorder.Header().Get("ETag"); got != `"late"` {
		t.Fatalf("ETag set after status was lost: %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "private, no-cache" {
		t.Fatalf("Cache-Control set after status was lost: %q", got)
	}
}
