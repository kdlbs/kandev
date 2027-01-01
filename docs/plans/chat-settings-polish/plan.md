---
created: 2026-12-27
status: implemented
requirements:
  - REQ-UI-MERMAID-RENDERING-004
  - REQ-UI-COMPACT-ACTIVITY-004
  - REQ-UI-SETTINGS-COMPOSITION-001
system_design:
  - ../../specs/ui/system-design/mermaid-frame-height.md
  - ../../specs/ui/system-design/compact-chat-activity.md
  - ../../specs/ui/system-design/settings-composition.md
legacy_specs: []
---

# Implementation Plan: Chat and settings polish

## Overview

Three independent presentation corrections, in any order: diagrams open at full height, the live timer sits beside its action, and Changelog gets its own icon.

## Scope

### In scope

- Automatic diagram height in chat and both plan modes.
- Position of elapsed time in the live activity header.
- The Changelog menu icon.

### Out of scope

- Zoom behavior, manual resizing and the plan's initial zoom.
- The separate Working row, which already shows time beside its label.
- The shared database icon on Data & Logs and Storage.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Diagrams:** `mermaid-block.tsx` and `tiptap-mermaid-extension.ts` wrap the natural height in `min(..., 50dvh)`. This cap causes the inner scrolling. Remove it. In plans, keep an empty bottom inset where a horizontal scrollbar fits. Keep the `--mermaid-frame-height` override for manual sizing.
- **Timer:** `turn-group-header.tsx` positions elapsed time absolutely at the right edge. Move it into the row's flow after a shrinkable button and drop `pr-16`.
- **Icon:** `settings-menu-sections.ts` assigns `IconRefresh` to both entries. Use `IconSparkles` for Changelog.

No new components, settings, dependencies or copy.

## ASCII UI preview

Order and grouping are required. Spacing is illustrative.

UI-01: Tall diagram in chat or a plan, automatic height (AC-UI-MERMAID-RENDERING-004.4)

```text
Before                       After
+---------------------+     +---------------------+
|  [Available]       ^|     |  [Available]        |
|      |             ||     |      |              |
|  [Suspended]       v|     |  [Suspended]        |
+--------===----------+     |      |              |
(rest needs scrolling)      |  [Retired]          |
                            |      |              |
                            |  [Replacement]      |
                            +--------===----------+
```

Phone uses the same composition with the existing taller touch grip.

UI-02: Live activity header (AC-UI-COMPACT-ACTIVITY-004.6)

```text
Before  [x] 6 :: Running command                      2h 20m 53s
After   [x] 6 :: Running command  2h 20m 53s
Long    [x] 6 :: Running command pnpm run typec...  2h 20m 53s
```

Phone uses the same order. The whole row stays tappable.

UI-03: Settings menu, System section (AC-UI-SETTINGS-COMPOSITION-001.7)

```text
Before               After
(refresh) Updates    (refresh)  Updates
(refresh) Changelog  (sparkles) Changelog
```

Phone renders the same menu data.

## Tests

Extend existing browser suites because layout is the behavior under test. Existing component tests cover manual resizing and timer accessibility.

## E2E tests

| Criterion | File | Project |
| --- | --- | --- |
| AC-UI-MERMAID-RENDERING-004.4 | `mermaid-fit.spec.ts`, `mobile-mermaid-fit.spec.ts` | chromium, mobile-chrome |
| AC-UI-COMPACT-ACTIVITY-004.6 | `compact-activity.spec.ts`, `mobile-compact-activity.spec.ts` | chromium, mobile-chrome |
| AC-UI-SETTINGS-COMPOSITION-001.7 | `sidebar-navigation.spec.ts` | chromium |

## Work orders

- [x] [Task 01: Show full diagram height](task-01-diagram-height.md)
- [x] [Task 02: Move the live timer beside its action](task-02-live-timer.md)
- [x] [Task 03: Give Changelog its own icon](task-03-changelog-icon.md)

## Verification results

Passed: 51 focused unit tests, typecheck, changed-file lint and formatting, 14 desktop and 12 phone browser tests on macOS. Hosted CI and physical devices were not tested.

## Risks

- Very tall diagrams take more transcript space. Readers can still shrink the frame with the grip.
- A diagram that finishes rendering now adds more height, so a reader following the latest message must stay at the bottom.
- The stretched hit area must not block controls inside an expanded group.
