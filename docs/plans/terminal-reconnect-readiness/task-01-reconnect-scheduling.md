---
id: "01-reconnect-scheduling"
specification_version: 1
title: "Bounded and visible reconnect scheduling"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TERMINAL-TARGET-004
acceptance_criteria:
  - AC-TASKS-TERMINAL-TARGET-004.1
  - AC-TASKS-TERMINAL-TARGET-004.4
  - AC-TASKS-TERMINAL-TARGET-004.5
  - AC-TASKS-TERMINAL-TARGET-004.7
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
---

# Task 01: Bounded and visible reconnect scheduling

## Summary

Implement the design's scheduling table in `startReconnectLoop`. Waiting
terminals retry at most every 2 seconds, pause in hidden pages, and connect
immediately on return.

## In scope

- The 2 s cap, hidden pause, visibility and focus wake, and listener cleanup.
- A `wake` handle that Task 02 can call.

## Out of scope

- Gateway changes, new copy, the waiting label, and the readiness event.

## Acceptance

- Every row of the scheduling table has a passing fake-timer case.
- Permanent close reasons and buffer reset before replay keep their current tests.

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/ws-reconnect.ts","apps/web/components/task/use-passthrough-terminal.ts","apps/web/components/task/use-passthrough-terminal.test.ts"],"scenarios":[{"id":"bounded-delay","ac":["AC-TASKS-TERMINAL-TARGET-004.1"],"owner":"01-reconnect-scheduling","setup":"visible page and a socket that always closes","action":"advance fake time through ten attempts","expected":"no gap exceeds 2 seconds","check":"vitest use-passthrough-terminal.test.ts","surfaces":[]},{"id":"hidden-pause","ac":["AC-TASKS-TERMINAL-TARGET-004.4"],"owner":"01-reconnect-scheduling","setup":"waiting terminal, once hidden from mount and once hidden with a timer pending","action":"advance fake time by one hour","expected":"one attempt when hidden from mount, no further attempt otherwise, and an open socket stays open","check":"vitest use-passthrough-terminal.test.ts","surfaces":[]},{"id":"immediate-wake","ac":["AC-TASKS-TERMINAL-TARGET-004.5"],"owner":"01-reconnect-scheduling","setup":"waiting terminal in a hidden page","action":"dispatch visibilitychange and focus together","expected":"exactly one immediate attempt, and none while one is in progress","check":"vitest use-passthrough-terminal.test.ts","surfaces":[]},{"id":"stopped-target","ac":["AC-TASKS-TERMINAL-TARGET-004.7"],"owner":"01-reconnect-scheduling","setup":"waiting terminal that is stopped","action":"dispatch wake events and advance time","expected":"no further attempts and no remaining listeners","check":"vitest use-passthrough-terminal.test.ts","surfaces":[]}]}
```

## Verification

Write the four cases first and record their failures. The likely serious failure
is a duplicate connection when visibility and focus fire together. The
`immediate-wake` case exposes it.

```bash
corepack pnpm --dir apps install --frozen-lockfile
corepack pnpm --dir apps/web exec vitest run components/task/use-passthrough-terminal.test.ts
corepack pnpm --dir apps/web exec oxlint -c oxlint.config.mjs --deny-warnings components/task/ws-reconnect.ts components/task/use-passthrough-terminal.ts components/task/use-passthrough-terminal.test.ts
corepack pnpm --dir apps/web run typecheck
```

## Files likely touched

- `apps/web/components/task/ws-reconnect.ts`
- `apps/web/components/task/use-passthrough-terminal.ts`
- `apps/web/components/task/use-passthrough-terminal.test.ts`

## Dependencies

None.

## Risks

- The loop also serves agent terminals. Their permanent-close handling must not change.

## Parallelism

`sequential`

## Inputs

- Design section "Reconnect scheduling".
- `apps/web/lib/state/task-navigation-recovery-clock.ts` for the listener pattern.

## Results

```json
[{"id": "bounded-delay", "attempt": 1, "revision": "ab12ac02827053bd1b6f15a5f93e170ef1765f32", "digest": "affdb909077bfb536b07169c9d3bb72b427cd334ba740dfe1e6da62a768fb018", "observed": "Every gap over ten attempts stayed at or below 2 seconds. The previous code failed this case at 2400 ms.", "evidence": ["/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt"], "verdict": "pass", "sha256": {"/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt": "f31c7f5ddbcadb56e79ec731d5655033630d9187f48ec1e21cf5e22c510ba52d"}}, {"id": "hidden-pause", "attempt": 1, "revision": "ab12ac02827053bd1b6f15a5f93e170ef1765f32", "digest": "affdb909077bfb536b07169c9d3bb72b427cd334ba740dfe1e6da62a768fb018", "observed": "One attempt when hidden from mount, none during the next hour, and an open socket stayed open.", "evidence": ["/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt"], "verdict": "pass", "sha256": {"/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt": "f31c7f5ddbcadb56e79ec731d5655033630d9187f48ec1e21cf5e22c510ba52d"}}, {"id": "immediate-wake", "attempt": 1, "revision": "ab12ac02827053bd1b6f15a5f93e170ef1765f32", "digest": "affdb909077bfb536b07169c9d3bb72b427cd334ba740dfe1e6da62a768fb018", "observed": "Visibility and focus together started exactly one attempt, and none while one was in progress.", "evidence": ["/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt"], "verdict": "pass", "sha256": {"/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt": "f31c7f5ddbcadb56e79ec731d5655033630d9187f48ec1e21cf5e22c510ba52d"}}, {"id": "stopped-target", "attempt": 1, "revision": "ab12ac02827053bd1b6f15a5f93e170ef1765f32", "digest": "affdb909077bfb536b07169c9d3bb72b427cd334ba740dfe1e6da62a768fb018", "observed": "After stop there were no further attempts and no remaining listeners.", "evidence": ["/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt"], "verdict": "pass", "sha256": {"/home/ubuntu/.cache/kdev-control/runs/terminal-reconnect-readiness/vitest.txt": "f31c7f5ddbcadb56e79ec731d5655033630d9187f48ec1e21cf5e22c510ba52d"}}]
```
