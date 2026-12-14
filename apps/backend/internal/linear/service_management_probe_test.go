package linear

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/stretchr/testify/require"
	"sync"
	"testing"
)

type managementProbeSecrets struct {
	*fakeSecretStore
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *managementProbeSecrets) Reveal(ctx context.Context, id string) (string, error) {
	s.once.Do(func() { close(s.entered); <-s.release })
	return s.fakeSecretStore.Reveal(ctx, id)
}
func TestProbeSnapshotsStoredCredentialWithinMutationGate(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), "default", &LinearConfig{TeamManaged: true, AuthMethod: AuthMethodAPIKey}))
	require.NoError(t, f.secrets.Set(t.Context(), SecretKeyForWorkspace("default"), "team", "team-token"))
	barrier := &managementProbeSecrets{fakeSecretStore: f.secrets, entered: make(chan struct{}), release: make(chan struct{})}
	f.svc.secrets = barrier
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	var received string
	f.svc.clientFn = func(_ *LinearConfig, secret string) Client { received = secret; return &fakeClient{} }
	type probeResult struct {
		result *TestConnectionResult
		err    error
	}
	probeDone := make(chan probeResult, 1)
	go func() {
		result, err := f.svc.TestConnectionForWorkspace(t.Context(), "default", &SetConfigRequest{AuthMethod: AuthMethodAPIKey})
		probeDone <- probeResult{result, err}
	}()
	<-barrier.entered
	free := f.svc.configMutationMu.TryLock()
	if free {
		f.svc.configMutationMu.Unlock()
	}
	deleteDone := make(chan error, 1)
	go func() { deleteDone <- f.svc.DeleteConfigForWorkspace(t.Context(), "default") }()
	close(barrier.release)
	result := <-probeDone
	require.NoError(t, <-deleteDone)
	require.False(t, free, "stored token read must hold the same mutation gate as delete/replacement")
	require.NoError(t, result.err)
	require.True(t, result.result.OK)
	require.Equal(t, "team-token", received)
}
