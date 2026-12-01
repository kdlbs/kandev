package backendapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/webapp"
)

func TestSSOPublicBootDoesNotCarryAnAuthenticatedSession(t *testing.T) {
	f := newSSOCredentialFixture(t, "")
	identity, ok, err := f.svc.ReadSessionToken(t.Context(), f.token)
	require.NoError(t, err)
	require.True(t, ok)
	ctx := authn.WithIdentity(t.Context(), identity)
	p := routeParams{
		authSvc: f.svc,
		browserBoot: &protectedBrowserBoot{
			routes: authhttpmw.NewSSOBrowserRoutes(testSSOOrigin, nil),
		},
	}
	const path = "/tasks"
	for _, target := range []string{testSSOOrigin + path, testSSOOrigin + "/api/v1/app-state?path=" + path} {
		r := httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx)
		payload := initialBrowserBoot(r, p, webapp.ClassifyRoute(path))
		require.True(t, payload.Runtime.BrowserReadbackRequired)
		require.Len(t, payload.InitialState, 2)
		session := payload.InitialState["auth"].(auth.StatePayload)
		require.False(t, session.Authenticated)
		require.Nil(t, payload.Entities)
		require.Empty(t, payload.Plugins)
		require.Empty(t, payload.InterimSettingsInterlockToken)
		require.Empty(t, payload.RouteData)
	}
}
