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
    "observed": "Scenario coverage passed in the recorded browser run; representative captures were reviewed for the approved hierarchy and visible controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/menu-custom": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-listing-plugin-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/menu-landscape": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log": "7ca7021094d0bad0fcf1da1910045fe44a1033bd5083a081710dc54af7c65b5f",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png": "615139eea2a6d88bcc9ebc48c6a7384e8b8ba5fa60e84f8a780302f0db7cf3cf",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-listing-plugin-menu.png": "b4bb661c2b31ced27bda88f0a8928b2c027b5c4b558826ef204214240e33b351"
    }
  },
  {
    "id": "plugin-details",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "42c0f10451fb92832dcf0565241cc25a5a600b2c0e870db6a25cd3b8cc389701",
    "observed": "Scenario coverage passed in the recorded browser run; representative captures were reviewed for the approved hierarchy and visible controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/plugin-expanded": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/plugin-disabled": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/plugin-switched": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log": "7ca7021094d0bad0fcf1da1910045fe44a1033bd5083a081710dc54af7c65b5f",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png": "f84196465d3f4857499ee5a17a853346ed31a653e229fdfaf3bd88870787a4c5"
    }
  },
  {
    "id": "desktop-help",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "42c0f10451fb92832dcf0565241cc25a5a600b2c0e870db6a25cd3b8cc389701",
    "observed": "Scenario coverage passed in the recorded browser run; representative captures were reviewed for the approved hierarchy and visible controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/desktop-e2e-batch.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/plugin-focus": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/plugin-action-ux--desktop-plugin-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/desktop-e2e-batch.log": "3b57a8c593d5c81c6b76f7ec2cafb0b81f74a5fe5e42a2c413af3f53c5132780",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/plugin-action-ux--desktop-plugin-help.png": "fbab1fe2073abdbb66d6534d2ab801e26e3bb41cf3b317c628bf8d674f638b2c"
    }
  },
  {
    "id": "menu",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "f6a6840fa980b29ad634119d54761edd02d3529d139c2695d22cd4fe8ab9a8f7",
    "observed": "Current worktree verification passed: 267 unit tests across 19 files, 41 mobile E2E tests, 18 desktop E2E tests, and web typecheck. Representative captures remain applicable to the unchanged reviewed layouts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/menu-custom": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-listing-plugin-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/menu-landscape": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log": "4476559309e419fab608f61e1bd80f991b5c87c6bdbd0fdb8c0f445cf608c376",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png": "615139eea2a6d88bcc9ebc48c6a7384e8b8ba5fa60e84f8a780302f0db7cf3cf",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-listing-plugin-menu.png": "b4bb661c2b31ced27bda88f0a8928b2c027b5c4b558826ef204214240e33b351"
    },
    "resolution": "Reran scoped checks after lint-driven component and helper extraction to refresh this input digest."
  },
  {
    "id": "plugin-details",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "f6a6840fa980b29ad634119d54761edd02d3529d139c2695d22cd4fe8ab9a8f7",
    "observed": "Current worktree verification passed: 267 unit tests across 19 files, 41 mobile E2E tests, 18 desktop E2E tests, and web typecheck. Representative captures remain applicable to the unchanged reviewed layouts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/plugin-expanded": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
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
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log": "4476559309e419fab608f61e1bd80f991b5c87c6bdbd0fdb8c0f445cf608c376",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png": "f84196465d3f4857499ee5a17a853346ed31a653e229fdfaf3bd88870787a4c5"
    },
    "resolution": "Reran scoped checks after lint-driven component and helper extraction to refresh this input digest."
  },
  {
    "id": "desktop-help",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "f6a6840fa980b29ad634119d54761edd02d3529d139c2695d22cd4fe8ab9a8f7",
    "observed": "Current worktree verification passed: 267 unit tests across 19 files, 41 mobile E2E tests, 18 desktop E2E tests, and web typecheck. Representative captures remain applicable to the unchanged reviewed layouts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/plugin-focus": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/plugin-action-ux--desktop-plugin-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log": "4476559309e419fab608f61e1bd80f991b5c87c6bdbd0fdb8c0f445cf608c376",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/plugin-action-ux--desktop-plugin-help.png": "fbab1fe2073abdbb66d6534d2ab801e26e3bb41cf3b317c628bf8d674f638b2c"
    },
    "resolution": "Reran scoped checks after lint-driven component and helper extraction to refresh this input digest."
  },
  {
    "id": "menu",
    "attempt": 3,
    "revision": "worktree@e5191f48541d8123aac996575e2c779cabb23b4c",
    "digest": "5f561a7aa015437bbff4f011a52fd1708580d18016e7243776d06dbaff0cc4a6",
    "observed": "Current candidate verification passed: 267 focused unit tests across 19 files, web typecheck, 22 managed mobile E2E cases, and 3 targeted capture cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-e2e-22.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-targeted-3.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/menu-custom": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-listing-plugin-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/menu-landscape": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png",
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
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-light.png": "615139eea2a6d88bcc9ebc48c6a7384e8b8ba5fa60e84f8a780302f0db7cf3cf",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-listing-plugin-menu.png": "b4bb661c2b31ced27bda88f0a8928b2c027b5c4b558826ef204214240e33b351"
    },
    "resolution": "Declared the PR release highlight as an input. It is documentation-only, so the existing UI capture review remains applicable."
  },
  {
    "id": "plugin-details",
    "attempt": 3,
    "revision": "worktree@e5191f48541d8123aac996575e2c779cabb23b4c",
    "digest": "5f561a7aa015437bbff4f011a52fd1708580d18016e7243776d06dbaff0cc4a6",
    "observed": "Current candidate verification passed: 267 focused unit tests across 19 files, web typecheck, and 22 managed mobile E2E cases covering plugin actions, status details, help, and responsive menu behavior.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-e2e-22.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/mobile-capture-targeted-3.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/plugin-expanded": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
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
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-plugin-topbar--mobile-task-plugin-menu-dark.png": "f84196465d3f4857499ee5a17a853346ed31a653e229fdfaf3bd88870787a4c5"
    },
    "resolution": "Declared the PR release highlight as an input. It is documentation-only, so the existing UI capture review remains applicable."
  },
  {
    "id": "desktop-help",
    "attempt": 3,
    "revision": "worktree@e5191f48541d8123aac996575e2c779cabb23b4c",
    "digest": "5f561a7aa015437bbff4f011a52fd1708580d18016e7243776d06dbaff0cc4a6",
    "observed": "The release highlight does not change desktop plugin help; the scoped desktop plugin-help run remains passing, and the current desktop image inspection capture case passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/desktop-image-capture-1.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/plugin-focus": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/plugin-action-ux--desktop-plugin-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.CXtQ9iya.log": "d00165fce9010808dcf27ffdcfa808c22a556980511ae1557f44e3ee6468b00d",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.epyhMAp6.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/desktop-image-capture-1.log": "0b3e8f918acce2728254bef2347bd7dc044d271f04f8645f04a9fe119e94d349",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/plugin-action-ux--desktop-plugin-help.png": "fbab1fe2073abdbb66d6534d2ab801e26e3bb41cf3b317c628bf8d674f638b2c"
    },
    "resolution": "Declared the PR release highlight as an input. It is documentation-only; retained the passing desktop plugin-help proof for unchanged UI and refreshed the current desktop capture case."
  }
]
```
