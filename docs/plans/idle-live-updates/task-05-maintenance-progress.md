---
id: "05-maintenance-progress"
specification_version: 1
title: "Event-started maintenance progress"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-004
acceptance_criteria:
  - AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
---

# Task 05: Event-started maintenance progress

## Summary

Start maintenance polling from a pushed event and stop it when every operation is idle. This closes the gap where a run of about 35 seconds could pass unseen.

## In scope

- Add a registry callback for a run start and finish.
- Publish and forward a content-free event.
- Invalidate the maintenance query on the event and on reconnect, and remove the idle interval.

## Out of scope

- Progress calculation, notice layout, copy, and shrink suggestion.

## Acceptance

- An idle client sends no periodic maintenance request.
- A run that ends 35 seconds after it starts shows its notice.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/specs/system-page/system-design/database-maintenance-progress.md",
  "apps/backend/internal/events/types.go",
  "apps/backend/pkg/websocket/actions.go",
  "apps/backend/internal/system/maintenance/progress.go",
  "apps/backend/internal/system/maintenance/progress_test.go",
  "apps/backend/internal/system/system.go",
  "apps/backend/internal/gateway/websocket/system_notifications.go",
  "apps/web/lib/types/backend.ts",
  "apps/web/lib/ws/handlers/system-events.ts",
  "apps/web/hooks/domains/system/use-maintenance-progress.ts",
  "apps/web/hooks/domains/system/use-maintenance-progress.test.ts",
  "apps/web/lib/system-database-maintenance.ts",
  "apps/backend/internal/system/system_maintenance_event_test.go",
  "apps/backend/internal/gateway/websocket/agent_runtime_notifications_test.go",
  "apps/web/lib/types/system-database-events.ts"
 ],
 "scenarios": [
  {
   "id": "registry-event",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-004.4"
   ],
   "owner": "05-maintenance-progress",
   "setup": "register one operation",
   "action": "call Start twice, Report, Wait, and Finish",
   "expected": "one start and one finish callback, and no deadlock when the callback reads the registry",
   "check": "Go unit test",
   "surfaces": [],
   "prerequisites": [
    "pull request 6476 merged to main"
   ]
  },
  {
   "id": "short-run",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-004.4"
   ],
   "owner": "05-maintenance-progress",
   "setup": "load the query with every operation idle",
   "action": "deliver the event, then return checking until 30 seconds and running until 35 seconds",
   "expected": "no request before the event, a visible notice before 35 seconds, and no request after idle",
   "check": "Vitest with fake timers",
   "surfaces": [],
   "prerequisites": [
    "pull request 6476 merged to main"
   ]
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -run 'Registry|Maintenance|SystemNotification' ./internal/system/maintenance ./internal/system ./internal/gateway/websocket)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-maintenance-progress.test.ts components/app-status-bar/)
```

## Files likely touched

- `apps/backend/internal/events/types.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/system/maintenance/progress.go`
- `apps/backend/internal/system/maintenance/progress_test.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/gateway/websocket/system_notifications.go`
- `apps/web/lib/types/backend.ts`
- `apps/web/lib/ws/handlers/system-events.ts`
- `apps/web/hooks/domains/system/use-maintenance-progress.ts`
- `apps/web/hooks/domains/system/use-maintenance-progress.test.ts`

## Dependencies

No work order. External prerequisite: #6476 must be on `main` and merged into this branch.

## Risks

- #6476 can still change. Check the registry and hook names before starting.
- Update the notice section of the #6476 design in the same change, because it says that no push exists.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/platform/system-design/idle-live-updates.md): Maintenance progress.
- `docs/specs/system-page/system-design/database-maintenance-progress.md`, after #6476 merges.

## Results

Implemented in the working tree. `maintenance.Registry` has an optional
`SetOnChange` callback fired once after `Start` begins a run and once after
`Finish` ends one, outside the mutex; repeated calls and nil operations do not
fire. `system.Provide` publishes the empty-payload
`system.database.maintenance.updated` event, forwarded by
`SystemEventBroadcaster`. Web handler emits a module channel that invalidates
all maintenance query identities, cancels pending reads before refetching, and
a reconnect triggers the same invalidation. Polling runs every 5s while any
operation is non-idle or after an error, never while idle, and remains paused in
hidden tabs.

Exact Task 05 Go command passed; exact Task 05 Vitest command passed (13 files,
93 tests); typecheck, oxlint, `gofmt -l`, and `git diff --check` passed. The
coordinator updated the maintenance design document. No commit or publication
performed.

Step 2 final-tree verification: exact Task 05 Go command passed; exact Task 05
Vitest command passed (13 files, 93 tests).

Known pre-existing failure on merge base `1e9e5bc4f2` (out of scope):
`apps/web/e2e/tests/system/mobile-database-maintenance-progress.spec.ts:59`
fails at `expectTouchTarget` for the Cancel button
(`helpers/tool-payload-retention.ts:264`, line 109). The same test failed
identically in the merge-base worktree run (4 passed, 1 failed); branch Step 1
mobile run was 58 passed, 3 failed including this test and the two
session-refresh 304 tests. This plan made no change to it.

```json
[
 {
  "id": "registry-event",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "f3f30a5a5c9d5640ae465055a9c7aa4f13f85576d237f6fe4d9199a1754edc4c",
  "command": "(cd apps/backend && go test -trimpath -run 'Registry|Maintenance|SystemNotification' ./internal/system/maintenance ./internal/system ./internal/gateway/websocket)",
  "observed": "Exact Go command passed for internal/system/maintenance, internal/system, and internal/gateway/websocket: registry tests cover one start/finish callback outside the mutex and repeated or nil calls remaining silent; system event tests pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go.log": "45279ecb137d233aaafca0847d8a823e57272ea1953d12c80fb08e002ce1cbd2"
  },
  "verdict": "pass"
 },
 {
  "id": "short-run",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "f3f30a5a5c9d5640ae465055a9c7aa4f13f85576d237f6fe4d9199a1754edc4c",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-maintenance-progress.test.ts components/app-status-bar/)",
  "observed": "Vitest passed (13 files, 93 tests): fake-timer maintenance tests cover zero idle requests, an event-triggered notice before 35 seconds, and no reads after idle.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest.log": "996de675bf92ab0d527adfb3c96b8bc11e6794fa42aade88de5d3967116e9d42"
  },
  "verdict": "pass"
 },
 {
  "id": "registry-event",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "45294cb697b6743a0569fd7f4283127a638195bc83456b2a828150bfbb924397",
  "command": "(cd apps/backend && go test -trimpath -run 'Registry|Maintenance|SystemNotification' ./internal/system/maintenance ./internal/system ./internal/gateway/websocket)",
  "observed": "Exact Go command passed for internal/system/maintenance, internal/system, and internal/gateway/websocket: registry tests cover one start/finish callback outside the mutex and repeated or nil calls remaining silent; system event tests pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go-r2.log": "2d3e814b6959ba6e1dcb481d0b464997ed17cd082b1011d363278f2c1f725ed9"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "short-run",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "45294cb697b6743a0569fd7f4283127a638195bc83456b2a828150bfbb924397",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-maintenance-progress.test.ts components/app-status-bar/)",
  "observed": "Vitest passed (13 files, 93 tests): fake-timer maintenance tests cover zero idle requests, an event-triggered notice before 35 seconds, and no reads after idle.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest-r2.log": "73ece949ad3191fae7e5b47d73540f39dac348cc5ac0e64325dedb64df5a89e4"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "registry-event",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "217b5a6dd1113d4890ef883fdec06cff76417c2bafd3ea110d1ba0277dc962ed",
  "command": "(cd apps/backend && go test -trimpath -run 'Registry|Maintenance|SystemNotification' ./internal/system/maintenance ./internal/system ./internal/gateway/websocket)",
  "observed": "Maintenance, system and gateway packages passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go-r3.log": "ed9061e7e5303324cf1db6c97a667c9ee5d987c750b1934f0ad6b75cee3eaefe"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "short-run",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "217b5a6dd1113d4890ef883fdec06cff76417c2bafd3ea110d1ba0277dc962ed",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-maintenance-progress.test.ts components/app-status-bar/)",
  "observed": "13 files and 93 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest-r3.log": "5897f804faad5a1ec1b0ea1cab856134dd9b10325ba077250a5f8dc089068e9d"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "registry-event",
  "attempt": 4,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "ae44e6f121a12f1aa438fe1f35d033a0a0eeb9d0e301c6076be126988579d251",
  "command": "(cd apps/backend && go test -trimpath -run 'Registry|Maintenance|SystemNotification' ./internal/system/maintenance ./internal/system ./internal/gateway/websocket)",
  "observed": "Maintenance, system and gateway packages passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-go-fx.log": "e0ee0ce29a2b0cdea9365019ee8d44be8cc628b83842feac66a3e50736957eb1"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 },
 {
  "id": "short-run",
  "attempt": 4,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "ae44e6f121a12f1aa438fe1f35d033a0a0eeb9d0e301c6076be126988579d251",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-maintenance-progress.test.ts components/app-status-bar/)",
  "observed": "13 files and 93 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task05-vitest-fx.log": "185f0fc4809aca3bfa3f195946ee2d856822d22c723140c364381206de2c8e3c"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 }
]
```
