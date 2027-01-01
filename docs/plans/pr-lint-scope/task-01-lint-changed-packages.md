---
id: "01-lint-changed-packages"
specification_version: 1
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
- Add the `e2e`-tagged packages, which no other pull-request job compiles.
- Keep full-backend lint for other events and for lint configuration or module changes.
- Cover the selection with the backend lint workflow contract test.

## Out of scope

- Linter rules, limits, caches, the plugin SDK lint step and local lint commands.

## Acceptance

1. AC-PLATFORM-GO-PRE-COMMIT-LINT-001.7 holds for each event type.
2. A pull request with no Go, lint configuration or module changes skips the step.
3. A hosted pull-request run records the lint step duration.

## Scenarios

```json
{"version":1,"inputs":[".github/workflows/backend-tests.yml","scripts/backend-lint-workflow.test.mjs","apps/backend/internal/agentctl/server/adapter/e2e/harness.go",".github/scripts/full-ci-gate.py","Makefile","docs/plans/go-pre-commit-lint/plan.md","docs/public/testing.md","scripts/verification-tools.test.py"],"scenarios":[{"id":"package-selection","ac":["AC-PLATFORM-GO-PRE-COMMIT-LINT-001.7"],"owner":"01-lint-changed-packages","setup":"fixture repository with a recording linter","action":"run the workflow lint step per event and change type","expected":"changed and tagged packages on pull requests, ./... otherwise","check":"node --test scripts/backend-lint-workflow.test.mjs","surfaces":[]},{"id":"harness-break","ac":["AC-PLATFORM-GO-PRE-COMMIT-LINT-001.7"],"owner":"01-lint-changed-packages","setup":"rename a config function the e2e harness calls, leaving the harness unchanged","action":"run the lint step with golangci-lint 2.9.0","expected":"typecheck failure in the harness","check":"inspect the exit status and diagnostics","surfaces":[]}]}
```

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

The step script also ran with golangci-lint 2.9.0 on commits `dfd5135640`
(6 packages) and `be1a9a9fdf` (a large change with deleted files), before the
tagged packages were added; both reported no issues.

Hosted [job 164332936376](https://github.com/kdlbs/kandev/actions/runs/53068223978/job/164332936376)
linted `internal/orchestrator` alone in 115 s, also before that addition. Twelve
successful unscoped pull-request runs sampled the same day took 703-973 s,
median about 886 s.

```json
[{"id": "package-selection", "attempt": 1, "revision": "961b15de3b", "digest": "b8e3309add4072066a039cb24fe2b9bc7f4185c3d36cb48961000c4a0d313adc", "observed": "4 tests passed", "evidence": ["/home/worker/.cache/kdev-control/runs/pr-lint-scope/selection.log"], "sha256": {"/home/worker/.cache/kdev-control/runs/pr-lint-scope/selection.log": "c7cd283371d8e5f4a12396fd8737a9a13e575d4c7d141e7087e91a14d11d7f61"}, "verdict": "pass"}, {"id": "harness-break", "attempt": 1, "revision": "961b15de3b", "digest": "b8e3309add4072066a039cb24fe2b9bc7f4185c3d36cb48961000c4a0d313adc", "observed": "exit 1, undefined: config.CollectAgentEnv in harness.go (typecheck)", "evidence": ["/home/worker/.cache/kdev-control/runs/pr-lint-scope/harness.log"], "sha256": {"/home/worker/.cache/kdev-control/runs/pr-lint-scope/harness.log": "fb9ec5e6b128204a7f8a1de1eaf3d033729a7c7f2699c32e626f449777fa7d37"}, "verdict": "pass"}, {"id": "package-selection", "attempt": 2, "revision": "d1b621db51", "digest": "c20a3dc67304b5a6b0db76511a74126bae198035bd92f22e7a0a62062575ca05", "observed": "4 tests passed", "evidence": ["/home/worker/.cache/kdev-control/runs/pr-lint-scope/selection-2.log"], "sha256": {"/home/worker/.cache/kdev-control/runs/pr-lint-scope/selection-2.log": "5c0abf190868be7b88f5922feed68aa20bbf16f64333454af3beb53a91f3e9c5"}, "verdict": "pass", "resolution": "Attempt 1 passed; rerun after declaring every changed file as an input."}, {"id": "harness-break", "attempt": 2, "revision": "d1b621db51", "digest": "c20a3dc67304b5a6b0db76511a74126bae198035bd92f22e7a0a62062575ca05", "observed": "exit 1, undefined: config.CollectAgentEnv in harness.go (typecheck)", "evidence": ["/home/worker/.cache/kdev-control/runs/pr-lint-scope/harness-2.log"], "sha256": {"/home/worker/.cache/kdev-control/runs/pr-lint-scope/harness-2.log": "fb9ec5e6b128204a7f8a1de1eaf3d033729a7c7f2699c32e626f449777fa7d37"}, "verdict": "pass", "resolution": "Attempt 1 passed; rerun after declaring every changed file as an input."}]
```
