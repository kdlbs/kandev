---
created: 2026-12-15
status: in_progress
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-001
  - REQ-PLATFORM-REMOTE-CONTINUITY-002
  - REQ-PLATFORM-REMOTE-CONTINUITY-003
  - REQ-PLATFORM-REMOTE-CONTINUITY-004
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
legacy_specs: []
---

# Remote executor reliability

## Overview

The user narrowed verification to a short outage of an isolated Kandev host with a live Sprite. An eight-hour run and a physical phone are outside this review. Keep desktop and emulated phone checks. Recovery UI should explain what happens to files and messages without displaying or configuring the offline duration. The runtime limit remains unchanged.

Make it safe to assess a remote task after losing the host connection. First protect delivery during repeated reconnects. Add verified provider storage, check offline policy, show the guarantees and exercise real controller shutdown. [Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md).

### Baseline

A disposable Sprite running the installed agentctl and a mock agent retained dirty files and completed a short turn offline. One reconnect yielded 1,000 of 1,000 numbered messages. Killing the client after 50 catch-up frames yielded 810 and 849 in separate trials, with successful terminal events. These counts measure client observations. They do not prove which events a full backend would commit. The live endpoint reported storage_not_durable. No full live controller restart was exercised. Other provider risks come from code inspection.

An 85-second turn outlasted a one-minute test budget. [The existing policy](../../specs/platform/requirements/detached-mcp-call-wait.md) excludes unjournaled dispatch from cancellation. Enabling the journal changes that result for new eligible sessions. A mobile visibility assertion passed with clipped text.

## Scope

### In scope

Recover the recorded owner, preserve output through another interruption, distinguish process, files and history, communicate limits and validate actual host restarts.

### Out of scope

Backups, provider billing and uptime guarantees, migration of active journals, policy changes to archive and deletion, new credential services and production plugin releases.

## Technical approach

Reuse agentctl delivery v2, the persisted contiguous receipt, remote recovery guard and terminal retirement. Check remote_recovery_evidence.go before accepting legacy delivery. Keep optional retention facts in existing executor metadata and add recovery fields to session reads and updates. Extend the plugin descriptor additively. No new queue or database of events. Roll out to newly created owners. Verify old instances and preserve recorded paths.

| Provider and transport | Identity and capability | Intended behavior and proof | Unsupported or missing |
| --- | --- | --- | --- |
| Sprites proxy | Saved Sprite and journal owner | Reopen on helper replacement, compare hashes and sequences | Old sessions limited, missing Sprite requires explicit fresh start |
| SSH tunnel | Verified host and task path | Reboot test host, recover files and journal | Reject changed identity |
| Remote Docker daemon | Volume labels and saved resource | Replace container and compare stream, verify workspace separately | Keep legacy container, block lost volume |
| Kubernetes exec | Claim UID and recorded layout | Replace pod on each PVC layout and compare history | Ephemeral limited, wrong claim blocked |
| Plugin control | Versioned retention and resource ID | Fixture reattach on declared storage | Legacy limited, invalid proof rejected |

## ASCII UI preview

### Desktop · executor selector and task details

```text
Before launch    Sprites
                 Files stay until the workspace is removed
                 Missed messages can be restored

Task             Connected      Last saved 18:20     [Details]
```

### Phone · task and recovery sheet

```text
Before launch
[ Sprites                      v ]
  Files stay until the workspace is removed
  Missed messages can be restored

Task
  Some messages are missing.
  Check recent changes before continuing.
[ Details ]

Details                            [x]
Files            Files stay until the workspace is removed
Saved messages   Some messages are missing
Work             Complete
```

The views illustrate different sessions. For an eligible stopped session show the existing [Resume] beside Details. Resume preserves ACP history and handles eligible unknown prompts implicitly. Only confirmed Sprite loss substitutes [Start fresh] with a warning about unpushed files. No recovery action appears during live reattachment. Required for AC-PLATFORM-REMOTE-CONTINUITY-005.1 and AC-PLATFORM-REMOTE-CONTINUITY-005.2 are independent workspace, history and turn facts, wrapping text, an accessible details control and an appropriate next action. Use a phone sheet with focus return and 44px touch targets. On desktop keep details anchored. While checking, show unknown. During catch-up show progress without a success claim. Disable unsafe sending on blocked storage and offer storage details. After verification collapse to a compact connected summary. Copy and timestamps are illustrative.

## Tests

Planned methods and existing target files follow. Each order owns its setup, commands and evidence. Extend existing equivalent tests first and reconcile names in the package.

| Acceptance | File | Test |
| --- | --- | --- |
| AC-PLATFORM-REMOTE-CONTINUITY-001.1, AC-PLATFORM-REMOTE-CONTINUITY-001.2 | remote_recovery_replay_test.go | TestRemoteContinuityReplay |
| AC-PLATFORM-REMOTE-CONTINUITY-002.1, AC-PLATFORM-REMOTE-CONTINUITY-002.2 | executor_sprites_operations_test.go | TestRemoteContinuitySprites |
| AC-PLATFORM-REMOTE-CONTINUITY-002.1 | executor_sprites_recovery_test.go | TestRemoteContinuitySpritesController |
| AC-PLATFORM-REMOTE-CONTINUITY-003.1 | executor_docker_journal_reconnect_test.go | TestRemoteContinuityDocker |
| AC-PLATFORM-REMOTE-CONTINUITY-003.1, AC-PLATFORM-REMOTE-CONTINUITY-003.2 | executor_kubernetes_restart_test.go | TestRemoteContinuityStorageKubernetes |
| AC-PLATFORM-REMOTE-CONTINUITY-003.1 | executor_ssh_control_test.go | TestRemoteContinuityStorageSSH |
| AC-PLATFORM-REMOTE-CONTINUITY-003.2 | executor_plugin_launch_test.go | TestRemoteContinuityPlugin |
| AC-PLATFORM-REMOTE-CONTINUITY-004.1, AC-PLATFORM-REMOTE-CONTINUITY-004.2 | offline_budget_test.go | TestRemoteContinuityBudget |
| AC-PLATFORM-REMOTE-CONTINUITY-005.1, AC-PLATFORM-REMOTE-CONTINUITY-005.2 | detached-episode.spec.ts and mobile-detached-episode.spec.ts | remote continuity |
| AC-PLATFORM-REMOTE-CONTINUITY-004.1 | lifecycle/offline_budget_test.go | TestRemoteContinuityBudgetAdapters |
| AC-PLATFORM-REMOTE-CONTINUITY-005.1 | executor_profile_handlers_test.go | TestRemoteContinuityProfile |
| AC-PLATFORM-REMOTE-CONTINUITY-005.2 | runtime_storage_test.go and session_notifications_test.go | TestRemoteContinuityProjection and TestRemoteContinuityRevision |
| AC-PLATFORM-REMOTE-CONTINUITY-005.2 | session-delivery-storage.test.ts and session-slice.upsert.test.ts | remote continuity ordering |
| AC-PLATFORM-REMOTE-CONTINUITY-006.1, AC-PLATFORM-REMOTE-CONTINUITY-006.2 | executor_sprites_e2e_test.go and planned remote_continuity_e2e_test.go | TestSpritesE2ERemoteContinuity and TestRemoteContinuityHostRestart |

## E2E tests

For AC-PLATFORM-REMOTE-CONTINUITY-005.1 and AC-PLATFORM-REMOTE-CONTINUITY-005.2 use apps/web/e2e/tests/chat/detached-episode.spec.ts on chromium and mobile-detached-episode.spec.ts on mobile-chrome. Exercise launch through reload and delayed updates. For AC-PLATFORM-REMOTE-CONTINUITY-006.1 and AC-PLATFORM-REMOTE-CONTINUITY-006.2 run the real restart fixture in task 08 and independently verify both layouts against provider and database evidence. Use apps/web/e2e/tests/system/restore-reconnect.spec.ts and mobile-restore-reconnect.spec.ts on chromium and mobile-chrome respectively. Assert no restart-driven dispatch before opening the task. Exercise open-time preferences and protected queues separately. Missing infrastructure leaves that provider unverified.

## Work orders

- [x] [Task 01: Fence remote replay and expose gaps](task-01-replay.md)
- [x] [Task 02: Enable retained Sprites journals](task-02-sprites.md)
- [x] [Task 03: Retain remote Docker journals across replacement](task-03-remote-docker.md)
- [x] [Task 04: Verify SSH and Kubernetes storage identity](task-04-ssh-kubernetes.md)
- [x] [Task 05: Negotiate plugin journal retention](task-05-plugins.md)
- [x] [Task 06: Verify offline policy at dispatch](task-06-offline-policy.md)
- [ ] [Task 07: Explain remote guarantees and recovery](task-07-recovery-ui.md)
- [ ] [Task 08: Recover real tasks after controller shutdown](task-08-host-restart.md)

Start with 01. Orders 02 through 04 consume the same recovery rules. Order 05 follows 02 because they share the request builder. Order 06 needs 01 through 05 for the full adapter matrix. Complete provider wiring and policy before 07, then run 08. Prioritize the Sprites path first. A shared file or generated interface requires serialized edits.

## Verification results

- Task 01-06 feature tests passed on controlled provider/transport fixtures: `TestRemoteContinuityReplay`, `TestRemoteContinuitySprites`, `TestRemoteContinuitySpritesController`, `TestRemoteContinuityDocker`, `TestRemoteContinuityStorageSSH`, `TestRemoteContinuityStorageKubernetes`, `TestRemoteContinuityPlugin`, `TestRemoteContinuityBudget`, and `TestRemoteContinuityBudgetAdapters`, plus focused lifecycle/process regression tests. `make -C pluginsdk test` passed race-enabled SDK tests and the plugin fixture Go tests passed.
- Task 07 verification passed: `TestRemoteContinuityProfile`, `TestRemoteContinuityProjection`, `TestRemoteContinuityRevision`; frontend `vitest` for recovery summary ordering/merge and composer tests (82 tests); `pnpm run typecheck`; changed-file `oxlint --deny-warnings`; `pnpm i18n:check`, `pnpm lint:i18n`; specification and decision validation; `git diff --check`.
- Task 08 live Sprites checks passed on 2026-12-16 with a deterministic test agent and isolated controllers. After SIGTERM and SIGKILL, each Sprite produced the rest of its 1,000 messages while the host was down. Both reattached with exact history and unchanged dirty files. See task 08 for measurements and limits. Live SSH, remote Docker, Kubernetes and plugin trials remain open.

## Rollout

Follow the [storage ownership ADR](../../decisions/2026-12-15-remote-journal-ownership.md). Use disposable new owners first. The recorded capability pins behavior per execution. A global kill switch could strand live journals or silently weaken recovery. Introduce no runtime flag. On failure suspend new affected launches operationally, keep the compatible controller running for existing owners and drain them before downgrade. Never delete retained state to enable rollback.

## Risks

A resource name can be reused. Prove ownership before writes. An unacknowledged gap can coincide with a successful terminal. Compare independent message IDs, files and persisted cursors. A host shutdown can interrupt credential services even when the worker survives. Preserve provider-specific limits in release guidance.
