---
id: "01-upgrade-moves"
title: "Wait for task reconciliation before upgrade moves"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-UPGRADE-REGRESSION-003
acceptance_criteria:
  - AC-PLATFORM-UPGRADE-REGRESSION-003.1
  - AC-PLATFORM-UPGRADE-REGRESSION-003.3
system_design:
  - ../../specs/platform/system-design/release-upgrade-regression.md
---

# Wait for task reconciliation before upgrade moves

## Summary

The [PostgreSQL baseline seed](https://github.com/kdlbs/kandev/actions/runs/49494398261/job/152374460226) started its move at approximately 08:30:34.994 UTC. The task changed from `IN_PROGRESS` to `REVIEW` during that request, which ended at 08:30:35.026 with HTTP 409. The [SQLite candidate](https://github.com/kdlbs/kandev/actions/runs/49427723698/job/152149998352) recorded the same transition just before rejecting the resumed task move.

## In scope

In `apps/web/e2e/helpers/upgrade-api.ts`, add a helper for these fixture moves. After existing turn checks, use bounded Playwright polling of `api.getTask(taskId)` until the task reaches `REVIEW` on the expected source step. Include the task and step in timeout diagnostics. Invoke `api.moveTask` once outside the poll. Use this at both moves in each of `seedUpgrade` and `exerciseUpgradeLifecycle`.

## Out of scope

Keep the human move admission check, mock response counts, session checks and sibling behavior. Do not retry writes or change recovery semantics.

## Acceptance

- A waiting session paired with an in-progress task cannot trigger a premature move. Failure to reconcile remains visible.
- Both profile switches and final moves preserve session counts, identity, completion and restart assertions. A genuine move conflict fails immediately.

## Verification

Run the runner checks locally. After merge, inspect the main push run for the merged commit. Use the dispatch only if an additional run is needed.

```bash
node --test scripts/upgrade/*.test.mjs
gh workflow run upgrade-regression.yml --ref main -f baseline=latest
```

In `apps/web/e2e/tests/upgrade/release-upgrade.spec.ts`, verify baseline seed provenance and preserved completed history (.1), then the stop, resume, profile change, completion and second boot in “executes old and new task lifecycles after upgrade” (.3). Require PostgreSQL and SQLite desktop runs and the SQLite mobile seed to pass. Inspect backend logs for move failures. The full rehearsal runs only on main in Actions.

## Files likely touched

- `apps/web/e2e/helpers/upgrade-api.ts`
- `apps/web/e2e/helpers/upgrade-seed.ts`
- `apps/web/e2e/helpers/upgrade-lifecycle.ts`

## Dependencies

None.

## Risks

A generic turn wait would also affect historical and sibling sessions. Limit the new condition to the four moves.

## Results

On top of `80782bb21f18`, both seed moves and both candidate moves now wait for the source step and task state. The new `apps/web/e2e/helpers/upgrade-api.test.ts` failed before the helper existed. It now covers a delayed state change, a mismatched step, and a single rejected move. From `apps/web`, `pnpm exec vitest run e2e/helpers/upgrade-api.test.ts e2e/helpers/upgrade-oracle.test.ts` passed all nine tests. All fifteen runner checks passed.

## Resume

After merge, check the main push run for the merged revision. Confirm .1 and .3 using the steps above before marking the work order done. The CI-only rehearsal cannot run on a PR branch.

### Diagnostic evidence

At `80782bb21f18`, a temporary repository test in `apps/backend/internal/task/repository/sqlite` exercised `UpdateTaskWithWorkflowStepAdmissionAndStateWithCompletionAdmission` with the human move scope on PostgreSQL 16 and SQLite. Read a task in `IN_PROGRESS`, commit an independent update to `REVIEW` in the same step, then submit the stale admission. Both returned `ErrWorkflowChangeConflict` and preserved the original step. Taking the snapshot after reconciliation succeeded on both and persisted the target step. This isolates the state check without sleeps or a schema upgrade.

The probe passed with `go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^TestReproUpgradeMove$' -v -count=1` from `apps/backend` and an isolated PostgreSQL DSN. The probe and disposable database were removed. All 15 local upgrade runner checks passed on the same revision. The CI-only lifecycle scenarios remain pending.
