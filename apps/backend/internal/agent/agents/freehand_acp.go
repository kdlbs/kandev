//nolint:dupl,goconst // Native-binary ACP agents (Hermes, FreeHand, ...) follow the same minimal scaffold; differences are the binary name, argv, and auth surface. Shared literals live in every peer file by convention.
package agents

import (
	"context"
	_ "embed"
	"runtime"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
	"github.com/kdlbs/kandev/apps/backend/pkg/agent"
)

// Logos derive from Microsoft FreeHand's MIT-licensed repository artwork
// (src/freehand/web/favicon.svg).
//
//go:embed logos/freehand_light.svg
var freehandLogoLight []byte

//go:embed logos/freehand_dark.svg
var freehandLogoDark []byte

const freehandBin = "freehand"

// freehandAnthropicProviderSetupScript selects FreeHand's Anthropic provider
// on a remote executor. ANTHROPIC_API_KEY alone does not change FreeHand's
// default provider, so the setup script merges the provider key into the
// destination config while preserving every other setting.
//
//nolint:dupword // Shell if/fi and path tokens repeat inside the embedded script.
const freehandAnthropicProviderSetupScript = `config_dir="${FREEHAND_HOME:-${HOME}/.freehand}"
mkdir -p "$config_dir"
config="$config_dir/config.json"
python_bin=""
if command -v python3 >/dev/null 2>&1; then
  python_bin="$(command -v python3)"
else
  freehand_bin="$(command -v freehand 2>/dev/null || true)"
  if [ -n "$freehand_bin" ]; then
    shebang="$(sed -n '1s/^#!//p' "$freehand_bin")"
    case "$shebang" in
      /*) python_bin="$shebang" ;;
      "/usr/bin/env "*) python_bin="${shebang#/usr/bin/env }" ;;
    esac
  fi
fi
if [ -n "$python_bin" ]; then
  "$python_bin" - "$config" <<'PY'
import json, os, sys, tempfile
path = sys.argv[1]
try:
    with open(path, encoding="utf-8") as handle:
        config = json.load(handle)
except FileNotFoundError:
    config = {}
if not isinstance(config, dict):
    raise SystemExit("FreeHand config is not a JSON object: " + path)
config["provider"] = "anthropic"
fd, temporary = tempfile.mkstemp(prefix=".config.", dir=os.path.dirname(path) or ".")
try:
    with os.fdopen(fd, "w", encoding="utf-8") as handle:
        json.dump(config, handle, ensure_ascii=False, separators=(",", ":"))
        handle.write("\n")
    os.chmod(temporary, 0o600)
    os.replace(temporary, path)
except BaseException:
    os.unlink(temporary)
    raise
PY
else
  if [ -f "$config" ]; then
    echo "Error: Python is unavailable to update FreeHand config at $config" >&2
    exit 1
  fi
  umask 077
  printf '%s\n' '{"provider":"anthropic"}' > "$config"
  chmod 600 "$config"
fi`

var (
	_ Agent            = (*FreeHandACP)(nil)
	_ PassthroughAgent = (*FreeHandACP)(nil)
	_ InferenceAgent   = (*FreeHandACP)(nil)
	_ LoginAgent       = (*FreeHandACP)(nil)
)

// FreeHandACP implements Agent for Microsoft FreeHand using its native ACP v1
// server (`freehand acp`). FreeHand owns provider sign-in, model choice,
// configuration, and session storage; Kandev only declares the command
// surfaces and credential files.
type FreeHandACP struct {
	StandardPassthrough
}

func NewFreeHandACP() *FreeHandACP {
	return &FreeHandACP{
		StandardPassthrough: StandardPassthrough{
			PermSettings: emptyPermSettings,
			Cfg: PassthroughConfig{
				Supported:         true,
				Label:             "CLI Passthrough",
				Description:       "Show terminal directly instead of chat interface",
				PassthroughCmd:    NewCommand(freehandBin),
				ModelFlag:         NewParam("--model", "{model}"),
				ResumeFlag:        NewParam("-c"),
				SessionResumeFlag: NewParam("--resume"),
				IdleTimeout:       3 * time.Second,
				BufferMaxBytes:    DefaultBufferMaxBytes,
			},
		},
	}
}

func (a *FreeHandACP) ID() string          { return "freehand-acp" }
func (a *FreeHandACP) Name() string        { return "FreeHand ACP Agent" }
func (a *FreeHandACP) DisplayName() string { return "FreeHand" }
func (a *FreeHandACP) Description() string {
	return "Microsoft FreeHand coding agent using the ACP protocol via freehand acp."
}
func (a *FreeHandACP) Enabled() bool     { return true }
func (a *FreeHandACP) DisplayOrder() int { return 25 }

func (a *FreeHandACP) Logo(v LogoVariant) []byte {
	if v == LogoDark {
		return freehandLogoDark
	}
	return freehandLogoLight
}

func (a *FreeHandACP) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	result, err := Detect(ctx, WithCommandCheck(freehandBin, "--version"))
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

func (a *FreeHandACP) BuildCommand(_ CommandOptions) Command {
	return Cmd(freehandBin, "acp").Build()
}

func (a *FreeHandACP) Runtime() *RuntimeConfig {
	canRecover := true
	return &RuntimeConfig{
		Cmd:            Cmd(freehandBin, "acp").Build(),
		WorkingDir:     "{workspace}",
		ResourceLimits: DefaultResourceLimits,
		Protocol:       agent.ProtocolACP,
		SessionConfig: SessionConfig{
			NativeSessionResume: true,
			CanRecover:          &canRecover,
			SessionDirTemplate:  "{home}/.freehand",
			SessionDirTarget:    "/root/.freehand",
		},
	}
}

func (a *FreeHandACP) RemoteAuth() *RemoteAuth {
	return &RemoteAuth{
		Methods: []RemoteAuthMethod{
			{
				Type: remoteAuthMethodTypeFiles,
				// `freehand login` stores ChatGPT and saved API keys in
				// auth.json. Sessions and config.json stay on the host, and
				// Copilot keeps its own SDK-managed secure store.
				SourceFiles: map[string][]string{
					"darwin": {".freehand/auth.json"},
					"linux":  {".freehand/auth.json"},
				},
				TargetRelDir: ".freehand",
			},
			{Type: "env", EnvVar: "OPENAI_API_KEY"},
			{
				Type:        "env",
				EnvVar:      "ANTHROPIC_API_KEY",
				SetupHint:   "Selects FreeHand's Anthropic provider and authenticates with this key.",
				SetupScript: freehandAnthropicProviderSetupScript,
			},
		},
	}
}

// freehand login runs the ChatGPT sign-in and stores the result in
// ~/.freehand/auth.json. The login action exposes only that sign-in; other
// providers use `freehand login <provider>` from a host shell.
func (a *FreeHandACP) LoginCommand() *LoginCommand {
	return &LoginCommand{
		Cmd:         []string{freehandBin, "login"},
		Description: "Sign in with your ChatGPT plan.",
	}
}

func (a *FreeHandACP) InstallScript() string {
	return freehandInstallScript(runtime.GOOS)
}

func freehandInstallScript(goos string) string {
	if goos == osWindows {
		// The official installer is POSIX shell, and FreeHand supports
		// Windows only through WSL.
		return ""
	}
	// Keep the installer in a temporary file so curl failures cannot be hidden
	// by a successful bash exit status. uv honors UV_TOOL_BIN_DIR, so the
	// official installer links `freehand` into the first writable absolute
	// directory already on PATH and the backend can discover it immediately.
	return `set -eu
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
curl -fsSL https://raw.githubusercontent.com/microsoft/FreeHand/main/install.sh -o "$tmp"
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
  echo "Error: no writable absolute directory is available on PATH for FreeHand" >&2
  exit 1
fi
UV_TOOL_BIN_DIR="$install_dir" bash "$tmp"
command -v freehand >/dev/null 2>&1
freehand --version >/dev/null 2>&1`
}

func (a *FreeHandACP) PermissionSettings() map[string]PermissionSetting {
	return emptyPermSettings
}

func (a *FreeHandACP) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		Supported: true,
		Command:   NewCommand(freehandBin, "acp"),
	}
}

func (a *FreeHandACP) BillingType() usage.BillingType { return defaultBillingType() }
