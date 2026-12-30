---
created: 2026-12-30
status: implemented
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
  - REQ-AGENTS-CLAUDE-SESSION-LIMIT-001
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
  - ../../specs/agents/system-design/claude-session-limit-classification.md
legacy_specs: []
---

# Implementation Plan: Dynamic handoff error retirement

## Overview

Fix [#6467](https://github.com/kdlbs/kandev/issues/6467). After an automatic
handoff starts the next agent, the old failure must stop blocking the composer,
and one quiet row must explain what happened. Task 01 retires the error and
records the handoff. Task 02 renders the row from that record. Task 03 replaces
the large usage-limit card with a slim bar for sessions that still have to wait.

## Root cause

The failed turn settles first and stores `last_agent_error`. The handoff then
launches a successor, but no later step retires that error:

- `markRecoveryResolvedForAttempt` needs an error stamp from the resume attempt.
  `startDynamicRelaunchCreatedSession` begins its attempt without one.
- `clearRecoveredAgentError` runs for `agent.completed`. An ordinary turn ends
  with `agent.ready`.

Automatic failed-route retry uses the same relaunch and has the same gap. While
the session waits for input, the active error's recovery card replaces the
message composer.

## Reproduction evidence

Temporary tests on `3afc001f78`, removed afterwards:

- After a mid-turn usage limit and a successful successor launch, the stored
  error was not dismissed. The same happened after a successful ceiling replay,
  including one with the `auto_failed_route_retry` route reason.
- With a prototype limited to `auto_provider_failover`, the direct and replayed
  handoffs dismissed the error. A failed replay and a failure stored during the
  launch both kept an active error.
- The related orchestrator tests passed with `-race` on that prototype.
- Seeded browser sessions showed the card in place of the composer, and the
  composer returned once the error was dismissed.

## Scope

### In scope

- Retire the preceding session error after a successful automatic relaunch.
- Record the handoff on its recovery message and render the chosen quiet row.
- Show the slim usage-limit bar when no automatic handoff takes over.
- Two short public documentation changes.

### Out of scope

- The recovery card for other failures.
- Manual Retry and Try next, pre-result fallback and Office sessions.
- Repair of errors and messages already stored on existing sessions.
- Schema, settings and feature flag changes.
- Publication is deferred to the assigned PR step.

## Technical approach

**Retire (Task 01).** In `relaunchDynamicTaskAfterFailureOutcomeWithBinding`
(`apps/backend/internal/orchestrator/dynamic_launch.go`), act when
`launchPreparedDynamicRelaunch` returns `dynamicRelaunchSucceeded` and the route
reason is `RouteReasonAutoProviderFailover` or
`RouteReasonAutoFailedRouteRetry`. Retire the error with the session loaded
before the launch and `context.WithoutCancel(ctx)`.
`dismissRecoveredAgentError` already writes only if the stamp still matches,
keeps the record and publishes the inactive event.

The patch in the issue acts when the handoff is accepted. A ceiling deferral
also counts as accepted, so it would remove the controls before a successor
runs. It would also miss automatic failed-route retry.

**Record (Task 01).** `buildRecoveryStatusMessage` adds the failed
`execution_profile_id` and `failure_code` for dynamic sessions. After the error
is retired, load the message by `recoveryStatusMessageID` and add
`automatic_handoff` through the task service's `UpdateMessage`, which also
publishes the live update. The names come from the concrete profiles.

**Render (Task 02).** Add a small `AutomaticHandoffRow` and select it in
`MessageRenderer` before `ActionMessage`.
It follows the look of the existing "Environment prepared" row.

| `failure_code` | Switched | Retried |
| --- | --- | --- |
| `quota_limited` | {{from}} reached its usage limit. Continued with {{to}}. | {{from}} reached its usage limit. Retried automatically. |
| `rate_limited` | {{from}} was rate limited. Continued with {{to}}. | {{from}} was rate limited. Retried automatically. |
| Other capacity codes | {{from}} was unavailable. Continued with {{to}}. | {{from}} was unavailable. Retried automatically. |

**Wait (Task 03).** `SessionRecoveryCard` renders `ProviderQuotaRecoveryBar`
for a usage limit. The bar reuses the card's recovery choices and the existing
handoff dialog. After a failed attempt it stays in place and changes its text.

## Decisions

- 2026-12-30: The user chose the quiet transcript row for a completed handoff.
- 2026-12-30: The user rejected the large usage-limit card, chose the slim bar
  and asked for its implementation. This added Task 03 and criteria .13 to .15
  of `REQ-AGENTS-CLAUDE-SESSION-LIMIT-001`. The recovery card was out of scope
  before.
- 2026-12-30: The user rejected the full card after a failed resume and chose
  the same bar with a new message. Criterion .15 and scenario
  `full-card-returns` expected the full card. They now expect the bar, and the
  scenario is `failed-attempt`. The replaced attempt and its proof are archived
  in the private run directory. All Task 03 checks were repeated.

## ASCII UI preview

```text
UI-01 (before): session after a successful handoff, desktop and phone

  This is the first agent's last message.
  This is the new agent's reply.

  +----------------------------------------------+
  | ! Claude usage limit reached                 |
  |   Capacity resets Dec 31, 3:50 AM.           |
  |   [Resume session]  [Start fresh session]    |
  +----------------------------------------------+   <- replaces the composer

UI-01 (after): desktop

  This is the first agent's last message.
  <-> Claude reached its usage limit. Continued with Codex.   Show details
  This is the new agent's reply.

  +----------------------------------------------+
  | Continue working on the task...              |
  +----------------------------------------------+

UI-01 (after): phone, the sentence wraps

  <-> Claude reached its usage limit.   Show details
      Continued with Codex.

UI-01 (after): details open

  <-> Claude reached its usage limit. Continued with Codex.   Hide details
      | You've hit your 5-hour limit - resets 3:50am (UTC)

UI-02 (after): usage limit without a handoff, desktop

  +------------------------------------------------------------------------+
  | (o) Claude usage limit reached        [Resume] [Use another agent] ... |
  |     Resets today at 3:50 AM, in 2 hr                                   |
  +------------------------------------------------------------------------+

UI-02 (after): phone

  +----------------------------------------+
  | (o) Claude usage limit reached         |
  |     Resets today at 3:50 AM, in 2 hr   |
  | [ Resume ] [ Use another agent ]  ...  |
  +----------------------------------------+

  ... opens: Start fresh session, Technical details

UI-02 (after): a failed resume, desktop and phone keep the same layout

  +------------------------------------------------------------------------+
  | /!\ Couldn't resume the session    [Try again] [Use another agent] ... |
  |     The executor plugin is unavailable.                                |
  +------------------------------------------------------------------------+
```

Required for UI-02: title and reset line before the actions, and one primary
action. That is Use another agent before the reset and Resume after it.

Required for UI-01: one row in the failure's position, reason before outcome, details
closed at first, and the composer available. The row has no warning colour,
badge or recovery action. Icon and spacing are illustrative. The phone details
button has a touch target of at least 44 px. Covers AC 001.6 and 001.7.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.6 | `dynamic_handoff_record_test.go`: `TestDynamicHandoff_RetiresPrecedingError` with `successor launched`, `deferred launch replayed`, `successor launch failed`, `no handoff`, `newer failure`, `failed route retry` |
| 001.7 record | Same file: `TestDynamicHandoff_RecordsHandoffOnMessage` with `switched, then a second handoff keeps the first`, `retried`, `message update fails` |
| 001.7 fallback | `automatic-handoff.test.ts`: valid, missing and invalid data; `message-renderer.test.tsx`: row selection with and without actions |
| Session limit 001.14 | `provider-quota-reset.test.ts`: unknown, passed, today and later resets |
| Session limit 001.15 | `provider-quota-outcome.test.ts`: refused, blocked, typed, unknown, pending and read-only outcomes |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.6, 001.7 | `apps/web/e2e/tests/session/automatic-handoff-row.spec.ts` (`chromium`) |
| 001.6, 001.7 | `apps/web/e2e/tests/session/mobile-automatic-handoff-row.spec.ts` (`mobile-chrome`) |
| Session limit 001.13 to 001.15 | `provider-quota-recovery.spec.ts` (`chromium`) |
| Session limit 001.13, 001.15 | `mobile-provider-quota-recovery.spec.ts` (`mobile-chrome`) |

The browser tests seed the record that the Go tests prove Kandev writes.

## Work orders

- [x] [Task 01: Retire the error and record the handoff](task-01-retire-preceding-error.md)
- [x] [Task 02: Show the handoff row](task-02-handoff-row.md)
- [x] [Task 03: Show the slim usage-limit bar](task-03-usage-limit-bar.md)

## Verification results

- Orchestrator race tests for the handoff, failover, route retry and ceiling
  groups passed. The new retire and record tests failed before the change.
- Unit tests for the row, its selection, the reset text, the attempt outcome and
  the recovery card passed. Typecheck, oxlint, Go lint and locale checks were
  clean.
- After the change to criterion .15, all 18 desktop and 15 phone browser specs
  passed. An earlier phone run measured a menu item during its opening animation.
  That check now waits for the final size.
- The first desktop run showed that a handoff message without recovery actions
  did not reach the row. `MessageRenderer` now selects the row, with a unit test.
- The commit hook found three functions over the lint limits. They were split without
  changing behavior. All checks were then repeated on the merged branch.
- The browser tests use seeded data. No real provider limit was exercised.

## Risks

- A launch can succeed and the agent can still fail during startup. The row then
  stays, and the new failure shows its own card.
- Long profile names wrap. They must not cause horizontal overflow.
- No real provider limit has been exercised.
