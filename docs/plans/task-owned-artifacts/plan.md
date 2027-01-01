---
created: 2026-12-29
status: done
requirements: [REQ-TASKS-ARTIFACTS-001]
system_design: [../../specs/tasks/system-design/task-artifacts.md]
legacy_specs: []
---

# Implementation plan: Task-owned artifacts

## Overview

Publish one folder per task workspace, point repository tools at it, then
remove it on deletion. Archive needs no new code.

## Scope

As in the [design](../../specs/tasks/system-design/task-artifacts.md). Clearing
existing global folders is a manual follow-up with the user, not a work order.

## Decisions and assumptions

The user chose: archive deletes everything, opt-in scripts and skills only, no
`TMPDIR` override, cleanup after each run, this repository only, worktree
executor only, and no permanent legacy cleanup command.
Delete removes only the artifact folder, so it never destroys user files that
were previously preserved.

## Tests

Focused Go tests for launch environment and deletion cleanup, Node and Python
tests for the path rule and writers. CI runs the script tests in the harness
lint workflow.

## E2E tests

None. No rendered surface changes; existing root-file tests cover hidden folders.

## Work orders

- [x] [Task 01: Artifact folder](task-01-artifact-folder.md)
- [x] [Task 02: Delete cleanup](task-02-delete-cleanup.md)

## Verification results

Recorded in each work order. Some repository tests fail on macOS without this change.

## Risks

A wrong root check could remove another workspace's folder. An agent sandbox
limited to the checkout cannot write the sibling folder, as with the old cache.
