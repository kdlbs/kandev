---
id: "04-dialog-and-errors"
specification_version: 1
title: "Dialog shell, error placement, and save bar link"
status: pending
wave: 2
depends_on:
  - "01-page-frame"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SETTINGS-FORMS-002
  - REQ-UI-SETTINGS-FORMS-003
acceptance_criteria:
  - AC-UI-SETTINGS-FORMS-002.1
  - AC-UI-SETTINGS-FORMS-002.2
  - AC-UI-SETTINGS-FORMS-002.3
  - AC-UI-SETTINGS-FORMS-002.4
  - AC-UI-SETTINGS-FORMS-002.5
  - AC-UI-SETTINGS-FORMS-002.6
  - AC-UI-SETTINGS-FORMS-002.7
  - AC-UI-SETTINGS-FORMS-002.8
  - AC-UI-SETTINGS-FORMS-002.9
  - AC-UI-SETTINGS-FORMS-002.10
  - AC-UI-SETTINGS-FORMS-003.1
  - AC-UI-SETTINGS-FORMS-003.2
  - AC-UI-SETTINGS-FORMS-003.5
  - AC-UI-SETTINGS-FORMS-003.6
  - AC-UI-SETTINGS-FORMS-003.8
  - AC-UI-SETTINGS-FORMS-003.9
system_design:
  - ../../specs/ui/system-design/settings-forms.md
---

# Task 04: Dialog shell, error placement, and save bar link

## Summary

Add the shared settings dialog, confirmation, field error, and operation error. The utility agent dialog and the leave warning prove them, and the save bar leads to invalid fields.

## In scope

- `SettingsDialog`, `SettingsConfirmDialog`, `SettingsFieldError`, and `SettingsOperationError`.
- `error` on `SettingsField` and `SettingsRow`.
- `invalidFields` in the save contributor and the save bar link.
- Migration of the utility agent dialog and the leave warning.

## Out of scope

- Migration of other dialogs and page errors.

## Acceptance

- A failed submit keeps values and shows its error above the footer on both surfaces.
- The save bar link focuses an invalid field in an inactive tab or closed row.

## UI mocks

`new-dlg-more`, `new-dlg-err`, `new-err-page`, and `new-phone-dlg`. Required: labels above fields, 16px padding, error under its field, operation error directly above a fixed footer, and a full-width action pair on phones.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-dialog.test.tsx","apps/web/components/settings/settings-dialog.tsx","apps/web/components/settings/settings-error.test.tsx","apps/web/components/settings/settings-error.tsx","apps/web/components/settings/settings-floating-save.tsx","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-save-provider.test.tsx","apps/web/components/settings/settings-save-provider.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/utility-agent-dialog.test.tsx","apps/web/components/settings/utility-agent-dialog.tsx","apps/web/components/settings/utility-agents-section.tsx","apps/web/e2e/tests/settings/mobile-settings-dialogs.spec.ts","apps/web/e2e/tests/settings/settings-dialogs.spec.ts","apps/web/e2e/tests/settings/settings-manual-save.spec.ts","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/settings.json"],"scenarios":[{"id":"dialog-shell","ac":["AC-UI-SETTINGS-FORMS-002.1","AC-UI-SETTINGS-FORMS-002.2","AC-UI-SETTINGS-FORMS-002.3","AC-UI-SETTINGS-FORMS-002.4","AC-UI-SETTINGS-FORMS-002.5","AC-UI-SETTINGS-FORMS-002.6","AC-UI-SETTINGS-FORMS-002.7","AC-UI-SETTINGS-FORMS-002.10"],"setup":"Utility Agents page with a short viewport","action":"Open Create agent, tab through it, and close it","expected":"512px form, equal control heights, fixed header and footer, scrolling body, focus returns; sheet on a phone","check":"settings-dialogs.spec.ts and mobile-settings-dialogs.spec.ts","surfaces":["desktop","phone"],"owner":"04-dialog-and-errors"},{"id":"dialog-failure","ac":["AC-UI-SETTINGS-FORMS-002.8","AC-UI-SETTINGS-FORMS-002.9","AC-UI-SETTINGS-FORMS-003.1","AC-UI-SETTINGS-FORMS-003.2","AC-UI-SETTINGS-FORMS-003.8","AC-UI-SETTINGS-FORMS-003.9"],"setup":"Intercepted create response: name conflict, then 500, then success","action":"Submit three times","expected":"Field error, then operation error with values kept, then success; one request for each activation","check":"settings-dialogs.spec.ts","surfaces":["desktop/field-error","desktop/operation-error","phone/operation-error"],"owner":"04-dialog-and-errors"},{"id":"save-bar-link","ac":["AC-UI-SETTINGS-FORMS-003.5","AC-UI-SETTINGS-FORMS-003.6"],"setup":"Two invalid fields, one in an inactive tab","action":"Activate the save bar text; then make a valid save fail","expected":"Count is correct, the tab opens and the first field has focus; the failure and cause show and drafts remain","check":"settings-manual-save.spec.ts and provider tests","surfaces":["desktop","phone"],"owner":"04-dialog-and-errors"}]}
```

## Verification

- `dialog-shell`: Open Create agent, tab through it, and close it. Expected: 512px form, equal control heights, fixed header and footer, scrolling body, focus returns; sheet on a phone. Check: settings-dialogs.spec.ts and mobile-settings-dialogs.spec.ts.
- `dialog-failure`: Submit three times. Expected: Field error, then operation error with values kept, then success; one request for each activation. Check: settings-dialogs.spec.ts.
- `save-bar-link`: Activate the save bar text; then make a valid save fail. Expected: Count is correct, the tab opens and the first field has focus; the failure and cause show and drafts remain. Check: settings-manual-save.spec.ts and provider tests.

```bash
(cd apps/web && pnpm exec vitest run components/settings/settings-dialog.test.tsx components/settings/settings-error.test.tsx components/settings/utility-agent-dialog.test.tsx components/settings/settings-save-provider.test.tsx)
(cd apps/web && pnpm e2e:run e2e/tests/settings/settings-dialogs.spec.ts e2e/tests/settings/settings-manual-save.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-settings-dialogs.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 01](task-01-page-frame.md)

## Risks

- Nested popovers in a phone drawer can lose focus or touch scrolling.
- The save provider skips updates that it treats as equal. Include `invalidFields` in `hasObservableChange`.

## Parallelism

`sequential`

## Inputs

- `environment-setup/start-setup-dialog.tsx`: `StartSetupDialogSurface`.
- `settings-save-provider.tsx`: `SettingsSaveContributor`, `hasObservableChange`.
- `settings-floating-save.tsx`: `SaveMessage`, `LeaveWithUnsavedChangesDialog`.

## Results

Pending.
