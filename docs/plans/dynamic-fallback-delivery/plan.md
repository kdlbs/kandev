---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
legacy_specs: []
---

# Implementation Plan: Dynamic fallback delivery

## Overview

[Issue #6125](https://github.com/kdlbs/kandev/issues/6125) concerns a single
instruction spanning two turns. Agents owns the switch because the dynamic
route decides which candidate retries that instruction. One order covers
both outcomes at that boundary under the [routing requirement](../../specs/agents/requirements/dynamic-agent-routing.md).

## Scope

Cover automatic task fallback on a classified provider limit before output
or effects. Preserve candidate selection, Office, manual recovery, queue
ownership, mid-turn continuation, notification preferences and chat layout.
Provider classification (including #6115) and historical data repair are excluded.

## Technical approach

Read-only trace at `4852921e10`. Send an instruction to an existing dynamic
session where candidate A rejects it at quota and B accepts it.
In `orchestrator/dynamic_launch.go`, `prepareDynamicRelaunchAfterFailure`
completes A without the error marker used by `event_handlers_agent.go`.
The gateway therefore admits its completion. Meanwhile
`task/handlers/message_handlers.go` writes blocked independently. The prompt
cache and durable reconstruction lose the message ID and B's acceptance
callback never updates the original row. A dispatch acknowledgment alone is
not enough to mark B's instruction delivered because the ACP prompt may still
reject after dispatch.

Mark A before completion, then carry the exact row ID to B's acceptance
callback. Bind that callback to the initial prompt generation and startup
attempt. The first attributable provider output or effect clears the warning
while B is working; a successful terminal completion is the fallback for a
silent prompt. Use one serialized task service transition for both writers and
the existing update event. Clearing the badge does not finish B's turn or send
its finished notification. See the
[design](../../specs/agents/system-design/dynamic-agent-routing-02.md#automatic-fallback-before-the-first-result).
No migration or new notification filter is needed.

## ASCII UI preview

### UI-01: Task chat after fallback

AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35. Desktop and phone share this
scrolling transcript. Text and wrapping are illustrative. Keep one user
row and remove its existing warning only after acceptance.

```text
Recovery pending          Accepted, also after reload
You: Continue             You: Continue
[Delivery is blocked]     Agent B: Working...
```

## Tests

- AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34 uses
  `dynamic_relaunch_messages_test.go` / `TestAutomaticRelaunchSettlesFailedTurn`
  and `gateway_git_association_test.go` / `TestErrorTerminatedTurnDoesNotNotify`.
- AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35 uses the same relaunch fixture,
  `service_message_delivery_status_race_test.go` / `TestSetUserMessageDeliveryStatusFallbackRace`
  and `message_handlers_resume_readiness_test.go` / `TestForwardMessageAsPrompt_KeepsFallbackDelivery`.
  `initial_prompt_work_acceptance_test.go` verifies first output acceptance
  before completion, cancellation before output, and successful silent
  completion fallback for the exact initial prompt.
  The Review regressions also use `dynamic_relaunch_messages_test.go` /
  `TestDynamicRelaunchCreatedSessionPreservesDirectPromptInWorkflowStep`,
  `prompt_launch_fallback_test.go` / `TestPromptTask_InitialTaskBriefAfterRecovery`,
  and `service_message_delivery_status_race_test.go` /
  `TestSetUserMessageDeliveryStatusBoundsAdmissionAndReleasesOnCancellation`.
  `event_handlers_transient_delivery_test.go` /
  `TestTransientRetryPreservesSavedMessageThroughDynamicFallback` proves the
  saved row ID survives a transient retry and accepted fallback. The mock-agent
  menu contract is covered by `dynamic_fallback_delivery_test.go` /
  `TestMockAvailableCommandsAdvertisesDynamicFallbackDelivery`.

## E2E tests

Exercise UI-01 and both criteria in chromium and mobile-chrome with
`dynamic-fallback-delivery.spec.ts` and `mobile-dynamic-fallback-delivery.spec.ts`.
Include a successor held after its first answer line: confirm the same row is
delivered live and after reload while its turn remains active, with no
turn-finished notification until release. Capture notifications by turn ID in
the backend fixture and verify the successor reply, original message ID and
badge through reload.

## Work orders

- [x] [Task 01: Settle failed turn and accepted message](task-01-settle-fallback.md)

## Verification results

The race-enabled backend selection passed across orchestrator, backendapp,
task service, handlers, lifecycle, executor and mock-agent packages, including
the initial-prompt work and exact message-ID regressions. Changed-file Go lint
reported zero issues. Managed Chromium and mobile-chrome each passed three
accepted, rejected and held-successor journeys. The helper confirms candidate
A is active before send and attaches persisted route state if successor
dispatch times out. Held runs verify the same row delivered live and after
reload while the successor turn remains open, with no finish notification
until release. Rejected B stays blocked after reload and emits no finish
notification. UI source did not change; the existing desktop and phone captures
were reused for visual review.

The implementation handoff command
`python3 scripts/plan.py handoff docs/plans/dynamic-fallback-delivery --phase implement --base origin/main --check-format --summary`
returned `action=complete` at base
`92c6d383c65006b48d896eab35484d1221fb79a3` with identity
`841bc7badbc9d35dd5cb0b2dd4fefe3421095ed57b5d2c85d3c0d21c84392fa4`.
Detailed evidence is retained privately under
`~/.cache/kdev-control/runs/6156r8/`.

At the inspected remote PR head `8433b02265ee94466cd9a8380ccc0768ee8ea9a6`, PR #6156 remained open and ready for review against `main`. The Backend Tests workflow was still in progress; an early shard had failed while other jobs remained active, so the run was not treated as terminal evidence.

The pending-reset repair passed the focused race selection, changed-file Go lint, a fresh production-build Chromium suite, a mobile-chrome suite on those verified artifacts, and three sequential accepted-fallback repetitions. UI source did not change; the inspected desktop and phone captures under `~/.cache/kdev-control/runs/6156r8/` were reused for visual review. Hosted checks on the pushed candidate will be refreshed after the authorized update.

## Risks

A delayed blocked write can win after acceptance. Comparing prompt text can
misattribute repeated instructions. A mock that fails once per provider
session can reject both attempts and miss the successful handoff.
