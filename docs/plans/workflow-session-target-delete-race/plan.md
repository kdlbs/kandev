---
created: 2026-12-26
status: complete
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
system_design:
  - ../../specs/tasks/system-design/workflow-session-target-integrity.md
legacy_specs: []
---

# Implementation Plan: Session Target Delete Race

## Overview

A step can keep a `session_target` that names a deleted step when the write that
adds the target overlaps the delete. Later step creates, updates, and reorders
in that workflow are then rejected until the target is repaired.

## Root cause

The controller checks the target on create and update, and checks for dependents
on delete, before the write transaction starts. The writes are serialized, but
none of them repeats its check after it has the lock.

## Approach

Repeat each check inside the write transaction. Delete also clears transition
and pull references in that transaction, because clearing them first would
change other steps even when the delete is refused.

## Out of scope

- Other concurrent edits of a targeted step, such as removing its agent profile
  or moving it after the step that targets it.
- Repairing targets that already name a deleted step.
- A delete that overlaps a workflow import or sync.

## Work orders

- [x] [Task 01: Recheck session targets in the write transaction](task-01-recheck-session-target.md)
