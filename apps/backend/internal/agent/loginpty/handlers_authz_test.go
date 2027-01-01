package loginpty

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/auth/authn"
)

func TestHostPTYStartRequiresOrgConfigManage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("agent login PTY uses a POSIX shell wrapper")
	}

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "agent login", path: "/api/v1/agent-login/agents/mock-agent/start"},
		{name: "host shell", path: "/api/v1/host-shell/start"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := newTestManager(t, nil)
			t.Cleanup(func() { _ = mgr.StopAll() })
			router := newPTYAuthorizationRouter(t, mgr, authn.Identity{
				UserID: "org-member",
				OrgID:  "org-a",
				Role:   authn.RoleMember,
			})

			response := postPTYStart(t, router, tc.path)
			if response.Code != http.StatusForbidden {
				t.Fatalf("start status = %d, want %d: %s", response.Code, http.StatusForbidden, response.Body.String())
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode authorization response: %v", err)
			}
			if body["scope"] != "org.config.manage" {
				t.Fatalf("denied scope = %q, want org.config.manage", body["scope"])
			}
			if len(mgr.sessions) != 0 {
				t.Fatalf("started %d PTY sessions after authorization denial", len(mgr.sessions))
			}
		})
	}
}

func TestHostPTYStartAllowsTrustedSingleUser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("agent login PTY uses a POSIX shell wrapper")
	}

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "agent login", path: "/api/v1/agent-login/agents/mock-agent/start"},
		{name: "host shell", path: "/api/v1/host-shell/start"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := newTestManager(t, nil)
			t.Cleanup(func() { _ = mgr.StopAll() })
			router := newPTYAuthorizationRouter(t, mgr, authn.Identity{
				UserID:    "single-user",
				Role:      authn.RoleAdmin,
				Synthetic: true,
			})

			response := postPTYStart(t, router, tc.path)
			if response.Code != http.StatusOK {
				t.Fatalf("start status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
			}
			var status Status
			if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
				t.Fatalf("decode PTY status: %v", err)
			}
			if status.ID == "" || mgr.GetByID(status.ID) == nil {
				t.Fatalf("single-user start did not create its PTY session: %#v", status)
			}
		})
	}
}

func TestHostPTYSessionRoutesRequireOrgConfigManage(t *testing.T) {
	mgr := newTestManager(t, nil)
	t.Cleanup(func() { _ = mgr.StopAll() })
	router := newPTYAuthorizationRouter(t, mgr, authn.Identity{
		UserID: "org-member",
		OrgID:  "org-a",
		Role:   authn.RoleMember,
	})

	const sessionID = "00000000-0000-0000-0000-000000000000"
	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "stop", method: http.MethodPost, path: "/api/v1/agent-login/sessions/" + sessionID + "/stop"},
		{name: "resize", method: http.MethodPost, path: "/api/v1/agent-login/sessions/" + sessionID + "/resize", body: `{"cols":80,"rows":24}`},
		{name: "status", method: http.MethodGet, path: "/api/v1/agent-login/sessions/" + sessionID + "/status"},
		{name: "stream", method: http.MethodGet, path: "/api/v1/agent-login/sessions/" + sessionID + "/stream"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.body != "" {
				request.Header.Set("Content-Type", "application/json")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusForbidden, response.Body.String())
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode authorization response: %v", err)
			}
			if body["scope"] != "org.config.manage" {
				t.Fatalf("denied scope = %q, want org.config.manage", body["scope"])
			}
		})
	}
}

func newPTYAuthorizationRouter(t *testing.T, mgr *Manager, identity authn.Identity) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, identity)
		c.Next()
	})
	reg := registry.NewRegistry(mgr.log)
	if err := reg.Register(agents.NewMockAgent()); err != nil {
		t.Fatalf("register mock agent: %v", err)
	}
	NewHandlers(mgr, reg, mgr.log.Zap(), nil).RegisterRoutes(router)
	return router
}

func useSyntheticPTYIdentity(router *gin.Engine) {
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{
			UserID:    "single-user",
			Role:      authn.RoleAdmin,
			Synthetic: true,
		})
		c.Next()
	})
}

func postPTYStart(t *testing.T, router http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"cols":80,"rows":24}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
