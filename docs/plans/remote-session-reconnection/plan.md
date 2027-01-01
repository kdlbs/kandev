---
created: 2026-12-23
status: done
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
legacy_specs: []
---

# Implementation Plan: Reconnect remote sessions independently

## Overview

Two agents survived on one cold Sprite. After wake, one reattached and the other remained guarded because its last settled prompt was absent from the remote submission list. Idle cleanup had also recorded both as stopped during verification. Reproduce these as separate failures. Success means both original conversations can continue after verified recovery, while a genuinely uncertain sibling stays protected and clearly identified.

## Scope

### In scope

Extend the [Platform requirements](../../specs/platform/requirements/remote-executor-continuity.md) and [design](../../specs/platform/system-design/remote-executor-continuity.md#returning-to-a-shared-remote-workspace). Preserve identity, wake on authorized demand, bound visible waiting, pause failed Git polling and unify the recovery UI.

### Out of scope

No manual database edits, forced restart, new provider support, automatic replacement, quota override or changes to delivery retention. Publication is deferred to the assigned PR step.

## Technical approach

1. Protect pending owners in reconcile_liveness.go and separate historical settlement from active evidence in proveRecoveredRemoteInstance. Reuse existing locks, cursor checks and owner snapshots.
2. In executor_sprites_recovery.go share only the wake. Use RetrySessionDelivery and existing session.recover retry_connection after authorization, with no launch fallback. Extend RecoverySummaryDTO through remote_continuity_projection.go. Keep normal inventory read-only.
3. Share summarizeRecoveryView between the composer, tab indicators and cloud details. Gate Git reads and dispatch by session. Exercise the full restart with two sessions and deliberately reversed responses.

| Provider and transport | Identity and support | Evidence and fallback |
| --- | --- | --- |
| Sprites 1 and 2 via existing command and proxy adapters | Saved backend, account, Sprite, execution and stream | Test both adapter bindings. Unknown or changed binding stays guarded |
| SSH, remote Docker and Kubernetes via existing controllers | Verified durable association only | Shared proof controls. No Sprite wake or new storage promise |
| Remote plugins and limited sessions | Existing capability and owner rules | Preserve plugin reasons and unknown history. No inferred durable support |
| Local or fresh setup | No retained remote owner | Existing launch and genuine failure UI |

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview). AC-PLATFORM-REMOTE-CONTINUITY-005.9, AC-PLATFORM-REMOTE-CONTINUITY-005.10 and AC-PLATFORM-REMOTE-CONTINUITY-005.11. Verify each state in the shared restart journey.

UI-01: Desktop task, observed before and proposed after selecting Luna

```text
Before   Cloud ready
         Couldn't start a session                [Retry]
         [Opus] [Luna*]
         Reconnecting                            [Details]
         Session recovery failed                 [Resume session]

After    Workspace ready                         [Cloud]
         [Opus] [Luna* ~]
         Previous turn hit usage limit           [History >]
         ---------------------------------------------------
         Waking Sprite                           [Details]
         Draft...                                [Send off]

Slow     Still checking saved messages           [Details]
Blocked  [Opus] [Luna* !]
         Can't verify the last turn    [Check again] [Details]
Stopped  Agent stopped                 [Resume]      [Details]
Healthy  [Opus*] [Luna !]    Opus draft...           [Send]
Restored [Opus] [Luna*]      Luna draft...           [Send]
```

UI-02: Phone task, session picker and temporary Details drawer

```text
[Luna ! v]      [Cloud]      [Session picker]
                              Opus     Connected
History scrolls               Luna     Needs attention
-----------------------
Checking saved messages      [Luna details]   [Close]
[Details]                     Workspace    Ready
Draft...    [Send off]        Agent        Checking
                              Last sync    Unknown
If blocked                    History      Unverified
[Check again] [Details]       Last turn    Complete
```

Each line labelled Slow through Restored replaces the previous state. The cloud always follows independent workspace evidence. A cold workspace shows Waking until verified. Require a single composer notice, the active session name, accessible non-color indicators and independent drafts. Text and spacing are illustrative. Keep the composer fixed below scrolling history. On phones use the existing session switcher and RecoveryDetailsControl inset drawer because these facts are temporary. Keep the drawer header fixed above one scroll body, clear the keyboard and safe area, return focus and retain desktop selection preferences. Stack long actions. Never hide an available primary action in Details.

## Tests

- 006.3 and 006.4 use reclaim_lifecycle_test.go TestRemotePendingReclaim and task08_remote_recovery_test.go TestRemoteSettledReattach.
- 006.5 and 006.6 use executor_sprites_recovery_test.go TestSpritesForegroundWake and remote_continuity_projection_test.go TestRemoteRecoveryProgress. Test polling in use-session-git-reads.test.ts.
- 005.9 through 005.11 use the guard refusal and composer notice suites plus the integrated journey. Exact selectors, negative controls and evidence belong to each order.

## E2E tests

Extend the existing remote continuity restart journey in system/restore-reconnect.spec.ts (chromium) and system/mobile-restore-reconnect.spec.ts (mobile-chrome) for all seven criteria. Use an isolated deterministic provider and real backend restart, persistent readback and UI captures. A provider simulation establishes application behavior only. Where disposable authorized Sprites are available, separately record a real cold return on each supported backend. Never use live user tasks as fixtures.

## Work orders

- [x] [Task 01: Preserve and reattach verified owners](task-01-ownership.md)
- [x] [Task 02: Wake and report progress](task-02-wake.md)
- [x] [Task 03: Present one session recovery flow](task-03-session-ui.md)

## Decisions

2026-12-23. Planning assumptions for all three orders. Only eligible foreground use may wake compute. The 15 and 60 second thresholds are proposed feedback intervals. They grant no launch authority. Keep healthy tabs usable while a sibling is guarded. Coordinate with [controller repair](../sprite-controller-recovery/plan.md) and [restart verification](../remote-executor-reliability/plan.md). Their pending provider checks remain independent and provide no pass for this package.

## Verification results

Verified locally on 2026-12-23. All six scenarios passed the focused backend and Vitest suites, and both managed Playwright projects passed the shared restart journey with eighteen reviewed captures. The provider was simulated locally. Public docs and i18n validation passed.

## Risks

A false positive can duplicate a prompt or lose history. A false negative leaves a live agent inaccessible. Reproduce both before relaxing any check. Provider wake latency and supported legacy evidence vary. Preserve an actionable limitation when proof is unavailable.
