package profileenv

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/task/models"
)

// PrepareSlots assigns server-owned identity after validating explicit slot intent.
// Previous declarations belong to the same concrete profile. Ordinary entries
// retain the profile owner's existing validation and legacy compatibility rules.
func PrepareSlots(in, previous []models.ProfileEnvVar) ([]models.ProfileEnvVar, error) {
	if err := validateSlotDeclarations(in); err != nil {
		return nil, err
	}
	old := make(map[string]string, len(previous))
	for _, entry := range previous {
		old[entry.Key] = entry.WorkspaceSecretSlotID
	}
	out := append([]models.ProfileEnvVar(nil), in...)
	for i := range out {
		entry := &out[i]
		prior := old[strings.TrimSpace(entry.Key)]
		requested := entry.WorkspaceProvided != nil && *entry.WorkspaceProvided
		if entry.WorkspaceProvided == nil && prior != "" {
			return nil, fmt.Errorf("env_vars[%d]: existing workspace source requires explicit source intent", i)
		}
		if entry.WorkspaceSecretSlotID != "" && (entry.WorkspaceSecretSlotID != prior || !requested) {
			return nil, fmt.Errorf("env_vars[%d]: invalid workspace slot identity", i)
		}
		if requested {
			if entry.WorkspaceSecretSlotID == "" {
				entry.WorkspaceSecretSlotID = uuid.NewString()
			} else {
				entry.WorkspaceSecretSlotID = prior
			}
		} else {
			entry.WorkspaceSecretSlotID = ""
		}
		entry.WorkspaceProvided = nil
	}
	return out, nil
}

func validateSlotDeclarations(entries []models.ProfileEnvVar) error {
	counts := make(map[string]int, len(entries))
	for _, entry := range entries {
		counts[strings.TrimSpace(entry.Key)]++
	}
	for i, entry := range entries {
		if entry.WorkspaceSecretSlotID == "" && (entry.WorkspaceProvided == nil || !*entry.WorkspaceProvided) {
			continue
		}
		if counts[entry.Key] > 1 {
			return fmt.Errorf("env_vars[%d]: duplicate workspace slot key", i)
		}
		if entry.SecretID != "" {
			return fmt.Errorf("env_vars[%d]: workspace source cannot also set secret_id", i)
		}
		if err := Validate([]models.ProfileEnvVar{entry}); err != nil {
			return err
		}
	}
	return nil
}
