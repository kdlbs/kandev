package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

func TestCopilotGrantHTTPRoutesAuthorizeAndRedact(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service, _ := newWorkspaceConnectionService(t, "admin")
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(*http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, map[string]any{
				"user":       map[string]any{"id": 11, "login": "octocat"},
				"app":        map[string]any{"client_id": "client-copilot", "id": 101},
				"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
			}), nil
		})
		return client
	}
	router := gin.New()
	NewController(service, testLogger(t)).RegisterHTTPRoutes(router)

	body := func() *bytes.Buffer {
		encoded, _ := json.Marshal(CopilotAppGrantImportRequest{
			WorkspaceID: "ws-1", AppClientID: "client-copilot", AppClientSecret: "secret-1",
			AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
			RefreshExpiresAt: time.Now().UTC().Add(24 * time.Hour),
		})
		return bytes.NewBuffer(encoded)
	}
	member := authn.Identity{UserID: "member-1", Role: authn.RoleMember}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/github/copilot/grants", body())
	request = request.WithContext(authn.WithIdentity(request.Context(), member))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("member import = %d %s", response.Code, response.Body.String())
	}

	admin := authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin}
	request = httptest.NewRequest(http.MethodPost, "/api/v1/github/copilot/grants", body())
	request = request.WithContext(authn.WithIdentity(request.Context(), admin))
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("admin import = %d %s", response.Code, response.Body.String())
	}
	if bytes.Contains(response.Body.Bytes(), []byte("ghu_access")) ||
		bytes.Contains(response.Body.Bytes(), []byte("secret-1")) {
		t.Fatalf("import response exposed credential material: %s", response.Body.String())
	}
	var info CopilotAppGrantInfo
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil || info.ID == "" {
		t.Fatalf("import response = %s, error %v", response.Body.String(), err)
	}

	request = httptest.NewRequest(http.MethodDelete, "/api/v1/github/copilot/grants/"+info.ID, nil)
	request = request.WithContext(authn.WithIdentity(request.Context(), admin))
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d %s", response.Code, response.Body.String())
	}
}

func TestCopilotGrantImportValidationReturnsBadRequest(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	_, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
	})
	if !errors.Is(err, ErrCopilotAppGrantInvalidRequest) {
		t.Fatalf("import validation error = %v, want invalid request", err)
	}
}

func TestCopilotGrantImportMapsWorkspaceAndValidationErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service, _ := newWorkspaceConnectionService(t, "admin")
	router := gin.New()
	NewController(service, testLogger(t)).RegisterHTTPRoutes(router)
	admin := authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin}

	service.workspaceAuthorizer = func(context.Context, string) error {
		return repoerrors.ErrWorkspaceNotFound
	}
	valid, _ := json.Marshal(CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
		RefreshExpiresAt: time.Now().UTC().Add(time.Hour),
	})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/github/copilot/grants", bytes.NewReader(valid))
	request = request.WithContext(authn.WithIdentity(request.Context(), admin))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("deleted workspace import = %d %s", response.Code, response.Body.String())
	}

	service.workspaceAuthorizer = nil
	invalid, _ := json.Marshal(CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_access",
	})
	request = httptest.NewRequest(http.MethodPost, "/api/v1/github/copilot/grants", bytes.NewReader(invalid))
	request = request.WithContext(authn.WithIdentity(request.Context(), admin))
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid import = %d %s", response.Code, response.Body.String())
	}
}

func TestCopilotGrantRevokeUnknownReturnsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service, _ := newWorkspaceConnectionService(t, "admin")
	router := gin.New()
	NewController(service, testLogger(t)).RegisterHTTPRoutes(router)
	admin := authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin}
	request := httptest.NewRequest(http.MethodDelete, "/api/v1/github/copilot/grants/cpg_missing", nil)
	request = request.WithContext(authn.WithIdentity(request.Context(), admin))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("unknown revoke = %d %s", response.Code, response.Body.String())
	}
}
