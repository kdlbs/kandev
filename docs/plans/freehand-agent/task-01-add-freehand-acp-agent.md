---
id: "01-add-freehand-acp-agent"
title: "Add the FreeHand ACP agent"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-FREEHAND-ACP-001
  - REQ-AGENTS-FREEHAND-ACP-002
  - REQ-AGENTS-FREEHAND-ACP-003
acceptance_criteria:
  - AC-AGENTS-FREEHAND-ACP-001.1
  - AC-AGENTS-FREEHAND-ACP-001.2
  - AC-AGENTS-FREEHAND-ACP-001.3
  - AC-AGENTS-FREEHAND-ACP-002.1
  - AC-AGENTS-FREEHAND-ACP-002.2
  - AC-AGENTS-FREEHAND-ACP-002.3
  - AC-AGENTS-FREEHAND-ACP-002.4
  - AC-AGENTS-FREEHAND-ACP-002.5
  - AC-AGENTS-FREEHAND-ACP-003.1
  - AC-AGENTS-FREEHAND-ACP-003.2
  - AC-AGENTS-FREEHAND-ACP-003.3
  - AC-AGENTS-FREEHAND-ACP-003.4
  - AC-AGENTS-FREEHAND-ACP-003.5
system_design:
  - ../../specs/agents/system-design/freehand-acp-agent.md
---

# Task 01: Add the FreeHand ACP Agent

## Summary

Add `agents.FreeHandACP` and register it, so a FreeHand host is detected,
installed, signed in, launched over ACP and passthrough, and resumed locally.

## In scope

- `freehand_acp.go`: identity, display order 25, detection, the structured,
  inference, and passthrough commands, `RuntimeConfig` with native resume,
  `LoginCommand`, `InstallScript`, empty permission settings, and billing.
- Light and dark logos under `logos/`.
- The registry entry in `registry.go`.
- A `newACPAgentSpecs` row, and `freehand_acp_test.go` tests for the install
  script on POSIX and Windows, login, passthrough resume flags, and
  permissions.

## Out of scope

- Remote auth methods and the container session directory (Task 02).
- Public docs (Task 02).
- A provider picker, model or mode mapping, login variants, and a
  FreeHand-specific CLI flag insertion point.

## Acceptance

1. `TestNewACPAgents_*` and the FreeHand tests pass. They cover the argv
   `freehand acp` and the passthrough argv `freehand`, detection through
   `freehand --version`, a unique display order, non-empty logos, and an empty
   install script on Windows.
2. A live `acpdbg probe freehand-acp` completes initialize and `session/new`
   on a host with FreeHand installed and signed in. `prompt` runs a tool call,
   and `session-load` restores the session.
3. Signing in through **Settings > Agents > FreeHand > Login** makes a new
   local task run on the ChatGPT plan with no further configuration. If the
   browser callback cannot complete in the Kandev terminal, record that
   result in the plan's risks.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/agents/ -run 'NewACPAgents|FreeHand')
(cd apps/backend && go test -trimpath ./internal/agent/registry/)
make -C apps/backend lint
make -C apps/backend build-acpdbg && apps/backend/bin/acpdbg probe freehand-acp
```

## Likely files

- `apps/backend/internal/agent/agents/freehand_acp.go` (new)
- `apps/backend/internal/agent/agents/freehand_acp_test.go` (new)
- `apps/backend/internal/agent/agents/logos/freehand_light.svg`, `freehand_dark.svg` (new)
- `apps/backend/internal/agent/agents/new_acp_agents_test.go`
- `apps/backend/internal/agent/registry/registry.go`
- `apps/backend/internal/agentctl/server/utility/acp_executor.go`

## Dependencies and risks

- Copy the structure of `hermes_acp.go` and the install loop of
  `muse_acp.go`. Keep the shared-literal `nolint` convention of those files.
- Confirm that FreeHand's `install.sh` honors `UV_TOOL_BIN_DIR` through
  `uv tool install`. If it does not, link `$(uv tool dir --bin)/freehand`
  into the selected directory after the install.
- The logo must come from FreeHand's MIT-licensed repository artwork, with
  attribution in the commit.

## Results

Implemented the built-in FreeHand agent in `freehand_acp.go` and registered it.

- Identity is `freehand-acp`, display name `FreeHand`, catalogue name
  `FreeHand ACP Agent`, display order 25, with light and dark logos derived
  from FreeHand's MIT-licensed favicon artwork.
- Detection requires `freehand --version`. Available results report MCP and
  native session resume support.
- Structured sessions, inference, and probes use the fixed `freehand acp`
  argv with no provider or model arguments. Passthrough uses `freehand` with
  `--model {model}`, `-c`, and `--resume <id>`.
- Login runs `freehand login`. The POSIX install action downloads the official
  `install.sh`, sets `UV_TOOL_BIN_DIR` to the first writable absolute PATH
  directory, and verifies `freehand --version`. Upstream runs `uv tool install`,
  which honors that variable, so no fallback link step is needed. PATH parsing
  disables pathname expansion so entries containing glob characters stay
  literal. Windows returns no install script.
- Permission settings stay empty.
- The agentctl ACP probe allowlist now accepts the `freehand` executable.

Verification:

- `(cd apps/backend && go test -trimpath ./internal/agent/agents/ -run 'NewACPAgents|FreeHand' -count=1)`
- `(cd apps/backend && go test -trimpath ./internal/agent/registry/ -count=1)`
- `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/ -run 'SessionDir|FreeHand' -count=1)`
- `(cd apps/backend && go test -trimpath ./internal/agentctl/server/utility/ -count=1)`
- `(cd apps/backend && go build -trimpath ./...)`

Status: code complete. Live acceptance conditions 2 and 3 remain pending.

Not run: the live `acpdbg` probe, prompt, and session-load check, plus the
manual ChatGPT sign-in acceptance. This environment has no FreeHand executable
or signed-in host.

