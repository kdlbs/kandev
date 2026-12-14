package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/docker"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestExecutorModeRemoteProvisioning(t *testing.T) {
	t.Parallel()

	t.Run("ssh skips auth files and setup scripts", func(t *testing.T) {
		agent := newCredentialAgent(".credential-agent/creds.json")
		server := newFakeSSHServer(t, nil)
		exec := &SSHExecutor{logger: newTestLogger(), agentList: agent.lister()}
		req := &ExecutorCreateRequest{
			AgentAuthMode: authmode.Executor,
			AgentConfig:   agent,
			Metadata: map[string]interface{}{
				"remote_credentials":  `["` + agent.fileMethodID("0") + `"]`,
				"remote_auth_secrets": `{"agent:credential-agent:env:CREDENTIAL_AGENT_TOKEN":"secret-1"}`,
			},
		}

		err := exec.uploadCredentials(context.Background(), server.dial(t), req, SSHRemotePlatform{GOOS: "linux", GOARCH: "amd64"})

		require.NoError(t, err)
		require.Empty(t, server.commands(), "executor mode must not run auth setup scripts or home probes")
	})

	t.Run("kubernetes retains the pod home", func(t *testing.T) {
		request := validKubernetesCreateRequest()
		request.AgentAuthMode = authmode.Executor

		env := kubernetesSessionEnvironment(request)

		require.NotContains(t, env, "HOME")
	})

	t.Run("kubernetes managed mode keeps the managed home", func(t *testing.T) {
		request := validKubernetesCreateRequest()

		env := kubernetesSessionEnvironment(request)

		require.Equal(t, kubernetesSessionHome(request), env["HOME"])
	})

	t.Run("llm proxy managed mode keeps managed home without proxy-only durable state", func(t *testing.T) {
		request := validKubernetesCreateRequest()
		request.AgentAuthMode = authmode.Managed
		request.AgentConfig = agents.NewCodexACP()
		request.StateLayout = string(models.TaskSessionStateLayoutDurableStateV1)
		request.LLMProxy = &llmproxy.Intent{
			Mode:  llmproxy.ModeA2,
			Owner: llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 1},
		}

		require.False(t, executorOwnsAgentAuth(request))
		require.True(t, suppressDirectProviderCredentials(request))
		require.True(t, durableStateLayoutActive(request))
		_, eligible := kubernetesSessionAgentStatePlan(request)
		require.False(t, eligible, "proxy-only evidence must not qualify durable state")
		env := kubernetesSessionEnvironment(request)
		require.Equal(t, kubernetesSessionHome(request), env["HOME"])
	})

	t.Run("llm proxy managed mode suppresses direct credentials", func(t *testing.T) {
		agent := newCredentialAgent(".credential-agent/creds.json")
		server := newFakeSSHServer(t, nil)
		exec := &SSHExecutor{logger: newTestLogger(), agentList: agent.lister()}
		request := &ExecutorCreateRequest{
			AgentAuthMode: authmode.Managed,
			AgentConfig:   agent,
			LLMProxy: &llmproxy.Intent{
				Mode:  llmproxy.ModeA2,
				Owner: llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 1},
			},
			Metadata: map[string]interface{}{
				"remote_credentials":  `["` + agent.fileMethodID("0") + `"]`,
				"remote_auth_secrets": `{"agent:credential-agent:env:CREDENTIAL_AGENT_TOKEN":"secret-1"}`,
			},
		}

		require.False(t, executorOwnsAgentAuth(request))
		require.True(t, suppressDirectProviderCredentials(request))
		err := exec.uploadCredentials(context.Background(), server.dial(t), request, SSHRemotePlatform{GOOS: "linux", GOARCH: "amd64"})
		require.NoError(t, err)
		require.Empty(t, server.commands(), "llm proxy managed mode must not upload or script direct credentials")
	})

	t.Run("kubernetes refuses a mode switch on an ephemeral native layout", func(t *testing.T) {
		request := validKubernetesCreateRequest()
		request.AgentAuthMode = authmode.Executor
		request.Metadata[MetadataKeyKubernetesAgentStatePolicy] = "ephemeral_home_only"
		request.Metadata[metadataKubernetesAgentAuthMode] = "managed"

		_, _, err := kubernetesResolveSessionAgentState(request)

		require.ErrorIs(t, err, models.ErrWorkspaceReuseUnsafe)
	})

	t.Run("kubernetes refuses an executor switch on a legacy retained session", func(t *testing.T) {
		request := validKubernetesCreateRequest()
		request.AgentAuthMode = authmode.Executor
		request.PreviousExecutionID = "previous-execution"

		_, _, err := kubernetesResolveSessionAgentState(request)

		require.ErrorIs(t, err, models.ErrWorkspaceReuseUnsafe)
	})

	t.Run("docker refuses a retained container with the other mode", func(t *testing.T) {
		exec := &DockerExecutor{kandevHomeDir: t.TempDir()}
		request := &ExecutorCreateRequest{AgentAuthMode: authmode.Executor}

		err := exec.validateRetainedDockerAuthMode(&docker.ContainerInfo{
			Labels: map[string]string{"kandev.agent_auth_mode": "managed"},
		}, request)

		require.ErrorIs(t, err, models.ErrWorkspaceReuseUnsafe)
	})

	t.Run("docker refuses a legacy managed mount in executor mode", func(t *testing.T) {
		home := t.TempDir()
		exec := &DockerExecutor{kandevHomeDir: home}
		request := &ExecutorCreateRequest{AgentAuthMode: authmode.Executor}

		err := exec.validateRetainedDockerAuthMode(&docker.ContainerInfo{
			Labels: map[string]string{},
			Mounts: []string{InstanceSessionRoot(home, "instance-1")},
		}, request)

		require.ErrorIs(t, err, models.ErrWorkspaceReuseUnsafe)
	})

	t.Run("docker launch carries the resolved mode", func(t *testing.T) {
		request := &ExecutorCreateRequest{
			ExecutorType:  "local_docker",
			AgentAuthMode: authmode.Executor,
		}
		config, err := buildDockerContainerConfig(request, "local_docker")

		require.NoError(t, err)
		require.Equal(t, authmode.Executor, config.AgentAuthMode)
	})

	t.Run("container launch carries an implicit managed mode", func(t *testing.T) {
		request := &ExecutorCreateRequest{
			ExecutorType:  "local_docker",
			AgentAuthMode: authmode.Managed,
		}
		config, err := buildDockerContainerConfig(request, "local_docker")
		require.NoError(t, err)

		create := buildContainerCreateInstanceRequest(config, "", false, false, false, false, nil)

		require.Equal(t, string(authmode.Managed), create.AgentAuthMode)
		require.False(t, create.AgentAuthModeExplicit)
	})

	t.Run("container launch carries an explicit managed mode", func(t *testing.T) {
		request := &ExecutorCreateRequest{
			ExecutorType:          "local_docker",
			AgentAuthMode:         authmode.Managed,
			AgentAuthModeExplicit: true,
		}
		config, err := buildDockerContainerConfig(request, "local_docker")
		require.NoError(t, err)

		create := buildContainerCreateInstanceRequest(config, "", false, false, false, false, nil)

		require.Equal(t, string(authmode.Managed), create.AgentAuthMode)
		require.True(t, create.AgentAuthModeExplicit)
	})

	t.Run("standalone launch carries the explicit flag", func(t *testing.T) {
		request := &ExecutorCreateRequest{
			AgentAuthMode:         authmode.Managed,
			AgentAuthModeExplicit: true,
		}

		create := buildStandaloneCreateInstanceRequest(request, nil, "claude-acp", false, false, false, false, nil)

		require.Equal(t, string(authmode.Managed), create.AgentAuthMode)
		require.True(t, create.AgentAuthModeExplicit)
	})

	t.Run("container launch restores explicit recovery evidence", func(t *testing.T) {
		request := &ExecutorCreateRequest{
			ExecutorType: "local_docker",
			Metadata: map[string]interface{}{
				MetadataKeyAgentAuthMode:         "managed",
				MetadataKeyAgentAuthModeExplicit: true,
			},
		}
		config, err := buildDockerContainerConfig(request, "local_docker")
		require.NoError(t, err)

		create := buildContainerCreateInstanceRequest(config, "", false, false, false, false, nil)

		require.Equal(t, string(authmode.Managed), create.AgentAuthMode)
		require.True(t, create.AgentAuthModeExplicit)
	})

	t.Run("standalone launch restores explicit recovery evidence", func(t *testing.T) {
		request := &ExecutorCreateRequest{
			Metadata: map[string]interface{}{
				MetadataKeyAgentAuthMode:         "managed",
				MetadataKeyAgentAuthModeExplicit: true,
			},
		}

		create := buildStandaloneCreateInstanceRequest(request, nil, "claude-acp", false, false, false, false, nil)

		require.Equal(t, string(authmode.Managed), create.AgentAuthMode)
		require.True(t, create.AgentAuthModeExplicit)
	})
}
