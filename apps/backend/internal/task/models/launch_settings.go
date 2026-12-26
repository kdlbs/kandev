package models

import (
	"encoding/json"
	"maps"
	"strconv"
)

const launchSettingsCurrentVersion = 1

// SessionRuntimeConfig is persisted as provider state or explicit overrides.
// On resume, explicit values take precedence over the latest provider snapshot
// so delayed provider events cannot replace user intent.
type SessionRuntimeConfig struct {
	Version       int               `json:"version,omitempty"`
	Model         string            `json:"model,omitempty"`
	Mode          string            `json:"mode,omitempty"`
	ConfigOptions map[string]string `json:"config_options,omitempty"`
}

func (c SessionRuntimeConfig) MarshalJSON() ([]byte, error) {
	type wire SessionRuntimeConfig
	c.Version = launchSettingsCurrentVersion
	return json.Marshal(wire(c))
}

// IsZero reports whether the runtime config carries any selected value.
func (c SessionRuntimeConfig) IsZero() bool {
	return c.Model == "" && c.Mode == "" && len(c.ConfigOptions) == 0
}

// SessionOriginalEffectiveConfiguration is the immutable configuration a task
// session had after provider defaults and its profile settings settled.
type SessionOriginalEffectiveConfiguration struct {
	Version       int               `json:"version,omitempty"`
	Model         string            `json:"model,omitempty"`
	ConfigOptions map[string]string `json:"config_options,omitempty"`
}

func (c SessionOriginalEffectiveConfiguration) MarshalJSON() ([]byte, error) {
	type wire SessionOriginalEffectiveConfiguration
	c.Version = launchSettingsCurrentVersion
	return json.Marshal(wire(c))
}

// LoadInitialSessionRuntimeConfig decodes the task launch seed from typed or
// JSON-rehydrated task metadata.
func LoadInitialSessionRuntimeConfig(metadata map[string]interface{}) (SessionRuntimeConfig, bool) {
	return loadSessionRuntimeConfig(metadata, MetaKeyInitialSessionRuntimeConfig)
}

// LoadEffectiveSessionRuntimeConfig resolves the effective model, mode, and
// dynamic options for a task session. The profile snapshot is the base, the
// provider runtime state replaces it, the persisted session mode takes
// precedence over provider mode, and explicit runtime overrides win last.
func LoadEffectiveSessionRuntimeConfig(session *TaskSession) (SessionRuntimeConfig, bool) {
	if session == nil {
		return SessionRuntimeConfig{}, false
	}
	effective := runtimeConfigFromAgentProfileSnapshot(session.AgentProfileSnapshot)
	if runtime, ok := LoadSessionRuntimeConfig(session.Metadata); ok {
		mergeSessionRuntimeConfig(&effective, runtime)
		if runtime.ConfigOptions != nil {
			// Provider runtime options are a complete replacement for profile
			// options. Explicit overrides below are the only later merge.
			effective.ConfigOptions = maps.Clone(runtime.ConfigOptions)
		}
	}
	if mode := StringFromAny(session.Metadata[SessionMetaKeySessionMode]); mode != "" {
		effective.Mode = mode
	}
	if overrides, ok := LoadSessionRuntimeConfigOverrides(session.Metadata); ok {
		mergeSessionRuntimeConfig(&effective, overrides)
	}
	effective.ConfigOptions = cleanRuntimeConfigOptions(effective.ConfigOptions, session)
	effective.Version = launchSettingsCurrentVersion
	return effective, !effective.IsZero()
}

func runtimeConfigFromAgentProfileSnapshot(snapshot map[string]interface{}) SessionRuntimeConfig {
	if snapshot == nil {
		return SessionRuntimeConfig{}
	}
	config := SessionRuntimeConfig{
		Version: launchSettingsCurrentVersion,
		Model:   StringFromAny(snapshot["model"]),
		Mode:    StringFromAny(snapshot["mode"]),
	}
	config.ConfigOptions = stringMapFromAny(snapshot["config_options"])
	if config.ConfigOptions == nil {
		config.ConfigOptions = stringMapFromAny(snapshot["configOptions"])
	}
	return config
}

func mergeSessionRuntimeConfig(target *SessionRuntimeConfig, source SessionRuntimeConfig) {
	target.Version = launchSettingsCurrentVersion
	if source.Model != "" {
		target.Model = source.Model
	}
	if source.Mode != "" {
		target.Mode = source.Mode
	}
	if len(source.ConfigOptions) == 0 {
		return
	}
	if target.ConfigOptions == nil {
		target.ConfigOptions = make(map[string]string, len(source.ConfigOptions))
	}
	for key, value := range source.ConfigOptions {
		target.ConfigOptions[key] = value
	}
}

func cleanRuntimeConfigOptions(options map[string]string, session *TaskSession) map[string]string {
	if len(options) == 0 {
		return nil
	}
	cleaned := maps.Clone(options)
	// Model and mode are carried as top-level fields. Other keys are provider-defined.
	delete(cleaned, "model")
	delete(cleaned, "mode")
	if isLegacyAgentIdentity(session, cleaned["agent"]) {
		delete(cleaned, "agent")
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

func isLegacyAgentIdentity(session *TaskSession, value string) bool {
	if session == nil || value == "" || session.AgentProfileSnapshot == nil {
		return false
	}
	for _, key := range []string{"agent_id", "agent_name"} {
		if StringFromAny(session.AgentProfileSnapshot[key]) == value {
			return true
		}
	}
	return false
}

// LoadOriginalSessionEffectiveConfiguration decodes the original configuration
// from typed or JSON-rehydrated session metadata.
func LoadOriginalSessionEffectiveConfiguration(metadata map[string]interface{}) (SessionOriginalEffectiveConfiguration, bool) {
	if metadata == nil {
		return SessionOriginalEffectiveConfiguration{}, false
	}
	raw, ok := metadata[SessionMetaKeyOriginalEffectiveConfig]
	if !ok || raw == nil {
		return SessionOriginalEffectiveConfiguration{}, false
	}
	var config SessionOriginalEffectiveConfiguration
	if !decodeLaunchSettings(raw, &config) {
		return SessionOriginalEffectiveConfiguration{}, false
	}
	return config, true
}

// LoadSessionRuntimeConfig decodes the runtime-config bag entry from session
// metadata. It tolerates both typed values and JSON-rehydrated maps.
func LoadSessionRuntimeConfig(metadata map[string]interface{}) (SessionRuntimeConfig, bool) {
	return loadSessionRuntimeConfig(metadata, SessionMetaKeyRuntimeConfig)
}

// LoadSessionRuntimeConfigOverrides decodes explicit user runtime selections.
func LoadSessionRuntimeConfigOverrides(metadata map[string]interface{}) (SessionRuntimeConfig, bool) {
	return loadSessionRuntimeConfig(metadata, SessionMetaKeyRuntimeConfigOverrides)
}

// LoadUserSessionSettings decodes the latest manual model and selectable
// option choices recorded for one conversation.
func LoadUserSessionSettings(metadata map[string]interface{}) (SessionRuntimeConfig, bool) {
	settings, ok := loadSessionRuntimeConfig(metadata, SessionMetaKeyUserSessionSettings)
	settings.Mode = ""
	return settings, ok && !settings.IsZero()
}

// LoadStartingConfigSeed decodes the settled new-task seed stored on the
// first session for pre-rule capture.
func LoadStartingConfigSeed(metadata map[string]interface{}) (SessionRuntimeConfig, bool) {
	return loadSessionRuntimeConfig(metadata, SessionMetaKeyStartingConfigSeed)
}

func loadSessionRuntimeConfig(metadata map[string]interface{}, key string) (SessionRuntimeConfig, bool) {
	if metadata == nil {
		return SessionRuntimeConfig{}, false
	}
	raw, ok := metadata[key]
	if !ok || raw == nil {
		return SessionRuntimeConfig{}, false
	}
	var config SessionRuntimeConfig
	if !decodeLaunchSettings(raw, &config) {
		return SessionRuntimeConfig{}, false
	}
	return config, true
}

func decodeLaunchSettings(raw, target interface{}) bool {
	fields, version, ok := launchSettingsFields(raw)
	if !ok {
		return false
	}
	fields = migrateLaunchSettings(fields, version)
	switch config := target.(type) {
	case *SessionRuntimeConfig:
		config.Version = launchSettingsCurrentVersion
		config.Model = launchSettingsString(fields["model"])
		config.Mode = launchSettingsString(fields["mode"])
		config.ConfigOptions = launchSettingsOptions(fields["config_options"])
		return !config.IsZero()
	case *SessionOriginalEffectiveConfiguration:
		config.Version = launchSettingsCurrentVersion
		config.Model = launchSettingsString(fields["model"])
		config.ConfigOptions = launchSettingsOptions(fields["config_options"])
		return config.Model != "" || len(config.ConfigOptions) > 0
	default:
		return false
	}
}

func launchSettingsFields(raw interface{}) (map[string]json.RawMessage, int, bool) {
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, 0, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return nil, 0, false
	}
	version := launchSettingsStoredVersion(fields["version"])
	delete(fields, "version")
	return migrateLegacyStringOptions(fields), version, true
}

func launchSettingsStoredVersion(raw json.RawMessage) int {
	version, err := strconv.ParseUint(string(raw), 10, 64)
	if err != nil || version == 0 {
		return 0
	}
	if version > uint64(^uint(0)>>1) {
		return launchSettingsCurrentVersion + 1
	}
	return int(version)
}

func migrateLegacyStringOptions(fields map[string]json.RawMessage) map[string]json.RawMessage {
	if _, hasOptions := fields["config_options"]; hasOptions {
		return fields
	}
	values := make(map[string]string, len(fields))
	for key, raw := range fields {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fields
		}
		values[key] = value
	}
	options := make(map[string]string, len(values))
	for key, value := range values {
		if key != "model" && key != "mode" {
			options[key] = value
		}
	}
	if len(options) == 0 {
		return fields
	}
	encoded, err := json.Marshal(options)
	if err != nil {
		return fields
	}
	normalized := make(map[string]json.RawMessage, 3)
	for _, key := range []string{"model", "mode"} {
		if raw, ok := fields[key]; ok {
			normalized[key] = raw
		}
	}
	normalized["config_options"] = encoded
	return normalized
}

func migrateLaunchSettings(fields map[string]json.RawMessage, storedVersion int) map[string]json.RawMessage {
	if storedVersion < 0 {
		storedVersion = 0
	}
	if storedVersion > launchSettingsCurrentVersion {
		return fields
	}
	for storedVersion < launchSettingsCurrentVersion {
		switch storedVersion {
		case 0:
			storedVersion = 1
		default:
			return fields
		}
	}
	return fields
}

func launchSettingsString(raw json.RawMessage) string {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}

func launchSettingsOptions(raw json.RawMessage) map[string]string {
	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(raw, &encoded); err != nil || len(encoded) == 0 {
		return nil
	}
	options := make(map[string]string, len(encoded))
	for key, value := range encoded {
		var option string
		if json.Unmarshal(value, &option) == nil {
			options[key] = option
		}
	}
	if len(options) == 0 {
		return nil
	}
	return options
}
