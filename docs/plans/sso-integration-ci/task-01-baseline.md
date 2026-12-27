---
id: "01-baseline"
specification_version: 1
title: "Freeze the comparable measurement and coverage baseline"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-SSO-001
  - REQ-CI-SSO-002
acceptance_criteria:
  - AC-CI-SSO-001.2
  - AC-CI-SSO-002.1
system_design:
  - ../../specs/ci/system-design/sso-integration-verification.md
---

# Task 01 – Freeze the comparable measurement and coverage baseline

## Summary

Establish a fixed baseline and measurement procedure before changing execution. Take only the instrumentation needed to resolve unclassified compile or fixture time.

## In scope

Freeze expected role variants and exact test/evidence identities per order. Record runner image and cache hit state. Add bounded phase timing in existing output paths if the existing workflow cannot separate compile, cell, verification, and upload time.

## Out of scope

Build sharing, matrix redesign and new remote dispatch during Analysis.

## Acceptance

- Reproduce all three diagnostic timing records, label cancellations and skips, and identify the comparable post-#6270 control inputs.
- Write an exact inventory of orders 01–05, engines, majors, test selectors, negative controls and rollback evidence with a single owner per requirement.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/scripts/sso-test-results.py",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go"
  ],
  "scenarios": [
    {
      "id": "diagnostic-clock-and-coverage",
      "ac": [
        "AC-CI-SSO-001.2",
        "AC-CI-SSO-002.1"
      ],
      "owner": "01-baseline",
      "setup": "Pinned post-#6270 main, attempt-1 GitHub API exports and private order 04 evidence.",
      "action": "Reproduce denominators, per-step timings and order/engine/major requirements. Trace compile, test, checker and transfer boundaries before changes.",
      "expected": "No throughput claim uses the cancelled run or the verdict-only run as a successful full sample. A fixed matched control, exact case inventory and independent clocks can be replayed.",
      "check": "Run the capture in plan.md and check order 04 JSONL root/leaf elapsed against the upgrade step, then inventory each workflow selector and artifact.",
      "surfaces": []
    }
  ]
}
```

## Verification

Use the [capture procedure](plan.md#reproducible-comparison) with `SSO_RUNS="51993604553 51997462078 51938328756"` and `SSO_ATTEMPT=1`. For the inspected matrix archive, use private scratch and retain only the necessary text sample.

```bash
unzip -p "$SSO_EVIDENCE/order04-pg16.zip" upgrade-04.jsonl |
  jq -r 'select(.Action == "pass" and (.Test // "" | startswith("TestSSOUpgradeCompatibility"))) | [.Test,.Elapsed] | @tsv'
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/sso_test_results_test.py
python3 scripts/check-workflows.py .github/workflows/sso-account-lifecycle-validation.yml
```

Record the control SHA, fixture and workflow identity, phase boundaries, job timing and exact coverage inventory in Results. Use the existing checker and deterministic editor overlay tests when timing output changes.

## Files likely touched

- `.github/workflows/sso-account-lifecycle-validation.yml`
- `.github/scripts/sso-test-results.py`
- `apps/backend/internal/backendapp/auth_plugin_bridge_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_cells_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_harness_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_control_test.go`

## Dependencies

None.

## Risks

GitHub timestamps alone cannot distinguish every concurrency delay or Go build phase. Preserve unknown time explicitly.

## Parallelism

`sequential`

## Inputs

- Paired CI requirements and design, baseline and comparison procedure in the manifest, and implementation files above.

## Results

Pending.
