---
created: 2026-12-26
status: implemented
requirements:
  - REQ-TASKS-MCP-WORKSPACE-MODE-004
system_design:
  - ../../specs/tasks/system-design/mcp-workspace-mode.md
legacy_specs: []
---

# Scope MCP child base branches by repository

## Overview

An agent requested a local Kandev branch for a fresh child. The primary
worktree succeeded, but setup then tried the same branch in an unrelated
plugin repository and failed. Correct selection before launch and give
callers an explicit way to choose bases across repositories in one order.

See the [requirements](../../specs/tasks/requirements/mcp-workspace-mode.md)
and [design](../../specs/tasks/system-design/mcp-workspace-mode.md).

## Scope

Change fresh child inheritance and the task and external MCP creation tools.
Keep Git refresh, shared checkout matching, existing tasks and UI unchanged.

## Technical approach

In MCP handlers, scope the override and its metadata in
`freshInheritedRepoInputs` before grouping. Prevent `handleCreateTask`
from overwriting the result. In MCP server registration and dispatch,
expose the existing repository list with ID and base fields only. Use
existing authorization and persistence paths.

## Tests

- AC-TASKS-MCP-WORKSPACE-MODE-004.6 uses
  `TestMCPSubtaskFreshWorkspaceRepositorySelection` in
  `create_task_subtask_workspaces_test.go` to reload both repositories.
- AC-TASKS-MCP-WORKSPACE-MODE-004.10 and AC-TASKS-MCP-WORKSPACE-MODE-004.11
  use `TestCreateTaskRepositoryBases` in `create_task_workspace_mode_test.go`
  for both catalogs and dispatch, plus handler persistence and reference review.

## E2E tests

Nonvisual MCP contract. Exercise wrapped tools and isolated task storage.
No browser surfaces, credentials or live repositories are needed.

## Work orders

- [x] [Scope child base selection](task-01-scope-bases.md)

## Verification results

The focused Go command in task 01 passed both packages. All 63 public docs tests, public docs validation and git diff --check passed.

## Risks

Callers relying on the old blanket override must list each repository and
base. Checking only primary rows would miss incorrect secondary fallback
metadata. Check the saved rows even when the branch exists in both repos.
