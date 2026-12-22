//nolint:dupl,goconst // Native-binary ACP agents (Cursor, Kimi, Kiro, Omp, Qoder, Trae, Mistral Vibe) follow the same minimal scaffold; differences are the binary name and subcommand. Shared literals (`CLI Passthrough`, `Show terminal directly instead of chat interface`, `{workspace}`) live in every peer file by convention.
package agents

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/kandev/kandev/internal/agent/usage"
	"github.com/kandev/kandev/pkg/agent"
)

const mistralVibeACPBin = "vibe-acp"

// mistralVibeBin is the interactive TUI entry point from the same PyPI
// package. Passthrough mode shows a terminal directly, so it launches this
// binary; vibe-acp speaks ACP over stdin/stdout and cannot take terminal
// input.
const mistralVibeBin = "vibe"

// The mistral-vibe PyPI distribution provides the vibe, vibe-acp, and
// vibe-app-server binaries (verified against the [project.scripts] table of
// mistralai/mistral-vibe pyproject.toml on 2026-12-20). Vibe is not published
// on npm: the ACP implementation name "@mistralai/mistral-vibe" reported
// during initialize is an identifier string, not a package name, so the npm
// managed-runtime catalogue does not apply to this agent.

var (
	_ Agent                     = (*MistralVibeACP)(nil)
	_ PassthroughAgent          = (*MistralVibeACP)(nil)
	_ InferenceAgent            = (*MistralVibeACP)(nil)
	_ NativeRuntimeVersionAgent = (*MistralVibeACP)(nil)
	_ RuntimeReleaseAgent       = (*MistralVibeACP)(nil)
)

// MistralVibeACP implements Agent for the Mistral Vibe coding agent via its
// native vibe-acp binary. Distributed as the mistral-vibe PyPI package
// (uv tool install); Vibe signs in with a Mistral account or reads an
// optional MISTRAL_API_KEY override directly.
type MistralVibeACP struct {
	StandardPassthrough
}

func NewMistralVibeACP() *MistralVibeACP {
	return &MistralVibeACP{
		StandardPassthrough: StandardPassthrough{
			PermSettings: emptyPermSettings,
			Cfg: PassthroughConfig{
				Supported:      true,
				Label:          "CLI Passthrough",
				Description:    "Show terminal directly instead of chat interface",
				PassthroughCmd: NewCommand(mistralVibeBin),
				IdleTimeout:    3 * time.Second,
				BufferMaxBytes: DefaultBufferMaxBytes,
			},
		},
	}
}

func (a *MistralVibeACP) ID() string          { return "mistral-vibe-acp" }
func (a *MistralVibeACP) Name() string        { return "Mistral Vibe ACP Agent" }
func (a *MistralVibeACP) DisplayName() string { return "Mistral Vibe" }
func (a *MistralVibeACP) Description() string {
	return "Mistral Vibe coding agent using the ACP protocol via the native vibe-acp binary."
}
func (a *MistralVibeACP) Enabled() bool     { return true }
func (a *MistralVibeACP) DisplayOrder() int { return 26 }

// Logo returns nil: no brand asset is bundled for this agent yet. The Agent
// interface explicitly permits nil when a logo is unavailable.
func (a *MistralVibeACP) Logo(v LogoVariant) []byte { return nil }

func (a *MistralVibeACP) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	result, err := Detect(ctx, WithCommand(mistralVibeACPBin))
	if err != nil {
		return result, err
	}
	result.SupportsMCP = true
	// Session resume support is not claimed here: vibe-acp resume flags are
	// unverified, so discovery stays conservative until proven against a live
	// binary.
	result.Capabilities = DiscoveryCapabilities{}
	return result, nil
}

func (a *MistralVibeACP) BuildCommand(opts CommandOptions) Command {
	return Cmd(mistralVibeACPBin).Build()
}

// ProbeNativeRuntimeVersion reports the exact vibe-acp binary version. The
// command is credential-free and reads no user profile. Verified against
// vibe-acp 3.1.4: `vibe-acp --version` prints "vibe-acp 3.1.4".
func (a *MistralVibeACP) ProbeNativeRuntimeVersion(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, mistralVibeACPBin, "--version")
	cmd.Env = mistralVibeProbeEnvironment()
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("probe vibe-acp runtime version: %w", err)
	}
	return parseMistralVibeVersionOutput(string(output))
}

func parseMistralVibeVersionOutput(output string) (string, error) {
	fields := strings.Fields(strings.TrimSpace(output))
	if len(fields) < 2 {
		return "", fmt.Errorf("vibe-acp runtime version output is empty")
	}
	candidate := fields[len(fields)-1]
	version, err := semver.NewVersion(candidate)
	if err != nil {
		return "", fmt.Errorf("vibe-acp runtime version %q is not a stable semver: %w", candidate, err)
	}
	if version.Prerelease() != "" {
		return "", fmt.Errorf("vibe-acp runtime version %q is not a stable semver", candidate)
	}
	return candidate, nil
}

// mistralVibeProbeEnvironment keeps platform launch variables but never
// forwards provider credentials, agent-profile directories, or proxy userinfo.
func mistralVibeProbeEnvironment() []string {
	var env []string
	for _, key := range []string{"PATH", "SystemRoot", "ComSpec", "PATHEXT", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL"} {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func (a *MistralVibeACP) Runtime() *RuntimeConfig {
	return &RuntimeConfig{
		Cmd:        Cmd(mistralVibeACPBin).Build(),
		WorkingDir: "{workspace}",
		Env:        map[string]string{},
		// MISTRAL_API_KEY is declared so a key held by the credential
		// manager is injected into local launches; injection skips missing
		// values, so subscription login still needs no key.
		RequiredEnv:    []string{"MISTRAL_API_KEY"},
		ResourceLimits: ResourceLimits{MemoryMB: 4096, CPUCores: 2.0, Timeout: time.Hour},
		Protocol:       agent.ProtocolACP,
		SessionConfig: SessionConfig{
			// VIBE_HOME defaults to ~/.vibe; the unified session store lives
			// under logs/session/unified there.
			SessionDirTemplate: "{home}/.vibe",
		},
	}
}

// RemoteAuth offers MISTRAL_API_KEY as an env secret for remote launches so
// the credential manager resolves the key without its value appearing in
// profiles, logs, or UI responses. Local launches inherit the process
// environment or Vibe's own stored login; the key remains optional because
// subscription login needs no API key.
func (a *MistralVibeACP) RemoteAuth() *RemoteAuth {
	return &RemoteAuth{Methods: []RemoteAuthMethod{
		{Type: "env", EnvVar: "MISTRAL_API_KEY"},
	}}
}

// RuntimeReleaseSource declares read-only release metadata for the PyPI
// distribution. It never authorizes an installer for the externally owned
// executable.
func (a *MistralVibeACP) RuntimeReleaseSource() RuntimeReleaseSource {
	return RuntimeReleaseSource{
		GitHubRepository: "mistralai/mistral-vibe",
		GuidanceURL:      "https://pypi.org/project/mistral-vibe/",
	}
}

// InstallScript returns empty: the runtime is externally owned (manual
// update-capability class), so executor provisioning must not auto-run an
// installer. Operators install or update Vibe themselves; manual guidance
// stays available through RuntimeReleaseSource.GuidanceURL.
func (a *MistralVibeACP) InstallScript() string {
	return ""
}

func (a *MistralVibeACP) PermissionSettings() map[string]PermissionSetting {
	return emptyPermSettings
}

func (a *MistralVibeACP) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		Supported: true,
		Command:   NewCommand(mistralVibeACPBin),
	}
}

func (a *MistralVibeACP) BillingType() usage.BillingType { return defaultBillingType() }
