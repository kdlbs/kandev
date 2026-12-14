package lifecycle

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-ORG-SECRETS-002.1 AC-WORKSPACES-ORG-SECRETS-003.3
func TestOrgSecretKubernetesRecoveryRestoresAttributedEnvironment(t *testing.T) {
	for _, mode := range []string{"allowed", "actor unavailable", "workspace changed", "deleted", "executor auth", "executor auth antigravity", "executor auth profile unavailable", "executor auth dynamic", "executor auth dynamic missing candidate", "executor auth dynamic invalid candidate", "executor auth fixed unrelated candidate"} {
		t.Run(mode, func(t *testing.T) {
			fixture := newKubernetesRecoveryFixture(t, false)
			manager, service, id, actor := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
			identity, _ := authn.IdentityFromContext(actor)
			manager.profileResolver = &stubProfileResolver{profile: &AgentProfileInfo{AgentName: "codex-acp"}}
			session := &models.TaskSession{AgentProfileID: "recovery-profile", ID: fixture.row.SessionID, TaskID: fixture.row.TaskID, ExecutorActorUserID: identity.UserID}
			task := &models.Task{ID: fixture.row.TaskID, WorkspaceID: "workspace-1"}
			if mode == "actor unavailable" {
				session.ExecutorActorUserID = ""
			}
			if mode == "workspace changed" {
				task.WorkspaceID = "denied"
			}
			manager.SetExecutorProfileReader(&fakeExecutorProfileReader{task: task, session: session})
			manager.SetExecutorAdmission(func(ctx context.Context, sessionID, _, _ string) (context.Context, error) {
				require.Equal(t, session.ID, sessionID)
				if session.ExecutorActorUserID == "" {
					return ctx, secrets.ErrSecretActorRequired
				}
				identity.UserID = session.ExecutorActorUserID
				return authn.WithIdentity(ctx, identity), nil
			})
			manager.executorRegistry = NewExecutorRegistry(newTestLogger())
			manager.executorRegistry.Register(fixture.executor)
			manager.SetSecretStore(manager.secretStore)
			fixture.row.Metadata["env_secret_id_OPENAI_API_KEY"] = id
			fixture.row.Metadata["automation_run_id"] = "recovery-org-run"
			if mode == "deleted" {
				require.NoError(t, service.Delete(actor, id, true))
			}
			if strings.HasPrefix(mode, "executor auth") {
				fixture.row.Metadata[MetadataKeyAgentAuthMode] = string(authmode.Executor)
			}
			if mode == "executor auth profile unavailable" {
				session.AgentProfileID = ""
			}
			configureOrgRecoveryRoutingProfile(manager, session, mode)
			if mode == "executor auth antigravity" || strings.HasPrefix(mode, "executor auth dynamic") {
				if mode == "executor auth antigravity" {
					session.AgentProfileID = "antigravity-profile"
					manager.profileResolver = &stubProfileResolver{profile: &AgentProfileInfo{AgentName: "antigravity-acp"}}
				}
				delete(fixture.row.Metadata, "env_secret_id_OPENAI_API_KEY")
				fixture.row.Metadata["env_secret_id_GOOGLE_CLOUD_ACCESS_TOKEN"] = id
				fixture.row.Metadata["env_secret_id_GOOGLE_CLOUD_PROJECT"] = id
				fixture.row.Metadata["env_secret_id_UNRELATED_TOKEN"] = id
			}
			fixture.resources.mu.Lock()
			fixture.resources.pod.Status.ContainerStatuses[0].RestartCount = 1
			fixture.resources.mu.Unlock()
			fixture.servers.setMissingInstance(true)
			fixture.servers.reset()
			instances, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
			require.Empty(t, instances)
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(actor, fixture.row.TaskID)
			require.NoError(t, err)
			switch mode {
			case "allowed":
				require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes[fixture.row.SessionID])
				requireKubernetesRemoteFileContains(t, fixture.recoveryExecs, kubernetesAuthEnvPath, "OPENAI_API_KEY='synthetic-org-token'")
				require.Len(t, uses, 1)
				require.Equal(t, fixture.row.SessionID, uses[0].SessionID)
				require.Equal(t, "workspace-1", uses[0].WorkspaceID)
				require.Equal(t, "admin", uses[0].ActorUserID)
				require.Equal(t, "recovery-org-run", uses[0].AutomationRunID)
				require.Equal(t, "OPENAI_API_KEY", uses[0].EnvKey)
			case "executor auth antigravity", "executor auth dynamic":
				require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes[fixture.row.SessionID])
				require.Len(t, uses, 1)
				require.Equal(t, "UNRELATED_TOKEN", uses[0].EnvKey)
				requireKubernetesRemoteFileContains(t, fixture.recoveryExecs, kubernetesAuthEnvPath, "UNRELATED_TOKEN='synthetic-org-token'")
				require.False(t, hasKubernetesRemoteFile(fixture.recoveryExecs, kubernetesAuthEnvPath, "GOOGLE_CLOUD_ACCESS_TOKEN="))
				require.False(t, hasKubernetesRemoteFile(fixture.recoveryExecs, kubernetesAuthEnvPath, "GOOGLE_CLOUD_PROJECT="))
			case "executor auth", "executor auth fixed unrelated candidate":
				require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes[fixture.row.SessionID])
				require.Empty(t, uses)
				require.False(t, hasKubernetesRemoteFile(fixture.recoveryExecs, kubernetesAuthEnvPath, "synthetic-org-token"), "filtered provider key must not be restored or recorded")
			default:
				require.Equal(t, RecoveryOutcomeUnknown, outcomes[fixture.row.SessionID])
				requireKubernetesRecoveryDidNotRestoreAuthVolume(t, fixture.recoveryExecs)
				require.Empty(t, uses)
				require.Zero(t, fixture.servers.handshakeCalls())
				cleanup := *fixture.created
				cleanup.Metadata = cloneKubernetesMetadata(fixture.row.Metadata)
				require.NoError(t, fixture.executor.StopInstance(context.Background(), &cleanup, true), "credential recovery denial must not block independent cleanup")
				fixture.resources.mu.Lock()
				deleted := len(fixture.resources.deletedPods)
				fixture.resources.mu.Unlock()
				require.Positive(t, deleted)
			}
		})
	}
}

type recoveryPersonalBindingReader struct {
	bindings []AutomationCredentialBinding
}

func (r *recoveryPersonalBindingReader) ResolveAutomationCredentialBindings(context.Context, string, string, string) ([]AutomationCredentialBinding, error) {
	return r.bindings, nil
}
func (r *recoveryPersonalBindingReader) ResolveAutomationPersonalCredentialBindings(context.Context, string, string, string) ([]AutomationCredentialBinding, error) {
	return r.bindings, nil
}

// @covers AC-WORKSPACES-ORG-SECRETS-004.3 AC-WORKSPACES-ORG-SECRETS-003.3
func TestOrgSecretKubernetesRecoveryUsesEffectivePersonalOverride(t *testing.T) {
	for _, scenario := range []string{"override", "source changed", "no override"} {
		t.Run(scenario, func(t *testing.T) {
			fixture := newKubernetesRecoveryFixture(t, false)
			manager, service, id, admin := orgRuntimeFixture(t, secrets.AccessPolicyAdminsOnly)
			identity, _ := authn.IdentityFromContext(admin)
			identity.UserID, identity.Role = "member", authn.RoleMember
			member := authn.WithIdentity(context.Background(), identity)
			personal, err := service.Create(member, &secrets.CreateSecretRequest{Name: "personal-recovery", Value: "synthetic-effective-personal"})
			require.NoError(t, err)
			profile := &models.ExecutorProfile{ID: getMetadataString(fixture.row.Metadata, MetadataKeyExecutorProfileID), EnvVars: []models.ProfileEnvVar{{Key: "OPENAI_API_KEY", SecretID: id}}}
			reader := &fakeExecutorProfileReader{task: &models.Task{ID: fixture.row.TaskID, WorkspaceID: "workspace-1", Metadata: map[string]interface{}{"automation_id": "automation", models.MetaKeyAutomationRunID: "run"}}, session: &models.TaskSession{ID: fixture.row.SessionID, TaskID: fixture.row.TaskID, ExecutorActorUserID: identity.UserID, ExecutorProfileID: profile.ID}, profiles: map[string]*models.ExecutorProfile{profile.ID: profile}}
			manager.SetExecutorProfileReader(reader)
			manager.SetExecutorAdmission(func(ctx context.Context, _, _, _ string) (context.Context, error) {
				return authn.WithIdentity(ctx, identity), nil
			})
			choices := &recoveryPersonalBindingReader{bindings: []AutomationCredentialBinding{{Kind: "personal", ProfileID: profile.ID, Key: "OPENAI_API_KEY", SecretID: personal.ID, SourceSecretID: id, State: "selected"}}}
			if scenario == "no override" {
				choices.bindings = nil
			}
			manager.SetAutomationCredentialBindingReader(choices)
			request := &LaunchRequest{TaskID: fixture.row.TaskID, SessionID: fixture.row.SessionID, WorkspaceID: "workspace-1", EnvironmentResolutionRequired: true, EnvironmentDefinitions: []runtimeenv.Definition{{Key: "OPENAI_API_KEY", SecretID: id, Origin: runtimeenv.OriginExecutorProfile}}, Metadata: map[string]interface{}{"automation_id": "automation", "automation_run_id": "run", "executor_profile_id": profile.ID, "env_secret_id_OPENAI_API_KEY": id}}
			env, err := manager.buildEnvForExecution(member, "effective-execution", request, &testAgent{id: "test-agent", enabled: true}, nil)
			if scenario == "no override" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, "synthetic-effective-personal", env["OPENAI_API_KEY"])
			}
			for key, value := range request.Metadata {
				fixture.row.Metadata[key] = value
			}
			fixture.row.Metadata = FilterPersistentMetadata(fixture.row.Metadata)
			require.NotContains(t, fixture.row.Metadata, models.MetaKeyAutomationRunID)
			if scenario == "source changed" {
				policy := secrets.AccessPolicyOrg
				_, err = service.UpdateOrgSecret(admin, id, &secrets.UpdateSecretRequest{AccessPolicy: &policy})
				require.NoError(t, err)
				changed, createErr := service.Create(admin, &secrets.CreateSecretRequest{Name: "changed-default", Value: "synthetic-changed-default", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: policy})
				require.NoError(t, createErr)
				profile.EnvVars[0].SecretID = changed.ID
			}
			manager.executorRegistry = NewExecutorRegistry(newTestLogger())
			manager.executorRegistry.Register(fixture.executor)
			manager.SetSecretStore(manager.secretStore)
			fixture.resources.mu.Lock()
			fixture.resources.pod.Status.ContainerStatuses[0].RestartCount = 1
			fixture.resources.mu.Unlock()
			fixture.servers.setMissingInstance(true)
			fixture.servers.reset()
			instances, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
			require.Empty(t, instances)
			if scenario == "override" {
				require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes[fixture.row.SessionID])
				requireKubernetesRemoteFileContains(t, fixture.recoveryExecs, kubernetesAuthEnvPath, "OPENAI_API_KEY='synthetic-effective-personal'")
			} else {
				require.Equal(t, RecoveryOutcomeUnknown, outcomes[fixture.row.SessionID])
				requireKubernetesRecoveryDidNotRestoreAuthVolume(t, fixture.recoveryExecs)
			}
			require.False(t, hasKubernetesRemoteFile(fixture.recoveryExecs, kubernetesAuthEnvPath, "synthetic-org-token"))
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(admin, fixture.row.TaskID)
			require.NoError(t, err)
			require.Empty(t, uses, "an overridden or denied org default must never be released")
		})
	}
}

func configureOrgRecoveryRoutingProfile(manager *Manager, session *models.TaskSession, mode string) {
	dynamic := strings.HasPrefix(mode, "executor auth dynamic")
	if !dynamic && mode != "executor auth fixed unrelated candidate" {
		return
	}
	if dynamic {
		session.AgentProfileID = "dynamic-profile"
	}
	switch mode {
	case "executor auth dynamic":
		session.ExecutionProfileID = "concrete-profile"
	case "executor auth dynamic invalid candidate":
		session.ExecutionProfileID = "missing"
	case "executor auth fixed unrelated candidate":
		session.ExecutionProfileID = "unrelated-candidate"
	}
	manager.profileResolver = NewStoreProfileResolver(&MockRepository{
		GetAgentProfileFn: func(_ context.Context, id string) (*settingsmodels.AgentProfile, error) {
			if id == "recovery-profile" {
				return &settingsmodels.AgentProfile{ID: id, AgentID: "codex-acp"}, nil
			}
			if id == "dynamic-profile" {
				return &settingsmodels.AgentProfile{ID: id, AgentID: agents.DynamicAgentID}, nil
			}
			if id == "concrete-profile" {
				return &settingsmodels.AgentProfile{ID: id, AgentID: "antigravity-acp"}, nil
			}
			return nil, secrets.ErrNotFound
		},
		GetAgentFn: func(_ context.Context, id string) (*settingsmodels.Agent, error) {
			return &settingsmodels.Agent{ID: id, Name: id}, nil
		},
	}, manager.registry)
}
