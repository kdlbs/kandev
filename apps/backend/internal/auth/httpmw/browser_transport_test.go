package httpmw

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/webapp"
)

func TestBrowserTransportDoesNotBuildProtectedStateWithoutMatchingIdentity(t *testing.T) {
	const origin = "https://app.example.test:8443"
	svc, _ := newTestService(t, true)
	u, _, err := svc.Setup(t.Context(), "operator@example.test", "operatorPassword123", "Operator", "", "")
	require.NoError(t, err)
	delivery, err := auth.NewBrowserDelivery(svc, []byte(strings.Repeat("key-", 8)), origin)
	require.NoError(t, err)
	router := gin.New()
	routes := NewSSOBrowserRoutes(origin, nil)
	builds := 0
	routes.RegisterBrowserTransport(router, delivery, func(_ *http.Request, route string, identity authn.Identity) (webapp.BootPayload, error) {
		builds++
		require.Equal(t, "/tasks", route)
		require.Equal(t, u.ID, identity.UserID)
		return webapp.BootPayload{InitialState: map[string]any{"fixtureWorkspace": "owned"}}, nil
	})
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	other := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	request := func(route, actualOrigin, proof string, cookies ...*http.Cookie) *http.Request {
		raw, err := json.Marshal(map[string]string{"secret": proof, "path": "/tasks"})
		require.NoError(t, err)
		r := httptest.NewRequest(http.MethodPost, origin+route, strings.NewReader(string(raw)))
		r.Header.Set("Origin", actualOrigin)
		r.Header.Set("Content-Type", "application/json")
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		return r
	}
	send := func(r *http.Request) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		router.ServeHTTP(out, r)
		return out
	}
	denied := send(request(browserBindingPath, "https://other.example.test", secret))
	require.Equal(t, http.StatusForbidden, denied.Code)
	require.Empty(t, denied.Header().Values("Set-Cookie"))
	boot := send(request(browserBindingPath, origin, secret))
	require.Equal(t, http.StatusNoContent, boot.Code)
	binding := boot.Result().Cookies()[0]
	r := request(browserReadbackPath, origin, secret, binding)
	admission, err := delivery.AdmitReadback(r, secret)
	require.NoError(t, err)
	slot, err := delivery.Commit(r, admission, u.ID, "", "", nil)
	require.NoError(t, err)

	conflict := send(request(browserReadbackPath, origin, other, binding, slot))
	require.Equal(t, http.StatusConflict, conflict.Code)
	require.NotContains(t, conflict.Body.String(), "fixtureWorkspace")
	require.Zero(t, builds)
	valid := send(request(browserReadbackPath, origin, secret, binding, slot))
	require.Equal(t, http.StatusOK, valid.Code)
	require.Contains(t, valid.Body.String(), "fixtureWorkspace")
	require.Equal(t, "no-store", valid.Header().Get("Cache-Control"))
	require.Equal(t, 1, builds)
}
