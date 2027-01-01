package gitlab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConfigProbeDoesNotBlockOtherWorkspacesOrOverwriteNewerConnection(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") == "stale" {
			close(started)
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"username":"alice"}`))
	}))
	defer server.Close()
	defer close(release)
	store := newTestStore(t)
	for _, id := range []string{"a", "b"} {
		seedWorkspace(t, store, id)
	}
	secrets := &configTestSecrets{values: make(map[string]string)}
	svc := newWorkspaceConfigService(t, store, secrets)
	result := make(chan error, 1)
	go func() {
		_, err := svc.SetConfigForWorkspace(context.Background(), "a", &SetConfigRequest{Host: server.URL, AuthMethod: AuthMethodPAT, Token: "stale"})
		result <- err
	}()
	<-started
	unrelated := make(chan error, 1)
	go func() {
		_, err := svc.SetConfigForWorkspace(context.Background(), "b", &SetConfigRequest{Host: server.URL, AuthMethod: AuthMethodPAT, Token: "other"})
		unrelated <- err
	}()
	select {
	case err := <-unrelated:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("provider probe blocked an unrelated workspace")
	}
	_, err := svc.SetConfigForWorkspace(t.Context(), "a", &SetConfigRequest{Host: server.URL, AuthMethod: AuthMethodPAT, Token: "newer"})
	require.NoError(t, err)
	release <- struct{}{}
	require.ErrorIs(t, <-result, ErrInvalidConfig)
	require.Equal(t, "newer", secrets.values[SecretKeyForWorkspace("a")])
}
