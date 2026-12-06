---
status: draft
system: agents
requirements:
  - REQ-AGENTS-FREEHAND-ACP-001
  - REQ-AGENTS-FREEHAND-ACP-002
  - REQ-AGENTS-FREEHAND-ACP-003
  - REQ-AGENTS-FREEHAND-ACP-004
---

# FreeHand ACP agent system design

## Purpose and boundaries

`agents.FreeHandACP` declares FreeHand's identity, discovery, launch,
passthrough, login, install, and remote credential contract. It follows the
native-binary built-in agent shape used by `agents.HermesACP`. Model access,
provider choice, tool execution, MCP connections, and session storage belong
to the `freehand` executable. Kandev adds no profile provider picker, no ACP
adaptation, and no new frontend component. The remote Anthropic credential
selection only sets FreeHand's destination provider key.

## Components

| Surface | Command | Requirement |
|---|---|---|
| Detection | `freehand --version` through `WithCommandCheck` | REQ-AGENTS-FREEHAND-ACP-001 |
| Structured session, inference, probe | `freehand acp` | REQ-AGENTS-FREEHAND-ACP-002 |
| Passthrough | `freehand`, `--model {model}`, `-c`, `--resume {id}` | REQ-AGENTS-FREEHAND-ACP-002 |
| Login | `freehand login` | REQ-AGENTS-FREEHAND-ACP-003 |
| Install (POSIX) | official `install.sh` with `UV_TOOL_BIN_DIR` | REQ-AGENTS-FREEHAND-ACP-003 |
| Remote credentials | `files` and `env` `RemoteAuth` methods | REQ-AGENTS-FREEHAND-ACP-004 |

Code shape:

- `apps/backend/internal/agent/agents/freehand_acp.go` embeds
  `StandardPassthrough` and implements `Agent`, `PassthroughAgent`,
  `InferenceAgent`, and `LoginAgent`.
- `apps/backend/internal/agent/agents/logos/freehand_light.svg` and
  `freehand_dark.svg` are derived from FreeHand's MIT-licensed repository
  artwork.
- `apps/backend/internal/agent/registry/registry.go` adds
  `agents.NewFreeHandACP()` to the default list.
- `DisplayOrder()` returns 25, the next unused built-in order.

## Data and contracts

### Launch

`BuildCommand` and `Runtime().Cmd` both return `freehand acp`.
`InferenceConfig` uses the same command. FreeHand parses provider and model
flags only before `acp`, so Kandev keeps the structured argv fixed. Profile
CLI flags are still appended by `lifecycle.CommandBuilder` after `acp`, as for
every agent. This design does not add a FreeHand-specific insertion point.
The public docs state that FreeHand profile CLI flags are not supported.

`RuntimeConfig`:

- `Protocol: agent.ProtocolACP`, `WorkingDir: "{workspace}"`.
- `SessionConfig.NativeSessionResume: true` and `CanRecover: true`. FreeHand
  advertises `loadSession`, so the existing ACP restore path sends
  `session/load` with the stored session ID and the unchanged workspace path.
- `SessionDirTemplate: "{home}/.freehand"` and
  `SessionDirTarget: "/root/.freehand"`. This one mount holds both
  `auth.json` and FreeHand's saved sessions inside containers.
- No `ModelFlag`, no `ProjectSkillDir`, and no `ProjectMCPStrategy`.
- `PermissionSettings()` returns `emptyPermSettings`.

Model selection: FreeHand advertises no ACP models or modes, so the host probe
returns an empty catalogue and a profile model stays unset. FreeHand then
uses its `config.json` default. No-silent-model-fallback strictness never
triggers because no model is requested.

### Passthrough

`PassthroughConfig` uses `PassthroughCmd: freehand`,
`ModelFlag: --model {model}`, `ResumeFlag: -c`,
`SessionResumeFlag: --resume`, the default idle timeout, and the default
buffer size. The passthrough has no MCP strategy, so FreeHand's own global
MCP configuration applies there.

### Login

`LoginCommand()` returns `[]string{"freehand", "login"}` with the description
"Sign in with your ChatGPT plan." It declares no variants. Other providers
remain `freehand login <provider>` in a host shell, as listed in the public
docs. The existing login dialog and PTY flow render it unchanged.

### Install

`InstallScript()` returns an empty string on Windows. On POSIX it:

1. Downloads `https://raw.githubusercontent.com/microsoft/FreeHand/main/install.sh`
   into a temporary file with `curl -fsSL`, so a download failure fails the
   job.
2. Selects the first writable absolute directory on `PATH`, using the same
   loop as `MuseACP.InstallScript`.
3. Runs the script with `UV_TOOL_BIN_DIR=<dir>`, so `uv tool install` links
   `freehand` into a directory the backend already searches.
4. Ends with `freehand --version`.

When no writable PATH directory exists, the script fails with a clear message
instead of installing into a directory Kandev cannot find.

### Remote credentials

`RemoteAuth()` returns:

- A `files` method with no label, so the card shows its translated
  "Copy auth files" default. It uses `SourceFiles` for `darwin` and `linux`
  set to `.freehand/auth.json` and `TargetRelDir: ".freehand"`. The default
  replace conflict policy applies, as for Codex: the host sign-in is the
  source of truth. The file covers ChatGPT and saved API-key sign-ins.
  GitHub Copilot keeps its SDK-managed sign-in under
  `~/.freehand/copilot-sdk`; that secure store is not copied, so Copilot
  sign-in remains destination-owned.
- `env` methods for `OPENAI_API_KEY` and `ANTHROPIC_API_KEY`. The Anthropic
  method also runs a setup script that merges `"provider": "anthropic"` into
  the destination `config.json` while preserving other keys, because
  `ANTHROPIC_API_KEY` alone does not change FreeHand's default provider. The
  OpenAI method leaves the default provider unchanged.

`remoteauth.ProviderEnvKeys` derives the managed-intent keys from these `env`
methods, so `providerEnvAliases` needs no entry. Both keys are already in the
SSH credential allowlist (`envKeyOpenAIAPIKey` and `envKeyAnthropicAPIKey` in
`executor_ssh_operations.go`), so SSH needs no change.

## Failure and recovery

- Missing executable: discovery reports unavailable, and launch is blocked by
  the existing not-installed path.
- Missing credentials: FreeHand fails the prompt and tells the user to run
  `freehand login`. Kandev surfaces the agent error text unchanged.
- Restore failure: classified by the shared ACP restore path. An unrecognized
  error keeps the stored session ID for retry.
- Expired ChatGPT refresh token on a remote: renew it with `freehand login`
  on the host, then reset or reprovision the environment.

## Security

FreeHand runs shell commands without ACP permission requests. Auto-approve
has no effect, and the public docs say that FreeHand is not an approval
boundary. Environment API keys reach commands that the model runs unless the
user's FreeHand `shell_environment_policy` excludes them. Remote auth copies
only `auth.json`; it never copies sessions, `config.json`, the Copilot SDK
secure store, or the host home. The Anthropic credential setup writes only the
destination's provider selection. The install script embeds no credentials and
installs only into an existing PATH directory.

## Verification

- `new_acp_agents_test.go` gains a `newACPAgentSpecs` row for `freehand-acp`.
  It covers the ID, display name, detection binary, ACP, inference and
  passthrough argv, the install script, and the session directory.
- `freehand_acp_test.go` covers the install script on POSIX and Windows,
  login, remote auth methods, passthrough resume flags, and empty permission
  settings.
- A live check with `acpdbg probe`, `mcp-probe`, `prompt`, and `session-load`
  against an installed and signed-in FreeHand. The results are recorded in
  the plan.
