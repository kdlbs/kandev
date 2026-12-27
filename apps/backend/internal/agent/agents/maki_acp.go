//nolint:dupl,goconst // Native-binary ACP agents (Goose, FreeHand, Maki, ...) follow the same minimal scaffold; differences are the binary name, argv, and auth surface. Shared literals live in every peer file by convention.
package agents

import (
	"context"
	_ "embed"
	"runtime"
	"time"

	"github.com/kandev/kandev/internal/agent/usage"
	"github.com/kandev/kandev/pkg/agent"
)

// Logos embed a 64px copy of Maki's MIT-licensed site icon
// (site/android-chrome-512x512.png). Maki publishes no SVG artwork.
//
//go:embed logos/maki_light.svg
var makiLogoLight []byte

//go:embed logos/maki_dark.svg
var makiLogoDark []byte

const (
	makiBin = "maki"
	// makiStateDir is Maki's home-relative state directory. It holds both the
	// provider sign-ins (auth/<provider>.json) and the saved sessions.
	makiStateDir = ".local/state/maki"
	// makiStateEnv moves the state directory away from makiStateDir.
	makiStateEnv = "XDG_STATE_HOME"
)

var (
	_ Agent               = (*MakiACP)(nil)
	_ PassthroughAgent    = (*MakiACP)(nil)
	_ InferenceAgent      = (*MakiACP)(nil)
	_ LoginAgent          = (*MakiACP)(nil)
	_ RuntimeReleaseAgent = (*MakiACP)(nil)
)

// MakiACP implements Agent for Maki using its native ACP v1 server
// (`maki acp`). Maki owns provider sign-in, permissions, configuration, and
// session storage; Kandev only declares the command surfaces and credential
// files.
type MakiACP struct {
	StandardPassthrough
}

func NewMakiACP() *MakiACP {
	return &MakiACP{
		StandardPassthrough: StandardPassthrough{
			PermSettings: emptyPermSettings,
			Cfg: PassthroughConfig{
				Supported:      true,
				Label:          "CLI Passthrough",
				Description:    "Show terminal directly instead of chat interface",
				PassthroughCmd: NewCommand(makiBin),
				ModelFlag:      NewParam("--model", "{model}"),
				// Maki animates its start screen until the first prompt, so the
				// terminal never goes idle for stdin delivery. "--" keeps a
				// one-word prompt such as "update" from running a subcommand.
				PromptFlag:        NewParam("--", "{prompt}"),
				ResumeFlag:        NewParam("-c"),
				SessionResumeFlag: NewParam("--resume"),
				IdleTimeout:       3 * time.Second,
				BufferMaxBytes:    DefaultBufferMaxBytes,
			},
		},
	}
}

func (a *MakiACP) ID() string          { return "maki-acp" }
func (a *MakiACP) Name() string        { return "Maki ACP Agent" }
func (a *MakiACP) DisplayName() string { return "Maki" }
func (a *MakiACP) Description() string {
	return "Maki coding agent using the ACP protocol via maki acp. Optimized for low context-token use."
}
func (a *MakiACP) Enabled() bool     { return true }
func (a *MakiACP) DisplayOrder() int { return 27 }

func (a *MakiACP) Logo(v LogoVariant) []byte {
	if v == LogoDark {
		return makiLogoDark
	}
	return makiLogoLight
}

func (a *MakiACP) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	// `maki acp` is a blocking server, so ask for its help instead. The
	// subcommand also filters unrelated binaries that happen to be named maki.
	result, err := Detect(ctx, WithCommandCheck(makiBin, "acp", "--help"))
	if err != nil {
		return result, err
	}
	if result.Available {
		result.SupportsMCP = true
		result.Capabilities = DiscoveryCapabilities{
			SupportsSessionResume: true,
		}
	}
	return result, nil
}

func (a *MakiACP) BuildCommand(_ CommandOptions) Command {
	return Cmd(makiBin, "acp").Build()
}

func (a *MakiACP) Runtime() *RuntimeConfig {
	canRecover := true
	return &RuntimeConfig{
		Cmd:            Cmd(makiBin, "acp").Build(),
		WorkingDir:     "{workspace}",
		ResourceLimits: DefaultResourceLimits,
		Protocol:       agent.ProtocolACP,
		// Container mounts and copied sign-ins use the default state directory,
		// so remove host, profile, and image overrides before starting Maki.
		StripEnv: []string{makiStateEnv},
		SessionConfig: SessionConfig{
			NativeSessionResume: true,
			CanRecover:          &canRecover,
			SessionDirTemplate:  "{home}/" + makiStateDir,
			SessionDirTarget:    "/root/" + makiStateDir,
		},
	}
}

// makiAuthFiles are the files `maki auth login` writes for Maki's hosted
// built-in providers. Each provider has its own file.
var makiAuthFiles = []string{
	makiStateDir + "/auth/anthropic.json",
	makiStateDir + "/auth/openai.json",
	makiStateDir + "/auth/google.json",
	makiStateDir + "/auth/copilot.json",
	makiStateDir + "/auth/xai.json",
	makiStateDir + "/auth/zai.json",
}

func (a *MakiACP) RemoteAuth() *RemoteAuth {
	return &RemoteAuth{
		Methods: []RemoteAuthMethod{
			{
				Type: remoteAuthMethodTypeFiles,
				SourceFiles: map[string][]string{
					"darwin": makiAuthFiles,
					"linux":  makiAuthFiles,
				},
				TargetRelDir: makiStateDir + "/auth",
			},
			{Type: "env", EnvVar: "ANTHROPIC_API_KEY"},
			{Type: "env", EnvVar: "OPENAI_API_KEY"},
			{Type: "env", EnvVar: "GEMINI_API_KEY"},
			{Type: "env", EnvVar: "OPENROUTER_API_KEY"},
		},
	}
}

// maki auth login without a provider opens Maki's provider picker (OAuth or
// API key).
func (a *MakiACP) LoginCommand() *LoginCommand {
	return &LoginCommand{
		Cmd:         makiLoginCommand(runtime.GOOS),
		Description: "Pick a model provider and sign in.",
	}
}

// makiLoginCommand saves sign-ins where Runtime().StripEnv makes sessions look
// for them. Windows has no env command, and Maki ignores the variable there.
func makiLoginCommand(goos string) []string {
	login := []string{makiBin, "auth", "login"}
	if goos == osWindows {
		return login
	}
	return append([]string{"env", "-u", makiStateEnv}, login...)
}

func (a *MakiACP) RuntimeReleaseSource() RuntimeReleaseSource {
	return RuntimeReleaseSource{GitHubRepository: "tontinton/maki", GuidanceURL: "https://maki.sh/docs/quick-start/"}
}

func (a *MakiACP) InstallScript() string {
	return makiInstallScript(runtime.GOOS)
}

func makiInstallScript(goos string) string {
	if goos == osWindows {
		// The POSIX installer would reach cmd.exe here. Windows users run
		// Maki's own PowerShell installer.
		return ""
	}
	// Keep the installer in a temporary file so curl failures cannot be hidden
	// by a successful sh exit status. MAKI_INSTALL_DIR points the official
	// installer at the first writable absolute directory already on PATH, so
	// the backend can discover `maki` immediately.
	return `set -eu
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
curl -fsSL https://maki.sh/install.sh -o "$tmp"
install_dir=""
old_ifs="$IFS"
set -f
IFS=:
for dir in ${PATH:-}; do
  [ -n "$dir" ] || continue
  case "$dir" in
    /*) ;;
    *) continue ;;
  esac
  dir=${dir%/}
  [ -n "$dir" ] || dir=/
  if [ -d "$dir" ] && [ -w "$dir" ]; then
    install_dir="$dir"
    break
  fi
done
IFS="$old_ifs"
set +f
if [ -z "$install_dir" ]; then
  echo "Error: no writable absolute directory is available on PATH for Maki" >&2
  exit 1
fi
MAKI_INSTALL_DIR="$install_dir" sh "$tmp"
# The binary Kandev launches is the one PATH resolves, so an older maki earlier
# on PATH must fail the install instead of running in its place. Compare files,
# not names: for a PATH entry that ends in a slash, dash prints dir//maki.
resolved="$(command -v maki || true)"
if ! [ "$resolved" -ef "$install_dir/maki" ]; then
  echo "Error: Maki installed at $install_dir/maki but PATH resolves maki to ${resolved:-nothing}" >&2
  exit 1
fi
"$install_dir/maki" acp --help >/dev/null 2>&1`
}

func (a *MakiACP) PermissionSettings() map[string]PermissionSetting {
	return emptyPermSettings
}

func (a *MakiACP) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		Supported: true,
		Command:   NewCommand(makiBin, "acp"),
	}
}

func (a *MakiACP) BillingType() usage.BillingType { return defaultBillingType() }
