---
status: draft
system: agents
created: 2026-12-06
owners:
  - kandev
---

# FreeHand ACP agent requirements

## Overview

Microsoft FreeHand is a Python coding agent with a native ACP v1 server
(`freehand acp`). It signs in to many model providers on its own, including a
ChatGPT Plus or Pro plan and a GitHub Copilot subscription. Today a user can run
it only by adding a custom ACP agent by hand. Kandev needs FreeHand as a
built-in agent: it is detected, installed, signed in, launched, resumed, and
given remote credentials without manual command setup. The agents system owns
this capability because it owns the built-in agent catalogue, launch commands,
login, and remote credential declarations.

FreeHand owns its provider and model choice. Kandev does not mirror
FreeHand's provider list in a profile picker.

## Terminology

- **FreeHand home:** the directory `~/.freehand`. It holds `auth.json`
  (sign-ins and saved API keys), `config.json` (default provider and model),
  and saved sessions.

## Requirements

### REQ-AGENTS-FREEHAND-ACP-001: Built-in FreeHand identity and discovery

**Intent:** Give FreeHand a stable catalogue identity, and report it available
only when its executable is usable.

**User story:** As a Kandev user, I want FreeHand listed as an agent, so that I
can select it for a task without writing a custom agent definition.

#### Acceptance criteria

- **AC-AGENTS-FREEHAND-ACP-001.1:** The agent identifier shall be
  `freehand-acp`, the display name `FreeHand`, and the catalogue name
  `FreeHand ACP Agent`, with a display order unique among built-in agents
  and a light and dark logo.
- **AC-AGENTS-FREEHAND-ACP-001.2:** Discovery shall report the agent available
  only when `freehand` is on the backend PATH and `freehand --version` exits
  successfully; otherwise it shall report the agent unavailable.
- **AC-AGENTS-FREEHAND-ACP-001.3:** When the agent is available, discovery
  shall report MCP support and native session resume support.

### REQ-AGENTS-FREEHAND-ACP-002: Structured, inference, and passthrough launch

**Intent:** Run structured sessions over FreeHand's native ACP server and keep
its own terminal interface available as passthrough.

#### Acceptance criteria

- **AC-AGENTS-FREEHAND-ACP-002.1:** Structured sessions, one-shot inference,
  and the capability probe shall launch `freehand acp` over ACP, with no
  provider or model arguments added by Kandev.
- **AC-AGENTS-FREEHAND-ACP-002.2:** MCP servers shall be delivered through ACP
  `session/new` and `session/load`. The agent shall declare no project MCP
  file strategy, and Kandev shall not edit FreeHand's global MCP configuration.
- **AC-AGENTS-FREEHAND-ACP-002.3:** A resumed structured session shall restore
  the FreeHand session through ACP `session/load` in the same working
  directory and shall not send `session/new`. When the restore fails, the
  failure shall be classified as for other built-in ACP agents
  (REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001).
- **AC-AGENTS-FREEHAND-ACP-002.4:** CLI passthrough shall launch `freehand`.
  It shall pass a selected model as `--model <model>`, continue the latest
  session with `-c`, and resume a known session with `--resume <id>`.
- **AC-AGENTS-FREEHAND-ACP-002.5:** The agent shall declare no CLI-driven
  permission settings. FreeHand does not send ACP permission requests, so the
  profile shall not offer FreeHand-specific permission toggles.

### REQ-AGENTS-FREEHAND-ACP-003: Sign-in and installation

**Intent:** Let a user sign in to FreeHand with a subscription and install it
from Kandev.

**User story:** As a ChatGPT Plus or Pro user, I want to sign in to FreeHand
from Kandev, so that tasks use my plan without an API key.

#### Acceptance criteria

- **AC-AGENTS-FREEHAND-ACP-003.1:** The agent login action shall run
  `freehand login` in Kandev's login terminal. The resulting sign-in shall be
  used by later local sessions with no further Kandev configuration.
- **AC-AGENTS-FREEHAND-ACP-003.2:** The provider and model of a new session
  shall come from FreeHand's own configuration. A profile with no model shall
  launch FreeHand's configured default.
- **AC-AGENTS-FREEHAND-ACP-003.3:** When FreeHand has no usable credentials,
  the session shall fail with FreeHand's own error text. Kandev shall not
  silently switch to another agent or provider.
- **AC-AGENTS-FREEHAND-ACP-003.4:** On POSIX hosts, the install action shall
  run the official FreeHand `install.sh`, placing the `freehand` command in the
  first writable absolute PATH directory. It shall fail when the download or
  installation fails, and verify `freehand --version` at the end.
- **AC-AGENTS-FREEHAND-ACP-003.5:** On native Windows hosts, the agent shall
  offer no automated install action, because FreeHand supports Windows only
  through WSL.

### REQ-AGENTS-FREEHAND-ACP-004: Remote executor credentials and sessions

**Intent:** Authenticate FreeHand in Docker, Kubernetes, Sprites, and SSH
environments with the credentials the user already has on the Kandev host.

#### Acceptance criteria

- **AC-AGENTS-FREEHAND-ACP-004.1:** Remote credentials shall offer copying
  `~/.freehand/auth.json` into `~/.freehand` on the remote. This covers ChatGPT
  and API-key sign-ins saved there. GitHub Copilot uses FreeHand's separate
  SDK-managed secure store, so its sign-in is not copied.
- **AC-AGENTS-FREEHAND-ACP-004.2:** Remote credentials shall offer
  `OPENAI_API_KEY` and `ANTHROPIC_API_KEY` from stored secrets, and every
  remote executor that forwards a credential allowlist, including SSH, shall
  forward both. On executors that run environment-credential setup, selecting
  `ANTHROPIC_API_KEY` shall set FreeHand's destination provider to `anthropic`;
  the OpenAI path shall keep FreeHand's default provider.
- **AC-AGENTS-FREEHAND-ACP-004.3:** Container executors shall keep FreeHand's
  home in an isolated Kandev-managed session directory mounted at the
  container user's `~/.freehand`. Both the delivered credentials and saved
  sessions shall be visible there, and the real host home shall not be mounted.
- **AC-AGENTS-FREEHAND-ACP-004.4:** The copied file set shall contain only
  `auth.json`. Sessions, workspaces, and other FreeHand home content shall not
  be copied from the host.

## Exclusions

- A Kandev profile selector for FreeHand providers, endpoints, or model IDs.
  Users set them with `freehand login` and FreeHand's configuration.
- Copying the GitHub Copilot SDK secure store. Users sign in to Copilot on the
  destination.
- Mapping profile model, mode, or configuration options to FreeHand until
  FreeHand advertises them over ACP.
- Login variants for providers other than ChatGPT inside the Kandev login
  terminal. Users run `freehand login <provider>` in a host shell.
- Use of Claude or Antigravity subscription credentials through FreeHand.
- A custom `FREEHAND_HOME` as a remote credential source.
- Native Windows execution.
