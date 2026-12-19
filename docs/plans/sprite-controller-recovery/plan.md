---
created: 2026-12-17
status: draft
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

Tasks 03 and 06 are complete. Continue local work sequentially in order 01, 04, 05, 07 while 02 awaits live evidence. Record incomplete orders with their remaining checks and move to the next independent local case. Keep completion ordered 02 → 01 → 04 → 05 → 07. Before closing each order, rerun affected checks against the integrated changes and verify the original scenarios. Provider rollout requires live compatibility evidence.

## Decisions

2026-12-17. The user asked to unblock the implementation agent. Remove the scheduling dependencies from local fixture selection (AC-PLATFORM-CI-PERFORMANCE-003.8) and local pressure detection (AC-PLATFORM-REMOTE-CONTINUITY-005.4). Neither requires a live Sprite. Keep the original acceptance criteria, verification commands and outstanding live evidence. Recheck the dependency graph before continuing and run the combined UI checks after both paths finish.

2026-12-17. On the user's follow-up to unblock the implementation session, separate local start conditions from completion dependencies. The transport code exists and local fixtures cover controller behavior, build environments, journal admission and UI states. Live verification is still required for the corresponding provider scenarios. All acceptance criteria, evidence requirements and safety checks remain unchanged. Preserve prior attempts and refresh any evidence invalidated by shared file changes.

## Verification results

[Preflight](preflight.md) and live Sprite 2 checks passed on 2026-12-19. Managed Resume restored the original conversation and dirty files after loss of both controllers. Concurrent Resume preserved a single owner and dispatch. The managed Go build completed with 26 successful status probes in the first clean combined run and 24 in the final run and no recorded OOM kill. The list-only credential could not execute a private command. Both disposable Sprites were removed, temporary credentials were revoked and the final test process exited cleanly.

The only missing scenario is mixed-backends. The new organization has no retained Sprite 1 disk. Use a designated isolated v1 fixture and its own scoped test credential. Task 02 and its finish dependencies remain open until that run passes. No rollout or organization defaults changed.

## Risks

A replacement agent can duplicate a live turn. Require server-side ownership and inactivity checks at admission. Client telemetry can be incomplete. Never use a percentage alone to infer a kill. Legacy tokens can list resources without exec access. Verify actual operations and report scope failures separately.
