---
id: "08-failures"
specification_version: 1
title: "Disposition recurring CI failures"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-004]
acceptance_criteria: [AC-CI-VERIFY-004.3]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Order 08: Persistent CI failures

## Summary

Separate landed harness fixes, reproduced current defects and cases without
matched evidence. Do not change auth compatibility in this order.

## Acceptance

Compare exact original and current jobs on both SQLite and PostgreSQL for
binary rollback, PostgreSQL 16/18 for SSO, the harness job, and the named
Go cases. A green local contract or aggregate job is not original-path proof.

## Scenarios

```json
{"version":1,"inputs":["scripts/upgrade/run.test.mjs","scripts/upgrade/workflow-contract.test.mjs",".github/scripts/sso_test_results_test.py","scripts/lint-plan-artifacts.test.py",".github/scripts/backend-tests-workflow-contract_test.py","scripts/check-workflows.py",".github/workflows/upgrade-regression.yml",".github/workflows/sso-account-lifecycle-validation.yml",".github/workflows/lint-harness-files.yml",".github/workflows/backend-tests.yml","apps/backend/internal/auth/store/sso_schema.go","apps/backend/internal/orchestrator/low_disk_resume_dispatch_test.go","apps/backend/internal/agentctl/server/process/blocking_send_sites_test.go"],"scenarios":[{"id":"local-prerequisites","ac":["AC-CI-VERIFY-004.3"],"owner":"08-failures","setup":"Local Node and Python with workflow validation tooling","action":"Run the upgrade, SSO, harness and backend workflow contracts and validate workflow syntax","expected":"Control selection, report production requirements and missing tool handling pass locally","check":"Named local test reports and workflow syntax","surfaces":[]},{"id":"matched-hosted","ac":["AC-CI-VERIFY-004.3"],"owner":"08-failures","setup":"Exact affected job and baseline/candidate revisions with retained artifacts","action":"Compare original failure and fresh matching result for each engine, workflow and selector","expected":"The original assertion executes and passes, or the case stays open with a reproducible defect","check":"Process/report artifacts and exact Go test events","verification_kind":"hosted","prerequisites":["Auth/schema owner disposition and naturally available or separately authorized matching hosted runs"],"surfaces":[]}]}
```

## Verification

```bash
node --test scripts/upgrade/run.test.mjs scripts/upgrade/workflow-contract.test.mjs
python3 -B .github/scripts/sso_test_results_test.py
python3 -B scripts/lint-plan-artifacts.test.py
python3 -B .github/scripts/backend-tests-workflow-contract_test.py
python3 -B scripts/check-workflows.py .github/workflows/{upgrade-regression,sso-account-lifecycle-validation,lint-harness-files,backend-tests}.yml
(cd apps/backend && GOMAXPROCS=2 go test -trimpath -tags fts5 -p=2 -count=1 -v -run '^(TestLowDiskContinuationDoesNotHoldAdmissionLockDuringProviderAdmission|TestLowDiskResumeRejectsStalePressureObservation|TestLowDiskStorageStopExcludesOtherSessionKinds|TestWaitForExitParksTheExitErrorEventOnAFullChannel)$' ./internal/orchestrator ./internal/agentctl/server/process)
gh run view "${RUN_ID:?matched run}" -R kdlbs/kandev --json headSha,attempt,event,jobs
gh run view "${RUN_ID:?matched run}" -R kdlbs/kandev --job "${JOB_ID:?exact job}" --log
```

Auth/schema handoff for Carlos Florêncio (`carlosflorencio`, author of the
latest schema bump in the stack): run `51397817523`, SQLite job `158811991933`
and PostgreSQL 16.16 job `158811991796`, booted baseline `v0.110.0`
(`a7cdfb9b4da941f5ae7008bbde3943a733da85f0`) and candidate
`4efb6ccd6a166360bf316dbe23032caff7367c14` successfully. After candidate
boot, the restarted baseline rejected schema version 2 on both engines.
The current stack writes schema version 3, so a current upgrade pass cannot
replace a matched v2 rollback disposition. Confirm whether the supported
contract promises binary-only rollback across this migration and, if not,
which documented data restore procedure owns recovery. Keep unknown versions
rejected. For any supported binary-only path, prove that the restarted
baseline starts and the original personal-token continuity assertion runs on
both engines.

## Resume

```json
{"progress":"Hosted main passed the harness guard and all four named Go cases. The parent stack passed the historical SSO upgrade and report step on PG16/18. Desktop rollback still fails on SQLite and PostgreSQL with schema v3; the fix is owned by separate Team SSO work.","files":"Workflow and named Go test inputs above; no auth or SSO changes in this follow-up.","evidence":"Main upgrade run 51933748311, backend run 51933748144, harness run 51933748146, and parent SSO run 51900063214.","remaining":"Passing evidence for the original binary rollback test on both engines after the external fix.","next":"Consume the external verification when available; leave the test and auth code unchanged here."}
```

## Results

```json
[{"id":"local-prerequisites","attempt":1,"observed":"2026-12-26","revision":"6bd3e3b8fea6083c8a77771dc49d51be2d044833","digest":"2c85cf79202ac46a8dc3cda7feacde7895dcee704aef68a10ba83e2d1a09a5a2","verdict":"pass","evidence":["docs/plans/review-first-ci-follow-up/evidence/2026-12-26-review-local-checks.md"],"sha256":{"docs/plans/review-first-ci-follow-up/evidence/2026-12-26-review-local-checks.md":"305e35ac8fbc17ecb1219e6ea0dea002618ff467104f478b31272b36a4750f78"}}]
```

- Landed harness changes: the SSO workflow no longer requires `rg` and
  explicitly checks the upgrade report; the plan-artifact test checks
  `always_run` statically when `pre-commit` is absent. The local contracts
  pass. These changes do not prove the historical control compiles or that
  PostgreSQL 16/18 produce the required reports on current hosted inputs.
- The stacked low-disk continuation fixture now seeds a running executor,
  addressing the missing-executor setup seen historically. The process-exit
  test waits for observed subprocess exit before starting its channel-release
  timing assertion. All four named Go tests passed locally, including the
  `office_task` subtest (darwin/arm64, Go 1.26.0, `fts5`, no race detector).
  Keep the original hosted paths open.
- The binary rollback remains an owner decision and an original-path
  evidence gap. Local workflow contracts do not run the rollback binaries.
- The local contracts also passed after rebasing onto `2d07ee808d`
  (6 upgrade, 42 SSO result, 4 plan-artifact, and 34 backend contract
  tests, plus workflow syntax). The [main harness run](https://github.com/kdlbs/kandev/actions/runs/51933748146/job/160568469951)
  passed the exact `Test plan artifact guard` step and the harness job.
- The [main upgrade run](https://github.com/kdlbs/kandev/actions/runs/51933748311)
  failed the exact binary rollback case on both desktop engines. The
  restarted baseline process rejected **schema v3** on SQLite and PostgreSQL
  (artifacts `17907033684` and `17906374788`); the personal-token assertion
  could not run. This reproduces the failure mode on the new schema, not
  the historical v2 input. The public [downgrade instructions](../../public/operations.md)
  describe restoring a verified pre-upgrade backup for incompatible schema
  changes; the auth/schema owner still needs to confirm which contract the
  auth migration and its rollback rehearsal should enforce.
- The [main backend run](https://github.com/kdlbs/kandev/actions/runs/51933748144)
  passed all four named selectors in the JSON test events. Artifact
  `17907400858` contains the process-exit test; `17907500721` contains all
  three low-disk tests, including `office_task`. These are test-level
  passes, not an inference from the aggregate check.
- The [parent-stack SSO run](https://github.com/kdlbs/kandev/actions/runs/51900063214)
  passed `Run pinned historical upgrade matrix` and `Upload SSO validation
  evidence` in all ten PostgreSQL jobs (orders 01–05 on 16 and 18). The
  upgrade step runs `TestSSOUpgradeCompatibility` and fails if its report is
  absent or invalid. Retained artifacts `17895811465` (01/16) and
  `17896005969` (03/18) also contain the report and exact passing JSON test
  events. The tested merge revision `8fb09f8e` and deployed `2d07ee80`
  have identical SSO workflow, result checker, auth, and `backendapp`
  trees. This is post-fix hosted evidence for the historical SSO paths,
  not a push run on `main` or proof of the separate binary rollback.
- The rollback fix is owned by separate Team SSO work. This order retains
  the failure evidence without changing auth, SSO, or the rollback test.
