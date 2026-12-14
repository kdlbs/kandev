// Package authmode resolves whether Kandev manages an agent's remote
// credentials or leaves authentication to the destination executor.
package authmode

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// ConfigKey is the executor profile config key that stores the explicit agent
// authentication mode. The parent Kubernetes executor uses the same key for
// its cluster connection, so this value never leaves the executor profile.
const ConfigKey = "auth_mode"

// Mode is the typed agent authentication mode.
type Mode string

const (
	// Managed mode delivers Kandev-resolved provider credentials to the agent.
	Managed Mode = "managed"
	// Executor mode leaves provider authentication to the destination host.
	Executor Mode = "executor"
)

// ErrInvalidMode marks an explicit agent authentication mode that is not one
// of the supported values. It never contains the rejected value.
var ErrInvalidMode = errors.New("invalid agent auth mode")

const (
	maxSelectionBytes       = 4096
	maxSelectionEntries     = 64
	maxSelectionValueLength = 512
)

// Valid reports whether the mode is a supported value.
func (m Mode) Valid() bool {
	return m == Managed || m == Executor
}

// String returns the wire value.
func (m Mode) String() string { return string(m) }

// Parse validates one explicit mode value. A blank, padded, or unknown value
// fails; callers that need omission semantics must check presence first.
func Parse(value string) (Mode, error) {
	switch value {
	case string(Managed):
		return Managed, nil
	case string(Executor):
		return Executor, nil
	default:
		return "", ErrInvalidMode
	}
}

// FromConfig reads an explicit selection from an executor profile config.
// present is false when the key is absent. A present key must be exact.
func FromConfig(config map[string]string) (mode Mode, present bool, err error) {
	if config == nil {
		return "", false, nil
	}
	value, ok := config[ConfigKey]
	if !ok {
		return "", false, nil
	}
	mode, err = Parse(value)
	if err != nil {
		return "", true, err
	}
	return mode, true, nil
}

// ValidateConfig rejects an explicit but malformed mode. An absent key stays
// implicit so the selected agent can still affect the resolved default.
func ValidateConfig(config map[string]string) error {
	_, _, err := FromConfig(config)
	return err
}

// Input carries every value the pure resolver may inspect. It deliberately
// takes no secret store, environment reader, or host state.
type Input struct {
	// ExecutorType is the resolved parent executor type.
	ExecutorType string
	// Config is the authorized executor profile config.
	Config map[string]string
	// AgentDeclaresProviderEnv reports whether the concrete agent profile
	// declares provider authentication environment for the selected agent.
	// Ordinary environment and repository Git credentials do not count.
	AgentDeclaresProviderEnv bool
	// AgentProfileManagedIntent reports a profile-selected managed credential
	// that is not represented as provider environment, such as a protected
	// Copilot App grant selector.
	AgentProfileManagedIntent bool
}

// Resolve returns the effective agent authentication mode. An explicit
// selection wins. Otherwise a selected credential method or agent-declared
// provider environment selects managed; without managed intent SSH defaults
// to executor and every other remote executor defaults to managed.
func Resolve(input Input) (Mode, error) {
	mode, _, err := ResolveDetails(input)
	return mode, err
}

// ResolveDetails returns the effective mode and whether an explicit profile
// selection supplied it. An omitted key stays implicit even when the effective
// mode is managed; callers use that distinction to preserve destination
// provider environment for legacy profiles.
func ResolveDetails(input Input) (Mode, bool, error) {
	explicit, present, err := FromConfig(input.Config)
	if err != nil {
		return "", false, err
	}
	if present {
		return explicit, true, nil
	}
	managedIntent, err := hasManagedIntent(input.Config)
	if err != nil {
		return "", false, err
	}
	if managedIntent || input.AgentDeclaresProviderEnv || input.AgentProfileManagedIntent {
		return Managed, false, nil
	}
	if models.ExecutorType(strings.TrimSpace(input.ExecutorType)) == models.ExecutorTypeSSH {
		return Executor, false, nil
	}
	return Managed, false, nil
}

func hasManagedIntent(config map[string]string) (bool, error) {
	files, err := parseCredentialFiles(config["remote_credentials"])
	if err != nil {
		return false, err
	}
	secrets, err := parseAuthSecrets(config["remote_auth_secrets"])
	if err != nil {
		return false, err
	}
	return files || secrets, nil
}

func parseCredentialFiles(raw string) (bool, error) {
	if strings.TrimSpace(raw) == "" {
		return false, nil
	}
	if len(raw) > maxSelectionBytes {
		return false, fmt.Errorf("%w: remote_credentials is too large", ErrInvalidMode)
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return false, fmt.Errorf("%w: remote_credentials is malformed", ErrInvalidMode)
	}
	if len(values) > maxSelectionEntries {
		return false, fmt.Errorf("%w: remote_credentials has too many entries", ErrInvalidMode)
	}
	for _, value := range values {
		if len(value) > maxSelectionValueLength {
			return false, fmt.Errorf("%w: remote_credentials entry is too large", ErrInvalidMode)
		}
		if strings.HasPrefix(strings.TrimSpace(value), "agent:") {
			return true, nil
		}
	}
	return false, nil
}

func parseAuthSecrets(raw string) (bool, error) {
	if strings.TrimSpace(raw) == "" {
		return false, nil
	}
	if len(raw) > maxSelectionBytes {
		return false, fmt.Errorf("%w: remote_auth_secrets is too large", ErrInvalidMode)
	}
	var values map[string]*string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return false, fmt.Errorf("%w: remote_auth_secrets is malformed", ErrInvalidMode)
	}
	if len(values) > maxSelectionEntries {
		return false, fmt.Errorf("%w: remote_auth_secrets has too many entries", ErrInvalidMode)
	}
	for key, value := range values {
		if value == nil {
			continue
		}
		if len(key) > maxSelectionValueLength || len(*value) > maxSelectionValueLength {
			return false, fmt.Errorf("%w: remote_auth_secrets entry is too large", ErrInvalidMode)
		}
		if strings.HasPrefix(strings.TrimSpace(key), "agent:") && strings.TrimSpace(*value) != "" {
			return true, nil
		}
	}
	return false, nil
}
