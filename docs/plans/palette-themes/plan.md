---
created: 2026-12-17
status: implemented
requirements:
  - REQ-UI-APP-THEMES-003
system_design:
  - ../../specs/ui/system-design/application-themes.md
legacy_specs: []
---

# Change themes from the command palette

## Overview

Add a searchable **Change theme** command. One work order connects the
[theme requirement](../../specs/ui/requirements/application-themes.md#req-ui-app-themes-003-theme-selection-from-the-command-palette)
to the [existing theme provider](../../specs/ui/system-design/application-themes.md#command-palette-selection).
Prove a first selection with an empty cache before testing the menu.
The current quick switch only commits built-ins. An installed theme needs
a definition that passes the schema check.

## Scope

Include built-ins, installed themes, localized search, device persistence,
failure recovery and keyboard and touch access. Keep the quick switch and
the Color theme settings link. Leave installation, import, editing, hover
previews, account sync and new shortcuts outside this change.

## Technical approach

1. In `apps/web/components/theme/app-theme.tsx`, share the existing save path
   with a selection action that can wait for an uncached definition.
   Use `hooks/domains/plugins/theme-loader.ts` through `useThemeInventory`.
   Check the live owner and descriptor before committing. Keep the current
   theme visible during the request.
2. In `components/global-commands.tsx`, add a sibling of `buildThemeCommand`.
   Use the existing nested command pattern from Move to. Reuse the theme
   inventory, search, localization and palette navigation. This keeps the
   main list short even with many installed themes.
3. In `components/settings/general-settings.tsx`, reconcile the saved theme
   with the mounted form. Keep draft handling local to Appearance.
4. Update the [Appearance guide](../../public/appearance.md) with the direct
   switch and the separate preview and Save flow during implementation.

## ASCII UI preview

### UI-01: Desktop dialog

Open Commands with Ctrl+K or Cmd+K. Search for theme and select Change theme.

```text
[ theme                           ]   Commands | Tasks
  Change theme                                    >
  Switch to Light Mode

[< Change theme] [ Search themes...                 ]
  Themes
    System
    Light
    Dark
    Midnight          *
    Aurora
    Dawn
    Aurora
                         Enter Select     Esc Back
```

### UI-02: Phone drawer

Open the app menu, tap Search tasks, then Commands. Tap Change theme.
Use the same inset drawer for this temporary choice.

```text
                         [X]
[< Change theme]
[ aurora                   ]
  Commands
    Midnight          *
    Aurora
    Dawn
    Aurora
```

Both views cover AC-UI-APP-THEMES-003.1 through .3. The asterisk represents
an accessible checkmark for the saved variant. Keyboard focus moves independently.
The header stays above one scrolling list. The phone field wraps as needed.
Keep the last row clear of the safe area. Names, spacing and filtering examples
are illustrative. Preserve the existing palette hierarchy and tokens.

### UI-03: Recovery on either layout

For AC-UI-APP-THEMES-003.4 and .5, selection closes the palette. Keep the
current colors. Show one localized message for the applicable condition.

```text
[ Could not change the theme. Try again.             ]
[ Save or discard your theme preview in Appearance.  ]
```

Use the existing empty search message when filters match nothing. Clearing
the search restores the list. An empty inventory still offers all built-ins.

## Tests

Paths below start in `apps/web/components/`. Extend existing suites.

| Criteria | Test file | Case |
| --- | --- | --- |
| 003.1, 003.3 | `global-commands.test.tsx` | lists searchable variants and marks only the saved reference |
| 003.2 | `theme/app-theme.test.tsx` | commits a first selection after validation |
| 003.4 | `theme/app-theme.test.tsx` | preserves the saved choice on failure or supersession |
| 003.5 | `settings/general-settings.test.tsx` | keeps draft edits across palette selection |

## E2E tests

Extend `apps/web/e2e/tests/settings/application-themes.spec.ts` on
`chromium` and `mobile-application-themes.spec.ts` on `mobile-chrome`.
Cover UI-01 and UI-02 from discovery through reload. Exercise UI-03 with
a failed fetch, retry and an existing preview. The
[work order](task-01-theme-command.md#scenarios) maps checks to criteria.

## Work orders

- [x] [Task 01: Select an application theme from the palette](task-01-theme-command.md)

## Verification results

All five [scenarios](task-01-theme-command.md#results) passed. Keyboard and
touch selection applied an installed theme on first use and after reload.
Failed requests kept the prior theme. Appearance preserved unsaved edits.
The checks covered desktop Chromium, Pixel 5 emulation and both sides of
the 768px layout boundary.

## Risks

A test that selects the theme in Appearance first can hide a missing fetch.
Use a fresh page with a built-in selection. Check the variant color and
reference after reload, since two variants can share the same dark base.
