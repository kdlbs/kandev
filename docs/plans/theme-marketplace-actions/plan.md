---
created: 2026-12-16
status: implemented
requirements:
  - REQ-PLUGINS-THEMES-003
system_design:
  - ../../specs/plugins/system-design/theme-packages.md
legacy_specs: []
---

# Theme marketplace actions

## Overview

An administrator should be able to install Pitch black from Themes, keep
browsing, and choose it later in Appearance. The same listing should let
them remove it. One work order delivers the complete journey. Prove removal
targets the right package first, then connect both actions to Browse's
existing layout and verify the result in Appearance.

## Scope

### In scope

- Share the visual structure of **Plugins → Browse** in **Plugins → Themes**.
- Provide one direct command on each manageable theme card. Keep search,
  source feedback, file import and the existing permission boundaries.
- Keep shared package state and browser-local selection consistent across
  install, removal, failure and reload. Update the Appearance guide.

### Out of scope

- Changing palettes, the registry, package format, review of uploaded files,
  the Appearance picker, or the plugin, canvas and update workflows.
- Auto-selecting newly installed themes, per-user installation or a second
  marketplace. The completed [theme plan](../application-themes/plan.md)
  and [update fixes](../theme-pr-remediation/plan.md) remain historical.

## Technical approach

Follow the [package requirements](../../specs/plugins/requirements/theme-packages.md)
and [theme design](../../specs/plugins/system-design/theme-packages.md).
[Appearance](../../specs/ui/requirements/application-themes.md) already owns
preview, Save and recovery. No database or preference change is needed.

1. In `apps/backend/internal/plugins/themes_handlers.go`, register an admin-only
   `DELETE /api/plugins/themes/:packageId?version=...&installation_id=...`. In `service_themes.go`,
   use the existing lifecycle lock order from `Service.Uninstall`, verify the
   current record's kind, version and installation ID before `uninstallTheme`.
   Return a conflict for a changed target. Keep the unguarded generic DELETE
   out of this flow. Add the typed request to `lib/api/domains/themes-api.ts`.
2. In `apps/web/components/settings/plugins/use-plugin-actions.ts`, share the
   verified URL preparation and commit used by theme updates. A first install
   requires an absent record at preparation and under the lifecycle lock.
   Keep the update-only check in
   `installMarketplaceRelease`. Use the existing plugin store and theme
   inventory refresh. Route only uploaded files through `ThemeImportDialog`
   and `useThemeImport`.
3. Let `PluginsSettings` pass management rights, installed records and action
   callbacks to `ThemeMarketplace`. Reuse the controls and results structure
   from `marketplace-browser.tsx` and the existing `MarketplaceEntryRow` with
   a theme action in place of its default action. Keep the neutral icon or
   initial, description clamp, author, stars, license, source treatment and
   Repo link. Keep theme search, sort, refresh and file import. Omit plugin
   extension filters and redundant category choices. Keep source management
   in Browse. Use theme-specific result counts, empty text and errors.
4. Bind removal to the package, version and installation ID. Keep
   pending state outside the filtered list. Prevent repeats until the outcome
   is known. Reconcile the plugin record, update indicators, current query
   and theme inventory after writes. Keep feedback local to the list and
   preserve focus, filters and scroll. Use translated strings in every locale.

## ASCII UI preview

### UI-01. Settings → Plugins → Themes, desktop

The supplied screenshot and `theme-marketplace.tsx` show the current installed
state. Available cards currently start a review. The examples below show two
different listings to compare the proposed states.

```text
Current
[ Search............................................... ]
+---------------------------------+
| Pitch black                     |
| Pure black backgrounds ...      |
| kdlbs . MIT . 1.1.2             |
| Kandev Official                 |
| [Installed]                     |
+---------------------------------+

Proposed
 Installed    Browse    [Themes]    Canvases

[ Search themes... ]  [ Sort v ]       [Refresh] [Import theme]
2 themes
+---------------------------------+ +---------------------------------+
| [P] Pitch black v1.1.2 [Remove] | | [S] Slate v1.0.0      [Install] |
|     Warm gray on pure black.    | |     Cool gray backgrounds.      |
| * 0  by kdlbs  MIT        Repo  | | * 4  by Studio  MIT       Repo  |
+---------------------------------+ +---------------------------------+
```

Reuse Browse's two-column grid at desktop widths. Keep the command in
the top trailing position, version inline with the title when it fits,
and metadata below. There is no review or apply action on the card.
The names, counts, metadata and line breaks are illustrative.

### UI-02. Same destination on a phone

```text
[ Search themes...               ]
[Sort v]  [Refresh] [Import theme]
2 themes
+--------------------------------+
| [P] Pitch black       [Remove] |
|     v1.1.2                     |
|     Warm gray on pure black.   |
| * 0  by kdlbs  MIT       Repo  |
+--------------------------------+
+--------------------------------+
| [S] Slate            [Install] |
|     v1.0.0                     |
|     Cool gray backgrounds.     |
| * 4  by Studio  MIT      Repo  |
+--------------------------------+
```

Use one column below 768px. The existing settings page owns vertical
scrolling, including the toolbar. Direct actions stay inline because the
choice needs no additional input. Keep search and actions reachable with
the keyboard open and respect safe areas. Preserve at least 44px touch
targets and a 36px toolbar face on phones. Reflow long translations without
horizontal scrolling. Ordinary fine-pointer desktop controls stay at 28px.

### UI-03. Both layouts, action and recovery states

```text
Available      Pitch black                 [Install]
Pending        Pitch black              [Installing]
Installed      Pitch black                  [Remove]
Update ready   Pitch black  Update available [Remove]
Pending        Pitch black                [Removing]
Failed         Pitch black                 [Install]
               Could not install Pitch black.
Read only      Pitch black                 Installed

Appearance > Color Theme   [Pitch black v]    [Save changes]
After removal  Saved theme unavailable. Using the base appearance.
```

Pending actions are disabled and announced. Read-only state is plain status
text. A write error keeps the correct action after refresh. A read error
offers a retry of the read. Keep file import's explicit review separate.

## Tests

- UI-01 and UI-02, AC-PLUGINS-THEMES-003.1 and .5. Cover shared layout,
  search, read-only rendering, attribution and plugin regression in
  `theme-marketplace.test.tsx` and `marketplace-entry-row.test.tsx`.
- UI-03, AC-PLUGINS-THEMES-003.3, .4, .6, .7 and .8. Cover identity, busy
  state, errors and reconciliation in `use-plugin-actions.test.tsx`,
  `theme-marketplace.test.tsx` and `themes-api.test.ts`. Check guarded
  removal in `themes_handlers_test.go` and `service_themes_test.go`.

## E2E tests

Use `apps/web/e2e/tests/plugins/theme-marketplace.spec.ts` in `chromium`
and a sibling `mobile-theme-marketplace.spec.ts` in `mobile-chrome`.
Share the local two-variant fixture and journey. Exercise UI-01 through
UI-03 for AC-PLUGINS-THEMES-003.1 and .3 through .8. Check the actual
Appearance choices after install and removal, including reload and recovery.
Retain existing file-import and Installed update coverage on both viewports.

## Work orders

- [x] [01. Install and remove from the Themes tab](task-01-theme-actions.md)

## Verification results

The focused Go tests, 55 frontend tests and six Playwright cases passed.
The [work order](task-01-theme-actions.md#results) records both viewport
checks and the recovery test after a lost response. Screenshots use an
isolated registry. The phone run used Chromium touch emulation with a
390px-wide marketplace and the shared 44px toolbar controls.

## Risks

The catalog can associate a theme ID with another installed package. The
server must check the actual record under lock. A failed cleanup can leave
a disabled package. Re-read state so a failed removal never looks like a
successful uninstall. Removing the active theme affects every browser using
it. Each browser retains its own saved reference for recovery.
