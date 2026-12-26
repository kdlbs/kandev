---
id: "01-sidebar-reset"
specification_version: 1
title: "Remove the repeated sidebar reset"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-012.1
  - AC-PLATFORM-CI-PERFORMANCE-012.7
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
---

# Task 01 — Remove the repeated sidebar reset

## Summary

Each successful page reset uses one revision read and one combined write after profile cleanup.

## In scope

Remove the standalone restoreSidebarLayout call and unused import in testPage. Use explicit layout null in the combined save. Remove the repeated kanban_hidden_step_ids key. Keep the helper and the API-only beforeEach. Capture requests at the client boundary with a temporary local probe and compare the same worker order before and after.

## Out of scope

Changing workspace defaults, the global hook, server revision policy, recovery retries or integration cleanup.

## Acceptance

- Each successful page reset uses one revision read and one combined write after profile cleanup.
- Earlier customizations cannot hide navigation on the next page. Other workspaces and API-only setup retain their existing behavior.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/playwright.config.ts",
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
      "id": "revision-reset",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.1",
        "AC-PLATFORM-CI-PERFORMANCE-012.7"
      ],
      "owner": "01-sidebar-reset",
      "setup": "Start with fresh, zero-height and customized sidebar layouts in the seed workspace and a second workspace.",
      "action": "Trace requests after cleanup, start the next page, read back both layouts, then repeat with a stale revision and a simulated transport restart.",
      "expected": "Four settings requests become two in the normal block. Only the seed revision advances once there. A stale patch fails, and transport recovery reads fresh state.",
      "check": "Compare client traces and persisted layouts, including an API-only case with no page fixture. Inspect failure propagation.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "sidebar-isolation",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.1"
      ],
      "owner": "01-sidebar-reset",
      "setup": "Reuse one worker per project across both sidebar suites.",
      "action": "Save a customization and open the next task creation surface on desktop and phone.",
      "expected": "Default navigation and New Task remain usable. No unexpected skip, retry or conflict.",
      "check": "Run the two Playwright commands below and inspect both project reports.",
      "surfaces": [],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run from the repository root with the plan prerequisites. Preserve before and after results and the exact changed identities.

```bash
set -eu
(cd apps && pnpm --filter @kandev/web exec vitest run e2e/helpers/api-client.test.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --host --shards 1 --project chromium tests/settings/sidebar-customization.spec.ts tests/settings/sidebar-direct-customization.spec.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-sidebar-customization.spec.ts tests/settings/mobile-sidebar-direct-customization.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/e2e/helpers/api-client.ts`
- `apps/web/e2e/playwright.config.ts`
- `apps/web/e2e/helpers/sidebar-layout.ts`
- `apps/web/e2e/tests/settings/sidebar-customization.spec.ts`
- `apps/web/e2e/tests/settings/sidebar-direct-customization.spec.ts`
- `apps/web/e2e/tests/settings/mobile-sidebar-customization.spec.ts`
- `apps/web/e2e/tests/settings/mobile-sidebar-direct-customization.spec.ts`
- `apps/backend/internal/user/service/sidebar_layouts.go`
- `apps/backend/internal/user/service/sidebar_layout_test.go`
- `apps/web/e2e/helpers/api-client.test.ts`

## Dependencies

None

## Risks

The revision changes by one fewer increment. A fresh worker alone cannot expose leaked state.

## Parallelism

sequential

## Inputs

[Requirement 012](../../specs/platform/requirements/ci-performance.md) and [verification design](../../specs/platform/system-design/verification-efficiency.md). The scenario inputs include read-only controls.

## Results

Removed the repeated sidebar restore write from `testPage`, kept the explicit `layout: null` combined update, removed the duplicate `kanban_hidden_step_ids`, and preserved the helper plus API-only beforeEach.

```json
[
  {
    "id": "revision-reset",
    "attempt": 1,
    "revision": "working tree candidate at 2026-12-19 audit implementation",
    "digest": "12b0e5abd6955bb372cc6233d331f276720d80d19fd82437dbee63155978699f",
    "observed": "Desktop request trace fell from 83 to 63 over the same 10 cases (49 GET + 34 PATCH to 39 GET + 24 PATCH), two fewer requests per case; the reset now sends one revision read and one combined null-layout PATCH. Go TestSidebarLayout (including stale-revision rejection/reset) and 19 api-client unit tests passed; recovery rereads revision inside the retried block.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-01/revision-reset.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-01/revision-reset.txt": "e37c69c0f830d5e49a27ced22fd6469e1a3b9aacebb3c057f1a07b209ff971af"
    }
  },
  {
    "id": "sidebar-isolation",
    "attempt": 1,
    "revision": "working tree candidate at 2026-12-19 audit implementation",
    "digest": "12b0e5abd6955bb372cc6233d331f276720d80d19fd82437dbee63155978699f",
    "observed": "10 desktop Chromium and 10 phone mobile-chrome sidebar customization cases passed in the same worker order with no skips or retries after customizations, including zero-height and hidden navigation states; New Task stayed usable.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-01/sidebar-isolation.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-01/sidebar-isolation.txt": "04ee6ddc18ff083c7f805689c6e2e0b0f68028258ad5076bd821a8d2b402ca3f"
    }
  }
]
```
