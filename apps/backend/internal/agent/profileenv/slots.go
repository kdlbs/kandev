package profileenv

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// PrepareSlots assigns server-owned identity after validating explicit slot intent.
// Previous declarations belong to the same concrete profile. Ordinary entries
// retain the profile owner's existing validation and legacy compatibility rules.
func PrepareSlots(in, previous []models.ProfileEnvVar, removedSlotIDs ...string) ([]models.ProfileEnvVar, error) {
	if err := validateSlotDeclarations(in); err != nil {
		return nil, err
	}
	if err := validateOmittedSlots(in, previous, removedSlotIDs); err != nil {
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

func validateOmittedSlots(in, previous []models.ProfileEnvVar, removedSlotIDs []string) error {
	present := make(map[string]bool, len(in))
	for _, entry := range in {
		present[strings.TrimSpace(entry.Key)] = true
	}
	removed := make(map[string]bool, len(removedSlotIDs))
	for _, id := range removedSlotIDs {
		removed[id] = true
	}
	for _, entry := range previous {
		if entry.WorkspaceSecretSlotID != "" && !present[strings.TrimSpace(entry.Key)] && !removed[entry.WorkspaceSecretSlotID] {
			return fmt.Errorf("omitted workspace source requires explicit removal intent")
		}
	}
	return nil
}

// SlotSourcesChanged compares credential source fields only when slots are involved.
// Literal values keep their native full-profile replacement semantics.
func SlotSourcesChanged(expected, current, incoming []models.ProfileEnvVar) bool {
	if !hasSlot(expected) && !hasSlot(current) && !hasSlot(incoming) {
		return false
	}
	if len(expected) != len(current) {
		return true
	}
	for i, entry := range expected {
		other := current[i]
		if entry.Key != other.Key || entry.SecretID != other.SecretID || entry.WorkspaceSecretSlotID != other.WorkspaceSecretSlotID {
			return true
		}
	}
	return false
}

func hasSlot(entries []models.ProfileEnvVar) bool {
	for _, entry := range entries {
		if entry.WorkspaceSecretSlotID != "" {
			return true
		}
	}
	return false
}
