---
id: "03-edit-agent-rules"
specification_version: 1
title: "Edit agent rules and prove adversarial review"
status: done
wave: 2
depends_on: ["01-route-by-initial-agent"]
finishes_after: ["02-preserve-rules-in-copies"]
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.5
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
---

# Task 03: Edit agent rules and prove adversarial review

## Summary

Let authors manage rules beside the step agent selector on desktop and phone. Prove the full journey from saving a rule to a review running with the selected agent, and document it.

## In scope

- Rule rows, conflict states, unavailable values, and read-only display.
- Localized copy in every supported locale.
- Desktop and phone browser journeys.
- Public documentation, including that tasks started before the upgrade ignore rules.

## Out of scope

- Rule-aware previews in the task creation dialog.
- New shared picker primitives.

## Acceptance

- An author can create, edit, and remove rules with keyboard or touch, and they survive reload.
- A task started by a matching agent reviews with the rule profile; the move preview shows it beforehand.

## ASCII UI preview

Excerpt from the [plan](plan.md#ascii-ui-preview).

### UI-01: Step editor with rules, desktop

Entry point: Settings, workflow, select a step.

```text
Review Plan                                                   [edit]
--------------------------------------------------------------------
Start [automatically v] with [Codex - 6.3 Astra Medium v] (i)
   If the task started with [Codex  v] use [Claude - Opus v]     [x]
   If the task started with [Claude v] use [Codex - 6.3 ... v]   [x]
   + Add agent rule  (i)

Instructions
[ ... ]
When [the turn ends v] move to [Do nothing (wait for user) v]
+ Add rule
```

Without rules, only `+ Add agent rule` is added below the existing sentence.
The help text says the selector above applies when no rule matches, and that a
task's first step always uses it.

### UI-02: Step editor with rules, phone

```text
Start
[automatically            v]
with
[Codex - 6.3 Astra Medium v]

If the task started with
[Codex                 v] [x]
use
[Claude - Opus            v]

[+ Add agent rule          ]
```

The settings page is the only scroll owner. The profile picker opens the
existing phone sheet. Targets are at least 44 pixels.

### UI-03: Conflict and unavailable states

```text
with [Initial agent session v]
   + Add agent rule (disabled)
   Agent rules need a default agent or a fixed profile.

If the task started with [Codex v] use [! Profile unavailable v] [x]
```

Required: rules sit directly below the agent sentence, the selector stays the
fallback, and each rule reads as one sentence. Wording and spacing are
illustrative. Previews map to AC 002.1 to 002.5.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/orchestrator.go",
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
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go",
    "apps/backend/internal/workflow/controller/agent_rules_test.go",
    "apps/backend/internal/workflow/engine/entrydispatch_test.go",
    "apps/backend/internal/workflow/models/agent_rules.go",
    "apps/backend/internal/workflow/models/agent_rules_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/session_config.go",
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
    "docs/specs/office/system-design/step-entry-dispatch-convergence.md",
    "docs/specs/tasks/requirements/workflow-agent-overrides.md",
    "docs/specs/tasks/system-design/workflow-step-fixed-profile-routing.md"
  ],
  "scenarios": [
    {
      "id": "edit-rules",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.3"
      ],
      "owner": "03-edit-agent-rules",
      "setup": "profiles from two families and one saved unavailable profile",
      "action": "add, change, remove, and reload",
      "expected": "rows match saved rules, used families are not offered, unavailable values stay editable",
      "check": "vitest",
      "surfaces": [
        "desktop/rules",
        "phone/rules"
      ]
    },
    {
      "id": "conflicts-read-only",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.5"
      ],
      "owner": "03-edit-agent-rules",
      "setup": "steps with a session target, session options, and a synced workflow",
      "action": "open the editor",
      "expected": "conflicting controls are disabled with a reason and synced rules are read-only",
      "check": "vitest",
      "surfaces": [
        "desktop/conflict",
        "phone/conflict"
      ]
    },
    {
      "id": "adversarial-review-journey",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.5"
      ],
      "owner": "03-edit-agent-rules",
      "setup": "a start step and a review step, both with fallback profile A and a rule for the mock family selecting profile B",
      "action": "save the review rule in the editor, start a task with A, open the move preview, move to review, then return to the start step",
      "expected": "the start step runs A despite its matching rule, the preview names B, review runs B in its own session, and returning uses A; after removing the review rule, a new task reviews with A",
      "check": "managed Playwright, chromium and mobile-chrome",
      "surfaces": [
        "desktop/journey",
        "phone/journey"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

The scenarios above list setup, action, and expected effect.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/workflow-step-agent-rules.test.tsx components/settings/workflow-step-agent-profile-selector.test.tsx components/settings/workflow-session-config-editor.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project chromium tests/workflow/workflow-conditional-agent.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/workflow/mobile-workflow-conditional-agent.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/components/settings/workflow-step-agent-rules.tsx`
- `apps/web/components/settings/workflow-step-agent-rules.test.tsx`
- `apps/web/components/settings/workflow-step-agent-rules-shared.ts`
- `apps/web/components/settings/workflow-step-agent-profile-selector.tsx`
- `apps/web/components/settings/workflow-step-rules-editor.tsx`
- `apps/web/components/settings/workflow-session-config-editor.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-panels.tsx`
- `apps/web/lib/types/workflow-actions.ts`
- `apps/web/src/locales/en/workflows.json`
- `apps/web/e2e/tests/workflow/workflow-conditional-agent.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-conditional-agent.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts`
- `docs/public/tasks-and-workflows.md`
- `apps/web/src/locales/*/workflows.json`

## Dependencies

Task 01 before starting. Task 02 before completion, so documentation covers import and sync.

## Risks

- E2E profiles share the mock family, so the journey proves a match and removal. Cross-family results are proved in Task 01.
- The selector file is near the 600-line limit; keep rule rows in a new component.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-conditional-agent.md)
- [System design](../../specs/tasks/system-design/workflow-conditional-agent.md)
- `configure_session` rules and `WorkflowInitialSessionSnapshot` as patterns.

## Results

```json
[
  {
    "id": "edit-rules",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "272f11fae9556112dca1320ebd47d79cb89ffc999ba2be217ca29240dc71171d",
    "observed": "Editor tests covered duplicate prevention and unavailable choices. Browser runs saved, reopened and removed a rule with pointer and touch input.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/web-final",
      "~/.cache/kdev-control/runs/conditional/desktop-run",
      "~/.cache/kdev-control/runs/conditional/phone-run"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/web-final": "02cc2cb73fbf050e9f98223ab9ab6608986a383d873df1cac183d24a4e2172a9",
      "~/.cache/kdev-control/runs/conditional/desktop-run": "4a3f0f695dce6a3bb188045452fe031683a6c15484e1563a9e1133318504ddf9",
      "~/.cache/kdev-control/runs/conditional/phone-run": "f222ab0bb0a563b03d11e74866ee8464128f9e139058f962557fc17bd9e5525b",
      "~/.cache/kdev-control/runs/conditional/desktop-rules.png": "a2906b1df1b7ae238217abe75e0c8b431d75fe7bb2f33884d80b2998589662e9",
      "~/.cache/kdev-control/runs/conditional/phone-rules.png": "40b9105970ccae381ed1643f33c53ef2cc2a5709f79a82db32211309e7354c19"
    },
    "review": {
      "desktop/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The controls and removal button remain visible without horizontal overflow."
      },
      "phone/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The controls and removal button remain visible without horizontal overflow."
      }
    }
  },
  {
    "id": "conflicts-read-only",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "272f11fae9556112dca1320ebd47d79cb89ffc999ba2be217ca29240dc71171d",
    "observed": "Component checks covered incompatible and read-only settings. The browser picker showed disabled session choices with rules present.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/web-final",
      "~/.cache/kdev-control/runs/conditional/desktop-run",
      "~/.cache/kdev-control/runs/conditional/phone-run"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/web-final": "02cc2cb73fbf050e9f98223ab9ab6608986a383d873df1cac183d24a4e2172a9",
      "~/.cache/kdev-control/runs/conditional/desktop-run": "4a3f0f695dce6a3bb188045452fe031683a6c15484e1563a9e1133318504ddf9",
      "~/.cache/kdev-control/runs/conditional/phone-run": "f222ab0bb0a563b03d11e74866ee8464128f9e139058f962557fc17bd9e5525b",
      "~/.cache/kdev-control/runs/conditional/desktop-conflict.png": "ee9bff8b5b6b7ee68f2d8fc5ec04fb7660aab28dd60874679cc6c9a467aa978a",
      "~/.cache/kdev-control/runs/conditional/phone-conflict.png": "3317e86717ae50f70db5396b86d2ff9cf7336bd17c1805448ba16fafd66dbeb2"
    },
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker shows which options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker shows which options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      }
    }
  },
  {
    "id": "adversarial-review-journey",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "272f11fae9556112dca1320ebd47d79cb89ffc999ba2be217ca29240dc71171d",
    "observed": "On both projects the mock task started with A, the preview API predicted B, and review used a distinct B session. Returning selected A. After removal the next task used only A.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/web-final",
      "~/.cache/kdev-control/runs/conditional/desktop-run",
      "~/.cache/kdev-control/runs/conditional/phone-run"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/web-final": "02cc2cb73fbf050e9f98223ab9ab6608986a383d873df1cac183d24a4e2172a9",
      "~/.cache/kdev-control/runs/conditional/desktop-run": "4a3f0f695dce6a3bb188045452fe031683a6c15484e1563a9e1133318504ddf9",
      "~/.cache/kdev-control/runs/conditional/phone-run": "f222ab0bb0a563b03d11e74866ee8464128f9e139058f962557fc17bd9e5525b",
      "~/.cache/kdev-control/runs/conditional/desktop-journey.png": "50ead0f6b1f95b05ad5d0fef811bad4e891e1c85ba17c600e4ad04ddf200adb5",
      "~/.cache/kdev-control/runs/conditional/phone-journey.png": "eb4b7039dbeb39d719164d44449ae58f0ae5e1726bc411e782eed9fc6ebbceb9"
    },
    "review": {
      "desktop/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      },
      "phone/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      }
    }
  },
  {
    "id": "edit-rules",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "b2d2ab95ae6179ee33b27ef04735c3ddb84833d2b0240525343d1381386fdee4",
    "observed": "Editor tests covered duplicate prevention and unavailable choices. Browser runs saved, reopened and removed a rule with pointer and touch input.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/web-refresh",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh",
      "~/.cache/kdev-control/runs/conditional/phone-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/web-refresh": "3852fd699bcdbd44167267193b1b3771b7dbfe2895391f01de7a8832407aecbf",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh": "9e2148e4da2e29d7b881ec88c31c0d2b018a219873682f188d288d192a861878",
      "~/.cache/kdev-control/runs/conditional/phone-refresh": "fd5a8c899b7328fd09e92fc58aafb88828d5cbae118ef3d2cdea8f06a2324ccb",
      "~/.cache/kdev-control/runs/conditional/desktop-rules.png": "aedb8d29a83d73d51dd73f3629aae5deec82d0ab2de53ae3a09f49f136ff6426",
      "~/.cache/kdev-control/runs/conditional/phone-rules.png": "ae50b8ab0c8a5ead89a2bad0f75709f2ab9dae57ba4e6fa2c751e737e1304a92"
    },
    "review": {
      "desktop/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The controls and removal button remain visible without horizontal overflow."
      },
      "phone/rules": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "The condition and target sit directly under the fallback.",
        "visual_verdict": "pass",
        "visual": "The controls and removal button remain visible without horizontal overflow."
      }
    }
  },
  {
    "id": "conflicts-read-only",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "b2d2ab95ae6179ee33b27ef04735c3ddb84833d2b0240525343d1381386fdee4",
    "observed": "Component checks covered incompatible and read-only settings. The browser picker showed disabled session choices with rules present.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/web-refresh",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh",
      "~/.cache/kdev-control/runs/conditional/phone-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/web-refresh": "3852fd699bcdbd44167267193b1b3771b7dbfe2895391f01de7a8832407aecbf",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh": "9e2148e4da2e29d7b881ec88c31c0d2b018a219873682f188d288d192a861878",
      "~/.cache/kdev-control/runs/conditional/phone-refresh": "fd5a8c899b7328fd09e92fc58aafb88828d5cbae118ef3d2cdea8f06a2324ccb",
      "~/.cache/kdev-control/runs/conditional/desktop-conflict.png": "ee9bff8b5b6b7ee68f2d8fc5ec04fb7660aab28dd60874679cc6c9a467aa978a",
      "~/.cache/kdev-control/runs/conditional/phone-conflict.png": "3317e86717ae50f70db5396b86d2ff9cf7336bd17c1805448ba16fafd66dbeb2"
    },
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker shows which options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker shows which options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      }
    }
  },
  {
    "id": "adversarial-review-journey",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "b2d2ab95ae6179ee33b27ef04735c3ddb84833d2b0240525343d1381386fdee4",
    "observed": "On both projects the mock task started with A, the preview API predicted B, and review used a distinct B session. Returning selected A. After removal the next task used only A.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/web-refresh",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh",
      "~/.cache/kdev-control/runs/conditional/phone-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/web-refresh": "3852fd699bcdbd44167267193b1b3771b7dbfe2895391f01de7a8832407aecbf",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh": "9e2148e4da2e29d7b881ec88c31c0d2b018a219873682f188d288d192a861878",
      "~/.cache/kdev-control/runs/conditional/phone-refresh": "fd5a8c899b7328fd09e92fc58aafb88828d5cbae118ef3d2cdea8f06a2324ccb",
      "~/.cache/kdev-control/runs/conditional/desktop-journey.png": "50ead0f6b1f95b05ad5d0fef811bad4e891e1c85ba17c600e4ad04ddf200adb5",
      "~/.cache/kdev-control/runs/conditional/phone-journey.png": "eb4b7039dbeb39d719164d44449ae58f0ae5e1726bc411e782eed9fc6ebbceb9"
    },
    "review": {
      "desktop/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      },
      "phone/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      }
    }
  },
  {
    "id": "edit-rules",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "05d408e06beca8e017173231c50314e3971edac7682c396915671224b4c95e4d",
    "observed": "Editor tests covered duplicate prevention and unavailable choices. Browser runs saved, reopened and removed a rule with pointer and touch input.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest": "b5e46954c8f4d1f6996a24b6fb1723dfe73a7120d361b11394fe027593f3806e",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop": "5f1d1d99dbc9b80f1f7b5677ffcabec70200ba365f0f6a428af4a4038f2b8537",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone": "b1d02aa414e3290a1a9e80420241954ba6c68eb2b32103159d609365b65ef3f3",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-rules.png": "c81ebed0bf77bc0ce29961e5d6c97ccf1917ae792f910068f3ca8d35a44bd9ad",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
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
    "id": "conflicts-read-only",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "05d408e06beca8e017173231c50314e3971edac7682c396915671224b4c95e4d",
    "observed": "Component checks covered incompatible and read-only settings. The browser picker showed session choices disabled with the reason above them.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest": "b5e46954c8f4d1f6996a24b6fb1723dfe73a7120d361b11394fe027593f3806e",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop": "5f1d1d99dbc9b80f1f7b5677ffcabec70200ba365f0f6a428af4a4038f2b8537",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone": "b1d02aa414e3290a1a9e80420241954ba6c68eb2b32103159d609365b65ef3f3",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-conflict.png": "469c4f459da0040ba09ab661563a413bc8718a622d11c9b7dfa7a53550dcd9fc",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-conflict.png": "a33cc7a72c86c5f21b9cfffd7d06dff6152cba15d6b7ae2740bfe5e952d3841c"
    },
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      }
    }
  },
  {
    "id": "adversarial-review-journey",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "05d408e06beca8e017173231c50314e3971edac7682c396915671224b4c95e4d",
    "observed": "On both projects the mock task started with A, the preview API predicted B, and review used a distinct B session. Returning selected A. After removal the next task used only A.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop": "5f1d1d99dbc9b80f1f7b5677ffcabec70200ba365f0f6a428af4a4038f2b8537",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone": "b1d02aa414e3290a1a9e80420241954ba6c68eb2b32103159d609365b65ef3f3",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-journey.png": "5f40f06cdabee364d3033819838780b89cf777be69638e9f23f58c771c884122",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-journey.png": "c1dac603fcb5555837b9c78eec6d0be5d37b63b7c2f32c3ec64754fcbb750bb7"
    },
    "review": {
      "desktop/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      },
      "phone/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      }
    }
  },
  {
    "id": "edit-rules",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "b82a9b57b81a992f077c4b1517a55ed50285c073d1afe88923939552e2dfe3ca",
    "observed": "Editor tests covered duplicate prevention and unavailable choices. Browser runs saved, reopened and removed a rule with pointer and touch input.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest": "5fcc52784916330db43eac06b7b0a0034e73470e357ec248b2512d3ecf1a1c20",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop": "ab1462e48789d04761b7313e1977a76089eaaa736863d328ceb96709bf64f0ec",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone": "461feb34181acc69892637e25a351df1f17dddf035743aa8c248aad7959ef03a",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-rules.png": "6c3b5de9c70af9f9135d574c98db89f3ec77a8aabd7911690c7164394b68ee50",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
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
    "id": "conflicts-read-only",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "b82a9b57b81a992f077c4b1517a55ed50285c073d1afe88923939552e2dfe3ca",
    "observed": "Component checks covered incompatible and read-only settings. The browser picker showed session choices disabled with the reason above them.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest": "5fcc52784916330db43eac06b7b0a0034e73470e357ec248b2512d3ecf1a1c20",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop": "ab1462e48789d04761b7313e1977a76089eaaa736863d328ceb96709bf64f0ec",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone": "461feb34181acc69892637e25a351df1f17dddf035743aa8c248aad7959ef03a",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-conflict.png": "469c4f459da0040ba09ab661563a413bc8718a622d11c9b7dfa7a53550dcd9fc",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-conflict.png": "a33cc7a72c86c5f21b9cfffd7d06dff6152cba15d6b7ae2740bfe5e952d3841c"
    },
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      }
    }
  },
  {
    "id": "adversarial-review-journey",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "b82a9b57b81a992f077c4b1517a55ed50285c073d1afe88923939552e2dfe3ca",
    "observed": "On both projects the mock task started with A, the preview API predicted B, and review used a distinct B session. Returning selected A. After removal the next task used only A.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop": "ab1462e48789d04761b7313e1977a76089eaaa736863d328ceb96709bf64f0ec",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone": "461feb34181acc69892637e25a351df1f17dddf035743aa8c248aad7959ef03a",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-journey.png": "5f40f06cdabee364d3033819838780b89cf777be69638e9f23f58c771c884122",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-journey.png": "c1dac603fcb5555837b9c78eec6d0be5d37b63b7c2f32c3ec64754fcbb750bb7"
    },
    "review": {
      "desktop/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      },
      "phone/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      }
    }
  },
  {
    "id": "edit-rules",
    "attempt": 5,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "1778ee28de8752e2ac282f6ea88366a47d862f9587120d74d802db42bd0e3658",
    "observed": "Editor tests covered duplicate prevention and unavailable choices. Browser runs saved, reopened and removed a rule with pointer and touch input.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop": "af238e54f36ee97d6f80393b05a6265617df4a1c96841d22c5a96c80edb58c79",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone": "6cc73b248e96fb94565489a19d9b3d063a9077de8608dfb0a15532c1b4789d8f",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-rules.png": "c81ebed0bf77bc0ce29961e5d6c97ccf1917ae792f910068f3ca8d35a44bd9ad",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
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
    "id": "conflicts-read-only",
    "attempt": 5,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "1778ee28de8752e2ac282f6ea88366a47d862f9587120d74d802db42bd0e3658",
    "observed": "Component checks covered incompatible and read-only settings. The browser picker showed session choices disabled with the reason above them.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop": "af238e54f36ee97d6f80393b05a6265617df4a1c96841d22c5a96c80edb58c79",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone": "6cc73b248e96fb94565489a19d9b3d063a9077de8608dfb0a15532c1b4789d8f",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-conflict.png": "469c4f459da0040ba09ab661563a413bc8718a622d11c9b7dfa7a53550dcd9fc",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-conflict.png": "a33cc7a72c86c5f21b9cfffd7d06dff6152cba15d6b7ae2740bfe5e952d3841c"
    },
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      }
    }
  },
  {
    "id": "adversarial-review-journey",
    "attempt": 5,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "1778ee28de8752e2ac282f6ea88366a47d862f9587120d74d802db42bd0e3658",
    "observed": "On both projects the mock task started with A, the preview API predicted B, and review used a distinct B session. Returning selected A. After removal the next task used only A.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-desktop": "af238e54f36ee97d6f80393b05a6265617df4a1c96841d22c5a96c80edb58c79",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-phone": "6cc73b248e96fb94565489a19d9b3d063a9077de8608dfb0a15532c1b4789d8f",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-journey.png": "5f40f06cdabee364d3033819838780b89cf777be69638e9f23f58c771c884122",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-journey.png": "c1dac603fcb5555837b9c78eec6d0be5d37b63b7c2f32c3ec64754fcbb750bb7"
    },
    "review": {
      "desktop/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      },
      "phone/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr/shots/phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      }
    }
  },
  {
    "id": "edit-rules",
    "attempt": 6,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "d2044c9931384307152897e38639547da8114833930b665aadc69525b040d83a",
    "observed": "Editor tests covered duplicate prevention and unavailable choices. Browser runs saved, reopened and removed a rule with pointer and touch input.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop": "ba18642fc9c6ff2f73e4195ec70e69f7eef43de836746f7ca9d8fc912de54a09",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone": "05bd18ce0b1d4586341e7ffa33f82ff16324a3a5c2f83fd263f047ac4bd86164",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-rules.png": "c81ebed0bf77bc0ce29961e5d6c97ccf1917ae792f910068f3ca8d35a44bd9ad",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-rules.png": "5592ec044b5baa2999c72dd34071c28c76aeb013ebcf3432142d3fd333a89903"
    },
    "review": {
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
    "id": "conflicts-read-only",
    "attempt": 6,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "d2044c9931384307152897e38639547da8114833930b665aadc69525b040d83a",
    "observed": "Component checks covered incompatible and read-only settings. The browser picker showed session choices disabled with the reason above them.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop": "ba18642fc9c6ff2f73e4195ec70e69f7eef43de836746f7ca9d8fc912de54a09",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone": "05bd18ce0b1d4586341e7ffa33f82ff16324a3a5c2f83fd263f047ac4bd86164",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-conflict.png": "469c4f459da0040ba09ab661563a413bc8718a622d11c9b7dfa7a53550dcd9fc",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-conflict.png": "a33cc7a72c86c5f21b9cfffd7d06dff6152cba15d6b7ae2740bfe5e952d3841c"
    },
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      }
    }
  },
  {
    "id": "adversarial-review-journey",
    "attempt": 6,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "d2044c9931384307152897e38639547da8114833930b665aadc69525b040d83a",
    "observed": "On both projects the mock task started with A, the preview API predicted B, and review used a distinct B session. Returning selected A. After removal the next task used only A.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop": "ba18642fc9c6ff2f73e4195ec70e69f7eef43de836746f7ca9d8fc912de54a09",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone": "05bd18ce0b1d4586341e7ffa33f82ff16324a3a5c2f83fd263f047ac4bd86164",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-journey.png": "5f40f06cdabee364d3033819838780b89cf777be69638e9f23f58c771c884122",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-journey.png": "c1dac603fcb5555837b9c78eec6d0be5d37b63b7c2f32c3ec64754fcbb750bb7"
    },
    "review": {
      "desktop/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      },
      "phone/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      }
    }
  },
  {
    "id": "edit-rules",
    "attempt": 7,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "5126440705685a5a7f2cd43ef2208ce2ade69bf15f808569f26d8db5aa079d2d",
    "observed": "Editor tests covered duplicate prevention and unavailable choices. Browser runs saved, reopened and removed a rule with pointer and touch input.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest": "baf22a9c3630f6af48c7e61e28ac21b8243e527ee7d740c8c418a6be12e929dd",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop": "b4b777fec44f33ea140fb59e3644c578aecf728345baa6d36c0cbfa247757a2c",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone": "7eacfcab1ec25aa357152b39f34e4abc000637baa478a6d16e0c22033aef984a",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-rules.png": "2a6d3715cd6f89f79efdb9aeb8b77f8991b95098f89e443f68ffec3244ca4424",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-rules.png": "df4747f40cf1080cf97be015dc96401824c2a5d795f60cf6097621098a1b203c"
    },
    "review": {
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
  },
  {
    "id": "conflicts-read-only",
    "attempt": 7,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "5126440705685a5a7f2cd43ef2208ce2ade69bf15f808569f26d8db5aa079d2d",
    "observed": "Component checks covered incompatible and read-only settings. The browser picker showed session choices disabled with the reason above them.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest": "baf22a9c3630f6af48c7e61e28ac21b8243e527ee7d740c8c418a6be12e929dd",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop": "b4b777fec44f33ea140fb59e3644c578aecf728345baa6d36c0cbfa247757a2c",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone": "7eacfcab1ec25aa357152b39f34e4abc000637baa478a6d16e0c22033aef984a",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-conflict.png": "3d4ce6f68ec263db8468f9f56f83eaf164860248a62f142782a41480edf30591",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-conflict.png": "382183d8a391b7335d1a488db4a347ee9094e354f041362650228f6062671c43"
    },
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker states why its session options are unavailable.",
        "visual_verdict": "pass",
        "visual": "Disabled session options are visually distinct from selectable profiles."
      }
    }
  },
  {
    "id": "adversarial-review-journey",
    "attempt": 7,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "5126440705685a5a7f2cd43ef2208ce2ade69bf15f808569f26d8db5aa079d2d",
    "observed": "On both projects the mock task started with A, the preview API predicted B, and review used a distinct B session. Returning selected A. After removal the next task used only A.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop": "b4b777fec44f33ea140fb59e3644c578aecf728345baa6d36c0cbfa247757a2c",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone": "7eacfcab1ec25aa357152b39f34e4abc000637baa478a6d16e0c22033aef984a",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-journey.png": "afedbe4d60f77d583757bd8d83ef071739a099204e351f6287f79edf74d9fde7",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-journey.png": "3acc84fd5a7af5bd5a27a3b812d93bc0494ba29ead9c2e8ece8521a50c2f917d"
    },
    "review": {
      "desktop/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      },
      "phone/journey": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains editable in the same step panel.",
        "visual_verdict": "pass",
        "visual": "The fallback and saved selection are legible together."
      }
    }
  }
]
```
