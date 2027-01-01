package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
)

// @covers AC-AGENTS-CODEX-LOGIN-001.5
func TestCodexLoginRoutes(t *testing.T) {
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		role         authn.Role
		token        string
		want         int
	}{
		{"POST", "", authn.RoleAdmin, "", 403},
		{"POST", "", authn.RoleMember, "valid", 403},
		{"GET", "/a", authn.RoleMember, "", 403},
		{"DELETE", "/a", authn.RoleAdmin, "", 403},
		{"GET", "/a", authn.RoleAdmin, "", 503},
	} {
		router := gin.New()
		router.Use(func(c *gin.Context) { authn.SetOnGin(c, authn.Identity{UserID: "one", Role: tc.role}) })
		RegisterRoutes(router, nil, log, "valid")
		req := httptest.NewRequest(tc.method, "/api/v1/codex/login"+tc.path, nil)
		req.Header.Set("X-Kandev-Interim-Settings-Interlock", tc.token)
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		if r.Code != tc.want && (tc.want != 403 || r.Code != http.StatusUnauthorized) {
			t.Errorf("%s got %d want %d", tc.method, r.Code, tc.want)
		}
	}
}

type loginServiceStub struct{ err error }

func (s loginServiceStub) StartCodexLogin(context.Context, hostutility.CodexLoginOwner, string, string, string) (hostutility.CodexLoginSnapshot, error) {
	return hostutility.CodexLoginSnapshot{AttemptID: "active"}, s.err
}
func (loginServiceStub) CodexLogin(_ context.Context, _ hostutility.CodexLoginOwner, id string, _ bool) (hostutility.CodexLoginSnapshot, bool) {
	return hostutility.CodexLoginSnapshot{AttemptID: id}, id == "active"
}

func TestCodexLoginResponses(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		err          error
		want         int
	}{
		{"POST", "/", nil, 200}, {"POST", "/", hostutility.ErrCodexLoginBusy, 409}, {"POST", "/", errors.New("private reason"), 422},
		{"GET", "/active", nil, 200}, {"DELETE", "/active", nil, 200}, {"GET", "/missing", nil, 404},
	} {
		r := gin.New()
		handle := func(c *gin.Context) {
			authn.SetOnGin(c, authn.Identity{UserID: "one", Role: authn.RoleAdmin})
			serveCodexLogin(c, loginServiceStub{tc.err})
		}
		r.POST("/", handle)
		r.GET("/:attemptID", handle)
		r.DELETE("/:attemptID", handle)
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"agent":"codex-acp","revision":"rev","method":"device"}`))
		req.Header.Set("X-Kandev-Login-Client", "9b47aad5-750e-4312-aafd-39ec81616169")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || strings.Contains(w.Body.String(), "private reason") {
			t.Errorf("%s %s: status=%d cache=%q", tc.method, tc.path, w.Code, w.Header().Get("Cache-Control"))
		}
	}
}
