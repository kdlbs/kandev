package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func seedPluginHTTPRemoteURLRoute(t *testing.T) *checkoutRouteFixture {
	t.Helper()
	f := checkoutRoutePair(t)[0]
	row, err := f.repo.GetRepository(t.Context(), "route-repo")
	require.NoError(t, err)
	row.Name = "team/widgets"
	row.SourceType = "provider"
	row.Provider = "forgejo"
	row.ProviderHost = "http://forge.internal:3000"
	row.ProviderRepoID = "repo-1"
	row.ProviderOwner = "team"
	row.ProviderName = "widgets"
	row.RemoteURL = "http://forge.internal:3000/team/widgets.git"
	require.NoError(t, f.repo.UpdateRepository(t.Context(), row))
	return f
}

func TestRepositoryRemoteURLInsecureHTTPPolicyHTTP(t *testing.T) {
	f := seedPluginHTTPRemoteURLRoute(t)

	response := postRemoteURLValidation(t, f.router, "route-repo", "http://forge.internal:3000/team/widgets.git")
	require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, string(service.RepositorySelectionErrorInsecureHTTP), body["error_code"])
}

func TestRepositoryRemoteURLInsecureHTTPPolicyWS(t *testing.T) {
	f := seedPluginHTTPRemoteURLRoute(t)

	failure, err := dispatchRemoteURLValidation(t, f, "route-repo", "http://forge.internal:3000/team/widgets.git")
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, failure.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(failure.Payload, &payload))
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Equal(t, string(service.RepositorySelectionErrorInsecureHTTP), payload.Details["error_code"])
}
