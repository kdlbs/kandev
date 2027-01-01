---
created: 2026-12-26
status: implemented
requirements:
  - REQ-PLATFORM-UPGRADE-REGRESSION-001
  - REQ-PLATFORM-UPGRADE-REGRESSION-002
  - REQ-PLATFORM-UPGRADE-REGRESSION-003
system_design:
  - ../../specs/platform/system-design/release-upgrade-regression.md
legacy_specs: []
---

# Restore release upgrade summary coverage

The SQLite desktop job in [run 52003282251](https://github.com/kdlbs/kandev/actions/runs/52003282251/job/160792010287) stopped at the Node harness checks after [#6270](https://github.com/kdlbs/kandev/pull/6270). The runner and Playwright spec require four desktop scenarios. The summary test still synthesizes three, so the renderer correctly lists rollback as unrun. Two assertions fail, while the all-pass fixture still passes its partial `3 passed` assertion.

Platform owns the release-evidence contract. Reuse its [requirements](../../specs/platform/requirements/release-upgrade-regression.md) and [system design](../../specs/platform/system-design/release-upgrade-regression.md). The existing [Auth rollback requirement](../../specs/auth/requirements/sso-binary-rollback.md) remains the contract for the binary sequence and same-database credential and data preservation.

## Scope and approach

Repair the synthetic report fixtures and assertions in `scripts/upgrade/summary.test.mjs` as one work order. Exercise four desktop titles, exact status counts and explicit rollback omission. Preserve the one-scenario SQLite mobile result. `renderSummary` already reads the required titles from the runner and reports absent cases. `assertComplete` remains the fail-closed acceptance gate.

The real Playwright rollback case continues to use published Stable → candidate → same Stable → same candidate on one database per engine, with the original PAT and logged-in session and persisted reads and writes across those switches. The implementation scope excludes runner, renderer, workflow and browser-fixture edits, Team SSO performance, schema work, and deployment. Analysis ended at the plan checkpoint, and implementation followed the user's later authorization.

## Work orders

- [x] [Task 01 — Align summary test fixtures with required scenarios](task-01-align-summary-fixtures.md)

## Verification

The [work order](task-01-align-summary-fixtures.md#verification) specifies the exact Node check and expected output. The live rehearsal is independently verified on the existing main-only workflow after the fix reaches main. Use each job's actual named Playwright result and acceptance step for SQLite desktop, PostgreSQL desktop and SQLite mobile. A green mobile job exercises the phone path only.

## Analysis evidence

On Node 24.19.0, using the frozen workspace dependencies in a fresh disposable checkout, the CI Node command produced 13 passed and 2 failed at both `19ee3d1c976d` and upstream `7ca90f46b3a7`. The two failures were the mixed-status test and the Actions summary append test. They reported `1 failed, 1 skipped, 2 not run` and `1 passed, 1 failed, 1 not run, 1 skipped`, respectively. The positive test silently accepted `3 passed, 1 not run`.

The remaining harness checks, which the original SQLite desktop job never reached, passed independently on the checked main. Vitest passed 15 tests, and scoped Oxlint, both shell syntax checks, 11 action-pinning tests, the documentation catalog and specification lint passed. An omission probe confirmed that the renderer lists rollback as unrun and the runner rejects that report.

Run 52003282251 acquired Stable `v0.110.0` for `19ee3d1c976d`. The [PostgreSQL desktop job](https://github.com/kdlbs/kandev/actions/runs/52003282251/job/160792010275) accepted all four scenarios, including PAT rollback. The [SQLite mobile job](https://github.com/kdlbs/kandev/actions/runs/52003282251/job/160792010307) accepted its one scenario. The [SQLite desktop rehearsal](https://github.com/kdlbs/kandev/actions/runs/52003282251/job/160792010287) never ran, so SQLite PAT rollback has no live verdict from this run. The [SQLite desktop job on checked main](https://github.com/kdlbs/kandev/actions/runs/52004977094/job/160795668443) reproduced the two harness failures and skipped its rehearsal. The other jobs on that later run were still rehearsing at the checkpoint.

The fixture path history, the diff from #6270 to the checked main, and open PR searches yielded no upstream correction before the plan was drafted.
