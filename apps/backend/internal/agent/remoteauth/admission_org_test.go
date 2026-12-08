package remoteauth

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/secrets"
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
