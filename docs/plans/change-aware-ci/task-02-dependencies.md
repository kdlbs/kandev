---
id: "02-dependencies"
specification_version: 1
title: "Resolve affected suites and runtime consumers"
status: done
wave: 2
depends_on: ["01-impact"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.1
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Task 02 · Resolve affected suites and runtime consumers

## Summary

Compute old and new transitive Go and TypeScript consumers using existing toolchains. Verify the behavior with controlled inputs before using it downstream.

## In scope

Compute old and new transitive Go and TypeScript consumers using existing toolchains. Include test imports, embeds, project variants and explicit indirect storage journeys. Classify specialized families independently. Return a full decision on unresolved edges.

## Out of scope

No live activation, runner purchases, permission changes or assertion removal.

## Acceptance

- Include transitive dependents and use full fallback for incomplete graphs.
- Include indirect phone and desktop cases, keep shared and unresolved changes broad.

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
    ".github/scripts/ci-web-dependencies.test.mjs"
  ],
  "scenarios": [
    {
      "id": "reverse-imports",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.1"
      ],
      "owner": "02-dependencies",
      "setup": "Seed a changed Go leaf, test-only consumer, embedded input and removed edge",
      "action": "Resolve both graphs and repeat without Windows graph data",
      "expected": "Include transitive dependents and use full fallback for incomplete graphs",
      "check": ".github/scripts/ci-dependencies_test.py / test_reverse_closure via Verification block. Retain sanitized output and exit status.",
      "surfaces": []
    },
    {
      "id": "web-impact",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.1"
      ],
      "owner": "02-dependencies",
      "setup": "Seed a storage leaf and a shared control with web and mobile consumers",
      "action": "Resolve Vitest projects and E2E families, then add a dynamic import",
      "expected": "Include indirect phone and desktop cases, keep shared and unresolved changes broad",
      "check": ".github/scripts/ci-web-dependencies.test.mjs / test_web_closure via Verification block. Retain sanitized output and exit status.",
      "surfaces": []
    }
  ]
}
```

## Verification

A deleted provider can disappear from the new graph. Delete it and inspect selection of its former callers. Run from the repository root after the workspace setup in the plan.
Keep before and after inventories with the scenario output. This boundary is nonvisual.

```bash
set -e
python3 .github/scripts/ci-dependencies_test.py
node --test .github/scripts/ci-web-dependencies.test.mjs
```

## Files likely touched

- `.github/scripts/ci-dependencies.py`
- `.github/scripts/ci-dependencies_test.py`
- `.github/scripts/ci-web-dependencies.mjs`
- `.github/scripts/ci-web-dependencies.test.mjs`

## Dependencies

01-impact

## Risks

A deleted provider can disappear from the new graph. Delete it and inspect selection of its former callers.

## Parallelism

Sequential by default.

## Inputs

Use the linked requirement, design and scenario inputs. Extend existing fixtures first.

## Results

Initial reverse closure returned no consumers. Both fixtures now retain previous edges. Real storage-run-summary.ts graph resolved, including settings routes.

```json
[
  {
    "id": "reverse-imports",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "8786fc33b9bdd2d5c03d30cd3ce439b052e06cd657eb952f56a48f62d333aa33",
    "observed": ".github/scripts/ci-dependencies_test.py / test_reverse_closure passed. Include transitive dependents and use full fallback for incomplete graphs",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/02.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/02.txt": "92b2b5126689a5e4fa76fdb3e7e031dec9a3acdca41da7ad1f9c8eea78aa6ec9"
    },
    "verdict": "pass"
  },
  {
    "id": "web-impact",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "8786fc33b9bdd2d5c03d30cd3ce439b052e06cd657eb952f56a48f62d333aa33",
    "observed": ".github/scripts/ci-web-dependencies.test.mjs / test_web_closure passed. Include indirect phone and desktop cases, keep shared and unresolved changes broad",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/02.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/02.txt": "92b2b5126689a5e4fa76fdb3e7e031dec9a3acdca41da7ad1f9c8eea78aa6ec9"
    },
    "verdict": "pass"
  }
]
```
