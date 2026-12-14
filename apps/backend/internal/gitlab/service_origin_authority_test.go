package gitlab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/stretchr/testify/require"
)

func TestStoredPATCannotBeProbedAtChangedOrigin(t *testing.T) {
	trusted := httptest.NewServer(userHandler(func(token string) bool { return token == "saved-token" }))
	defer trusted.Close()
	var leaked atomic.Int32
	var requests atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("PRIVATE-TOKEN") == "saved-token" {
			leaked.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"username":"replacement"}`))
	}))
	defer other.Close()
	store := newTestStore(t)
	seedWorkspace(t, store, "workspace")
	secrets := &configTestSecrets{values: make(map[string]string)}
	svc := newWorkspaceConfigService(t, store, secrets)
	team := true
	_, err := svc.SetConfigForWorkspace(t.Context(), "workspace", &SetConfigRequest{Host: trusted.URL, AuthMethod: AuthMethodPAT, Token: "saved-token", TeamManaged: &team})
	require.NoError(t, err)
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	changed := &SetConfigRequest{Host: other.URL, AuthMethod: AuthMethodPAT}
	_, err = svc.SetConfigForWorkspace(t.Context(), "workspace", changed)
	require.ErrorIs(t, err, ErrInvalidConfig)
	rejected, err := svc.TestConfigForWorkspace(t.Context(), "workspace", changed)
	require.NoError(t, err)
	require.False(t, rejected.OK)
	require.Zero(t, requests.Load(), "reject before any provider request")
	accepted, err := svc.TestConfigForWorkspace(t.Context(), "workspace", &SetConfigRequest{Host: trusted.URL, AuthMethod: AuthMethodPAT})
	require.NoError(t, err)
	require.True(t, accepted.OK)
	changed.Token = "replacement-token"
	_, err = svc.SetConfigForWorkspace(t.Context(), "workspace", changed)
	require.NoError(t, err)
	require.Positive(t, requests.Load())
	require.Zero(t, leaked.Load())
}
