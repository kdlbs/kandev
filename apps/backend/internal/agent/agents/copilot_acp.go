package agents

import (
	"context"
	_ "embed"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
	"github.com/kdlbs/kandev/apps/backend/pkg/agent"
)

//go:embed logos/copilot_light.svg
var copilotACPLogoLight []byte

//go:embed logos/copilot_dark.svg
var copilotACPLogoDark []byte

const (
	copilotACPPackage = "@github/copilot"
	// copilotACPMinRuntimeVersion is the reviewed CLI floor whose relocated
	// COPILOT_HOME was audited not to persist COPILOT_GITHUB_TOKEN.
	copilotACPMinRuntimeVersion = "1.0.116"
)

// CopilotACPAgentID is the registry identifier for Copilot's ACP provider.
const CopilotACPAgentID = "copilot-acp"

// copilotNativeBinary is the standalone CLI installed by the @github/copilot
// npm package. It remains available for discovery and preflight checks, but
// ACP launches always use the exact package pin.
const copilotNativeBinary = "copilot"

var (
	_ Agent                  = (*CopilotACP)(nil)
	_ PassthroughAgent       = (*CopilotACP)(nil)
	_ InferenceAgent         = (*CopilotACP)(nil)
	_ NativeBinaryAgent      = (*CopilotACP)(nil)
	_ ManagedNPMRuntimeAgent = (*CopilotACP)(nil)
	_ StateSpecAgent         = (*CopilotACP)(nil)
)

// CopilotACP implements Agent for GitHub Copilot using ACP protocol mode.
// It runs the same @github/copilot CLI with the --acp flag, speaking standard
// ACP over stdin/stdout. Used for A/B comparison against the Go SDK-based Copilot agent.
type CopilotACP struct {
	StandardPassthrough
}

func NewCopilotACP() *CopilotACP {
	return &CopilotACP{
		StandardPassthrough: StandardPassthrough{
			PermSettings: copilotPermSettings,
			Cfg: PassthroughConfig{
				Supported:         true,
				Label:             "CLI Passthrough",
				Description:       "Show terminal directly instead of chat interface",
				PassthroughCmd:    NewCommand("npx", "--yes", "--prefer-offline", copilotACPPackage),
				ModelFlag:         NewParam("--model", "{model}"),
				IdleTimeout:       3 * time.Second,
				BufferMaxBytes:    DefaultBufferMaxBytes,
				ResumeFlag:        NewParam("--continue"),
				SessionResumeFlag: NewParam("--resume"),
			},
		},
	}
}

func (a *CopilotACP) ID() string          { return CopilotACPAgentID }
func (a *CopilotACP) Name() string        { return "Copilot ACP Agent" }
func (a *CopilotACP) DisplayName() string { return "Copilot" }
func (a *CopilotACP) Description() string {
	return "GitHub Copilot coding agent using the ACP protocol over stdin/stdout."
}
func (a *CopilotACP) Enabled() bool     { return true }
func (a *CopilotACP) DisplayOrder() int { return 6 }

func (a *CopilotACP) Logo(v LogoVariant) []byte {
	if v == LogoDark {
		return copilotACPLogoDark
	}
	return copilotACPLogoLight
}

func (a *CopilotACP) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	// Check for the copilot CLI on PATH. Auth state is surfaced later by
	// the ACP probe, not by scanning ~/.copilot.
	result, err := Detect(ctx, WithCommand("copilot"))
	if err != nil {
		return result, err
	}
	result.SupportsMCP = true
	result.Capabilities = DiscoveryCapabilities{
		SupportsSessionResume: true,
	}
	return result, nil
}

// NativeBinaryName returns the standalone Copilot CLI name probed for in the
// execution environment. See NativeBinaryAgent.
func (a *CopilotACP) NativeBinaryName() string { return copilotNativeBinary }

func (a *CopilotACP) BuildCommand(opts CommandOptions) Command {
	return a.ManagedNPMRuntime().ACPCommand(opts.ManagedRuntimeVersion)
}

func (a *CopilotACP) ManagedNPMRuntime() ManagedNPMRuntimeSpec {
	return newManagedNPMRuntimeSpec(copilotACPPackage, "--acp")
}

func (a *CopilotACP) Runtime() *RuntimeConfig {
	canRecover := true
	return &RuntimeConfig{
		Cmd:             a.ManagedNPMRuntime().CachedACPCommand(),
		WorkingDir:      "{workspace}",
		Env:             map[string]string{},
		ResourceLimits:  ResourceLimits{MemoryMB: 4096, CPUCores: 2.0, Timeout: time.Hour},
		Protocol:        agent.ProtocolACP,
		ProjectSkillDir: ".agents/skills",
		UserSkillDir:    ".copilot/skills",
		SessionConfig: SessionConfig{
			NativeSessionResume: true,
			CanRecover:          &canRecover,
			SessionDirTemplate:  "{home}/.copilot",
		},
	}
}

func (a *CopilotACP) RemoteAuth() *RemoteAuth { return nil }

// StateSpec qualifies the relocated Copilot home for direct token delivery.
// Copilot has no RemoteAuth() method; the orchestrator resolves its profile
// env explicitly, and only that env route is durable-safe.
func (a *CopilotACP) StateSpec() *AgentStateSpec {
	return &AgentStateSpec{
		StateSubdir:           "copilot",
		StateEnvVar:           "COPILOT_HOME",
		CredentialEnvVars:     []string{"COPILOT_GITHUB_TOKEN"},
		DurableSafeDeliveries: []string{StateDeliveryAPIKey},
		RuntimePackage:        copilotACPPackage,
		MinRuntimeVersion:     copilotACPMinRuntimeVersion,
	}
}

// Verified per the user: `copilot login` is the dedicated sign-in
// subcommand for the GitHub Copilot CLI.
func (a *CopilotACP) LoginCommand() *LoginCommand {
	return &LoginCommand{
		Cmd:         []string{"copilot", "login"},
		Description: "Sign in with your GitHub account.",
	}
}

func (a *CopilotACP) InstallScript() string {
	return "npm install -g " + copilotACPPackage
}

func (a *CopilotACP) BillingType() usage.BillingType { return defaultBillingType() }

func (a *CopilotACP) PermissionSettings() map[string]PermissionSetting {
	return copilotPermSettings
}

// copilotPermSettings enumerates the GitHub Copilot CLI flags that benefit
// from being surfaced as curated profile toggles. At profile-creation time
// these seed the AgentProfile.CLIFlags list; the launch path then consults
// the profile (not this map) so users can freely add/toggle/remove entries.
//
// The CLI's `--autopilot` flag is intentionally omitted: empirical testing
// (see acp-debug captures) shows it does not suppress session/request_permission
// frames. Only `--allow-all-tools` and the other `--allow-all-*` flags do.
var copilotPermSettings = map[string]PermissionSetting{
	"long_context": {
		Supported:    true,
		Default:      false,
		Label:        "Long context",
		Description:  "Request a larger context window for new sessions on supported models. May use more AI credits.",
		ApplyMethod:  PermissionApplyMethodCLIFlag,
		CLIFlag:      "--context",
		CLIFlagValue: "long_context",
	},
	"allow_all_tools": {
		Supported: true,
		// Enabled by default so autonomous runs don't stall on per-tool-call
		// permission_request frames. kandev's UI can still surface and approve
		// them, but for typical orchestration it's just noise. The other
		// --allow-all-* toggles stay off as security defaults.
		Default:     true,
		Label:       "Allow all tools",
		Description: "Skip confirmation for every tool call (--allow-all-tools)",
		ApplyMethod: PermissionApplyMethodCLIFlag,
		CLIFlag:     "--allow-all-tools",
	},
	"allow_all_paths": {
		Supported:   true,
		Default:     false,
		Label:       "Allow all paths",
		Description: "Allow file access outside the workspace (--allow-all-paths)",
		ApplyMethod: PermissionApplyMethodCLIFlag,
		CLIFlag:     "--allow-all-paths",
	},
	"allow_all_urls": {
		Supported:   true,
		Default:     false,
		Label:       "Allow all URLs",
		Description: "Allow network access to any URL (--allow-all-urls)",
		ApplyMethod: PermissionApplyMethodCLIFlag,
		CLIFlag:     "--allow-all-urls",
	},
	"no_ask_user": {
		Supported:   true,
		Default:     false,
		Label:       "Disable ask_user tool",
		Description: "Agent works autonomously without asking clarifying questions (--no-ask-user)",
		ApplyMethod: PermissionApplyMethodCLIFlag,
		CLIFlag:     "--no-ask-user",
	},
}

// InferenceConfig returns configuration for one-shot inference using ACP.
func (a *CopilotACP) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		Supported: true,
		Command:   a.ManagedNPMRuntime().CachedACPCommand(),
	}
}
