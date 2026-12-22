---
id: "03-prompt-transfer-settings-ui"
title: "Prompt transfer settings UI"
status: done
wave: 2
depends_on: ["01-prompt-transfer-api"]
plan: "plan.md"
requirements:
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-001
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-002
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-003
acceptance_criteria:
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.1
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.3
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.4
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.6
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.7
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.1
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.4
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.5
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.7
  - AC-TASKS-SAVED-PROMPT-TRANSFER-003.1
system_design:
  - ../../specs/tasks/system-design/saved-prompt-transfer.md
---

# Task 03: Prompt transfer settings UI

## Summary

Add Export All and Import to the custom prompts section of Settings > Prompts,
an Export button to each prompt row, the export dialog, the import dialog,
toasts, and the list refresh.

## In scope

- `exportPrompts`, `exportPrompt(id)`, and `importPrompts` in
  `lib/api/domains/settings-api.ts`.
- `use-prompt-transfer.ts` hook, `prompt-transfer-actions.tsx`, and
  `prompt-import-dialog.tsx`.
- A row Export icon button in `PromptRowActions`.
- An optional `fileName` prop on `WorkflowExportDialog`.
- Localized copy in every supported `settings` catalog.
- Desktop and phone Playwright coverage.

## Out of scope

- Backend and MCP changes, and public documentation.

## ASCII UI preview

See [UI-01, UI-02, and UI-03 in the plan](plan.md#ascii-ui-preview). Button
order in UI-01 and the dialog contents are structural requirements.

```text
| Custom prompts                    [v Export all] [^ Import] [+ Add prompt] |
| code-review                                          [v] [Edit] [Delete] |
```

## Acceptance

1. Export All and row Export open the export dialog with the backend YAML, and
   Download saves `prompts.yaml`. An export failure shows an error toast.
2. Import from a file or pasted YAML closes the dialog, lists created and
   skipped names in a toast, and shows new prompts without a reload. A rejected
   import keeps the dialog and its YAML and shows the backend reason.
3. The toolbar buttons and row Export are disabled during create, edit, delete,
   or save. On phone all controls are at least 44 px high without horizontal
   overflow.

## Verification

```bash
cd apps && pnpm --filter @kandev/web test -- --run components/settings/use-prompt-transfer.test.ts lib/api/domains/settings-api.test.ts components/settings/prompts-settings.test.tsx
cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check && pnpm run i18n:ratchet
cd apps/web && pnpm e2e:run tests/settings/prompts-import-export.spec.ts
cd apps/web && pnpm e2e:run --project mobile-chrome tests/settings/mobile-prompts-import-export.spec.ts
```

## Likely files

- `apps/web/lib/api/domains/settings-api.ts`
- `apps/web/lib/api/domains/settings-api.test.ts`
- `apps/web/components/settings/use-prompt-transfer.ts` (new)
- `apps/web/components/settings/use-prompt-transfer.test.ts` (new)
- `apps/web/components/settings/prompt-transfer-actions.tsx` (new)
- `apps/web/components/settings/prompt-import-dialog.tsx` (new)
- `apps/web/components/settings/prompt-row-actions.tsx`
- `apps/web/components/settings/prompt-list-item.tsx`
- `apps/web/components/settings/prompts-settings.tsx`
- `apps/web/components/settings/workflow-export-dialog.tsx`
- `apps/web/src/locales/*/settings.json`
- `apps/web/e2e/tests/settings/prompts-import-export.spec.ts` (new)
- `apps/web/e2e/tests/settings/mobile-prompts-import-export.spec.ts` (new)

## Dependencies and risks

- Depends on Task 01 routes.
- `prompts-settings.tsx` must stay under the 600-line and function limits;
  keep transfer state in the hook.
- The row action count grows by one; check phone row width without overflow.

## Results

Done.

- Implemented `exportPrompts`, `exportPrompt(id)`, and `importPrompts` in
  `settings-api.ts`; the `use-prompt-transfer` hook owns dialog state,
  toasts, and the post-import refresh; `prompt-import-dialog.tsx` and the
  shared `WorkflowExportDialog` (`fileName` prop) render the dialogs; the
  toolbar and per-row Export buttons are wired with the create/edit
  disabled contract. Copy exists in all seven real locales.
- Deviations from the likely-file list: transfer UI tests live in
  `prompts-settings-transfer.test.tsx` (keeping `prompts-settings.test.tsx`
  untouched), and there is no separate `prompt-transfer-actions.tsx` — the
  toolbar is the inline `PromptTransferToolbar` component in
  `prompts-settings.tsx`.
- Toolbar and import-dialog footer buttons use `settingsActionClassName` so
  the shared control-sizing contract keeps them at the 44px touch target on
  phone and coarse pointers.
- Verification: `pnpm run lint`, `pnpm run typecheck`, `i18n:check`, and
  `i18n:ratchet` pass; the full `components/settings` suite passes (2,486
  tests). Desktop E2E `prompts-import-export.spec.ts` passes 7/7 and mobile
  E2E `mobile-prompts-import-export.spec.ts` passes 2/2 against the
  production build served by the Go backend. Mobile touch-size assertions
  wait for the dialog entrance animation to settle before measuring, and the
  footer Close locator is scoped to `dialog-footer` because the dialog also
  renders a screen-reader-only Close affordance.

### Review correction

- Selecting a replacement file clears the previous document and blocks Import
  until reading finishes. A failed or aborted read keeps Import disabled and
  shows a localized error. Editing the text clears the read error. The dialog
  layout is unchanged, so the existing mobile E2E still covers the phone flow.
- Verification: `cd apps/web && pnpm exec vitest run components/settings/use-prompt-transfer.test.ts` passed (17 tests). `pnpm run lint`, `pnpm run i18n:check`, `pnpm run i18n:ratchet`, and `pnpm run typecheck` passed.
