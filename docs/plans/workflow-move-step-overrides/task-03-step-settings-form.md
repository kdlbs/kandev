---
id: "03-step-settings-form"
specification_version: 1
title: "Step settings section in the shared move options form"
status: done
wave: 3
depends_on:
  - "01-entry-options-contract-and-overlay"
  - "02-model-config-application-and-preview"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.6
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 03: Step settings section in the shared move options form

## Summary

Add a collapsible **Step settings** section to `WorkflowMoveOptionsFields`.
Every surface that uses the shared form (stepper, chat, passthrough, and the
touch Drawer) gets it, sends the new payload fields, and shows the overridden
preview.

## Scope

- Extend `WorkflowMoveEntryOptions` and `normalizeWorkflowMoveEntryOptions` in
  `lib/api/domains/kanban-api.ts`.
- Extend `WorkflowMoveOptionsDraft` and `workflowMoveOptionsPayload`, omitting
  defaults.
- Add `workflow-move-step-settings.tsx` with these controls: profile (from
  `useHandoffProfiles`), `ModelConfigSelector` bound to the recipient agent's
  capability data, mode, and plan-mode and auto-start segmented controls.
  Hide the session-mode, model, and option controls for passthrough and
  Office.
- Clear unsupported model, option, and mode values when the profile changes.
- Render the preview `move_override` source label.
- Add i18n keys to `task.json` in every supported locale. Afterwards, revert
  unrelated catalog churn from the generators.

## Exclusions

- Any new surface. The section appears only where the shared form already
  renders.

## ASCII UI preview

See UI-01 (desktop) and UI-02 (phone) in [plan.md](plan.md#ascii-ui-preview).
Required: the section is collapsed by default, controls appear in the order
Agent profile, Model, Mode, Plan mode, Start agent, each starts at
**Step default**, a persistence hint follows, the phone layout is one column
with a fixed footer, and touch targets are at least 44 pixels.

## Implementation acceptance

1. An untouched form submits exactly today's payload, and the direct actions
   are unchanged.
2. Selecting a profile, model, and Start agent: On submits `agent_profile_id`,
   `model`, and `auto_start: true`. Changing the profile clears a model the new
   agent does not support.
3. Passthrough and Office recipients show no model, option, or mode controls.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/session-config-set-rule-settings.test.tsx",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/task/workflow-move-options-form.test.tsx",
    "apps/web/components/task/workflow-move-options.test.ts",
    "apps/web/components/task/workflow-move-options.tsx",
    "apps/web/components/task/workflow-move-preview-footer.tsx",
    "apps/web/components/task/workflow-move-preview.test.tsx",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/components/task/workflow-move-proceed-button.test.tsx",
    "apps/web/components/task/workflow-move-step-settings-fields.tsx",
    "apps/web/components/task/workflow-move-step-settings-model.test.ts",
    "apps/web/components/task/workflow-move-step-settings-model.ts",
    "apps/web/components/task/workflow-move-step-settings.test.tsx",
    "apps/web/components/task/workflow-move-step-settings.tsx",
    "apps/web/components/task/workflow-step-disclosure-move-controls.tsx",
    "apps/web/components/task/workflow-stepper-keyboard.test.tsx",
    "apps/web/components/task/workflow-stepper.test.tsx",
    "apps/web/components/task/workflow-stepper.tsx",
    "apps/web/hooks/domains/kanban/use-workflow-move-preview-overrides.test.ts",
    "apps/web/hooks/domains/kanban/use-workflow-move-preview.ts",
    "apps/web/lib/api/domains/kanban-api-move-overrides.test.ts",
    "apps/web/lib/api/domains/kanban-api.ts",
    "apps/web/lib/api/domains/workflow-move-preview-types.ts",
    "apps/web/lib/api/domains/workflow-move-session-overrides.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "form",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.2",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.6"
      ],
      "owner": "03-step-settings-form",
      "setup": "The shared move options form with configurable, passthrough, and Office recipients",
      "action": "Render Step settings, change profile, model, and toggles, and build the payload and preview request",
      "expected": "Controls render per recipient, another agent's profile clears model and mode, the preview shows overrides, only changes are sent, and touch layouts use the Drawer",
      "check": "Vitest over the step settings, options, preview, preview hook, and API override tests; desktop and phone captures",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

Run from the repository root. Each scenario's log and capture are kept
in `~/.cache/kdev-control/runs/one-off-step-overrides/`.

```bash
(cd apps/web && pnpm exec vitest run components/task/workflow-move-step-settings.test.tsx components/task/workflow-move-step-settings-model.test.ts components/task/workflow-move-options.test.ts components/task/workflow-move-options-form.test.tsx components/task/workflow-move-preview.test.tsx hooks/domains/kanban/use-workflow-move-preview-overrides.test.ts lib/api/domains/kanban-api-move-overrides.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
```

## Likely files

- `apps/web/lib/api/domains/kanban-api.ts`, plus its test
- `apps/web/components/task/workflow-move-options.tsx`
- A new `apps/web/components/task/workflow-move-step-settings.tsx`, plus its
  test
- `apps/web/components/task/workflow-move-preview.tsx`
- `apps/web/src/locales/*/task.json`

## Risks

- `ModelConfigSelector` expects live session capability data. For a profile
  that is not yet running, use the profile's cached capability data, as
  `workflow-session-config-rule-card.tsx` does.

## Results

```json
[
  {
    "id": "form",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "cb45783cf81dd452a55bb696a3a4fc22eeedee37e919523b74a288a2a5c9b4c6",
    "observed": "Controls render per recipient, another agent's profile clears model and mode, the preview shows overrides, only changes are sent, and touch layouts use the Drawer. Every command exited 0: 54 Vitest tests passed, 61 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/03-form.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/03-form.txt": "071456bc69a78ababad16b10bdbb1b3139dc5deb9ffb174ae68af521db9a3ea3",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One collapsible section below the existing options; only changed controls carry a marker and reset.",
        "visual": "Labels, selects, and toggles align in one column inside the popover; amber marks only the changed model and Start agent."
      },
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same controls as desktop in one Drawer column with no extra chrome.",
        "visual": "Touch-sized selects and toggles with readable labels; the changed Start agent is amber with a reset icon."
      }
    }
  },
  {
    "id": "form",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "77a138668785ab8eba1b5f05d9bf7bc343f188188c9e7cbda377526cc4601443",
    "observed": "Controls render per recipient, another agent's profile clears model and mode, the preview shows overrides, only changes are sent, and touch layouts use the Drawer. Every command exited 0: 58 Vitest tests passed, 65 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/03-form-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/03-form-r3.txt": "8e22afb3e71b9edbe9cf8d69466a403da84cb1df9d9e9e716f2fcede7797c860",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One collapsible section below the existing options; only changed controls carry a marker and reset.",
        "visual": "Labels, selects, and toggles align in one column inside the popover; amber marks only the changed model and Start agent."
      },
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Same controls as desktop in one Drawer column with no extra chrome.",
        "visual": "Touch-sized selects and toggles with readable labels; the changed Start agent is amber with a reset icon."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  }
]
```
