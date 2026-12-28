---
id: "02-files-panel"
specification_version: 1
title: "Add the choice to Files"
status: done
wave: 2
depends_on:
  - "01-ignored-read-contract"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-IGNORED-FILES-VISIBILITY-001
  - REQ-UI-IGNORED-FILES-VISIBILITY-003
  - REQ-UI-IGNORED-FILES-VISIBILITY-004
acceptance_criteria:
  - AC-UI-IGNORED-FILES-VISIBILITY-001.1
  - AC-UI-IGNORED-FILES-VISIBILITY-001.2
  - AC-UI-IGNORED-FILES-VISIBILITY-001.3
  - AC-UI-IGNORED-FILES-VISIBILITY-001.4
  - AC-UI-IGNORED-FILES-VISIBILITY-001.5
  - AC-UI-IGNORED-FILES-VISIBILITY-003.1
  - AC-UI-IGNORED-FILES-VISIBILITY-003.2
  - AC-UI-IGNORED-FILES-VISIBILITY-003.3
  - AC-UI-IGNORED-FILES-VISIBILITY-003.4
  - AC-UI-IGNORED-FILES-VISIBILITY-004.1
  - AC-UI-IGNORED-FILES-VISIBILITY-004.2
  - AC-UI-IGNORED-FILES-VISIBILITY-004.3
system_design:
  - ../../specs/ui/system-design/ignored-files-visibility.md
---

# Task 02: Add the choice to Files

## Summary

Save the two preferences, add the shared settings menu, and apply the choice to
the Files tree and search. Files is complete after this order.

## In scope

- Both user-settings fields, end to end.
- `PanelSettingsMenu`, including pending, failure, and retry states.
- Files refresh on reconnect and turn end through `refreshChanges`.
- Files filtering, muted rows, search, and moving **Open workspace folder**.
- Localized copy in every supported locale.

## Out of scope

- Changes panel rendering, its toolbar, and its listing hook.

## Acceptance

- Existing users see ignored files in Files, now muted, with no saved choice.
- Turning the choice off removes ignored rows from the tree, range selection, and search without a tree reload.
- The three-dot button is gone and **Open workspace folder** keeps its behavior.

## ASCII UI preview

Implements [UI-03 in the plan](plan.md#ui-03-files-desktop-settings-menu-open-choice-on)
(AC 001.1, 001.5, 003.1). `~` marks muted text, not a visible character.

```text
| ~/tasks/usage/kandev         [+]  [?]  [tree] [=]  |
| v ~.pr-screenshots~          +-------------------+ |
|     > ~mockups~              | View              | |
| v apps                       | [x] Show ignored  | |
|     > backend                |     files         | |
|     > ~node_modules~         |-------------------| |
|     > web                    | Open workspace    | |
|   README.md                  |     folder        | |
|                              +-------------------+ |
```

On phones the same items appear in the existing bottom sheet.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/service/service_test.go",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/backend/internal/user/store/sqlite_test.go",
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/web/lib/types/http-user-settings.ts",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/ssr/user-settings.test.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/types/workspace-files.ts",
    "apps/web/lib/ws/workspace-files.ts",
    "apps/web/lib/ws/workspace-files.test.ts",
    "apps/web/components/task/panel-settings-menu.tsx",
    "apps/web/components/task/panel-settings-menu.test.tsx",
    "apps/web/components/task/file-browser-toolbar.tsx",
    "apps/web/components/task/file-browser-toolbar.test.tsx",
    "apps/web/components/task/file-browser.tsx",
    "apps/web/components/task/file-browser-hooks.ts",
    "apps/web/components/task/file-browser-parts.tsx",
    "apps/web/components/task/file-browser-search.ts",
    "apps/web/components/task/file-browser-refresh.ts",
    "apps/web/components/task/file-browser-restore.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-tree-reader.ts",
    "apps/web/components/task/file-browser-tree-loader.ts",
    "apps/web/components/task/file-browser-ignored.test.tsx",
    "apps/web/components/task/file-browser-refresh-freshness.test.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/lib/settings-discovery/contract.generated.json",
    "apps/web/lib/settings-discovery/profile-contract.generated.json"
  ],
  "scenarios": [
    {
      "id": "preferences",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-001.2",
        "AC-UI-IGNORED-FILES-VISIBILITY-001.3"
      ],
      "owner": "02-files-panel",
      "setup": "Stored settings with neither field, then explicit values",
      "action": "Load, update one field, and reload",
      "expected": "Changes defaults off, Files defaults on, and updating one keeps the other",
      "check": "TestIgnoredFilesPreferences in user store and service; user-settings.test.ts",
      "surfaces": []
    },
    {
      "id": "menu",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-001.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-001.4",
        "AC-UI-IGNORED-FILES-VISIBILITY-001.5"
      ],
      "owner": "02-files-panel",
      "setup": "Both preferences saved, with controllable WebSocket and HTTP saves",
      "action": "Click the checkbox rapidly, fail both transports, and save the other panel's choice meanwhile; then open the workspace folder from the menu",
      "expected": "The checkbox is disabled while saving and sends one save; failure returns it to the confirmed value with an error; the other panel's choice survives; the folder action runs and no three-dot button exists",
      "check": "panel-settings-menu.test.tsx and file-browser-toolbar.test.tsx",
      "surfaces": []
    },
    {
      "id": "files-tree",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-003.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-003.2",
        "AC-UI-IGNORED-FILES-VISIBILITY-003.3",
        "AC-UI-IGNORED-FILES-VISIBILITY-003.4"
      ],
      "owner": "02-files-panel",
      "setup": "A folder with 2,001 flagged siblings, a tracked neighbor, and nested ignored nodes",
      "action": "Switch the choice with a range selection and an active search",
      "expected": "Every flagged row is muted and named as ignored when on and absent when off; the tracked neighbor always shows; selection and search agree; a truncated search shows its notice",
      "check": "file-browser-ignored.test.tsx",
      "surfaces": []
    },
    {
      "id": "refresh",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-004.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-004.2"
      ],
      "owner": "02-files-panel",
      "setup": "A scrolled tree with expanded ordinary and ignored folders and a read held open from before a write",
      "action": "Without a file event, create and remove ignored paths at the root, in the ordinary folder, and in the ignored folder; end the turn; then release the old read. Repeat with a turn that ends during the initial load, and with a reconnect",
      "expected": "Additions and removals appear in all three places, the old read never wins, the initial-load case runs a second read, and expansion and scroll remain",
      "check": "file-browser-ignored.test.tsx and file-browser-refresh-freshness.test.ts",
      "surfaces": []
    },
    {
      "id": "failure",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-004.3"
      ],
      "owner": "02-files-panel",
      "setup": "Two repositories where classification fails for one, first with no earlier flags and then after a success",
      "action": "Load Files with the choice off, choose retry in the menu, then fail a later refresh",
      "expected": "First failure shows the affected rows unmuted while the healthy repository still hides its own; retry restores flags; a later failure keeps them",
      "check": "file-browser-ignored.test.tsx and panel-settings-menu.test.tsx",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely consequential failure is missing a new ignored path because only
known ignored folders were reread. The refresh scenario covers root and ordinary
parents without a file event. Browser proof of this panel belongs to Task 04.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -count=1 ./internal/user/... ./internal/settingscatalog ./internal/backendapp)
(cd apps/web && pnpm exec vitest run lib/ssr/user-settings.test.ts lib/ws/workspace-files.test.ts components/task/panel-settings-menu.test.tsx components/task/file-browser)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
git diff --check
```

## Files likely touched

- `apps/backend/internal/user/models/models.go`
- `apps/backend/internal/user/dto/dto.go`
- `apps/backend/internal/user/service/service.go`
- `apps/backend/internal/user/service/service_test.go`
- `apps/backend/internal/user/controller/controller.go`
- `apps/backend/internal/user/store/sqlite.go`
- `apps/backend/internal/user/store/sqlite_test.go`
- `apps/backend/internal/backendapp/boot_state_mappers.go`
- `apps/backend/internal/settingscatalog/defaults.go`
- `apps/web/lib/types/http-user-settings.ts`
- `apps/web/lib/ssr/user-settings.ts`
- `apps/web/lib/ssr/user-settings.test.ts`
- `apps/web/lib/state/slices/settings/types.ts`
- `apps/web/lib/types/workspace-files.ts`
- `apps/web/lib/ws/workspace-files.ts`
- `apps/web/lib/ws/workspace-files.test.ts`
- `apps/web/components/task/panel-settings-menu.tsx`
- `apps/web/components/task/panel-settings-menu.test.tsx`
- `apps/web/components/task/file-browser-toolbar.tsx`
- `apps/web/components/task/file-browser-toolbar.test.tsx`
- `apps/web/components/task/file-browser.tsx`
- `apps/web/components/task/file-browser-hooks.ts`
- `apps/web/components/task/file-browser-parts.tsx`
- `apps/web/components/task/file-browser-search.ts`
- `apps/web/components/task/file-browser-refresh.ts`
- `apps/web/components/task/file-browser-restore.ts`
- `apps/web/components/task/file-browser-actions.ts`
- `apps/web/components/task/file-browser-tree-reader.ts`
- `apps/web/components/task/file-browser-tree-loader.ts`
- `apps/web/components/task/file-browser-ignored.test.tsx`
- `apps/web/components/task/file-browser-refresh-freshness.test.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`

## Dependencies

Task 01.

## Risks

- Every Files tree read must pass `include_ignored`; a missed reload path would drop folders after a refresh.
- Three existing E2E specs use the `files-workspace-actions` test ID. Keep it on the new button or update them in Task 04.

## Parallelism

`sequential`

## Inputs

- System design: Preferences, Tree contents, Client state and refresh, Panel settings menu, Files, Search.
- Patterns: `review_auto_mark_on_scroll`, `file-browser-refresh.ts`, `WorkspaceActionsMenu`.

## Results

```json
[
 {
  "id": "preferences",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "29811ab2727aba20ea78d57424c8350b9973cc632384ffadd444ef69f8b07b48",
  "observed": "Store, service and user-settings mapping tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log": "1ddf9b775f2bce7464e18cca527eaec0ded79abdcaca470d4c075e5c5c01d7ec",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log": "3022d7760034a708d6165b35c1ea2fa5a381cd5e27065b85d687d57263ccc844"
  },
  "verdict": "pass"
 },
 {
  "id": "menu",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "29811ab2727aba20ea78d57424c8350b9973cc632384ffadd444ef69f8b07b48",
  "observed": "Settings menu and Files toolbar tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log": "1ddf9b775f2bce7464e18cca527eaec0ded79abdcaca470d4c075e5c5c01d7ec",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log": "3022d7760034a708d6165b35c1ea2fa5a381cd5e27065b85d687d57263ccc844"
  },
  "verdict": "pass"
 },
 {
  "id": "files-tree",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "29811ab2727aba20ea78d57424c8350b9973cc632384ffadd444ef69f8b07b48",
  "observed": "file-browser-ignored tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log": "1ddf9b775f2bce7464e18cca527eaec0ded79abdcaca470d4c075e5c5c01d7ec",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log": "3022d7760034a708d6165b35c1ea2fa5a381cd5e27065b85d687d57263ccc844"
  },
  "verdict": "pass"
 },
 {
  "id": "refresh",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "29811ab2727aba20ea78d57424c8350b9973cc632384ffadd444ef69f8b07b48",
  "observed": "file-browser refresh tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log": "1ddf9b775f2bce7464e18cca527eaec0ded79abdcaca470d4c075e5c5c01d7ec",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log": "3022d7760034a708d6165b35c1ea2fa5a381cd5e27065b85d687d57263ccc844"
  },
  "verdict": "pass"
 },
 {
  "id": "failure",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "29811ab2727aba20ea78d57424c8350b9973cc632384ffadd444ef69f8b07b48",
  "observed": "Menu retry and Files failure tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go.log": "1ddf9b775f2bce7464e18cca527eaec0ded79abdcaca470d4c075e5c5c01d7ec",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web.log": "3022d7760034a708d6165b35c1ea2fa5a381cd5e27065b85d687d57263ccc844"
  },
  "verdict": "pass"
 },
 {
  "id": "preferences",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "Store, service and user-settings mapping tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log": "a9b0b9368bf81cc9bba5023a01029667e40079ccb8cfbc7204002f19ccc4b98a",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log": "ecde2a9cccbaa589e0c96e4a2c3944b235b3deb69421f1fd5175662ef730a5aa"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "menu",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "Settings menu and Files toolbar tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log": "a9b0b9368bf81cc9bba5023a01029667e40079ccb8cfbc7204002f19ccc4b98a",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log": "ecde2a9cccbaa589e0c96e4a2c3944b235b3deb69421f1fd5175662ef730a5aa"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "files-tree",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "file-browser-ignored tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log": "a9b0b9368bf81cc9bba5023a01029667e40079ccb8cfbc7204002f19ccc4b98a",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log": "ecde2a9cccbaa589e0c96e4a2c3944b235b3deb69421f1fd5175662ef730a5aa"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "refresh",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "file-browser refresh tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log": "a9b0b9368bf81cc9bba5023a01029667e40079ccb8cfbc7204002f19ccc4b98a",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log": "ecde2a9cccbaa589e0c96e4a2c3944b235b3deb69421f1fd5175662ef730a5aa"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "failure",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "Menu retry and Files failure tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-3.log": "a9b0b9368bf81cc9bba5023a01029667e40079ccb8cfbc7204002f19ccc4b98a",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-3.log": "ecde2a9cccbaa589e0c96e4a2c3944b235b3deb69421f1fd5175662ef730a5aa"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "preferences",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "Store, service and user-settings mapping tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log": "004ccd818e281ca2c8966815a7bc071dad6f931693c737bf4311cb6b51072557",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log": "ca8947906827a635e1b494bde51322ba37319a4f2dfc5f1ce4eb758038bda0ed"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "menu",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "Settings menu and Files toolbar tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log": "004ccd818e281ca2c8966815a7bc071dad6f931693c737bf4311cb6b51072557",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log": "ca8947906827a635e1b494bde51322ba37319a4f2dfc5f1ce4eb758038bda0ed"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "files-tree",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "file-browser-ignored tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log": "004ccd818e281ca2c8966815a7bc071dad6f931693c737bf4311cb6b51072557",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log": "ca8947906827a635e1b494bde51322ba37319a4f2dfc5f1ce4eb758038bda0ed"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "refresh",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "file-browser refresh tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log": "004ccd818e281ca2c8966815a7bc071dad6f931693c737bf4311cb6b51072557",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log": "ca8947906827a635e1b494bde51322ba37319a4f2dfc5f1ce4eb758038bda0ed"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "failure",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "42228a8d0e69b19e9a86b0a38ae0e7e6057431852f95ffd5e9cc1d3264212203",
  "observed": "Menu retry and Files failure tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-go-4.log": "004ccd818e281ca2c8966815a7bc071dad6f931693c737bf4311cb6b51072557",
   "/home/worker/.cache/kdev-control/runs/ignored-files/02-web-4.log": "ca8947906827a635e1b494bde51322ba37319a4f2dfc5f1ce4eb758038bda0ed"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 }
]
```
