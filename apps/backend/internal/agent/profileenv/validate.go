// Package profileenv validates the shape of agent and executor profile
// environment declarations shared by settings writes and runtime admission.
package profileenv

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	// MaxEntries caps one profile's environment declaration list.
	MaxEntries = 100
	// MaxKeyLen caps an environment key's length.
	MaxKeyLen = 256
	// MaxValueLen caps a literal environment value's length.
	MaxValueLen = 8 * 1024
	// ReservedKey is the task-description placeholder owned by the runtime.
	ReservedKey = "TASK_DESCRIPTION"
	// ReservedPrefix identifies runtime-owned environment names.
	ReservedPrefix = "KANDEV_"
	// CopilotAppGrantKey is the one profile-controlled controller input in the
	// reserved namespace. Lifecycle strips it before generic environment use.
	CopilotAppGrantKey = "KANDEV_COPILOT_APP_GRANT"
)

var posixEnvIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate checks key shape, duplicates, reserved names, and value/secret
// exclusivity. It never resolves or reveals a secret.
func Validate(entries []models.ProfileEnvVar) error {
	if len(entries) > MaxEntries {
		return fmt.Errorf("at most %d entries allowed", MaxEntries)
	}
	seen := make(map[string]int, len(entries))
	const selectorSeenKey = "\x00copilot-app-grant-selector"
	for i, entry := range entries {
		key := strings.TrimSpace(entry.Key)
		if key != entry.Key {
			return fmt.Errorf("env_vars[%d].key must be a POSIX environment identifier", i)
		}
		if strings.EqualFold(key, CopilotAppGrantKey) {
			if first, exists := seen[selectorSeenKey]; exists {
				return fmt.Errorf("env_vars[%d].key duplicates env_vars[%d].key", i, first)
			}
			seen[selectorSeenKey] = i
		}
		if err := validateKey(key, i, seen); err != nil {
			return err
		}
		seen[key] = i
		if err := validateValue(entry, i); err != nil {
			return err
		}
	}
	return nil
}

func validateKey(key string, i int, seen map[string]int) error {
	if key == "" {
		return fmt.Errorf("env_vars[%d].key is required", i)
	}
	if len(key) > MaxKeyLen {
		return fmt.Errorf("env_vars[%d].key exceeds %d characters", i, MaxKeyLen)
	}
	if !posixEnvIdentifier.MatchString(key) {
		return fmt.Errorf("env_vars[%d].key must be a POSIX environment identifier", i)
	}
	upperKey := strings.ToUpper(key)
	if (strings.HasPrefix(upperKey, ReservedPrefix) && !strings.EqualFold(key, CopilotAppGrantKey)) ||
		strings.EqualFold(key, ReservedKey) {
		return fmt.Errorf("env_vars[%d].key %q is reserved", i, key)
	}
	if first, exists := seen[key]; exists {
		return fmt.Errorf("env_vars[%d].key duplicates env_vars[%d].key", i, first)
	}
	return nil
}

func validateValue(entry models.ProfileEnvVar, i int) error {
	secretID := strings.TrimSpace(entry.SecretID)
	workspace := entry.WorkspaceSecretSlotID != "" || (entry.WorkspaceProvided != nil && *entry.WorkspaceProvided)
	if workspace {
		if entry.Value != "" || secretID != "" {
			return fmt.Errorf("env_vars[%d]: workspace source cannot also set value or secret_id", i)
		}
		if strings.EqualFold(entry.Key, CopilotAppGrantKey) || strings.EqualFold(entry.Key, "SPRITES_API_TOKEN") {
			return fmt.Errorf("env_vars[%d]: workspace source is not supported for this input", i)
		}
		if entry.WorkspaceSecretSlotID != strings.TrimSpace(entry.WorkspaceSecretSlotID) {
			return fmt.Errorf("env_vars[%d]: invalid workspace slot identity", i)
		}
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(entry.Key), CopilotAppGrantKey) {
		if secretID != "" {
			return fmt.Errorf("env_vars[%d]: %s must be a literal grant reference", i, CopilotAppGrantKey)
		}
		if strings.TrimSpace(entry.Value) == "" {
			return fmt.Errorf("env_vars[%d]: %s must be a non-blank grant reference", i, CopilotAppGrantKey)
		}
	}
	if secretID == "" && entry.Value == "" {
		return fmt.Errorf("env_vars[%d]: must set either value or secret_id", i)
	}
	if secretID != "" && entry.Value != "" {
		return fmt.Errorf("env_vars[%d]: set value or secret_id, not both", i)
	}
	if entry.SecretID != "" && entry.SecretID != secretID {
		return fmt.Errorf("env_vars[%d].secret_id must not have surrounding whitespace", i)
	}
	if entry.Value != "" {
		if len(entry.Value) > MaxValueLen {
			return fmt.Errorf("env_vars[%d].value exceeds %d characters", i, MaxValueLen)
		}
		if strings.Contains(entry.Value, "\x00") {
			return fmt.Errorf("env_vars[%d].value must not contain null bytes", i)
		}
	}
	return nil
}
