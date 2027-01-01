---
id: "07-step-editor-redesign"
specification_version: 1
title: "Redesign the workflow step editor"
status: done
wave: 6
depends_on: ["06-completion-and-conversation-sources"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-004
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-005
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.5
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.5
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.5
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.8
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.13
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.2
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.11
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
---

# Task 07: Redesign the workflow step editor

## Summary

Show each step as a card with its agent, settings and moves, list only the settings a step uses, and make the agent picker name the conversations a step can continue.

## In scope

- Step cards with move lanes, and stacked cards on phones.
- Step settings as a list with one searchable add menu.
- The header, move list, agent picker, override summary and quieter notes.
- Localized copy, browser tests and public documentation.

## Out of scope

- New workflow behavior or stored fields.
- The workflow stepper on tasks.

## Acceptance

- An author can review a step without expanding anything.
- A flow with backward moves is readable from the cards.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/profile-edit/script-editor.test.tsx",
    "apps/web/components/settings/profile-edit/script-editor.tsx",
    "apps/web/components/settings/workflow-card.tsx",
    "apps/web/components/settings/workflow-compact-row.tsx",
    "apps/web/components/settings/workflow-completion-condition-control.tsx",
    "apps/web/components/settings/workflow-cycle-diagnostic.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-panels.tsx",
    "apps/web/components/settings/workflow-pipeline-editor.tsx",
    "apps/web/components/settings/workflow-session-config-carry-warning.tsx",
    "apps/web/components/settings/workflow-session-config-editor.test.tsx",
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-target-surfaces.tsx",
    "apps/web/components/settings/workflow-session-target-validation.test.ts",
    "apps/web/components/settings/workflow-session-target-validation.ts",
    "apps/web/components/settings/workflow-step-agent-label.ts",
    "apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.tsx",
    "apps/web/components/settings/workflow-step-agent-rules.test.tsx",
    "apps/web/components/settings/workflow-step-agent-rules.tsx",
    "apps/web/components/settings/workflow-step-card-details.ts",
    "apps/web/components/settings/workflow-step-cards.test.tsx",
    "apps/web/components/settings/workflow-step-cards.tsx",
    "apps/web/components/settings/workflow-step-flow-lanes.tsx",
    "apps/web/components/settings/workflow-step-flow.test.ts",
    "apps/web/components/settings/workflow-step-flow.ts",
    "apps/web/components/settings/workflow-step-option-controls.tsx",
    "apps/web/components/settings/workflow-step-options-section.test.tsx",
    "apps/web/components/settings/workflow-step-options-section.tsx",
    "apps/web/components/settings/workflow-step-options.ts",
    "apps/web/components/settings/workflow-step-overrides.tsx",
    "apps/web/components/settings/workflow-step-panel-header.tsx",
    "apps/web/components/settings/workflow-step-prompt-section.tsx",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-step-rules.test.ts",
    "apps/web/components/settings/workflow-step-rules.ts",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/e2e/helpers/workflow-completion-capture.ts",
    "apps/web/e2e/helpers/workflow-step-layout.ts",
    "apps/web/e2e/pages/workflow-settings-page.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-pr-events.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-task-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-profile.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-import-export.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-pr-merged.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-restore-editor-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-autocomplete.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-task-completion.spec.ts",
    "apps/web/eslint.i18n.options.mjs",
    "apps/web/scripts/vitest-reviewed-projects.json",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/_verbatim.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-import-export.md",
    "docs/public/workflow-sync.md",
    "docs/public/workflow-tips.md",
    "docs/specs/tasks/requirements/workflow-conditional-agent.md",
    "docs/specs/tasks/requirements/workflow-profile-session-lifecycle.md",
    "docs/specs/tasks/system-design/workflow-completion.md",
    "docs/specs/tasks/system-design/workflow-conditional-agent.md",
    "docs/specs/tasks/system-design/workflow-import-profile-selection.md",
    "docs/specs/tasks/system-design/workflow-profile-session-lifecycle.md"
  ],
  "scenarios": [
    {
      "id": "step-options",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.3",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.5"
      ],
      "owner": "07-step-editor-redesign",
      "setup": "steps with default and changed settings, final and non-final",
      "action": "search, add, edit and remove options, then save",
      "expected": "only used options are listed, unusable options are not offered, and removal restores defaults",
      "check": "vitest and playwright chromium, mobile-chrome",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "step-cards",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.5"
      ],
      "owner": "07-step-editor-redesign",
      "setup": "a workflow with forward, backward and manual connections",
      "action": "read the cards and select a step by keyboard and touch",
      "expected": "each move and trigger is shown; phones stack the cards and reveal the panel",
      "check": "vitest and playwright chromium, mobile-chrome",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "header-and-moves",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.3",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.5"
      ],
      "owner": "07-step-editor-redesign",
      "setup": "a step with moves",
      "action": "rename in place, set the start step, and change a move trigger",
      "expected": "focus returns to the name, one start step remains, and the move keeps its destination",
      "check": "vitest and playwright chromium",
      "surfaces": []
    },
    {
      "id": "conversation-picker",
      "ac": [
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.8",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.13",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.2",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.11",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.1"
      ],
      "owner": "07-step-editor-redesign",
      "setup": "earlier steps with fixed, default and no agents",
      "action": "open, search and choose in the picker",
      "expected": "eligible steps are named, the lifecycle row stays visible, and the choice survives reload",
      "check": "vitest and playwright chromium, mobile-chrome",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/settings/workflow)
(cd apps/web && pnpm e2e:run --project chromium tests/workflow/workflow-settings.spec.ts tests/workflow/workflow-conditional-agent.spec.ts tests/workflow/workflow-session-targeting.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/workflow/mobile-workflow-settings.spec.ts tests/workflow/mobile-workflow-conditional-agent.spec.ts tests/workflow/mobile-workflow-session-targeting.spec.ts)
```

## Files likely touched

- `apps/web/components/settings/workflow-card.tsx`
- `apps/web/components/settings/workflow-completion-condition-control.tsx`
- `apps/web/components/settings/workflow-cycle-diagnostic.test.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-helpers.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-panels.tsx`
- `apps/web/components/settings/workflow-pipeline-editor.tsx`
- `apps/web/components/settings/workflow-session-config-carry-warning.tsx`
- `apps/web/components/settings/workflow-session-config-editor.test.tsx`
- `apps/web/components/settings/workflow-session-config-editor.tsx`
- `apps/web/components/settings/workflow-session-target-surfaces.tsx`
- `apps/web/components/settings/workflow-session-target-validation.test.ts`
- `apps/web/components/settings/workflow-session-target-validation.ts`
- `apps/web/components/settings/workflow-step-agent-label.ts`
- `apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx`
- `apps/web/components/settings/workflow-step-agent-profile-selector.tsx`
- `apps/web/components/settings/workflow-step-agent-rules.test.tsx`
- `apps/web/components/settings/workflow-step-agent-rules.tsx`
- `apps/web/components/settings/workflow-step-card-details.ts`
- `apps/web/components/settings/workflow-step-cards.test.tsx`
- `apps/web/components/settings/workflow-step-cards.tsx`
- `apps/web/components/settings/workflow-step-flow-lanes.tsx`
- `apps/web/components/settings/workflow-step-flow.test.ts`
- `apps/web/components/settings/workflow-step-flow.ts`
- `apps/web/components/settings/workflow-step-option-controls.tsx`
- `apps/web/components/settings/workflow-step-options-section.test.tsx`
- `apps/web/components/settings/workflow-step-options-section.tsx`
- `apps/web/components/settings/workflow-step-options.ts`
- `apps/web/components/settings/workflow-step-overrides.tsx`
- `apps/web/components/settings/workflow-step-panel-header.tsx`
- `apps/web/components/settings/workflow-step-rules-editor.tsx`
- `apps/web/components/settings/workflow-step-rules.test.ts`
- `apps/web/components/settings/workflow-step-rules.ts`
- `apps/web/e2e/helpers/workflow-completion-capture.ts`
- `apps/web/e2e/helpers/workflow-step-layout.ts`
- `apps/web/e2e/pages/workflow-settings-page.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-cancel-completion.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-pr-events.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-session-targeting.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-task-completion.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-agent-profile.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-agent-switch.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-conditional-agent-helpers.ts`
- `apps/web/e2e/tests/workflow/workflow-pr-merged.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-restore-editor-helpers.ts`
- `apps/web/e2e/tests/workflow/workflow-session-targeting.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-settings.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-step-autocomplete.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-task-completion.spec.ts`
- `apps/web/src/locales/en/workflows.json`
- `apps/web/src/locales/fr/_verbatim.json`
- `apps/web/src/locales/fr/workflows.json`
- `apps/web/src/locales/ja/workflows.json`
- `apps/web/src/locales/ko/workflows.json`
- `apps/web/src/locales/pseudo/workflows.json`
- `apps/web/src/locales/pt-pt/workflows.json`
- `apps/web/src/locales/zh-cn/workflows.json`
- `apps/web/src/locales/zh-hk/agents.json`
- `apps/web/src/locales/zh-hk/github.json`
- `apps/web/src/locales/zh-hk/gitlab.json`
- `apps/web/src/locales/zh-hk/integrations.json`
- `apps/web/src/locales/zh-hk/stats.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-hk/workflows.json`
- `apps/web/src/locales/zh-tw/github.json`
- `apps/web/src/locales/zh-tw/gitlab.json`
- `apps/web/src/locales/zh-tw/integrations.json`
- `apps/web/src/locales/zh-tw/stats.json`
- `apps/web/src/locales/zh-tw/system.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/src/locales/zh-tw/workflows.json`
- `docs/public/tasks-and-workflows.md`
- `docs/public/workflow-import-export.md`
- `docs/public/workflow-sync.md`
- `docs/public/workflow-tips.md`
- `docs/specs/tasks/requirements/workflow-conditional-agent.md`
- `docs/specs/tasks/requirements/workflow-profile-session-lifecycle.md`
- `docs/specs/tasks/system-design/workflow-completion.md`
- `docs/specs/tasks/system-design/workflow-conditional-agent.md`
- `docs/specs/tasks/system-design/workflow-import-profile-selection.md`
- `docs/specs/tasks/system-design/workflow-profile-session-lifecycle.md`

## Dependencies

Task 06.

## Risks

- Many browser tests use the old controls, so the shared page object changes first.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-conditional-agent.md)
- [Session lifecycle requirements](../../specs/tasks/requirements/workflow-profile-session-lifecycle.md)
- [System design](../../specs/tasks/system-design/workflow-conditional-agent.md)

## Results

```json
[
  {
    "id": "step-options",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ca2287d6b2160725455446f43ea9bcf21018e5108fe4c5bc85cbf288b9f27555",
    "observed": "Options were searched, added, edited, saved and removed. Only used options were listed, and unusable ones were not offered.",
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
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-options.png": "313dbb77e6a0f004ecf52b81b69eef36cff53b857f640598cf450129d0f6e48f",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-options.png": "1ece1d8358f20bcbfe1f2e9de7fa3403bff6fb1c22ae686c0ecaef88b0c11018"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-options.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each option in use is one row with its value and a remove button.",
        "visual_verdict": "pass",
        "visual": "Labels, values and remove buttons align; phone rows wrap the control below its label."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-options.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each option in use is one row with its value and a remove button.",
        "visual_verdict": "pass",
        "visual": "Labels, values and remove buttons align; phone rows wrap the control below its label."
      }
    }
  },
  {
    "id": "step-cards",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ca2287d6b2160725455446f43ea9bcf21018e5108fe4c5bc85cbf288b9f27555",
    "observed": "Cards showed forward, backward and manual moves with their triggers. A step was selected by keyboard on desktop and by touch on a phone, where cards stack.",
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
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-cards.png": "49979e9734ba209afdf23ed68decf7bf75a35d71e0a65cd99a55797773ed4af9",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-cards.png": "479e03a69e75ed81dfb83595683a82febdf653368c758e7da3ee108db5df05bc"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-cards.png",
        "simplicity_verdict": "pass",
        "simplicity": "Cards carry one agent line and one detail line, with a label on each arrow.",
        "visual_verdict": "pass",
        "visual": "Arrows, labels and the selected card are legible; the phone lists other moves as text."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-cards.png",
        "simplicity_verdict": "pass",
        "simplicity": "Cards carry one agent line and one detail line, with a label on each arrow.",
        "visual_verdict": "pass",
        "visual": "Arrows, labels and the selected card are legible; the phone lists other moves as text."
      }
    }
  },
  {
    "id": "header-and-moves",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ca2287d6b2160725455446f43ea9bcf21018e5108fe4c5bc85cbf288b9f27555",
    "observed": "The name was edited in place and focus returned to it. One start step remained, and a changed trigger kept its destination.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest": "baf22a9c3630f6af48c7e61e28ac21b8243e527ee7d740c8c418a6be12e929dd",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop": "b4b777fec44f33ea140fb59e3644c578aecf728345baa6d36c0cbfa247757a2c"
    }
  },
  {
    "id": "conversation-picker",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ca2287d6b2160725455446f43ea9bcf21018e5108fe4c5bc85cbf288b9f27555",
    "observed": "The picker named earlier steps, marked the previous one and kept its choice after reload. On a phone the lifecycle row stayed fixed while searching.",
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
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-picker.png": "e1c31c2d331f808fea71b83edee253064e0279fa0bde8ae9cf4a35c0603a849d",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-picker.png": "ef11fd0f49b2733c67cb98b00d3e9450a927c7abe082852da737dcb5ea830376"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "Conversations and agents are two groups in one list.",
        "visual_verdict": "pass",
        "visual": "The previous-step badge and the current choice are clear, and nothing is clipped."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "Conversations and agents are two groups in one list.",
        "visual_verdict": "pass",
        "visual": "The previous-step badge and the current choice are clear, and nothing is clipped."
      }
    }
  }
]
```
