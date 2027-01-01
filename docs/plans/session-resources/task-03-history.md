---
id: "03-history"
specification_version: 1
title: "Bound browser sample retention"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-002
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-002.1
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 03: Bound browser sample retention

## Summary

Retain only recent samples for active sources. Preserve gaps and cap memory independently of session lifetime.

## In scope

Implement typed rings, ingestion of accepted machine samples, identity and time validation, lifecycle eviction and a width-bounded chart reader. Export the same append path for session updates.

## Out of scope

Persistent storage and UI rendering.

## Acceptance

- At most 240480 bytes of sample arrays, correct gaps and peaks, no retained account data, sparse windows show a timestamped point or no samples.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/system-metric-history.ts",
    "apps/web/lib/system-metric-history.test.ts",
    "apps/web/lib/state/slices/system/system-slice.ts",
    "apps/web/lib/types/system.ts",
    "apps/web/lib/state/store.ts",
    "apps/web/lib/ws/use-websocket.tsx",
    "apps/web/lib/ws/handlers/system-events.ts",
    "apps/web/lib/ws/handlers/system-events.test.ts"
  ],
  "scenarios": [
    {
      "id": "retention",
      "ac": ["AC-PLATFORM-RESOURCES-002.1"],
      "setup": "Fake clock, many identities, same labels, two detail series",
      "action": "Feed 30 minutes at 1 Hz with replay, switch, disconnect and logout then set machine interval to 300s and select 60s",
      "expected": "At most 240480 bytes of sample arrays, correct gaps and peaks, no retained account data, sparse windows show a timestamped point or no samples",
      "check": "lib/system-metric-history.test.ts bounded history, assert byteLength and compare append allocations before and after wrap",
      "surfaces": [],
      "owner": "03-history"
    }
  ]
}
```

## Verification

Cache keys based on display labels can mix sessions. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Nonvisual. Save assertions, counters and timing output where applicable.

```bash
(cd apps/web && pnpm exec vitest run lib/system-metric-history.test.ts)
```

## Files likely touched

- `apps/web/lib/system-metric-history.ts`
- `apps/web/lib/system-metric-history.test.ts`
- `apps/web/lib/state/slices/system/system-slice.ts`
- `apps/web/lib/types/system.ts`

## Dependencies

None

## Risks

Cache keys based on display labels can mix sessions.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Resume

```json
{
  "progress": "Partial implementation and focused regressions are in the workspace.",
  "files": "apps/web/lib/state/store.ts, apps/web/lib/ws/use-websocket.tsx, apps/web/lib/ws/handlers/system-events.ts, apps/web/lib/ws/handlers/system-events.test.ts",
  "evidence": "Focused Go and Vitest command outcomes below.",
  "remaining": "Keep the focused history checks. Wire session and detail frames and source revocation to this cache once the resource subscription exists.",
  "next": "Keep the focused history checks. Wire session and detail frames and source revocation to this cache once the resource subscription exists."
}
```

## Results

2026-12-29: Session frames are appended to the browser history under a session and execution key, and history and frames are cleared on user change. History, system event and slice tests pass.

Open: no view reads the trends yet (orders 05 and 06).
