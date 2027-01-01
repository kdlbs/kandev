---
id: "01-compact-setup-controls"
specification_version: 1
title: "Compact Quick Chat controls and executor defaults"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-003
  - REQ-TASKS-QUICK-CHAT-SETUP-004
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-SETUP-003.8
  - AC-TASKS-QUICK-CHAT-SETUP-003.9
  - AC-TASKS-QUICK-CHAT-SETUP-003.10
  - AC-TASKS-QUICK-CHAT-SETUP-004.6
  - AC-TASKS-QUICK-CHAT-SETUP-004.7
  - AC-TASKS-QUICK-CHAT-SETUP-004.8
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
---

# Task 01: Compact Quick Chat controls and executor defaults

## Summary

Use the plus and conditional code-monitor controls in ordinary Quick Chat
setup, and resolve the default environment from the current sources.

## In scope

- Toolbar presentation, localized descriptions, focus return, and narrow layout.
- Visibility based on configured profiles, automatic Local and Worktree
  destinations, and missing-profile recovery.
- Focused browser coverage and Quick Chat guide instructions for both icons.

## Out of scope

- Executor settings, API defaults, New Task layout, and existing session bindings.

## Acceptance

- The desktop plus is a square icon button that opens the source picker.
  The phone plus opens the add or manage view and restores focus on dismissal.
- A configured remote runtime profile reveals the code monitor, which opens
  the searchable chooser with the effective profile checked. Desktop hover,
  keyboard focus, and assistive technology expose that profile.
- Both triggers and Send fit in the phone toolbar at 320px with touch targets
  of at least 44px. The automatic destination resolves to Worktree for
  repository drafts and to Local for host-only repository-free drafts.

## ASCII UI preview

UI-01 and UI-02 desktop setup in both catalog states. These views cover
`AC-TASKS-QUICK-CHAT-SETUP-003.8` through `.003.10`,
`AC-TASKS-QUICK-CHAT-SETUP-004.6`, and `.004.8`. [Full preview](plan.md#ascii-ui-preview)

```text
Local and Worktree only     | [+] [clip] [gear]                  [Agent] [Send] |
With remote runtime profile | [+] [clip] [code monitor] [gear]   [Agent] [Send] |
```

UI-03 phone setup with a repository. The Environment sheet covers
`AC-TASKS-QUICK-CHAT-SETUP-003.8`, `.003.9`, `.004.7`, and `.004.8`.

```text
| [+][clip][code mon.][gear] [Agent..][>] |

| Environment                             |
| Search profiles...                      |
| Local                                   |
| Worktree                              v |
| SSH / Build host                        |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6044.json",
    "apps/packages/ui/src/control-sizing.tsx",
    "apps/packages/ui/src/popover.tsx",
    "apps/packages/ui/src/tooltip.tsx",
    "apps/web/lib/types/executor.ts",
    "apps/web/lib/remote-session-metrics.ts",
    "apps/web/lib/remote-session-metrics.test.ts",
    "apps/web/lib/popover-focus-return.ts",
    "apps/web/lib/popover-focus-return.test.ts",
    "apps/web/components/quick-chat/quick-chat-agent-picker.tsx",
    "apps/web/components/quick-chat/quick-chat-environment-action.tsx",
    "apps/web/components/quick-chat/quick-chat-environment-action.test.tsx",
    "apps/web/components/quick-chat/quick-chat-environment-model.ts",
    "apps/web/components/quick-chat/quick-chat-environment-model.test.ts",
    "apps/web/components/quick-chat/quick-chat-setup.tsx",
    "apps/web/components/quick-chat/quick-chat-setup.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-environment.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-layout.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-profile-validation.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-test-support.tsx",
    "apps/web/components/quick-chat/use-quick-chat-environment.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-environment.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft.ts",
    "apps/web/components/quick-chat/use-quick-chat-sources.ts",
    "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-create-dialog-selectors.tsx",
    "apps/web/components/task-create-dialog-workspace-source-menu.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/e2e/helpers/popover-prompt-dismissal.ts",
    "apps/web/e2e/tests/chat/quick-chat-opening-composer.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-opening-composer.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-environment-flow.ts",
    "apps/web/e2e/tests/chat/quick-chat.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-repository.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-sources-flow.ts",
    "apps/web/e2e/tests/chat/quick-chat-sources.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-sources.spec.ts",
    "apps/web/e2e/tests/docker/quick-chat-environment.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.ts",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-created-task-environment-flow.ts",
    "apps/web/e2e/tests/chat/quick-chat-created-task-environment.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-created-task-environment.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-plugin-executor.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-plugin-executor.spec.ts",
    "apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts",
    "docs/public/executors.md",
    "docs/public/use-kandev.md"
  ],
  "scenarios": [
    {
      "id": "desktop-source-trigger",
      "ac": ["AC-TASKS-QUICK-CHAT-SETUP-004.6"],
      "owner": "01-compact-setup-controls",
      "setup": "Open ordinary Quick Chat on desktop with the host-only catalog, an empty source draft, and a seeded repository.",
      "action": "Hover and keyboard-focus the plus, open the source picker, select the repository, and reopen and dismiss the picker with Escape and by clicking the prompt.",
      "expected": "The 28px plus exposes Add Repository/Folder, opens Repositories, Folders, and Sets directly, and remains plus-only after selecting a source. Escape and selection restore focus to the plus; clicking the prompt closes the picker without stealing prompt focus or dropping Space and Z typed after dismissal.",
      "check": "Extend the opening-composer case. Assert trigger geometry, tooltip, source selection, keyboard and selection focus return, and prompt typing after outside pointer dismissal. Capture the closed and open toolbar for UI review.",
      "surfaces": ["desktop/toolbar", "desktop/source-popover"]
    },
    {
      "id": "desktop-environment-trigger",
      "ac": ["AC-TASKS-QUICK-CHAT-SETUP-003.8", "AC-TASKS-QUICK-CHAT-SETUP-003.9"],
      "owner": "01-compact-setup-controls",
      "setup": "Open ordinary Quick Chat with Local and Worktree, a saved remote profile, and an unavailable remote profile seeded by the shared chooser flow.",
      "action": "Focus and hover the code monitor, choose an eligible profile, reopen the picker and inspect the disabled row, dismiss it with Escape, then close it by clicking the prompt and continue typing.",
      "expected": "The 28px code monitor announces the current profile and opens a chooser that checks the selected row and explains the disabled one. Escape and selection restore focus; outside pointer dismissal keeps the prompt focused and accepts subsequent typing.",
      "check": "Extend the desktop environment scenario while keeping its explicit profile payload assertion. Capture the popover and tooltip and verify outside pointer dismissal through the shared prompt dismissal helper.",
      "surfaces": ["desktop/environment-tooltip", "desktop/environment-popover"]
    },
    {
      "id": "phone-compact-toolbar",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.8",
        "AC-TASKS-QUICK-CHAT-SETUP-003.9",
        "AC-TASKS-QUICK-CHAT-SETUP-004.6",
        "AC-TASKS-QUICK-CHAT-SETUP-004.7"
      ],
      "owner": "01-compact-setup-controls",
      "setup": "Open ordinary Quick Chat on Pixel 5 with the configuration action available. Exercise the host-only catalog and the configured-remote fixture. Repeat toolbar geometry at 320, 360, and 390 CSS pixels and at a narrow fine-pointer viewport.",
      "action": "Tap Add with the host-only catalog, select a repository, reopen Add, and dismiss it. In the configured-remote fixture, tap Environment, inspect and select a profile, and continue the draft.",
      "expected": "Add opens directly for an empty draft and opens Manage after selection. The host-only toolbar omits Environment. Where configured, Environment opens a bottom sheet with full labels, a checked selection, and disabled reasons. Every shown icon and Send fit in one row with 44px or larger targets. Dismissal returns focus and there is no horizontal overflow.",
      "check": "Extend the mobile opening-composer and shared environment flows. Compare trigger and Send bounds with the toolbar and each other and capture both picker sheets. Add the narrow fine-pointer geometry assertion to the existing desktop composer case.",
      "surfaces": ["phone/host-toolbar", "phone/remote-toolbar", "phone/source-sheet", "phone/environment-sheet", "phone/narrow-fine-pointer"]
    },
    {
      "id": "host-only-environment",
      "ac": ["AC-TASKS-QUICK-CHAT-SETUP-003.9", "AC-TASKS-QUICK-CHAT-SETUP-003.10"],
      "owner": "01-compact-setup-controls",
      "setup": "Use a catalog with Local and Worktree profiles and seeded remote runtime entries without profiles, then repeat with host profiles unavailable or ambiguous.",
      "action": "Open scratch and folder-only drafts, attempt Send with valid sources, then exercise the missing and ambiguous host profile states.",
      "expected": "The trigger stays absent. Valid drafts use Local and launch; unsatisfied host profile requirements keep the editable draft, block Send, and surface guidance without requiring the chooser.",
      "check": "Extend model and Quick Chat setup tests for loading, catalog filtering and recovery. Use the existing folder-source browser flow to assert Local binding and capture the host-only toolbar.",
      "surfaces": ["desktop/host-toolbar", "desktop/host-unavailable"]
    },
    {
      "id": "repository-default-worktree",
      "ac": ["AC-TASKS-QUICK-CHAT-SETUP-003.10", "AC-TASKS-QUICK-CHAT-SETUP-004.8"],
      "owner": "01-compact-setup-controls",
      "setup": "Seed Local, Worktree, and a remote profile with a remembered or workspace remote choice. Use a host Git repository, a source set, and a pasted remote URL in the existing source flows.",
      "action": "Add a first repository, test a draft with a live folder or a restored repository, then remove the last repository in a fresh draft. Repeat with an explicit choice and with Worktree unavailable.",
      "expected": "Repository drafts choose Worktree and explain isolation. The launch request and recorded session use the expected Worktree binding. Removing the last repository recomputes the automatic destination. A compatible explicit choice stays selected. A failed implicit Worktree resolution blocks Send and keeps the sources.",
      "check": "Update and extend environment model tests for precedence, mixed and restored sources, and unresolved Worktree. Extend source and chooser flows to compare the effective choice, creation payload and launched Worktree, preserving checkout-isolation assertions.",
      "surfaces": ["desktop/repository-worktree", "phone/repository-worktree"]
    },
    {
      "id": "new-task-source-label",
      "ac": ["AC-TASKS-QUICK-CHAT-SETUP-004.6"],
      "owner": "01-compact-setup-controls",
      "setup": "Open the New Task workspace source picker fixture with repository rows and a draft prompt.",
      "action": "Remove the last repository row, open Add Repository/Folder, dismiss it with Escape, reopen it, and click the prompt to dismiss it before typing.",
      "expected": "The inline New Task action still displays its text label and opens the source picker. Escape restores focus to the action; outside pointer dismissal leaves focus and typing in the prompt.",
      "check": "Run and extend the existing empty-draft case in create-task-mixed-repositories.spec.ts with the shared prompt dismissal regression.",
      "surfaces": ["desktop/new-task-sources"]
    }
  ]
}
```

## Verification

The highest-impact failure is a repository chat starting in the live
checkout after the selector becomes hidden. Check the actual session
binding and source checkout, and exercise an unavailable Worktree. Compare
toolbar and picker captures for both catalog states. Keep the existing New
Task label and review Send geometry with all phone controls present.

```bash
set -e
pnpm --dir apps install --frozen-lockfile
(cd apps && pnpm --filter @kandev/web test components/quick-chat components/task-create-dialog-workspace-contents.test.tsx lib/remote-session-metrics.test.ts lib/popover-focus-return.test.ts)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project chromium \
  tests/chat/quick-chat-opening-composer.spec.ts tests/chat/quick-chat.spec.ts \
  tests/chat/quick-chat-sources.spec.ts tests/chat/quick-chat-auth-recovery.spec.ts \
  tests/chat/quick-chat-created-task-environment.spec.ts tests/chat/quick-chat-plugin-executor.spec.ts \
  tests/task/create-task-mixed-repositories.spec.ts -- \
  --grep 'starts the opening prompt|chooses executor profiles|requires a profile when|explains quick chat and starts|removing the last row|folder source|repository set|adds a remote repository|restarts an auth-failed Quick Chat|shows the inherited environment|binds an explicitly selected plugin profile'
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project mobile-chrome \
  tests/chat/mobile-quick-chat-opening-composer.spec.ts tests/chat/mobile-quick-chat-repository.spec.ts \
  tests/chat/mobile-quick-chat-sources.spec.ts tests/chat/mobile-quick-chat-auth-recovery.spec.ts \
  tests/chat/mobile-quick-chat-created-task-environment.spec.ts tests/chat/mobile-quick-chat-plugin-executor.spec.ts -- \
  --grep 'opens the phone picker|chooses executor profiles|selects an agent and repository branch|folder source|repository set|adds a remote repository|restarts an auth-failed Quick Chat|shows the inherited environment|asks for a plugin profile'
(cd apps && pnpm --filter @kandev/web run i18n:check)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/quick-chat/quick-chat-environment-action.tsx`
- `apps/web/components/quick-chat/quick-chat-setup-layout.tsx` and Quick Chat agent sizing if needed for 320px.
- `quick-chat-environment-model.ts`, the Quick Chat setup and environment hooks, and the shared executor type predicate.
- `apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx`
- `apps/web/components/task-create-dialog-workspace-source-menu.tsx`
- The Quick Chat tests and public pages listed in the scenario inputs.

Use the default Worktree in auth recovery and inherited-environment tests that
currently open a host-only picker. Move the manual ambiguity case to a
configured remote profile fixture so it still exercises the explicit choice.

## Dependencies

None.

## Risks

Ensure the source picker can add the first compatible repository even when
the repository-free default is remote. Keep explicit choices, pending
creation bindings, and automatic source-based defaults distinct. Verify
keyboard activation and focus return with the real picker primitives.

## Parallelism

`sequential`

## Inputs

- [Environment criteria](../../specs/tasks/requirements/quick-chat-setup-environment.md#proposed-toolbar-refinement)
- [Source and toolbar criteria](../../specs/tasks/requirements/quick-chat-setup-environment.md#proposed-source-trigger-and-toolbar-fit)
- [Toolbar design](../../specs/tasks/system-design/quick-chat-setup-environment.md#toolbar-triggers)
- [UI review checks](../../../.agents/skills/qa/references/ui-review.md)

## Results

```json
[
  {
    "id": "desktop-source-trigger",
    "attempt": 1,
    "revision": "a713963e3dbba5eb58eca6c5ea461479b463a1ef + renewal correction (2026-12-20)",
    "digest": "f16858a400721cf1bd765da41afef050662da057fd96329a0acb3ee9ca04cb50",
    "observed": "Desktop Chromium passed the opening-composer scenario: the 28px plus exposes Add Repository/Folder on hover and keyboard focus, opens the shared source picker, remains plus-only after repository selection, restores focus on Escape and selection, and keeps prompt focus after outside pointer dismissal so Space then Z lands in the prompt with the picker closed. At 320px fine pointer, all five controls pass elementFromPoint() hit checks and the source trigger opens without horizontal overflow and returns focus on Escape. Focused Vitest: 44 files, 318 tests passed.",
    "evidence": [
      "docs/plans/quick-chat-toolbar/evidence/desktop/source-trigger--closed.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/source-trigger--popover.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--toolbar.png",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/focus-regression.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt"
    ],
    "sha256": {
      "docs/plans/quick-chat-toolbar/evidence/desktop/source-trigger--closed.png": "77ad53544dda873b856f288cf9af0ab423c9c12340e774692a52d978c82a11a0",
      "docs/plans/quick-chat-toolbar/evidence/desktop/source-trigger--popover.png": "cbd94d6e8cf2fe73a4699a614b899914244f772d2f5811472e74760312c123be",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--toolbar.png": "4769ffd255ff5fdc30480f8f8fa212574b705003c77287ea20b8b7778fc4c4c4",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt": "7e270569a821a17005b90b43fa0bbf32a0d9341440419baf83d4fed07cb76428",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt": "e769f695252854130fa579947349da5b520c30ba7f7e47cf75bd7d857c683f24",
      "docs/plans/quick-chat-toolbar/evidence/reports/focus-regression.txt": "3f0de64536a332de7179b18ee0c32ace425eda506cfc2e28e6662053ccac6066",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt": "80b2182d2f3225c441902e2fc41e6d5351b7aa38b3709ae9e06c152d74fb1797"
    },
    "verdict": "pass",
    "review": {
      "desktop/toolbar": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/source-trigger--closed.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single icon trigger keeps Attach, configuration, agent and Send in one compact toolbar row; hover names the action without a permanent label.",
        "visual_verdict": "pass",
        "visual": "The plus aligns with neighboring controls at 28px and the tooltip is legible and anchored to the trigger without covering the composer."
      },
      "desktop/source-popover": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/source-trigger--popover.png",
        "simplicity_verdict": "pass",
        "simplicity": "The plus opens the shared Repositories, Folders and Sets picker directly with search and a single visible result.",
        "visual_verdict": "pass",
        "visual": "The popover aligns under the trigger, stays inside the composer width, and its tabs and result row have clear hierarchy without clipping."
      }
    }
  },
  {
    "id": "desktop-environment-trigger",
    "attempt": 1,
    "revision": "a713963e3dbba5eb58eca6c5ea461479b463a1ef + renewal correction (2026-12-20)",
    "digest": "f16858a400721cf1bd765da41afef050662da057fd96329a0acb3ee9ca04cb50",
    "observed": "Desktop Chromium passed the shared environment scenario: the code monitor exposes Environment and Worktree on hover and keyboard focus, opens the searchable chooser with K8s checked and SSH disabled with its reason, restores focus on Escape and selection, keeps prompt focus and accepts Space then Z after outside pointer dismissal, and submits the explicit Docker executor/profile pair while preserving the rejected draft.",
    "evidence": [
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--toolbar.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--tooltip.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--popover.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--selected.png",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/focus-regression.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt"
    ],
    "sha256": {
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--toolbar.png": "6e05abe7979ea06e866eae49baea488d0ea177a7d9f6f9dace0de6c4a15cf6d4",
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--tooltip.png": "339ee2c37885a0d4a383fb9f3554b094db729702c9fa00961b9a062cf322b7e2",
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--popover.png": "619cabf2e5da4aa932d2835fe48f9ac7d2e480387270a9b3af32f66214a18e78",
      "docs/plans/quick-chat-toolbar/evidence/desktop/environment--selected.png": "f010e4b7abd2eb3eefd9d3a7014ea4301777b1ab73d93fbd320edca764cf4f9d",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt": "7e270569a821a17005b90b43fa0bbf32a0d9341440419baf83d4fed07cb76428",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt": "e769f695252854130fa579947349da5b520c30ba7f7e47cf75bd7d857c683f24",
      "docs/plans/quick-chat-toolbar/evidence/reports/focus-regression.txt": "3f0de64536a332de7179b18ee0c32ace425eda506cfc2e28e6662053ccac6066",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt": "80b2182d2f3225c441902e2fc41e6d5351b7aa38b3709ae9e06c152d74fb1797"
    },
    "verdict": "pass",
    "review": {
      "desktop/environment-tooltip": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/environment--tooltip.png",
        "simplicity_verdict": "pass",
        "simplicity": "One code-monitor icon avoids widening the toolbar while hover and focus expose Environment and the effective Worktree profile.",
        "visual_verdict": "pass",
        "visual": "The tooltip sits above the icon and names the action and profile without obscuring other toolbar controls."
      },
      "desktop/environment-popover": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/environment--popover.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search, a checked K8s row, and an inline SSH disabled reason make the choice understandable in one popover.",
        "visual_verdict": "pass",
        "visual": "Rows align cleanly with the checkmark at the trailing edge and the disabled reason wraps beneath its label without clipping."
      }
    }
  },
  {
    "id": "phone-compact-toolbar",
    "attempt": 1,
    "revision": "a713963e3dbba5eb58eca6c5ea461479b463a1ef + renewal correction (2026-12-20)",
    "digest": "f16858a400721cf1bd765da41afef050662da057fd96329a0acb3ee9ca04cb50",
    "observed": "Mobile Chrome rechecked the opening-composer and environment flows after the focus-return correction: host-only and configured-remote toolbars keep all controls on one row at 320, 360 and 390px with targets at least 44px; the 320px fine-pointer case also fits; source add/manage sheets and the Environment bottom sheet open, show focus/selected/disabled states, and restore focus. 10 mobile scenarios passed.",
    "evidence": [
      "docs/plans/quick-chat-toolbar/evidence/phone/host-toolbar.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/remote-toolbar.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/source-sheet.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/environment-sheet.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/environment-selected.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/host-only--folder-local.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/source-sheet--focus-return.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/narrow-fine-pointer-toolbar.png",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/phone-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt"
    ],
    "sha256": {
      "docs/plans/quick-chat-toolbar/evidence/phone/host-toolbar.png": "43b5d9e3b8fba1e97a40633848b1f0c5a059ad81112d3bf7f18718987b628cb8",
      "docs/plans/quick-chat-toolbar/evidence/phone/remote-toolbar.png": "bccaa19e4bd4570851361bba9510a7a95cb713e517b672c8b75589007d1c566c",
      "docs/plans/quick-chat-toolbar/evidence/phone/source-sheet.png": "2b9fe020c0159c917a4354616242ba0ded9ade10f8c683e9782a1d5acf632ed2",
      "docs/plans/quick-chat-toolbar/evidence/phone/environment-sheet.png": "4adf4e21bb0497e029a2186deb96ae80eaedcfe0802738e4595e42574f3cda2d",
      "docs/plans/quick-chat-toolbar/evidence/phone/environment-selected.png": "092d5f14659b315f22cc0a829e748b040f5b187eb5aa922cf90d0e790f157e44",
      "docs/plans/quick-chat-toolbar/evidence/phone/host-only--folder-local.png": "b9211b174b6d018a104e4573dfc4691b25e283d35c2f6e62215769a6f118127a",
      "docs/plans/quick-chat-toolbar/evidence/phone/source-sheet--focus-return.png": "9bb860a4266a7cfac1485f2b29a442a337665c3bbe3a7bffc266fcd395eceb77",
      "docs/plans/quick-chat-toolbar/evidence/desktop/narrow-fine-pointer-toolbar.png": "26f99c561d6465d27a0fe11007c3e41238d998e35c6ffbbaf189740344a46c29",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt": "7e270569a821a17005b90b43fa0bbf32a0d9341440419baf83d4fed07cb76428",
      "docs/plans/quick-chat-toolbar/evidence/reports/phone-e2e.txt": "6eed81bf830bf3869c94db3d64602ae75dd0c50288d3c7f8fdb1705ce4c0d264",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt": "e769f695252854130fa579947349da5b520c30ba7f7e47cf75bd7d857c683f24",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt": "80b2182d2f3225c441902e2fc41e6d5351b7aa38b3709ae9e06c152d74fb1797"
    },
    "verdict": "pass",
    "review": {
      "phone/host-toolbar": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/phone/host-toolbar.png",
        "simplicity_verdict": "pass",
        "simplicity": "The host-only toolbar omits Environment while keeping the plus, Attach, configuration, agent and Send actions; the agent label truncates.",
        "visual_verdict": "pass",
        "visual": "All controls align on one row with 44px targets and no horizontal overflow; the icon-only actions remain clearly separated."
      },
      "phone/remote-toolbar": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/phone/remote-toolbar.png",
        "simplicity_verdict": "pass",
        "simplicity": "The single code-monitor Environment icon fits beside plus, Attach, configuration, agent and Send without introducing a label.",
        "visual_verdict": "pass",
        "visual": "The monitor glyph reads clearly as a centered face inside its touch target, with even spacing and no overlap at phone widths."
      },
      "phone/source-sheet": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/phone/source-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone plus opens the shared source sheet with Repositories, Folders and Sets, search, and a single result row.",
        "visual_verdict": "pass",
        "visual": "The inset bottom sheet keeps its header, tabs, search row and result aligned with safe-area clearance and no clipping."
      },
      "phone/environment-sheet": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/phone/environment-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "Environment opens a bottom sheet with search, a checked K8s row, and a disabled SSH row with its visible reason.",
        "visual_verdict": "pass",
        "visual": "The sheet uses full-width labels and 44px rows with the checkmark at the right and the disabled reason wrapping legibly beneath its label."
      },
      "phone/narrow-fine-pointer": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/narrow-fine-pointer-toolbar.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 320px fine pointer, the plus, Attach, configuration, truncated agent selector and Send stay on one row.",
        "visual_verdict": "pass",
        "visual": "Every control has a 44px target, the agent label truncates with its chevron visible, and the dialog has no horizontal overflow."
      }
    }
  },
  {
    "id": "host-only-environment",
    "attempt": 1,
    "revision": "a713963e3dbba5eb58eca6c5ea461479b463a1ef + renewal correction (2026-12-20)",
    "digest": "f16858a400721cf1bd765da41afef050662da057fd96329a0acb3ee9ca04cb50",
    "observed": "Focused Vitest covers catalog loading, visible remote-profile filtering, Local Docker counting, active-executor filtering for automatic host selection, same-executor multi-profile ambiguity, and missing/unavailable/ambiguous host recovery with qualified Settings > Executors and Workspace settings guidance. Desktop Chromium confirms the host-only toolbar omits Environment, folder-only switching binds Local with the pending payload, and a missing Worktree profile keeps the draft editable with recovery guidance and Send disabled.",
    "evidence": [
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--toolbar.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--unavailable.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--folder-local.png",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt"
    ],
    "sha256": {
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--toolbar.png": "4769ffd255ff5fdc30480f8f8fa212574b705003c77287ea20b8b7778fc4c4c4",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--unavailable.png": "2ca069ec502e81bceae6ce567f292e31429138e9cf5d26dbe44b5f5302d96d31",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--folder-local.png": "0aa80ac4b934cff2a2fd26004579363df6627b9d936e58bc839da96fb7f9f908",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt": "7e270569a821a17005b90b43fa0bbf32a0d9341440419baf83d4fed07cb76428",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt": "e769f695252854130fa579947349da5b520c30ba7f7e47cf75bd7d857c683f24",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt": "80b2182d2f3225c441902e2fc41e6d5351b7aa38b3709ae9e06c152d74fb1797"
    },
    "verdict": "pass",
    "review": {
      "desktop/host-toolbar": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--toolbar.png",
        "simplicity_verdict": "pass",
        "simplicity": "Without a configured remote profile the toolbar stays focused on source, attachment, configuration, agent and Send actions, with Worktree guidance below the composer.",
        "visual_verdict": "pass",
        "visual": "The toolbar remains balanced with no hidden control gap, and the notice and helper text group cleanly below the composer."
      },
      "desktop/host-unavailable": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "The draft and repository chip remain visible while Send is blocked and inline guidance explains how to add the required Worktree profile.",
        "visual_verdict": "pass",
        "visual": "The recovery guidance sits immediately below the composer in muted text, matching the Worktree notice without a modal or hidden-chooser detour."
      }
    }
  },
  {
    "id": "repository-default-worktree",
    "attempt": 1,
    "revision": "a713963e3dbba5eb58eca6c5ea461479b463a1ef + renewal correction (2026-12-20)",
    "digest": "f16858a400721cf1bd765da41afef050662da057fd96329a0acb3ee9ca04cb50",
    "observed": "Focused Vitest covers remembered/default precedence, Worktree binding, inactive-executor exclusion with active alternative selection, explicit Local preservation and failure guidance. Chromium desktop and phone flows confirm repository drafts bind Worktree, removal of the last repository recomputes Local, folder-only switching shows the notice, and the isolated repository-set session records the expected Worktree profile.",
    "evidence": [
      "docs/plans/quick-chat-toolbar/evidence/desktop/repository-default--worktree.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/repository-set--isolated-worktree.png",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--folder-local.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/repository-default--worktree.png",
      "docs/plans/quick-chat-toolbar/evidence/phone/host-only--folder-local.png",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/phone-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt"
    ],
    "sha256": {
      "docs/plans/quick-chat-toolbar/evidence/desktop/repository-default--worktree.png": "f787a18789d76e3fba47b3344290f03f816f7b7a61e1571791a8de0b1f8c58e9",
      "docs/plans/quick-chat-toolbar/evidence/desktop/repository-set--isolated-worktree.png": "c6bc2442dd072b47dcc22a66ee1c345a94e5b265cfb944aadaedf8df49ad4919",
      "docs/plans/quick-chat-toolbar/evidence/desktop/host-only--folder-local.png": "0aa80ac4b934cff2a2fd26004579363df6627b9d936e58bc839da96fb7f9f908",
      "docs/plans/quick-chat-toolbar/evidence/phone/repository-default--worktree.png": "b14c8b436bbfb7a79e74dabf2fd5e88cde28adc4582ddcd6cd512883f40bbefb",
      "docs/plans/quick-chat-toolbar/evidence/phone/host-only--folder-local.png": "b9211b174b6d018a104e4573dfc4691b25e283d35c2f6e62215769a6f118127a",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt": "7e270569a821a17005b90b43fa0bbf32a0d9341440419baf83d4fed07cb76428",
      "docs/plans/quick-chat-toolbar/evidence/reports/phone-e2e.txt": "6eed81bf830bf3869c94db3d64602ae75dd0c50288d3c7f8fdb1705ce4c0d264",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt": "e769f695252854130fa579947349da5b520c30ba7f7e47cf75bd7d857c683f24",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt": "80b2182d2f3225c441902e2fc41e6d5351b7aa38b3709ae9e06c152d74fb1797"
    },
    "verdict": "pass",
    "review": {
      "desktop/repository-worktree": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/repository-default--worktree.png",
        "simplicity_verdict": "pass",
        "simplicity": "Adding a repository explains the automatic isolated Worktree with one notice and one branch helper while keeping the toolbar unchanged.",
        "visual_verdict": "pass",
        "visual": "The repository chip, notice and Worktree helper text sit cleanly below the composer with consistent spacing and readable hierarchy."
      },
      "phone/repository-worktree": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/phone/repository-default--worktree.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone shows the repository chip, Worktree notice and branch helper while the icon-only source trigger stays in the toolbar.",
        "visual_verdict": "pass",
        "visual": "The chip and guidance wrap within the phone width, the toolbar stays on one row, and there is no horizontal overflow."
      }
    }
  },
  {
    "id": "new-task-source-label",
    "attempt": 1,
    "revision": "a713963e3dbba5eb58eca6c5ea461479b463a1ef + renewal correction (2026-12-20)",
    "digest": "f16858a400721cf1bd765da41afef050662da057fd96329a0acb3ee9ca04cb50",
    "observed": "Desktop Chromium passed the New Task empty-draft scenario: after removing the last repository row, the inline Add Repository/Folder action still displays its text label and opens the shared source picker; Escape restores focus to the action, and clicking the prompt to dismiss the picker keeps prompt focus and accepts Space then Z without reopening the picker.",
    "evidence": [
      "docs/plans/quick-chat-toolbar/evidence/desktop/new-task-source-label.png",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/focus-regression.txt",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt"
    ],
    "sha256": {
      "docs/plans/quick-chat-toolbar/evidence/desktop/new-task-source-label.png": "e489c48d1b2585f8e1cc3c139b4cffe1467f0517d7c9fd06f5b96f37d50321eb",
      "docs/plans/quick-chat-toolbar/evidence/reports/desktop-e2e.txt": "7e270569a821a17005b90b43fa0bbf32a0d9341440419baf83d4fed07cb76428",
      "docs/plans/quick-chat-toolbar/evidence/reports/unit-static.txt": "e769f695252854130fa579947349da5b520c30ba7f7e47cf75bd7d857c683f24",
      "docs/plans/quick-chat-toolbar/evidence/reports/focus-regression.txt": "3f0de64536a332de7179b18ee0c32ace425eda506cfc2e28e6662053ccac6066",
      "docs/plans/quick-chat-toolbar/evidence/reports/review-corrections.txt": "80b2182d2f3225c441902e2fc41e6d5351b7aa38b3709ae9e06c152d74fb1797"
    },
    "verdict": "pass",
    "review": {
      "desktop/new-task-sources": {
        "capture": "docs/plans/quick-chat-toolbar/evidence/desktop/new-task-source-label.png",
        "simplicity_verdict": "pass",
        "simplicity": "New Task keeps the labeled Add Repository/Folder action in its established inline position.",
        "visual_verdict": "pass",
        "visual": "The labeled plus action sits at the top of the dialog with clear spacing and the expected source-picker entry point."
      }
    }
  }
]
```
