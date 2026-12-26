---
id: "04-session-scheduling"
specification_version: 1
title: "Distribute session removal journeys within the current matrix"
status: done
wave: 2
depends_on: ["01-sidebar-reset"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-012.4
  - AC-PLATFORM-CI-PERFORMANCE-012.7
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
---

# Task 04 — Distribute session removal journeys within the current matrix

## Summary

All original journeys run with independent settings cleanup, including failed resume and stale membership recovery.

## In scope

Capture the old manifest first. Separate real boot and explicit route cases from unread and removal cases in the original spec. Share the existing removal helper for setup and per-case restoration, deriving unread, preview and auto-start values from one response. Retain all four workflow modes, annotations and media names. Preserve old selector references through explicit updates where needed. Replay the planner with changed and unknown files and compare the old and new title map.

## Out of scope

New shards, altered test-level parallelism, higher retry budgets, changing application routing or moving phone checks.

## Acceptance

- All original journeys run with independent settings cleanup, including failed resume and stale membership recovery.
- Keep redistribution only with complete matching inventory and three comparable pairs showing a shorter median critical path without increased median runner-minutes or worse loaded feedback.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/session/session-primary-removal.spec.ts",
    "apps/web/e2e/helpers/session-removal.ts",
    "apps/web/e2e/helpers/session-route-admission.ts",
    "apps/web/e2e/helpers/unread-divider.ts",
    "apps/web/e2e/scripts/plan-shards.ts",
    "apps/web/e2e/scripts/planned-subshards.ts",
    "apps/web/e2e/scripts/plan-shards.test.ts",
    "apps/web/e2e/scripts/planned-subshards.test.ts",
    "apps/web/e2e/scripts/run-planned-shard.test.ts",
    "apps/web/e2e/scripts/e2e-timings.ts",
    ".github/workflows/e2e-tests.yml",
    "apps/web/e2e/helpers/sidebar-layout.ts",
    "apps/web/e2e/tests/settings/sidebar-customization.spec.ts",
    "apps/web/e2e/tests/settings/sidebar-direct-customization.spec.ts",
    "apps/web/e2e/tests/settings/mobile-sidebar-customization.spec.ts",
    "apps/web/e2e/tests/settings/mobile-sidebar-direct-customization.spec.ts",
    "apps/backend/internal/user/service/sidebar_layouts.go",
    "apps/backend/internal/user/service/sidebar_layout_test.go",
    "apps/web/e2e/helpers/api-client.test.ts"
  ],
  "scenarios": [
    {
      "id": "removal-inventory",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.4",
        "AC-PLATFORM-CI-PERFORMANCE-012.7"
      ],
      "owner": "04-session-scheduling",
      "setup": "Save current Chromium titles and per-project file assignments with and without timing history.",
      "action": "Run the split specs and compare normalized project, suite and title counts, retries, skips and read traffic.",
      "expected": "Every prior case runs once in its project. Explicit routes select the intended sibling without reading the wrong primary or starting an agent. Settings restore even on failure.",
      "check": "Use the discovery, planner and browser commands below. Inspect all four modes. Compare old/new manifests and record unsupported timing evidence separately.",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run from the repository root with the plan prerequisites. Preserve before and after results and the exact changed identities.

```bash
set -eu
(cd apps && pnpm --filter @kandev/web exec vitest run e2e/scripts/plan-shards.test.ts e2e/scripts/planned-subshards.test.ts e2e/scripts/run-planned-shard.test.ts)
(cd apps && pnpm --filter @kandev/web exec playwright test --config e2e/playwright.config.ts --project chromium --list tests/session/session-primary-removal)
(cd apps && pnpm --filter @kandev/web e2e:run --host --shards 1 --project chromium tests/session/session-primary-removal)
git diff --check
```

If the split is rejected, record the decision and remove only the two uncreated candidate paths from the scenario inputs before repeating verification on the retained layout. Preserve both experiment results.

## Files likely touched

- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/e2e/helpers/api-client.ts`
- `apps/web/e2e/playwright.config.ts`
- `apps/web/e2e/tests/session/session-primary-removal.spec.ts`
- `apps/web/e2e/helpers/session-removal.ts`
- `apps/web/e2e/helpers/session-route-admission.ts`
- `apps/web/e2e/helpers/unread-divider.ts`
- `apps/web/e2e/scripts/plan-shards.ts`
- `apps/web/e2e/scripts/planned-subshards.ts`
- `apps/web/e2e/scripts/plan-shards.test.ts`
- `apps/web/e2e/scripts/planned-subshards.test.ts`
- `apps/web/e2e/scripts/run-planned-shard.test.ts`
- `apps/web/e2e/scripts/e2e-timings.ts`
- `.github/workflows/e2e-tests.yml`

## Dependencies

01-sidebar-reset

## Risks

Changed paths invalidate timing history. Without comparable hosted pairs retain the original layout and validate the single-read change independently. No CI dispatch is authorized.

## Parallelism

sequential

## Inputs

[Requirement 012](../../specs/platform/requirements/ci-performance.md) and [verification design](../../specs/platform/system-design/verification-efficiency.md). The scenario inputs include read-only controls.

## Results

Rejected the 3-file split fallback and retained the original 36-case layout with shared single-read settings capture/restore after the experiment showed identical identities; hosted comparison pairs remain unavailable.

```json
[
  {
    "id": "removal-inventory",
    "attempt": 1,
    "revision": "review fallback to retained single-file layout on 2026-12-19 audit implementation",
    "digest": "dfbcdbf1142c6bcdd00f8c0a8dbe125021befd5d99e256ad2bae74e4283a17a2",
    "observed": "Split experiment recorded 36 identities across 21/6/9 files and planner fallback but was not adopted because authorized hosted pairs are unavailable. Retained single spec contains all 36 journeys once; removed candidate paths from inputs. Single settings read captures baseline via one GET and restores after every case. Discovery: 36 tests in 1 file; planner tests 48/48; Chromium browser suite 36/36 passed (7.8m, no skips/retries).",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-04/removal-inventory.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-04/removal-inventory.txt": "a30c84b6da34eeafb2febbced247ef99ef8fa27cf1116803147b1c4349478608"
    }
  }
]
```
