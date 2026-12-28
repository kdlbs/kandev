package remotemachines

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
)

func routerAs(env testEnv, identity *authn.Identity) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if identity != nil {
			authn.SetOnGin(c, *identity)
		}
	})
	RegisterAdminRoutes(router, env.svc)
	return router
}

func doJSON(t *testing.T, router http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.1
func TestAdminRoutesRequireOrgConfigManage(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	member := &authn.Identity{UserID: "u-2", Role: authn.RoleMember}
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/remote-machines"},
		{http.MethodPost, "/api/v1/remote-machines/links"},
		{http.MethodPost, "/api/v1/remote-machines/links/x/close"},
		{http.MethodGet, "/api/v1/remote-machines/links/x/secret"},
		{http.MethodPost, "/api/v1/remote-machines/machines/x/approve"},
		{http.MethodPost, "/api/v1/remote-machines/machines/x/deny"},
		{http.MethodPost, "/api/v1/remote-machines/machines/x/revoke"},
		{http.MethodDelete, "/api/v1/remote-machines/machines/x"},
	}
	for _, route := range routes {
		if rec := doJSON(t, routerAs(env, member), route.method, route.path, nil); rec.Code != http.StatusForbidden {
			t.Errorf("member %s %s = %d, want 403", route.method, route.path, rec.Code)
		}
		if rec := doJSON(t, routerAs(env, nil), route.method, route.path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s = %d, want 401", route.method, route.path, rec.Code)
		}
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.1
func TestAdminRoutesAcceptMappedOrgAdmin(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	router := routerAs(env, &authn.Identity{UserID: "u-3", OrgID: "org-1", Role: authn.RoleMember, MappedOrgAdmin: true})
	if rec := doJSON(t, router, http.MethodGet, "/api/v1/remote-machines", nil); rec.Code != http.StatusOK {
		t.Fatalf("mapped organization administrator list = %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestAdminRoutesLifecycle(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	router := routerAs(env, &authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
	rec := doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/links", validCreate())
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var created CreatedLink
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Secret == "" {
		t.Fatalf("create body = %s", rec.Body)
	}
	id := seedMachine(t, env, created.Link.ID)
	if rec = doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/machines/"+id+"/approve", nil); rec.Code != http.StatusOK {
		t.Fatalf("approve = %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/machines/"+id+"/deny", nil)
	if rec.Code != http.StatusConflict || !bytes.Contains(rec.Body.Bytes(), []byte(`"state":"disconnected"`)) {
		t.Fatalf("deny approved = %d %s, want 409 with state", rec.Code, rec.Body)
	}
	if rec = doJSON(t, router, http.MethodDelete, "/api/v1/remote-machines/machines/"+id, nil); rec.Code != http.StatusConflict {
		t.Fatalf("dismiss approved = %d", rec.Code)
	}
	if rec = doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/links/"+created.Link.ID+"/close", nil); rec.Code != http.StatusOK {
		t.Fatalf("close = %d %s", rec.Code, rec.Body)
	}
	if rec = doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/links/missing/close", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("close missing = %d", rec.Code)
	}
	bad := validCreate()
	bad.Address = "http://public.example.com"
	rec = doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/links", bad)
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte("remote_machines_invalid_address")) {
		t.Fatalf("bad address = %d %s", rec.Code, rec.Body)
	}
	if rec = doJSON(t, router, http.MethodGet, "/api/v1/remote-machines", nil); rec.Code != http.StatusOK {
		t.Fatalf("list = %d", rec.Code)
	}
}
