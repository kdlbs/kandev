package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

type pluginRecoveryDiagnosticsProfileLoader struct {
	profile models.ExecutorProviderLaunchProfile
	err     error
}

func (l *pluginRecoveryDiagnosticsProfileLoader) ExecutorProviderProfileForLaunch(
	context.Context, string, string,
) (*models.ExecutorProviderLaunchProfile, error) {
	return nil, errors.New("unexpected launch profile lookup")
}

func (l *pluginRecoveryDiagnosticsProfileLoader) ExecutorProviderProfileForRecovery(
	context.Context, string, string, string, string, int64, map[string]string, map[string]string,
) (*models.ExecutorProviderLaunchProfile, error) {
	if l.err != nil {
		return nil, l.err
	}
	profile := l.profile
	return &profile, nil
}

type pluginRecoveryDiagnosticsFixture struct {
	manager   *Manager
	runtime   *PluginRemoteExecutor
	store     *pluginExecutorManagerInventoryStore
	logs      *observer.ObservedLogs
	record    *models.ExecutorRunning
	snapshots *task08RemoteSnapshotProvider
}

func newPluginRecoveryDiagnosticsFixture(
	t *testing.T,
	loader *pluginRecoveryDiagnosticsProfileLoader,
	operations *pluginExecutorOperationsFake,
	resource *pluginsdk.ExecutorResourceDescriptor,
) *pluginRecoveryDiagnosticsFixture {
	t.Helper()
	core, logs := observer.New(zapcore.WarnLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)

	record := pluginExecutorRecoveryRecord(t, pluginExecutorPhaseReady, resource)
	record.TransientAuthToken = ""
	authSecretID := kubernetesRuntimeSecretID(record.AgentExecutionID, runtimeAuthKind)
	record.Metadata[MetadataKeyAuthTokenSecret] = authSecretID
	store := &pluginExecutorManagerInventoryStore{pluginExecutorInventoryStoreFake: &pluginExecutorInventoryStoreFake{
		record: record,
		session: &models.TaskSession{
			ID: record.SessionID, TaskID: record.TaskID, State: models.TaskSessionStateWaitingForInput,
		},
	}}
	runtime := NewPluginRemoteExecutor(operations, log)
	runtime.SetRecoveryDependencies(loader, store)
	registry := NewExecutorRegistry(log)
	registry.Register(runtime)
	manager := NewManager(newTestRegistry(), &MockEventBus{}, registry, &MockCredentialsManager{}, &MockProfileResolver{}, nil,
		ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, manager)
	manager.SetExecutorRunningWriter(store)
	secretStore := newInMemorySecretStore()
	secretStore.store[authSecretID] = &secrets.SecretWithValue{Value: "agentctl-secret"}
	manager.secretStore = secretStore

	snapshots := &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		record.SessionID: task08RemoteSnapshot(record),
	}}
	manager.workspaceInfoProvider = snapshots
	return &pluginRecoveryDiagnosticsFixture{
		manager: manager, runtime: runtime, store: store, logs: logs, record: record, snapshots: snapshots,
	}
}

func (f *pluginRecoveryDiagnosticsFixture) queue(t *testing.T, record *models.ExecutorRunning) *remoteRecoveryRetry {
	t.Helper()
	snapshot := task08RemoteSnapshot(record)
	f.snapshots.snapshots[record.SessionID] = snapshot
	entry := f.manager.queueRemoteRecovery(record, snapshot)
	require.NotNil(t, entry)
	return entry
}

func (f *pluginRecoveryDiagnosticsFixture) warnStages(t *testing.T) []string {
	t.Helper()
	entries := f.logs.FilterMessage("remote recovery attempt failed; preserving the owner guard").All()
	stages := make([]string, 0, len(entries))
	for _, entry := range entries {
		require.NotEmpty(t, entry.ContextMap()["session_id"])
		require.NotEmpty(t, entry.ContextMap()["execution_id"])
		require.NotEmpty(t, entry.ContextMap()["stage"])
		stages = append(stages, entry.ContextMap()["stage"].(string))
	}
	return stages
}

func TestPluginRemoteRecoveryRefusalReportsLatestFailure(t *testing.T) {
	resource := &pluginsdk.ExecutorResourceDescriptor{
		ResourceHandle: "resource-recovery-diagnostics",
		StateJson:      `{"resource":"diagnostics"}`,
		Platform:       "linux-amd64",
		StateVersion:   1,
	}
	provider := testPluginExecutorLaunchProvider()

	t.Run("provider, attach, cleared proof, and a later owner", func(t *testing.T) {
		ctx := context.Background()
		loader := &pluginRecoveryDiagnosticsProfileLoader{
			profile: models.ExecutorProviderLaunchProfile{Provider: provider, ProfileID: "profile-plugin-recovery"},
			err:     fmt.Errorf("%w: installation deactivated", models.ErrExecutorProviderInstallationUnavailable),
		}
		operations := &pluginExecutorOperationsFake{}
		fixture := newPluginRecoveryDiagnosticsFixture(t, loader, operations, resource)
		entry := fixture.queue(t, fixture.record)
		require.Empty(t, fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID),
			"a pending owner without a failed attempt reports recovery in progress")

		fixture.manager.retryRemoteRecovery(ctx, entry)
		require.Equal(t, remoteRecoveryStageProviderUnavailable, entry.failedStage)
		require.Equal(t, "executor_plugin_unavailable", fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID))
		require.Equal(t, []string{remoteRecoveryStageProviderUnavailable}, fixture.warnStages(t))

		fixture.manager.retryRemoteRecovery(ctx, entry)
		require.Equal(t, []string{remoteRecoveryStageProviderUnavailable}, fixture.warnStages(t))

		// The provider returns but reports an unresolved state with no
		// attachable instance. The guard stays held and the reason advances.
		loader.err = nil
		operations.inspectResponses = []*pluginsdk.InspectExecutorEnvironmentResponse{{State: "unknown"}}
		operations.inspectIndex = 0
		fixture.manager.retryRemoteRecovery(ctx, entry)
		require.Equal(t, remoteRecoveryStageAttach, entry.failedStage)
		require.Equal(t, "remote_recovery_failed", fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID))
		require.Equal(t, []string{
			remoteRecoveryStageProviderUnavailable, remoteRecoveryStageAttach,
		}, fixture.warnStages(t))
		require.True(t, fixture.manager.HasPendingRemoteRecovery(
			fixture.record.SessionID, fixture.record.AgentExecutionID,
		))

		operations.attachErr = errors.New("provider attach is unavailable")
		operations.inspectResponses = []*pluginsdk.InspectExecutorEnvironmentResponse{{State: "running"}}
		operations.inspectIndex = 0
		fixture.manager.retryRemoteRecovery(ctx, entry)
		require.Equal(t, remoteRecoveryStageAttach, entry.failedStage)
		require.Equal(t, []string{
			remoteRecoveryStageProviderUnavailable, remoteRecoveryStageAttach,
		}, fixture.warnStages(t))

		require.True(t, fixture.manager.completeRemoteRecovery(entry))
		require.Empty(t, fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID))
		require.NoError(t, fixture.manager.recoveryGuard.CheckLaunchAllowed(fixture.record.SessionID))

		replacement := cloneRemoteRecoveryRecord(fixture.record)
		replacement.AgentExecutionID = "execution-plugin-recovery-replacement"
		fixture.store.record = replacement
		loader.err = fmt.Errorf("%w: installation still deactivated", models.ErrExecutorProviderInstallationUnavailable)
		replacementEntry := fixture.queue(t, replacement)
		fixture.manager.retryRemoteRecovery(ctx, replacementEntry)
		require.Equal(t, remoteRecoveryStageProviderUnavailable, replacementEntry.failedStage)
		require.Equal(t, []string{
			remoteRecoveryStageProviderUnavailable, remoteRecoveryStageAttach, remoteRecoveryStageProviderUnavailable,
		}, fixture.warnStages(t))
	})

	t.Run("failed authenticated proof reports its own stage", func(t *testing.T) {
		ctx := context.Background()
		loader := &pluginRecoveryDiagnosticsProfileLoader{
			profile: models.ExecutorProviderLaunchProfile{Provider: provider, ProfileID: "profile-plugin-recovery"},
		}
		operations := &pluginExecutorOperationsFake{
			attachResponse: &pluginsdk.AttachExecutorEnvironmentResponse{Resource: resource},
			inspectResponses: []*pluginsdk.InspectExecutorEnvironmentResponse{
				{State: "running"}, {State: "running"},
			},
		}
		fixture := newPluginRecoveryDiagnosticsFixture(t, loader, operations, resource)
		fixture.runtime.recoveredAgentctlInfoReader = func(
			context.Context, agentctl.ConnectionLeaseResolver, *logger.Logger, string, string,
		) (*agentctl.InstanceInfo, error) {
			return nil, errors.New("authenticated proof does not match the recorded owner")
		}
		entry := fixture.queue(t, fixture.record)

		fixture.manager.retryRemoteRecovery(ctx, entry)
		require.Equal(t, remoteRecoveryStageProofOrRegistration, entry.failedStage)
		require.Equal(t, "remote_recovery_failed", fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID))
		require.Equal(t, []string{remoteRecoveryStageProofOrRegistration}, fixture.warnStages(t))
	})

	t.Run("active provider validation failures stay on the attach stage", func(t *testing.T) {
		ctx := context.Background()
		loader := &pluginRecoveryDiagnosticsProfileLoader{
			profile: models.ExecutorProviderLaunchProfile{Provider: provider, ProfileID: "profile-plugin-recovery"},
			err:     errors.New("recorded environment ownership changed"),
		}
		operations := &pluginExecutorOperationsFake{}
		fixture := newPluginRecoveryDiagnosticsFixture(t, loader, operations, resource)
		entry := fixture.queue(t, fixture.record)

		fixture.manager.retryRemoteRecovery(ctx, entry)

		require.Equal(t, remoteRecoveryStageAttach, entry.failedStage)
		require.Equal(t, "remote_recovery_failed", fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID))
		require.Equal(t, []string{remoteRecoveryStageAttach}, fixture.warnStages(t))
	})

	t.Run("diagnostics stay scoped to plugin remote owners", func(t *testing.T) {
		loader := &pluginRecoveryDiagnosticsProfileLoader{
			profile: models.ExecutorProviderLaunchProfile{Provider: provider, ProfileID: "profile-plugin-recovery"},
		}
		fixture := newPluginRecoveryDiagnosticsFixture(t, loader, &pluginExecutorOperationsFake{}, resource)
		nonPlugin := &remoteRecoveryRetry{record: &models.ExecutorRunning{
			SessionID: "session-remote-docker", TaskID: "task-remote-docker",
			AgentExecutionID: "execution-remote-docker", Runtime: agentruntime.RuntimeRemoteDocker,
		}}

		fixture.manager.recordRemoteRecoveryFailure(nonPlugin, remoteRecoveryStageProviderUnavailable, nil)
		require.Empty(t, nonPlugin.failedStage)
		require.Empty(t, fixture.warnStages(t))

		nonPlugin.failedStage = remoteRecoveryStageProviderUnavailable
		fixture.manager.remoteRecoveryMu.Lock()
		fixture.manager.remoteRecoveryPending[nonPlugin.record.SessionID] = nonPlugin
		fixture.manager.remoteRecoveryMu.Unlock()
		t.Cleanup(func() {
			fixture.manager.remoteRecoveryMu.Lock()
			delete(fixture.manager.remoteRecoveryPending, nonPlugin.record.SessionID)
			fixture.manager.remoteRecoveryMu.Unlock()
		})
		require.Empty(t, fixture.manager.SessionRecoveryGuardReason(nonPlugin.record.SessionID))
	})

	t.Run("a superseded result does not mark the successor owner", func(t *testing.T) {
		loader := &pluginRecoveryDiagnosticsProfileLoader{
			profile: models.ExecutorProviderLaunchProfile{Provider: provider, ProfileID: "profile-plugin-recovery"},
			err:     fmt.Errorf("%w: installation deactivated", models.ErrExecutorProviderInstallationUnavailable),
		}
		fixture := newPluginRecoveryDiagnosticsFixture(t, loader, &pluginExecutorOperationsFake{}, resource)
		staleEntry := fixture.queue(t, fixture.record)
		successor := cloneRemoteRecoveryRecord(fixture.record)
		successor.AgentExecutionID = "execution-plugin-recovery-successor"
		fixture.store.record = successor
		successorEntry := fixture.queue(t, successor)

		fixture.manager.recordRemoteRecoveryFailure(staleEntry, remoteRecoveryStageProviderUnavailable, errors.New("stale"))

		require.Empty(t, successorEntry.failedStage)
		require.Empty(t, fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID))
		require.Empty(t, fixture.warnStages(t))
	})

	t.Run("execution policy denial reports admission before provider contact", func(t *testing.T) {
		ctx := context.Background()
		loader := &pluginRecoveryDiagnosticsProfileLoader{
			profile: models.ExecutorProviderLaunchProfile{Provider: provider, ProfileID: "profile-plugin-recovery"},
		}
		operations := &pluginExecutorOperationsFake{}
		fixture := newPluginRecoveryDiagnosticsFixture(t, loader, operations, resource)
		fixture.manager.SetExecutionPolicy(policy.New(nil, policy.Settings{
			Disabled: []string{string(models.ExecutorTypePluginRemote)},
		}))
		entry := fixture.queue(t, fixture.record)

		fixture.manager.retryRemoteRecovery(ctx, entry)

		require.Equal(t, remoteRecoveryStageRuntimeAdmission, entry.failedStage)
		require.Equal(t, "remote_recovery_failed", fixture.manager.SessionRecoveryGuardReason(fixture.record.SessionID))
		require.Equal(t, []string{remoteRecoveryStageRuntimeAdmission}, fixture.warnStages(t))
		require.Empty(t, operations.inspectRequests)
		require.Nil(t, operations.attachRequest)
	})
}
