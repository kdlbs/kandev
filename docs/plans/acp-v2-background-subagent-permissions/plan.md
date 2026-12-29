---
created: 2026-12-28
status: done
requirements:
  - REQ-AGENTS-ACP-V2-002
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---

# Answer permission requests from background subagents

## Overview

A user launches background subagents and the main agent goes idle while they
work. Their permission requests must follow the approval policy instead of
being refused without a prompt.

AC-AGENTS-ACP-V2-002.7 in the
[active requirement](../../specs/agents/requirements/acp-v2-preview.md) defines
the behavior. The
[design](../../specs/agents/system-design/acp-v2-preview.md#requests-from-background-subagents)
defines request ownership.

## Evidence and scope

In one session, three background subagents had nine distinct commands refused
in about 90 seconds. Every refusal happened while the main agent was idle. A
temporary wire test reproduced it: the same child request was allowed with the
root running, cancelled with the root idle, and allowed again after the root
resumed.

The adapter accepted a request only when the root had a prompt turn or a live
root scope. Both end when the root goes idle, although that same state update
lists the running subagents. The adapter then answered `cancelled` with no log,
and the provider reported a user refusal.

ACP v1, approval defaults, UI layout and provider stop behavior are out of
scope.

## Technical approach

Give every background subagent listed by a live root state its own interaction
scope in the ACP v2 adapter. Carry a `background` marker on the permission
event so the orchestrator attaches the request to an existing turn and does not
open one or mark an idle session as running. Block the scopes open at an
explicit stop until the next prompt. Log refusals.

## Provider compatibility

| Provider and transport | Required identity | Routing | Evidence | Unsupported shape |
| --- | --- | --- | --- | --- |
| Claude, ACP v2 | Launch link to the parent, and a root `background` list naming the child | Child scope | Wire fixtures. Live provider unverified | Request refused and logged |
| Other providers, ACP v2 | The same | Child scope | None. Unverified | Request refused and logged |
| Any provider, ACP v1 | None | Unchanged | Existing tests | Block action has no effect |

## Tests

- Wire tests in `child_interactions_test.go` cover ownership and lifetime.
- The orchestrator `background_permission_test.go` covers turn attribution,
  session state, queue guards and an idle stop.
- The agentctl tests cover prompt admission and the block action.
- The lifecycle permission event test covers the marker.

There is no UI change, so no browser scenario is added.

## Work orders

- [x] [Task 01: Route background subagent requests](task-01-route-subagent-requests.md)

## Review corrections

Review found that admitting a prompt still cancelled background requests in the
process manager, that queue guards treated them as foreground, that an idle stop
did not reach the adapter, that a stopped child could be relisted unblocked, and
that a child finishing during session replacement kept its request. All five are
corrected with regression tests.

## Risks

If a later turn starts while a subagent prompt is pending, the inline card
stays answerable, but the pending indicator covers only the current turn.
