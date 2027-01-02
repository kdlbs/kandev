---
status: draft
system: ui
requirements:
  - REQ-UI-SETTINGS-FORMS-001
  - REQ-UI-SETTINGS-FORMS-002
  - REQ-UI-SETTINGS-FORMS-003
---

# Settings Forms System Design

## Purpose and boundaries

This design gives settings pages one picker, one dialog shell, and one error pattern.
It changes presentation in `apps/web` only. Domain hooks keep requests, drafts, validation, and permissions.
Global `@kandev/ui` primitives keep their defaults, so task surfaces do not change by accident.

| Requirement | Section |
| --- | --- |
| REQ-UI-SETTINGS-FORMS-001 | Pickers |
| REQ-UI-SETTINGS-FORMS-002 | Dialog shell |
| REQ-UI-SETTINGS-FORMS-003 | Errors |

## Pickers

`AgentProfilePicker` in `components/settings/agent-profile-picker.tsx` stays the only settings picker for agent profiles.
It already supports search, logos, a fallback line, an unavailable value, a filter, and a disabled reason.
Extend its option line with muted agent and model text, derived from `AgentProfileOption` by one helper.
Omit the agent or model when the profile name already contains it.

Replace these other presentations:

| Current presentation | Callers |
| --- | --- |
| Raw `Select` of profiles | `workspace-edit-client.tsx`, GitHub issue and review watch dialogs, GitLab and Jira watch dialogs, `plugin-config-form.tsx` |
| `AgentSelector` | `automations/config-section.tsx`, `settings/environment-setup/start-setup-dialog-fields.tsx` |
| Own trigger and popup | `workflow-step-agent-profile-selector.tsx` |

The Linear and Sentry watch dialogs are checked with the same search, because they share the watch form pattern.
Callers pass their existing eligibility rule as `profileFilter` or `disabledOptionReason`. They do not copy it.
Option grouping by workflow use in the setup dialog stays as an optional `group` on the shared picker.

The workflow step selector also chooses a session source, which is not a profile.
Keep its views, policies, and phone surface. Replace only its profile list and trigger with the shared line and trigger parts.

`AgentSelector` stays for task surfaces. Both pickers use `Combobox`, so the `ComboboxOption` contract does not change.
`ModelConfigSelector` and `ModelCombobox` keep their option logic. They adopt the shared trigger class, 28px search field, and line class.

Put the trigger class in `settings-control.ts` as `settingsSelectTriggerClassName`.
It sets the background, border, 8px side padding, 12px text, and truncation, and it uses the `IconSelector` arrow that `SelectTrigger` already uses.
`Combobox` gains an optional `triggerIcon` property with its current arrow as the default.

## Dialog shell

Add `SettingsDialog` and `SettingsConfirmDialog` in `components/settings/settings-dialog.tsx`.
`StartSetupDialogSurface` already renders a dialog on desktop and a drawer on phones with a fixed header and footer. Move that structure into the shared shell and delete the local copy.

`SettingsDialog` accepts `open`, `onOpenChange`, `title`, `description`, `size` (`form` or `wide`), `error`, `footer`, `onSubmit`, and `children`.
With `onSubmit`, header, body, and footer are inside one `form`, so Enter keeps its native behavior.
It uses `useResponsiveBreakpoint().isMobile` to choose the presentation. The grid is header, `minmax(0,1fr)` body, error slot, and footer.
The error slot is outside the scrolling body. This makes AC-UI-SETTINGS-FORMS-003.3 independent of scroll position.

The shell owns focus on both surfaces. It records the opener, focuses the first field, and returns focus to the opener on close.
Callers do not use `autoFocus` inside the shell: it moves focus before the shell can record the opener.
A caller that needs another first target marks it with `data-settings-dialog-autofocus`, which takes priority over DOM order.
`SettingsConfirmDialog` uses the same opener handling, with Cancel as the first target for a destructive confirmation.

Crossing the phone breakpoint while a dialog is open changes the surface. Callers keep form state above the shell, as the setup dialog does, so values survive.

`SettingsConfirmDialog` uses `AlertDialog` on desktop and a non-dismissible `Drawer` with `role="alertdialog"` on phones.
It accepts `itemName`, `consequence`, `confirmLabel`, `destructive`, `pending`, `error`, and `onConfirm`.
Confirmation does not close the dialog until `onConfirm` succeeds.

Body layout uses a 16px grid. `SettingsField` stays the field wrapper.
Embedded terminals, previews, and editors use `size="wide"` and keep their own scroll region.
The leave-with-unsaved-changes dialog uses `SettingsConfirmDialog` and keeps its three actions through `footer`.

Branch choice in the setup dialog reuses `BranchSelector` with a free-text entry for an unlisted branch.
It loads branches with the existing repository branch hook when its popup first opens. A load failure keeps the typed value usable.

## Errors

`SettingsField` and `SettingsRow` accept `error`. They render one `SettingsFieldError` below the control, set `aria-invalid`, and add its ID to `aria-describedby`.
`SettingsOperationError` renders a failed action or section. It accepts a title, a cause, and an optional Retry action, with `role="alert"`.
Both live in `components/settings/settings-error.tsx`. `SettingsErrorText` becomes an alias during migration and is removed when it has no callers.

Show a required error after blur or a save attempt. A local `useFieldTouched` hook records this. Format and server errors show at once.

The save bar uses the existing contributor contract. Add an optional `invalidFields` list to `SettingsSaveContributor`, with an element ID and message for each field.
The provider counts invalid fields over dirty contributors. Its link calls the contributor's `onInvalid`, which opens the owning tab or row, and then focuses the first element.
This reuses the target disclosure event from settings discovery. Contributors without `invalidFields` keep their `invalidReason` text in the save bar.

The save bar shows the cause of a failed save. A contributor whose page shows that error beside the failure sets `ownsSaveError`, so the cause appears once.

Server errors with a known field, such as a name conflict, map to that field. All others are operation errors.
Callers that only log a failure, such as `utility-agents-section.tsx` and `utility-agent-dialog.tsx`, store it and render it in the owning section or dialog.
Retain `isHandledApiError`, so a failure that the global handler already showed is not repeated.

## Phone behavior

The shipped setup dialog and agents page actions sheet are the exemplars.
A sheet grows with its content to at most `100dvh` and owns one scroll region. Footer padding includes the safe-area inset.
The drawer library keeps the sheet and its footer above the on-screen keyboard. The shell adds no viewport offset of its own.
Pickers inside a sheet open their popup inside the same portal, so focus and touch scrolling stay in the sheet.
Editable text is 16px on phones.

## Guard against drift

Add a lint rule to `oxlint.config.mjs` that rejects imports of `DialogContent` and `AlertDialogContent` in `components/settings` and `app/settings`, except in the shell.
List any retained special case with its reason next to the rule. No other tooling is added.

## Verification

Component tests cover picker lines, disabled reasons, unavailable values, the shell on both surfaces, error association, and save bar focus.
Browser tests measure control heights, dialog widths, padding, and viewport containment on representative pages.

## Related contracts

- [Settings composition](settings-composition.md)
- [Control sizing](control-sizing.md)
- [Dialog content containment](dialog-content-containment.md)
- [Route save coordinator](../../../decisions/0046-settings-route-save-coordinator.md)
- [Implementation plan](../../../plans/settings-consistency/plan.md)
