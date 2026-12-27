---
created: 2026-12-19
status: done
requirements:
  - REQ-AGENTS-ACP-V2-002
  - REQ-AGENTS-ACP-V2-003
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---

# Restore permission prompts during ACP v2 wake-ups

## Overview

A background job finishes after the original prompt has settled. The agent
wakes and asks to read a log. The user should see the ordinary approval
request whenever the session policy requires a decision.

[Active requirement](../../specs/agents/requirements/acp-v2-preview.md)
AC-AGENTS-ACP-V2-002.2 covers live requests and AC-AGENTS-ACP-V2-003.3 protects pending interactions across reconnects. Agents owns the
protocol and approval policy. The [design](../../specs/agents/system-design/acp-v2-preview.md#requests-during-a-live-notification)
clarifies the lifetime of those requests.

## Evidence and scope

A temporary wire test against db013013c8 sent equivalent Bash requests in a
prompt and after idle followed by running and a message chunk. The first
selected the test handler's approval. The second returned cancelled without
calling the handler. The original transcript and missing permission event
match this path. The historical JSON-RPC response was unavailable.

The adapter's `interactionTurn` requires a `promptTurn`. A wake-up has none,
so `requestPermission` and `createElicitation` bypass their handlers. Once
routed, `persistPermissionRequestMessage` calls `getActiveTurnID`, which can
start an orchestrator turn. If the agent then goes idle without emitting
text or a tool update, that turn needs a completion event.
Leave ACP v1, unattended approval rules, new provider capabilities, UI layout,
shell row grouping and full frame capture outside this fix.

## Technical approach

In apps/backend/internal/agentctl/server/adapter/transport/acpv2, extend interactions.go to capture
either the current prompt or a cancellable live root scope. Bind it to state
transitions in updates.go and retire it in prompt.go, session.go and adapter.go.
Reuse the process handlers and pending request UI. No schema or flag changes.

1. Treat fresh root `running` and `requires_action` equally after replay.
   Mark `unsolicitedActivity` before dispatching a validated interaction.
   Reuse synthetic settlement on terminal idle even for request-only cycles.
   Verify the orchestrator clears the matching turn exactly once.
2. Keep normal sends queued until settlement. Guard prompt admission against
   races. Explicit interruption cancels the old scope. Preserve the same
   pending actions on backend reconnect to surviving agentctl. Invalidate
   them on actual ACP shutdown or successful session replacement.
3. Return `cancelled` on permission timeout. Verify the existing expired chat
   state and that a concurrent form remains answerable without a deadline.
   Accept a late answer only if its original request is still live.

| Provider and transport | Evidence of ownership | Expected behavior and proof |
| --- | --- | --- |
| Claude ACP v2 | Attached root, fresh running or requires_action | Existing handlers and exact replies in wire and browser tests |
| Other negotiated v2 peers | Same typed live states | Same adapter contract checked by synthetic frames. No claim of live provider qualification |
| V2 with an active prompt | Existing root or known child | Preserve existing routing and cancellation tests |
| V2 without a valid owner | Replay, stale ID, unrelated child or terminal output alone | Cancel without a prompt in isolation tests |
| V1 and native transports | Separate adapters | Unchanged by construction |

## Tests

For AC-AGENTS-ACP-V2-002.2 extend interactions_test.go with
TestWireWakePermission first. Require the handler to run on wake-up so the
test fails on current code. Add TestWireWakeElicitation and TestWireWakeIsolation
for form answers, cancellation and ownership changes. Retain the existing
notification settlement tests as controls, including
`TestWireBackgroundShellExitDoesNotCompleteNotificationTurn`. Add
`TestWireWakeSettlement` for request-only idle and post-replay freshness,
`TestWireWakeTimeout` for wire expiry, and `TestWakeRequestSettlement` in
the orchestrator for persisted turn ownership and expiration.
For AC-AGENTS-ACP-V2-003.3 use `TestWakeReconnect` in lifecycle to verify
surviving agentctl requests and rejection of obsolete callbacks.

## E2E tests

For AC-AGENTS-ACP-V2-002.2, extend tests/session/acp-v2-notification-recovery.spec.ts
(chromium) and tests/session/mobile-acp-v2-notification-recovery.spec.ts
(mobile-chrome). The existing fixture injects a failed Bash update. Add a
separate path that waits for real replies before emitting outcomes. Preserve
the original recovery case. Queue while approval is pending. Exercise a
rejection followed directly by idle and check the queue drains once with
auto-run enabled. Check expired actions after reload using the existing
cancellation event. No new layout or copy is proposed.

## Work orders

- [x] [Task 01: Route live requests and prove isolation](task-01-route-live-requests.md)

## Decisions

2026-12-19. The user requested the six review corrections. Earlier scenarios
assumed message or tool activity and left prompt replacement ambiguous.
Clarify AC-AGENTS-ACP-V2-002.2 for agent-started cycles and apply
AC-AGENTS-ACP-V2-003.3 to surviving connections. Verify permission, question,
settlement, isolation, reconnect, timeout and chat from scratch. The earlier
wire reproduction establishes the defect only. Upstream filing and bridge
changes are outside this package.

## Verification results

Implementation verification for all seven scenario IDs is recorded in the
[task Results](task-01-route-live-requests.md#results). The required Go race
commands, full `acpv2` and mock-agent package tests, changed-Go lint, frozen
pnpm install, desktop chromium and mobile-chrome notification recovery specs
(2 passed each, including the original recovery control), document validation,
spec lint, and `git diff --check` passed on the final working tree. Fresh
captures for all eight declared viewport states were inspected for simplicity
and visual quality; retained mock traces and capture hashes are listed with the
scenario results.

## Risks

A late approval applied to a replacement turn is the highest risk. Verify
ownership under cancellation before browser work. A request can precede its
tool row. Verify provider state ordering and keep unsupported cases closed.
