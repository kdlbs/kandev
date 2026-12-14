package config

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/githubauth"
)

func TestInstanceAgentEnvAuthPolicy(t *testing.T) {
	withEnv := func(key, value string) {
		t.Setenv(key, value)
	}

	t.Run("managed clears the inherited provider value before the resolved block", func(t *testing.T) {
		withEnv("ANTHROPIC_API_KEY", "inherited-stale")
		env, err := CollectInstanceAgentEnvWithPolicy(map[string]string{
			"ANTHROPIC_API_KEY": "resolved-managed",
			"HTTP_PROXY":        "http://proxy",
		}, InstanceAgentEnvPolicy{
			AuthMode:         "managed",
			AuthModeExplicit: true,
			ProviderEnvKeys:  []string{"ANTHROPIC_API_KEY"},
		})
		require.NoError(t, err)
		require.Equal(t, "resolved-managed", envValue(env, "ANTHROPIC_API_KEY"))
		require.Equal(t, "http://proxy", envValue(env, "HTTP_PROXY"))
	})

	t.Run("implicit managed preserves ambient provider env", func(t *testing.T) {
		withEnv("OPENAI_API_KEY", "pod-template-key")
		env, err := CollectInstanceAgentEnvWithPolicy(nil, InstanceAgentEnvPolicy{
			AuthMode:        "managed",
			ProviderEnvKeys: []string{"OPENAI_API_KEY"},
		})
		require.NoError(t, err)
		require.Equal(t, "pod-template-key", envValue(env, "OPENAI_API_KEY"))
	})

	t.Run("explicit managed strips ambient provider env", func(t *testing.T) {
		withEnv("OPENAI_API_KEY", "pod-template-key")
		env, err := CollectInstanceAgentEnvWithPolicy(nil, InstanceAgentEnvPolicy{
			AuthMode:         "managed",
			AuthModeExplicit: true,
			ProviderEnvKeys:  []string{"OPENAI_API_KEY"},
		})
		require.NoError(t, err)
		require.Equal(t, "", envValue(env, "OPENAI_API_KEY"))
	})

	t.Run("executor preserves the destination value and drops the controller value", func(t *testing.T) {
		withEnv("ANTHROPIC_API_KEY", "destination-login")
		env, err := CollectInstanceAgentEnvWithPolicy(map[string]string{
			"ANTHROPIC_API_KEY": "controller-managed",
			"HTTP_PROXY":        "http://proxy",
		}, InstanceAgentEnvPolicy{
			AuthMode:        "executor",
			ProviderEnvKeys: []string{"ANTHROPIC_API_KEY"},
		})
		require.NoError(t, err)
		require.Equal(t, "destination-login", envValue(env, "ANTHROPIC_API_KEY"))
		require.Equal(t, "http://proxy", envValue(env, "HTTP_PROXY"))
	})

	t.Run("legacy mode keeps prior behavior", func(t *testing.T) {
		withEnv("ANTHROPIC_API_KEY", "inherited")
		env, err := CollectInstanceAgentEnvWithPolicy(map[string]string{
			"ANTHROPIC_API_KEY": "controller",
		}, InstanceAgentEnvPolicy{ProviderEnvKeys: []string{"ANTHROPIC_API_KEY"}})
		require.NoError(t, err)
		require.Equal(t, "controller", envValue(env, "ANTHROPIC_API_KEY"))
	})

	t.Run("copilot executor keeps shared instance git tools for configure isolation", func(t *testing.T) {
		withEnv(githubauth.CredentialCLIShimDirEnv, "/kandev/shim")
		withEnv(githubauth.CredentialCLIBashEnvEnv, "/kandev/bash-env")
		withEnv("BASH_ENV", "/kandev/bash-env")
		withEnv("PATH", "/usr/bin:/kandev/shim")
		env, err := CollectInstanceAgentEnvWithPolicy(map[string]string{
			githubauth.CredentialBrokerURLEnv: "https://broker.example",
			githubauth.CredentialLeaseEnv:     "lease",
		}, InstanceAgentEnvPolicy{
			AuthMode:           "executor",
			AgentType:          "copilot-acp",
			ProviderEnvKeys:    []string{"GH_TOKEN", "GITHUB_TOKEN"},
			CopilotGitIsolated: true,
		})
		require.NoError(t, err)
		require.Equal(t, "https://broker.example", envValue(env, githubauth.CredentialBrokerURLEnv))
		require.Contains(t, envValue(env, "PATH"), "/kandev/shim",
			"shared instance env keeps the shim; the Copilot configure path isolates its child")
		require.Equal(t, "/kandev/bash-env", envValue(env, "BASH_ENV"))
	})
}

func envValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if len(entry) >= len(prefix) && entry[:len(prefix)] == prefix {
			return entry[len(prefix):]
		}
	}
	return ""
}

func TestInstanceAgentEnvAuthPolicyAntigravityPrefix(t *testing.T) {
	withEnv := func(key, value string) { t.Setenv(key, value) }
	withEnv("GOOGLE_CLOUD_PROJECT", "destination-project")

	env, err := CollectInstanceAgentEnvWithPolicy(map[string]string{
		"GOOGLE_CLOUD_PROJECT": "controller-project",
	}, InstanceAgentEnvPolicy{
		AuthMode:               "executor",
		ProviderEnvKeyPrefixes: []string{"GOOGLE_CLOUD_"},
		ControllerEnvKeys:      []string{"GOOGLE_CLOUD_PROJECT"},
		ControllerEnv:          map[string]string{"GOOGLE_CLOUD_PROJECT": "controller-project"},
	})

	require.NoError(t, err)
	require.Equal(t, "destination-project", envValue(env, "GOOGLE_CLOUD_PROJECT"))
}
