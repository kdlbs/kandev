---
id: "04-menu-plugins"
specification_version: 1
title: "Mobile menu and plugin details"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-MENU-009
system_design:
  - ../../specs/ui/system-design/unified-mobile-navigation.md
acceptance_criteria:
  - AC-UI-MOBILE-MENU-009.1
  - AC-UI-MOBILE-MENU-009.2
  - AC-UI-MOBILE-MENU-009.3
---

# Task 04: Mobile menu and plugin details

## Summary

Reduce repeated menu controls and expose status information with a tap.
Keep the existing host actions and workspace navigation.

## In scope

Identify the screenshot contributions and determine whether help is host
metadata or plugin-owned. Implement the mobile menu changes at the owning
boundary. Extend the fixture if needed and list changed sources in inputs.

## Out of scope

Desktop redesign, plugin repository changes, SDK expansion and metric calculations.

## Acceptance

- Workspace and frequent actions are reachable without redundant controls.
- Informational rows expand inline. Help never activates a command.
- Keyboard, saved layouts and task/workspace fallback remain intact.

## ASCII UI preview

UI-06. App menu from List or task context, AC-UI-MOBILE-MENU-009.1 through
.3. Replace separate title, workspace and customize rows and bare percentage
chips. Keep workspace and close fixed, then scroll content as a unit.
The plugin data below is illustrative. Saved layouts can vary the rows.

```text
Phone, closed details               Phone, expanded in place
[Default v]       [Customize] [X]   [Default v]       [Customize] [X]
[Search tasks                  ]   [Search tasks                  ]
[New task] [Quick Chat] [Terminal]  [New task] [Quick Chat] [Terminal]
Home / Projects / Tasks             Home / Projects / Tasks
Plugins                             Plugins
[Codex usage           20%   >]    [Codex usage            20%  v]
[Plugin command]          [Info]      5-hour limit . 20% used
System metrics / Utilities            Resets in 2h 15m
                                    [Plugin command]          [Info]
Desktop (unchanged)                 System metrics / Utilities
Sidebar | Top bar [Action] -> hover or focus help
```

Status details expand without a second sheet. Commands and destinations
keep their own actions. Show no disclosure for a readout without details.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/navigation/app-nav-sheet.tsx",
    "apps/web/components/navigation/app-nav-sheet.test.tsx",
    "apps/web/components/navigation/app-nav-sections.tsx",
    "apps/web/components/navigation/mobile-new-task-row.tsx",
    "apps/web/components/navigation/mobile-task-search-action.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx",
    "apps/web/components/plugins/mobile-plugin-nav-section.tsx",
    "apps/web/components/plugins/plugin-action.tsx",
    "apps/web/components/plugins/plugin-action.test.tsx",
    "apps/web/components/actions/surface-action.tsx",
    "apps/web/components/system-metrics/status-surface-metrics.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/tests/layout/mobile-unified-navigation.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-plugin-topbar.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-plugin-action-ux.spec.ts",
    "apps/web/e2e/tests/plugins/plugin-action-ux.spec.ts",
    "apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js",
    "apps/web/components/app-sidebar/app-sidebar.tsx",
    "apps/web/components/navigation/app-nav-surface.tsx",
    "apps/web/components/navigation/app-nav-trigger.tsx",
    "apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js",
    ".changelog/pr-6342.json"
  ],
  "scenarios": [
    {
      "id": "menu",
      "ac": [
        "AC-UI-MOBILE-MENU-009.1"
      ],
      "owner": "04-menu-plugins",
      "setup": "Two workspaces, long names, custom navigation with optional metrics",
      "action": "Open menu from List and task context, exercise workspace, customization, search and quick actions, scroll to Utilities",
      "expected": "One scroll owner, no clipping, each destination retains scope, final row clears inset",
      "check": "mobile-unified-navigation.spec.ts compare bounds and verify destination and restored focus across dismissal",
      "surfaces": [
        "phone/menu",
        "phone/menu-custom",
        "phone/menu-landscape"
      ]
    },
    {
      "id": "plugin-details",
      "ac": [
        "AC-UI-MOBILE-MENU-009.2",
        "AC-UI-MOBILE-MENU-009.3"
      ],
      "owner": "04-menu-plugins",
      "setup": "Fixture with status, busy and disabled actions, distinct help, custom command counter and destination",
      "action": "Tap icon, gap, value and chevron, toggle, tap command help then command. Reopen details and change context or remove plugin",
      "expected": "Details stay inline without accidental execution. Primary action runs once, disabled stays inert, no stale details or duplicate slot",
      "check": "mobile-plugin-topbar.spec.ts verify aria-expanded, helper content, anchored trigger, command count, deduplication and focus. Confirm scroll does not activate.",
      "surfaces": [
        "phone/plugin-expanded",
        "phone/plugin-disabled",
        "phone/plugin-switched"
      ]
    },
    {
      "id": "desktop-help",
      "ac": [
        "AC-UI-MOBILE-MENU-009.3"
      ],
      "owner": "04-menu-plugins",
      "setup": "Existing fixture action in desktop top bar",
      "action": "Hover, focus, activate and dismiss",
      "expected": "Existing tooltip and keyboard activation remain intact",
      "check": "plugin-action-ux.spec.ts verify single activation and absence of phone-only disclosure",
      "surfaces": [
        "desktop/plugin-focus"
      ]
    }
  ]
}
```

## Verification

The main risk is firing a plugin command when asking for details. Inspect
the independent command counter before and after each tap, including disabled
and busy cases. Compare 320px, 390px, short landscape, 767px and 768px.
Measure 44px targets and document overflow. Capture each surface privately
and record simplicity and visual verdicts independently. Test actual plugin
behavior where available and distinguish fixture coverage from plugin proof.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/plugins/plugin-action.test.tsx components/navigation/app-nav-sheet.test.tsx)
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/layout/mobile-unified-navigation.spec.ts tests/plugins/mobile-plugin-topbar.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/plugins/plugin-action-ux.spec.ts'
git diff --check
```

## Files likely touched

Under apps/web/components, navigation/app-nav-sheet.tsx,
navigation/app-nav-sections.tsx, plugins/mobile-plugin-nav-section.tsx
and plugins/plugin-action.tsx. See the manifest for tests.

## Dependencies

None. Coordinate with the task context entry in 01.

## Risks

Custom hover-only content may need a separate plugin change. Report that
gap explicitly. Do not infer tooltip text or meaning from raw percentages.

## Parallelism

sequential

## Inputs

Use the compact menu design and existing plugin fixture.

## Results

```json
[
  {
    "id": "menu",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "42c0f10451fb92832dcf0565241cc25a5a600b2c0e870db6a25cd3b8cc389701",
    "observed": "Historical passing attempt retained; detailed proof is superseded by the current candidate receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "menu",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "f6a6840fa980b29ad634119d54761edd02d3529d139c2695d22cd4fe8ab9a8f7",
    "observed": "Historical passing attempt retained; detailed proof is superseded by the current candidate receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log"
    ],
    "verdict": "pass",
    "resolution": "Retained as historical context for the later candidate check."
  },
  {
    "id": "menu",
    "attempt": 3,
    "revision": "worktree@c47a7b84725deb675729a5bb3a32d91284b2f139-correction-batch",
    "digest": "6550948e2a1b0599e48987e17a892db6081b4c6cbf45fd031ef1b0d5e464c790",
    "observed": "The current plugin menu E2E passed in portrait and wide-phone landscape, including the contextual plugin section, search and New task entry points. Captures match each surface.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-e2e-22.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-targeted-3.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/mobile-plugin-topbar-e2e.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/focused-unit.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/typecheck.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-task-plugin-menu-light.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Workspace and plugin actions have a clear order.",
        "visual": "Touch targets fit the phone menu."
      },
      "phone/menu-custom": {
        "capture": "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-listing-plugin-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The listing menu keeps plugin actions grouped.",
        "visual": "The listing menu remains readable."
      },
      "phone/menu-landscape": {
        "capture": "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-task-plugin-menu-landscape.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The landscape menu retains plugin and quick actions.",
        "visual": "The 915×412 menu fits the wide phone."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log": "d00165fce9010808dcf27ffdcfa808c22a556980511ae1557f44e3ee6468b00d",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-e2e-22.log": "c1865851320cc9708a34e72b530e0de2cbb3fbd8ca7863cbe7edca5a0a210536",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-targeted-3.log": "1b58113d3e003921af1c1a8f3f9903a41a3066a503fcdcca077571adb208ce3f",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png": "615139eea2a6d88bcc9ebc48c6a7384e8b8ba5fa60e84f8a780302f0db7cf3cf",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-listing-plugin-menu.png": "b4bb661c2b31ced27bda88f0a8928b2c027b5c4b558826ef204214240e33b351",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/mobile-plugin-topbar-e2e.log": "f15e21ab54faa5f4d7b7183f4b969a0af720d94e2b88facc73fd6242268535e7",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/focused-unit.log": "01afb15a2b41fae0ae3284481ce901d044d37bbe635fc9aef6f3ae0ef48acfba",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/typecheck.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-task-plugin-menu-light.png": "ded4576e1de0fffb7417e25e5272278e4768b6349e71be452deb32ff40a0706a",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-listing-plugin-menu.png": "80bfc4362cee86f824c92670c13c2a46920f233196b3f15593afd2a82a604b49",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-task-plugin-menu-landscape.png": "61085cdda4ba48c79b6362dbec19117b34e2e7c6ef72c8cc03f08f3a32ac1fc6"
    },
    "resolution": "Refreshed the current candidate fingerprint and evidence after the correction batch."
  },
  {
    "id": "plugin-details",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "42c0f10451fb92832dcf0565241cc25a5a600b2c0e870db6a25cd3b8cc389701",
    "observed": "Historical passing attempt retained; detailed proof is superseded by the current candidate receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "plugin-details",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "f6a6840fa980b29ad634119d54761edd02d3529d139c2695d22cd4fe8ab9a8f7",
    "observed": "Historical passing attempt retained; detailed proof is superseded by the current candidate receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log"
    ],
    "verdict": "pass",
    "resolution": "Retained as historical context for the later candidate check."
  },
  {
    "id": "plugin-details",
    "attempt": 3,
    "revision": "worktree@c47a7b84725deb675729a5bb3a32d91284b2f139-correction-batch",
    "digest": "6550948e2a1b0599e48987e17a892db6081b4c6cbf45fd031ef1b0d5e464c790",
    "observed": "Current E2E and component tests verify command help stays separate from activation and passive status spans the full row with its label. The expanded command-help capture shows both behaviors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-e2e-22.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-targeted-3.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/mobile-plugin-topbar-e2e.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/focused-unit.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/plugin-expanded": {
        "capture": "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-task-action-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Help is clearly separated from command activation.",
        "visual": "Expanded help and the labelled passive status remain readable."
      },
      "phone/plugin-disabled": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/plugin-switched": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log": "d00165fce9010808dcf27ffdcfa808c22a556980511ae1557f44e3ee6468b00d",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-e2e-22.log": "c1865851320cc9708a34e72b530e0de2cbb3fbd8ca7863cbe7edca5a0a210536",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-targeted-3.log": "1b58113d3e003921af1c1a8f3f9903a41a3066a503fcdcca077571adb208ce3f",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png": "f84196465d3f4857499ee5a17a853346ed31a653e229fdfaf3bd88870787a4c5",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/mobile-plugin-topbar-e2e.log": "f15e21ab54faa5f4d7b7183f4b969a0af720d94e2b88facc73fd6242268535e7",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/mobile-e2e.log": "f4200dc0f5a6a541701624b93cfb5b24c96577e2fea57665bb748a2bb5b82f37",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/focused-unit.log": "01afb15a2b41fae0ae3284481ce901d044d37bbe635fc9aef6f3ae0ef48acfba",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/mobile-plugin-topbar--mobile-task-action-details.png": "2d7c7f42ce6a59b0cb9be1fba1c3197533cf0500c9a889a160be5240d6eec1d8"
    },
    "resolution": "Refreshed the current candidate fingerprint and evidence after the correction batch."
  },
  {
    "id": "desktop-help",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "42c0f10451fb92832dcf0565241cc25a5a600b2c0e870db6a25cd3b8cc389701",
    "observed": "Historical passing attempt retained; detailed proof is superseded by the current candidate receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/desktop-e2e-batch.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "desktop-help",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "f6a6840fa980b29ad634119d54761edd02d3529d139c2695d22cd4fe8ab9a8f7",
    "observed": "Historical passing attempt retained; detailed proof is superseded by the current candidate receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log"
    ],
    "verdict": "pass",
    "resolution": "Retained as historical context for the later candidate check."
  },
  {
    "id": "desktop-help",
    "attempt": 3,
    "revision": "worktree@c47a7b84725deb675729a5bb3a32d91284b2f139-correction-batch",
    "digest": "6550948e2a1b0599e48987e17a892db6081b4c6cbf45fd031ef1b0d5e464c790",
    "observed": "The current desktop plugin E2E passed keyboard focus return and hover help; the capture shows the current desktop plugin action surface.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/desktop-image-capture-1.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/desktop-plugin-e2e.log",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/typecheck.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/plugin-focus": {
        "capture": "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/plugin-action-ux--desktop-plugin-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop help remains available with keyboard focus.",
        "visual": "The desktop control fits its captured view."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log": "d00165fce9010808dcf27ffdcfa808c22a556980511ae1557f44e3ee6468b00d",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/desktop-image-capture-1.log": "0b3e8f918acce2728254bef2347bd7dc044d271f04f8645f04a9fe119e94d349",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/plugin-action-ux--desktop-plugin-help.png": "fbab1fe2073abdbb66d6534d2ab801e26e3bb41cf3b317c628bf8d674f638b2c",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/desktop-plugin-e2e.log": "ba70cb2dff976cbea18dc80b4cf5449965db7d3ac49e2ed4b151b41da08001c5",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/typecheck.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/review-6342-c47a7b84/candidate/final/captures/plugin-action-ux--desktop-plugin-help.png": "0a43b7fea029b6b2d8a7a2be0b9bc83c3f38a43e899450fb9459200cdb037a60"
    },
    "resolution": "Refreshed desktop help evidence against the rebuilt E2E candidate."
  }
]
```
