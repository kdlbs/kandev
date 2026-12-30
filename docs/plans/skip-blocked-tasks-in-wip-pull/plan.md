---
created: 2026-12-28
status: complete
requirements:
  - REQ-TASKS-WIP-LIMIT-PULL-SYSTEM-001
system_design:
  - ../../specs/tasks/system-design/wip-limit-pull-system.md
  - ../../specs/tasks/system-design/task-dependencies.md
legacy_specs: []
---

# Implementation Plan: Skip Blocked Tasks in WIP Pulls

## Overview

A pull into a WIP-limited step admits a task that still waits for a dependency.
The task holds the slot and cannot start, while ready tasks behind it wait.

## Approach

Read the blocked tasks of the step and its feeder once per pull and put them in
the exclusion set that both pull loops already have. The candidate queries and
their order do not change. When a dependency resolves, pull for the waiting task
before its recorded start is evaluated.

This is the default behavior, not a step setting. The dependency gate is already
a general rule, and a blocked task cannot use the slot.

## Out of scope

- Dependency-aware scheduling such as critical-path order or slot reservation.
- Pulling when a predecessor is deleted or its edge is removed.
- Steps without a WIP limit, manual moves and manual starts.

## Work orders

- [x] [Task 01: Skip blocked tasks in pulls](task-01-skip-blocked-tasks.md)
