package ssh

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.10
func TestSSHWorkspaceRemovalRejectsMissingOrChangedStamp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"missing", `{"root":"/work","name":"same"}`, http.StatusBadRequest},
		{"changed", `{"expected_stamp":"scanned","root":"/work","name":"same"}`, http.StatusConflict},
		{"recovery changed", `{"expected_stamp":"scanned","removal_id":"operation"}`, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				authn.SetOnGin(c, authn.Identity{UserID: "admin", Role: authn.RoleAdmin})
				c.Next()
			})
			fetcher := &fakeReachabilityExecutorFetcher{executors: map[string]*models.Executor{"executor": sshExecutor("executor", models.ExecutorStatusActive, boundSSHConfig())}}
			h := NewHandler(nil, fetcher, nil, nil, testHandlerLogger(), nil, nil)
			managed := &changedWorkspaceConnection{}
			h.managedConnections = managed
			h.registerHTTP(router)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/ssh/executors/executor/workspaces/remove", strings.NewReader(tc.body)))
			if response.Code != tc.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if tc.status == http.StatusBadRequest && managed.calls != 0 {
				t.Fatal("missing stamp opened a connection")
			}
			if tc.status == http.StatusConflict && !strings.Contains(response.Body.String(), `"code":"connection_changed"`) {
				t.Fatal("conflict lost its code")
			}
		})
	}
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.10
func TestSSHWorkspaceScanRejectsConnectionChangedAfterLoad(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "admin", Role: authn.RoleAdmin})
		c.Next()
	})
	fetcher := &fakeReachabilityExecutorFetcher{executors: map[string]*models.Executor{
		"executor": sshExecutor("executor", models.ExecutorStatusActive, boundSSHConfig()),
	}}
	managed := &changedWorkspaceConnection{}
	h := NewHandler(nil, fetcher, nil, nil, testHandlerLogger(), nil, nil)
	h.managedConnections = managed
	h.registerHTTP(router)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/ssh/executors/executor/workspaces", nil))
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusConflict || body["code"] != "connection_changed" || managed.stamp != "shared-route" {
		t.Fatalf("scan lost loaded stamp: status=%d body=%v stamp=%q", response.Code, body, managed.stamp)
	}
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.7
func TestSSHWorkspaceRouteAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name     string
		identity *authn.Identity
		executor bool
		status   int
	}{
		{name: "unauthenticated", status: http.StatusUnauthorized},
		{name: "member", identity: &authn.Identity{UserID: "member", Role: authn.RoleMember}, executor: true, status: http.StatusForbidden},
		{name: "admin missing executor", identity: &authn.Identity{UserID: "admin", Role: authn.RoleAdmin}, status: http.StatusNotFound},
		{name: "admin disabled connection manager", identity: &authn.Identity{UserID: "admin", Role: authn.RoleAdmin}, executor: true, status: http.StatusServiceUnavailable},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(tc.name+method, func(t *testing.T) {
				router := gin.New()
				if tc.identity != nil {
					router.Use(func(c *gin.Context) { authn.SetOnGin(c, *tc.identity); c.Next() })
				}
				fetcher := &fakeReachabilityExecutorFetcher{executors: map[string]*models.Executor{}}
				if tc.executor {
					fetcher.executors["executor"] = sshExecutor("executor", models.ExecutorStatusActive, boundSSHConfig())
				}
				h := NewHandler(nil, fetcher, nil, nil, testHandlerLogger(), nil, nil)
				h.registerHTTP(router)
				response := httptest.NewRecorder()
				suffix := ""
				if method == http.MethodPost {
					suffix = "/remove"
				}
				router.ServeHTTP(response, httptest.NewRequest(method, "/api/v1/ssh/executors/executor/workspaces"+suffix, strings.NewReader(`{"expected_stamp":"shared-route","root":"/work","name":"workspace"}`)))
				if response.Code != tc.status {
					t.Fatalf("status=%d want=%d body=%s", response.Code, tc.status, response.Body.String())
				}
			})
		}
	}
}
