---
id: "01-pr-docs-coverage"
specification_version: 1
title: "Cover the label-only PR verification delivery"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-CI-PR-DOCS-001
acceptance_criteria:
  - AC-CI-PR-DOCS-001.3
  - AC-CI-PR-DOCS-001.4
  - AC-CI-PR-DOCS-001.6
system_design:
  - ../../specs/ci/system-design/pull-request-documentation-coverage.md
---

# Task 01: Cover the label-only PR verification delivery

## Summary

Add a changed work order and sibling plan for the routing and waiter changes
in PR 6346. The documentation coverage evaluator treats scripts/pr-await and
its shell regression file as triggering paths, then validates this package
against the existing PR documentation coverage design and requirement.

## Acceptance

- The PR diff contains a nonempty work order with a sibling plan link.
- The work order references a current requirement, acceptance criteria and
  system design present at the exact PR head.
- The changed scripts/pr-await paths are listed in scope and the local
  evaluator selects this work order with status covered.
- Structural coverage is recorded without claiming semantic completeness or
  requiring unrelated design files in this PR.

## Scenarios

```json
{"version":1,"inputs":[".agents/skills/feature-workflow/references/ci.md",".agents/skills/pr-fixup/references/waiting.md",".github/scripts/backend-tests-workflow-contract_test.py",".github/scripts/ci-gates_test.py",".github/scripts/e2e-tests-workflow-contract_test.py",".github/scripts/frontend-tests-workflow-contract_test.py",".github/scripts/full-ci-gate.py",".github/scripts/full-ci-gate_test.py",".github/scripts/pr-docs-git.test.cjs",".github/scripts/pr-docs-workflow-contract_test.py",".github/scripts/pr-docs.cjs",".github/scripts/pr-docs.test.cjs",".github/workflows/backend-tests.yml",".github/workflows/e2e-tests.yml",".github/workflows/frontend-tests.yml",".github/workflows/full-ci-gate.yml",".github/workflows/full-ci.yml",".github/workflows/pr-docs.yml",".github/workflows/sso-account-lifecycle-validation.yml","GITHUB-OPERATIONS.md","docs/public/contributing.md","docs/specs/ci/requirements/pull-request-documentation-coverage.md","docs/specs/ci/system-design/pull-request-documentation-coverage.md","scripts/pr-await","scripts/pr-await.test.sh"],"scenarios":[{"id":"pr-docs-coverage-work-order","ac":["AC-CI-PR-DOCS-001.3","AC-CI-PR-DOCS-001.4","AC-CI-PR-DOCS-001.6"],"owner":"01-pr-docs-coverage","risk":"high","cadence":"early","setup":"Include the current label-only PR delivery diff, with scripts/pr-await and its shell regression as the nonexempt triggering paths, plus a changed work order and sibling plan referencing the existing documentation coverage contracts.","action":"Run PR documentation coverage tests and evaluate the exact changed path list with the new work order, plan, requirements and design loaded as bounded content.","expected":"The changed work order is selected for the triggering paths, its current references are accepted, and the result is covered without an override.","check":"node --test .github/scripts/pr-docs-git.test.cjs .github/scripts/pr-docs.test.cjs; python3 .github/scripts/pr-docs-workflow-contract_test.py","surfaces":[]}]}
```

## Verification

```bash
node --test .github/scripts/pr-docs-git.test.cjs .github/scripts/pr-docs.test.cjs
python3 .github/scripts/pr-docs-workflow-contract_test.py
```

## Files likely touched

- `.agents/skills/feature-workflow/references/ci.md`
- `.agents/skills/pr-fixup/references/waiting.md`
- `.github/scripts/backend-tests-workflow-contract_test.py`
- `.github/scripts/ci-gates_test.py`
- `.github/scripts/e2e-tests-workflow-contract_test.py`
- `.github/scripts/frontend-tests-workflow-contract_test.py`
- `.github/scripts/full-ci-gate.py`
- `.github/scripts/full-ci-gate_test.py`
- `.github/workflows/backend-tests.yml`
- `.github/workflows/e2e-tests.yml`
- `.github/workflows/frontend-tests.yml`
- `.github/workflows/full-ci-gate.yml`
- `.github/workflows/full-ci.yml`
- `.github/workflows/sso-account-lifecycle-validation.yml`
- `GITHUB-OPERATIONS.md`
- `docs/public/contributing.md`
- `scripts/pr-await`
- `scripts/pr-await.test.sh`
- `docs/plans/label-only-pr-ci-delivery/plan.md`
- `docs/plans/label-only-pr-ci-delivery/task-01-pr-docs-coverage.md`

## Results

```json
[{"id":"pr-docs-coverage-work-order","attempt":1,"revision":"ce6003fc3bbc1a46699c30d0be9a9b362a474719+working-tree","digest":"d1d8ea44d3ee636cc734dc59febb554e9d2a468965e51097a1e3e6d7b3c59da3","observed":"The exact PR changed-path simulation classified scripts/pr-await and scripts/pr-await.test.sh as the two triggering paths, selected this work order, and accepted its plan, design and requirement references. PR documentation tests passed 120 cases and workflow contract tests passed 8.","evidence":["~/.cache/kdev-control/runs/label-only-pr-ci-20261228-final-review/pr-docs-coverage-local.json","~/.cache/kdev-control/runs/label-only-pr-ci-20261228-final-review/pr-docs-tests.txt","~/.cache/kdev-control/runs/label-only-pr-ci-20261228-final-review/pr-docs-contract.txt"],"sha256":{"~/.cache/kdev-control/runs/label-only-pr-ci-20261228-final-review/pr-docs-coverage-local.json":"7a05cda2ad2016b63293167543cb13a48e599b9d3ebe8a8a28bcec32a963f457","~/.cache/kdev-control/runs/label-only-pr-ci-20261228-final-review/pr-docs-tests.txt":"325de5556e87649386a12f37142af9add471f268bb705a5e51b3961c4c95cebd","~/.cache/kdev-control/runs/label-only-pr-ci-20261228-final-review/pr-docs-contract.txt":"75ff54e727b57e4bd7b88956ed0c92c4b9a416e6f0976707e8fb54aa385ac0bd"},"verdict":"pass"}]
```
