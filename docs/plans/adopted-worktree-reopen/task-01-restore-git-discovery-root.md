---
id: "01-restore-git-discovery-root"
title: "Restore the Git discovery root on reopen"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-002
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-003
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-004
acceptance_criteria:
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-002.2
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-004.1
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
---

# Task 01: Restore the Git discovery root on reopen

## Summary

Pass the owning task workspace root when lifecycle creates a workspace-only execution from
persisted state. This lets agentctl restore the tracker for a registered linked worktree whose
path lies outside the primary checkout and inside the task directory.

## In scope

- Share the host discovery boundary calculation in `launchTaskWorkspaceRoot` with
  `prepareExecutionCreateRequestForPurpose`. Use the persisted layout and task directory name.
- Verify the create request preserves the primary working directory and supplies the discovery root
  and adopted checkout path. Exercise a legacy flat layout with a shared parent as a guard case.
- Extend the desktop adoption scenario after reattachment. Confirm that the task started with one
  repository and the adopted path is outside the primary checkout. Record its attachment ID and
  dirty file before restart. Assert the same ID and one visible group with the file after workspace
  preparation and agent resume. Require a live Git update with the file from the new runtime.
  Use the title `detects, removes, re-attaches, and restores an agent-created worktree after restart`.

## Acceptance

- On cold workspace startup, agentctl receives the same verified discovery boundary as ordinary
  launch. Legacy flat layouts stay scoped to the checkout (`AC-TASKS-AGENT-WORKTREE-ADOPTION-002.2`).
- The reopening session restores the existing attachment once and retains its live Git tracker
  through agent resume (`AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6`).
- Desktop Changes shows the adopted group and its uncommitted file after cold start and resume.
  The existing phone Changes scenario continues to receive the same repository status
  (`AC-TASKS-AGENT-WORKTREE-ADOPTION-004.1`).

## Verification

Run the new lifecycle test and desktop scenario against the baseline. Verify they fail at the
missing root and missing live file, respectively. After the repair, run the focused checks below.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^(TestPrepareWorkspaceExecutionUsesTaskWorkspaceRoot|TestTaskWorkspaceRootForLaunch)$' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process -run '^(TestNewManagerUsesTaskWorkspaceRootForLinkedWorktreeDiscovery|TestLinkedWorktreeTrackerNameUsesTaskRelativePath)$' -count=1)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/agent-worktree-adoption.spec.ts -- --grep 'restores an agent-created worktree after restart')
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-agent-worktree-adoption.spec.ts)
bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/manager_execution.go apps/backend/internal/agent/runtime/lifecycle/manager_launch.go apps/backend/internal/agent/runtime/lifecycle/manager_launch_workspace_root_test.go
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_execution.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch_workspace_root_test.go`
- `apps/web/e2e/tests/task/agent-worktree-adoption.spec.ts`

## Dependencies

None.

## Risks

Multiple registered repositories can still belong to a repository-layout task. Derive containment
from workspace layout and task ownership evidence. In the regression, check the adopted path
relative to the primary checkout so the test exercises the failing layout.

## Parallelism

`sequential`

## Inputs

- [Linked-worktree observer and recovery design](../../specs/tasks/system-design/agent-worktree-adoption.md#worktree-observer-in-agentctl)
- `TestTaskWorkspaceRootForLaunch` and `TestNewManagerUsesTaskWorkspaceRootForLinkedWorktreeDiscovery`
- `tests/task/agent-worktree-adoption.spec.ts` and the restart flow in `tests/session/session-resume.spec.ts`

## Results

Implemented and verified. `prepareExecutionCreateRequestForPurpose` now derives `TaskWorkspaceRoot`
from the persisted workspace layout with the same helper as launch, while keeping `WorkspacePath`
bound to the session's working directory. `TestPrepareWorkspaceExecutionUsesTaskWorkspaceRoot`
covers the repository layout with an adopted sibling checkout, the task-root layout, and the legacy
flat-layout containment guard.

The desktop scenario now records the persisted attachment, confirms the adopted path is outside the
primary checkout, restarts the backend, and asserts the same attachment and file return with a live
status from the new runtime. It also verifies that agent resume keeps the restored execution and
that a correlated `session.git.refresh` response after resume contains the adopted repository and
its pending file, so cached rows cannot mask a lost tracker. The existing mobile Changes scenario
passes unchanged. Focused lifecycle and agentctl tests, Go lint on the changed files, web typecheck,
and both Playwright scenarios pass.
