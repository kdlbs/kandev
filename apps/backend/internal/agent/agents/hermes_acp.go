//nolint:dupl,goconst // Native-binary ACP agents (Kiro, Qoder, Hermes, ...) follow the same minimal scaffold; differences are the binary name, argv, and auth surface. Shared literals live in every peer file by convention.
package agents

import (
	"context"
	_ "embed"
	"os/exec"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
	"github.com/kdlbs/kandev/apps/backend/pkg/agent"
)

//go:embed logos/hermes_light.svg
var hermesLogoLight []byte

//go:embed logos/hermes_dark.svg
var hermesLogoDark []byte

const hermesBin = "hermes"

// hermesCheckRetryTimeout bounds the second ACP check.
// commandCheckTimeout + hermesCheckRetryTimeout stays inside the 15s
// detection sweep budget.
const hermesCheckRetryTimeout = 8 * time.Second

// hermesCommandCheckRunner runs one bounded ACP check.
var hermesCommandCheckRunner = runCommandCheck

var (
	_ Agent            = (*HermesACP)(nil)
	_ PassthroughAgent = (*HermesACP)(nil)
	_ InferenceAgent   = (*HermesACP)(nil)
	_ LoginAgent       = (*HermesACP)(nil)
)

// HermesACP implements Agent for Nous Research's Hermes Agent using native
// ACP over stdin/stdout (`hermes acp`). Hermes is installed as a Python
// package by the official installer, which bundles the `[acp]` extra, so the
// launch command is the bare `hermes` binary.
type HermesACP struct {
	StandardPassthrough
}

func NewHermesACP() *HermesACP {
	return &HermesACP{
		StandardPassthrough: StandardPassthrough{
			PermSettings: emptyPermSettings,
			Cfg: PassthroughConfig{
				Supported:         true,
				Label:             "CLI Passthrough",
				Description:       "Show terminal directly instead of chat interface",
				PassthroughCmd:    NewCommand(hermesBin, "chat"),
				ModelFlag:         NewParam("--model", "{model}"),
				ResumeFlag:        NewParam("--continue"),
				SessionResumeFlag: NewParam("--resume"),
				IdleTimeout:       3 * time.Second,
				BufferMaxBytes:    DefaultBufferMaxBytes,
			},
		},
	}
}

func (a *HermesACP) ID() string          { return "hermes-acp" }
func (a *HermesACP) Name() string        { return "Hermes ACP Agent" }
func (a *HermesACP) DisplayName() string { return "Hermes" }
func (a *HermesACP) Description() string {
	return "Nous Research Hermes coding agent using the ACP protocol via hermes acp."
}
func (a *HermesACP) Enabled() bool     { return true }
func (a *HermesACP) DisplayOrder() int { return 21 }

func (a *HermesACP) Logo(v LogoVariant) []byte {
	if v == LogoDark {
		return hermesLogoDark
	}
	return hermesLogoLight
}

func (a *HermesACP) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	result, err := Detect(ctx, withHermesACPCheck(commandCheckTimeout, hermesCheckRetryTimeout))
	if err != nil || !result.Available {
		return result, err
	}
	result.SupportsMCP = true
	result.Capabilities = DiscoveryCapabilities{
		SupportsSessionResume: true,
	}
	return result, nil
}

// withHermesACPCheck checks the ACP extra, measuring once more only when the
// first bound elapsed before the check answered. A missing binary and a nonzero
// exit are conclusive on their own — re-running them would only add latency to
// an install that is already known to be unusable.
func withHermesACPCheck(first, second time.Duration) DetectOption {
	return func(ctx context.Context) (bool, string, error) {
		path, err := exec.LookPath(hermesBin)
		if err != nil {
			return false, "", nil
		}
		found, timedOut, err := hermesCommandCheckRunner(ctx, path, first, "acp", "--check")
		if err != nil {
			return false, "", err
		}
		if found {
			return true, path, nil
		}
		if !timedOut {
			return false, "", nil
		}
		found, _, err = hermesCommandCheckRunner(ctx, path, second, "acp", "--check")
		if err != nil {
			return false, "", err
		}
		if !found {
			return false, "", nil
		}
		return true, path, nil
	}
}

func (a *HermesACP) BuildCommand(_ CommandOptions) Command {
	return Cmd(hermesBin, "acp").Build()
}

func (a *HermesACP) Runtime() *RuntimeConfig {
	canRecover := true
	return &RuntimeConfig{
		Cmd:        Cmd(hermesBin, "acp").Build(),
		WorkingDir: "{workspace}",
		Env: map[string]string{
			// Hermes starts every globally configured MCP server from
			// ~/.hermes/config.yaml before its ACP loop begins. Kandev owns
			// MCP itself and passes session servers through ACP session/new,
			// so the global startup is redundant — and an unrelated slow
			// server would otherwise delay initialize. Only the global
			// discovery is skipped; session/new MCP servers still register.
			"HERMES_ACP_SKIP_CONFIGURED_MCP": "1",
		},
		ResourceLimits: ResourceLimits{MemoryMB: 4096, CPUCores: 2.0, Timeout: time.Hour},
		Protocol:       agent.ProtocolACP,
		UserSkillDir:   ".hermes/skills",
		SessionConfig: SessionConfig{
			NativeSessionResume: true,
			CanRecover:          &canRecover,
			SessionDirTemplate:  "{home}/.hermes",
			SessionDirTarget:    "/root/.hermes",
		},
	}
}

func (a *HermesACP) RemoteAuth() *RemoteAuth {
	return &RemoteAuth{
		Methods: []RemoteAuthMethod{
			{
				Type:  remoteAuthMethodTypeFiles,
				Label: remoteAuthLabelCopyFiles,
				SourceFiles: map[string][]string{
					"darwin": {".hermes/.env", ".hermes/config.yaml"},
					"linux":  {".hermes/.env", ".hermes/config.yaml"},
				},
				// Credentials + provider/model config only — sessions, skills,
				// checkpoints, and state.db are deliberately excluded.
				TargetRelDir: ".hermes",
			},
		},
	}
}

// hermes model is the interactive provider/model setup wizard (add providers,
// OAuth flows, API keys). Credentials land in ~/.hermes/.env + config.yaml.
func (a *HermesACP) LoginCommand() *LoginCommand {
	return &LoginCommand{
		Cmd:         []string{hermesBin, "model"},
		Description: "Configure provider credentials and select a model.",
	}
}

func (a *HermesACP) InstallScript() string {
	return "curl -fsSL https://hermes-agent.nousresearch.com/install.sh | bash"
}

func (a *HermesACP) PermissionSettings() map[string]PermissionSetting {
	return emptyPermSettings
}

func (a *HermesACP) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		Supported: true,
		Command:   NewCommand(hermesBin, "acp"),
	}
}

func (a *HermesACP) BillingType() usage.BillingType { return defaultBillingType() }
