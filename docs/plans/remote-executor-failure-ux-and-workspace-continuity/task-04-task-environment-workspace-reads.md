---
id: "04-task-environment-workspace-reads"
specification_version: 1
title: "Share task-environment workspace reads across live and failed sibling sessions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
acceptance_criteria:
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2
system_design:
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
---

# Task 04: Share task-environment workspace reads across live and failed sibling sessions

## Summary

Resolve read-only workspace views (`Files`, `Changes`, `cumulative_diff`, `git.commits`, workspace file HTTP reads) at the shared `TaskEnvironment` level using an existential live-sibling rule (*at least one* canonical sibling session has a live execution), so switching to a failed session tab keeps the task's workspace browsable whenever another sibling session in the same task environment is live.

## In scope

- Backend: Extract/reuse the canonical `TaskEnvironment` sibling-session resolution from `apps/backend/internal/backendapp/git_status_sources.go` to resolve an existing live execution for read-only workspace operations in:
  - `apps/backend/internal/agent/handlers/git_handlers.go` (`wsCumulativeDiff`, `wsGitCommits`, `wsCommitDiff`)
  - `apps/backend/internal/agent/handlers/workspace_file_handlers.go` (file tree, file read, search, root files)
  - `apps/backend/internal/task/handlers/workspace_file_http_handlers.go`
  - Never fall through to `CreateExecution` on a terminal `FAILED` session when a live canonical sibling execution already serves the same `TaskEnvironment` (and return clean `ready: false` / terminal response instead of attempting unauthorized journal owner reclaim when no sibling is live).
- Frontend:
  - In `apps/web/components/task/file-browser-load-state.tsx`, do not unconditionally short-circuit `if (isSessionFailed)` to `<WorkspaceUnavailable>` ahead of `if (tree)` or when the task environment has a live workspace; only show `<WorkspaceUnavailable>` when workspace data is actually unavailable (no tree and backend reports unavailable/terminal).
  - Verify `apps/web/components/task/changes-panel-body.tsx` and `apps/web/components/task/task-changes-panel.tsx` keep displaying live task diffs when viewing a failed sibling tab.

## Out of scope

- Mutating agent launch/resume semantics or journal owner reclaim rules (remain strictly session-owned).
- Cross-task or foreign `TaskEnvironment` execution sharing (strictly forbidden; canonical `TaskEnvironmentID` and workspace path matching from `git_status_sources.go` remain mandatory).

## Acceptance

- **Mixed-state existential regression (mandatory):** On a task whose `TaskEnvironment` has both a live sibling session (`RUNNING`/`WAITING_FOR_INPUT`) and a `FAILED` sibling session, requesting file tree, file read, `session.cumulative_diff`, and `session.git.commits` with the `FAILED` session ID succeeds via the live sibling execution without invoking `CreateExecution` or failing with `owner reclaim requires an authorized Resume attempt`.
- **Universal failure regression:** When *all* sessions in the `TaskEnvironment` are failed/stopped with no live execution, the handlers fail closed cleanly without adopting any foreign environment, and the frontend shows `<WorkspaceUnavailable>`.
- On the frontend, `renderSessionOrLoadState` renders the live file tree when `tree` is present even if `isSessionFailed` is true for the active tab, and shows `<WorkspaceUnavailable>` only when `isSessionFailed` and no tree/live workspace is available.

## ASCII UI preview

Relevant view `UI-04` from [plan.md](plan.md#ascii-ui-preview) (`AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5`, `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2`):

```text
+------------------------------------------+-------------------+
| Tabs: [1 6 Luna (live)] [2 DS (failed)*] | Files | Changes   |
|------------------------------------------|-------------------|
| Chat shows DS failure recovery card      | > apps/           |
|                                          | > docs/           |
|                                          |   Makefile        |
|                                          | (live task files) |
+------------------------------------------+-------------------+
```

On phone (<768px), switching to the Files or Changes view while the failed session tab is selected shows the same live task workspace without a false `Workspace unavailable` screen.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/backendapp/git_status_sources.go","apps/backend/internal/backendapp/helpers.go","apps/backend/internal/agent/handlers/git_handlers.go","apps/backend/internal/agent/handlers/git_handlers_test.go","apps/backend/internal/agent/handlers/workspace_file_handlers.go","apps/backend/internal/agent/handlers/workspace_file_handlers_test.go","apps/backend/internal/task/handlers/workspace_file_http_handlers.go","apps/web/components/task/file-browser-load-state.tsx","apps/web/components/task/file-browser-load-state.test.tsx","apps/web/components/task/task-changes-panel.tsx","apps/web/components/task/changes-panel-body.tsx","apps/backend/internal/agent/handlers/read_only_workspace_reuse_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_execution.go","apps/backend/internal/agent/runtime/lifecycle/read_only_workspace_execution.go","apps/backend/internal/task/workspacesource/source.go","apps/web/components/task/file-browser-content-area.tsx","apps/web/components/task/file-browser-data.ts","apps/web/components/task/file-browser-hooks.ts","apps/web/components/task/file-browser-parts.tsx","apps/web/components/task/file-browser-refresh-freshness.test.ts","apps/web/components/task/file-browser-render-identity.test.tsx","apps/web/components/task/file-browser-responsive.test.tsx","apps/web/components/task/file-browser-restore-expanded.test.tsx","apps/web/components/task/file-browser-restore-loader.test.tsx","apps/web/components/task/file-browser.tsx","apps/web/components/task/use-changes-inline-commit-details.ts","apps/web/hooks/domains/session/use-commit-detail.ts","apps/web/hooks/domains/session/use-commit-diff.ts","apps/web/hooks/domains/session/use-session-agentctl.test.ts","apps/web/hooks/domains/session/use-session-agentctl.ts"],"scenarios":[{"id":"backend-mixed-state-sibling-workspace-reads","ac":["AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5","AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2"],"owner":"04-task-environment-workspace-reads","setup":"TaskEnvironment with one live canonical sibling session and one FAILED sibling session, plus a separate foreign TaskEnvironment","action":"call wsCumulativeDiff, wsGitCommits, and workspace file tree/read using the FAILED session ID","expected":"reads succeed via the live sibling in the same TaskEnvironment without calling CreateExecution, and never cross into the foreign TaskEnvironment; when all siblings are failed, returns clean unavailable state","check":"Go unit tests in git_handlers_test.go and workspace_file_handlers_test.go","surfaces":[]},{"id":"frontend-file-browser-keeps-live-tree-on-failed-tab","ac":["AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5","AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2"],"owner":"04-task-environment-workspace-reads","setup":"selected session tab is FAILED while task workspace tree is populated from live sibling, versus FAILED with no tree","action":"invoke renderSessionOrLoadState in both states","expected":"returns null (allowing file tree render) when tree is available; returns WorkspaceUnavailable when tree is null and session is failed","check":"Vitest test in file-browser-load-state.test.tsx","surfaces":["desktop/files-panel","phone/files-view"]}]}
```

## Verification

- `backend-mixed-state-sibling-workspace-reads`: Go mixed-state tests proving existential live-sibling resolution for `wsCumulativeDiff`, `wsGitCommits`, and `workspace_file_handlers`, plus universal-failure and foreign-environment isolation checks.
- `frontend-file-browser-keeps-live-tree-on-failed-tab`: Vitest test proving `renderSessionOrLoadState` preserves a loaded workspace tree when the selected tab is `FAILED`, and shows `WorkspaceUnavailable` when no tree exists.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/handlers ./internal/backendapp -run 'TestReadOnly|Test.*CumulativeDiff|Test.*GitCommits|Test.*WorkspaceFile|Test.*GitStatusSources') && \
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/file-browser-load-state.test.tsx)
```

## Files likely touched

- `apps/backend/internal/backendapp/git_status_sources.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/agent/handlers/git_handlers.go`
- `apps/backend/internal/agent/handlers/git_handlers_test.go`
- `apps/backend/internal/agent/handlers/workspace_file_handlers.go`
- `apps/backend/internal/agent/handlers/workspace_file_handlers_test.go`
- `apps/backend/internal/task/handlers/workspace_file_http_handlers.go`
- `apps/web/components/task/file-browser-load-state.tsx`
- `apps/web/components/task/file-browser-load-state.test.tsx`

## Dependencies

None.

## Risks

- Sibling execution lookup must validate exact `TaskEnvironmentID` and canonical workspace path (rejecting unverified/mismatched sessions exactly as `eligibleGitStatusSession` does) so a failed session can never read files from a different environment.
- Ensure `GetOrEnsureExecution` still handles single-session restart recovery when no live sibling exists and the session is non-terminal.

## Parallelism

`sequential`

## Inputs

- `docs/specs/tasks/requirements/additional-session-workspace-reuse.md` (`AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5`, `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2`)
- `docs/specs/tasks/system-design/additional-session-workspace-reuse.md`
- `apps/backend/internal/backendapp/git_status_sources.go`
- `apps/backend/internal/agent/handlers/git_handlers.go`
- `apps/backend/internal/agent/handlers/workspace_file_handlers.go`
- `apps/web/components/task/file-browser-load-state.tsx`

## Results

Implemented.

- Extracted canonical task-environment source resolution into `internal/task/workspacesource` and reused it from `backendapp/git_status_sources.go` and the new `lifecycle.Manager.ResolveReadOnlyWorkspaceExecution`.
- Read-only git and workspace file handlers (`wsCumulativeDiff`, `wsGitCommits`, `wsCommitDiff`, file tree/content/search/root-files) resolve an existing live execution from a canonical sibling in the same `TaskEnvironment` before falling back, using status-based liveness that rejects failed/stopped/completed/uninitialized executions and allows live restored workspace-only executions. Shared workspace reads enforce task cleanup admission, preserve the sibling's verified recovery-artifact exclusions when the registry is unavailable, and distinguish a temporarily unavailable shared workspace from a terminal response so readers can retry after a sibling attaches. Task workspace HTTP upload/preflight endpoints stay on the selected session's own `GetOrEnsureExecution` write path, and failed-session file views disable workspace mutations.
- Frontend shared-environment readiness (`useEnvironmentAgentctlReady`) checks selected or same-environment sibling agentctl status with cold-boot state fallback, and failed tabs require a live sibling before loading a read-only tree; commit diff/detail hooks reuse the same readiness helper. `file-browser-load-state.tsx` shows loading/waiting before `WorkspaceUnavailable` when shared readiness exists and keeps a loaded tree visible on a failed selected tab.
- Added mixed-state, live restored self-resolution, fail-closed, foreign-environment isolation, shared-readiness, and frontend regression tests, plus direct failed-sibling reload coverage in desktop E2E.

Verification:

- `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle ./internal/agent/handlers ./internal/task/handlers ./internal/backendapp -run 'TestOpenCodeCredential|TestReadOnly|TestWorkspaceFile|Test.*GitStatus|TestWorkspaceUpload|TestWsCumulativeDiff|TestWsGitCommits' -count=1)` -> passed.
- `(cd apps && pnpm --filter @kandev/web exec vitest run components/task/file-browser-load-state.test.tsx)` -> passed.
- Playwright desktop `setup-recovery.spec.ts` verifies the Files tree stays populated on a failed sibling tab sharing a live task environment.

```json
[
  {
    "id": "backend-mixed-state-sibling-workspace-reads",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "942b6d77baeea343fc95ea1efd4eb32c1ac38f2888ca03473d387c5df4458442",
    "observed": "Go handler and lifecycle tests cover canonical sibling resolution, live restored execution reuse, cleanup admission, recovery-artifact exclusion preservation, fail-closed shared workspace responses, and write-path isolation.",
    "evidence": [
      "apps/backend/internal/agent/handlers/git_handlers_test.go",
      "apps/backend/internal/agent/handlers/workspace_file_handlers_test.go",
      "apps/backend/internal/agent/handlers/read_only_workspace_reuse_test.go"
    ],
    "verdict": "pass",
    "sha256": {
      "apps/backend/internal/agent/handlers/git_handlers_test.go": "e529fba18e4e169de79353101a301afd4d8b5ce2ae41e199b39d9fe6ef63290d",
      "apps/backend/internal/agent/handlers/workspace_file_handlers_test.go": "5ff6070d2ed63e913e3e095c1d968bfdadaa0ca01c732653136bf06a5ef25eb2",
      "apps/backend/internal/agent/handlers/read_only_workspace_reuse_test.go": "b860104f4be12a4d5917e37b9dd885bc79c1a9e71f99fcacc37c51f2cccfcda0"
    }
  },
  {
    "id": "frontend-file-browser-keeps-live-tree-on-failed-tab",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "942b6d77baeea343fc95ea1efd4eb32c1ac38f2888ca03473d387c5df4458442",
    "observed": "Vitest covers shared-environment readiness, read-only failed-tab file actions, and retained trees; desktop and phone captures show a populated Files tree for a failed sibling in a live shared workspace.",
    "evidence": [
      "apps/web/components/task/file-browser-load-state.test.tsx",
      "apps/web/components/task/file-browser-responsive.test.tsx",
      "apps/web/hooks/domains/session/use-session-agentctl.test.ts",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-desktop.png",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-mobile.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/files-panel": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-desktop.png",
        "simplicity": "The Files panel shows the populated shared workspace tree while write actions are hidden for the failed tab.",
        "simplicity_verdict": "pass",
        "visual": "The desktop Files tree renders repository files and folders without overflow or unavailable-state copy.",
        "visual_verdict": "pass"
      },
      "phone/files-view": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-mobile.png",
        "simplicity": "The phone Files view keeps the shared tree readable in read-only mode.",
        "simplicity_verdict": "pass",
        "visual": "The phone Files view fits the tree within the viewport with no horizontal overflow or workspace-unavailable copy.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "apps/web/components/task/file-browser-load-state.test.tsx": "ab3ee942744118a3eb71f1336a57877a6078bcaf19a0dadc76c96a4ecd119904",
      "apps/web/components/task/file-browser-responsive.test.tsx": "de2fd9dc6888ef3b95b1a8e0a6beaf756097cc898033a17d535f2b78d6037e60",
      "apps/web/hooks/domains/session/use-session-agentctl.test.ts": "24eec115eba429e32c28036a4b87bcfe1c2afd882bff9803928ceb42a5d6bbda",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-desktop.png": "2a4ad5f455cf3ec56d3c6d020aed6f80c82fa837c80c43d6f45a3c290ee3d4f7",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-mobile.png": "795d27a9c4491771cebb9e3228cc97f2090a5f05636bd29500ac5f1cdc494396"
    }
  }
]
```
