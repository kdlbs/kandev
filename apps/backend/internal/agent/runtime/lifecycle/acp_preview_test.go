package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/acpprovider"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/mcpmode"
	"github.com/stretchr/testify/require"
)

func TestLocalACPSelection(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	manager := &Manager{sessionManager: &SessionManager{}}
	req := &LaunchRequest{TaskID: "task", SessionID: "session", DeliveryStreamID: "stream", StartAgent: true}
	launch := &ExecutorCreateRequest{
		Protocol: "acp", AgentConfig: agents.NewClaudeACP(), ManagedRuntimeVersion: "0.109.0",
	}
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	manager.SetACPV2Enabled(true)
	require.True(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeSSH))

	// Every local structured ACP launch is eligible regardless of agent name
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

	// Disabled and out-of-scope launches keep their existing behavior.
	req.StartAgent = false
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeStandalone))
	req.StartAgent = true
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
	require.False(t, manager.prefersACPV2(req, launch, agentruntime.RuntimeDocker))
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

func TestACPPreviewRollbackFencesRetainedPromptBeforeAdmission(t *testing.T) {
	manager := &SessionManager{
		executorAdmission: func(ctx context.Context, _, _, _ string) (context.Context, error) {
			t.Fatal("retained v2 prompt reached executor admission")
			return ctx, nil
		},
	}
	client := agentctl.NewClient("127.0.0.1", 1, logger.Default(), agentctl.WithACPProtocolVersion(2))
	t.Cleanup(client.Close)
	execution := &AgentExecution{}
	execution.SetAgentCtlClientForTesting(client)
	_, err := manager.sendPrompt(t.Context(), execution, "new prompt", false, nil, true, sendPromptCallbacks{}, false)
	require.ErrorIs(t, err, errACPV2ReconnectRequired)
	require.ErrorIs(t, manager.callAgentctlPrompt(t.Context(), execution, "new prompt", nil, 1, false, ""), errACPV2ReconnectRequired)
	client.SetACPProtocolVersion(1)
	require.NoError(t, manager.acpPromptAdmission(execution))
}
