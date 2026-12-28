---
created: 2026-12-28
status: done
requirements:
  - REQ-UI-IGNORED-FILES-VISIBILITY-001
  - REQ-UI-IGNORED-FILES-VISIBILITY-002
  - REQ-UI-IGNORED-FILES-VISIBILITY-003
  - REQ-UI-IGNORED-FILES-VISIBILITY-004
system_design:
  - ../../specs/ui/system-design/ignored-files-visibility.md
legacy_specs: []
---

# Implementation Plan: Ignored Files Visibility

## Overview

Add a saved **Show ignored files** choice to Files and Changes. The read
contract comes first because both panels depend on it. Files follows and brings
the shared settings menu and preferences. Changes then reuses them and adds its
own listing. A final order proves the integrated journey and updates public docs.

## Scope

### In scope

- Per-panel choice saved in user settings.
- Settings button in both toolbars; the Files three-dot menu moves into it.
- Inline muted ignored rows in Changes and Files, and Files search.
- Desktop and phone behavior.

### Out of scope

- The exclusions listed in the requirement.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Read contract:** `include_ignored` on `workspace.tree.get` (per-node flags,
  no limit) and `workspace.files.search`, plus `workspace.ignored.list` for
  Changes (limited). Existing callers keep their behavior.
- **Preferences:** two booleans on the `review_auto_mark_on_scroll` path.
- **Files:** filter and mute from node flags; reuse the existing tree refresh.
- **Changes:** separate row kinds, so ignored paths never become `ChangedFile`.

This is the simplest sufficient approach. Files already reads each folder and can
refresh it, so flags on that response need no second store. Changes has no tree
to read and needs a listing. Sharing one capped listing was rejected because an
omitted entry would look like a normal file in Files. Git status and its polling
stay untouched, and no schema migration or dependency is needed.

## ASCII UI preview

Structure, control order, and row placement are requirements. Spacing and
sample names are illustrative. The list scrolls; the toolbar is fixed.

### UI-01: Changes, desktop, settings menu open, choice off

```text
| Files | Changes (5) x | +                          |
| Diff  Review  Walkthrough       Pull v  [?]  [=]   |
|                              +-------------------+ |
| * STAGED (1) v               | View              | |
|   v docs/specs/costs         | [ ] Show ignored  | |
|       workflow-usage.md      |     files         | |
| * UNSTAGED (4) v             +-------------------+ |
|   v docs/plans/usage                               |
|       plan.md                          +221 [+]    |
```

### UI-02: Changes, desktop, choice on

`~` marks muted text here. It is not a visible character or label.

```text
| * UNSTAGED (4) v                       Stage all   |
|   v ~.pr-screenshots/mockups~    (after expanding) |
|       ~01-popover.png~                             |
|       ~02-expanded.png~                            |
|   v apps                                           |
|     > ~node_modules~                               |
|     > ~web/.pr-assets~                             |
|   v docs/plans/usage                               |
|       plan.md                          +221 [+]    |
```

### UI-03: Files, desktop, settings menu open, choice on

```text
| Files x | Changes (5) | +                          |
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

### UI-04: Changes, phone

```text
+--------------------------+   +--------------------------+
| Review    Pull v [?] [=] |   | Review    Pull v [?] [=] |
| * UNSTAGED (2) v         |   | * UNSTAGED (2)  Stage all|
|   v docs/plans/usage     |   |   v ~.pr-screenshots~    |
|       plan.md  +221 [+]  |   |       ~01-popover.png~   |
|==========================|   |   v apps                 |
|          ----            |   |     > ~node_modules~     |
|  Diff                    |   |   v docs/plans/usage     |
|  Walkthrough             |   |       plan.md  +221 [+]  |
|  ----------------------  |   |                          |
|  View                    |   |                          |
|  [ ] Show ignored files  |   |                          |
+--------------------------+   +--------------------------+
     bottom sheet open              choice on
```

Phone Files uses the same sheet with the items from UI-03. Rows and the button
are at least 44 pixels. The nearest shipped exemplars are the current
`PanelHeaderOverflowMenu` and `CreateMenu`, which already use this presentation.

| View | Acceptance criteria |
| --- | --- |
| UI-01 | 001.1, 001.2 |
| UI-02 | 002.1, 002.2, 002.3, 002.5 |
| UI-03 | 001.1, 001.5, 003.1 |
| UI-04 | 001.6, 002.1 |

IDs omit the `AC-UI-IGNORED-FILES-VISIBILITY-` prefix.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.2, 001.3 | `sqlite_test.go`, `service_test.go`, `user-settings.test.ts` |
| 001.1, 001.4, 001.5 | `panel-settings-menu.test.tsx`, `file-browser-toolbar.test.tsx` |
| 002.x | `changes-timeline-model.test.ts`, `changes-timeline-working-tree.test.tsx` |
| 003.x | `workspace_ignored_files_test.go`, `file-browser-ignored.test.tsx` |
| 004.x | `workspace_ignored_files_test.go`, `file-browser-ignored.test.tsx`, `use-workspace-ignored-files.test.ts` |

## E2E tests

`tests/git/ignored-files-visibility.spec.ts` (`chromium`) and
`tests/git/mobile-ignored-files-visibility.spec.ts` (`mobile-chrome`) cover
001.1, 001.3, 001.5, 001.6, 002.1, 002.4, 002.5, 003.2, 003.3, and 004.1.

## Work orders

- [x] [Task 01: Serve ignored entries](task-01-ignored-read-contract.md)
- [x] [Task 02: Add the choice to Files](task-02-files-panel.md)
- [x] [Task 03: Show ignored files in Changes](task-03-changes-panel.md)
- [x] [Task 04: Prove the journey and update docs](task-04-journey-and-docs.md)

## Verification results

All four work orders passed. Their Results blocks hold the evidence.

- Changed-scope verification: format, typecheck, lint, i18n and changed-file Go lint pass.
- Web unit suite: 3 tests in `lib/http-git-server.test.ts` fail because the Docker socket is not accessible.
- Go: `TestProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses` and two `TestUsageHistoryToggle*` tests fail, as they do on the base commit.

## Risks

- Ignored folders sort among real changes and can push them down. In a built
  Kandev checkout this is about 20 entries. The choice is off by default.
- `git status --ignored` walks the worktree. Large repositories could be slow;
  the listing runs only for an enabled Changes panel and is never polled.
- Each Files folder read adds one `git check-ignore` per repository.
- Files written mid-turn appear at the end of the turn, or earlier if another
  file change triggers a refresh.
- The Changes timeline is virtualized. New row kinds need size estimates and
  stable keys to preserve scroll position.
