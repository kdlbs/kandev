package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestManagedRemoteCredentialProfilePrecedence(t *testing.T) {
	t.Parallel()

	m := newTestManager(t)
	agent := agents.NewClaudeACP()
	req := &LaunchRequest{
		TaskID:                        "task-1",
		SessionID:                     "session-1",
		ExecutorType:                  string(models.ExecutorTypeSSH),
		AgentAuthMode:                 authmode.Managed,
		EnvironmentResolutionRequired: true,
		EnvironmentDefinitions: []runtimeenv.Definition{
			{Key: "ANTHROPIC_API_KEY", Literal: "executor-value", Origin: runtimeenv.OriginExecutorProfile},
		},
		Env: map[string]string{"HTTP_PROXY": "http://proxy"},
	}
	profile := &AgentProfileInfo{
		ProfileID: "profile-1",
		EnvVars: []models.ProfileEnvVar{
			{Key: "ANTHROPIC_API_KEY", Value: "agent-value"},
		},
	}

	env, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agent, profile)

	require.NoError(t, err)
	require.Equal(t, "agent-value", env["ANTHROPIC_API_KEY"])
	require.Equal(t, "http://proxy", env["HTTP_PROXY"])
}

func TestRemoteAuthLaunchEnvironment(t *testing.T) {
	t.Run("executor mode inherits the destination provider environment", func(t *testing.T) {
		m := newTestManager(t)
		t.Setenv("ANTHROPIC_API_KEY", "destination-login")
		agent := agents.NewClaudeACP()
		req := &LaunchRequest{
			TaskID:        "task-1",
			SessionID:     "session-1",
			ExecutorType:  string(models.ExecutorTypeSSH),
			AgentAuthMode: authmode.Executor,
			Env: map[string]string{
				"ANTHROPIC_API_KEY": "controller-managed",
				"HTTP_PROXY":        "http://proxy",
			},
		}
		profile := &AgentProfileInfo{
			ProfileID: "profile-1",
			EnvVars: []models.ProfileEnvVar{
				{Key: "ANTHROPIC_API_KEY", Value: "agent-profile-managed"},
				{Key: "OPENAI_API_KEY", Value: "unrelated-agent-value"},
			},
		}

		env, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agent, profile)

		require.NoError(t, err)
		require.NotContains(t, env, "ANTHROPIC_API_KEY", "controller value must not shadow the destination login")
		require.Equal(t, "unrelated-agent-value", env["OPENAI_API_KEY"])
		require.Equal(t, "http://proxy", env["HTTP_PROXY"])
	})

	t.Run("resolved empty profile still selects managed from provider env", func(t *testing.T) {
		m := newTestManager(t)
		agent := agents.NewClaudeACP()
		req := &LaunchRequest{
			TaskID:                  "task-1",
			SessionID:               "session-1",
			ExecutorType:            string(models.ExecutorTypeSSH),
			ExecutorProfileResolved: true,
			ExecutorProfileConfig:   map[string]string{},
			Metadata:                map[string]interface{}{MetadataKeyAgentAuthMode: "executor"},
		}
		profile := &AgentProfileInfo{
			ProfileID: "profile-1",
			EnvVars:   []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", Value: "profile-key"}},
		}

		require.NoError(t, m.resolveAgentAuthMode(req, agent, profile))
		require.Equal(t, authmode.Managed, req.AgentAuthMode)
		env, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agent, profile)
		require.NoError(t, err)
		require.Equal(t, "profile-key", env["ANTHROPIC_API_KEY"])
	})

	t.Run("managed mode clears competing ambient aliases", func(t *testing.T) {
		m := newTestManager(t)
		t.Setenv("ANTHROPIC_API_KEY", "ambient-host-key")
		agent := agents.NewClaudeACP()
		req := &LaunchRequest{
			TaskID:        "task-1",
			SessionID:     "session-1",
			ExecutorType:  string(models.ExecutorTypeSSH),
			AgentAuthMode: authmode.Managed,
		}
		profile := &AgentProfileInfo{
			ProfileID: "profile-1",
			EnvVars: []models.ProfileEnvVar{
				{Key: "ANTHROPIC_API_KEY", Value: "resolved-managed"},
			},
		}

		env, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agent, profile)

		require.NoError(t, err)
		require.Equal(t, "resolved-managed", env["ANTHROPIC_API_KEY"])
	})
}

func TestExecutorModeNativeResumeCompatibility(t *testing.T) {
	t.Parallel()

	recorded := &ExecutorCreateRequest{
		Metadata: map[string]interface{}{MetadataKeyAgentAuthMode: "executor"},
	}
	require.True(t, executorOwnsAgentAuth(recorded))

	// A typed request value is authoritative over stale recovery evidence.
	recorded.AgentAuthMode = authmode.Managed
	require.False(t, executorOwnsAgentAuth(recorded))

	malformed := &ExecutorCreateRequest{
		Metadata: map[string]interface{}{MetadataKeyAgentAuthMode: "BOGUS"},
	}
	require.False(t, executorOwnsAgentAuth(malformed), "malformed recovery evidence fails closed to managed")
}

func TestResolveAgentAuthMode(t *testing.T) {
	t.Parallel()

	m := newTestManager(t)
	agent := agents.NewClaudeACP()

	tests := []struct {
		name string
		req  *LaunchRequest
		want authmode.Mode
	}{
		{
			name: "explicit executor mode",
			req: &LaunchRequest{
				ExecutorType:          string(models.ExecutorTypeSSH),
				ExecutorProfileConfig: map[string]string{"auth_mode": "executor"},
			},
			want: authmode.Executor,
		},
		{
			name: "implicit ssh without managed intent",
			req:  &LaunchRequest{ExecutorType: string(models.ExecutorTypeSSH)},
			want: authmode.Executor,
		},
		{
			name: "implicit ssh with declared provider environment",
			req: &LaunchRequest{
				ExecutorType: string(models.ExecutorTypeSSH),
			},
			want: authmode.Managed,
		},
	}
	// The third case needs provider declarations; resolve it with a profile.
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			profile := &AgentProfileInfo{ProfileID: "profile-1"}
			if tc.name == "implicit ssh with declared provider environment" {
				profile.EnvVars = []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", Value: "key"}}
			}
			require.NoError(t, m.resolveAgentAuthMode(tc.req, agent, profile))
			require.Equal(t, tc.want, tc.req.AgentAuthMode)
			require.Equal(t, string(tc.want), tc.req.Metadata[MetadataKeyAgentAuthMode])
		})
	}
}

func TestProviderFilteringUsesAntigravityPrefixes(t *testing.T) {
	t.Parallel()

	definitions := []runtimeenv.Definition{
		{Key: "GOOGLE_CLOUD_PROJECT", Literal: "controller", Origin: runtimeenv.OriginExecutorProfile},
		{Key: "HTTP_PROXY", Literal: "http://proxy", Origin: runtimeenv.OriginExecutorProfile},
	}
	filtered := filterExecutorModeProviderDefinitions(definitions, agents.NewAntigravityACP())
	require.Len(t, filtered, 1)
	require.Equal(t, "HTTP_PROXY", filtered[0].Key)

	env := map[string]string{"GOOGLE_CLOUD_PROJECT": "controller", "HTTP_PROXY": "http://proxy"}
	filterProviderEnvByKeys(env, nil, []string{"GOOGLE_CLOUD_"})
	require.NotContains(t, env, "GOOGLE_CLOUD_PROJECT")
	require.Equal(t, "http://proxy", env["HTTP_PROXY"])
}

func TestManagedPrecedenceDoesNotApplyToLocalLaunches(t *testing.T) {
	t.Parallel()

	m := newTestManager(t)
	req := &LaunchRequest{
		TaskID:                        "task-1",
		SessionID:                     "session-1",
		ExecutorType:                  string(models.ExecutorTypeLocal),
		EnvironmentResolutionRequired: true,
		EnvironmentDefinitions: []runtimeenv.Definition{
			{Key: "ANTHROPIC_API_KEY", Literal: "executor-value", Origin: runtimeenv.OriginExecutorProfile},
		},
	}
	profile := &AgentProfileInfo{
		ProfileID: "profile-1",
		EnvVars:   []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", Value: "agent-value"}},
	}

	env, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agents.NewClaudeACP(), profile)

	require.NoError(t, err)
	require.Equal(t, "executor-value", env["ANTHROPIC_API_KEY"])
}

func TestResolveAgentAuthModeReportsExplicitSelection(t *testing.T) {
	t.Parallel()

	m := newTestManager(t)
	agent := agents.NewClaudeACP()

	implicit := &LaunchRequest{
		ExecutorType:            string(models.ExecutorTypeSprites),
		ExecutorProfileResolved: true,
		ExecutorProfileConfig:   map[string]string{},
	}
	require.NoError(t, m.resolveAgentAuthMode(implicit, agent, &AgentProfileInfo{ProfileID: "profile-1"}))
	require.Equal(t, authmode.Managed, implicit.AgentAuthMode)
	require.False(t, implicit.AgentAuthModeExplicit)
	require.NotContains(t, implicit.Metadata, MetadataKeyAgentAuthModeExplicit)

	explicit := &LaunchRequest{
		ExecutorType:            string(models.ExecutorTypeSprites),
		ExecutorProfileResolved: true,
		ExecutorProfileConfig:   map[string]string{"auth_mode": "managed"},
	}
	require.NoError(t, m.resolveAgentAuthMode(explicit, agent, &AgentProfileInfo{ProfileID: "profile-1"}))
	require.Equal(t, authmode.Managed, explicit.AgentAuthMode)
	require.True(t, explicit.AgentAuthModeExplicit)
	require.Equal(t, true, explicit.Metadata[MetadataKeyAgentAuthModeExplicit])
}

func TestResolveAgentAuthModeKeepsLegacyRecoveryImplicit(t *testing.T) {
	t.Parallel()

	m := newTestManager(t)
	agent := agents.NewClaudeACP()

	legacy := &LaunchRequest{
		ExecutorType: string(models.ExecutorTypeSprites),
		Metadata:     map[string]interface{}{MetadataKeyAgentAuthMode: "managed"},
	}
	require.NoError(t, m.resolveAgentAuthMode(legacy, agent, nil))
	require.Equal(t, authmode.Managed, legacy.AgentAuthMode)
	require.False(t, legacy.AgentAuthModeExplicit)
	require.NotContains(t, legacy.Metadata, MetadataKeyAgentAuthModeExplicit)

	explicit := &LaunchRequest{
		ExecutorType: string(models.ExecutorTypeSprites),
		Metadata: map[string]interface{}{
			MetadataKeyAgentAuthMode:         "managed",
			MetadataKeyAgentAuthModeExplicit: true,
		},
	}
	require.NoError(t, m.resolveAgentAuthMode(explicit, agent, nil))
	require.Equal(t, authmode.Managed, explicit.AgentAuthMode)
	require.True(t, explicit.AgentAuthModeExplicit)
}
