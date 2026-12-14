//nolint:dupl,goconst // Native-binary ACP agents (Cursor, Kimi, Kiro, Omp, Qoder, Trae) follow the same minimal scaffold; differences are the binary name and subcommand. Shared literals (`CLI Passthrough`, `Show terminal directly instead of chat interface`, `{workspace}`) live in every peer file by convention.
package agents

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
	"github.com/kdlbs/kandev/apps/backend/pkg/agent"
)

//go:embed logos/omp_acp_light.svg
var ompACPLogoLight []byte

//go:embed logos/omp_acp_dark.svg
var ompACPLogoDark []byte

const ompACPBin = "omp"

// ompProxyMinRuntimeVersion is the native OMP version observed through the
// production adapter, provider routes, replacement resume, and filesystem
// audit.
const ompProxyMinRuntimeVersion = "19.4.7"

var (
	_ Agent                       = (*OmpACP)(nil)
	_ PassthroughAgent            = (*OmpACP)(nil)
	_ InferenceAgent              = (*OmpACP)(nil)
	_ ProviderQualifiedModelAgent = (*OmpACP)(nil)
	_ HarnessUpdateAgent          = (*OmpACP)(nil)
	_ NativeUpdateCheckAgent      = (*OmpACP)(nil)
	_ StateSpecAgent              = (*OmpACP)(nil)
	_ NativeRuntimeVersionAgent   = (*OmpACP)(nil)
)

// OmpACP implements Agent for the Oh My Pi (omp) coding agent via its native
// `omp acp` subcommand. Distributed as a single binary (bun-installed); BYO
// API key — omp reads any of the dozen provider env vars (ANTHROPIC_API_KEY,
// OPENAI_API_KEY, GEMINI_API_KEY, ...) directly.
type OmpACP struct {
	StandardPassthrough
}

func NewOmpACP() *OmpACP {
	return &OmpACP{
		StandardPassthrough: StandardPassthrough{
			PermSettings: emptyPermSettings,
			Cfg: PassthroughConfig{
				Supported:         true,
				Label:             "CLI Passthrough",
				Description:       "Show terminal directly instead of chat interface",
				PassthroughCmd:    NewCommand(ompACPBin),
				ModelFlag:         NewParam("--model", "{model}"),
				ResumeFlag:        NewParam("-c"),
				SessionResumeFlag: NewParam("--resume"),
				IdleTimeout:       3 * time.Second,
				BufferMaxBytes:    DefaultBufferMaxBytes,
			},
		},
	}
}

func (a *OmpACP) ID() string          { return "omp-acp" }
func (a *OmpACP) Name() string        { return "Oh My Pi ACP Agent" }
func (a *OmpACP) DisplayName() string { return ompACPBin }
func (a *OmpACP) Description() string {
	return "Oh My Pi (omp) coding agent using the ACP protocol via the `omp acp` subcommand."
}
func (a *OmpACP) Enabled() bool     { return true }
func (a *OmpACP) DisplayOrder() int { return 18 }

func (a *OmpACP) Logo(v LogoVariant) []byte {
	if v == LogoDark {
		return ompACPLogoDark
	}
	return ompACPLogoLight
}

func (a *OmpACP) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	result, err := Detect(ctx, WithCommand(ompACPBin))
	if err != nil {
		return result, err
	}
	result.SupportsMCP = true
	result.Capabilities = DiscoveryCapabilities{
		SupportsSessionResume: true,
	}
	return result, nil
}

func (a *OmpACP) BuildCommand(opts CommandOptions) Command {
	return Cmd(ompACPBin, "acp").Build()
}

// ProbeNativeRuntimeVersion reports the exact native OMP binary version. The
// command is credential-free and reads no user profile.
func (a *OmpACP) ProbeNativeRuntimeVersion(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, ompACPBin, "--version")
	cmd.Env = ompProbeEnvironment()
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("probe omp runtime version: %w", err)
	}
	fields := strings.Fields(strings.TrimSpace(string(output)))
	if len(fields) == 0 {
		return "", fmt.Errorf("omp runtime version output is empty")
	}
	candidate := strings.TrimPrefix(fields[0], "omp/")
	version, err := semver.NewVersion(candidate)
	if err != nil {
		return "", fmt.Errorf("omp runtime version %q is not a stable semver: %w", candidate, err)
	}
	if version.Prerelease() != "" {
		return "", fmt.Errorf("omp runtime version %q is not a stable semver", candidate)
	}
	return candidate, nil
}

// ompProbeEnvironment keeps platform launch variables but never forwards
// provider credentials, agent-profile directories, or proxy userinfo.
func ompProbeEnvironment() []string {
	var env []string
	for _, key := range []string{"PATH", "SystemRoot", "ComSpec", "PATHEXT", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL"} {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func (a *OmpACP) HarnessUpdate() HarnessUpdateSpec {
	return HarnessUpdateSpec{
		Package:       "@oh-my-pi/pi-coding-agent",
		UpdateCommand: NewCommand(ompACPBin, "update"),
	}
}

func (a *OmpACP) NativeUpdateCheck() NativeUpdateCheckSpec {
	return NativeUpdateCheckSpec{
		Command: NewCommand(ompACPBin, "update", "--check"),
		Parse:   ParseOmpUpdateCheck,
		Context: ompUpdateCheckContext(),
	}
}

func (a *OmpACP) Runtime() *RuntimeConfig {
	canRecover := true
	return &RuntimeConfig{
		Cmd:             Cmd(ompACPBin, "acp").Build(),
		WorkingDir:      "{workspace}",
		Env:             map[string]string{},
		ResourceLimits:  ResourceLimits{MemoryMB: 4096, CPUCores: 2.0, Timeout: time.Hour},
		Protocol:        agent.ProtocolACP,
		ProjectSkillDir: ".omp/skills",
		UserSkillDir:    ".omp/agent/skills",
		SessionConfig: SessionConfig{
			NativeSessionResume: true,
			CanRecover:          &canRecover,
			SessionDirTemplate:  "{home}/.omp",
		},
	}
}

func (a *OmpACP) RemoteAuth() *RemoteAuth { return nil }

// StateSpec qualifies the effective OMP agent directory for the observed
// loopback-proxy delivery. Stored /login OAuth and direct env-key delivery
// remain unqualified in this phase.
func (a *OmpACP) StateSpec() *AgentStateSpec {
	return &AgentStateSpec{
		StateSubdir: "omp",
		StateEnvVar: "PI_CODING_AGENT_DIR",
		CredentialEnvVars: []string{
			"ANTHROPIC_API_KEY",
			"OPENAI_API_KEY",
			"GEMINI_API_KEY",
			"GOOGLE_API_KEY",
			"OPENROUTER_API_KEY",
			"XAI_API_KEY",
			"META_API_KEY",
			"GROQ_API_KEY",
		},
		ConflictingEnvVars:    []string{"OMP_PROFILE", "PI_PROFILE", "PI_CONFIG_DIR"},
		DurableSafeDeliveries: []string{StateDeliveryLLMProxy},
		MinRuntimeVersion:     ompProxyMinRuntimeVersion,
		Qualified:             false,
	}
}

func (a *OmpACP) InstallScript() string {
	return "bun install -g @oh-my-pi/pi-coding-agent"
}

func (a *OmpACP) PermissionSettings() map[string]PermissionSetting {
	return emptyPermSettings
}

func (a *OmpACP) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		Supported: true,
		Command:   NewCommand(ompACPBin, "acp"),
	}
}

// ModelProvider returns the provider segment of an OMP model selector such as
// "anthropic/claude-sonnet". OMP reads every provider's key from the same
// environment, so the provider must qualify the credential binding.
func (a *OmpACP) ModelProvider(model string) string {
	provider, _, found := strings.Cut(model, "/")
	if !found {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(provider))
}

func (a *OmpACP) BillingType() usage.BillingType { return defaultBillingType() }
