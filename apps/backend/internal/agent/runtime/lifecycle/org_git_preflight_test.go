package lifecycle

import (
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	"testing"
)

// @covers AC-WORKSPACES-ORG-SECRETS-003.1 AC-WORKSPACES-ORG-SECRETS-004.1
func TestOrgSecretGitAutomationPreflightAndRuntime(t *testing.T) {
	for _, field := range []string{"count", "key", "both"} {
		t.Run(field, func(t *testing.T) {
			manager, service, countID, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
			count := "1"
			_, err := service.Update(ctx, countID, &secrets.UpdateSecretRequest{Value: &count})
			require.NoError(t, err)
			key, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "GIT_KEY", Value: "http.version", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"workspace-1"}})
			require.NoError(t, err)
			values := []models.ProfileEnvVar{{Key: "GIT_CONFIG_COUNT", Value: "1"}, {Key: "GIT_CONFIG_KEY_0", Value: "http.version"}, {Key: "GIT_CONFIG_VALUE_0", Value: "HTTP/1.1"}}
			if field != "key" {
				values[0].Value = ""
				values[0].SecretID = countID
			}
			if field != "count" {
				values[1].Value = ""
				values[1].SecretID = key.ID
			}
			profile := &AgentProfileInfo{EnvVars: values}
			manager.profileResolver = automationCredentialProfileResolver{info: profile}
			req := AutomationCredentialRequest{AgentProfileID: "profile", WorkspaceID: "workspace-1", TaskID: "task-git", SessionID: "session-git"}
			require.NoError(t, manager.ValidateAutomationCredentialEnvironment(ctx, req))
			req.WorkspaceID = "denied"
			require.Error(t, manager.ValidateAutomationCredentialEnvironment(ctx, req))
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task-git")
			require.NoError(t, err)
			require.Empty(t, uses)
			launch := &LaunchRequest{EnvironmentResolutionRequired: true, WorkspaceID: "workspace-1", TaskID: "task-git", SessionID: "session-git"}
			env, err := manager.buildEnvForExecution(ctx, "git-runtime", launch, &testAgent{id: "test-agent", enabled: true}, profile)
			require.NoError(t, err)
			require.Equal(t, "1", env["GIT_CONFIG_COUNT"])
			require.Equal(t, "http.version", env["GIT_CONFIG_KEY_0"])
			if field == "count" {
				invalid := "invalid-count"
				_, err = service.Update(ctx, countID, &secrets.UpdateSecretRequest{Value: &invalid})
				require.NoError(t, err)
				_, err = manager.buildEnvForExecution(ctx, "git-invalid", launch, &testAgent{id: "test-agent", enabled: true}, profile)
				require.Error(t, err, "runtime must still parse the actual deferred value")
				personal, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "INVALID_PERSONAL_GIT_COUNT", Value: invalid})
				require.NoError(t, err)
				profile.EnvVars[0].SecretID = personal.ID
				req.WorkspaceID = "workspace-1"
				require.Error(t, manager.ValidateAutomationCredentialEnvironment(ctx, req), "known personal values retain preflight parsing")
			}
		})
	}
}
