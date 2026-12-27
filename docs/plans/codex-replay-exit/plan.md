---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---

# Recover Codex background shell exits on resume

## Overview

During the incident, the last live update was running. Two resumes reported
exit -1 before replay completion. Neither corrected the saved activity list.

## Scope

Recover explicit exits for retained Codex shells. Exclude inferred exits,
remote process control, manual database repair and UI changes.
Publication is deferred to the assigned PR step.

## Technical approach

Extend the [live ACP projection](../acp-v2-background-work/plan.md).
Use the existing staged terminal map in acpv2/session.go and shell mapping
in background_work.go. Batch root exit evidence in the internal
stream contract. ReconcileReplayShellExits intersects those IDs with saved jobs
before calling CompareAndSwapBackgroundWorkloadAndRun. This avoids creating
rows for historical foreground terminals. Guard each write attempt against
missing or changed identity. Reuse normal
committed updates and the existing viewer. No migration or polling.

| Provider | Evidence | Behavior | Check |
| --- | --- | --- | --- |
| Codex ACP v2 | Root terminal exit and matching retained shell | Settle once | Wire and storage tests |
| Codex without a verified match | Missing exit or ambiguous identity | Skip | Negative cases |
| Other ACP providers | Existing live updates | Preserve | Existing snapshot test |

## Tests

AC-AGENTS-BACKGROUND-WORK-002.6 uses TestWireCodexReplayExit in
acpv2/updates_test.go and TestCodexReplayExit in task/service/background_work_test.go.
Exercise their shared serialized observation through the orchestrator in
TestCodexReplayExitDelivery in orchestrator/background_work_projection_test.go.

## E2E tests

Nonvisual backend change. Verify the committed event and reloaded active and
historical records consumed by both layouts. Browser fixtures cannot reproduce
a native wire resume. No new Playwright journey.

## Work orders

- [x] [Task 01: Reconcile retained shells](task-01-reconcile.md)

## Verification results

All five focused Go tests passed. The [work order](task-01-reconcile.md#results) records the replay, delivery and persistence evidence, including partial write failures and concurrent updates.

## Risks

Replaying ordinary foreground terminals could flood history. An old exit
could close a newer run. Exercise both cases with a fresh adapter.
