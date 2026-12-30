---
id: "11-history-cache"
specification_version: 1
title: "Collect in the background and cache history"
status: pending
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

Pending.
