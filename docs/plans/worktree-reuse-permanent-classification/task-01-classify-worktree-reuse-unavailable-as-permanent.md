---
id: "01-classify-worktree-reuse-unavailable-as-permanent"
title: "Classify worktree reuse-unavailable as permanent"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKTREE-REUSE-PERMANENT-001
acceptance_criteria:
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.1
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.2
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.3
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.4
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.5
system_design:
  - ../../specs/tasks/system-design/worktree-reuse-permanent-classification.md
---

# Task 01: Classify worktree reuse-unavailable as permanent

## Summary

Classify confirmed reuse refusals as permanent. Keep inconclusive workspace
inspections retryable. Fail the exact Office replay claim before clearing its
deferred launch.

## In scope

- Add the existing task-model permanent marker to confirmed worktree and
  repository refusals. Preserve the reuse and branch recovery error identities.
- Keep database, Git, and filesystem inspection causes retryable.
- Update the ceiling, executor, and Office failure classifiers.
- Settle a bound Office run by its exact replay session and claim timestamp.
- Retain regressions for permanent refusals, temporary failures, and the
  synchronous failure after session binding.

## Exclusions

- Do not change retry limits, backoff, or notification behavior.
- Do not fix existing CI failures owned by the contributor.

## Implementation acceptance

- Confirmed refusals use the existing permanent marker. The raw reuse error
  identity alone keeps the existing retry path.
- The executor preserves retry recovery actions for inconclusive inspections.
- Office marks a bound run failed before the orchestrator removes its matching
  deferral. A successor claim remains unchanged.
- Temporary failures preserve their underlying error causes.

## Likely files

- `apps/backend/internal/worktree/errors.go`
- `apps/backend/internal/worktree/manager_lifecycle.go`
- `apps/backend/internal/worktree/missing_checkout_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/env_preparer_local.go`
- `apps/backend/internal/orchestrator/ceiling_replay_result.go`
- `apps/backend/internal/orchestrator/executor/launch_failure.go`
- `apps/backend/internal/office/service/retry.go`
- `apps/backend/internal/office/service/ceiling_deferred_settlement.go`
- `apps/backend/internal/office/repository/sqlite/run_routing.go`

## Verification

From the repository root:

```sh
cd apps/backend && go test ./internal/worktree ./internal/agent/runtime/lifecycle ./internal/office/repository/sqlite ./internal/office/service ./internal/orchestrator ./internal/orchestrator/executor
```

The focused package test command was not run because the PR review
instructions prohibit local test runs. The required commit hooks passed:
harness lint, documentation catalog validation, architecture lint,
specification lint, `gofmt`, and changed-package Go lint. The pull request's
existing CI failures remain with the contributor.

## Result

Implemented the marker distinction and exact Office claim settlement. Added
focused regression tests for wrapped permanent refusals, retryable inspection
failures, retained recovery actions, successor claims, and failed replay
cleanup. Formatted changed Go files. Local tests were not run.
