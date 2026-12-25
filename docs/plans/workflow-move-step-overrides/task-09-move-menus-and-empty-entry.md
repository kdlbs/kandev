---
id: "09-move-menus-and-empty-entry"
specification_version: 1
title: "Step settings in Move menus, and no predicted turn for an empty entry"
status: done
wave: 9
depends_on:
  - "08-review-remediation"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 09: Step settings in Move menus, and no predicted turn for an empty entry

## Summary

The user's test round found two gaps. The single-task **Move to** step menus
showed only the original move options, with no Step settings or preview. The
preview also predicted a turn for an auto-start entry that the runtime skips
because its composed prompt is empty. See the 2026-12-17 entry under
Decisions in the plan.

## In scope

- Give the inline context menu form, the **Move with options** Dialog and
  Drawer, and the phone task sheet form a preview target built from the
  opened step's task and workflow.
- Predict `no_prompt` when the entry reuses an already-prompted started
  session and composes no prompt text. Start agent then defaults to Off.

## Out of scope

- Bulk moves, which have no options form.
- The board card menu, which has no options form.
- Re-sending the task description on such an entry. That would change the
  runtime and needs its own decision.

## Acceptance

- The sidebar context menu form shows the preview and Step settings, and a
  model chosen there reaches the session without changing the primary.
- The phone task switcher's **Move with options** Drawer shows Step settings
  with touch-sized controls.
- The preview reports `no_prompt` exactly when the runtime would send nothing.

## ASCII UI preview

Desktop sidebar context menu, step submenu with Step settings expanded. The
form keeps the stepper's controls in a narrower column.

```text
+ Move to >+ Workflow step >+ Verify  >+--------------------------+
                                       | [ ] Reset agent context  |
                                       | [ ] Skip step prompt     |
                                       | Instructions             |
                                       | [______________________] |
                                       | v Step settings 1 changed|
                                       |  Agent profile [ ...  v ]|
                                       |  Model (amber) [Smart v ]|
                                       |  Plan mode   ( On | Off )|
                                       |  Start agent ( On | Off )|
                                       | Preview: Same session    |
                                       |                  [Move]  |
                                       +--------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_empty_prompt_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_test.go",
    "apps/web/components/task/mobile/mobile-task-move-options.tsx",
    "apps/web/components/task/task-move-context-menu-items.tsx",
    "apps/web/components/task/task-move-context-menu.tsx",
    "apps/web/components/task/task-palette-move.test.tsx",
    "apps/web/components/task/task-switcher-context-menu-move-items.tsx",
    "apps/web/components/task/workflow-stepper.test.tsx",
    "apps/web/e2e/tests/workflow/mobile-workflow-step-settings-move.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-context-menu.spec.ts"
  ],
  "scenarios": [
    {
      "id": "empty-entry",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3"
      ],
      "owner": "09-move-menus-and-empty-entry",
      "setup": "An auto-start step without a prompt and a started session with and without prompt history",
      "action": "Preview the move with and without a step prompt, instructions, a workflow prompt, plan mode, and a task description",
      "expected": "Dispatch is no_prompt and Start agent defaults to Off only when the reused session would receive no text",
      "check": "go test ./internal/orchestrator -run EmptyEntryPrompt",
      "surfaces": []
    },
    {
      "id": "menu-desktop",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1"
      ],
      "owner": "09-move-menus-and-empty-entry",
      "setup": "A task with a primary session in a two-step workflow",
      "action": "Open the sidebar task Move menu, expand Step settings in the step submenu, choose Mock Smart, and move",
      "expected": "The preview and Step settings show, the move sends only the model, and the primary session runs Mock Smart",
      "check": "vitest components/task/task-palette-move.test.tsx workflow-stepper.test.tsx and e2e chromium workflow-step-settings-move-context-menu.spec.ts",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "menu-phone",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1"
      ],
      "owner": "09-move-menus-and-empty-entry",
      "setup": "Phone viewport and a task with a primary session",
      "action": "Open Move with options from the task switcher, expand Step settings, tap Start agent Off, and move",
      "expected": "Step settings show in the Drawer with 44-pixel targets and no horizontal overflow, and the move sends auto_start false",
      "check": "e2e mobile-chrome mobile-workflow-step-settings-move.spec.ts",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator/... ./internal/task/handlers/...)
(cd apps/web && pnpm exec vitest run components/task/task-palette-move.test.tsx)
(cd apps/web && KDEV_PILOT_MEDIA=1 pnpm run e2e:run --host -- --project=chromium tests/workflow/workflow-step-settings-move-context-menu.spec.ts)
(cd apps/web && KDEV_PILOT_MEDIA=1 pnpm run e2e:run --host -- --project=mobile-chrome tests/workflow/mobile-workflow-step-settings-move.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

The inputs listed in Scenarios.

## Risks

Model and profile pickers open their own popups inside the context menu. A
popup that the menu treats as an outside press would close the menu; the
desktop E2E covers this. The preview cannot see a queued handoff message, so
an entry that drains one can still send a turn the preview did not predict.

## Results

```json
[
  {
    "id": "empty-entry",
    "attempt": 1,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "observed": "An auto-start entry with no step prompt on a prompted started session predicts no_prompt and Start agent Off; a step prompt, instructions, a workflow prompt, plan mode, a session without prompt history and a task description, and a session not yet started each predict prompt. The new cases failed with dispatch prompt before the fix; the two deferred-dispatch fixtures now carry a step prompt so they keep testing deferral.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-r1.txt"
    ],
    "verdict": "pass",
    "digest": "b5ee3435b521d7d6714bcb9edf5deff5ad471e018201bd8c52f63ac2ccd08b85",
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-r1.txt": "3486bd40ab9b0211969e1c2791fe296d13ee528068f28943400cc6c0fd1bb0ae"
    }
  },
  {
    "id": "menu-desktop",
    "attempt": 1,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "observed": "The sidebar task Move menu's step submenu shows the move preview and Step settings; choosing Mock Smart counts one change, the move sends only the model, the primary session runs Mock Smart, and the primary does not change. The options surface previews the same task, workflow, and step it submits, and the stepper tests pass with the move-options mock exporting workflowMoveDraftReady.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-r1.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-r1.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The submenu reuses the shared form: the original options, then Step settings, the preview, and Move. No menu-specific controls.",
        "visual": "The form is 20rem wide like the stepper popover, the changed model is amber with its reset icon, and the submenu scrolls inside the viewport when Step settings is expanded."
      }
    },
    "digest": "b5ee3435b521d7d6714bcb9edf5deff5ad471e018201bd8c52f63ac2ccd08b85",
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-r1.txt": "5c0bbf2b14917c66c2c8c644acbb91faf6d6b7149c58d776f8d5b39d68f1b36c",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-r1.txt": "8c90430775bf5575f0587afd1895fbd5b852d57f11ea4ece0048a4eadfb39ce0",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png": "7dc21df9eea7492c48d37d30f7980edbffcec2b4123d672ff10ae645f97e9432"
    }
  },
  {
    "id": "menu-phone",
    "attempt": 1,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "observed": "Move with options from the phone task switcher opens the Drawer with Step settings; Start agent Off is at least 44 pixels tall, the document has no horizontal overflow, and the move sends auto_start false. The run covers the whole phone spec, 4 passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-r4.txt"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The task sheet Drawer shows the same single-column Step settings as the next-step Drawer.",
        "visual": "Labels sit above full-width controls with 44-pixel targets, and the changed Start agent row is amber with its reset icon."
      }
    },
    "digest": "b5ee3435b521d7d6714bcb9edf5deff5ad471e018201bd8c52f63ac2ccd08b85",
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-r4.txt": "b2efee6ee9d9b39b85eb356e39455e12bc55cc03bd10ee9916b7c9dfbf5788f5",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png": "d2f72950ef1dd3d036d78cb58d089e65c735f3833ac8186f4977d0602adcb787"
    }
  },
  {
    "id": "empty-entry",
    "attempt": 2,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "bcd933b41649964fa88341300611f96f8a5bc499125977b39dde176adf69daab",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-fixup2.txt": "ba67e4a7c9cc3e48c140d2094917abf4901e885879c05143df71d5ba0b5b2723"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "menu-desktop",
    "attempt": 2,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "bcd933b41649964fa88341300611f96f8a5bc499125977b39dde176adf69daab",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-fixup2.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-fixup2.txt": "20a608a89dcdcc5e5b8e502ee2a9a4fb7999fe6060009d14cc7ca55ab593a63e",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-fixup2.txt": "8340a3cc71bb13000de32b1eff2d195b4d118625cbadeaf309c33e0c38532aa5",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png": "7dc21df9eea7492c48d37d30f7980edbffcec2b4123d672ff10ae645f97e9432"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The submenu reuses the shared form: the original options, then Step settings, the preview, and Move. No menu-specific controls.",
        "visual": "The form is 20rem wide like the stepper popover, the changed model is amber with its reset icon, and the submenu scrolls inside the viewport when Step settings is expanded."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "menu-phone",
    "attempt": 2,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "bcd933b41649964fa88341300611f96f8a5bc499125977b39dde176adf69daab",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup2.txt": "c1181534972d86cc2398c2ef3e802fb877214b2bcd5a783f207debc98b6ebd04",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png": "d2f72950ef1dd3d036d78cb58d089e65c735f3833ac8186f4977d0602adcb787"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The task sheet Drawer shows the same single-column Step settings as the next-step Drawer.",
        "visual": "Labels sit above full-width controls with 44-pixel targets, and the changed Start agent row is amber with its reset icon."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "empty-entry",
    "attempt": 3,
    "revision": "ce9ca82052",
    "digest": "97d758990d7f90d7452abb2a5e2485005c6eff8fa95882f17ac1dc86d98eb165",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-fixup5.txt": "d42510175ab6a71572c8ea5f666d7e80700d87c16462ea2ad53461f8aabc1d81"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "menu-desktop",
    "attempt": 3,
    "revision": "ce9ca82052",
    "digest": "97d758990d7f90d7452abb2a5e2485005c6eff8fa95882f17ac1dc86d98eb165",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-fixup5.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-fixup5.txt": "4cf78adbea00843b2e49e8ac9cf5db79eb4078ed996b4bdd29121579f3271852",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-fixup5.txt": "8121e5e90e6c88153f646bd2065cf87963fc8a59dc55a7ed67e78065906935d4",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png": "7dc21df9eea7492c48d37d30f7980edbffcec2b4123d672ff10ae645f97e9432"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The submenu reuses the shared form: the original options, then Step settings, the preview, and Move. No menu-specific controls.",
        "visual": "The form is 20rem wide like the stepper popover, the changed model is amber with its reset icon, and the submenu scrolls inside the viewport when Step settings is expanded."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "menu-phone",
    "attempt": 3,
    "revision": "ce9ca82052",
    "digest": "97d758990d7f90d7452abb2a5e2485005c6eff8fa95882f17ac1dc86d98eb165",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup5.txt": "d3861b55e2080174b0bd25a7f350a4dff738ebdc0438f363fe395b86d28196ef",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png": "d2f72950ef1dd3d036d78cb58d089e65c735f3833ac8186f4977d0602adcb787"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The task sheet Drawer shows the same single-column Step settings as the next-step Drawer.",
        "visual": "Labels sit above full-width controls with 44-pixel targets, and the changed Start agent row is amber with its reset icon."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "empty-entry",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "ee2ee8ac9cd8e000a5b68869c8b295a4c521ab18abd5fe26e21fd4da511a39ef",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-empty-entry-fixup7.txt": "84fad69672cac8637ce6898ac87a1802adf54ad646a00156820252c74b5b2095"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "menu-desktop",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "ee2ee8ac9cd8e000a5b68869c8b295a4c521ab18abd5fe26e21fd4da511a39ef",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-fixup7.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-vitest-fixup7.txt": "78137d28275fb7fd55f4cbd3d7ecab35c3d0b877f4b5acba12e2874f9f96df67",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop-fixup7.txt": "b78aab095e6f59430a70f6639d69cb48f49611d84b416676f828d1b0380bf4f6",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png": "7dc21df9eea7492c48d37d30f7980edbffcec2b4123d672ff10ae645f97e9432"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The submenu reuses the shared form: the original options, then Step settings, the preview, and Move. No menu-specific controls.",
        "visual": "The form is 20rem wide like the stepper popover, the changed model is amber with its reset icon, and the submenu scrolls inside the viewport when Step settings is expanded."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "menu-phone",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "ee2ee8ac9cd8e000a5b68869c8b295a4c521ab18abd5fe26e21fd4da511a39ef",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup7.txt": "f5a15cacf3334d6c858b5500094a030ed8e8ab1db6021e4c3cbe705f6c33325c",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png": "d2f72950ef1dd3d036d78cb58d089e65c735f3833ac8186f4977d0602adcb787"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/09-menu-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The task sheet Drawer shows the same single-column Step settings as the next-step Drawer.",
        "visual": "Labels sit above full-width controls with 44-pixel targets, and the changed Start agent row is amber with its reset icon."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
