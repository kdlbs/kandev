---
id: "06-refresh"
specification_version: 1
title: "Protect ordinary completion delivery during bursts"
status: done
wave: 2
depends_on: ["01-filter"]
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-006]
acceptance_criteria: [AC-CI-VERIFY-006.3]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Task 06: Protect ordinary completion delivery during bursts

## Summary

Lock in the safe scheduling boundary with an offline event replay and raw workflow assertions. Keep independent resolution on the current platform.

## In scope

Keep the shared queue: max publisher. Model pending-only replacement before allocation. Include cancellation after replacement with no further arrivals. Preserve the push guard.

## Out of scope

No active or pending replacement in production without a separately reviewed proof of identity and durable successor delivery. No live cancellation, dispatch or settings changes.

## Acceptance

- Any unverified key retains independent scheduling and critical events never enter an ordinary replacement lane.
- Replay exposes the lost wakeup, production preserves all supported events and the failed hold survives until trusted recovery.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/full-ci-gate.yml",
    ".github/workflows/full-ci-review-signal.yml",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/scripts/ci-gates_test.py"
  ],
  "scenarios": [
    {
      "id": "resolver-identity",
      "ac": [
        "AC-CI-VERIFY-006.3"
      ],
      "owner": "06-refresh",
      "setup": "Identical outer SHA, different PRs and forks, empty or multiple associations, changed base, missing tested merge, retry and group events",
      "action": "Evaluate pre-allocation keys for all permutations including a complete hypothetical upstream identity",
      "expected": "Any unverified key retains independent scheduling and critical events never enter an ordinary replacement lane",
      "check": "ci-gates_test.py test_resolver_identity_table checks production guards against the offline model",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "lost-refresh",
      "ac": [
        "AC-CI-VERIFY-006.3"
      ],
      "owner": "06-refresh",
      "setup": "Prior green, burst of ordinary successes and cancellations, last pending waiter cancelled, failed signal, delayed older success and manual repair",
      "action": "Compare independent resolution with pending replacement and inject failure between final read and write",
      "expected": "Replay exposes the lost wakeup, production preserves all supported events and the failed hold survives until trusted recovery",
      "check": "full-ci-gate_test.py test_refresh_burst compares ordered writes, final state and surviving resolver IDs",
      "surfaces": [],
      "risk": "standard",
      "cadence": "integrated"
    }
  ]
}
```

## Verification

A shared default key can erase a critical invalidation. Compare each input with the independent event oracle and reject any dropped update. Run the named cases using local fixtures. Save the first
failure and passing transcript with the observed calls, job eligibility
and status sequence. Compare against the expected outcomes above.

```bash
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/full-ci-gate_test.py
actionlint .github/workflows/full-ci-gate.yml .github/workflows/full-ci-review-signal.yml
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows
git diff --check
```

## Files likely touched

- `.github/workflows/full-ci-gate.yml`
- `.github/workflows/full-ci-review-signal.yml`
- `.github/scripts/full-ci-gate.py`
- `.github/scripts/full-ci-gate_test.py`
- `.github/scripts/ci-gates_test.py`

## Dependencies

01-filter.

## Risks

A shared default key can erase a critical invalidation. Compare each input with the independent event oracle and reject any dropped update.

## Parallelism

sequential

## Inputs

[Queue relief and cancellation safety](../../specs/ci/system-design/review-first-verification.md)
and [queue requirements](../../specs/ci/requirements/review-first-verification.md).
Use existing workflow contract and fake API fixtures.

## Results

```json
[
  {
    "id": "resolver-identity",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "6e248d7086abf6cf4e735d4275a2791294f64d7b4009acc1138a2e9e4ee427a7",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Only the hypothetical verified tuple qualified. Production retains independent resolution.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log": "7302176e6182a60f5c58ef5e879b0d54fa0479b4e4131cca964ca93445399c47"
    },
    "verdict": "pass"
  },
  {
    "id": "lost-refresh",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "6e248d7086abf6cf4e735d4275a2791294f64d7b4009acc1138a2e9e4ee427a7",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Replacing the pending waiter lost the last refresh. Independent publication recovered and preserved a failed signal until manual repair.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log": "c3eea2c2e973245146005d7c5cd37a5e1bd616ea64562ecfea27aee05185090c"
    },
    "verdict": "pass"
  },
  {
    "id": "resolver-identity",
    "attempt": 2,
    "revision": "661c9e0d3f + local changes",
    "digest": "d8b72e893ac74e04b49e52e9df76286f2e57dfd9bf90566dcf2010ebab2b829d",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Only the hypothetical verified tuple qualified. Production retains independent resolution.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log": "0633c414f9669c4534d5f5842c95e793705e9d5f302206ad7adc2da3dd358a74"
    },
    "verdict": "pass"
  },
  {
    "id": "lost-refresh",
    "attempt": 2,
    "revision": "661c9e0d3f + local changes",
    "digest": "d8b72e893ac74e04b49e52e9df76286f2e57dfd9bf90566dcf2010ebab2b829d",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Replacing the pending waiter lost the last refresh. Independent publication recovered and preserved a failed signal until manual repair.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log": "25bf6794ea9271b1f2c113a47fbc800f36dc41cecbc2372fcd7192056a429810"
    },
    "verdict": "pass"
  },
  {
    "id": "resolver-identity",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "d8412d3af478bde13a180ebff4c15fa5f4c7d09b0418c84292ebbe8e5f971d69",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Only the hypothetical verified tuple qualified. Production retains independent resolution.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log": "5f2b5ec7720d22a26cc2ee78a8fab4e02d82475e0afffd7fc3da480db53e5048"
    },
    "verdict": "pass"
  },
  {
    "id": "lost-refresh",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "d8412d3af478bde13a180ebff4c15fa5f4c7d09b0418c84292ebbe8e5f971d69",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Replacing the pending waiter lost the last refresh. Independent publication recovered and preserved a failed signal until manual repair.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log": "d9bbf1be5023a6abe5bde82efa79411cf5d1857c74666ba8b58d28e25c858788"
    },
    "verdict": "pass"
  },
  {
    "id": "resolver-identity",
    "attempt": 4,
    "revision": "PR #6269 review fixes",
    "digest": "4024c98d4c87648476a14fc2bff3cb191c5318c7b3cb2125533002796d6b783a",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "Only the hypothetical verified tuple qualified. Production retains independent resolution.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log": "51391ba421f9030eac85695ab9125ffe3ed97977c43675ce0e169222e6a02a1e",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log": "79a3715b255dc97dd5378e239a3ff037d1e96f46d5076dd05cbdf47453ba91a6"
    },
    "verdict": "pass"
  },
  {
    "id": "lost-refresh",
    "attempt": 4,
    "revision": "PR #6269 review fixes",
    "digest": "4024c98d4c87648476a14fc2bff3cb191c5318c7b3cb2125533002796d6b783a",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "Replacing the pending waiter lost the last refresh. Independent publication recovered and preserved a failed signal until manual repair.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log": "51391ba421f9030eac85695ab9125ffe3ed97977c43675ce0e169222e6a02a1e",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log": "79a3715b255dc97dd5378e239a3ff037d1e96f46d5076dd05cbdf47453ba91a6"
    },
    "verdict": "pass"
  },
  {
    "id": "resolver-identity",
    "attempt": 5,
    "revision": "PR #6269 independent review fixes",
    "digest": "66f08ec6d75cd518da03be2ad41585f4977378d5f6b9a78003fa2fba0e23d430",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Only the hypothetical verified tuple qualified. Production retains independent resolution.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log": "c8e8785c2c89a00441f1b2dbe6dd564a510d4ecea521da9739fa653b59690fdc",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log": "17d9e9a13b385e467b6ca4ffca69e70d2a4e5bafd7fba5bd10473bcf84f7fc9d"
    },
    "verdict": "pass"
  },
  {
    "id": "lost-refresh",
    "attempt": 5,
    "revision": "PR #6269 independent review fixes",
    "digest": "66f08ec6d75cd518da03be2ad41585f4977378d5f6b9a78003fa2fba0e23d430",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Replacing the pending waiter lost the last refresh. Independent publication recovered and preserved a failed signal until manual repair.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log": "c8e8785c2c89a00441f1b2dbe6dd564a510d4ecea521da9739fa653b59690fdc",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log": "17d9e9a13b385e467b6ca4ffca69e70d2a4e5bafd7fba5bd10473bcf84f7fc9d"
    },
    "verdict": "pass"
  }
]
```
