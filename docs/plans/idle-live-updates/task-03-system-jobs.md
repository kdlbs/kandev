---
id: "03-system-jobs"
specification_version: 1
title: "Event-first system jobs"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-004
acceptance_criteria:
  - AC-PLATFORM-IDLE-LIVE-UPDATES-004.1
  - AC-PLATFORM-IDLE-LIVE-UPDATES-004.2
  - AC-PLATFORM-IDLE-LIVE-UPDATES-004.3
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
---

# Task 03: Event-first system jobs

## Summary

Let the existing `system.job.update` event drive job progress. Keep a slow read as a safety net and the current fast read only while disconnected.

## In scope

- Read once on tracking and on reconnect, then every five seconds when connected or 800 ms when not.
- Ignore a non-terminal update for a terminal job.

## Out of scope

- Backend job events and endpoints.
- Restore recovery and self-update polls.

## Acceptance

- A connected, quiet job sends at most one read every five seconds.
- A late running response cannot replace a succeeded, failed, or cancelled state.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/web/hooks/domains/system/use-system-jobs.ts",
  "apps/web/hooks/domains/system/use-system-jobs.test.ts",
  "apps/web/lib/state/slices/system/system-slice.ts",
  "apps/web/lib/state/slices/system/system-slice.test.ts",
  "apps/web/components/system-disk-usage-query-bridge.test.tsx"
 ],
 "scenarios": [
  {
   "id": "job-cadence",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-004.1",
    "AC-PLATFORM-IDLE-LIVE-UPDATES-004.2"
   ],
   "owner": "03-system-jobs",
   "setup": "track one running job",
   "action": "advance time while connected, disconnect, reconnect, then deliver a terminal event",
   "expected": "5-second reads, 800 ms reads, one reconnect read, then none",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "late-response",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-004.3"
   ],
   "owner": "03-system-jobs",
   "setup": "hold a running response",
   "action": "deliver a succeeded event, then release the response",
   "expected": "the job stays succeeded",
   "check": "Vitest store and hook test",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-system-jobs.test.ts hooks/domains/system/use-storage-maintenance.test.tsx hooks/domains/system/use-storage-maintenance-terminal-refresh.test.tsx lib/state/slices/system/system-slice.test.ts components/settings/system/)
```

## Files likely touched

- `apps/web/hooks/domains/system/use-system-jobs.ts`
- `apps/web/hooks/domains/system/use-system-jobs.test.ts`
- `apps/web/lib/state/slices/system/system-slice.ts`
- `apps/web/lib/state/slices/system/system-slice.test.ts`

## Dependencies

None.

## Risks

- Factory reset stops the backend, so the job result can depend on the disconnected cadence.

## Parallelism

`parallel-safe`

## Inputs

- [System design](../../specs/platform/system-design/idle-live-updates.md): System jobs.
- [System page design](../../specs/system-page/system-design/system-page-01.md): long-running jobs.

## Results

Implemented in the working tree. `upsertSystemJob` ignores non-terminal updates
for succeeded, failed, and cancelled jobs while allowing terminal replacements.
`useSystemJob` reads once on tracking start and each reconnect, then every 5s
while connected, every 800ms while disconnected, never overlaps reads, and stops
after terminal. Consumers checked: storage maintenance, restore dialog (proof
recovery remains on `useRestoreRecovery`), factory reset dialog, job progress
indicator, and database shrink all consume the store-backed hook.

Exact Task 03 Vitest command passed (53 files, 490 tests); typecheck, oxlint on
changed web files, and `git diff --check` passed. A high-load parallel run saw
two unrelated timing tests time out; both passed isolated (21 tests) and on the
clean exact rerun. The terminal guard
broke one existing disk usage test that moved a finished job back to running; it now
clears the job first. No commit or publication performed.

Step 2 final-tree verification: exact Task 03 install and Vitest command passed
(53 files, 490 tests).

```json
[
 {
  "id": "job-cadence",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "abf3411d6e459f544fd7dc86ea2e03152f316c8a1ceea1dfe616c4ae8ee97026",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-system-jobs.test.ts hooks/domains/system/use-storage-maintenance.test.tsx hooks/domains/system/use-storage-maintenance-terminal-refresh.test.tsx lib/state/slices/system/system-slice.test.ts components/settings/system/)",
  "observed": "Vitest passed (53 files, 490 tests): fake-timer tests cover one read on tracking and reconnect, 5-second connected cadence, 800ms disconnected cadence, and stop on terminal job.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest.log": "4a5605c97353072c8994255858d526aaa931906204566b917e62d8470ca5db45"
  },
  "verdict": "pass"
 },
 {
  "id": "late-response",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "abf3411d6e459f544fd7dc86ea2e03152f316c8a1ceea1dfe616c4ae8ee97026",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-system-jobs.test.ts hooks/domains/system/use-storage-maintenance.test.tsx hooks/domains/system/use-storage-maintenance-terminal-refresh.test.tsx lib/state/slices/system/system-slice.test.ts components/settings/system/)",
  "observed": "Vitest passed (53 files, 490 tests): store and hook tests cover ignoring non-terminal updates for terminal jobs while allowing terminal replacements.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest.log": "4a5605c97353072c8994255858d526aaa931906204566b917e62d8470ca5db45"
  },
  "verdict": "pass"
 },
 {
  "id": "job-cadence",
  "attempt": 2,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "253664c25c385f131cc4b8088a08d210e9c7aa683eafc9a7ddc8f804f8c96f44",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-system-jobs.test.ts hooks/domains/system/use-storage-maintenance.test.tsx hooks/domains/system/use-storage-maintenance-terminal-refresh.test.tsx lib/state/slices/system/system-slice.test.ts components/settings/system/)",
  "observed": "53 files and 490 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest-r2.log": "be81c20aa0dc08621d734492f44193bf2695c0d5b0cfefa6fd0e061dfaaae8d9"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "late-response",
  "attempt": 2,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "253664c25c385f131cc4b8088a08d210e9c7aa683eafc9a7ddc8f804f8c96f44",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/system/use-system-jobs.test.ts hooks/domains/system/use-storage-maintenance.test.tsx hooks/domains/system/use-storage-maintenance-terminal-refresh.test.tsx lib/state/slices/system/system-slice.test.ts components/settings/system/)",
  "observed": "53 files and 490 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task03-vitest-r2.log": "be81c20aa0dc08621d734492f44193bf2695c0d5b0cfefa6fd0e061dfaaae8d9"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 }
]
```
