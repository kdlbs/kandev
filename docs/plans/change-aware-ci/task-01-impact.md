---
id: "01-impact"
specification_version: 1
title: "Classify the full PR candidate"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.1
  - AC-PLATFORM-CI-PERFORMANCE-013.5
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Task 01 · Classify the full PR candidate

## Summary

Introduce a deterministic JSON planner and a base-owned storage rule with explicit smoke IDs. Verify the behavior with controlled inputs before using it downstream.

## In scope

Introduce a deterministic JSON planner and a base-owned storage rule with explicit smoke IDs. Reuse the raw Git handling and existing exemption. Bind the plan to both parents and the tested tree. Preserve full selection on planner uncertainty and prevent candidate-controlled policy changes.

## Out of scope

No live activation, runner purchases, permission changes or assertion removal.

## Acceptance

- Same narrow proposal for both states, all shared edits and overrides broad.
- No partial exemption or candidate-authorized omission.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/ci-impact.py",
    ".github/scripts/ci-impact_test.py",
    ".github/scripts/ci-impact.json",
    ".github/scripts/ci-test-only-changes.py",
    ".github/scripts/changed-paths.py"
  ],
  "scenarios": [
    {
      "id": "candidate",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.1"
      ],
      "owner": "01-impact",
      "setup": "Create draft and ready storage-only merge trees and a later shared edit",
      "action": "Compare complete candidates and force full mode",
      "expected": "Same narrow proposal for both states, all shared edits and overrides broad",
      "check": ".github/scripts/ci-impact_test.py / test_candidate_union via Verification block. Retain sanitized output and exit status.",
      "surfaces": []
    },
    {
      "id": "unsafe-input",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.1",
        "AC-PLATFORM-CI-PERFORMANCE-013.5"
      ],
      "owner": "01-impact",
      "setup": "Seed a production rename, deleted dependency, missing parent and changed policy",
      "action": "Classify each and exercise manual, main and merge-group events",
      "expected": "No partial exemption or candidate-authorized omission",
      "check": ".github/scripts/ci-impact_test.py / test_full_fallback via Verification block. Retain sanitized output and exit status.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

A later CSS fix can hide an earlier shared edit. Reproduce this with two commits in an isolated Git fixture using scripts/git_fixture.py. Run from the repository root after the workspace setup in the plan.
Keep before and after inventories with the scenario output. This boundary is nonvisual.

```bash
set -e
python3 .github/scripts/ci-impact_test.py
python3 .github/scripts/ci-test-only-changes_test.py
```

## Files likely touched

- `.github/scripts/ci-impact.py`
- `.github/scripts/ci-impact_test.py`
- `.github/scripts/ci-impact.json`
- `.github/scripts/ci-test-only-changes.py`
- `.github/scripts/changed-paths.py`

## Dependencies

None

## Risks

A later CSS fix can hide an earlier shared edit. Reproduce this with two commits in an isolated Git fixture using scripts/git_fixture.py.

## Parallelism

Sequential by default.

## Inputs

Use the linked requirement, design and scenario inputs. Extend existing fixtures first.

## Results

The initial classifier returned full for an isolated edit and again with accompanying plan records. Both now produce a proposal and reject shared changes.

```json
[
  {
    "id": "candidate",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "18954e201b8e9ce80cb6ea3ae2a43e5227d09681c926224fd47de61e887537b9",
    "observed": ".github/scripts/ci-impact_test.py / test_candidate_union passed. Same narrow proposal for both states, all shared edits and overrides broad",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/01.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/01.txt": "1adb541f3693abd9911cb07a52301fba1519120f6e80df0b9168ebb1b080cef9"
    },
    "verdict": "pass"
  },
  {
    "id": "unsafe-input",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "18954e201b8e9ce80cb6ea3ae2a43e5227d09681c926224fd47de61e887537b9",
    "observed": ".github/scripts/ci-impact_test.py / test_full_fallback passed. No partial exemption or candidate-authorized omission",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/01.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/01.txt": "1adb541f3693abd9911cb07a52301fba1519120f6e80df0b9168ebb1b080cef9"
    },
    "verdict": "pass"
  }
]
```
