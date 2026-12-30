---
id: "04-initial-run-and-step-summary"
specification_version: 1
title: "Record the agent that ran and show customized settings"
status: done
wave: 3
depends_on: ["01-route-by-initial-agent", "02-preserve-rules-in-copies", "03-edit-agent-rules"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-004
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.5
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
---

# Task 04: Record the agent that ran and show customized settings

## Summary

Make the initial agent the first one that ran, make previews and checks agree with entry across workflows, and let authors see customized step settings without expanding groups. This order replaces the recording point from Task 01 and the conflict display from Task 03.

## In scope

- The `workflow_initial_agent` value, its single recording point, and its readers.
- Rule resolution for a task that still names its old workflow.
- The override summary, named settings, group labels, and step card icon.
- Reasons for unavailable choices, localized copy, and public documentation.

## Out of scope

- Session targeting, which keeps using the first created session.
- Backfill for tasks from before the upgrade.

## Acceptance

- Opening a task without running its agent never changes who reviews it.
- A move to another workflow previews, checks, and uses the same profile.
- An author can read every customized setting of a step from its collapsed panel.

## ASCII UI preview

See [UI-05 and UI-06 in the plan](plan.md#ui-05-customized-settings-desktop).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/workspace_clone.go",
    "apps/backend/internal/backendapp/workspace_clone_test.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_session_policy_test.go",
    "apps/backend/internal/orchestrator/primary_session_candidate.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_ensure.go",
    "apps/backend/internal/orchestrator/session_ensure_test.go",
    "apps/backend/internal/orchestrator/task_launch_recovery.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/watcher_dispatch_wiring.go",
    "apps/backend/internal/orchestrator/workflow_agent_overrides_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_cross_workflow_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_test.go",
    "apps/backend/internal/orchestrator/workflow_completing_step_session_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_revision.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_start_prompt_test.go",
    "apps/backend/internal/task/agentprofile/resolve.go",
    "apps/backend/internal/task/agentprofile/resolve_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_test.go",
    "apps/backend/internal/task/repository/sqlite/task_handoffs_cas.go",
    "apps/backend/internal/task/repository/sqlite/task_hierarchy_admission.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_agent_rules.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_lane_policy_test.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_profiles.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go",
    "apps/backend/internal/workflow/controller/agent_rules_test.go",
    "apps/backend/internal/workflow/engine/entrydispatch_test.go",
    "apps/backend/internal/workflow/models/agent_rules.go",
    "apps/backend/internal/workflow/models/agent_rules_test.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/export_agent_rules.go",
    "apps/backend/internal/workflow/models/export_agent_rules_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/service/agent_rules_portability.go",
    "apps/backend/internal/workflow/service/agent_rules_portability_test.go",
    "apps/backend/internal/workflow/service/import_exclusion_advisor.go",
    "apps/backend/internal/workflow/service/import_profile_selection.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/sync_profile_preflight.go",
    "apps/backend/internal/workflow/stepentry/stepentry.go",
    "apps/backend/internal/workflow/stepentry/stepentry_test.go",
    "apps/web/app/settings/workspace/use-workflow-import.ts",
    "apps/web/components/author-exclusion-warning-list.test.tsx",
    "apps/web/components/author-exclusion-warning-list.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-panels.tsx",
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-target-surfaces.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.tsx",
    "apps/web/components/settings/workflow-step-agent-rules-shared.ts",
    "apps/web/components/settings/workflow-step-agent-rules.test.tsx",
    "apps/web/components/settings/workflow-step-agent-rules.tsx",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-step-options-section.tsx",
    "apps/web/components/settings/workflow-step-options-section.test.tsx",
    "apps/web/components/settings/workflow-step-overrides.tsx",
    "apps/web/components/step-capability-icons.tsx",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/e2e/tests/workflow/mobile-workflow-conditional-agent.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent-initial.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent.spec.ts",
    "apps/web/lib/types/author-exclusion.ts",
    "apps/web/lib/types/workflow-actions.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-import-export.md",
    "docs/specs/office/system-design/step-entry-dispatch-convergence.md",
    "docs/specs/tasks/requirements/workflow-agent-overrides.md",
    "docs/specs/tasks/system-design/workflow-step-fixed-profile-routing.md"
  ],
  "scenarios": [
    {
      "id": "first-run-recorded",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4"
      ],
      "owner": "04-initial-run-and-step-summary",
      "setup": "a task with a prepared session, a failed launch, an auxiliary tab and a later worker; also a pre-upgrade task and an unresolvable family",
      "action": "move each session through every RUNNING writer and save a stale task copy",
      "expected": "only the first workflow agent that ran is recorded, once, with its step; the other tasks stay unknown",
      "check": "go test task/repository/sqlite on SQLite and PostgreSQL",
      "surfaces": [],
      "cadence": "early"
    },
    {
      "id": "cross-workflow-agreement",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8"
      ],
      "owner": "04-initial-run-and-step-summary",
      "setup": "a task whose rule-bearing destination is in another workflow, with a deleted rule profile",
      "action": "preview, preflight and enter the step",
      "expected": "all three choose the rule profile and preflight rejects it",
      "check": "go test orchestrator",
      "surfaces": []
    },
    {
      "id": "opened-not-run-journey",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8"
      ],
      "owner": "04-initial-run-and-step-summary",
      "setup": "a Codex task opened in Backlog without running, a Claude step, and a review step with opposite rules",
      "action": "move through the steps; separately move a task to another workflow",
      "expected": "the reviewer opposes the agent that ran, and preview matches entry",
      "check": "managed Playwright, chromium",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "customized-settings",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.3",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.4"
      ],
      "owner": "04-initial-run-and-step-summary",
      "setup": "steps with no, some and every customized setting, and each kind of conflict",
      "action": "render the panel, then edit and remove settings",
      "expected": "every customization is listed, defaults are stated, and conflicts give their reason",
      "check": "vitest",
      "surfaces": []
    },
    {
      "id": "step-summary-journey",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.3",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.5"
      ],
      "owner": "04-initial-run-and-step-summary",
      "setup": "a step with an override, plan mode and a task limit",
      "action": "read the panel, then open the override editor from its summary",
      "expected": "the overrides and settings are readable, Edit opens the override editor, phone targets are at least 44 pixels and nothing overflows",
      "check": "managed Playwright, chromium and mobile-chrome",
      "surfaces": [
        "desktop/summary",
        "phone/summary",
        "desktop/rules",
        "phone/rules"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'WorkflowInitialAgent|AgentRule')
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'AgentRule')
(cd apps/backend && go run ./cmd/sqlguard ./internal && go test -race -trimpath ./internal/persistence/storeconformance -count=1)
(cd apps/web && pnpm exec vitest run components/settings/workflow-step-options-section.test.tsx components/settings/workflow-step-agent-rules.test.tsx components/settings/workflow-step-agent-profile-selector.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project chromium tests/workflow/workflow-conditional-agent.spec.ts tests/workflow/workflow-conditional-agent-initial.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/workflow/mobile-workflow-conditional-agent.spec.ts)
git diff --check
```

Set `KANDEV_TEST_POSTGRES_DSN` to include the PostgreSQL variant.

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/workflow_agent_rules.go`
- `apps/backend/internal/orchestrator/workflow_agent_rules_cross_workflow_test.go`
- `apps/backend/internal/orchestrator/workflow_agent_rules_test.go`
- `apps/backend/internal/orchestrator/workflow_move_preview.go`
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/task_handoffs_cas.go`
- `apps/backend/internal/task/repository/sqlite/task_hierarchy_admission.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_agent_rules.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_lane_policy_test.go`
- `apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go`
- `apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go`
- `apps/web/components/settings/workflow-pipeline-editor-panels.tsx`
- `apps/web/components/settings/workflow-session-config-editor.tsx`
- `apps/web/components/settings/workflow-session-target-surfaces.tsx`
- `apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx`
- `apps/web/components/settings/workflow-step-agent-profile-selector.tsx`
- `apps/web/components/settings/workflow-step-agent-rules-shared.ts`
- `apps/web/components/settings/workflow-step-agent-rules.test.tsx`
- `apps/web/components/settings/workflow-step-agent-rules.tsx`
- `apps/web/components/settings/workflow-step-rules-editor.tsx`
- `apps/web/components/settings/workflow-step-options-section.tsx`
- `apps/web/components/settings/workflow-step-options-section.test.tsx`
- `apps/web/components/settings/workflow-step-overrides.tsx`
- `apps/web/components/step-capability-icons.tsx`
- `apps/web/e2e/tests/workflow/mobile-workflow-conditional-agent.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-conditional-agent-helpers.ts`
- `apps/web/e2e/tests/workflow/workflow-conditional-agent-initial.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-conditional-agent.spec.ts`
- `docs/public/tasks-and-workflows.md`
- `apps/web/src/locales/*/workflows.json`

## Dependencies

Tasks 01 to 03.

## Risks

- A `RUNNING` writer that bypasses the shared helper would leave the initial agent unknown, or let a later agent take its place.
- A full-row task write from an older copy could drop the recorded value, so both full-row paths preserve it.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-conditional-agent.md)
- [System design](../../specs/tasks/system-design/workflow-conditional-agent.md)

## Results

```json
[
  {
    "id": "first-run-recorded",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "0fe76a22176bc91678f4a7f9902c2362765ad476f2725db7a0f1ec26bd43b277",
    "observed": "Through all four RUNNING writers, on SQLite and PostgreSQL, only the first workflow agent that ran was recorded, once, with its step. Pre-upgrade tasks and an unresolvable family stayed unknown.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository": "4e537a41a867b15350999404e9e0647838dde8ecdff9a2642e0c3a178d7be8d9"
    }
  },
  {
    "id": "cross-workflow-agreement",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "0fe76a22176bc91678f4a7f9902c2362765ad476f2725db7a0f1ec26bd43b277",
    "observed": "Preview, preflight and entry chose the rule profile for a step in another workflow. Preflight rejected it once deleted.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "opened-not-run-journey",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "0fe76a22176bc91678f4a7f9902c2362765ad476f2725db7a0f1ec26bd43b277",
    "observed": "The reviewer opposed the agent that ran, not the one opened in Backlog. A move to another workflow previewed and used the same reviewer. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-initial": "6078fd4b0318a83a588af82f4cd565e2a8e0fdd318163e29735461404122cc96"
    }
  },
  {
    "id": "customized-settings",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "0fe76a22176bc91678f4a7f9902c2362765ad476f2725db7a0f1ec26bd43b277",
    "observed": "Component tests named each visible customization, opened and focused its group on selection, and showed the reason for each conflict.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest": "b5e46954c8f4d1f6996a24b6fb1723dfe73a7120d361b11394fe027593f3806e"
    }
  },
  {
    "id": "step-summary-journey",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "0fe76a22176bc91678f4a7f9902c2362765ad476f2725db7a0f1ec26bd43b277",
    "observed": "The collapsed panel listed the override, plan mode and task limit. Selecting a setting and the summary opened the group. Phone checks confirmed touch size and no overflow.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop": "5f1d1d99dbc9b80f1f7b5677ffcabec70200ba365f0f6a428af4a4038f2b8537",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone": "b1d02aa414e3290a1a9e80420241954ba6c68eb2b32103159d609365b65ef3f3",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-summary.png": "679299590b7a6e4732beeea4cca6312262d1d5a6e0ca69e2b6702b1898188d21",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-summary.png": "74c57f53dd464f32df99f1675d277c7f4efa5e70a6306ededd6377c74670a721",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-rules.png": "c81ebed0bf77bc0ce29961e5d6c97ccf1917ae792f910068f3ca8d35a44bd9ad",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
      "desktop/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "phone/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "desktop/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      },
      "phone/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      }
    }
  },
  {
    "id": "first-run-recorded",
    "attempt": 2,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "df779e750b8ad415b462cb37c2ef8c8d6c238f7fc999ed514453ead9ab169b7e",
    "observed": "Through all four RUNNING writers, on SQLite and PostgreSQL, only the first workflow agent that ran was recorded, once, with its step. Pre-upgrade tasks and an unresolvable family stayed unknown.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository": "d0c138f7753b2b688cf95e2683f1ce135417d482a9ec5b28b9740aa21dca4038"
    }
  },
  {
    "id": "cross-workflow-agreement",
    "attempt": 2,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "df779e750b8ad415b462cb37c2ef8c8d6c238f7fc999ed514453ead9ab169b7e",
    "observed": "Preview, preflight and entry chose the rule profile for a step in another workflow. Preflight rejected it once deleted.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "opened-not-run-journey",
    "attempt": 2,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "df779e750b8ad415b462cb37c2ef8c8d6c238f7fc999ed514453ead9ab169b7e",
    "observed": "The reviewer opposed the agent that ran, not the one opened in Backlog. A move to another workflow previewed and used the same reviewer. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-initial": "631c2a775b59cdc3a174e5a54622353bd7456cf4a671f904def1b6fe35d1a176"
    }
  },
  {
    "id": "customized-settings",
    "attempt": 2,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "df779e750b8ad415b462cb37c2ef8c8d6c238f7fc999ed514453ead9ab169b7e",
    "observed": "Component tests named each visible customization, opened and focused its group on selection, and showed the reason for each conflict.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest": "5fcc52784916330db43eac06b7b0a0034e73470e357ec248b2512d3ecf1a1c20"
    }
  },
  {
    "id": "step-summary-journey",
    "attempt": 2,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "df779e750b8ad415b462cb37c2ef8c8d6c238f7fc999ed514453ead9ab169b7e",
    "observed": "The collapsed panel listed the override, plan mode and task limit. Selecting a setting and the summary opened the group. Phone checks confirmed touch size and no overflow.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop": "ab1462e48789d04761b7313e1977a76089eaaa736863d328ceb96709bf64f0ec",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone": "461feb34181acc69892637e25a351df1f17dddf035743aa8c248aad7959ef03a",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-summary.png": "679299590b7a6e4732beeea4cca6312262d1d5a6e0ca69e2b6702b1898188d21",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-summary.png": "74c57f53dd464f32df99f1675d277c7f4efa5e70a6306ededd6377c74670a721",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-rules.png": "6c3b5de9c70af9f9135d574c98db89f3ec77a8aabd7911690c7164394b68ee50",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
      "desktop/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "phone/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "desktop/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      },
      "phone/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      }
    }
  },
  {
    "id": "first-run-recorded",
    "attempt": 3,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "cb941c84b98c26399d09b2cfeae4d11f3ad8842b4dc800174e022ab6edf6b4d3",
    "observed": "Through all four RUNNING writers, on SQLite and PostgreSQL, only the first workflow agent that ran was recorded, once, with its step. Pre-upgrade tasks and an unresolvable family stayed unknown.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/repository": "a863b48d5cca5838076394a08b18ddd5da7d4591f4160d79b3c531260661f2b7"
    }
  },
  {
    "id": "cross-workflow-agreement",
    "attempt": 3,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "cb941c84b98c26399d09b2cfeae4d11f3ad8842b4dc800174e022ab6edf6b4d3",
    "observed": "Preview, preflight and entry chose the rule profile for a step in another workflow. Preflight rejected it once deleted.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/orchestrator": "adcdda4f798e8534837d2f98ed60a6ae9633a35712dbe9c4f4d2b185b689f367"
    }
  },
  {
    "id": "opened-not-run-journey",
    "attempt": 3,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "cb941c84b98c26399d09b2cfeae4d11f3ad8842b4dc800174e022ab6edf6b4d3",
    "observed": "The reviewer opposed the agent that ran, not the one opened in Backlog. A move to another workflow previewed and used the same reviewer. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-initial": "983dfbd9897385b733bc1ae1acb3395245fa1a58480bc7e8abb89733d4f3b6a9"
    }
  },
  {
    "id": "customized-settings",
    "attempt": 3,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "cb941c84b98c26399d09b2cfeae4d11f3ad8842b4dc800174e022ab6edf6b4d3",
    "observed": "Component tests named each visible customization, opened and focused its group on selection, and showed the reason for each conflict.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460"
    }
  },
  {
    "id": "step-summary-journey",
    "attempt": 3,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "cb941c84b98c26399d09b2cfeae4d11f3ad8842b4dc800174e022ab6edf6b4d3",
    "observed": "The collapsed panel listed the override, plan mode and task limit. Selecting a setting and the summary opened the group. Phone checks confirmed touch size and no overflow.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop": "af238e54f36ee97d6f80393b05a6265617df4a1c96841d22c5a96c80edb58c79",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone": "6cc73b248e96fb94565489a19d9b3d063a9077de8608dfb0a15532c1b4789d8f",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-summary.png": "679299590b7a6e4732beeea4cca6312262d1d5a6e0ca69e2b6702b1898188d21",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-summary.png": "74c57f53dd464f32df99f1675d277c7f4efa5e70a6306ededd6377c74670a721",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-rules.png": "c81ebed0bf77bc0ce29961e5d6c97ccf1917ae792f910068f3ca8d35a44bd9ad",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
      "desktop/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "phone/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "desktop/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      },
      "phone/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      }
    }
  },
  {
    "id": "first-run-recorded",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "ab0149178ad7dafc8bc2ea47e72fbf0e68f167b240796a15953bbab075c61f13",
    "observed": "Through all four RUNNING writers, on SQLite and PostgreSQL, only the first workflow agent that ran was recorded, once, with its step. Pre-upgrade tasks and an unresolvable family stayed unknown.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository": "fd332604e59497ba3915284d8856ab5b995273edf0298b83a4e80b54658fc5d1"
    }
  },
  {
    "id": "cross-workflow-agreement",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "ab0149178ad7dafc8bc2ea47e72fbf0e68f167b240796a15953bbab075c61f13",
    "observed": "Preview, preflight and entry chose the rule profile for a step in another workflow. Preflight rejected it once deleted.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "opened-not-run-journey",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "ab0149178ad7dafc8bc2ea47e72fbf0e68f167b240796a15953bbab075c61f13",
    "observed": "The reviewer opposed the agent that ran, not the one opened in Backlog. A move to another workflow previewed and used the same reviewer. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-initial": "afe4d9c74d8a2955781139ae044904689ea745c8a98bfa4e177559f63054f8b3"
    }
  },
  {
    "id": "customized-settings",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "ab0149178ad7dafc8bc2ea47e72fbf0e68f167b240796a15953bbab075c61f13",
    "observed": "Component tests named each visible customization, opened and focused its group on selection, and showed the reason for each conflict.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460"
    }
  },
  {
    "id": "step-summary-journey",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "ab0149178ad7dafc8bc2ea47e72fbf0e68f167b240796a15953bbab075c61f13",
    "observed": "The collapsed panel listed the override, plan mode and task limit. Selecting a setting and the summary opened the group. Phone checks confirmed touch size and no overflow.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop": "ba18642fc9c6ff2f73e4195ec70e69f7eef43de836746f7ca9d8fc912de54a09",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone": "05bd18ce0b1d4586341e7ffa33f82ff16324a3a5c2f83fd263f047ac4bd86164",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-summary.png": "679299590b7a6e4732beeea4cca6312262d1d5a6e0ca69e2b6702b1898188d21",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-summary.png": "74c57f53dd464f32df99f1675d277c7f4efa5e70a6306ededd6377c74670a721",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-rules.png": "c81ebed0bf77bc0ce29961e5d6c97ccf1917ae792f910068f3ca8d35a44bd9ad",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
      "desktop/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "phone/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and customized settings can be read without opening a group.",
        "visual_verdict": "pass",
        "visual": "The summary is legible; on phones the override value stacks under its agent."
      },
      "desktop/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      },
      "phone/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      }
    }
  },
  {
    "id": "first-run-recorded",
    "attempt": 5,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "1f339cdb6a757d564a6250e4f9288860e27f9c9318c76ea1c1e117a11e7ee8db",
    "observed": "Through all four RUNNING writers, on SQLite and PostgreSQL, only the first workflow agent that ran was recorded, once, with its step. Pre-upgrade tasks and an unresolvable family stayed unknown.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository": "9bf6cc4ef0346edcfb475b307d2205347325dd53f326a58c27552e93e3cf69c2"
    }
  },
  {
    "id": "cross-workflow-agreement",
    "attempt": 5,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "1f339cdb6a757d564a6250e4f9288860e27f9c9318c76ea1c1e117a11e7ee8db",
    "observed": "Preview, preflight and entry chose the rule profile for a step in another workflow. Preflight rejected it once deleted.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  },
  {
    "id": "opened-not-run-journey",
    "attempt": 5,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "1f339cdb6a757d564a6250e4f9288860e27f9c9318c76ea1c1e117a11e7ee8db",
    "observed": "The reviewer opposed the agent that ran, not the one opened in Backlog. A move to another workflow previewed and used the same reviewer. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-initial": "3ea28a914812ee0dd7cfb009e08f1964e0297065a855264bc0d9f9386d6b92cf"
    }
  },
  {
    "id": "customized-settings",
    "attempt": 5,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "1f339cdb6a757d564a6250e4f9288860e27f9c9318c76ea1c1e117a11e7ee8db",
    "observed": "Component tests listed only the options a step uses, offered only usable ones, and showed the reason when rules or overrides are off.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest": "baf22a9c3630f6af48c7e61e28ac21b8243e527ee7d740c8c418a6be12e929dd"
    }
  },
  {
    "id": "step-summary-journey",
    "attempt": 5,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "1f339cdb6a757d564a6250e4f9288860e27f9c9318c76ea1c1e117a11e7ee8db",
    "observed": "The panel showed the override, plan mode and task limit without expanding anything, and the step card named the override and limit. Edit opened the override editor. Phone checks confirmed touch size and no overflow.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop": "b4b777fec44f33ea140fb59e3644c578aecf728345baa6d36c0cbfa247757a2c",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone": "7eacfcab1ec25aa357152b39f34e4abc000637baa478a6d16e0c22033aef984a",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-summary.png": "049269f0b107cc5e0b602f8e6942abf860055ad57d3ce6b6c91f1b856b425ebe",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-summary.png": "bbb1a1a64086d703d4576fd6a5c4f2a365281220a76459bd36841cf91435deb2",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-rules.png": "2a6d3715cd6f89f79efdb9aeb8b77f8991b95098f89e443f68ffec3244ca4424",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-rules.png": "df4747f40cf1080cf97be015dc96401824c2a5d795f60cf6097621098a1b203c"
    },
    "review": {
      "desktop/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and the options in use can be read without opening anything.",
        "visual_verdict": "pass",
        "visual": "The override box and options are legible and do not overflow on either layout."
      },
      "phone/summary": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The override and the options in use can be read without opening anything.",
        "visual_verdict": "pass",
        "visual": "The override box and options are legible and do not overflow on either layout."
      },
      "desktop/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      },
      "phone/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The rule, its controls and the removal button are visible without horizontal overflow."
      }
    }
  }
]
```
