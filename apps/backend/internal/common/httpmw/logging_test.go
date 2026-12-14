package httpmw

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

type loggingFixture struct {
	router *gin.Engine
	logs   *observer.ObservedLogs
}

func newLoggingFixture(t *testing.T, slowThreshold time.Duration, quietPaths ...string) loggingFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	router := gin.New()
	router.Use(RequestLoggerWithQuietPaths(log, "test-server", slowThreshold, quietPaths...))
	status := func(code int) gin.HandlerFunc {
		return func(c *gin.Context) { c.Status(code) }
	}
	router.GET("/quiet", status(http.StatusOK))
	router.GET("/quiet/created", status(http.StatusCreated))
	router.GET("/quiet/bad", status(http.StatusBadRequest))
	router.GET("/quiet/missing", status(http.StatusNotFound))
	router.GET("/quiet/closed", status(statusClientClosedRequest))
	router.GET("/quiet/failure", status(http.StatusInternalServerError))
	router.GET("/noisy", status(http.StatusOK))
	router.GET("/noisy/missing", status(http.StatusNotFound))
	return loggingFixture{router: router, logs: logs}
}

func (f loggingFixture) request(t *testing.T, path string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
}

func TestRequestLoggerQuietPaths(t *testing.T) {
	tests := []struct {
		name       string
		threshold  time.Duration
		path       string
		wantLogged bool
		wantLevel  zapcore.Level
	}{
		{name: "fast quiet 2xx is suppressed", threshold: time.Hour, path: "/quiet"},
		{name: "fast quiet created 2xx is suppressed", threshold: time.Hour, path: "/quiet/created"},
		{name: "slow quiet 2xx keeps debug", threshold: 0, path: "/quiet", wantLogged: true, wantLevel: zapcore.DebugLevel},
		{name: "quiet client error keeps warn", threshold: time.Hour, path: "/quiet/bad", wantLogged: true, wantLevel: zapcore.WarnLevel},
		{name: "quiet missing stays debug", threshold: time.Hour, path: "/quiet/missing", wantLogged: true, wantLevel: zapcore.DebugLevel},
		{name: "quiet closed stays debug", threshold: time.Hour, path: "/quiet/closed", wantLogged: true, wantLevel: zapcore.DebugLevel},
		{name: "quiet server error keeps warn", threshold: time.Hour, path: "/quiet/failure", wantLogged: true, wantLevel: zapcore.WarnLevel},
		{name: "non-quiet 2xx keeps debug", threshold: time.Hour, path: "/noisy", wantLogged: true, wantLevel: zapcore.DebugLevel},
		{name: "non-quiet missing keeps debug", threshold: time.Hour, path: "/noisy/missing", wantLogged: true, wantLevel: zapcore.DebugLevel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newLoggingFixture(t, tt.threshold, "/quiet", "/quiet/created", "/quiet/bad",
				"/quiet/missing", "/quiet/closed", "/quiet/failure")
			fixture.request(t, tt.path)

			entries := fixture.logs.All()
			if !tt.wantLogged {
				if len(entries) != 0 {
					t.Fatalf("expected no log entry, got %+v", entries)
				}
				return
			}
			if len(entries) != 1 {
				t.Fatalf("expected 1 log entry, got %d", len(entries))
			}
			if entries[0].Level != tt.wantLevel {
				t.Fatalf("level = %v, want %v", entries[0].Level, tt.wantLevel)
			}
			if entries[0].Message != "http" {
				t.Fatalf("message = %q, want http", entries[0].Message)
			}
			fields := entries[0].ContextMap()
			if fields["server"] != "test-server" || fields["path"] != tt.path {
				t.Fatalf("fields = %+v", fields)
			}
		})
	}
}

func TestRequestLoggerWithoutQuietPathsKeepsDebug(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	router := gin.New()
	router.Use(RequestLogger(log, "test-server"))
	router.GET("/quiet", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/quiet", nil))

	entries := logs.All()
	if len(entries) != 1 || entries[0].Level != zapcore.DebugLevel {
		t.Fatalf("RequestLogger entries = %+v, want one debug entry", entries)
	}
}
