package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/acpprovider"
	"github.com/kandev/kandev/internal/common/mcpmode"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestLocalACPSelection(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	manager := &Manager{sessionManager: &SessionManager{}}
	req := &LaunchRequest{TaskID: "task", SessionID: "session", DeliveryStreamID: "stream", StartAgent: true}
	launch := &ExecutorCreateRequest{
		Protocol: "acp", AgentConfig: agents.NewClaudeACP(), ManagedRuntimeVersion: "0.109.0",
	}
	require.True(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	require.True(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeSSH))
	require.True(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeRemoteDocker))

	// Every eligible structured ACP launch is independent of agent name
	// or version. Native binary preference is not a protocol-selection input.
	require.True(t, manager.prefersACPV2(req, &ExecutorCreateRequest{
		Protocol: "acp", AgentConfig: agents.NewCodexACP(), ManagedRuntimeVersion: "9.9.9",
	}, agentruntime.RuntimeStandalone))
	unknown := agents.NewCustomACPAgent(agents.CustomACPAgentConfig{
		AgentID: "unknown-acp", AgentName: "unknown", Command: "unknown-acp",
	})
	require.True(t, manager.prefersACPV2(req, &ExecutorCreateRequest{
		Protocol: "acp", AgentConfig: unknown, ManagedRuntimeVersion: "0.0.1",
	}, agentruntime.RuntimeStandalone))
	require.True(t, manager.prefersACPV2(req, &ExecutorCreateRequest{
		Protocol: "acp", AgentConfig: agents.NewOpenCodeACP(),
		Metadata: map[string]interface{}{MetadataKeyNativeBinary: "opencode"},
	}, agentruntime.RuntimeStandalone))

	// Antigravity keeps v1 on every runtime because its launch needs the client
	// identity that the v2 adapter does not send.
	antigravity := &ExecutorCreateRequest{Protocol: "acp", AgentConfig: agents.NewAntigravityACP()}
	for _, runtime := range []agentruntime.Runtime{
		agentruntime.RuntimeStandalone, agentruntime.RuntimeSSH, agentruntime.RuntimeRemoteDocker,
	} {
		require.False(t, manager.prefersACPV2(req, antigravity, runtime), string(runtime))
	}

	// A workspace prepared without an agent records the same eligibility.
	for _, runtime := range []agentruntime.Runtime{
		agentruntime.RuntimeStandalone, agentruntime.RuntimeSSH, agentruntime.RuntimeRemoteDocker,
	} {
		req.StartAgent = false
		require.True(t, manager.prefersACPV2(req, launch, runtime), string(runtime))
	}
	req.StartAgent = true

	// Out-of-scope launches keep their existing behavior.
	req.IsPassthrough = true
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	req.IsPassthrough = false
	for _, mode := range []string{mcpmode.Config, mcpmode.Coordinator, mcpmode.Automation} {
		req.McpMode = mode
		require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	}
	req.McpMode = mcpmode.Task
	launch.ProviderGatewayAuth = &acpprovider.GatewayAuth{}
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	launch.ProviderGatewayAuth = nil
	launch.AuthPolicy = &acpcompat.AuthPolicy{MethodID: "oauth"}
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	launch.AuthPolicy = nil
	launch.AgentConfig = agents.NewCodexAppServer(true)
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	launch.AgentConfig = agents.NewClaudeACP()
	for _, runtime := range []agentruntime.Runtime{
		agentruntime.RuntimeDocker, agentruntime.RuntimeSprites, agentruntime.RuntimeKubernetes,
		agentruntime.RuntimePluginRemote, agentruntime.RuntimeUnknown,
	} {
		require.False(t, manager.prefersACPV2(req, launch, runtime), string(runtime))
	}
}

func TestLocalACPV2KeepsChosenNativeExecutable(t *testing.T) {
	dir := t.TempDir()
	opencodePath := filepath.Join(dir, "opencode")
	require.NoError(t, os.WriteFile(opencodePath, []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", dir)

	agent := agents.NewOpenCodeACP()
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newSeederTestLogger(t)}
	execReq := &ExecutorCreateRequest{
		AgentConfig:                  agent,
		Protocol:                     "acp",
		PreferACPV2:                  true,
		Metadata:                     map[string]interface{}{},
		ManagedRuntimeFamily:         "v2",
		ManagedRuntimeSource:         "native",
		ManagedRuntimeVersion:        "2.5.1",
		NativeRuntimeVersion:         "2.5.1",
		NativeRuntimeVersionEvidence: "2.5.1",
	}
	cmds, err := manager.buildExecutionAgentCommand(
		context.Background(), &LaunchRequest{}, execReq, nil, agent,
		agentruntime.RuntimeStandalone, true,
	)
	require.NoError(t, err)
	require.Equal(t, "opencode", cmds.args[0], "v2 negotiation must not force the managed package")
}

func TestRetainedACPAdmission(t *testing.T) {
	manager, execution, _, mock := initialDeliveryPersistenceFixture(t)
	execution.agentctl.SetACPProtocolVersion(2)
	_, err := manager.sendPrompt(t.Context(), execution, "new prompt", false, nil, true, sendPromptCallbacks{}, false)
	require.NoError(t, err)
	require.Contains(t, mock.getActionLog(), "agent.prompt")
}

// @covers AC-AGENTS-ACP-V2-001.2
func TestPreparedWorkspaceOffersACPV2WhenAgentStarts(t *testing.T) {
	for _, tc := range []struct {
		name         string
		executorType models.ExecutorType
		backendName  executor.Name
	}{
		{"local", models.ExecutorTypeLocal, executor.NameStandalone},
		{"ssh", models.ExecutorTypeSSH, executor.NameSSH},
		{"remote docker", models.ExecutorTypeRemoteDocker, executor.NameRemoteDocker},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolver := &countingProfileResolver{info: &AgentProfileInfo{ProfileID: "profile-1", AgentName: "auggie"}}
			manager, backend := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, resolver)
			backend.name = tc.backendName
			manager.executorRegistry.Register(backend)
			manager.sessionManager = &SessionManager{}
			server, capture := newProjectDeliveryHandoffServer(t, true)
			backend.client = newTestAgentctlClient(t, server.URL, manager.logger)

			execution, err := manager.Launch(t.Context(), &LaunchRequest{
				TaskID: "task-prepared", SessionID: "session-prepared", AgentProfileID: "profile-1",
				DeliveryStreamID: "stream-prepared", ExecutorType: string(tc.executorType),
				IsEphemeral: true, StartAgent: false,
			})
			require.NoError(t, err)
			require.Empty(t, capture.configureBodies())

			_, err = manager.configureAndStartAgentWithPreparedArgs(t.Context(), execution, execution.AgentArgs)
			require.NoError(t, err)
			configured := capture.configureBodies()
			require.Len(t, configured, 1)
			require.Equal(t, true, configured[0]["prefer_acp_v2"])
		})
	}
}
