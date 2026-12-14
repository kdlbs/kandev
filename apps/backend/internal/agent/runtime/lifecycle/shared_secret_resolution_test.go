package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

type sharedResolverFake struct {
	value   string
	err     error
	gotUse  secrets.WorkspaceSecretUse
	gotID   string
	gotWS   string
	callCnt int
}

func (f *sharedResolverFake) ResolveWorkspaceValue(
	_ context.Context,
	use secrets.WorkspaceSecretUse,
	secretID, workspaceID string,
) (string, error) {
	f.callCnt++
	f.gotUse = use
	f.gotID = secretID
	f.gotWS = workspaceID
	return f.value, f.err
}

func TestLaunchStopsForIneligibleSharedSecret(t *testing.T) {
	mgr := newTestManager(t)
	resolver := &sharedResolverFake{err: secrets.ErrSharedSecretNotPermitted}
	mgr.SetSecretRuntimeResolver(resolver)

	definitions := []runtimeenv.Definition{{
		Key: "TEAM_KEY", SecretID: "secret-1", WorkspaceID: "ws-1", Origin: runtimeenv.RepositoryOrigin("app"),
	}}
	use := secrets.WorkspaceSecretUse{
		TaskID: "task-1", SessionID: "session-1", AutomationRunID: "run-1",
		ActorUserID: "collab",
	}
	_, _, err := runtimeenv.Resolve(context.Background(), definitions, func(ctx context.Context, definition runtimeenv.Definition) (string, error) {
		return mgr.resolveEnvironmentDefinitionForUse(ctx, definition, use)
	})
	require.Error(t, err)
	require.ErrorIs(t, err, secrets.ErrSharedSecretNotPermitted)
	require.ErrorContains(t, err, "TEAM_KEY")
	require.Equal(t, 1, resolver.callCnt)
	require.Equal(t, "task-1", resolver.gotUse.TaskID)
	require.Equal(t, "session-1", resolver.gotUse.SessionID)
	require.Equal(t, "run-1", resolver.gotUse.AutomationRunID)
	require.Equal(t, "collab", resolver.gotUse.ActorUserID)
	require.Equal(t, "TEAM_KEY", resolver.gotUse.EnvKey)
	require.Equal(t, "secret-1", resolver.gotID)
	require.Equal(t, "ws-1", resolver.gotWS)
}

func TestResolveEnvironmentDefinitionUsesSharedResolver(t *testing.T) {
	mgr := newTestManager(t)
	resolver := &sharedResolverFake{value: "team-value"}
	mgr.SetSecretRuntimeResolver(resolver)
	value, err := mgr.resolveEnvironmentDefinitionForUse(context.Background(), runtimeenv.Definition{
		Key: "TEAM_KEY", SecretID: "secret-1", WorkspaceID: "ws-1",
	}, secrets.WorkspaceSecretUse{TaskID: "task-1", ActorUserID: "owner"})
	require.NoError(t, err)
	require.Equal(t, "team-value", value)
	require.Equal(t, "TEAM_KEY", resolver.gotUse.EnvKey)
}

func TestLaunchActorUserIDUsesAuthenticatedIdentity(t *testing.T) {
	require.Empty(t, launchActorUserID(context.Background()))
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "collab"})
	require.Equal(t, "collab", launchActorUserID(ctx))
	synthetic := authn.WithIdentity(context.Background(), authn.Identity{UserID: "single", Synthetic: true})
	require.Empty(t, launchActorUserID(synthetic))
}

func TestAutomationRunIDForLaunch(t *testing.T) {
	require.Equal(t, "run-meta", automationRunIDForLaunch(&LaunchRequest{
		Metadata:     map[string]interface{}{"automation_run_id": "run-meta"},
		CausingRunID: "run-cause",
	}))
	require.Equal(t, "run-cause", automationRunIDForLaunch(&LaunchRequest{CausingRunID: "run-cause"}))
	require.Equal(t, "run-owner", automationRunIDForLaunch(&LaunchRequest{Owner: ExecutionOwner{
		Kind: ExecutionOwnerRun, RunID: "run-owner",
	}}))
	require.Empty(t, automationRunIDForLaunch(nil))
}

func TestAutomationCredentialSecretErrorClassifiesSharedDenial(t *testing.T) {
	err := automationCredentialSecretError("TEAM_KEY", "repository app", secrets.ErrSharedSecretNotPermitted)
	var envErr *AutomationCredentialEnvironmentError
	require.ErrorAs(t, err, &envErr)
	require.Equal(t, "TEAM_KEY", envErr.Field)
	require.Equal(t, "repository app", envErr.Source)
	require.ErrorIs(t, err, ErrAutomationCredentialUnavailable)
}

func TestSharedResolverErrorIsSecretError(t *testing.T) {
	mgr := newTestManager(t)
	mgr.SetSecretRuntimeResolver(&sharedResolverFake{err: errors.New("denied")})
	_, _, err := runtimeenv.Resolve(context.Background(), []runtimeenv.Definition{{
		Key: "TEAM_KEY", SecretID: "secret-1", WorkspaceID: "ws-1", Origin: runtimeenv.RepositoryOrigin("app"),
	}}, func(ctx context.Context, definition runtimeenv.Definition) (string, error) {
		return mgr.resolveEnvironmentDefinitionForUse(ctx, definition, secrets.WorkspaceSecretUse{})
	})
	var secretErr *runtimeenv.SecretError
	require.ErrorAs(t, err, &secretErr)
	require.Equal(t, "TEAM_KEY", secretErr.Key)
}
