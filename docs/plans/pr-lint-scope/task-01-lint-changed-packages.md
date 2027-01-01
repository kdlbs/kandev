---
id: "01-lint-changed-packages"
title: "Lint changed packages on pull requests"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GO-PRE-COMMIT-LINT-001
acceptance_criteria:
  - AC-PLATFORM-GO-PRE-COMMIT-LINT-001.7
system_design:
  - ../../specs/platform/system-design/go-pre-commit-lint.md
---

# Task 01: Lint changed packages on pull requests

## Summary

Loading all backend packages dominates the hosted lint step. Findings are already
limited to changed lines, so pull requests analyze only changed packages.

## In scope

- Select changed packages on `pull_request`, including renames and deletions.
- Keep full-backend lint for other events and for lint configuration changes.
- Cover the selection with the backend lint workflow contract test.

## Out of scope

- Linter rules, limits, caches, the plugin SDK lint step and local lint commands.

## Acceptance

1. AC-PLATFORM-GO-PRE-COMMIT-LINT-001.7 holds for each event type.
2. A pull request without Go package changes skips the step successfully.
3. A hosted pull-request run records the lint step duration.

## Verification

Run from the repository root:

```bash
node --test scripts/backend-lint-workflow.test.mjs
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/full-ci-gate_test.py
python3 scripts/verification-tools.test.py
```

## Files likely touched

- `.github/workflows/backend-tests.yml` and `.github/scripts/full-ci-gate.py`.
- `scripts/backend-lint-workflow.test.mjs` and `scripts/verification-tools.test.py`.

## Results

Local checks passed. The step script ran with golangci-lint 2.9.0 on commits
`dfd5135640` (6 packages) and `be1a9a9fdf` (a large change with deleted files),
both reporting no issues.

Hosted [job 164332936376](https://github.com/kdlbs/kandev/actions/runs/53068223978/job/164332936376)
linted `internal/orchestrator` in 115 s. Twelve successful unscoped pull-request
runs sampled the same day took 703-973 s, median about 886 s.
