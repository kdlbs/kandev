---
id: "01-skip-mobile-e2e"
specification_version: 1
title: "Skip mobile E2E on backend-only pull requests"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-MOBILE-E2E-SELECTION-001
acceptance_criteria:
  - AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.1
  - AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.2
  - AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.3
  - AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.4
system_design:
  - ../../specs/platform/system-design/ci-mobile-e2e-selection.md
---

# Task 01: Skip mobile E2E on backend-only pull requests

## Summary

The mobile project was 509 of 1279 E2E test minutes in full run 53078457858.

## In scope

- Classify the pull request diff and filter mobile projects from planning.

## Out of scope

- Mobile specs, shard counts, retries and other events.

## Acceptance

1. AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.1 to .4 hold.

## Scenarios

```json
{"version":1,"inputs":[".github/scripts/ci-mobile-selection.py",".github/scripts/ci-mobile-selection_test.py",".github/workflows/e2e-tests.yml",".github/workflows/lint-action-pinning.yml",".github/scripts/full-ci-gate.py","apps/web/e2e/scripts/plan-shards.ts","apps/web/e2e/scripts/plan-shards.test.ts","apps/web/e2e/scripts/native-catalog.ts","docs/public/testing.md"],"scenarios":[{"id":"classification","ac":["AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.1","AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.2"],"owner":"01-skip-mobile-e2e","setup":"fixture merge candidates","action":"classify each change and event","expected":"skip only for verified backend-only pull requests","check":"python3 .github/scripts/ci-mobile-selection_test.py","surfaces":[]},{"id":"planning","ac":["AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.3","AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.4"],"owner":"01-skip-mobile-e2e","setup":"repository E2E catalog","action":"plan shards with and without mobile","expected":"only mobile cases with a scheduled desktop twin are removed","check":"cd apps/web && npx vitest run e2e/scripts/plan-shards.test.ts","surfaces":[]}]}
```

## Verification

Run from the repository root:

```bash
python3 .github/scripts/ci-mobile-selection_test.py
(cd apps/web && npx vitest run e2e/scripts)
python3 .github/scripts/e2e-tests-workflow-contract_test.py
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/full-ci-gate_test.py
python3 scripts/plan.py validate docs/plans/mobile-e2e-selection
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `.github/workflows/e2e-tests.yml`, `.github/scripts/` and `apps/web/e2e/scripts/`.

## Results

Planning the repository catalog with count estimates:

| Normal cohort | Tests | Predicted seconds |
|---|---|---|
| With mobile | 6158 | 61580 |
| Duplicated mobile skipped | 4578 | 45780 |

The 54 auth tests stay in both plans. The desktop `auth` project is not in the CI
catalog, so their mobile specs are their only scheduled coverage there.
Container units were identical. Of the last 80 merged pull requests, 12 (15%)
qualify. Ten earlier backend-only full runs under a looser classification had one
mobile-only failure, two subscriptions panel cases that also failed on `main`
run 53047881315. Ten runs are a small sample.
