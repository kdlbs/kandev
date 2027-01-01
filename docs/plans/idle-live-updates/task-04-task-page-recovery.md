---
id: "04-task-page-recovery"
specification_version: 1
title: "Lighter task page recovery"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-005
acceptance_criteria:
  - AC-PLATFORM-IDLE-LIVE-UPDATES-005.1
  - AC-PLATFORM-IDLE-LIVE-UPDATES-005.2
  - AC-PLATFORM-IDLE-LIVE-UPDATES-005.3
  - AC-PLATFORM-IDLE-LIVE-UPDATES-005.4
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
---

# Task 04: Lighter task page recovery

## Summary

Reduce three recovery loops on the task page and keep each recovery path. Record when the transcript read repairs something.

## In scope

- Change the transcript read interval to 30 seconds and log repairs.
- Change the environment background interval to 30 seconds, pause it while hidden, and read on return.
- Let the chat composer request the 3-second cadence only while its environment is starting or unavailable.
- Double the session state delay from 750 ms inside the current 30-second window.

## Out of scope

- Removing the transcript read.
- Active environment cadence, ETag handling, and turn-end refresh.

## Acceptance

- Request counts match the criteria for visible, hidden, and returning documents.
- A message or state change missed by the socket still appears through recovery.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/specs/ui/requirements/hidden-running-backfill.md",
  "docs/specs/ui/system-design/session-refresh-efficiency.md",
  "apps/web/hooks/domains/session/use-session-messages.ts",
  "apps/web/hooks/domains/session/use-session-messages.live-refresh.test.tsx",
  "apps/web/hooks/domains/session/environment-live-resource.ts",
  "apps/web/hooks/domains/session/environment-live-resource.test.ts",
  "apps/web/hooks/domains/session/session-state-reconciler.ts",
  "apps/web/hooks/domains/session/session-state-reconciler.test.ts",
  "apps/web/e2e/tests/chat/hidden-running-backfill.spec.ts",
  "apps/web/hooks/domains/session/use-executor-environment-availability.ts",
  "apps/web/hooks/domains/session/use-executor-environment-availability.test.ts",
  "apps/web/hooks/domains/session/use-session-message-fetch.ts",
  "apps/web/hooks/domains/session/use-session-messages.test.ts",
  "apps/backend/internal/task/handlers/task_http_handlers.go",
  "apps/backend/internal/task/handlers/task_session_etag_test.go",
  "apps/backend/internal/task/dto/runtime_storage.go"
 ],
 "scenarios": [
  {
   "id": "transcript-cadence",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-005.1",
    "AC-PLATFORM-IDLE-LIVE-UPDATES-005.2"
   ],
   "owner": "04-task-page-recovery",
   "setup": "show a running session and withhold one message update",
   "action": "advance 30 seconds, hide for 60 seconds, then return",
   "expected": "the update is repaired and logged without content, with no hidden reads and one read on return",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "environment-cadence",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-005.3"
   ],
   "owner": "04-task-page-recovery",
   "setup": "mount one composer and one closed status popover with a running environment",
   "action": "advance 30 seconds, make the environment unavailable and then running, hide the document, then return",
   "expected": "one shared read per 30 seconds, 3-second reads only while unavailable, no hidden reads, then one immediate read",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "state-backoff",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-005.4"
   ],
   "owner": "04-task-page-recovery",
   "setup": "subscribe to a busy session and withhold its completion event",
   "action": "advance 30 seconds, with completion available from the third read",
   "expected": "completion appears on that read, and a session that stays busy gets six reads",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "running-refresh-browser",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-005.1"
   ],
   "owner": "04-task-page-recovery",
   "setup": "open a task in a 90-second quiet turn",
   "action": "count message reads while visible, hidden, and visible again",
   "expected": "reads continue at the new interval, stop while hidden, and resume on return",
   "check": "managed Playwright, chromium",
   "surfaces": [
    "desktop"
   ]
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/hidden-running-backfill.spec.ts
```

## Files likely touched

- `apps/web/hooks/domains/session/use-session-messages.ts`
- `apps/web/hooks/domains/session/use-session-messages.live-refresh.test.tsx`
- `apps/web/hooks/domains/session/environment-live-resource.ts`
- `apps/web/hooks/domains/session/environment-live-resource.test.ts`
- `apps/web/hooks/domains/session/session-state-reconciler.ts`
- `apps/web/hooks/domains/session/session-state-reconciler.test.ts`
- `apps/web/e2e/tests/chat/hidden-running-backfill.spec.ts`
- `apps/web/hooks/domains/session/use-executor-environment-availability.ts`
- `apps/web/hooks/domains/session/use-executor-environment-availability.test.ts`

## Dependencies

None.

## Risks

- Other E2E specs can rely on the 5-second read to hide a delivery bug. If one becomes flaky, fix the delivery path and do not shorten the interval.
- The composer can learn about an externally stopped environment up to 30 seconds late. Sending a prompt then must still show the existing error.

## Parallelism

`parallel-safe`

## Inputs

- [System design](../../specs/platform/system-design/idle-live-updates.md): Task page.
- [Replaceable traffic ADR](../../decisions/2026-08-02-isolate-replaceable-session-stream-traffic.md).

## Results

Implemented in the working tree. Running backfill keeps the 1.2s first read,
skips hidden documents, and now polls every 30s. Backfill reads compute
added/replaced counts against the cache at response arrival and emit one
content-free `createDebugLogger` diagnostic only when repairs occurred.
Environment live resource uses a 30s background interval, skips hidden ticks,
reads each mounted entry once on visibility return, removes the visibility
listener with the last consumer, and keeps the active 3s interval.
`useExecutorEnvironmentAvailability` requests the active interval only while
starting or unavailable. Session reconciliation doubles delays from 750ms with
six reads in the 30s window and resets backoff on loop restart. The hidden
backfill E2E uses a 120s quiet turn, 35s hidden window, and fresh managed build.

Exact Task 04 Vitest command passed (7 files, 91 tests); exact managed Playwright
command passed (1 test, 1.4m after building the current bundle); typecheck,
oxlint, `gofmt -l`, and `git diff --check` passed. Existing timing tests were
updated for the new 30s/backoff cadence; recovery paths remain unchanged.

Coordinator review correction: the slower state backoff exposed that a running
session almost never got a `304`, because its ETag included the age of the last
storage sample. The ETag now omits those times while no storage advisory is shown.
`TestHTTPGetTaskSessionStorageReceiptAndValidator` covers both cases. No commit or
publication performed.

Step 2 final-tree verification: exact Task 04 Vitest command passed (7 files,
91 tests); exact managed Playwright hidden-running-backfill command passed
(1 test, 1.1m, fresh build); `(cd apps/backend && go test ./internal/task/handlers ./internal/task/dto)`
passed (`handlers` 80.5s, `dto` 0.03s); chromium
`tests/session/session-refresh-efficiency.spec.ts` passed (3 tests, 23.2s,
fresh build); mobile-chrome
`tests/session/mobile-session-refresh-efficiency.spec.ts` passed (3 tests,
22.4s, fresh build). Broad web unit suites, typecheck, oxlint, source format
check, and `pnpm run i18n:check` passed.

```json
[
 {
  "id": "transcript-cadence",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "8252601fce14d8ed1f087ee29efe9aa191bdd28d6c7bd7aac7e08905bd391625",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "Vitest passed (7 files, 91 tests): fake-timer tests cover the 30-second transcript recovery cadence, hidden-tab skips, return read, and content-free repair diagnostic.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest.log": "88a1e897558d25871a52a39185947e16ed1c71680baa3761d9d9a9ee9aeab4c7"
  },
  "verdict": "pass"
 },
 {
  "id": "environment-cadence",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "8252601fce14d8ed1f087ee29efe9aa191bdd28d6c7bd7aac7e08905bd391625",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "Vitest passed (7 files, 91 tests): shared environment reads run every 30 seconds in the background and every 3 seconds only while starting or unavailable, with no hidden reads and an immediate return read.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest.log": "88a1e897558d25871a52a39185947e16ed1c71680baa3761d9d9a9ee9aeab4c7"
  },
  "verdict": "pass"
 },
 {
  "id": "state-backoff",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "8252601fce14d8ed1f087ee29efe9aa191bdd28d6c7bd7aac7e08905bd391625",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "Vitest passed (7 files, 91 tests): reconciliation backs off from 750ms with six reads in the 30-second window, resets on loop restart, and recovers a withheld completion on the scheduled read.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest.log": "88a1e897558d25871a52a39185947e16ed1c71680baa3761d9d9a9ee9aeab4c7"
  },
  "verdict": "pass"
 },
 {
  "id": "running-refresh-browser",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "8252601fce14d8ed1f087ee29efe9aa191bdd28d6c7bd7aac7e08905bd391625",
  "command": "pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/hidden-running-backfill.spec.ts ; (cd apps/backend && go test ./internal/task/handlers ./internal/task/dto) ; pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/session-refresh-efficiency.spec.ts ; pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-session-refresh-efficiency.spec.ts",
  "observed": "Exact hidden-running-backfill managed chromium run passed (1 test, 1.1m, fresh build). Additional checks passed: task handlers+dto Go tests; chromium session-refresh efficiency (3 tests, 23.2s, fresh build); mobile-chrome session-refresh efficiency (3 tests, 22.4s, fresh build). Coordinator reviewed a separate desktop capture taken on the same tree.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-chromium.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-mobile.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-go-task.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill.log": "d31d593d4ac36a0146023774203a356b0a880b4de4dc53cb2bb5d7cd1781106c",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-chromium.log": "89d9d0aa5335b31f5c2f342f188f45510b8db81d9c4de07f7635e217acd52c6c",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-mobile.log": "a1e61f94ec2d240ea5848a0ad7e8fcef8ecd493497cc43d7972f7844711990f3",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-go-task.log": "017d9cfc8f45c4d74fac76783df87c75a6f365fe35962f160d4bbd480368d383",
   "~/.cache/kdev-control/runs/idle-live-updates/review-running-desktop.png": "6c20b6848b0a3b875aa1fa28393920abd32dbc70867d4cf88b970216beebc22b"
  },
  "verdict": "pass",
  "review": {
   "desktop": {
    "capture": "~/.cache/kdev-control/runs/idle-live-updates/review-running-desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "A quiet running turn needs no user action; the composer still accepts queued instructions and offers stop.",
    "visual_verdict": "pass",
    "visual": "32 seconds into the turn the chat shows one working row with its timer, no refresh indicator, no duplicate rows and no clipping."
   }
  }
 },
 {
  "id": "transcript-cadence",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "2887ac174554e618745be4d1c9ae953c2683fdc93c9b53cf3a218839d263113a",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "Vitest passed (7 files, 91 tests): fake-timer tests cover the 30-second transcript recovery cadence, hidden-tab skips, return read, and content-free repair diagnostic.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r2.log": "648b1fe206d5763f36798a391c7de6c7e02b4e45bef8df69cfc7e6b685576871"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "environment-cadence",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "2887ac174554e618745be4d1c9ae953c2683fdc93c9b53cf3a218839d263113a",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "Vitest passed (7 files, 91 tests): shared environment reads run every 30 seconds in the background and every 3 seconds only while starting or unavailable, with no hidden reads and an immediate return read.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r2.log": "648b1fe206d5763f36798a391c7de6c7e02b4e45bef8df69cfc7e6b685576871"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "state-backoff",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "2887ac174554e618745be4d1c9ae953c2683fdc93c9b53cf3a218839d263113a",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "Vitest passed (7 files, 91 tests): reconciliation backs off from 750ms with six reads in the 30-second window, resets on loop restart, and recovers a withheld completion on the scheduled read.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r2.log": "648b1fe206d5763f36798a391c7de6c7e02b4e45bef8df69cfc7e6b685576871"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "running-refresh-browser",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "2887ac174554e618745be4d1c9ae953c2683fdc93c9b53cf3a218839d263113a",
  "command": "pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/hidden-running-backfill.spec.ts ; (cd apps/backend && go test ./internal/task/handlers ./internal/task/dto) ; pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project chromium tests/session/session-refresh-efficiency.spec.ts ; pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project mobile-chrome tests/session/mobile-session-refresh-efficiency.spec.ts",
  "observed": "Hidden-running-backfill chromium passed (1 test, 1.1m, fresh build). On that same build, session-refresh efficiency passed on chromium (3 tests, 22.9s) and mobile-chrome (3 tests, 19.8s). Task handlers and dto Go tests passed (cached for unchanged inputs). Coordinator reviewed a separate desktop capture taken on the same code.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill-r2.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-chromium-r2.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-mobile-r2.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-go-task-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill-r2.log": "6f3d59839d4d2115f5533a76cddd3beed3282003629b4cc00a206db927491dbe",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-chromium-r2.log": "83de97f1a0949d22a5e06fb20e99a6a52062db7e60e8b6ca2c36552185dfcda1",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-mobile-r2.log": "a66593934ea8a70c58dea29d006f58e71b618237ffbe9213216f5223b1dde202",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-go-task-r2.log": "1dbd7ee20ab1f2f8897801ea4b6ad1f0392fdef64c1cabb7cb30f9d6609f28bb",
   "~/.cache/kdev-control/runs/idle-live-updates/review-running-desktop.png": "6c20b6848b0a3b875aa1fa28393920abd32dbc70867d4cf88b970216beebc22b"
  },
  "verdict": "pass",
  "review": {
   "desktop": {
    "capture": "~/.cache/kdev-control/runs/idle-live-updates/review-running-desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "A quiet running turn needs no user action; the composer still accepts queued instructions and offers stop.",
    "visual_verdict": "pass",
    "visual": "32 seconds into the turn the chat shows one working row with its timer, no refresh indicator, no duplicate rows and no clipping."
   }
  },
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "transcript-cadence",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "6f8ad960e7a769284cc9be4148ba2bca66d041fccf5dc6bda92596b6d3eb0dde",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "7 files and 92 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r3.log": "6776cfe2708ffc4917d913159d502e49981fe3abf01cf7269e040c39e431e3f3"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "environment-cadence",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "6f8ad960e7a769284cc9be4148ba2bca66d041fccf5dc6bda92596b6d3eb0dde",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "7 files and 92 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r3.log": "6776cfe2708ffc4917d913159d502e49981fe3abf01cf7269e040c39e431e3f3"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "state-backoff",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "6f8ad960e7a769284cc9be4148ba2bca66d041fccf5dc6bda92596b6d3eb0dde",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/session/use-session-messages.live-refresh.test.tsx hooks/domains/session/use-session-messages.test.ts hooks/domains/session/environment-live-resource.test.ts hooks/domains/session/use-task-environment.test.tsx hooks/domains/session/use-executor-environment-availability.test.ts hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session.test.ts)",
  "observed": "7 files and 92 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-vitest-r3.log": "6776cfe2708ffc4917d913159d502e49981fe3abf01cf7269e040c39e431e3f3"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "running-refresh-browser",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "6f8ad960e7a769284cc9be4148ba2bca66d041fccf5dc6bda92596b6d3eb0dde",
  "command": "pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project chromium tests/chat/hidden-running-backfill.spec.ts ; (cd apps/backend && go test -trimpath ./internal/task/handlers ./internal/task/dto) ; pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project chromium tests/session/session-refresh-efficiency.spec.ts ; pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project mobile-chrome tests/session/mobile-session-refresh-efficiency.spec.ts",
  "observed": "Hidden running backfill 1 passed, session refresh 3 desktop and 3 phone passed, Go packages passed. In a separate browser check, a dropped chat change was repaired by one read after 2.3 to 5.9 seconds.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill-r3.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-go-task-r3.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-chromium-r3.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-mobile-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task04-hidden-running-backfill-r3.log": "2b624ec62114f3864c04f79e31c01016f9086265f3676a1de06cf7379a75d887",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-go-task-r3.log": "1dbd7ee20ab1f2f8897801ea4b6ad1f0392fdef64c1cabb7cb30f9d6609f28bb",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-chromium-r3.log": "7c056b6f84439abdad3262e0a215d50f204c9d1defc091d3f88b07e0a6852763",
   "~/.cache/kdev-control/runs/idle-live-updates/task04-session-refresh-mobile-r3.log": "4b292c9642b7a90b26cce6c234f60afdcb1771d2121c665d43349ec9a8e07db1",
   "~/.cache/kdev-control/runs/idle-live-updates/review-running-desktop-r3.png": "77e0873898f9005c9837d75167ff103c4158b379c8aa007d297bb4638acbfe45"
  },
  "verdict": "pass",
  "review": {
   "desktop": {
    "capture": "~/.cache/kdev-control/runs/idle-live-updates/review-running-desktop-r3.png",
    "simplicity_verdict": "pass",
    "simplicity": "The running chat needs no new control or message.",
    "visual_verdict": "pass",
    "visual": "The transcript, working timer and composer stay aligned with nothing clipped."
   }
  },
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 }
]
```
