---
id: "01-match"
specification_version: 1
title: Match fork runs by head branch
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-CI-VERIFY-002]
acceptance_criteria: [AC-CI-VERIFY-002.4]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Match fork runs by head branch

## Summary

Count a fork PR's workflow runs in Full CI Gate and publish when they finish.

## In scope

Run matching and PR lookup in full-ci-gate.py and their tests.

## Out of scope

Obsolete-run cancellation and observation, fork approval and workflow review.

## Acceptance

- A fork PR with passing evidence gets a green gate.
- No run counts when the branch lookup returns none, several, another PR or
  another commit.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".github/scripts/full-ci-gate.py", ".github/scripts/full-ci-gate_test.py"],
  "scenarios": [
    {"id":"fork-match","owner":"01-match","ac":["AC-CI-VERIFY-002.4"],"risk":"high","cadence":"early","setup":"A fork run with no linked PR and an empty commit lookup, as GitHub returns them","action":"Match with one, none, repeated, other-number and moved-head results, then reconcile a fully passing fork PR","expected":"Only the exact current PR matches and its gate succeeds","check":"full-ci-gate_test.py test_fork_runs_link_through_the_open_head_branch and test_fork_pull_request_reaches_a_green_gate","surfaces":[]}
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

## Dependencies

None.

## Risks

A loose match would let one PR's runs count for another.

## Parallelism

sequential

## Inputs

REQ-CI-VERIFY-002 and the review-first design.

## Results

```json
[
  {
    "id": "fork-match",
    "attempt": 1,
    "revision": "cfe6b9455 plus the uncommitted change",
    "digest": "9ffd5ec83c07d654f7f79504064aad4bf42d261f0f8d9ea6017847bd5f6e9f58",
    "resolution": "nonvisual",
    "observed": "RED before the change, then 120 gate tests pass. Read-only run on fork PR 6276 counted its passed checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/fork-gate.E4l5dG/gate",
      "/root/.cache/kdev-control/runs/fork-gate.E4l5dG/contract"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/fork-gate.E4l5dG/gate": "bd102ba3e829490864fd194f25cf0fff0a0eef01209f523d4dbab0ed78b9eb0f",
      "/root/.cache/kdev-control/runs/fork-gate.E4l5dG/contract": "231f4a2efd495c85006c260b91515becef96c29f24e028ff2b1bb1ad171bc099"
    },
    "verdict": "pass"
  }
]
```
