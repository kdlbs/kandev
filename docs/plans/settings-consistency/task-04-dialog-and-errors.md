---
id: "04-dialog-and-errors"
specification_version: 1
title: "Dialog shell, error placement, and save bar link"
status: in_progress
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

Add the shared settings dialog, confirmation, field error, and operation error. The utility agent and environment setup dialogs plus the leave warning prove them, and the save bar leads to invalid fields.

## In scope

- `SettingsDialog`, `SettingsConfirmDialog`, `SettingsFieldError`, and `SettingsOperationError`.
- `error` on `SettingsField` and `SettingsRow`.
- `invalidFields` in the save contributor and the save bar link. Office retention in Storage is the first page that publishes them.
- Migration of the utility agent dialog, environment setup dialog, and leave warning.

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
{"version":1,"inputs":["apps/web/components/settings/environment-setup/start-setup-dialog-body.tsx","apps/web/components/settings/environment-setup/start-setup-dialog-fields.tsx","apps/web/components/settings/environment-setup/start-setup-dialog.test.tsx","apps/web/components/settings/environment-setup/start-setup-dialog.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-dialog.test.tsx","apps/web/components/settings/settings-dialog.tsx","apps/web/components/settings/settings-error.test.tsx","apps/web/components/settings/settings-error.tsx","apps/web/components/settings/settings-floating-save.tsx","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-save-provider-helpers.ts","apps/web/components/settings/settings-save-provider-view.tsx","apps/web/components/settings/settings-save-provider.test.tsx","apps/web/components/settings/settings-save-provider.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/system/retention-settings-card.test.tsx","apps/web/components/settings/system/retention-settings-card.tsx","apps/web/components/settings/utility-agent-dialog.test.tsx","apps/web/components/settings/utility-agent-dialog.tsx","apps/web/components/settings/utility-agents-section.tsx","apps/web/e2e/helpers/settings-prompt-editor.ts","apps/web/e2e/tests/settings/mobile-settings-dialogs.spec.ts","apps/web/e2e/tests/settings/settings-dialogs.spec.ts","apps/web/e2e/tests/settings/settings-manual-save.spec.ts","apps/web/e2e/tests/system/mobile-retention-settings.spec.ts","apps/web/e2e/tests/system/retention-settings.spec.ts","apps/web/hooks/domains/system/use-retention-settings.test.tsx","apps/web/hooks/domains/system/use-retention-settings.ts","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/settings.json"],"scenarios":[{"id":"dialog-shell","ac":["AC-UI-SETTINGS-FORMS-002.1","AC-UI-SETTINGS-FORMS-002.2","AC-UI-SETTINGS-FORMS-002.3","AC-UI-SETTINGS-FORMS-002.4","AC-UI-SETTINGS-FORMS-002.5","AC-UI-SETTINGS-FORMS-002.6","AC-UI-SETTINGS-FORMS-002.7","AC-UI-SETTINGS-FORMS-002.10"],"setup":"Utility Agents page with a short viewport","action":"Open Create agent, tab through it, and close it","expected":"512px form, equal control heights, fixed header and footer, scrolling body, focus returns; sheet on a phone","check":"settings-dialogs.spec.ts and mobile-settings-dialogs.spec.ts","surfaces":["desktop","phone"],"owner":"04-dialog-and-errors"},{"id":"dialog-failure","ac":["AC-UI-SETTINGS-FORMS-002.8","AC-UI-SETTINGS-FORMS-002.9","AC-UI-SETTINGS-FORMS-003.1","AC-UI-SETTINGS-FORMS-003.2","AC-UI-SETTINGS-FORMS-003.8","AC-UI-SETTINGS-FORMS-003.9"],"setup":"Intercepted create response: name conflict, then 500, then success","action":"Submit three times","expected":"Field error, then operation error with values kept, then success; one request for each activation","check":"settings-dialogs.spec.ts","surfaces":["desktop/field-error","desktop/operation-error","phone/operation-error"],"owner":"04-dialog-and-errors"},{"id":"save-bar-link","ac":["AC-UI-SETTINGS-FORMS-003.5","AC-UI-SETTINGS-FORMS-003.6"],"setup":"Storage with Office enabled: two invalid retention fields, then the Host tab selected; later a valid draft and an intercepted failing save","action":"Activate the save bar text from the Host tab; correct the fields and make the save fail","expected":"The bar counts two fields; the Office retention tab opens and the first field in page order has focus; the failure and its cause show once and drafts remain","check":"retention-settings.spec.ts, its mobile spec, and provider tests","surfaces":["desktop","phone"],"owner":"04-dialog-and-errors"}]}
```

## Verification

- `dialog-shell`: Open Create agent, tab through it, and close it. Expected: 512px form, equal control heights, fixed header and footer, scrolling body, focus returns; sheet on a phone. Check: settings-dialogs.spec.ts and mobile-settings-dialogs.spec.ts.
- `dialog-failure`: Submit three times. Expected: Field error, then operation error with values kept, then success; one request for each activation. Check: settings-dialogs.spec.ts.
- `save-bar-link`: Activate the save bar text from the Host tab; correct the fields and make the save fail. Expected: The bar counts two fields; the Office retention tab opens and the first field in page order has focus; the failure and its cause show once and drafts remain. Check: retention-settings.spec.ts, its mobile spec, and provider tests.

```bash
(cd apps/web && pnpm exec vitest run components/settings/settings-dialog.test.tsx components/settings/settings-error.test.tsx components/settings/utility-agent-dialog.test.tsx components/settings/settings-save-provider.test.tsx components/settings/system/retention-settings-card.test.tsx)
(cd apps/web && pnpm e2e:run e2e/tests/settings/settings-dialogs.spec.ts e2e/tests/settings/settings-manual-save.spec.ts e2e/tests/system/retention-settings.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-settings-dialogs.spec.ts e2e/tests/system/mobile-retention-settings.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 01](task-01-page-frame.md)

## Risks

- A tab change can take more than one frame. Focus the field only after its tab is visible.
- Nested popovers in a phone drawer can lose focus or touch scrolling.
- The save provider skips updates that it treats as equal. Include `invalidFields` in `hasObservableChange`.

## Parallelism

`sequential`

## Inputs

- `environment-setup/start-setup-dialog.tsx`: migrate `StartSetupDialogSurface` to the shared shell.
- `environment-setup/start-setup-dialog-body.tsx`, `start-setup-dialog-fields.tsx`, and `start-setup-dialog.test.tsx`: preserve the form body, actions, and existing behavior inside the shell.
- `settings-save-provider.tsx`, `settings-save-provider-helpers.ts`, and `settings-save-provider-view.tsx`: invalid-field aggregation, focus, and save coordination.
- `settings-floating-save.tsx`: `SaveMessage`, `LeaveWithUnsavedChangesDialog`.
- `system/retention-settings-card.tsx`: publish invalid retention fields and activate the owning Storage tab before focus.

## Results

Pending.


## Resume

```json
{"progress":"Implemented the shared settings dialog and error surfaces, migrated environment setup and utility-agent dialogs, added save-bar invalid-field navigation, and added desktop/mobile coverage. Focused component tests passed 7 files and 50 tests; manual-save E2E passed 6 tests; retention invalid-field and threshold E2E cases passed.","files":"Task 04 source, locale, unit, and browser files listed under Inputs, plus the shared settings-group test correction recorded in the Task 01 check.","evidence":"The last focused desktop dialog E2E rerun still fails on focus restoration in settings-dialogs.spec.ts; the operation-error locator also needs inspection. Existing failure log: /tmp/kandev-run.e2e.xw4I2R5W.log. A decision request with evidence and options was sent to the oldest session (5356e27a-868e-4e30-81a1-1d5db9b027cd) and is pending.","remaining":"Resolve focus restoration and the dialog content locator, then rerun the affected desktop and mobile dialog cases. Complete Task 04 scenarios and continue Tasks 05–10.","next":"Wait for the initial plan owner’s decision on the focus restoration approach. Apply that decision, run focused checks, and proceed with the remaining work orders."}
```
