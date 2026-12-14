package llmproxy

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func (p *fakeBindingPeer) installedBinding() llmproxy.Binding {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.binding == nil {
		return llmproxy.Binding{}
	}
	return *p.binding
}

func TestLLMProxyProtectedHandleRequiresA2(t *testing.T) {
	fixture := newBrokerFixture(t)
	_, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
		Mode:   llmproxy.ModeA1Static,
		Routes: []RouteSelection{{RouteID: "/openai"}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrDenied))
}

func TestLLMProxyProtectedHandleInstallsWithoutCredentialMaterial(t *testing.T) {
	fixture := newBrokerFixture(t)
	authorized := 0
	fixture.broker.SetCredentialAuthorizer(func(_ context.Context, req ResolveRequest) error {
		authorized++
		require.Equal(t, "ws-1", req.Task.WorkspaceID)
		require.Equal(t, "handle-1", req.Ref.HandleID)
		return nil
	})
	fixture.broker.SetHandleResolver(func(_ context.Context, req ResolveRequest) (llmproxy.Credential, error) {
		require.Equal(t, "handle-1", req.Ref.HandleID)
		return llmproxy.Credential{Value: "upstream-key"}, nil
	})
	status, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
		Mode:   llmproxy.ModeA2,
		Routes: []RouteSelection{{RouteID: "/openai"}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	})
	require.NoError(t, err)
	require.True(t, status.Installed)
	require.GreaterOrEqual(t, authorized, 1)
	installed := fixture.peer.installedBinding()
	require.Empty(t, installed.Credentials)

	route, err := fixture.broker.ResolveStream(context.Background(), fixture.evidence(), "/openai")
	require.NoError(t, err)
	require.Equal(t, "upstream-key", route.Credential.Value)
}

func TestLLMProxyProtectedHandleRejectsForeignWorkspace(t *testing.T) {
	fixture := newBrokerFixture(t)
	fixture.broker.SetCredentialAuthorizer(func(context.Context, ResolveRequest) error { return nil })
	fixture.broker.SetHandleResolver(func(context.Context, ResolveRequest) (llmproxy.Credential, error) {
		return llmproxy.Credential{Value: "upstream-key"}, nil
	})
	_, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
		Mode:   llmproxy.ModeA2,
		Routes: []RouteSelection{{RouteID: "/openai"}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-2"},
		},
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrDenied))
}

func TestLLMProxyCredentialAuthorizerDenialIsAuthRequired(t *testing.T) {
	fixture := newBrokerFixture(t)
	fixture.broker.SetHandleResolver(func(context.Context, ResolveRequest) (llmproxy.Credential, error) {
		return llmproxy.Credential{Value: "upstream-key"}, nil
	})
	fixture.broker.SetCredentialAuthorizer(func(context.Context, ResolveRequest) error {
		return ErrAuthRequired
	})
	_, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
		Mode:   llmproxy.ModeA2,
		Routes: []RouteSelection{{RouteID: "/openai"}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrAuthRequired))
}

func TestLLMProxyReconcileUsesCommittedCredentialActor(t *testing.T) {
	fixture := newBrokerFixture(t)
	var actors []string
	fixture.broker.SetHandleResolver(func(context.Context, ResolveRequest) (llmproxy.Credential, error) {
		return llmproxy.Credential{Value: "upstream-key"}, nil
	})
	fixture.broker.SetCredentialAuthorizer(func(_ context.Context, req ResolveRequest) error {
		actors = append(actors, req.ActorUserID)
		return nil
	})
	installEvidence := fixture.evidence()
	installEvidence.ActorUserID = "alice"
	installEvidence.ActorSynthetic = false
	_, err := fixture.broker.Install(context.Background(), installEvidence, fixture.peer, InstallOptions{
		Mode:   llmproxy.ModeA2,
		Routes: []RouteSelection{{RouteID: "/openai"}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	})
	require.NoError(t, err)
	actors = nil

	reattachEvidence := fixture.evidence()
	reattachEvidence.ActorUserID = ""
	reattachEvidence.ActorSynthetic = true
	_, err = fixture.broker.Reconcile(context.Background(), reattachEvidence, fixture.peer)
	require.NoError(t, err)
	require.Equal(t, []string{"alice"}, actors)
}

func TestLLMProxyHandleAuthorizerUsesEffectiveRouteKind(t *testing.T) {
	fixture := newBrokerFixture(t)
	var seen llmproxy.AuthKind
	fixture.broker.SetHandleResolver(func(context.Context, ResolveRequest) (llmproxy.Credential, error) {
		return llmproxy.Credential{Value: "upstream-key"}, nil
	})
	fixture.broker.SetCredentialAuthorizer(func(_ context.Context, req ResolveRequest) error {
		seen = req.AuthKind
		return nil
	})
	_, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
		Mode:   llmproxy.ModeA2,
		Routes: []RouteSelection{{RouteID: "/openai"}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, llmproxy.AuthBearer, seen)
}

func TestLLMProxyReconcileReplacementUsesCommittedActor(t *testing.T) {
	fixture := newBrokerFixture(t)
	var actors []string
	fixture.broker.SetHandleResolver(func(context.Context, ResolveRequest) (llmproxy.Credential, error) {
		return llmproxy.Credential{Value: "upstream-key"}, nil
	})
	fixture.broker.SetCredentialAuthorizer(func(_ context.Context, req ResolveRequest) error {
		actors = append(actors, req.ActorUserID)
		return nil
	})
	installEvidence := fixture.evidence()
	installEvidence.ActorUserID = "alice"
	installEvidence.ActorSynthetic = false
	_, err := fixture.broker.Install(context.Background(), installEvidence, fixture.peer, InstallOptions{
		Mode:   llmproxy.ModeA2,
		Routes: []RouteSelection{{RouteID: "/openai"}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	})
	require.NoError(t, err)
	actors = nil

	replacementPeer := newFakeBindingPeer()
	replacementEvidence := installEvidence
	replacementEvidence.InstanceID = "instance-2"
	replacementEvidence.ActorUserID = ""
	replacementEvidence.ActorSynthetic = true
	_, err = fixture.broker.ReconcileReplacement(context.Background(), replacementEvidence, replacementPeer)
	require.NoError(t, err)
	require.Equal(t, []string{"alice"}, actors)
	require.True(t, replacementPeer.installedBinding().Owner.Equal(fixture.owner))
}
