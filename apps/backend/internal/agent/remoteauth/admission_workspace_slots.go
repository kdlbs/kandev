package remoteauth

import (
	"context"
	"errors"

	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
)

type workspaceSlotAdmissionContextKey struct{}
type workspaceSlotAdmissionValidation struct {
	validate    func(context.Context, string, string) error
	workspaceID string
}

func validateWorkspaceSlotAdmission(ctx context.Context, slotID string) error {
	validation, _ := ctx.Value(workspaceSlotAdmissionContextKey{}).(workspaceSlotAdmissionValidation)
	if validation.validate == nil || validation.workspaceID == "" {
		return errors.New("workspace profile credential is unavailable")
	}
	return validation.validate(ctx, slotID, validation.workspaceID)
}

func executorModeSlotDefinitions(definitions []runtimeenv.Definition, input AdmissionInput) []runtimeenv.Definition {
	providerKeys := admissionProviderKeys(input.ProviderEnvKeys, input.ProviderEnvKeyPrefixes, definitions)
	filtered := make([]runtimeenv.Definition, 0, len(definitions))
	for _, definition := range definitions {
		if _, provider := providerKeys[definition.Key]; provider && definition.WorkspaceSecretSlotID != "" {
			continue
		}
		filtered = append(filtered, definition)
	}
	return filtered
}

func needsCredentialStore(definitions []runtimeenv.Definition, configuredSecrets map[string]string) bool {
	for _, definition := range definitions {
		if definition.SecretID != "" {
			return true
		}
	}
	for _, secretID := range configuredSecrets {
		if secretID != "" {
			return true
		}
	}
	return false
}
