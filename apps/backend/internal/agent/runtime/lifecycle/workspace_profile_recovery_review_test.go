package lifecycle

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceSlotAuthReconstructionUsesCurrentSourceAndInventory(t *testing.T) {
	for _, source := range []string{"rebound", "literal", "direct", "removed", "unbound", "deleted required", "deleted legacy"} {
		t.Run(source, func(t *testing.T) {
			manager, service, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			replacement, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "new-value", Value: "synthetic-new-value", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
			require.NoError(t, err)
			decoy, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "legacy-decoy", Value: "synthetic-legacy-decoy", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
			require.NoError(t, err)
			profile := &models.ExecutorProfile{ID: "profile", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "slot"}}}
			if source == "deleted legacy" {
				profile.EnvVars = nil
			}
			reader := &fakeExecutorProfileReader{task: &models.Task{ID: "task-1", WorkspaceID: "search"}, session: &models.TaskSession{ID: "session-1", TaskID: "task-1", ExecutorProfileID: profile.ID}, profiles: map[string]*models.ExecutorProfile{profile.ID: profile}}
			manager.SetExecutorProfileReader(reader)
			currentID := id
			manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) { return currentID, nil })
			prepared := &LaunchRequest{ExecutorType: string(models.ExecutorTypeKubernetes), WorkspaceID: "search", TaskID: "task-1", SessionID: "session-1", EnvironmentResolutionRequired: true, EnvironmentDefinitions: executorProfileEnvironmentDefinitionsFromProfile(profile)}
			env, err := manager.buildEnvForExecution(ctx, "instance-1", prepared, &testAgent{id: "test", enabled: true}, nil)
			require.NoError(t, err)
			fixture := newKubernetesRecoveryFixture(t, false, func(request *ExecutorCreateRequest) {
				request.Env = env
				request.Metadata[metadataWorkspaceSlotKeys] = prepared.Metadata[metadataWorkspaceSlotKeys]
			})
			require.Equal(t, prepared.Metadata[metadataWorkspaceSlotKeys], fixture.created.Metadata[metadataWorkspaceSlotKeys], "native creation must publish required-key inventory")
			require.Equal(t, prepared.Metadata[metadataWorkspaceSlotKeys], FilterPersistentMetadata(fixture.row.Metadata)[metadataWorkspaceSlotKeys])
			fixture.row.Metadata["env_secret_id_TEAM_TOKEN"] = decoy.ID
			identity, _ := authn.IdentityFromContext(ctx)
			manager.SetExecutorAdmission(func(ctx context.Context, _, _, _ string) (context.Context, error) {
				return authn.WithIdentity(ctx, identity), nil
			})
			fixture.executor.restoreWorkspaceSlots = manager.restoreKubernetesWorkspaceSlots
			fixture.executor.resolveRecoverySecret = manager.resolveKubernetesRecoverySecret
			fixture.executor.secretStore = manager.secretStore
			currentID = replacement.ID
			expected := "synthetic-new-value"
			switch source {
			case "literal":
				profile.EnvVars = []models.ProfileEnvVar{{Key: "TEAM_TOKEN", Value: "synthetic-literal"}}
				expected = "synthetic-literal"
			case "direct":
				profile.EnvVars = []models.ProfileEnvVar{{Key: "TEAM_TOKEN", SecretID: replacement.ID}}
			case "removed":
				profile.EnvVars = nil
				expected = ""
			case "unbound":
				currentID = ""
			case "deleted required", "deleted legacy":
				delete(reader.profiles, profile.ID)
				expected = "synthetic-legacy-decoy"
			}
			fixture.resources.mu.Lock()
			fixture.resources.pod.Status.ContainerStatuses[0].RestartCount = 1
			fixture.resources.mu.Unlock()
			fixture.servers.setMissingInstance(true)
			_, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
			if source == "unbound" || source == "deleted required" {
				require.Equal(t, RecoveryOutcomeUnknown, outcomes[fixture.row.SessionID])
				requireKubernetesRecoveryDidNotRestoreAuthVolume(t, fixture.recoveryExecs)
				return
			}
			require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes[fixture.row.SessionID])
			fixture.recoveryExecs.mu.Lock()
			defer fixture.recoveryExecs.mu.Unlock()
			var written string
			for _, entry := range fixture.recoveryExecs.requests {
				if len(entry.stdin) > 0 && strings.Contains(strings.Join(entry.request.Command, " "), kubernetesAuthEnvPath) {
					written = string(entry.stdin)
				}
			}
			require.NotEmpty(t, written)
			if expected == "" {
				require.NotContains(t, written, "TEAM_TOKEN=")
			} else {
				require.Contains(t, written, "TEAM_TOKEN='"+expected+"'")
			}
			if source != "deleted legacy" {
				require.NotContains(t, written, "synthetic-legacy-decoy")
			}
		})
	}
}

type unavailableWorkspaceSlotCheckpoint struct {
	ExecutorRunningWriter
	executorRunningReader
}

func (unavailableWorkspaceSlotCheckpoint) SetExecutorRunningWorkspaceSlotKeysIfCurrent(context.Context, string, string, time.Time, []string) (time.Time, error) {
	return time.Time{}, errors.New("injected checkpoint failure")
}

func TestWorkspaceSlotRecoveryPersistsNewRequiredInputBeforeAuthWrite(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "persist before release", true: "failed checkpoint"}[fail], func(t *testing.T) {
			fixture := newKubernetesRecoveryFixture(t, false)
			manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			profile := &models.ExecutorProfile{ID: "profile", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "new-slot"}}}
			reader := &fakeExecutorProfileReader{task: &models.Task{ID: fixture.row.TaskID, WorkspaceID: "search"}, session: &models.TaskSession{ID: fixture.row.SessionID, TaskID: fixture.row.TaskID, ExecutorProfileID: profile.ID}, profiles: map[string]*models.ExecutorProfile{profile.ID: profile}}
			manager.SetExecutorProfileReader(reader)
			identity, _ := authn.IdentityFromContext(ctx)
			manager.SetExecutorAdmission(func(ctx context.Context, _, _, _ string) (context.Context, error) {
				return authn.WithIdentity(ctx, identity), nil
			})
			manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) { return id, nil })
			repo := newSettingsSourceRecoveryRepository(t, fixture.row.TaskID, fixture.row.SessionID)
			fixture.row.Metadata["unrelated"] = "preserved"
			require.NoError(t, repo.UpsertExecutorRunning(ctx, fixture.row))
			var err error
			fixture.row, err = repo.GetExecutorRunningBySessionID(ctx, fixture.row.SessionID)
			require.NoError(t, err)
			fixture.row.TransientAuthToken = fixture.created.AuthToken
			fixture.row.TransientBootstrapNonce = fixture.created.BootstrapNonce
			manager.runningWriter = repo
			if fail {
				manager.runningWriter = unavailableWorkspaceSlotCheckpoint{ExecutorRunningWriter: repo, executorRunningReader: repo}
			}
			fixture.executor.restoreWorkspaceSlots = func(ctx context.Context, req *ExecutorCreateRequest) (map[string]bool, error) {
				keys, err := manager.restoreKubernetesWorkspaceSlots(ctx, req)
				if !fail && reader.profiles[profile.ID] != nil {
					require.NoError(t, err)
				}
				return keys, err
			}
			fixture.resources.mu.Lock()
			fixture.resources.pod.Status.ContainerStatuses[0].RestartCount = 1
			fixture.resources.mu.Unlock()
			fixture.servers.setMissingInstance(true)
			_, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
			if fail {
				require.Equal(t, RecoveryOutcomeUnknown, outcomes[fixture.row.SessionID])
				requireKubernetesRecoveryDidNotRestoreAuthVolume(t, fixture.recoveryExecs)
				return
			}
			require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes[fixture.row.SessionID])
			requireKubernetesRemoteFileContains(t, fixture.recoveryExecs, kubernetesAuthEnvPath, "TEAM_TOKEN='synthetic-org-token'")
			saved, err := repo.GetExecutorRunningBySessionID(ctx, fixture.row.SessionID)
			require.NoError(t, err)
			saved.TransientAuthToken = fixture.created.AuthToken
			saved.TransientBootstrapNonce = fixture.created.BootstrapNonce
			require.Equal(t, `["TEAM_TOKEN"]`, saved.Metadata[metadataWorkspaceSlotKeys])
			require.Equal(t, "preserved", saved.Metadata["unrelated"])
			require.True(t, saved.UpdatedAt.Equal(fixture.row.UpdatedAt))
			delete(reader.profiles, profile.ID)
			resetKubernetesExecs(fixture.recoveryExecs)
			_, outcomes = recoverKubernetesCandidates(t, fixture.executor, context.Background(), saved)
			require.Equal(t, RecoveryOutcomeUnknown, outcomes[fixture.row.SessionID])
			requireKubernetesRecoveryDidNotRestoreAuthVolume(t, fixture.recoveryExecs)
		})
	}
}

func TestWorkspaceSlotAuthRebuildResolvesOnlySessionPodInputs(t *testing.T) {
	for _, taskOwned := range []bool{true, false} {
		t.Run(map[bool]string{true: "task control only", false: "session credential recipient"}[taskOwned], func(t *testing.T) {
			fixture := newKubernetesRecoveryFixture(t, false)
			manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			profile := &models.ExecutorProfile{ID: "profile", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "required"}}}
			manager.SetExecutorProfileReader(&fakeExecutorProfileReader{task: &models.Task{ID: fixture.row.TaskID, WorkspaceID: "search"}, session: &models.TaskSession{ID: fixture.row.SessionID, TaskID: fixture.row.TaskID, ExecutorProfileID: profile.ID}, profiles: map[string]*models.ExecutorProfile{profile.ID: profile}})
			identity, _ := authn.IdentityFromContext(ctx)
			manager.SetExecutorAdmission(func(ctx context.Context, _, _, _ string) (context.Context, error) {
				return authn.WithIdentity(ctx, identity), nil
			})
			lookups := 0
			manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) { lookups++; return id, nil })
			fixture.executor.restoreWorkspaceSlots = manager.restoreKubernetesWorkspaceSlots
			fixture.row.Metadata[metadataKubernetesTaskOwned] = taskOwned
			fixture.row.Metadata[metadataWorkspaceSlotKeys] = `["TEAM_TOKEN"]`
			req, ok := kubernetesRecoveryRequest(fixture.row)
			require.True(t, ok)
			config, err := kubernetesExecutorConfigFromMetadata(req.Metadata)
			require.NoError(t, err)
			runtime, err := fixture.executor.clientFactory(config)
			require.NoError(t, err)
			fixture.resources.mu.Lock()
			pod := fixture.resources.pod.DeepCopy()
			fixture.resources.mu.Unlock()
			require.NoError(t, fixture.executor.restoreKubernetesAuthVolume(ctx, runtime, req, pod, "kandev-agent"))
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, fixture.row.TaskID)
			require.NoError(t, err)
			if taskOwned {
				require.Zero(t, lookups)
				require.Empty(t, uses)
			} else {
				require.Positive(t, lookups)
				require.Len(t, uses, 1)
				require.Equal(t, id, uses[0].SecretID)
			}
			fixture.recoveryExecs.mu.Lock()
			defer fixture.recoveryExecs.mu.Unlock()
			var written string
			for _, entry := range fixture.recoveryExecs.requests {
				if len(entry.stdin) > 0 && strings.Contains(strings.Join(entry.request.Command, " "), kubernetesAuthEnvPath) {
					written = string(entry.stdin)
				}
			}
			require.Contains(t, written, "AGENTCTL_BOOTSTRAP_NONCE=")
			if taskOwned {
				require.NotContains(t, written, "TEAM_TOKEN")
			} else {
				require.Contains(t, written, "TEAM_TOKEN='synthetic-org-token'")
			}
		})
	}
}
