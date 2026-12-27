---
id: "01-scope-bases"
specification_version: 1
title: Scope child base selection
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-MCP-WORKSPACE-MODE-004
acceptance_criteria:
  - AC-TASKS-MCP-WORKSPACE-MODE-004.6
  - AC-TASKS-MCP-WORKSPACE-MODE-004.10
  - AC-TASKS-MCP-WORKSPACE-MODE-004.11
system_design:
  - ../../specs/tasks/system-design/mcp-workspace-mode.md
---

# Scope child base selection

## Summary

Keep an inherited secondary repository on its own base when an agent
starts a child from a primary branch. Support explicit lists for callers
that need different selections.

## In scope

Change the existing blanket override expectation first and demonstrate
failure. Fix both override sites and metadata. Expose ordered selections
through both tools and document migration with a two-repository example.

## Out of scope

Git recovery changes, branch publication, UI, migrations and task repair.

## Acceptance

- Fresh children preserve secondary bases and selection policy after reload.
- Valid lists replace inheritance. Invalid list shapes never dispatch.
- Both tool catalogs and public guidance describe the same choices.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/mcp/handlers/handlers.go","apps/backend/internal/mcp/handlers/create_task_subtask_workspaces_test.go","apps/backend/internal/mcp/handlers/handlers_test.go","apps/backend/internal/mcp/server/handlers_test.go","apps/backend/internal/mcp/server/server.go","apps/backend/internal/mcp/server/handlers.go","apps/backend/internal/mcp/server/create_task_workspace_mode_test.go","docs/public/automation-and-mcp.md"],"scenarios":[
{"id":"inherit","owner":"01-scope-bases","ac":["AC-TASKS-MCP-WORKSPACE-MODE-004.6"],"setup":"Parent with repeated primary rows and secondary default and release bases","action":"Create children with omitted and explicit new_workspace, with and without a primary override, then reload","expected":"Only primary rows collapse under an explicit override. Secondary selections match the no-override control including metadata and order. No parent checkout names survive.","check":"TestMCPSubtaskFreshWorkspaceRepositorySelection","surfaces":[]},
{"id":"list","owner":"01-scope-bases","ac":["AC-TASKS-MCP-WORKSPACE-MODE-004.10"],"setup":"Task and external wrapped tools and isolated authorized repositories","action":"Submit empty, malformed and mixed inputs, then retry with two ordered IDs and distinct bases. Exercise duplicate, unauthorized and shared mismatch requests at backend.","expected":"Invalid shapes never dispatch. Backend rejections create no child. Corrected selection persists exactly once in order with explicit bases.","check":"TestCreateTaskRepositoryBases and TestHandleCreateTask_SubtaskBaseBranchOverride variants","surfaces":[]},
{"id":"guidance","owner":"01-scope-bases","ac":["AC-TASKS-MCP-WORKSPACE-MODE-004.11"],"setup":"Both serialized catalogs and public reference","action":"Compare scalar and list descriptions with the documented example","expected":"All explain primary-only fresh overrides and explicit per-repository bases","check":"TestCreateTaskRepositoryBases and manual reference inspection","surfaces":[]}]}
```

## Verification

Record the initial failing assertion, passing test names, saved selections,
rejection side effects and reference comparison in Results.

```sh
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run 'TestMCPSubtask|TestHandleCreateTask_(SubtaskBaseBranchOverride|InheritParent)|TestCreateTask(RepositoryBases|WorkspaceMode|_ToolSchema_HasParentID)' ./internal/mcp/handlers ./internal/mcp/server)
git diff --check
```

## Files likely touched

Under `apps/backend/internal/mcp/`, edit `handlers/handlers.go`,
`handlers/create_task_subtask_workspaces_test.go`, `handlers/handlers_test.go`,
`server/server.go`, `server/handlers.go` and `server/create_task_workspace_mode_test.go`.
Update `docs/public/automation-and-mcp.md` using docs-maintainer.

## Dependencies

None.

## Risks

Grouping before applying the primary override can leave duplicate branches.
A late global rewrite can invalidate an otherwise correct selection.

## Parallelism

Sequential.

## Inputs

Use the linked design's subtask materialization and explicit repository
sections and the existing self-placement fixture.

## Results

The initial focused run saved two selections instead of three and both
catalogs lacked repositories. After scoping both override sites and adding
the list schema, the verification command above passed all 12 top-level
tests. The public docs validator and its 63 tests passed. No UI changed.

```json
[
  {
    "id": "inherit",
    "attempt": 1,
    "revision": "a69fe5a15c1598410ad30de541acda3a5de99d56 + working tree",
    "digest": "050b02d50f527f6cc777216271f3e322c8cc4cfe7ae2db4579b1058a5796cfda",
    "observed": "TestMCPSubtaskFreshWorkspaceRepositorySelection reloaded feature/override with strict selection and secondary empty and stable bases with stable inherited. Both separate modes and shared controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/mcp-primary-815/tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/mcp-primary-815/tests.log": "108afdd7c20a0644365b32d9b40ac21ac78e74703fb450f0dd0fd808f723740c"
    },
    "verdict": "pass"
  },
  {
    "id": "list",
    "attempt": 1,
    "revision": "a69fe5a15c1598410ad30de541acda3a5de99d56 + working tree",
    "digest": "050b02d50f527f6cc777216271f3e322c8cc4cfe7ae2db4579b1058a5796cfda",
    "observed": "TestCreateTaskRepositoryBases rejected malformed and mixed inputs before dispatch. ExplicitReposWin reloaded develop and release in order once. Duplicate, foreign and unmatched shared selections left no child.",
    "evidence": [
      "/root/.cache/kdev-control/runs/mcp-primary-815/tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/mcp-primary-815/tests.log": "108afdd7c20a0644365b32d9b40ac21ac78e74703fb450f0dd0fd808f723740c"
    },
    "verdict": "pass"
  },
  {
    "id": "guidance",
    "attempt": 1,
    "revision": "a69fe5a15c1598410ad30de541acda3a5de99d56 + working tree",
    "digest": "050b02d50f527f6cc777216271f3e322c8cc4cfe7ae2db4579b1058a5796cfda",
    "observed": "Compared both tool descriptions against the app and plugin example in automation-and-mcp.md. Both explain first repository selection and individual bases. Catalog assertions passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/mcp-primary-815/tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/mcp-primary-815/tests.log": "108afdd7c20a0644365b32d9b40ac21ac78e74703fb450f0dd0fd808f723740c"
    },
    "verdict": "pass"
  }
]
```
