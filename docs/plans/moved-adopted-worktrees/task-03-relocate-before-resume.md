---
id: "03-relocate-before-resume"
specification_version: 1
title: "Relocate moved worktrees before resume"
status: done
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
{"version":1,"inputs":[".changelog/pr-6593.json","apps/backend/internal/orchestrator/executor_ownership.go","apps/backend/internal/orchestrator/executor/executor_environment_reuse.go","apps/backend/internal/orchestrator/executor/executor_interaction.go","apps/backend/internal/orchestrator/executor/executor_resume.go","apps/backend/internal/orchestrator/executor/executor_worktree_recovery.go","apps/backend/internal/orchestrator/executor/executor_worktree_recovery_test.go","apps/backend/internal/orchestrator/executor/executor.go","apps/backend/internal/backendapp/orchestrator.go","apps/web/e2e/tests/task/agent-worktree-adoption.spec.ts","apps/backend/internal/task/service/service_worktree_relocation.go","apps/backend/internal/task/service/service_worktree_relocation_test.go"],"scenarios":[{"id":"admission-move","ac":["AC-TASKS-AGENT-WORKTREE-ADOPTION-003.8"],"owner":"03-relocate-before-resume","setup":"persist an adopted row, then move its worktree with no runtime","action":"run recovery admission","expected":"admission receives the new path; an ineligible move keeps the existing error","check":"Go service and executor tests","surfaces":[]},{"id":"resume-after-move","ac":["AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6","AC-TASKS-AGENT-WORKTREE-ADOPTION-003.8"],"owner":"03-relocate-before-resume","setup":"adopt a worktree with a pending file and stop the backend","action":"move the worktree, restart, and resume the session","expected":"the session resumes and Changes shows one group with the pending file","check":"managed Playwright","surfaces":["desktop"]}]}
```

## Verification

Most consequential failure: the session remains impossible to resume. The Playwright scenario must fail
on the baseline with the reported error.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service -run 'ReconcileMovedWorktrees' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/executor -run 'AdmitSelectedWorktreeRecovery' -count=1)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/agent-worktree-adoption.spec.ts -- --grep 'resumes after an adopted worktree moves')
bash scripts/lint-go-changed apps/backend/internal/orchestrator/executor/executor_worktree_recovery.go apps/backend/internal/orchestrator/executor/executor_environment_reuse.go apps/backend/internal/orchestrator/executor/executor_interaction.go apps/backend/internal/orchestrator/executor/executor_resume.go apps/backend/internal/orchestrator/executor/executor.go apps/backend/internal/backendapp/orchestrator.go apps/backend/internal/task/service/service_worktree_relocation.go
```

## Files likely touched

- `apps/backend/internal/task/service/service_worktree_relocation.go`
- `apps/backend/internal/orchestrator/executor/executor_worktree_recovery.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_reuse.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction.go`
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

```json
[
  {
    "id": "admission-move",
    "attempt": 1,
    "revision": "PR #6593 head fb49f840ee plus the QA fixes committed with this record",
    "digest": "475f22e8e90b888998bc26f78698ca7be7dbef66ac8901d7923b767d3132296a",
    "observed": "Admission received the relocated path. An ineligible move left the rows unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/moved-worktrees-qa/service.log",
      "~/.cache/kdev-control/runs/moved-worktrees-qa/admission.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/moved-worktrees-qa/service.log": "9be478bf39d6f59262c8acffa2971da674defd0f1eeee244557019288e837844",
      "~/.cache/kdev-control/runs/moved-worktrees-qa/admission.log": "7d07af51e7439f655589bb0e718aa415a377fe2f73998172eef6ff57522e07f8"
    },
    "verdict": "pass"
  },
  {
    "id": "resume-after-move",
    "attempt": 1,
    "revision": "PR #6593 head fb49f840ee plus the QA fixes committed with this record",
    "digest": "475f22e8e90b888998bc26f78698ca7be7dbef66ac8901d7923b767d3132296a",
    "observed": "After a move while the backend was stopped, the session resumed and Changes showed one fix-b group with worktree-change.txt.",
    "evidence": [
      "~/.cache/kdev-control/runs/moved-worktrees-qa/e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/moved-worktrees-qa/e2e.log": "4776672af5bb4a75e4814ddd671331900c9174573f20e4dc33d6f7f0be5f064e",
      "~/.cache/kdev-control/runs/moved-worktrees-qa/changes-after-move.jpeg": "d76c6400230034509cedff1df93a7d96121938e234b2eb3b3ace6c2a8a19a884"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/moved-worktrees-qa/changes-after-move.jpeg",
        "simplicity": "One repository group, no added control or copy.",
        "simplicity_verdict": "pass",
        "visual": "The group label, row and counts match the existing Changes layout at the default desktop size.",
        "visual_verdict": "pass"
      }
    }
  }
]
```

- Exported `ReconcileMovedWorktrees` on the task service; it reuses the relocation operation, skips environments with an active recovery claim, and never retires rows.
- Added the optional executor reconciler called from `admitSelectedWorktreeRecovery` only when an active adopted row's path is missing, using the environment owner task ID and reloading the environment rows before the selection snapshot.
- Wired the task service reconciler through the orchestrator service in backendapp.
- Added the Playwright scenario `resumes after an adopted worktree moves` to `tests/task/agent-worktree-adoption.spec.ts`.
- `go test -trimpath -tags fts5 ./internal/task/service -run 'ReconcileMovedWorktrees' -count=1` and `go test -trimpath -tags fts5 ./internal/orchestrator/executor -run 'AdmitSelectedWorktreeRecovery' -count=1`: passed.
- Playwright: `pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/agent-worktree-adoption.spec.ts -- --grep 'resumes after an adopted worktree moves'` passed (1 test).
- Relocation during admission also resynchronizes the prepared launch request's workspace-relative
  paths before reuse and persistence, so a move between request preparation and admission cannot
  write the old relative path back over the relocated environment row.
