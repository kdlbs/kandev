---
created: 2026-12-17
status: complete
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-WORKTREE-METADATA-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
  - ../../specs/tasks/system-design/worktree-metadata-recovery.md
legacy_specs: []
---

# Implementation Plan: Inherited-workspace recovery selection identity

## Overview

A workflow profile switch that creates a replacement session for an
`inherit_parent` task fails recovery admission when the parent's environment is
borrowed. The prospective session belongs to the child task, but the selection
snapshot reader substitutes the environment owner (the parent) for the absent
session row. Admission then compares two identity snapshots with different task
IDs and rejects an unchanged inventory as `selected worktree inventory changed
while waiting for inspection`. Preserve the prospective task identity while the
environment row remains the authority for ownership and inventory.

## Scope

### In scope

- Prospective-session selection-snapshot reads where the selected environment is
  owned by a different task.
- The recovery admission comparison at the selected-environment boundary.
- A unit regression for the snapshot reader and an integration regression that
  reproduces the admission refusal through the real SQLite store and manager.

### Out of scope

- Changing environment inheritance, workflow routing, profile policies, or
  recovery eligibility.
- Changing persisted-session identity checks or environment-owner checks.
- UI, API, persistence schema, or migration changes.

## Technical approach

`SQLiteStore.ReadRecoverySelectionSnapshot` reads an absent session's task from
`task_environments`, which is the owner task rather than the requesting child.
Use the expected selection's task ID for an absent session, matching the
prospective session and environment binding that the reader already accepts.
Persisted rows keep using `task_sessions.task_id`; environment owner, generation,
status, and active repository slots continue to come from the environment row.
This makes the admission snapshot stable for inherited workspaces without
relaxing the check for any concurrent inventory, session, or ownership change.

## Tests

- `TestSQLiteStore_ReadRecoverySelectionSnapshotKeepsProspectiveTaskIdentity`
  checks the prospective child session retains its task while recording the
  parent as environment owner.
- `TestManagerAdmitRecoveryAcceptsProspectiveChildInParentEnvironment` runs the
  real store reader through `Manager.AdmitRecovery` and asserts the unchanged
  unmaterialized inherited inventory is not rejected. Before the fix it
  produces the exact reported error.
- `TestManagerAdmitRecoveryInspectsProspectiveChildInMaterializedParentEnvironment`
  uses a healthy materialized parent checkout and verifies admission accepts
  the prospective child without creating recovery authority.

## Work orders

- [x] [Task 01: Preserve prospective task identity during inherited-workspace recovery admission](task-01-prospective-task-identity.md)

## Verification results

- The new tests failed before the fix with `snapshot task = "task-parent", want
  prospective task "task-child"` and the reported admission error.
- The snapshot and admission regression tests pass after the fix, including the
  healthy materialized-checkout case.
- The focused snapshot-reader suite passes.
- The work order records the exact verification commands and evidence.

## Risks

The change affects one SQL expression. Persisted sessions still compare their
stored task, and environment ownership remains checked separately, so changing
the environment owner or creating a session under a different task still changes
the snapshot.
