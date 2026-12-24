---
created: 2026-12-24
status: in-progress
requirements:
  - REQ-AGENTS-MAKI-ACP-001
  - REQ-AGENTS-MAKI-ACP-002
  - REQ-AGENTS-MAKI-ACP-003
system_design:
  - ../../specs/agents/system-design/maki-acp-agent.md
---

# Implementation Plan: Maki ACP Agent Support

## Overview

Ship [Maki](https://github.com/tontinton/maki) as a built-in agent. It speaks
ACP through `maki acp`, so this follows the native-binary path that Goose and
FreeHand use. A custom ACP agent can already run it. The built-in entry adds
detection, install, sign-in, terminal mode, resume, remote credentials, and
documentation. See the
[requirements](../../specs/agents/requirements/maki-acp-agent.md) and the
[design](../../specs/agents/system-design/maki-acp-agent.md).

## Scope

- In: the agent definition, logos, registry entry, probe allowlist entry,
  tests, and public docs.
- Out: ACP adapter changes, frontend changes, passthrough MCP, automatic
  approval of Kandev's own tools, and Windows installation.

## Work orders

- [ ] [Task 01: Add the Maki ACP agent](task-01-add-maki-acp-agent.md)

## Verification results

Checked on macOS arm64 with Maki 0.8.2 and a local stand-in for the model API.
The [work order](task-01-add-maki-acp-agent.md#results) lists each run.

- `acpdbg probe`, `prompt`, and `session-load` pass for `maki-acp`.
- `acpdbg mcp-probe` fails with `Invalid params`, because it leaves out the
  `headers` field that ACP requires for HTTP servers. Kandev's session adapter
  sends the field, and Maki connected to all four built-in MCP servers.

## Risks

- **First prompt in passthrough:** it depends on Maki keeping `--` as the end
  of its options.
- **Refresh-token rotation:** a copied OAuth sign-in that refreshes on an
  executor can invalidate the host copy. The public docs name the recovery.
- **Not run:** a full Docker, Kubernetes, SSH, or Sprites executor task, a real
  provider account, and Windows.
