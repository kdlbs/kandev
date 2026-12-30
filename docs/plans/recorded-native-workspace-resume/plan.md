---
created: 2026-12-29
status: done
requirements:
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-004
  - REQ-EXECUTORS-SURVIVAL-002
system_design:
  - ../../specs/agents/system-design/harness-session-continuity.md
  - ../../specs/executors/system-design/agent-survival-across-restart-03.md
legacy_specs: []
---

# Fix Plan: Resume in the recorded native workspace

## Overview

Fix [#6409](https://github.com/kdlbs/kandev/issues/6409). A native resume must
run where its conversation was created. Task 01 fixes resume, including
sessions that already fail. Task 02 applies the same selection to agents that
survive a restart.

## Confirmed root cause

Two code paths choose the workspace root from different fields of the same
environment row, and neither reads the recorded native directory:

1. `promoteWorkspacePathIfNeeded` (`backendapp/branch_materializer.go`) moves
   `workspace_path` to the task root when a repository is added. It leaves
   `workspace_layout = "repository"`.
2. Workspace-only reconstruction uses the path. If a page opens first, the
   agent is promoted in the task root and the generation records that root.
3. Cold resume copies the stored layout into the request.
   `WorktreePreparer.effectiveWorkspacePath` then returns the first worktree.
4. `persistTaskEnvironment` saves that worktree as `workspace_path`, so every
   later resume uses it too. The harness reports an unknown session.

Temporary tests, since removed, confirmed steps 1, 3 and 4. After promotion the
row had the root path and stored layout `repository`. The preparer returned the
first of two repositories. One `ResumeSession` changed the environment path
from `<root>` to `<root>/a`. Step 2 comes from code reading and matches the
reported state. The reporter's own add-repository history is not known.

## Scope

### In scope

- One resolver for the recorded directory, used by cold resume and
  `GetWorkspaceInfoForSession`.
- Recovery of existing sessions on their next resume, without a migration.
- The working directory of re-adopted Worktree executions.

### Out of scope

- Changing the layout during promotion. Sessions without a committed
  generation depend on the stored value to resume in their first worktree.
- Fresh start, context continuation, agent projects, remote and container executors.
- Model-switch relaunch. `buildSwitchModelRequest` sends no layout or repository
  list, so it may have a related defect. It needs its own reproduction.
- Schema, API and UI changes. Publication is deferred to the assigned PR step.

## Technical approach

Add `ResolveNativeWorkspace(session, env) (path, layout string, ok bool)` in
`apps/backend/internal/task/models/native_workspace.go`. It implements the
design's selection table using `TaskSession.AgentWorkspacePath`, which already
projects the current generation's `current_workspace`.

- After resolving native resume intent, the request carries the selected path
  and layout in `NativeWorkspacePath` and `NativeWorkspaceLayout`. The
  recorded directory also supplies the native restore policy's original path.
  `WorkspaceLayout` retains the shared value for `persistTaskEnvironment`.
- `buildLifecycleLaunchRequest` forwards the path and uses the selected layout
  for lifecycle, so source links and Git tracking match the directory.
- `WorktreePreparer.effectiveWorkspacePath` returns the selected path after the
  design's checks. It does not call `TaskRoot`, which can differ after
  `tasks_base_path` changes. A failed check returns `RestoreRequiredError`
  with `workspace_incompatible`.
- `workspacePromotionRequiresCreation` replaces a workspace-only execution
  in a different directory or when branch replacement is authorized for the
  selected directory. An authorized replacement can recreate a recorded task
  root and can use a new checkout directory for a repository layout.
- Launch admission checks sibling repositories at their retained checkout
  paths when resuming from the first worktree. Adoption checks for those
  siblings use the owned task root.
- `GetWorkspaceInfoForSession` applies the path and layout after the environment
  projection, except for agent projects.

This is simpler than the issue's options. Always using the generation path
would undo explicit checkout adoption, which does not update the generation.
Retrying after `Unknown session` starts the harness in the wrong place first.
Syncing the shared path cannot serve two sessions with different directories.

## Tests

| Criterion | Evidence |
| --- | --- |
| AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3 | `task/models/native_workspace_test.go`: `TestResolveNativeWorkspace` |
| AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3 | `orchestrator/executor/executor_resume_native_workspace_test.go`: `TestResumeSessionUsesRecordedNativeWorkspace`, `TestResumeSessionBypassesNativeWorkspace`, `TestResumeSiblingsKeepNativeWorkspaces`, `TestResumeBranchReplacementNativeWorkspace` |
| AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3 | `agent/runtime/lifecycle/native_workspace_launch_test.go`: `TestLaunchUsesNativeWorkspacePath`, `TestLaunchBranchReplacementNativeWorkspace`, `TestNativeWorkspaceAdmissionAcceptsAdoptedSibling` |
| AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3 | `task/service/workspace_info_native_workspace_test.go`: `TestGetWorkspaceInfoUsesRecordedNativeWorkspace` |
| AC-EXECUTORS-SURVIVAL-002.3 | `agent/runtime/lifecycle/recovered_native_workspace_test.go`: `TestRecoveredExecutionUsesRecordedNativeWorkspace` |

`TestResumeSessionUsesRecordedNativeWorkspace` exercises cold resume and
checks the persisted workspace and shared layout. The initial focused check
failed because the request only carried the shared repository layout.
`TestLaunchUsesNativeWorkspacePath` runs the real preparer and asserts the
directory in the executor create request, which starts the process.

## E2E tests

No browser test is planned. The change has no rendered surface, and the mock
agent does not key native state by directory, so a browser run would pass
without the fix. The Go tests observe the directory at each boundary.

## Work orders

- [x] [Task 01: Resume in the recorded workspace](task-01-resume-recorded-workspace.md)
- [x] [Task 02: Restore the directory of surviving agents](task-02-recovered-execution-workspace.md)

## Verification results

The adopted sibling regression failed before the correction with `workspace
adoption identity changed`, despite the receipt validating independently.
The following focused race check passed across all five affected packages
after the correction. From `apps/backend` on this macOS host:

```bash
TMPDIR=/private/tmp go test -json -trimpath -race -tags fts5 -p=2 ./internal/task/models ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle ./internal/task/service ./internal/backendapp -run 'NativeWorkspace|LaunchRequest|WorkspaceInfo|TestHydrateRecovered|TestStandaloneExecutorRecoverInstances' -count=1
```

The five affected packages passed their combined race checks after the review
fixes. The executor checks were repeated after making the sibling test's
process startup synchronous to remove a race in the mock store. From
`apps/backend` on this macOS host:

```bash
TMPDIR=/private/tmp go test -json -trimpath -race -tags fts5 -p=2 ./internal/task/models ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle ./internal/task/service ./internal/backendapp -run 'NativeWorkspace|Resume|PersistTaskEnvironment|WorkspacePath|WorktreePreparer|Promot|LaunchRequest|WorkspaceInfo|RetainedLocal|RetainedDetached|TestHydrateRecovered|TestStandaloneExecutorRecoverInstances' -skip '^Test(MissingCheckoutRecoveryLaunchAndResume|TerminalResumeCleansStaleExecutionBeforeRecoveryAdmission|SpritesPromoteGuestOwnedController)$' -count=1
TMPDIR=/private/tmp go test -json -trimpath -race -tags fts5 -p=2 ./internal/orchestrator/executor -run 'Resume|PersistTaskEnvironment|WorkspacePath' -skip '^Test(MissingCheckoutRecoveryLaunchAndResume|TerminalResumeCleansStaleExecutionBeforeRecoveryAdmission)$' -count=1
```

All three excluded tests also failed with the same errors on the unchanged
base, verified with a Go overlay. The two checkout recovery tests could not
enter `/dev/fd/3`. The Sprites promotion test used the GNU `stat -c` flag,
which BSD `stat` rejected.

The initial defect regression failed when the request contained only the shared
repository layout. Specification catalog validation, specification lint and
`git diff --check` passed on the updated package.

The final run used the change rebased onto `main` at `774ada2d93`, with race
checks on the five affected packages. Nine tests failed on this macOS host in
checkout recovery, Sprites transfer and usage history. All nine also fail on a
clean checkout of that commit. CI on Linux covers them.

## Risks

- Sessions recorded in the first worktree now reopen there after promotion,
  including on page open. Files and Changes must still list sibling repositories.
- Sibling sessions can record different directories and still share one
  environment path. Resume can move that path between them, as it does today.
  A sibling without a generation keeps its cold-resume directory, but page open
  still follows the shared path.
- Generations record the environment path seen at the first session event. A
  promotion inside that short window could record a directory the agent did not use.
