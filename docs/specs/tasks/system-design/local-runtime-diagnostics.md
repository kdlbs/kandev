---
status: draft
system: tasks
requirements:
  - REQ-TASKS-LOCAL-RUNTIME-001
---

# Local runtime reliability for tasks

## Purpose and boundaries

Tasks owns the ordering of archive, recovery and turn history. The [runtime cleanup](../requirements/runtime-cleanup.md) and [turn history](../requirements/turn-changed-files.md) contracts continue to govern ownership and availability.

## Requirement mapping

[REQ-TASKS-LOCAL-RUNTIME-001](../requirements/local-runtime-diagnostics.md) maps to the following control flows in acceptance order.

## Components and control flow

### Prevent stale resume errors during archive

Check archive state before auto-resume and retain the registration fence. Carry a typed cleanup conflict through the existing archived conflict path. Scope suppression to the affected request and generation. Never infer cancellation from an error string or suppress an unrelated CANCELLED state.

### Respect durable conflict deadlines

Trace startup and scheduled claims against next attempt time. Preserve the existing twelve-hour cap for critical cascades without consent and bounded behavior elsewhere. Reuse typed inspection fields for directory identity. Keep first or changed conflicts visible and consolidate duplicate reports within one attempt.

### Reduce turn checkpoint stalls

Time lock wait, index construction and Git subprocesses in CaptureTurnCheckpoint. Remove measured redundant work within a single capture. Preserve the admission budget, private index, reachability refs and pre-dispatch boundary. Never reuse snapshots across turns. Check index and worktree contents after cancellation.

## Data, persistence and recovery

Reuse the existing execution identities, queue records and error types. No schema or public API change is planned. Recheck durable ownership after restart before acting. Uncertain outcomes retain their evidence and follow the owning service's recovery policy.

## Security and observability

Keep raw command output, credentials and filesystem paths out of new diagnostics. Use bounded reason codes and durations. Retain unexpected errors and separate them from confirmed lifecycle transitions.

## Related decisions

- [Runtime ownership](../../../decisions/0025-runtime-cleanup-uses-executors-running.md)
- [Storage ownership](../../../decisions/0045-install-wide-storage-maintenance.md)
