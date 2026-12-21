---
id: "03-shards"
specification_version: 1
title: "Size and verify selected E2E manifests"
status: done
wave: 2
depends_on: ["01-impact"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.3
  - AC-PLATFORM-CI-PERFORMANCE-013.5
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Task 03 · Size and verify selected E2E manifests

## Summary

Extend createShardPlan and validateShardManifest to partition the selected subset of discoverTestCatalog. Verify the behavior with controlled inputs before using it downstream.

## In scope

Extend createShardPlan and validateShardManifest to partition the selected subset of discoverTestCatalog. Carry identity and counts through execution and retry summaries. Preserve full mode and one-worker isolation.

## Out of scope

No live activation, runner purchases, permission changes or assertion removal.

## Acceptance

- Stable nonempty bounded partitions and exact project coverage, including dedicated worker cases.
- Reject altered inventories and accept legitimate retries exactly once.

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
    "apps/web/e2e/scripts/plan-shards.ts",
    "apps/web/e2e/scripts/plan-shards.test.ts",
    "apps/web/e2e/scripts/native-catalog.ts",
    "apps/web/e2e/scripts/e2e-timings.ts",
    "apps/web/e2e/scripts/run-planned-shard.ts",
    "apps/web/e2e/scripts/run-planned-shard.test.ts",
    "apps/web/e2e/scripts/retry-summary.ts",
    "apps/web/e2e/scripts/retry-summary.test.ts"
  ],
  "scenarios": [
    {
      "id": "partition",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.3"
      ],
      "owner": "03-shards",
      "setup": "Use known and missing timings, empty, single, mixed and full cohorts",
      "action": "Plan twice with the same inputs and collect actual identities",
      "expected": "Stable nonempty bounded partitions and exact project coverage, including dedicated worker cases",
      "check": "apps/web/e2e/scripts/plan-shards.test.ts / selected shard counts via Verification block. Retain sanitized output and exit status.",
      "surfaces": []
    },
    {
      "id": "inventory",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.3",
        "AC-PLATFORM-CI-PERFORMANCE-013.5"
      ],
      "owner": "03-shards",
      "setup": "Duplicate and drop cases, swap producer attempts and supply valid retries",
      "action": "Reconcile manifests and reports with independent discovery",
      "expected": "Reject altered inventories and accept legitimate retries exactly once",
      "check": "apps/web/e2e/scripts/retry-summary.test.ts / selected inventory via Verification block. Retain sanitized output and exit status.",
      "surfaces": []
    }
  ]
}
```

## Verification

Comparing a manifest against itself hides a missing mobile case. Remove one selected project from the generated output before validating. Run from the repository root after the workspace setup in the plan.
Keep before and after inventories with the scenario output. This boundary is nonvisual.

```bash
set -e
(cd apps/web && pnpm exec vitest run e2e/scripts/plan-shards.test.ts e2e/scripts/run-planned-shard.test.ts e2e/scripts/retry-summary.test.ts)
```

## Files likely touched

- `apps/web/e2e/scripts/plan-shards.ts`
- `apps/web/e2e/scripts/plan-shards.test.ts`
- `apps/web/e2e/scripts/native-catalog.ts`
- `apps/web/e2e/scripts/e2e-timings.ts`
- `apps/web/e2e/scripts/run-planned-shard.ts`
- `apps/web/e2e/scripts/run-planned-shard.test.ts`
- `apps/web/e2e/scripts/retry-summary.ts`
- `apps/web/e2e/scripts/retry-summary.test.ts`

## Dependencies

01-impact

## Risks

Comparing a manifest against itself hides a missing mobile case. Remove one selected project from the generated output before validating.

## Parallelism

Sequential by default.

## Inputs

Use the linked requirement, design and scenario inputs. Extend existing fixtures first.

## Results

The focused shard-count case initially returned 28 instead of one. A second failure exposed missing Docker and auth consumers. Both now pass with independent catalog and retry checks.

```json
[
  {
    "id": "partition",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "e08cc78686a3778f97811bea2b1c27e77b7e48102992e290890c8fc716a64dff",
    "observed": "apps/web/e2e/scripts/plan-shards.test.ts / selected shard counts passed. Stable nonempty bounded partitions and exact project coverage, including dedicated worker cases",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/03.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/03.txt": "305f860b0728e65db5f1e27b9ed783c15c8115537a1df6444cf827b3fca89d15"
    },
    "verdict": "pass"
  },
  {
    "id": "inventory",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "e08cc78686a3778f97811bea2b1c27e77b7e48102992e290890c8fc716a64dff",
    "observed": "apps/web/e2e/scripts/retry-summary.test.ts / selected inventory passed. Reject altered inventories and accept legitimate retries exactly once",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/03.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/03.txt": "305f860b0728e65db5f1e27b9ed783c15c8115537a1df6444cf827b3fca89d15"
    },
    "verdict": "pass"
  },
  {
    "id": "partition",
    "attempt": 2,
    "revision": "c79f135be1 + working tree",
    "digest": "d92b07cbcdb29a37547728f719e5356081c4af39b20f8d7281df2e090bbb51cd",
    "resolution": "Rechecked after correcting storage consumer classification, skip handling and report ordering.",
    "observed": "Shard sizing and manifest tests passed for the fixture inventories.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/03-review.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/03-review.txt": "387078fa8b54f169e0850da42b240fd5efbad9c5e3b0f8f772a8028ac2b8ac42"
    },
    "verdict": "pass"
  },
  {
    "id": "inventory",
    "attempt": 2,
    "revision": "c79f135be1 + working tree",
    "digest": "d92b07cbcdb29a37547728f719e5356081c4af39b20f8d7281df2e090bbb51cd",
    "resolution": "Rechecked after correcting storage consumer classification, skip handling and report ordering.",
    "observed": "Retry summary retains declared skip status. Selected inventory and retry fixtures passed.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/03-review.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/03-review.txt": "387078fa8b54f169e0850da42b240fd5efbad9c5e3b0f8f772a8028ac2b8ac42"
    },
    "verdict": "pass"
  }
]
```
