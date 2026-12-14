package remoteauth

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-ORG-SECRETS-002.3
func TestOrgSecretAdmissionUsesValidationProof(t *testing.T) {
	for _, selected := range []bool{false, true} {
		t.Run(map[bool]string{false: "profile", true: "selected method"}[selected], func(t *testing.T) {
			store := &countingSecretStore{SecretStore: newAdmissionSecretStore(t)}
			input := claudeInput(apiKeyProfileEnv("org-secret:credential"), nil, store)
			if selected {
				input.ProfileEnvVars = nil
				input.ExecutorConfig = map[string]string{"remote_auth_secrets": `{"agent:claude-acp:env:ANTHROPIC_API_KEY":"org-secret:credential"}`}
			}
			input.WorkspaceID = "workspace-1"
			denied := true
			calls := 0
			input.ValidateOrgSecret = func(_ context.Context, id, workspaceID string) (bool, error) {
				require.Equal(t, "org-secret:credential", id)
				require.Equal(t, "workspace-1", workspaceID)
				calls++
				if denied {
					return true, secrets.ErrOrgSecretNotPermitted
				}
				return true, nil
			}
			require.ErrorIs(t, ValidateCredentialAdmission(admissionTestActor(), input), ErrAdmissionRefused)
			denied = false
			require.NoError(t, ValidateCredentialAdmission(admissionTestActor(), input))
			require.Equal(t, 2, calls)
			require.Zero(t, store.revealCalls)
		})
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.3
func TestOrgSecretAdmissionAcceptsIndexedGitProof(t *testing.T) {
	for _, field := range []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0"} {
		t.Run(field, func(t *testing.T) {
			store := &countingSecretStore{SecretStore: newAdmissionSecretStore(t)}
			values := []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", Value: admissionTestSecretValue}, {Key: "GIT_CONFIG_COUNT", Value: "1"}, {Key: "GIT_CONFIG_KEY_0", Value: "http.version"}, {Key: "GIT_CONFIG_VALUE_0", Value: "HTTP/1.1"}}
			for i := range values {
				if values[i].Key == field {
					values[i].Value = ""
					values[i].SecretID = "org-secret:git"
				}
			}
			input := claudeInput(values, nil, store)
			denied := false
			input.ValidateOrgSecret = func(context.Context, string, string) (bool, error) {
				if denied {
					return true, secrets.ErrOrgSecretNotPermitted
				}
				return true, nil
			}
			require.NoError(t, ValidateCredentialAdmission(admissionTestActor(), input))
			denied = true
			require.ErrorIs(t, ValidateCredentialAdmission(admissionTestActor(), input), ErrAdmissionRefused)
			require.Zero(t, store.revealCalls)
		})
	}
}

func TestRemoteAuthAdmissionRejectsKnownInvalidGitSecret(t *testing.T) {
	store := newAdmissionSecretStore(t)
	ctx := admissionTestActor()
	id := createAdmissionSecret(t, store, ctx, secrets.ScopeGlobal, "invalid-count")
	input := claudeInput([]models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", SecretID: "org-secret:provider"}, {Key: "GIT_CONFIG_COUNT", SecretID: id}, {Key: "GIT_CONFIG_KEY_0", Value: "http.version"}, {Key: "GIT_CONFIG_VALUE_0", Value: "HTTP/1.1"}}, nil, store)
	orgChecks := 0
	input.ValidateOrgSecret = func(context.Context, string, string) (bool, error) { orgChecks++; return true, nil }
	require.ErrorIs(t, ValidateCredentialAdmission(ctx, input), ErrAdmissionRefused)
	require.Equal(t, 1, orgChecks)
	valid := "1"
	require.NoError(t, store.Update(ctx, id, &secrets.UpdateSecretRequest{Value: &valid}))
	require.NoError(t, ValidateCredentialAdmission(ctx, input))
}
