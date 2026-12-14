package httpmw

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	authstore "github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	userstore "github.com/kdlbs/kandev/apps/backend/internal/user/store"
)

func TestExternalAgentPathSkipsLegacyCookieResolution(t *testing.T) {
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cleanup() })
	authStore, err := authstore.New(conn, conn)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.Features.Auth = true
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: authStore, Users: users})
	if err != nil {
		t.Fatal(err)
	}
	_, cookieToken, err := svc.Setup(context.Background(), "admin@x.dev", "adminpass123", "Admin", "", "")
	if err != nil {
		t.Fatal(err)
	}
	// A failing legacy session lookup must not run for the external prefix.
	if _, err := conn.Exec(`DROP TABLE auth_sessions`); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(Middleware(svc))
	router.GET("/api/v1/external/probe", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/external/probe", nil)
	request.AddCookie(&http.Cookie{Name: svc.CookieName(), Value: cookieToken})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("external route status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	// Non-external routes keep the legacy fail-closed behavior.
	router.GET("/api/v1/probe", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	request = httptest.NewRequest(http.MethodGet, "/api/v1/probe", nil)
	request.AddCookie(&http.Cookie{Name: svc.CookieName(), Value: cookieToken})
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("legacy route status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}
