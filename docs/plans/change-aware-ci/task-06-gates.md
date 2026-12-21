---
id: "06-gates"
specification_version: 1
title: "Apply verified selection and reconcile required gates"
status: done
wave: 4
depends_on: ["01-impact", "02-dependencies", "03-shards", "04-reuse", "05-shadow"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.1
  - AC-PLATFORM-CI-PERFORMANCE-013.2
  - AC-PLATFORM-CI-PERFORMANCE-013.3
  - AC-PLATFORM-CI-PERFORMANCE-013.4
  - AC-PLATFORM-CI-PERFORMANCE-013.5
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Task 06 · Apply verified selection and reconcile required gates

## Summary

Consume reviewed policies, selected test lists and cache decisions in all three workflows. Verify the behavior with controlled inputs before using it downstream.

## In scope

Consume reviewed policies, selected test lists and cache decisions in all three workflows. Derive job matrices after selection, carry final counts to runner placement and downloads, condition specialized jobs and reconcile each gate. Document full override and rollback in VERIFICATION.md. Ship default shadow until real comparisons support rule activation.

## Out of scope

No live activation, runner purchases, permission changes or assertion removal.

## Acceptance

- Narrow work uses fewer jobs, both draft and ready retain required names, full mode restores inventories and manual placement rules.
- Only documented exclusions and validated rerun lineage pass, every missing obligation blocks success.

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
    ".github/workflows/e2e-tests.yml",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/runner-plan.py",
    ".github/scripts/runner-plan_test.py",
    ".github/scripts/download-e2e-blobs.py",
    ".github/scripts/download-e2e-blobs_test.py",
    ".github/scripts/external-runner-workflow-contract_test.py",
    ".github/scripts/backend-tests-workflow-contract_test.py",
    ".github/scripts/frontend-tests-workflow-contract_test.py",
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    ".github/actions/plan-external-runners/action.yml",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/helpers/repository-picker-navigation.ts",
    ".github/workflows/lint-action-pinning.yml",
    "docs/decisions/2026-12-21-change-aware-ci.md",
    "VERIFICATION.md"
  ],
  "scenarios": [
    {
      "id": "integrated",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.1",
        "AC-PLATFORM-CI-PERFORMANCE-013.2",
        "AC-PLATFORM-CI-PERFORMANCE-013.3",
        "AC-PLATFORM-CI-PERFORMANCE-013.4",
        "AC-PLATFORM-CI-PERFORMANCE-013.5"
      ],
      "owner": "06-gates",
      "setup": "Use a simulated promoted storage rule, a broad shared change, mixed revisions and burst off and on",
      "action": "Replay from event through job outputs, selection, restoration, execution inventory and aggregate gates, then force full",
      "expected": "Narrow work uses fewer jobs, both draft and ready retain required names, full mode restores inventories and manual placement rules",
      "check": ".github/scripts/ci-gates_test.py / test_selected_workflows via Verification block. Retain sanitized output and exit status.",
      "surfaces": [],
      "cadence": "integrated",
      "verification_kind": "simulated"
    },
    {
      "id": "missing",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-013.5"
      ],
      "owner": "06-gates",
      "setup": "Use selected and excluded specialized jobs plus a partial rerun",
      "action": "Inject old, missing, failed, cancelled and duplicated results into each gate",
      "expected": "Only documented exclusions and validated rerun lineage pass, every missing obligation blocks success",
      "check": ".github/scripts/ci-gates_test.py / test_required_evidence via Verification block. Retain sanitized output and exit status.",
      "surfaces": [],
      "cadence": "integrated",
      "verification_kind": "simulated"
    }
  ]
}
```

## Verification

A stale successful shard can mask an absent selected job. Replace a selected result with one from an earlier head and inspect the gate. Run from the repository root after the workspace setup in the plan.
Keep before and after inventories with the scenario output. This boundary is nonvisual.

```bash
set -e
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/runner-plan_test.py
python3 .github/scripts/download-e2e-blobs_test.py
python3 .github/scripts/external-runner-workflow-contract_test.py
python3 .github/scripts/e2e-tests-workflow-contract_test.py
python3 .github/scripts/frontend-tests-workflow-contract_test.py
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/lint-action-pinning_test.py
python3 -c 'import yaml, pathlib; [yaml.safe_load(pathlib.Path(".github/workflows/"+n+"-tests.yml").read_text()) for n in ("backend","frontend","e2e")]'
git diff --check
```

## Files likely touched

- `.github/scripts/ci-gates_test.py`
- `.github/scripts/runner-plan.py`
- `.github/scripts/runner-plan_test.py`
- `.github/scripts/download-e2e-blobs.py`
- `.github/scripts/download-e2e-blobs_test.py`
- `.github/scripts/external-runner-workflow-contract_test.py`
- `.github/scripts/backend-tests-workflow-contract_test.py`
- `.github/scripts/frontend-tests-workflow-contract_test.py`
- `.github/scripts/e2e-tests-workflow-contract_test.py`
- `.github/actions/plan-external-runners/action.yml`
- `apps/web/e2e/playwright.config.ts`
- `VERIFICATION.md`
- `.github/workflows/backend-tests.yml`
- `.github/workflows/frontend-tests.yml`
- `.github/workflows/e2e-tests.yml`

## Dependencies

01-impact, 02-dependencies, 03-shards, 04-reuse, 05-shadow

## Risks

A stale successful shard can mask an absent selected job. Replace a selected result with one from an earlier head and inspect the gate.

## Parallelism

Sequential by default.

## Inputs

Use the linked requirement, design and scenario inputs. Extend existing fixtures first.

## Results

The allocation check failed on the fixed matrix. The first verification hit mixed Go 1.24 and 1.26 tools. Dynamic allocation and invalid evidence fixtures now pass with Go 1.26.

```json
[
  {
    "id": "integrated",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "9915a766616704b275b0a81f51e48df694fdf217d53efc789f591db367b52a85",
    "observed": ".github/scripts/ci-gates_test.py / test_selected_workflows passed. Narrow work uses fewer jobs, both draft and ready retain required names, full mode restores inventories and manual placement rules",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/06.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/06.txt": "ccbf13cf87c096debce222ca91ed15743daa554f8e93ffc3d3afae5cb0ba262e"
    },
    "verdict": "pass"
  },
  {
    "id": "missing",
    "attempt": 1,
    "revision": "d0fa72d3ed + working tree",
    "digest": "9915a766616704b275b0a81f51e48df694fdf217d53efc789f591db367b52a85",
    "observed": ".github/scripts/ci-gates_test.py / test_required_evidence passed. Only documented exclusions and validated rerun lineage pass, every missing obligation blocks success",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/06.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/06.txt": "ccbf13cf87c096debce222ca91ed15743daa554f8e93ffc3d3afae5cb0ba262e"
    },
    "verdict": "pass"
  },
  {
    "id": "integrated",
    "attempt": 2,
    "resolution": "After shard 6 failed on PR 6058, wait for focus to return to Add before opening the repository row. Rechecked gates with the corrected E2E helper.",
    "revision": "3b91b50706 + working tree",
    "digest": "0e010091b6762b39260ef3ae8313bdfab98febb80ce2237b7f47a98c508d356c",
    "observed": "Runner placement tests passed for hosted and burst configurations. Invalid counts were rejected.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/06-recheck.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/06-recheck.txt": "72911c27b64752ed08edbe238486eff8a92e280c57b37b4806dd1ebd9e50f1c1"
    },
    "verdict": "pass"
  },
  {
    "id": "missing",
    "attempt": 2,
    "resolution": "After shard 6 failed on PR 6058, wait for focus to return to Add before opening the repository row. Rechecked gates with the corrected E2E helper.",
    "revision": "3b91b50706 + working tree",
    "digest": "0e010091b6762b39260ef3ae8313bdfab98febb80ce2237b7f47a98c508d356c",
    "observed": "Gate and artifact checks passed, including missing shards, stale identity and duplicate evidence.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/06-recheck.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/06-recheck.txt": "72911c27b64752ed08edbe238486eff8a92e280c57b37b4806dd1ebd9e50f1c1"
    },
    "verdict": "pass"
  },
  {
    "id": "integrated",
    "attempt": 3,
    "revision": "c79f135be1 + working tree",
    "digest": "17b51a9c2f8a9a25917349437aca5bc809cb4090efd687d65d01fc594adb014b",
    "resolution": "Rechecked after correcting storage consumer classification, skip handling and report ordering.",
    "observed": "Runner placement and workflow contracts passed for the configured matrices. No hosted reduction was enabled.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/06-review.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/06-review.txt": "6b6e0335d631d2b954035578bcdbeb5783258922fb36e877c4502b66f04655de"
    },
    "verdict": "pass"
  },
  {
    "id": "missing",
    "attempt": 3,
    "revision": "c79f135be1 + working tree",
    "digest": "17b51a9c2f8a9a25917349437aca5bc809cb4090efd687d65d01fc594adb014b",
    "resolution": "Rechecked after correcting storage consumer classification, skip handling and report ordering.",
    "observed": "Gate fixtures rejected missing and stale evidence, failed shards and duplicates. Partial reruns were not exercised on GitHub.",
    "evidence": [
      "docs/plans/change-aware-ci/evidence/06-review.txt"
    ],
    "sha256": {
      "docs/plans/change-aware-ci/evidence/06-review.txt": "6b6e0335d631d2b954035578bcdbeb5783258922fb36e877c4502b66f04655de"
    },
    "verdict": "pass"
  }
]
```
