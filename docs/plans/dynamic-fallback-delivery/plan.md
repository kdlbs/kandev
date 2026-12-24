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
callback never updates the original row.

Mark A before completion, then carry the exact row ID to B's acceptance
callback. Use one serialized task service transition for both writers and
the existing update event. See the [design](../../specs/agents/system-design/dynamic-agent-routing-02.md#automatic-fallback-before-the-first-result).
No migration or new notification filter is needed.

## ASCII UI preview

### UI-01: Task chat after fallback

AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34. Desktop and phone share this
scrolling transcript. Text and wrapping are illustrative. Keep one user
row and remove its existing warning only after acceptance.

```text
Recovery pending          Accepted, also after reload
You: Continue             You: Continue
[Delivery is blocked]     Agent B: Working...
```

## Tests

- AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33 uses
  `dynamic_relaunch_messages_test.go` / `TestAutomaticRelaunchSettlesFailedTurn`
  and `gateway_git_association_test.go` / `TestErrorTerminatedTurnDoesNotNotify`.
- AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34 uses the same relaunch fixture,
  `service_message_delivery_status_race_test.go` / `TestSetUserMessageDeliveryStatusFallbackRace`
  and `message_handlers_resume_readiness_test.go` / `TestForwardMessageAsPrompt_KeepsFallbackDelivery`.
  The Review regressions also use `dynamic_relaunch_messages_test.go` /
  `TestDynamicRelaunchCreatedSessionPreservesDirectPromptInWorkflowStep`,
  `prompt_launch_fallback_test.go` / `TestPromptTask_InitialTaskBriefAfterRecovery`,
  and `service_message_delivery_status_race_test.go` /
  `TestSetUserMessageDeliveryStatusBoundsAdmissionAndReleasesOnCancellation`.

## E2E tests

Exercise UI-01 and both criteria in chromium and mobile-chrome with
`dynamic-fallback-delivery.spec.ts` and `mobile-dynamic-fallback-delivery.spec.ts`.
Capture notifications by turn ID in the backend fixture and verify the
successor reply, original message ID and badge through reload.

## Work orders

- [x] [Task 01: Settle failed turn and accepted message](task-01-settle-fallback.md)

## Verification results

Race-enabled backend regressions passed in the affected service, handler,
orchestrator, gateway and mock-agent packages. Managed production-build
Playwright runs passed two Chromium and two mobile-chrome tests. Desktop and
phone captures for blocked, accepted and reloaded states were reviewed; the
rejected state was also inspected. Specification validation and the all-spec
lint passed. The implementation handoff command
`python3 scripts/plan.py handoff docs/plans/dynamic-fallback-delivery --phase implement --base origin/main --check-format --summary`
returned `action=complete` at base
`4852921e10c86d637aa5f5b95e2ffef219358d24` with identity
`f3d0a40e407fcf981b85d312f191df1608d83656ddd0e4bae5a71b29fb770ae0`.
Evidence and resolved E2E fixture failures are retained
privately under `~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/`.
Hosted CI and publication are deferred to Open PR.

Review repairs on PR #6156 preserve the direct instruction in created-session
successors, carry the exact delivery message ID through resumed fallback
lookup, and bound no-deadline delivery-status admission and work. The final
race-enabled backend regression selection passed across orchestrator,
backendapp, task service, handlers and mock-agent; changed-file Go lint
reported zero issues. Detailed receipts are in the work order.

## Risks

A delayed blocked write can win after acceptance. Comparing prompt text can
misattribute repeated instructions. A mock that fails once per provider
session can reject both attempts and miss the successful handoff.
