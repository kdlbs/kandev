---
id: "04-reuse"
specification_version: 1
title: "Validate incremental compilation and unit evidence"
status: done
wave: 2
depends_on: ["01-impact"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.4
  - AC-PLATFORM-CI-PERFORMANCE-013.5
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Task 04 · Validate incremental compilation and unit evidence

## Summary

Implement separate input identities for Go, web and deterministic unit work. Verify the behavior with controlled inputs before using it downstream.

## In scope

Implement separate input identities for Go, web and deterministic unit work. Integrate with native caches and record provenance and costs. Preserve fresh linking for SHA-dependent builds and fresh exits for every required invocation. Do not publish PR data into shared main snapshots.

## Out of scope

No live activation, runner purchases, permission changes or assertion removal.

## Acceptance

- Compatible units are reused, embedded versions relink, cold and warm outputs agree.
- Run cold on invalid input and propagate failure despite prior success.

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
    ".github/scripts/ci-reuse.py",
    ".github/scripts/ci-reuse_test.py",
    ".github/scripts/go-cache-identity.mjs",
    ".github/scripts/go-cache-identity.test.mjs",
    ".github/workflows/frontend-tests.yml",
    ".github/actions/cache-go/action.yml"
  ],
  "scenarios": [
    {
      "id": "reuse",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.4"
      ],
      "owner": "04-reuse",
      "setup": "Build isolated compatible fixtures twice then vary SHA, base, lockfile, compiler and fixture",
      "action": "Inspect command executions and restored identities",
      "expected": "Compatible units are reused, embedded versions relink, cold and warm outputs agree",
      "check": ".github/scripts/ci-reuse_test.py / test_compatible_reuse via Verification block. Retain sanitized output and exit status.",
      "surfaces": []
    },
    {
      "id": "reject-proof",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.4",
        "AC-PLATFORM-CI-PERFORMANCE-013.5"
      ],
      "owner": "04-reuse",
      "setup": "Supply foreign, missing, cancelled, corrupt and stale artifacts and a failing current test",
      "action": "Replay restoration and inspect exit status",
      "expected": "Run cold on invalid input and propagate failure despite prior success",
      "check": ".github/scripts/ci-reuse_test.py / test_invalid_producer via Verification block. Retain sanitized output and exit status.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

A stale artifact can hide a regression. Change one fixture or base while retaining the same displayed job name and compare cold and warm outputs. Run from the repository root after the workspace setup in the plan.
Keep before and after inventories with the scenario output. This boundary is nonvisual.

```bash
set -e
python3 .github/scripts/ci-reuse_test.py
node --test .github/scripts/go-cache-identity.test.mjs
```

## Files likely touched

- `.github/scripts/ci-reuse.py`
- `.github/scripts/ci-reuse_test.py`
- `.github/scripts/go-cache-identity.mjs`
- `.github/scripts/go-cache-identity.test.mjs`
- `.github/actions/cache-go/action.yml`

## Dependencies

01-impact

## Risks

A stale artifact can hide a regression. Change one fixture or base while retaining the same displayed job name and compare cold and warm outputs.

## Parallelism

Sequential by default.

## Inputs

Use the linked requirement, design and scenario inputs. Extend existing fixtures first.

## Results

Initial provenance and Node cache workflow cases failed. Compatible input fingerprints now match while changed inputs invalidate them. Native caches remain advisory. No trusted cross-run binary receipt is available, so required commands stay fresh.

```json
[
  {
    "id": "reuse",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "613fe9d6b9fbed2361ae5e1668289b8c39cb3f4671820b66e905c7542372724e",
    "observed": ".github/scripts/ci-reuse_test.py / test_compatible_reuse passed. Compatible units are reused, embedded versions relink, cold and warm outputs agree",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/04.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/04.txt": "c8a6e2bb9105e2d91464405b55ceae3c22011d9b7facc183d72795bd64e1f8bd"
    },
    "verdict": "pass"
  },
  {
    "id": "reject-proof",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "613fe9d6b9fbed2361ae5e1668289b8c39cb3f4671820b66e905c7542372724e",
    "observed": ".github/scripts/ci-reuse_test.py / test_invalid_producer passed. Run cold on invalid input and propagate failure despite prior success",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/04.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/04.txt": "c8a6e2bb9105e2d91464405b55ceae3c22011d9b7facc183d72795bd64e1f8bd"
    },
    "verdict": "pass"
  }
]
```
