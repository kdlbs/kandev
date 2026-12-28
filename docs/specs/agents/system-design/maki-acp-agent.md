---
status: draft
system: agents
requirements:
  - REQ-AGENTS-MAKI-ACP-001
  - REQ-AGENTS-MAKI-ACP-002
  - REQ-AGENTS-MAKI-ACP-003
---

# Maki ACP agent system design

## Purpose and boundaries

`agents.MakiACP` declares Maki's identity, discovery, launch, login, install,
and remote credential contract. It follows the native-binary shape of
`agents.FreeHandACP`. Model access, tool execution, permissions, and session
storage belong to the `maki` executable. Kandev adds no ACP adaptation and no
frontend code.

## Components

| Surface | Command | Requirement |
|---|---|---|
| Detection | `maki acp --help` through `WithCommandCheck` | REQ-AGENTS-MAKI-ACP-001 |
| Structured session, inference, probe | `maki acp` | REQ-AGENTS-MAKI-ACP-002 |
| Passthrough | `maki`, `--model {model}`, `-c`, `--resume {id}`, `-- {prompt}` | REQ-AGENTS-MAKI-ACP-002 |
| Login | `env -u XDG_STATE_HOME maki auth login`; on Windows, `maki auth login` | REQ-AGENTS-MAKI-ACP-003 |
| Install (POSIX) | official `install.sh` with `MAKI_INSTALL_DIR` | REQ-AGENTS-MAKI-ACP-003 |
| Remote credentials | `files` and `env` `RemoteAuth` methods | REQ-AGENTS-MAKI-ACP-003 |

`registry.LoadDefaults` registers the agent, and `allowedProbeCommands` in
`acp_executor.go` allows its probe. Both logo variants embed a 64px copy of
Maki's MIT-licensed icon in an SVG wrapper, because Maki publishes no SVG and
Kandev serves logos as `image/svg+xml`. `RuntimeReleaseSource` names the
`tontinton/maki` GitHub releases for the existing update notice.

## Data and contracts

- **MCP:** Maki advertises HTTP and not SSE, so the existing capability filter
  sends HTTP entries. No `ProjectMCPStrategy` and no `AssumeMcpSse`.
- **Permissions:** Maki sends `session/request_permission` with allow and
  reject options. `PermissionSettings()` returns `emptyPermSettings`, and
  agentctl auto-approval applies unchanged.
- **Passthrough prompt:** `PromptFlag` is `-- {prompt}`. Without a prompt flag
  Kandev types the prompt once the terminal goes quiet, and Maki animates its
  start screen until the first prompt. Without `--`, Maki parses a one-word
  prompt such as `update` as a subcommand.
- **Storage:** `SessionDirTemplate` is `{home}/.local/state/maki` and
  `SessionDirTarget` is `/root/.local/state/maki`. The `files` method targets
  `.local/state/maki/auth`, which is inside that mount. On POSIX, Maki follows
  `XDG_STATE_HOME` when it is set, so `StripEnv` removes it from sessions and
  the login command unsets it, as Muse does for its own XDG paths.
- **Copied files:** `anthropic.json`, `openai.json`, `google.json`,
  `copilot.json`, `xai.json`, and `zai.json`. Missing files are skipped by the
  existing uploader. Other providers use an environment key or a sign-in on
  the executor.

## Failure and recovery

- A missing executable, or an unrelated `maki` without the `acp` subcommand,
  is reported as unavailable.
- Without a provider, `maki acp` exits before `initialize` and names the fix on
  stderr. The profile probe already classifies that text as
  `authentication_required`, so the profile offers the login action.
- When the download or installation fails, the install job fails.
- When an older `maki` earlier on PATH would run instead of the installed
  binary, the install job fails and names that binary.
- Restore failures use the shared ACP restore path.

## Security

The install script keeps the download in a temporary file, installs only into
an existing PATH directory, and embeds no credentials. Remote auth copies only
the named sign-in files, never sessions, `~/.config/maki`, or the host home.
Kandev does not trust a repository's `.maki` configuration for the user.
