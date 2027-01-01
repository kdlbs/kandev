---
status: draft
system: agents
created: 2026-12-24
owners:
  - kandev
---

# Maki ACP agent requirements

## Overview

Maki is an open source terminal coding agent with a native ACP v1 server
(`maki acp`). Today a user can run it in Kandev only by adding a custom ACP
agent by hand. That gives it no terminal mode, install or sign-in action, logo,
or remote credentials. Kandev needs Maki as a built-in agent. The agents system
owns this capability because it owns the built-in agent catalogue, launch
commands, login, and remote credential declarations.

Maki owns provider sign-in, models, tool permissions, and session storage.

## Terminology

- **Maki state directory:** `~/.local/state/maki`. It holds provider sign-ins
  in `auth/<provider>.json` and saved sessions in `sessions/`.

## Requirements

### REQ-AGENTS-MAKI-ACP-001: Built-in Maki identity and discovery

**Intent:** List Maki without a custom agent definition, and report it
available only when its ACP server can start.

#### Acceptance criteria

- **AC-AGENTS-MAKI-ACP-001.1:** The agent identifier shall be `maki-acp`, the
  display name `Maki`, and the catalogue name `Maki ACP Agent`, with a unique
  display order and a light and dark logo.
- **AC-AGENTS-MAKI-ACP-001.2:** Discovery shall report the agent available,
  with MCP and native session resume support, only when `maki` is on the
  backend PATH and `maki acp --help` exits successfully.

### REQ-AGENTS-MAKI-ACP-002: Structured and terminal launch

**Intent:** Run structured sessions over Maki's own ACP server and offer its
terminal interface as passthrough.

#### Acceptance criteria

- **AC-AGENTS-MAKI-ACP-002.1:** Structured sessions, one-shot inference, and
  the capability probe shall launch `maki acp`. Models and modes shall come
  from the probe.
- **AC-AGENTS-MAKI-ACP-002.2:** MCP servers shall be delivered through ACP
  `session/new` and `session/load`. A resumed structured session shall restore
  the Maki session through `session/load`.
- **AC-AGENTS-MAKI-ACP-002.3:** CLI passthrough shall launch `maki`. It shall
  pass a selected model as `--model <model>`, continue the latest session with
  `-c`, and resume a known session with `--resume <id>`. It shall pass the
  first prompt after `--`, so that a prompt named like a Maki subcommand still
  runs as a prompt.
- **AC-AGENTS-MAKI-ACP-002.4:** Maki's permission requests shall reach the user
  through the existing ACP permission flow. The agent shall declare no
  CLI-driven permission settings.

### REQ-AGENTS-MAKI-ACP-003: Sign-in, installation, and remote credentials

**Intent:** Use Maki's own installer, sign-in, and storage on the Kandev host
and on executors.

#### Acceptance criteria

- **AC-AGENTS-MAKI-ACP-003.1:** The login action shall run `maki auth login`.
  When Maki has no provider, the profile shall report that a login is required.
- **AC-AGENTS-MAKI-ACP-003.2:** On POSIX hosts, the install action shall run the
  official `https://maki.sh/install.sh` into the first writable absolute PATH
  directory, fail when the download fails, fail when another `maki` earlier on
  PATH would run instead of the installed one, and verify `maki acp --help` on
  the installed binary. Windows shall offer no automated install action.
- **AC-AGENTS-MAKI-ACP-003.3:** Remote credentials shall offer copying the
  sign-in files of Maki's hosted built-in providers, and `ANTHROPIC_API_KEY`,
  `OPENAI_API_KEY`, `GEMINI_API_KEY`, and `OPENROUTER_API_KEY` from stored
  secrets.
- **AC-AGENTS-MAKI-ACP-003.4:** Container executors shall mount one isolated
  Kandev-managed directory at the container user's Maki state directory. It
  shall hold both the delivered sign-ins and the saved sessions. Host sessions
  and Maki configuration shall not be copied.
- **AC-AGENTS-MAKI-ACP-003.5:** Kandev shall remove an `XDG_STATE_HOME` override
  from Maki sessions and, on POSIX hosts, from the login action, so that
  sign-ins and sessions stay in the Maki state directory.

## Exclusions

- Automatic approval of Kandev's own MCP tools for Maki.
- MCP servers in CLI passthrough.
- Trusting a repository's `.maki` configuration on the user's behalf.
- Automated installation on Windows, and updating Maki from Kandev.
