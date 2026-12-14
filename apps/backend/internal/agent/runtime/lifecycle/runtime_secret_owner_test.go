package lifecycle

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func newRuntimeSecretOwnerManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.OpenSQLite(filepath.Join(dir, "secrets.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlxDB := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	crypto, err := secrets.NewMasterKeyProvider(dir)
	if err != nil {
		t.Fatalf("master key: %v", err)
	}
	store, closeStore, err := secrets.Provide(sqlxDB, sqlxDB, crypto)
	if err != nil {
		t.Fatalf("secret store: %v", err)
	}
	t.Cleanup(func() { _ = closeStore() })
	log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	return &Manager{logger: log, secretStore: store}
}

func userContext(userID string) context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: userID, Role: authn.RoleMember})
}

func TestRuntimeSecretsResolveAcrossUsers(t *testing.T) {
	for _, name := range []string{"new row", "existing user-owned row", "legacy UUID"} {
		t.Run(name, func(t *testing.T) {
			m := newRuntimeSecretOwnerManager(t)
			owner, other := userContext("user-a"), userContext("user-b")
			writer := &captureExecutorRunningWriter{}
			m.SetExecutorRunningWriter(writer)
			instance := &ExecutorInstance{InstanceID: "execution-1", AuthToken: "ssh-token"}
			execution := &AgentExecution{ID: instance.InstanceID, TaskID: "task-1", SessionID: "session-1", RuntimeName: agentruntime.RuntimeSSH}
			switch name {
			case "new row":
				_, err := m.persistRuntimeSecrets(owner, instance, execution)
				require.NoError(t, err)
				require.NoError(t, m.persistExecutorRunningResult(owner, execution))
				writer.prior = writer.running
			default:
				id := kubernetesRuntimeSecretID(instance.InstanceID, runtimeAuthKind)
				if name == "legacy UUID" {
					id = uuid.NewString()
				}
				seedOwnedRuntimeSecret(t, m.secretStore, owner, id, instance.AuthToken)
				execution.setMetadataValue(MetadataKeyAuthTokenSecret, id)
				writer.prior = buildRunningFromExecution(execution, nil)
			}
			binding := runtimeLaunchBinding{taskID: execution.TaskID, sessionID: execution.SessionID,
				previousID: execution.ID, executorType: string(models.ExecutorTypeSSH)}
			launch, err := m.resolveLaunchRuntimeSecrets(other, binding, map[string]interface{}{})
			if name == "legacy UUID" {
				require.ErrorIs(t, err, secrets.ErrNotFound)
				launch, err = m.resolveLaunchRuntimeSecrets(owner, binding, map[string]interface{}{})
			}
			require.NoError(t, err)
			require.Equal(t, instance.AuthToken, launch.authToken)
		})
	}
}

func seedOwnedRuntimeSecret(t *testing.T, store secrets.SecretStore, ctx context.Context, id, value string) {
	t.Helper()
	require.NoError(t, store.Create(ctx, &secrets.SecretWithValue{Secret: secrets.Secret{ID: id, Name: id}, Value: value}))
}

func TestRuntimeSecretReferenceRejectsCallerMetadata(t *testing.T) {
	m := newRuntimeSecretOwnerManager(t)
	owner, caller := userContext("user-a"), userContext("user-b")
	unrelated := &secrets.SecretWithValue{Secret: secrets.Secret{Name: "other credential"}, Value: "unchanged"}
	require.NoError(t, m.secretStore.Create(owner, unrelated))
	metadata := map[string]interface{}{MetadataKeyAuthTokenSecret: unrelated.ID}
	binding := runtimeLaunchBinding{taskID: "task-1", sessionID: "session-1", executorType: string(models.ExecutorTypeSSH)}
	launch, err := m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{MetadataKeyAuthTokenSecret: unrelated.ID})
	require.NoError(t, err)
	require.Empty(t, launch.authToken)

	instance := &ExecutorInstance{InstanceID: "exec-1", RuntimeName: agentruntime.RuntimeSSH, AuthToken: "runtime-token"}
	execution := &AgentExecution{ID: instance.InstanceID, RuntimeName: agentruntime.RuntimeSSH, metadata: metadata}
	_, err = m.persistRuntimeSecrets(caller, instance, execution)
	require.NoError(t, err)
	require.Equal(t, kubernetesRuntimeSecretID(instance.InstanceID, "agentctl-auth"), execution.metadataString(MetadataKeyAuthTokenSecret))
	value, err := m.secretStore.Reveal(owner, unrelated.ID)
	require.NoError(t, err)
	require.Equal(t, "unchanged", value)
	record := &models.ExecutorRunning{AgentExecutionID: instance.InstanceID, Runtime: agentruntime.RuntimeKubernetes,
		Metadata: map[string]interface{}{MetadataKeyAuthTokenSecret: unrelated.ID}}
	require.ErrorIs(t, m.deleteKubernetesRuntimeSecrets(caller, record), errRuntimeSecretOwner)
	value, err = m.secretStore.Reveal(owner, unrelated.ID)
	require.NoError(t, err)
	require.Equal(t, "unchanged", value)
}

func TestDockerRuntimeCredentialsUseEnvironmentInventory(t *testing.T) {
	m := newRuntimeSecretOwnerManager(t)
	owner, caller := userContext("user-a"), userContext("user-b")
	environment := &models.TaskEnvironment{
		ID: "environment-1", TaskID: "task-1", ExecutorType: string(models.ExecutorTypeLocalDocker),
		ContainerID: "container-1", OwnershipGeneration: 1,
	}
	m.SetExecutorProfileReader(&fakeExecutorProfileReader{env: environment})
	environment.ContainerControlAuthTokenSecretID = kubernetesRuntimeSecretID(environment.ContainerID, runtimeControlKind)
	environment.ContainerBootstrapNonceSecretID = kubernetesRuntimeSecretID(environment.ContainerID, runtimeBootstrapKind)
	seedOwnedRuntimeSecret(t, m.secretStore, owner, environment.ContainerControlAuthTokenSecretID, "shared-token")
	seedOwnedRuntimeSecret(t, m.secretStore, owner, environment.ContainerBootstrapNonceSecretID, "shared-nonce")
	binding := runtimeLaunchBinding{taskID: environment.TaskID, sessionID: "sibling-session",
		environmentID: environment.ID, executorType: environment.ExecutorType, generation: 1, reuse: true}

	got, err := m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{})
	require.NoError(t, err)
	require.Equal(t, runtimeLaunchSecrets{authToken: "shared-token", bootstrapNonce: "shared-nonce"}, got)
	workspace, err := m.prepareExecutionWorkspace(caller, &WorkspaceInfo{
		TaskID: binding.taskID, SessionID: binding.sessionID, TaskEnvironmentID: binding.environmentID,
		ExecutorType: binding.executorType, ValidatedTaskEnvironmentGeneration: 1,
		Metadata: map[string]interface{}{MetadataKeyContainerID: environment.ContainerID},
	}, executionCreateWorkspaceInputs{taskID: environment.TaskID, executionID: "sibling-execution"})
	require.NoError(t, err)
	require.Equal(t, "shared-token", workspace.AuthToken)
	require.Equal(t, "shared-nonce", workspace.BootstrapNonce)
	recovered := m.revealRemoteRecoveryCredentials(caller, &models.ExecutorRunning{
		AgentExecutionID: "sibling-execution", TaskID: binding.taskID, SessionID: binding.sessionID,
		Runtime: agentruntime.RuntimeDocker, ContainerID: environment.ContainerID,
		Metadata: map[string]interface{}{MetadataKeyTaskEnvironmentID: binding.environmentID},
	})
	require.Equal(t, "shared-token", recovered.TransientAuthToken)
	require.Equal(t, "shared-nonce", recovered.TransientBootstrapNonce)
	_, err = m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{MetadataKeyContainerID: "other-container"})
	require.ErrorIs(t, err, errRuntimeSecretOwner)

	testDockerLegacyPublisher(t, m, environment, binding, owner, caller)
	testDockerLegacySessionFallback(t, m, environment, binding, owner, caller)
}

type dockerRuntimeSecretTestInventory struct {
	captureExecutorRunningWriter
	rows []*models.ExecutorRunning
}

func (w *dockerRuntimeSecretTestInventory) ListExecutorsRunningByTaskID(context.Context, string) ([]*models.ExecutorRunning, error) {
	return w.rows, nil
}

func testDockerLegacyPublisher(t *testing.T, m *Manager, environment *models.TaskEnvironment, binding runtimeLaunchBinding, owner, caller context.Context) {
	t.Helper()
	publisher := "publisher-execution"
	controlID := kubernetesRuntimeSecretID(publisher, runtimeControlKind)
	environment.ContainerControlAuthTokenSecretID = controlID
	seedOwnedRuntimeSecret(t, m.secretStore, owner, controlID, "publisher-control")
	row := &models.ExecutorRunning{
		AgentExecutionID: publisher, TaskID: binding.taskID,
		Runtime: agentruntime.RuntimeDocker, ContainerID: environment.ContainerID,
		Metadata: map[string]interface{}{MetadataKeyTaskEnvironmentID: environment.ID, MetadataKeyContainerControlAuthSecret: controlID},
	}
	writer := &dockerRuntimeSecretTestInventory{rows: []*models.ExecutorRunning{row}}
	m.SetExecutorRunningWriter(writer)
	got, err := m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{})
	require.NoError(t, err)
	require.Equal(t, "publisher-control", got.authToken)
	row.ContainerID = "another-container"
	_, err = m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{})
	require.ErrorIs(t, err, errRuntimeSecretOwner)
	writer.rows = nil
	_, err = m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{})
	require.ErrorIs(t, err, secrets.ErrNotFound)
	got, err = m.resolveLaunchRuntimeSecrets(owner, binding, map[string]interface{}{})
	require.NoError(t, err)
	require.Equal(t, "publisher-control", got.authToken)
}

func testDockerLegacySessionFallback(t *testing.T, m *Manager, environment *models.TaskEnvironment, binding runtimeLaunchBinding, owner, caller context.Context) {
	t.Helper()
	binding.previousID = "legacy-session-execution"
	sessionID := kubernetesRuntimeSecretID(binding.previousID, runtimeAuthKind)
	seedOwnedRuntimeSecret(t, m.secretStore, owner, sessionID, "session-token")
	record := &models.ExecutorRunning{
		AgentExecutionID: binding.previousID, TaskID: binding.taskID, SessionID: binding.sessionID,
		Runtime: agentruntime.RuntimeDocker, ContainerID: environment.ContainerID,
		Metadata: map[string]interface{}{MetadataKeyTaskEnvironmentID: environment.ID, MetadataKeyAuthTokenSecret: sessionID},
	}
	m.SetExecutorRunningWriter(&captureExecutorRunningWriter{prior: record})
	environment.ContainerControlAuthTokenSecretID = kubernetesRuntimeSecretID(environment.ContainerID, runtimeControlKind)
	require.NoError(t, m.secretStore.Delete(owner, environment.ContainerControlAuthTokenSecretID))
	_, err := m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{})
	require.ErrorIs(t, err, secrets.ErrNotFound, "an unreadable configured control slot must not fall back")
	environment.ContainerControlAuthTokenSecretID = ""
	got, err := m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{})
	require.NoError(t, err)
	require.Equal(t, "session-token", got.authToken)
	binding.reuse = false
	got, err = m.resolveLaunchRuntimeSecrets(caller, binding, map[string]interface{}{MetadataKeyContainerID: environment.ContainerID})
	require.NoError(t, err)
	require.Empty(t, got.authToken)
}

func TestStopAgentWithReasonRuntimeSecretTeardown(t *testing.T) {
	tests := []struct {
		reason string
		retain bool
	}{{StopReasonRecoverableAgentFailure, true}, {StopReasonTaskDeleted, false}}
	for _, tt := range tests {
		t.Run(tt.reason, func(t *testing.T) {
			owner, caller := userContext("user-a"), userContext("user-b")
			m := newTestManager(t)
			m.SetSecretStore(newRuntimeSecretOwnerManager(t).secretStore)
			m.executorRegistry = NewExecutorRegistry(m.logger)
			m.executorRegistry.Register(&stopTrackingExecutor{MockExecutor: MockExecutor{name: executor.NameKubernetes}})
			execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1", RuntimeName: agentruntime.RuntimeKubernetes}
			auth := kubernetesRuntimeSecretID(execution.ID, runtimeAuthKind)
			nonce := kubernetesRuntimeSecretID(execution.ID, runtimeBootstrapKind)
			execution.setMetadataValue(MetadataKeyAuthTokenSecret, auth)
			execution.setMetadataValue(MetadataKeyBootstrapNonceSecret, nonce)
			ids := []string{auth, nonce, kubernetesControlRecoverySecretID(auth)}
			for _, id := range ids {
				seedOwnedRuntimeSecret(t, m.secretStore, owner, id, "credential")
			}
			require.NoError(t, m.executionStore.Add(execution))
			require.NoError(t, m.StopAgentWithReason(caller, execution.ID, tt.reason, true))
			for _, id := range ids {
				_, err := m.secretStore.Get(owner, id)
				if tt.retain {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, secrets.ErrNotFound)
				}
			}
		})
	}
}

func TestKubernetesEnvironmentSecretsResolveAcrossUsers(t *testing.T) {
	f := newTaskPodFixture(t)
	a := f.launch(t, 1)
	owner, caller := userContext("user-a"), userContext("user-b")
	store := newRuntimeSecretOwnerManager(t).secretStore
	auth := getMetadataString(a.Metadata, MetadataKeyAuthTokenSecret)
	nonce := getMetadataString(a.Metadata, MetadataKeyBootstrapNonceSecret)
	recovery := kubernetesControlRecoverySecretID(auth)
	seedOwnedRuntimeSecret(t, store, owner, auth, a.AuthToken)
	seedOwnedRuntimeSecret(t, store, owner, nonce, a.BootstrapNonce)
	seedOwnedRuntimeSecret(t, store, owner, recovery, a.AuthToken)
	f.manager.SetSecretStore(store)
	b, err := f.runtime.CreateInstance(caller, taskPodRequest(2))
	require.NoError(t, err)
	_, err = store.Get(owner, recovery)
	require.ErrorIs(t, err, secrets.ErrNotFound, "reattachment consumes the saved recovery token")

	require.NoError(t, f.runtime.StopInstance(caller, b, true))
	stale := &models.ExecutorRunning{TaskID: a.TaskID, Runtime: agentruntime.RuntimeKubernetes,
		Metadata: map[string]interface{}{
			MetadataKeyTaskEnvironmentID: "environment-1", MetadataKeyKubernetesResourceInstanceID: "environment-1",
			MetadataKeyKubernetesPodUID: "previous-pod", MetadataKeyAuthTokenSecret: auth,
		}}
	require.NoError(t, f.manager.deleteKubernetesRuntimeSecrets(caller, stale))
	_, err = store.Get(owner, auth)
	require.NoError(t, err, "stops and cleanup of stale rows must retain the current environment token")
	require.NoError(t, f.runtime.StopInstance(caller, a, true))
	seedOwnedRuntimeSecret(t, store, owner, recovery, a.AuthToken)
	env, err := f.repo.GetTaskEnvironment(caller, "environment-1")
	require.NoError(t, err)
	require.NoError(t, f.manager.DestroyKubernetesEnvironment(caller, env))
	for _, id := range []string{auth, nonce, recovery} {
		_, err := store.Get(owner, id)
		require.ErrorIs(t, err, secrets.ErrNotFound)
	}
}

func TestPersistActiveKubernetesRefreshRollsBackOwnedToken(t *testing.T) {
	t.Run("inventory write fails", func(t *testing.T) { testKubernetesOwnedTokenRollback(t, true) })
	t.Run("commit fails", func(t *testing.T) { testKubernetesOwnedTokenRollback(t, false) })
}

func testKubernetesOwnedTokenRollback(t *testing.T, failWrite bool) {
	t.Helper()
	m := newRuntimeSecretOwnerManager(t)
	owner, caller := userContext("user-a"), userContext("user-b")
	writer := &runtimeSecretRefreshWriter{}
	m.SetExecutorRunningWriter(writer)
	authID := kubernetesRuntimeSecretID("exec-1", "agentctl-auth")
	nonceID := kubernetesRuntimeSecretID("exec-1", "agentctl-bootstrap")
	for id, value := range map[string]string{authID: "old-token", nonceID: "nonce"} {
		require.NoError(t, m.secretStore.Create(owner, &secrets.SecretWithValue{
			Secret: secrets.Secret{ID: id, Name: id}, Value: value,
		}))
	}
	execution := &AgentExecution{
		ID: "exec-1", TaskID: "task-1", SessionID: "session-1",
		RuntimeName: agentruntime.RuntimeKubernetes, Status: v1.AgentStatusRunning,
		metadata: map[string]interface{}{
			MetadataKeyAuthTokenSecret: authID, MetadataKeyBootstrapNonceSecret: nonceID,
			MetadataKeyKubernetesAgentctlRemotePort: "41001",
		},
	}
	refresh := &RemoteInstanceRefresh{Instance: &ExecutorInstance{
		InstanceID: execution.ID, AuthToken: "new-token", BootstrapNonce: "nonce",
		Metadata: map[string]interface{}{MetadataKeyKubernetesAgentctlRemotePort: "41002"},
	}}
	writeErr := errors.New("inventory write failed")
	if failWrite {
		writer.upsertErr = writeErr
	}
	rollback, err := m.persistActiveKubernetesRefresh(caller, execution, refresh.Instance)
	if failWrite {
		require.ErrorIs(t, err, writeErr)
		require.Equal(t, []string{"user-b"}, writer.actors)
	} else {
		require.NoError(t, err)
		canceled, cancel := context.WithCancel(caller)
		cancel()
		_, err = m.commitTrackedRemoteRefresh(canceled, execution, refresh, "", rollback)
		require.ErrorContains(t, err, "has no commit operation")
		require.Equal(t, []string{"user-b", "user-b"}, writer.actors)
		require.Equal(t, "41001", getMetadataString(writer.running.Metadata, MetadataKeyKubernetesAgentctlRemotePort))
	}
	value, err := m.secretStore.Reveal(owner, authID)
	require.NoError(t, err)
	require.Equal(t, "old-token", value)
	require.Equal(t, "41001", execution.metadataString(MetadataKeyKubernetesAgentctlRemotePort))
}

type runtimeSecretRefreshWriter struct {
	captureExecutorRunningWriter
	actors []string
}

func (w *runtimeSecretRefreshWriter) UpsertExecutorRunning(ctx context.Context, row *models.ExecutorRunning) error {
	identity, _ := authn.IdentityFromContext(ctx)
	w.actors = append(w.actors, identity.UserID)
	return w.captureExecutorRunningWriter.UpsertExecutorRunning(ctx, row)
}
