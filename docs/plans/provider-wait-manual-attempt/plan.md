---
created: 2026-12-26
status: draft
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002
system_design:
  - ../../specs/agents/system-design/dynamic-circuit-health.md
legacy_specs: []
---

# Implementation Plan: Provider wait and Try now

## Overview

A resumed session stays locked while its profile's resource circuit is open,
even when the provider limit has already ended. First keep the composer usable
and show the wait. Then add **Try now**, which lets one session test the
provider and releases the others after a clean turn. The first order is useful
without the second.

## Confirmed root cause

- `prepareQueueDrainDispatchIdentity` calls `queueDrainBlockedByFixedProfile`
  before it reads the queue, so an empty queue also records a suspension.
- `surfaceFixedProfileSuspension` writes the suspension to `error_message`.
  `deriveSessionFlags` maps `WAITING_FOR_INPUT` plus any error to
  `needsRecovery`, which disables the composer. The recovery card was already
  resolved, so no Resume action remains.
- `ReleaseAccountBlock` releases only owner holds. No action ends a timed wait.

Observed on 2026-12-26: resume resolved the error at 23:06:52.465Z and the wait
was recorded at 23:06:52.522Z with an empty queue. After the provider limit was
lifted, the circuit still refused prompts until its stored reset.

## Scope

### In scope

- A typed wait record, a usable composer, and a chat notice.
- **Try now** for fixed profiles, and the same permission on explicit Resume.
- Release of all sessions on the resource after a clean admitted turn.
- Recovery of sessions locked by the old error text.

### Out of scope

- Automatic early attempts, provider polling, and shared account keys.
- Dynamic-profile, Office, and account-hold recovery changes.
- Publication is deferred to the assigned PR step.

## Technical approach

1. **Wait record.** `surfaceFixedProfileSuspension` saves one typed record with a
   guarded, idempotent write and stops writing `error_message`. Clears store
   `null`. `resumeFixedProfileWaits` normalizes legacy text.
2. **Notice.** Add `lib/provider-wait.ts` and `ProviderWaitNotice`, mounted in
   `ComposerStatusNotices`. `mergeSessionMetadata` and `deriveSessionFlags` keep
   their current logic; tests pin the `null` clear.
3. **Queueing.** Use one helper for suspended prompts in both branches of
   `message_handlers.go`, with the metadata that
   `queuePromptIfAdmissionDeferred` already keeps. Add the wait to
   `blocksQueueAutoDelivery` and disable **Send now**.
4. **Manual attempt.** Branch `ApplyRouteAction` for a fixed session with
   `retry`. Store a one-turn grant bound to the circuit's observation number.
   Check it in `fixedProfileSuspensionForSession` and
   `admitFixedProfileDispatch`; claim it only when a prompt is admitted.
5. **Proof.** Add a compare-and-close method to `CircuitRegistry`. Call it from
   the three clean-completion sites that call
   `ResetFixedProfileCircuitFailures` when the settled turn owns the grant.

This reuses the current WebSocket action, queue, sweep, and event. It adds no
table, endpoint, timer, setting, or dependency. Releasing the circuit on click
would be smaller, but would send every waiting session's queued message at once
to a provider that may still be limited.

## ASCII UI preview

Structure, control order, and actions are required. Copy, spacing, and times are
illustrative. Existing tokens and `@kandev/ui` controls apply.

### UI-01: Current behavior (defect)

Entry: open a task whose session was resumed during a limit.

```text
| [Resolved] Agent encountered an error                    |
| >_ Resumed agent Claude                                  |
+----------------------------------------------------------+
| Resume the session to send a message.        (disabled)  |
+----------------------------------------------------------+
```

### UI-02: Waiting, desktop

```text
| >_ Resumed agent Claude                                  |
+----------------------------------------------------------+
| (clock) Claude usage limit reached           [ Try now ] |
|         Resets at 01:50. Messages you send               |
|         will wait until then.                            |
+----------------------------------------------------------+
| Message the agent...                          (enabled)  |
| [mode] [+] [@]                      [model]  [ Send ]    |
+----------------------------------------------------------+
```

With a queued message, the existing queue row stays below the notice, between it
and the composer. Its **Send now** action is disabled. AC .1, .2, .3.

After the reset time, the second line reads "Checking whether Claude is available
again." until the wait clears.

### UI-03: Trying, and request failed

```text
| (clock) Claude usage limit reached        [ (o) Trying ] |  disabled
|         Resets at 01:50. Messages you send will wait.    |

| (clock) Claude usage limit reached           [ Try now ] |
|         Resets at 01:50. Messages you send will wait.    |
|         Could not try again. Check your connection.      |  role=alert
```

On success the notice closes. AC .3, .7.

### UI-04: Provider is still limited

The existing recovery card shows the new reset. The notice is hidden while the
card is active, so there is one place to act. Its actions also grant an attempt.

```text
| (!) Claude usage limit reached                           |
|     Model: sonnet                                        |
|     Capacity resets 27 Dec, 06:50.                       |
|     > Technical details                                  |
|     [ Resume session ]  [ Start fresh session ]          |
```

AC .4, .5.

### UI-05: Account hold

```text
| (!) Claude account needs attention                       |
|     Messages you send will wait until the account hold   |
|     is released.                                         |
```

No **Try now**. AC .6.

### UI-06: Waiting, phone

The notice stacks above the composer. The action spans the notice and is at
least 44 px high on phones and coarse pointers; desktop keeps 28 px. The transcript remains the only scroll owner.

```text
+------------------------------+
| (clock) Claude usage limit   |
|         reached              |
| Resets at 01:50. Messages    |
| you send will wait.          |
| [         Try now          ] |
+------------------------------+
| Message the agent...         |
| [+]                 [ Send ] |
+------------------------------+
```

AC .8. Nearest shipped example: `DynamicRouteRecovery`, which stacks on phones
and becomes a row at the `sm` breakpoint. Inline placement keeps a temporary
state beside the composer that it affects; a drawer would hide it.

## Tests

| AC | Evidence |
| --- | --- |
| .1, .9 | `fixed_profile_wait_test.go`: `TestFixedProfileWaitKeepsSessionUsable`, `TestFixedProfileWaitPreservesOtherErrors`, `TestFixedProfileWaitNormalizesLegacyErrorOnce`; `session_test.go`: null wait is not listed; `session-merge-provider-wait.test.ts`; `provider-wait.test.ts`; `provider-wait-notice.test.tsx` |
| .2 | `message_handlers_queue_on_runtime_unavailable_test.go`: suspended prompt and created-session cases; `fixed_profile_wait_test.go`: `TestFixedProfileWaitStartsCreatedSessionFromQueue` |
| .3, .5, .6, .7 | `fixed_profile_attempt_test.go`: `TestFixedProfileAttemptPermitsOneTurn`, `TestFixedProfileAttemptRefusals`; `fixed_profile_attempt_delivery_test.go`: `TestFixedProfileAttemptRequiresExplicitAction`, `TestFixedProfileAttemptKeepsQueueWhenAutoRunOff`; `fixed_profile_attempt_recovery_test.go`: restart, passthrough and unlaunched-session cases; `handlers_route_action_test.go`: error mapping |
| .4 | `fixed_profile_attempt_test.go`: `TestFixedProfileAttemptOutcomes`; `circuit_observation_test.go`: `TestCloseTimedCircuitRequiresObservation` |

## E2E tests

| Flow | AC | File | Project |
| --- | --- | --- | --- |
| Wait, queue a message, try, clean turn, second session released | .1-.4 | `e2e/tests/session/provider-wait.spec.ts` | `chromium` |
| Same main flow with touch, containment, and a narrow fine-pointer check | .8 | `e2e/tests/session/mobile-provider-wait.spec.ts` | `mobile-chrome` |

## Work orders

- [x] [Task 01: Keep a waiting session usable](task-01-usable-wait.md)
- [x] [Task 02: Add the manual attempt](task-02-manual-attempt.md)

## Verification results

Pending.

## Risks

- A session that never started may not start from its queue today. Task 01 tests
  this first; if it fails, use the existing created-session launch from the drain.
- `session.route_action` for dynamic profiles still checks view access only. That
  existing gap is outside this package and needs a separate fix.
- A late failure from an older turn can renew the wait after a grant. The wait
  is conservative and the user can try again.
- A consumed queued message is not restored if the provider refuses its turn.
  This is the existing failed-turn behavior; the recovery card offers Resume.
- Other readers may depend on `resource suspended` in `error_message`. Search
  for them in Task 01 before removing the write.
