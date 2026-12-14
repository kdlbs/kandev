package gitlab

import (
	"context"
	"sync"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/stretchr/testify/require"
)

type managementProbeSecrets struct {
	*configTestSecrets
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *managementProbeSecrets) Reveal(ctx context.Context, id string) (string, error) {
	s.once.Do(func() { close(s.entered); <-s.release })
	return s.configTestSecrets.Reveal(ctx, id)
}
func TestProbeSnapshotsStoredCredentialWithinMutationGate(t *testing.T) {
	store := newTestStore(t)
	seedWorkspace(t, store, "team")
	require.NoError(t, store.UpsertConfigForWorkspace(t.Context(), "team", &GitLabConfig{TeamManaged: true, Host: DefaultHost, AuthMethod: AuthMethodPAT}))
	barrier := &managementProbeSecrets{configTestSecrets: &configTestSecrets{values: map[string]string{SecretKeyForWorkspace("team"): "team-token"}}, entered: make(chan struct{}), release: make(chan struct{})}
	svc := newWorkspaceConfigService(t, store, barrier)
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	var received string
	svc.workspaceClientFn = func(_ context.Context, cfg *GitLabConfig, token string) (Client, error) {
		received = token
		client := NewMockClient(cfg.Host)
		client.SetUser("team")
		return client, nil
	}
	type probeOutcome struct {
		result *TestConnectionResult
		err    error
	}
	probeDone := make(chan probeOutcome, 1)
	go func() {
		result, err := svc.TestConfigForWorkspace(t.Context(), "team", &SetConfigRequest{})
		probeDone <- probeOutcome{result, err}
	}()
	<-barrier.entered
	free := svc.configMutationMu.TryLock()
	if free {
		svc.configMutationMu.Unlock()
	}
	deleteDone := make(chan error, 1)
	go func() { deleteDone <- svc.DeleteConfigForWorkspace(t.Context(), "team") }()
	close(barrier.release)
	probe := <-probeDone
	require.NoError(t, <-deleteDone)
	require.False(t, free, "stored token read must hold the same mutation gate as delete/replacement")
	require.NoError(t, probe.err)
	require.True(t, probe.result.OK)
	require.Equal(t, "team-token", received)
}
