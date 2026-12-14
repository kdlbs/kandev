package llmproxy

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-ORG-SECRETS-003.3
func TestLLMProxyAdmittedInstallMayFinishBeforeNextCredentialDenial(t *testing.T) {
	fixture := newBrokerFixture(t)
	allowed := true
	fixture.broker.SetCredentialAuthorizer(func(context.Context, ResolveRequest) error {
		if !allowed {
			return ErrAuthRequired
		}
		return nil
	})
	resolve := fixture.broker.resolve
	fixture.broker.resolve = func(ctx context.Context, req ResolveRequest) (llmproxy.Credential, error) {
		credential, err := resolve(ctx, req)
		allowed = false
		return credential, err
	}
	opts := InstallOptions{Mode: llmproxy.ModeA1Static, Generation: 1, Routes: []RouteSelection{{RouteID: "/openai"}}, Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "org-secret:central"}}}
	status, err := fixture.broker.Install(t.Context(), fixture.evidence(), fixture.peer, opts)
	require.NoError(t, err)
	require.True(t, status.Installed)
	require.Equal(t, 1, fixture.peer.calls)
	opts.Generation = 2
	_, err = fixture.broker.Install(t.Context(), fixture.evidence(), fixture.peer, opts)
	require.ErrorIs(t, err, ErrAuthRequired)
	require.Equal(t, 1, fixture.peer.calls)
}
