package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

const (
	refreshFailureAuthSecretID  = "kandev-runtime:exec-1:agentctl-auth"
	refreshFailureNonceSecretID = "kandev-runtime:exec-1:agentctl-bootstrap"
)

func TestKubernetesRefreshRejectedCommit(t *testing.T) {
	mgr, execution, writer, store := newKubernetesRefreshFailureFixture(t)
	oldClient, release := execution.AcquireAgentCtlClient()
	release()
	oldURL := execution.AgentctlURL()

	replacement := newReadyAgentctlClient(t, newTestLogger())
	rejected := newKubernetesRefreshFailureReplacement(replacement, "new-namespace", "41002", "rotated-token")
	abortCalled := false
	rejected.Commit = func(func()) error { return errors.New("injected commit rejection") }
	rejected.Abort = func() { abortCalled = true }

	err := mgr.applyTrackedRemoteRefresh(context.Background(), execution, rejected)

	require.ErrorContains(t, err, "injected commit rejection")
	require.True(t, abortCalled, "rejected refresh must close its staged candidate")
	requireKubernetesRefreshInstalledClient(t, execution, oldClient)
	require.Equal(t, oldURL, execution.AgentctlURL())
	requireKubernetesRefreshMetadataRolledBack(t, execution.MetadataSnapshot())
	requireKubernetesRefreshMetadataRolledBack(t, writer.snapshot().Metadata)
	requireKubernetesRefreshSecret(t, store, refreshFailureAuthSecretID, "old-token")

	require.Error(t, rejected.Commit(func() { t.Error("finalized refresh published its replacement") }),
		"a stale refresh must not overwrite the installed client")
	requireKubernetesRefreshInstalledClient(t, execution, oldClient)

	committingClient := newReadyAgentctlClient(t, newTestLogger())
	committing := newKubernetesRefreshFailureReplacement(
		committingClient, "second-namespace", "41003", "second-token",
	)
	committing.Commit = func(publish func()) error {
		publish()
		return nil
	}
	committing.Abort = func() { t.Error("successful refresh must not abort") }

	require.NoError(t, mgr.applyTrackedRemoteRefresh(context.Background(), execution, committing))
	requireKubernetesRefreshInstalledClient(t, execution, committingClient)
	require.Equal(t, committingClient.BaseURL(), execution.AgentctlURL())
	running := writer.snapshot()
	require.NotNil(t, running)
	require.Equal(t, "41003", getMetadataString(running.Metadata, MetadataKeyKubernetesAgentctlRemotePort))
	require.Equal(t, "second-namespace", getMetadataString(running.Metadata, MetadataKeyKubernetesConfigNamespace))
	requireKubernetesRefreshSecret(t, store, refreshFailureAuthSecretID, "second-token")
}

func newKubernetesRefreshFailureFixture(
	t *testing.T,
) (*Manager, *AgentExecution, *synchronizedRunningWriter, *inMemorySecretStore) {
	t.Helper()
	mgr := newRemoteStatusManager(t, &MockExecutor{name: executor.NameKubernetes})
	store := newInMemorySecretStore()
	for id, value := range map[string]string{
		refreshFailureAuthSecretID:  "old-token",
		refreshFailureNonceSecretID: "durable-nonce",
	} {
		require.NoError(t, store.Create(context.Background(), &secrets.SecretWithValue{
			Secret: secrets.Secret{ID: id, Name: id}, Value: value,
		}))
	}
	mgr.SetSecretStore(store)
	writer := &synchronizedRunningWriter{}
	mgr.SetExecutorRunningWriter(writer)
	execution := &AgentExecution{
		ID: "exec-1", TaskID: "task-1", SessionID: "session-1",
		AgentProfileID: "profile-1", RuntimeName: agentruntime.RuntimeKubernetes,
		Status: v1.AgentStatusRunning, AgentCommand: "agent",
		agentctl: newReadyAgentctlClient(t, newTestLogger()),
		metadata: map[string]interface{}{
			MetadataKeyAuthTokenSecret:              refreshFailureAuthSecretID,
			MetadataKeyBootstrapNonceSecret:         refreshFailureNonceSecretID,
			MetadataKeyKubernetesAgentctlRemotePort: "41001",
			MetadataKeyKubernetesConfigNamespace:    "old-namespace",
			MetadataKeyKubernetesInventoryState:     KubernetesInventoryStateReady,
		},
	}
	require.NoError(t, mgr.executionStore.Add(execution))
	require.NoError(t, mgr.persistExecutorRunningResult(context.Background(), execution))
	return mgr, execution, writer, store
}

func newKubernetesRefreshFailureReplacement(
	client *agentctl.Client,
	namespace, remotePort, token string,
) *RemoteInstanceRefresh {
	return &RemoteInstanceRefresh{Instance: &ExecutorInstance{
		InstanceID: "exec-1", TaskID: "task-1", SessionID: "session-1",
		RuntimeName: agentruntime.RuntimeKubernetes, Client: client,
		AuthToken: token, BootstrapNonce: "durable-nonce",
		Metadata: map[string]interface{}{
			MetadataKeyKubernetesAgentctlRemotePort: remotePort,
			MetadataKeyKubernetesConfigNamespace:    namespace,
			MetadataKeyKubernetesInventoryState:     KubernetesInventoryStateReady,
		},
	}}
}

func requireKubernetesRefreshInstalledClient(
	t *testing.T,
	execution *AgentExecution,
	want *agentctl.Client,
) {
	t.Helper()
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	require.Same(t, want, client)
}

func requireKubernetesRefreshMetadataRolledBack(t *testing.T, metadata map[string]interface{}) {
	t.Helper()
	require.Equal(t, "41001", getMetadataString(metadata, MetadataKeyKubernetesAgentctlRemotePort))
	require.Equal(t, "old-namespace", getMetadataString(metadata, MetadataKeyKubernetesConfigNamespace))
	require.Equal(t, KubernetesInventoryStateReady,
		getMetadataString(metadata, MetadataKeyKubernetesInventoryState))
}

func requireKubernetesRefreshSecret(t *testing.T, store secrets.SecretStore, id, want string) {
	t.Helper()
	value, err := store.Reveal(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, want, value)
}
