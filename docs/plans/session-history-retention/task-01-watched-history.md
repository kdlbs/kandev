---
id: "01-watched-history"
specification_version: 1
title: "Retain history for watched sessions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-002
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-002.1
  - AC-PLATFORM-RESOURCES-002.2
  - AC-PLATFORM-RESOURCES-002.3
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 01: Retain history for watched sessions

## Summary

Keep browser history for each session in the current resource demand and drop it when the session leaves. The Task Manager then draws a trend for every running session, whatever their number.

## In scope

- Separate session storage without a count limit, one live execution per session.
- A release signal from the demand registry to the history.
- Unit and browser regressions.

## Out of scope

- Backend, wire protocol, sampling, layout and copy.

## Acceptance

- Seventeen watched sessions each keep a full five minute trend, with and without seeded history.
- History is freed when a session leaves the demand and restored by the next reply that adds it. A same-tick release and retake frees nothing.
- A new execution's first live reading drops the session's earlier history. Machine sources keep their limit of ten.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/system-metric-history.ts",
    "apps/web/lib/system-metric-history.test.ts",
    "apps/web/lib/ws/resource-demand.ts",
    "apps/web/lib/ws/resource-demand.test.ts",
    "apps/web/lib/ws/client.ts",
    "apps/web/lib/ws/client-history.test.ts",
    "apps/web/lib/ws/handlers/system-events.ts",
    "apps/web/lib/ws/handlers/system-events.test.ts",
    "apps/web/lib/types/session-resource-events.ts",
    "apps/web/e2e/tests/task/session-resources.spec.ts"
  ],
  "scenarios": [
    {
      "id": "retention",
      "ac": ["AC-PLATFORM-RESOURCES-002.1", "AC-PLATFORM-RESOURCES-002.3"],
      "owner": "01-watched-history",
      "setup": "Seventeen sessions, live only and with seeded history, plus eleven machine sources",
      "action": "Append readings in turn for five minutes, then report a new execution for one session",
      "expected": "Every session keeps its full trend, the old execution is dropped and machine sources stay at ten",
      "check": "Vitest system-metric-history.test.ts",
      "surfaces": []
    },
    {
      "id": "release",
      "ac": ["AC-PLATFORM-RESOURCES-002.1", "AC-PLATFORM-RESOURCES-002.2"],
      "owner": "01-watched-history",
      "setup": "Sessions with leases and history, connected and offline",
      "action": "Release a session, retake one in the same tick, then add the released one again with a history reply",
      "expected": "Only the released session is forgotten, once, and the reply restores its trend",
      "check": "Vitest resource-demand.test.ts, client-history.test.ts and system-events.test.ts",
      "surfaces": []
    },
    {
      "id": "many-sessions",
      "ac": ["AC-PLATFORM-RESOURCES-002.3"],
      "owner": "01-watched-history",
      "setup": "Twelve synthetic running sessions served through a routed WebSocket",
      "action": "Open the Task Manager Tasks tab, show idle tasks and send live readings in turn",
      "expected": "Every row's Last 5 min graph contains a drawn line",
      "check": "Managed Playwright, session-resources.spec.ts, desktop project",
      "surfaces": ["desktop"]
    }
  ]
}
```

## Verification

The highest-risk failure is dropping history on a transient release: expanding a row or searching retakes every lease, which would blank all graphs. The same-tick case in `release` exposes it. Observe the retention test failing before changing production code.

Desktop is the only browser surface: phone task cards have no row graph, and the retention code they share for Performance is viewport independent and covered by the unit tests.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/system-metric-history.test.ts lib/ws/resource-demand.test.ts lib/ws/client-history.test.ts lib/ws/handlers/system-events.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run tests/task/session-resources.spec.ts --grep "draws a trend for each of twelve running sessions")
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/lib/system-metric-history.ts`
- `apps/web/lib/system-metric-history.test.ts`
- `apps/web/lib/ws/resource-demand.ts`
- `apps/web/lib/ws/resource-demand.test.ts`
- `apps/web/lib/ws/client.ts`
- `apps/web/lib/ws/client-history.test.ts`
- `apps/web/lib/ws/handlers/system-events.ts`
- `apps/web/lib/ws/handlers/system-events.test.ts`
- `apps/web/lib/types/session-resource-events.ts`
- `apps/web/e2e/tests/task/session-resources.spec.ts`

## Dependencies

None.

## Risks

- Existing tests append session keys through the generic `append`. Move those cases to `appendSession` so they exercise the production path.

## Parallelism

`sequential`

## Inputs

- [History design](../../specs/platform/system-design/session-resources.md#history).
- `apps/web/lib/system-metric-history.ts`: `MetricsHistory`, `append`, `appendSession`, `readHistory`, `SOURCE_LIMIT`.
- `apps/web/lib/ws/resource-demand.ts`: `ResourceDemandRegistry.flush`, where demand changes are coalesced.
- `apps/web/lib/ws/client.ts`: `resources` and `dispatchLocalHistory`.
- `apps/web/lib/ws/handlers/system-events.ts`: `recordSessionResources` and the `system.resources.history` handler.
- `apps/web/components/system-metrics/task-manager-tasks.tsx`: `TaskSparkline`, the graph under test, with test ID `task-manager-sparkline-<session id>`.
- `apps/web/e2e/tests/task/session-resources.spec.ts`: the toolbar picker test, the `routeWebSocket` pattern to follow.
- `apps/backend/internal/gateway/websocket/resources.go`: `applyResourceDemand`, which returns history for added sessions. Read only.

## Results

```json
[
  {
    "id": "retention",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty task inputs)",
    "digest": "ffcc62a7fcb2c0a380f9faba529a52645ac4fd12ba4b2b862e571a01c3840377",
    "observed": "All 17 live session histories retained 61 points while 11 machine sources still evicted to ten. All 17 seeded session histories also retained 61 points; a new live execution dropped the earlier execution, and a late older seed left current readings intact.",
    "evidence": [
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/retention-red.txt",
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/retention-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/retention-red.txt": "158abd436b775ba75614bda17d285b1155c9165745b1092cbfc64d874a74fc60",
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/retention-green.txt": "a3e3b91b326f8a5220bcc4018cbf81f0f2bf8af39a0ce627bb34f0b7f7b6086a"
    },
    "verdict": "pass",
    "resolution": "The first pre-fix run failed all three new retention and execution assertions. Session history now has separate storage, and machine eviction remains isolated."
  },
  {
    "id": "release",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty task inputs)",
    "digest": "ffcc62a7fcb2c0a380f9faba529a52645ac4fd12ba4b2b862e571a01c3840377",
    "observed": "The registry reports each release once per flush, including offline releases, and emits none for same-tick reacquisition. The local client event forgets history, and a later history reply restores it.",
    "evidence": [
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/release-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/release-green.txt": "6e13d2b6fe7abcb6abadb29d72a15b65ecca39e780927b07c506cbf8020b60e2"
    },
    "verdict": "pass"
  },
  {
    "id": "many-sessions",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty task inputs)",
    "digest": "ffcc62a7fcb2c0a380f9faba529a52645ac4fd12ba4b2b862e571a01c3840377",
    "observed": "The routed desktop journey served twelve synthetic running sessions and each Task Manager row rendered one Last 5 min CPU path.",
    "evidence": [
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/many-sessions-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/many-sessions-green.txt": "ce9c457f97b568a6d1613dd0c6ac67ba82ef79ed9fffe4898e37f85c80897771",
      "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/session-resources-trends.png": "188ba1ba42bd45667b6ffebe10cb4ce989110769ec25def3db774bb1a8d966a2"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/worker/.kandev/tasks/why-on-this-machine_nahkhqsc/.kandev-artifacts/runs/session-history-retention-implement/session-resources-trends.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Last 5 min graph is available directly in each Tasks row without opening another view.",
        "visual_verdict": "pass",
        "visual": "The green CPU trend is clear and aligned in the Last 5 min column beside each session's metrics."
      }
    }
  }
]
```
