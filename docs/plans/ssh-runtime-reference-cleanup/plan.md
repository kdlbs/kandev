---
created: 2026-12-31
status: complete
requirements:
  - REQ-SSH-TASKDIR-RECLAMATION-005
system_design:
  - ../../specs/executors/system-design/remote-task-directory-reclamation.md
legacy_specs: []
---

# Implementation Plan: Retain SSH Runtime References for Task Cleanup

## Overview

Deleting a task that used a managed SSH executor leaves its durable cleanup job
retrying with `ssh_resource_changed`. Task and session row purge release the
session's protected SSH runtime reference while the retained
`executors_running` row still exists, so the cleanup stop cannot admit its
recorded route. The job never reaches executor-row cleanup or remote
task-directory reclamation.

The runtime reference belongs to the retained executor row: startup recovery
removes references without a row, and row deletion releases them in the same
transaction. Restore that invariant in the row-purge paths instead of
weakening runtime admission or adding a second cleanup dial path.

## Approach

- Keep the session's runtime reference during task and session row purge while
  an `executors_running` row still exists.
- Release it when the retained row is deleted, and keep the existing release in
  the purge transaction when no row exists.
- Cover task delete, session purge, row deletion, and session delete followed by
  task delete with repository and real-service regression tests.
- Record the invariant in the SSH reclamation and connection-manager specs.

## Out of scope

- Already-failed cleanup jobs or orphaned remote directories from earlier
  versions.
- Deleting retained rows during standalone session deletion; task cleanup owns
  those rows and their remote task-directory handles.
- Changing connection/identity protection or SSH admission semantics.

## Work orders

- [x] [Task 01: Retain SSH runtime reference until executor row deletion](task-01-retain-runtime-reference.md)
