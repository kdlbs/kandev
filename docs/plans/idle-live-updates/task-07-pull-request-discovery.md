---
id: "07-pull-request-discovery"
specification_version: 1
title: "Event-first pull request discovery"
status: done
wave: 3
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-006
acceptance_criteria:
  - AC-PLATFORM-IDLE-LIVE-UPDATES-006.1
  - AC-PLATFORM-IDLE-LIVE-UPDATES-006.2
  - AC-PLATFORM-IDLE-LIVE-UPDATES-006.3
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
---

# Task 07: Event-first pull request discovery

## Summary

Read a task's pull requests once when a chat opens. Retry only a failed read, and let the pushed event show a pull request that is found later.

## In scope

- End the retry schedule on every successful response.
- Keep the open, reconnect, failure retry, permanent, and manual refresh paths.

## Out of scope

- Server poll cadence, GitHub requests, response shape, and pull request presentation.

## Acceptance

- An open chat without a pull request sends one `github.task_pr.sync` request.
- A pull request found by the server appears without another request.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/specs/integrations/requirements/github-task-pr-sync-coordination.md",
  "docs/specs/integrations/system-design/github-task-pr-sync-coordination.md",
  "apps/web/hooks/domains/github/task-pr-sync-resource.ts",
  "apps/web/hooks/domains/github/task-pr-sync-resource.test.ts",
  "apps/web/hooks/domains/github/use-task-pr.ts",
  "apps/web/hooks/domains/github/use-task-pr.test.tsx",
  "apps/web/hooks/domains/github/use-task-pr-unlink.test.tsx",
  "apps/web/e2e/tests/pr/pr-detection.spec.ts"
 ],
 "scenarios": [
  {
   "id": "empty-once",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-006.1"
   ],
   "owner": "07-pull-request-discovery",
   "setup": "mount two consumers for a task without a pull request",
   "action": "return an empty list and advance 60 seconds, then drop and restore the connection",
   "expected": "one request before the drop and one after the reconnect",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "failure-retry",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-006.2"
   ],
   "owner": "07-pull-request-discovery",
   "setup": "mount one consumer",
   "action": "reject two requests, then return an empty list",
   "expected": "retries every five seconds until the success, then none",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "pushed-link",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-006.3"
   ],
   "owner": "07-pull-request-discovery",
   "setup": "open a task without a pull request in the browser",
   "action": "link a pull request through the mock server",
   "expected": "the pull request appears from the event and no further sync request is sent",
   "check": "managed Playwright, chromium",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/github/)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/pr/pr-detection.spec.ts tests/pr/pr-status-badge.spec.ts
```

## Files likely touched

- `docs/specs/integrations/requirements/github-task-pr-sync-coordination.md`
- `docs/specs/integrations/system-design/github-task-pr-sync-coordination.md`
- `apps/web/hooks/domains/github/task-pr-sync-resource.ts`
- `apps/web/hooks/domains/github/task-pr-sync-resource.test.ts`
- `apps/web/hooks/domains/github/use-task-pr.ts`
- `apps/web/hooks/domains/github/use-task-pr.test.tsx`
- `apps/web/hooks/domains/github/use-task-pr-unlink.test.tsx`

## Dependencies

None.

## Risks

- Pull request E2E specs can rely on a client retry to hide a missing event. Fix the event path and do not restore the retry.
- Unlinking must not start a read that restores the link.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/platform/system-design/idle-live-updates.md)

## Results

```json
[
 {
  "id": "empty-once",
  "attempt": 1,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "de083355441e0c2b3cf6302c842a22debb81bb231a880e46139ac4b10042093b",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/github/)",
  "observed": "38 files and 324 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task07-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task07-vitest.log": "2cc8330c33d6c3fd6288e2780bafc3cbdf21b5dfc3241cff7ec21b3ef383ad7f"
  },
  "verdict": "pass"
 },
 {
  "id": "failure-retry",
  "attempt": 1,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "de083355441e0c2b3cf6302c842a22debb81bb231a880e46139ac4b10042093b",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/github/)",
  "observed": "38 files and 324 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task07-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task07-vitest.log": "2cc8330c33d6c3fd6288e2780bafc3cbdf21b5dfc3241cff7ec21b3ef383ad7f"
  },
  "verdict": "pass"
 },
 {
  "id": "pushed-link",
  "attempt": 1,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "de083355441e0c2b3cf6302c842a22debb81bb231a880e46139ac4b10042093b",
  "command": "pnpm --dir apps/web e2e:run --no-build --host --shards 1 --project chromium tests/pr/pr-detection.spec.ts tests/pr/pr-status-badge.spec.ts",
  "observed": "16 passed. An earlier run had 3 failures in pr-status-badge while another session held test ports 18097 and 18100; its log is task07-e2e-attempt1-failed.log.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task07-e2e.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task07-e2e.log": "b789976d97bc37e8f22e51f65632b003a5d35d6803f95b1d288607f2adba8751"
  },
  "verdict": "pass"
 }
]
```
