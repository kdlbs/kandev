---
id: "07-changed-markers-and-resets"
specification_version: 1
title: "Mark changed step settings and offer resets"
status: done
wave: 7
depends_on:
  - "06-drop-set-as-original"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.10
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 07: Mark changed step settings and offer resets

## Summary

Testing found the **Use step default** text links hard to scan, and the Start
agent default changing after a profile choice looked arbitrary. Mark changed
controls in amber with a reset icon each, add **Reset all**, and explain a
Start agent default that comes from a session switch.

## Scope

- Backend: the preview's `defaults.auto_start` carries `reason:
"session_switch"` when only the session switch starts the agent.
- Frontend: `stepSettingsChangedFields` lists changed controls and drives the
  count. Each changed control is amber and has a reset icon button. The
  header has **Reset all**. Start agent shows the switch hint.
- Copy in every locale.

## Exclusions

- Changing which values the form sends (AC-006.4 stays as is).

## Acceptance conditions

1. Changing the model and an agent option counts as one changed control, and
   only changed controls are amber with a reset icon.
2. **Reset all** clears every change and disappears.
3. After a profile switch makes Start agent default to On on a step without
   auto-start, the control shows the switch hint.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_defaults.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_switch_dispatch_test.go",
    "apps/backend/internal/orchestrator/workflow_move_recipient.go",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/task/workflow-move-options.tsx",
    "apps/web/components/task/workflow-move-preview-footer.tsx",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/components/task/workflow-move-step-settings-fields.tsx",
    "apps/web/components/task/workflow-move-step-settings-model.test.ts",
    "apps/web/components/task/workflow-move-step-settings-model.ts",
    "apps/web/components/task/workflow-move-step-settings.test.tsx",
    "apps/web/components/task/workflow-move-step-settings.tsx",
    "apps/web/e2e/tests/workflow/mobile-workflow-step-settings-move.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-move-overrides-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-defaults.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-entry.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-helpers.ts",
    "apps/web/lib/api/domains/workflow-move-preview-types.ts",
    "apps/web/lib/api/domains/workflow-move-session-overrides.ts"
  ],
  "scenarios": [
    {
      "id": "markers",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9"],
      "owner": "07-changed-markers-and-resets",
      "setup": "Step settings with a changed model and Start agent Off",
      "action": "Reset one control, then Reset all",
      "expected": "Only changed controls are amber with a reset icon, the count drops per reset, and Reset all clears every change and hides",
      "check": "Step settings vitest and the desktop defaults spec reset test",
      "surfaces": ["desktop"]
    },
    {
      "id": "switch-hint",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.10"],
      "owner": "07-changed-markers-and-resets",
      "setup": "A step without auto-start and a profile of another session",
      "action": "Choose that profile in Step settings",
      "expected": "Start agent defaults to On and says the session switch starts it",
      "check": "TestPreviewDefaults_AutoStartNamesSessionSwitch and the desktop entry spec switch test",
      "surfaces": ["desktop"]
    }
  ]
}
```

## Verification

Run from the repository root. Each scenario's log and capture are kept
in `~/.cache/kdev-control/runs/one-off-step-overrides/`.

```bash
(cd apps/web && pnpm exec vitest run components/task/workflow-move-step-settings.test.tsx components/task/workflow-move-step-settings-model.test.ts)
(cd apps/web && pnpm run e2e:run --host -- --project=chromium --retries=0 tests/workflow/workflow-step-settings-move-defaults.spec.ts)
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestPreviewDefaults_AutoStartNamesSessionSwitch|TestBuildWorkflowMovePreview_ProfileSwitchPredictsStepPrompt')
(cd apps/web && pnpm run e2e:run --host -- --project=chromium --retries=0 tests/workflow/workflow-step-settings-move-entry.spec.ts)
```

## Likely files

- `apps/backend/internal/orchestrator/workflow_move_preview_defaults.go`
- `apps/web/components/task/workflow-move-step-settings*.ts(x)`
- `apps/web/lib/api/domains/workflow-move-preview-types.ts`
- `apps/web/src/locales/*/task.json`

## Risks

- **Reset all** must sit outside the collapsible trigger, because a button
  cannot nest in another button.

## Results

```json
[
  {
    "id": "markers",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "55bb4acb028d3f40b637ea4343f70fca2151fd73a23e535524a9b94adbd1e9d5",
    "observed": "Only changed controls are amber with a reset icon, the count drops per reset, and Reset all clears every change and hides. Every command exited 0: 26 Vitest tests passed, 30 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers.txt": "14d01f359b15334ef81d2dd747b4ea3e90adcd06994e8585560075a5fa26754c",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A count, Reset all, and one reset icon per changed control; nothing else changes.",
        "visual": "Amber is limited to changed labels and borders; unchanged controls keep neutral styling."
      }
    }
  },
  {
    "id": "switch-hint",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "55bb4acb028d3f40b637ea4343f70fca2151fd73a23e535524a9b94adbd1e9d5",
    "observed": "Start agent defaults to On and says the session switch starts it. Every command exited 0: 11 Go tests and subtests passed, 2 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint.txt": "5b849368e93709044abb2aeab6af53d8279e4cb23e045f90273f5f41236d8a4a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png": "94d0ad0652776e42a213cbf764620423f7564f004ef419179457536b06d64916"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence under Start agent explains the default.",
        "visual": "The hint uses muted helper text below the toggle and does not shift other controls."
      }
    }
  },
  {
    "id": "markers",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "75f6f27c2b7bd9f40651bc07f59183f31df7e4d6b60dd7821b679806e64998cb",
    "observed": "Only changed controls are amber with a reset icon, the count drops per reset, and Reset all clears every change and hides. Every command exited 0: 30 Vitest tests passed, 34 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-r3.txt": "52cee08fb38dd901fb1a873c55db9c8c52272581c32b8a291c0b94250312e89d",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A count, Reset all, and one reset icon per changed control; nothing else changes.",
        "visual": "Amber is limited to changed labels and borders; unchanged controls keep neutral styling."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "switch-hint",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "75f6f27c2b7bd9f40651bc07f59183f31df7e4d6b60dd7821b679806e64998cb",
    "observed": "Start agent defaults to On and says the session switch starts it. Every command exited 0: 11 Go tests and subtests passed, 2 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-r3.txt": "e94063aeb8e9f1ee391c6b08e1da73cbc33f846d9532c76826df6020c912ee0c",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png": "94d0ad0652776e42a213cbf764620423f7564f004ef419179457536b06d64916"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence under Start agent explains the default.",
        "visual": "The hint uses muted helper text below the toggle and does not shift other controls."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "markers",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "256542d1148beed7e3c51699d43980a5dc0c90f4f2957b22eabeed7a58dc4d04",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-r4.txt"
    ],
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A count, Reset all, and one reset icon per changed control; nothing else changes.",
        "visual": "Amber is limited to changed labels and borders; unchanged controls keep neutral styling."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-r4.txt": "d9a683fd52140e55a96582f0d586a2baad10bf55ad05502fcb9cf5d0bde23b8a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "switch-hint",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "256542d1148beed7e3c51699d43980a5dc0c90f4f2957b22eabeed7a58dc4d04",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-r4.txt"
    ],
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence under Start agent explains the default.",
        "visual": "The hint uses muted helper text below the toggle and does not shift other controls."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-r4.txt": "a9ad6bea7ba041d2744ee40d11043b896112d4b10ab6d07ce7226cd2b59772bd",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png": "94d0ad0652776e42a213cbf764620423f7564f004ef419179457536b06d64916"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "markers",
    "attempt": 4,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "214ba6c881bfd4ca83bdaf56662ec7f94e8d966717093e513c2c765bcefe4ae6",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-fixup2.txt": "7787ac13aae727e2eaf78201b5aa64a97cfcee28e7f496241f9bcb1d0e25133d",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A count, Reset all, and one reset icon per changed control; nothing else changes.",
        "visual": "Amber is limited to changed labels and borders; unchanged controls keep neutral styling."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "switch-hint",
    "attempt": 4,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "214ba6c881bfd4ca83bdaf56662ec7f94e8d966717093e513c2c765bcefe4ae6",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-fixup2.txt": "fa61987b4fcf48ce6b1401bc5ac0b4872aff806a4392e56438cb690444268adc",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png": "94d0ad0652776e42a213cbf764620423f7564f004ef419179457536b06d64916"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence under Start agent explains the default.",
        "visual": "The hint uses muted helper text below the toggle and does not shift other controls."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "markers",
    "attempt": 5,
    "revision": "ce9ca82052",
    "digest": "0fe701e085355b8c71b55bc8531a85a7140c9bd6ecb585db7e8e3050f7095aab",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-fixup5.txt": "3aad3205ceb2de862f12e3bc8e953c60e046db17029de74ce6ce1651f6241fd5",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A count, Reset all, and one reset icon per changed control; nothing else changes.",
        "visual": "Amber is limited to changed labels and borders; unchanged controls keep neutral styling."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "switch-hint",
    "attempt": 5,
    "revision": "ce9ca82052",
    "digest": "0fe701e085355b8c71b55bc8531a85a7140c9bd6ecb585db7e8e3050f7095aab",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-fixup5.txt": "d221d10bf07fadd9aa44a8eca51da2c1994ca89f9b2979b08435501aa9015adb",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png": "94d0ad0652776e42a213cbf764620423f7564f004ef419179457536b06d64916"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence under Start agent explains the default.",
        "visual": "The hint uses muted helper text below the toggle and does not shift other controls."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "markers",
    "attempt": 6,
    "revision": "49984bcabe",
    "digest": "56d1d0348d44fa9264ed7d307185f07a02e5e99dd337acde40c4fe477471a9c8",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-markers-fixup7.txt": "9f2b56932f9eaaf1c32d6c08d922ac5be9d41890059ef2d565fa33a47b709c3a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png": "d5490b2631aee412a8154b4654589c99db496c26f34fc538aa8414cac4253c3e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/markers-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A count, Reset all, and one reset icon per changed control; nothing else changes.",
        "visual": "Amber is limited to changed labels and borders; unchanged controls keep neutral styling."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "switch-hint",
    "attempt": 6,
    "revision": "49984bcabe",
    "digest": "56d1d0348d44fa9264ed7d307185f07a02e5e99dd337acde40c4fe477471a9c8",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/07-switch-hint-fixup7.txt": "764e73fc62a3d32e51544f4e51bb8d7e59c8564e1f181e59f793237a24473f06",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png": "94d0ad0652776e42a213cbf764620423f7564f004ef419179457536b06d64916"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/switch-hint-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence under Start agent explains the default.",
        "visual": "The hint uses muted helper text below the toggle and does not shift other controls."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
