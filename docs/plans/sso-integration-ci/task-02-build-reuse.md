---
id: "02-build-reuse"
specification_version: 1
title: "Give SSO jobs the whole runner and a faster disposable database"
status: pending
wave: 2
depends_on: ["01-baseline"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-SSO-001
acceptance_criteria:
  - AC-CI-SSO-001.2
system_design:
  - ../../specs/ci/system-design/sso-integration-verification.md
---

# Task 02 – Give SSO jobs the whole runner and a faster disposable database

## Summary

Remove the SSO jobs' CPU and build limits and turn off durability on their disposable PostgreSQL. The [local measurement](local-measurements.md) rejected executable reuse between jobs.

## In scope

The SSO workflow and its contract tests.

## Out of scope

Executable reuse, harness changes, other workflows' limits.

## Acceptance

- No SSO job sets `GOMAXPROCS`. `-p=1` remains only on multi-package commands.
- Both database jobs disable durability before any test on PostgreSQL 16 and 18.
- Upgrade results stay strict: ten cells and unchanged checker.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/scripts/ci-gates_test.py"
  ],
  "scenarios": [
    {
      "id": "compile-and-transfer-break-even",
      "ac": [
        "AC-CI-SSO-001.2"
      ],
      "owner": "02-build-reuse",
      "setup": "Isolated order 04 runs on a capped local VM.",
      "action": "Compare compile limits, prebuilt helpers and database durability, and run the workflow contract tests.",
      "expected": "Retained changes shorten the run with all ten cells passing. Contract tests reject a CPU limit or a missing durability step.",
      "check": "local-measurements.md and ci-gates_test.py.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/ci-gates_test.py
python3 scripts/check-workflows.py .github/workflows/sso-account-lifecycle-validation.yml
zizmor .github/workflows/sso-account-lifecycle-validation.yml
```

## Files likely touched

- `.github/workflows/sso-account-lifecycle-validation.yml`
- `.github/scripts/ci-gates_test.py`

## Dependencies

`01-baseline`

## Risks

Hosted runners may run out of memory with parallel builds, or gain less from the database settings than the local VM.

## Parallelism

`sequential`

## Inputs

- Paired CI requirements and design, and the local measurements.

## Results

Pending.
