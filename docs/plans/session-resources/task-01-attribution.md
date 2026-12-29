---
id: "01-attribution"
specification_version: 1
title: "Measure a verified session tree"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-001
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-001.1
  - AC-PLATFORM-RESOURCES-001.3
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 01: Measure a verified session tree

## Summary

Measure one execution and its verified descendants. Separate command totals from work owned only by the session.

## In scope

Implement the authenticated agentctl read, platform counter adapters, verified group ownership and monotonic deltas. Compare a real local child tree with controlled counters. Record platform-specific inputs before verification. Reuse process/probe and register the read in api/server.go. Prove ownership before labeling, independent of wakeup holds. Reuse probe MCP classification on the shared table after ownership. Return accounting basis, workload-only bytes and safe opaque identities. Build one inventory per agentctl process per tick for all instances. Implement local and remote platform readers with null fallback.

## Out of scope

Browser, task ranking and arbitrary host process inspection.

## Acceptance

- Each owned child counted once, ambiguous children excluded, valid zero distinct from null and partial marked.
- Only proven trees count, labels fall back to basename and only a unique authorized live run can offer output.
- One inventory per tick and no duplicate counter reads per identity, target under 50 ms mean per 50-session fixture tick.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/agent_process_identity.go",
    "apps/backend/internal/agentctl/server/process/resource_usage.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_test.go",
    "apps/backend/internal/agentctl/server/api/metrics_handler.go",
    "apps/backend/internal/agentctl/server/api/metrics_handler_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_metrics.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/process/turn_process_group.go",
    "apps/backend/internal/agentctl/server/process/probe/probe.go",
    "apps/backend/internal/agentctl/server/process/probe/groups.go",
    "apps/backend/internal/agentctl/server/process/probe/processtable_linux.go",
    "apps/backend/internal/agentctl/server/process/probe/processtable_darwin.go",
    "apps/backend/internal/agentctl/server/process/probe/processtable_windows.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_windows.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_windows_test.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_windows_tree.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_windows_tree_test.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_windows_test.go",
    "apps/backend/internal/agentctl/server/process/probe/processtable_other.go",
    "apps/backend/internal/agentctl/server/process/probe/provider_windows.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_snapshot.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_snapshot_test.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_linux.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_windows.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_darwin.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_other.go",
    "apps/backend/internal/task/service/background_work_process_groups.go",
    "apps/backend/internal/task/models/background_work.go",
    "apps/backend/internal/agentctl/server/process/probe/mcp_process_matching.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_linux.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_linux_test.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_unix_tree_test.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_other.go",
    "apps/backend/internal/system/metrics/resource_counters.go",
    "apps/backend/internal/system/metrics/resource_rates.go",
    "apps/backend/internal/system/metrics/resource_rates_test.go"
  ],
  "scenarios": [
    {
      "id": "ownership",
      "ac": ["AC-PLATFORM-RESOURCES-001.1"],
      "setup": "Two agents sharing a task, nested compiler, detached group and inaccessible sibling, exact and ambiguous configured MCP roots with children",
      "action": "Sample twice, overlap roots, recycle PID and reset counters",
      "expected": "Each owned child counted once, ambiguous children excluded, valid zero distinct from null and partial marked. Owned MCP candidates stay in totals and CPU and I/O while excluded from trigger bytes, uncertain classification marked partial",
      "check": "resource_usage_test.go TestResourceTreeOwnership and metrics_handler_test.go TestResourceTreeRead, compare exact totals and denied read",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-attribution"
    },
    {
      "id": "labels",
      "ac": ["AC-PLATFORM-RESOURCES-001.1"],
      "setup": "Owned foreground process, unique exact match, duplicate and unmatched commands, no wakeup hold",
      "action": "Reparent, deny environment access, restart helper and replace the run",
      "expected": "Only proven trees count, labels fall back to basename and only a unique authorized live run can offer output",
      "check": "resource_usage_test.go TestResourceTreeLabels, assert missing environment, start recheck, stale run and provider proof",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-attribution"
    },
    {
      "id": "inventory",
      "ac": ["AC-PLATFORM-RESOURCES-001.3"],
      "setup": "Fixed 750-process fixture with 1 and 50 local sessions plus real Linux subprocess smoke",
      "action": "Benchmark idle and busy trees for 100 ticks at each size",
      "expected": "One inventory per tick and no duplicate counter reads per identity, target under 50 ms mean per 50-session fixture tick",
      "check": "probe/resource_snapshot_test.go TestResourceTreeShared and BenchmarkResourceInventory, log hardware, elapsed time, allocations and scan counts. Investigate missed target before closing",
      "surfaces": [],
      "owner": "01-attribution"
    }
  ]
}
```

## Verification

A recycled PID can transfer usage between sessions. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Nonvisual. Save assertions, counters and timing output where applicable.

```bash
(cd apps/backend && go test -trimpath -run '^TestResourceTree' ./internal/agentctl/server/process ./internal/agentctl/server/api ./internal/agentctl/server/process/probe)
(cd apps/backend && go test -trimpath -run '^$' -bench '^BenchmarkResourceInventory' -benchtime=100x -benchmem ./internal/agentctl/server/process/probe)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/agent_process_identity.go`
- `apps/backend/internal/agentctl/server/process/resource_usage.go`
- `apps/backend/internal/agentctl/server/process/resource_usage_test.go`
- `apps/backend/internal/agentctl/server/api/metrics_handler.go`
- `apps/backend/internal/agentctl/server/api/metrics_handler_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client_metrics.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/agentctl/server/process/turn_process_group.go`

## Dependencies

None

## Risks

A recycled PID can transfer usage between sessions.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Resume

```json
{
  "progress": "Partial implementation and focused regressions are in the workspace.",
  "files": "apps/backend/internal/agentctl/server/process/manager.go, apps/backend/internal/agentctl/server/process/probe/resource_counters.go, apps/backend/internal/agentctl/server/process/probe/resource_counters_linux.go, apps/backend/internal/agentctl/server/process/probe/resource_counters_linux_test.go, apps/backend/internal/agentctl/server/process/probe/resource_counters_other.go, apps/backend/internal/system/metrics/resource_counters.go, apps/backend/internal/system/metrics/resource_rates.go, apps/backend/internal/system/metrics/resource_rates_test.go",
  "evidence": "Focused Go and Vitest command outcomes below.",
  "remaining": "Finish work/run label matching and output capability, verified unseen detached ownership, supported macOS and Windows readers, and real collector benchmark before completing this order.",
  "next": "Finish work/run label matching and output capability, verified unseen detached ownership, supported macOS and Windows readers, and real collector benchmark before completing this order."
}
```

## Results

2026-12-29: Linux reader, rate deltas, ownership labels and the authenticated `POST /api/v1/system/resource-counters` endpoint are in place. The agent process group and MCP trees are marked as overhead. Probe, API and metrics tests pass; `golangci-lint` reports 0 issues; Darwin and Windows agentctl cross-builds succeed. A read-only run against real Claude and Codex trees showed idle agents as all overhead, with a scan of about 5 to 6 ms. An earlier in-memory fixture (50 sessions, 14 children) averaged 0.214 ms per tick.

A macOS reader followed, using the same ownership and overhead rules. It joins the sysctl process table with `/bin/ps` for CPU time and resident memory, the approach the task manager plugin uses without cgo, and reports capacity from the CPU count and `hw.memsize`. Parsing and joining tests pass on Linux, and agentctl cross-builds and lints for Darwin. It has not run on a Mac. macOS reports no disk rates.

The API test covers only the refused path. An agentctl started without an auth token refuses this endpoint.

### macOS native contribution (2026-12-29)

Tested PR head `b73a6a625a` on macOS 26.7.4 arm64. `go test -trimpath ./internal/agentctl/server/process/probe` passes natively, both before and after porting the Linux tree regression to a shared Linux/Darwin test. The regression proves root overhead, adoption of a separately grouped session-tagged child, exclusion/caching of a foreign session, and non-null CPU and positive resident-memory counters. It uses the test executable as its child and lets the process-table and ps caches expire before sampling.

The original `/bin/sleep` fixture failed session-environment proof on this Mac: `HasSessionID` returned `process environment unavailable`, including outside the execution sandbox. A child of the Go test executable succeeds. Do not claim all detached executables are attributable through `kern.procargs2`; unreadable environments remain excluded. This fixture uses sibling process groups, not a real double-fork or nohup journey.

A read-only ancestor inspection from this native Codex session confirmed the tool command runs in its own process group, distinct from the shared Codex/node/codex-acp group. Only executable basenames and process IDs/groups were inspected; no arguments or environment contents were published.

Still open: real-agent process-group comparisons for other providers, a detached background job from a real session, and the live CPU/RAM rings and command popover with a busy command. The local UI capability check reports Chromium absent. These results do not complete order 01 or the Mac checklist.

### Windows native contribution (2026-12-29)

On Windows amd64, a live Codex session showed `codex.exe` (PID 12136, parent 22088) with two direct children, `codex-code-mode-host.exe` (19644) and a tool invocation of `pwsh.exe` (9112). Depth alone would obscure the tool. Treat the root, recognized launcher and adapter chain, and configured or uncertain MCP trees as overhead. Stop following the launch chain at a tool such as PowerShell. This heuristic affects workload memory only. Other agent launch chains still need live verification.

The shared Windows snapshot provides creation time, parent PID, cumulative CPU time and working set. Discard a parent link when the parent is newer than its child. Check the live birth token before returning counters. Detached matching requires a readable same-user environment and an exact session value. Disk rates are unavailable.

With Go 1.26.3, the full probe package and all seven focused tests passed from `apps/backend` with one worker.

```powershell
go test -p 1 -trimpath -count=1 ./internal/agentctl/server/process/probe
go test -p 1 -trimpath -count=1 ./internal/agentctl/server/process/probe ./internal/agentctl/server/process -run '^TestResourceTree' -v
```

The manager test sampled a live process and checked that clearing its identity ends reads. A real child supplied command and session evidence with its parent link removed in the fixture. A synthetic tree exercised parent PID reuse. A real detached agent job and the browser meters still need verification.
