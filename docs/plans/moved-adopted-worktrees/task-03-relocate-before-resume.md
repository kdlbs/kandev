---
id: "03-relocate-before-resume"
specification_version: 1
title: "Relocate moved worktrees before resume"
status: complete
wave: 2
depends_on: ["02-relocate-on-observation"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-003
acceptance_criteria:
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-003.8
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
---

# Task 03: Relocate moved worktrees before resume

## Summary

Before recovery admission inspects checkouts, reconcile adopted rows whose path is missing with a
host-side worktree list. A session then resumes after a move that no runtime observed.

## In scope

- Export `ReconcileMovedWorktrees` from the task service and wire it into the executor.
- Call it from `admitSelectedWorktreeRecovery` only when an active adopted row's path is missing, then
  reload the environment rows before the selection snapshot.
- One desktop end-to-end scenario for the reported failure.

## Out of scope

- Changes to missing-checkout recovery in `internal/worktree`. Retiring rows during admission.

## Acceptance

- Resume succeeds at the new path, and the old path is not recreated.
- With no qualifying move, or when reconciliation fails, admission keeps its current fail-closed result.
- Healthy environments run no extra Git command.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/service/service_worktree_adoption.go","apps/backend/internal/task/service/service_worktree_adoption_test.go","apps/backend/internal/orchestrator/executor/executor_worktree_recovery.go","apps/backend/internal/orchestrator/executor/executor_worktree_recovery_test.go","apps/backend/internal/orchestrator/executor/executor.go","apps/backend/internal/backendapp/orchestrator.go","apps/web/e2e/tests/task/agent-worktree-adoption.spec.ts"],"scenarios":[{"id":"admission-move","ac":["AC-TASKS-AGENT-WORKTREE-ADOPTION-003.8"],"owner":"03-relocate-before-resume","setup":"persist an adopted row, then move its worktree with no runtime","action":"run recovery admission","expected":"admission receives the new path; an ineligible move keeps the existing error","check":"Go service and executor tests","surfaces":[]},{"id":"resume-after-move","ac":["AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6","AC-TASKS-AGENT-WORKTREE-ADOPTION-003.8"],"owner":"03-relocate-before-resume","setup":"adopt a worktree with a pending file and stop the backend","action":"move the worktree, restart, and resume the session","expected":"the session resumes and Changes shows one group with the pending file","check":"managed Playwright","surfaces":["desktop"]}]}
```

## Verification

Most consequential failure: the session remains impossible to resume. The Playwright scenario must fail
on the baseline with the reported error.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service -run 'ReconcileMovedWorktrees' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/executor -run 'AdmitSelectedWorktreeRecovery' -count=1)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/agent-worktree-adoption.spec.ts -- --grep 'resumes after an adopted worktree moves')
bash scripts/lint-go-changed apps/backend/internal/orchestrator/executor/executor_worktree_recovery.go apps/backend/internal/orchestrator/executor/executor.go apps/backend/internal/backendapp/orchestrator.go apps/backend/internal/task/service/service_worktree_adoption.go
```

## Files likely touched

- `apps/backend/internal/task/service/service_worktree_adoption.go`
- `apps/backend/internal/orchestrator/executor/executor_worktree_recovery.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/backendapp/orchestrator.go`
- `apps/web/e2e/tests/task/agent-worktree-adoption.spec.ts`
- The Go test files named in the scenarios.

## Dependencies

Task 02.

## Risks

- `lockWorkspaceSources` is not reentrant. Confirm that none of its holders (`AddBranchToTask`, source
  attachment, adoption, detach, `createTurn`) reaches recovery admission while holding it.
- For a shared environment, use the environment owner's task ID, not the borrowing task's ID.
- An unfinished recovery claim can refer to the old path. Do not relocate rows while one exists.

## Inputs

- [Moved worktrees design](../../specs/tasks/system-design/agent-worktree-adoption.md#moved-worktrees)
- `executor_worktree_recovery.go`: `admitSelectedWorktreeRecovery`, `captureSelectedWorkspaceRecoverySnapshot`.
- `executor.go`: `SetSelectedWorktreeRecoveryAdmission`, the wiring pattern.
- `missing_checkout_recovery.go`: `inspectMissingCheckoutRegistration`, the source of the reported error.
- `agent-worktree-adoption.spec.ts`: the existing restart scenario.

## Parallelism

`sequential`

## Results

- Exported `ReconcileMovedWorktrees` on the task service; it reuses the relocation operation, skips environments with an active recovery claim, and never retires rows.
- Added the optional executor reconciler called from `admitSelectedWorktreeRecovery` only when an active adopted row's path is missing, using the environment owner task ID and reloading the environment rows before the selection snapshot.
- Wired the task service reconciler through the orchestrator service in backendapp.
- Added the Playwright scenario `resumes after an adopted worktree moves` to `tests/task/agent-worktree-adoption.spec.ts`.
- `go test -trimpath -tags fts5 ./internal/task/service -run 'ReconcileMovedWorktrees' -count=1` and `go test -trimpath -tags fts5 ./internal/orchestrator/executor -run 'AdmitSelectedWorktreeRecovery' -count=1`: passed.
- Playwright: `pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/agent-worktree-adoption.spec.ts -- --grep 'resumes after an adopted worktree moves'` passed (1 test).
