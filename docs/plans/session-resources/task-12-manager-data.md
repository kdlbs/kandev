---
id: "12-manager-data"
specification_version: 1
title: "List running sessions for the manager"
status: done
wave: 2
depends_on: ["02-subscriptions"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-001
  - REQ-PLATFORM-RESOURCES-004
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-001.5
  - AC-PLATFORM-RESOURCES-004.2
  - AC-PLATFORM-RESOURCES-004.4
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 12: List running sessions for the manager

## Summary

The Tasks tab needs an authorized page of running sessions with task and executor names before it can subscribe to them.

## In scope

Authorized paged list of live sessions with task title, session name and executor label, at most 50 per page, acquiring no sampling leases.

## Out of scope

Sampling changes, dialog markup.

## Acceptance

- Only accessible running sessions are listed, and listing reads no process.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/gateway/websocket/resources.go",
    "apps/backend/internal/backendapp/resource_reader.go"
  ],
  "scenarios": [
    {
      "id": "list",
      "ac": [
        "AC-PLATFORM-RESOURCES-001.5",
        "AC-PLATFORM-RESOURCES-004.4"
      ],
      "setup": "Running, stopped and inaccessible sessions",
      "action": "Request pages",
      "expected": "Only accessible running sessions, stable paging, no reads",
      "check": "session list handler test with a reader spy",
      "surfaces": [],
      "owner": "12-manager-data"
    }
  ]
}
```

## Verification

A list that bypasses session authorization would leak task titles. Use each setup and action above. Record actual observations and the exact command per scenario.

```bash
(cd apps/backend && go test ./internal/gateway/websocket ./internal/backendapp -run Resource)
```

## Files likely touched

- `apps/backend/internal/gateway/websocket/resources.go`
- `apps/backend/internal/backendapp/resource_reader.go`

## Dependencies

02-subscriptions

## Risks

A list that bypasses session authorization would leak task titles.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [history decision](../../decisions/2026-12-30-resource-history-cache.md).

## Results

2026-12-30: Added the authorized `system.resources.list` WebSocket request returning stable cursor pages (default and maximum 50) of live running sessions with task title, session name, executor label/type and execution ID. The lister filters through the caller's `AuthorizeSessionAccess`, reads stored task/session projections only, and acquires no process reads or sampling leases. Oversized pages are rejected without calling the lister; a missing lister returns an unavailable error.

Verified:
- `go test -trimpath ./internal/gateway/websocket ./internal/backendapp -run 'Resource|Metric' -count=1` passed, including `TestResourceListReturnsAuthorizedPageWithoutSamplingLeases` and `TestResourceSessionListerPagesAccessibleRunningSessions`.

Not yet verified: no browser/client consumer exists until order 06 consumes this endpoint; HTTP/WebSocket end-to-end list paging through a real database is deferred to the integrated journey.
