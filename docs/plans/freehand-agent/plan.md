---
created: 2026-12-06
status: in-progress
requirements:
  - REQ-AGENTS-FREEHAND-ACP-001
  - REQ-AGENTS-FREEHAND-ACP-002
  - REQ-AGENTS-FREEHAND-ACP-003
  - REQ-AGENTS-FREEHAND-ACP-004
system_design:
  - ../../specs/agents/system-design/freehand-acp-agent.md
---

# Implementation Plan: FreeHand ACP Agent Support

## Overview

Add Microsoft FreeHand as a built-in Kandev agent. FreeHand gained a native
ACP v1 server in microsoft/FreeHand#228 (`freehand acp`). Users can then sign
in with a ChatGPT plan or another FreeHand provider through `freehand login`,
and run FreeHand tasks without a custom ACP agent definition.

Settled decisions (from the planning interview):

- FreeHand owns the provider and model choice. Kandev adds no provider
  picker.
- CLI passthrough is offered.
- Remote executor credentials are part of the first version.
- The install action runs the official `install.sh`.

## Integration contract

- **Structured, inference, probe:** `freehand acp`.
- **Passthrough:** `freehand` with `--model`, `-c`, and `--resume <id>`.
- **Detection:** `freehand --version` on PATH.
- **MCP:** ACP `session/new` and `session/load`, stdio and HTTP. No project file.
- **Resume:** native `session/load`. In containers, sessions and `auth.json`
  live in the mounted `{home}/.freehand`.
- **Login:** `freehand login` (ChatGPT). Other providers use
  `freehand login <provider>` in a host shell.
- **Remote auth:** copy `.freehand/auth.json`, and use `OPENAI_API_KEY` or
  `ANTHROPIC_API_KEY` from secrets.
- **Install:** official `install.sh` with `UV_TOOL_BIN_DIR` set to the first
  writable PATH directory. No install action on Windows.

## Dependency order

| Wave | Work order | Depends on |
|---|---|---|
| 1 | [Task 01: Add the FreeHand ACP agent](task-01-add-freehand-acp-agent.md) | none |
| 2 | [Task 02: FreeHand remote credentials and docs](task-02-freehand-remote-credentials-docs.md) | 01 |

## Risks

- **No ACP model or mode catalogue:** the profile model list stays empty
  until FreeHand advertises options over ACP. The model comes from FreeHand's
  `config.json`.
- **CLI flags position:** profile CLI flags are appended after `acp`, which
  FreeHand rejects. The docs tell users not to use them for FreeHand.
- **No approval boundary:** FreeHand sends no ACP permission requests.
  Auto-approve settings have no effect.
- **ChatGPT login on a headless server:** `freehand login` may need a browser
  callback on the Kandev host. The live check records whether the Kandev
  login terminal completes it. If not, the docs point to a host shell login.
- **Refresh-token rotation:** a copied ChatGPT sign-in that refreshes on a
  remote can invalidate the host copy, as with Codex. Renew on the host and
  reprovision.
- **Upstream maturity:** FreeHand's ACP support has not been tested by its
  authors with interactive clients. The live check is the first end-to-end
  evidence.

## Verification

- Unit tests: `(cd apps/backend && go test -trimpath ./internal/agent/agents/ ./internal/agent/registry/ ./internal/agent/remoteauth/)`
- Probe allowlist: `(cd apps/backend && go test -trimpath ./internal/agentctl/server/utility/ -run ProbeAllowlist)`
- Container mount: `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/ -run 'SessionDir|FreeHand')`
- Lint: `make -C apps/backend lint`
- Live run (requires FreeHand and a sign-in on the host):
  `make -C apps/backend build-acpdbg`, then `apps/backend/bin/acpdbg probe freehand-acp`,
  `mcp-probe freehand-acp`, `prompt --prompt "create hello.txt" freehand-acp`,
  and `session-load --session-id <id> freehand-acp`.
- Manual UI check: on **Settings > Agents**, check detection, the Install and
  Login actions, profile creation, a task with a tool call, resume after a
  backend restart, and passthrough.

## Work orders

- [Task 01: Add the FreeHand ACP agent](task-01-add-freehand-acp-agent.md)
- [Task 02: FreeHand remote credentials and docs](task-02-freehand-remote-credentials-docs.md)
