package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLaunchSettingsFrozenSamples(t *testing.T) {
	for _, version := range []string{"v0", "v1"} {
		t.Run(version, func(t *testing.T) {
			input := readLaunchSettingsSample(t, version+".json")
			want := readLaunchSettingsSample(t, version+".expected.json")

			config, ok := LoadSessionRuntimeConfig(map[string]interface{}{
				SessionMetaKeyRuntimeConfig: json.RawMessage(input["runtime_config"]),
			})
			require.True(t, ok)
			original, ok := LoadOriginalSessionEffectiveConfiguration(map[string]interface{}{
				SessionMetaKeyOriginalEffectiveConfig: json.RawMessage(input["original_effective_config"]),
			})
			require.True(t, ok)

			gotRuntime, err := json.Marshal(config)
			require.NoError(t, err)
			gotOriginal, err := json.Marshal(original)
			require.NoError(t, err)
			require.JSONEq(t, string(want["runtime_config"]), string(gotRuntime))
			require.JSONEq(t, string(want["original_effective_config"]), string(gotOriginal))
		})
	}
}

func TestLaunchSettingsFormatIsPinned(t *testing.T) {
	sample := readLaunchSettingsSample(t, "v1.expected.json")
	for name, record := range sample {
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(record, &fields))
		keys := make([]string, 0, len(fields))
		for key := range fields {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if name == "runtime_config" {
			require.Equal(t, []string{"config_options", "mode", "model", "version"}, keys)
		} else {
			require.Equal(t, []string{"config_options", "model", "version"}, keys)
		}
		require.Contains(t, fields, "version", name)
		require.JSONEq(t, "1", string(fields["version"]), name)
	}

	var legacyRuntime struct {
		Model         string            `json:"model,omitempty"`
		Mode          string            `json:"mode,omitempty"`
		ConfigOptions map[string]string `json:"config_options,omitempty"`
	}
	require.NoError(t, json.Unmarshal(sample["runtime_config"], &legacyRuntime))
	require.Equal(t, "mock-smart", legacyRuntime.Model)
	require.Equal(t, "plan-mock", legacyRuntime.Mode)
	require.Equal(t, map[string]string{"effort": "high", "fast_mode": "on"}, legacyRuntime.ConfigOptions)

	var legacyOriginal struct {
		Model         string            `json:"model,omitempty"`
		ConfigOptions map[string]string `json:"config_options,omitempty"`
	}
	require.NoError(t, json.Unmarshal(sample["original_effective_config"], &legacyOriginal))
	require.Equal(t, "mock-smart", legacyOriginal.Model)
	require.Equal(t, map[string]string{"effort": "medium", "fast_mode": "off"}, legacyOriginal.ConfigOptions)
}

func TestLaunchSettingsUnusualVersions(t *testing.T) {
	for _, version := range []string{"2", "-1", "1.5", `"future"`, "0"} {
		t.Run(version, func(t *testing.T) {
			raw := json.RawMessage(fmt.Sprintf(`{"version":%s,"model":"model-a","mode":"plan","config_options":{"effort":"high"}}`, version))
			config, ok := LoadSessionRuntimeConfig(map[string]interface{}{SessionMetaKeyRuntimeConfig: raw})
			require.True(t, ok)
			require.Equal(t, "model-a", config.Model)
			require.Equal(t, "plan", config.Mode)
			require.Equal(t, map[string]string{"effort": "high"}, config.ConfigOptions)

			original, ok := LoadOriginalSessionEffectiveConfiguration(map[string]interface{}{SessionMetaKeyOriginalEffectiveConfig: raw})
			require.True(t, ok)
			require.Equal(t, "model-a", original.Model)
			require.Equal(t, map[string]string{"effort": "high"}, original.ConfigOptions)
		})
	}

	for key, load := range map[string]func(map[string]interface{}) bool{
		"runtime": func(metadata map[string]interface{}) bool {
			_, ok := LoadSessionRuntimeConfig(metadata)
			return ok
		},
		"original": func(metadata map[string]interface{}) bool {
			_, ok := LoadOriginalSessionEffectiveConfiguration(metadata)
			return ok
		},
	} {
		t.Run("version-only-"+key, func(t *testing.T) {
			raw := json.RawMessage(`{"version":7}`)
			metadataKey := SessionMetaKeyRuntimeConfig
			if key == "original" {
				metadataKey = SessionMetaKeyOriginalEffectiveConfig
			}
			require.False(t, load(map[string]interface{}{metadataKey: raw}))
		})
	}

	config, ok := LoadSessionRuntimeConfig(map[string]interface{}{
		SessionMetaKeyRuntimeConfig: map[string]string{
			"version": "9",
			"model":   "model-a",
			"mode":    "plan",
			"effort":  "high",
		},
	})
	require.True(t, ok)
	require.Equal(t, map[string]string{"effort": "high"}, config.ConfigOptions)

	for name, value := range map[string]interface{}{
		"runtime":  SessionRuntimeConfig{},
		"original": SessionOriginalEffectiveConfiguration{},
	} {
		encoded, err := json.Marshal(value)
		require.NoError(t, err)
		require.JSONEq(t, `{"version":1}`, string(encoded), name)
	}
	require.True(t, (SessionRuntimeConfig{Version: 1}).IsZero())
}

func TestLaunchSettingsDigestIsStable(t *testing.T) {
	legacy := json.RawMessage(`{"config_options":{"effort":"high"},"model":"mock-smart"}`)
	legacyDigest, ok := runtimeConfigDigest(legacy)
	require.True(t, ok)
	legacySum := sha256.Sum256(legacy)
	require.Equal(t, hex.EncodeToString(legacySum[:]), legacyDigest)

	versioned, err := json.Marshal(SessionRuntimeConfig{
		Model:         "mock-smart",
		ConfigOptions: map[string]string{"effort": "high"},
	})
	require.NoError(t, err)
	storedDigest, ok := runtimeConfigDigest(json.RawMessage(versioned))
	require.True(t, ok)
	typedDigest, ok := runtimeConfigDigest(SessionRuntimeConfig{
		Model:         "mock-smart",
		ConfigOptions: map[string]string{"effort": "high"},
	})
	require.True(t, ok)
	require.Equal(t, storedDigest, typedDigest)
	require.NotEqual(t, legacyDigest, typedDigest)
}

func readLaunchSettingsSample(t *testing.T, name string) map[string]json.RawMessage {
	t.Helper()
	path := filepath.Join("testdata", "launch_settings", name)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var sample map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &sample))
	return sample
}
