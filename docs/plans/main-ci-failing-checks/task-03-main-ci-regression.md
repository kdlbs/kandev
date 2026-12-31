---
id: "03-main-ci-regression"
specification_version: 1
title: "Verify the main CI candidate"
status: in_progress
wave: 2
depends_on:
  - "01-remote-estimates-footer-alignment"
  - "02-retry-only-e2e-reliability"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-E2E-DURATION-AWARE-SHARDING-002
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.6
  - AC-PLATFORM-REMOTE-CONTINUITY-005.8
  - AC-PLATFORM-E2E-DURATION-AWARE-SHARDING-002.3
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/platform/system-design/e2e-duration-aware-sharding.md
---

# Task 03: Verify the main CI candidate

## Summary

Verify the focused footer and retry-only repairs and required main CI workflows on one exact candidate SHA after work orders 01 and 02 pass their no-retry checks.

## In scope

- Reconcile the current main run's nine retry-only cases with the 15 retry-only cases from run 52929706072.
- Confirm Backend Tests, Frontend Tests, E2E Tests, Release upgrade regression, and required lint checks on one candidate SHA.
- Record exact run IDs, job outcomes, and remaining retry-only failures.

## Out of scope

- Treating in-progress, skipped, or cancelled jobs as passed.
- Fixing unrelated one-off failures without recurrence or focused reproduction.

## Acceptance

- The footer alignment and retry-only E2E focused cases pass with retries disabled.
- All required workflows pass on the same candidate SHA.
- Any recurring or still-failing E2E cases are identified with their test and shard evidence; no flaky case is called fixed based only on retry success.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/cmd/mock-agent/copilot_skill_budget_fixture.go","apps/backend/cmd/mock-agent/copilot_skill_budget_fixture_test.go","apps/web/components/task-create-dialog-host-setup-action.tsx","apps/web/e2e/helpers/automatic-recovery-owner.ts","apps/web/e2e/tests/chat/copilot-skill-budget-warning-helpers.ts","apps/web/e2e/tests/chat/copilot-skill-budget-warning.spec.ts","apps/web/e2e/tests/ssh/cleanup-reconciliation.spec.ts","apps/web/e2e/tests/task/remote-01-estimates.spec.ts","docs/plans/main-ci-failing-checks/plan.md","docs/plans/main-ci-failing-checks/task-01-remote-estimates-footer-alignment.md","docs/plans/main-ci-failing-checks/task-02-retry-only-e2e-reliability.md","docs/specs/platform/requirements/e2e-duration-aware-sharding.md","docs/specs/platform/requirements/remote-executor-continuity.md","docs/specs/platform/system-design/e2e-duration-aware-sharding.md","docs/specs/platform/system-design/remote-executor-continuity.md"],"scenarios":[{"id":"main-ci-candidate","ac":["AC-PLATFORM-REMOTE-CONTINUITY-005.6","AC-PLATFORM-REMOTE-CONTINUITY-005.8","AC-PLATFORM-E2E-DURATION-AWARE-SHARDING-002.3"],"owner":"03-main-ci-regression","phase":"delivery","blocking_gate":"delivery","verification_kind":"hosted","prerequisites":["Open PR with current head SHA and complete required CI suite"],"approval":{"scope":"delivery","approved_by":"user","rationale":"The user explicitly requested PR publication followed by a 15-minute wait and PR fixup, which requires hosted candidate CI."},"setup":"Use one PR candidate SHA after work orders 01 and 02 pass focused local checks.","action":"Inspect required CI workflows, job results, retries, and artifacts for the exact current PR head.","expected":"Backend Tests, Frontend Tests, E2E Tests, Release upgrade regression, and required lint checks pass on the same SHA; the repaired tests have no retry-only results and any remaining failures have exact trace evidence.","check":"python3 scripts/plan.py ci-evidence docs/plans/main-ci-failing-checks --pr \\\"$MAIN_CI_FIX_PR\\\"; gh run list --repo kdlbs/kandev --commit \\\"$MAIN_CI_FIX_SHA\\\" --json databaseId,name,status,conclusion,url","surfaces":[]}]}
```

## Verification

Inspect workflow job details and logs for the exact candidate SHA after all runs complete. The current-main baseline is not a substitute for the repair-candidate evidence.

```bash
python3 scripts/plan.py ci-evidence docs/plans/main-ci-failing-checks --pr "$MAIN_CI_FIX_PR"
gh run list --repo kdlbs/kandev --commit "$MAIN_CI_FIX_SHA" --json databaseId,name,status,conclusion,url
```

## Files likely touched

- The plan and the work-order files for tasks 01 and 02.
- CI evidence records for the exact candidate SHA.

## Dependencies

01-remote-estimates-footer-alignment, 02-retry-only-e2e-reliability

## Risks

- E2E is long-running; do not mark the integrated scenario complete from a partial run.
- A retry-only test can still identify a real reliability issue. Preserve the initial failure and verify any repaired test with retries disabled.

## Parallelism

sequential

## Inputs

- Focused E2E results from work orders 01 and 02.
- GitHub Actions results for one candidate SHA.
- Final retry summary for main E2E run 52957682766, including all nine retry-only cases.

## Results

- 2026-12-31: Rechecked current `origin/main` at `7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2`. The latest actual `E2E Tests` workflow is still run 52957682766 and remains failed at `E2E Tests Passed`; its only final test failure is the persistent recovery-estimate footer alignment assertion. Newer `Full CI Gate` status runs did not execute the full E2E suite.
- Candidate verification is pending the PR head and hosted CI. Do not mark this order complete until exact-head required workflows and retry diagnostics are reconciled.

## Resume

```json
{"progress":"Local targeted checks are recorded; no repair candidate exists until the authorized PR is published.","files":"docs/plans/main-ci-failing-checks/plan.md; docs/plans/main-ci-failing-checks/task-02-retry-only-e2e-reliability.md","evidence":"/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31","remaining":"Collect the exact PR-head required workflows, test retry summary, and any actionable review findings.","next":"Wait 15 minutes after PR creation, then run PR fixup and update the exact-head CI evidence."}
```
