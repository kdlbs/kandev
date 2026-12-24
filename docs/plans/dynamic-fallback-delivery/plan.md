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
  `event_handlers_transient_delivery_test.go` /
  `TestTransientRetryPreservesSavedMessageThroughDynamicFallback` proves the
  saved row ID survives a transient retry and accepted fallback. The mock-agent
  menu contract is covered by `dynamic_fallback_delivery_test.go` /
  `TestMockAvailableCommandsAdvertisesDynamicFallbackDelivery`.

## E2E tests

Exercise UI-01 and both criteria in chromium and mobile-chrome with
`dynamic-fallback-delivery.spec.ts` and `mobile-dynamic-fallback-delivery.spec.ts`.
Capture notifications by turn ID in the backend fixture and verify the
successor reply, original message ID and badge through reload.

## Work orders

- [x] [Task 01: Settle failed turn and accepted message](task-01-settle-fallback.md)

## Verification results

The race-enabled backend selection passed across orchestrator, backendapp,
task service, handlers, lifecycle, executor and mock-agent packages, including
the transient retry message-ID regression. Changed-file Go lint reported zero
issues. Desktop Chromium and mobile-chrome each passed both accepted and
rejected cases. E2E sleep lint, TypeScript formatting, repository format,
documentation validation, specification lint and `git diff --check` passed.
The implementation handoff command
`python3 scripts/plan.py handoff docs/plans/dynamic-fallback-delivery --phase implement --base origin/main --check-format --summary`
returned `action=complete` at base
`4852921e10c86d637aa5f5b95e2ffef219358d24` with identity
`0b2e03a754e52ee9ad03a14792636203e09a0eba9f000860c91552090c008bdb`.
Detailed evidence is retained privately under
`~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/`.

The follow-up review reproduced a false-positive rejected E2E: the accepted
scenario opened the shared first-candidate circuit, so the rejected scenario
started at B. Each scenario now creates an isolated candidate A and verifies A
before sending. The rejected path observes B's prompt trace and distinct failed
successor turn, retains the same blocked row after reload, and emits no
finished notification. Accepted notification waits are armed before B is
released; rejection uses a bounded negative window. The row changes to
delivered only after successful initial-prompt completion; a dispatch
acknowledgment followed by an ACP error does not count as delivery. The
combined desktop and phone runs pass both scenarios per project.

Review repairs on PR #6156 preserve direct instructions in created-session
successors, carry the exact delivery message ID through resumed fallback
lookup and transient retry, and bound no-deadline delivery-status admission
and work. The mock-agent advertises the exact command its handler recognizes.
The pre-push PR head `5cc6b233c2d85cdf89f5d572a3252a3b1e924643` has a failed
`02 / PostgreSQL 16` SSO validation job and a failed `Backend Tests (4/4)` job.
The PostgreSQL log reports target database activity. The backend workflow has
a separate queued rerun and GitHub has not exposed the failed job's logs, so
the cause is unknown. The required local PostgreSQL test environment is
unavailable; both hosted checks need current-head evidence after push.

## Risks

A delayed blocked write can win after acceptance. Comparing prompt text can
misattribute repeated instructions. A mock that fails once per provider
session can reject both attempts and miss the successful handoff.
