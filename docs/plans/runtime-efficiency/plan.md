---
created: 2026-12-27
status: draft
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
system_design:
  - ../../specs/platform/system-design/runtime-efficiency.md
legacy_specs: []
---

# Implementation Plan: Runtime efficiency under contention

## Overview

Keep concurrent tasks responsive with debug logging enabled. Start with workspace demand and Git scans, then shorten SQLite writer stalls, share discovery and reduce idle processing. These five contributions have independent regression boundaries. Run the combined comparison once on stable inputs.

## Scope

### In scope

[Runtime efficiency](../../specs/platform/requirements/runtime-efficiency.md) across the web client, gateway, agentctl, SQLite writer, catalog and background workers.

### Out of scope

Journal compatibility repair, changing debug verbosity, raising timeouts, lowering task limits, modifying the live instance and changing product layout.

## Decisions

The operator relies on debug records to diagnose bugs. Preserve all debug sites, fields and sink policies. Measure actual work avoided. Prefer existing timers, admission, change signals and worker lifetimes. No new resource manager. Publication is deferred to the assigned PR step.

## Technical approach

Follow the [design](../../specs/platform/system-design/runtime-efficiency.md). Reproduce mode drift before assigning blame. Check visibility and one-shot refresh separately from gateway aggregation and tracker replacement. Reuse shared reads only for matching generations. Require a measured cascade bottleneck before selecting an additive migration. Revalidate catalog eligibility independently from display data. Preserve ordered events while reducing redundant reads.

The December 27 sample saw 265 status, diff-files and ls-files children in 20 seconds. The 9.62-second writer acquisition coincided with deletion. Neither observation establishes its cause. The live binary used 0b859feca5c1. The reproducible code baseline is this task's starting revision 8999931fd77f.

### Paired measurement

Build isolated base and candidate from exported source trees using the same toolchain, debug configuration, mock agents and local Git fixture. Include untracked candidate sources. Use disposable homes and databases, unique ports, no external providers and one run at a time. Stop only owned processes and remove owned scratch. Save sanitized run metadata and samples in the private verification cache.

For each size alternate order across three pairs. Seed identical 10000-file repositories, open each task once, keep one visible, hide half the remaining clients and disconnect the rest. Retain one running agent where size permits. Allow startup grace plus 30 seconds, then measure 120 seconds without edits. Separately replay 30 open/send cycles with numbered messages, a checkpoint per turn, overlapping discovery reads and a sibling deletion when available. Inject delayed admission in a separate deterministic pressure case. Reopen after restart. Compare like-for-like counts and outcomes.

Record CPU seconds across the whole owned process tree including exited children, peak memory, Git starts by verb and mode, DB/WAL bytes, writer hold and wait, p50/p95 task-open to usable state and send to acknowledged message, checkpoints and errors. Verify debug sentinels and sink losses. Report host pressure and variability. Compare median paired differences. If the base fails to reproduce, the host saturates unevenly or a workload cannot complete, retain the gap and rerun under controlled conditions. Investigate latency regressions before closure.

## Tests

Each row names the proposed focused test and its primary file. Work orders list the complete commands, evidence and inputs.

- AC-PLATFORM-RUNTIME-EFFICIENCY-001.1 uses `TestManagerRefreshPreservesDemand` in `apps/backend/internal/agent/runtime/lifecycle/manager_subscription_test.go`, `apps/backend/internal/agentctl/server/process/manager_poll_mode_inherit_test.go`.
- AC-PLATFORM-RUNTIME-EFFICIENCY-001.2 uses `TestWorkspaceScanPressure` in `apps/backend/internal/agentctl/server/process/workspace_poll_backoff_test.go`.
- AC-PLATFORM-RUNTIME-EFFICIENCY-001.3 uses `TestTaskDeletePressure` in `apps/backend/internal/task/repository/sqlite/task_delete_pressure_test.go`.
- AC-PLATFORM-RUNTIME-EFFICIENCY-001.4 uses `TestCatalogSweepLifetime` in `apps/backend/internal/agent/discovery/discovery_test.go`, `apps/backend/internal/agent/settings/controller/agent_discovery_test.go`.
- AC-PLATFORM-RUNTIME-EFFICIENCY-001.5 uses `TestMaintenancePressure` in `apps/backend/internal/analytics/service/usage_history_worker_test.go`, `apps/backend/internal/task/deliveryretention/worker_batches_test.go`, `apps/backend/internal/task/statussummary/projector_contention_test.go`.
- AC-PLATFORM-RUNTIME-EFFICIENCY-001.6 uses `scripts/runtime-efficiency.py` and the browser journeys below.

Keep all required checks local. Run changed-file formatting checks and the scenario commands. Broad backend-tests and browser suites are supplementary. No CI deferral or coverage claim. Record actual test names, revisions, command output and evidence hashes before closing each order.

## E2E tests

Task 06 owns visible recovery and delivery under load for .1 through .6. Use Chromium and mobile-chrome with the corresponding runtime-efficiency specs. Verify changes after visibility restoration, available agent selection during revalidation, and message survival after sibling deletion and restart. No layout or copy changes.

## Work orders

- [x] [Task 01: Align Git polling with visible workspace demand](task-01-focus.md)
- [x] [Task 02: Share workspace scans and back off under load](task-02-scans.md)
- [x] [Task 03: Shorten measured SQLite deletion stalls](task-03-writer.md)
- [x] [Task 04: Share agent discovery across concurrent readers](task-04-catalog.md)
- [x] [Task 05: Reduce idle work and duplicate refreshes](task-05-maintenance.md)
- [ ] [Task 06: Measure concurrent task cost and foreground recovery](task-06-benchmark.md)

## Verification results

Focused checks for work orders 01-05 passed. The [task 06 benchmark](task-06-benchmark.md) shows lower Git and CPU cost. One checkpoint failure and the latency comparison remain unresolved and were accepted by the user.

## Risks

Lost focus releases, stale sweeps, missed dirty-file edits, writer lock amplification during upgrades and unsafe event coalescing can make an apparently faster result incorrect. Preserve failed attempts. Separate compile and browser activity from steady-state measurements.
