---
created: 2026-12-17
status: in_progress
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-EXECUTORS-SPRITE-RUNTIME-002
  - REQ-PLATFORM-REMOTE-CONTINUITY-002
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-CI-PERFORMANCE-003
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/platform/system-design/ci-performance.md
legacy_specs: []
---

# Implementation plan: Stable remote tasks on Sprites

## Overview

Start with [provider compatibility](preflight.md). The December 17 probe failed at both the normal helper upload and legacy proxy. A temporary private transport completed a mock turn after session reload. Do not claim production readiness until the first order passes through Kandev without manual intervention.

Two incidents inform recovery. After process loss, reconnect skipped setup and waited 15 seconds for an absent controller. During a later build, a single compiler consumed about 7.5 GiB of an 8 GiB guest and status requests timed out. No kernel OOM kill was recorded on that boot. The interrupted turn left the original agent alive. Resume succeeded after an agent-only stop. Neither an unresponsive process nor journal mismatch alone authorizes that stop.

## Scope

### In scope

- [Executor runtime](../../specs/executors/requirements/sprite-runtime.md) covers private connectivity and profile-scoped build settings.
- [Remote continuity](../../specs/platform/requirements/remote-executor-continuity.md) covers controller repair, stale agents, pressure and one recovery action.
- [Verification performance](../../specs/platform/requirements/ci-performance.md) covers selective fixture builds.

### Out of scope

Migration, account settings, hard memory guarantees, global Go overrides, automatic termination of builds, perpetual keepalives, replaying uncertain prompts and resetting user disks.

## Technical approach

| Target | Connection and identity | Proof and fallback |
| --- | --- | --- |
| Sprites 2 | Named backend, authorized exec, private controller and instance transport | Real managed launch, stream, detach, reload and follow-up. Block on unsupported policy or permissions. |
| Sprites 1 | Existing filesystem and proxy, recorded resource and stream | Retained-session regression. Never migrate according to organization defaults. |
| SSH, remote Docker, Kubernetes | Existing provider bindings and delivery capabilities | Exercise shared recovery and missing telemetry with fixtures. No Sprite installation or process commands. |
| Limited or unknown | Existing session and verified facts only | Preserve the guard, history and explicit recovery options. |

Use the [executor design](../../specs/executors/system-design/sprite-runtime.md), [continuity design](../../specs/platform/system-design/remote-executor-continuity.md) and [fixture selection design](../../specs/platform/system-design/ci-performance.md). Keep production compatibility checks ahead of recovery tests. Measure the cold build before and after runner and environment changes separately. Coordinate edits with the remote executor experience work on continuity and remote metrics. Reuse its session projections if present. No second status surface or duplicate polling loop.

## ASCII UI preview

### UI-01: Remote chat above the composer

Current interrupted state from the incident and proposed desktop states, one at a time.

```text
Before   Connection interrupted   [Retry connection] [Resume] [Stop]
Checking Reconnecting to workspace...                     [Details]
Pressure Workspace is low on memory. Builds may slow down. [Details]
Ready    Work was interrupted.            [Resume]         [Details]
Busy     Checking saved work...           [Resuming...]    [Details]
Blocked  Could not verify the saved session.               [Details]
Missing  Workspace deleted. Unsaved files may be lost. [Start fresh]
```

### UI-02: Phone chat and Details sheet

```text
Work was interrupted.       [Details]
[              Resume              ]
[ Draft message                    ]

Session details              [Close]
Last sync       12:14 UTC
Last reading    5 min ago (offline)
Turn            Interrupted
History         Checking
```

One primary action when safe. Keep Stop accessible through task controls. Disable duplicate submissions while busy. Successful recovery removes the notice and returns to the draft. Details opens a desktop popover or a phone bottom sheet with a fixed close control and scrolling body. Use the existing mobile durable-stream recovery banner for placement. Wrap long text above the keyboard and safe area. Require touch targets, focus return, keyboard access, polite announcements and no clipping at 200% zoom. Labels and spacing are illustrative. Localize every state. UI-01 and UI-02 map to AC-PLATFORM-REMOTE-CONTINUITY-005.3 and .4.

## Tests

Use the focused checks in each work order. Demand real disposable provider evidence for upload, proxy, reconnect and cleanup. Capture actual compiler environment, peak RSS, pressure samples, status latency and selected test IDs. Reject skipped provider cases, lost output, extra prompts, orphan processes or residual resources. Keep raw logs private. If compatibility fails, withhold rollout and retain the original deployment for existing tasks. Never downgrade by recreating a workspace.

## E2E tests

Run the managed Chromium and mobile-chrome durable-stream-recovery suites for the two layouts. Test a fixture-independent suite and send-now-not-delivered together and separately. Verify production transport independently of simulated UI faults.

## Work orders

- [ ] [Task 02: Prove Sprite 2 compatibility](task-02-transport.md)
- [ ] [Task 01: Recover the retained Sprite controller](task-01-controller.md)
- [x] [Task 03: Select E2E fixtures](task-03-fixtures.md)
- [ ] [Task 04: Constrain Go builds](task-04-builds.md)
- [ ] [Task 05: Reconcile interrupted turns](task-05-reconcile.md)
- [x] [Task 06: Detect resource pressure](task-06-pressure.md)
- [ ] [Task 07: Simplify desktop and phone recovery](task-07-recovery-ui.md)

Tasks 03 and 06 can run independently. Complete the remaining work in order 02 → 01 → 04 → 05 → 07. Provider rollout requires live compatibility evidence.

## Decisions

2026-12-17. The user asked to unblock the implementation agent. Remove the scheduling dependencies from local fixture selection (AC-PLATFORM-CI-PERFORMANCE-003.8) and local pressure detection (AC-PLATFORM-REMOTE-CONTINUITY-005.4). Neither requires a live Sprite. Keep the original acceptance criteria, verification commands and outstanding live evidence. Recheck the dependency graph before continuing and run the combined UI checks after both paths finish.

2026-12-17. On the user's follow-up to unblock the implementation session, separate local start conditions from completion dependencies. The transport code exists and local fixtures cover controller behavior, build environments, journal admission and UI states. Live verification is still required for the corresponding provider scenarios. All acceptance criteria, evidence requirements and safety checks remain unchanged. Preserve prior attempts and refresh any evidence invalidated by shared file changes.

2026-12-19. The user explicitly instructed that Task 02 remain paused until a fresh, isolated provider credential and disposable-organization marker are available, and that live proof must not be bypassed. The exact tagged command now fails at the primary credential guard before any provider request. Earlier plan-level claims of completed live Sprite 2 and mixed-backend proof are withdrawn; no acceptance criteria or rollout gates change. Tasks 01, 04, 05 and 07 remain incomplete behind the provider and finish dependencies.

2026-12-19. The PR #6011 review requested fixes for stale recovery confirmation dispatch, cancellable same-Sprite controller admission, unknown-sample pressure streaks, active-view WebSocket pressure delivery, and fixture selection when an option value is `test`. These corrections add regression coverage without replacing acceptance criteria or changing provider, rollout, or credential gates. Private review reproductions remain outside the repository.

## Verification results

Review-fix verification on 2026-12-19 passed: the delayed Start fresh callback regression (RED before the guard, GREEN after), the focused 89-test Vitest set, the session Git-read polling suite (18/18), web lint/typecheck/i18n/sleep lint, the Go controller-lock race test, and the full metrics package with race detection. Fresh production-build desktop and phone detached-flow suites passed 3/3 each. The actual metrics WebSocket delivery ran with execution collection enabled, topbar metrics hidden and the phone drawer closed. The mixed fixture invocation containing `--output test` passed 4/4, retaining the Send Now fixture.

The first web lint run flagged the expanded test describe block over the 100-line limit; the tests were split into focused groups and final lint passed. Preserve that failed attempt and the stale-callback RED log. The current desktop durable-stream attempt passed 3/6 and phone passed 5/6; the isolated desktop native-resume attempt timed out on a delivery-journal lock, while the isolated phone cancellation case passed. These attempts remain failures; no assertions were weakened.

The exact tagged provider command stopped at the missing fresh scoped `SPRITES_API_TOKEN` before any provider request. No personal credential was used and no provider resources were created. Task 02 remains paused; Task 01, 04, 05 and 07 remain incomplete on provider and finish dependencies. See their Resume checkpoints for secure prerequisites and exact commands.

Review correction on 2026-12-19, tested code revision 21199f3dff5c0bc54c16d163e18f56180a8c1995 and Task 07 input digest 168e2357da38157a33e9469c92fdf3a28532bfc0a659f8ed5a16c0e46a863e43. The recovery-state regression was RED before the fence and the focused UI set passed 57/57; i18n, typecheck and lint passed. The fresh managed Chromium and mobile-chrome integrated commands are recorded in Task 07 Results attempts 7/6 and the private commands manifest. Both complete suites passed 12/12. The first Chromium attempt failed before Playwright because /tmp was full; routing TMPDIR/GOTMPDIR to the private root-filesystem cache resolved the build. The first phone process ended with exit 143 after three passing tests and no failure report or cgroup OOM; that interrupted attempt and its captures are preserved, and the full retry passed 12/12. The desktop/phone captures for the healthy-after-late-error and current-rejection states show Connected with sending enabled and the current localized failure respectively; screenshots remain private. Older desktop 3/6, phone 5/6 and journal-lock failures remain historical and are preserved; the current paired runs supersede them only for the local UI and native-fixture checks. Task 02 remains paused for the fresh scoped fm2_ credential and disposable-organization marker, and Task 05 remains a finish dependency. No provider credential or live resource was used in this review correction. The final implementation handoff returned `action=invalid` because Task 01, 02, 04, 05 and 07 remain incomplete; the captured result is in the private run directory.
## Risks

A replacement agent can duplicate a live turn. Require server-side ownership and inactivity checks at admission. Client telemetry can be incomplete. Never use a percentage alone to infer a kill. Legacy tokens can list resources without exec access. Verify actual operations and report scope failures separately.
