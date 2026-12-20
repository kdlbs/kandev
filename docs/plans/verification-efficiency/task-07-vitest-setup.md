---
id: "07-vitest-setup"
specification_version: 1
title: "Measure leaner Vitest environments for pure suites"
status: done
wave: 2
depends_on: ["02-frontend-cases"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-012.2
  - AC-PLATFORM-CI-PERFORMANCE-012.7
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
---

# Task 07 — Measure leaner Vitest environments for pure suites

## Summary

A moved suite passes with the same tests and outcomes, is discovered once, and meets the existing three-pair median execution and runner-minute adoption rule. Otherwise retain its previous project.

## In scope

After case cleanup, review the three candidate suites and their full import paths for browser, locale, React and optimizer dependencies. Trial only safe cases in the existing Node list. Keep the subprocess mutation checks and default fallback. Compare timings on the identical post-cleanup inventory.

## Out of scope

Broad reclassification, weakening native lint probes, changing worker budgets or changing Vitest isolation.

## Acceptance

- A moved suite passes with the same tests and outcomes, is discovered once, and meets the existing three-pair median execution and runner-minute adoption rule. Otherwise retain its previous project.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/scripts/vitest-reviewed-projects.json",
    "apps/web/scripts/vitest-project-selection.ts",
    "apps/web/scripts/vitest-project-selection.test.ts",
    "apps/web/scripts/lib/native-lint-wiring.test.ts",
    "apps/web/components/automations/automation-payload.test.ts",
    "apps/web/lib/state/slices/session/message-signature.test.ts",
    "apps/web/vitest.config.ts",
    "apps/web/vitest.setup.node.ts",
    "apps/web/vitest.setup.ts",
    "apps/web/vitest.setup.locales.ts",
    "apps/web/lib/state/slices/ui/ui-slice.test.ts",
    "apps/web/components/kanban-card-status-icon.test.tsx",
    "apps/web/lib/session-recovery-actions.test.ts",
    "apps/web/app/office/routines/[id]/routine-detail-view.test.tsx",
    "apps/web/components/settings/profile-form-fields.test.tsx",
    "apps/web/components/task/chat/chat-input-area-docked-layout.test.ts",
    "apps/web/components/task/chat/queued-ghost-message-overflow.test.tsx",
    "apps/web/components/task/preview-session-tabs.test.tsx",
    "apps/web/components/task/task-plan-panel-draft.test.ts",
    "apps/web/hooks/domains/github/use-github-enabled.test.ts",
    "apps/web/hooks/domains/gitlab/use-gitlab-enabled.test.ts",
    "apps/web/hooks/domains/integrations/use-hide-disabled-integrations-in-nav.test.ts",
    "apps/web/hooks/domains/linear/use-linear-enabled.test.ts",
    "apps/web/hooks/domains/sentry/use-sentry-enabled.test.ts",
    "apps/web/hooks/domains/session/use-clarification-group.test.ts",
    "apps/web/hooks/domains/settings/use-hide-disabled-agent-profiles-in-nav.test.ts",
    "apps/web/hooks/use-is-title-truncated.test.tsx",
    "apps/web/hooks/use-local-storage-boolean.test.ts",
    "apps/web/hooks/use-pipeline-overflow-stage.test.tsx",
    "apps/web/hooks/use-queue-pinned.test.ts",
    "apps/web/lib/coordinator/attention.test.ts",
    "apps/web/lib/session-recovery-priority.test.ts"
  ],
  "scenarios": [
    {
      "id": "vitest-environment",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.2",
        "AC-PLATFORM-CI-PERFORMANCE-012.7"
      ],
      "owner": "07-vitest-setup",
      "setup": "Use the post-cleanup case inventory and original project allocation.",
      "action": "Trial individual reviewed files in Node and compare full names, counts, error guards and measured setup cost.",
      "expected": "Only intentional project names change. No missing or duplicated file, hidden environment dependence or skipped assertion.",
      "check": "Run selection tests and all three suites. Compare three matched pairs before adoption. Keep the baseline if timing evidence is missing.",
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
(cd apps && pnpm --filter @kandev/web exec vitest run scripts/vitest-project-selection.test.ts scripts/lib/native-lint-wiring.test.ts components/automations/automation-payload.test.ts lib/state/slices/session/message-signature.test.ts)
git diff --check
```

## Files likely touched

- `apps/web/scripts/vitest-reviewed-projects.json`
- `apps/web/scripts/vitest-project-selection.ts`
- `apps/web/scripts/vitest-project-selection.test.ts`
- `apps/web/scripts/lib/native-lint-wiring.test.ts`
- `apps/web/components/automations/automation-payload.test.ts`
- `apps/web/lib/state/slices/session/message-signature.test.ts`
- `apps/web/vitest.config.ts`
- `apps/web/vitest.setup.node.ts`
- `apps/web/vitest.setup.ts`
- `apps/web/vitest.setup.locales.ts`

## Dependencies

02-frontend-cases

## Risks

A filesystem test can spend most time in child processes. Do not attribute its entire duration to locale setup.

## Parallelism

sequential

## Inputs

[Requirement 012](../../specs/platform/requirements/ci-performance.md) and [verification design](../../specs/platform/system-design/verification-efficiency.md). The scenario inputs include read-only controls.

## Results

Retained original project allocation after the local three-pair Node trial; the fallback keeps tested suites on browser/browser-locales because qualifying hosted/loaded comparison pairs and runner-minute proof are unavailable.

```json
[
  {
    "id": "vitest-environment",
    "attempt": 1,
    "revision": "review fallback to retained project allocation on 2026-12-19 audit implementation",
    "digest": "f02451e284ffd6e6b4e18ad966712cb869e7be9dd10dc48fc7432e7af9b46ad0",
    "observed": "Local experiment moved three suites browser/browser-locales to node; four-file verification passed 78/78 and three local alternating pairs showed lower medians (automation 1.533->0.932s, message-signature 1.506->0.967s, native-lint-wiring 45.584->39.266s). Fallback rejects adoption because qualifying hosted/loaded pairs and runner-minute proof are missing; original project allocation retained and vitest-reviewed-projects.json restored to base. Retained rerun passed 78/78 in 43.67s. Evidence marks Node version unknown.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-07/vitest-environment.json"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-07/vitest-environment.json": "5b6def95857baed74bf40e49cf5ec0e968b1a4d1fe1d85c4946d9d3ce8eef6ab"
    }
  }
]
```
