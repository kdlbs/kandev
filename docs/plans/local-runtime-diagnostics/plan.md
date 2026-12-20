---
created: 2026-12-19
status: completed
requirements:
  - REQ-PLATFORM-LOCAL-RUNTIME-001
  - REQ-TASKS-LOCAL-RUNTIME-001
system_design:
  - ../../specs/platform/system-design/local-runtime-diagnostics.md
  - ../../specs/tasks/system-design/local-runtime-diagnostics.md
legacy_specs: []
---

# Local runtime reliability

## Overview

Start with the reproducible macOS bootstrap failure, then protect archive and resume. Measure checkpoint and retention costs before changing either algorithm. The remaining orders isolate integration and logging behavior. Each can start independently.

## Scope

### In scope

The December 16–18 logs show 46 checkpoint deadlines, four recurring cleanup jobs, three failed launches during cleanup, one rejected temporary root, 13 retention deadlines, 25 Atlassian discovery failures and 20 disconnect persistence warnings. Counts describe records, not unique incidents.

### Out of scope

Changing local data, bypassing ownership checks, modifying third-party plugins or changing global timeouts.

## Technical approach

Use the [platform design](../../specs/platform/system-design/local-runtime-diagnostics.md) for local services and the [task design](../../specs/tasks/system-design/local-runtime-diagnostics.md) for lifecycle ordering. Reuse existing retry state and conflict responses. The twelve-hour cap remains in force. A high attempt count alone does not establish an early retry.

| Provider | Transport and identity | Behavior and evidence |
| --- | --- | --- |
| Cursor native MCP | Local command per authorized preparation | Hold inventory discovery and count commands at the workspace preparation boundary |
| Other or unknown adapters | Existing transport and identity | Preserve separate discovery when equivalence is unknown |

## ASCII UI preview

UI-01 covers desktop and phone using the existing task layout.

    Desktop  [Board] [Active task B | conversation]   [no toast for archived A]
    Phone    [Task B]
             [Conversation]                           [no toast for archived A]
    Either   [Task B launch fails]                    [Task failed to start]

Keep focus and the selected task unchanged. Check both states after reload. Only the genuine failure invokes the existing alert.

## Tests

- AC-PLATFORM-LOCAL-RUNTIME-001.1 uses `TestHostUtilityTempRoot` in `apps/backend/internal/agent/hostutility/manager_temp_root_test.go`.
- AC-TASKS-LOCAL-RUNTIME-001.2 uses `TestArchiveResumeConflict` in `apps/backend/internal/agent/runtime/lifecycle/archive_resume_test.go`.
- AC-TASKS-LOCAL-RUNTIME-001.3 uses `TestCleanupConflictDeadline` in `apps/backend/internal/task/service/resource_cleanup_inspection_test.go`.
- AC-TASKS-LOCAL-RUNTIME-001.4 uses `TestTurnCheckpointLatency` in `apps/backend/internal/agentctl/server/process/turn_checkpoint_latency_test.go`.
- AC-PLATFORM-LOCAL-RUNTIME-001.5 uses `TestRetentionScanProgress` in `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_budget_test.go`.
- AC-PLATFORM-LOCAL-RUNTIME-001.6 uses `TestCursorMCPDiscoveryOverlap` in `apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_discovery_test.go`.
- AC-PLATFORM-LOCAL-RUNTIME-001.7 uses `TestLateStreamDisconnect` in `apps/backend/internal/agent/runtime/lifecycle/manager_disconnect_late_test.go`.
- AC-PLATFORM-LOCAL-RUNTIME-001.8 uses `TestRuntimeSeverity` in `apps/backend/internal/agentctl/server/process/runtime_severity_test.go`, `apps/backend/internal/agentctl/server/api/runtime_severity_test.go`, `apps/backend/internal/notifications/service/runtime_severity_test.go`.

## E2E tests

- AC-TASKS-LOCAL-RUNTIME-001.2 on chromium uses `tests/task/archive-resume.spec.ts` to verify UI-01, including the genuine error control.
- AC-TASKS-LOCAL-RUNTIME-001.2 on mobile-chrome uses `tests/task/mobile-archive-resume.spec.ts` to verify UI-01, including the genuine error control.

## Work orders

- [x] [Task 01: Start host utilities through the macOS temporary root](task-01-temp-root.md)
- [x] [Task 02: Prevent stale resume errors during archive](task-02-archive-resume.md)
- [x] [Task 03: Respect durable conflict deadlines](task-03-cleanup-retry.md)
- [x] [Task 04: Reduce turn checkpoint stalls](task-04-checkpoint.md)
- [x] [Task 05: Bound SQLite retention scans](task-05-retention.md)
- [x] [Task 06: Avoid duplicate native tool discovery](task-06-mcp.md)
- [x] [Task 07: Make late stream disconnects idempotent](task-07-disconnect.md)
- [x] [Task 08: Separate expected inactivity from operational failures](task-08-severity.md)

## Verification results

All eight focused checks passed. Managed Docker Chromium and mobile Chrome exercised the archive race and a separate failed launch. Go lint reported zero issues. The submodule observer fixture also covers a broken repository marker.

The 20,000-file checkpoint sample used eight repository metadata calls per capture pair, down from twelve. Median time moved from 3.082 to 3.077 seconds over ten runs, too little to infer a reliable latency improvement. Both runs produced the same tree. The retention fixture drained within the existing budget without a production SQL change. The macOS task directory restart check initially failed on the base and branch under an aliased temp directory. It passed with TMPDIR set to /private/tmp.

## Risks

A missed ownership check can delete user work. Use disposable fixtures. The logs establish deadlines and command failures but leave the expensive query stage and provider exit cause unresolved. Require matched measurements and a reproduction before optimizing. If calls are distinct, preserve them and record that evidence.

## Decisions

On 2026-12-19, review of AC-PLATFORM-LOCAL-RUNTIME-001.6 and scenario `mcp` confirmed that the workspace lock already serializes native commands and the server map has unique keys. The earlier test called a lower-level helper directly. To satisfy the requested duplicate discovery prevention, check superseded preparations before waiting and keep the existing generation check inside the lock. Exercise two preparations through the actual entry point, cancellation, redaction and recovery. No result or credential crosses preparations.
