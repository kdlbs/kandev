---
id: "02-settings-menus"
specification_version: 1
title: "Move secondary actions into menus"
status: in_progress
wave: 2
depends_on:
  - "01-settings-groups"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-READINESS-OVERVIEW-001
  - REQ-AGENTS-READINESS-OVERVIEW-002
acceptance_criteria:
  - AC-AGENTS-READINESS-OVERVIEW-001.7
  - AC-AGENTS-READINESS-OVERVIEW-002.1
  - AC-AGENTS-READINESS-OVERVIEW-002.3
  - AC-AGENTS-READINESS-OVERVIEW-002.4
  - AC-AGENTS-READINESS-OVERVIEW-002.5
  - AC-AGENTS-READINESS-OVERVIEW-002.6
  - AC-AGENTS-READINESS-OVERVIEW-002.7
system_design:
  - ../../specs/agents/system-design/agent-readiness-overview.md
---

# Task 02: Move secondary actions into menus

## Summary

The Agents page shows Install agents and one page menu. Agent rows and profile rows each have one menu, and New profile follows the profile list.

## In scope

- Page menu with update count, and controlled Agent options and host shell.
- Agent menu for Runtime details, Update agent and Check sign-in.
- Divided profile rows with a quiet summary and one menu at every width.
- A shared E2E helper that opens menus. Update affected Settings specs.
- Agents settings text in public docs.

## Out of scope

- Runtime manager, runtime details and profile editor behavior.
- First run and Start Task.

## Acceptance

- Every action available before the change is still reachable by mouse, keyboard and touch with the same permission.
- Closing a surface opened from a menu returns focus to that menu button.
- Existing agent and runtime links reach the same destinations.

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
UI-02 menus, desktop and phone
Page [...]                    Agent [...]            Profile [...]
  Agent runtime updates  2      Runtime details        Duplicate
  Options                       Update agent           Delete
  Terminal                      Check sign-in
  Rescan
  Add custom agent
```

The phone row uses the same order. Covers AC-AGENTS-READINESS-OVERVIEW-001.7,
002.1 and 002.3 to .7.

See the [complete preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/settings/agents/page.tsx",
    "apps/web/app/settings/agents/page.test.tsx",
    "apps/web/app/settings/agents/agent-options-dialog.tsx",
    "apps/web/components/settings/agents-page-menu.tsx",
    "apps/web/components/settings/agents-page-menu.test.tsx",
    "apps/web/components/settings/installed-agent-card.tsx",
    "apps/web/components/settings/installed-agent-card.test.tsx",
    "apps/web/components/settings/agent-runtime-summary.tsx",
    "apps/web/components/settings/agent-runtime-update-control.tsx",
    "apps/web/components/settings/agents/agent-profiles-section.tsx",
    "apps/web/components/settings/agents/agent-profiles-section.test.tsx",
    "apps/web/e2e/helpers/agents-settings-menus.ts",
    "apps/web/e2e/tests/settings/agent-page-options.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-page-options.spec.ts",
    "apps/web/e2e/tests/settings/agent-profile-layout.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-profile-layout.spec.ts",
    "apps/web/e2e/tests/settings/agent-profile-duplicate.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-profile-duplicate.spec.ts",
    "apps/web/e2e/tests/settings/agent-runtime-identity.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-runtime-identity.spec.ts",
    "apps/web/e2e/tests/settings/agent-runtime-update.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-runtime-update.spec.ts",
    "docs/public/agents-and-profiles.md",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json"
  ],
  "deleted": [
    "apps/web/components/settings/installed-agents-header.tsx",
    "apps/web/components/settings/agents-runtime-entry.tsx",
    "apps/web/components/settings/runtime-updates-button.tsx"
  ],
  "scenarios": [
    {
      "id": "menu-focus",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-002.3",
        "AC-AGENTS-READINESS-OVERVIEW-002.6",
        "AC-AGENTS-READINESS-OVERVIEW-002.7"
      ],
      "setup": "One agent has an update; use keyboard on desktop and touch on phone",
      "action": "Open and dismiss each surface from the page and agent menus",
      "expected": "The correct surface opens once, the update count and indicator are shown, and focus returns to the menu button",
      "check": "Desktop and phone page-options, runtime-identity and runtime-update specs",
      "risk": "high",
      "cadence": "early",
      "surfaces": [
        "desktop/menus",
        "phone/menus"
      ],
      "owner": "02-settings-menus"
    },
    {
      "id": "profile-actions",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-002.4",
        "AC-AGENTS-READINESS-OVERVIEW-002.5"
      ],
      "setup": "Agents with zero, one and three profiles, one with saved fallback and mode",
      "action": "Create, duplicate, reorder and delete a profile",
      "expected": "Summary text matches saved policy, actions work from one menu, order persists and New profile follows the list",
      "check": "agent-profiles-section.test.tsx and desktop and phone profile-layout and profile-duplicate specs",
      "surfaces": [
        "desktop/profiles",
        "phone/profiles"
      ],
      "owner": "02-settings-menus"
    },
    {
      "id": "permissions-and-width",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.7",
        "AC-AGENTS-READINESS-OVERVIEW-002.1",
        "AC-AGENTS-READINESS-OVERVIEW-002.6"
      ],
      "setup": "Administrator and read-only user at 1280px, 390px and 320px",
      "action": "Open both menus",
      "expected": "Only permitted actions appear, targets measure 44px on phones and the page does not scroll sideways",
      "check": "agents-page-menu.test.tsx and mobile-agent-profile-layout.spec.ts",
      "surfaces": [
        "desktop/settings",
        "phone/settings"
      ],
      "owner": "02-settings-menus"
    }
  ]
}
```

## Verification

The highest risk is a dialog that closes or loses focus as its menu closes. Run
`menu-focus` first with a keyboard and on a touch device profile. Confirm that
CI covers the remaining Settings specs before publication.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run app/settings/agents/page.test.tsx components/settings/agents-page-menu.test.tsx components/settings/installed-agent-card.test.tsx components/settings/agents/agent-profiles-section.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/settings/agent-page-options.spec.ts tests/settings/agent-profile-layout.spec.ts tests/settings/agent-profile-duplicate.spec.ts tests/settings/agent-runtime-identity.spec.ts tests/settings/agent-runtime-update.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome --no-build tests/settings/mobile-agent-page-options.spec.ts tests/settings/mobile-agent-profile-layout.spec.ts tests/settings/mobile-agent-profile-duplicate.spec.ts tests/settings/mobile-agent-runtime-identity.spec.ts tests/settings/mobile-agent-runtime-update.spec.ts)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/web/app/settings/agents/page.tsx`
- `apps/web/app/settings/agents/page.test.tsx`
- `apps/web/app/settings/agents/agent-options-dialog.tsx`
- `apps/web/components/settings/agents-page-menu.tsx`
- `apps/web/components/settings/agents-page-menu.test.tsx`
- `apps/web/components/settings/installed-agents-header.tsx`
- `apps/web/components/settings/agents-runtime-entry.tsx`
- `apps/web/components/settings/runtime-updates-button.tsx`
- `apps/web/components/settings/installed-agent-card.tsx`
- `apps/web/components/settings/installed-agent-card.test.tsx`
- `apps/web/components/settings/agent-runtime-summary.tsx`
- `apps/web/components/settings/agent-runtime-update-control.tsx`
- `apps/web/components/settings/agents/agent-profiles-section.tsx`
- `apps/web/components/settings/agents/agent-profiles-section.test.tsx`
- `apps/web/e2e/helpers/agents-settings-menus.ts`
- `apps/web/e2e/tests/settings/agent-page-options.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-page-options.spec.ts`
- `apps/web/e2e/tests/settings/agent-profile-layout.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-profile-layout.spec.ts`
- `apps/web/e2e/tests/settings/agent-profile-duplicate.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-profile-duplicate.spec.ts`
- `apps/web/e2e/tests/settings/agent-runtime-identity.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-runtime-identity.spec.ts`
- `apps/web/e2e/tests/settings/agent-runtime-update.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-runtime-update.spec.ts`
- `docs/public/agents-and-profiles.md`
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

[Task 01](task-01-settings-groups.md) supplies the classifier, sign-in action and keyed groups.

## Risks

- Other Settings specs also use the moved controls. Search for `runtime-updates-button`, `agent-update-trigger-`, `agent-runtime-info-`, `open-host-shell`, `rescan-agents-button` and `new-agent-button`, then update each caller and add it to the inputs.

## Parallelism

`sequential`

## Inputs

- [Agents settings](../../specs/agents/system-design/agent-readiness-overview.md#agents-settings).
- Current `ProfileRowActions` menu and its delayed delete confirmation.

## Results

```json
[
  {
    "id": "menu-focus",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "d31de146066d3900db89e4c3de2dbc6af1e99bca01f02536fd5c6186bd441755",
    "command": "cd apps/web && pnpm run typecheck && pnpm run i18n:check; pnpm e2e:run --project chromium tests/settings/agent-page-options.spec.ts tests/settings/agent-profile-layout.spec.ts tests/settings/agent-profile-duplicate.spec.ts tests/settings/agent-runtime-identity.spec.ts tests/settings/agent-runtime-update.spec.ts; pnpm e2e:run --project mobile-chrome --no-build tests/settings/mobile-agent-page-options.spec.ts tests/settings/mobile-agent-profile-layout.spec.ts tests/settings/mobile-agent-profile-duplicate.spec.ts tests/settings/mobile-agent-runtime-identity.spec.ts tests/settings/mobile-agent-runtime-update.spec.ts",
    "observed": "Final exact suites pass: desktop 36/36 and mobile 16/16. Page actions are behind one menu with Install agents; agent menu opens Runtime details, Update Claude and Check sign-in; update count, focus-return and keyboard/touch menu paths pass. Additional final settings specs (host CLI, profile order/delete, runtime bulk update/copilot, self update, browse, Antigravity, Minimax, unified Grok, custom agents, composition) also pass.",
    "evidence": [
      "tmp/task04-verify/43-task02-exact-desktop.log",
      "tmp/task04-verify/44-task02-exact-mobile.log",
      "tmp/task04-verify/16-antigravity-rerun.log",
      "tmp/task04-verify/18-profile-order-after-fix2.log",
      "tmp/task04-verify/19-task02-mobile-remaining.log",
      "tmp/task04-verify/22-unified-grok-desktop.log",
      "tmp/task04-verify/23-unified-grok-mobile.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/settings-page-menu-open.png",
      "tmp/signin-shots/settings-agent-menu-open.png",
      "tmp/signin-shots/settings-phone-menu-open.png"
    ],
    "sha256": {
      "tmp/signin-shots/settings-agent-menu-open.png": "30239a4a68d35036135800c16a2722f3523cc79300c018876f8c4e5a3177c4b3",
      "tmp/signin-shots/settings-page-menu-open.png": "cf26b58b626f30d26c4031be89e61dd8d5c605c5cb73ce589154044ca07f1dc8",
      "tmp/signin-shots/settings-phone-menu-open.png": "24270dad78c0d6527969cc125cf110ffddffd3c3a293736b916428e762ca0ef3",
      "tmp/task04-verify/16-antigravity-rerun.log": "1e23675163055b0c450a4c9fafcb3b0192e3e9c852c9a454db16b8032f0fc2da",
      "tmp/task04-verify/18-profile-order-after-fix2.log": "3a3106e9456ce4c4c71c1b607a229a4798935d35997e09b266afe5fe9ac1effa",
      "tmp/task04-verify/19-task02-mobile-remaining.log": "d7d07112b6702ae4785d99691663fb0f7c303a5ad43cc63f2c8fec1e026157c9",
      "tmp/task04-verify/22-unified-grok-desktop.log": "5c5ac562f5bdb71c66a2d2e6133e8852da36779db4d09dacfafd2e971a1fd95c",
      "tmp/task04-verify/23-unified-grok-mobile.log": "5a0d060641a6bf828954f933b9f374295092d8383bc5c4c22d2d505e1102af81",
      "tmp/task04-verify/43-task02-exact-desktop.log": "da9456a7d1950e9a515e18c37409716c433194a4d94bf699b2acc7e5161ad334",
      "tmp/task04-verify/44-task02-exact-mobile.log": "645c39d25d4e2fdb0b99a71abfd6fc35e731ccccc9026124944981da921366c7",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/menus": {
        "capture": "tmp/signin-shots/settings-agent-menu-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "One page menu and one agent menu expose the secondary actions; the open menus show the expected single action each.",
        "visual_verdict": "pass",
        "visual": "Menus are anchored cleanly with icons and labels; the page-menu capture also shows the page menu items without crowding the header."
      },
      "phone/menus": {
        "capture": "tmp/signin-shots/settings-phone-menu-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same page menu opens from the phone header with touch-sized rows.",
        "visual_verdict": "pass",
        "visual": "The phone menu sheet fits the 390px viewport with all five items legible and no clipping."
      }
    }
  },
  {
    "id": "profile-actions",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "d31de146066d3900db89e4c3de2dbc6af1e99bca01f02536fd5c6186bd441755",
    "command": "cd apps/web && pnpm exec vitest run components/settings/agents/agent-profiles-section.test.tsx components/settings/agents/agent-profiles-section-delete-inventory.test.tsx components/settings/agents/agent-admin-gating.test.tsx; pnpm e2e:run --project chromium --no-build tests/settings/agent-profile-order.spec.ts tests/settings/agent-profile-delete.spec.ts tests/settings/agent-profile-delete-dynamic.spec.ts; pnpm e2e:run --project mobile-chrome --no-build tests/settings/mobile-agent-profile-delete.spec.ts",
    "observed": "Profile actions pass on final code. Pointer and keyboard reorder persist across clients and reload (3/3); desktop deletion specs 8/8 and mobile deletion 3/3 pass. Delete confirmation now opens after the controlled profile menu closes, preventing the menu focus scope from dismissing the confirmation. Earlier menu-open interaction exposed this race and the fix was rechecked by unit and both browser deletion suites.",
    "evidence": [
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/task04-verify/43-task02-exact-desktop.log",
      "tmp/task04-verify/44-task02-exact-mobile.log",
      "tmp/task04-verify/18-profile-order-after-fix2.log",
      "tmp/task04-verify/38-profile-delete-desktop.log",
      "tmp/task04-verify/39-profile-delete-mobile.log",
      "tmp/signin-shots/settings-desktop.png",
      "tmp/signin-shots/settings-phone.png"
    ],
    "sha256": {
      "tmp/signin-shots/settings-desktop.png": "18795ff61fb4d3db59478a0a197ca675b68b91a5f45bfd572710721d7a93ba91",
      "tmp/signin-shots/settings-phone.png": "c9134cf8ff226f092116383ff79d68a5e5ce30f3da4712fc67868b2a857b087d",
      "tmp/task04-verify/18-profile-order-after-fix2.log": "3a3106e9456ce4c4c71c1b607a229a4798935d35997e09b266afe5fe9ac1effa",
      "tmp/task04-verify/38-profile-delete-desktop.log": "abc4b830f0d02b1db760f4f6dd312110139fffff88db4d479348a57c202c355a",
      "tmp/task04-verify/39-profile-delete-mobile.log": "380b42c6186c79328c5627dce554cc2e7ff3631c84204d311766e93da66313f9",
      "tmp/task04-verify/43-task02-exact-desktop.log": "da9456a7d1950e9a515e18c37409716c433194a4d94bf699b2acc7e5161ad334",
      "tmp/task04-verify/44-task02-exact-mobile.log": "645c39d25d4e2fdb0b99a71abfd6fc35e731ccccc9026124944981da921366c7",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/profiles": {
        "capture": "tmp/signin-shots/settings-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One divided row per profile with a quiet summary, one actions menu and a New profile line after the list.",
        "visual_verdict": "pass",
        "visual": "Profile name and summary align under the agent name; the actions menu is right-aligned without card-in-card chrome."
      },
      "phone/profiles": {
        "capture": "tmp/signin-shots/settings-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone rows keep the same summary and menu placement with touch-sized actions.",
        "visual_verdict": "pass",
        "visual": "The profile row and New profile line fit the 390px layout without horizontal overflow."
      }
    }
  },
  {
    "id": "permissions-and-width",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "d31de146066d3900db89e4c3de2dbc6af1e99bca01f02536fd5c6186bd441755",
    "command": "cd apps/web && pnpm exec vitest run components/settings/agents-page-menu.test.tsx components/settings/agents/agent-admin-gating.test.tsx; pnpm e2e:run --project chromium --no-build tests/settings/agent-profile-layout.spec.ts; pnpm e2e:run --project mobile-chrome --no-build tests/settings/mobile-agent-profile-layout.spec.ts; ./tmp/capture-signin-shots.sh --no-build",
    "observed": "Final desktop 36/36 and mobile 16/16 settings suites pass including narrow-width and non-admin checks. Captures cover 1280px administrator and member views plus 390px and 320px phone layouts with no document overflow. At 320px the row keeps all controls inside the card and truncates the long agent name.",
    "evidence": [
      "tmp/task04-verify/43-task02-exact-desktop.log",
      "tmp/task04-verify/44-task02-exact-mobile.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/settings-nonadmin.png",
      "tmp/signin-shots/settings-phone.png",
      "tmp/signin-shots/settings-phone-320.png"
    ],
    "sha256": {
      "tmp/signin-shots/settings-nonadmin.png": "85ef65bab72acbdb57db624f4af57483a97bcde3efb52828ba575d3aa67b0d89",
      "tmp/signin-shots/settings-phone-320.png": "5d01a526033eaaf65f0d39e6d6d94f6fe9b11130784c44df76257761a3e50c5c",
      "tmp/signin-shots/settings-phone.png": "c9134cf8ff226f092116383ff79d68a5e5ce30f3da4712fc67868b2a857b087d",
      "tmp/task04-verify/43-task02-exact-desktop.log": "da9456a7d1950e9a515e18c37409716c433194a4d94bf699b2acc7e5161ad334",
      "tmp/task04-verify/44-task02-exact-mobile.log": "645c39d25d4e2fdb0b99a71abfd6fc35e731ccccc9026124944981da921366c7",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/settings": {
        "capture": "tmp/signin-shots/settings-nonadmin.png",
        "simplicity_verdict": "pass",
        "simplicity": "A member sees the same readable settings with install and destructive profile actions removed; sign-in rows show the administrator hint.",
        "visual_verdict": "pass",
        "visual": "Header keeps only the actions menu; rows stay aligned and legible with no stray admin controls."
      },
      "phone/settings": {
        "capture": "tmp/signin-shots/settings-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The 390px phone keeps one header actions menu with Install agents and touch-sized row actions.",
        "visual_verdict": "pass",
        "visual": "Rows stay contained at 390px; the separate 320px capture also has no horizontal overflow, though long names truncate to initials."
      }
    }
  }
]
```
