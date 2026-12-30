---
id: "11-history-cache"
specification_version: 1
title: "Collect in the background and cache history"
status: done
wave: 2
depends_on: ["09-host-trend"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-001
  - REQ-PLATFORM-RESOURCES-002
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-001.3
  - AC-PLATFORM-RESOURCES-001.4
  - AC-PLATFORM-RESOURCES-001.6
  - AC-PLATFORM-RESOURCES-002.1
  - AC-PLATFORM-RESOURCES-002.2
  - AC-PLATFORM-RESOURCES-002.3
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 11: Collect in the background and cache history

## Summary

Collect the host and running sessions at the configured frequency, raise it for what is viewed, and keep 15 minutes in backend memory to seed the browser.

## In scope

Collection scheduler with background and fast rates, running-session enumeration, bounded in-memory LRU recorder, age eviction, session deletion, the collect_all_sessions user preference with its switch in all locales, history in subscribe replies, browser seeding.

## Out of scope

Database or file storage, restart survival, longer retention, storing commands.

## Acceptance

- A reload or a new browser shows the earlier line, with a gap where nothing was sampled.
- Under 400 KiB of samples and no database or file writes.
- With no browser connected, running sessions are read once per configured interval; demand raises only the viewed sources and ends with the view.
- With every user off and no task focused, only the host is read; changes apply without restart.
- Measured CPU cost of a pass with 1, 10 and 50 sessions is recorded.
- An unauthorized viewer receives no history.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/metrics/history_recorder.go",
    "apps/backend/internal/system/metrics/scheduler.go",
    "apps/backend/internal/backendapp/resource_reader.go",
    "apps/backend/internal/system/metrics/service.go",
    "apps/backend/internal/system/metrics/resource_stream.go",
    "apps/backend/internal/gateway/websocket/resources.go",
    "apps/web/lib/system-metric-history.ts",
    "apps/web/lib/ws/handlers/system-events.ts",
    "apps/web/components/settings/system-metrics-settings-card.tsx",
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/service/service.go"
  ],
  "scenarios": [
    {
      "id": "reload",
      "ac": [
        "AC-PLATFORM-RESOURCES-002.2",
        "AC-PLATFORM-RESOURCES-002.3"
      ],
      "setup": "Host and one viewed session with fake clock",
      "action": "Sample, disconnect, reconnect and subscribe from a new client",
      "expected": "History returns with gaps, without commands",
      "check": "history_recorder_test.go",
      "surfaces": [
        "desktop/status",
        "desktop/composer"
      ],
      "owner": "11-history-cache"
    },
    {
      "id": "bounds",
      "ac": [
        "AC-PLATFORM-RESOURCES-002.1",
        "AC-PLATFORM-RESOURCES-002.2"
      ],
      "setup": "120 sources over 30 minutes, then session delete and revoked access",
      "action": "Subscribe",
      "expected": "100 sources plus host, expired and deleted entries gone, no leak",
      "check": "history_recorder_test.go BenchmarkRecorder and resources_test.go history authorization",
      "surfaces": [],
      "owner": "11-history-cache"
    },
    {
      "id": "rates",
      "ac": [
        "AC-PLATFORM-RESOURCES-001.3",
        "AC-PLATFORM-RESOURCES-001.4"
      ],
      "setup": "Two running sessions, one stopped, fake clock, 5 s frequency",
      "action": "Run with no viewer, hover one session, open details, close and disconnect",
      "expected": "Running sessions read every 5 s without commands, the viewed one every 2 s, commands only while open, rates restored",
      "check": "scheduler_test.go rates with a reader spy and BenchmarkCollectionPass",
      "surfaces": [],
      "owner": "11-history-cache"
    },
    {
      "id": "switch",
      "ac": [
        "AC-PLATFORM-RESOURCES-001.6"
      ],
      "setup": "Two users with different session access, running sessions, fake clock, setting on",
      "action": "Turn it off, focus a task, leave it, then turn another user's setting on",
      "expected": "Off reads the host only until a task is focused, then that task's sessions; another user's setting keeps their accessible sessions collected; no frame or history crosses access",
      "check": "scheduler_test.go collection preference, user service_test.go default true and system-metrics-settings-card.test.tsx",
      "surfaces": [
        "desktop/settings",
        "phone/settings"
      ],
      "owner": "11-history-cache"
    }
  ]
}
```

## Verification

Constant collection costs CPU and, for remote executors, network requests with nobody watching. Use each setup and action above. Record actual observations and the exact command per scenario.

```bash
(cd apps/backend && go test ./internal/system/metrics ./internal/gateway/websocket)
(cd apps/web && pnpm exec vitest run lib/system-metric-history.test.ts)
```

## Files likely touched

- `apps/web/components/settings/system-metrics-settings-card.tsx`
- `apps/backend/internal/user/models/models.go`
- `apps/backend/internal/user/service/service.go`
- `apps/backend/internal/system/metrics/history_recorder.go`
- `apps/backend/internal/system/metrics/scheduler.go`
- `apps/backend/internal/backendapp/resource_reader.go`
- `apps/backend/internal/system/metrics/service.go`
- `apps/backend/internal/system/metrics/resource_stream.go`
- `apps/backend/internal/gateway/websocket/resources.go`
- `apps/web/lib/system-metric-history.ts`
- `apps/web/lib/ws/handlers/system-events.ts`

## Dependencies

09-host-trend

## Risks

Constant collection costs CPU and, for remote executors, network requests with nobody watching.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [history decision](../../decisions/2026-12-30-resource-history-cache.md).

## Results

2026-12-30: Added the in-memory 180-slot / 15 minute recorder for the host plus 100 LRU sources (100% in process, no database or file writes), session-deletion eviction and history replies on `system.metrics.subscribe` (host) and `system.resources.replace` (newly added authorized sessions). The session scheduler now keeps running sessions collected at the configured frequency with a background collection policy (per-user `collect_all_sessions`, default on, union of accessible sessions; focused-task base leases keep sessions for Off users), raises the rate to 2 s for hovered/focused/open sessions and machine readings, restores it on release, and wakes/refreshes without restart. Added the browser seeding path and `collectAllSessions` preference through API validation, boot/SSR/state, Appearance and localized controls. The background policy caches its union while the in-memory running execution list is unchanged, recomputes on user-settings invalidation or execution-set change, and safely refreshes at most once per 60 s; deleting a session evicts its history.

Verified:
- `go test -trimpath ./internal/system/metrics ./internal/user/... -count=1` passed, including new `history_recorder_test.go`, `scheduler_test.go` and policy/gateway history tests.
- `go test -trimpath ./internal/gateway/websocket ./internal/backendapp -run 'Resource|Metric' -count=1` passed.
- `pnpm exec vitest run` on the affected metrics/settings/SSR/WS/hook tests passed; `pnpm typecheck` and `pnpm i18n:check` passed from `apps/web`.
- Benchmark (Linux amd64, AMD Ryzen 7 9800X3D, `go test -bench 'BenchmarkCollectionPass|BenchmarkRecorder' -benchtime=200ms -benchmem`): 1 session 4,633 ns/op (23 allocs), 10 sessions 48,132 ns/op (191 allocs), 50 sessions 366,660 ns/op (920 allocs); 100-source recorder ring update 1,159,398 ns/op with 0 allocs/op. `SampleBytes` stays at or under 363,600 bytes for host + 100 sources (< 400 KiB).

2026-12-30 review update: ResourceStream now keeps the sampling interval in memory and Service updates it on SaveSettings; the host loop also uses cached settings instead of querying the store every tick. The collection policy caches running sessions and the per-user union with a 60 s safety refresh and explicit invalidation on user-settings events. Counting-fake test `TestResourceCollectionPolicyCachesQueriesBetweenChanges` (5 users, 10 sessions, denied access) records the initial 1 user list + 5 settings reads + 50 access checks; 59 subsequent one-second idle polls add 0 settings reads and 0 access checks, the 60 s safety refresh adds another 5 + 50, and invalidation or an execution-set change triggers one further recompute. Before this change the same 60 polls would perform 60 × 5 settings reads and 60 × 50 access checks (plus the user list each time).

Not yet verified: browser-level reload/reconnect history rendering and settings-toggle journeys await the integrated E2E build; per-user background union is covered by Go policy tests with a fake directory and authorizer, not a live multi-user browser session.
