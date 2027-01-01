package lifecycle

import (
	"context"
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentruntime"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
)

func enforcedProjectProfileContext() mcpprofile.Context {
	policy := &mcpprofile.ProjectDelegationPolicy{
		Enforced: true, AllowedTools: mcpprofile.ProjectCoordinatorToolNames(),
	}
	profile := mcpprofile.New(
		mcpprofile.SurfaceProjectCoordinator,
		[]mcpprofile.Capability{mcpprofile.CapabilityUserQuestion}, nil,
	)
	profile.ProjectDelegation = policy
	return profile
}

func TestProjectDelegationLaunchFiltersToolsAndDeniesNativePermissions(t *testing.T) {
	mgr := newTestManager(t)
	profileContext := enforcedProjectProfileContext()
	req := &LaunchRequest{
		ProjectWorkspace: &ProjectWorkspaceAccess{ContextPath: "/context", Tier: "coordinator"},
		McpProfile:       &profileContext,
	}
	profile := &AgentProfileInfo{
		ProfileID: "coordinator-profile", AgentID: agents.CopilotACPAgentID,
		AgentName: agents.CopilotACPAgentID, AutoApprove: true,
	}
	cmds, err := mgr.buildAgentCommandWithContext(
		context.Background(), req, profile, agents.NewCopilotACP(), agentruntime.RuntimeStandalone, false,
	)
	if err != nil {
		t.Fatalf("buildAgentCommandWithContext: %v", err)
	}
	args := cmds.args
	if !slices.Contains(args, "--acp") {
		t.Fatalf("enforced command missing --acp: %v", args)
	}
	availableIndex := slices.Index(args, "--available-tools")
	if availableIndex < 0 {
		t.Fatalf("enforced command missing --available-tools: %v", args)
	}
	if !slices.Contains(args, "--disable-builtin-mcps") {
		t.Fatalf("enforced command missing --disable-builtin-mcps: %v", args)
	}
	denyIndex := slices.Index(args, "--deny-tool")
	if denyIndex < 0 || denyIndex+2 >= len(args) || args[denyIndex+1] != "shell" || args[denyIndex+2] != "write" {
		t.Fatalf("enforced command missing --deny-tool shell write: %v", args)
	}
	if slices.Contains(args, "--allow-all-tools") {
		t.Fatalf("enforced command carried --allow-all-tools: %v", args)
	}
	for _, tool := range mcpprofile.ProjectCoordinatorToolNames() {
		if !slices.Contains(args, "kandev-"+tool) {
			t.Fatalf("enforced command missing verified tool selector kandev-%s: %v", tool, args)
		}
	}
	if slices.Contains(args, "kandev-shell") || slices.Contains(args, "kandev-write") {
		t.Fatalf("enforced command selected native tools: %v", args)
	}
}

func TestProjectDelegationRejectsUnverifiedProfileAndResumeShapes(t *testing.T) {
	mgr := newTestManager(t)
	policy := enforcedProjectProfileContext()
	copilot := agents.NewCopilotACP()

	tests := []struct {
		name    string
		profile *AgentProfileInfo
		agent   agents.Agent
		req     *LaunchRequest
	}{
		{
			name: "profile CLI flags including allow-all-tools",
			profile: &AgentProfileInfo{
				ProfileID: "p", AgentID: agents.CopilotACPAgentID, AgentName: agents.CopilotACPAgentID,
				CLIFlags: []settingsmodels.CLIFlag{{Flag: "--allow-all-tools", Enabled: true}},
			},
			agent: copilot,
			req:   &LaunchRequest{McpProfile: &policy, ACPSessionID: "saved-advisory-session"},
		},
		{
			name: "profile command prefix",
			profile: &AgentProfileInfo{
				ProfileID: "p", AgentID: agents.CopilotACPAgentID, AgentName: agents.CopilotACPAgentID,
				CommandPrefix: "sandbox --",
			},
			agent: copilot,
			req:   &LaunchRequest{McpProfile: &policy},
		},
		{
			name: "selected plugins",
			profile: &AgentProfileInfo{
				ProfileID: "p", AgentID: agents.CopilotACPAgentID, AgentName: agents.CopilotACPAgentID,
				CopilotSelectedPlugins: []string{"market/harness"},
			},
			agent: copilot,
			req:   &LaunchRequest{McpProfile: &policy},
		},
		{
			name: "non-Copilot provider",
			profile: &AgentProfileInfo{
				ProfileID: "p", AgentID: "claude-acp", AgentName: "claude-acp",
			},
			agent: agents.NewClaudeACP(),
			req:   &LaunchRequest{McpProfile: &policy},
		},
		{
			name:    "passthrough session",
			profile: &AgentProfileInfo{ProfileID: "p", AgentID: agents.CopilotACPAgentID, AgentName: agents.CopilotACPAgentID},
			agent:   copilot,
			req:     &LaunchRequest{McpProfile: &policy, IsPassthrough: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateProjectDelegationLaunch(tt.req, tt.profile, tt.agent); err == nil {
				t.Fatal("validateProjectDelegationLaunch accepted unverified enforced launch")
			}
			if _, err := mgr.buildAgentCommandWithContext(
				context.Background(), tt.req, tt.profile, tt.agent, agentruntime.RuntimeStandalone, false,
			); err == nil {
				t.Fatal("buildAgentCommandWithContext built a command for unverified enforced launch")
			}
		})
	}

	// Invalid persisted project surface/policy also fails closed before input.
	badSurface := mcpprofile.New(mcpprofile.SurfaceKanbanTask, nil, nil)
	badSurface.ProjectDelegation = &mcpprofile.ProjectDelegationPolicy{Enforced: true, AllowedTools: []string{"shell"}}
	if _, err := mgr.buildAgentCommandWithContext(
		context.Background(),
		&LaunchRequest{McpProfile: &badSurface},
		&AgentProfileInfo{ProfileID: "p", AgentID: agents.CopilotACPAgentID, AgentName: agents.CopilotACPAgentID},
		copilot, agentruntime.RuntimeStandalone, false,
	); err == nil {
		t.Fatal("unverified project delegation policy built a command")
	}
}

func TestProjectDelegationLaunchForcesAutoApproveOverrideFalse(t *testing.T) {
	log := newTestRegistryLogger()
	registry := NewExecutorRegistry(log)
	backend := &createInstanceExecutor{MockExecutor: MockExecutor{name: executor.NameDocker}}
	registry.Register(backend)
	mgr := &Manager{
		executorRegistry:       registry,
		executorFallbackPolicy: ExecutorFallbackDeny,
		logger:                 log,
	}
	profileContext := enforcedProjectProfileContext()
	req := &LaunchRequest{
		ExecutorType:         "local_docker",
		EnvironmentFinalized: true,
		SessionID:            "session-1",
		McpMode:              "project-coordinator",
		McpProfile:           &profileContext,
		Metadata:             map[string]interface{}{"executor_id": "executor-1"},
	}
	_, _, _, err := mgr.launchBuildExecutorRequest(
		context.Background(), "instance-1", req, &testAgent{id: agents.CopilotACPAgentID},
		&AgentProfileInfo{AutoApprove: true}, "", "", "", nil,
	)
	if err != nil {
		t.Fatalf("launchBuildExecutorRequest: %v", err)
	}
	if backend.lastRequest == nil {
		t.Fatal("expected CreateInstance to run")
	}
	if backend.lastRequest.AutoApprovePermissions || backend.lastRequest.AutoApprovePermissionsOverride == nil ||
		*backend.lastRequest.AutoApprovePermissionsOverride {
		t.Fatalf("enforced override = auto %v override %v, want false/false",
			backend.lastRequest.AutoApprovePermissions, backend.lastRequest.AutoApprovePermissionsOverride)
	}
	if backend.lastRequest.McpProfile == nil || backend.lastRequest.McpProfile.ProjectDelegation == nil ||
		!backend.lastRequest.McpProfile.ProjectDelegation.Enforced {
		t.Fatalf("enforced policy missing from executor create request: %#v", backend.lastRequest.McpProfile)
	}
}

func TestProjectDelegationPolicyPersistsAndRestoresAcrossRecovery(t *testing.T) {
	profileContext := enforcedProjectProfileContext()
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", WorkspaceID: "workspace-1",
		McpProfile: &profileContext,
		Metadata:   map[string]interface{}{},
	}
	metadata := buildLaunchMetadata(req, "", "", "")
	if _, ok := metadata[mcpprofile.ProjectDelegationMetadataKey]; !ok {
		t.Fatalf("enforced policy missing from persisted launch metadata: %#v", metadata)
	}
	restored := restoreMcpProfileContext(metadata)
	if restored == nil || restored.Surface != mcpprofile.SurfaceProjectCoordinator {
		t.Fatalf("restored profile = %#v", restored)
	}
	if restored.ProjectDelegation == nil || !restored.ProjectDelegation.Enforced ||
		!slices.Equal(restored.ProjectDelegation.AllowedTools, mcpprofile.ProjectCoordinatorToolNames()) {
		t.Fatalf("restored project delegation = %#v", restored.ProjectDelegation)
	}
	// Restored profiles are still validated before command construction.
	copilot := agents.NewCopilotACP()
	if err := validateProjectDelegationLaunch(
		&LaunchRequest{McpProfile: restored},
		&AgentProfileInfo{ProfileID: "p", AgentID: agents.CopilotACPAgentID, AgentName: agents.CopilotACPAgentID},
		copilot,
	); err != nil {
		t.Fatalf("restored verified profile rejected: %v", err)
	}
}
