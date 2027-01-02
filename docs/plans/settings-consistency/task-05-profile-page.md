---
id: "05-profile-page"
specification_version: 1
title: "One-page agent profile settings"
status: pending
wave: 3
depends_on:
  - "03-pickers"
  - "04-dialog-and-errors"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-PAGE-001
  - REQ-AGENTS-NO-SILENT-MODEL-FALLBACK-001
acceptance_criteria:
  - AC-AGENTS-PROFILE-PAGE-001.1
  - AC-AGENTS-PROFILE-PAGE-001.2
  - AC-AGENTS-PROFILE-PAGE-001.3
  - AC-AGENTS-PROFILE-PAGE-001.4
  - AC-AGENTS-PROFILE-PAGE-001.5
  - AC-AGENTS-PROFILE-PAGE-001.6
  - AC-AGENTS-PROFILE-PAGE-001.7
  - AC-AGENTS-PROFILE-PAGE-001.8
  - AC-AGENTS-PROFILE-PAGE-001.9
  - AC-AGENTS-PROFILE-PAGE-001.10
  - AC-AGENTS-PROFILE-PAGE-001.11
  - AC-AGENTS-PROFILE-PAGE-001.12
  - AC-AGENTS-NO-SILENT-MODEL-FALLBACK-001.6
  - AC-AGENTS-NO-SILENT-MODEL-FALLBACK-001.7
system_design:
  - ../../specs/agents/system-design/profile-settings-page.md
  - ../../specs/agents/system-design/no-silent-model-fallback-02.md
---

# Task 05: One-page agent profile settings

## Summary

The profile page shows name, model, permissions, and launch options in divided rows. Rare options open in place, and one choice replaces the three fallback controls.

## In scope

- The page, creation page, and heading actions.
- `SettingsDisclosureRow` and summaries.
- The unavailable-model choice.
- The profile delete confirmation.
- Onboarding, which shares the field component.
- The profile section of `docs/public/agents-and-profiles.md`.

## Out of scope

- The Duplicate dialog.
- Dynamic profile routing behavior.

## Acceptance

- Every option of each agent type remains reachable and saves the same values.
- Opening and saving an untouched profile sends no changed fallback value.
- A page whose save is blocked by specific fields publishes them as `invalidFields`. `invalidReason` alone remains only for causes without a field, such as permissions or loading.

## UI mocks

`final-profile-b`, `profile-b-open`, and `phone-profile` (approved "One page" option). Required: order Name, Model, Permissions, Launch options; values on the right of closed rows; Delete only in the menu.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/onboarding/agent-setup-fields.tsx","apps/web/components/settings/agent-profile-delete-dialog.tsx","apps/web/components/settings/agent-profile-page-state.ts","apps/web/components/settings/agent-profile-page.test.tsx","apps/web/components/settings/agent-profile-page.tsx","apps/web/components/settings/model-fallback-settings-shell.tsx","apps/web/components/settings/profile-form-fields.tsx","apps/web/components/settings/profile-model-fields.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-dialog.tsx","apps/web/components/settings/settings-disclosure-row.test.tsx","apps/web/components/settings/settings-disclosure-row.tsx","apps/web/components/settings/settings-error.tsx","apps/web/components/settings/settings-floating-save.tsx","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-save-provider.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/unavailable-model-choice.test.ts","apps/web/components/settings/unavailable-model-choice.ts","apps/web/e2e/tests/settings/agent-profile-cli-flags.spec.ts","apps/web/e2e/tests/settings/agent-profile-delete.spec.ts","apps/web/e2e/tests/settings/agent-profile-layout.spec.ts","apps/web/e2e/tests/settings/mobile-agent-profile-delete.spec.ts","apps/web/e2e/tests/settings/mobile-agent-profile-layout.spec.ts","apps/web/e2e/tests/settings/mobile-no-silent-model-fallback.spec.ts","apps/web/e2e/tests/settings/no-silent-model-fallback.spec.ts","apps/web/src/locales/en/agents.json","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/agents.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/agents.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/agents.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pseudo/agents.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pt-pt/agents.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/agents.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/agents.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/agents.json","apps/web/src/locales/zh-tw/settings.json","docs/public/agents-and-profiles.md"],"scenarios":[{"id":"profile-edit","ac":["AC-AGENTS-PROFILE-PAGE-001.1","AC-AGENTS-PROFILE-PAGE-001.2","AC-AGENTS-PROFILE-PAGE-001.6","AC-AGENTS-PROFILE-PAGE-001.7","AC-AGENTS-PROFILE-PAGE-001.11"],"setup":"Saved profile with flags and variables","action":"Open the flags and variables rows, edit both, close them, save, and reload","expected":"Order and summaries match the mock; drafts survive closing; values persist","check":"agent-profile-layout.spec.ts and agent-profile-cli-flags.spec.ts","surfaces":["desktop/closed","desktop/open"],"owner":"05-profile-page"},{"id":"profile-fallback","ac":["AC-AGENTS-PROFILE-PAGE-001.3","AC-AGENTS-PROFILE-PAGE-001.4","AC-AGENTS-PROFILE-PAGE-001.5","AC-AGENTS-NO-SILENT-MODEL-FALLBACK-001.6","AC-AGENTS-NO-SILENT-MODEL-FALLBACK-001.7"],"setup":"Profiles for each stored fallback combination","action":"Load, change each choice, save, and reload","expected":"Choice and stored fields follow the design table; dormant model is restored","check":"unavailable-model-choice.test.ts and no-silent-model-fallback.spec.ts","surfaces":["desktop"],"owner":"05-profile-page"},{"id":"profile-errors","ac":["AC-AGENTS-PROFILE-PAGE-001.8","AC-AGENTS-PROFILE-PAGE-001.10"],"setup":"Invalid environment variable in a closed row and a settings search link","action":"Save; then open the link","expected":"The owning row opens and its field has focus","check":"agent-profile-page.test.tsx","surfaces":[],"owner":"05-profile-page"},{"id":"profile-agents","ac":["AC-AGENTS-PROFILE-PAGE-001.9"],"setup":"Profiles for Claude, Codex, Copilot, Cursor, Devin, and Pi","action":"Open and save agent-specific options","expected":"Each option is reachable and persists","check":"Existing agent-specific settings specs","surfaces":["desktop"],"owner":"05-profile-page"},{"id":"profile-phone","ac":["AC-AGENTS-PROFILE-PAGE-001.12"],"setup":"Pixel 5","action":"Open the page, a launch row, and the heading menu","expected":"One scroll region, stacked fields, menu with Duplicate and Delete","check":"mobile-agent-profile-layout.spec.ts","surfaces":["phone/closed","phone/open"],"owner":"05-profile-page"}]}
```

## Verification

- `profile-edit`: Open the flags and variables rows, edit both, close them, save, and reload. Expected: Order and summaries match the mock; drafts survive closing; values persist. Check: agent-profile-layout.spec.ts and agent-profile-cli-flags.spec.ts.
- `profile-fallback`: Load, change each choice, save, and reload. Expected: Choice and stored fields follow the design table; dormant model is restored. Check: unavailable-model-choice.test.ts and no-silent-model-fallback.spec.ts.
- `profile-errors`: Save; then open the link. Expected: The owning row opens and its field has focus. Check: agent-profile-page.test.tsx.
- `profile-agents`: Open and save agent-specific options. Expected: Each option is reachable and persists. Check: Existing agent-specific settings specs.
- `profile-phone`: Open the page, a launch row, and the heading menu. Expected: One scroll region, stacked fields, menu with Duplicate and Delete. Check: mobile-agent-profile-layout.spec.ts.

```bash
(cd apps/web && pnpm exec vitest run components/settings/unavailable-model-choice.test.ts components/settings/settings-disclosure-row.test.tsx components/settings/agent-profile-page.test.tsx components/settings/agent-profile-delete-dialog.test.tsx)
(cd apps/web && pnpm e2e:run e2e/tests/settings/agent-profile-layout.spec.ts e2e/tests/settings/no-silent-model-fallback.spec.ts e2e/tests/settings/agent-profile-cli-flags.spec.ts e2e/tests/settings/agent-profile-delete.spec.ts e2e/tests/settings/agent-profile-provider.spec.ts e2e/tests/settings/copilot-profile-plugins.spec.ts e2e/tests/settings/cursor-plugin-mcp.spec.ts e2e/tests/settings/devin-profile-permissions.spec.ts e2e/tests/settings/pi-thinking-settings.spec.ts e2e/tests/settings/codex-app-server-profile.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-agent-profile-layout.spec.ts e2e/tests/settings/mobile-no-silent-model-fallback.spec.ts e2e/tests/settings/mobile-agent-profile-delete.spec.ts e2e/tests/settings/mobile-agent-profile-provider.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 03](task-03-pickers.md)
- [Task 04](task-04-dialog-and-errors.md)

## Risks

- Many agent-specific tests open "Show advanced options" or "Fallback settings". Change their navigation, not their outcome.
- Mounted hidden editors can register save contributors twice if the row remounts them.

## Parallelism

`sequential`

## Inputs

- `agent-profile-page.tsx`: `ProfileEditorHeader`, `ProfileEditorBody`, `ProfileEditor`.
- `profile-model-fields.tsx`: `FallbackModelPicker`.
- `model-fallback-settings-shell.tsx`: `ModelFallbackSettingsShell`.

## Results

Pending.
