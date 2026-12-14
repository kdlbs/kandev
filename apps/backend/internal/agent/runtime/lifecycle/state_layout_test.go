package lifecycle

import (
	"context"
	"path"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/docker"
	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func stateLayoutRequest(executorType models.ExecutorType, agent agents.Agent) *ExecutorCreateRequest {
	return &ExecutorCreateRequest{
		SessionID:        "session-layout",
		TaskID:           "task-layout",
		ExecutorType:     string(executorType),
		Env:              map[string]string{"OPENAI_API_KEY": "sk-test"},
		Metadata:         map[string]interface{}{},
		AgentConfig:      agent,
		StateLayoutKnown: true,
	}
}

func TestSessionStateLayoutFreshDockerSelectsDurablePlane(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	persisted := ""
	req.PersistStateLayout = func(_ context.Context, layout string) error {
		persisted = layout
		return nil
	}
	require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
	require.Equal(t, string(models.TaskSessionStateLayoutDurableStateV1), persisted)
	require.Equal(t, path.Join(agentStateSessionsRoot, sessionStateHash(req.SessionID), "codex"), req.Env["CODEX_HOME"])
}

func TestSessionStateLayoutFreshUnqualifiedAgentStaysEphemeral(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	req.Env = map[string]string{}
	require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
	require.Equal(t, string(models.TaskSessionStateLayoutEphemeralHomeOnly), req.StateLayout)
	require.Empty(t, req.Env["CODEX_HOME"])
}

func TestSessionStateLayoutHistoricalDockerKeepsHostDir(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	req.StateLayoutKnown = false
	req.PreviousExecutionID = "previous-execution"
	require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
	require.Equal(t, string(models.TaskSessionStateLayoutLegacyDockerHostDir), req.StateLayout)
}

func TestSessionStateLayoutHistoricalSSHKeepsRemoteHome(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeSSH, agents.NewCodexACP())
	req.StateLayoutKnown = false
	req.PreviousExecutionID = "previous-execution"
	require.NoError(t, resolveSSHStateLayout(context.Background(), req,
		SSHRemotePlatform{GOOS: "linux", GOARCH: "amd64"}))
	require.Equal(t, string(models.TaskSessionStateLayoutLegacyHome), req.StateLayout)
	require.Empty(t, req.Env["CODEX_HOME"])
}

func TestSessionStateLayoutWindowsSSHStaysEphemeral(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeSSH, agents.NewCodexACP())
	require.NoError(t, resolveSSHStateLayout(context.Background(), req,
		SSHRemotePlatform{GOOS: "windows", GOARCH: "amd64"}))
	require.Equal(t, string(models.TaskSessionStateLayoutEphemeralHomeOnly), req.StateLayout)
}

func TestSessionStateLayoutExecutorAuthModeKeepsDestinationHome(t *testing.T) {
	t.Parallel()

	t.Run("ssh", func(t *testing.T) {
		req := stateLayoutRequest(models.ExecutorTypeSSH, agents.NewCodexACP())
		req.AgentAuthMode = authmode.Executor
		require.NoError(t, resolveSSHStateLayout(context.Background(), req,
			SSHRemotePlatform{GOOS: "linux", GOARCH: "amd64"}))
		require.Equal(t, string(models.TaskSessionStateLayoutEphemeralHomeOnly), req.StateLayout)
		require.Empty(t, req.Env["CODEX_HOME"])
	})

	for _, executorType := range []models.ExecutorType{
		models.ExecutorTypeLocalDocker,
		models.ExecutorTypeRemoteDocker,
		models.ExecutorTypeSprites,
	} {
		t.Run(string(executorType), func(t *testing.T) {
			req := stateLayoutRequest(executorType, agents.NewCodexACP())
			req.AgentAuthMode = authmode.Executor
			require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
			require.Equal(t, string(models.TaskSessionStateLayoutEphemeralHomeOnly), req.StateLayout)
			require.Empty(t, req.Env["CODEX_HOME"])
		})
	}

	t.Run("kubernetes", func(t *testing.T) {
		req := stateLayoutRequest(models.ExecutorTypeKubernetes, agents.NewCodexACP())
		req.AgentAuthMode = authmode.Executor
		req.Metadata[MetadataKeyKubernetesStorageLayout] = string(kubeexecutor.StorageLayoutSplitV1)
		plan, durable, err := kubernetesResolveSessionAgentState(req)
		require.NoError(t, err)
		require.False(t, durable)
		require.Empty(t, plan.Dir)
	})
}

func TestSessionStateLayoutPinnedDurableRejectsExecutorAuthMode(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeSSH, agents.NewCodexACP())
	req.AgentAuthMode = authmode.Executor
	req.StateLayout = string(models.TaskSessionStateLayoutDurableStateV1)
	req.StateLayoutKnown = true

	require.ErrorContains(t, resolveSSHStateLayout(context.Background(), req,
		SSHRemotePlatform{GOOS: "linux", GOARCH: "amd64"}), "incompatible with the current credentials")
}

func TestSessionStateLayoutPinnedDurableRejectsUnqualifiedCredentials(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	req.StateLayout = string(models.TaskSessionStateLayoutDurableStateV1)
	req.StateLayoutKnown = true
	req.Env = map[string]string{}
	require.ErrorContains(t, resolveAndPersistStateLayout(context.Background(), req), "not qualified")
}

func TestSessionStateLayoutPinnedEphemeralStaysEphemeralAfterQualification(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	req.StateLayout = string(models.TaskSessionStateLayoutEphemeralHomeOnly)
	req.StateLayoutKnown = true
	require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
	require.Equal(t, string(models.TaskSessionStateLayoutEphemeralHomeOnly), req.StateLayout)
	require.Empty(t, req.Env["CODEX_HOME"])
}

func TestSessionStateLayoutKubernetesDefersPinToEnvironment(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeKubernetes, agents.NewCodexACP())
	req.StateLayoutKnown = false
	req.Metadata[MetadataKeyKubernetesStorageLayout] = string(kubeexecutor.StorageLayoutSplitV1)
	require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
	require.False(t, req.StateLayoutKnown, "Kubernetes records its pin after resolving the environment layout")
	require.Empty(t, req.Env["CODEX_HOME"], "the Kubernetes environment builder owns the state env")
}

func TestKubernetesSessionPinAdoptsDurableHomeWithoutExecutionRow(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeKubernetes, agents.NewCodexACP())
	req.Metadata[MetadataKeyKubernetesStorageLayout] = string(kubeexecutor.StorageLayoutSplitV1)
	req.StateLayout = string(models.TaskSessionStateLayoutDurableStateV1)
	req.StateLayoutKnown = true

	plan, durable, err := kubernetesResolveSessionAgentState(req)
	require.NoError(t, err)
	require.True(t, durable)
	require.Equal(t, path.Join(kubernetesDurableStateSessionsRoot, sessionStateHash(req.SessionID), "codex"), plan.Dir)
	require.Equal(t, string(agents.StatePolicyDurableStateRoot),
		getMetadataString(req.Metadata, MetadataKeyKubernetesAgentStatePolicy))
}

func TestKubernetesSessionPinRejectsUnqualifiedCredentials(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeKubernetes, agents.NewCodexACP())
	req.Metadata[MetadataKeyKubernetesStorageLayout] = string(kubeexecutor.StorageLayoutSplitV1)
	req.StateLayout = string(models.TaskSessionStateLayoutDurableStateV1)
	req.StateLayoutKnown = true
	req.Env = map[string]string{}

	_, _, err := kubernetesResolveSessionAgentState(req)
	require.ErrorContains(t, err, "pinned durable agent state is incompatible")
}

func TestDockerStateVolumeIdentityIsEnvironmentScoped(t *testing.T) {
	first := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	first.TaskEnvironmentID = "environment-a"
	second := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	second.TaskEnvironmentID = "environment-a"
	sibling := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	sibling.TaskEnvironmentID = "environment-b"

	require.Equal(t, dockerStateVolumeName(first), dockerStateVolumeName(second))
	require.NotEqual(t, dockerStateVolumeName(first), dockerStateVolumeName(sibling))
	labels := dockerStateVolumeLabels(first)
	require.Equal(t, "true", labels["kandev.managed"])
	require.Equal(t, "environment-a", labels["kandev.environment_id"])
}

func TestDurableStateRejectsMixedClaudeCredentials(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewClaudeACP())
	req.Env = map[string]string{
		"ANTHROPIC_API_KEY":       "sk-canary",
		"CLAUDE_CODE_OAUTH_TOKEN": "oauth-canary",
	}
	require.NoError(t, nil)
	require.False(t, durableStateEligible(req))
}

func TestDurableStateRequiresQualifiedDeclaration(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCursorACP())
	req.Env = map[string]string{"CURSOR_API_KEY": "canary"}
	require.False(t, durableStateEligible(req))
}

func TestSessionStateLayoutKnownEmptyIsUnpinnedEvenWithRuntimeRow(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	req.StateLayout = ""
	req.StateLayoutKnown = true
	req.PreviousExecutionID = "failed-launch"
	persisted := ""
	req.PersistStateLayout = func(_ context.Context, layout string) error {
		persisted = layout
		return nil
	}
	require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
	require.Equal(t, string(models.TaskSessionStateLayoutDurableStateV1), persisted)
	require.Equal(t, persisted, req.StateLayout)
}

func TestSessionStateLayoutHistoricalNullKeepsLegacyAfterRuntimeLoss(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeLocalDocker, agents.NewCodexACP())
	req.StateLayoutKnown = false
	req.PreviousExecutionID = "previous"
	req.PersistStateLayout = func(context.Context, string) error { return nil }
	require.NoError(t, resolveAndPersistStateLayout(context.Background(), req))
	require.Equal(t, string(models.TaskSessionStateLayoutLegacyDockerHostDir), req.StateLayout)
}

func TestVerifyDockerStateMountUsesInspectedVolumeIdentity(t *testing.T) {
	info := &docker.ContainerInfo{MountDetails: []docker.MountInfo{{
		Type: "volume", Name: "kandev-state-123",
		Source:      "/var/lib/docker/volumes/kandev-state-123/_data",
		Destination: agentStateSessionsRoot, ReadWrite: true,
	}}}
	require.NoError(t, verifyDockerStateMount(info, "kandev-state-123"))
	require.Error(t, verifyDockerStateMount(info, "other-volume"))

	sourceOnly := &docker.ContainerInfo{Mounts: []string{"/var/lib/docker/volumes/kandev-state-123/_data"}}
	require.Error(t, verifyDockerStateMount(sourceOnly, "kandev-state-123"),
		"a source-path-only mount list must not satisfy the pinned volume identity")
}

func TestKubernetesKnownEmptyPinIgnoresFailedLaunchHistory(t *testing.T) {
	req := stateLayoutRequest(models.ExecutorTypeKubernetes, agents.NewCodexACP())
	req.StateLayout = ""
	req.StateLayoutKnown = true
	req.PreviousExecutionID = "failed-launch"
	req.Metadata[MetadataKeyKubernetesStorageLayout] = string(kubeexecutor.StorageLayoutSplitV1)

	plan, durable, err := kubernetesResolveSessionAgentState(req)
	require.NoError(t, err)
	require.True(t, durable)
	require.Equal(t, path.Join(kubernetesDurableStateSessionsRoot, sessionStateHash(req.SessionID), "codex"), plan.Dir)
}
