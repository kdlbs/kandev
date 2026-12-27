---
id: "01-exemption"
specification_version: 1
title: Exempt repository branches from workflow approval
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-CI-VERIFY-002]
acceptance_criteria: [AC-CI-VERIFY-002.3]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Exempt repository branches from workflow approval

## Summary

Let a person's repository-branch PR pass the gate without a second reviewer.

## In scope

The approval condition in full-ci-gate.py, its test and operator guidance.

## Out of scope

Other gate checks, workflow files and rulesets.

## Acceptance

- Fork and bot PRs that change workflows still need approval.
- A current change request still blocks every PR.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".github/scripts/full-ci-gate.py", ".github/scripts/full-ci-gate_test.py", "GITHUB-OPERATIONS.md"],
  "scenarios": [
    {"id":"approval-scope","owner":"01-exemption","ac":["AC-CI-VERIFY-002.3"],"risk":"high","cadence":"early","setup":"A workflow change from a repository branch, a fork, a bot and an unknown author","action":"Evaluate the workflow review decision with and without a change request","expected":"Only a person's repository branch without a change request needs no approval","check":"full-ci-gate_test.py test_only_a_persons_repository_branch_needs_no_workflow_approval","surfaces":[]}
  ]
}
```

## Verification

```bash
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
git diff --check
```

## Files likely touched

- `.github/scripts/full-ci-gate.py` and `full-ci-gate_test.py`
- `GITHUB-OPERATIONS.md`

## Dependencies

None.

## Risks

A wrong repository comparison would trust fork workflows.

## Parallelism

sequential

## Inputs

REQ-CI-VERIFY-002 and the review-first design.

## Results

```json
[
  {
    "id": "approval-scope",
    "attempt": 1,
    "revision": "489b08b2b plus the uncommitted change",
    "digest": "151c874dbd7319b5023310fe16d9029741ba851dc870fe2831d56ed1514a0a53",
    "resolution": "nonvisual",
    "observed": "RED before the change, then 117 gate tests pass: only a person opening from a repository branch needs no approval, and a change request still blocks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-exempt.VK0F4x/gate",
      "/root/.cache/kdev-control/runs/review-exempt.VK0F4x/contract"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-exempt.VK0F4x/gate": "56eccb0b6542b1be2402b71c5b53805bd7e4a15dc722f384083a2ad5bc9b8f12",
      "/root/.cache/kdev-control/runs/review-exempt.VK0F4x/contract": "355d49a7e65364fdfc0b691e7d7c799291b0d5b3225d3abe2241dbd1b3c0a408"
    },
    "verdict": "pass"
  }
]
```
