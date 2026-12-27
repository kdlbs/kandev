---
id: "03-suite-layout"
specification_version: 1
title: "Retire intermediate upgrade matrices and rebalance the suite"
status: pending
wave: 3
depends_on: ["01-baseline"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-SSO-001
  - REQ-CI-SSO-002
acceptance_criteria:
  - AC-CI-SSO-001.1
  - AC-CI-SSO-002.1
  - AC-CI-SSO-002.2
system_design:
  - ../../specs/ci/system-design/sso-integration-verification.md
---

# Task 03 – Retire intermediate upgrade matrices and rebalance the suite

## Summary

Feed exact evidence into the existing SSO verdict. Run PostgreSQL 19 only and drop the recovery commands' major restriction. Move the order 04 persistence guards to the prerequisite job. Checker self-tests stay where they are: they take about a second and their logs are retained evidence. Remove the order 02 and 03 historical upgrade matrices from CI, per the [coverage comparison](upgrade-coverage-comparison.md). A new run of either needs a local harness run or a workflow change. Orders 01, 04 and 05 stay automatic. Every matrix invocation continues to require exactly ten cells. Move measured independent serial tails only where critical-path savings outweigh additional runner demand.

## In scope

Orders 01–05, the upgrade baseline flag, preflight checker tests, critical tails, all current engine-dependent and negative scenarios, workflow contract tests and path parity. Coordinate the shared input freeze with Order 06 and #6269 before modifying either executable path.

## Out of scope

Any cell-count switch (Task 05), auth product behavior, Order 06 changes without its owner, and release-upgrade summary tests.

## Acceptance

- Orders 02 and 03 run no historical upgrade matrix and keep their recovery and grant tests. Order 02 recovery builds its own pinned prior helper.
- Require all ten cells in each upgrade job, plus exact distinct specialized checks and browser layouts. Reject missing, skipped, duplicate, stale and wrong-major evidence.
- Preserve normal and reusable admission and trusted publisher isolation. Review a proposed split against peak runners, allocation delay, and runner minutes before retaining it.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/workflows/full-ci.yml",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    "apps/backend/internal/launcher/maintenance_auth_recovery_run.go",
    "apps/backend/internal/launcher/maintenance_sso_postgres.go",
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/scripts/sso_editor_clock_overlay_test.py",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_ordinary_profiles_test.go",
    "apps/backend/internal/backendapp/sso_binary_rollback_test.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go"
  ],
  "scenarios": [
    {
      "id": "strict-results-on-the-planned-matrix",
      "ac": [
        "AC-CI-SSO-002.1",
        "AC-CI-SSO-002.2"
      ],
      "owner": "03-suite-layout",
      "setup": "Expected three upgrade jobs, two test-only jobs and retained upgrade, focused, rollback and browser evidence shapes.",
      "action": "Check a complete set, then remove, duplicate or alter one major, cell, test action or comparator checkpoint. Test a valid older successful report on partial rerun and reject ambiguous receipts.",
      "expected": "Only exact results from the required scopes confer a verdict. All specialized jobs and existing controls remain necessary. Every upgrade job keeps ten cells with fresh targets per cell; Order 02/03 jobs run no upgrade matrix. A missing eligible upgrade or partial cell set blocks the verdict.",
      "check": "Run the ten-cell checks in sso_test_results_test.py and the matrix, baseline and verdict contracts in ci-gates_test.py.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "review-first-admission-and-isolation",
      "ac": [
        "AC-CI-SSO-001.1"
      ],
      "owner": "03-suite-layout",
      "setup": "Same-repository and fork events for direct review-first, fresh label, stale/duplicate label, unknown impact, legacy, manual and reusable full runs.",
      "action": "Replay job conditions, verify matched Full CI output and workflow path parity, and inspect token/cache/artifact scopes.",
      "expected": "No heavy jobs for routine review-first or unadmitted requests. Existing coverage and positive verdict required when applicable. Cancelled, failed, missing and stale evidence cannot produce full success.",
      "check": "Run full-ci-admission.test.cjs, ci-gates_test.py, full-ci-gate_test.py, action pinning and workflow security checks.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/sso_test_results_test.py
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/sso_editor_clock_overlay_test.py
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/ci-gates_test.py
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/full-ci-gate_test.py
node --test .github/scripts/full-ci-admission.test.cjs
python3 .github/scripts/lint-action-pinning_test.py
python3 scripts/check-workflows.py .github/workflows/sso-account-lifecycle-validation.yml .github/workflows/full-ci.yml
zizmor .github/workflows
git diff --check
```

Exercise exact checker expectations for `upgrade`, `prerequisite-focused`, `unit-grants`, `refresh`, `access-ui`, `upgrade-negative-05`, `dsn-only`, `recovery`, `auth` and `access-ui-browser`. The real no-match invocation must still be rejected. Confirm `TestProductionSSOModeAcceptsLegacyAndRefusesActive` has all six exact SQLite/PG auth-version leaves and that the PG-only order 02 negative remains an explicit expected root skip. Any executable input added to the SSO path filter needs matching coverage in `SSO_PATHS`.

## Files likely touched

- `.github/workflows/sso-account-lifecycle-validation.yml`
- `apps/backend/internal/backendapp/sso_upgrade_prior_helper_test.go`
- `.github/workflows/full-ci.yml`
- `.github/scripts/full-ci-admission.cjs`
- `.github/scripts/full-ci-admission.test.cjs`
- `.github/scripts/ci-gates_test.py`
- `.github/scripts/full-ci-gate.py`
- `.github/scripts/full-ci-gate_test.py`
- `apps/backend/internal/launcher/maintenance_auth_recovery_run.go`
- `apps/backend/internal/launcher/maintenance_sso_postgres.go`
- `docs/public/authentication.md`
- `.github/scripts/sso-test-results.py`
- `.github/scripts/sso_test_results_test.py`
- `.github/scripts/sso_editor_clock_overlay_test.py`
- `apps/backend/internal/backendapp/sso_upgrade_cells_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_comparison_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_ordinary_profiles_test.go`
- `apps/backend/internal/backendapp/sso_binary_rollback_test.go`
- `apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go`

## Dependencies

`01-baseline`

## Risks

A zero-exit Go command can select no test. A matrix result of success can conceal a missing or misidentified receipt. The raw reusable gate and strict reports cover different parts of this risk.

## Parallelism

`sequential`

## Inputs

- Paired CI requirements and design, baseline and comparison procedure in the manifest, and implementation files above.

## Results

Pending.
