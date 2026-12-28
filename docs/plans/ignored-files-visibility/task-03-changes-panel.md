---
id: "03-changes-panel"
specification_version: 1
title: "Show ignored files in Changes"
status: done
wave: 3
depends_on:
  - "02-files-panel"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-IGNORED-FILES-VISIBILITY-001
  - REQ-UI-IGNORED-FILES-VISIBILITY-002
  - REQ-UI-IGNORED-FILES-VISIBILITY-004
acceptance_criteria:
  - AC-UI-IGNORED-FILES-VISIBILITY-001.1
  - AC-UI-IGNORED-FILES-VISIBILITY-001.6
  - AC-UI-IGNORED-FILES-VISIBILITY-002.1
  - AC-UI-IGNORED-FILES-VISIBILITY-002.2
  - AC-UI-IGNORED-FILES-VISIBILITY-002.3
  - AC-UI-IGNORED-FILES-VISIBILITY-002.4
  - AC-UI-IGNORED-FILES-VISIBILITY-002.5
  - AC-UI-IGNORED-FILES-VISIBILITY-002.6
  - AC-UI-IGNORED-FILES-VISIBILITY-002.7
  - AC-UI-IGNORED-FILES-VISIBILITY-002.8
  - AC-UI-IGNORED-FILES-VISIBILITY-004.1
  - AC-UI-IGNORED-FILES-VISIBILITY-004.2
  - AC-UI-IGNORED-FILES-VISIBILITY-004.3
  - AC-UI-IGNORED-FILES-VISIBILITY-004.5
system_design:
  - ../../specs/ui/system-design/ignored-files-visibility.md
---

# Task 03: Show ignored files in Changes

## Summary

Add the settings button to Changes and render ignored entries inline in the
Unstaged section, as distinct rows that Git actions cannot receive.

## In scope

- `useWorkspaceIgnoredFiles`, its store slice, and the browser-demo route.
- Ignored row kinds, tree merge, flat rows, lazy folders, and the file filter.
- The settings button on desktop and phone, including narrow-toolbar actions.
- Zero-count Unstaged section and the incomplete-list message.

## Out of scope

- Staged and history sections, and workspace root files.

## Acceptance

- Ignored rows sort inline, are muted without a label, and open in the viewer.
- Counts, selection, **Stage all**, commit, Diff, and Review are identical with the choice on or off.
- Only one menu button appears in a narrow toolbar.

## ASCII UI preview

Implements [UI-01, UI-02, and UI-04 in the plan](plan.md#ascii-ui-preview)
(AC 001.1, 001.6, 002.1, 002.2, 002.3, 002.5). `~` marks muted text, not a
visible character. Excerpt of UI-02:

```text
| * UNSTAGED (4) v                       Stage all   |
|   v ~.pr-screenshots/mockups~    (after expanding) |
|       ~01-popover.png~                             |
|   v apps                                           |
|     > ~node_modules~                               |
|   v docs/plans/usage                               |
|       plan.md                          +221 [+]    |
```

Excerpt of UI-04, phone sheet:

```text
|          ----            |
|  Diff                    |
|  Walkthrough             |
|  ----------------------  |
|  View                    |
|  [ ] Show ignored files  |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/slices/session-runtime/types.ts",
    "apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts",
    "apps/web/lib/browser-demo/socket-runtime.ts",
    "apps/web/lib/browser-demo/socket-workspace-runtime.ts",
    "apps/web/hooks/domains/session/use-workspace-ignored-files.ts",
    "apps/web/hooks/domains/session/use-workspace-ignored-files.test.ts",
    "apps/web/components/task/changes-panel-header.tsx",
    "apps/web/components/task/changes-panel-body-ignored-filter.test.tsx",
    "apps/web/components/task/changes-panel-header.test.tsx",
    "apps/web/components/task/changes-panel-header-actions.tsx",
    "apps/web/components/task/changes-panel-body.tsx",
    "apps/web/components/task/changes-panel-body-props.ts",
    "apps/web/components/task/changes-panel-body-context.test.tsx",
    "apps/web/components/task/changes-panel-data.tsx",
    "apps/web/components/task/changes-panel-timeline-content.tsx",
    "apps/web/components/task/changes-panel-timeline-types.ts",
    "apps/web/components/task/changes-panel-file-filter.ts",
    "apps/web/components/task/changes-panel-file-filter.test.ts",
    "apps/web/components/task/changes-file-tree-model.ts",
    "apps/web/components/task/changes-file-tree-model.test.ts",
    "apps/web/components/task/changes-timeline-model.ts",
    "apps/web/components/task/changes-timeline-model.test.ts",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/components/task/changes-timeline-working-tree.test.tsx",
    "apps/web/components/task/changes-panel-ignored-row.tsx",
    "apps/web/components/task/panel-settings-menu.tsx",
    "apps/web/components/task/mobile/mobile-changes-panel.tsx",
    "apps/web/components/task/mobile/mobile-changes-panel.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "row-model",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-002.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.5",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.6",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.7",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.8"
      ],
      "owner": "03-changes-panel",
      "setup": "Two repositories with staged, unstaged, and ignored entries, one with no unstaged files",
      "action": "Build tree, flat, filtered, and phone-compact rows with the choice on and off",
      "expected": "Ignored rows merge into Unstaged only, counts are identical, the empty section shows zero, and compact mode keeps every row",
      "check": "changes-timeline-model.test.ts, changes-file-tree-model.test.ts, and changes-panel-file-filter.test.ts",
      "surfaces": []
    },
    {
      "id": "rows",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-002.2",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.3",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.4",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.5",
        "AC-UI-IGNORED-FILES-VISIBILITY-004.5"
      ],
      "owner": "03-changes-panel",
      "setup": "A rendered working tree with an ignored folder, a load that fails once, and a listing marked truncated for one repository",
      "action": "Expand, retry, open a file, and try to range-select; then clear the truncated mark",
      "expected": "Errors allow retry, the file opens, no Git action or selection is offered, and the incomplete-list notice shows only while that repository is truncated",
      "check": "changes-timeline-working-tree.test.tsx",
      "surfaces": []
    },
    {
      "id": "toolbar",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-001.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-001.6"
      ],
      "owner": "03-changes-panel",
      "setup": "Wide, narrow, and clean Changes headers",
      "action": "Open the settings menu",
      "expected": "The checkbox is always present; narrow headers add Diff and Walkthrough to the only menu",
      "check": "changes-panel-header.test.tsx and mobile-changes-panel.test.tsx",
      "surfaces": []
    },
    {
      "id": "refresh",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-004.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-004.2"
      ],
      "owner": "03-changes-panel",
      "setup": "A listing read held open from before a write, with an expanded ignored folder",
      "action": "Without a file event, create and remove ignored entries, end the turn, then release the old read; repeat with a reconnect",
      "expected": "A second read starts immediately, the old response is dropped, additions and removals appear, and expanded contents reload in place",
      "check": "use-workspace-ignored-files.test.ts and changes-timeline-working-tree.test.tsx",
      "surfaces": []
    },
    {
      "id": "failure",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-004.3"
      ],
      "owner": "03-changes-panel",
      "setup": "Two repositories, with the listing failing entirely and then for one repository",
      "action": "Load Changes with the choice on, choose retry in the menu, then fail one repository",
      "expected": "First failure shows normal changes and a retry; retry adds ignored entries; the partial failure keeps that repository's entries, updates the other, and offers retry",
      "check": "use-workspace-ignored-files.test.ts and changes-panel-header.test.tsx",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely consequential failure is an ignored path reaching a stage or
count calculation. The row-model scenario compares both states. Browser proof of
this panel belongs to Task 04.

```bash
(cd apps/web && pnpm exec vitest run hooks/domains/session/use-workspace-ignored-files.test.ts components/task/changes- components/task/mobile/mobile-changes-panel.test.tsx components/task/panel-settings-menu.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
git diff --check
```

## Files likely touched

- `apps/web/lib/state/app-state-types.ts`
- `apps/web/lib/state/slices/session-runtime/types.ts`
- `apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts`
- `apps/web/lib/browser-demo/socket-runtime.ts`
- `apps/web/lib/browser-demo/socket-workspace-runtime.ts`
- `apps/web/hooks/domains/session/use-workspace-ignored-files.ts`
- `apps/web/hooks/domains/session/use-workspace-ignored-files.test.ts`
- `apps/web/components/task/changes-panel-header.tsx`
- `apps/web/components/task/changes-panel-header.test.tsx`
- `apps/web/components/task/changes-panel-header-actions.tsx`
- `apps/web/components/task/changes-panel-body.tsx`
- `apps/web/components/task/changes-panel-body-props.ts`
- `apps/web/components/task/changes-panel-body-context.test.tsx`
- `apps/web/components/task/changes-panel-data.tsx`
- `apps/web/components/task/changes-panel-timeline-content.tsx`
- `apps/web/components/task/changes-panel-timeline-types.ts`
- `apps/web/components/task/changes-panel-file-filter.ts`
- `apps/web/components/task/changes-panel-file-filter.test.ts`
- `apps/web/components/task/changes-file-tree-model.ts`
- `apps/web/components/task/changes-file-tree-model.test.ts`
- `apps/web/components/task/changes-timeline-model.ts`
- `apps/web/components/task/changes-timeline-model.test.ts`
- `apps/web/components/task/changes-timeline-working-tree.tsx`
- `apps/web/components/task/changes-timeline-working-tree.test.tsx`
- `apps/web/components/task/changes-panel-ignored-row.tsx`
- `apps/web/components/task/panel-settings-menu.tsx`
- `apps/web/components/task/mobile/mobile-changes-panel.tsx`
- `apps/web/components/task/mobile/mobile-changes-panel.test.tsx`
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

Task 02 supplies the settings menu and preferences.

## Risks

- Virtualized rows need size estimates for desktop and touch.
- The phone single-file header shortcut can silently drop ignored rows.
- Existing tests may locate the old overflow button by its label.

## Parallelism

`sequential`

## Inputs

- System design: Listing, Client state and refresh, Changes, Panel settings menu.
- Patterns: `useWorkspaceRootFiles`, `changes-timeline-model.ts`, `changes-panel-root-files.tsx`.

## Results

```json
[
 {
  "id": "row-model",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "1ad0113d52e6895d355db66dfef2f65f9d9542993bf016537921748d8b5bfcca",
  "observed": "Changes model tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log": "9317af6d72b002afffe4c1f3ec99605497c48415edd551619ce5bdc2b0f7e082"
  },
  "verdict": "pass"
 },
 {
  "id": "rows",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "1ad0113d52e6895d355db66dfef2f65f9d9542993bf016537921748d8b5bfcca",
  "observed": "Ignored row tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log": "9317af6d72b002afffe4c1f3ec99605497c48415edd551619ce5bdc2b0f7e082"
  },
  "verdict": "pass"
 },
 {
  "id": "toolbar",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "1ad0113d52e6895d355db66dfef2f65f9d9542993bf016537921748d8b5bfcca",
  "observed": "Header and phone panel tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log": "9317af6d72b002afffe4c1f3ec99605497c48415edd551619ce5bdc2b0f7e082"
  },
  "verdict": "pass"
 },
 {
  "id": "refresh",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "1ad0113d52e6895d355db66dfef2f65f9d9542993bf016537921748d8b5bfcca",
  "observed": "Ignored listing hook tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log": "9317af6d72b002afffe4c1f3ec99605497c48415edd551619ce5bdc2b0f7e082"
  },
  "verdict": "pass"
 },
 {
  "id": "failure",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "1ad0113d52e6895d355db66dfef2f65f9d9542993bf016537921748d8b5bfcca",
  "observed": "Hook and header failure tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web.log": "9317af6d72b002afffe4c1f3ec99605497c48415edd551619ce5bdc2b0f7e082"
  },
  "verdict": "pass"
 },
 {
  "id": "row-model",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Changes model tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log": "4a13c83424eeeb38152a47849e04aba234f5d2d9341acde19d7945edb2f32dfd"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "rows",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Ignored row tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log": "4a13c83424eeeb38152a47849e04aba234f5d2d9341acde19d7945edb2f32dfd"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "toolbar",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Header and phone panel tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log": "4a13c83424eeeb38152a47849e04aba234f5d2d9341acde19d7945edb2f32dfd"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "refresh",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Ignored listing hook tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log": "4a13c83424eeeb38152a47849e04aba234f5d2d9341acde19d7945edb2f32dfd"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "failure",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Hook and header failure tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-3.log": "4a13c83424eeeb38152a47849e04aba234f5d2d9341acde19d7945edb2f32dfd"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "row-model",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Changes model tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log": "6aff558d7bc0911b57f23c8325c58c9f700958658ef69782df621059daeccf8c"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "rows",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Ignored row tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log": "6aff558d7bc0911b57f23c8325c58c9f700958658ef69782df621059daeccf8c"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "toolbar",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Header and phone panel tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log": "6aff558d7bc0911b57f23c8325c58c9f700958658ef69782df621059daeccf8c"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "refresh",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Ignored listing hook tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log": "6aff558d7bc0911b57f23c8325c58c9f700958658ef69782df621059daeccf8c"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "failure",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "c309e0610376c842c600caf44d5b0e54b76d33588988c4e87bd53798874f7d56",
  "observed": "Hook and header failure tests pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/03-web-4.log": "6aff558d7bc0911b57f23c8325c58c9f700958658ef69782df621059daeccf8c"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 }
]
```
