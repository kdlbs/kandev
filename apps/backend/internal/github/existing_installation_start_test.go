package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type installationStartGateStore struct {
	*serviceAppConnectionStore
	flows oauthFlowStore
	check func(string)
}

func (s *installationStartGateStore) GetWorkspaceConnection(ctx context.Context, workspaceID string) (*WorkspaceConnection, error) {
	connection, err := s.serviceAppConnectionStore.GetWorkspaceConnection(ctx, workspaceID)
	s.check("snapshot")
	return connection, err
}

func (s *installationStartGateStore) CreateAuthFlow(ctx context.Context, flow *AuthFlow) error {
	s.check("persist")
	return s.flows.CreateAuthFlow(ctx, flow)
}

func (s *installationStartGateStore) ConsumeAuthFlow(ctx context.Context, hash, registration string, kind AuthFlowKind, now time.Time) (*AuthFlow, error) {
	return s.flows.ConsumeAuthFlow(ctx, hash, registration, kind, now)
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3
func TestExistingAppInstallationStartSharesDisconnectGate(t *testing.T) {
	f := newExistingInstallationFixture(t)
	installation := f.service.appRegistrationRuntimes["registration-test"].appInstallationAuth
	lock := f.service.workspaceConnectionMutationLock("ws-1")
	var boundaries []string
	gateStore := &installationStartGateStore{
		serviceAppConnectionStore: installation.store.(*serviceAppConnectionStore),
		flows:                     f.service.store,
		check: func(boundary string) {
			boundaries = append(boundaries, boundary)
			if lock.TryLock() {
				lock.Unlock()
				t.Errorf("disconnect can interleave at targeted start %s", boundary)
			}
		},
	}
	installation.store = gateStore
	installation.flows = NewOAuthFlowManager(gateStore)
	start := f.start(t, "ws-1")
	require.Equal(t, []string{"snapshot", "persist"}, boundaries)
	response := f.call(t, http.MethodDelete, "/api/v1/github/connections/ws-1", "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	response = f.callback(t, start, "")
	require.NotContains(t, response.Header().Get("Location"), "app_connected")
	require.Nil(t, f.connection(t, "ws-1"))
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6
func TestExistingAppInstallationMockRuntime(t *testing.T) {
	router, _, store := setupWorkspaceAuthMockController(t)
	response := serveMockJSON(t, router, http.MethodPut, "/api/v1/github/mock/app-registrations/existing",
		`{"display_name":"Existing App","app_id":702,"github_host":"github.com"}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	response = serveMockJSON(t, router, http.MethodPost, "/api/v1/github/app/install/start",
		`{"workspace_id":"workspace-1","app_registration_id":"existing","installation_id":77}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var start AppInstallationStart
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &start))
	entry, err := url.Parse(start.URL)
	require.NoError(t, err)
	require.Equal(t, "https://github.com/login/oauth/authorize", entry.Scheme+"://"+entry.Host+entry.Path)
	require.Equal(t, "mock-client-existing", entry.Query().Get("client_id"))
	response = serveMockJSON(t, router, http.MethodGet,
		"/api/v1/github/app/registrations/existing/install/callback?state="+url.QueryEscape(start.State)+"&code=mock-code", "")
	assertPrivateGitHubRedirect(t, response)
	require.Contains(t, response.Header().Get("Location"), "app_connected")
	connection, err := store.GetWorkspaceConnection(t.Context(), "workspace-1")
	require.NoError(t, err)
	require.NotNil(t, connection)
	require.Equal(t, "existing", connection.AppRegistrationID)
	require.Equal(t, int64(77), *connection.InstallationID)
}
