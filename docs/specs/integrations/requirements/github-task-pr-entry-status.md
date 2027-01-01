---
status: active
system: integrations
created: 2026-12-03
updated: 2026-12-03
owners:
  - kandev
---

# GitHub PR status on task entry

## Overview

When a user opens a task, its row can already show the status of a linked
GitHub pull request (PR). The task view can use that status while it loads the
details.

## Requirements

### REQ-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001: Show known PR status on entry

- **AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.1:** When a user opens an
  unarchived task with a known PR summary, the desktop top bar and composer
  shall show that status on first render. On phones, the composer shall show
  it after task selection. The status shall appear while the detail request
  is still pending.
- **AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.2:** The indicators shall reflect
  the known PR number or count, color, and available CI evidence. The
  accessible name shall convey the known status. For a task with one merged
  or closed PR, the composer shall use its terminal notice when available.
- **AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.3:** When the PR details arrive,
  the indicators shall become the existing controls in the same positions.
  On phones, the composer control shall open the PR status drawer.
- **AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.4:** When a task or workspace
  changes, the initial status shall reflect only the newly selected task in
  its current workspace. If a link is removed or the detail load finishes
  without a PR, the initial indicator shall disappear.

## Scope

This requirement covers the native GitHub top bar and composer indicators on
task entry. [CI classification](github-pr-ci-bubble.md) and
[request scheduling](github-task-pr-sync-coordination.md)

## Related documents

- [System design](../system-design/github-task-pr-entry-status.md)
- [Implementation plan](../../../plans/github-task-pr-entry-status/plan.md)
