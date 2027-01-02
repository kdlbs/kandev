---
id: "01-nightly-and-coverage"
specification_version: 1
title: "Nightly run and coverage check"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-NIGHTLY-COVERAGE-001
  - REQ-PLATFORM-CI-NIGHTLY-COVERAGE-002
acceptance_criteria:
  - AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.1
  - AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.2
  - AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.3
  - AC-PLATFORM-CI-NIGHTLY-COVERAGE-002.1
  - AC-PLATFORM-CI-NIGHTLY-COVERAGE-002.2
system_design:
  - ../../specs/platform/system-design/ci-nightly-coverage.md
---

# Task 01: Nightly run and coverage check

## Summary

Most completed `main` runs are cancelled, so no run reliably covers everything.

## In scope

- Nightly workflow, schedule base commits, failure issue and coverage check.

## Out of scope

- Running the excluded Playwright specs or Postgres packages.

## Acceptance

1. AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.1 to 002.2 hold.

## Scenarios

```json
{"version":1,"inputs":[".github/workflows/nightly-ci.yml",".github/workflows/frontend-tests.yml",".github/workflows/e2e-tests.yml",".github/workflows/sso-account-lifecycle-validation.yml",".github/scripts/lint-action-pinning.py",".github/scripts/full-ci-gate_test.py",".github/scripts/ci-gates_test.py",".github/workflows/backend-tests.yml",".github/workflows/lint-action-pinning.yml",".github/scripts/nightly-report.py",".github/scripts/nightly-report_test.py",".github/scripts/ci-coverage-check.py",".github/scripts/ci-coverage-check_test.py",".github/scripts/full-ci-gate.py"],"scenarios":[{"id":"report","ac":["AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.2","AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.3"],"owner":"01-nightly-and-coverage","setup":"fake GitHub CLI","action":"report passing and failing runs","expected":"one open issue, never closed automatically","check":"python3 .github/scripts/nightly-report_test.py","surfaces":[]},{"id":"workflow","ac":["AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.1"],"owner":"01-nightly-and-coverage","setup":"repository workflows","action":"read the nightly workflow and base selectors","expected":"schedule, four full-suite calls and shared base selection","check":"python3 .github/scripts/nightly-report_test.py","surfaces":[]},{"id":"coverage","ac":["AC-PLATFORM-CI-NIGHTLY-COVERAGE-002.1","AC-PLATFORM-CI-NIGHTLY-COVERAGE-002.2"],"owner":"01-nightly-and-coverage","setup":"fixture trees and the repository","action":"check coverage","expected":"unlisted and stale entries fail","check":"python3 .github/scripts/ci-coverage-check_test.py","surfaces":[]}]}
```

## Verification

Run from the repository root:

```bash
python3 .github/scripts/nightly-report_test.py
python3 .github/scripts/ci-coverage-check_test.py
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
python3 scripts/plan.py validate docs/plans/nightly-ci
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `.github/workflows/`, `.github/scripts/` and `Makefile`.

## Results

Local runs passed: `nightly-report_test.py`, `ci-coverage-check_test.py`, the
coverage check, `full-ci-gate_test.py`, `ci-gates_test.py`,
`lint-action-pinning.py` and the documentation checks. A dry run of Prettier and
both frontend ratchets against the 48-hour base was clean. Full CI passed on the
first revision after one E2E shard re-run.

Not run: backend lint against the 48-hour base, and the scheduled workflow
itself, which needs `main`. Next: run `Nightly CI` by hand after merge.

At the time of writing, 18 packages with Postgres tests and most of the
Playwright `auth` project were recorded as exclusions.
