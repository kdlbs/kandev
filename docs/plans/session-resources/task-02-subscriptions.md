---
id: "02-subscriptions"
specification_version: 1
title: "Share authorized live samples"
status: in_progress
wave: 2
depends_on: ["01-attribution"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-001
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-001.2
  - AC-PLATFORM-RESOURCES-001.3
  - AC-PLATFORM-RESOURCES-001.4
  - AC-PLATFORM-RESOURCES-001.5
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 02: Share authorized live samples

## Summary

Connect the authenticated collector to session-scoped subscriptions. Share reads while enforcing each viewer’s access independently.

## In scope

Wire authenticated summary and detail delivery to the collector. Limit active pages and read concurrency, coalesce updates, retain only baselines and honor host and remote settings. Own gateway dispatch, browser replace/release messages and accepted frame routing. Provide an authorized running-session page refresh independent of sampling. Authorize every ID in the handler, reject mixed batches before reads, recheck per frame via sendBytesAuthorized and sessionAuthorizer and extend pruneUnauthorizedSubscriptions. Keep scoped host, pressure and remote reads independent from the global fan-out and saved settings. Apply the design demand table, including hidden tabs, new run wakeups and crash expiry.

## Out of scope

Changing the existing environment event payload or starting executors.

## Acceptance

- Mixed batch denied before reads, no leaked frames after revocation, fresh authorized data resumes.
- One shared read, surviving client updates, at most four concurrent reads and zero calls after release.
- Host-only reads without focus when displayed, no reads when hidden without focus, only requested scopes otherwise, no launches or writes, other lease survives, last release stops calls and focused SSH reads persist with the machine switch off until passive Off, with fresh scoped leases for explicit access.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/metrics/service.go",
    "apps/backend/internal/system/metrics/handler.go",
    "apps/backend/internal/system/metrics/resource_stream.go",
    "apps/backend/internal/system/metrics/resource_stream_test.go",
    "apps/backend/internal/backendapp/metrics_provider.go",
    "apps/backend/internal/gateway/websocket/hub.go",
    "apps/backend/internal/task/handlers/process_metrics_handlers.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/internal/agent/runtime/agentctl/client_metrics.go",
    "apps/backend/internal/gateway/websocket/client.go",
    "apps/backend/internal/gateway/websocket/dispatch_scope.go",
    "apps/backend/internal/gateway/websocket/access.go",
    "apps/backend/internal/gateway/websocket/resource_stream_test.go",
    "apps/backend/internal/system/metrics/settings.go",
    "apps/backend/internal/system/metrics/collector.go",
    "apps/backend/internal/system/metrics/collector_linux.go",
    "apps/web/lib/ws/client.ts",
    "apps/web/lib/ws/client.test.ts",
    "apps/web/lib/ws/handlers/system-events.ts",
    "apps/web/lib/ws/handlers/system-events.test.ts",
    "apps/web/lib/ws/handlers/turns.ts",
    "apps/web/lib/ws/handlers/background-work.ts",
    "apps/web/hooks/use-resource-demand.ts",
    "apps/web/hooks/use-resource-demand.test.ts"
  ],
  "scenarios": [
    {
      "id": "isolation",
      "ac": ["AC-PLATFORM-RESOURCES-001.2"],
      "setup": "Two principals and a delayed SSH reply for a replaced execution",
      "action": "Send a mixed owned and foreign list, revoke after queueing, replace execution then reconnect, delete one session between authorized page read and subscription",
      "expected": "Mixed batch denied before reads, no leaked frames after revocation, fresh authorized data resumes, deletion and revocation return indistinguishable denials",
      "check": "gateway/websocket/resource_stream_test.go TestResourceStreamBatch and system/metrics/resource_stream_test.go TestResourceStreamIsolation with read and frame trace",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-subscriptions"
    },
    {
      "id": "leases",
      "ac": ["AC-PLATFORM-RESOURCES-001.3"],
      "setup": "Blocked fake helper and two clients",
      "action": "Cancel first then last, repeat with 50 visible sessions and a stalled peer",
      "expected": "One shared read, surviving client updates, at most four concurrent reads and zero calls after release",
      "check": "resource_stream_test.go TestResourceStreamLeases and BenchmarkResourceStream, compare single and dual viewer calls and allocations",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-subscriptions"
    },
    {
      "id": "demand",
      "ac": ["AC-PLATFORM-RESOURCES-001.4", "AC-PLATFORM-RESOURCES-001.5"],
      "setup": "Two viewers, global collection off, host hidden and one stopped executor",
      "action": "Start unfocused, toggle host visibility with global collection both off and on, focus local then SSH, open Tasks, Processes, local Performance, close, hide tab and drop socket then with collect_execution false toggle Session resources Off and explicitly open Tasks",
      "expected": "Host-only reads without focus when displayed, no reads when hidden without focus, only requested scopes otherwise, no launches or writes, other lease survives, last release stops calls and focused SSH reads persist with the machine switch off until passive Off, with fresh scoped leases for explicit access",
      "check": "TestResourceStreamDemand in resource_stream_test.go and use-resource-demand.test.ts demand transitions with fake timer, client.test.ts leases and system-events.test.ts stale frames",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-subscriptions"
    }
  ]
}
```

## Verification

A late authorized read can leak after reassignment. One slow remote must not starve other clients. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Nonvisual. Save assertions, counters and timing output where applicable.

```bash
(cd apps/backend && go test -trimpath -run '^TestResourceStream' ./internal/system/metrics ./internal/gateway/websocket)
(cd apps/backend && go test -trimpath -run '^$' -bench '^BenchmarkResourceStream' -benchmem ./internal/system/metrics)
(cd apps/web && pnpm exec vitest run lib/ws/client.test.ts lib/ws/handlers/system-events.test.ts hooks/use-resource-demand.test.ts)
```

## Files likely touched

- `apps/backend/internal/system/metrics/service.go`
- `apps/backend/internal/system/metrics/handler.go`
- `apps/backend/internal/system/metrics/resource_stream.go`
- `apps/backend/internal/system/metrics/resource_stream_test.go`
- `apps/backend/internal/backendapp/metrics_provider.go`
- `apps/backend/internal/gateway/websocket/hub.go`
- `apps/backend/internal/task/handlers/process_metrics_handlers.go`
- `apps/backend/pkg/websocket/actions.go`

## Dependencies

01-attribution

## Risks

A late authorized read can leak after reassignment. One slow remote must not starve other clients.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Results

2026-12-29: Leased sampling, per-session authorization on replace and on each frame, `system.resources.replace` and `system.resources.updated`, and the browser demand registry with resend after reconnect are in place. Lease, gateway and registry tests pass; the lease tests also pass with `-race`.

Open: memory pressure evidence and its 256 MiB trigger. The scenarios of this order have not been run end to end.
