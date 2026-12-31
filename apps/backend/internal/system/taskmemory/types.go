package taskmemory

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	SettingsKey      = "task_memory_limit"
	ModeOff          = "off"
	ModeAutomatic    = "automatic"
	ModeCustom       = "custom"
	StateOff         = "off"
	StateActive      = "active"
	StatePaused      = "paused"
	StateRestart     = "restart_required"
	StateInherited   = "inherited"
	StateUnavailable = "unavailable"
)

var (
	ErrValidation       = errors.New("task memory settings validation")
	ErrInvalidPersisted = errors.New("invalid persisted task memory settings")
)

// Settings is the durable local and remote task memory configuration.
type Settings struct {
	Mode      string `json:"mode"`
	CustomGiB int    `json:"custom_gib"`
	Remote    bool   `json:"remote"`
}

// SettingsPatch is a partial update. Paused is held in memory only.
type SettingsPatch struct {
	Mode      *string `json:"mode"`
	CustomGiB *int    `json:"custom_gib"`
	Remote    *bool   `json:"remote"`
	Paused    *bool   `json:"paused"`
}

// UnmarshalJSON rejects null values and unknown fields so a rejected request
// never looks like an omitted field.
func (p *SettingsPatch) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("task memory settings patch must be an object")
	}
	var decoded SettingsPatch
	for field, raw := range fields {
		switch field {
		case "mode":
			value, err := decodePatchString(raw, field)
			if err != nil {
				return err
			}
			decoded.Mode = &value
		case "custom_gib":
			value, err := decodePatchInt(raw, field)
			if err != nil {
				return err
			}
			decoded.CustomGiB = &value
		case "remote":
			value, err := decodePatchBool(raw, field)
			if err != nil {
				return err
			}
			decoded.Remote = &value
		case "paused":
			value, err := decodePatchBool(raw, field)
			if err != nil {
				return err
			}
			decoded.Paused = &value
		default:
			return fmt.Errorf("unknown task memory setting %q", field)
		}
	}
	*p = decoded
	return nil
}

func decodePatchString(raw json.RawMessage, field string) (string, error) {
	if isJSONNull(raw) {
		return "", fmt.Errorf("%s must be a string", field)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("%s must be a string: %w", field, err)
	}
	return value, nil
}

func decodePatchInt(raw json.RawMessage, field string) (int, error) {
	if isJSONNull(raw) {
		return 0, fmt.Errorf("%s must be an integer", field)
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", field, err)
	}
	return value, nil
}

func decodePatchBool(raw json.RawMessage, field string) (bool, error) {
	if isJSONNull(raw) {
		return false, fmt.Errorf("%s must be a boolean", field)
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", field, err)
	}
	return value, nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// Apply overlays the saved fields present in the patch onto base.
func (p SettingsPatch) Apply(base Settings) Settings {
	if p.Mode != nil {
		base.Mode = *p.Mode
	}
	if p.CustomGiB != nil {
		base.CustomGiB = *p.CustomGiB
	}
	if p.Remote != nil {
		base.Remote = *p.Remote
	}
	return base
}

// HasSavedFields reports whether the patch changes the persisted settings row.
func (p SettingsPatch) HasSavedFields() bool {
	return p.Mode != nil || p.CustomGiB != nil || p.Remote != nil
}

// Response is the settings page payload.
type Response struct {
	Settings       Settings `json:"settings"`
	UsableBytes    uint64   `json:"usable_bytes"`
	AutomaticBytes uint64   `json:"automatic_bytes"`
	EffectiveBytes *uint64  `json:"effective_bytes"`
	State          string   `json:"state"`
	Reason         string   `json:"reason"`
	EnableCommand  string   `json:"enable_command,omitempty"`
	KillCount      *uint64  `json:"kill_count"`
}

// DefaultSettings returns both settings off with no remembered custom size.
func DefaultSettings() Settings {
	return Settings{Mode: ModeOff}
}

func validateStoredSettings(settings Settings) error {
	switch settings.Mode {
	case ModeOff, ModeAutomatic, ModeCustom:
	default:
		return fmt.Errorf("%w: unknown mode %q", ErrValidation, settings.Mode)
	}
	if settings.CustomGiB < 0 {
		return fmt.Errorf("%w: custom_gib must be at least 1", ErrValidation)
	}
	if settings.Mode == ModeCustom && settings.CustomGiB < 1 {
		return fmt.Errorf("%w: custom_gib must be at least 1", ErrValidation)
	}
	return nil
}
