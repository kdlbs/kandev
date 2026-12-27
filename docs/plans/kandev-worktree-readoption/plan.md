---
created: 2026-12-25
status: done
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-003
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
legacy_specs: []
---

# Implementation Plan: Keep Kandev-created worktrees attached once

## Overview

Reporting a worktree that Kandev created must return its existing attachment.
Today it can add a duplicate attachment and stop the task from resuming.

## Root cause

`AddBranchToTask` creates a sibling worktree whose attachment has a base branch
but no checkout branch or relative path. When an agent later reports that path,
`taskRepositoryForEnvironmentRow` cannot choose between two attachments of the
same repository and returns nothing. `reuseAdoptedWorktree` treats this as a
missing attachment, adds a new one, and rewrites the shared inventory row with a
relative path. The original attachment then matches no row, so launch reuse
fails with `ErrWorkspaceReuseUnsafe`. This violates
`AC-TASKS-AGENT-WORKTREE-ADOPTION-003.1`.

## Scope

### In scope

- Identify the attachment of a Kandev-created sibling by its branch slot.
- Reject ambiguous reports and base changes without changing any row.

### Out of scope

- Repair of tasks that already have a duplicate attachment.
- Resume after the base branch of a Kandev-created sibling changes through
  another route. A probe of the reuse check reproduced the same error there.

## E2E tests

None added. The defect and its correction are in the task service, and the
regression uses real Git worktrees and SQLite.

## Work orders

- [x] [Task 01: Reuse the existing attachment](task-01-reuse-existing-attachment.md)

## Risks

An agent that reports a Kandev-created sibling with another base now receives an
error. The previous result made the task unable to resume.
