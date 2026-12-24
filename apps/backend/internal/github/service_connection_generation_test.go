package github

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/gitcredentials"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceCredentialGenerationSurvivesDisconnect(t *testing.T) {
	service, _ := newWorkspaceConnectionService(t, "alice")
	ctx := context.Background()

	first, err := service.SetWorkspaceConnection(ctx, "ws-1", SetWorkspaceConnectionRequest{
		Source: ConnectionSourcePAT,
		Token:  "first-token",
	})
	require.NoError(t, err)
	require.NoError(t, service.DeleteWorkspaceConnection(ctx, "ws-1"))

	reconnected, err := service.SetWorkspaceConnection(ctx, "ws-1", SetWorkspaceConnectionRequest{
		Source: ConnectionSourcePAT,
		Token:  "replacement-token",
	})
	require.NoError(t, err)
	require.Greater(t, reconnected.CredentialGeneration, first.CredentialGeneration)
}

func TestScratchReissueCapabilityCannotCrossConnectionLifetime(t *testing.T) {
	service, _ := newWorkspaceConnectionService(t, "alice")
	t.Cleanup(service.Stop)
	ctx := context.Background()

	first, err := service.SetWorkspaceConnection(ctx, "ws-1", SetWorkspaceConnectionRequest{
		Source: ConnectionSourcePAT,
		Token:  "first-token",
	})
	require.NoError(t, err)
	provider := &gitHubCredentialProvider{connections: service.store, resolver: service.resolver}
	broker := gitcredentials.NewBroker(provider, allowScratchCredentialScope{})
	signer, err := gitcredentials.NewReissueCapabilitySigner("workspace-generation-test-key")
	require.NoError(t, err)
	broker.SetReissueCapabilitySigner(signer)
	scope := gitcredentials.Scope{
		ProviderID: githubProviderName, WorkspaceID: "ws-1", TaskID: "task-1",
		SessionID: "session-1", ExecutorID: "executor-1", Host: defaultGitHubHost,
		Scheme: "https", ScratchCLI: true, Generation: first.CredentialGeneration,
	}
	_, capability, err := broker.IssueWithReissueCapability(ctx, scope)
	require.NoError(t, err)

	require.NoError(t, service.DeleteWorkspaceConnection(ctx, "ws-1"))
	_, err = service.SetWorkspaceConnection(ctx, "ws-1", SetWorkspaceConnectionRequest{
		Source: ConnectionSourcePAT,
		Token:  "replacement-token",
	})
	require.NoError(t, err)

	_, err = broker.Reissue(ctx, gitcredentials.ReissueRequest{
		Capability: capability.Token, TaskID: "task-1", SessionID: "session-1",
		Host: defaultGitHubHost, Scheme: "https", ScratchCLI: true,
	})
	require.ErrorIs(t, err, ErrCredentialLeaseRevoked)
}

func TestWorkspacePATResolutionWaitsForConnectionReplacement(t *testing.T) {
	service, baseSecrets := newWorkspaceConnectionService(t, "alice")
	ctx := context.Background()

	first, err := service.SetWorkspaceConnection(ctx, "ws-1", SetWorkspaceConnectionRequest{
		Source: ConnectionSourcePAT,
		Token:  "first-token",
	})
	require.NoError(t, err)

	secrets := &blockingWorkspaceConnectionSecrets{
		fakeConnectionSecrets: baseSecrets,
		blockedValue:          "replacement-token",
		setStarted:            make(chan struct{}),
		releaseSet:            make(chan struct{}),
	}
	t.Cleanup(secrets.release)
	service.SetConnectionSecretStore(secrets)

	writerDone := make(chan error, 1)
	go func() {
		_, setErr := service.SetWorkspaceConnection(ctx, "ws-1", SetWorkspaceConnectionRequest{
			Source: ConnectionSourcePAT,
			Token:  "replacement-token",
		})
		writerDone <- setErr
	}()

	select {
	case <-secrets.setStarted:
	case <-time.After(5 * time.Second):
		secrets.release()
		t.Fatal("PAT writer did not reach the secret publication boundary")
	}

	type resolution struct {
		credential *ResolvedCredential
		err        error
	}
	resolutionStarted := make(chan struct{})
	resolutionDone := make(chan resolution, 1)
	go func() {
		close(resolutionStarted)
		credential, resolveErr := service.resolver.Resolve(ctx, ResolveCredentialRequest{
			WorkspaceID:       "ws-1",
			Purpose:           CredentialPurposeAutomation,
			ScratchGeneration: first.CredentialGeneration,
		})
		resolutionDone <- resolution{credential: credential, err: resolveErr}
	}()
	<-resolutionStarted

	var resolvedBeforeCommit *resolution
	select {
	case result := <-resolutionDone:
		resolvedBeforeCommit = &result
	case <-time.After(time.Second):
	}

	secrets.release()
	require.NoError(t, <-writerDone)
	if resolvedBeforeCommit != nil {
		generation := int64(0)
		if resolvedBeforeCommit.credential != nil {
			generation = resolvedBeforeCommit.credential.CredentialGeneration
		}
		t.Fatalf("resolved credential before PAT metadata commit: generation=%d, error=%v",
			generation, resolvedBeforeCommit.err)
	}

	result := <-resolutionDone
	require.Nil(t, result.credential)
	require.ErrorIs(t, result.err, ErrCredentialLeaseRevoked)
}

type blockingWorkspaceConnectionSecrets struct {
	*fakeConnectionSecrets
	blockedValue string
	setStarted   chan struct{}
	releaseSet   chan struct{}
	startOnce    sync.Once
	releaseOnce  sync.Once
}

func (s *blockingWorkspaceConnectionSecrets) Set(
	ctx context.Context,
	id, name, value string,
) error {
	if err := s.fakeConnectionSecrets.Set(ctx, id, name, value); err != nil {
		return err
	}
	if value == s.blockedValue {
		s.startOnce.Do(func() { close(s.setStarted) })
		<-s.releaseSet
	}
	return nil
}

func (s *blockingWorkspaceConnectionSecrets) release() {
	s.releaseOnce.Do(func() { close(s.releaseSet) })
}

type allowScratchCredentialScope struct{}

func (allowScratchCredentialScope) AuthorizeGitCredential(context.Context, gitcredentials.Scope) error {
	return nil
}
