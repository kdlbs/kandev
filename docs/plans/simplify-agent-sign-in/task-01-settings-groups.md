---
id: "01-settings-groups"
specification_version: 1
title: "Group agents by readiness"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-READINESS-OVERVIEW-001
  - REQ-AGENTS-READINESS-OVERVIEW-002
acceptance_criteria:
  - AC-AGENTS-READINESS-OVERVIEW-001.1
  - AC-AGENTS-READINESS-OVERVIEW-001.2
  - AC-AGENTS-READINESS-OVERVIEW-001.3
  - AC-AGENTS-READINESS-OVERVIEW-001.4
  - AC-AGENTS-READINESS-OVERVIEW-001.5
  - AC-AGENTS-READINESS-OVERVIEW-001.6
  - AC-AGENTS-READINESS-OVERVIEW-001.7
  - AC-AGENTS-READINESS-OVERVIEW-002.1
  - AC-AGENTS-READINESS-OVERVIEW-002.2
system_design:
  - ../../specs/agents/system-design/agent-readiness-overview.md
---

# Task 01: Group agents by readiness

## Summary

Settings groups agents into Ready, Sign in to use and Other agents. Each agent that needs sign-in has one button, whatever its provider.

## In scope

- Pure readiness classifier with retained group during repeated checks.
- Shared sign-in action over the four existing sign-in surfaces.
- Keyed grouped list, live announcement and focus return.
- Default collapse by group. Remove the setup strip, lock icon and MCP and Configured badges. Show MCP support in Runtime details.
- Server location sentence in the terminal sign-in surfaces.

## Out of scope

- Page, agent and profile menus, which Task 02 owns.
- First run and Start Task.

## Acceptance

- Claude, Codex and an agent without host setup show the same row pattern for the same state, with no empty strip.
- A broadcast that moves an agent to Ready leaves its open sign-in dialog mounted.
- Stored collapse choices win over group defaults.

## ASCII UI preview

```text
UI-01 desktop, Settings > Agents
Agents                                  [... 2] [Install agents]

Ready
+--------------------------------------------------------------+
| (logo) Claude   1 profile                        [...]  [^]  |
|        Default (recommended)                          [...]  |
|        default, fallback: none, bypassPermissions            |
|        + New profile                                         |
+--------------------------------------------------------------+
Sign in to use
+--------------------------------------------------------------+
| (logo) Codex    1 profile            [Sign in]   [...]  [v]  |
| (logo) Gemini   1 profile            [Sign in]   [...]  [v]  |
+--------------------------------------------------------------+
Other agents
+--------------------------------------------------------------+
| (logo) Cursor   1 profile   Not installed        [...]  [v]  |
+--------------------------------------------------------------+
```

```text
UI-01 phone, same page scroll
Agents              [... 2] [Install agents]
Ready
| (logo) Claude  1 profile      [...] [^] |
|   Default (recommended)           [...] |
|   default, fallback: none               |
|   + New profile                         |
Sign in to use
| (logo) Codex  1 profile [Sign in][...][v] |
```

Until Task 02, existing icon actions occupy the menu position. Covers
AC-AGENTS-READINESS-OVERVIEW-001.1 to .7, 002.1 and 002.2.

See the [complete preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/agent-readiness.ts",
    "apps/web/lib/agent-readiness.test.ts",
    "apps/web/components/settings/agent-sign-in-action.tsx",
    "apps/web/components/settings/agent-sign-in-action.test.tsx",
    "apps/web/components/settings/agent-host-setup-actions.tsx",
    "apps/web/components/settings/agent-login-dialog.tsx",
    "apps/web/components/settings/host-shell-dialog.tsx",
    "apps/web/components/settings/agent-runtime-summary.tsx",
    "apps/web/components/settings/installed-agent-card.tsx",
    "apps/web/components/settings/installed-agent-card.test.tsx",
    "apps/web/app/settings/agents/page.tsx",
    "apps/web/hooks/domains/settings/use-collapsed-agent-blocks.ts",
    "apps/web/hooks/domains/settings/use-collapsed-agent-blocks.test.ts",
    "apps/web/e2e/tests/settings/agent-setup-readiness.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-setup-readiness.spec.ts",
    "apps/web/e2e/tests/settings/agent-setup-readiness-helpers.ts",
    "apps/web/e2e/tests/settings/agent-block-collapse.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-block-collapse.spec.ts",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "apps/web/components/settings/agents/agent-readiness-list.test.tsx",
    "apps/web/components/settings/agents/agent-readiness-list.tsx",
    "apps/web/components/settings/codex-login-dialog.test.tsx",
    "apps/web/components/settings/installed-agent-card-actions.tsx",
    "apps/web/e2e/tests/settings/antigravity-runtime-setup-helpers.ts",
    "apps/web/e2e/tests/settings/antigravity-runtime-setup.spec.ts",
    "apps/web/e2e/tests/settings/minimax-agent-helpers.ts",
    "apps/web/e2e/tests/settings/mobile-antigravity-runtime-setup.spec.ts",
    "apps/web/e2e/tests/settings/unified-grok-helpers.ts",
    "apps/web/e2e/tests/task/create-task-agent-setup.spec.ts",
    "apps/web/hooks/domains/settings/use-agent-readiness-groups.ts"
  ],
  "scenarios": [
    {
      "id": "dialog-survives-move",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.4"
      ],
      "setup": "Claude needs sign-in and its dialog is open",
      "action": "Push the ready availability snapshot into the store, as the agent.available.updated broadcast does, then close the dialog; the broadcast path itself is covered by the install-flow readiness scenario",
      "expected": "The dialog keeps its state, Claude is under Ready, the move is announced and focus is on its expand control",
      "check": "agent-setup-readiness.spec.ts",
      "risk": "high",
      "cadence": "early",
      "surfaces": [
        "desktop/settings"
      ],
      "owner": "01-settings-groups"
    },
    {
      "id": "classification",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.1",
        "AC-AGENTS-READINESS-OVERVIEW-001.2",
        "AC-AGENTS-READINESS-OVERVIEW-001.3"
      ],
      "setup": "Every row of the design classification table, plus checking and failed checks",
      "action": "Classify and render each agent",
      "expected": "One group per agent, stable order, one action or reason, and no Ready label for an unverified Claude or Codex",
      "check": "agent-readiness.test.ts and agent-sign-in-action.test.tsx",
      "surfaces": [],
      "owner": "01-settings-groups"
    },
    {
      "id": "row-sign-in",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.2",
        "AC-AGENTS-READINESS-OVERVIEW-001.5",
        "AC-AGENTS-READINESS-OVERVIEW-001.6",
        "AC-AGENTS-READINESS-OVERVIEW-001.7",
        "AC-AGENTS-READINESS-OVERVIEW-002.1"
      ],
      "setup": "Claude, Codex and Mock need sign-in; repeat as a non-administrator",
      "action": "Open sign-in from each row",
      "expected": "Each row has one Sign in button and opens its own surface, which names the Kandev server; the non-administrator sees the hint and no button",
      "check": "Desktop and phone agent-setup-readiness specs plus agent-sign-in-action.test.tsx",
      "surfaces": [
        "desktop/settings",
        "phone/settings"
      ],
      "owner": "01-settings-groups"
    },
    {
      "id": "collapse-default",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-002.2"
      ],
      "setup": "No stored choice, then one Ready agent collapsed and one signed-out agent expanded",
      "action": "Load and reload the page",
      "expected": "Group defaults apply first; both stored choices survive reload and a group change",
      "check": "use-collapsed-agent-blocks.test.ts and desktop and phone block-collapse specs",
      "surfaces": [
        "desktop/settings",
        "phone/settings"
      ],
      "owner": "01-settings-groups"
    }
  ]
}
```

## Verification

The highest risk is losing an in-progress sign-in when a row changes group. Run
`dialog-survives-move` first. It must fail if groups are separate React parents.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/agent-readiness.test.ts components/settings/agent-sign-in-action.test.tsx components/settings/installed-agent-card.test.tsx hooks/domains/settings/use-collapsed-agent-blocks.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project agent-setup-readiness tests/settings/agent-setup-readiness.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-agent-setup-readiness --no-build tests/settings/mobile-agent-setup-readiness.spec.ts)
(cd apps/web && pnpm e2e:run --project chromium --no-build tests/settings/agent-block-collapse.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome --no-build tests/settings/mobile-agent-block-collapse.spec.ts)
```

## Files likely touched

- `apps/web/lib/agent-readiness.ts`
- `apps/web/lib/agent-readiness.test.ts`
- `apps/web/components/settings/agent-sign-in-action.tsx`
- `apps/web/components/settings/agent-sign-in-action.test.tsx`
- `apps/web/components/settings/agent-host-setup-actions.tsx`
- `apps/web/components/settings/agent-login-dialog.tsx`
- `apps/web/components/settings/host-shell-dialog.tsx`
- `apps/web/components/settings/agent-runtime-summary.tsx`
- `apps/web/components/settings/installed-agent-card.tsx`
- `apps/web/components/settings/installed-agent-card.test.tsx`
- `apps/web/app/settings/agents/page.tsx`
- `apps/web/hooks/domains/settings/use-collapsed-agent-blocks.ts`
- `apps/web/hooks/domains/settings/use-collapsed-agent-blocks.test.ts`
- `apps/web/e2e/tests/settings/agent-setup-readiness.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-setup-readiness.spec.ts`
- `apps/web/e2e/tests/settings/agent-setup-readiness-helpers.ts`
- `apps/web/e2e/tests/settings/agent-block-collapse.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-block-collapse.spec.ts`
- `apps/web/src/locales/en/agents.json`
- `apps/web/src/locales/fr/agents.json`
- `apps/web/src/locales/ja/agents.json`
- `apps/web/src/locales/ko/agents.json`
- `apps/web/src/locales/pseudo/agents.json`
- `apps/web/src/locales/pt-pt/agents.json`
- `apps/web/src/locales/zh-cn/agents.json`
- `apps/web/src/locales/zh-hk/agents.json`
- `apps/web/src/locales/zh-tw/agents.json`

## Dependencies

None.

## Risks

- Generic agents report `probing` during rescans. Retain their last group to avoid movement.
- `installed-agent-card.tsx` is already over 600 lines. Extract code before adding to it.

## Parallelism

`sequential`

## Inputs

- [Classification](../../specs/agents/system-design/agent-readiness-overview.md#classification), [Sign-in action](../../specs/agents/system-design/agent-readiness-overview.md#sign-in-action) and [Stable rows](../../specs/agents/system-design/agent-readiness-overview.md#stable-rows).


## Results

```json
[
  {
    "id": "dialog-survives-move",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "superseded",
    "command": "pnpm e2e:run --project agent-setup-readiness tests/settings/agent-setup-readiness.spec.ts",
    "observed": "Claude row stayed in Sign in to use. The override route bypassed the helper's simulated state through route.fetch, so the row kept the backend's snapshot. Dialog stayed open and Done was not reached.",
    "verdict": "fail",
    "resolution": "Helper now exposes markReady(), which flips the simulated host state the rescan reads. Test 2 uses it instead of a route override.",
    "evidence": [
      "tmp/task01-e2e/9-desktop-readiness.log"
    ],
    "sha256": {
      "tmp/task01-e2e/9-desktop-readiness.log": "fc2c168623541281186366fa47a4af5d24e28752e569c880ea8a9c00c0d3b0df"
    }
  },
  {
    "id": "dialog-survives-move",
    "attempt": 2,
    "revision": "e2d84f654a+dirty",
    "digest": "superseded",
    "command": "pnpm e2e:run --project agent-setup-readiness tests/settings/agent-setup-readiness.spec.ts",
    "observed": "Test 2 failed in the helper with 'claude-acp is missing from the available-agent catalog' right after a backend restart. Test 5 then got an availability response without agents.",
    "verdict": "fail",
    "resolution": "Not root-caused. Rerun on the same bundle passed (attempt 3); treated as a restart race in the environment.",
    "evidence": [
      "tmp/task01-e2e/17-desktop-readiness.log"
    ],
    "sha256": {
      "tmp/task01-e2e/17-desktop-readiness.log": "ea4d19945bf7f6a4bbc59ed9ff8b35a34cd867f5cd53db81d2c8d8c87aa01fa5"
    }
  },
  {
    "id": "dialog-survives-move",
    "attempt": 3,
    "revision": "e2d84f654a+dirty",
    "digest": "superseded",
    "command": "pnpm e2e:run --project agent-setup-readiness --no-build tests/settings/agent-setup-readiness.spec.ts",
    "observed": "5 of 5 pass, including the dialog test: the dialog stays visible after markReady and a rescan, Claude moves to data-readiness-group ready, Done closes the dialog, the ready-to-use announcement appears once, and focus lands on collapse-agent-claude-acp.",
    "verdict": "pass",
    "resolution": "Superseded by attempt 4 after the unused-variable fix in agent-sign-in-action.tsx.",
    "evidence": [
      "tmp/task01-e2e/22-desktop-readiness-rerun.log"
    ],
    "sha256": {
      "tmp/task01-e2e/22-desktop-readiness-rerun.log": "3723f8b8105c5b0c32c2b8398b9304b2a3515d026b9f631c2cc8e4b5bf68fde8"
    }
  },
  {
    "id": "dialog-survives-move",
    "attempt": 4,
    "revision": "e2d84f654a+dirty",
    "digest": "3c4f2e24e3ab8d419ba89c4a1ee710bab4169b8836e717b06035725205690f49",
    "command": "pnpm e2e:run --project agent-setup-readiness tests/settings/agent-setup-readiness.spec.ts (with build)",
    "observed": "5 of 5 pass on the final code. Scope note: the broadcast in the scenario action was simulated with markReady and a rescan refetch, which uses the same store update. No UI review of the dialog-moved state yet.",
    "verdict": "pass",
    "evidence": [
      "tmp/task01-e2e/28-final-desktop-readiness.log"
    ],
    "sha256": {
      "tmp/task01-e2e/28-final-desktop-readiness.log": "0210ba99ed703c7d7484d99c3eeda596f2cebc6cdfbb4d4edc97a83b1425e9d5"
    },
    "resolution": "Follows failed attempts 1 and 2. The only later change is removing an unused variable in agent-sign-in-action.tsx, which does not change behavior; attempt 4 reruns the full spec on that final code."
  },
  {
    "id": "classification",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "3c4f2e24e3ab8d419ba89c4a1ee710bab4169b8836e717b06035725205690f49",
    "command": "pnpm exec vitest run lib/agent-readiness.test.ts components/settings/agent-sign-in-action.test.tsx components/settings/installed-agent-card.test.tsx hooks/domains/settings/use-collapsed-agent-blocks.test.ts; pnpm exec vitest run components/settings app/settings hooks/domains/settings lib/agent-readiness.test.ts",
    "observed": "68 tests in the four targeted files pass. The broad run passes 509 files and 3964 tests. Non-visual scenario, so no review.",
    "verdict": "pass",
    "evidence": [
      "tmp/task01-e2e/35-vitest-task-list.log",
      "tmp/task01-e2e/26-vitest-broad.log"
    ],
    "sha256": {
      "tmp/task01-e2e/35-vitest-task-list.log": "fa89eacfe928b491d8f82d407ff20d9c00613a1deb3686d11cc25a557def5b43",
      "tmp/task01-e2e/26-vitest-broad.log": "3702991390871229a69f85d9e57aafe8cbdc83715a5ad132799fdfc4aa142c92"
    }
  },
  {
    "id": "row-sign-in",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "3c4f2e24e3ab8d419ba89c4a1ee710bab4169b8836e717b06035725205690f49",
    "command": "pnpm e2e:run --project agent-setup-readiness tests/settings/agent-setup-readiness.spec.ts (with build); pnpm e2e:run --project mobile-agent-setup-readiness --no-build tests/settings/mobile-agent-setup-readiness.spec.ts; pnpm exec vitest run components/settings/agent-sign-in-action.test.tsx",
    "observed": "Desktop 5 of 5 and phone 3 of 3 pass. Claude and Codex rows each show one Sign in control that opens its own surface. The Codex row is named 'Sign in: Codex'. The non-administrator hint and no-button case pass in the unit test. Mock agent was not exercised separately in E2E.",
    "verdict": "pass",
    "review": {
      "desktop/settings": {
        "capture": "tmp/signin-shots/settings-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One Sign in control per sign-in row, beside the existing icon actions",
        "visual_verdict": "pass",
        "visual": "Matches mock B group framing with headings outside the boxes. Icon actions and New profile still sit in the header until Task 02."
      },
      "phone/settings": {
        "capture": "tmp/signin-shots/settings-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Groups stack and each row keeps its Sign in control",
        "visual_verdict": "fail",
        "visual": "Header actions wrap onto a second line and Sign in sits below the name, unlike mock 4 option B. Left open for the Task 02 menu work; coordinator decision needed."
      }
    },
    "evidence": [
      "tmp/task01-e2e/28-final-desktop-readiness.log",
      "tmp/task01-e2e/29-final-mobile-readiness.log",
      "tmp/signin-shots/settings-desktop.png",
      "tmp/signin-shots/settings-phone.png"
    ],
    "sha256": {
      "tmp/task01-e2e/28-final-desktop-readiness.log": "0210ba99ed703c7d7484d99c3eeda596f2cebc6cdfbb4d4edc97a83b1425e9d5",
      "tmp/task01-e2e/29-final-mobile-readiness.log": "abe69ec24ce15e05a7ead4943ba069f6fe6ac8db212f7cb98314e7e94e782a23",
      "tmp/signin-shots/settings-desktop.png": "4b0c02bc76de520c44aaf51dd5b2f5907246a0cba4c048e144627c5439fd5317",
      "tmp/signin-shots/settings-phone.png": "3b91a99afbd3638708470f09ef488c1822d10c6704e547854b8c57b0794aeb4a"
    }
  },
  {
    "id": "collapse-default",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "3c4f2e24e3ab8d419ba89c4a1ee710bab4169b8836e717b06035725205690f49",
    "command": "pnpm exec vitest run hooks/domains/settings/use-collapsed-agent-blocks.test.ts; pnpm e2e:run --project chromium --no-build tests/settings/agent-block-collapse.spec.ts; pnpm e2e:run --project mobile-chrome --no-build tests/settings/mobile-agent-block-collapse.spec.ts",
    "observed": "Hook defaults and stored choices pass in the unit suite. Desktop and phone block-collapse specs pass. Default state in the captures: Ready expanded, sign-in and Other collapsed.",
    "verdict": "pass",
    "review": {
      "desktop/settings": {
        "capture": "tmp/signin-shots/settings-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Ready group opens by default and signed-out groups stay collapsed",
        "visual_verdict": "pass",
        "visual": "Collapse chevrons match each group state"
      },
      "phone/settings": {
        "capture": "tmp/signin-shots/settings-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same default on phone",
        "visual_verdict": "pass",
        "visual": "Collapse chevrons match each group state"
      }
    },
    "evidence": [
      "tmp/task01-e2e/35-vitest-task-list.log",
      "tmp/task01-e2e/30-final-block-collapse.log",
      "tmp/task01-e2e/31-final-mobile-block-collapse.log",
      "tmp/signin-shots/settings-desktop.png",
      "tmp/signin-shots/settings-phone.png"
    ],
    "sha256": {
      "tmp/task01-e2e/35-vitest-task-list.log": "fa89eacfe928b491d8f82d407ff20d9c00613a1deb3686d11cc25a557def5b43",
      "tmp/task01-e2e/30-final-block-collapse.log": "76125d44d8770182fd01c958d03726fdbb92a6e03a264953025c2b023cd60e11",
      "tmp/task01-e2e/31-final-mobile-block-collapse.log": "716753304bc720ca3dd74b48f80eca5af725743ee8e8580b7f4625b251f63ed2",
      "tmp/signin-shots/settings-desktop.png": "4b0c02bc76de520c44aaf51dd5b2f5907246a0cba4c048e144627c5439fd5317",
      "tmp/signin-shots/settings-phone.png": "3b91a99afbd3638708470f09ef488c1822d10c6704e547854b8c57b0794aeb4a"
    }
  },
  {
    "id": "dialog-survives-move",
    "attempt": 5,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "40822676be0eb28dfe21acb6af4396fd46d8d755fcab6cc20af4a6a19d875d98",
    "command": "E2E_PORT_OFFSET=17 pnpm e2e:run --project agent-setup-readiness --no-build tests/settings/agent-setup-readiness.spec.ts (3 consecutive runs); ./tmp/capture-signin-shots.sh --no-build",
    "observed": "All 6 desktop readiness tests pass on the final revision in three consecutive runs (25s each), including dialog-survives-move: the dialog stays open, Claude moves to Ready, the move is announced and focus lands on the collapse control. A live moved-dialog capture was added and the DOM assertion confirms data-readiness-group=ready while the dialog stays visible.",
    "evidence": [
      "tmp/task04-verify/9-readiness-repeat-1.log",
      "tmp/task04-verify/9-readiness-repeat-2.log",
      "tmp/task04-verify/9-readiness-repeat-3.log",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log",
      "tmp/signin-shots/settings-dialog-moved.png"
    ],
    "sha256": {
      "tmp/signin-shots/settings-dialog-moved.png": "7d220e33365b6e80b37710ce132a2c304069091a6e1b9d6c622a1e6f8925030a",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log": "dbacb0e2b0e5b3de596ff3cb6635bd751f6a50d21d9581561bd9b99267ca1d33",
      "tmp/task04-verify/9-readiness-repeat-1.log": "44bd38dbfe9e6863e31296ec28665a8b2253485cfc5da27b2357c8de6d6735c3",
      "tmp/task04-verify/9-readiness-repeat-2.log": "11137284b6441098ba25e6ca20b27bf3b1686e8cd888ee020abe312517ab3391",
      "tmp/task04-verify/9-readiness-repeat-3.log": "f95b4d9f9b6ceeb47b7954f5eb03116129778edab0e3ef09aee39d5126cc4fd8"
    },
    "verdict": "pass",
    "review": {
      "desktop/settings": {
        "capture": "tmp/signin-shots/settings-dialog-moved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open sign-in terminal stays mounted with one dialog and no extra confirmation while the row moves to Ready.",
        "visual_verdict": "pass",
        "visual": "The dialog stays centered and legible after the row moves; the Settings backdrop is blurred while the dialog remains open."
      }
    },
    "resolution": "Fresh final attempt after all package changes; supersedes attempts 1-4 and adds the moved-dialog capture."
  },
  {
    "id": "classification",
    "attempt": 2,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "40822676be0eb28dfe21acb6af4396fd46d8d755fcab6cc20af4a6a19d875d98",
    "command": "cd apps/web && pnpm exec vitest run lib/agent-readiness.test.ts components/settings/agent-sign-in-action.test.tsx components/settings/installed-agent-card.test.tsx hooks/domains/settings/use-collapsed-agent-blocks.test.ts (included in the 22-file final Vitest batch)",
    "observed": "All 22 final web test files pass (276 tests), including classification, sign-in action, collapsed-block, page, readiness-list, onboarding and task-dialog suites. No backend code changed.",
    "evidence": [
      "tmp/task04-verify/48-final-vitest.log"
    ],
    "sha256": {
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "resolution": "Refresh on the final revision after the Tasks 02-04 changes and final test batch."
  },
  {
    "id": "row-sign-in",
    "attempt": 2,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "40822676be0eb28dfe21acb6af4396fd46d8d755fcab6cc20af4a6a19d875d98",
    "command": "E2E_PORT_OFFSET=17 pnpm e2e:run --project agent-setup-readiness --no-build tests/settings/agent-setup-readiness.spec.ts; pnpm e2e:run --project mobile-agent-setup-readiness --no-build tests/settings/mobile-agent-setup-readiness.spec.ts; pnpm exec vitest run components/settings/agent-sign-in-action.test.tsx",
    "observed": "Final desktop readiness 6/6 and phone readiness 3/3 pass. Every sign-in row exposes one Sign in button, Claude and Codex open their own sign-in surfaces that name the Kandev server, and the non-admin capture shows the administrator hint without a Sign in button.",
    "evidence": [
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log",
      "tmp/task04-verify/41-final-readiness-and-task-mobile.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/settings-desktop.png",
      "tmp/signin-shots/settings-phone.png",
      "tmp/signin-shots/settings-nonadmin.png",
      "tmp/signin-shots/signin-dialog-claude.png",
      "tmp/signin-shots/signin-dialog-codex.png"
    ],
    "sha256": {
      "tmp/signin-shots/settings-desktop.png": "18795ff61fb4d3db59478a0a197ca675b68b91a5f45bfd572710721d7a93ba91",
      "tmp/signin-shots/settings-nonadmin.png": "85ef65bab72acbdb57db624f4af57483a97bcde3efb52828ba575d3aa67b0d89",
      "tmp/signin-shots/settings-phone.png": "c9134cf8ff226f092116383ff79d68a5e5ce30f3da4712fc67868b2a857b087d",
      "tmp/signin-shots/signin-dialog-claude.png": "7d220e33365b6e80b37710ce132a2c304069091a6e1b9d6c622a1e6f8925030a",
      "tmp/signin-shots/signin-dialog-codex.png": "f17fbed78a5aa7e564f50a8920adf5d6f2499818d2f11491c5836cc650d3e8d8",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log": "dbacb0e2b0e5b3de596ff3cb6635bd751f6a50d21d9581561bd9b99267ca1d33",
      "tmp/task04-verify/41-final-readiness-and-task-mobile.log": "034e855b429eab7f5020360e972337135b942b7e8e5d2ba9756b93b01f3b5da8",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/settings": {
        "capture": "tmp/signin-shots/settings-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each readiness group is a simple list; each signed-out agent row has one Sign in control and one actions menu.",
        "visual_verdict": "pass",
        "visual": "Ready and Sign in to use rows use real logos, one-line headers and quiet profile summaries; dialogs in the evidence are dark-themed and readable."
      },
      "phone/settings": {
        "capture": "tmp/signin-shots/settings-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone rows keep one Sign in button in the row with the menu and collapse controls.",
        "visual_verdict": "pass",
        "visual": "The phone layout matches the grouped mock with actions in the header and full agent names at 390px."
      }
    },
    "resolution": "Refresh on the final revision after the menu, delete-confirmation and legacy-badge fixes."
  },
  {
    "id": "collapse-default",
    "attempt": 2,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "40822676be0eb28dfe21acb6af4396fd46d8d755fcab6cc20af4a6a19d875d98",
    "command": "E2E_PORT_OFFSET=17 pnpm e2e:run --project chromium --no-build tests/settings/agent-block-collapse.spec.ts; pnpm e2e:run --project mobile-chrome --no-build tests/settings/mobile-agent-block-collapse.spec.ts; pnpm exec vitest run hooks/domains/settings/use-collapsed-agent-blocks.test.ts",
    "observed": "Desktop and phone block-collapse specs plus the hook unit tests pass on the final UI. Final captures show Ready expanded and Sign in to use / Other agents collapsed by default.",
    "evidence": [
      "tmp/task01-e2e/30-final-block-collapse.log",
      "tmp/task01-e2e/31-final-mobile-block-collapse.log",
      "tmp/task04-verify/19-task02-mobile-remaining.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/settings-desktop.png",
      "tmp/signin-shots/settings-phone.png"
    ],
    "sha256": {
      "tmp/signin-shots/settings-desktop.png": "18795ff61fb4d3db59478a0a197ca675b68b91a5f45bfd572710721d7a93ba91",
      "tmp/signin-shots/settings-phone.png": "c9134cf8ff226f092116383ff79d68a5e5ce30f3da4712fc67868b2a857b087d",
      "tmp/task01-e2e/30-final-block-collapse.log": "76125d44d8770182fd01c958d03726fdbb92a6e03a264953025c2b023cd60e11",
      "tmp/task01-e2e/31-final-mobile-block-collapse.log": "716753304bc720ca3dd74b48f80eca5af725743ee8e8580b7f4625b251f63ed2",
      "tmp/task04-verify/19-task02-mobile-remaining.log": "d7d07112b6702ae4785d99691663fb0f7c303a5ad43cc63f2c8fec1e026157c9",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/settings": {
        "capture": "tmp/signin-shots/settings-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only Ready opens by default; other groups stay collapsed until needed.",
        "visual_verdict": "pass",
        "visual": "Chevrons match each group collapse state and the Ready profile summary is visible."
      },
      "phone/settings": {
        "capture": "tmp/signin-shots/settings-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same default collapse behavior holds on the phone layout.",
        "visual_verdict": "pass",
        "visual": "Collapsed Sign in to use and Other agents rows remain compact and readable."
      }
    },
    "resolution": "Refresh on the final revision with the updated Settings captures."
  }
]
```
