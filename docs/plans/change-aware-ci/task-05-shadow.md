---
id: "05-shadow"
specification_version: 1
title: "Compare proposed coverage with full outcomes"
status: done
wave: 3
depends_on: ["01-impact", "02-dependencies", "03-shards", "04-reuse"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.2
  - AC-PLATFORM-CI-PERFORMANCE-013.5
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Task 05 · Compare proposed coverage with full outcomes

## Summary

Wire proposals to existing change, build and report jobs without changing execution in shadow mode. Verify the behavior with controlled inputs before using it downstream.

## In scope

Wire proposals to existing change, build and report jobs without changing execution in shadow mode. Join full results by candidate, project, case and attempt. Extend the efficiency report and job summaries with actual versus projected costs and cache observations. Record per-rule promotion eligibility.

## Out of scope

No live activation, runner purchases, permission changes or assertion removal.

## Acceptance

- Report each gap, unknown costs and separate delays, block incomplete or missed rules.
- Both execute the full applicable inventory once, with projections labelled separately.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/ci-impact.py",
    ".github/scripts/ci-impact_test.py",
    ".github/scripts/ci-impact.json",
    ".github/scripts/ci-test-only-changes.py",
    ".github/scripts/changed-paths.py",
    ".github/scripts/ci-dependencies.py",
    ".github/scripts/ci-dependencies_test.py",
    ".github/scripts/ci-web-dependencies.mjs",
    ".github/scripts/ci-web-dependencies.test.mjs",
    "apps/web/e2e/scripts/plan-shards.ts",
    "apps/web/e2e/scripts/plan-shards.test.ts",
    "apps/web/e2e/scripts/native-catalog.ts",
    "apps/web/e2e/scripts/e2e-timings.ts",
    "apps/web/e2e/scripts/run-planned-shard.ts",
    "apps/web/e2e/scripts/run-planned-shard.test.ts",
    "apps/web/e2e/scripts/retry-summary.ts",
    "apps/web/e2e/scripts/retry-summary.test.ts",
    ".github/scripts/ci-reuse.py",
    ".github/scripts/ci-reuse_test.py",
    ".github/scripts/go-cache-identity.mjs",
    ".github/scripts/go-cache-identity.test.mjs",
    ".github/actions/cache-go/action.yml",
    ".github/scripts/ci-efficiency.py",
    ".github/scripts/ci-efficiency_test.py",
    ".github/scripts/ci-shadow.py",
    ".github/scripts/ci-shadow_test.py",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml"
  ],
  "scenarios": [
    {
      "id": "compare",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.2"
      ],
      "owner": "05-shadow",
      "setup": "Replay full job data with a missed indirect failure, flaky recovery, cancellation and missing cache size",
      "action": "Compare shadow plans against actual events and an independent complete control",
      "expected": "Report each gap, unknown costs and separate delays, block incomplete or missed rules",
      "check": ".github/scripts/ci-shadow_test.py / test_shadow_miss via Verification block. Retain sanitized output and exit status.",
      "surfaces": [],
      "cadence": "integrated",
      "verification_kind": "simulated"
    },
    {
      "id": "shadow",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.2",
        "AC-PLATFORM-CI-PERFORMANCE-013.5"
      ],
      "owner": "05-shadow",
      "setup": "Use identical draft and ready events with a narrow plan",
      "action": "Replay workflow conditions and inspect emitted matrices and summaries",
      "expected": "Both execute the full applicable inventory once, with projections labelled separately",
      "check": ".github/scripts/ci-shadow_test.py / test_shadow_workflow via Verification block. Retain sanitized output and exit status.",
      "surfaces": [],
      "cadence": "integrated",
      "verification_kind": "simulated"
    }
  ]
}
```

## Verification

A cancelled job can look like zero misses. Delete its result and verify the report refuses promotion. Run from the repository root after the workspace setup in the plan.
Keep before and after inventories with the scenario output. This boundary is nonvisual.

```bash
set -e
python3 .github/scripts/ci-shadow_test.py
python3 .github/scripts/ci-efficiency_test.py
```

## Files likely touched

- `.github/scripts/ci-efficiency.py`
- `.github/scripts/ci-efficiency_test.py`
- `.github/scripts/ci-shadow.py`
- `.github/scripts/ci-shadow_test.py`
- `.github/workflows/backend-tests.yml`
- `.github/workflows/frontend-tests.yml`
- `.github/workflows/e2e-tests.yml`

## Dependencies

01-impact, 02-dependencies, 03-shards, 04-reuse

## Risks

A cancelled job can look like zero misses. Delete its result and verify the report refuses promotion.

## Parallelism

Sequential by default.

## Inputs

Use the linked requirement, design and scenario inputs. Extend existing fixtures first.

## Results

Missing workflow wiring and incomplete comparison failed first. Full and partial outcome fixtures now distinguish skips, failures and retry recoveries.

```json
[
  {
    "id": "compare",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "97a002b4ef3a7c38e6c3154a141e005e16d4330bcf8493f75c69c9b2228af27c",
    "observed": ".github/scripts/ci-shadow_test.py / test_shadow_miss passed. Report each gap, unknown costs and separate delays, block incomplete or missed rules",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/05.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/05.txt": "924847f5b8224a9a3b03abe586e364026c595568ac8509d1fdb3b8c3b98c0826"
    },
    "verdict": "pass"
  },
  {
    "id": "shadow",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "97a002b4ef3a7c38e6c3154a141e005e16d4330bcf8493f75c69c9b2228af27c",
    "observed": ".github/scripts/ci-shadow_test.py / test_shadow_workflow passed. Both execute the full applicable inventory once, with projections labelled separately",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/05.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/05.txt": "924847f5b8224a9a3b03abe586e364026c595568ac8509d1fdb3b8c3b98c0826"
    },
    "verdict": "pass"
  },
  {
    "id": "compare",
    "attempt": 2,
    "revision": "c79f135be1 + working tree",
    "digest": "d4a8a6d9f90c156d3076e9e9cce3bf1de7313bd7cdcf1a2cc374449676a29002",
    "resolution": "Rechecked after correcting storage consumer classification, skip handling and report ordering.",
    "observed": "Declared skips were reported separately. Missing, interrupted, duplicate and adverse excluded results blocked eligibility. A simulated failed report job kept complete results ineligible.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/05-review.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/05-review.txt": "9e02e662fc60b7ef0c17c5561de83f9bd47421152dd2c300a487aad9346b8236"
    },
    "verdict": "pass"
  },
  {
    "id": "shadow",
    "attempt": 2,
    "revision": "c79f135be1 + working tree",
    "digest": "d4a8a6d9f90c156d3076e9e9cce3bf1de7313bd7cdcf1a2cc374449676a29002",
    "resolution": "Rechecked after correcting storage consumer classification, skip handling and report ordering.",
    "observed": "Both configured leaves resolved to shadow in the checkout. The workflow contract places comparison after report merge and gate validation and before diagnostics upload.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/05-review.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/05-review.txt": "9e02e662fc60b7ef0c17c5561de83f9bd47421152dd2c300a487aad9346b8236"
    },
    "verdict": "pass"
  }
]
```
