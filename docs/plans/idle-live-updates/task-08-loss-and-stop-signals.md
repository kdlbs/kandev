---
id: "08-loss-and-stop-signals"
specification_version: 1
title: "Signals for stopped environments and reopened runs"
status: done
wave: 3
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-003
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-005
acceptance_criteria:
  - AC-PLATFORM-IDLE-LIVE-UPDATES-003.5
  - AC-PLATFORM-IDLE-LIVE-UPDATES-005.5
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
---

# Task 08: Signals for stopped environments and reopened runs

## Summary

Replace two waits with a signal: a stopped environment, and an automation run that opens or closes through its task.

## In scope

- Environment read on agent connection loss and on prompt submission.
- Automation subscriber that publishes `automation.changed` when a task change opens or closes a run.

## Out of scope

- Changes to queue limits, message coalescing, the 30-second reads, composer layout, and copy.
- Watching containers or remote hosts from the server.

## Acceptance

- A lost agent connection or a submitted prompt reads the environment at once.
- An idle automation pin changes when its finished run's task is restarted.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/specs/office/system-design/automation-run-recorded-events.md",
  "apps/backend/internal/automation/changed.go",
  "apps/backend/internal/automation/provider.go",
  "apps/backend/internal/automation/store.go",
  "apps/web/hooks/domains/session/environment-live-resource.ts",
  "apps/web/hooks/domains/session/use-executor-environment-availability.ts",
  "apps/web/hooks/domains/session/use-executor-environment-availability.test.ts",
  "apps/web/components/task/chat/chat-input-area.tsx",
  "apps/web/components/task/chat/chat-input-area.test.tsx",
  "apps/backend/internal/automation/task_run_subscriber.go",
  "apps/backend/internal/automation/task_run_subscriber_test.go",
  "apps/web/e2e/tests/layout/idle-live-updates.spec.ts"
 ],
 "scenarios": [
  {
   "id": "environment-recheck",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-005.5"
   ],
   "owner": "08-loss-and-stop-signals",
   "setup": "open a task with a running environment",
   "action": "deliver an agent connection error, then submit a prompt while the read is pending",
   "expected": "each trigger makes one refresh call; a call that overlaps an active read joins that HTTP request rather than starting another, and the prompt is sent without waiting",
   "check": "Vitest",
   "surfaces": []
  },
  {
   "id": "run-follows-task",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-003.5"
   ],
   "owner": "08-loss-and-stop-signals",
   "setup": "create one automation run whose task has a cancelled primary session, and one task without a run",
   "action": "restart, cancel, archive, restore, replace the primary session, delete, and send unrelated task updates",
   "expected": "one event for each change of the open state, none for unrelated updates or for the task without a run",
   "check": "Go integration test with the store",
   "surfaces": []
  },
  {
   "id": "pin-reopens",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-003.5"
   ],
   "owner": "08-loss-and-stop-signals",
   "setup": "pin an idle automation whose finished run has a cancelled task",
   "action": "restart the task session",
   "expected": "the pin shows running within two seconds without a timer read before it",
   "check": "managed Playwright, chromium",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && env $(env | sed -n 's/^\(KANDEV_FEATURES_[A-Z0-9_]*\)=.*/-u \1/p') go test -race -trimpath ./internal/automation ./internal/gateway/websocket)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/ components/task/chat/chat-input-area.test.tsx lib/ws/handlers/)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/layout/idle-live-updates.spec.ts tests/chat/hidden-running-backfill.spec.ts
```

## Files likely touched

- `docs/specs/office/system-design/automation-run-recorded-events.md`
- `apps/backend/internal/automation/changed.go`
- `apps/backend/internal/automation/provider.go`
- `apps/backend/internal/automation/store.go`
- `apps/web/hooks/domains/session/environment-live-resource.ts`
- `apps/web/hooks/domains/session/use-executor-environment-availability.ts`
- `apps/web/hooks/domains/session/use-executor-environment-availability.test.ts`
- `apps/web/components/task/chat/chat-input-area.tsx`
- `apps/web/components/task/chat/chat-input-area.test.tsx`

## Dependencies

None.

## Risks

- `task.updated` is frequent. Publish only on a change of the open state.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/platform/system-design/idle-live-updates.md)

## Results

```json
[
 {
  "id": "environment-recheck",
  "attempt": 1,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "0e2547c49f2ac676514f3d36a4f7f973f5a447899e5fae1c2d3dc5779cc79327",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/ components/task/chat/chat-input-area.test.tsx lib/ws/handlers/)",
  "observed": "230 files and 2394 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task08-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task08-vitest.log": "1632274a757b1430e68ed104789862052a1a29b515565d5a3edae7893d2e1572"
  },
  "verdict": "pass"
 },
 {
  "id": "run-follows-task",
  "attempt": 1,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "0e2547c49f2ac676514f3d36a4f7f973f5a447899e5fae1c2d3dc5779cc79327",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -race -trimpath ./internal/automation ./internal/gateway/websocket)",
  "observed": "Automation and gateway packages passed with the race detector.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task08-go.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task08-go.log": "b2e310197da536eb3cbe68814ab05c42bf5961c1c7a18f96bda5e6fe3c22ede6"
  },
  "verdict": "pass"
 },
 {
  "id": "pin-reopens",
  "attempt": 1,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "0e2547c49f2ac676514f3d36a4f7f973f5a447899e5fae1c2d3dc5779cc79327",
  "command": "pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project chromium tests/layout/idle-live-updates.spec.ts tests/automations-sidebar.spec.ts ; pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project chromium tests/chat/hidden-running-backfill.spec.ts",
  "observed": "Both specs passed, including the restarted automation pin.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task06-desktop-r3.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task06-desktop-r3.log": "bd5311cff1dd888e798639719129afccdb6fb990cf39f4a59c7997af6a8f1574",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill-r3.log": "2b624ec62114f3864c04f79e31c01016f9086265f3676a1de06cf7379a75d887"
  },
  "verdict": "pass"
 },
 {
  "id": "environment-recheck",
  "attempt": 2,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "c6bc74c54aacc85835005c58ca8e32a5d2e666aa5e3d59ed5ac1d6ef4ef11086",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/ components/task/chat/chat-input-area.test.tsx lib/ws/handlers/)",
  "observed": "230 files and 2394 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task08-vitest-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task08-vitest-fx.log": "cfa4af3472a637863175e5896587a0af6595322a380fdc13a327524a942690c8"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 },
 {
  "id": "run-follows-task",
  "attempt": 2,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "c6bc74c54aacc85835005c58ca8e32a5d2e666aa5e3d59ed5ac1d6ef4ef11086",
  "command": "(cd apps/backend && go test -race -trimpath ./internal/automation ./internal/gateway/websocket)",
  "observed": "Automation and gateway packages passed with the race detector.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task08-go-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task08-go-fx.log": "a48b18f7dfc8f5b31c3ef363d1cb82832a28b5a3167f9ceb70a687033e38707f"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 },
 {
  "id": "pin-reopens",
  "attempt": 2,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "c6bc74c54aacc85835005c58ca8e32a5d2e666aa5e3d59ed5ac1d6ef4ef11086",
  "command": "pnpm --dir apps/web e2e:run  --host --shards 1 --project chromium tests/layout/idle-live-updates.spec.ts tests/chat/hidden-running-backfill.spec.ts",
  "observed": "Both specs passed, including the restarted automation pin and the hidden running backfill.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task08-e2e-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task08-e2e-fx.log": "025e6eea5b3f3ed929a3f03bca03958a7a08755ddc981ae5c661b9132b6d6e12"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 }
]
```
