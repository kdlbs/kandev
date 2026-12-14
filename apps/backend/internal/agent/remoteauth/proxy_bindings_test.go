package remoteauth

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func TestProxyBindingsFromConfig(t *testing.T) {
	t.Parallel()

	config := map[string]string{
		LLMProxyBindingsConfigKey: `{
			"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "secret-1"}]}
		}`,
	}
	bindings, err := ProxyBindingsFromConfig(config)
	require.NoError(t, err)
	binding, ok := ProxyBindingFor(bindings, "codex-acp")
	require.True(t, ok)
	require.Equal(t, llmproxy.ModeA1Static, binding.Mode)
	require.Len(t, binding.Credentials, 1)
	require.Equal(t, "/openai", binding.Credentials[0].RouteID)
	require.Equal(t, "secret-1", binding.Credentials[0].SecretID)
}

func TestProxyBindingsFromConfigRejectsUnknownFieldsAndRoutes(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"unknown top-level field": `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "s"}], "extra": true}}`,
		"unknown route":           `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/bogus", "secret_id": "s"}]}}`,
		"duplicate route":         `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "a"}, {"route_id": "/openai", "secret_id": "b"}]}}`,
		"handle without a2":       `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "auth_kind": "authorization_bearer", "handle_id": "h", "workspace_id": "ws"}]}}`,
		"mixed sources":           `{"codex-acp": {"mode": "a2", "credentials": [{"route_id": "/openai", "handle_id": "h", "workspace_id": "ws"}, {"route_id": "/anthropic", "secret_id": "s"}]}}`,
		"two sources":             `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "s", "handle_id": "h"}]}}`,
	}
	for name, raw := range cases {
		name, raw := name, raw
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := ProxyBindingsFromConfig(map[string]string{LLMProxyBindingsConfigKey: raw})
			require.Error(t, err)
			require.True(t, errors.Is(err, ErrLLMProxyBindingConfig))
		})
	}
}

func TestValidateProxyBindingsConfigRequiresExplicitManaged(t *testing.T) {
	t.Parallel()

	raw := `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "s"}]}}`
	for _, config := range []map[string]string{
		{LLMProxyBindingsConfigKey: raw},
		{LLMProxyBindingsConfigKey: raw, "auth_mode": "executor"},
	} {
		err := ValidateProxyBindingsConfig(config)
		require.Error(t, err)
		require.Contains(t, err.Error(), LLMProxyBindingsConfigKey)
	}

	require.NoError(t, ValidateProxyBindingsConfig(map[string]string{
		LLMProxyBindingsConfigKey: raw,
		"auth_mode":               "managed",
	}))
	// An explicit empty map clears the selection and is always valid.
	require.NoError(t, ValidateProxyBindingsConfig(map[string]string{
		LLMProxyBindingsConfigKey: "{}",
		"auth_mode":               "executor",
	}))
}

func TestValidateProxyBindingsConfigRejectsLegacyConflict(t *testing.T) {
	t.Parallel()

	err := ValidateProxyBindingsConfig(map[string]string{
		LLMProxyBindingsConfigKey: `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "s"}]}}`,
		"auth_mode":               "managed",
		"remote_auth_secrets":     `{"agent:codex-acp:env:OPENAI_API_KEY":"s"}`,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "conflicts")
}

func TestProxyBindingsFromConfigTrimsAndRejectsKeyCollisions(t *testing.T) {
	t.Parallel()

	bindings, err := ProxyBindingsFromConfig(map[string]string{
		LLMProxyBindingsConfigKey: `{" codex-acp ": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "s"}]}}`,
	})
	require.NoError(t, err)
	binding, ok := ProxyBindingFor(bindings, "codex-acp")
	require.True(t, ok)
	require.Equal(t, llmproxy.ModeA1Static, binding.Mode)
	require.NotContains(t, bindings, " codex-acp ")

	for name, raw := range map[string]string{
		"trimmed collision": `{
			"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "a"}]},
			" codex-acp ": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "b"}]}
		}`,
		"duplicate key": `{
			"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "a"}]},
			"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "b"}]}
		}`,
		"trailing content": `{"codex-acp": {"mode": "a1_static", "credentials": [{"route_id": "/openai", "secret_id": "s"}]}} {"extra": {}}`,
	} {
		name, raw := name, raw
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := ProxyBindingsFromConfig(map[string]string{LLMProxyBindingsConfigKey: raw})
			require.Error(t, err)
			require.ErrorIs(t, err, ErrLLMProxyBindingConfig)
		})
	}
}

func TestValidateProxyBindingLegacyConflictsParsesSelectedAgentIDs(t *testing.T) {
	t.Parallel()

	bindings := map[string]ProxyBinding{
		"codex-acp": {Mode: llmproxy.ModeA1Static},
	}
	conflicts := map[string]map[string]string{
		"credentials array": {
			"remote_credentials": `["agent:codex-acp:files:0"]`,
		},
		"padded credentials method": {
			"remote_credentials": `[" agent:codex-acp:files:0 "]`,
		},
		"secrets object": {
			"remote_auth_secrets": `{"agent:codex-acp:env:OPENAI_API_KEY":"s"}`,
		},
	}
	for name, config := range conflicts {
		name, config := name, config
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := validateProxyBindingLegacyConflicts(config, bindings)
			require.Error(t, err)
			require.Contains(t, err.Error(), "conflicts")
		})
	}

	nonConflicts := map[string]map[string]string{
		"other agent": {
			"remote_credentials":  `["agent:claude-acp:files:0"]`,
			"remote_auth_secrets": `{"agent:claude-acp:env:ANTHROPIC_API_KEY":"s"}`,
		},
		"agent id inside a secret value": {
			"remote_auth_secrets": `{"gh_cli_env":"agent:codex-acp:env:OPENAI_API_KEY"}`,
		},
	}
	for name, config := range nonConflicts {
		name, config := name, config
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, validateProxyBindingLegacyConflicts(config, bindings))
		})
	}
}

func TestValidateProxyBindingLegacyConflictsRejectsMalformedJSON(t *testing.T) {
	t.Parallel()

	bindings := map[string]ProxyBinding{
		"codex-acp": {Mode: llmproxy.ModeA1Static},
	}
	for _, config := range []map[string]string{
		{"remote_credentials": `not json`},
		{"remote_credentials": `{"agent:codex-acp:files:0":true}`},
		{"remote_auth_secrets": `["agent:codex-acp:env:OPENAI_API_KEY"]`},
	} {
		err := validateProxyBindingLegacyConflicts(config, bindings)
		require.Error(t, err)
		require.ErrorIs(t, err, ErrLLMProxyBindingConfig)
	}
}
