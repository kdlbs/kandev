---
id: "01-filter"
specification_version: 1
title: "Filter unsupported pushes"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-005]
acceptance_criteria: [AC-CI-VERIFY-005.1]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Task 01: Filter unsupported pushes

## Summary

Guard resolve before runner allocation. Keep all existing publisher and cleanup locks.

## In scope

Evaluate the actual YAML predicate and compare with resolve_status_target. Include the recovery paths below.

## Out of scope

No coalescing, review policy or suite edits. No live changes or hosted experiments.

## Acceptance

- Only unsupported push and previously forbidden dispatch skip allocation, signal errors remain visible.
- No write to a replacement head, pending survives ordinary updates and only trusted recovery releases it.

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
      "id": "push-guard",
      "ac": [
        "AC-CI-VERIFY-005.1"
      ],
      "owner": "01-filter",
      "setup": "Watched push, malformed signal, PR with empty associations, merge group and main/non-main dispatch",
      "action": "Evaluate the actual YAML predicate and compare with resolve_status_target",
      "expected": "Only unsupported push and previously forbidden dispatch skip allocation, signal errors remain visible",
      "check": "ci-gates_test.py test_resolver_event_matrix with raw YAML and table evaluation",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "hold-order",
      "ac": [
        "AC-CI-VERIFY-005.1"
      ],
      "owner": "01-filter",
      "setup": "Green head, failed signal, repeated PR completions, cancelled waiter and manual recovery",
      "action": "Replay permutations including stale and conflicting #6259 associations",
      "expected": "No write to a replacement head, pending survives ordinary updates and only trusted recovery releases it",
      "check": "full-ci-gate_test.py test_failed_signal_interleavings plus existing SHA lock and group tests",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

A dropped failed signal can leave an older green visible. Inspect status write order and skipped-job counts. Capture the failing fixture first, then retain passing case output,
mock API calls and observed job or status decisions for each scenario.
Use local simulated histories. Check every transition against the expected
outcome above. The separate rollout criteria in the plan govern adoption.

```bash
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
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

None.

## Risks

A dropped failed signal can leave an older green visible. Inspect status write order and skipped-job counts.

## Parallelism

sequential

## Inputs

[Reviewed candidate scheduling](../../specs/ci/system-design/review-first-verification.md)
and [acceptance criteria](../../specs/ci/requirements/review-first-verification.md).
Extend existing contract fixtures in the listed files.

## Results

```json
[
  {
    "id": "push-guard",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "42b5ab6880fb76791e16c96e58e92cd97ec216851e0f4f389721587b948fc464",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/01-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/01-ci.log": "2c4c6a316afe21bb4f673dd7d2e87428a18a8ea246ed332264b2c3a1daa92479"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-order",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "42b5ab6880fb76791e16c96e58e92cd97ec216851e0f4f389721587b948fc464",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/01-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/01-gate.log": "d909682368d74090cf82ea8d01bed81fcee9782f80caf7b1933cd9c5dbc0c9de"
    },
    "verdict": "pass"
  },
  {
    "id": "push-guard",
    "attempt": 2,
    "resolution": "Reran after the verdict matrix extended shared fixtures.",
    "revision": "661c9e0d3f + local changes",
    "digest": "85998ba6dcc765212bb01d695030522c433bae1ce432bffdbabd15692b6617dd",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-ci.log": "deaec29a6f86148c84a3122911e36e759b50315062cf26445b1aee58cf1ea9f6"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-order",
    "attempt": 2,
    "resolution": "Reran after the verdict matrix extended shared fixtures.",
    "revision": "661c9e0d3f + local changes",
    "digest": "85998ba6dcc765212bb01d695030522c433bae1ce432bffdbabd15692b6617dd",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-gate.log": "2edc64d23db7d3061ed01408ca121133bb5e282dd2c8ae11757e3eeede564875"
    },
    "verdict": "pass"
  },
  {
    "id": "push-guard",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "3fae23fcf9f87568ee9d7709dbc857c07ae60ccc95a6250882781031a7d97c12",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-ci.log": "5e5a0f8a215488a0dbef569e4016a663630082cb41e0631a99f1aeca371a5be1"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-order",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "3fae23fcf9f87568ee9d7709dbc857c07ae60ccc95a6250882781031a7d97c12",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log": "5f391d8bab6779907474d117661f71e494eca4810d8f645e62b587ad707ea1f4"
    },
    "verdict": "pass"
  },
  {
    "id": "push-guard",
    "attempt": 4,
    "revision": "661c9e0d3f + local changes",
    "digest": "fda4677bc7c4616bc72dc1236dad863e92479fdab1ab42f0d46994eb9a86f0a3",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log": "7302176e6182a60f5c58ef5e879b0d54fa0479b4e4131cca964ca93445399c47"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-order",
    "attempt": 4,
    "revision": "661c9e0d3f + local changes",
    "digest": "fda4677bc7c4616bc72dc1236dad863e92479fdab1ab42f0d46994eb9a86f0a3",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log": "c3eea2c2e973245146005d7c5cd37a5e1bd616ea64562ecfea27aee05185090c"
    },
    "verdict": "pass"
  },
  {
    "id": "push-guard",
    "attempt": 5,
    "revision": "661c9e0d3f + local changes",
    "digest": "2640739632f7fc86b6d388f82cb7224299af7844580baad19da815fa987ef0ae",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log": "0633c414f9669c4534d5f5842c95e793705e9d5f302206ad7adc2da3dd358a74"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-order",
    "attempt": 5,
    "revision": "661c9e0d3f + local changes",
    "digest": "2640739632f7fc86b6d388f82cb7224299af7844580baad19da815fa987ef0ae",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes. Unique same-repository stale association returned no target. Conflicting base and missing event-time SHA raised errors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log": "25bf6794ea9271b1f2c113a47fbc800f36dc41cecbc2372fcd7192056a429810"
    },
    "verdict": "pass"
  },
  {
    "id": "push-guard",
    "attempt": 6,
    "revision": "661c9e0d3f + local changes",
    "digest": "90708eeb7782c6af02f901ed92f22ee5da754789ba2a749c9d3959e2402a0161",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log": "5f2b5ec7720d22a26cc2ee78a8fab4e02d82475e0afffd7fc3da480db53e5048"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-order",
    "attempt": 6,
    "revision": "661c9e0d3f + local changes",
    "digest": "90708eeb7782c6af02f901ed92f22ee5da754789ba2a749c9d3959e2402a0161",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes. Unique same-repository stale association returned no target. Conflicting base and missing event-time SHA raised errors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log": "d9bbf1be5023a6abe5bde82efa79411cf5d1857c74666ba8b58d28e25c858788"
    },
    "verdict": "pass"
  },
  {
    "id": "push-guard",
    "attempt": 7,
    "revision": "PR #6269 review fixes",
    "digest": "70d03e01565e5c7b552114a29603813db9551eb1af1d324e225a54f929b06ccf",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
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
    "id": "hold-order",
    "attempt": 7,
    "revision": "PR #6269 review fixes",
    "digest": "70d03e01565e5c7b552114a29603813db9551eb1af1d324e225a54f929b06ccf",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes. Unique same-repository stale association returned no target. Conflicting base and missing event-time SHA raised errors.",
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
    "id": "push-guard",
    "attempt": 8,
    "revision": "PR #6269 independent review fixes",
    "digest": "a0c4fca2a68943b34f362b790d9a0e39ef6464f92fc2498c1c832cce477057bc",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "The original push allocated a resolver. The guarded YAML skips ordinary pushes and non-main dispatch and retains signals, PRs and groups.",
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
    "id": "hold-order",
    "attempt": 8,
    "revision": "PR #6269 independent review fixes",
    "digest": "a0c4fca2a68943b34f362b790d9a0e39ef6464f92fc2498c1c832cce477057bc",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Green became pending for four writes through repeated and cancelled events. Manual reconciliation restored success. Conflicting and stale signals added no writes. Unique same-repository stale association returned no target. Conflicting base and missing event-time SHA raised errors.",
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
